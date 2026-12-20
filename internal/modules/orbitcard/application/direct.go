package application

import (
	"context"
	"math"
	"time"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// SalesEnabled is an operator preference only. Neither merchant API keys
// nor card permissions authorize a subscription on behalf of a buyer.
type DirectCatalog struct {
	Options        []c.SKUOption   `json:"options"`
	Pricing        d.DirectPricing `json:"pricing"`
	Ready          bool            `json:"ready"`
	SalesEffective bool            `json:"sales_effective"`
}

func (s *Service) WithPricingFX(fx c.FXRateProvider) *Service {
	s.fx = fx
	return s
}

func (s *Service) Pricing(ctx context.Context, actor uint) (d.DirectPricing, error) {
	if actor == 0 {
		return d.DirectPricing{}, d.ErrForbidden
	}
	cfg, err := s.store.Settings(ctx)
	return cfg.PricingPolicy(), err
}

func (s *Service) ConfigurePricing(ctx context.Context, actor uint, in d.DirectPricing) (d.DirectPricing, error) {
	if actor == 0 {
		return d.DirectPricing{}, d.ErrForbidden
	}
	if !in.Valid() {
		return d.DirectPricing{}, d.ErrInvalid
	}
	err := s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		if cfg.PricingPolicy().Version != in.Version {
			return d.ErrConflict
		}
		if !cfg.Enabled || cfg.Mode != d.ModeProduction || cfg.Scope == "" {
			return d.ErrBlocked
		}
		if in.CardProductCode != "" && in.CardProductCode != cfg.Pricing.CardProductCode {
			row, err := r.Snapshot(d.SnapshotKey{Scope: cfg.Scope, Mode: cfg.Mode, Resource: "products"})
			if err != nil {
				return err
			}
			if row == nil || row.Version != cfg.Version || row.Content.Products == nil || findProduct(*row.Content.Products, in.CardProductCode) == nil {
				return d.ErrInvalid
			}
		}
		in.Version++
		cfg.Pricing = in
		return s.audit(r, actor, "direct_pricing", "", in.Version)
	})
	if err != nil {
		return d.DirectPricing{}, err
	}
	return in, nil
}

func (s *Service) DirectCatalog(ctx context.Context, actor uint) (DirectCatalog, error) {
	if actor == 0 {
		return DirectCatalog{}, d.ErrForbidden
	}
	cfg, err := s.store.Settings(ctx)
	if err != nil {
		return DirectCatalog{}, err
	}
	result := DirectCatalog{Pricing: cfg.PricingPolicy(), Options: []c.SKUOption{}}
	if cfg.Mode != d.ModeProduction || !s.forSettings(cfg).status(cfg).Enabled {
		return result, nil
	}
	rows, err := s.store.CatalogSnapshots(ctx, cfg.Scope, cfg.Mode, cfg.Version)
	if err != nil {
		return DirectCatalog{}, err
	}
	current, err := s.store.Settings(ctx)
	if err != nil {
		return DirectCatalog{}, err
	}
	if cfg.Version != current.Version || cfg.PricingPolicy().Version != current.PricingPolicy().Version {
		return DirectCatalog{}, d.ErrConflict
	}
	result.Options = directOptions(current, rows, s.now())
	return result, nil
}

// Called by product writes inside the product transaction. No network,
// config reload or global DB access is permitted here.
func (s *Service) SKUOptionsForUpdate(tx any) ([]c.SKUOption, error) {
	cfg, rows, err := s.store.CatalogForUpdate(tx)
	if err != nil {
		return nil, err
	}
	if cfg.Mode != d.ModeProduction || !cfg.Enabled || cfg.Scope == "" {
		return nil, nil
	}
	return directOptions(cfg, rows, s.now()), nil
}

func findProduct(rows []d.CardProduct, code string) *d.CardProduct {
	for i := range rows {
		if code != "" && rows[i].ProductCode == code {
			return &rows[i]
		}
	}
	return nil
}

