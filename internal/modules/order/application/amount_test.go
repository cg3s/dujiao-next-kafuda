package application

import (
	"testing"

	"github.com/shopspring/decimal"
)

func TestInvoiceCharges(t *testing.T) {
	for _, tc := range []struct {
		name, net, premiumRate, premiumMax, taxRate, wantPremium, wantTax string
	}{
		{"normal invoice", "100", "10", "0", "6", "10.00", "7.03"},
		{"special invoice", "100", "10", "0", "13", "10.00", "16.44"},
		{"cap before tax", "100", "10", "5.25", "6", "5.25", "6.72"},
		{"below cap", "100", "10", "10.01", "6", "10.00", "7.03"},
		{"no premium", "100", "0", "5", "6", "0.00", "6.39"},
		{"no tax", "100", "10", "0", "0", "10.00", "0.00"},
		{"round half cent before tax", "0.05", "10", "0.01", "15", "0.01", "0.02"},
		{"premium below half cent", "0.04", "10", "0", "0", "0.00", "0.00"},
		{"exact division", "47", "100", "0", "6", "47.00", "6.00"},
		{"zero net", "0", "10", "0", "6", "0.00", "0.00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			premium, tax := invoiceCharges(decimal.RequireFromString(tc.net), decimal.RequireFromString(tc.premiumRate),
				decimal.RequireFromString(tc.premiumMax), decimal.RequireFromString(tc.taxRate))
			if premium.StringFixed(2) != tc.wantPremium || tax.StringFixed(2) != tc.wantTax {
				t.Fatalf("got premium %s, tax %s; want %s, %s", premium, tax, tc.wantPremium, tc.wantTax)
			}
		})
	}
}

func TestCalculateInvoiceFeeGrossUpCeil(t *testing.T) {
	cases := []struct {
		name      string
		net       string
		rate      string
		wantFee   string
		wantTotal string
	}{
		{
			name:      "125 at 6 percent rounds up to 132.98",
			net:       "125.00",
			rate:      "6",
			wantFee:   "7.98",
			wantTotal: "132.98",
		},
		{
			name:      "exact division does not over-round",
			net:       "94.00",
			rate:      "6",
			wantFee:   "6.00",
			wantTotal: "100.00",
		},
		{
			name:      "158 at 10 percent rounds up to 175.56",
			net:       "158.00",
			rate:      "10",
			wantFee:   "17.56",
			wantTotal: "175.56",
		},
		{
			name:      "200 at 13 percent rounds up to 229.89",
			net:       "200.00",
			rate:      "13",
			wantFee:   "29.89",
			wantTotal: "229.89",
		},
		{
			name:      "662 at 6 percent rounds up to 704.26",
			net:       "662.00",
			rate:      "6",
			wantFee:   "42.26",
			wantTotal: "704.26",
		},
		{
			name:      "zero rate yields zero fee",
			net:       "125.00",
			rate:      "0",
			wantFee:   "0.00",
			wantTotal: "125.00",
		},
		{
			name:      "zero net yields zero fee",
			net:       "0.00",
			rate:      "6",
			wantFee:   "0.00",
			wantTotal: "0.00",
		},
		{
			name:      "rate above 99.99 is safely clamped",
			net:       "1.00",
			rate:      "100",
			wantFee:   "9999.00",
			wantTotal: "10000.00",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			net := decimal.RequireFromString(tc.net)
			rate := decimal.RequireFromString(tc.rate)
			fee := CalculateInvoiceFee(net, rate)
			total := normalizeOrderAmount(net.Add(fee))
			if fee.StringFixed(2) != tc.wantFee || total.StringFixed(2) != tc.wantTotal {
				t.Fatalf("net=%s rate=%s: got fee=%s total=%s, want fee=%s total=%s",
					tc.net, tc.rate, fee.StringFixed(2), total.StringFixed(2), tc.wantFee, tc.wantTotal)
			}
		})
	}
}
