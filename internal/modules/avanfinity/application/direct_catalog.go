package application

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/shopspring/decimal"
)

const DefaultVisitCatalogSyncMinInterval = time.Hour

type DirectCatalogService struct {
	store          c.DirectStore
	fxRates        c.FXRateProvider
	configMu       sync.RWMutex
	gateway        c.DirectGateway
	productCode    string
	profile        string
	ttl            time.Duration
	refreshMu      sync.Mutex
	nextRefresh    time.Time
	rateLimitUntil time.Time
}

func NewDirectCatalogService(store c.DirectStore, gateway c.DirectGateway, profile string, ttl time.Duration) *DirectCatalogService {
	if strings.TrimSpace(profile) == "" {
		profile = d.DefaultDirectProfile
	}
	return &DirectCatalogService{store: store, gateway: gateway, profile: profile, ttl: ttl}
}

func (s *DirectCatalogService) WithPricingFX(provider c.FXRateProvider) *DirectCatalogService {
	s.fxRates = provider
	return s
}

func (s *DirectCatalogService) ApplyRuntime(gateway c.DirectGateway, productCode string, ttl time.Duration) {
	if s == nil {
		return
	}
	s.configMu.Lock()
	s.gateway = gateway
	s.productCode = strings.TrimSpace(productCode)
	s.ttl = ttl
	s.configMu.Unlock()
	if s.refreshMu.TryLock() {
		s.nextRefresh = time.Time{}
		s.rateLimitUntil = time.Time{}
		s.refreshMu.Unlock()
	}
}

func (s *DirectCatalogService) runtime() (c.DirectGateway, string, time.Duration) {
	s.configMu.RLock()
	gw, code, ttl := s.gateway, s.productCode, s.ttl
	s.configMu.RUnlock()
	return gw, code, ttl
}

func (s *DirectCatalogService) Cached(ctx context.Context) (*d.DirectCatalog, error) {
	catalog, err := s.store.GetCatalog(ctx, s.profile)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", c.ErrCatalogReadFailed, err)
	}
	return catalog, nil
}

// Sync fetches live plans, card products, observed quotes, and FX rates outside any
// database transaction, computes per-(plan, country) CNY estimated costs using the
// selected card product's fee formula, and atomically persists the snapshot.
func (s *DirectCatalogService) Sync(ctx context.Context) (*d.DirectCatalog, error) {
	gateway, selectedCardCode, ttl := s.runtime()
	if gateway == nil || s.profile == "" || ttl <= 0 {
		return nil, d.ErrDirectInvalidCatalog
	}
	started := time.Now().UTC()
	plansData, err := gateway.Plans(ctx)
	if err != nil {
		return nil, err
	}
	cardsData, err := gateway.Products(ctx)
	if err != nil {
		return nil, err
	}
	// observed-quotes is best-effort for reference pricing; fall back to plan expectedAmountMinor if unavailable.
	observedQuotes, _ := gateway.Quotes(ctx)

	var rates map[string]float64
	if s.fxRates != nil {
		var fxErr error
		rates, _, fxErr = s.fxRates.RatesToCNY(ctx)
		if fxErr != nil {
			return nil, c.ErrCatalogFXUnavailable
		}
	}

	catalog := BuildDirectCatalog(s.profile, plansData, cardsData, observedQuotes, selectedCardCode, rates, started, started.Add(ttl))
	if err := s.store.SaveCatalog(ctx, catalog); err != nil {
		return nil, fmt.Errorf("%w: %w", c.ErrCatalogWriteFailed, err)
	}
	return s.Cached(ctx)
}

func toDomainCardProduct(p c.LiveCardProduct) d.DirectCardProduct {
	return d.DirectCardProduct{
		ProductCode:          p.Code,
		Name:                 p.Name,
		OpenFee:              p.OpenFee,
		OpenQuoteVersion:     p.OpenQuoteVersion,
		RechargeRate:         p.Rate,
		MinAmount:            p.Min,
		MaxAmount:            p.Max,
		CanOpen:              p.CanOpen,
		OpenAIBlocked:        p.OpenAIBlocked,
		OpenAIDisabled:       p.OpenAIDisabled,
		GoogleChatGPTBlocked: p.GoogleChatGPTBlocked,
		Restricted:           p.Restricted,
	}
}

