package integrationtest

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	wiring "github.com/dujiao-next/internal/bootstrap/avanfinity"
	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	transport "github.com/dujiao-next/internal/modules/avanfinity/transport/http"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

const testOrder = "67fdf2bb-8dd3-4e9e-b7fa-d54a354154b4"
const testID = "evt_a18f6d10_7c1a4b2c_9d3ea4f5_b6c7d8e9"
const testObject = `{"eventId":"c9105ee8-3aaa-4955-9bfb-76d4a88e0842","orderId":"` + testOrder + `","revision":1,"order":{"id":"` + testOrder + `","email":"private@example.invalid","status":"completed"}}`

var hookSecret = "whsec_" + strings.Repeat("c", 64)

type lookupReader struct {
	c.Reader
	lookup func(string) (d.SupplierOrder, error)
}

func (r lookupReader) Order(_ context.Context, id string) (d.SupplierOrder, error) {
	return r.lookup(id)
}

type hookFixture struct {
	svc    *app.Service
	db     *gorm.DB
	engine *gin.Engine
	lookup func(string) (d.SupplierOrder, error)
	calls  atomic.Int32
}

func setupHook(t *testing.T) *hookFixture {
	t.Helper()
	svc, db := setup(t)
	f := &hookFixture{svc: svc, db: db, engine: gin.New()}
	svc.Live = app.NewReadOnly(gormstore.New(db), "private-test-master-key", func(id, secret string) c.Reader {
		return lookupReader{lookup: func(s string) (d.SupplierOrder, error) {
			f.calls.Add(1)
			if s != testOrder || f.lookup == nil {
				return d.SupplierOrder{}, d.ErrUpstream
			}
			return f.lookup(s)
		}}
	})
	wiring.RegisterWebhook(f.engine.Group("/api/v1"), svc)
	transport.RegisterAdminRoutes(f.engine.Group("/admin", func(ctx *gin.Context) { ctx.Set("admin_id", uint(1)) }), svc)
	v := uint64(0)
	check(t, svc.Live.SaveMerchant(t.Context(), 1, app.MerchantInput{Version: &v, Action: "save", AppID: "app_" + strings.Repeat("a", 32), Secret: "sk_" + strings.Repeat("b", 64)}))
	v++
	on := true
	check(t, svc.Live.SetAccess(t.Context(), 1, app.AccessInput{Version: &v, Enabled: &on}))
	return f
}

func (f *hookFixture) change(t *testing.T, action, secret string) {
	t.Helper()
	cfg, err := f.svc.Live.Status(t.Context(), 1)
	check(t, err)
	check(t, f.svc.Live.ConfigureHook(t.Context(), 1, app.HookInput{Action: action, Version: &cfg.Version, Secret: secret}))
}
func (f *hookFixture) history(t *testing.T) d.WebhookHistory {
	t.Helper()
	cfg, err := f.svc.Live.Status(t.Context(), 1)
	check(t, err)
	result, err := f.svc.Live.Events(t.Context(), 1, cfg.Version)
	check(t, err)
	return result
}

