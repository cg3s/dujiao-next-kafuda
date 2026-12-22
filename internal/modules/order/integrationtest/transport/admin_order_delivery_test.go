package transport_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestAdminOrderDeliveryAssistEndpoints(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })
	core, logs := observer.New(zap.DebugLevel)
	originalLogger := logger.L
	logger.L = zap.New(core)
	t.Cleanup(func() { logger.L = originalLogger })

	now := time.Now().UTC().Truncate(time.Second)
	memberOrder := &orderdomain.Order{
		ID:        101,
		OrderNo:   "DJ-MEMBER-1",
		UserID:    7,
		Status:    constants.OrderStatusCompleted,
		Currency:  "CNY",
		CreatedAt: now,
		UpdatedAt: now,
		Fulfillment: &fulfillmentdomain.Fulfillment{
			ID:      501,
			OrderID: 101,
			Type:    constants.FulfillmentTypeAuto,
			Status:  constants.FulfillmentStatusDelivered,
			Payload: "CARD-SECRET-LINE-1\nCARD-SECRET-LINE-2",
		},
	}
	guestOrder := &orderdomain.Order{
		ID:         102,
		OrderNo:    "DJ-GUEST-1",
		UserID:     0,
		GuestEmail: "guest@example.com",
		Status:     constants.OrderStatusPaid,
		Currency:   "CNY",
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	var authorizedOrderNo, authorizedSession string
	var openedEntryOrderNo string
	var submittedHostedOrderNo string
	var submittedHostedInput quefacontract.SubmitRedemptionInput

	admin := orderhttp.NewAdminHandler(
		struct{ orderhttp.OrderQuery }{},
		struct{ orderhttp.UserDirectory }{},
		struct{ orderhttp.CouponLookup }{},
		struct{ orderhttp.PromotionLookup }{},
		struct{ orderhttp.PaymentDirectory }{},
		struct {
			orderhttp.PaymentChannelDirectory
		}{},
		struct{ orderhttp.AccountingPolicy }{},
		nil, nil, nil, nil, nil, nil,
	)
	admin.SetDeliveryAssist(orderhttp.AdminOrderDeliveryAssist{
		GetByOrderNo: func(orderNo string) (*orderdomain.Order, error) {
			switch orderNo {
			case memberOrder.OrderNo:
				return memberOrder, nil
			case guestOrder.OrderNo:
				return guestOrder, nil
			default:
				return nil, nil
			}
		},
		GetAnyByOrderNo: func(orderNo string) (*orderdomain.Order, error) {
			if orderNo == memberOrder.OrderNo {
				return memberOrder, nil
			}
			return nil, nil
		},
		Preview: func(_ context.Context, order *orderdomain.Order, _, _ string) *orderhttp.AdminOrderAssistPreview {
			if order.OrderNo != memberOrder.OrderNo {
				return nil
			}
			return &orderhttp.AdminOrderAssistPreview{
				LotteryChances: 2,
				GroupBuy:       map[string]any{"eligible": true},
				Reviews:        map[string]any{"enabled": true},
				Tickets:        map[string]any{"can_create": true},
				SelfRefund:     map[string]any{"methods": []string{"wallet"}},
				InvoiceReissue: map[string]any{"normal": map[string]any{"status": "ready"}},
			}
		},
		DirectStatus: func(_ context.Context, orderNo string) (*orderhttp.DirectStatus, error) {
			if orderNo == guestOrder.OrderNo {
				return &orderhttp.DirectStatus{Stage: "waiting_session", UpdatedAt: now}, nil
			}
			return nil, nil
		},
		AuthorizeDirect: func(_ context.Context, orderNo, session string) error {
			authorizedOrderNo = orderNo
			authorizedSession = session
			return nil
		},
		HostedRechargeStatus: func(_ context.Context, orderNo string) (*quefacontract.BuyerStatus, error) {
			if orderNo == guestOrder.OrderNo {
				return &quefacontract.BuyerStatus{Stage: "waiting_submit", CanSubmitRedemption: true, UpdatedAt: now}, nil
			}
			return nil, nil
		},
		HostedRechargeEntry: func(_ context.Context, orderNo string) (*quefacontract.FulfillmentEntryResult, error) {
			openedEntryOrderNo = orderNo
			return &quefacontract.FulfillmentEntryResult{FulfillmentURL: "https://redeem.example.test/entry/1"}, nil
		},
		HostedRechargeSubmit: func(_ context.Context, orderNo string, input quefacontract.SubmitRedemptionInput) (*quefacontract.BuyerStatus, error) {
			submittedHostedOrderNo = orderNo
			submittedHostedInput = input
			return &quefacontract.BuyerStatus{Stage: "recharging", UpdatedAt: now}, nil
		},
	})

	router := gin.New()
	group := router.Group("/api/v1/admin", func(c *gin.Context) {
		c.Set("admin_id", uint(42))
		c.Next()
	})
	orderhttp.RegisterAdminRoutes(group, admin)

	req := func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}

	// 1. Member and guest orders can both be loaded by order_no.
	for _, tc := range []struct {
		orderNo string
		want    string
	}{
		{memberOrder.OrderNo, memberOrder.OrderNo},
		{guestOrder.OrderNo, guestOrder.OrderNo},
	} {
		w := req(http.MethodGet, "/api/v1/admin/order-delivery/"+tc.orderNo, "")
		if w.Code != http.StatusOK {
			t.Fatalf("GET delivery %s: status=%d body=%s", tc.orderNo, w.Code, w.Body.String())
		}
		var body struct {
			StatusCode int `json:"status_code"`
			Data       struct {
				OrderNo       string `json:"order_no"`
				AssistPreview *struct {
					LotteryChances int `json:"lottery_chances"`
				} `json:"assist_preview"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || body.StatusCode != 0 || body.Data.OrderNo != tc.want {
			t.Fatalf("GET delivery %s unexpected body: %s (err=%v)", tc.orderNo, w.Body.String(), err)
		}
		if tc.orderNo == memberOrder.OrderNo && (body.Data.AssistPreview == nil || body.Data.AssistPreview.LotteryChances != 2) {
			t.Fatalf("expected assist_preview for %s, got %s", tc.orderNo, w.Body.String())
		}
	}

	// The assist view links to the protected invoice endpoint only for issued files.
	memberOrder.InvoiceRequested = true
	memberOrder.InvoiceInfoJSON = map[string]interface{}{"file_storage_key": "private-key", "file_name": "invoice.pdf"}
	for _, status := range []string{constants.OrderInvoiceStatusIssued, constants.OrderInvoiceStatusPending, constants.OrderInvoiceStatusVoided} {
		memberOrder.InvoiceStatus = status
		w := req(http.MethodGet, "/api/v1/admin/order-delivery/"+memberOrder.OrderNo, "")
		var body struct {
			Data struct {
				InvoiceInfo struct {
					AdminOrderID uint `json:"admin_order_id"`
					HasFile      bool `json:"has_file"`
				} `json:"invoice_info"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || !body.Data.InvoiceInfo.HasFile || strings.Contains(w.Body.String(), "private-key") {
			t.Fatalf("unexpected assist invoice response: %s", w.Body.String())
		}
		var wantID uint
		if status == constants.OrderInvoiceStatusIssued {
			wantID = memberOrder.ID
		}
		if body.Data.InvoiceInfo.AdminOrderID != wantID {
			t.Fatalf("invoice %s: got admin order ID %d, want %d", status, body.Data.InvoiceInfo.AdminOrderID, wantID)
		}
	}

	// 2. Missing order returns 404 business code.
	if w := req(http.MethodGet, "/api/v1/admin/order-delivery/NO-SUCH-ORDER", ""); !strings.Contains(w.Body.String(), `"status_code":404`) {
		t.Fatalf("expected 404 for unknown order, got code=%d body=%s", w.Code, w.Body.String())
	}

	// 3. Download full fulfillment content.
	wDownload := req(http.MethodGet, "/api/v1/admin/order-delivery/"+memberOrder.OrderNo+"/fulfillment/download", "")
	if wDownload.Code != http.StatusOK || !strings.Contains(wDownload.Body.String(), "CARD-SECRET-LINE-2") {
		t.Fatalf("download fulfillment failed: code=%d body=%s", wDownload.Code, wDownload.Body.String())
	}

	// 4. Kafuda direct status + authorize (with Cache-Control: no-store and zero credential logging).
	wDirectStatus := req(http.MethodGet, "/api/v1/admin/order-delivery/"+guestOrder.OrderNo+"/direct-status", "")
	if wDirectStatus.Code != http.StatusOK || !strings.Contains(wDirectStatus.Body.String(), `"stage":"waiting_session"`) {
		t.Fatalf("direct status failed: code=%d body=%s", wDirectStatus.Code, wDirectStatus.Body.String())
	}
	const secretDirectSession = "synthetic-admin-direct-session-token-never-log"
	wDirectAuth := req(http.MethodPost, "/api/v1/admin/order-delivery/"+guestOrder.OrderNo+"/direct-authorize",
		`{"session":"{\"sessionToken\":\"`+secretDirectSession+`\"}"}`)
	if wDirectAuth.Code != http.StatusOK || !strings.Contains(wDirectAuth.Body.String(), `"status_code":0`) {
		t.Fatalf("direct authorize failed: code=%d body=%s", wDirectAuth.Code, wDirectAuth.Body.String())
	}
	if wDirectAuth.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("direct authorize must set Cache-Control: no-store, got %q", wDirectAuth.Header().Get("Cache-Control"))
	}
	if authorizedOrderNo != guestOrder.OrderNo || authorizedSession != secretDirectSession {
		t.Fatalf("direct authorize forwarded (%q, %q), want (%q, %q)", authorizedOrderNo, authorizedSession, guestOrder.OrderNo, secretDirectSession)
	}

	// 5. Quefa hosted recharge status, entry, and credential submission.
	wHostedStatus := req(http.MethodGet, "/api/v1/admin/order-delivery/"+guestOrder.OrderNo+"/hosted-recharge/status", "")
	if wHostedStatus.Code != http.StatusOK || !strings.Contains(wHostedStatus.Body.String(), `"stage":"waiting_submit"`) {
		t.Fatalf("hosted status failed: code=%d body=%s", wHostedStatus.Code, wHostedStatus.Body.String())
	}
	wHostedEntry := req(http.MethodPost, "/api/v1/admin/order-delivery/"+guestOrder.OrderNo+"/hosted-recharge/entry", `{}`)
	if wHostedEntry.Code != http.StatusOK || openedEntryOrderNo != guestOrder.OrderNo || wHostedEntry.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("hosted entry failed: code=%d order=%q cc=%q body=%s", wHostedEntry.Code, openedEntryOrderNo, wHostedEntry.Header().Get("Cache-Control"), wHostedEntry.Body.String())
	}
	const secretHostedSession = "synthetic-hosted-session-json-never-log"
	wHostedSubmit := req(http.MethodPost, "/api/v1/admin/order-delivery/"+guestOrder.OrderNo+"/hosted-recharge/submit",
		`{"credential_mode":"session","session":"`+secretHostedSession+`","customer_confirmed_email":true}`)
	if wHostedSubmit.Code != http.StatusOK || submittedHostedOrderNo != guestOrder.OrderNo ||
		submittedHostedInput.Session != secretHostedSession || !submittedHostedInput.CustomerConfirmedEmail ||
		wHostedSubmit.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("hosted submit failed: code=%d body=%s input=%+v", wHostedSubmit.Code, wHostedSubmit.Body.String(), submittedHostedInput)
	}

	// 6. Credentials must never appear in structured logs.
	for _, entry := range logs.All() {
		raw, _ := json.Marshal(entry.ContextMap())
		if strings.Contains(entry.Message, secretDirectSession) || strings.Contains(string(raw), secretDirectSession) ||
			strings.Contains(entry.Message, secretHostedSession) || strings.Contains(string(raw), secretHostedSession) {
			t.Fatalf("sensitive session leaked into log entry: %+v", entry)
		}
	}
}

