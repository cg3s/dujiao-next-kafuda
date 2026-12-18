package money

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/shopspring/decimal"
)

func TestCatalogCostAppliesPaymentFeeToUnroundedSubtotal(t *testing.T) {
	cost := CatalogCost{
		BaseUSD: decimal.NewFromInt(10), ServiceUSD: decimal.New(20, -2),
		OpenUSD: decimal.NewFromInt(1), OpenFeeShares: 3,
		FundingFeeUSD: decimal.New(10, -2), PaymentFeeRateBPS: 10_000,
	}
	// 8 × (10 + 0.20 + 1/3 + 0.10) = 85.0666… . Rounding before
	// applying the channel fee would incorrectly return 170.14.
	total, b := cost.EstimateCNY(8)
	if total != 170.13 || b == nil || b.OpenFeeCNY.String() != "2.67" || b.PaymentFeeCNY.String() != "85.07" {
		t.Fatalf("incorrect total or fees: %v %+v", total, b)
	}
	if b.PaymentEstimate(decimal.NewFromFloat(total)).String() != "85.06" || b.SubtotalCNY.String() != "85.07" {
		t.Fatal("accounting must recover the rounded pre-channel subtotal")
	}
	cost.PaymentFeeRateBPS = 0
	total, b = cost.EstimateCNY(8)
	if total != 85.07 || b == nil || b.PaymentFeeRateBPS == nil || *b.PaymentFeeRateBPS != 0 || !b.PaymentFeeCNY.IsZero() {
		t.Fatalf("missing explicit zero fee: %v %+v", total, b)
	}
}

func TestCatalogCostRejectsInvalidEstimates(t *testing.T) {
	cost := CatalogCost{BaseUSD: decimal.NewFromInt(1), OpenFeeShares: 1}
	for _, rate := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if total, b := cost.EstimateCNY(rate); total != 0 || b != nil {
			t.Errorf("accepted invalid FX rate %v", rate)
		}
	}
	for _, invalid := range []CatalogCost{
		{BaseUSD: cost.BaseUSD, OpenFeeShares: 0},
		{BaseUSD: cost.BaseUSD, OpenFeeShares: 1, PaymentFeeRateBPS: 10_001},
		{BaseUSD: cost.BaseUSD, OpenFeeShares: 1, FundingFeeUSD: decimal.NewFromInt(-1)},
	} {
		if total, b := invalid.EstimateCNY(7); total != 0 || b != nil {
			t.Errorf("accepted invalid catalog cost %+v", invalid)
		}
	}
}

func TestFromDecimalRoundsToTwoPlaces(t *testing.T) {
	amount := FromDecimal(decimal.RequireFromString("12.345"))
	if got := amount.String(); got != "12.35" {
		t.Fatalf("String() = %q, want 12.35", got)
	}
}

func TestAmountJSONContract(t *testing.T) {
	amount := FromDecimal(decimal.RequireFromString("7.1"))
	encoded, err := json.Marshal(amount)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if string(encoded) != `"7.10"` {
		t.Fatalf("marshal = %s, want quoted fixed precision", encoded)
	}

	for _, input := range []string{`"9.876"`, `9.876`} {
		var decoded Amount
		if err := json.Unmarshal([]byte(input), &decoded); err != nil {
			t.Fatalf("unmarshal %s: %v", input, err)
		}
		if got := decoded.String(); got != "9.88" {
			t.Fatalf("unmarshal %s = %q, want 9.88", input, got)
		}
	}
}

func TestAmountDatabaseValueAndScanRoundTrip(t *testing.T) {
	amount := FromDecimal(decimal.RequireFromString("123.456"))
	value, err := amount.Value()
	if err != nil {
		t.Fatalf("value: %v", err)
	}
	var decoded Amount
	if err := decoded.Scan(value); err != nil {
		t.Fatalf("scan: %v", err)
	}
	if decoded.String() != "123.46" {
		t.Fatalf("round trip = %q, want 123.46", decoded.String())
	}
}
