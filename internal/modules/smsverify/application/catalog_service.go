package application

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/smsverify/contract"
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/shopspring/decimal"
)

// CatalogService manages upstream catalog sync, pricing markup, and buyer-safe catalog queries.
type CatalogService struct {
	store  contract.Store
	config *ConfigService
}

func NewCatalogService(store contract.Store, config *ConfigService) *CatalogService {
	return &CatalogService{store: store, config: config}
}

func computeSalePrice(cost, markupPercent, minPrice decimal.Decimal) decimal.Decimal {
	factor := decimal.NewFromInt(1).Add(markupPercent.Div(decimal.NewFromInt(100)))
	sale := cost.Mul(factor).Round(2)
	if sale.LessThan(minPrice) {
		sale = minPrice.Round(2)
	}
	if sale.LessThanOrEqual(decimal.Zero) {
		sale = decimal.RequireFromString("0.01")
	}
	return sale
}

func toCodeSet(raw jsonmap.JSON) map[string]struct{} {
	codes := extractCodes(raw)
	if len(codes) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(codes))
	for _, c := range codes {
		set[strings.ToLower(strings.TrimSpace(c))] = struct{}{}
	}
	return set
}

// SyncCatalog fetches offers from upstream, applies markup & allowlists, and persists snapshot.
func (s *CatalogService) SyncCatalog(ctx context.Context) ([]contract.CatalogServiceItem, error) {
	gw, setting, err := s.config.BuildGateway()
	if err != nil {
		return nil, err
	}
	rawEntries, err := gw.FetchCatalog(ctx)
	if err != nil {
		return nil, err
	}

	svcAllow := toCodeSet(setting.ServiceAllowlistJSON)
	countryAllow := toCodeSet(setting.CountryAllowlistJSON)

	type agg struct {
		code      string
		name      string
		countries []contract.CatalogCountryOffer
		minPrice  decimal.Decimal
		stock     int
	}
	bySvc := map[string]*agg{}

	for _, entry := range rawEntries {
		svcCode := strings.ToLower(strings.TrimSpace(entry.ServiceCode))
		countryCode := strings.ToLower(strings.TrimSpace(entry.CountryCode))
		if svcCode == "" || countryCode == "" || entry.Stock <= 0 {
			continue
		}
		if len(svcAllow) > 0 {
			if _, ok := svcAllow[svcCode]; !ok {
				continue
			}
		}
		if len(countryAllow) > 0 {
			if _, ok := countryAllow[countryCode]; !ok {
				continue
			}
		}
		sale := computeSalePrice(entry.Cost, setting.MarkupPercent.Decimal, setting.MinPrice.Decimal)
		bucket, ok := bySvc[svcCode]
		if !ok {
			name := strings.TrimSpace(entry.ServiceName)
			if name == "" {
				name = strings.ToUpper(svcCode)
			}
			bucket = &agg{
				code:     svcCode,
				name:     name,
				minPrice: sale,
			}
			bySvc[svcCode] = bucket
		}
		if sale.LessThan(bucket.minPrice) {
			bucket.minPrice = sale
		}
		bucket.stock += entry.Stock
		cName := strings.TrimSpace(entry.CountryName)
		if cName == "" {
			cName = strings.ToUpper(countryCode)
		}
		bucket.countries = append(bucket.countries, contract.CatalogCountryOffer{
			CountryCode: countryCode,
			CountryName: cName,
			CostAmount:  entry.Cost.Round(4).StringFixed(4),
			SaleAmount:  sale.StringFixed(2),
			Currency:    setting.Currency,
			Stock:       entry.Stock,
		})
	}

	services := make([]contract.CatalogServiceItem, 0, len(bySvc))
	for _, bucket := range bySvc {
		sort.Slice(bucket.countries, func(i, j int) bool {
			pi, _ := decimal.NewFromString(bucket.countries[i].SaleAmount)
			pj, _ := decimal.NewFromString(bucket.countries[j].SaleAmount)
			if !pi.Equal(pj) {
				return pi.LessThan(pj)
			}
			return bucket.countries[i].CountryName < bucket.countries[j].CountryName
		})
		services = append(services, contract.CatalogServiceItem{
			ServiceCode: bucket.code,
			ServiceName: bucket.name,
			MinPrice:    bucket.minPrice.StringFixed(2),
			Currency:    setting.Currency,
			TotalStock:  bucket.stock,
			Countries:   bucket.countries,
		})
	}
	sort.Slice(services, func(i, j int) bool {
		if services[i].TotalStock != services[j].TotalStock {
			return services[i].TotalStock > services[j].TotalStock
		}
		return services[i].ServiceName < services[j].ServiceName
	})

	rawBytes, err := json.Marshal(services)
	if err != nil {
		return nil, err
	}
	var genericItems []interface{}
	if err := json.Unmarshal(rawBytes, &genericItems); err != nil {
		return nil, err
	}
	now := time.Now()
	if err := s.store.SaveCatalogCache(&domain.CatalogCache{
		Profile:      domain.DefaultProfile,
		ServicesJSON: jsonmap.JSON{"items": genericItems},
		SyncedAt:     &now,
	}); err != nil {
		return nil, err
	}
	return services, nil
}

