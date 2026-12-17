package application

import (
	"context"
	"strings"
	"time"

	"github.com/dujiao-next/internal/crypto"
	"github.com/dujiao-next/internal/modules/smsverify/contract"
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// AdminConfigView is the safe admin representation (never exposes plaintext API key).
type AdminConfigView struct {
	Enabled                       bool     `json:"enabled"`
	StorefrontPath                string   `json:"storefront_path"`
	Provider                      string   `json:"provider"`
	APIBaseURL                    string   `json:"api_base_url"`
	HasAPIKey                     bool     `json:"has_api_key"`
	UpstreamCurrency              string   `json:"upstream_currency"`
	ExchangeRate                  string   `json:"exchange_rate"`
	Currency                      string   `json:"currency"`
	MarkupMode                    string   `json:"markup_mode"`
	MarkupPercent                 string   `json:"markup_percent"`
	MarkupAmount                  string   `json:"markup_amount"`
	MinPrice                      string   `json:"min_price"`
	CancelMinSeconds              int      `json:"cancel_min_seconds"`
	ExpireSeconds                 int      `json:"expire_seconds"`
	CatalogRefreshIntervalSeconds int      `json:"catalog_refresh_interval_seconds"`
	ServiceAllowlist              []string `json:"service_allowlist"`
	CountryAllowlist              []string `json:"country_allowlist"`
	UpdatedAt                     string   `json:"updated_at,omitempty"`
}

// UpdateConfigInput carries admin config updates. Blank APIKey keeps existing encrypted key.
type UpdateConfigInput struct {
	Enabled                       bool     `json:"enabled"`
	StorefrontPath                *string  `json:"storefront_path,omitempty"`
	Provider                      string   `json:"provider"`
	APIBaseURL                    string   `json:"api_base_url"`
	APIKey                        string   `json:"api_key"`
	ClearAPIKey                   bool     `json:"clear_api_key"`
	UpstreamCurrency              string   `json:"upstream_currency"`
	ExchangeRate                  string   `json:"exchange_rate"`
	Currency                      string   `json:"currency"`
	MarkupMode                    string   `json:"markup_mode"`
	MarkupPercent                 string   `json:"markup_percent"`
	MarkupAmount                  string   `json:"markup_amount"`
	MinPrice                      string   `json:"min_price"`
	CancelMinSeconds              int      `json:"cancel_min_seconds"`
	ExpireSeconds                 int      `json:"expire_seconds"`
	CatalogRefreshIntervalSeconds *int     `json:"catalog_refresh_interval_seconds,omitempty"`
	ServiceAllowlist              []string `json:"service_allowlist"`
	CountryAllowlist              []string `json:"country_allowlist"`
}

// ConfigService manages encrypted smsverify provider configuration.
type ConfigService struct {
	store          contract.Store
	secretKey      []byte
	adminPath      string
	gatewayFactory contract.GatewayFactory
}

func NewConfigService(store contract.Store, appSecretKey string, factory contract.GatewayFactory) *ConfigService {
	return &ConfigService{
		store:          store,
		secretKey:      crypto.DeriveKey(appSecretKey),
		gatewayFactory: factory,
	}
}

// SetAdminPath 在启动装配时指定后台占用的路径前缀。
func (s *ConfigService) SetAdminPath(path string) {
	s.adminPath = path
}

func defaultExchangeRateFor(upstreamCurrency, settlementCurrency string) decimal.Decimal {
	up := strings.ToUpper(strings.TrimSpace(upstreamCurrency))
	st := strings.ToUpper(strings.TrimSpace(settlementCurrency))
	if up == "" || st == "" || up == st {
		return decimal.NewFromInt(1)
	}
	if up == "USD" && st == "CNY" {
		return decimal.RequireFromString("7.30")
	}
	return decimal.NewFromInt(1)
}

func defaultSetting() *domain.Setting {
	return &domain.Setting{
		Profile:                       domain.DefaultProfile,
		Enabled:                       false,
		StorefrontPath:                domain.DefaultStorefrontPath,
		Provider:                      domain.ProviderSMSMan,
		APIBaseURL:                    "",
		UpstreamCurrency:              "USD",
		ExchangeRate:                  money.FromDecimal(decimal.RequireFromString("7.30")),
		Currency:                      "CNY",
		MarkupMode:                    domain.MarkupModePercent,
		MarkupPercent:                 money.FromDecimal(decimal.NewFromInt(30)),
		MarkupAmount:                  money.FromDecimal(decimal.Zero),
		MinPrice:                      money.FromDecimal(decimal.NewFromInt(1)),
		CancelMinSeconds:              120,
		ExpireSeconds:                 900,
		CatalogRefreshIntervalSeconds: domain.DefaultCatalogRefreshIntervalSeconds,
		ServiceAllowlistJSON:          jsonmap.JSON{"codes": []interface{}{"openai", "google", "claude"}},
		CountryAllowlistJSON:          jsonmap.JSON{"codes": []interface{}{}},
	}
}

func (s *ConfigService) LoadSetting() (*domain.Setting, error) {
	if s == nil || s.store == nil {
		return defaultSetting(), nil
	}
	rec, err := s.store.GetSetting(domain.DefaultProfile)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return defaultSetting(), nil
	}
	// 后台前缀可能在重启后变化，旧路径与当前配置冲突时回退到默认入口。
	path, ok := domain.NormalizeStorefrontPath(rec.StorefrontPath, s.adminPath)
	if !ok {
		path = domain.DefaultStorefrontPath
	}
	rec.StorefrontPath = path
	if rec.CancelMinSeconds < 30 {
		rec.CancelMinSeconds = 120
	}
	if rec.ExpireSeconds < 180 {
		rec.ExpireSeconds = 900
	}
	rec.CatalogRefreshIntervalSeconds = normalizeCatalogRefreshIntervalSeconds(rec.CatalogRefreshIntervalSeconds)
	if strings.TrimSpace(rec.Currency) == "" {
		rec.Currency = "CNY"
	}
	if strings.TrimSpace(rec.UpstreamCurrency) == "" {
		rec.UpstreamCurrency = "USD"
	}
	if rec.ExchangeRate.Decimal.LessThanOrEqual(decimal.Zero) {
		rec.ExchangeRate = money.FromDecimal(defaultExchangeRateFor(rec.UpstreamCurrency, rec.Currency))
	}
	if strings.TrimSpace(rec.Provider) == "" {
		rec.Provider = domain.ProviderSMSMan
	}
	rec.MarkupMode = normalizeMarkupMode(rec.MarkupMode)
	return rec, nil
}

