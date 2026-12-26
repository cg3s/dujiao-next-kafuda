package application

import (
	"context"
	"errors"
	"net/http"
	"time"

	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	quefadomain "github.com/dujiao-next/internal/modules/quefa/domain"
)

type pollSource uint8

const (
	scheduledPoll pollSource = iota
	operatorPoll
	cancellationPoll
)

// A short lease coalesces scans, queued jobs, cancellation checks and operator
// refreshes across processes. Only the signed event or operator can request a
// one-off check outside the regular schedule. Neither can bypass a 429.
func (s *OrderService) claimPoll(ctx context.Context, childID uint, source pollSource) (*quefadomain.Order, error) {
	var claimed *quefadomain.Order
	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		r, err := tx.GetOrderByOrderIDForUpdate(childID)
		if err != nil {
			return err
		}
		if r == nil {
			return quefadomain.ErrOrderNotFound
		}
		now := s.now().UTC()
		if r.RefundHold || r.PollLeaseUntil != nil && r.PollLeaseUntil.After(now) ||
			r.PollRetryAt != nil && r.PollRetryAt.After(now) {
			return nil
		}
		event := r.WebhookSyncAt != nil && !r.WebhookSyncAt.After(now)
		if event && source == cancellationPoll {
			return nil // A cancellation check cannot verify a refund receipt.
		}
		if r.Stage.IsTerminal() && (r.Stage != quefadomain.StageSucceeded || source != operatorPoll && !event) {
			if event {
				r.WebhookSyncAt = nil
				return tx.SaveOrder(r)
			}
			return nil
		}
		if source != operatorPoll && !event && (r.PollStopped || r.Stage == quefadomain.StageResubmitRequired ||
			r.NextPollAt != nil && r.NextPollAt.After(now)) {
			return nil
		}
		if r.CollectionMode == quefadomain.CollectionModePlatformCollect && !r.CreateDispatched &&
			(r.UpstreamOrderID == nil || *r.UpstreamOrderID == "") {
			return nil
		}
		until := now.Add(90 * time.Second).Truncate(time.Microsecond)
		r.PollLeaseUntil = &until
		// Consume only the event already observed. Events arriving during the
		// request remain queued for a later check, including late refunds.
		checkAt, retryAt := r.WebhookSyncAt, r.PollRetryAt
		r.WebhookSyncAt, r.PollRetryAt = nil, nil
		if err := tx.SaveOrder(r); err != nil {
			return err
		}
		r.WebhookSyncAt, r.PollRetryAt = checkAt, retryAt
		claimed = r
		return nil
	})
	return claimed, err
}

func (s *OrderService) releasePoll(ctx context.Context, claimed *quefadomain.Order) {
	_ = s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		r, err := tx.GetOrderByOrderIDForUpdate(claimed.OrderID)
		if err != nil || r == nil || r.PollLeaseUntil == nil || !r.PollLeaseUntil.Equal(*claimed.PollLeaseUntil) {
			return err
		}
		r.PollLeaseUntil = nil
		return tx.SaveOrder(r)
	})
}

func stopPolling(r *quefadomain.Order) {
	r.PollStopped, r.NextPollAt = true, nil
}

func queryRestricted(err error) bool {
	var apiErr *quefacontract.APIError
	return errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusTooManyRequests ||
		apiErr.Hints.PollStop || apiErr.Hints.RetryAfter > 0 || apiErr.Hints.PollAfter > 0)
}

func recoverCreation(ctx context.Context, gateway quefacontract.Gateway, merchant string, original error) (*quefacontract.OrderSnapshot, error) {
	if !queryRestricted(original) {
		snap, err := gateway.LookupOrderByMerchantNo(ctx, merchant)
		if err == nil && snap != nil {
			return snap, nil
		}
		if queryRestricted(err) {
			return nil, err
		}
	}
	return nil, original
}

func redemptionRefunded(red *quefacontract.RedemptionSnapshot) bool {
	return red.PaymentStatus == "refunded" || red.FulfillmentResolution == "refunded"
}

func failedAttempt(status string) bool {
	return status == "failed" || status == "cancelled" || status == "canceled"
}

func orderPollHints(snap *quefacontract.OrderSnapshot) quefacontract.PollHints {
	hints := snap.Hints
	hints.PollStop = hints.PollStop || snap.PollStop
	return hints
}

// Both resources constrain the next cycle. A task's shorter delay must not
// undo the order's longer one, and vice versa.
func mergePollHints(a, b quefacontract.PollHints) quefacontract.PollHints {
	a.PollStop = a.PollStop || b.PollStop
	a.PollStopSet = a.PollStopSet || b.PollStopSet
	a.PollAfter = max(a.PollAfter, b.PollAfter)
	a.RetryAfter = max(a.RetryAfter, b.RetryAfter)
	return a
}