// BuildDirectCatalog combines Avanfinity plans, checkoutCountries, card product fees,
// observed-quotes, and FX rates into a normalized DirectCatalog snapshot.
func BuildDirectCatalog(
	profile string,
	plansData c.LivePlansData,
	cardsData []c.LiveCardProduct,
	observed []d.Reference,
	selectedCardCode string,
	ratesToCNY map[string]float64,
	syncedAt, expiresAt time.Time,
) *d.DirectCatalog {
	cards := make([]d.DirectCardProduct, 0, len(cardsData))
	var activeCard *d.DirectCardProduct
	for _, raw := range cardsData {
		card := toDomainCardProduct(raw)
		cards = append(cards, card)
		if selectedCardCode != "" && card.ProductCode == selectedCardCode && !card.Restricted {
			copied := card
			activeCard = &copied
		}
	}

	// Index latest observed quote per (plan, country, currency).
	observedIndex := make(map[string]d.Reference, len(observed))
	for _, ref := range observed {
		k := strings.TrimSpace(ref.Plan) + "\x00" + strings.ToUpper(strings.TrimSpace(ref.Country)) + "\x00" + strings.ToUpper(strings.TrimSpace(ref.Currency))
		if prev, exists := observedIndex[k]; !exists || ref.ObservedAt > prev.ObservedAt {
			observedIndex[k] = ref
		}
	}

	usdToCNY := 0.0
	if ratesToCNY != nil {
		usdToCNY = ratesToCNY["USD"]
	}

	options := make([]d.DirectCatalogOption, 0, len(plansData.Plans)*len(plansData.Regions))
	enabledAny := false
	for _, plan := range plansData.Plans {
		if !plan.Enabled {
			continue
		}
		enabledAny = true
		productKind := "gpt"
		if strings.HasPrefix(plan.Key, "credits_") {
			productKind = "gpt_credits"
		}
		serviceFeeDec, _ := decimal.NewFromString(strings.TrimSpace(plan.ServiceFee))
		for _, region := range plansData.Regions {
			opt := d.DirectCatalogOption{
				Plan:          plan.Key,
				Label:         plan.Label,
				Product:       productKind,
				Country:       region.Country,
				Currency:      region.Currency,
				ServiceFeeUSD: plan.ServiceFee,
				Available:     true,
			}
			exp := defaultCurrencyExponent(region.Currency)
			opt.LocalExponent = &exp

			var amountUSD decimal.Decimal
			hasUSD := false

			obsKey := plan.Key + "\x00" + region.Country + "\x00" + region.Currency
			if ref, ok := observedIndex[obsKey]; ok {
				if usdDec, err := decimal.NewFromString(strings.TrimSpace(ref.USD)); err == nil && usdDec.IsPositive() {
					amountUSD = usdDec
					hasUSD = true
					opt.AmountUSD = usdDec.StringFixed(2)
					opt.ObservedAt = ref.ObservedAt
				}
				if majorDec, err := decimal.NewFromString(strings.TrimSpace(ref.Amount)); err == nil && majorDec.IsPositive() {
					minor := majorDec.Mul(decimal.New(1, int32(exp))).Round(0).IntPart()
					if minor > 0 {
						opt.EstimatedLocalMinor = &minor
					}
				}
			}

			// Fallback: plan expectedAmountMinor provides a safe baseline across regions
			// even before an observed quote exists for a specific checkout country.
			if !hasUSD && plan.Expected != nil && *plan.Expected > 0 {
				planCurrency := strings.ToUpper(strings.TrimSpace(plan.Currency))
				planExp := defaultCurrencyExponent(planCurrency)
				if strings.EqualFold(planCurrency, region.Currency) {
					minor := *plan.Expected
					opt.EstimatedLocalMinor = &minor
				}
				major := decimal.New(*plan.Expected, -int32(planExp))
				if planCurrency == "USD" {
					amountUSD = major
					hasUSD = true
					opt.AmountUSD = amountUSD.StringFixed(2)
				} else if usdToCNY > 0 && ratesToCNY != nil && ratesToCNY[planCurrency] > 0 {
					localCNY := major.Mul(decimal.NewFromFloat(ratesToCNY[planCurrency]))
					amountUSD = localCNY.Div(decimal.NewFromFloat(usdToCNY)).Round(4)
					if amountUSD.IsPositive() {
						hasUSD = true
						opt.AmountUSD = amountUSD.StringFixed(2)
					}
				}
			}

			if hasUSD {
				totalCostUSD, costOK := estimateTotalCostUSD(amountUSD, serviceFeeDec, activeCard)
				if !costOK {
					// Selected card cannot fund this plan (e.g. funding exceeds card maxAmount).
					opt.Available = false
				} else if usdToCNY > 0 {
					cnyDec := totalCostUSD.Mul(decimal.NewFromFloat(usdToCNY)).Round(2)
					if cnyDec.IsPositive() {
						val, _ := cnyDec.Float64()
						if val > 0 && !math.IsNaN(val) && !math.IsInf(val, 0) {
							opt.EstimatedCostCNY = &val
						}
					}
				}
			}
			options = append(options, opt)
		}
	}

	return &d.DirectCatalog{
		Profile:        profile,
		Enabled:        enabledAny && len(plansData.Regions) > 0,
		PricingVersion: plansData.Version,
		Options:        options,
		Cards:          cards,
		SyncedAt:       syncedAt,
		ExpiresAt:      expiresAt,
	}
}

