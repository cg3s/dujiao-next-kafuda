package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/dujiao-next/internal/modules/orbitcard/contract"
)

const (
	readerHost     = "orbitcard.cc"
	readerPageSize = 20
)

var (
	readerTransport = &http.Transport{
		TLSHandshakeTimeout:    5 * time.Second,
		IdleConnTimeout:        60 * time.Second,
		MaxResponseHeaderBytes: 64 << 10,
	}
	readerID     = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
	readerRegion = regexp.MustCompile(`^[A-Z]{2}$`)
)

type reader struct {
	http           *http.Client
	apiKey, secret string
}

func (reader) Format(s fmt.State, _ rune) { fmt.Fprint(s, "[redacted]") }
func (reader) LogValue() slog.Value       { return slog.StringValue("[redacted]") }

// NewReader does not probe permissions or issue any request on construction.
func NewReader(apiKey, secret string) (contract.Reader, error) {
	if !validSigningHeader(apiKey) || !validSigningHeader(secret) {
		return nil, &APIError{Kind: "configuration"}
	}
	return &reader{
		apiKey: apiKey, secret: secret,
		http: &http.Client{
			Transport:     readerTransport,
			Timeout:       15 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Only these fields can enter a signed read. No arbitrary request bodies,
// idempotency keys, credentials, or sensitive card options are accepted.
type readInput struct {
	PlanType      string `json:"plan_type,omitempty"`
	ServiceCode   string `json:"service_code,omitempty"`
	CardID        int64  `json:"card_id,omitempty"`
	Type          string `json:"type,omitempty"`
	Page          int    `json:"page,omitempty"`
	PageSize      int    `json:"page_size,omitempty"`
	TaskNo        string `json:"task_no,omitempty"`
	ClientOrderNo string `json:"client_order_no,omitempty"`
}

func invalidRead() error      { return &APIError{Kind: "invalid_request"} }
func invalidData() error      { return &APIError{Kind: "protocol", Status: http.StatusOK} }
func validPage(page int) bool { return page >= 1 && page <= 100 }

func (r *reader) read(ctx context.Context, action string, input readInput, out any) error {
	if ctx == nil || ctx.Err() != nil {
		return &APIError{Kind: "unavailable"}
	}
	switch action {
	case "getSubscriptionPlans", "getSubscriptionPaymentRegions", "getSubscriptionList", "getSubscription",
		"getAccountBalance", "getProductCode", "getCardList", "cardDetail", "cardTransaction", "getCardFlow":
	default:
		return invalidRead()
	}
	body, err := json.Marshal(input)
	if err != nil {
		return invalidRead()
	}
	path := "/api/open/v1/" + action
	h, err := Sign(r.apiKey, r.secret, readerHost, path, body, "")
	if err != nil {
		return invalidRead()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+readerHost+path, bytes.NewReader(body))
	if err != nil {
		return invalidRead()
	}
	// A signed attempt is single-use. Do not offer the transport a replay
	// body, even for a read: a detail lookup may trigger a fee record.
	req.GetBody = nil
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("X-API-Key", h.APIKey)
	req.Header.Set("X-Timestamp", h.Timestamp)
	req.Header.Set("X-Nonce", h.Nonce)
	req.Header.Set("X-Signature", h.Signature)

	resp, err := r.http.Do(req)
	if err != nil {
		return &APIError{Kind: "unavailable"}
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return &APIError{Status: resp.StatusCode, Kind: "unavailable"}
	}
	data, err := DecodeResponse(resp.StatusCode, raw, resp.Header.Get("Retry-After"), time.Now())
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK || json.Unmarshal(data, out) != nil {
		return &APIError{Status: resp.StatusCode, Kind: "protocol"}
	}
	return nil
}

// A page with missing records, a mismatched cursor or extra records must
// not replace a previously verified snapshot.
type readPage struct {
	Page  *int `json:"page"`
	Size  *int `json:"page_size"`
	Total *int `json:"total"`
}

func (p readPage) valid(page, count int) bool {
	if count > readerPageSize || (p.Page != nil && *p.Page != page) || (p.Size != nil && *p.Size != readerPageSize) {
		return false
	}
	if p.Total == nil {
		return true
	}
	return *p.Total >= 0 && count == min(readerPageSize, max(0, *p.Total-(page-1)*readerPageSize))
}
