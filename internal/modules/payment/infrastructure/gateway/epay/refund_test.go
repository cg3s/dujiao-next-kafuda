package epay

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	pay "github.com/dujiao-next/internal/modules/payment/contract"
)

func TestRefundSignedReceiptRequired(t *testing.T) {
	priv, pub := generateEpayRSAKeyPair(t)
	var requests atomic.Int32
	var corrupt atomic.Bool
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.FormValue("sign") == "" {
			t.Error("missing signed POST")
		}
		fields := map[string]string{"pid": "123", "trade_no": "TR1", "out_trade_no": "O1", "code": "0", "status": "1", "money": "11.00"}
		switch r.URL.Path {
		case epayQueryPathV2:
		case "/api/pay/refund", "/api/pay/refundquery":
			if r.FormValue("out_refund_no") != "RF123456789" {
				t.Error("missing merchant number")
			}
			if r.URL.Path == "/api/pay/refund" {
				requests.Add(1)
				if r.FormValue("money") != "11.00" || r.FormValue("trade_no") != "TR1" {
					t.Error("invalid payment")
				}
			}
			fields["refund_no"] = "R1"
			fields["out_refund_no"] = "RF123456789"
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		fields["sign"], _ = signRSA(buildSignContent(fields), priv)
		if corrupt.Load() {
			fields["sign"] = "invalid"
		}
		_ = json.NewEncoder(w).Encode(fields)
	}))
	defer server.Close()
	old := http.DefaultTransport
	http.DefaultTransport = server.Client().Transport
	defer func() { http.DefaultTransport = old }()
	p := pay.RefundPayment{Provider: "epay", Trade: "TR1", OrderNo: "O1", Amount: "11.00", Currency: "CNY", Number: "RF123456789", Config: map[string]any{"gateway_url": server.URL, "merchant_id": "123", "epay_version": "v2", "private_key": priv, "platform_public_key": pub, "notify_url": server.URL, "return_url": server.URL}}
	gateway := RefundGateway{}
	receipt, ok, err := gateway.Refund(t.Context(), p, false)
	if err != nil || ok || receipt != "R1" {
		t.Fatal(receipt, ok, err)
	}
	p.ExternalRef = receipt
	if _, ok, err = gateway.Refund(t.Context(), p, true); err != nil || !ok {
		t.Fatal(ok, err)
	}
	p.Amount = "9.00"
	if _, ok, err = gateway.Refund(t.Context(), p, true); err == nil || ok {
		t.Fatal("amount mismatch accepted")
	}
	corrupt.Store(true)
	p.Amount = "11.00"
	if _, ok, err = gateway.Refund(t.Context(), p, true); err == nil || ok || requests.Load() != 1 {
		t.Fatal("invalid signature or repeat payout")
	}
}
