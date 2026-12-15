package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/smsverify/contract"
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/shopspring/decimal"
)

const (
	defaultSMSActivateURL = "https://api.sms-activate.ae/stubs/handler_api.php"
	maxResponseBytes      = 32 << 20
)

var commonServiceNames = map[string]string{
	"dr":  "OpenAI / ChatGPT",
	"tg":  "Telegram",
	"wa":  "WhatsApp",
	"go":  "Google / Gmail",
	"ds":  "Discord",
	"tw":  "X / Twitter",
	"ig":  "Instagram",
	"fb":  "Facebook",
	"wx":  "Apple",
	"am":  "Amazon",
	"mb":  "Yahoo",
	"mm":  "Microsoft",
	"lf":  "TikTok",
	"acl": "Claude",
}

var commonCountryNames = map[string]string{
	"187": "United States",
	"16":  "United Kingdom",
	"36":  "Canada",
	"43":  "Germany",
	"78":  "France",
	"182": "Japan",
	"190": "South Korea",
	"196": "Singapore",
	"14":  "Hong Kong",
	"55":  "Taiwan",
	"6":   "Indonesia",
	"10":  "Vietnam",
	"52":  "Thailand",
	"7":   "Malaysia",
	"4":   "Philippines",
	"175": "Australia",
	"48":  "Netherlands",
	"15":  "Poland",
	"56":  "Spain",
	"86":  "Italy",
}

// NewGateway creates a ProviderGateway from runtime gateway options.
func NewGateway(opts contract.GatewayOptions) (contract.ProviderGateway, error) {
	switch strings.ToLower(strings.TrimSpace(opts.Provider)) {
	case domain.ProviderMock:
		return NewMockGateway(), nil
	case domain.ProviderSMSMan:
		return newSMSManClient(opts.BaseURL, opts.APIKey, opts.UpstreamCurrency)
	case "", domain.ProviderSMSActivate:
		key := strings.TrimSpace(opts.APIKey)
		if key == "" {
			return nil, contract.ErrProviderUnconfigured
		}
		endpoint := strings.TrimSpace(opts.BaseURL)
		if endpoint == "" {
			endpoint = defaultSMSActivateURL
		}
		parsed, err := url.Parse(endpoint)
		if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
			return nil, contract.ErrInvalidConfig
		}
		return &SMSActivateClient{
			baseURL:          endpoint,
			apiKey:           key,
			upstreamCurrency: strings.ToUpper(strings.TrimSpace(opts.UpstreamCurrency)),
			httpClient: &http.Client{
				Timeout: 30 * time.Second,
			},
		}, nil
	default:
		return nil, contract.ErrInvalidConfig
	}
}

// SMSActivateClient implements ProviderGateway for SMS-Activate compatible REST endpoints.
type SMSActivateClient struct {
	baseURL          string
	apiKey           string
	upstreamCurrency string
	httpClient       *http.Client
}

func (c *SMSActivateClient) doRequest(ctx context.Context, params url.Values) (string, error) {
	u, err := url.Parse(c.baseURL)
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("api_key", c.apiKey)
	for k, vals := range params {
		for _, v := range vals {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", err
	}
	if resp.StatusCode >= 400 {
		return "", fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	return strings.TrimSpace(string(bodyBytes)), nil
}

func (c *SMSActivateClient) TestConnection(ctx context.Context) (string, error) {
	body, err := c.doRequest(ctx, url.Values{"action": {"getBalance"}})
	if err != nil {
		return "", err
	}
	if strings.HasPrefix(body, "ACCESS_BALANCE:") {
		return strings.TrimSpace(strings.TrimPrefix(body, "ACCESS_BALANCE:")), nil
	}
	return "", fmt.Errorf("upstream error: %s", body)
}

func (c *SMSActivateClient) FetchCatalog(ctx context.Context) ([]contract.ProviderCatalogEntry, error) {
	body, err := c.doRequest(ctx, url.Values{"action": {"getPrices"}})
	if err != nil {
		return nil, err
	}
	// SMS-Activate getPrices format: { "<countryId>": { "<serviceCode>": { "cost": 1.23, "count": 50 } } }
	raw := map[string]map[string]struct {
		Cost  json.Number `json:"cost"`
		Count json.Number `json:"count"`
	}{}
	if err := json.Unmarshal([]byte(body), &raw); err != nil {
		return nil, fmt.Errorf("decode catalog: %w", err)
	}
	entries := make([]contract.ProviderCatalogEntry, 0, 128)
	for countryCode, services := range raw {
		countryName := commonCountryNames[countryCode]
		if countryName == "" {
			countryName = "Region " + countryCode
		}
		for serviceCode, item := range services {
			stock, _ := strconv.Atoi(item.Count.String())
			if stock <= 0 {
				continue
			}
			cost, err := decimal.NewFromString(strings.TrimSpace(item.Cost.String()))
			if err != nil || cost.LessThanOrEqual(decimal.Zero) {
				continue
			}
			svcName := commonServiceNames[serviceCode]
			if svcName == "" {
				svcName = strings.ToUpper(serviceCode)
			}
			entries = append(entries, contract.ProviderCatalogEntry{
				ServiceCode: serviceCode,
				ServiceName: svcName,
				CountryCode: countryCode,
				CountryName: countryName,
				Cost:        cost,
				Stock:       stock,
			})
		}
	}
	return entries, nil
}

func (c *SMSActivateClient) AcquireNumber(ctx context.Context, serviceCode, countryCode string) (string, string, error) {
	body, err := c.doRequest(ctx, url.Values{
		"action":  {"getNumber"},
		"service": {serviceCode},
		"country": {countryCode},
	})
	if err != nil {
		return "", "", err
	}
	// Expected: ACCESS_NUMBER:<activation_id>:<phone_number>
	parts := strings.SplitN(body, ":", 3)
	if len(parts) == 3 && parts[0] == "ACCESS_NUMBER" {
		return strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2]), nil
	}
	return "", "", fmt.Errorf("acquire failed: %s", body)
}

