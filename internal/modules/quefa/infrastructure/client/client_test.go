package client

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func TestOrderEvidenceFields(t *testing.T) {
	raw := `{"order_id":"id","currency":"CNY","purpose":"subscription","payment_scope":"retail","quantity":1,"sale_amount":"123.00","supply_amount":"123.00","merchant_margin":"0.00","paid_at":null,"expires_at":"2026-12-23T11:35:01Z"}`
	snap, err := parseOrderSnapshot([]byte(raw))
	if err != nil || snap.InvalidEvidence || snap.Quantity != 1 || snap.Purpose != "subscription" || snap.PaymentScope != "retail" ||
		snap.PaidAt != nil || snap.ExpiresAt == nil || snap.SupplyAmount == nil || snap.MerchantMargin == nil || !snap.MerchantMargin.IsZero() {
		t.Fatalf("parsed snapshot: %+v err=%v", snap, err)
	}
	for _, change := range []string{`"paid_amount":"123.001"`, `"paid_amount":"invalid"`, `"payment_scope":null`, `"paid_at":"bad"`} {
		snap, err = parseOrderSnapshot([]byte(strings.TrimSuffix(raw, "}") + "," + change + "}"))
		if err != nil || !snap.InvalidEvidence {
			t.Fatalf("accepted malformed evidence %s", change)
		}
	}
}

func TestRefundOrderDetailRejectsMalformedOptionalAmounts(t *testing.T) {
	const base = `{"order_id":"QF1","merchant_order_no":"M1","settlement_currency":"CNY","payment_status":"refunded","sale_amount":"627.00"`
	snap, err := parseOrderSnapshot([]byte(base + "}"))
	if err != nil || snap.InvalidRefundEvidence || snap.Currency != "CNY" || snap.PaymentStatus != "refunded" || snap.RefundedAmount != nil {
		t.Fatalf("explicit full refund without receipt: %+v err=%v", snap, err)
	}
	for _, extra := range []string{
		`"refunded_amount":"invalid"`, `"refunded_amount":"626.999"`, `"price_adjustment_amount":"bad"`,
		`"paid_amount":"bad"`, `"pay_amount":"bad"`, `"currency":"USD"`, `"payment_scope":null`,
	} {
		snap, err = parseOrderSnapshot([]byte(base + "," + extra + "}"))
		if err != nil || !snap.InvalidRefundEvidence {
			t.Fatalf("accepted malformed refund evidence %s", extra)
		}
	}
}

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newMockResponse(status int, body string, headers map[string]string) *http.Response {
	h := make(http.Header)
	h.Set("Content-Type", "application/json")
	for k, v := range headers {
		h.Set(k, v)
	}
	return &http.Response{
		StatusCode: status,
		Header:     h,
		Body:       io.NopCloser(bytes.NewBufferString(body)),
	}
}

func TestBuildCanonicalStringAndHMACSignature(t *testing.T) {
	body := []byte(`{"merchant_order_no":"SHOP-1","product_code":"plus_1m","quantity":1}`)
	q := url.Values{"b": {"2"}, "a": {"1 2"}}
	canonicalQuery := CanonicalQuery(q)
	if canonicalQuery != "a=1%202&b=2" {
		t.Fatalf("unexpected canonical query: %q", canonicalQuery)
	}

	canonical := BuildCanonicalString("post", "/v1/orders", canonicalQuery, "1700000000", "nonce-1", "key-1", "idem-1", body)
	lines := strings.Split(canonical, "\n")
	if len(lines) != 8 {
		t.Fatalf("expected 8 canonical lines, got %d", len(lines))
	}
	if lines[0] != "POST" || lines[1] != "/v1/orders" || lines[2] != "a=1%202&b=2" || lines[3] != "1700000000" || lines[4] != "nonce-1" || lines[5] != "key-1" || lines[6] != "idem-1" {
		t.Fatalf("unexpected canonical lines: %#v", lines)
	}
	sig := SignRequest("super-secret", canonical)
	if len(sig) != 64 || sig != strings.ToLower(sig) {
		t.Fatalf("expected 64-char lowercase hex signature, got %q", sig)
	}
}

