package orderwiring

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	ordertransport "github.com/dujiao-next/internal/modules/order/transport/http"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
)

const (
	invoiceLookupProviderAliyunMarket = "aliyun_market"
	invoiceLookupProviderCustom       = "custom"
	invoiceLookupDefaultQueryParam    = "keyword"
	invoiceLookupDefaultAuthHeader    = "Authorization"
	invoiceLookupDefaultAuthPrefix    = "Bearer "
	invoiceLookupDefaultTimeoutSec    = 5
	invoiceLookupMaxSuggestions       = 10
	invoiceLookupCacheTTL             = 10 * time.Minute
	invoiceLookupCacheMaxEntries      = 500
	invoiceLookupMaxResponseBytes     = 1 << 20
)

type invoiceLookupStoredConfig struct {
	Enabled        bool
	Provider       string
	EndpointURL    string
	APIKey         string
	AuthHeader     string
	AuthPrefix     string
	QueryParam     string
	TimeoutSeconds int
}

type invoiceLookupCacheEntry struct {
	items     []ordertransport.InvoiceTitleSuggestion
	expiresAt time.Time
}

// InvoiceLookupOptions configures the invoice title autocomplete manager.
type InvoiceLookupOptions struct {
	OrderStore     ordercontract.Store
	SettingService *settingsapp.Service
	HTTPClient     *http.Client
}

// InvoiceLookupManager handles invoice title autocomplete from order history and external APIs.
type InvoiceLookupManager struct {
	orderStore     ordercontract.Store
	settingService *settingsapp.Service
	httpClient     *http.Client

	cacheMu sync.RWMutex
	cache   map[string]invoiceLookupCacheEntry
}

// NewInvoiceLookupManager creates an InvoiceLookupManager with safe defaults.
func NewInvoiceLookupManager(opts InvoiceLookupOptions) *InvoiceLookupManager {
	return &InvoiceLookupManager{
		orderStore:     opts.OrderStore,
		settingService: opts.SettingService,
		httpClient:     opts.HTTPClient,
		cache:          make(map[string]invoiceLookupCacheEntry),
	}
}

func newInvoiceLookupManagerFromContainer(c *container.Container) *InvoiceLookupManager {
	if c == nil || (c.OrderStore == nil && c.SettingService == nil) {
		return nil
	}
	return NewInvoiceLookupManager(InvoiceLookupOptions{
		OrderStore:     c.OrderStore,
		SettingService: c.SettingService,
	})
}

// GetConfig returns the masked lookup configuration safe for admin display.
func (m *InvoiceLookupManager) GetConfig() (ordertransport.InvoiceLookupConfigView, error) {
	cfg, err := m.loadConfig()
	if err != nil {
		return ordertransport.InvoiceLookupConfigView{}, err
	}
	return toInvoiceLookupConfigView(cfg), nil
}

// UpdateConfig validates and saves the invoice lookup provider configuration.
func (m *InvoiceLookupManager) UpdateConfig(input ordertransport.InvoiceLookupConfigUpdate) (ordertransport.InvoiceLookupConfigView, error) {
	if m == nil || m.settingService == nil {
		return ordertransport.InvoiceLookupConfigView{}, ordertransport.ErrInvoiceLookupConfigInvalid
	}
	existing, err := m.loadConfig()
	if err != nil {
		return ordertransport.InvoiceLookupConfigView{}, err
	}

	provider := normalizeLookupProvider(input.Provider)
	endpointURL := strings.TrimSpace(input.EndpointURL)
	if endpointURL != "" {
		parsed, parseErr := url.Parse(endpointURL)
		if parseErr != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || strings.TrimSpace(parsed.Host) == "" {
			return ordertransport.InvoiceLookupConfigView{}, ordertransport.ErrInvoiceLookupConfigInvalid
		}
	}
	if input.Enabled && endpointURL == "" {
		return ordertransport.InvoiceLookupConfigView{}, ordertransport.ErrInvoiceLookupConfigInvalid
	}

	apiKey := existing.APIKey
	if input.ClearAPIKey {
		apiKey = ""
	} else if trimmedKey := strings.TrimSpace(input.APIKey); trimmedKey != "" {
		apiKey = trimmedKey
	}

	authHeader := strings.TrimSpace(input.AuthHeader)
	if authHeader == "" {
		authHeader = invoiceLookupDefaultAuthHeader
	}
	authPrefix := input.AuthPrefix
	if strings.TrimSpace(authPrefix) == "" && provider == invoiceLookupProviderCustom && input.AuthHeader == "" {
		authPrefix = invoiceLookupDefaultAuthPrefix
	}
	queryParam := strings.TrimSpace(input.QueryParam)
	if queryParam == "" {
		queryParam = invoiceLookupDefaultQueryParam
	}
	timeoutSec := normalizeLookupTimeout(input.TimeoutSeconds)

	next := invoiceLookupStoredConfig{
		Enabled:        input.Enabled,
		Provider:       provider,
		EndpointURL:    endpointURL,
		APIKey:         apiKey,
		AuthHeader:     authHeader,
		AuthPrefix:     authPrefix,
		QueryParam:     queryParam,
		TimeoutSeconds: timeoutSec,
	}
	if _, err := m.settingService.Update(constants.SettingKeyInvoiceLookupConfig, map[string]interface{}{
		"enabled":         next.Enabled,
		"provider":        next.Provider,
		"endpoint_url":    next.EndpointURL,
		"api_key":         next.APIKey,
		"auth_header":     next.AuthHeader,
		"auth_prefix":     next.AuthPrefix,
		"query_param":     next.QueryParam,
		"timeout_seconds": next.TimeoutSeconds,
	}); err != nil {
		return ordertransport.InvoiceLookupConfigView{}, err
	}
	m.clearCache()
	return toInvoiceLookupConfigView(next), nil
}