func normalizeCatalogRefreshIntervalSeconds(raw int) int {
	if raw < 0 {
		return -1
	}
	if raw == 0 {
		return domain.DefaultCatalogRefreshIntervalSeconds
	}
	if raw < domain.MinCatalogRefreshIntervalSeconds {
		return domain.MinCatalogRefreshIntervalSeconds
	}
	if raw > domain.MaxCatalogRefreshIntervalSeconds {
		return domain.MaxCatalogRefreshIntervalSeconds
	}
	return raw
}

func normalizeMarkupMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case domain.MarkupModeFixed:
		return domain.MarkupModeFixed
	default:
		return domain.MarkupModePercent
	}
}

func (s *ConfigService) IsEnabled() bool {
	enabled, _ := s.StorefrontConfig()
	return enabled
}

// StorefrontConfig 从同一份配置读取前台开关和路径，避免公开配置重复查询。
func (s *ConfigService) StorefrontConfig() (enabled bool, path string) {
	setting, err := s.LoadSetting()
	if err != nil || setting == nil {
		return false, domain.DefaultStorefrontPath
	}
	enabled = setting.Enabled && (setting.Provider == domain.ProviderMock || strings.TrimSpace(setting.APIKeyEncrypted) != "")
	return enabled, setting.StorefrontPath
}

func extractCodes(raw jsonmap.JSON) []string {
	if raw == nil {
		return []string{}
	}
	list, ok := raw["codes"].([]interface{})
	if !ok {
		return []string{}
	}
	out := make([]string, 0, len(list))
	for _, item := range list {
		if str, ok := item.(string); ok {
			trimmed := strings.TrimSpace(str)
			if trimmed != "" {
				out = append(out, trimmed)
			}
		}
	}
	return out
}

func normalizeCodes(raw []string) []interface{} {
	seen := make(map[string]struct{}, len(raw))
	out := make([]interface{}, 0, len(raw))
	for _, item := range raw {
		code := strings.ToLower(strings.TrimSpace(item))
		if code == "" {
			continue
		}
		if _, dup := seen[code]; dup {
			continue
		}
		seen[code] = struct{}{}
		out = append(out, code)
	}
	return out
}

