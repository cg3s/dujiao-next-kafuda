package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	q "github.com/dujiao-next/internal/modules/quefa/contract"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type webhookProbe struct {
	event q.WebhookEnvelope
}

func (*webhookProbe) WebhookSecretAndSkew(context.Context) (string, time.Duration) {
	return "test-secret", time.Minute
}

func (p *webhookProbe) RecordWebhookEvent(_ context.Context, env q.WebhookEnvelope) (bool, uint, error) {
	p.event = env
	return false, 0, nil
}

func TestWebhookRefundReceiptAliases(t *testing.T) {
	for _, tc := range []struct {
		name, fields, signature string
		want                    int
	}{
		{"flat ID", `"refund_id":"rf_1"`, "signed", 200},
		{"flat ref", `"refund_ref":"rf_1"`, "signed", 200},
		{"nested ID", `"data":{"refund_id":"rf_1"}`, "signed", 200},
		{"nested ref", `"data":{"refund_ref":"rf_1"}`, "signed", 200},
		{"matching aliases", `"refund_id":"rf_1","data":{"refund_ref":"rf_1"}`, "signed", 200},
		{"ambiguous", `"refund_ref":"rf_1","data":{"refund_id":"rf_2"}`, "signed", 400},
		{"unverified", `"refund_id":"rf_1"`, "invalid", 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"event_id":"ev_1","event":"refund.succeeded","order_id":"QF1",` + tc.fields + "}"
			probe := &webhookProbe{}
			router := gin.New()
			RegisterWebhookRoutes(router, &WebhookHandler{
				Config: probe, Ingestor: probe,
				Verifier: func(_, _ string, raw []byte, sig string, _ time.Time, _ time.Duration) error {
					if sig != "signed" || string(raw) != body {
						return errors.New("signature rejected")
					}
					return nil
				},
			})
			req := httptest.NewRequest(http.MethodPost, "/webhooks/quefa", strings.NewReader(body))
			req.Header.Set("X-Quefa-Signature", tc.signature)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body)
			}
			if tc.want == http.StatusOK {
				if probe.event.RefundRef != "rf_1" || probe.event.OrderID != "QF1" || probe.event.EffectiveType() != "refund.succeeded" {
					t.Fatalf("missing signed lookup hint: %+v", probe.event)
				}
			} else if probe.event.EventID != "" {
				t.Fatal("rejected callback reached ingestor")
			}
		})
	}
}

type refreshProbe struct {
	AdminOrderPort
	status  q.AdminOrderStatus
	receipt string
	childID uint
}

func (p *refreshProbe) GetAdminStatusByParentOrder(_ context.Context, id uint) (*q.AdminOrderStatus, error) {
	if id != p.status.ParentOrderID {
		return nil, nil
	}
	return &p.status, nil
}

func (p *refreshProbe) RefreshOrder(_ context.Context, id uint) error {
	p.childID = id
	return nil
}

func (p *refreshProbe) RefreshOrderWithRefundReceipt(_ context.Context, id uint, receipt string) error {
	p.childID, p.receipt = id, receipt
	p.status.Stage = "refunded"
	return nil
}

func TestAdminOrderSyncOptionalRefundReceipt(t *testing.T) {
	const valid = `{"refund_id":"rf_1-A"}`
	for _, tc := range []struct {
		name, body            string
		mode, stage, upstream string
		reject                bool
	}{
		{"no body", "", "agent_collect", "recharging", "running", false},
		{"empty object", "{}", "platform_collect", "succeeded", "succeeded", false},
		{"receipt", valid, "platform_collect", "refunding", "refunded", false},
		{"procurement", valid, "agent_collect", "refunding", "refunded", true},
		{"already fulfilled", valid, "platform_collect", "succeeded", "refunded", true},
		{"partial", valid, "platform_collect", "refunding", "partially_refunded", true},
		{"invalid prefix", `{"refund_id":"pr_1"}`, "platform_collect", "refunding", "refunded", true},
		{"path segment", `{"refund_id":"rf_../1"}`, "platform_collect", "refunding", "refunded", true},
		{"extra whitespace", `{"refund_id":" rf_1 "}`, "platform_collect", "refunding", "refunded", true},
		{"wrong type", `{"refund_id":123}`, "platform_collect", "refunding", "refunded", true},
		{"malformed", `{"refund_id":`, "platform_collect", "refunding", "refunded", true},
		{"multiple objects", valid + "{}", "platform_collect", "refunding", "refunded", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &refreshProbe{status: q.AdminOrderStatus{
				OrderID: 2, ParentOrderID: 1, CollectionMode: tc.mode, Stage: tc.stage, UpstreamStatus: tc.upstream,
			}}
			router := gin.New()
			RegisterAdminRoutes(router.Group("/admin"), &AdminHandler{Orders: probe})
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/admin/orders/1/quefa/sync", strings.NewReader(tc.body)))
			var result response.Response
			if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
			if tc.reject {
				if result.StatusCode != response.CodeBadRequest || probe.childID != 0 {
					t.Fatalf("unexpected sync: %+v, %s", probe, rec.Body)
				}
				return
			}
			if result.StatusCode != 0 || probe.childID != 2 {
				t.Fatalf("sync failed: %+v, %s", probe, rec.Body)
			}
			if tc.body == valid {
				if probe.receipt != "rf_1-A" || !strings.Contains(rec.Body.String(), `"stage":"refunded"`) {
					t.Fatalf("missing receipt or updated order: %+v, %s", probe, rec.Body)
				}
			} else if probe.receipt != "" {
				t.Fatal("legacy refresh supplied a receipt")
			}
		})
	}
}
