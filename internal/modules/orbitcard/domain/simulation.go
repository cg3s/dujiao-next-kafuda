package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// Only synthetic inputs can reach this pricing function. A region returned
// by the real API supplies no list price or card spending ceiling.
type SimQuote struct {
	ServiceCode       string `json:"service_code"`
	PlanType          string `json:"plan_type"`
	Name              string `json:"name"`
	Category          string `json:"category"`
	Region            string `json:"region"`
	SeatConfiguration string `json:"seat_configuration,omitempty"`
	AmountUSD         string `json:"amount_usd,omitempty"`
	DepositUSD        string `json:"deposit_usd,omitempty"`
	ServiceFeeUSDT    string `json:"service_fee_usdt"`
}

type Pricing struct {
	ServiceFeeUSDT string `json:"service_fee_usdt"`
	OpenFeeUSD     string `json:"open_fee_usd"`
	FundingBPS     int    `json:"funding_bps"`
	PaymentBPS     int    `json:"payment_bps"`
	Shares         int    `json:"shares"`
	MarkupPercent  string `json:"markup_percent"`
}

type SKU struct {
	SimQuote
	Code          string  `json:"code"`
	Pricing       Pricing `json:"pricing"`
	Available     bool    `json:"available"`
	CostCNY       string  `json:"cost_cny,omitempty"`
	SaleCNY       string  `json:"sale_cny,omitempty"`
	SubtotalCNY   string  `json:"subtotal_cny,omitempty"`
	PaymentFeeCNY string  `json:"payment_fee_cny,omitempty"`
}

func simDecimal(s string) (decimal.Decimal, error) {
	a, err := ParseAmount(s)
	if err != nil || len(s) > 12 {
		return decimal.Zero, ErrInvalid
	}
	v, err := a.Decimal()
	if err != nil || !v.Equal(v.Round(8)) || v.GreaterThan(decimal.NewFromInt(1_000_000)) {
		return decimal.Zero, ErrInvalid
	}
	return v, nil
}

// SimPrice keeps the USD card cost separate from the USDT fee and defers
// rounding until after the opening fee has been divided among accounts.
func SimPrice(code string, q SimQuote, p Pricing) (SKU, error) {
	if p.Shares < 1 || p.Shares > 3 || p.FundingBPS < 0 || p.FundingBPS > 10000 || p.PaymentBPS < 0 || p.PaymentBPS > 10000 {
		return SKU{}, ErrInvalid
	}
	if q.Category == "credits" {
		p.Shares = 1
	}
	service, e1 := simDecimal(p.ServiceFeeUSDT)
	open, e2 := simDecimal(p.OpenFeeUSD)
	mark, e3 := simDecimal(p.MarkupPercent)
	if e1 != nil || e2 != nil || e3 != nil || !mark.Equal(mark.Round(2)) {
		return SKU{}, ErrInvalid
	}
	sku := SKU{SimQuote: q, Code: code, Pricing: p}
	if q.AmountUSD == "" || q.DepositUSD == "" {
		return sku, nil
	}
	base, e1 := simDecimal(q.AmountUSD)
	deposit, e2 := simDecimal(q.DepositUSD)
	if e1 != nil || e2 != nil || !base.IsPositive() {
		return SKU{}, ErrInvalid
	}
	usd, usdt := decimal.New(720, -2), decimal.New(718, -2)
	n := decimal.NewFromInt(int64(p.Shares))
	funding := deposit.Mul(decimal.New(int64(p.FundingBPS), -4))
	subtotal := base.Add(funding).Mul(n).Add(open).Mul(usd).Add(service.Mul(usdt).Mul(n))
	fee := subtotal.Mul(decimal.New(int64(p.PaymentBPS), -4))
	cost := subtotal.Add(fee).DivRound(n, 2)
	sku.SubtotalCNY = subtotal.DivRound(n, 2).StringFixed(2)
	sku.PaymentFeeCNY = fee.DivRound(n, 2).StringFixed(2)
	sku.CostCNY = cost.StringFixed(2)
	sku.SaleCNY = cost.Add(cost.Mul(mark).Shift(-2)).Ceil().StringFixed(2)
	sku.Available = cost.IsPositive()
	return sku, nil
}

// The simulation uses separate tables and IDs. It cannot reference customer
// records, payment channels, product_skus or the production order ledger.
type Workspace struct {
	Actor    uint       `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Version  uint64     `json:"version"`
	SKUs     []SKU      `gorm:"serializer:json;type:json" json:"skus"`
	Cart     []string   `gorm:"serializer:json;type:json" json:"cart"`
	Orders   []SimOrder `gorm:"serializer:json;type:json" json:"orders"`
	SyncedAt *time.Time `json:"synced_at"`
}

func (Workspace) TableName() string { return "orbitcard_simulations" }

type SimOrder struct {
	ID                    uint       `json:"id"`
	OrderNo               string     `json:"order_no"`
	ChildNo               string     `json:"child_no"`
	Buyer                 string     `json:"buyer"`
	Scenario              string     `json:"scenario"`
	SKU                   SKU        `json:"sku"`
	Stage                 string     `json:"stage"`
	FeeStatus             FeeStatus  `json:"fee_status"`
	SubscriptionCancelled *bool      `json:"subscription_cancelled"`
	CardID                uint       `json:"card_id,omitempty"`
	Delivered             bool       `json:"delivered"`
	VerificationRound     int        `json:"verification_round,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	CompletedAt           *time.Time `json:"completed_at,omitempty"`
}
