package client

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

func offlineOperator(t *testing.T, fn testReadTransport) *operator {
	t.Helper()
	gateway, err := NewOperator(signTestAPIKey, signTestSecret)
	if err != nil {
		t.Fatal(err)
	}
	op := gateway.(*operator)
	tr := op.http.Transport.(*http.Transport)
	if tr.Proxy != nil || !tr.DisableKeepAlives || tr.Protocols.HTTP2() || !tr.Protocols.HTTP1() ||
		op.http.Timeout <= 24*time.Second || op.http.Timeout > time.Minute {
		t.Fatal("unexpected operator transport policy")
	}
	op.http.Transport = fn
	return op
}

func checkCardRequest(t *testing.T, req *http.Request, path, body, key string) string {
	t.Helper()
	if req.Method != http.MethodPost || req.URL.String() != "https://orbitcard.cc/api/open/v1/"+path ||
		req.GetBody != nil || req.Header.Get("Idempotency-Key") != key || req.Header.Get("X-API-Key") != signTestAPIKey ||
		req.Header.Get("Cache-Control") != "no-store" || req.Header.Get("Content-Type") != "application/json" {
		t.Fatal("unexpected card request URL, headers or replay policy")
	}
	payload, err := io.ReadAll(req.Body)
	req.Body.Close()
	if err != nil || string(payload) != body {
		t.Fatal("request changed original amount, fields or field order")
	}
	ts, err := strconv.ParseInt(req.Header.Get("X-Timestamp"), 10, 64)
	if err != nil {
		t.Fatal("timestamp missing")
	}
	nonce := req.Header.Get("X-Nonce")
	h, err := signAt(signTestAPIKey, signTestSecret, req.Host, req.URL.Path, payload, key, ts, nonce)
	if err != nil || h.Signature != req.Header.Get("X-Signature") {
		t.Fatal("invalid card signature")
	}
	return nonce
}

const testCreateData = `"order_no":"ORD-7","product_code":"DEMO","initial_amount":"20.00000000",
	"open_card_fee":"1.00000000","recharge_fee":"0.20000000","total_fee_amount":"1.20000000","total_debit_amount":"21.20000000"`

func TestOperatorExplicitCreateReplay(t *testing.T) {
	intent := d.CardIntent{Key: signTestKey, Action: "create", ProductCode: "DEMO", Amount: "20.00"}
	var previous string
	count := 0
	op := offlineOperator(t, func(req *http.Request) (*http.Response, error) {
		count++
		nonce := checkCardRequest(t, req, "createCard", signTestBody, intent.Key)
		if nonce == previous {
			t.Fatal("nonce reused on manual replay")
		}
		previous = nonce
		if count == 1 {
			return readResponse(200, `{"code":0,"data":{`+testCreateData+`,"status":"processing","completed":false,"retry_after_seconds":5}}`), nil
		}
		return readResponse(200, `{"code":0,"data":{`+testCreateData+`,"status":"success","card_id":7,"completed":true,
			"card_number":"9876543210987654","cvv":"private-marker","expire":"private-marker"}}`), nil
	})
	assertSafeRead(t, op)
	if slog.AnyValue(op).Resolve().String() != "[redacted]" {
		t.Fatal("operator credentials visible in logs")
	}
	pending, err := op.Execute(t.Context(), intent)
	if err != nil || count != 1 || pending.OrderNo != "ORD-7" || pending.Outcome != d.Pending || pending.CardID != 0 || pending.RetryAfterSeconds != 5 {
		t.Fatal("pending result lost identity or was retried")
	}
	if pending.OpenCardFee != "" || pending.RechargeFee != "" {
		t.Fatal("pending result exposed unsettled fees as charged")
	}
	success, err := op.Execute(t.Context(), intent)
	if err != nil || count != 2 || success.OrderNo != pending.OrderNo || success.Outcome != d.Succeeded || success.CardID != 7 ||
		success.OpenCardFee != "1.00000000" || success.RechargeFee != "0.20000000" ||
		success.FeeAmount != "1.20000000" || success.TotalDebitAmount != "21.20000000" {
		t.Fatal("invalid create evidence")
	}
	assertSafeRead(t, success)
}