func pollReviewDue(r *quefadomain.Order, now time.Time, cfg RuntimeConfig) bool {
	reviewAfter := time.Duration(cfg.PollReviewAfterSeconds) * time.Second
	if reviewAfter <= 0 {
		reviewAfter = 24 * time.Hour
	}
	start := r.CreatedAt
	if r.ProgressUpdatedAt != nil && r.ProgressUpdatedAt.After(start) && !r.ProgressUpdatedAt.After(now) {
		start = *r.ProgressUpdatedAt
	}
	return !start.IsZero() && now.Sub(start) >= reviewAfter
}

func paymentWindowEnded(r *quefadomain.Order, now time.Time) bool {
	if r.Stage != quefadomain.StageWaitingPayment {
		return false
	}
	for _, deadline := range []*time.Time{r.UpstreamExpiresAt, r.PayExpiresAt} {
		if deadline != nil && !deadline.IsZero() && !deadline.After(now) {
			return true
		}
	}
	return false
}

func setPollSchedule(r *quefadomain.Order, now time.Time, hints quefacontract.PollHints, cfg RuntimeConfig) {
	if r.Stage.IsTerminal() || r.Stage == quefadomain.StageResubmitRequired || hints.PollStop || r.PollStopped {
		stopPolling(r)
		return
	}
	// A payment deadline is not evidence that the buyer never paid. Leave
	// closure to a verified response or event, and keep paid redemption valid.
	if paymentWindowEnded(r, now) {
		stopPolling(r)
		return
	}
	if pollReviewDue(r, now, cfg) && (r.Stage == quefadomain.StageWaitingSubmit || r.Stage == quefadomain.StageManualReview || r.Stage == quefadomain.StageRefunding) {
		stopPolling(r)
		return
	}
	r.NextPollAt = computeNextPoll(now, hints, cfg.PollInterval())
}

func computeNextPoll(now time.Time, hints quefacontract.PollHints, defaultInterval time.Duration) *time.Time {
	if hints.PollStop {
		return nil
	}
	delay := hints.PollAfter
	if delay <= 0 {
		delay = max(defaultInterval, 5*time.Second)
	}
	next := now.Add(max(delay, hints.RetryAfter))
	return &next
}

func (s *OrderService) handlePollError(ctx context.Context, record *quefadomain.Order, err error, cfg RuntimeConfig, prior ...quefacontract.PollHints) {
	var apiErr *quefacontract.APIError
	var hints quefacontract.PollHints
	if errors.As(err, &apiErr) {
		hints = apiErr.Hints
	}
	for _, h := range prior {
		hints = mergePollHints(hints, h)
	}
	now := s.now().UTC()
	delay := max(2*cfg.PollInterval(), hints.PollAfter, hints.RetryAfter)
	next := now.Add(delay)
	_ = s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		r, e := tx.GetOrderByOrderIDForUpdate(record.OrderID)
		if e != nil || r == nil || r.AttemptNo > record.AttemptNo {
			return e
		}
		throttled := apiErr != nil && apiErr.StatusCode == http.StatusTooManyRequests || hints.RetryAfter > 0
		if throttled {
			r.PollRetryAt = &next
			if r.WebhookSyncAt != nil && r.WebhookSyncAt.Before(next) {
				r.WebhookSyncAt = &next
			}
		}
		// A late refund may be the only notification for a stopped order.
		// Allow one deferred verification, never turn it into a recurring timer.
		if record.WebhookSyncAt != nil && (r.Stage.IsTerminal() || r.PollStopped) {
			transient := throttled || apiErr != nil && (apiErr.Retryable || apiErr.StatusCode >= 500 || apiErr.Category == "network_error")
			if transient && !hints.PollStop && record.PollRetryAt == nil {
				r.PollRetryAt, r.WebhookSyncAt = &next, &next
			} else if r.PaymentEvidenceIssue == "refund_verify" && r.ExceptionCode == "" {
				r.ExceptionCode = "refund_verify"
			}
		}
		switch {
		case hints.PollStop, r.Stage.IsTerminal(), r.PollStopped, r.Stage == quefadomain.StageResubmitRequired, paymentWindowEnded(r, now):
			// A stop hint is scheduling information, never evidence of failure.
			stopPolling(r)
		case pollReviewDue(r, now, cfg):
			r.Stage, r.ExceptionCode, r.RetryAllowed = quefadomain.StageManualReview, "poll_review_timeout", false
			stopPolling(r)
		default:
			r.NextPollAt = &next
		}
		r.UpdatedAt = now
		return tx.SaveOrder(r)
	})
}
