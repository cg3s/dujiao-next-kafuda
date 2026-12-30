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
	p.status.Stage = "refunded"
	return nil
}

func TestAdminOrderSyncUsesOnlyOriginalOrder(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		reject     bool
	}{
		{"no body", "", false},
		{"empty object", "{}", false},
		{"receipt", `{"refund_id":"rf_1-A"}`, true},
		{"status injection", `{"payment_status":"refunded"}`, true},
		{"malformed", `{"refund_id":`, true},
		{"multiple objects", "{}{}", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &refreshProbe{status: q.AdminOrderStatus{
				OrderID: 2, ParentOrderID: 1, CollectionMode: "platform_collect", Stage: "refunding", UpstreamStatus: "refunded",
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
			if result.StatusCode != 0 || probe.childID != 2 || !strings.Contains(rec.Body.String(), `"stage":"refunded"`) {
				t.Fatalf("sync failed: %+v, %s", probe, rec.Body)
			}
		})
	}
}
