package application

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/dujiao-next/internal/crypto"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
)

const (
	DirectConfigSourceDefault  = "default"
	DirectConfigSourceDatabase = "database"
	DirectConfigSourceError    = "error"

	defaultDirectOpenFeeShares   = 3
	defaultDirectCatalogTTL      = 3600
	defaultDirectPollInterval    = 10
	defaultDirectPollReviewAfter = 86400
	directConfigCheckInterval    = 5 * time.Second
)

var (
	ErrDirectConfigBaseURLInvalid = errors.New("avanfinity direct base url invalid")
	ErrDirectConfigCredsInvalid   = errors.New("avanfinity direct credentials invalid")
	ErrDirectConfigCredsRequired  = errors.New("avanfinity direct credentials required")
	ErrDirectConfigInvalid        = errors.New("avanfinity direct config invalid")
	ErrDirectConfigKeyUnavailable = errors.New("avanfinity direct encryption key unavailable")
	ErrDirectConfigLoadFailed     = errors.New("avanfinity direct config load failed")
)

type DirectRuntimeConfig struct {
	APIBaseURL                    string
	AppID                         string
	AppSecret                     string
	AppIDSuffix                   string
	ProductCode                   string
	OpenFeeShares                 int
	ServiceFeeCents               *int64
	OpenFeeCents                  *int64
	FundingFeeRateBPS             *int
	PaymentFeeRateBPS             int
	MaxCostCents                  int64
	SalesEnabled                  bool
	CatalogTTLSeconds             int
	CatalogRefreshIntervalSeconds int
	PollIntervalSeconds           int
	PollReviewAfterSeconds        int
}

func (cfg DirectRuntimeConfig) CatalogTTL() time.Duration {
	sec := cfg.CatalogTTLSeconds
	if sec < 10 {
		sec = defaultDirectCatalogTTL
	}
	return time.Duration(sec) * time.Second
}

func (cfg DirectRuntimeConfig) PollInterval() time.Duration {
	sec := cfg.PollIntervalSeconds
	if sec < 5 {
		sec = defaultDirectPollInterval
	}
	return time.Duration(sec) * time.Second
}

func (cfg DirectRuntimeConfig) PollReviewAfter() time.Duration {
	sec := cfg.PollReviewAfterSeconds
	if sec < 60 {
		sec = defaultDirectPollReviewAfter
	}
	return time.Duration(sec) * time.Second
}

func (cfg DirectRuntimeConfig) CatalogRefreshInterval() time.Duration {
	if cfg.CatalogRefreshIntervalSeconds < 0 {
		return 0
	}
	if cfg.CatalogRefreshIntervalSeconds == 0 {
		return cfg.CatalogTTL()
	}
	return time.Duration(cfg.CatalogRefreshIntervalSeconds) * time.Second
}

func (cfg DirectRuntimeConfig) CatalogFixedRefresh() bool {
	return cfg.CatalogRefreshIntervalSeconds > 0
}

type DirectConfigSnapshot struct {
	Config               DirectRuntimeConfig
	Source               string
	Version              uint64
	UpdatedAt            time.Time
	Configured           bool
	GatewayConfigInvalid bool
	LoadError            bool
	Gateway              c.DirectGateway
}

// An explicit zero overrides the supplier, while nil follows its next quote.
func cloneFee[T int | int64](value *T) *T {
	if value == nil {
		return nil
	}
	return new(*value)
}

func (snap DirectConfigSnapshot) clone() DirectConfigSnapshot {
	snap.Config.ServiceFeeCents = cloneFee(snap.Config.ServiceFeeCents)
	snap.Config.OpenFeeCents = cloneFee(snap.Config.OpenFeeCents)
	snap.Config.FundingFeeRateBPS = cloneFee(snap.Config.FundingFeeRateBPS)
	return snap
}