func TestOperatorCreateStatusAndRetryFloor(t *testing.T) {
	intent := d.CardIntent{Key: signTestKey, Action: "create", ProductCode: "DEMO", Amount: "20.00"}
	for _, tc := range []struct {
		state string
		want  d.Outcome
		wait  int
	}{
		{`"status":"success","card_id":7`, d.Succeeded, 0},
		{`"status":"failed","completed":true`, d.Failed, 0},
		{`"status":"refunded","completed":true`, d.Failed, 0},
		{`"status":"failed","completed":true,"success":true`, d.Unknown, 11},
		{`"status":"pending_confirm","completed":false,"retry_after_seconds":5`, d.Pending, 11},
		{`"status":"processing","completed":false,"retry_after_seconds":20`, d.Pending, 20},
	} {
		op := offlineOperator(t, func(*http.Request) (*http.Response, error) {
			resp := readResponse(200, `{"code":0,"data":{`+testCreateData+","+tc.state+"}}")
			resp.Header.Set("Retry-After", "11")
			return resp, nil
		})
		result, err := op.Execute(t.Context(), intent)
		if err != nil || result.Outcome != tc.want || result.RetryAfterSeconds != tc.wait || result.RefundedAmount != "" {
			t.Fatal("incorrect creation outcome, retry floor or inferred refund", err)
		}
		if tc.want != d.Succeeded && (result.OpenCardFee != "" || result.RechargeFee != "") {
			t.Fatal("unconfirmed card creation exposed a fee breakdown")
		}
	}
}

func TestOperatorSingleCardEvidence(t *testing.T) {
	for _, tc := range []struct {
		action, path, amount, body, data string
		want                             d.CardResult
	}{
		{"freeze", "freezeCard", "", `{"card_id":7,"status":"CANCELLED"}`, `{"card_id":7,"status":"CANCELLED"}`,
			d.CardResult{Outcome: d.Succeeded, CardID: 7}},
		{"unfreeze", "freezeCard", "", `{"card_id":7,"status":"ACTIVE"}`, `{"card_id":7,"status":"ACTIVE"}`,
			d.CardResult{Outcome: d.Succeeded, CardID: 7}},
		{"delete", "deleteCard", "", `{"card_id":7}`, `{"card_id":7,"status":"DELETED","refunded_amount":"0.00000000"}`,
			d.CardResult{Outcome: d.Succeeded, CardID: 7, RefundedAmount: "0.00000000"}},
		{"recharge", "rechargeCard", "20.00000001", `{"card_id":7,"amount":"20.00000001"}`,
			`{"order_no":"F-7","status":"processing","amount":"20.00000001","fee_amount":"0.2","total_debit_amount":"20.20000001"}`,
			d.CardResult{Outcome: d.Pending, OrderNo: "F-7", FeeAmount: "0.2", TotalDebitAmount: "20.20000001"}},
		{"refund", "refundCard", "20.00", `{"card_id":7,"amount":"20.00"}`,
			`{"order_no":"F-8","status":"pending_confirm","amount":"20","fee_amount":"1.00","credit_amount":"19.0"}`,
			d.CardResult{Outcome: d.Pending, OrderNo: "F-8", FeeAmount: "1.00", CreditAmount: "19.0"}},
		{"refund", "refundCard", "20.00", `{"card_id":7,"amount":"20.00"}`,
			`{"order_no":"F-9","card_id":7,"status":"success","amount":"20","fee_amount":"1.00","credit_amount":"19.0"}`,
			d.CardResult{Outcome: d.Unknown, CardID: 7, OrderNo: "F-9", FeeAmount: "1.00", CreditAmount: "19.0"}},
		{"recharge", "rechargeCard", "20.00", `{"card_id":7,"amount":"20.00"}`,
			`{"order_no":"F-10","status":"failed","amount":"20","fee_amount":"0.00","total_debit_amount":"20.0"}`,
			d.CardResult{Outcome: d.Unknown, OrderNo: "F-10", FeeAmount: "0.00", TotalDebitAmount: "20.0"}},
	} {
		t.Run(tc.action, func(t *testing.T) {
			in := d.CardIntent{Action: tc.action, Key: signTestKey, CardID: 7, Amount: tc.amount}
			count := 0
			op := offlineOperator(t, func(req *http.Request) (*http.Response, error) {
				count++
				checkCardRequest(t, req, tc.path, tc.body, in.Key)
				return readResponse(200, `{"code":0,"data":`+tc.data+"}"), nil
			})
			got, err := op.Execute(t.Context(), in)
			if err != nil || count != 1 || got != tc.want {
				t.Fatal("wrong outcome, amount or request count", err)
			}
		})
	}
}

