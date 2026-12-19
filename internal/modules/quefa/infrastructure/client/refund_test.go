package client

import (
	q "github.com/dujiao-next/internal/modules/quefa/contract"
	"io"
	"net/http"
	"strings"
	"testing"
)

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
				return newMockResponse(200, `{"data":{"order_id":"QF1","merchant_order_no":"M1","sale_amount":"80.00","currency":"CNY","refunded_amount":"80.00","payment_status":"refunded"}}`, nil), nil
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
		response = strings.Replace(response, `"amount":"80.00"`, `"amount":"8.00"`, 1)
		if _, err = c.ReconcileRefund(t.Context(), input); err == nil || posts != 1 {
			t.Fatal("accepted partial refund or repeated POST")
		}
	}
}