func signed(id, topic, obj string, delta int) *http.Request {
	body := fmt.Sprintf(`{ "id":"%s", "type":"%s","apiVersion":"2026-08-01","createdAt":"2026-08-01T10:00:00Z","data":{"object":%s} }`, id, topic, obj)
	ts := strconv.FormatInt(time.Now().Unix()+int64(delta), 10)
	mac := hmac.New(sha256.New, []byte(hookSecret))
	mac.Write([]byte(ts + "." + body))
	req := httptest.NewRequest("POST", "/api/v1/webhooks/avanfinity/default", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	req.Header.Set("X-Avanfinity-Webhook-Id", id)
	req.Header.Set("X-Avanfinity-Webhook-Timestamp", ts)
	req.Header.Set("X-Avanfinity-Signature", fmt.Sprintf("v1=%x", mac.Sum(nil)))
	return req
}
func (f *hookFixture) deliver(t *testing.T, req *http.Request, want int) {
	t.Helper()
	w := httptest.NewRecorder()
	f.engine.ServeHTTP(w, req)
	if w.Code != want || w.Body.Len() != 0 {
		t.Errorf("status %d, want %d", w.Code, want)
	}
}

func TestWebhookAuthenticationAndRotation(t *testing.T) {
	f := setupHook(t)
	msg := func(offset int) *http.Request { return signed(testID, "webhook.test", `{"test":true}`, offset) }
	f.deliver(t, msg(0), 503)
	f.change(t, "save", hookSecret)
	f.deliver(t, msg(0), 503)
	f.change(t, "enable", "")
	cfg, err := gormstore.New(f.db).Connection(t.Context())
	check(t, err)
	status, err := f.svc.Live.Status(t.Context(), 1)
	check(t, err)
	data, err := json.Marshal(status)
	check(t, err)
	if cfg.WebhookEncrypted == "" || strings.Contains(cfg.WebhookEncrypted, hookSecret) || strings.Contains(string(data), hookSecret) || status.Sales || status.Writes || status.Webhook.Path != "/api/v1/webhooks/avanfinity/default" {
		t.Fatal("bad config")
	}
	f.deliver(t, msg(-302), 401)
	f.deliver(t, msg(302), 401)
	wrong := msg(0)
	wrong.Header.Set("X-Avanfinity-Webhook-Id", "evt_00000001_00000002_00000003_00000004")
	f.deliver(t, wrong, 400)
	dup := msg(0)
	dup.Header.Add("X-Avanfinity-Signature", "v1=bad")
	f.deliver(t, dup, 401)
	tampered := msg(0)
	tampered.Body = signed(testID, "webhook.test", `{ "test":true}`, 0).Body
	f.deliver(t, tampered, 401)
	huge := msg(0)
	huge.Body = httptest.NewRequest("POST", "/", strings.NewReader(strings.Repeat("a", 1<<20+1))).Body
	f.deliver(t, huge, 413)
	f.deliver(t, signed(testID, "webhook.test", `{"test":false}`, 0), 400)
	f.deliver(t, signed(testID, "openai.direct.updated", `{"eventId":"bad"}`, 0), 400)
	f.deliver(t, signed(testID, "wallet.transaction.created", `{}`, 0), 204)
	if len(f.history(t).Events) != 0 {
		t.Fatal("untrusted event persisted")
	}
	f.deliver(t, msg(0), 204)
	f.deliver(t, msg(-10), 204)
	f.change(t, "replace", "whsec_"+strings.Repeat("d", 64))
	f.deliver(t, msg(0), 401)
	hist := f.history(t)
	if len(hist.Events) != 1 || hist.Events[0].State != d.HookTest || len(hist.Orders) != 0 || f.calls.Load() != 0 {
		t.Fatal(hist)
	}
	f.change(t, "clear", "")
	f.deliver(t, msg(0), 503)
}

func upstreamSnapshot(rev int64, status string) d.SupplierOrder {
	order := d.SupplierOrder{ID: testOrder, Plan: "plus", Revision: &rev, Status: status, Operation: "PENDING", Updated: "2026-12-15 12:20:11"}
	confirmed, active := status == "completed", status == "pending"
	order.Payment.Status = "paid"
	order.Payment.TargetConfirmed = &confirmed
	order.Processing.Active = &active
	order.Processing.Status = "running"
	if confirmed {
		order.Operation = "SUCCEEDED"
		order.Processing.Status = "finished"
	}
	return order
}

func TestDurableDedupAndOrderSynchronization(t *testing.T) {
	f := setupHook(t)
	f.change(t, "save", hookSecret)
	f.change(t, "enable", "")
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() { f.deliver(t, signed(testID, "openai.direct.completed", testObject, -i), 204) })
	}
	wg.Wait()
	hist := f.history(t)
	if len(hist.Events) != 1 || hist.Events[0].State != d.HookPending || len(hist.Orders) != 0 || f.calls.Load() != 0 {
		t.Fatal("receipt did not precede processing")
	}
	result := upstreamSnapshot(1, "pending")
	f.lookup = func(string) (d.SupplierOrder, error) { return result, nil }
	for range 5 {
		wg.Go(func() {
			if _, err := f.svc.Live.SyncOne(t.Context()); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	hist = f.history(t)
	if len(hist.Orders) != 1 || f.calls.Load() != 1 || hist.Orders[0].Snapshot.Status != "pending" {
		t.Fatal("trusted notification or repeated request", hist)
	}
	snap, err := json.Marshal(hist)
	check(t, err)
	if strings.Contains(string(snap), "private") {
		t.Fatal("stored embedded order")
	}
	for i, step := range []struct {
		rev           int64
		status, state string
	}{
		{2, "completed", d.HookSynced}, {1, "pending", d.HookStale}, {3, "pending", d.HookReview}, {2, "completed", d.HookSynced},
	} {
		result = upstreamSnapshot(step.rev, step.status)
		id := fmt.Sprintf("evt_00000001_00000002_00000003_%08x", i)
		f.deliver(t, signed(id, "openai.direct.progress", testObject, 0), 204)
		ok, err := f.svc.Live.SyncOne(t.Context())
		check(t, err)
		hist = f.history(t)
		if !ok || hist.Events[0].State != step.state || len(hist.Orders) != 1 || hist.Orders[0].Snapshot.Status != "completed" || *hist.Orders[0].Snapshot.Revision != 2 {
			t.Fatal(step, hist)
		}
	}
	f.deliver(t, signed("evt_00000005_00000002_00000003_00000004", "openai.direct.updated", `{"eventId":"`+testOrder+`"}`, 0), 204)
	if f.history(t).Events[0].State != d.HookUnlinked {
		t.Fatal("missing id")
	}
	if f.history(t).Orders[0].Snapshot.Status != "completed" || state(t, f.svc).Config.Enabled {
		t.Fatal("incorrect isolation")
	}
}

func TestWebhookRetryAndRecovery(t *testing.T) {
	f := setupHook(t)
	f.change(t, "save", hookSecret)
	f.change(t, "enable", "")
	f.deliver(t, signed(testID, "openai.direct.updated", testObject, 0), 204)
	check(t, f.db.Model(&d.WebhookEvent{}).Where("event_id = ?", testID).Updates(map[string]any{"state": d.HookWorking, "due_unix": time.Now().Unix() - 1}).Error)
	for i := range 6 {
		processed, err := f.svc.Live.SyncOne(t.Context())
		check(t, err)
		hist := f.history(t)
		if !processed || len(hist.Orders) != 0 || hist.Events[0].Attempts != i+1 {
			t.Fatal(hist)
		}
		if i < 5 && hist.Events[0].State != d.HookRetry {
			t.Fatal(hist)
		}
		check(t, f.db.Model(&d.WebhookEvent{}).Where("event_id = ?", testID).Update("due_unix", 0).Error)
	}
	if f.history(t).Events[0].State != d.HookReview {
		t.Fatal("unbounded retries")
	}
	v := uint64(4)
	check(t, f.svc.Live.Retry(t.Context(), 1, app.RetryInput{Version: &v, EventID: testID}))
	f.lookup = func(string) (d.SupplierOrder, error) { return upstreamSnapshot(2, "completed"), nil }
	worker := wiring.NewWebhookWorker(f.svc)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go worker.Start(ctx)
	until := time.Now().Add(3 * time.Second)
	for time.Now().Before(until) && len(f.history(t).Orders) == 0 {
		time.Sleep(15 * time.Millisecond)
	}
	cancel()
	check(t, worker.Stop(t.Context()))
	if len(f.history(t).Orders) != 1 {
		t.Fatal("worker did not process receipt")
	}
	check(t, f.svc.Live.SaveMerchant(t.Context(), 1, app.MerchantInput{Version: &v, Action: "replace", AppID: "app_" + strings.Repeat("e", 32), Secret: "sk_" + strings.Repeat("f", 64)}))
	status, err := f.svc.Live.Status(t.Context(), 1)
	check(t, err)
	if status.Webhook.Configured || status.Webhook.Enabled || len(f.history(t).Events) > 0 || len(f.history(t).Orders) > 0 {
		t.Fatal("new merchant received previous webhook state")
	}
}
