package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// Never use a socket, including in error and redirect tests.
type testReadTransport func(*http.Request) (*http.Response, error)

func (fn testReadTransport) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func offlineReader(t *testing.T, transport testReadTransport) *reader {
	t.Helper()
	r, err := NewReader(signTestAPIKey, signTestSecret)
	if err != nil {
		t.Fatal(err)
	}
	client := r.(*reader)
	client.http.Transport = transport
	return client
}

func readResponse(status int, raw string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(raw))}
}

func readFixture(t *testing.T, action, input, data string) *reader {
	t.Helper()
	count := 0
	t.Cleanup(func() {
		if count != 1 {
			t.Errorf("%s issued %d requests, want exactly one", action, count)
		}
	})
	return offlineReader(t, func(req *http.Request) (*http.Response, error) {
		count++
		path := "/api/open/v1/" + action
		if req.URL.String() != "https://orbitcard.cc"+path || req.Method != http.MethodPost || req.GetBody != nil ||
			req.Header.Get("Cache-Control") != "no-store" || req.Header.Get("Content-Type") != "application/json" ||
			req.Header.Get("X-API-Key") != signTestAPIKey || req.Header.Values("Idempotency-Key") != nil {
			t.Fatalf("unexpected %s target, method or headers", action)
		}
		if deadline, ok := req.Context().Deadline(); !ok || time.Until(deadline) > 15*time.Second {
			t.Fatal("missing request timeout")
		}
		body, err := io.ReadAll(req.Body)
		req.Body.Close()
		if err != nil || string(body) != input {
			t.Fatalf("unexpected %s input", action)
		}
		ts, err := strconv.ParseInt(req.Header.Get("X-Timestamp"), 10, 64)
		if err != nil {
			t.Fatal("invalid timestamp")
		}
		want, err := signAt(signTestAPIKey, signTestSecret, "orbitcard.cc", path, body, "", ts, req.Header.Get("X-Nonce"))
		if err != nil || want.Signature != req.Header.Get("X-Signature") {
			t.Fatal("request did not match signed bytes")
		}
		return readResponse(200, `{"code":0,"future_field":"private-marker","data":`+data+"}"), nil
	})
}

func assertSafeRead(t *testing.T, value any) {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal("failed to marshal read model")
	}
	output := string(b) + fmt.Sprintf("%+v %#v", value, value)
	for _, s := range []string{"private-marker", "9876543210987654", signTestSecret, signTestAPIKey} {
		if strings.Contains(output, s) {
			t.Fatal("reader exposed private fields")
		}
	}
}

func TestReaderCatalog(t *testing.T) {
	ctx := context.Background()
	r := readFixture(t, "getSubscriptionPlans", `{"service_code":"all"}`, `{
		"enabled":true,"tier_id":1,"tier_name":"VIP1","plans":[
		  {"type":"promo-v2","name":"Plus","service_fee":"0.00","fee_configured":true},
		  {"type":"grok-x","name":"Grok","category":"subscription","service_code":"grok","service_fee":"0.15","fee_configured":true},
		  {"type":"team","name":"Team","requires_seat_quantity":true,"seat_configuration":"0-1"},
		  {"type":"next","name":"Future","category":"credits","service_code":"future","private":"private-marker"}
		]}`)
	p, err := r.Plans(ctx)
	if err != nil || !p.Enabled || p.TierID != 1 || p.TierName != "VIP1" || len(p.Plans) != 4 ||
		p.Plans[0].ServiceCode != "chatgpt" || p.Plans[0].Type != "promo-v2" || p.Plans[0].Category != "" ||
		!p.Plans[0].FeeConfigured || p.Plans[0].ServiceFee.String() != "0.00" ||
		p.Plans[1].ServiceCode != "grok" || p.Plans[1].ServiceFee.String() != "0.15" ||
		!p.Plans[2].RequiresSeatQuantity || p.Plans[2].SeatConfiguration != "0-1" ||
		p.Plans[3].ServiceCode != "future" || p.Plans[3].ServiceFee != nil || p.Plans[3].FeeConfigured {
		t.Fatal("plan identity, configuration or omission changed")
	}
	assertSafeRead(t, p)
	r = readFixture(t, "getSubscriptionPaymentRegions", `{"plan_type":"promo-v2"}`, `{
		"plan_type":"promo-v2","payment_regions":[{"code":"PH","default":true,"amount":"private-marker"},{"code":"US"},{"code":"PH"}]}`)
	regions, err := r.Regions(ctx, "promo-v2")
	if err != nil || len(regions) != 2 || regions[0].Code != "PH" || !regions[0].Default || regions[1].Code != "US" {
		t.Fatal("unexpected regions")
	}
	assertSafeRead(t, regions)
	r = readFixture(t, "getSubscriptionPlans", `{"service_code":"all"}`, `{"enabled":false,"plans":[]}`)
	if disabled, err := r.Plans(ctx); err != nil || disabled.Enabled || disabled.Plans == nil {
		t.Fatal("explicitly disabled catalog is valid")
	}
}

