package kafuda

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestProvider(t *testing.T) {
	s := New("test-only", 7)
	var status int
	var body string
	calls := 0
	s.http.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Scheme != "https" || r.Host != "kafuda.com" || r.Header.Get("Authorization") != "Bearer test-only" {
			t.Fatal("wrong destination")
		}
		if r.Method == "POST" && (r.GetBody != nil || r.Header.Get("Idempotency-Key") != "example") {
			t.Fatal("unsafe replay")
		}
		return &http.Response{StatusCode: status, Header: http.Header{"Location": {"https://invalid.example/"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	status = 200
	body = `{"data":[{"product_code":"A","open_fee_cents":50,"min_amount_cents":2000,"max_amount_cents":5000,"min_recharge_cents":1000}]}`
	products, e := s.Products(t.Context())
	if e != nil || products[0].Cost != 50 || products[0].FeeBPS != nil {
		t.Fatal(products, e)
	}
	body = `{"data":{"user":{"id":8,"status":"active"},"balance":{"available_cents":100,"debt_cents":0}}}`
	if _, err := s.Account(t.Context()); err == nil {
		t.Fatal("accepted different merchant")
	}
	for _, code := range []int{307, 400, 409, 422, 500, 429} {
		status = code
		body = `{"error":{"code":"validation_error","message":"private"}}`
		_, err := s.Open(t.Context(), c.OpenRequest{}, "example")
		if code == 400 {
			if !errors.Is(err, c.ErrRejected) {
				t.Fatal(err)
			}
		} else if !errors.Is(err, d.ErrProvider) {
			t.Fatal("ambiguous result must never release wallet", err)
		}
	}
	_, _ = s.Account(t.Context())
	if calls != 8 {
		t.Fatal("redirected or missing rate limit", calls)
	}
}
func TestHook(t *testing.T) {
	now := time.Unix(1900000000, 0)
	body := []byte(`{"id":"abc","type":"card.opened","data":{"card_id":"card_1"}}`)
	mac := hmac.New(sha256.New, []byte("example"))
	mac.Write([]byte("1900000000."))
	mac.Write(body)
	sig := fmt.Sprintf("t=1900000000,v1=%x", mac.Sum(nil))
	if event, err := Verify("example", sig, body, now); err != nil || event.CardID != "card_1" {
		t.Fatal(err)
	}
	if _, err := Verify("example", sig, append(body, ' '), now); err == nil {
		t.Fatal("body alteration accepted")
	}
	if _, err := Verify("example", sig, body, now.Add(301*time.Second)); err == nil {
		t.Fatal("stale signature")
	}
}
