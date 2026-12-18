package domain

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCardOrderRequiresConfirmedPositiveID(t *testing.T) {
	for _, tc := range []struct {
		fields string
		want   Outcome
	}{
		{`"status":"success","completed":true,"card_id":42`, Succeeded},
		{`"status":"success","card_id":42`, Succeeded},
		{`"status":"success","completed":false,"card_id":42`, Pending},
		{`"status":"success","completed":null,"card_id":42`, Unknown},
		{`"status":"success","completed":true`, Unknown},
		{`"status":"success","card_id":0`, Unknown},
		{`"status":"success","card_id":-1`, Unknown},
		{`"status":"failed","completed":true`, Failed},
		{`"status":"failed","completed":false`, Pending},
		{`"status":"refunded"`, Failed},
		{`"status":"processing","completed":true`, Unknown},
		{`"status":"future","card_id":42`, Unknown},
	} {
		got, err := ParseCardOrder([]byte(`{"order_no":"OC-A",`+tc.fields+"}"), "OC-A")
		if err != nil || got.Outcome != tc.want || (got.CardID != 0) != (tc.want == Succeeded) || got.Refunded != strings.Contains(tc.fields, "refunded") {
			t.Errorf("incorrect evidence %s: %+v %v", tc.fields, got, err)
		}
	}
	for _, status := range []string{"created", "validating", "balance_locked", "processing", "pending_confirm"} {
		got, err := ParseCardOrder([]byte(`{"order_no":"OC-A","status":"`+status+`","retry_after_seconds":5,"initial_amount":"20.00000000"}`), "")
		if err != nil || got.Outcome != Pending || got.RetryAfterSeconds != 5 || got.InitialAmount == nil || got.InitialAmount.String() != "20.00000000" {
			t.Errorf("lost pending evidence %s: %+v %v", status, got, err)
		}
	}
	for _, raw := range []string{
		`{"order_no":"OC-B","status":"success","card_id":42}`,
		`{"status":"success","card_id":42}`,
		`{"order_no":"OC-A","status":"success","card_id":true}`,
		`{"order_no":"OC-A","status":"success","card_id":1.2}`,
		`{"order_no":"OC-A","status":"success","card_id":"42"}`,
		`{"order_no":"OC-A","status":"success","card_id":42,"retry_after_seconds":-1}`,
		`{"order_no":"OC-A","status":"success","card_id":42,"open_card_fee":1}`,
	} {
		if got, err := ParseCardOrder([]byte(raw), "OC-A"); err == nil || got != (CardOrder{}) {
			t.Fatal("invalid card order accepted")
		}
	}
}

func TestCardBatchClassifiesIndividualOrders(t *testing.T) {
	raw := `{"total":3,"succeeded":3,"failed":0,"items":[
        {"index":3,"success":true,"data":{"order_no":"C","status":"refunded","completed":true}},
        {"index":2,"success":true,"data":{"order_no":"B","status":"pending_confirm","completed":false,"retry_after_seconds":5}},
        {"index":1,"success":true,"data":{"order_no":"A","status":"success","card_id":1,"card_number":"private"}}]}`
	items, err := ParseCardBatch([]byte(raw), 3)
	if err != nil || len(items) != 3 || items[0].CardID != 1 || items[0].Outcome != Succeeded || items[1].Outcome != Pending ||
		items[2].Outcome != Failed || !items[2].Refunded {
		t.Fatalf("misinterpreted batch envelope: %+v %v", items, err)
	}
	raw = `{"total":2,"succeeded":1,"failed":1,"items":[
        {"index":1,"success":false,"error":{"code":30004,"msg":"private"}},
        {"index":2,"success":true,"data":{"order_no":"B","card_id":12,"status":"success","cvv":"private"}}]}`
	items, err = ParseCardBatch([]byte(raw), 2)
	if err != nil || len(items) != 2 || items[0].Outcome != Unknown || items[0].ErrorCode != 30004 || items[1].CardID != 12 {
		t.Fatalf("request errors must remain unconfirmed: %+v %v", items, err)
	}
	projection, err := json.Marshal(items)
	if err != nil || strings.Contains(string(projection), "private") {
		t.Fatal("batch leaked private fields")
	}
}

func TestCardBatchRejectsAmbiguousResults(t *testing.T) {
	const raw = `{"total":2,"succeeded":2,"failed":0,"items":[
        {"index":1,"success":true,"data":{"order_no":"A","status":"success","card_id":1}},
        {"index":2,"success":true,"data":{"order_no":"B","status":"success","card_id":2}}]}`
	for _, change := range [][2]string{
		{`"total":2`, `"total":3`}, {`"succeeded":2`, `"succeeded":1`},
		{`"index":2`, `"index":1`}, {`"index":1`, `"index":0`},
		{`"order_no":"A"`, `"order_no":"B"`}, {`"card_id":2`, `"card_id":1`},
		{`"success":true`, `"success":false`}, {`"success":true`, `"success":null`},
	} {
		data := strings.Replace(raw, change[0], change[1], 1)
		if got, err := ParseCardBatch([]byte(data), 2); err == nil || got != nil {
			t.Errorf("accepted %v", change)
		}
	}
	for _, invalid := range []int{0, 1, 3, 21} {
		if got, err := ParseCardBatch([]byte(raw), invalid); err == nil || got != nil {
			t.Errorf("wrong quantity %d accepted", invalid)
		}
	}
}