type DirectConfigPatch struct {
	APIBaseURL                    *string `json:"api_base_url"`
	AppID                         *string `json:"app_id"`
	AppSecret                     *string `json:"app_secret"`
	ClearCredentials              *bool   `json:"clear_credentials"`
	ProductCode                   *string `json:"product_code"`
	OpenFeeShares                 *int    `json:"open_fee_shares"`
	ServiceFeeCents               *int64  `json:"service_fee_cents"`
	ClearServiceFee               bool    `json:"clear_service_fee"`
	OpenFeeCents                  *int64  `json:"open_fee_cents"`
	ClearOpenFee                  bool    `json:"clear_open_fee"`
	FundingFeeRateBPS             *int    `json:"funding_fee_rate_bps"`
	ClearFundingFeeRate           bool    `json:"clear_funding_fee_rate"`
	PaymentFeeRateBPS             *int    `json:"payment_fee_rate_bps"`
	MaxCostCents                  *int64  `json:"max_cost_cents"`
	SalesEnabled                  *bool   `json:"sales_enabled"`
	CatalogTTLSeconds             *int    `json:"catalog_ttl_seconds"`
	CatalogRefreshIntervalSeconds *int    `json:"catalog_refresh_interval_seconds"`
	PollIntervalSeconds           *int    `json:"poll_interval_seconds"`
	PollReviewAfterSeconds        *int    `json:"poll_review_after_seconds"`
}

type DirectConfigServiceOptions struct {
	Store          c.DirectSettingStore
	Profile        string
	AppSecretKey   string
	GatewayFactory c.DirectGatewayFactory
}

type DirectConfigService struct {
	store     c.DirectSettingStore
	profile   string
	key       []byte
	factory   c.DirectGatewayFactory
	mu        sync.RWMutex
	snap      DirectConfigSnapshot
	lastCheck time.Time
	onApply   func(DirectConfigSnapshot)
}

func NewDirectConfigService(ctx context.Context, opts DirectConfigServiceOptions) *DirectConfigService {
	profile := strings.TrimSpace(opts.Profile)
	if profile == "" {
		profile = d.DefaultDirectProfile
	}
	svc := &DirectConfigService{
		store:   opts.Store,
		profile: profile,
		factory: opts.GatewayFactory,
	}
	switch strings.TrimSpace(opts.AppSecretKey) {
	case "", "change-me-32-byte-secret-key!!", "your-secret-key-change-in-production-please":
	default:
		svc.key = crypto.DeriveKey("avanfinity/direct/v1:" + opts.AppSecretKey)
	}
	svc.snap = svc.loadSnapshot(ctx)
	svc.lastCheck = time.Now()
	return svc
}

func (s *DirectConfigService) KeyReady() bool {
	return s != nil && len(s.key) > 0
}

func (s *DirectConfigService) SetOnApply(fn func(DirectConfigSnapshot)) {
	s.mu.Lock()
	s.onApply = fn
	s.mu.Unlock()
}

func (s *DirectConfigService) Snapshot() DirectConfigSnapshot {
	s.mu.RLock()
	snap := s.snap.clone()
	s.mu.RUnlock()
	return snap
}

func (s *DirectConfigService) Get(ctx context.Context) (DirectConfigSnapshot, error) {
	snap := s.loadSnapshot(ctx)
	s.mu.Lock()
	changed := snap.Version != s.snap.Version || snap.Source != s.snap.Source || snap.Configured != s.snap.Configured
	s.snap = snap.clone()
	s.lastCheck = time.Now()
	onApply := s.onApply
	s.mu.Unlock()
	if changed && onApply != nil {
		onApply(snap)
	}
	if snap.LoadError {
		return snap, ErrDirectConfigLoadFailed
	}
	return snap, nil
}

func (s *DirectConfigService) RefreshIfStale(ctx context.Context) {
	if s == nil || s.store == nil {
		return
	}
	s.mu.RLock()
	stale := time.Since(s.lastCheck) >= directConfigCheckInterval
	s.mu.RUnlock()
	if !stale {
		return
	}
	_, _ = s.Get(ctx)
}

func defaultDirectRuntimeConfig() DirectRuntimeConfig {
	return DirectRuntimeConfig{
		APIBaseURL:             d.DefaultDirectAPIBaseURL,
		OpenFeeShares:          defaultDirectOpenFeeShares,
		CatalogTTLSeconds:      defaultDirectCatalogTTL,
		PollIntervalSeconds:    defaultDirectPollInterval,
		PollReviewAfterSeconds: defaultDirectPollReviewAfter,
	}
}