func TestVerifyWebhookSignature(t *testing.T) {
	secret := "whsec_test_123"
	raw := []byte(`{"event_id":"evt_1","event_type":"order.paid","order_id":"qf_1"}`)
	now := time.Unix(1700000000, 0)
	ts := strconv.FormatInt(now.Unix(), 10)

	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(raw)
	validSig := hex.EncodeToString(mac.Sum(nil))

	if err := VerifyWebhookSignature(secret, ts, raw, validSig, now.Add(2*time.Minute), 5*time.Minute); err != nil {
		t.Fatalf("expected valid webhook signature, got %v", err)
	}
	if err := VerifyWebhookSignature(secret, ts, raw, "sha256="+validSig, now, 5*time.Minute); err != nil {
		t.Fatalf("expected valid sha256= prefixed webhook signature, got %v", err)
	}
	if err := VerifyWebhookSignature(secret, ts, raw, validSig, now.Add(10*time.Minute), 5*time.Minute); err != ErrWebhookTimestampInvalid {
		t.Fatalf("expected ErrWebhookTimestampInvalid, got %v", err)
	}
	if err := VerifyWebhookSignature(secret, ts, raw, strings.Repeat("0", 64), now, 5*time.Minute); err != ErrWebhookSignatureInvalid {
		t.Fatalf("expected ErrWebhookSignatureInvalid, got %v", err)
	}
}

func TestClientSignsHeadersAndParsesPollHints(t *testing.T) {
	secret := "client_secret_xyz"
	var seenHeaders http.Header
	var seenBody []byte

	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			seenHeaders = r.Header.Clone()
			seenBody, _ = io.ReadAll(r.Body)
			return newMockResponse(
				http.StatusAccepted,
				`{"order_id":"qf_ord_9","merchant_order_no":"ORD-9","status":"pending","pay_url":"https://pay.myshop.com/p/9","currency":"CNY"}`,
				map[string]string{
					"X-Poll-After":          "15",
					"X-RateLimit-Remaining": "42",
				},
			), nil
		}),
	}

	c, err := NewForTest("https://tibo.ink", "partner_1", "key_1", secret, httpClient)
	if err != nil {
		t.Fatalf("NewForTest failed: %v", err)
	}

	snap, err := c.CreateOrder(context.Background(), quefacontract.CreateOrderRequest{
		MerchantOrderNo: "ORD-9",
		ProductCode:     "plus_1m",
		Quantity:        1,
		SaleAmount:      "135.00",
		CollectionMode:  "platform_collect",
		DeliveryMode:    "auto_recharge",
	}, "idem-ord-9")
	if err != nil {
		t.Fatalf("CreateOrder failed: %v", err)
	}
	if !snap.AcceptedAsync || snap.OrderID != "qf_ord_9" || snap.Hints.PollAfter != 15*time.Second || snap.Hints.RateLimitRemaining != 42 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	canonical := BuildCanonicalString(
		http.MethodPost,
		"/v1/orders",
		"",
		seenHeaders.Get("X-Timestamp"),
		seenHeaders.Get("X-Nonce"),
		seenHeaders.Get("X-Key-Id"),
		seenHeaders.Get("Idempotency-Key"),
		seenBody,
	)
	if SignRequest(secret, canonical) != seenHeaders.Get("X-Signature") {
		t.Fatalf("signature header did not match expected HMAC")
	}
}

func TestClientClassifies409And429AndBlocksRedirect(t *testing.T) {
	httpClient := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/v1/orders":
				return newMockResponse(http.StatusConflict, `{"code":"idempotency_in_progress"}`, nil), nil
			case "/v1/products":
				return newMockResponse(http.StatusTooManyRequests, `{"code":"rate_limited"}`, map[string]string{"Retry-After": "30"}), nil
			default:
				return newMockResponse(http.StatusFound, ``, map[string]string{"Location": "https://evil.example/steal"}), nil
			}
		}),
	}
	c, err := NewForTest("https://tibo.ink", "p1", "k1", "s1", httpClient)
	if err != nil {
		t.Fatalf("NewForTest failed: %v", err)
	}

	if _, err := c.CreateOrder(context.Background(), quefacontract.CreateOrderRequest{MerchantOrderNo: "M1"}, "idem-1"); !quefacontract.IsAPIErrorCategory(err, "idempotency_in_progress") {
		t.Fatalf("expected idempotency_in_progress error, got %v", err)
	}
	if _, hints, err := c.GetProducts(context.Background()); !quefacontract.IsAPIErrorCategory(err, "rate_limited") || hints.RetryAfter != 30*time.Second {
		t.Fatalf("expected rate_limited with 30s Retry-After, got err=%v hints=%+v", err, hints)
	}
	if _, err := c.GetOrder(context.Background(), "ord_redir"); !quefacontract.IsAPIErrorCategory(err, "redirect_blocked") {
		t.Fatalf("expected redirect_blocked, got %v", err)
	}
}

