package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/shopspring/decimal"
)

const directAPISuffix = "/api/v1"

type directClient struct {
	http          *http.Client
	baseURL       string
	appID, secret string
}

// ValidateDirectBaseURL enforces HTTPS on a public host without credentials, query, or fragment.
func ValidateDirectBaseURL(raw string) (string, error) {
	trimmed := strings.TrimRight(strings.TrimSpace(raw), "/")
	if trimmed == "" {
		trimmed = d.DefaultDirectAPIBaseURL
	}
	trimmed = strings.TrimSuffix(trimmed, directAPISuffix)
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return "", d.ErrInvalid
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return "", d.ErrInvalid
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified()) {
		return "", d.ErrInvalid
	}
	return u.Scheme + "://" + u.Host + strings.TrimRight(u.Path, "/"), nil
}

// NewDirect constructs the production Avanfinity API gateway for read + write operations.
func NewDirect(rawBaseURL, appID, secret string) (c.DirectGateway, error) {
	base, err := ValidateDirectBaseURL(rawBaseURL)
	if err != nil {
		return nil, err
	}
	return NewDirectWithHTTP(base, appID, secret, merchantHTTP)
}

// NewDirectWithHTTP constructs a DirectGateway with a custom baseURL and HTTP client (useful for tests).
func NewDirectWithHTTP(baseURL, appID, secret string, httpClient *http.Client) (c.DirectGateway, error) {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	base = strings.TrimSuffix(base, directAPISuffix)
	if base == "" || strings.TrimSpace(appID) == "" || strings.TrimSpace(secret) == "" {
		return nil, d.ErrInvalid
	}
	if httpClient == nil {
		httpClient = merchantHTTP
	}
	return &directClient{
		http:    httpClient,
		baseURL: base + directAPISuffix,
		appID:   strings.TrimSpace(appID),
		secret:  strings.TrimSpace(secret),
	}, nil
}

