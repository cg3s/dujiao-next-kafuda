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
	"github.com/shopspring/decimal"
)

const defaultSMSManURL = "https://api.sms-man.com/control"

// SMSManClient implements ProviderGateway for the native SMS-Man API v2.0 (/control/*).
type SMSManClient struct {
	baseURL          string
	token            string
	upstreamCurrency string
	httpClient       *http.Client
}

func newSMSManClient(baseURL, token, upstreamCurrency string) (*SMSManClient, error) {
	key := strings.TrimSpace(token)
	if key == "" {
		return nil, contract.ErrProviderUnconfigured
	}
	endpoint := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if endpoint == "" {
		endpoint = defaultSMSManURL
	}
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "https" && parsed.Scheme != "http") || parsed.Host == "" {
		return nil, contract.ErrInvalidConfig
	}
	curr := strings.ToUpper(strings.TrimSpace(upstreamCurrency))
	if len(curr) != 3 {
		curr = "USD"
	}
	return &SMSManClient{
		baseURL:          endpoint,
		token:            key,
		upstreamCurrency: curr,
		httpClient: &http.Client{
			Timeout: 30 * time.Second,
		},
	}, nil
}

type smsManErrorEnvelope struct {
	ErrorCode string `json:"error_code"`
	ErrorMsg  string `json:"error_msg"`
}

func (e smsManErrorEnvelope) hasError() bool {
	return strings.TrimSpace(e.ErrorCode) != ""
}

func (e smsManErrorEnvelope) message() string {
	code := strings.TrimSpace(e.ErrorCode)
	msg := strings.TrimSpace(e.ErrorMsg)
	if msg != "" && code != "" {
		return fmt.Sprintf("%s (%s)", msg, code)
	}
	if msg != "" {
		return msg
	}
	return code
}

func (c *SMSManClient) doRequest(ctx context.Context, path string, params url.Values) ([]byte, error) {
	u, err := url.Parse(c.baseURL + "/" + strings.TrimLeft(path, "/"))
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("token", c.token)
	for k, vals := range params {
		for _, v := range vals {
			q.Set(k, v)
		}
	}
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		var env smsManErrorEnvelope
		if json.Unmarshal(bodyBytes, &env) == nil && env.hasError() {
			return nil, fmt.Errorf("upstream status %d: %s", resp.StatusCode, env.message())
		}
		return nil, fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	return bodyBytes, nil
}

// flexString decodes JSON string or numeric values into a trimmed string.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = ""
		return nil
	}
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		*f = flexString(strings.TrimSpace(s))
		return nil
	}
	*f = flexString(trimmed)
	return nil
}

func (f flexString) String() string { return string(f) }

func (f flexString) Int() int {
	v, err := strconv.Atoi(strings.TrimSpace(string(f)))
	if err == nil {
		return v
	}
	dec, decErr := decimal.NewFromString(strings.TrimSpace(string(f)))
	if decErr != nil {
		return 0
	}
	return int(dec.IntPart())
}