// estimateTotalCostUSD follows Avanfinity's exact pricing formula:
// funding = ceil2(max(card.Min, amountUSD + 3)) (must be <= card.Max)
// fundingFee = ceil4(funding * card.RechargeRate)
// totalCostUSD = amountUSD + serviceFee + card.OpenFee + fundingFee
// When no card product is selected yet, uses amountUSD + serviceFee as baseline estimate.
func estimateTotalCostUSD(amountUSD, serviceFee decimal.Decimal, card *d.DirectCardProduct) (decimal.Decimal, bool) {
	if !amountUSD.IsPositive() || serviceFee.IsNegative() {
		return decimal.Zero, false
	}
	if card == nil {
		return amountUSD.Add(serviceFee), true
	}
	openFee, err1 := decimal.NewFromString(strings.TrimSpace(card.OpenFee))
	rate, err2 := decimal.NewFromString(strings.TrimSpace(card.RechargeRate))
	minAmt, err3 := decimal.NewFromString(strings.TrimSpace(card.MinAmount))
	maxAmt, err4 := decimal.NewFromString(strings.TrimSpace(card.MaxAmount))
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || openFee.IsNegative() || rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(1)) {
		return decimal.Zero, false
	}
	funding := decimal.Max(minAmt, amountUSD.Add(decimal.NewFromInt(3))).RoundCeil(2)
	if maxAmt.IsPositive() && funding.GreaterThan(maxAmt) {
		return decimal.Zero, false
	}
	fundingFee := funding.Mul(rate).RoundCeil(4)
	return amountUSD.Add(serviceFee).Add(openFee).Add(fundingFee), true
}

func defaultCurrencyExponent(code string) int {
	switch strings.ToUpper(strings.TrimSpace(code)) {
	case "BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "UYI", "VND", "VUV", "XAF", "XOF", "XPF":
		return 0
	case "BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND":
		return 3
	default:
		return 2
	}
}