// TestLookup executes a direct (uncached) call to the configured external API to verify connectivity.
func (m *InvoiceLookupManager) TestLookup(ctx context.Context, keyword string) ([]ordertransport.InvoiceTitleSuggestion, error) {
	keyword = strings.TrimSpace(keyword)
	if len([]rune(keyword)) < 2 {
		return nil, ordertransport.ErrInvoiceLookupConfigInvalid
	}
	cfg, err := m.loadConfig()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfg.EndpointURL) == "" {
		return nil, ordertransport.ErrInvoiceLookupConfigInvalid
	}
	return m.fetchExternalSuggestions(ctx, cfg, keyword)
}

// SearchForAdmin returns suggestions combining store invoice history and external lookup API.
func (m *InvoiceLookupManager) SearchForAdmin(ctx context.Context, keyword string) ([]ordertransport.InvoiceTitleSuggestion, error) {
	keyword = trimLookupKeyword(keyword)
	history := m.searchAdminHistory(keyword)
	external := m.searchExternalCached(ctx, keyword)
	return mergeInvoiceSuggestions(history, external, invoiceLookupMaxSuggestions), nil
}

// SearchForUser returns suggestions combining the user's own invoice history and external lookup API.
func (m *InvoiceLookupManager) SearchForUser(ctx context.Context, userID uint, keyword string) ([]ordertransport.InvoiceTitleSuggestion, error) {
	keyword = trimLookupKeyword(keyword)
	history := m.searchUserHistory(userID, keyword)
	external := m.searchExternalCached(ctx, keyword)
	return mergeInvoiceSuggestions(history, external, invoiceLookupMaxSuggestions), nil
}

// SearchForGuest returns external lookup API suggestions only (never exposes other users' order history).
func (m *InvoiceLookupManager) SearchForGuest(ctx context.Context, keyword string) ([]ordertransport.InvoiceTitleSuggestion, error) {
	keyword = trimLookupKeyword(keyword)
	external := m.searchExternalCached(ctx, keyword)
	return mergeInvoiceSuggestions(nil, external, invoiceLookupMaxSuggestions), nil
}

func (m *InvoiceLookupManager) searchUserHistory(userID uint, keyword string) []ordertransport.InvoiceTitleSuggestion {
	if m == nil || m.orderStore == nil || userID == 0 {
		return nil
	}
	orders, _, err := m.orderStore.ListByUser(ordercontract.ListFilter{
		UserID:   userID,
		Page:     1,
		PageSize: 30,
	})
	if err != nil {
		return nil
	}
	return extractHistorySuggestions(orders, keyword)
}

func (m *InvoiceLookupManager) searchAdminHistory(keyword string) []ordertransport.InvoiceTitleSuggestion {
	if m == nil || m.orderStore == nil {
		return nil
	}
	orders, _, err := m.orderStore.ListAdmin(ordercontract.ListFilter{
		Page:     1,
		PageSize: 50,
	})
	if err != nil {
		return nil
	}
	return extractHistorySuggestions(orders, keyword)
}