func (s *DirectConfigService) loadSnapshot(ctx context.Context) DirectConfigSnapshot {
	cfg := defaultDirectRuntimeConfig()
	if s.store == nil {
		return DirectConfigSnapshot{Config: cfg, Source: DirectConfigSourceDefault}
	}
	row, err := s.store.GetDirectSetting(ctx, s.profile)
	if err != nil {
		return DirectConfigSnapshot{Config: cfg, Source: DirectConfigSourceError, LoadError: true}
	}
	if row == nil {
		return DirectConfigSnapshot{Config: cfg, Source: DirectConfigSourceDefault}
	}
	if strings.TrimSpace(row.APIBaseURL) != "" {
		cfg.APIBaseURL = strings.TrimSpace(row.APIBaseURL)
	}
	cfg.AppIDSuffix = strings.TrimSpace(row.AppIDSuffix)
	cfg.ProductCode = strings.TrimSpace(row.ProductCode)
	if row.OpenFeeShares != 0 {
		cfg.OpenFeeShares = row.OpenFeeShares
	}
	cfg.ServiceFeeCents = row.ServiceFeeCents
	cfg.OpenFeeCents = row.OpenFeeCents
	cfg.FundingFeeRateBPS = row.FundingFeeRateBPS
	cfg.PaymentFeeRateBPS = row.PaymentFeeRateBPS
	cfg.MaxCostCents = row.MaxCostCents
	cfg.SalesEnabled = row.SalesEnabled
	if row.CatalogTTLSeconds >= 10 {
		cfg.CatalogTTLSeconds = row.CatalogTTLSeconds
	}
	cfg.CatalogRefreshIntervalSeconds = row.CatalogRefreshIntervalSeconds
	if row.PollIntervalSeconds >= 5 {
		cfg.PollIntervalSeconds = row.PollIntervalSeconds
	}
	if row.PollReviewAfterSeconds >= 60 {
		cfg.PollReviewAfterSeconds = row.PollReviewAfterSeconds
	}
	snap := DirectConfigSnapshot{
		Config:    cfg,
		Source:    DirectConfigSourceDatabase,
		Version:   row.Version,
		UpdatedAt: row.UpdatedAt,
	}
	if row.EncryptedCredentials != "" {
		if len(s.key) == 0 {
			snap.GatewayConfigInvalid = true
			return snap
		}
		raw, decErr := crypto.Decrypt(s.key, row.EncryptedCredentials)
		id, secret, ok := strings.Cut(raw, ":")
		if decErr != nil || !ok || !appIDPattern.MatchString(id) || !secretPattern.MatchString(secret) {
			snap.GatewayConfigInvalid = true
			return snap
		}
		cfg.AppID = id
		cfg.AppSecret = secret
		if cfg.AppIDSuffix == "" && len(id) >= 6 {
			cfg.AppIDSuffix = id[len(id)-6:]
		}
		snap.Config = cfg
		if s.factory != nil {
			gw, gwErr := s.factory(cfg.APIBaseURL, id, secret)
			if gwErr != nil {
				snap.GatewayConfigInvalid = true
				return snap
			}
			snap.Gateway = gw
			snap.Configured = true
		}
	}
	return snap
}

func validateBaseURLSyntax(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		return d.DefaultDirectAPIBaseURL, nil
	}
	trimmed = strings.TrimSuffix(trimmed, "/api/v1")
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", ErrDirectConfigBaseURLInvalid
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

