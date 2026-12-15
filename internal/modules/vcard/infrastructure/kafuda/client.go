// Package kafuda owns an isolated merchant connection. No order fulfillment
// credentials, auto-card selection or direct-charge callbacks are shared.
package kafuda

import (
	"bytes"
	"context"
	"encoding/json"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const origin = "https://kafuda.com/api/v1"

var safe = regexp.MustCompile("^[a-zA-Z0-9._:-]{1,80}$")

type Client struct {
	token    string
	merchant uint64
	http     *http.Client
	mu       sync.Mutex
	next     time.Time
}

func New(key string, merchant uint64) *Client {
	return &Client{token: strings.TrimSpace(key), merchant: merchant, http: &http.Client{
		Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}
func (*Client) String() string     { return "virtual card provider [redacted]" }
func (s *Client) GoString() string { return s.String() }

func (s *Client) request(ctx context.Context, method, path, ref string, input, out any) error {
	if s.token == "" || s.merchant == 0 || method != http.MethodGet && !safe.MatchString(ref) {
		return d.ErrProvider
	}
	s.mu.Lock()
	wait := time.Now().Before(s.next)
	s.mu.Unlock()
	if wait {
		return d.ErrProvider
	}
	var body io.Reader
	if input != nil {
		b, err := json.Marshal(input)
		if err != nil {
			return d.ErrInvalid
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, origin+path, body)
	if err != nil {
		return d.ErrProvider
	}
	req.Header.Set("Authorization", "Bearer "+s.token)
	if ref != "" {
		req.Header.Set("Idempotency-Key", ref)
		req.GetBody = nil
	}
	if input != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := s.http.Do(req)
	if err != nil {
		return d.ErrProvider
	}
	defer res.Body.Close()
	if res.StatusCode == 429 {
		delay, e := strconv.Atoi(res.Header.Get("Retry-After"))
		if e != nil || delay < 1 {
			delay = 60
		}
		s.mu.Lock()
		s.next = time.Now().Add(time.Duration(min(delay, 3600)) * time.Second)
		s.mu.Unlock()
		return d.ErrProvider
	}
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(raw) > limit {
		return d.ErrProvider
	}
	var envelope struct {
		Data  json.RawMessage `json:"data"`
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if json.Unmarshal(raw, &envelope) != nil {
		return d.ErrProvider
	}
	// Only an explicit validation rejection of THIS request permits release.
	// A timeout, 409, mismatch, truncated response or 5xx always needs reconciliation.
	if res.StatusCode == 400 && envelope.Error != nil && envelope.Error.Code == "validation_error" && len(envelope.Data) == 0 {
		return c.ErrRejected
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 || envelope.Error != nil || len(envelope.Data) == 0 || bytes.Equal(bytes.TrimSpace(envelope.Data), []byte("null")) {
		return d.ErrProvider
	}
	if err := json.Unmarshal(envelope.Data, out); err != nil {
		return d.ErrProvider
	}
	return nil
}
func (s *Client) Account(ctx context.Context) (c.Merchant, error) {
	var data struct {
		User struct {
			ID     uint64
			Status string
		}
		Balance struct {
			Available *int64 `json:"available_cents"`
			Debt      *int64 `json:"debt_cents"`
			Frozen    int64  `json:"frozen_cents"`
			Reserve   int64  `json:"reserve_cents"`
		}
	}
	if err := s.request(ctx, http.MethodGet, "/account", "", nil, &data); err != nil || data.User.ID != s.merchant || data.Balance.Available == nil || data.Balance.Debt == nil {
		return c.Merchant{}, d.ErrProvider
	}
	return c.Merchant{ID: data.User.ID, Status: data.User.Status, Available: *data.Balance.Available, Debt: *data.Balance.Debt, Frozen: data.Balance.Frozen, Reserve: data.Balance.Reserve}, nil
}
func (s *Client) Products(ctx context.Context) ([]d.Product, error) {
	var items []struct {
		d.Product
		Cost *int64 `json:"open_fee_cents"`
	}
	if err := s.request(ctx, http.MethodGet, "/card-products", "", nil, &items); err != nil || len(items) == 0 || len(items) > 500 {
		return nil, d.ErrProvider
	}
	out := make([]d.Product, 0, len(items))
	seen := map[string]bool{}
	for _, v := range items {
		p := v.Product
		if v.Cost == nil || *v.Cost < 0 || *v.Cost > 100000000 || len(p.Code) > 64 || !safe.MatchString(p.Code) || seen[p.Code] || p.Min <= 0 || p.Max < p.Min || p.TopupMin <= 0 || p.FeeBPS != nil && (*p.FeeBPS < 0 || *p.FeeBPS > 10000) {
			return nil, d.ErrProvider
		}
		seen[p.Code] = true
		p.Cost = *v.Cost
		out = append(out, p)
	}
	return out, nil
}
func validID(id string) bool { return strings.HasPrefix(id, "card_") && safe.MatchString(id) }
func (s *Client) Open(ctx context.Context, in c.OpenRequest, ref string) (c.RemoteCard, error) {
	var card c.RemoteCard
	if err := s.request(ctx, http.MethodPost, "/cards", ref, in, &card); err != nil {
		return card, err
	}
	if !validID(card.ID) || card.Product != in.Code {
		return c.RemoteCard{}, d.ErrProvider
	}
	return card, nil
}
func (s *Client) Lookup(ctx context.Context, id string) (c.RemoteCard, error) {
	var card c.RemoteCard
	if !validID(id) {
		return card, d.ErrInvalid
	}
	if err := s.request(ctx, http.MethodGet, "/cards/"+id, "", nil, &card); err != nil || id != card.ID {
		return c.RemoteCard{}, d.ErrProvider
	}
	return card, nil
}
func (s *Client) SetFrozen(ctx context.Context, id string, freeze bool, ref string) error {
	if !validID(id) {
		return d.ErrInvalid
	}
	action := "/unfreeze"
	if freeze {
		action = "/freeze"
	}
	var result json.RawMessage
	return s.request(ctx, http.MethodPost, "/cards/"+id+action, ref, nil, &result)
}

var _ c.Provider = (*Client)(nil)