func extractHistorySuggestions(orders []orderdomain.Order, keyword string) []ordertransport.InvoiceTitleSuggestion {
	lowerKeyword := strings.ToLower(strings.TrimSpace(keyword))
	seen := make(map[string]struct{})
	out := make([]ordertransport.InvoiceTitleSuggestion, 0, invoiceLookupMaxSuggestions)
	for _, o := range orders {
		if !o.InvoiceRequested || len(o.InvoiceInfoJSON) == 0 {
			continue
		}
		title := invoiceInfoString(o.InvoiceInfoJSON, "title")
		taxNo := invoiceInfoString(o.InvoiceInfoJSON, "tax_no")
		if title == "" {
			continue
		}
		if lowerKeyword != "" &&
			!strings.Contains(strings.ToLower(title), lowerKeyword) &&
			!strings.Contains(strings.ToLower(taxNo), lowerKeyword) {
			continue
		}
		key := strings.ToLower(title) + "|" + strings.ToUpper(taxNo)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, ordertransport.InvoiceTitleSuggestion{
			Title:  title,
			TaxNo:  taxNo,
			Source: "history",
		})
		if len(out) >= invoiceLookupMaxSuggestions {
			break
		}
	}
	return out
}

func (m *InvoiceLookupManager) searchExternalCached(ctx context.Context, keyword string) []ordertransport.InvoiceTitleSuggestion {
	if m == nil || len([]rune(keyword)) < 2 {
		return nil
	}
	cfg, err := m.loadConfig()
	if err != nil || !cfg.Enabled || strings.TrimSpace(cfg.EndpointURL) == "" {
		return nil
	}
	cacheKey := strings.ToLower(keyword)
	if cached, ok := m.getCache(cacheKey); ok {
		return cached
	}
	items, err := m.fetchExternalSuggestions(ctx, cfg, keyword)
	if err != nil {
		logger.Warnw("invoice_lookup_external_failed", "provider", cfg.Provider, "error", err)
		return nil
	}
	m.setCache(cacheKey, items)
	return items
}

func (m *InvoiceLookupManager) fetchExternalSuggestions(ctx context.Context, cfg invoiceLookupStoredConfig, keyword string) ([]ordertransport.InvoiceTitleSuggestion, error) {
	reqURL, err := buildLookupRequestURL(cfg.EndpointURL, cfg.QueryParam, keyword)
	if err != nil {
		return nil, err
	}
	timeout := time.Duration(normalizeLookupTimeout(cfg.TimeoutSeconds)) * time.Second
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	if cfg.APIKey != "" {
		switch cfg.Provider {
		case invoiceLookupProviderAliyunMarket:
			req.Header.Set("Authorization", "APPCODE "+cfg.APIKey)
		default:
			headerName := strings.TrimSpace(cfg.AuthHeader)
			if headerName == "" {
				headerName = invoiceLookupDefaultAuthHeader
			}
			req.Header.Set(headerName, cfg.AuthPrefix+cfg.APIKey)
		}
	}

	client := m.httpClient
	if client == nil {
		client = &http.Client{Timeout: timeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ordertransport.ErrInvoiceLookupFailed, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, invoiceLookupMaxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ordertransport.ErrInvoiceLookupFailed, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: status %d", ordertransport.ErrInvoiceLookupFailed, resp.StatusCode)
	}
	items, err := extractInvoiceSuggestionsFromJSON(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ordertransport.ErrInvoiceLookupFailed, err)
	}
	return items, nil
}

func buildLookupRequestURL(endpointURL, queryParam, keyword string) (string, error) {
	raw := strings.TrimSpace(endpointURL)
	if raw == "" {
		return "", ordertransport.ErrInvoiceLookupConfigInvalid
	}
	if strings.Contains(raw, "{keyword}") {
		return strings.ReplaceAll(raw, "{keyword}", url.QueryEscape(keyword)), nil
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed == nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return "", ordertransport.ErrInvoiceLookupConfigInvalid
	}
	paramName := strings.TrimSpace(queryParam)
	if paramName == "" {
		paramName = invoiceLookupDefaultQueryParam
	}
	q := parsed.Query()
	q.Set(paramName, keyword)
	parsed.RawQuery = q.Encode()
	return parsed.String(), nil
}

var invoiceTitleFieldCandidates = []string{
	"title", "name", "companyName", "company_name", "entName", "ent_name",
	"corpName", "corp_name", "buyerName", "buyer_name", "orgName", "org_name", "nsrmc",
}