func (g *directClient) doJSON(ctx context.Context, method, path string, bodyObj any, extraHeaders map[string]string, out any) (int, error) {
	var bodyReader io.Reader
	if bodyObj != nil {
		raw, err := json.Marshal(bodyObj)
		if err != nil {
			return 0, d.ErrInvalid
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.baseURL+path, bodyReader)
	if err != nil {
		return 0, &c.DirectAPIError{Code: "invalid_request"}
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	if bodyObj != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("X-App-Id", g.appID)
	req.Header.Set("X-App-Secret", g.secret)
	for k, v := range extraHeaders {
		if strings.TrimSpace(v) != "" {
			req.Header.Set(k, v)
		}
	}
	resp, err := g.http.Do(req)
	if err != nil {
		return 0, &c.DirectAPIError{Code: "network_error"}
	}
	defer resp.Body.Close()

	rawBody, readErr := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if readErr != nil || len(rawBody) > maxBytes {
		return resp.StatusCode, &c.DirectAPIError{HTTPStatus: resp.StatusCode, Code: "invalid_response"}
	}

	var envelope struct {
		Code      *int            `json:"code"`
		ErrorCode string          `json:"errorCode"`
		Data      json.RawMessage `json:"data"`
	}
	_ = json.Unmarshal(rawBody, &envelope)

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		apiErr := &c.DirectAPIError{
			HTTPStatus: resp.StatusCode,
			Code:       strings.TrimSpace(envelope.ErrorCode),
		}
		if resp.StatusCode == http.StatusTooManyRequests {
			if sec, err := strconv.Atoi(strings.TrimSpace(resp.Header.Get("Retry-After"))); err == nil && sec > 0 {
				apiErr.RetryAfter = time.Duration(sec) * time.Second
			} else {
				apiErr.RetryAfter = 60 * time.Second
			}
		}
		return resp.StatusCode, apiErr
	}
	if envelope.Code == nil || *envelope.Code != 0 || len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return resp.StatusCode, &c.DirectAPIError{
			HTTPStatus: resp.StatusCode,
			Code:       firstNonEmpty(strings.TrimSpace(envelope.ErrorCode), "invalid_response"),
		}
	}
	if out != nil && json.Unmarshal(envelope.Data, out) != nil {
		return resp.StatusCode, &c.DirectAPIError{HTTPStatus: resp.StatusCode, Code: "invalid_response"}
	}
	return resp.StatusCode, nil
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func (g *directClient) Plans(ctx context.Context) (c.LivePlansData, error) {
	var wire struct {
		Version int64 `json:"version"`
		Plans   []struct {
			Key        string `json:"key"`
			Label      string `json:"label"`
			Currency   string `json:"currency"`
			Enabled    *bool  `json:"enabled"`
			ServiceFee string `json:"customerServiceFee"`
			Expected   *int64 `json:"expectedAmountMinor"`
			Min        *int64 `json:"minAmountMinor"`
			Max        *int64 `json:"maxAmountMinor"`
		} `json:"plans"`
		Regions []d.Region `json:"checkoutCountries"`
	}
	if _, err := g.doJSON(ctx, http.MethodGet, "/gpt-direct/plans", nil, nil, &wire); err != nil {
		return c.LivePlansData{}, err
	}
	if wire.Version < 1 || wire.Plans == nil || wire.Regions == nil {
		return c.LivePlansData{}, d.ErrDirectInvalidCatalog
	}
	seen := make(map[string]bool, len(wire.Plans))
	plans := make([]c.LivePlanItem, 0, len(wire.Plans))
	for _, p := range wire.Plans {
		if !planKey.MatchString(p.Key) || seen[p.Key] || !currency.MatchString(p.Currency) || p.Enabled == nil || !amounts(p.ServiceFee) {
			return c.LivePlansData{}, d.ErrDirectInvalidCatalog
		}
		seen[p.Key] = true
		label := strings.TrimSpace(p.Label)
		if label == "" {
			label = p.Key
		}
		plans = append(plans, c.LivePlanItem{
			Key:        p.Key,
			Label:      label,
			Currency:   strings.ToUpper(strings.TrimSpace(p.Currency)),
			Enabled:    *p.Enabled,
			ServiceFee: p.ServiceFee,
			Expected:   p.Expected,
			Min:        p.Min,
			Max:        p.Max,
		})
	}
	regions := make([]d.Region, 0, len(wire.Regions))
	for _, rg := range wire.Regions {
		if !country.MatchString(rg.Country) || !currency.MatchString(rg.Currency) {
			return c.LivePlansData{}, d.ErrDirectInvalidCatalog
		}
		regions = append(regions, d.Region{
			Country:  strings.ToUpper(strings.TrimSpace(rg.Country)),
			Currency: strings.ToUpper(strings.TrimSpace(rg.Currency)),
		})
	}
	return c.LivePlansData{Version: wire.Version, Plans: plans, Regions: regions}, nil
}

func (g *directClient) Products(ctx context.Context) ([]c.LiveCardProduct, error) {
	var wire []struct {
		Code             string  `json:"productCode"`
		Description      *string `json:"description"`
		Issuer           string  `json:"issuer"`
		Network          string  `json:"network"`
		OpenFee          string  `json:"openFee"`
		OpenQuoteVersion string  `json:"openQuoteVersion"`
		Rate             string  `json:"rechargeRate"`
		Min              string  `json:"minAmount"`
		Max              string  `json:"maxAmount"`
		CanOpen          *bool   `json:"canOpen"`
		OpenAIBlocked    *bool   `json:"openAiBlocked"`
		OpenAIDisabled   *bool   `json:"openaiDisabled"`
		Blocked          *bool   `json:"googleChatgptBlocked"`
	}
	if _, err := g.doJSON(ctx, http.MethodGet, "/products", nil, nil, &wire); err != nil {
		return nil, err
	}
	out := make([]c.LiveCardProduct, 0, len(wire))
	for _, p := range wire {
		if !code.MatchString(p.Code) || !amounts(p.OpenFee, p.Rate, p.Min, p.Max) || p.Blocked == nil {
			return nil, d.ErrDirectInvalidCatalog
		}
		canOpen := p.CanOpen == nil || *p.CanOpen
		openAIBlocked := p.OpenAIBlocked != nil && *p.OpenAIBlocked
		openAIDisabled := p.OpenAIDisabled != nil && *p.OpenAIDisabled
		googleBlocked := *p.Blocked
		restricted := !canOpen || openAIBlocked || openAIDisabled || googleBlocked
		name := ""
		if p.Description != nil {
			name = strings.TrimSpace(*p.Description)
		}
		if name == "" {
			name = strings.TrimSpace(strings.TrimSpace(p.Issuer) + " " + strings.TrimSpace(p.Network))
		}
		if name == "" {
			name = p.Code
		}
		out = append(out, c.LiveCardProduct{
			Code:                 p.Code,
			Name:                 name,
			OpenFee:              p.OpenFee,
			OpenQuoteVersion:     strings.TrimSpace(p.OpenQuoteVersion),
			Rate:                 p.Rate,
			Min:                  p.Min,
			Max:                  p.Max,
			CanOpen:              canOpen,
			OpenAIBlocked:        openAIBlocked,
			OpenAIDisabled:       openAIDisabled,
			GoogleChatGPTBlocked: googleBlocked,
			Restricted:           restricted,
		})
	}
	return out, nil
}

func (g *directClient) Quotes(ctx context.Context) ([]d.Reference, error) {
	var wire struct {
		List []json.RawMessage `json:"list"`
	}
	if _, err := g.doJSON(ctx, http.MethodGet, "/gpt-direct/observed-quotes", nil, nil, &wire); err != nil {
		return nil, err
	}
	if wire.List == nil {
		return nil, d.ErrDirectInvalidCatalog
	}
	out := make([]d.Reference, 0, len(wire.List))
	for _, row := range wire.List {
		var q d.Reference
		if json.Unmarshal(row, &q) != nil || !validReference(q) {
			continue
		}
		out = append(out, q)
	}
	if len(wire.List) > 0 && len(out) == 0 {
		return nil, d.ErrDirectInvalidCatalog
	}
	return out, nil
}

func (g *directClient) Balance(ctx context.Context) (d.Balance, error) {
	var data d.Balance
	if _, err := g.doJSON(ctx, http.MethodGet, "/balance", nil, nil, &data); err != nil {
		return d.Balance{}, err
	}
	if !amounts(strings.TrimPrefix(data.Available, "-"), strings.TrimPrefix(data.Total, "-"), data.Locked, data.Reserved) {
		return d.Balance{}, d.ErrUpstream
	}
	return data, nil
}

func (g *directClient) Preflight(ctx context.Context, req c.PreflightRequest) (*c.PreflightResult, error) {
	payload := map[string]any{
		"credential": map[string]any{
			"mode":    "session",
			"session": req.Session,
		},
	}
	if strings.TrimSpace(req.PaymentCountry) != "" {
		payload["paymentCountry"] = strings.ToUpper(strings.TrimSpace(req.PaymentCountry))
	}
	if strings.TrimSpace(req.PaymentCurrency) != "" {
		payload["paymentCurrency"] = strings.ToUpper(strings.TrimSpace(req.PaymentCurrency))
	}
	var wire struct {
		Email              string `json:"email"`
		CurrentPlan        string `json:"currentPlan"`
		PreflightToken     string `json:"preflightToken"`
		PreflightExpiresAt string `json:"preflightExpiresAt"`
		PaymentCountry     string `json:"paymentCountry"`
		PaymentCurrency    string `json:"paymentCurrency"`
		ChallengeID        string `json:"challengeId"`
		LoginChallenge     any    `json:"loginChallenge"`
		Quotes             map[string]struct {
			AmountMajor       string `json:"amountMajor"`
			AmountMinor       int64  `json:"amountMinor"`
			Currency          string `json:"currency"`
			MinorUnitExponent int    `json:"minorUnitExponent"`
		} `json:"quotes"`
		QuoteEstimatesUSD map[string]string `json:"quoteEstimatesUsd"`
		QuoteErrors       map[string]string `json:"quoteErrors"`
		QuoteError        string            `json:"quoteError"`
		FundingBufferUSD  string            `json:"fundingBufferUsd"`
		UpgradeCurrencies map[string]string `json:"upgradeCurrencies"`
	}
	status, err := g.doJSON(ctx, http.MethodPost, "/gpt-direct/preflight", payload, nil, &wire)
	if err != nil {
		var apiErr *c.DirectAPIError
		if errors.As(err, &apiErr) {
			codeUpper := strings.ToUpper(apiErr.Code)
			if status == http.StatusBadRequest || status == http.StatusUnprocessableEntity {
				if strings.Contains(codeUpper, "SESSION") || strings.Contains(codeUpper, "CREDENTIAL") || strings.Contains(codeUpper, "TOKEN") || strings.Contains(codeUpper, "AUTH") {
					return nil, c.ErrSessionInvalid
				}
			}
		}
		return nil, err
	}
	if wire.ChallengeID != "" || wire.LoginChallenge != nil || strings.TrimSpace(wire.PreflightToken) == "" {
		return &c.PreflightResult{HasLoginChallenge: true}, nil
	}
	expiresAt, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(wire.PreflightExpiresAt))
	if err != nil {
		expiresAt = time.Now().UTC().Add(3 * time.Minute)
	}
	quotes := make(map[string]c.PreflightQuote, len(wire.Quotes))
	for k, q := range wire.Quotes {
		quotes[k] = c.PreflightQuote{
			AmountMajor:       q.AmountMajor,
			AmountMinor:       q.AmountMinor,
			Currency:          strings.ToUpper(strings.TrimSpace(q.Currency)),
			MinorUnitExponent: q.MinorUnitExponent,
		}
	}
	return &c.PreflightResult{
		Email:              wire.Email,
		CurrentPlan:        wire.CurrentPlan,
		PreflightToken:     wire.PreflightToken,
		PreflightExpiresAt: expiresAt.UTC(),
		PaymentCountry:     strings.ToUpper(strings.TrimSpace(wire.PaymentCountry)),
		PaymentCurrency:    strings.ToUpper(strings.TrimSpace(wire.PaymentCurrency)),
		Quotes:             quotes,
		QuoteEstimatesUSD:  wire.QuoteEstimatesUSD,
		QuoteErrors:        wire.QuoteErrors,
		QuoteError:         wire.QuoteError,
		FundingBufferUSD:   strings.TrimSpace(wire.FundingBufferUSD),
		UpgradeCurrencies:  wire.UpgradeCurrencies,
	}, nil
}

