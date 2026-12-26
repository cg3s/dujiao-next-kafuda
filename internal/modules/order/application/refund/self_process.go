package refund

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	d "github.com/dujiao-next/internal/modules/order/domain"
	pay "github.com/dujiao-next/internal/modules/payment/contract"
	q "github.com/dujiao-next/internal/modules/quefa/contract"
	wallet "github.com/dujiao-next/internal/modules/wallet/contract"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// Every transition takes the same locks as the administrator refund path.
// External calls run between two transactions. Attempts fences stale replies.
func (s *SelfService) change(id uint, fn func(pay.Transaction, *claim) error) error {
	settled := false
	err := s.Payments.WithinTransaction(func(tx pay.Transaction) error {
		c, err := lockPair(tx, id)
		if err != nil {
			return err
		}
		r, err := tx.Orders().SelfRefund(id, true)
		if err != nil {
			return err
		}
		if r == nil || r.ChildID != c.child.ID || c.order.Status != constants.OrderStatusRefundPending || r.OrderNo != c.order.OrderNo {
			return ErrSelfRefund
		}
		c.row = r
		if err = c.payment(tx); err != nil {
			return err
		}
		if !r.Amount.Equal(r.Wallet.Add(r.Online.Decimal)) || r.Method == d.RefundBalance && (c.order.PurchaseUserID() == 0 || r.Collection == "platform_collect") {
			return ErrSelfRefund
		}
		if r.Method != d.RefundBalance && r.Method != d.RefundOriginal {
			return ErrSelfRefund
		}
		if r.Collection != "" {
			rec, e := tx.Quefa().GetOrderByOrderIDForUpdate(r.ChildID)
			if e != nil {
				return e
			}
			if rec == nil || !rec.RefundHold || rec.CompletedAt != nil || rec.Stage == "succeeded" || rec.Stage == "recharging" || rec.CollectionMode != r.Collection || rec.MerchantOrderNo != r.MerchantOrder || rec.UpstreamOrderID == nil && r.UpstreamID != "" || rec.UpstreamOrderID != nil && *rec.UpstreamOrderID != r.UpstreamID {
				return ErrSelfRefund
			}
		}
		if err = fn(tx, c); err != nil {
			return err
		}
		settled = r.Status == d.RefundSucceeded
		if r.Collection != "" && (settled || r.Status == d.RefundRejected) {
			rec, e := tx.Quefa().GetOrderByOrderIDForUpdate(r.ChildID)
			if e != nil {
				return e
			}
			rec.RefundHold = false
			if settled {
				q.MarkOrderRefunded(rec, time.Now())
				if r.Collection == "platform_collect" {
					rec.RefundRef = r.UpstreamRef
				} else if rec.ProcurementRefundRef == "" {
					rec.ProcurementRefundRef = r.UpstreamRef
				}
			}
			if err = tx.Quefa().SaveOrder(rec); err != nil {
				return err
			}
		}
		return tx.Orders().SaveSelfRefund(r)
	})
	if err == nil && settled {
		if s.lotteryRefund != nil {
			_ = s.lotteryRefund.OnOrderRefunded(id)
		}
		if s.Notify != nil {
			s.Notify(id, 0)
		}
	}
	return err
}

func (s *SelfService) settle(tx pay.Transaction, c *claim) error {
	o, r := c.order, c.row
	if r.UpstreamID != "" && !r.UpstreamDone {
		return ErrSelfRefund
	}
	now := time.Now()
	balance, external := r.Wallet.Decimal, r.Online.Decimal
	if r.Method == d.RefundBalance {
		balance, external = r.Amount.Decimal, decimal.Zero
	}
	fee := r.Amount.Sub(o.TotalAmount.Decimal)
	if fee.IsNegative() || external.IsPositive() && r.Collection != "platform_collect" && r.ExternalRef == "" {
		return ErrSelfRefund
	}
	// A manual receipt cannot close a second order on the same channel.
	if external.IsPositive() && r.ExternalRef != "" {
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%d:%s", r.ChannelID, r.ExternalRef))))
		r.ReceiptKey = &key
	}
	buyerID := o.PurchaseUserID()
	if balance.IsPositive() {
		if s.wallets == nil || buyerID == 0 {
			return ErrSelfRefund
		}
		_, _, err := s.wallets.CreditInTransaction(tx.Wallets(), wallet.CreditInput{UserID: buyerID, Amount: money.FromDecimal(balance), Currency: o.Currency, Type: constants.WalletTxnTypeOrderRefund, Reference: "self:" + r.Number, Remark: r.Number, OrderID: &o.ID})
		if err != nil {
			return err
		}
	}
	orders := tx.Orders()
	for _, part := range []struct {
		kind   string
		amount decimal.Decimal
	}{{constants.OrderRefundTypeWallet, balance}, {constants.OrderRefundTypeManual, external}} {
		if !part.amount.IsPositive() {
			continue
		}
		surcharge := decimal.Zero
		if part.kind == constants.OrderRefundTypeManual || r.Method == d.RefundBalance {
			surcharge = fee
		}
		if _, err := s.createRefundRecordTx(orders, o, part.kind, part.amount.Sub(surcharge), r.Number, surcharge.IsPositive(), money.FromDecimal(surcharge), now); err != nil {
			return err
		}
	}
	if c.child.Items[0].FulfillmentType == constants.FulfillmentTypeAuto {
		n, err := tx.CardSecrets().ReleaseByOrder(c.child.ID)
		if err != nil {
			return err
		}
		if n != int64(c.child.Items[0].Quantity) {
			return ErrSelfRefund
		}
	}
	for _, order := range []*d.Order{o, c.child} {
		if err := orders.UpdateFields(order.ID, map[string]any{"status": constants.OrderStatusRefunded, "refunded_amount": order.TotalAmount, "updated_at": now}); err != nil {
			return err
		}
	}
	if s.affiliateRefund != nil {
		if err := s.affiliateRefund.HandleOrderRefunded(tx.Affiliates(), o, o.TotalAmount.Decimal, decimal.Zero, "order_self_refund"); err != nil {
			return err
		}
	}
	if buyerID != 0 {
		if err := orders.ApplyOrderRefund(buyerID, o.TotalAmount.Decimal); err != nil {
			return err
		}
	}
	r.Status = d.RefundSucceeded
	r.NextCheck = nil
	return nil
}

