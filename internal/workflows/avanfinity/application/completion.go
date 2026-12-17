package application

import (
	"context"
	"strings"
	"time"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	avanfinityapp "github.com/dujiao-next/internal/modules/avanfinity/application"
	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	avanfinitydomain "github.com/dujiao-next/internal/modules/avanfinity/domain"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	"github.com/google/uuid"
)

func isOpenPaidShopOrder(status string) bool {
	return status == constants.OrderStatusPaid || status == constants.OrderStatusFulfilling
}

func withLockedAvanfinityOrder(
	store ordercontract.Store,
	childID uint,
	fn func(tx ordercontract.Transaction, parent *orderdomain.Order, child *orderdomain.Order) error,
) error {
	if store == nil || childID == 0 {
		return orderapp.ErrOrderNotFound
	}
	child, err := store.GetByID(childID)
	if err != nil {
		return err
	}
	if child == nil || child.ParentID == nil {
		return orderapp.ErrOrderNotFound
	}
	parentID := *child.ParentID
	return store.WithinTransaction(func(tx ordercontract.Transaction) error {
		lockedParent, err := tx.Orders().GetByIDForUpdateWithChildren(parentID)
		if err != nil {
			return err
		}
		if lockedParent == nil || lockedParent.ParentID != nil || lockedParent.ResellerID != nil ||
			len(lockedParent.Children) != 1 || lockedParent.Children[0].ID != childID {
			return orderapp.ErrOrderNotFound
		}
		lockedChild, err := tx.Orders().GetByIDForUpdateWithChildren(childID)
		if err != nil {
			return err
		}
		if lockedChild == nil || lockedChild.ParentID == nil || *lockedChild.ParentID != lockedParent.ID ||
			len(lockedChild.Items) != 1 || lockedChild.Items[0].FulfillmentType != constants.FulfillmentTypeAvanfinity {
			return orderapp.ErrOrderNotFound
		}
		return fn(tx, lockedParent, lockedChild)
	})
}

// ApplyOrderResult applies an authoritative Avanfinity GptOrder snapshot atomically
// with the shop parent/child order and fulfillment record.
func ApplyOrderResult(
	store ordercontract.Store,
	childID, attemptID uint,
	snap avanfinitycontract.DirectOrderSnapshot,
	now time.Time,
	pollInterval, reviewAfter time.Duration,
) (bool, error) {
	if pollInterval <= 0 {
		pollInterval = 10 * time.Second
	}
	completedNow := false
	err := withLockedAvanfinityOrder(store, childID, func(tx ordercontract.Transaction, parent, child *orderdomain.Order) error {
		if !isOpenPaidShopOrder(parent.Status) || !isOpenPaidShopOrder(child.Status) || !parent.RefundedAmount.IsZero() {
			return avanfinitydomain.ErrDirectInvalidTransition
		}
		recharges := tx.Avanfinity()
		record, err := recharges.GetRechargeForUpdate(childID)
		if err != nil {
			return err
		}
		if record == nil || record.CompletedAt != nil || record.CurrentAttemptID == nil || *record.CurrentAttemptID != attemptID {
			return avanfinitydomain.ErrDirectConflict
		}
		attempt, err := recharges.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if attempt == nil || attempt.OrderID != childID {
			return avanfinitydomain.ErrDirectNotFound
		}
		if snap.Plan != "" && snap.Plan != record.Snapshot.Plan {
			return avanfinitydomain.ErrDirectInvalidTransition
		}
		if snap.ClientRequestID != "" && snap.ClientRequestID != attempt.Reference {
			return avanfinitydomain.ErrDirectInvalidTransition
		}
		if attempt.UpstreamOrderID != nil && *attempt.UpstreamOrderID != "" && !strings.EqualFold(*attempt.UpstreamOrderID, snap.ID) {
			return avanfinitydomain.ErrDirectConflict
		}
		// Ignore stale revision updates for the same upstream order.
		if attempt.UpstreamOrderID != nil && *attempt.UpstreamOrderID != "" && snap.Revision > 0 && attempt.UpstreamRev > snap.Revision {
			attempt.PollLeaseUntil = nil
			return recharges.SaveAttempt(attempt)
		}

		upstreamID := strings.ToLower(strings.TrimSpace(snap.ID))
		attempt.UpstreamOrderID = &upstreamID
		attempt.UpstreamStatus = snap.Status
		attempt.OperationStatus = snap.OperationStatus
		if snap.Revision > attempt.UpstreamRev {
			attempt.UpstreamRev = snap.Revision
		}
		attempt.PaymentStatus = snap.PaymentStatus
		attempt.TargetConfirmed = snap.TargetConfirmed
		if snap.ChargedUSDCents != nil {
			v := *snap.ChargedUSDCents
			attempt.ChargedUSDCents = &v
		}
		if snap.WillRenew != nil {
			cancelled := !*snap.WillRenew
			attempt.RenewalCancelled = &cancelled
		}
		attempt.SubmitLeaseUntil = nil
		attempt.PollLeaseUntil = nil

		outcome := avanfinityapp.ClassifyUpstreamOrder(snap, attempt.CreatedAt, now, reviewAfter)
		attempt.Status = outcome.AttemptStatus
		if outcome.ReleaseActive {
			attempt.ActiveOrderID = nil
		}
		if outcome.ContinuePoll {
			next := now.Add(pollInterval)
			attempt.NextPollAt = &next
		} else {
			attempt.NextPollAt = nil
		}
		attempt.UpdatedAt = now
		if err := recharges.SaveAttempt(attempt); err != nil {
			return err
		}

		record.Stage = outcome.RechargeStage
		record.ReasonCode = outcome.ReasonCode
		record.UpdatedAt = now
		if outcome.Completed {
			record.CompletedAt = &now
			record.CompletionEmailPending = true
			if err := recordConfirmedAvanfinityDelivery(tx, parent, child, now); err != nil {
				return err
			}
			completedNow = true
		}
		return recharges.SaveRecharge(record)
	})
	return completedNow, err
}