func (c *SMSManClient) TestConnection(ctx context.Context) (string, error) {
	params := url.Values{}
	if c.upstreamCurrency != "" {
		params.Set("currency", c.upstreamCurrency)
	}
	body, err := c.doRequest(ctx, "get-balance", params)
	if err != nil {
		return "", err
	}
	var res struct {
		smsManErrorEnvelope
		Balance flexString `json:"balance"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", fmt.Errorf("decode balance: %w", err)
	}
	if res.hasError() {
		return "", fmt.Errorf("upstream error: %s", res.message())
	}
	if res.Balance.String() == "" {
		return "", errors.New("upstream returned empty balance")
	}
	return res.Balance.String(), nil
}

type smsManEntity struct {
	ID    flexString `json:"id"`
	Title string     `json:"title"`
	Name  string     `json:"name"`
	Code  string     `json:"code"`
}

func parseSMSManEntityMap(body []byte) (map[string]string, error) {
	var env smsManErrorEnvelope
	if json.Unmarshal(body, &env) == nil && env.hasError() {
		return nil, fmt.Errorf("upstream error: %s", env.message())
	}

	out := map[string]string{}
	addEntity := func(fallbackKey string, ent smsManEntity) {
		id := strings.TrimSpace(ent.ID.String())
		if id == "" {
			id = strings.TrimSpace(fallbackKey)
		}
		label := strings.TrimSpace(ent.Title)
		if label == "" {
			label = strings.TrimSpace(ent.Name)
		}
		if label == "" {
			label = strings.TrimSpace(ent.Code)
		}
		if id != "" && label != "" {
			out[id] = label
		}
		if code := strings.ToLower(strings.TrimSpace(ent.Code)); code != "" && label != "" {
			if _, exists := out[code]; !exists {
				out[code] = label
			}
		}
		if name := strings.ToLower(strings.TrimSpace(ent.Name)); name != "" && label != "" {
			if _, exists := out[name]; !exists {
				out[name] = label
			}
		}
	}

	// Shape A: JSON array [{"id": 1, "title": "..."}]
	var arr []smsManEntity
	if err := json.Unmarshal(body, &arr); err == nil {
		for _, item := range arr {
			addEntity("", item)
		}
		return out, nil
	}

	// Shape B: JSON map {"1": {"id": "1", "title": "..."}}
	var obj map[string]smsManEntity
	if err := json.Unmarshal(body, &obj); err == nil {
		for k, item := range obj {
			addEntity(k, item)
		}
		return out, nil
	}

	return out, fmt.Errorf("decode smsman metadata")
}

type smsManPriceItem struct {
	CountryID     flexString `json:"country_id"`
	ApplicationID flexString `json:"application_id"`
	Cost          flexString `json:"cost"`
	Price         flexString `json:"price"`
	Count         flexString `json:"count"`
}

func (p smsManPriceItem) effectiveCost() (decimal.Decimal, bool) {
	raw := p.Cost.String()
	if raw == "" {
		raw = p.Price.String()
	}
	d, err := decimal.NewFromString(strings.TrimSpace(raw))
	if err != nil || d.LessThanOrEqual(decimal.Zero) {
		return decimal.Zero, false
	}
	return d, true
}

func (c *SMSManClient) FetchCatalog(ctx context.Context) ([]contract.ProviderCatalogEntry, error) {
	countriesBody, err := c.doRequest(ctx, "countries", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch countries: %w", err)
	}
	countryNames, err := parseSMSManEntityMap(countriesBody)
	if err != nil {
		return nil, fmt.Errorf("parse countries: %w", err)
	}

	appsBody, err := c.doRequest(ctx, "applications", nil)
	if err != nil {
		return nil, fmt.Errorf("fetch applications: %w", err)
	}
	appNames, err := parseSMSManEntityMap(appsBody)
	if err != nil {
		return nil, fmt.Errorf("parse applications: %w", err)
	}

	priceParams := url.Values{}
	if c.upstreamCurrency != "" {
		priceParams.Set("currency", c.upstreamCurrency)
	}
	pricesBody, err := c.doRequest(ctx, "get-prices", priceParams)
	if err != nil {
		return nil, fmt.Errorf("fetch prices: %w", err)
	}

	var env smsManErrorEnvelope
	if json.Unmarshal(pricesBody, &env) == nil && env.hasError() {
		return nil, fmt.Errorf("upstream prices error: %s", env.message())
	}

	entries := make([]contract.ProviderCatalogEntry, 0, 256)
	appendEntry := func(countryCode, serviceCode string, item smsManPriceItem) {
		cc := strings.TrimSpace(countryCode)
		if cc == "" {
			cc = item.CountryID.String()
		}
		sc := strings.TrimSpace(serviceCode)
		if sc == "" {
			sc = item.ApplicationID.String()
		}
		if cc == "" || sc == "" {
			return
		}
		stock := item.Count.Int()
		if stock <= 0 {
			return
		}
		cost, ok := item.effectiveCost()
		if !ok {
			return
		}
		cName := countryNames[cc]
		if cName == "" {
			cName = commonCountryNames[cc]
		}
		if cName == "" {
			cName = "Region " + cc
		}
		sName := appNames[sc]
		if sName == "" {
			sName = appNames[strings.ToLower(sc)]
		}
		if sName == "" {
			sName = commonServiceNames[strings.ToLower(sc)]
		}
		if sName == "" {
			sName = strings.ToUpper(sc)
		}
		entries = append(entries, contract.ProviderCatalogEntry{
			ServiceCode: sc,
			ServiceName: sName,
			CountryCode: cc,
			CountryName: cName,
			Cost:        cost,
			Stock:       stock,
		})
	}

	// Shape 1: Array of price objects [{country_id, application_id, cost, count}]
	var flatArr []smsManPriceItem
	if err := json.Unmarshal(pricesBody, &flatArr); err == nil {
		for _, item := range flatArr {
			appendEntry(item.CountryID.String(), item.ApplicationID.String(), item)
		}
		return entries, nil
	}

	// Shape 2: Nested map { "<country_id>": { "<application_id>": { cost, count } } }
	var nested map[string]map[string]smsManPriceItem
	if err := json.Unmarshal(pricesBody, &nested); err == nil && len(nested) > 0 {
		for countryKey, services := range nested {
			for svcKey, item := range services {
				appendEntry(countryKey, svcKey, item)
			}
		}
		if len(entries) > 0 {
			return entries, nil
		}
	}

	// Shape 3: Flat map { "<application_id>": { country_id, application_id, cost, count } }
	var flatMap map[string]smsManPriceItem
	if err := json.Unmarshal(pricesBody, &flatMap); err == nil {
		for svcKey, item := range flatMap {
			appendEntry(item.CountryID.String(), svcKey, item)
		}
		return entries, nil
	}

	return nil, errors.New("decode smsman catalog prices: unrecognized JSON structure")
}

func (c *SMSManClient) AcquireNumber(ctx context.Context, serviceCode, countryCode string) (string, string, error) {
	params := url.Values{
		"country_id":     {strings.TrimSpace(countryCode)},
		"application_id": {strings.TrimSpace(serviceCode)},
	}
	if c.upstreamCurrency != "" {
		params.Set("currency", c.upstreamCurrency)
	}
	body, err := c.doRequest(ctx, "get-number", params)
	if err != nil {
		return "", "", err
	}
	var res struct {
		smsManErrorEnvelope
		RequestID flexString `json:"request_id"`
		Number    flexString `json:"number"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", "", fmt.Errorf("decode get-number: %w", err)
	}
	if res.hasError() {
		return "", "", fmt.Errorf("acquire failed: %s", res.message())
	}
	reqID := res.RequestID.String()
	phone := res.Number.String()
	if reqID == "" || phone == "" {
		return "", "", fmt.Errorf("acquire returned incomplete response: %s", string(body))
	}
	return reqID, phone, nil
}

