package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/google/uuid"
)

const (
	baseURL  = "https://www.avanfinity.com/api/v1"
	maxBytes = 4 << 20
)

var (
	merchantHTTP = &http.Client{
		Timeout: 12 * time.Second,
		// Never forward merchant headers to a redirect target.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	currency    = regexp.MustCompile("^[A-Z]{3}$")
	country     = regexp.MustCompile("^[A-Z]{2}$")
	planKey     = regexp.MustCompile("^(go|plus|pro_5x|pro_20x|pro_25x|credits_[0-9]{3,7})$")
	code        = regexp.MustCompile("^[a-zA-Z0-9_.:-]{1,80}$")
	decimalText = regexp.MustCompile(`^[0-9]{1,24}(\.[0-9]{1,6})?$`)
	// FX-derived quotes can have more precision than balances and fees.
	// Leave room for three minor-unit digits when converting to int64.
	quoteDecimal = regexp.MustCompile(`^[0-9]{1,15}(\.[0-9]{1,18})?$`)
)

type reader struct {
	http          *http.Client
	appID, secret string
}

func New(appID, secret string) c.Reader {
	return &reader{http: merchantHTTP, appID: appID, secret: secret}
}

// Paths are constructed only by the typed operations below. Do not log or
// return transport errors, response bodies or upstream error descriptions.
func (r *reader) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return d.ErrUpstream
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("X-App-Id", r.appID)
	req.Header.Set("X-App-Secret", r.secret)
	resp, err := r.http.Do(req)
	if err != nil {
		return d.ErrUpstream
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return d.ErrPermission
	case http.StatusTooManyRequests:
		return d.ErrThrottle
	case http.StatusNotFound:
		return d.ErrNotFound
	default:
		return d.ErrUpstream
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	var envelope struct {
		Code *int            `json:"code"`
		Data json.RawMessage `json:"data"`
	}
	if err != nil || len(body) > maxBytes || json.Unmarshal(body, &envelope) != nil ||
		envelope.Code == nil || *envelope.Code != 0 || len(envelope.Data) == 0 ||
		string(envelope.Data) == "null" || json.Unmarshal(envelope.Data, out) != nil {
		return d.ErrUpstream
	}
	return nil
}

func amounts(values ...string) bool {
	for _, v := range values {
		if !decimalText.MatchString(v) {
			return false
		}
	}
	return true
}

func validReference(q d.Reference) bool {
	return planKey.MatchString(q.Plan) && currency.MatchString(q.Currency) && country.MatchString(q.Country) &&
		quoteDecimal.MatchString(q.Amount) && strings.ContainsAny(q.Amount, "123456789") &&
		quoteDecimal.MatchString(q.USD) && strings.ContainsAny(q.USD, "123456789")
}

func (r *reader) Plans(ctx context.Context) (d.Plans, error) {
	var data d.Plans
	if err := r.get(ctx, "/gpt-direct/plans", &data); err != nil {
		return d.Plans{}, err
	}
	if data.Version < 1 || data.Plans == nil || data.Regions == nil {
		return d.Plans{}, d.ErrUpstream
	}
	seen := map[string]bool{}
	for _, p := range data.Plans {
		if !planKey.MatchString(p.Key) || seen[p.Key] || !currency.MatchString(p.Currency) || p.Enabled == nil || !amounts(p.ServiceFee) {
			return d.Plans{}, d.ErrUpstream
		}
		seen[p.Key] = true
	}
	for _, rg := range data.Regions {
		if !country.MatchString(rg.Country) || !currency.MatchString(rg.Currency) {
			return d.Plans{}, d.ErrUpstream
		}
	}
	return data, nil
}

func (r *reader) Products(ctx context.Context) ([]d.CardProduct, error) {
	var data []d.CardProduct
	if err := r.get(ctx, "/products", &data); err != nil {
		return nil, err
	}
	for _, p := range data {
		if !code.MatchString(p.Code) || !amounts(p.OpenFee, p.Rate, p.Min, p.Max) || p.Restricted == nil {
			return nil, d.ErrUpstream
		}
	}
	return data, nil
}

func (r *reader) Quotes(ctx context.Context) ([]d.Reference, error) {
	var data struct {
		List []d.Reference `json:"list"`
	}
	if err := r.get(ctx, "/gpt-direct/observed-quotes", &data); err != nil {
		return nil, err
	}
	if data.List == nil {
		return nil, d.ErrUpstream
	}
	for _, q := range data.List {
		if !validReference(q) || !timestamp(q.ObservedAt) {
			return nil, d.ErrUpstream
		}
		if _, err := time.Parse(time.DateOnly, q.FXDate); err != nil {
			return nil, d.ErrUpstream
		}
	}
	return data.List, nil
}

func (r *reader) Balance(ctx context.Context) (d.Balance, error) {
	var data d.Balance
	if err := r.get(ctx, "/balance", &data); err != nil {
		return d.Balance{}, err
	}
	// Available balance already excludes risk holds, including retry reserves.
	if !amounts(strings.TrimPrefix(data.Available, "-"), strings.TrimPrefix(data.Total, "-"), data.Locked, data.Reserved) {
		return d.Balance{}, d.ErrUpstream
	}
	return data, nil
}

func timestamp(value string) bool {
	_, err := time.Parse(time.RFC3339, value)
	return err == nil
}

func validUUID(value string) bool {
	id, err := uuid.Parse(value)
	return err == nil && id != uuid.Nil && strings.EqualFold(value, id.String())
}

func validOrder(o d.SupplierOrder) bool {
	updated, _ := d.OrderTime(o.Updated)
	return validUUID(o.ID) && planKey.MatchString(o.Plan) && o.Revision != nil && *o.Revision >= 0 &&
		code.MatchString(o.Status) && code.MatchString(o.Operation) && code.MatchString(o.Payment.Status) &&
		code.MatchString(o.Processing.Status) && o.Payment.TargetConfirmed != nil && o.Processing.Active != nil &&
		!updated.IsZero()
}

func (r *reader) Orders(ctx context.Context, page int) (d.OrderPage, error) {
	if page < 1 || page > 100000 {
		return d.OrderPage{}, d.ErrInvalid
	}
	var data d.OrderPage
	if err := r.get(ctx, fmt.Sprintf("/gpt-direct/orders?page=%d&page_size=20", page), &data); err != nil {
		return d.OrderPage{}, err
	}
	if data.List == nil || len(data.List) > 20 || data.Total == nil || *data.Total < 0 {
		return d.OrderPage{}, d.ErrUpstream
	}
	for _, o := range data.List {
		if !validOrder(o) {
			return d.OrderPage{}, d.ErrUpstream
		}
	}
	return data, nil
}

func (r *reader) Order(ctx context.Context, id string) (d.SupplierOrder, error) {
	if !validUUID(id) {
		return d.SupplierOrder{}, d.ErrInvalid
	}
	var data struct {
		Order d.SupplierOrder `json:"order"`
	}
	if err := r.get(ctx, "/gpt-direct/orders/"+id, &data); err != nil {
		return d.SupplierOrder{}, err
	}
	if !strings.EqualFold(id, data.Order.ID) || !validOrder(data.Order) {
		return d.SupplierOrder{}, d.ErrUpstream
	}
	return data.Order, nil
}
