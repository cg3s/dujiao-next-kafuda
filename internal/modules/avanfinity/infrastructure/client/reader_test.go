package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
)

const orderID = "47dd624c-077f-4026-aaf2-47abb3f1bcac"
const fixtureOrder = `{"id":"` + orderID + `","plan":"plus","revision":0,"status":"completed","operationStatus":"SUCCEEDED","updatedAt":"2026-12-15T00:00:00Z","payment":{"status":"paid","targetConfirmed":false},"processing":{"active":false,"status":"finished"},"email":"private@example.invalid","cardNumberMasked":"private","invoiceUrl":"private","clientRequestId":"private","verification":{"link":"private"}}`

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func local(t *testing.T, handle http.HandlerFunc) *reader {
	t.Helper()
	upstream := httptest.NewTLSServer(handle)
	t.Cleanup(upstream.Close)
	localClient := upstream.Client()
	testHTTP := *merchantHTTP
	testHTTP.Transport = transport(func(req *http.Request) (*http.Response, error) {
		if req.Method != "GET" || req.URL.Scheme != "https" || req.URL.Host != "www.avanfinity.com" || !strings.HasPrefix(req.URL.Path, "/api/v1/") ||
			req.Header.Get("X-App-Id") != "sample" || req.Header.Get("X-App-Secret") != "private" || req.Header.Get("Cache-Control") != "no-store" || req.Body != nil {
			t.Fatal("unexpected outbound request")
		}
		testReq := req.Clone(req.Context())
		testReq.URL.Host = upstream.Listener.Addr().String()
		return localClient.Transport.RoundTrip(testReq)
	})
	return &reader{http: &testHTTP, appID: "sample", secret: "private"}
}

func TestReadOnlySupplierContract(t *testing.T) {
	fixtures := map[string]string{
		"/gpt-direct/plans":                      `{"version":27,"plans":[{"key":"plus","enabled":true,"currency":"USD","customerServiceFee":"0.100001","expectedAmountMinor":null}],"checkoutCountries":[{"country":"JP","currency":"JPY"}]}`,
		"/products":                              `[{"productCode":"TEST-01","openFee":"1","rechargeRate":"0.0200","minAmount":"1","maxAmount":"100","googleChatgptBlocked":false,"displayBins":["private"]}]`,
		"/gpt-direct/observed-quotes":            `{"list":[{"plan":"plus","country":"JP","currency":"JPY","amountMajor":"2000","amountUsd":"12.123456","observedAt":"2026-11-01T14:15:00+08:00","fxDate":"2026-11-01"}],"statistics":{"note":"private"}}`,
		"/balance":                               `{"balance":"10.000001","totalBalance":"12.000001","riskLockedBalance":"2","retryReservedBalance":"1","paymentRisk":{"note":"private"}}`,
		"/gpt-direct/orders?page=2&page_size=20": `{"total":21,"list":[` + fixtureOrder + `]}`,
		"/gpt-direct/orders/" + orderID:          `{"order":` + fixtureOrder + `,"events":[{"value":"private"}]}`,
	}
	var calls atomic.Int32
	r := local(t, func(w http.ResponseWriter, req *http.Request) {
		calls.Add(1)
		fixture, ok := fixtures[strings.TrimPrefix(req.URL.RequestURI(), "/api/v1")]
		if !ok {
			t.Error("wrong route")
			w.WriteHeader(404)
			return
		}
		fmt.Fprintf(w, `{"code":0,"data":%s,"message":"private"}`, fixture)
	})
	ctx := t.Context()
	check := func(data any, err error) {
		t.Helper()
		raw, e := json.Marshal(data)
		if e != nil || err != nil || strings.Contains(string(raw), "private") {
			t.Fatalf("bad response or leaked fields: %v %v", e, err)
		}
	}
	plans, err := r.Plans(ctx)
	check(plans, err)
	if plans.Version != 27 || plans.Plans[0].Expected != nil || plans.Plans[0].ServiceFee != "0.100001" || plans.Regions[0].Currency != "JPY" {
		t.Fatal("wrong catalog")
	}
	check(r.Products(ctx))
	quotes, err := r.Quotes(ctx)
	check(quotes, err)
	if quotes[0].USD != "12.123456" {
		t.Fatal("lost precision")
	}
	balance, err := r.Balance(ctx)
	check(balance, err)
	if balance.Available != "10.000001" || balance.Reserved != "1" {
		t.Fatal("balance changed")
	}
	check(r.Orders(ctx, 2))
	order, err := r.Order(ctx, orderID)
	check(order, err)
	if *order.Payment.TargetConfirmed || *order.Revision != 0 {
		t.Fatal("wrong payment evidence")
	}
	for _, s := range []string{"..", "not-uuid", orderID + "?q=x", "00000000-0000-0000-0000-000000000000"} {
		if _, err := r.Order(ctx, s); err != d.ErrInvalid {
			t.Fatal(s)
		}
	}
	for _, page := range []int{0, 100001} {
		if _, err := r.Orders(ctx, page); err != d.ErrInvalid {
			t.Fatal(page)
		}
	}
	if calls.Load() != 6 {
		t.Fatal("unexpected network call")
	}
}