func TestOfficialQuefaSigningVectorsAndWebhookFormat(t *testing.T) {
	secret := "tibo_demo_secret_never_use_in_production"
	keyID := "key_demo_01"
	chineseBody := []byte(`{"merchant_order_no":"DEMO-中文-001","product_code":"chatgpt_plus_cdk_1m","quantity":1,"sale_amount":"135.00","collection_mode":"platform_collect","delivery_mode":"auto_recharge"}`)

	// Vector 1: Chinese JSON body POST
	c1 := BuildCanonicalString("POST", "/v1/orders", "", "1790323200", "demo-nonce-0001", keyID, "demo-order-0001", chineseBody)
	if got := SignRequest(secret, c1); got != "82844463eb516b0891b81956465ee7e4c240e5fec403da12f0c4ea5e5d7cd1e0" {
		t.Fatalf("vector 1 mismatch: got %s", got)
	}

	// Vector 2: GET with UTF-8 query params and empty body
	q := url.Values{}
	q.Set("search", "测试")
	q.Set("limit", "20")
	q.Set("payment_status", "paid")
	c2 := BuildCanonicalString("GET", "/v1/orders", CanonicalQuery(q), "1790323260", "demo-nonce-0002", keyID, "", nil)
	if got := SignRequest(secret, c2); got != "9913c8b36f8354f1a15d6c8a875fa9f45b846a1ea33b054212d30c9e30dd3496" {
		t.Fatalf("vector 2 mismatch: got %s", got)
	}

	// Vector 3: Retransmission with same idempotency key and updated timestamp/nonce
	c3 := BuildCanonicalString("POST", "/v1/orders", "", "1790323320", "demo-nonce-0003", keyID, "demo-order-0001", chineseBody)
	if got := SignRequest(secret, c3); got != "4688e31de9214846fc167d1756a863d83837238ebdc4f394b39e84a6bdb6f207" {
		t.Fatalf("vector 3 mismatch: got %s", got)
	}

	// Official Webhook signature format: t=<timestamp>,v1=<hex>
	whSecret := "whsec_official_test"
	whTS := "1790323200"
	whBody := []byte(`{"event_id":"evt_1","event":"order.paid","data":{"order_id":"QF0001"}}`)
	expectedHex := SignRequest(whSecret, whTS+"."+string(whBody))
	now := time.Unix(1790323210, 0)
	if err := VerifyWebhookSignature(whSecret, whTS, whBody, "t="+whTS+",v1="+expectedHex, now, 5*time.Minute); err != nil {
		t.Fatalf("official t=,v1= webhook signature failed: %v", err)
	}
	if err := VerifyWebhookSignature(whSecret, whTS, whBody, "t=1790323201,v1="+expectedHex, now, 5*time.Minute); err == nil {
		t.Fatalf("expected error when t= disagrees with X-Quefa-Timestamp")
	}
}

func TestClientPaymentCodeAndOpenAPIOrderSnapshot(t *testing.T) {
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/v1/orders/QF0001/payment-code":
				body, _ := io.ReadAll(r.Body)
				if string(body) != "{}" {
					t.Fatalf("expected empty JSON object body {}, got %q", string(body))
				}
				return newMockResponse(http.StatusOK, `{"data":{"order_id":"QF0001","merchant_order_no":"M1","amount":"135.00","currency":"CNY","payment_status":"pending","payment_code_type":"alipay_precreate","payment_code":"https://qr.alipay.com/bax123","qr_image_data_url":"data:image/png;base64,AAAA"}}`, nil), nil
			case "/v1/orders/QF0001":
				return newMockResponse(http.StatusOK, `{"data":{"order_id":"QF0001","merchant_order_no":"M1","product_code":"chatgpt_plus_cdk_1m","payment_status":"paid","fulfillment_status":"running","fulfillment_message":"处理中","fulfillment_next_action":"wait","qr_payload":"https://tibo.ink/pay/QF0001","auto_recharge":{"status":"submitted","redemption_id":"ful_99"}}}`, nil), nil
			default:
				return newMockResponse(http.StatusNotFound, `{"error":{"code":"not_found"}}`, nil), nil
			}
		}),
	}
	c, err := NewForTest("https://tibo.ink", "pt_1", "key_1", "sec_1", httpClient)
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	pc, err := c.CreateOrderPaymentCode(context.Background(), "QF0001", "idem-pc-1")
	if err != nil {
		t.Fatalf("CreateOrderPaymentCode failed: %v", err)
	}
	if pc.PaymentCode != "https://qr.alipay.com/bax123" || pc.PaymentCodeType != "alipay_precreate" {
		t.Fatalf("unexpected payment code snapshot: %+v", pc)
	}
	ord, err := c.GetOrder(context.Background(), "QF0001")
	if err != nil {
		t.Fatalf("GetOrder failed: %v", err)
	}
	if ord.PaymentStatus != "paid" || ord.FulfillmentStatus != "running" || ord.Status != "running" || ord.LatestRedemptionID != "ful_99" {
		t.Fatalf("unexpected OpenAPI order snapshot: %+v", ord)
	}
}

