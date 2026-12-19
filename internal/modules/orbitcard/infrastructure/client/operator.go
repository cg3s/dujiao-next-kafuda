package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

type operator struct {
	http        *http.Client
	key, secret string
}

func (operator) Format(s fmt.State, _ rune) { fmt.Fprint(s, "[redacted]") }
func (operator) LogValue() slog.Value       { return slog.StringValue("[redacted]") }

// NewOperator is an independent capability. Constructing it never probes the
// account. Do not inherit the reader's transport or credentials implicitly.
func NewOperator(key, secret string) (contract.Operator, error) {
	if !validSigningHeader(key) || !validSigningHeader(secret) {
		return nil, &APIError{Kind: "configuration"}
	}
	// Keep each attempt on a fresh connection. A multiplexed transport may
	// replay a refused stream without consulting the application.
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	return &operator{
		key: key, secret: secret,
		http: &http.Client{
			Timeout: 40 * time.Second, // createCard can wait ~24s before returning a pending order.
			Transport: &http.Transport{
				Protocols:              protocols,
				DisableKeepAlives:      true,
				TLSHandshakeTimeout:    5 * time.Second,
				MaxResponseHeaderBytes: 64 << 10,
			},
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// Field order and the exact amount text are part of the persisted V1 intent.
// Never normalize the amount or add optional fields when replaying createCard.
type cardBody struct {
	ProductCode string `json:"product_code,omitempty"`
	CardID      int64  `json:"card_id,omitempty"`
	Amount      string `json:"amount,omitempty"`
	Quantity    int    `json:"quantity,omitempty"`
	Status      string `json:"status,omitempty"`
}

func cardRequest(in d.CardIntent) (string, cardBody, error) {
	body := cardBody{CardID: in.CardID, ProductCode: in.ProductCode, Amount: in.Amount}
	if in.Action == "create" {
		if in.CardID != 0 || !readerID.MatchString(in.ProductCode) {
			return "", cardBody{}, d.ErrInvalid
		}
	} else if in.CardID <= 0 || in.ProductCode != "" {
		return "", cardBody{}, d.ErrInvalid
	}
	if in.Action == "create" || in.Action == "recharge" || in.Action == "refund" {
		if _, err := d.ParseAmount(in.Amount); err != nil || !strings.ContainsAny(in.Amount, "123456789") {
			return "", cardBody{}, d.ErrInvalid
		}
	} else if in.Amount != "" {
		return "", cardBody{}, d.ErrInvalid
	}
	const prefix = "/api/open/v1/"
	switch in.Action {
	case "create":
		body.Quantity = 1
		return prefix + "createCard", body, nil
	case "recharge":
		return prefix + "rechargeCard", body, nil
	case "refund":
		return prefix + "refundCard", body, nil
	case "freeze", "unfreeze":
		body.Status = "CANCELLED"
		if in.Action == "unfreeze" {
			body.Status = "ACTIVE"
		}
		return prefix + "freezeCard", body, nil
	case "delete":
		return prefix + "deleteCard", body, nil
	default:
		return "", cardBody{}, d.ErrInvalid
	}
}

// Execute makes exactly one attempt. No error authorizes a retry, a new
// idempotency key, or a release of held funds.
func (o *operator) Execute(ctx context.Context, in d.CardIntent) (d.CardResult, error) {
	var empty d.CardResult
	if ctx == nil || ctx.Err() != nil {
		return empty, &APIError{Kind: "unavailable"}
	}
	path, input, err := cardRequest(in)
	if err != nil {
		return empty, err
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return empty, d.ErrInvalid
	}
	h, err := Sign(o.key, o.secret, readerHost, path, raw, in.Key)
	if err != nil {
		return empty, d.ErrInvalid
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://"+readerHost+path, bytes.NewReader(raw))
	if err != nil {
		return empty, d.ErrInvalid
	}
	req.GetBody = nil
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Cache-Control", "no-store")
	req.Header.Set("X-API-Key", h.APIKey)
	req.Header.Set("X-Timestamp", h.Timestamp)
	req.Header.Set("X-Nonce", h.Nonce)
	req.Header.Set("X-Signature", h.Signature)
	req.Header.Set("Idempotency-Key", h.IdempotencyKey)
	resp, err := o.http.Do(req)
	if err != nil {
		return empty, &APIError{Kind: "unavailable"}
	}
	defer resp.Body.Close()
	retry, now := resp.Header.Get("Retry-After"), time.Now()
	payload, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return empty, &APIError{Status: resp.StatusCode, Kind: "unavailable", RetryAfter: retryDelay(retry, now)}
	}
	data, err := DecodeResponse(resp.StatusCode, payload, retry, now)
	if err != nil {
		return empty, err
	}
	if resp.StatusCode != http.StatusOK {
		return empty, &APIError{Status: resp.StatusCode, Kind: "protocol", RetryAfter: retryDelay(retry, now)}
	}
	result, err := cardEvidence(in, input, data)
	if err != nil {
		return empty, err
	}
	if result.Outcome == d.Pending || result.Outcome == d.Unknown {
		delay := retryDelay(retry, now)
		seconds := delay / time.Second
		if delay%time.Second != 0 {
			seconds++
		}
		if int64(seconds) > min(int64(math.MaxInt), math.MaxInt64/int64(time.Second)) {
			return empty, &APIError{Status: resp.StatusCode, Kind: "protocol", RetryAfter: delay}
		}
		result.RetryAfterSeconds = max(result.RetryAfterSeconds, int(seconds))
	}
	return result, nil
}

type cardReply struct {
	CardID      *int64          `json:"card_id"`
	ProductCode string          `json:"product_code"`
	OrderNo     string          `json:"order_no"`
	Status      string          `json:"status"`
	Amount      *d.Amount       `json:"amount"`
	Fee         *d.Amount       `json:"fee_amount"`
	Debit       *d.Amount       `json:"total_debit_amount"`
	Credit      *d.Amount       `json:"credit_amount"`
	Refunded    *d.Amount       `json:"refunded_amount"`
	RetryAfter  int             `json:"retry_after_seconds"`
	Completed   json.RawMessage `json:"completed"`
	Success     json.RawMessage `json:"success"`
	Items       json.RawMessage `json:"items"`
}

func cardEvidence(in d.CardIntent, input cardBody, raw []byte) (d.CardResult, error) {
	var w cardReply
	var result d.CardResult
	if json.Unmarshal(raw, &w) != nil || w.Items != nil || w.RetryAfter < 0 || int64(w.RetryAfter) > math.MaxInt64/int64(time.Second) ||
		(w.OrderNo != "" && !readerID.MatchString(w.OrderNo)) {
		return result, d.ErrInvalidEvidence
	}
	if in.Action == "create" {
		return createEvidence(in, w, raw)
	}
	if w.CardID != nil && *w.CardID != in.CardID {
		return result, d.ErrEvidenceMismatch
	}
	result.OrderNo, result.RetryAfterSeconds = w.OrderNo, w.RetryAfter
	if w.CardID != nil {
		result.CardID = *w.CardID
	}
	if in.Action == "recharge" || in.Action == "refund" {
		if w.OrderNo == "" || !sameAmount(in.Amount, w.Amount) {
			return d.CardResult{}, d.ErrInvalidEvidence
		}
		if w.Fee != nil {
			result.FeeAmount = w.Fee.String()
		}
		if in.Action == "recharge" && w.Debit != nil {
			result.TotalDebitAmount = w.Debit.String()
		}
		if in.Action == "refund" && w.Credit != nil {
			result.CreditAmount = w.Credit.String()
		}
		// V1 does not define terminal fund statuses. Keep the identifiers and
		// amounts for reconciliation, never infer a posting from HTTP success.
		if w.Status == "processing" || w.Status == "pending_confirm" {
			result.Outcome = d.Pending
		}
		return result, nil
	}
	if w.CardID == nil || (w.Completed != nil && string(w.Completed) != "true") ||
		(w.Success != nil && string(w.Success) != "true") {
		return result, nil
	}
	switch in.Action {
	case "freeze", "unfreeze":
		if w.Status == input.Status {
			result.Outcome = d.Succeeded
		}
	case "delete":
		if w.Status == "DELETED" && w.Refunded != nil {
			result.Outcome = d.Succeeded
			result.RefundedAmount = w.Refunded.String()
		}
	}
	return result, nil
}

func sameAmount(requested string, observed *d.Amount) bool {
	if observed == nil {
		return false
	}
	a, err := d.ParseAmount(requested)
	if err != nil {
		return false
	}
	x, e1 := a.Decimal()
	y, e2 := observed.Decimal()
	return e1 == nil && e2 == nil && x.Equal(y)
}

func amountSum(first, second, total *d.Amount) bool {
	if first == nil || second == nil || total == nil {
		return false
	}
	x, e1 := first.Decimal()
	y, e2 := second.Decimal()
	z, e3 := total.Decimal()
	return e1 == nil && e2 == nil && e3 == nil && x.Add(y).Equal(z)
}

func createEvidence(in d.CardIntent, w cardReply, raw []byte) (d.CardResult, error) {
	order, err := d.ParseCardOrder(raw, "")
	if err != nil {
		return d.CardResult{}, err
	}
	if w.ProductCode != in.ProductCode || !sameAmount(in.Amount, order.InitialAmount) {
		return d.CardResult{}, d.ErrEvidenceMismatch
	}
	result := d.CardResult{OrderNo: order.OrderNo, RetryAfterSeconds: order.RetryAfterSeconds}
	if order.TotalFeeAmount != nil {
		result.FeeAmount = order.TotalFeeAmount.String()
	}
	if order.TotalDebitAmount != nil {
		result.TotalDebitAmount = order.TotalDebitAmount.String()
	}
	if order.Outcome == d.Succeeded {
		if (w.Success != nil && string(w.Success) != "true") ||
			!amountSum(order.OpenCardFee, order.RechargeFee, order.TotalFeeAmount) ||
			!amountSum(order.InitialAmount, order.TotalFeeAmount, order.TotalDebitAmount) {
			return result, nil
		}
		result.OpenCardFee, result.RechargeFee = order.OpenCardFee.String(), order.RechargeFee.String()
	}
	if order.Outcome == d.Failed && ((w.CardID != nil && *w.CardID != 0) ||
		(w.Success != nil && string(w.Success) != "false")) {
		return result, nil
	}
	result.Outcome, result.CardID = order.Outcome, order.CardID
	return result, nil
}