func TestCatalogQuotesPreserveOnlyExplicitAmounts(t *testing.T) {
	r := readFixture(t, "getSubscriptionPaymentRegions", `{"plan_type":"p"}`, `{"plan_type":"p","payment_regions":[
 {"code":"PH","default":true,"payment":{"amount":14.99,"currency":"USD"}},
 {"code":"JP","payment":{"amount":0,"currency":"JPY"}},
 {"code":"GB","amount":"20","quoted_amount":"private-marker","currency":"USD"},
 {"code":"US","payment":{"amount":25}},{"code":"DE","payment":{"amount":"invalid","currency":"EUR"}}]}`)
	rows, err := r.Regions(t.Context(), "p")
	if err != nil || len(rows) != 5 || rows[0].QuotedAmount != "14.99" || rows[0].QuotedCurrency != "USD" || rows[1].QuotedAmount != "0" || rows[1].QuotedCurrency != "JPY" {
		t.Fatalf("regions: %v %+v", err, rows)
	}
	for _, row := range rows[2:] {
		if row.QuotedAmount != "" || row.QuotedCurrency != "" {
			t.Fatal("ambiguous or incomplete quote", row)
		}
	}
	assertSafeRead(t, rows)
	r = readFixture(t, "getProductCode", "{}", `{"list":[{"product_code":"CARD-A","currency":"USDT","open_card_fee":"1.12345678","recharge_fee":"0.00000000"},{"product_code":"CARD-B","min_initial_amount":"9.99","total_fee_amount":"1.00"}]}`)
	cards, err := r.Products(t.Context())
	if err != nil || len(cards) != 2 || cards[0].Currency != "USDT" || cards[0].OpenCardFee == nil || cards[0].OpenCardFee.String() != "1.12345678" || cards[0].RechargeFee == nil || cards[0].RechargeFee.String() != "0.00000000" || cards[1].OpenCardFee != nil || cards[1].RechargeFee != nil {
		t.Fatal("product fee omission/zero lost", err)
	}
}

