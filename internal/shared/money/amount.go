// Package money provides the shared, database-safe monetary value object used
// across bounded contexts.
package money

import (
	"database/sql/driver"
	"encoding/json"
	"math"
	"time"

	"github.com/shopspring/decimal"
)

// Amount stores monetary values at two-decimal precision.
type Amount struct {
	decimal.Decimal
}

// CostBreakdown records the conversion used by a cost estimate. The total is
// rounded independently of these display amounts. A nil fee was not applied.
type CostBreakdown struct {
	BaseCNY           Amount     `json:"base_cny"`
	ServiceFeeCNY     *Amount    `json:"service_fee_cny,omitempty"`
	OpenFeeCNY        *Amount    `json:"open_fee_cny,omitempty"`
	OpenFeeShares     int        `json:"open_fee_shares,omitempty"`
	FundingFeeCNY     *Amount    `json:"funding_fee_cny,omitempty"`
	FundingAmountUSD  string     `json:"funding_amount_usd,omitempty"`
	FundingFeeRateBPS *float64   `json:"funding_fee_rate_bps,omitempty"`
	SubtotalCNY       *Amount    `json:"subtotal_cny,omitempty"`
	PaymentFeeCNY     *Amount    `json:"payment_fee_cny,omitempty"`
	PaymentFeeRateBPS *int       `json:"payment_fee_rate_bps,omitempty"`
	FXCurrency        string     `json:"fx_currency"`
	FXAmount          string     `json:"fx_amount"`
	FXRate            float64    `json:"fx_rate"`
	FXSource          string     `json:"fx_source,omitempty"`
	FXUpdatedAt       *time.Time `json:"fx_updated_at,omitempty"`
}

// CatalogCost contains the effective supplier fees for one catalog quote.
// Only OpenUSD is shared across subscriptions.
type CatalogCost struct {
	BaseUSD, ServiceUSD, OpenUSD, FundingFeeUSD decimal.Decimal
	OpenFeeShares, PaymentFeeRateBPS            int
}

// EstimateCNY applies the channel fee once to the subtotal, before SKU markup.
// Keep the divisor until the final rounding, even for thirds of an opening fee.
func (c CatalogCost) EstimateCNY(usdRate float64) (float64, *CostBreakdown) {
	if usdRate <= 0 || math.IsNaN(usdRate) || math.IsInf(usdRate, 0) ||
		!c.BaseUSD.IsPositive() || c.ServiceUSD.IsNegative() || c.OpenUSD.IsNegative() || c.FundingFeeUSD.IsNegative() ||
		c.OpenFeeShares < 1 || c.OpenFeeShares > 3 || c.PaymentFeeRateBPS < 0 || c.PaymentFeeRateBPS > 10_000 {
		return 0, nil
	}
	rate := decimal.NewFromFloat(usdRate)
	n := decimal.NewFromInt(int64(c.OpenFeeShares))
	subtotal := c.BaseUSD.Add(c.ServiceUSD).Add(c.FundingFeeUSD).Mul(n).Add(c.OpenUSD).Mul(rate)
	payment := subtotal.Mul(decimal.New(int64(c.PaymentFeeRateBPS), -4))
	total, _ := subtotal.Add(payment).DivRound(n, 2).Float64()
	if total <= 0 || math.IsInf(total, 0) {
		return 0, nil
	}
	return total, &CostBreakdown{
		BaseCNY:           FromDecimal(c.BaseUSD.Mul(rate)),
		ServiceFeeCNY:     new(FromDecimal(c.ServiceUSD.Mul(rate))),
		OpenFeeCNY:        new(FromDecimal(c.OpenUSD.Mul(rate).DivRound(n, 2))),
		OpenFeeShares:     c.OpenFeeShares,
		FundingFeeCNY:     new(FromDecimal(c.FundingFeeUSD.Mul(rate))),
		SubtotalCNY:       new(FromDecimal(subtotal.DivRound(n, 2))),
		PaymentFeeCNY:     new(FromDecimal(payment.DivRound(n, 2))),
		PaymentFeeRateBPS: new(c.PaymentFeeRateBPS),
		FXCurrency:        "USD",
		FXAmount:          c.BaseUSD.StringFixed(2),
		FXRate:            usdRate,
	}
}

