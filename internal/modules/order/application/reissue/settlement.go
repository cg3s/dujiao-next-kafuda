package reissue

import (
	"slices"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/order/contract"
	"github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/shared/money"
)

var _ contract.InvoiceReissuePayments = (*Service)(nil)

func matchesReissue(o *domain.Order, r *domain.InvoiceReissue) bool {
	return reissueEligible(o) && o.ID == r.OrderID && o.UserID == r.UserID && o.Currency == r.Currency &&
		o.TotalAmount.Decimal.Equal(r.NetAmount.Decimal)
}

func validateReissueProducts(tx contract.Transaction, o *domain.Order, r *domain.InvoiceReissue) error {
	allowed, err := reissueChannels(tx.Products(), o, true)
	if err != nil {
		return err
	}
	if r.ChannelID != 0 && allowed != nil && !slices.Contains(allowed, r.ChannelID) {
		return ErrReissueChanged
	}
	return nil
}

// All transitions serialize on the parent order, including callbacks for an
// older attempt. Re-read the request after locking to observe concurrent writes.
func lockReissue(tx contract.Transaction, no string) (*domain.Order, *domain.InvoiceReissue, error) {
	store := tx.Orders()
	first, err := store.InvoiceReissueByNo(no)
	if err != nil {
		return nil, nil, err
	}
	if first == nil {
		return nil, nil, ErrReissueUnavailable
	}
	o, err := store.GetByIDForUpdateWithChildren(first.OrderID)
	if err != nil {
		return nil, nil, err
	}
	r, err := store.InvoiceReissueByNo(no)
	if err != nil {
		return nil, nil, err
	}
	if r == nil || first.OrderID != r.OrderID {
		return nil, nil, ErrReissueUnavailable
	}
	return o, r, nil
}

func (s *Service) releaseUnbound(request *domain.InvoiceReissue) error {
	return s.store.WithinTransaction(func(tx contract.Transaction) error {
		_, r, err := lockReissue(tx, request.RequestNo)
		if err != nil {
			return err
		}
		if r.PaymentID != 0 || r.Status != domain.ReissuePending {
			return nil
		}
		r.Status, r.Info = domain.ReissueFailed, nil
		return tx.Orders().SaveInvoiceReissue(r)
	})
}

// Bind checks the principal before any channel surcharge, not the gateway total.
func (s *Service) Bind(tx contract.Transaction, no string, paymentID, channelID uint, amount money.Amount, currency string, expiresAt time.Time) error {
	o, r, err := lockReissue(tx, no)
	if err != nil {
		return err
	}
	if !matchesReissue(o, r) || r.Status != domain.ReissuePending || r.PaymentID != 0 || paymentID == 0 ||
		channelID == 0 || channelID != r.ChannelID || !amount.Decimal.IsPositive() || !amount.Decimal.Equal(r.FeeAmount.Decimal) ||
		currency != r.Currency || !expiresAt.After(time.Now()) || expiresAt.After(r.ExpiresAt) {
		return ErrReissueChanged
	}
	if err := validateReissueProducts(tx, o, r); err != nil {
		return err
	}
	r.PaymentID, r.ExpiresAt = paymentID, expiresAt
	return tx.Orders().SaveInvoiceReissue(r)
}

func (s *Service) Settle(tx contract.Transaction, no string, paymentID uint, status string, paidAt time.Time) (bool, error) {
	o, r, err := lockReissue(tx, no)
	if err != nil {
		return false, err
	}
	if paymentID == 0 || paymentID != r.PaymentID {
		return false, ErrReissueChanged
	}
	if r.Status == domain.ReissueSubmitted {
		return true, nil
	}
	if r.Status == domain.ReissueReview {
		return false, nil
	}
	switch status {
	case domain.ReissueExpired, domain.ReissueFailed:
		if r.Status != domain.ReissuePending {
			return false, nil
		}
		r.Status, r.Info = status, nil
		return false, tx.Orders().SaveInvoiceReissue(r)
	case constants.PaymentStatusSuccess, domain.ReissueReview:
		if paidAt.IsZero() {
			paidAt = time.Now().UTC()
		}
		r.PaidAt = &paidAt
		// A late/duplicate charge or refund race must be reconciled, never
		// silently treated as a new invoice or a wallet recharge.
		if status == domain.ReissueReview || r.Status != domain.ReissuePending || !paidAt.Before(r.ExpiresAt) ||
			!matchesReissue(o, r) || len(r.Info) == 0 {
			r.Status = domain.ReissueReview
			return false, tx.Orders().SaveInvoiceReissue(r)
		}
		if err := submitInvoice(tx.Orders(), r, time.Now().UTC()); err != nil {
			return false, err
		}
		return true, nil
	default:
		return false, ErrReissueChanged
	}
}

func submitInvoice(store contract.Store, r *domain.InvoiceReissue, now time.Time) error {
	if err := store.UpdateFields(r.OrderID, map[string]any{
		"invoice_requested": true, "invoice_status": constants.OrderInvoiceStatusPending,
		"invoice_info_json": r.Info, "invoice_reissue_no": r.RequestNo,
		"invoice_reissue_fee_amount": r.FeeAmount, "invoice_reissue_fee_rate_percent": r.RatePercent,
		"updated_at": now,
	}); err != nil {
		return err
	}
	r.Status, r.Info = domain.ReissueSubmitted, nil
	return store.SaveInvoiceReissue(r)
}
