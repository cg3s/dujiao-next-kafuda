package application

import (
	"context"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/shopspring/decimal"
)

func number(text string) (decimal.Decimal, bool) {
	a, err := d.ParseAmount(text)
	if err != nil {
		return decimal.Zero, false
	}
	v, err := a.Decimal()
	return v, err == nil
}

// Query only the same card and exact upstream order. A matching amount,
// time or balance is never sufficient evidence of a transfer.
func (l Live) lookup(ctx context.Context, op d.Operation) (d.CardResult, error) {
	var result d.CardResult
	switch op.Action {
	case "freeze", "unfreeze":
		card, err := l.Reader.Card(ctx, op.CardID)
		if err != nil {
			return result, err
		}
		if card.CardID != op.CardID {
			return result, d.ErrEvidenceMismatch
		}
		result.CardID = card.CardID
		if op.Action == "freeze" && card.Status == "CANCELLED" || op.Action == "unfreeze" && card.Status == "ACTIVE" {
			result.Outcome = d.Succeeded
		}
	case "recharge", "refund":
		if op.OrderNo == "" {
			return result, d.ErrBlocked
		}
		for page := 1; page <= 5; page++ {
			rows, err := l.Reader.Flows(ctx, op.CardID, op.Action, page)
			if err != nil {
				return result, err
			}
			for _, flow := range rows {
				if flow.OrderNo != op.OrderNo {
					continue
				}
				if flow.Amount == nil || flow.FeeAmount == nil {
					return result, d.ErrInvalidEvidence
				}
				expected, _ := number(op.Amount)
				amount, e1 := flow.Amount.Decimal()
				fee, e2 := flow.FeeAmount.Decimal()
				prior, ok := number(op.FeeAmount)
				if e1 != nil || e2 != nil || !expected.Equal(amount) || (op.FeeAmount != "" && (!ok || !fee.Equal(prior))) {
					return result, d.ErrEvidenceMismatch
				}
				result = d.CardResult{CardID: op.CardID, OrderNo: op.OrderNo, FeeAmount: flow.FeeAmount.String(), CreditAmount: op.CreditAmount, TotalDebitAmount: op.TotalDebitAmount}
				switch flow.Status {
				case "success":
					result.Outcome = d.Succeeded
				case "processing", "pending_confirm":
					result.Outcome = d.Pending
				}
				return result, nil
			}
			if len(rows) < 20 {
				break
			}
		}
	default:
		return result, d.ErrForbidden
	}
	return result, nil
}

// An incomplete or contradictory result stays quarantined; only a matching
// terminal result frees the resource. No user-wallet postings are made.
func applyEvidence(r c.Records, op *d.Operation, res d.CardResult) error {
	if res.CardID != 0 && op.Action != "create" && res.CardID != op.CardID {
		return nil
	}
	if res.OrderNo != "" {
		if op.OrderNo != "" && res.OrderNo != op.OrderNo {
			return nil
		}
		owner, err := r.OrderOwner(op.Scope, op.Action, res.OrderNo)
		if err != nil {
			return err
		}
		if owner != 0 && owner != op.ID {
			return nil
		}
		op.OrderNo = res.OrderNo
	}
	if op.Action == "create" || op.Action == "recharge" || op.Action == "refund" {
		if res.OrderNo == "" {
			return nil
		}
		op.FeeAmount, op.TotalDebitAmount, op.CreditAmount = res.FeeAmount, res.TotalDebitAmount, res.CreditAmount
	}
	switch res.Outcome {
	case d.Pending:
		op.Status = d.Processing
	case d.Failed:
		if op.Action == "create" && res.CardID == 0 {
			op.Status, op.NextCheckAt = d.OperationFailed, nil
		}
	case d.Succeeded:
		switch op.Action {
		case "create", "recharge", "refund":
			amount, ok := number(op.Amount)
			fee, hasFee := number(res.FeeAmount)
			if !ok || !hasFee {
				return nil
			}
			if op.Action == "refund" {
				credit, valid := number(res.CreditAmount)
				if !valid || !amount.Sub(fee).Equal(credit) {
					return nil
				}
			} else {
				debit, valid := number(res.TotalDebitAmount)
				if !valid || !amount.Add(fee).Equal(debit) {
					return nil
				}
			}
			if op.Action == "create" {
				if res.CardID <= 0 {
					return nil
				}
				issued, err := r.CardIssued(op.Scope, res.CardID)
				if err != nil {
					return err
				}
				if issued {
					return nil
				}
				op.CardID = res.CardID
				// A total alone cannot identify either fee, including an explicit zero.
				opening, hasOpening := number(res.OpenCardFee)
				recharge, hasRecharge := number(res.RechargeFee)
				if hasOpening && hasRecharge && opening.Add(recharge).Equal(fee) {
					op.OpenCardFee, op.RechargeFee = res.OpenCardFee, res.RechargeFee
				}
			}
		case "freeze", "unfreeze":
			if res.CardID != op.CardID {
				return nil
			}
		case "delete":
			if _, ok := number(res.RefundedAmount); !ok || res.CardID != op.CardID {
				return nil
			}
			op.RefundedAmount = res.RefundedAmount
		default:
			return nil
		}
		op.Status, op.NextCheckAt = d.OperationSucceeded, nil
	}
	return nil
}
