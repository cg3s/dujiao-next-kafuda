package application

import (
	"context"
	"strings"
	"sync"
	"time"

	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
)

type DirectCommerceOptions struct {
	Catalog      *DirectCatalogService
	SalesEnabled bool
	ProductCode  string
	MaxCostCents int64
	WorkerReady  func(context.Context) bool
}

type DirectCommerceService struct {
	mu      sync.RWMutex
	options DirectCommerceOptions
}

func NewDirectCommerceService(options DirectCommerceOptions) *DirectCommerceService {
	return &DirectCommerceService{options: options}
}

func (s *DirectCommerceService) UpdatePolicy(salesEnabled bool, productCode string, maxCostCents int64) {
	if s == nil {
		return
	}
	s.mu.Lock()
	s.options.SalesEnabled = salesEnabled
	s.options.ProductCode = strings.TrimSpace(productCode)
	s.options.MaxCostCents = maxCostCents
	s.mu.Unlock()
}

func (s *DirectCommerceService) currentOptions() DirectCommerceOptions {
	s.mu.RLock()
	opt := s.options
	s.mu.RUnlock()
	return opt
}

func (s *DirectCommerceService) SKUOptions(ctx context.Context) ([]c.SKUOption, error) {
	opt := s.currentOptions()
	if opt.Catalog == nil {
		return nil, d.ErrDirectInvalidCatalog
	}
	catalog, err := opt.Catalog.Cached(ctx)
	if err != nil {
		return nil, err
	}
	if catalog == nil {
		return nil, d.ErrDirectInvalidCatalog
	}
	options := CatalogSKUOptions(catalog)
	for i := range options {
		options[i].AutomaticPricing = opt.Catalog.fxRates != nil
	}
	return options, nil
}

func (s *DirectCommerceService) SKUOptionsForUpdate(reader c.CatalogForUpdate) ([]c.SKUOption, error) {
	opt := s.currentOptions()
	if reader == nil || opt.Catalog == nil {
		return nil, d.ErrDirectInvalidCatalog
	}
	catalog, err := reader.GetCatalogForUpdate(opt.Catalog.profile)
	if err != nil {
		return nil, err
	}
	if catalog == nil {
		return nil, d.ErrDirectInvalidCatalog
	}
	options := CatalogSKUOptions(catalog)
	for i := range options {
		options[i].AutomaticPricing = opt.Catalog.fxRates != nil
	}
	return options, nil
}

func CatalogSKUOptions(catalog *d.DirectCatalog) []c.SKUOption {
	if catalog == nil {
		return []c.SKUOption{}
	}
	result := make([]c.SKUOption, 0, len(catalog.Options))
	for _, entry := range catalog.Options {
		result = append(result, c.SKUOption{
			SKUCode:             c.SKUCode(entry.Plan, entry.Country),
			Plan:                entry.Plan,
			Country:             entry.Country,
			Label:               entry.Label,
			Currency:            entry.Currency,
			EstimatedLocalMinor: entry.EstimatedLocalMinor,
			EstimatedCostCNY:    entry.EstimatedCostCNY,
			CostBreakdown:       entry.CostBreakdown,
			LocalExponent:       entry.LocalExponent,
			Available:           catalog.Enabled && entry.Available,
			CatalogRevision:     catalog.Revision(entry.Plan, entry.Country),
		})
	}
	return result
}

func (s *DirectCommerceService) PurchaseTerms(ctx context.Context, plan, country string, reviewedRevision uint64) (*c.PurchaseTerms, error) {
	opt := s.currentOptions()
	if directSalesBlockReasonWith(ctx, opt) != "" {
		return nil, c.ErrQuoteUnavailable
	}
	catalog, err := opt.Catalog.Cached(ctx)
	if err != nil {
		return nil, err
	}
	if catalog == nil || !catalog.Available(plan, country, time.Now()) || catalog.Revision(plan, country) != reviewedRevision {
		return nil, c.ErrQuoteUnavailable
	}
	if _, ok := catalog.CardAllowed(opt.ProductCode); !ok {
		return nil, c.ErrQuotePolicy
	}
	entry, ok := catalog.FindOption(plan, country)
	if !ok || !entry.Available {
		return nil, c.ErrQuoteUnavailable
	}
	return &c.PurchaseTerms{
		Plan:           entry.Plan,
		Country:        entry.Country,
		Currency:       entry.Currency,
		Product:        entry.Product,
		ProductCode:    opt.ProductCode,
		PaymentProfile: catalog.Profile,
		MaxCostCents:   opt.MaxCostCents,
	}, nil
}

func (s *DirectCommerceService) SyncCatalog(ctx context.Context) (bool, error) {
	if s == nil {
		return false, nil
	}
	opt := s.currentOptions()
	if opt.Catalog == nil {
		return false, nil
	}
	synced, err := opt.Catalog.SyncOnDemand(ctx, DefaultVisitCatalogSyncMinInterval)
	return synced != nil, err
}

func (s *DirectCommerceService) PurchasableSKURevisions(ctx context.Context) (map[string]uint64, error) {
	opt := s.currentOptions()
	if directSalesBlockReasonWith(ctx, opt) != "" {
		return nil, nil
	}
	catalog, err := opt.Catalog.Cached(ctx)
	if err != nil {
		return nil, err
	}
	if catalog == nil || !catalog.Enabled || !time.Now().Before(catalog.ExpiresAt) {
		return nil, nil
	}
	if _, ok := catalog.CardAllowed(opt.ProductCode); !ok {
		return nil, nil
	}
	revisions := make(map[string]uint64, len(catalog.Options))
	for _, option := range catalog.Options {
		if option.Available {
			revisions[c.SKUCode(option.Plan, option.Country)] = catalog.Revision(option.Plan, option.Country)
		}
	}
	return revisions, nil
}

func (s *DirectCommerceService) SalesBlockReason(ctx context.Context) string {
	return directSalesBlockReasonWith(ctx, s.currentOptions())
}

func directSalesBlockReasonWith(ctx context.Context, opt DirectCommerceOptions) string {
	switch {
	case !opt.SalesEnabled:
		return "sales_disabled"
	case opt.Catalog == nil || opt.ProductCode == "" || opt.MaxCostCents <= 0:
		return "merchant_policy_incomplete"
	case opt.WorkerReady == nil:
		return "fulfillment_not_wired"
	case !opt.WorkerReady(ctx):
		return "worker_not_ready"
	default:
		return ""
	}
}

func (s *DirectCommerceService) CatalogSalesBlockReason(ctx context.Context, catalog *d.DirectCatalog) string {
	opt := s.currentOptions()
	if reason := directSalesBlockReasonWith(ctx, opt); reason != "" {
		return reason
	}
	switch {
	case catalog == nil || !time.Now().Before(catalog.ExpiresAt):
		return "catalog_stale"
	case !catalog.Enabled:
		return "catalog_disabled"
	default:
		if _, ok := catalog.CardAllowed(opt.ProductCode); !ok {
			return "card_product_unavailable"
		}
		return ""
	}
}
