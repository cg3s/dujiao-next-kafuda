package application

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dujiao-next/internal/modules/smsverify/contract"
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/shopspring/decimal"
)

// AdminCatalogSnapshot holds both the filtered storefront catalog and full upstream options for admin selection.
type AdminCatalogSnapshot struct {
	Items              []contract.CatalogServiceItem    `json:"items"`
	AvailableServices  []contract.AdminAvailableService `json:"available_services"`
	AvailableCountries []contract.AdminAvailableCountry `json:"available_countries"`
	SyncedAt           *time.Time                       `json:"synced_at,omitempty"`
}

type cachedRawEntry struct {
	ServiceCode string `json:"service_code"`
	ServiceName string `json:"service_name"`
	CountryCode string `json:"country_code"`
	CountryName string `json:"country_name"`
	Cost        string `json:"cost"`
	Stock       int    `json:"stock"`
}

const defaultCatalogMemoryTTL = 30 * time.Second

type cachedOfferLookup struct {
	serviceName string
	offer       contract.CatalogCountryOffer
}

type catalogMemorySnapshot struct {
	loadedAt       time.Time
	syncedAt       *time.Time
	cacheMetadata  *domain.CatalogCacheMetadata
	items          []contract.CatalogServiceItem
	publicServices []contract.CatalogServiceItem
	countriesBySvc map[string][]contract.CatalogCountryOffer
	offersByKey    map[string]cachedOfferLookup
}

// CatalogService manages upstream catalog sync, currency exchange + markup pricing, and buyer-safe queries.
type CatalogService struct {
	store     contract.Store
	config    *ConfigService
	memMu     sync.RWMutex
	mem       *catalogMemorySnapshot
	memTTL    time.Duration
	refreshMu sync.Mutex
}

func NewCatalogService(store contract.Store, config *ConfigService) *CatalogService {
	return &CatalogService{
		store:  store,
		config: config,
		memTTL: defaultCatalogMemoryTTL,
	}
}

// InvalidateCache clears the in-process catalog snapshot cache so the next read reloads from storage.
func (s *CatalogService) InvalidateCache() {
	if s == nil {
		return
	}
	s.memMu.Lock()
	s.mem = nil
	s.memMu.Unlock()
}

func buildMemorySnapshot(items []contract.CatalogServiceItem, metadata *domain.CatalogCacheMetadata, loadedAt time.Time) *catalogMemorySnapshot {
	pubServices := make([]contract.CatalogServiceItem, 0, len(items))
	countriesBySvc := make(map[string][]contract.CatalogCountryOffer, len(items))
	offersByKey := make(map[string]cachedOfferLookup)
	for _, svc := range items {
		code := strings.ToLower(strings.TrimSpace(svc.ServiceCode))
		pubServices = append(pubServices, contract.CatalogServiceItem{
			ServiceCode: svc.ServiceCode,
			ServiceName: svc.ServiceName,
			FeaturedKey: svc.FeaturedKey,
			MinPrice:    svc.MinPrice,
			Currency:    svc.Currency,
			TotalStock:  svc.TotalStock,
		})
		offers := make([]contract.CatalogCountryOffer, 0, len(svc.Countries))
		for _, c := range svc.Countries {
			offers = append(offers, contract.CatalogCountryOffer{
				CountryCode: c.CountryCode,
				CountryName: c.CountryName,
				SaleAmount:  c.SaleAmount,
				Currency:    c.Currency,
				Stock:       c.Stock,
			})
			cc := strings.ToLower(strings.TrimSpace(c.CountryCode))
			if code != "" && cc != "" {
				offersByKey[code+"\x00"+cc] = cachedOfferLookup{
					serviceName: svc.ServiceName,
					offer:       c,
				}
			}
		}
		if code != "" {
			countriesBySvc[code] = offers
		}
	}
	var syncedCopy *time.Time
	if metadata != nil && metadata.SyncedAt != nil {
		t := *metadata.SyncedAt
		syncedCopy = &t
	}
	return &catalogMemorySnapshot{
		loadedAt:       loadedAt,
		syncedAt:       syncedCopy,
		cacheMetadata:  cloneCatalogMetadata(metadata),
		items:          items,
		publicServices: pubServices,
		countriesBySvc: countriesBySvc,
		offersByKey:    offersByKey,
	}
}

