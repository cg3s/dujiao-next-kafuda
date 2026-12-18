package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestSeatCount(t *testing.T) {
	for s, want := range map[string]int{"0-1": 1, "2-1": 3, "200-0": 200, "0-200": 200, "1-199": 200} {
		if n, ok := SeatCount(s); !ok || n != want {
			t.Errorf("SeatCount(%q) = %d,%t", s, n, ok)
		}
	}
	for _, s := range []string{"", "0-0", "200-1", "201-0", "+1-1", "1--1", "-1-0", "1-", "1-1-0", " 1-1", "1-1 ", "1.0-1", "9223372036854775808-1"} {
		if _, ok := SeatCount(s); ok {
			t.Errorf("accepted seat configuration %q", s)
		}
	}
}

func TestSubscriptionEvidence(t *testing.T) {
	const prefix = `{"orderId":"SUB-A","query_source":"upstream",`
	expected := SubscriptionRef{TaskNo: "SUB-A"}
	for _, tc := range []struct {
		fields string
		want   Outcome
	}{
		{`"status":"succeeded","subscription_succeeded":true`, Succeeded},
		{`"status":"succeeded","task_status":"failed","fee_status":"released"`, Succeeded},
		{`"subscription_succeeded":true`, Succeeded},
		{`"upstream_status":"failed"`, Failed},
		{`"subscription_succeeded":false`, Failed},
		{`"status":"failed","subscription_succeeded":false`, Failed},
		{`"status":"pending","subscription_succeeded":null`, Pending},
		{`"status":"processing","stage":"awaiting_captcha"`, Pending},
		{`"status":"processing","stage":"captcha_submitted"`, Pending},
		{`"status":"processing","subscription_succeeded":true`, Unknown},
		{`"status":"succeeded","subscription_succeeded":false`, Unknown},
		{`"status":"failed","subscription_succeeded":null`, Unknown},
		{`"status":"processing","upstream_status":"succeeded"`, Unknown},
		{`"status":"succeeded","captcha":{"status":"pending"}`, Unknown},
		{`"status":"succeeded","stage":"captcha_submitted"`, Unknown},
		{`"status":"succeeded","stage":"unrecognized"`, Unknown},
		{`"status":"unrecognized","subscription_succeeded":true`, Unknown},
		{`"status":"running","task_status":"succeeded"`, Unknown},
		{`"task_status":"failed","fee_status":"released"`, Unknown},
		{`"task_status":"succeeded","payment":{"amount":20,"currency":"JPY"}`, Unknown},
	} {
		got, err := ParseSubscriptionDetail([]byte(prefix+tc.fields+"}"), expected)
		if err != nil || got.Outcome != tc.want {
			t.Errorf("%s: outcome %q, err %v, want %q", tc.fields, got.Outcome, err, tc.want)
		}
	}
	for _, raw := range []string{
		`{"task_no":"SUB-A","result_source":"upstream","status":"succeeded","upstream_status":"succeeded","subscription_succeeded":true}`,
		`{"task_no":"SUB-A","query_source":"snapshot","result_at":"2026-10-16T12:34:56Z","status":"succeeded"}`,
	} {
		got, err := ParseSubscriptionDetail([]byte(raw), expected)
		if err != nil || got.Outcome != Unknown {
			t.Fatalf("summary or snapshot could trigger delivery: %+v %v", got, err)
		}
	}
}

func TestSubscriptionKeepsFeeAndRenewalIndependent(t *testing.T) {
	expected := SubscriptionRef{ClientOrderNo: "DEMO-1", ServiceCode: "grok", Region: "US", PlanType: "grok-demo"}
	const raw = `{"client_order_no":"DEMO-1","task_no":"SUB-A","serviceCode":"grok","paymentRegion":"US","plan_type":"grok-demo",
        "query_source":"upstream","status":"succeeded","currency":"USDT","service_fee":"0.15000000",
        "billing_policy":"reserve_v1","payment":{"amount":19.99,"currency":"USD"}`
	for _, fee := range []FeeStatus{FeeNone, FeeFrozen, FeeReleased, FeeSettled, FeeReleasePending, FeeChargeFailed, FeeChargePending} {
		got, err := ParseSubscriptionDetail([]byte(raw+`,"fee_status":"`+string(fee)+`"}`), expected)
		if err != nil || got.Outcome != Succeeded || got.FeeStatus != fee || got.BillingPolicy != "reserve_v1" ||
			got.Payment == nil || got.Payment.Amount.String() != "19.99" || got.Payment.Currency != "USD" ||
			got.ServiceFee == nil || got.ServiceFee.String() != "0.15000000" || got.TaskNo != "SUB-A" {
			t.Fatalf("wrong fee or payment: %+v %v", got, err)
		}
	}
	for _, value := range []string{"", "null", "false", "true"} {
		body := raw
		if value != "" {
			body += `,"subscriptionCancelled":` + value
		}
		got, err := ParseSubscriptionDetail([]byte(body+"}"), expected)
		if err != nil || got.Outcome != Succeeded || got.CancellationReported != (value != "") ||
			(got.SubscriptionCancelled != nil) != (value == "false" || value == "true") ||
			(got.SubscriptionCancelled != nil && *got.SubscriptionCancelled != (value == "true")) {
			t.Errorf("incorrect cancellation state for %q: %+v %v", value, got, err)
		}
	}
}