func TestClientParsesUpgradePriceAdjustmentAndRedemptionCharge(t *testing.T) {
	httpClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case "/v1/orders/QF_UPG_1":
				return newMockResponse(http.StatusOK, `{"data":{"order_id":"QF_UPG_1","merchant_order_no":"M_UPG_1","product_code":"chatgpt_pro_5x_cdk_1m","payment_status":"partially_refunded","fulfillment_status":"succeeded","sale_amount":"666.00","refunded_amount":"42.50","price_adjustment_amount":"42.50","currency":"CNY","poll_stop":true,"auto_recharge":{"status":"submitted","redemption_id":"ful_upg_1"}}}`, nil), nil
			case "/v1/redemptions/ful_upg_1":
				return newMockResponse(http.StatusOK, `{"data":{"redemption_id":"ful_upg_1","order_id":"QF_UPG_1","attempt_no":1,"status":"succeeded","paused":false,"progress_stage":"completed","progress_version":4,"result_code":"completed","result_stage":"upgrade_settled","card_last_four":"4242","charge_amount_minor":8650,"charge_currency":"usd","account_email_masked":"u***r@example.com"}}`, nil), nil
			default:
				return newMockResponse(http.StatusNotFound, `{"error":{"code":"not_found"}}`, nil), nil
			}
		}),
	}
	c, err := NewForTest("https://tibo.ink", "pt_1", "key_1", "sec_1", httpClient)
	if err != nil {
		t.Fatalf("NewForTest: %v", err)
	}
	ord, err := c.GetOrder(context.Background(), "QF_UPG_1")
	if err != nil {
		t.Fatalf("GetOrder failed: %v", err)
	}
	if ord.Status != "succeeded" || ord.PriceAdjustmentAmount == nil || ord.PriceAdjustmentAmount.StringFixed(2) != "42.50" || !ord.PollStop || !ord.Hints.PollStop {
		t.Fatalf("expected succeeded status with 42.50 price_adjustment_amount, got %+v", ord)
	}
	red, err := c.GetRedemption(context.Background(), "ful_upg_1")
	if err != nil {
		t.Fatalf("GetRedemption failed: %v", err)
	}
	if red.ChargeAmountMinor == nil || *red.ChargeAmountMinor != 8650 || red.ChargeCurrency != "USD" || red.CardLastFour != "4242" || red.ResultStage != "upgrade_settled" {
		t.Fatalf("unexpected redemption charge fields: %+v", red)
	}
}

func TestOrderPollHintsCombineHeadersAndBody(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		headers    map[string]string
		stop, set  bool
		after      time.Duration
	}{
		{"meta", `{"data":{"order_id":"A"},"meta":{"poll_stop":false,"poll_after":17}}`, nil, false, true, 17 * time.Second},
		{"top level", `{"order_id":"A","poll_stop":true,"poll_after":50}`, nil, true, true, 50 * time.Second},
		{"header stop", `{"data":{"order_id":"A","poll_stop":false,"poll_after":17}}`, map[string]string{"X-Poll-Stop": "true", "X-Poll-After": "60"}, true, true, 60 * time.Second},
		{"meta stop", `{"data":{"order_id":"A","poll_stop":false},"meta":{"poll_stop":true,"poll_after":55}}`, map[string]string{"X-Poll-Stop": "false", "X-Poll-After": "7"}, true, true, 55 * time.Second},
		{"header continue", `{"order_id":"A"}`, map[string]string{"X-Poll-Stop": "false"}, false, true, 0},
		{"invalid", `{"order_id":"A","poll_stop":null,"poll_after":-5}`, map[string]string{"X-Poll-After": "18446744073709551615"}, false, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := NewForTest("https://tibo.ink", "p", "k", "s", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				return newMockResponse(http.StatusOK, tc.body, tc.headers), nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			snap, err := c.GetOrder(t.Context(), "A")
			if err != nil {
				t.Fatal(err)
			}
			if got := snap.Hints; got.PollStop != tc.stop || got.PollStopSet != tc.set || got.PollAfter != tc.after {
				t.Fatalf("unexpected hints: %+v", got)
			}
		})
	}
}

