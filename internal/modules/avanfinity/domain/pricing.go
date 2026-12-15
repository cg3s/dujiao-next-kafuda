package domain

import (
	"errors"
	"regexp"

	catalog "github.com/dujiao-next/internal/modules/catalog/product/contract"
	"github.com/shopspring/decimal"
)

var (
	ErrInvalid = errors.New("invalid simulation input")
	ErrClosed  = errors.New("simulation unavailable")
	ErrChanged = errors.New("stale simulation revision")
	ErrBudget  = errors.New("simulation budget exceeded")
	amount     = regexp.MustCompile(`^(0|[1-9][0-9]{0,7})(\.[0-9]{1,6})?$`)
)

func Parse(value string, precision int32) (decimal.Decimal, error) {
	if !amount.MatchString(value) {
		return decimal.Zero, ErrInvalid
	}
	v, err := decimal.NewFromString(value)
	if err != nil || v.Exponent() < -precision {
		return decimal.Zero, ErrInvalid
	}
	return v, nil
}

type Quote struct {
	Plan         string `json:"plan"`
	Country      string `json:"country"`
	Currency     string `json:"currency"`
	AmountUSD    string `json:"amount_usd"`
	ServiceFee   string `json:"service_fee"`
	OpenFee      string `json:"open_fee"`
	RechargeRate string `json:"recharge_rate"`
	Minimum      string `json:"minimum"`
	Maximum      string `json:"maximum"`
	FX           string `json:"fx"`
	Restricted   bool   `json:"restricted"`
}

func (q Quote) Code() string { return "AV-" + q.Plan + "-" + q.Country + "-" + q.Currency }

type Price struct {
	FundingUSD    string `json:"funding_usd"`
	FundingFeeUSD string `json:"funding_fee_usd"`
	DebitUSD      string `json:"debit_usd"`
	CostCNY       string `json:"cost_cny"`
	SaleCNY       string `json:"sale_cny"`
}

type Pricing struct {
	Percent   string `json:"percent"`
	MaxMarkup string `json:"max_markup"`
}

func (p Pricing) Rule() (catalog.DirectPricing, error) {
	percent, err := Parse(p.Percent, 2)
	if err != nil {
		return nil, err
	}
	cap, err := Parse(p.MaxMarkup, 2)
	if err != nil {
		return nil, err
	}
	policy := catalog.NewDirectPricing(percent, cap)
	if !policy.Valid() {
		return nil, ErrInvalid
	}
	return policy, nil
}

// Estimate is for synthetic, confirmed pairs only. AmountUSD is the plan
// estimate. The funded principal includes a reserve and is not a second cost.
func (q Quote) Estimate(policy catalog.DirectPricing, override *string) (Price, error) {
	if q.Restricted || q.Plan == "" || len(q.Country) != 2 || len(q.Currency) != 3 || policy == nil || !policy.Valid() {
		return Price{}, ErrInvalid
	}
	var pct *decimal.Decimal
	if override != nil {
		v, err := Parse(*override, 2)
		if err != nil {
			return Price{}, err
		}
		pct = &v
	}
	var price, service, open, rate, min, max, fx decimal.Decimal
	for _, v := range []struct {
		raw       string
		target    *decimal.Decimal
		precision int32
	}{
		{q.AmountUSD, &price, 6}, {q.ServiceFee, &service, 4}, {q.OpenFee, &open, 4}, {q.RechargeRate, &rate, 6},
		{q.Minimum, &min, 4}, {q.Maximum, &max, 4}, {q.FX, &fx, 6},
	} {
		parsed, err := Parse(v.raw, v.precision)
		if err != nil {
			return Price{}, err
		}
		*v.target = parsed
	}
	if !price.IsPositive() || !fx.IsPositive() || rate.GreaterThan(decimal.NewFromInt(1)) {
		return Price{}, ErrInvalid
	}
	funding := decimal.Max(min, price.Add(decimal.NewFromInt(3))).RoundCeil(2)
	if funding.GreaterThan(max) {
		return Price{}, ErrInvalid
	}
	fee := funding.Mul(rate).RoundCeil(4)
	fees := open.Add(fee).Add(service)
	cost := price.Add(fees).Mul(fx).Round(2)
	if !cost.IsPositive() {
		return Price{}, ErrInvalid
	}
	sale := policy.Price(cost, decimal.Zero, pct)
	return Price{FundingUSD: funding.StringFixed(2), FundingFeeUSD: fee.StringFixed(4),
		DebitUSD: funding.Add(fees).StringFixed(4), CostCNY: cost.StringFixed(2), SaleCNY: sale.StringFixed(2)}, nil
}