func TestSubscriptionRequiresBoundIdentity(t *testing.T) {
	const body = `{"task_no":"SUB-A","orderId":"SUB-A","client_order_no":"DEMO-1","plan_type":"team","paymentRegion":"US",
        "seatConfiguration":"2-1","seatQuantity":3,"query_source":"upstream","status":"succeeded"}`
	expected := SubscriptionRef{TaskNo: "SUB-A", ClientOrderNo: "DEMO-1", PlanType: "team", ServiceCode: "chatgpt", Region: "US", SeatConfiguration: "2-1"}
	got, err := ParseSubscriptionDetail([]byte(body), expected)
	if err != nil || got.Outcome != Succeeded || got.SubscriptionRef != expected {
		t.Fatalf("valid Team order rejected: %+v %v", got, err)
	}
	for _, tc := range [][2]string{
		{`"orderId":"SUB-A"`, `"orderId":"SUB-B"`},
		{`"client_order_no":"DEMO-1"`, `"client_order_no":"DEMO-2"`},
		{`"paymentRegion":"US"`, `"paymentRegion":"US","payment_region":"PH"`},
		{`"paymentRegion":"US"`, `"payment_region":"PH"`},
		{`"plan_type":"team"`, `"plan_type":"plus"`},
		{`"plan_type":"team"`, `"plan_type":"team","service_code":"grok"`},
		{`"seatConfiguration":"2-1"`, `"seatConfiguration":"1-2"`},
		{`"seatQuantity":3`, `"seatQuantity":3,"seat_quantity":2`},
		{`"seatQuantity":3`, `"seatQuantity":200`},
	} {
		got, err := ParseSubscriptionDetail([]byte(strings.Replace(body, tc[0], tc[1], 1)), expected)
		if !errors.Is(err, ErrEvidenceMismatch) || got != (Subscription{}) {
			t.Errorf("unbound evidence accepted: %s", tc[1])
		}
	}
	if _, err := ParseSubscriptionDetail([]byte(`{"task_no":"S","query_source":"upstream","status":"succeeded"}`), SubscriptionRef{}); !errors.Is(err, ErrEvidenceMismatch) {
		t.Fatal("missing identity accepted")
	}
}

func TestSubscriptionEvidenceProjection(t *testing.T) {
	const prefix = `{"task_no":"SUB-A","query_source":"upstream",`
	expected := SubscriptionRef{TaskNo: "SUB-A"}
	got, err := ParseSubscriptionDetail([]byte(prefix+`"status":"processing","stage":"awaiting_captcha",
        "targetEmail":"private@example.test","session":{"extra":"private"},"failureMessage":"private",
        "captcha":{"status":"pending","url":"https://invalid.test/#private"},"fee_status":"private","billing_policy":"private"}`), expected)
	if err != nil || got.Stage != "awaiting_captcha" || got.Outcome != Pending {
		t.Fatalf("unexpected verification stage: %+v %v", got, err)
	}
	exposed, err := json.Marshal(got)
	if err != nil || strings.Contains(string(exposed), "private") {
		t.Fatal("subscription leaked private fields")
	}
	for _, fields := range []string{`"task_status":"succeeded","request_error":{"message":"private"}`, `"status":"succeeded","payment":{"amount":"private"}`,
		`"status":"succeeded","currency":"USD","service_fee":"0.15"`, `"status":"succeeded","subscription_succeeded":"private"`, `"status":"succeeded"}{`} {
		got, err := ParseSubscriptionDetail([]byte(prefix+fields+"}"), expected)
		if err != ErrInvalidEvidence || got != (Subscription{}) {
			t.Fatal("invalid data must return an empty projection and a static error")
		}
	}
}