func (c *SMSActivateClient) CheckStatus(ctx context.Context, activationID string) (string, string, error) {
	body, err := c.doRequest(ctx, url.Values{
		"action": {"getStatus"},
		"id":     {activationID},
	})
	if err != nil {
		return "", "", err
	}
	switch {
	case strings.HasPrefix(body, "STATUS_OK:"):
		code := strings.TrimSpace(strings.TrimPrefix(body, "STATUS_OK:"))
		return contract.ProviderStatusReceived, code, nil
	case body == "STATUS_WAIT_CODE" || body == "STATUS_WAIT_RETRY" || body == "STATUS_WAIT_RESEND":
		return contract.ProviderStatusWaiting, "", nil
	case body == "STATUS_CANCEL":
		return contract.ProviderStatusCancelled, "", nil
	default:
		return "", "", errors.New("unexpected upstream status: " + body)
	}
}

func (c *SMSActivateClient) CancelActivation(ctx context.Context, activationID string) error {
	body, err := c.doRequest(ctx, url.Values{
		"action": {"setStatus"},
		"id":     {activationID},
		"status": {"8"},
	})
	if err != nil {
		return fmt.Errorf("%w: %v", contract.ErrCancelRejected, err)
	}
	upper := strings.ToUpper(strings.TrimSpace(body))
	switch {
	case upper == "ACCESS_CANCEL" || upper == "ALREADY_CANCEL" || upper == "STATUS_CANCEL" || strings.HasPrefix(upper, "ACCESS_CANCEL:"):
		return nil
	default:
		return fmt.Errorf("%w: %s", contract.ErrCancelRejected, body)
	}
}

func (c *SMSActivateClient) CompleteActivation(ctx context.Context, activationID string) error {
	_, err := c.doRequest(ctx, url.Values{
		"action": {"setStatus"},
		"id":     {activationID},
		"status": {"6"},
	})
	return err
}

// MockGateway provides deterministic catalog and activation simulation for testing and demo mode.
type MockGateway struct{}

func NewMockGateway() *MockGateway {
	return &MockGateway{}
}

func (m *MockGateway) TestConnection(context.Context) (string, error) {
	return "999.00", nil
}

func (m *MockGateway) FetchCatalog(context.Context) ([]contract.ProviderCatalogEntry, error) {
	return []contract.ProviderCatalogEntry{
		{ServiceCode: "dr", ServiceName: "OpenAI / ChatGPT", CountryCode: "187", CountryName: "United States", Cost: decimal.RequireFromString("0.55"), Stock: 120},
		{ServiceCode: "dr", ServiceName: "OpenAI / ChatGPT", CountryCode: "16", CountryName: "United Kingdom", Cost: decimal.RequireFromString("0.45"), Stock: 85},
		{ServiceCode: "dr", ServiceName: "OpenAI / ChatGPT", CountryCode: "182", CountryName: "Japan", Cost: decimal.RequireFromString("0.65"), Stock: 42},
		{ServiceCode: "go", ServiceName: "Google / Gmail", CountryCode: "187", CountryName: "United States", Cost: decimal.RequireFromString("0.35"), Stock: 150},
		{ServiceCode: "go", ServiceName: "Google / Gmail", CountryCode: "6", CountryName: "Indonesia", Cost: decimal.RequireFromString("0.18"), Stock: 220},
		{ServiceCode: "acl", ServiceName: "Claude", CountryCode: "187", CountryName: "United States", Cost: decimal.RequireFromString("0.60"), Stock: 75},
		{ServiceCode: "tg", ServiceName: "Telegram", CountryCode: "187", CountryName: "United States", Cost: decimal.RequireFromString("0.50"), Stock: 64},
		{ServiceCode: "tg", ServiceName: "Telegram", CountryCode: "6", CountryName: "Indonesia", Cost: decimal.RequireFromString("0.22"), Stock: 210},
		{ServiceCode: "wa", ServiceName: "WhatsApp", CountryCode: "6", CountryName: "Indonesia", Cost: decimal.RequireFromString("0.25"), Stock: 190},
		{ServiceCode: "ds", ServiceName: "Discord", CountryCode: "187", CountryName: "United States", Cost: decimal.RequireFromString("0.30"), Stock: 95},
	}, nil
}

func (m *MockGateway) AcquireNumber(_ context.Context, serviceCode, countryCode string) (string, string, error) {
	id := fmt.Sprintf("mock-%s-%s-%d", serviceCode, countryCode, time.Now().UnixNano())
	phone := fmt.Sprintf("+1555%07d", time.Now().UnixNano()%10000000)
	return id, phone, nil
}

func (m *MockGateway) CheckStatus(_ context.Context, _ string) (string, string, error) {
	return contract.ProviderStatusReceived, "849201", nil
}

func (m *MockGateway) CancelActivation(_ context.Context, _ string) error {
	return nil
}

func (m *MockGateway) CompleteActivation(_ context.Context, _ string) error {
	return nil
}
