package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"

	"github.com/shopspring/decimal"
)

var (
	ErrAmount = errors.New("orbitcard: invalid or missing amount")
	// Local parsing limits. Never round a supplier value just to fit it.
	fixedPoint   = regexp.MustCompile(`^[0-9]{1,24}(\.[0-9]{1,18})?$`)
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
)

// Amount preserves the supplier's fixed-point string, including trailing
// zeros. An absent amount and an explicitly configured zero are different.
type Amount struct{ text string }

func ParseAmount(s string) (Amount, error) {
	if !fixedPoint.MatchString(s) {
		return Amount{}, ErrAmount
	}
	return Amount{text: s}, nil
}

func (a Amount) IsSet() bool    { return a.text != "" }
func (a Amount) String() string { return a.text }

func (a Amount) Decimal() (decimal.Decimal, error) {
	if !a.IsSet() {
		return decimal.Zero, ErrAmount
	}
	return decimal.NewFromString(a.text)
}

func (a Amount) MarshalJSON() ([]byte, error) {
	if !a.IsSet() {
		return []byte("null"), nil
	}
	return json.Marshal(a.text)
}

func (a *Amount) UnmarshalJSON(data []byte) error {
	var s string
	if json.Unmarshal(data, &s) != nil {
		return ErrAmount
	}
	v, err := ParseAmount(s)
	if err != nil {
		return err
	}
	*a = v
	return nil
}

// Payment is an observed card amount. Unlike the USDT service fee, its
// amount must be a JSON number and its currency is supplied by the order.
type Payment struct {
	Amount   decimal.Decimal `json:"amount"`
	Currency string          `json:"currency"`
}

func (p *Payment) UnmarshalJSON(data []byte) error {
	var wire struct {
		Amount   json.RawMessage `json:"amount"`
		Currency string          `json:"currency"`
	}
	if json.Unmarshal(data, &wire) != nil || !currencyCode.MatchString(wire.Currency) {
		return ErrAmount
	}
	raw := bytes.TrimSpace(wire.Amount)
	if !fixedPoint.Match(raw) {
		return ErrAmount
	}
	amount, err := decimal.NewFromString(string(raw))
	if err != nil {
		return ErrAmount
	}
	*p = Payment{Amount: amount, Currency: wire.Currency}
	return nil
}

func (p Payment) MarshalJSON() ([]byte, error) {
	number := p.Amount.String()
	if !currencyCode.MatchString(p.Currency) || !fixedPoint.MatchString(number) {
		return nil, ErrAmount
	}
	return json.Marshal(struct {
		Amount   json.Number `json:"amount"`
		Currency string      `json:"currency"`
	}{json.Number(number), p.Currency})
}