type wireGptOrder struct {
	ID              string `json:"id"`
	ClientRequestID string `json:"clientRequestId"`
	Plan            string `json:"plan"`
	Status          string `json:"status"`
	Revision        *int64 `json:"revision"`
	OperationStatus string `json:"operationStatus"`
	Payment         struct {
		Status          string `json:"status"`
		TargetConfirmed *bool  `json:"targetConfirmed"`
	} `json:"payment"`
	Processing struct {
		Active *bool  `json:"active"`
		Status string `json:"status"`
	} `json:"processing"`
	WillRenew          *bool  `json:"willRenew"`
	NeedsRenewalCancel *bool  `json:"needsRenewalCancel"`
	UpdatedAt          string `json:"updatedAt"`
	Financials         *struct {
		TotalChargedUSD string `json:"totalChargedUsd"`
	} `json:"financials"`
}

func toDirectOrderSnapshot(w wireGptOrder) (*c.DirectOrderSnapshot, error) {
	if !validUUID(w.ID) || !planKey.MatchString(w.Plan) {
		return nil, d.ErrUpstream
	}
	var rev int64
	if w.Revision != nil && *w.Revision >= 0 {
		rev = *w.Revision
	}
	updatedAt, _ := d.OrderTime(w.UpdatedAt)
	if updatedAt.IsZero() {
		updatedAt = time.Now().UTC()
	}
	snap := &c.DirectOrderSnapshot{
		ID:                 strings.ToLower(strings.TrimSpace(w.ID)),
		ClientRequestID:    strings.TrimSpace(w.ClientRequestID),
		Plan:               strings.TrimSpace(w.Plan),
		Status:             strings.ToLower(strings.TrimSpace(w.Status)),
		Revision:           rev,
		OperationStatus:    strings.ToUpper(strings.TrimSpace(w.OperationStatus)),
		PaymentStatus:      strings.ToLower(strings.TrimSpace(w.Payment.Status)),
		TargetConfirmed:    w.Payment.TargetConfirmed != nil && *w.Payment.TargetConfirmed,
		ProcessingActive:   w.Processing.Active != nil && *w.Processing.Active,
		ProcessingStatus:   strings.ToLower(strings.TrimSpace(w.Processing.Status)),
		WillRenew:          w.WillRenew,
		NeedsRenewalCancel: w.NeedsRenewalCancel,
		UpdatedAt:          updatedAt,
	}
	if w.Financials != nil && strings.TrimSpace(w.Financials.TotalChargedUSD) != "" {
		if dec, err := decimal.NewFromString(strings.TrimSpace(w.Financials.TotalChargedUSD)); err == nil && !dec.IsNegative() {
			cents := dec.Mul(decimal.NewFromInt(100)).Round(0).IntPart()
			snap.ChargedUSDCents = &cents
		}
	}
	return snap, nil
}