func recordConfirmedAvanfinityDelivery(tx ordercontract.Transaction, parent, child *orderdomain.Order, now time.Time) error {
	if _, exists, err := tx.Fulfillments().FindByOrderIDForUpdate(child.ID); err != nil {
		return err
	} else if !exists {
		if err := tx.Fulfillments().Create(&fulfillmentdomain.Fulfillment{
			OrderID:     child.ID,
			Type:        constants.FulfillmentTypeAvanfinity,
			Status:      constants.FulfillmentStatusDelivered,
			DeliveredAt: &now,
			CreatedAt:   now,
			UpdatedAt:   now,
		}); err != nil {
			return err
		}
	}
	updates := map[string]any{"updated_at": now}
	if err := tx.Orders().UpdateStatus(child.ID, constants.OrderStatusCompleted, updates); err != nil {
		return err
	}
	return tx.Orders().UpdateStatus(parent.ID, constants.OrderStatusCompleted, updates)
}

func CompleteManualAndNotify(
	ctx context.Context,
	store ordercontract.Store,
	records avanfinitycontract.DirectStore,
	statusQueue ordercontract.Queue,
	settings *settingsapp.Service,
	cfg *config.Config,
	childID, attemptID, adminID uint,
	confirmed bool,
	now time.Time,
) error {
	if !confirmed || adminID == 0 || childID == 0 || attemptID == 0 {
		return orderapp.ErrOrderStatusInvalid
	}
	err := withLockedAvanfinityOrder(store, childID, func(tx ordercontract.Transaction, parent, child *orderdomain.Order) error {
		if !isOpenPaidShopOrder(parent.Status) || !isOpenPaidShopOrder(child.Status) || !parent.RefundedAmount.IsZero() {
			return orderapp.ErrOrderStatusInvalid
		}
		recharges := tx.Avanfinity()
		record, err := recharges.GetRechargeForUpdate(childID)
		if err != nil {
			return err
		}
		if record == nil || record.CurrentAttemptID == nil || *record.CurrentAttemptID != attemptID {
			return orderapp.ErrOrderStatusInvalid
		}
		attempt, err := recharges.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if !avanfinitydomain.CanResolveManualAttempt(record, attempt) {
			return orderapp.ErrOrderStatusInvalid
		}
		record.Stage = avanfinitydomain.DirectStageCompleted
		record.ReasonCode = ""
		record.CompletedAt = &now
		record.CompletionEmailPending = true
		record.UpdatedAt = now
		if err := recordConfirmedAvanfinityDelivery(tx, parent, child, now); err != nil {
			return err
		}
		return recharges.SaveRecharge(record)
	})
	if err != nil {
		return err
	}
	EnqueueCompletionEmail(ctx, store, records, statusQueue, settings, cfg, childID)
	return nil
}

func ConfirmUpstreamCompletionAndNotify(
	ctx context.Context,
	store ordercontract.Store,
	records avanfinitycontract.DirectStore,
	statusQueue ordercontract.Queue,
	settings *settingsapp.Service,
	cfg *config.Config,
	childID, attemptID, adminID uint,
	confirmed bool,
	now time.Time,
) error {
	if !confirmed || adminID == 0 || childID == 0 || attemptID == 0 {
		return orderapp.ErrOrderStatusInvalid
	}
	err := withLockedAvanfinityOrder(store, childID, func(tx ordercontract.Transaction, parent, child *orderdomain.Order) error {
		if !isOpenPaidShopOrder(parent.Status) || !isOpenPaidShopOrder(child.Status) || !parent.RefundedAmount.IsZero() {
			return orderapp.ErrOrderStatusInvalid
		}
		recharges := tx.Avanfinity()
		record, err := recharges.GetRechargeForUpdate(childID)
		if err != nil {
			return err
		}
		if record == nil || record.CurrentAttemptID == nil || *record.CurrentAttemptID != attemptID {
			return orderapp.ErrOrderStatusInvalid
		}
		attempt, err := recharges.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if !avanfinitydomain.CanConfirmUpstreamCompletion(record, attempt) {
			return orderapp.ErrOrderStatusInvalid
		}
		attempt.Status = avanfinitydomain.DirectAttemptCompleted
		attempt.ActiveOrderID = nil
		attempt.NextPollAt = nil
		attempt.PollLeaseUntil = nil
		attempt.UpdatedAt = now
		if err := recharges.SaveAttempt(attempt); err != nil {
			return err
		}
		record.Stage = avanfinitydomain.DirectStageCompleted
		record.ReasonCode = ""
		record.CompletedAt = &now
		record.CompletionEmailPending = true
		record.UpdatedAt = now
		if err := recordConfirmedAvanfinityDelivery(tx, parent, child, now); err != nil {
			return err
		}
		return recharges.SaveRecharge(record)
	})
	if err != nil {
		return err
	}
	EnqueueCompletionEmail(ctx, store, records, statusQueue, settings, cfg, childID)
	return nil
}

