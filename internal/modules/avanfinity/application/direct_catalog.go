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
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

const DefaultVisitCatalogSyncMinInterval = time.Hour

// DirectCatalogPricing affects storefront estimates only, never the card debit or cost cap.
type DirectCatalogPricing struct {
	ProductCode   string
	OpenFeeShares int
}

type DirectCatalogService struct {
	store          c.DirectStore
	fxRates        c.FXRateProvider
	configMu       sync.RWMutex
	gateway        c.DirectGateway
	pricing        DirectCatalogPricing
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

func (s *DirectCatalogService) ApplyRuntime(gateway c.DirectGateway, cfg DirectRuntimeConfig) {
	if s == nil {
		return
	}
	s.configMu.Lock()
	s.gateway = gateway
	s.pricing = DirectCatalogPricing{ProductCode: strings.TrimSpace(cfg.ProductCode), OpenFeeShares: cfg.OpenFeeShares}
	s.ttl = cfg.CatalogTTL()
	s.configMu.Unlock()
	if s.refreshMu.TryLock() {
		s.nextRefresh = time.Time{}
		s.rateLimitUntil = time.Time{}
		s.refreshMu.Unlock()
	}
}

func (s *DirectCatalogService) runtime() (c.DirectGateway, DirectCatalogPricing, time.Duration) {
	s.configMu.RLock()
	gw, pricing, ttl := s.gateway, s.pricing, s.ttl
	s.configMu.RUnlock()
	return gw, pricing, ttl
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
	gateway, pricing, ttl := s.runtime()
	if gateway == nil || s.profile == "" || ttl <= 0 {
		return nil, d.ErrDirectInvalidCatalog
	}
	if pricing.OpenFeeShares < 0 || pricing.OpenFeeShares > 3 {
		return nil, ErrDirectConfigInvalid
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
	// An upstream failure must not replace the last successful snapshot.
	observedQuotes, err := gateway.Quotes(ctx)
	if err != nil {
		return nil, err
	}

	var rates map[string]float64
	var fxUpdatedAt time.Time
	if s.fxRates != nil {
		var fxErr error
		rates, fxUpdatedAt, fxErr = s.fxRates.RatesToCNY(ctx)
		if fxErr != nil {
			return nil, c.ErrCatalogFXUnavailable
		}
	}

	catalog := BuildDirectCatalog(s.profile, plansData, cardsData, observedQuotes, pricing, rates, started, started.Add(ttl))
	for _, opt := range catalog.Options {
		opt.CostBreakdown.SetFXMetadata(s.fxRates, fxUpdatedAt)
	}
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
	pricing DirectCatalogPricing,
	ratesToCNY map[string]float64,
	syncedAt, expiresAt time.Time,
) *d.DirectCatalog {
	cards := make([]d.DirectCardProduct, 0, len(cardsData))
	var activeCard *d.DirectCardProduct
	for _, raw := range cardsData {
		card := toDomainCardProduct(raw)
		cards = append(cards, card)
		if pricing.ProductCode != "" && card.ProductCode == pricing.ProductCode && !card.Restricted {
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
		shares := pricing.OpenFeeShares
		if shares == 0 {
			shares = defaultDirectOpenFeeShares
		}
		if strings.HasPrefix(plan.Key, "credits_") {
			productKind = "gpt_credits"
			shares = 1
		}
		n := decimal.NewFromInt(int64(shares))
		serviceFeeDec, serviceFeeErr := decimal.NewFromString(strings.TrimSpace(plan.ServiceFee))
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

			// A plan's expectedAmountMinor is not a regional quote. Leave
			// unquoted options unpriced so repricing skips their existing SKUs.
			obsKey := plan.Key + "\x00" + region.Country + "\x00" + region.Currency
			ref, ok := observedIndex[obsKey]
			if !ok {
				options = append(options, opt)
				continue
			}
			amountUSD, usdErr := decimal.NewFromString(strings.TrimSpace(ref.USD))
			major, localErr := decimal.NewFromString(strings.TrimSpace(ref.Amount))
			if usdErr != nil || localErr != nil || !amountUSD.IsPositive() || !major.IsPositive() {
				options = append(options, opt)
				continue
			}
			// Untaxed reference prices can include fractions even for a
			// zero-decimal settlement currency (e.g. CLP 86364.78).
			if exp == 0 && !major.IsInteger() {
				exp = 2
			}
			minor := major.Shift(int32(exp)).Round(0).IntPart()
			if minor > 0 {
				opt.EstimatedLocalMinor = &minor
			}
			opt.AmountUSD = amountUSD.StringFixed(2)
			opt.ObservedAt = ref.ObservedAt
			openFee, fundingFee, costOK := estimateCardFeesUSD(amountUSD, activeCard)
			if !costOK || serviceFeeDec.IsNegative() {
				// Selected card cannot fund this plan (e.g. funding exceeds card maxAmount).
				opt.Available = false
			} else if usdToCNY > 0 && !math.IsInf(usdToCNY, 0) {
				// Divide only the opening fee. Keep thirds exact through FX conversion
				// and round the combined cost independently of the displayed amounts.
				rate := decimal.NewFromFloat(usdToCNY)
				perOrderUSD := amountUSD.Add(serviceFeeDec).Add(fundingFee)
				val, _ := perOrderUSD.Mul(n).Add(openFee).Mul(rate).DivRound(n, 2).Float64()
				if val > 0 && !math.IsInf(val, 0) {
					opt.EstimatedCostCNY = &val
					opt.CostBreakdown = &money.CostBreakdown{
						BaseCNY:    money.FromDecimal(amountUSD.Mul(rate)),
						FXCurrency: "USD",
						FXAmount:   strings.TrimSpace(ref.USD),
						FXRate:     usdToCNY,
					}
					if serviceFeeErr == nil {
						opt.CostBreakdown.ServiceFeeCNY = new(money.FromDecimal(serviceFeeDec.Mul(rate)))
					}
					if activeCard != nil {
						opt.CostBreakdown.OpenFeeCNY = new(money.FromDecimal(openFee.Mul(rate).DivRound(n, 2)))
						opt.CostBreakdown.OpenFeeShares = shares
						opt.CostBreakdown.FundingFeeCNY = new(money.FromDecimal(fundingFee.Mul(rate)))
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

// estimateCardFeesUSD returns the open and funding fees for the selected card.
// funding = ceil2(max(card.Min, amountUSD + 3)) (must be <= card.Max)
// fundingFee = ceil4(funding * card.RechargeRate)
func estimateCardFeesUSD(amountUSD decimal.Decimal, card *d.DirectCardProduct) (decimal.Decimal, decimal.Decimal, bool) {
	if card == nil {
		return decimal.Zero, decimal.Zero, true
	}
	openFee, err1 := decimal.NewFromString(strings.TrimSpace(card.OpenFee))
	rate, err2 := decimal.NewFromString(strings.TrimSpace(card.RechargeRate))
	minAmt, err3 := decimal.NewFromString(strings.TrimSpace(card.MinAmount))
	maxAmt, err4 := decimal.NewFromString(strings.TrimSpace(card.MaxAmount))
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || openFee.IsNegative() || rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(1)) {
		return decimal.Zero, decimal.Zero, false
	}
	funding := decimal.Max(minAmt, amountUSD.Add(decimal.NewFromInt(3))).RoundCeil(2)
	if maxAmt.IsPositive() && funding.GreaterThan(maxAmt) {
		return decimal.Zero, decimal.Zero, false
	}
	fundingFee := funding.Mul(rate).RoundCeil(4)
	return openFee, fundingFee, true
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