func (s *SelfService) Process(ctx context.Context, id uint, recheck bool) error {
	policy, err := s.Policy()
	if err != nil {
		return err
	}
	var job d.SelfRefund
	var source pay.RefundPayment
	var query bool
	err = s.change(id, func(tx pay.Transaction, c *claim) error {
		r := c.row
		now := time.Now().UTC()
		if recheck {
			if r.Status != d.RefundException {
				return ErrSelfRefund
			}
		} else if r.NextCheck == nil || r.NextCheck.After(now) {
			return nil
		}
		if r.UpstreamID != "" && !r.UpstreamDone {
			// Even the ticket idempotency key is only guaranteed for seven days.
			if r.UpstreamRef == "" && r.Attempts > 0 && now.Sub(r.CreatedAt) >= 7*24*time.Hour {
				r.Status = d.RefundException
				r.NextCheck = nil
				return nil
			}
			r.Status = d.RefundUpstream
		} else if r.Method == d.RefundBalance || r.Collection == "platform_collect" {
			return s.settle(tx, c)
		} else {
			query = r.RetailDispatched
			source = c.source
			source.Number = r.Number
			source.ExternalRef = r.ExternalRef
			if s.Gateway != nil && slices.Contains(policy.Channels, r.ChannelID) {
				ch, e := tx.PaymentChannels().GetByID(r.ChannelID)
				if e != nil {
					return e
				}
				if ch != nil && ch.IsActive && ch.ProviderType == source.Provider && ch.ChannelType == source.Channel {
					source.Config = ch.ConfigJSON
				}
			}
			if s.Gateway == nil || source.Config == nil || !s.Gateway.SupportsRefund(source) {
				r.Status = d.RefundManual
				if query {
					r.Status = d.RefundException
				}
				r.NextCheck = nil
				return nil
			}
			r.RetailDispatched = true
			r.Status = d.RefundChecking
		}
		r.Attempts++
		lease := now.Add(90 * time.Second)
		r.NextCheck = &lease
		job = *r
		return nil
	})
	if err != nil || job.ID == 0 {
		return err
	}
	call, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var receipt string
	var done, failed bool
	var hints q.PollHints
	upstream := job.Status == d.RefundUpstream
	if upstream {
		if s.Upstream != nil {
			res, e := s.Upstream.ReconcileRefund(call, q.RefundInput{OrderID: job.UpstreamID, MerchantOrderNo: job.MerchantOrder, Mode: job.Collection, Amount: job.UpstreamAmount.Decimal.StringFixed(2), Number: job.Number, Reason: job.Reason, Receipt: job.UpstreamRef})
			var apiErr *q.APIError
			if errors.As(e, &apiErr) {
				hints = apiErr.Hints
			}
			receipt = res.Receipt
			done = e == nil && res.State == "succeeded" && receipt != ""
			failed = res.State == "rejected" || res.State == "failed" || res.State == "cancelled"
		}
	} else {
		var e error
		receipt, done, e = s.Gateway.Refund(call, source, query)
		done = done && e == nil && receipt != ""
	}
	advance := false
	err = s.change(id, func(tx pay.Transaction, c *claim) error {
		r := c.row
		if r.Status != job.Status || r.Attempts != job.Attempts {
			return ErrSelfRefund
		}
		ref := &r.ExternalRef
		if upstream {
			ref = &r.UpstreamRef
		}
		if receipt != "" {
			if *ref != "" && *ref != receipt {
				return ErrSelfRefund
			}
			*ref = receipt
		}
		now := time.Now().UTC()
		if !done {
			// A stop instruction is not proof of a refund. Keep the hold and
			// receipt for review without scheduling another request.
			if hints.PollStop || failed || r.Attempts >= 150 || receipt == "" && r.Attempts >= 5 {
				r.Status = d.RefundException
				r.NextCheck = nil
			} else {
				backoff := time.Duration(min(30*r.Attempts, 600)) * time.Second
				next := now.Add(max(backoff, hints.RetryAfter, hints.PollAfter))
				r.NextCheck = &next
			}
			return nil
		}
		if !upstream {
			return s.settle(tx, c)
		}
		r.UpstreamDone = true
		r.Status = d.RefundReady
		r.NextCheck = &now
		advance = true
		return nil
	})
	if err == nil && advance {
		return s.Process(ctx, id, false)
	}
	return err
}