func ReleaseManual(store ordercontract.Store, childID, attemptID, adminID uint, confirmed bool, now time.Time) error {
	if !confirmed || adminID == 0 || childID == 0 || attemptID == 0 {
		return orderapp.ErrOrderStatusInvalid
	}
	return withLockedAvanfinityOrder(store, childID, func(tx ordercontract.Transaction, parent, child *orderdomain.Order) error {
		if !isOpenPaidShopOrder(parent.Status) || !isOpenPaidShopOrder(child.Status) || !parent.RefundedAmount.IsZero() {
			return orderapp.ErrOrderStatusInvalid
		}
		recharges := tx.Avanfinity()
		record, err := recharges.GetRechargeForUpdate(childID)
		if err != nil {
			return err
		}
		if record == nil || record.CurrentAttemptID == nil || *record.CurrentAttemptID != attemptID {
			return orderapp.ErrOrderStatusInvalid
		}
		attempt, err := recharges.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if !avanfinitydomain.CanResolveManualAttempt(record, attempt) {
			return orderapp.ErrOrderStatusInvalid
		}
		record.Stage = avanfinitydomain.DirectStageWaiting
		record.ReasonCode = ""
		record.UpdatedAt = now
		return recharges.SaveRecharge(record)
	})
}

// ReconcileUnknownOrder binds an operator-supplied Avanfinity UUID after querying
// GET /gpt-direct/orders/{uuid} outside any transaction and verifying clientRequestId and plan.
func ReconcileUnknownOrder(
	ctx context.Context,
	store ordercontract.Store,
	gateway avanfinitycontract.DirectGateway,
	childID, attemptID uint,
	upstreamUUID string,
	pollInterval time.Duration,
) (bool, error) {
	parsed, err := uuid.Parse(strings.TrimSpace(upstreamUUID))
	if err != nil || parsed == uuid.Nil || gateway == nil || childID == 0 || attemptID == 0 {
		return false, orderapp.ErrOrderStatusInvalid
	}
	canonical := parsed.String()
	err = withLockedAvanfinityOrder(store, childID, func(tx ordercontract.Transaction, parent, child *orderdomain.Order) error {
		if !isOpenPaidShopOrder(parent.Status) || !isOpenPaidShopOrder(child.Status) {
			return orderapp.ErrOrderStatusInvalid
		}
		recharges := tx.Avanfinity()
		record, err := recharges.GetRechargeForUpdate(childID)
		if err != nil {
			return err
		}
		if record == nil || record.Stage != avanfinitydomain.DirectStageManualReview ||
			record.CurrentAttemptID == nil || *record.CurrentAttemptID != attemptID {
			return orderapp.ErrOrderStatusInvalid
		}
		attempt, err := recharges.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if attempt == nil || attempt.OrderID != childID || attempt.UpstreamOrderID != nil {
			return orderapp.ErrOrderStatusInvalid
		}
		leaseUntil := time.Now().UTC().Add(time.Minute)
		attempt.PollLeaseUntil = &leaseUntil
		return recharges.SaveAttempt(attempt)
	})
	if err != nil {
		return false, err
	}

	snap, getErr := gateway.GetOrder(ctx, canonical)
	if getErr != nil || snap == nil {
		return false, orderapp.ErrOrderStatusInvalid
	}
	return ApplyOrderResult(store, childID, attemptID, *snap, time.Now().UTC(), pollInterval, avanfinityapp.DefaultDirectPollReviewAfter)
}

func EnqueueCompletionEmail(
	ctx context.Context,
	orders ordercontract.Store,
	records avanfinitycontract.DirectStore,
	statusQueue ordercontract.Queue,
	settings *settingsapp.Service,
	cfg *config.Config,
	childID uint,
) {
	if orders == nil || records == nil || statusQueue == nil || !statusQueue.Enabled() || childID == 0 {
		return
	}
	child, err := orders.GetByID(childID)
	if err != nil || child == nil || child.ParentID == nil {
		return
	}
	var emailCfg config.EmailConfig
	if cfg != nil {
		emailCfg = cfg.Email
	}
	if _, err := orderapp.EnqueueStatusEmailTaskIfEligible(orders, statusQueue, settings, emailCfg, *child.ParentID, constants.OrderStatusCompleted); err != nil {
		_ = records.DelayCompletionEmail(ctx, childID, time.Now().UTC().Add(time.Minute))
		return
	}
	_ = records.ClearCompletionEmailPending(ctx, childID)
}