func (s *DirectConfigService) Update(ctx context.Context, patch DirectConfigPatch) (DirectConfigSnapshot, error) {
	if s == nil || s.store == nil {
		return DirectConfigSnapshot{}, ErrDirectConfigLoadFailed
	}
	current := s.loadSnapshot(ctx)
	if current.LoadError {
		return current, ErrDirectConfigLoadFailed
	}
	cfg := current.Config
	if patch.APIBaseURL != nil {
		normalized, err := validateBaseURLSyntax(*patch.APIBaseURL)
		if err != nil {
			return DirectConfigSnapshot{}, err
		}
		cfg.APIBaseURL = normalized
	}
	clearCreds := patch.ClearCredentials != nil && *patch.ClearCredentials
	if clearCreds {
		cfg.AppID = ""
		cfg.AppSecret = ""
		cfg.AppIDSuffix = ""
	} else {
		newID := ""
		newSecret := ""
		if patch.AppID != nil {
			newID = strings.TrimSpace(*patch.AppID)
		}
		if patch.AppSecret != nil {
			newSecret = strings.TrimSpace(*patch.AppSecret)
		}
		if newID != "" || newSecret != "" {
			if !appIDPattern.MatchString(newID) || !secretPattern.MatchString(newSecret) {
				return DirectConfigSnapshot{}, ErrDirectConfigCredsInvalid
			}
			if len(s.key) == 0 {
				return DirectConfigSnapshot{}, ErrDirectConfigKeyUnavailable
			}
			cfg.AppID = newID
			cfg.AppSecret = newSecret
			cfg.AppIDSuffix = newID[len(newID)-6:]
		} else if current.GatewayConfigInvalid && cfg.AppID == "" {
			// Do not erase unreadable credentials when saving a non-secret field.
			return current, ErrDirectConfigLoadFailed
		}
	}
	if patch.ProductCode != nil {
		cfg.ProductCode = strings.TrimSpace(*patch.ProductCode)
	}
	if patch.OpenFeeShares != nil {
		if *patch.OpenFeeShares < 1 || *patch.OpenFeeShares > 3 {
			return DirectConfigSnapshot{}, ErrDirectConfigInvalid
		}
		cfg.OpenFeeShares = *patch.OpenFeeShares
	}
	if (patch.ClearServiceFee && patch.ServiceFeeCents != nil) ||
		(patch.ClearOpenFee && patch.OpenFeeCents != nil) ||
		(patch.ClearFundingFeeRate && patch.FundingFeeRateBPS != nil) {
		return DirectConfigSnapshot{}, ErrDirectConfigInvalid
	}
	if patch.ClearServiceFee || patch.ServiceFeeCents != nil {
		cfg.ServiceFeeCents = cloneFee(patch.ServiceFeeCents)
	}
	if patch.ClearOpenFee || patch.OpenFeeCents != nil {
		cfg.OpenFeeCents = cloneFee(patch.OpenFeeCents)
	}
	if patch.ClearFundingFeeRate || patch.FundingFeeRateBPS != nil {
		cfg.FundingFeeRateBPS = cloneFee(patch.FundingFeeRateBPS)
	}
	if patch.PaymentFeeRateBPS != nil {
		cfg.PaymentFeeRateBPS = *patch.PaymentFeeRateBPS
	}
	if !cfg.catalogPricing().valid() {
		return DirectConfigSnapshot{}, ErrDirectConfigInvalid
	}
	if patch.MaxCostCents != nil {
		if *patch.MaxCostCents < 0 || *patch.MaxCostCents > 100000000 {
			return DirectConfigSnapshot{}, ErrDirectConfigInvalid
		}
		cfg.MaxCostCents = *patch.MaxCostCents
	}
	if patch.SalesEnabled != nil {
		cfg.SalesEnabled = *patch.SalesEnabled
	}
	if patch.CatalogTTLSeconds != nil {
		if *patch.CatalogTTLSeconds < 10 || *patch.CatalogTTLSeconds > 86400 {
			return DirectConfigSnapshot{}, ErrDirectConfigInvalid
		}
		cfg.CatalogTTLSeconds = *patch.CatalogTTLSeconds
	}
	if patch.CatalogRefreshIntervalSeconds != nil {
		if *patch.CatalogRefreshIntervalSeconds < -1 || *patch.CatalogRefreshIntervalSeconds > 86400 {
			return DirectConfigSnapshot{}, ErrDirectConfigInvalid
		}
		cfg.CatalogRefreshIntervalSeconds = *patch.CatalogRefreshIntervalSeconds
	}
	if patch.PollIntervalSeconds != nil {
		if *patch.PollIntervalSeconds < 5 || *patch.PollIntervalSeconds > 900 {
			return DirectConfigSnapshot{}, ErrDirectConfigInvalid
		}
		cfg.PollIntervalSeconds = *patch.PollIntervalSeconds
	}
	if patch.PollReviewAfterSeconds != nil {
		if *patch.PollReviewAfterSeconds < 60 || *patch.PollReviewAfterSeconds > 604800 {
			return DirectConfigSnapshot{}, ErrDirectConfigInvalid
		}
		cfg.PollReviewAfterSeconds = *patch.PollReviewAfterSeconds
	}

	var gw c.DirectGateway
	encrypted := ""
	if cfg.AppID != "" && cfg.AppSecret != "" {
		if s.factory != nil {
			var err error
			gw, err = s.factory(cfg.APIBaseURL, cfg.AppID, cfg.AppSecret)
			if err != nil {
				return DirectConfigSnapshot{}, ErrDirectConfigBaseURLInvalid
			}
		}
		if len(s.key) == 0 {
			return DirectConfigSnapshot{}, ErrDirectConfigKeyUnavailable
		}
		enc, err := crypto.Encrypt(s.key, cfg.AppID+":"+cfg.AppSecret)
		if err != nil {
			return DirectConfigSnapshot{}, ErrDirectConfigKeyUnavailable
		}
		encrypted = enc
	}

	row := &d.DirectSetting{
		Profile:                       s.profile,
		APIBaseURL:                    cfg.APIBaseURL,
		EncryptedCredentials:          encrypted,
		AppIDSuffix:                   cfg.AppIDSuffix,
		ProductCode:                   cfg.ProductCode,
		OpenFeeShares:                 cfg.OpenFeeShares,
		ServiceFeeCents:               cfg.ServiceFeeCents,
		OpenFeeCents:                  cfg.OpenFeeCents,
		FundingFeeRateBPS:             cfg.FundingFeeRateBPS,
		PaymentFeeRateBPS:             cfg.PaymentFeeRateBPS,
		MaxCostCents:                  cfg.MaxCostCents,
		SalesEnabled:                  cfg.SalesEnabled,
		CatalogTTLSeconds:             cfg.CatalogTTLSeconds,
		CatalogRefreshIntervalSeconds: cfg.CatalogRefreshIntervalSeconds,
		PollIntervalSeconds:           cfg.PollIntervalSeconds,
		PollReviewAfterSeconds:        cfg.PollReviewAfterSeconds,
	}
	if err := s.store.SaveDirectSetting(ctx, row); err != nil {
		return DirectConfigSnapshot{}, err
	}
	snap := DirectConfigSnapshot{
		Config:     cfg,
		Source:     DirectConfigSourceDatabase,
		Version:    row.Version,
		UpdatedAt:  row.UpdatedAt,
		Configured: gw != nil,
		Gateway:    gw,
	}
	s.mu.Lock()
	s.snap = snap.clone()
	s.lastCheck = time.Now()
	onApply := s.onApply
	s.mu.Unlock()
	if onApply != nil {
		onApply(snap)
	}
	return snap, nil
}

