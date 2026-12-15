package application

import (
	"time"

	"github.com/shopspring/decimal"

	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

// PriceService manages per-enterprise product/SKU exclusive prices and resolves live PricingBooks for orders.
type PriceService struct {
	store    enterprisecontract.Store
	products enterprisecontract.ProductLookup
	settings enterprisecontract.SettingPort
}

// NewPriceService creates a new PriceService.
func NewPriceService(
	store enterprisecontract.Store,
	products enterprisecontract.ProductLookup,
	settings enterprisecontract.SettingPort,
) *PriceService {
	return &PriceService{
		store:    store,
		products: products,
		settings: settings,
	}
}

var _ enterprisecontract.PricingResolver = (*PriceService)(nil)

// PriceUpsertInput represents one product- or SKU-level enterprise price rule.
type PriceUpsertInput struct {
	ProductID    uint
	SKUID        uint
	PriceAmount  decimal.Decimal
	DiscountRate decimal.Decimal
	StartsAt     *time.Time
	EndsAt       *time.Time
	IsActive     *bool
}

// EnrichedPriceView combines an EnterpriseProductPrice with product/SKU display metadata.
type EnrichedPriceView struct {
	enterprisedomain.EnterpriseProductPrice
	ProductSlug        string       `json:"product_slug,omitempty"`
	ProductTitle       jsonmap.JSON `json:"product_title,omitempty"`
	ProductPriceAmount money.Amount `json:"product_price_amount"`
	ProductActive      bool         `json:"product_active"`
	SKUCode            string       `json:"sku_code,omitempty"`
	SKUSpecValues      jsonmap.JSON `json:"sku_spec_values,omitempty"`
	SKUPriceAmount     money.Amount `json:"sku_price_amount"`
}

// ListEnterprisePrices returns all configured product/SKU price rules for an enterprise enriched with catalog info.
func (s *PriceService) ListEnterprisePrices(enterpriseID uint) ([]EnrichedPriceView, error) {
	ent, err := s.store.GetEnterpriseByID(enterpriseID)
	if err != nil {
		return nil, err
	}
	if ent == nil {
		return nil, enterprisecontract.ErrEnterpriseNotFound
	}
	prices, err := s.store.ListPricesByEnterprise(enterpriseID)
	if err != nil {
		return nil, err
	}
	return s.enrichPrices(prices), nil
}

// ListActiveEnterprisePrices returns currently effective product/SKU price rules for storefront display.
func (s *PriceService) ListActiveEnterprisePrices(enterpriseID uint, now time.Time) ([]EnrichedPriceView, error) {
	prices, err := s.store.ListActivePricesByEnterprise(enterpriseID, now)
	if err != nil {
		return nil, err
	}
	return s.enrichPrices(prices), nil
}

func (s *PriceService) enrichPrices(prices []enterprisedomain.EnterpriseProductPrice) []EnrichedPriceView {
	views := make([]EnrichedPriceView, 0, len(prices))
	if len(prices) == 0 {
		return views
	}
	var summaries map[[2]uint]enterprisecontract.ProductSummary
	if s.products != nil {
		pairs := make([][2]uint, 0, len(prices))
		for _, p := range prices {
			pairs = append(pairs, [2]uint{p.ProductID, p.SKUID})
		}
		if resolved, err := s.products.LookupSummaries(pairs); err == nil {
			summaries = resolved
		}
	}
	for _, p := range prices {
		v := EnrichedPriceView{EnterpriseProductPrice: p}
		if summaries != nil {
			if sum, ok := summaries[[2]uint{p.ProductID, p.SKUID}]; ok {
				v.ProductSlug = sum.Slug
				v.ProductTitle = sum.TitleJSON
				v.ProductPriceAmount = sum.PriceAmount
				v.ProductActive = sum.IsActive
				v.SKUCode = sum.SKUCode
				v.SKUSpecValues = sum.SKUSpecJSON
				v.SKUPriceAmount = sum.SKUPrice
			}
		}
		views = append(views, v)
	}
	return views
}

// BatchUpsertPrices validates and saves product/SKU enterprise price rules.
// Fixed PriceAmount and percentage DiscountRate are strictly mutually exclusive.
func (s *PriceService) BatchUpsertPrices(enterpriseID uint, inputs []PriceUpsertInput) error {
	ent, err := s.store.GetEnterpriseByID(enterpriseID)
	if err != nil {
		return err
	}
	if ent == nil {
		return enterprisecontract.ErrEnterpriseNotFound
	}
	if len(inputs) == 0 {
		return enterprisecontract.ErrPriceRuleInvalid
	}

	records := make([]enterprisedomain.EnterpriseProductPrice, 0, len(inputs))
	seenProducts := make(map[uint]struct{}, len(inputs))
	for _, in := range inputs {
		if in.ProductID == 0 {
			return enterprisecontract.ErrPriceRuleInvalid
		}
		hasFixed := in.PriceAmount.GreaterThan(decimal.Zero)
		hasRate := in.DiscountRate.GreaterThan(decimal.Zero)
		// Strictly mutually exclusive: exactly one of fixed PriceAmount or percentage DiscountRate.
		if hasFixed == hasRate {
			return enterprisecontract.ErrPriceRuleInvalid
		}
		if in.PriceAmount.IsNegative() || in.DiscountRate.IsNegative() {
			return enterprisecontract.ErrPriceRuleInvalid
		}
		if hasRate && (in.DiscountRate.LessThan(decimal.NewFromInt(1)) || in.DiscountRate.GreaterThanOrEqual(decimal.NewFromInt(100))) {
			return enterprisecontract.ErrPriceRuleInvalid
		}
		if in.StartsAt != nil && in.EndsAt != nil && in.EndsAt.Before(*in.StartsAt) {
			return enterprisecontract.ErrPriceRuleInvalid
		}
		if s.products != nil {
			if _, checked := seenProducts[in.ProductID]; !checked {
				exists, err := s.products.Exists(in.ProductID)
				if err != nil {
					return err
				}
				if !exists {
					return enterprisecontract.ErrProductNotFound
				}
				seenProducts[in.ProductID] = struct{}{}
			}
		}
		isActive := true
		if in.IsActive != nil {
			isActive = *in.IsActive
		}
		records = append(records, enterprisedomain.EnterpriseProductPrice{
			EnterpriseID: enterpriseID,
			ProductID:    in.ProductID,
			SKUID:        in.SKUID,
			PriceAmount:  money.FromDecimal(in.PriceAmount.Round(2)),
			DiscountRate: money.FromDecimal(in.DiscountRate.Round(2)),
			StartsAt:     in.StartsAt,
			EndsAt:       in.EndsAt,
			IsActive:     isActive,
		})
	}
	return s.store.UpsertPrices(enterpriseID, records)
}

// DeletePrice soft-deletes an enterprise product/SKU price rule.
func (s *PriceService) DeletePrice(enterpriseID, id uint) error {
	return s.store.DeletePrice(enterpriseID, id)
}

// LoadUserEnterpriseBook implements enterprisecontract.PricingResolver.
// Must be called BEFORE opening any order write transaction so SQLite MaxOpenConns=1 never deadlocks.
func (s *PriceService) LoadUserEnterpriseBook(userID uint) (*enterprisecontract.PricingBook, error) {
	if userID == 0 {
		return nil, nil
	}
	if s.settings != nil {
		if cfg, err := s.settings.GetEnterpriseSettings(); err == nil && !cfg.Enabled {
			return nil, nil
		}
	}
	v, err := s.store.GetVerificationByUserID(userID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if v == nil || v.Status != enterprisedomain.VerificationStatusVerified {
		return nil, nil
	}
	if v.ExpiresAt != nil && !v.ExpiresAt.After(now) {
		return nil, nil
	}
	ent, err := s.store.GetEnterpriseByID(v.EnterpriseID)
	if err != nil {
		return nil, err
	}
	if ent == nil || !ent.IsActive {
		return nil, nil
	}
	activePrices, err := s.store.ListActivePricesByEnterprise(ent.ID, now)
	if err != nil {
		return nil, err
	}
	rules := make(map[uint]map[uint]enterprisecontract.PriceRule, len(activePrices))
	for _, p := range activePrices {
		skuMap := rules[p.ProductID]
		if skuMap == nil {
			skuMap = make(map[uint]enterprisecontract.PriceRule)
			rules[p.ProductID] = skuMap
		}
		skuMap[p.SKUID] = enterprisecontract.PriceRule{
			ProductID: p.ProductID,
			SKUID:     p.SKUID,
			Fixed:     p.PriceAmount.Decimal,
			Rate:      p.DiscountRate.Decimal,
			StartsAt:  p.StartsAt,
			EndsAt:    p.EndsAt,
		}
	}
	return &enterprisecontract.PricingBook{
		EnterpriseID:   ent.ID,
		EnterpriseName: ent.NameJSON,
		BadgeText:      ent.BadgeTextJSON,
		DiscountRate:   ent.DiscountRate.Decimal,
		PriceStackMode: ent.PriceStackMode,
		Rules:          rules,
	}, nil
}
