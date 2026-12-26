package client

import (
	q "github.com/dujiao-next/internal/modules/quefa/contract"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestReadRefundRequiresMatchingSuccessfulReceipt(t *testing.T) {
	const good = `{"refund_id":"rf_10","order_id":"O1","merchant_refund_no":"M1","type":"price_adjustment","amount":"10.00","status":"succeeded"}`
	status, body := http.StatusOK, good
	client, err := NewForTest("https://tibo.ink", "pt_1", "key_1", "sec_1", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/refunds/rf_10" {
			t.Fatalf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		return newMockResponse(status, body, nil), nil
	})})
	if err != nil {
		t.Fatal(err)
	}
	got, err := client.ReadRefund(t.Context(), "O1", "rf_10")
	if err != nil || got.Kind != "price_adjustment" || got.Amount.StringFixed(2) != "10.00" {
		t.Fatalf("evidence=%+v error=%v", got, err)
	}
	for _, body = range []string{
		strings.Replace(good, "O1", "O2", 1), strings.Replace(good, "rf_10", "rf_11", 1),
		strings.Replace(good, "succeeded", "approved", 1), strings.Replace(good, "10.00", "10.001", 1),
		strings.Replace(good, "price_adjustment", "unknown", 1), strings.TrimSuffix(good, "}") + `,"currency":"USD"}`,
	} {
		if _, err := client.ReadRefund(t.Context(), "O1", "rf_10"); err == nil {
			t.Fatalf("accepted %s", body)
		}
	}
	status, body = http.StatusAccepted, good
	if _, err := client.ReadRefund(t.Context(), "O1", "rf_10"); err == nil {
		t.Fatal("202 is not settlement")
	}
	if _, err := client.ReadRefund(t.Context(), "O1", ""); err == nil {
		t.Fatal("missing receipt must not trigger a POST")
	}
}

func TestRefundAcceptedThenVerified(t *testing.T) {
	for _, procurement := range []bool{false, true} {
		input := q.RefundInput{OrderID: "QF1", MerchantOrderNo: "M1", Mode: "platform_collect", Amount: "80.00", Number: "RF123456789", Reason: "delay"}
		path, lookup, receipt := "/v1/refund-applications", "/v1/refunds/F1", "F1"
		response := `{"data":{"refund_id":"F1","order_id":"QF1","merchant_refund_no":"RF123456789","status":"requested","amount":"80.00","type":"full"}}`
		if procurement {
			input.Mode = "agent_collect"
			path, lookup, receipt = "/v1/tickets", "/v1/tickets/T1", "T1"
			response = `{"data":{"id":"T1","orderId":"QF1","category":"refund","title":"Refund RF123456789","refundApplication":{"kind":"procurement","requestedAmount":"80.00","status":"requested","amount":"80.00"}}}`
		}
		posts := 0
		order := `{"data":{"order_id":"QF1","merchant_order_no":"M1","sale_amount":"80.00","currency":"CNY","refunded_amount":"80.00","payment_status":"refunded","poll_stop":true}}`
		c, err := NewForTest("https://tibo.ink", "pt_1", "key_1", "sec_1", &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			switch r.URL.Path {
			case path:
				posts++
				body, _ := io.ReadAll(r.Body)
				if r.Method != "POST" || r.Header.Get("Idempotency-Key") != input.Number || !strings.Contains(string(body), input.Number) || !strings.Contains(string(body), input.Amount) {
					t.Fatal("unsigned or unbound application")
				}
				return newMockResponse(202, response, nil), nil
			case lookup:
				if r.Method != "GET" {
					t.Fatal("expected receipt query")
				}
				return newMockResponse(200, response, nil), nil
			case "/v1/orders/QF1":
				return newMockResponse(200, order, nil), nil
			}
			t.Fatalf("unexpected request %v", r.URL)
			return nil, nil
		})})
		if err != nil {
			t.Fatal(err)
		}
		result, err := c.ReconcileRefund(t.Context(), input)
		if err != nil || result.State != "requested" || result.Receipt != receipt {
			t.Fatal(result, err)
		}
		input.Receipt = result.Receipt
		response = strings.Replace(response, "requested\"", "succeeded\"", 1)
		result, err = c.ReconcileRefund(t.Context(), input)
		if err != nil || result.State != "succeeded" || posts != 1 {
			t.Fatal(result, err, posts)
		}
		validOrder := order
		order = strings.Replace(order, `"currency":"CNY"`, `"currency":"USD"`, 1)
		_, err = c.ReconcileRefund(t.Context(), input)
		if apiErr, ok := err.(*q.APIError); !ok || !apiErr.Hints.PollStop {
			t.Fatalf("lost poll stop on conflicting order evidence: %v", err)
		}
		order = validOrder
		response = strings.Replace(response, `"amount":"80.00"`, `"amount":"8.00"`, 1)
		if _, err = c.ReconcileRefund(t.Context(), input); err == nil || posts != 1 {
			t.Fatal("accepted partial refund or repeated POST")
		}
	}
}