// TestResult summarizes a read-only connectivity check against Avanfinity.
type DirectTestResult struct {
	Enabled      bool                  `json:"enabled"`
	OptionsCount int                   `json:"options_count"`
	Cards        []d.DirectCardProduct `json:"cards"`
	Balance      *d.Balance            `json:"balance,omitempty"`
}

// TestConnection performs strictly read-only GET requests (plans, products, balance)
// using either the unsaved form values or the currently persisted credentials.
func (s *DirectConfigService) TestConnection(ctx context.Context, patch *DirectConfigPatch) (*DirectTestResult, error) {
	if s == nil || s.factory == nil {
		return nil, ErrDirectConfigCredsRequired
	}
	current := s.loadSnapshot(ctx)
	baseURL := current.Config.APIBaseURL
	appID := current.Config.AppID
	appSecret := current.Config.AppSecret
	if patch != nil {
		if patch.APIBaseURL != nil && strings.TrimSpace(*patch.APIBaseURL) != "" {
			normalized, err := validateBaseURLSyntax(*patch.APIBaseURL)
			if err != nil {
				return nil, err
			}
			baseURL = normalized
		}
		if patch.ClearCredentials != nil && *patch.ClearCredentials {
			appID, appSecret = "", ""
		} else {
			if patch.AppID != nil && strings.TrimSpace(*patch.AppID) != "" {
				appID = strings.TrimSpace(*patch.AppID)
			}
			if patch.AppSecret != nil && strings.TrimSpace(*patch.AppSecret) != "" {
				appSecret = strings.TrimSpace(*patch.AppSecret)
			}
		}
	}
	if appID == "" || appSecret == "" {
		return nil, ErrDirectConfigCredsRequired
	}
	if !appIDPattern.MatchString(appID) || !secretPattern.MatchString(appSecret) {
		return nil, ErrDirectConfigCredsInvalid
	}
	gw, err := s.factory(baseURL, appID, appSecret)
	if err != nil {
		return nil, ErrDirectConfigBaseURLInvalid
	}
	plansData, err := gw.Plans(ctx)
	if err != nil {
		return nil, err
	}
	cardsData, err := gw.Products(ctx)
	if err != nil {
		return nil, err
	}
	var balPtr *d.Balance
	if bal, bErr := gw.Balance(ctx); bErr == nil {
		balPtr = &bal
	}
	cards := make([]d.DirectCardProduct, 0, len(cardsData))
	for _, card := range cardsData {
		cards = append(cards, toDomainCardProduct(card))
	}
	enabledPlans := 0
	for _, p := range plansData.Plans {
		if p.Enabled {
			enabledPlans++
		}
	}
	return &DirectTestResult{
		Enabled:      enabledPlans > 0 && len(plansData.Regions) > 0,
		OptionsCount: enabledPlans * len(plansData.Regions),
		Cards:        cards,
		Balance:      balPtr,
	}, nil
}
