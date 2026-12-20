package domain

import (
	"regexp"
	"time"

	"github.com/shopspring/decimal"
)

// DirectPricing affects only shop estimates. Empty supplier fee overrides
// mean "follow the selected upstream quote"; "0" is an explicit waiver.
type DirectPricing struct {
	Version            uint64 `json:"version"`
	SalesEnabled       bool   `json:"sales_enabled"`
	CardProductCode    string `json:"card_product_code"`
	AccountsPerCard    int    `json:"accounts_per_card"`
	ServiceFeeUSDT     string `json:"service_fee_usdt"`
	OpenCardFee        string `json:"open_card_fee"`
	RechargeFeePercent string `json:"recharge_fee_percent"`
	PaymentFeePercent  string `json:"payment_fee_percent"`
}

type CatalogFX struct {
	PricingVersion uint64
	Rates          map[string]float64
	Source         string
	UpdatedAt      time.Time
}

func (cfg Settings) PricingPolicy() DirectPricing {
	if cfg.Pricing.Version == 0 {
		return DirectPricing{Version: 1, AccountsPerCard: 3, PaymentFeePercent: "0"}
	}
	return cfg.Pricing
}

var (
	pricingFee     = regexp.MustCompile(`^[0-9]{1,6}(\.[0-9]{1,6})?$`)
	pricingPercent = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,2})?$`)
	productCode    = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

func (p DirectPricing) Valid() bool {
	if p.Version == 0 || p.AccountsPerCard < 1 || p.AccountsPerCard > 3 || p.PaymentFeePercent == "" ||
		(p.CardProductCode != "" && !productCode.MatchString(p.CardProductCode)) {
		return false
	}
	for _, amount := range []string{p.ServiceFeeUSDT, p.OpenCardFee} {
		if amount == "" {
			continue
		}
		if !pricingFee.MatchString(amount) || decimal.RequireFromString(amount).GreaterThan(decimal.NewFromInt(100000)) {
			return false
		}
	}
	for _, pct := range []string{p.RechargeFeePercent, p.PaymentFeePercent} {
		if pct == "" {
			continue
		}
		if !pricingPercent.MatchString(pct) || decimal.RequireFromString(pct).GreaterThan(decimal.NewFromInt(100)) {
			return false
		}
	}
	return true
}