func TestDirectAuthorizeSessionParsing(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	var forwarded []string
	admin := orderhttp.NewAdminHandler(
		struct{ orderhttp.OrderQuery }{},
		struct{ orderhttp.UserDirectory }{},
		struct{ orderhttp.CouponLookup }{},
		struct{ orderhttp.PromotionLookup }{},
		struct{ orderhttp.PaymentDirectory }{},
		struct {
			orderhttp.PaymentChannelDirectory
		}{},
		struct{ orderhttp.AccountingPolicy }{},
		nil, nil, nil, nil, nil, nil,
	)
	admin.SetDeliveryAssist(orderhttp.AdminOrderDeliveryAssist{
		AuthorizeDirect: func(_ context.Context, _ string, session string) error {
			forwarded = append(forwarded, session)
			return nil
		},
	})

	router := gin.New()
	group := router.Group("/api/v1/admin", func(c *gin.Context) {
		c.Set("admin_id", uint(42))
		c.Next()
	})
	orderhttp.RegisterAdminRoutes(group, admin)

	postSession := func(rawBody string) (int, string) {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "/api/v1/admin/order-delivery/DJ-DIRECT-1/direct-authorize", strings.NewReader(rawBody))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Accept-Language", "zh-CN")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var resp struct {
			StatusCode int    `json:"status_code"`
			Msg        string `json:"msg"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("invalid json response: %s (err=%v)", w.Body.String(), err)
		}
		return resp.StatusCode, resp.Msg
	}

	makeBody := func(session string) string {
		b, err := json.Marshal(struct {
			Session string `json:"session"`
		}{Session: session})
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		return string(b)
	}

	acceptedCases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "json with 3-part jwt sessionToken",
			input: `{"sessionToken":"eyJheader.payload.sig","accessToken":"eyJaccess.a.b"}`,
			want:  "eyJheader.payload.sig",
		},
		{
			name:  "json with snake_case session_token",
			input: `{"session_token":"eyJsnake.payload.sig"}`,
			want:  "eyJsnake.payload.sig",
		},
		{
			name:  "cookie header containing __Secure-next-auth.session-token",
			input: `cf_clearance=abc; __Secure-next-auth.session-token="eyJcookie.payload.sig"; _puid=1`,
			want:  "eyJcookie.payload.sig",
		},
		{
			name:  "quote-wrapped opaque token",
			input: `"opaque-session-token-123"`,
			want:  "opaque-session-token-123",
		},
		{
			name:  "large session json exceeding old 16k/32k limits",
			input: `{"sessionToken":"large-json-token","padding":"` + strings.Repeat("x", 40<<10) + `"}`,
			want:  "large-json-token",
		},
	}

	for _, tc := range acceptedCases {
		t.Run(tc.name, func(t *testing.T) {
			before := len(forwarded)
			code, msg := postSession(makeBody(tc.input))
			if code != 0 {
				t.Fatalf("expected status_code=0, got %d (msg=%q)", code, msg)
			}
			if len(forwarded) != before+1 || forwarded[len(forwarded)-1] != tc.want {
				t.Fatalf("forwarded=%v, want last=%q", forwarded, tc.want)
			}
		})
	}

	rejectedCases := []struct {
		name        string
		rawBody     string
		wantContain string
	}{
		{
			name:        "json with only accessToken reports missing sessionToken",
			rawBody:     makeBody(`{"user":{"email":"u@example.com"},"accessToken":"eyJaccess.payload.sig"}`),
			wantContain: "sessionToken",
		},
		{
			name:        "bare 3-part jwt access token reports missing sessionToken",
			rawBody:     makeBody("eyJaccess.payload.sig"),
			wantContain: "sessionToken",
		},
		{
			name:        "truncated malformed json rejected as invalid",
			rawBody:     makeBody(`{"sessionToken":"truncated`),
			wantContain: "Session",
		},
		{
			name:        "oversized payload over 256 KiB rejected as too large",
			rawBody:     makeBody(`{"sessionToken":"tok","pad":"` + strings.Repeat("a", 260<<10) + `"}`),
			wantContain: "过大",
		},
	}

	for _, tc := range rejectedCases {
		t.Run(tc.name, func(t *testing.T) {
			before := len(forwarded)
			code, msg := postSession(tc.rawBody)
			if code != 400 {
				t.Fatalf("expected status_code=400, got %d (msg=%q)", code, msg)
			}
			if !strings.Contains(msg, tc.wantContain) {
				t.Fatalf("expected msg %q to contain %q", msg, tc.wantContain)
			}
			if len(forwarded) != before {
				t.Fatalf("rejected input must not reach authorizer")
			}
		})
	}
}