// Only the rates used by this batch are saved. A rate lookup failure must
// never erase a product price or cause a quote from another region to be used.
func (s *Service) pricingFX(ctx context.Context, cfg d.Settings, rows []d.StoredSnapshot) *d.CatalogFX {
	fx := &d.CatalogFX{PricingVersion: cfg.PricingPolicy().Version, Rates: map[string]float64{"CNY": 1}}
	need := map[string]bool{"USD": true, "USDT": true}
	quoted := false
	for _, row := range rows {
		if row.Content.Products != nil {
			for _, p := range *row.Content.Products {
				need[p.Currency] = true
			}
		}
		if row.Content.Regions != nil {
			for _, region := range *row.Content.Regions {
				if region.QuotedAmount != "" && region.QuotedCurrency != "" {
					need[region.QuotedCurrency] = true
					quoted = true
				}
			}
		}
	}
	if !quoted || s.fx == nil || cfg.Mode != d.ModeProduction {
		return fx
	}
	rates, updated, err := s.fx.RatesToCNY(ctx)
	if err != nil {
		return fx
	}
	for currency := range need {
		rate := rates[currency]
		if currency != "" && currency != "CNY" && rate > 0 && !math.IsInf(rate, 0) && !math.IsNaN(rate) {
			fx.Rates[currency] = rate
		}
	}
	if source, ok := s.fx.(interface{ FXSource() string }); ok {
		fx.Source = source.FXSource()
	}
	fx.UpdatedAt = updated.UTC()
	return fx
}

// An operator may still bind a disabled SKU when a price is missing. A
// standalone resource read, partial failure, expired batch or edited policy
// cannot combine old and new observations into a new price.
func directOptions(cfg d.Settings, rows []d.StoredSnapshot, now time.Time) []c.SKUOption {
	out := []c.SKUOption{}
	var marker, plans, products *d.StoredSnapshot
	regions := map[string]*d.StoredSnapshot{}
	for i := range rows {
		row := &rows[i]
		if row.Version != cfg.Version || row.Scope != cfg.Scope || row.Mode != d.ModeProduction {
			continue
		}
		switch row.Resource {
		case "plans":
			plans = row
		case "products":
			products = row
		case "regions":
			regions[row.PlanType] = row
		case "catalog":
			marker = row
		}
	}
	if plans == nil || plans.Content.Plans == nil || !plans.Content.Plans.Enabled {
		return out
	}
	pricing := cfg.PricingPolicy()
	fresh := marker != nil && marker.Content.Direct != nil && marker.Content.Direct.PricingVersion == pricing.Version && pricing.Valid() &&
		marker.Sequence == plans.Sequence && marker.Sequence != 0 && marker.FetchedAt.Add(time.Duration(catalogPolicy(cfg).TTLSeconds)*time.Second).After(now)
	var card *d.CardProduct
	if fresh && products != nil && products.Sequence == marker.Sequence && products.Content.Products != nil {
		card = findProduct(*products.Content.Products, pricing.CardProductCode)
	}
	for _, plan := range plans.Content.Plans.Plans {
		row := regions[plan.Type]
		if row == nil || row.Content.Regions == nil {
			continue
		}
		for _, reg := range *row.Content.Regions {
			option := c.SKUOption{SKUCode: c.SKUCode(plan.Type, reg.Code), Plan: plan.Type, Country: reg.Code, Label: plan.Name,
				Currency: reg.QuotedCurrency, QuotedAmount: reg.QuotedAmount, CatalogRevision: row.Sequence, AutomaticPricing: true}
			if fresh && row.Sequence == marker.Sequence && (!plan.RequiresSeatQuantity || plan.SeatConfiguration != "") &&
				(pricing.CardProductCode == "" || card != nil) {
				priceOption(&option, plan, card, pricing, *marker.Content.Direct)
			}
			out = append(out, option)
		}
	}
	return out
}

