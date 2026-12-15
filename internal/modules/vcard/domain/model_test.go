package domain

import "testing"

func TestPrice(t *testing.T) {
	for _, tc := range []struct {
		kind       string
		cents, fen int64
	}{
		{"open", 2000, 15500}, {"recharge", 2000, 14900}, {"refund", 2000, 14072}, {"close", 1820, 12806},
	} {
		got, err := Price(tc.kind, tc.cents, 72300, 71800, 300, 200)
		if err != nil || got != tc.fen {
			t.Fatalf("%s: got %d, %v", tc.kind, got, err)
		}
	}
	if _, err := Price("refund", 2000, 72300, 0, 0, 0); err == nil {
		t.Fatal("missing cost basis")
	}
}
