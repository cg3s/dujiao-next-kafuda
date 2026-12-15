package integrationtest

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	transport "github.com/dujiao-next/internal/modules/avanfinity/transport/http"
	"github.com/gin-gonic/gin"
)

type balanceOnly struct {
	c.Reader
	fetch func() d.Balance
}

func (b balanceOnly) Balance(context.Context) (d.Balance, error) { return b.fetch(), nil }

func TestLiveIsolationAndReadRevocation(t *testing.T) {
	svc, db := setup(t)
	store := gormstore.New(db)
	id, secret := "app_"+strings.Repeat("b", 32), "sk_"+strings.Repeat("a", 64)
	ctx := t.Context()
	var calls atomic.Int32
	var revision uint64
	var enabled bool
	input := app.MerchantInput{Version: &revision, Action: "save", AppID: id, Secret: secret}
	for _, key := range []string{"", "change-me-32-byte-secret-key!!", "your-secret-key-change-in-production-please"} {
		if err := app.NewReadOnly(store, key, nil).SaveMerchant(ctx, 1, input); err != d.ErrLiveKey {
			t.Fatal("accepted insecure app key")
		}
	}
	access := app.AccessInput{Version: &revision, Enabled: &enabled}
	const key = "test-only-application-encryption"
	svc.Live = app.NewReadOnly(store, key, func(gotID, gotSecret string) c.Reader {
		if gotID != id || gotSecret != secret {
			t.Fatal("wrong account")
		}
		return balanceOnly{fetch: func() d.Balance {
			if calls.Add(1) == 2 {
				// The outbound request must not hold a transaction or SQLite's writer.
				enabled = false
				check(t, svc.Live.SetAccess(ctx, 1, access))
			}
			return d.Balance{Available: "7"}
		}}
	})
	live := svc.Live
	view, err := live.Status(ctx, 1)
	check(t, err)
	if view.Enabled || view.Configured || view.Sales || view.Writes || view.Mode != "read_only" {
		t.Fatal(view)
	}
	configure(t, svc, true, "100")
	if _, err := live.Query(ctx, 1, 0, "balance", 1, ""); err != d.ErrLiveOff {
		t.Fatal(err)
	}
	enabled = true
	if err := live.SetAccess(ctx, 1, access); err != d.ErrLiveKey {
		t.Fatal("enabled without credentials")
	}
	check(t, live.SaveMerchant(ctx, 1, input))
	row, err := store.Connection(ctx)
	check(t, err)
	if row.Encrypted == "" || strings.Contains(row.Encrypted, id) || strings.Contains(row.Encrypted, secret) || row.Enabled || row.UpdatedBy != 1 {
		t.Fatal("cleartext or accidental activation")
	}
	if err := live.SetAccess(ctx, 1, access); err != d.ErrLiveChanged {
		t.Fatal("stale update")
	}
	revision = 1
	if err := live.SaveMerchant(ctx, 1, input); err != d.ErrInvalid {
		t.Fatal("implicit replacement")
	}
	check(t, live.SetAccess(ctx, 1, access))
	revision = 2
	view, err = live.Status(ctx, 1)
	check(t, err)
	if !view.Enabled || !view.Readable || view.Suffix != "bbbbbb" || view.Sales || view.Writes || !state(t, svc).Config.Enabled {
		t.Fatal(view)
	}
	if _, err := live.Query(ctx, 1, 1, "balance", 1, ""); err != d.ErrLiveChanged {
		t.Fatal("stale view")
	}
	if _, err := live.Query(ctx, 0, 2, "balance", 1, ""); err != d.ErrLiveOff {
		t.Fatal("without actor")
	}
	if _, err := live.Query(ctx, 1, 2, "create", 1, ""); err != d.ErrInvalid {
		t.Fatal("live write")
	}
	res, err := live.Query(ctx, 1, 2, "balance", 1, "")
	check(t, err)
	if res.Data.(d.Balance).Available != "7" || res.AsOf.IsZero() {
		t.Fatal("missing snapshot")
	}
	if res, err = live.Query(ctx, 1, 2, "balance", 1, ""); err != d.ErrLiveChanged || res.Data != nil {
		t.Fatal("in-flight read escaped shutdown")
	}
	revision = 3
	if _, err := live.Query(ctx, 1, 3, "balance", 1, ""); err != d.ErrLiveOff || calls.Load() != 2 {
		t.Fatal("disabled read reached upstream")
	}
	enabled = true
	check(t, live.SetAccess(ctx, 1, access))
	revision = 4
	rotated := app.NewReadOnly(store, "another-key", nil)
	if _, err := rotated.Query(ctx, 1, 4, "balance", 1, ""); err != d.ErrLiveKey {
		t.Fatal("lost decryption key")
	}
	input.Action = "replace"
	check(t, live.SaveMerchant(ctx, 1, input))
	revision = 5
	view, err = live.Status(ctx, 1)
	check(t, err)
	if view.Enabled || !view.Readable {
		t.Fatal("replacement did not disable")
	}
	check(t, live.SaveMerchant(ctx, 1, app.MerchantInput{Action: "clear", Version: &revision}))
	view, err = live.Status(ctx, 1)
	check(t, err)
	if view.Enabled || view.Configured || !state(t, svc).Config.Enabled {
		t.Fatal("bad clear")
	}
}