func supplierFee(source *d.Amount, currency string, rates map[string]float64) (decimal.Decimal, bool) {
	if source == nil {
		return decimal.Zero, false
	}
	amount, err := source.Decimal()
	rate := rates[currency]
	if currency == "USDT" && rate <= 0 {
		rate = rates["USD"]
	}
	if err != nil || (amount.IsPositive() && rate <= 0) {
		return decimal.Zero, false
	}
	return amount.Mul(decimal.NewFromFloat(rate)), true
}

func priceOption(opt *c.SKUOption, plan d.Plan, card *d.CardProduct, p d.DirectPricing, fx d.CatalogFX) {
	raw, err := d.ParseAmount(opt.QuotedAmount)
	if err != nil || fx.Rates[opt.Currency] <= 0 {
		return
	}
	amount, err := raw.Decimal()
	if err != nil || !amount.IsPositive() {
		return
	}
	base := amount.Mul(decimal.NewFromFloat(fx.Rates[opt.Currency]))
	opt.USDCNY, opt.USDTCNY = fx.Rates["USD"], fx.Rates["USDT"]
	if opt.USDTCNY <= 0 && opt.USDCNY > 0 {
		opt.USDTCNY = opt.USDCNY
		opt.USDTApproximated = true
	}
	var service, opening, funding decimal.Decimal
	if p.ServiceFeeUSDT != "" {
		service = decimal.RequireFromString(p.ServiceFeeUSDT)
	} else {
		if !plan.FeeConfigured || plan.ServiceFee == nil {
			return
		}
		service, err = plan.ServiceFee.Decimal()
		if err != nil {
			return
		}
	}
	if service.IsPositive() && opt.USDTCNY <= 0 {
		return
	}
	service = service.Mul(decimal.NewFromFloat(opt.USDTCNY))
	var ok bool
	if p.OpenCardFee != "" {
		opening = decimal.RequireFromString(p.OpenCardFee)
		if opening.IsPositive() && opt.USDCNY <= 0 {
			return
		}
		opening = opening.Mul(decimal.NewFromFloat(opt.USDCNY))
	} else if card == nil {
		return
	} else if opening, ok = supplierFee(card.OpenCardFee, card.Currency, fx.Rates); !ok {
		return
	}
	if p.RechargeFeePercent != "" {
		funding = base.Mul(decimal.RequireFromString(p.RechargeFeePercent).Shift(-2))
	} else if card == nil {
		return
	} else if funding, ok = supplierFee(card.RechargeFee, card.Currency, fx.Rates); !ok {
		return
	}

	// All terms are already in CNY. Use the shared subtotal and fee allocator
	// with a unit multiplier so that thirds are rounded only on the final total.
	cost, detail := (money.CatalogCost{BaseUSD: base, ServiceUSD: service, OpenUSD: opening, FundingFeeUSD: funding,
		OpenFeeShares: p.AccountsPerCard, PaymentFeeRateBPS: int(decimal.RequireFromString(p.PaymentFeePercent).Shift(2).IntPart())}).EstimateCNY(1)
	if detail == nil || cost >= 1e12 {
		return
	}
	detail.FXCurrency, detail.FXAmount, detail.FXRate = opt.Currency, opt.QuotedAmount, fx.Rates[opt.Currency]
	detail.FXSource = fx.Source
	if !fx.UpdatedAt.IsZero() {
		detail.FXUpdatedAt = &fx.UpdatedAt
	}
	if p.RechargeFeePercent != "" {
		rate, _ := decimal.RequireFromString(p.RechargeFeePercent).Shift(2).Float64()
		detail.FundingFeeRateBPS = &rate
		if opt.USDCNY > 0 {
			detail.FundingAmountUSD = base.DivRound(decimal.NewFromFloat(opt.USDCNY), 6).String()
		}
	}
	opt.Available = true
	opt.EstimatedCostCNY = &cost
	opt.CostBreakdown = detail
}