func TestOperatorRejectsUnprovenOutcomes(t *testing.T) {
	for _, tc := range []struct{ action, data string }{
		{"create", `{` + testCreateData + `,"status":"success","completed":true}`},
		{"create", `{` + testCreateData + `,"status":"success","completed":null,"card_id":7}`},
		{"create", `{` + testCreateData + `,"status":"success","completed":false,"card_id":7}`},
		{"create", `{` + testCreateData + `,"status":"processing","completed":true,"card_id":7}`},
		{"create", `{` + testCreateData + `,"status":"future","card_id":7}`},
		{"create", `{` + testCreateData + `,"status":"failed","card_id":7}`},
		{"create", `{` + testCreateData + `,"status":"success","card_id":7,"items":[]}`},
		{"create", `{` + strings.Replace(testCreateData, `"recharge_fee":"0.20000000",`, "", 1) + `,"status":"success","card_id":7}`},
		{"create", `{` + strings.Replace(testCreateData, "21.20000000", "21.20000001", 1) + `,"status":"success","card_id":7}`},
		{"create", `{` + strings.Replace(testCreateData, "1.00000000", "1.00000001", 1) + `,"status":"success","card_id":7}`},
		{"create", `{` + strings.Replace(testCreateData, "DEMO", "ANOTHER", 1) + `,"status":"success","card_id":7}`},
		{"create", `{` + strings.Replace(testCreateData, "20.00000000", "19.99999999", 1) + `,"status":"success","card_id":7}`},
		{"create", `{"status":"success","card_id":7,"order_no":"ORD-7"}`},
		{"freeze", `{"card_id":8,"status":"CANCELLED"}`},
		{"freeze", `{"card_id":7,"status":"CANCELLED","success":false}`},
		{"freeze", `{"card_id":7,"status":"ACTIVE"}`},
		{"unfreeze", `{"status":"ACTIVE"}`},
		{"delete", `{"card_id":7,"status":"DELETED"}`},
		{"delete", `{"card_id":7,"status":"DELETED","refunded_amount":0}`},
		{"delete", `{"card_id":7,"status":"CANCELLED","refunded_amount":"0"}`},
		{"delete", `{"card_id":7,"status":"DELETED","refunded_amount":"0","completed":false}`},
		{"delete", `{"card_id":7,"status":"DELETED","refunded_amount":"0","items":[]}`},
		{"refund", `{"order_no":"ORD-7","amount":"20.01","status":"success"}`},
		{"recharge", `{"order_no":"ORD-7","amount":"20","card_id":8,"status":"success"}`},
	} {
		t.Run(tc.action, func(t *testing.T) {
			in := d.CardIntent{Key: signTestKey, Action: tc.action, CardID: 7}
			switch in.Action {
			case "create":
				in.CardID, in.ProductCode, in.Amount = 0, "DEMO", "20.00"
			case "recharge", "refund":
				in.Amount = "20.00"
			}
			op := offlineOperator(t, func(*http.Request) (*http.Response, error) {
				return readResponse(200, `{"code":0,"data":`+tc.data+"}"), nil
			})
			got, err := op.Execute(t.Context(), in)
			if got.Outcome == d.Succeeded || got.Outcome == d.Failed || (tc.action == "create" && got.CardID != 0) {
				t.Fatal("unverified evidence became a terminal result", err)
			}
			if got.OpenCardFee != "" || got.RechargeFee != "" {
				t.Fatal("unverified evidence exposed a fee breakdown")
			}
		})
	}
}