func (s *CatalogService) loadCachedCatalog() ([]contract.CatalogServiceItem, *time.Time, error) {
	cache, err := s.store.GetCatalogCache(domain.DefaultProfile)
	if err != nil || cache == nil || cache.ServicesJSON == nil {
		return []contract.CatalogServiceItem{}, nil, err
	}
	raw, err := json.Marshal(cache.ServicesJSON["items"])
	if err != nil {
		return []contract.CatalogServiceItem{}, cache.SyncedAt, nil
	}
	var items []contract.CatalogServiceItem
	if err := json.Unmarshal(raw, &items); err != nil {
		return []contract.CatalogServiceItem{}, cache.SyncedAt, nil
	}
	return items, cache.SyncedAt, nil
}

// GetAdminCatalog returns the cached catalog with cost amounts for admin inspection.
func (s *CatalogService) GetAdminCatalog() ([]contract.CatalogServiceItem, *time.Time, error) {
	return s.loadCachedCatalog()
}

// ListPublicServices returns white-labeled service summaries (without cost prices).
func (s *CatalogService) ListPublicServices() ([]contract.CatalogServiceItem, error) {
	if !s.config.IsEnabled() {
		return nil, contract.ErrDisabled
	}
	items, _, err := s.loadCachedCatalog()
	if err != nil {
		return nil, err
	}
	out := make([]contract.CatalogServiceItem, 0, len(items))
	for _, svc := range items {
		out = append(out, contract.CatalogServiceItem{
			ServiceCode: svc.ServiceCode,
			ServiceName: svc.ServiceName,
			MinPrice:    svc.MinPrice,
			Currency:    svc.Currency,
			TotalStock:  svc.TotalStock,
		})
	}
	return out, nil
}

// ListServiceCountries returns buyer-safe country offers (strips cost_amount).
func (s *CatalogService) ListServiceCountries(serviceCode string) ([]contract.CatalogCountryOffer, error) {
	if !s.config.IsEnabled() {
		return nil, contract.ErrDisabled
	}
	code := strings.ToLower(strings.TrimSpace(serviceCode))
	items, _, err := s.loadCachedCatalog()
	if err != nil {
		return nil, err
	}
	for _, svc := range items {
		if svc.ServiceCode == code {
			offers := make([]contract.CatalogCountryOffer, 0, len(svc.Countries))
			for _, c := range svc.Countries {
				offers = append(offers, contract.CatalogCountryOffer{
					CountryCode: c.CountryCode,
					CountryName: c.CountryName,
					SaleAmount:  c.SaleAmount,
					Currency:    c.Currency,
					Stock:       c.Stock,
				})
			}
			return offers, nil
		}
	}
	return nil, contract.ErrServiceUnavailable
}

// FindOffer resolves cached pricing for (serviceCode, countryCode).
func (s *CatalogService) FindOffer(serviceCode, countryCode string) (svcName string, offer contract.CatalogCountryOffer, ok bool, err error) {
	items, _, err := s.loadCachedCatalog()
	if err != nil {
		return "", contract.CatalogCountryOffer{}, false, err
	}
	sc := strings.ToLower(strings.TrimSpace(serviceCode))
	cc := strings.ToLower(strings.TrimSpace(countryCode))
	for _, svc := range items {
		if svc.ServiceCode != sc {
			continue
		}
		for _, c := range svc.Countries {
			if c.CountryCode == cc {
				return svc.ServiceName, c, true, nil
			}
		}
	}
	return "", contract.CatalogCountryOffer{}, false, nil
}