func (s *CatalogService) setMemorySnapshot(items []contract.CatalogServiceItem, metadata *domain.CatalogCacheMetadata) {
	if s == nil {
		return
	}
	snap := buildMemorySnapshot(items, metadata, time.Now())
	s.memMu.Lock()
	s.mem = snap
	s.memMu.Unlock()
}

func (s *CatalogService) getMemorySnapshot() (*catalogMemorySnapshot, error) {
	ttl := s.memTTL
	if ttl <= 0 {
		ttl = defaultCatalogMemoryTTL
	}
	s.memMu.RLock()
	cached := s.mem
	s.memMu.RUnlock()
	if cached != nil && time.Since(cached.loadedAt) < ttl {
		return cached, nil
	}

	// Serialize cold loads and TTL checks so concurrent requests cannot all pull
	// and decode the same large catalog. All other snapshot writers use memMu too.
	s.memMu.Lock()
	defer s.memMu.Unlock()
	cached = s.mem
	if cached != nil && time.Since(cached.loadedAt) < ttl {
		return cached, nil
	}
	if cached != nil {
		metadata, err := s.store.GetCatalogCacheMetadata(domain.DefaultProfile)
		if err != nil {
			return nil, err
		}
		if sameCatalogMetadata(cached.cacheMetadata, metadata) {
			next := *cached
			next.loadedAt = time.Now()
			s.mem = &next
			return &next, nil
		}
		if metadata == nil {
			s.mem = buildMemorySnapshot([]contract.CatalogServiceItem{}, nil, time.Now())
			return s.mem, nil
		}
	}

	items, metadata, err := s.loadCachedCatalogFromStore()
	if err != nil {
		return nil, err
	}
	snap := buildMemorySnapshot(items, metadata, time.Now())
	s.mem = snap
	return snap, nil
}

func cloneCatalogMetadata(metadata *domain.CatalogCacheMetadata) *domain.CatalogCacheMetadata {
	if metadata == nil {
		return nil
	}
	copy := *metadata
	if metadata.SyncedAt != nil {
		syncedAt := *metadata.SyncedAt
		copy.SyncedAt = &syncedAt
	}
	return &copy
}

func sameCatalogMetadata(left, right *domain.CatalogCacheMetadata) bool {
	if left == nil || right == nil {
		return left == right
	}
	// PostgreSQL stores timestamps at microsecond precision; the write adapter's
	// in-memory timestamp may still contain nanoseconds until the next DB read.
	if left.Profile != right.Profile || !left.UpdatedAt.Truncate(time.Microsecond).Equal(right.UpdatedAt.Truncate(time.Microsecond)) {
		return false
	}
	if left.SyncedAt == nil || right.SyncedAt == nil {
		return left.SyncedAt == right.SyncedAt
	}
	return left.SyncedAt.Truncate(time.Microsecond).Equal(right.SyncedAt.Truncate(time.Microsecond))
}