func TestLookupMergesOnlyMatchedOrderPollHints(t *testing.T) {
	c, err := NewForTest("https://tibo.ink", "p", "k", "s", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return newMockResponse(http.StatusOK, `{"data":[{"order_id":"A","merchant_order_no":"first","poll_stop":true,"poll_after":300},{"order_id":"B","merchant_order_no":"second","poll_stop":false,"poll_after":12}],"meta":{"poll_after":10}}`, nil), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.LookupOrderByMerchantNo(t.Context(), "first")
	if err != nil || !first.Hints.PollStop || first.Hints.PollAfter != 300*time.Second {
		t.Fatalf("first order=%+v err=%v", first, err)
	}
	second, err := c.LookupOrderByMerchantNo(t.Context(), "second")
	if err != nil || second.Hints.PollStop || !second.Hints.PollStopSet || second.Hints.PollAfter != 12*time.Second {
		t.Fatalf("second order=%+v err=%v", second, err)
	}
}

func TestRedemptionPreservesRefundAndPollHints(t *testing.T) {
	c, err := NewForTest("https://tibo.ink", "p", "k", "s", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return newMockResponse(http.StatusOK, `{"data":{"redemption_id":"A","status":"succeeded","payment_status":"refunded","fulfillment_resolution":"refunded","poll_stop":true},"meta":{"poll_after":300}}`, nil), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	for _, create := range []bool{false, true} {
		var snap *quefacontract.RedemptionSnapshot
		if create {
			snap, err = c.CreateRedemption(t.Context(), quefacontract.CreateRedemptionRequest{}, "idem")
		} else {
			snap, err = c.GetRedemption(t.Context(), "A")
		}
		if err != nil || snap.PaymentStatus != "refunded" || snap.FulfillmentResolution != "refunded" || snap.Status != "succeeded" || !snap.Hints.PollStop || snap.Hints.PollAfter != 300*time.Second {
			t.Fatalf("create=%v snapshot=%+v err=%v", create, snap, err)
		}
	}
}

func TestClient429HonorsErrorHintsAndRateLimitReset(t *testing.T) {
	now := time.Unix(1700000000, 0).UTC()
	for _, tc := range []struct {
		name, body  string
		headers     map[string]string
		stop        bool
		retry, poll time.Duration
	}{
		{"error only", `{"error":{"code":"api_poll_too_frequent","retry_after":37,"poll_after":41,"poll_stop":false}}`, nil, false, 37 * time.Second, 41 * time.Second},
		{"stopped", `{"error":{"code":"api_history_poll_too_frequent","retry_after":45,"poll_stop":true}}`, map[string]string{"Retry-After": "10", "X-Poll-Stop": "false"}, true, 45 * time.Second, 0},
		{"http date", `{"retry_after":15}`, map[string]string{"Retry-After": now.Add(time.Minute).Format(http.TimeFormat)}, false, time.Minute, 0},
		{"quota exhausted", `{}`, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": "1700000080", "Retry-After": "7"}, false, 80 * time.Second, 0},
		{"resource only", `{}`, map[string]string{"X-RateLimit-Remaining": "7", "X-RateLimit-Reset": "1700000080", "Retry-After": "7"}, false, 7 * time.Second, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			requests := 0
			c, err := NewForTest("https://tibo.ink", "p", "k", "s", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
				requests++
				return newMockResponse(http.StatusTooManyRequests, tc.body, tc.headers), nil
			})})
			if err != nil {
				t.Fatal(err)
			}
			c.now = func() time.Time { return now }
			_, err = c.GetOrder(t.Context(), "A")
			apiErr, ok := err.(*quefacontract.APIError)
			if !ok || requests != 1 || apiErr.Category != "rate_limited" || apiErr.Hints.PollStop != tc.stop || apiErr.Hints.RetryAfter != tc.retry || apiErr.Hints.PollAfter != tc.poll {
				t.Fatalf("requests=%d, error=%#v", requests, err)
			}
		})
	}
}

func TestRefundedErrorStopsPollingWithoutReturningOrderEvidence(t *testing.T) {
	c, err := NewForTest("https://tibo.ink", "p", "k", "s", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return newMockResponse(http.StatusConflict, `{"error":{"payment_status":"refunded","next_action":"none"}}`, nil), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	snap, err := c.GetOrder(t.Context(), "A")
	if apiErr, ok := err.(*quefacontract.APIError); !ok || !apiErr.Hints.PollStop || snap != nil {
		t.Fatalf("snapshot=%+v err=%#v", snap, err)
	}
}