func TestOperatorValidatesBeforeWriting(t *testing.T) {
	for _, value := range []string{"", " ", "bad\r\nX-Header: injected"} {
		if op, err := NewOperator(value, signTestSecret); err == nil || op != nil {
			t.Fatal("bad API key accepted")
		}
		if op, err := NewOperator(signTestAPIKey, value); err == nil || op != nil {
			t.Fatal("bad secret accepted")
		}
	}
	op := offlineOperator(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("invalid intent reached transport")
		return nil, nil
	})
	for _, in := range []d.CardIntent{
		{Key: signTestKey, Action: "createSubscription", CardID: 7},
		{Key: signTestKey, Action: "deleteCard?x=1", CardID: 7},
		{Key: signTestKey, Action: "create", CardID: 7, Amount: "20", ProductCode: "A"},
		{Key: signTestKey, Action: "create", Amount: "20", ProductCode: ""},
		{Key: signTestKey, Action: "create", Amount: "20", ProductCode: "../untrusted"},
		{Key: signTestKey, Action: "freeze", CardID: 0},
		{Key: signTestKey, Action: "delete", CardID: 7, Amount: "1"},
		{Key: signTestKey, Action: "unfreeze", CardID: 7, ProductCode: "DEMO"},
		{Key: "bad", Action: "recharge", CardID: 7, Amount: "1"},
		{Key: "bad-key\r\nheader", Action: "refund", CardID: 7, Amount: "1"},
		{Action: "delete", CardID: 7},
	} {
		if got, err := op.Execute(t.Context(), in); err == nil || got != (d.CardResult{}) {
			t.Fatal("invalid intent accepted")
		}
	}
	in := d.CardIntent{Key: signTestKey, Action: "recharge", CardID: 7}
	for _, amount := range []string{"", "0.000", "-1", "1e3", "1 ", "+1", "NaN", "0.0000000000000000001"} {
		in.Amount = amount
		if _, err := op.Execute(t.Context(), in); err == nil {
			t.Fatal("invalid amount accepted")
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	in.Amount = "1"
	if _, err := op.Execute(ctx, in); err == nil {
		t.Fatal("cancelled request accepted")
	}
}

func TestOperatorNoAutomaticReplayOrSensitiveErrors(t *testing.T) {
	for _, tc := range []struct {
		status int
		raw    string
	}{
		{0, ""},
		{200, `{"code":0,"data":{"status":"DELETED","status":"ACTIVE"}}`},
		{200, `{"code":0,"data":{"status":"DELETED","card_id":7,"refunded_amount":"0"}}` + strings.Repeat(" ", maxResponseBytes)},
		{200, `{"code":0,"data":{"status":"DELETED","card_id":7,"refunded_amount":"0","request_error":{"msg":"private-marker"}}}`},
		{200, `{"code":30004,"msg":"private-marker","data":null}`},
		{201, `{"code":0,"data":{"status":"DELETED","card_id":7,"refunded_amount":"0"}}`},
		{302, "private-marker"},
		{307, "private-marker"},
		{409, `{"code":30004,"msg":"private-marker"}`},
		{429, "private-marker"},
		{503, "private-marker"},
	} {
		t.Run(strconv.Itoa(tc.status), func(t *testing.T) {
			count := 0
			op := offlineOperator(t, func(*http.Request) (*http.Response, error) {
				count++
				if count > 1 {
					t.Fatal("replayed a write or followed a redirect")
				}
				if tc.status == 0 {
					return nil, errors.New("private-marker")
				}
				resp := readResponse(tc.status, tc.raw)
				resp.Header.Set("Location", "https://foreign.invalid/")
				resp.Header.Set("Retry-After", "17")
				return resp, nil
			})
			got, err := op.Execute(t.Context(), d.CardIntent{Key: signTestKey, Action: "delete", CardID: 7})
			var api *APIError
			if count != 1 || !errors.As(err, &api) || got != (d.CardResult{}) || (tc.status == 429 && api.RetryDelay() != 17*time.Second) {
				t.Fatal("unknown attempt misclassified or retried")
			}
			assertSafeRead(t, err)
		})
	}
}