func computeSalePrice(cost, exchangeRate decimal.Decimal, markupMode string, markupPercent, markupAmount, minPrice decimal.Decimal) decimal.Decimal {
	if exchangeRate.LessThanOrEqual(decimal.Zero) {
		exchangeRate = decimal.NewFromInt(1)
	}
	base := cost.Mul(exchangeRate)
	var sale decimal.Decimal
	if strings.EqualFold(strings.TrimSpace(markupMode), domain.MarkupModeFixed) {
		sale = base.Add(markupAmount).Round(2)
	} else {
		factor := decimal.NewFromInt(1).Add(markupPercent.Div(decimal.NewFromInt(100)))
		sale = base.Mul(factor).Round(2)
	}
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

// detectFeaturedServiceKey identifies the core AI/account services (OpenAI, Google, Claude)
// across both SMS-Man numeric IDs (via title) and SMS-Activate short codes (dr, go, acl).
func detectFeaturedServiceKey(serviceCode, serviceName string) string {
	code := strings.ToLower(strings.TrimSpace(serviceCode))
	name := strings.ToLower(strings.TrimSpace(serviceName))
	switch {
	case code == "dr" || code == "openai" || code == "chatgpt" || strings.Contains(name, "openai") || strings.Contains(name, "chatgpt"):
		return "openai"
	case code == "acl" || code == "claude" || code == "anthropic" || strings.Contains(name, "claude") || strings.Contains(name, "anthropic"):
		return "claude"
	case code == "go" || code == "google" || code == "gmail" || strings.Contains(name, "google") || strings.Contains(name, "gmail"):
		return "google"
	default:
		return ""
	}
}

func featuredRank(key string) int {
	switch key {
	case "openai":
		return 1
	case "google":
		return 2
	case "claude":
		return 3
	default:
		return 100
	}
}

func matchesServiceAllowlist(svcCode, featuredKey string, allow map[string]struct{}) bool {
	if len(allow) == 0 {
		return true
	}
	if _, ok := allow[strings.ToLower(strings.TrimSpace(svcCode))]; ok {
		return true
	}
	if featuredKey != "" {
		if _, ok := allow[featuredKey]; ok {
			return true
		}
	}
	return false
}

func buildSnapshotFromEntries(rawEntries []contract.ProviderCatalogEntry, setting *domain.Setting) ([]contract.CatalogServiceItem, []contract.AdminAvailableService, []contract.AdminAvailableCountry) {
	svcAllow := toCodeSet(setting.ServiceAllowlistJSON)
	countryAllow := toCodeSet(setting.CountryAllowlistJSON)
	rate := setting.ExchangeRate.Decimal
	if rate.LessThanOrEqual(decimal.Zero) {
		rate = defaultExchangeRateFor(setting.UpstreamCurrency, setting.Currency)
	}
	upstreamCurr := strings.ToUpper(strings.TrimSpace(setting.UpstreamCurrency))
	if upstreamCurr == "" {
		upstreamCurr = "USD"
	}

	type svcBucket struct {
		code         string
		name         string
		featuredKey  string
		countries    []contract.CatalogCountryOffer
		allCountries map[string]struct{}
		minCost      decimal.Decimal
		minSaleAll   decimal.Decimal
		minSalePub   decimal.Decimal
		hasPub       bool
		allStock     int
		pubStock     int
		selected     bool
	}
	type countryBucket struct {
		code  string
		name  string
		stock int
	}

	bySvc := map[string]*svcBucket{}
	byCountry := map[string]*countryBucket{}

	for _, entry := range rawEntries {
		svcCode := strings.ToLower(strings.TrimSpace(entry.ServiceCode))
		countryCode := strings.ToLower(strings.TrimSpace(entry.CountryCode))
		if svcCode == "" || countryCode == "" || entry.Stock <= 0 || entry.Cost.LessThanOrEqual(decimal.Zero) {
			continue
		}
		name := strings.TrimSpace(entry.ServiceName)
		if name == "" {
			name = strings.ToUpper(svcCode)
		}
		cName := strings.TrimSpace(entry.CountryName)
		if cName == "" {
			cName = strings.ToUpper(countryCode)
		}

		cBucket, ok := byCountry[countryCode]
		if !ok {
			cBucket = &countryBucket{code: countryCode, name: cName}
			byCountry[countryCode] = cBucket
		}
		cBucket.stock += entry.Stock

		sale := computeSalePrice(
			entry.Cost,
			rate,
			setting.MarkupMode,
			setting.MarkupPercent.Decimal,
			setting.MarkupAmount.Decimal,
			setting.MinPrice.Decimal,
		)
		fKey := detectFeaturedServiceKey(svcCode, name)
		selected := matchesServiceAllowlist(svcCode, fKey, svcAllow)

		bucket, ok := bySvc[svcCode]
		if !ok {
			bucket = &svcBucket{
				code:         svcCode,
				name:         name,
				featuredKey:  fKey,
				allCountries: map[string]struct{}{},
				minCost:      entry.Cost,
				minSaleAll:   sale,
				selected:     selected,
			}
			bySvc[svcCode] = bucket
		}
		if entry.Cost.LessThan(bucket.minCost) {
			bucket.minCost = entry.Cost
		}
		if sale.LessThan(bucket.minSaleAll) {
			bucket.minSaleAll = sale
		}
		bucket.allStock += entry.Stock
		bucket.allCountries[countryCode] = struct{}{}

		if !selected {
			continue
		}
		if len(countryAllow) > 0 {
			if _, ok := countryAllow[countryCode]; !ok {
				continue
			}
		}
		if !bucket.hasPub || sale.LessThan(bucket.minSalePub) {
			bucket.minSalePub = sale
			bucket.hasPub = true
		}
		bucket.pubStock += entry.Stock
		bucket.countries = append(bucket.countries, contract.CatalogCountryOffer{
			CountryCode:      countryCode,
			CountryName:      cName,
			CostAmount:       entry.Cost.Round(4).StringFixed(4),
			UpstreamCurrency: upstreamCurr,
			SaleAmount:       sale.StringFixed(2),
			Currency:         setting.Currency,
			Stock:            entry.Stock,
		})
	}

	services := make([]contract.CatalogServiceItem, 0, len(bySvc))
	availableServices := make([]contract.AdminAvailableService, 0, len(bySvc))

	for _, bucket := range bySvc {
		availableServices = append(availableServices, contract.AdminAvailableService{
			ServiceCode:      bucket.code,
			ServiceName:      bucket.name,
			FeaturedKey:      bucket.featuredKey,
			MinCost:          bucket.minCost.Round(4).StringFixed(4),
			UpstreamCurrency: upstreamCurr,
			MinSale:          bucket.minSaleAll.StringFixed(2),
			Currency:         setting.Currency,
			TotalStock:       bucket.allStock,
			CountryCount:     len(bucket.allCountries),
			Selected:         bucket.selected,
		})
		if !bucket.selected || len(bucket.countries) == 0 {
			continue
		}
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
			FeaturedKey: bucket.featuredKey,
			MinPrice:    bucket.minSalePub.StringFixed(2),
			Currency:    setting.Currency,
			TotalStock:  bucket.pubStock,
			Countries:   bucket.countries,
		})
	}

	sort.Slice(services, func(i, j int) bool {
		ri, rj := featuredRank(services[i].FeaturedKey), featuredRank(services[j].FeaturedKey)
		if ri != rj {
			return ri < rj
		}
		if services[i].TotalStock != services[j].TotalStock {
			return services[i].TotalStock > services[j].TotalStock
		}
		return services[i].ServiceName < services[j].ServiceName
	})

	sort.Slice(availableServices, func(i, j int) bool {
		ri, rj := featuredRank(availableServices[i].FeaturedKey), featuredRank(availableServices[j].FeaturedKey)
		if ri != rj {
			return ri < rj
		}
		if availableServices[i].Selected != availableServices[j].Selected {
			return availableServices[i].Selected
		}
		if availableServices[i].TotalStock != availableServices[j].TotalStock {
			return availableServices[i].TotalStock > availableServices[j].TotalStock
		}
		return availableServices[i].ServiceName < availableServices[j].ServiceName
	})

	availableCountries := make([]contract.AdminAvailableCountry, 0, len(byCountry))
	for _, cb := range byCountry {
		availableCountries = append(availableCountries, contract.AdminAvailableCountry{
			CountryCode: cb.code,
			CountryName: cb.name,
			TotalStock:  cb.stock,
		})
	}
	sort.Slice(availableCountries, func(i, j int) bool {
		if availableCountries[i].TotalStock != availableCountries[j].TotalStock {
			return availableCountries[i].TotalStock > availableCountries[j].TotalStock
		}
		return availableCountries[i].CountryName < availableCountries[j].CountryName
	})

	return services, availableServices, availableCountries
}