func toAdminConfigView(rec *domain.Setting) AdminConfigView {
	if rec == nil {
		rec = defaultSetting()
	}
	updated := ""
	if !rec.UpdatedAt.IsZero() {
		updated = rec.UpdatedAt.UTC().Format(time.RFC3339)
	}
	return AdminConfigView{
		Enabled:                       rec.Enabled,
		StorefrontPath:                rec.StorefrontPath,
		Provider:                      rec.Provider,
		APIBaseURL:                    rec.APIBaseURL,
		HasAPIKey:                     strings.TrimSpace(rec.APIKeyEncrypted) != "",
		UpstreamCurrency:              rec.UpstreamCurrency,
		ExchangeRate:                  rec.ExchangeRate.Decimal.Round(4).StringFixed(4),
		Currency:                      rec.Currency,
		MarkupMode:                    normalizeMarkupMode(rec.MarkupMode),
		MarkupPercent:                 rec.MarkupPercent.Decimal.Round(2).StringFixed(2),
		MarkupAmount:                  rec.MarkupAmount.Decimal.Round(2).StringFixed(2),
		MinPrice:                      rec.MinPrice.Decimal.Round(2).StringFixed(2),
		CancelMinSeconds:              rec.CancelMinSeconds,
		ExpireSeconds:                 rec.ExpireSeconds,
		CatalogRefreshIntervalSeconds: normalizeCatalogRefreshIntervalSeconds(rec.CatalogRefreshIntervalSeconds),
		ServiceAllowlist:              extractCodes(rec.ServiceAllowlistJSON),
		CountryAllowlist:              extractCodes(rec.CountryAllowlistJSON),
		UpdatedAt:                     updated,
	}
}

func (s *ConfigService) GetAdminConfig() (AdminConfigView, error) {
	rec, err := s.LoadSetting()
	if err != nil {
		return AdminConfigView{}, err
	}
	return toAdminConfigView(rec), nil
}