func TestLiveRoutesRejectPaymentFlagsAndSecretsInResponses(t *testing.T) {
	s, db := setup(t)
	s.Live = app.NewReadOnly(gormstore.New(db), "local-test-key", func(string, string) c.Reader {
		t.Fatal("forbidden upstream call")
		return nil
	})
	engine := gin.New()
	engine.Use(func(ctx *gin.Context) { ctx.Set("admin_id", uint(1)) })
	transport.RegisterAdminRoutes(engine.Group("/admin"), s)
	id, secret := "app_"+strings.Repeat("f", 32), "sk_"+strings.Repeat("e", 64)
	request := func(method, path, body string, success bool) {
		t.Helper()
		req := httptest.NewRequest(method, "/admin/avanfinity/live/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, req)
		if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" || strings.Contains(w.Body.String(), secret) || strings.Contains(w.Body.String(), id) {
			t.Fatal("sensitive response or wrong headers")
		}
		var res struct {
			Code *int `json:"status_code"`
		}
		check(t, json.Unmarshal(w.Body.Bytes(), &res))
		if res.Code == nil || (*res.Code == 0) != success {
			t.Fatal("unexpected status", method, path)
		}
	}
	request("GET", "config", "", true)
	for _, body := range []string{`{"enabled":true}`, `{"version":0,"enabled":true,"sales_enabled":true}`, `{"version":0,"enabled":true,"live_writes_enabled":true}`, `{"version":0,"enabled":true,"mode":"live"}`} {
		request("PUT", "config", body, false)
	}
	body := `{"version":0,"action":"save","app_id":"` + id + `","app_secret":"` + secret + `"`
	request("PUT", "credentials", body+`,"api_base_url":"https://example.invalid"}`, false)
	request("PUT", "credentials", body+`}`, true)
	request("GET", "config", "", true)
	for _, path := range []string{"balance", "products", "orders", "quotes", "plans", "orders/123"} {
		request("GET", path+"?version=1", "", false)
	}
	request("PUT", "config", `{"version":1,"enabled":true}`, true)
	request("GET", "orders?page=-1&version=2", "", false)
	request("GET", "plans?version=1", "", false)
	request("GET", "balance", "", false)
	request("GET", "config", "", true)
	if state(t, s).Config.Enabled {
		t.Fatal("enabled simulator")
	}
	for _, path := range []string{"orders", "preflight", "balance", "sales", "cancel"} {
		w := httptest.NewRecorder()
		engine.ServeHTTP(w, httptest.NewRequest("POST", "/admin/avanfinity/live/"+path, nil))
		if w.Code != 404 {
			t.Fatal("real write route exposed", path)
		}
	}
}
