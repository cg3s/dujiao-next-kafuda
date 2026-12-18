package domain

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestFixedAmountsDoNotCoerceNumbersOrLoseScale(t *testing.T) {
	var a Amount
	if _, err := a.Decimal(); !errors.Is(err, ErrAmount) || a.IsSet() {
		t.Fatal("missing is not free")
	}
	for _, s := range []string{"0", "0.00", "0.00000001", "9007199254740993.12345678"} {
		wire := `"` + s + `"`
		if err := json.Unmarshal([]byte(wire), &a); err != nil || !a.IsSet() || a.String() != s {
			t.Fatalf("failed to preserve %q", s)
		}
		b, err := json.Marshal(a)
		if err != nil || string(b) != wire {
			t.Fatalf("round trip: %s", b)
		}
		v, err := a.Decimal()
		if err != nil || v.IsNegative() {
			t.Fatal("expected decimal")
		}
	}
	for _, bad := range []string{`null`, `""`, `" 1"`, `1`, `"1e2"`, `"-1"`, `"NaN"`, `"1.0000000000000000001"`, `"1,000"`, `false`} {
		if err := json.Unmarshal([]byte(bad), &a); !errors.Is(err, ErrAmount) {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestPaymentKeepsNumericAmountAndCurrency(t *testing.T) {
	var p Payment
	const raw = `{"amount":9007199254740993.12345678,"currency":"USD"}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil || p.Amount.String() != "9007199254740993.12345678" {
		t.Fatal("lost precision")
	}
	b, err := json.Marshal(p)
	if err != nil || string(b) != raw {
		t.Fatalf("wrong payment JSON: %s", b)
	}
	for _, bad := range []string{`{"currency":"USD"}`, `{"amount":"19.99","currency":"USD"}`, `{"amount":19.99}`, `{"amount":-1,"currency":"USD"}`, `{"amount":null,"currency":"USD"}`, `{"amount":1e200,"currency":"USD"}`, `{"amount":19.99,"currency":"USDT"}`} {
		if err := json.Unmarshal([]byte(bad), &p); !errors.Is(err, ErrAmount) {
			t.Errorf("accepted %q", bad)
		}
	}
}