func marshalToGenericSlice(v interface{}) ([]interface{}, error) {
	rawBytes, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var generic []interface{}
	if err := json.Unmarshal(rawBytes, &generic); err != nil {
		return nil, err
	}
	return generic, nil
}

func (s *CatalogService) persistCatalogCache(
	rawEntries []contract.ProviderCatalogEntry,
	items []contract.CatalogServiceItem,
	availableServices []contract.AdminAvailableService,
	availableCountries []contract.AdminAvailableCountry,
	syncedAt *time.Time,
) (*domain.CatalogCacheMetadata, error) {
	rawCache := make([]cachedRawEntry, 0, len(rawEntries))
	for _, e := range rawEntries {
		rawCache = append(rawCache, cachedRawEntry{
			ServiceCode: e.ServiceCode,
			ServiceName: e.ServiceName,
			CountryCode: e.CountryCode,
			CountryName: e.CountryName,
			Cost:        e.Cost.String(),
			Stock:       e.Stock,
		})
	}
	itemsGeneric, err := marshalToGenericSlice(items)
	if err != nil {
		return nil, err
	}
	availSvcGeneric, err := marshalToGenericSlice(availableServices)
	if err != nil {
		return nil, err
	}
	availCountryGeneric, err := marshalToGenericSlice(availableCountries)
	if err != nil {
		return nil, err
	}
	rawGeneric, err := marshalToGenericSlice(rawCache)
	if err != nil {
		return nil, err
	}
	cache := &domain.CatalogCache{
		Profile: domain.DefaultProfile,
		ServicesJSON: jsonmap.JSON{
			"items":               itemsGeneric,
			"available_services":  availSvcGeneric,
			"available_countries": availCountryGeneric,
			"raw_entries":         rawGeneric,
		},
		SyncedAt: syncedAt,
	}
	if err := s.store.SaveCatalogCache(cache); err != nil {
		return nil, err
	}
	return &domain.CatalogCacheMetadata{Profile: cache.Profile, SyncedAt: cache.SyncedAt, UpdatedAt: cache.UpdatedAt}, nil
}