func TestReaderAccountAndCards(t *testing.T) {
	ctx := context.Background()
	r := readFixture(t, "getAccountBalance", "{}", `{"available_balance":"12345678901234567.19999999","frozen_balance":"0.20",
		"total_balance":"12345678901234567.39999999","pending_deposit_amount":"1.00","estimated_card_balance":"2.00","updated_at":"2026-09-01T12:00:00Z"}`)
	b, err := r.Balance(ctx)
	if err != nil || b.AvailableBalance.String() != "12345678901234567.19999999" || b.FrozenBalance.String() != "0.20" ||
		b.PendingDepositAmount.String() != "1.00" || b.EstimatedCardBalance.String() != "2.00" {
		t.Fatal("balance lost precision")
	}
	r = readFixture(t, "getProductCode", "{}", `{"list":[{"product_code":"DEMO","card_type":"prepaid","network":"demo","issuing_area":"US",
		"remaining_open_card_num":0,"open_card_inventory_mode":"fixed","min_initial_amount":"5.00","min_retained_balance":"1.00"},{"product_code":"MISSING"}]}`)
	products, err := r.Products(ctx)
	if err != nil || len(products) != 2 || products[0].ProductCode != "DEMO" || products[0].RemainingOpenCardNum == nil ||
		*products[0].RemainingOpenCardNum != 0 || products[0].MinInitialAmount.String() != "5.00" || products[0].MinRetainedBalance.String() != "1.00" ||
		products[1].RemainingOpenCardNum != nil || products[1].MinRetainedBalance != nil {
		t.Fatal("inventory or limits were fabricated")
	}
	const card = `{"card_id":7,"product_code":"DEMO","status":"ACTIVE","masked_card_number":"123456******0007",
		"balance":"5.00","card_number":"9876543210987654","expire":"private-marker","cvv":"private-marker"}`
	r = readFixture(t, "getCardList", `{"page":2,"page_size":20}`, `{"list":[`+card+`],"page":2,"page_size":20,"total":21}`)
	cards, err := r.Cards(ctx, 2)
	if err != nil || len(cards) != 1 || cards[0].LastFour != "0007" || cards[0].ProductCode != "DEMO" || cards[0].Balance.String() != "5.00" {
		t.Fatal("invalid card list")
	}
	assertSafeRead(t, cards)
	r = readFixture(t, "cardDetail", `{"card_id":7}`, card)
	one, err := r.Card(ctx, 7)
	if err != nil || one.CardID != 7 || one.LastFour != "0007" || one.Status != "ACTIVE" {
		t.Fatal("invalid card detail")
	}
	assertSafeRead(t, one)
}

func TestReaderLedger(t *testing.T) {
	ctx := context.Background()
	r := readFixture(t, "cardTransaction", `{"card_id":7,"page":1,"page_size":20}`, `{"list":[{
		"card_id":7,"transaction_id":9007199254740993,"transaction_type":"Settlement","status":"success",
		"authorization_amount":"20.00","authorization_currency":"USD","settlement_amount":"19.99","settlement_currency":"USD",
		"merchant":"private-marker","card_number":"9876543210987654"}]}`)
	tx, err := r.Transactions(ctx, 7, 1)
	if err != nil || len(tx) != 1 || tx[0].TransactionID != "9007199254740993" || tx[0].TransactionType != "Settlement" ||
		tx[0].AuthorizationAmount.String() != "20.00" || tx[0].SettlementAmount.String() != "19.99" {
		t.Fatal("authorization and settlement must remain distinct")
	}
	assertSafeRead(t, tx)
	for _, kind := range []string{"refund", "recharge"} {
		r = readFixture(t, "getCardFlow", `{"card_id":7,"type":"`+kind+`","page":1,"page_size":20}`, `{"card_id":7,"type":"`+kind+`",
			"list":[{"order_no":"DEMO-7","amount":"3.00","fee_amount":"0.00","status":"success"}],"page":1,"page_size":20,"total":1}`)
		flows, err := r.Flows(ctx, 7, kind, 1)
		if err != nil || len(flows) != 1 || flows[0].OrderNo != "DEMO-7" || flows[0].Amount.String() != "3.00" || flows[0].FeeAmount.String() != "0.00" {
			t.Fatal("unexpected flow")
		}
	}
}