type Decision struct {
	Number  string `json:"number"`
	Action  string `json:"action"`
	Note    string `json:"note"`
	Receipt string `json:"receipt"`
}

func (s *SelfService) Decide(ctx context.Context, id, admin uint, in Decision) error {
	in.Note = strings.TrimSpace(in.Note)
	in.Receipt = strings.TrimSpace(in.Receipt)
	if admin == 0 || len(in.Note) > 900 || len(in.Receipt) > 128 {
		return ErrSelfRefund
	}
	err := s.change(id, func(tx pay.Transaction, c *claim) error {
		r := c.row
		if in.Number != r.Number {
			return ErrSelfRefund
		}
		r.AdminID = admin
		r.ReviewNote = in.Note
		now := time.Now().UTC()
		switch in.Action {
		case "recheck":
			if r.Status != d.RefundException {
				return ErrSelfRefund
			}
		case "confirm":
			if r.Status != d.RefundManual || in.Receipt == "" || strings.ContainsRune(in.Receipt, 0) || r.Method != d.RefundOriginal {
				return ErrSelfRefund
			}
			r.ExternalRef = in.Receipt
			return s.settle(tx, c)
		case "approve", "reject":
			if r.Status != d.RefundReview || r.Attempts != 0 {
				return ErrSelfRefund
			}
			if in.Action == "approve" {
				r.Status = d.RefundReady
				r.NextCheck = &now
				return nil
			}
			if in.Note == "" {
				return ErrSelfRefund
			}
			for _, oid := range []uint{id, r.ChildID} {
				if err := tx.Orders().UpdateFields(oid, map[string]any{"status": r.PreviousStatus, "updated_at": now}); err != nil {
					return err
				}
			}
			r.Status = d.RefundRejected
		default:
			return ErrSelfRefund
		}
		return nil
	})
	if err == nil && (in.Action == "approve" || in.Action == "recheck") {
		return s.Process(ctx, id, in.Action == "recheck")
	}
	return err
}

type Worker struct {
	s    *SelfService
	done chan struct{}
}

func NewWorker(s *SelfService) *Worker { return &Worker{s: s, done: make(chan struct{})} }
func (*Worker) Name() string           { return "order-refunds" }
func (w *Worker) Stop(ctx context.Context) error {
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
func (w *Worker) Start(ctx context.Context) error {
	defer close(w.done)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case now := <-ticker.C:
			now = now.UTC()
			rows, _, err := w.s.orderStore.ListSelfRefunds("", &now, 1, 20)
			if err != nil {
				continue
			}
			for _, r := range rows {
				if ctx.Err() != nil {
					return nil
				}
				if err := w.s.Process(ctx, r.OrderID, false); err != nil {
					// An order may acquire conflicting payment or delivery evidence while a
					// refund is in flight. Park it for investigation without releasing the hold.
					logger.Warnw("order_refund_check_failed", "order_id", r.OrderID)
					if errors.Is(err, ErrSelfRefund) {
						w.parkConflict(r)
					}
				}
			}
		}
	}
}

func (w *Worker) parkConflict(job d.SelfRefund) {
	err := w.s.Payments.WithinTransaction(func(tx pay.Transaction) error {
		r, e := tx.Orders().SelfRefund(job.OrderID, true)
		if e != nil {
			return e
		}
		if r == nil || r.Attempts != job.Attempts || r.Status != job.Status || r.NextCheck == nil || r.NextCheck.After(time.Now()) {
			return nil
		}
		r.Status = d.RefundException
		r.NextCheck = nil
		return tx.Orders().SaveSelfRefund(r)
	})
	if err != nil {
		logger.Warnw("order_refund_park_failed", "order_id", job.OrderID)
	}
}