func (c *SMSManClient) CheckStatus(ctx context.Context, activationID string) (string, string, error) {
	body, err := c.doRequest(ctx, "get-sms", url.Values{
		"request_id": {strings.TrimSpace(activationID)},
	})
	if err != nil {
		return "", "", err
	}
	var res struct {
		smsManErrorEnvelope
		SMSCode flexString `json:"sms_code"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", "", fmt.Errorf("decode get-sms: %w", err)
	}
	if code := res.SMSCode.String(); code != "" {
		return contract.ProviderStatusReceived, code, nil
	}
	errCode := strings.ToLower(strings.TrimSpace(res.ErrorCode))
	switch errCode {
	case "", "wait_sms", "wait_code", "waiting":
		return contract.ProviderStatusWaiting, "", nil
	case "cancelled", "canceled", "rejected", "reject", "expired", "close", "closed", "request_cancelled", "request_expired", "used":
		return contract.ProviderStatusCancelled, "", nil
	default:
		return "", "", fmt.Errorf("upstream status error: %s", res.message())
	}
}

func (c *SMSManClient) CancelActivation(ctx context.Context, activationID string) error {
	body, err := c.doRequest(ctx, "set-status", url.Values{
		"request_id": {strings.TrimSpace(activationID)},
		"status":     {"reject"},
	})
	if err != nil {
		return fmt.Errorf("%w: %v", contract.ErrCancelRejected, err)
	}
	var res struct {
		smsManErrorEnvelope
		Success *bool `json:"success"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return fmt.Errorf("%w: decode response: %v", contract.ErrCancelRejected, err)
	}
	if res.Success != nil && *res.Success {
		return nil
	}
	errCode := strings.ToLower(strings.TrimSpace(res.ErrorCode))
	switch errCode {
	case "already_cancelled", "already_canceled", "already_rejected", "cancelled", "canceled", "expired":
		return nil
	case "":
		// Some responses omit error_code when status update succeeded without explicit success boolean.
		if res.Success == nil {
			return nil
		}
		return fmt.Errorf("%w: upstream returned success=false", contract.ErrCancelRejected)
	default:
		return fmt.Errorf("%w: %s", contract.ErrCancelRejected, res.message())
	}
}

func (c *SMSManClient) CompleteActivation(ctx context.Context, activationID string) error {
	_, err := c.doRequest(ctx, "set-status", url.Values{
		"request_id": {strings.TrimSpace(activationID)},
		"status":     {"close"},
	})
	return err
}
