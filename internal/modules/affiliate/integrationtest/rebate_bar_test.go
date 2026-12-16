package integrationtest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	affiliateapp "github.com/dujiao-next/internal/modules/affiliate/application"
	affiliatecontract "github.com/dujiao-next/internal/modules/affiliate/contract"
	affiliatehttp "github.com/dujiao-next/internal/modules/affiliate/transport/http"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	settingshttp "github.com/dujiao-next/internal/modules/settings/transport/http"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/testkit/memorysettings"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type rebateTestStore struct {
	affiliatecontract.Store
	calls int
}

func (r *rebateTestStore) ListPublicRebates(page, size int) ([]affiliatecontract.PublicRebate, int64, error) {
	r.calls++
	return []affiliatecontract.PublicRebate{{
		AffiliateProfileID: 784104, OrderID: uint(987650 + page),
		Amount: money.FromDecimal(decimal.New(128, -2)), Currency: "CNY",
		ConfirmedAt: time.Date(2026, 1, 2, 15, 4, 23, 0, time.FixedZone("UTC+8", 8*3600)),
	}}, 19, nil
}

func TestRebateBarAdminAndPublicRoutes(t *testing.T) {
	const admin = "/admin/settings/affiliate/rebate-bar"
	const public = "/public/affiliate/rebate-bar"
	settings := settingsapp.NewService(memorysettings.New())
	store := &rebateTestStore{}
	service := affiliateapp.NewService(store, nil, nil, nil, nil, settings)
	router := gin.New()
	settingshttp.RegisterAdminAffiliateRoutes(router.Group("/admin"), settingshttp.NewAffiliateHandler(settings))
	affiliatehttp.RegisterPublicRoutes(router.Group("/public"), affiliatehttp.NewHandler(service))
	call := func(method, url string, body any, code int, reseller bool) map[string]any {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, url, bytes.NewReader(payload))
		if reseller {
			tenant := resellercontract.ResellerTenantContext("test.example", 1, 2, "")
			req = req.WithContext(resellercontract.WithTenantContext(req.Context(), tenant))
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var result struct {
			Code int            `json:"status_code"`
			Data map[string]any `json:"data"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Code != code {
			t.Fatalf("%s %s want %d, got %d %s", method, url, code, rec.Code, rec.Body.String())
		}
		return result.Data
	}
	get := func(path string) map[string]any { return call("GET", path, nil, 0, false) }
	cfg := get(admin)
	if cfg["enabled"] != false || cfg["interval_ms"] != float64(4500) || cfg["position"] != "middle" {
		t.Fatalf("unsafe defaults: %v", cfg)
	}
	assertOff := func() {
		t.Helper()
		current := store.calls
		data := get(public)
		if data["settings"].(map[string]any)["enabled"] != false || len(data["items"].([]any)) != 0 || data["total"] != float64(0) || current != store.calls {
			t.Fatalf("disabled feed read or exposed commissions: %v", data)
		}
	}
	assertOff()
	cfg["enabled"], cfg["style"] = true, "cards"
	call("PUT", admin, cfg, 0, false)
	assertOff() // 返利总开关尚未启用
	if _, err := settings.UpdateAffiliateSetting(settingsintegration.AffiliateSetting{Enabled: true, CommissionRate: 8}); err != nil {
		t.Fatal(err)
	}
	call("GET", public, nil, response.CodeForbidden, true)
	call("GET", public+"?page=2147483647", nil, response.CodeBadRequest, false)
	feed := get(public)
	entry := feed["items"].([]any)[0].(map[string]any)
	if len(entry) != 4 || !regexp.MustCompile("^[A-Z2-7]{4}$").MatchString(entry["alias"].(string)) ||
		entry["confirmed_at"] != "2026-01-02T07:04:00Z" || entry["amount"] != "1.28" || entry["currency"] != "CNY" ||
		feed["total"] != float64(19) || feed["settings"].(map[string]any)["style"] != "cards" {
		t.Fatalf("unexpected public response: %v", feed)
	}
	cfg["show_time"], cfg["show_more"] = false, false
	call("PUT", admin, cfg, 0, false)
	limited := get(public)
	next := limited["items"].([]any)[0].(map[string]any)
	if len(next) != 3 || next["confirmed_at"] != nil || next["alias"] != entry["alias"] || limited["total"] != float64(1) ||
		len(get(public + "?page=2")["items"].([]any)) != 0 || store.calls != 1 {
		t.Fatalf("cached response ignored visibility changes: %v", limited)
	}
	cfg["enabled"] = false
	call("PUT", admin, cfg, 0, false)
	assertOff()
	cfg["style"] = "broken"
	call("PUT", admin, cfg, response.CodeBadRequest, false)
	if get(admin)["style"] != "cards" {
		t.Fatal("bad input overwrote saved configuration")
	}
	if master, err := settings.GetAffiliateSetting(); err != nil || !master.Enabled || master.CommissionRate != 8 {
		t.Fatalf("rebate bar affected affiliate settings: %v %v", master, err)
	}
}