// SyncCatalog fetches offers from upstream, applies currency exchange + markup & allowlists, and persists snapshot.
func (s *CatalogService) SyncCatalog(ctx context.Context) (*AdminCatalogSnapshot, error) {
	gw, setting, err := s.config.BuildGateway()
	if err != nil {
		return nil, err
	}
	rawEntries, err := gw.FetchCatalog(ctx)
	if err != nil {
		return nil, err
	}

	items, availableServices, availableCountries := buildSnapshotFromEntries(rawEntries, setting)
	now := time.Now()
	metadata, err := s.persistCatalogCache(rawEntries, items, availableServices, availableCountries, &now)
	if err != nil {
		return nil, err
	}
	s.setMemorySnapshot(items, metadata)
	return &AdminCatalogSnapshot{
		Items:              items,
		AvailableServices:  availableServices,
		AvailableCountries: availableCountries,
		SyncedAt:           &now,
	}, nil
}

// RecomputeFromCache re-applies current pricing, exchange rate, and service/country allowlists
// onto the last synced raw upstream snapshot without making an upstream network call.
func (s *CatalogService) RecomputeFromCache() (*AdminCatalogSnapshot, error) {
	cache, err := s.store.GetCatalogCache(domain.DefaultProfile)
	if err != nil || cache == nil || cache.ServicesJSON == nil {
		return nil, err
	}
	rawField, ok := cache.ServicesJSON["raw_entries"]
	if !ok || rawField == nil {
		return nil, nil
	}
	rawBytes, err := json.Marshal(rawField)
	if err != nil {
		return nil, nil
	}
	var cached []cachedRawEntry
	if err := json.Unmarshal(rawBytes, &cached); err != nil || len(cached) == 0 {
		return nil, nil
	}
	rawEntries := make([]contract.ProviderCatalogEntry, 0, len(cached))
	for _, r := range cached {
		cost, err := decimal.NewFromString(strings.TrimSpace(r.Cost))
		if err != nil || cost.LessThanOrEqual(decimal.Zero) {
			continue
		}
		rawEntries = append(rawEntries, contract.ProviderCatalogEntry{
			ServiceCode: r.ServiceCode,
			ServiceName: r.ServiceName,
			CountryCode: r.CountryCode,
			CountryName: r.CountryName,
			Cost:        cost,
			Stock:       r.Stock,
		})
	}
	setting, err := s.config.LoadSetting()
	if err != nil {
		return nil, err
	}
	items, availableServices, availableCountries := buildSnapshotFromEntries(rawEntries, setting)
	metadata, err := s.persistCatalogCache(rawEntries, items, availableServices, availableCountries, cache.SyncedAt)
	if err != nil {
		return nil, err
	}
	s.setMemorySnapshot(items, metadata)
	return &AdminCatalogSnapshot{
		Items:              items,
		AvailableServices:  availableServices,
		AvailableCountries: availableCountries,
		SyncedAt:           cache.SyncedAt,
	}, nil
}