func TestReaderOrdersAndScopedVerification(t *testing.T) {
	ctx := context.Background()
	const order = `{"task_no":"SUB-7","client_order_no":"SHOP-7","service_code":"grok","plan_type":"grok-x","payment_region":"US",
		"currency":"USDT","service_fee":"0.15","fee_status":"charge_pending","status":"succeeded",
		"query_source":"upstream","subscription_succeeded":true,"targetEmail":"private-marker","session":{"token":"private-marker"}}`
	r := readFixture(t, "getSubscriptionList", `{"service_code":"all","page":1,"page_size":20}`, `{"items":[`+order+`,
		{"task_no":"SUB-8","plan_type":"legacy","status":"running","stage":"awaiting_captcha","captcha":{"url":"private-marker"}}],
		"page":1,"page_size":20,"total":2}`)
	rows, err := r.Orders(ctx, 1)
	if err != nil || len(rows) != 2 || rows[0].ServiceCode != "grok" || rows[0].FeeStatus != domain.FeeChargePending ||
		rows[1].ServiceCode != "chatgpt" || rows[1].Region != "" || rows[1].Stage != "awaiting_captcha" {
		t.Fatal("invalid order summary")
	}
	assertSafeRead(t, rows)
	ref := rows[0].SubscriptionRef
	r = readFixture(t, "getSubscription", `{"task_no":"SUB-7"}`, order)
	result, err := r.Verify(ctx, ref)
	if err != nil || result.Outcome != domain.Succeeded || result.SubscriptionRef != ref {
		t.Fatal("valid verification rejected")
	}
	assertSafeRead(t, result)
	r = readFixture(t, "getSubscription", `{"client_order_no":"SHOP-7"}`, order)
	ref.TaskNo = ""
	if _, err := r.Verify(ctx, ref); err != nil {
		t.Fatal("single client reference rejected")
	}
	r = readFixture(t, "getSubscription", `{"task_no":"SUB-7"}`, order)
	ref.TaskNo = "SUB-7"
	ref.ClientOrderNo = "DIFFERENT"
	if _, err := r.Verify(ctx, ref); !errors.Is(err, domain.ErrEvidenceMismatch) {
		t.Fatal("order ownership mismatch accepted")
	}
}

func TestReaderRejectsUntrustedInputBeforeTransport(t *testing.T) {
	for _, value := range []string{"", " ", "private-marker\r\nBad: header"} {
		if r, err := NewReader(value, signTestSecret); r != nil || err == nil {
			t.Fatal("unsafe key accepted")
		}
		if r, err := NewReader(signTestAPIKey, value); r != nil || err == nil {
			t.Fatal("unsafe secret accepted")
		}
	}
	r := offlineReader(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid read reached the transport")
		return nil, nil
	})
	assertSafeRead(t, r)
	if slog.AnyValue(r).Resolve().String() != "[redacted]" {
		t.Fatal("reader credentials exposed in structured logs")
	}
	ctx := context.Background()
	if _, err := r.Regions(ctx, "x?proxy=1"); err == nil {
		t.Fatal("invalid plan accepted")
	}
	if _, err := r.Cards(ctx, 0); err == nil {
		t.Fatal("zero page accepted")
	}
	if _, err := r.Card(ctx, 0); err == nil {
		t.Fatal("zero card ID accepted")
	}
	if _, err := r.Transactions(ctx, -1, 1); err == nil {
		t.Fatal("unscoped transactions accepted")
	}
	if _, err := r.Flows(ctx, 7, "all", 1); err == nil {
		t.Fatal("unknown flow accepted")
	}
	if _, err := r.Orders(ctx, 101); err == nil {
		t.Fatal("unbounded page accepted")
	}
	if _, err := r.Verify(ctx, domain.SubscriptionRef{}); err == nil {
		t.Fatal("empty verification identity accepted")
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Verify(cancelled, domain.SubscriptionRef{TaskNo: "SUB-7"}); err == nil {
		t.Fatal("cancelled verification accepted")
	}
	for _, action := range []string{"createCard", "rechargeCard", "freezeCard", "refundCard", "deleteCard", "createSubscription",
		"assistants/gpt/session", "cardDetail?reveal_sensitive=true", "getSubscriptionCatalog", "https://example.invalid"} {
		if err := r.read(ctx, action, readInput{}, nil); err == nil {
			t.Fatal("disallowed operation accepted")
		}
	}
}