func TestObservedQuotesKeepRegionalPrecision(t *testing.T) {
	r := local(t, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/api/v1/gpt-direct/observed-quotes" {
			t.Errorf("unexpected route %s", req.URL.Path)
		}
		fmt.Fprint(w, `{"code":0,"data":{"list":[
			{"plan":"plus","country":"PH","currency":"PHP","amountMajor":"982.14","amountUsd":"15.33","observedAt":"2026-12-17T10:00:00Z","fxDate":"2026-12-17"},
			{"plan":"plus","country":"KR","currency":"KRW","amountMajor":"26364","amountUsd":"19.54416048","observedAt":"2026-12-17T10:25:35Z","fxDate":"2026-12-17"},
			{"plan":"plus","country":"US","currency":"USD","amountMajor":"20.00000000","amountUsd":"20.00000000","observedAt":"2026-12-17T10:29:35Z","fxDate":"2026-12-17"}
		]}}`)
	})
	direct, err := NewDirectWithHTTP(baseURL, r.appID, r.secret, r.http)
	if err != nil {
		t.Fatal(err)
	}
	for name, quotes := range map[string]func(context.Context) ([]d.Reference, error){"direct": direct.Quotes, "reader": r.Quotes} {
		got, err := quotes(t.Context())
		if err != nil || len(got) != 3 || got[1].USD != "19.54416048" || got[2].Amount != "20.00000000" {
			t.Errorf("%s lost regional quotes: %+v, %v", name, got, err)
		}
	}
	if amounts("19.54416048") {
		t.Fatal("reference precision must not change balance and fee validation")
	}
}

func TestDirectQuotesIsolateInvalidRows(t *testing.T) {
	invalid := `{"plan":"plus","country":"KR","currency":"KRW","amountMajor":"26364","amountUsd":123},
		{"plan":"plus","country":"US","currency":"USD","amountMajor":"20","amountUsd":"2e1"},
		{"plan":"plus","country":"JP","currency":"JPY","amountMajor":"0.00","amountUsd":"16.83"}`
	var calls atomic.Int32
	r := local(t, func(w http.ResponseWriter, _ *http.Request) {
		rows := invalid
		if calls.Add(1) == 1 {
			rows += `,{"plan":"plus","country":"EG","currency":"EGP","amountMajor":"877.18","amountUsd":"16.18"}`
		}
		fmt.Fprintf(w, `{"code":0,"data":{"list":[%s]}}`, rows)
	})
	direct, err := NewDirectWithHTTP(baseURL, r.appID, r.secret, r.http)
	if err != nil {
		t.Fatal(err)
	}
	got, err := direct.Quotes(t.Context())
	if err != nil || len(got) != 1 || got[0].Country != "EG" {
		t.Fatalf("unexpected partial response: %+v, %v", got, err)
	}
	if _, err := direct.Quotes(t.Context()); err != d.ErrDirectInvalidCatalog {
		t.Fatalf("expected invalid catalog for malformed batch, got %v", err)
	}
}

func TestFailsClosedWithoutLeakingHeadersOrBodies(t *testing.T) {
	var requests atomic.Int32
	for _, tc := range []struct {
		status int
		body   string
		want   error
	}{
		{302, "", d.ErrUpstream}, {401, "", d.ErrPermission}, {403, "", d.ErrPermission},
		{404, "", d.ErrNotFound}, {429, "", d.ErrThrottle}, {502, "", d.ErrUpstream},
		{200, `{"code":1,"data":{"balance":"50"},"message":"private"}`, d.ErrUpstream},
		{200, `{"code":0,"data":null}`, d.ErrUpstream}, {200, `{"data":{}}`, d.ErrUpstream},
		{200, `{"code":0,"data":{"balance":"1e-9","totalBalance":"0","riskLockedBalance":"0","retryReservedBalance":"0"}}`, d.ErrUpstream},
		{200, `{"code":0,"data":{}}`, d.ErrUpstream}, {200, strings.Repeat(" ", maxBytes+1), d.ErrUpstream},
	} {
		before := requests.Load()
		r := local(t, func(w http.ResponseWriter, req *http.Request) {
			requests.Add(1)
			w.Header().Set("Location", "https://www.avanfinity.com/api/v1/unsafe")
			w.WriteHeader(tc.status)
			fmt.Fprint(w, tc.body)
		})
		if _, err := r.Balance(t.Context()); err != tc.want || requests.Load() != before+1 {
			t.Fatal("unexpected result", tc.status, err)
		}
	}
	r := local(t, func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, `{"code":0,"data":{"order":`+fixtureOrder+`}}`)
	})
	if _, err := r.Order(t.Context(), "1011df39-a133-4a78-a079-bcd1061b45d9"); err != d.ErrUpstream {
		t.Fatal("accepted unrelated order")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.Balance(ctx); err != d.ErrUpstream {
		t.Fatal("cancelled request")
	}
}
