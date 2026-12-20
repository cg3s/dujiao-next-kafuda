package contract

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"math"
	"strings"
	"time"

	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// A bindable directory row is not authorization to sell or to debit a card.
type SKUOption struct {
	SKUCode             string               `json:"sku_code"`
	Plan                string               `json:"plan"`
	Country             string               `json:"country"`
	Label               string               `json:"label"`
	Currency            string               `json:"currency,omitempty"`
	QuotedAmount        string               `json:"quoted_amount,omitempty"`
	USDTApproximated    bool                 `json:"usdt_estimated,omitempty"`
	USDCNY              float64              `json:"usd_cny,omitempty"`
	USDTCNY             float64              `json:"usdt_cny,omitempty"`
	EstimatedLocalMinor *int64               `json:"estimated_local_minor,omitempty"`
	LocalExponent       *int                 `json:"local_exponent,omitempty"`
	EstimatedCostCNY    *float64             `json:"estimated_cost_cny,omitempty"`
	CostBreakdown       *money.CostBreakdown `json:"cost_breakdown,omitempty"`
	Available           bool                 `json:"available"`
	CatalogRevision     uint64               `json:"catalog_revision"`
	AutomaticPricing    bool                 `json:"-"`
}

func OptionKey(plan, country string) string {
	return strings.TrimSpace(plan) + "\x00" + strings.TrimSpace(country)
}

func SKUCode(plan, country string) string {
	code := "OC-" + strings.ToUpper(plan) + "-" + strings.ToUpper(country)
	// Avoid collisions between punctuation variants and identifiers differing only in case.
	if len(code) <= 64 && strings.ToLower(plan) == plan && !strings.ContainsAny(plan, ".:") {
		return code
	}
	hash := sha256.Sum256([]byte(OptionKey(plan, country)))
	return "OC_" + hex.EncodeToString(hash[:28])
}

func CatalogCostsCNY(options []SKUOption) map[string]decimal.Decimal {
	costs := make(map[string]decimal.Decimal, len(options))
	for _, o := range options {
		if !o.Available || o.EstimatedCostCNY == nil {
			continue
		}
		v := *o.EstimatedCostCNY
		if v > 0 && !math.IsInf(v, 0) && !math.IsNaN(v) {
			if cost := decimal.NewFromFloat(v).Round(2); cost.IsPositive() {
				costs[OptionKey(o.Plan, o.Country)] = cost
			}
		}
	}
	return costs
}

type FXRateProvider interface {
	RatesToCNY(context.Context) (map[string]float64, time.Time, error)
}