func TestReaderRejectsUnsafeOrIncompleteData(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct{ action, data string }{
		{"plans", `{"plans":[]}`},
		{"plans", `{"enabled":true,"plans":null}`},
		{"plans", `{"enabled":true,"plans":[{"name":"A","type":"a","service_code":"grok"},{"name":"B","type":"a"}]}`},
		{"plans", `{"enabled":true,"plans":[{"name":"A","type":"a","service_code":null}]}`},
		{"plans", `{"enabled":true,"plans":[{"name":"A","type":"a","fee_configured":true}]}`},
		{"plans", `{"enabled":true,"plans":[{"name":"Team","type":"a","seat_configuration":"100-101","requires_seat_quantity":true}]}`},
		{"regions", `{"plan_type":"other","payment_regions":[]}`},
		{"regions", `{"plan_type":"a","payment_regions":[{"code":"us"}]}`},
		{"balance", `{"total_balance":"10.00"}`},
		{"products", `{"list":[{"product_code":"A","min_initial_amount":1.0}]}`},
		{"cards", `{"page":2,"list":[]}`},
		{"cards", `{"page":1,"total":7,"list":[]}`},
		{"cards", `{"list":[{"card_id":7,"status":"ACTIVE","last_four":"9876543210987654"}]}`},
		{"cards", `{"list":[{"card_id":7,"status":"ACTIVE"},{"card_id":7,"status":"ACTIVE"}]}`},
		{"card", `{"card_id":8,"status":"ACTIVE"}`},
		{"transactions", `{"list":[{"card_id":8,"transaction_id":"a","transaction_type":"Refund","status":"success"}]}`},
		{"flows", `{"card_id":7,"type":"refund","list":[]}`},
		{"orders", `{"items":[{"task_no":"SUB-7","plan_type":"p","status":"running","service_fee":"10.00","currency":"USD"}]}`},
	} {
		t.Run(tc.action, func(t *testing.T) {
			r := offlineReader(t, func(*http.Request) (*http.Response, error) {
				return readResponse(200, `{"code":0,"data":`+tc.data+"}"), nil
			})
			var err error
			switch tc.action {
			case "plans":
				_, err = r.Plans(ctx)
			case "regions":
				_, err = r.Regions(ctx, "a")
			case "balance":
				_, err = r.Balance(ctx)
			case "products":
				_, err = r.Products(ctx)
			case "cards":
				_, err = r.Cards(ctx, 1)
			case "card":
				_, err = r.Card(ctx, 7)
			case "transactions":
				_, err = r.Transactions(ctx, 7, 1)
			case "flows":
				_, err = r.Flows(ctx, 7, "recharge", 1)
			case "orders":
				_, err = r.Orders(ctx, 1)
			}
			var api *APIError
			if !errors.As(err, &api) || api.Kind != "protocol" {
				t.Fatal("unsafe response accepted")
			}
			assertSafeRead(t, err)
		})
	}
}

func TestReaderTransportIsolation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		status     int
		body, kind string
	}{
		{"redirect", 307, `{"code":0,"data":{"enabled":true,"plans":[]}}`, "protocol"},
		{"foreign-redirect", 302, "private-marker", "protocol"},
		{"exception", 0, "", "unavailable"},
		{"unauthorized", 403, `{"code":59007,"msg":"private-marker"}`, "permission"},
		{"rate", 429, `{"code":11000,"msg":"private-marker"}`, "rate_limited"},
		{"oversize", 200, `{"code":0,"data":{"enabled":true,"plans":[]}}` + strings.Repeat(" ", maxResponseBytes), "protocol"},
		{"missing-code", 200, `{"data":{"enabled":true,"plans":[]}}`, "protocol"},
		{"wrong-status", 201, `{"code":0,"data":{"enabled":true,"plans":[]}}`, "protocol"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			count := 0
			r := offlineReader(t, func(*http.Request) (*http.Response, error) {
				count++
				if count > 1 {
					t.Fatal("unexpected redirect or retry")
				}
				if tc.status == 0 {
					return nil, errors.New("private-marker")
				}
				resp := readResponse(tc.status, tc.body)
				resp.Header.Set("Retry-After", "7")
				if tc.status == 307 {
					resp.Header.Set("Location", "/other")
				}
				if tc.status == 302 {
					resp.Header.Set("Location", "https://foreign.invalid/")
				}
				return resp, nil
			})
			_, err := r.Plans(context.Background())
			var api *APIError
			if count != 1 || !errors.As(err, &api) || api.Kind != tc.kind || (tc.status == 429 && api.RetryAfter != 7*time.Second) {
				t.Fatal("unexpected error classification or extra request")
			}
			assertSafeRead(t, err)
		})
	}
}