func (s *DirectCatalogService) RefreshBeforeExpiryResult(ctx context.Context, interval time.Duration) (*d.DirectCatalog, error) {
	_, _, ttl := s.runtime()
	if ttl <= 0 || !s.refreshMu.TryLock() {
		return nil, nil
	}
	defer s.refreshMu.Unlock()
	now := time.Now()
	if now.Before(s.nextRefresh) {
		return nil, nil
	}
	lead := min(ttl/2, max(interval*2, 2*time.Minute))
	s.nextRefresh = now.Add(min(time.Minute, lead/2))
	catalog, err := s.Cached(ctx)
	if err != nil {
		return nil, err
	}
	if catalog != nil && catalog.ExpiresAt.After(now.Add(lead)) {
		s.nextRefresh = catalog.ExpiresAt.Add(-lead)
		return nil, nil
	}
	synced, err := s.Sync(ctx)
	if err != nil {
		s.applyRateLimitBackoff(err)
		return nil, err
	}
	s.nextRefresh = now.Add(ttl - lead)
	return synced, nil
}

func (s *DirectCatalogService) RefreshOnInterval(ctx context.Context, interval time.Duration) (*d.DirectCatalog, error) {
	_, _, ttl := s.runtime()
	if ttl <= 0 || interval <= 0 || !s.refreshMu.TryLock() {
		return nil, nil
	}
	defer s.refreshMu.Unlock()
	now := time.Now()
	if now.Before(s.nextRefresh) {
		return nil, nil
	}
	jitter := min(interval/10, 5*time.Second)
	s.nextRefresh = now.Add(min(time.Minute, max(time.Second, interval/2)))
	catalog, err := s.Cached(ctx)
	if err != nil {
		return nil, err
	}
	lead := min(ttl/2, max(interval/2, time.Minute))
	if catalog != nil {
		dueAt := catalog.SyncedAt.Add(interval)
		if expiryDue := catalog.ExpiresAt.Add(-lead); expiryDue.Before(dueAt) {
			dueAt = expiryDue
		}
		if dueAt.After(now.Add(jitter)) {
			s.nextRefresh = dueAt.Add(-jitter)
			return nil, nil
		}
	}
	synced, err := s.Sync(ctx)
	if err != nil {
		s.applyRateLimitBackoff(err)
		return nil, err
	}
	nextDue := now.Add(interval - jitter)
	if expiryDue := now.Add(ttl - lead); expiryDue.Before(nextDue) {
		nextDue = expiryDue
	}
	s.nextRefresh = nextDue
	return synced, nil
}

func (s *DirectCatalogService) SyncOnDemand(ctx context.Context, minInterval time.Duration) (*d.DirectCatalog, error) {
	if s == nil {
		return nil, nil
	}
	gateway, _, ttl := s.runtime()
	if gateway == nil || s.profile == "" || ttl <= 0 || !s.refreshMu.TryLock() {
		return nil, nil
	}
	defer s.refreshMu.Unlock()
	now := time.Now()
	if now.Before(s.rateLimitUntil) {
		return nil, nil
	}
	if minInterval > 0 {
		catalog, err := s.Cached(ctx)
		if err != nil {
			return nil, err
		}
		if catalog != nil && !catalog.SyncedAt.IsZero() && now.Before(catalog.SyncedAt.Add(minInterval)) {
			return nil, nil
		}
	}
	synced, err := s.Sync(ctx)
	if err != nil {
		s.applyRateLimitBackoff(err)
		return nil, err
	}
	return synced, nil
}

func (s *DirectCatalogService) applyRateLimitBackoff(err error) {
	var limit *c.DirectAPIError
	if errors.As(err, &limit) && limit != nil && limit.HTTPStatus == http.StatusTooManyRequests && limit.RetryAfter > 0 {
		retryAt := time.Now().Add(limit.RetryAfter)
		if retryAt.After(s.rateLimitUntil) {
			s.rateLimitUntil = retryAt
		}
		if retryAt.After(s.nextRefresh) {
			s.nextRefresh = retryAt
		}
	}
}