func decodeSliceField[T any](m jsonmap.JSON, key string) []T {
	if m == nil {
		return []T{}
	}
	val, ok := m[key]
	if !ok || val == nil {
		return []T{}
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return []T{}
	}
	var out []T
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []T{}
	}
	return out
}

func (s *CatalogService) loadCachedCatalogFromStore() ([]contract.CatalogServiceItem, *domain.CatalogCacheMetadata, error) {
	cache, err := s.store.GetCatalogCache(domain.DefaultProfile)
	if err != nil || cache == nil || cache.ServicesJSON == nil {
		return []contract.CatalogServiceItem{}, nil, err
	}
	metadata := &domain.CatalogCacheMetadata{Profile: cache.Profile, SyncedAt: cache.SyncedAt, UpdatedAt: cache.UpdatedAt}
	return decodeSliceField[contract.CatalogServiceItem](cache.ServicesJSON, "items"), metadata, nil
}

func (s *CatalogService) loadCachedCatalog() ([]contract.CatalogServiceItem, *time.Time, error) {
	snap, err := s.getMemorySnapshot()
	if err != nil {
		return []contract.CatalogServiceItem{}, nil, err
	}
	return snap.items, snap.syncedAt, nil
}

// RefreshCatalogIfDue checks the configured auto-refresh interval and syncs upstream catalog
// when enabled, configured, and due. Safe for frequent scheduler ticks and concurrent calls.
func (s *CatalogService) RefreshCatalogIfDue(ctx context.Context) (bool, error) {
	if s == nil || s.config == nil || s.store == nil {
		return false, nil
	}
	if !s.refreshMu.TryLock() {
		return false, nil
	}
	defer s.refreshMu.Unlock()

	setting, err := s.config.LoadSetting()
	if err != nil || setting == nil || !setting.Enabled {
		return false, err
	}
	if setting.Provider != domain.ProviderMock && strings.TrimSpace(setting.APIKeyEncrypted) == "" {
		return false, nil
	}
	intervalSec := normalizeCatalogRefreshIntervalSeconds(setting.CatalogRefreshIntervalSeconds)
	if intervalSec < 0 {
		return false, nil
	}
	interval := time.Duration(intervalSec) * time.Second

	cache, err := s.store.GetCatalogCacheMetadata(domain.DefaultProfile)
	if err != nil {
		return false, err
	}
	if cache != nil && cache.SyncedAt != nil && time.Since(*cache.SyncedAt) < interval {
		return false, nil
	}
	if _, err := s.SyncCatalog(ctx); err != nil {
		return false, err
	}
	return true, nil
}