var invoiceTaxNoFieldCandidates = []string{
	"tax_no", "taxNo", "creditCode", "credit_code", "creditNo", "credit_no",
	"taxId", "tax_id", "taxNum", "tax_num", "shuihao", "nsrsbh", "regNo", "reg_no", "code",
}

func extractInvoiceSuggestionsFromJSON(body []byte) ([]ordertransport.InvoiceTitleSuggestion, error) {
	var parsed interface{}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, err
	}
	var collected []ordertransport.InvoiceTitleSuggestion
	collectSuggestionsRecursive(parsed, &collected, 0)
	return mergeInvoiceSuggestions(nil, collected, invoiceLookupMaxSuggestions), nil
}

func collectSuggestionsRecursive(node interface{}, out *[]ordertransport.InvoiceTitleSuggestion, depth int) {
	if node == nil || depth > 5 || len(*out) >= invoiceLookupMaxSuggestions*2 {
		return
	}
	switch v := node.(type) {
	case []interface{}:
		for _, elem := range v {
			collectSuggestionsRecursive(elem, out, depth+1)
		}
	case map[string]interface{}:
		title := firstStringField(v, invoiceTitleFieldCandidates)
		taxNo := firstStringField(v, invoiceTaxNoFieldCandidates)
		if title != "" && (taxNo != "" || !hasNestedCollection(v)) {
			*out = append(*out, ordertransport.InvoiceTitleSuggestion{
				Title:  title,
				TaxNo:  taxNo,
				Source: "external",
			})
		}
		for _, containerKey := range []string{"items", "list", "records", "rows", "data", "result", "showapi_res_body"} {
			if child, ok := v[containerKey]; ok {
				collectSuggestionsRecursive(child, out, depth+1)
			}
		}
	}
}

func hasNestedCollection(m map[string]interface{}) bool {
	for _, key := range []string{"items", "list", "records", "rows", "data", "result", "showapi_res_body"} {
		if child, ok := m[key]; ok {
			switch child.(type) {
			case []interface{}, map[string]interface{}:
				return true
			}
		}
	}
	return false
}

func firstStringField(m map[string]interface{}, candidates []string) string {
	for _, key := range candidates {
		if raw, ok := m[key]; ok && raw != nil {
			if s, ok := raw.(string); ok {
				if trimmed := strings.TrimSpace(s); trimmed != "" {
					return trimmed
				}
			}
		}
	}
	return ""
}

func mergeInvoiceSuggestions(history, external []ordertransport.InvoiceTitleSuggestion, limit int) []ordertransport.InvoiceTitleSuggestion {
	if limit <= 0 {
		limit = invoiceLookupMaxSuggestions
	}
	result := make([]ordertransport.InvoiceTitleSuggestion, 0, limit)
	byTitleIdx := make(map[string]int)
	seenPair := make(map[string]struct{})

	appendOne := func(item ordertransport.InvoiceTitleSuggestion) {
		title := strings.TrimSpace(item.Title)
		taxNo := strings.TrimSpace(item.TaxNo)
		if title == "" {
			return
		}
		normTitle := strings.ToLower(title)
		pairKey := normTitle + "|" + strings.ToUpper(taxNo)
		if _, dup := seenPair[pairKey]; dup {
			return
		}
		// If history had this exact title without tax_no and external supplies tax_no, upgrade in-place.
		if idx, exists := byTitleIdx[normTitle]; exists {
			if result[idx].TaxNo == "" && taxNo != "" {
				result[idx].TaxNo = taxNo
				seenPair[pairKey] = struct{}{}
				return
			}
			if taxNo == "" {
				return
			}
		}
		if len(result) >= limit {
			return
		}
		item.Title = title
		item.TaxNo = taxNo
		byTitleIdx[normTitle] = len(result)
		seenPair[pairKey] = struct{}{}
		result = append(result, item)
	}

	for _, item := range history {
		appendOne(item)
	}
	for _, item := range external {
		appendOne(item)
	}
	return result
}