// PaymentEstimate returns the part of the rounded SKU cost to exclude when
// accounting for actual channel fees. The displayed fee may differ by one cent.
func (b *CostBreakdown) PaymentEstimate(total decimal.Decimal) Amount {
	if b == nil || b.PaymentFeeRateBPS == nil || *b.PaymentFeeRateBPS <= 0 ||
		b.SubtotalCNY == nil || b.SubtotalCNY.IsNegative() || total.LessThan(b.SubtotalCNY.Decimal) {
		return FromDecimal(decimal.Zero)
	}
	return FromDecimal(total.Sub(b.SubtotalCNY.Decimal))
}

// SetFXMetadata captures the provider's publication time, not the catalog sync time.
func (b *CostBreakdown) SetFXMetadata(provider any, updatedAt time.Time) {
	if b == nil || b.FXCurrency == "CNY" {
		return
	}
	if source, ok := provider.(interface{ FXSource() string }); ok {
		b.FXSource = source.FXSource()
	}
	if !updatedAt.IsZero() {
		stamp := updatedAt.UTC()
		b.FXUpdatedAt = &stamp
	}
}

// FromDecimal creates an Amount rounded to two decimal places.
func FromDecimal(amount decimal.Decimal) Amount {
	return Amount{Decimal: amount.Round(2)}
}

// MarshalJSON emits a fixed two-decimal string to avoid floating-point loss.
func (m Amount) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.Decimal.Round(2).StringFixed(2))
}

// UnmarshalJSON accepts either a JSON string or a JSON number.
func (m *Amount) UnmarshalJSON(data []byte) error {
	if len(data) == 0 {
		return nil
	}
	if data[0] == '"' {
		var value string
		if err := json.Unmarshal(data, &value); err != nil {
			return err
		}
		parsed, err := decimal.NewFromString(value)
		if err != nil {
			return err
		}
		m.Decimal = parsed.Round(2)
		return nil
	}
	var value float64
	if err := json.Unmarshal(data, &value); err != nil {
		return err
	}
	m.Decimal = decimal.NewFromFloat(value).Round(2)
	return nil
}

// Value implements driver.Valuer.
func (m Amount) Value() (driver.Value, error) {
	return m.Decimal.Round(2).Value()
}

// Scan implements sql.Scanner.
func (m *Amount) Scan(value any) error {
	if err := m.Decimal.Scan(value); err != nil {
		return err
	}
	m.Decimal = m.Decimal.Round(2)
	return nil
}

// String returns a fixed two-decimal representation.
func (m Amount) String() string {
	return m.Decimal.Round(2).StringFixed(2)
}

// CalculatePaymentFeeRefundAmount 按累计退款比例分摊手续费，最终退款吸收尾差且不超过原手续费。
func CalculatePaymentFeeRefundAmount(
	paymentAmount, paymentFee, refundedPrincipalBefore, refundedFeeBefore, refundAmount decimal.Decimal,
) decimal.Decimal {
	paymentAmount = paymentAmount.Round(2)
	paymentFee = paymentFee.Round(2)
	refundedPrincipalBefore = refundedPrincipalBefore.Round(2)
	refundedFeeBefore = refundedFeeBefore.Round(2)
	refundAmount = refundAmount.Round(2)
	if paymentAmount.LessThanOrEqual(decimal.Zero) ||
		paymentFee.LessThanOrEqual(decimal.Zero) ||
		refundAmount.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero
	}

	if refundedPrincipalBefore.IsNegative() {
		refundedPrincipalBefore = decimal.Zero
	}
	if refundedFeeBefore.IsNegative() {
		refundedFeeBefore = decimal.Zero
	}
	if refundedPrincipalBefore.GreaterThan(paymentAmount) {
		refundedPrincipalBefore = paymentAmount
	}
	if refundedFeeBefore.GreaterThan(paymentFee) {
		refundedFeeBefore = paymentFee
	}

	cumulativePrincipal := refundedPrincipalBefore.Add(refundAmount)
	if cumulativePrincipal.GreaterThan(paymentAmount) {
		cumulativePrincipal = paymentAmount
	}
	targetRefundedFee := paymentFee.Mul(cumulativePrincipal).Div(paymentAmount).Round(2)
	if cumulativePrincipal.GreaterThanOrEqual(paymentAmount) {
		targetRefundedFee = paymentFee
	}

	current := targetRefundedFee.Sub(refundedFeeBefore).Round(2)
	if current.IsNegative() {
		return decimal.Zero
	}
	remaining := paymentFee.Sub(refundedFeeBefore).Round(2)
	if current.GreaterThan(remaining) {
		return remaining
	}
	return current
}