func (g *directClient) CreateOrder(ctx context.Context, req c.CreateOrderRequest) (*c.DirectOrderSnapshot, error) {
	payload := map[string]any{
		"cardId":                     0,
		"plan":                       req.Plan,
		"credential":                 map[string]any{"mode": "session", "session": req.Session},
		"preflightToken":             req.PreflightToken,
		"clientRequestId":            req.ClientRequestID,
		"pricingVersion":             req.PricingVersion,
		"expectedCustomerServiceFee": req.ExpectedCustomerServiceFee,
		"autoCard": map[string]any{
			"productCode":                req.AutoCard.ProductCode,
			"initAmount":                 req.AutoCard.InitAmount,
			"expectedOpenFee":            req.AutoCard.ExpectedOpenFee,
			"expectedInitialRechargeFee": req.AutoCard.ExpectedInitialRechargeFee,
			"openQuoteVersion":           req.AutoCard.OpenQuoteVersion,
			"quoteCountry":               req.AutoCard.QuoteCountry,
			"quoteCurrency":              req.AutoCard.QuoteCurrency,
			"quotedAmountUsd":            req.AutoCard.QuotedAmountUSD,
			"reuseExisting":              req.AutoCard.ReuseExisting,
			"oneCardPerAccount":          req.AutoCard.OneCardPerAccount,
		},
	}
	headers := map[string]string{
		"Idempotency-Key": req.IdempotencyKey,
	}
	var wire wireGptOrder
	_, err := g.doJSON(ctx, http.MethodPost, "/gpt-direct/orders", payload, headers, &wire)
	if err != nil {
		var apiErr *c.DirectAPIError
		if errors.As(err, &apiErr) {
			switch strings.ToUpper(apiErr.Code) {
			case "PREFLIGHT_REQUIRED", "PREFLIGHT_EXPIRED", "PRICE_CHANGED", "OPEN_QUOTE_VERSION_MISMATCH":
				return nil, c.ErrQuoteExpired
			case "SPENDABLE_BALANCE_INSUFFICIENT", "INSUFFICIENT_BALANCE":
				return nil, c.ErrBalanceInsufficient
			}
		}
		return nil, err
	}
	return toDirectOrderSnapshot(wire)
}

func (g *directClient) GetOrder(ctx context.Context, upstreamOrderID string) (*c.DirectOrderSnapshot, error) {
	id := strings.TrimSpace(upstreamOrderID)
	if !validUUID(id) {
		return nil, d.ErrInvalid
	}
	var wire struct {
		Order wireGptOrder `json:"order"`
	}
	if _, err := g.doJSON(ctx, http.MethodGet, "/gpt-direct/orders/"+id, nil, nil, &wire); err != nil {
		return nil, err
	}
	if !strings.EqualFold(id, wire.Order.ID) {
		return nil, d.ErrUpstream
	}
	return toDirectOrderSnapshot(wire.Order)
}