// GetAdminCatalog returns the cached catalog items for backward compatibility.
func (s *CatalogService) GetAdminCatalog() ([]contract.CatalogServiceItem, *time.Time, error) {
	return s.loadCachedCatalog()
}

// GetAdminCatalogSnapshot returns filtered items plus full available services/countries for admin selection UI.
func (s *CatalogService) GetAdminCatalogSnapshot() (*AdminCatalogSnapshot, error) {
	cache, err := s.store.GetCatalogCache(domain.DefaultProfile)
	if err != nil {
		return nil, err
	}
	if cache == nil || cache.ServicesJSON == nil {
		return &AdminCatalogSnapshot{
			Items:              []contract.CatalogServiceItem{},
			AvailableServices:  []contract.AdminAvailableService{},
			AvailableCountries: []contract.AdminAvailableCountry{},
		}, nil
	}
	items := decodeSliceField[contract.CatalogServiceItem](cache.ServicesJSON, "items")
	availServices := decodeSliceField[contract.AdminAvailableService](cache.ServicesJSON, "available_services")
	availCountries := decodeSliceField[contract.AdminAvailableCountry](cache.ServicesJSON, "available_countries")
	return &AdminCatalogSnapshot{
		Items:              items,
		AvailableServices:  availServices,
		AvailableCountries: availCountries,
		SyncedAt:           cache.SyncedAt,
	}, nil
}

// ListPublicServicesWithMeta returns white-labeled service summaries from the in-memory cache
// together with the last upstream sync timestamp.
func (s *CatalogService) ListPublicServicesWithMeta() ([]contract.CatalogServiceItem, *time.Time, error) {
	if !s.config.IsEnabled() {
		return nil, nil, contract.ErrDisabled
	}
	snap, err := s.getMemorySnapshot()
	if err != nil {
		return nil, nil, err
	}
	out := make([]contract.CatalogServiceItem, len(snap.publicServices))
	copy(out, snap.publicServices)
	return out, snap.syncedAt, nil
}

// ListPublicServices returns white-labeled service summaries (without cost prices).
func (s *CatalogService) ListPublicServices() ([]contract.CatalogServiceItem, error) {
	items, _, err := s.ListPublicServicesWithMeta()
	return items, err
}

// ListServiceCountriesWithMeta returns buyer-safe country offers (strips cost_amount) from the in-memory cache.
func (s *CatalogService) ListServiceCountriesWithMeta(serviceCode string) ([]contract.CatalogCountryOffer, *time.Time, error) {
	if !s.config.IsEnabled() {
		return nil, nil, contract.ErrDisabled
	}
	code := strings.ToLower(strings.TrimSpace(serviceCode))
	snap, err := s.getMemorySnapshot()
	if err != nil {
		return nil, nil, err
	}
	cached, ok := snap.countriesBySvc[code]
	if !ok {
		return nil, snap.syncedAt, contract.ErrServiceUnavailable
	}
	out := make([]contract.CatalogCountryOffer, len(cached))
	copy(out, cached)
	return out, snap.syncedAt, nil
}

// ListServiceCountries returns buyer-safe country offers (strips cost_amount).
func (s *CatalogService) ListServiceCountries(serviceCode string) ([]contract.CatalogCountryOffer, error) {
	items, _, err := s.ListServiceCountriesWithMeta(serviceCode)
	return items, err
}

// FindOffer resolves cached pricing for (serviceCode, countryCode).
func (s *CatalogService) FindOffer(serviceCode, countryCode string) (svcName string, offer contract.CatalogCountryOffer, ok bool, err error) {
	snap, err := s.getMemorySnapshot()
	if err != nil {
		return "", contract.CatalogCountryOffer{}, false, err
	}
	sc := strings.ToLower(strings.TrimSpace(serviceCode))
	cc := strings.ToLower(strings.TrimSpace(countryCode))
	if entry, found := snap.offersByKey[sc+"\x00"+cc]; found {
		return entry.serviceName, entry.offer, true, nil
	}
	return "", contract.CatalogCountryOffer{}, false, nil
}