func (m *InvoiceLookupManager) loadConfig() (invoiceLookupStoredConfig, error) {
	cfg := invoiceLookupStoredConfig{
		Provider:       invoiceLookupProviderAliyunMarket,
		AuthHeader:     invoiceLookupDefaultAuthHeader,
		AuthPrefix:     invoiceLookupDefaultAuthPrefix,
		QueryParam:     invoiceLookupDefaultQueryParam,
		TimeoutSeconds: invoiceLookupDefaultTimeoutSec,
	}
	if m == nil || m.settingService == nil {
		return cfg, nil
	}
	raw, err := m.settingService.GetByKey(constants.SettingKeyInvoiceLookupConfig)
	if err != nil {
		return cfg, err
	}
	if len(raw) == 0 {
		return cfg, nil
	}
	if b, ok := raw["enabled"].(bool); ok {
		cfg.Enabled = b
	}
	if s, ok := raw["provider"].(string); ok {
		cfg.Provider = normalizeLookupProvider(s)
	}
	if s, ok := raw["endpoint_url"].(string); ok {
		cfg.EndpointURL = strings.TrimSpace(s)
	}
	if s, ok := raw["api_key"].(string); ok {
		cfg.APIKey = strings.TrimSpace(s)
	}
	if s, ok := raw["auth_header"].(string); ok && strings.TrimSpace(s) != "" {
		cfg.AuthHeader = strings.TrimSpace(s)
	}
	if s, ok := raw["auth_prefix"].(string); ok {
		cfg.AuthPrefix = s
	}
	if s, ok := raw["query_param"].(string); ok && strings.TrimSpace(s) != "" {
		cfg.QueryParam = strings.TrimSpace(s)
	}
	switch v := raw["timeout_seconds"].(type) {
	case float64:
		cfg.TimeoutSeconds = normalizeLookupTimeout(int(v))
	case int:
		cfg.TimeoutSeconds = normalizeLookupTimeout(v)
	case int64:
		cfg.TimeoutSeconds = normalizeLookupTimeout(int(v))
	}
	return cfg, nil
}

func toInvoiceLookupConfigView(cfg invoiceLookupStoredConfig) ordertransport.InvoiceLookupConfigView {
	return ordertransport.InvoiceLookupConfigView{
		Enabled:        cfg.Enabled,
		Provider:       cfg.Provider,
		EndpointURL:    cfg.EndpointURL,
		HasAPIKey:      cfg.APIKey != "",
		AuthHeader:     cfg.AuthHeader,
		AuthPrefix:     cfg.AuthPrefix,
		QueryParam:     cfg.QueryParam,
		TimeoutSeconds: cfg.TimeoutSeconds,
	}
}

func normalizeLookupProvider(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case invoiceLookupProviderCustom:
		return invoiceLookupProviderCustom
	default:
		return invoiceLookupProviderAliyunMarket
	}
}

func normalizeLookupTimeout(sec int) int {
	if sec <= 0 {
		return invoiceLookupDefaultTimeoutSec
	}
	if sec < 2 {
		return 2
	}
	if sec > 15 {
		return 15
	}
	return sec
}

func trimLookupKeyword(raw string) string {
	trimmed := strings.TrimSpace(raw)
	runes := []rune(trimmed)
	if len(runes) > 64 {
		return string(runes[:64])
	}
	return trimmed
}

func (m *InvoiceLookupManager) getCache(key string) ([]ordertransport.InvoiceTitleSuggestion, bool) {
	m.cacheMu.RLock()
	entry, ok := m.cache[key]
	m.cacheMu.RUnlock()
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	copied := make([]ordertransport.InvoiceTitleSuggestion, len(entry.items))
	copy(copied, entry.items)
	return copied, true
}

func (m *InvoiceLookupManager) setCache(key string, items []ordertransport.InvoiceTitleSuggestion) {
	now := time.Now()
	copied := make([]ordertransport.InvoiceTitleSuggestion, len(items))
	copy(copied, items)
	m.cacheMu.Lock()
	if len(m.cache) >= invoiceLookupCacheMaxEntries {
		for k, v := range m.cache {
			if now.After(v.expiresAt) {
				delete(m.cache, k)
			}
		}
		if len(m.cache) >= invoiceLookupCacheMaxEntries {
			m.cache = make(map[string]invoiceLookupCacheEntry)
		}
	}
	m.cache[key] = invoiceLookupCacheEntry{
		items:     copied,
		expiresAt: now.Add(invoiceLookupCacheTTL),
	}
	m.cacheMu.Unlock()
}

func (m *InvoiceLookupManager) clearCache() {
	m.cacheMu.Lock()
	m.cache = make(map[string]invoiceLookupCacheEntry)
	m.cacheMu.Unlock()
}