func (s *ConfigService) UpdateConfig(input UpdateConfigInput) (AdminConfigView, error) {
	rec, err := s.LoadSetting()
	if err != nil {
		return AdminConfigView{}, err
	}
	if input.StorefrontPath != nil {
		path, ok := domain.NormalizeStorefrontPath(*input.StorefrontPath, s.adminPath)
		if !ok {
			return AdminConfigView{}, contract.ErrInvalidRoutePath
		}
		rec.StorefrontPath = path
	}
	providerName := strings.ToLower(strings.TrimSpace(input.Provider))
	if providerName == "" {
		providerName = domain.ProviderSMSMan
	}
	if providerName != domain.ProviderSMSMan && providerName != domain.ProviderSMSActivate && providerName != domain.ProviderMock {
		return AdminConfigView{}, contract.ErrInvalidConfig
	}

	markupMode := normalizeMarkupMode(rec.MarkupMode)
	if rawMode := strings.ToLower(strings.TrimSpace(input.MarkupMode)); rawMode != "" {
		if rawMode != domain.MarkupModePercent && rawMode != domain.MarkupModeFixed {
			return AdminConfigView{}, contract.ErrInvalidConfig
		}
		markupMode = rawMode
	}

	markup := rec.MarkupPercent.Decimal
	if strings.TrimSpace(input.MarkupPercent) != "" {
		parsed, err := decimal.NewFromString(strings.TrimSpace(input.MarkupPercent))
		if err != nil || parsed.LessThan(decimal.Zero) || parsed.GreaterThan(decimal.NewFromInt(1000)) {
			return AdminConfigView{}, contract.ErrInvalidConfig
		}
		markup = parsed.Round(2)
	}

	markupAmount := rec.MarkupAmount.Decimal
	if strings.TrimSpace(input.MarkupAmount) != "" {
		parsed, err := decimal.NewFromString(strings.TrimSpace(input.MarkupAmount))
		if err != nil || parsed.LessThan(decimal.Zero) || parsed.GreaterThan(decimal.NewFromInt(10000)) {
			return AdminConfigView{}, contract.ErrInvalidConfig
		}
		markupAmount = parsed.Round(2)
	}

	minPrice := rec.MinPrice.Decimal
	if strings.TrimSpace(input.MinPrice) != "" {
		parsed, err := decimal.NewFromString(strings.TrimSpace(input.MinPrice))
		if err != nil || parsed.LessThan(decimal.Zero) {
			return AdminConfigView{}, contract.ErrInvalidConfig
		}
		minPrice = parsed.Round(2)
	}

	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if len(currency) != 3 {
		currency = "CNY"
	}

	upstreamCurrency := strings.ToUpper(strings.TrimSpace(input.UpstreamCurrency))
	if len(upstreamCurrency) != 3 {
		if len(strings.TrimSpace(rec.UpstreamCurrency)) == 3 {
			upstreamCurrency = strings.ToUpper(strings.TrimSpace(rec.UpstreamCurrency))
		} else {
			upstreamCurrency = "USD"
		}
	}

	exchangeRate := rec.ExchangeRate.Decimal
	if strings.TrimSpace(input.ExchangeRate) != "" {
		parsed, err := decimal.NewFromString(strings.TrimSpace(input.ExchangeRate))
		if err != nil || parsed.LessThanOrEqual(decimal.Zero) || parsed.GreaterThan(decimal.NewFromInt(10000)) {
			return AdminConfigView{}, contract.ErrInvalidConfig
		}
		exchangeRate = parsed.Round(6)
	} else if exchangeRate.LessThanOrEqual(decimal.Zero) {
		exchangeRate = defaultExchangeRateFor(upstreamCurrency, currency)
	}

	cancelMin := input.CancelMinSeconds
	if cancelMin <= 0 {
		cancelMin = 120
	}
	if cancelMin < 30 {
		cancelMin = 30
	}
	if cancelMin > 600 {
		cancelMin = 600
	}

	expireSec := input.ExpireSeconds
	if expireSec <= 0 {
		expireSec = 900
	}
	if expireSec < cancelMin+60 {
		expireSec = cancelMin + 60
	}
	if expireSec > 3600 {
		expireSec = 3600
	}

	refreshIntervalSec := normalizeCatalogRefreshIntervalSeconds(rec.CatalogRefreshIntervalSeconds)
	if input.CatalogRefreshIntervalSeconds != nil {
		refreshIntervalSec = normalizeCatalogRefreshIntervalSeconds(*input.CatalogRefreshIntervalSeconds)
	}

	encryptedKey := rec.APIKeyEncrypted
	if input.ClearAPIKey {
		encryptedKey = ""
	} else if trimmedKey := strings.TrimSpace(input.APIKey); trimmedKey != "" {
		enc, err := crypto.Encrypt(s.secretKey, trimmedKey)
		if err != nil {
			return AdminConfigView{}, err
		}
		encryptedKey = enc
	}

	rec.Profile = domain.DefaultProfile
	rec.Enabled = input.Enabled
	rec.Provider = providerName
	rec.APIBaseURL = strings.TrimSpace(input.APIBaseURL)
	rec.APIKeyEncrypted = encryptedKey
	rec.UpstreamCurrency = upstreamCurrency
	rec.ExchangeRate = money.FromDecimal(exchangeRate)
	rec.Currency = currency
	rec.MarkupMode = markupMode
	rec.MarkupPercent = money.FromDecimal(markup)
	rec.MarkupAmount = money.FromDecimal(markupAmount)
	rec.MinPrice = money.FromDecimal(minPrice)
	rec.CancelMinSeconds = cancelMin
	rec.ExpireSeconds = expireSec
	rec.CatalogRefreshIntervalSeconds = refreshIntervalSec
	rec.ServiceAllowlistJSON = jsonmap.JSON{"codes": normalizeCodes(input.ServiceAllowlist)}
	rec.CountryAllowlistJSON = jsonmap.JSON{"codes": normalizeCodes(input.CountryAllowlist)}

	if err := s.store.SaveSetting(rec); err != nil {
		return AdminConfigView{}, err
	}
	return toAdminConfigView(rec), nil
}

func (s *ConfigService) BuildGateway() (contract.ProviderGateway, *domain.Setting, error) {
	if s == nil || s.gatewayFactory == nil {
		return nil, nil, contract.ErrProviderUnconfigured
	}
	rec, err := s.LoadSetting()
	if err != nil {
		return nil, nil, err
	}
	apiKey := ""
	if strings.TrimSpace(rec.APIKeyEncrypted) != "" {
		decrypted, err := crypto.Decrypt(s.secretKey, rec.APIKeyEncrypted)
		if err != nil {
			return nil, rec, contract.ErrProviderUnconfigured
		}
		apiKey = decrypted
	}
	gw, err := s.gatewayFactory(contract.GatewayOptions{
		Provider:         rec.Provider,
		BaseURL:          rec.APIBaseURL,
		APIKey:           apiKey,
		UpstreamCurrency: rec.UpstreamCurrency,
	})
	if err != nil {
		return nil, rec, err
	}
	return gw, rec, nil
}

func (s *ConfigService) TestConnection(ctx context.Context) (string, string, error) {
	gw, rec, err := s.BuildGateway()
	if err != nil {
		return "", "", err
	}
	balance, err := gw.TestConnection(ctx)
	if err != nil {
		return "", "", err
	}
	upstreamCurrency := "USD"
	if rec != nil && strings.TrimSpace(rec.UpstreamCurrency) != "" {
		upstreamCurrency = rec.UpstreamCurrency
	}
	return balance, upstreamCurrency, nil
}
