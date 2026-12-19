package application

import (
	"context"
	"crypto/sha256"
	"fmt"
	"regexp"
	"slices"
	"strings"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type CardRequest struct {
	Version     uint64 `json:"version"`
	RequestID   string `json:"request_id"`
	Action      string `json:"action"`
	CardID      int64  `json:"card_id"`
	ProductCode string `json:"product_code"`
	Amount      string `json:"amount"`
}

var (
	cardAmount  = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})(\.[0-9]{1,2})?$`)
	productCode = regexp.MustCompile(`^[A-Za-z0-9._:-]{1,128}$`)
)

func positive(text string) bool {
	return cardAmount.MatchString(text) && strings.ContainsAny(text, "123456789")
}

func validGrants(l Live) []string {
	if l.Operator == nil {
		return nil
	}
	return allowedActions(l.AllowedActions, l.MaxAmount)
}

func allowedActions(actions []string, limit string) []string {
	if len(actions) > 6 || !positive(limit) {
		return nil
	}
	var out []string
	for _, raw := range actions {
		a := strings.TrimSpace(raw)
		switch a {
		case "create", "recharge", "refund", "freeze", "unfreeze", "delete":
			if slices.Contains(out, a) {
				return nil
			}
			out = append(out, a)
		default:
			return nil
		}
	}
	slices.Sort(out)
	return out
}

// Changing the allowlist or limit requires a fresh admin opt-in.
func (l Live) cardPolicy() string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(l.AllowedActions, ",")+"|"+l.MaxAmount)))
}

func (l Live) check(op d.Operation) error {
	if !slices.Contains(l.AllowedActions, op.Action) {
		return d.ErrBlocked
	}
	if op.Action == "create" {
		if op.CardID != 0 || !productCode.MatchString(op.ProductCode) {
			return d.ErrInvalid
		}
	} else if op.CardID <= 0 || op.CardID > 9007199254740991 || op.ProductCode != "" {
		return d.ErrInvalid
	}
	switch op.Action {
	case "create", "refund", "recharge":
		if !positive(op.Amount) {
			return d.ErrInvalid
		}
		amount, _ := decimal.NewFromString(op.Amount)
		limit, _ := decimal.NewFromString(l.MaxAmount)
		if amount.GreaterThan(limit) {
			return d.ErrBlocked
		}
	default:
		if op.Amount != "" {
			return d.ErrInvalid
		}
	}
	return nil
}

func (in CardRequest) operation(actor uint, scope string) (d.Operation, error) {
	id, err := uuid.Parse(in.RequestID)
	if err != nil || id == uuid.Nil || id.String() != in.RequestID {
		return d.Operation{}, d.ErrInvalid
	}
	return d.Operation{
		Scope: scope, Version: in.Version, Actor: actor, RequestID: in.RequestID, Status: d.AwaitingApproval,
		Action: in.Action, CardID: in.CardID, ProductCode: in.ProductCode, Amount: in.Amount,
	}, nil
}

func (l Live) product(ctx context.Context, code string) (d.CardProduct, error) {
	products, err := l.Reader.Products(ctx)
	if err != nil {
		return d.CardProduct{}, err
	}
	for _, p := range products {
		if p.ProductCode == code {
			return p, nil
		}
	}
	return d.CardProduct{}, d.ErrBlocked
}

// Run immediately before the approval claim and outside any transaction.
// Supplier account totals have no guaranteed currency conversion to a card.
// The configured cap is on principal. No estimated fee is treated as a debit.
func (l Live) preflight(ctx context.Context, op d.Operation) error {
	if err := l.check(op); err != nil {
		return err
	}
	if op.Action == "create" {
		p, err := l.product(ctx, op.ProductCode)
		if err != nil {
			return err
		}
		if p.MinInitialAmount == nil || p.RemainingOpenCardNum == nil || *p.RemainingOpenCardNum < 1 {
			return d.ErrBlocked
		}
		min, err := p.MinInitialAmount.Decimal()
		amount, _ := decimal.NewFromString(op.Amount)
		if err != nil || amount.LessThan(min) {
			return d.ErrBlocked
		}
		return nil
	}
	card, err := l.Reader.Card(ctx, op.CardID)
	if err != nil {
		return err
	}
	if card.CardID != op.CardID {
		return d.ErrEvidenceMismatch
	}
	if op.Action == "unfreeze" {
		if card.Status != "CANCELLED" {
			return d.ErrBlocked
		}
		return nil
	}
	if card.Status != "ACTIVE" {
		return d.ErrBlocked
	}
	if op.Action == "refund" {
		p, err := l.product(ctx, card.ProductCode)
		if err != nil {
			return err
		}
		if p.MinRetainedBalance == nil || card.Balance == nil {
			return d.ErrBlocked
		}
		min, e1 := p.MinRetainedBalance.Decimal()
		available, e2 := card.Balance.Decimal()
		amount, _ := decimal.NewFromString(op.Amount)
		if e1 != nil || e2 != nil || available.Sub(amount).LessThan(min) {
			return d.ErrBlocked
		}
	}
	return nil
}
