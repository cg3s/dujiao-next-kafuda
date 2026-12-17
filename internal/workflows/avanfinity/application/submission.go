package application

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/dujiao-next/internal/constants"
	avanfinityapp "github.com/dujiao-next/internal/modules/avanfinity/application"
	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	avanfinitydomain "github.com/dujiao-next/internal/modules/avanfinity/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
)

var ErrBuyerCheckRetry = errors.New("avanfinity buyer check temporarily unavailable")

const submissionRecoveryTimeout = 5 * time.Second

func SubmitBuyerSession(ctx context.Context, orders ordercontract.Store, records *avanfinityapp.DirectRecordService, gateway avanfinitycontract.DirectGateway, orderNo string, buyerID uint, session string, pollInterval time.Duration) (uint, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	if buyerID == 0 {
		return 0, false, orderapp.ErrOrderNotFound
	}
	now := time.Now().UTC()
	res, err := reserveAttemptForOrder(orders, func(store ordercontract.Store) (*orderdomain.Order, error) {
		return store.GetByOrderNoAndUserScoped(orderNo, buyerID, ordercontract.TenantScope{})
	}, now, now.Add(time.Minute))
	if err != nil {
		return 0, false, err
	}
	return submitReservedSession(ctx, orders, records, gateway, res, session, pollInterval)
}

func SubmitGuestSession(ctx context.Context, orders ordercontract.Store, records *avanfinityapp.DirectRecordService, gateway avanfinitycontract.DirectGateway, orderNo, email, password, session string, pollInterval time.Duration) (uint, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	now := time.Now().UTC()
	res, err := reserveAttemptForOrder(orders, func(store ordercontract.Store) (*orderdomain.Order, error) {
		return store.GetByOrderNoAndGuestScoped(orderNo, email, password, ordercontract.TenantScope{})
	}, now, now.Add(time.Minute))
	if err != nil {
		return 0, false, err
	}
	return submitReservedSession(ctx, orders, records, gateway, res, session, pollInterval)
}

func SubmitAdminSession(ctx context.Context, orders ordercontract.Store, records *avanfinityapp.DirectRecordService, gateway avanfinitycontract.DirectGateway, orderNo, session string, pollInterval time.Duration) (uint, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	now := time.Now().UTC()
	res, err := reserveAttemptForOrder(orders, func(store ordercontract.Store) (*orderdomain.Order, error) {
		return store.GetByOrderNo(orderNo)
	}, now, now.Add(time.Minute))
	if err != nil {
		return 0, false, err
	}
	return submitReservedSession(ctx, orders, records, gateway, res, session, pollInterval)
}

func reserveAttemptForOrder(
	orders ordercontract.Store,
	lookup func(ordercontract.Store) (*orderdomain.Order, error),
	now, leaseUntil time.Time,
) (*avanfinityapp.DirectReservation, error) {
	if orders == nil {
		return nil, orderapp.ErrOrderNotFound
	}
	parent, err := lookup(orders)
	if err != nil {
		return nil, err
	}
	if parent == nil || parent.ParentID != nil || parent.ResellerID != nil || len(parent.Children) != 1 {
		return nil, orderapp.ErrOrderNotFound
	}
	childID := parent.Children[0].ID
	var reservation *avanfinityapp.DirectReservation
	err = orders.WithinTransaction(func(tx ordercontract.Transaction) error {
		lockedParent, err := tx.Orders().GetByIDForUpdateWithChildren(parent.ID)
		if err != nil {
			return err
		}
		if lockedParent == nil || lockedParent.ParentID != nil || lockedParent.ResellerID != nil ||
			lockedParent.PaidAt == nil || !lockedParent.RefundedAmount.IsZero() ||
			(lockedParent.Status != constants.OrderStatusPaid && lockedParent.Status != constants.OrderStatusFulfilling) ||
			len(lockedParent.Children) != 1 || lockedParent.Children[0].ID != childID {
			return orderapp.ErrOrderStatusInvalid
		}
		lockedChild, err := tx.Orders().GetByIDForUpdateWithChildren(childID)
		if err != nil {
			return err
		}
		if lockedChild == nil || lockedChild.ParentID == nil || *lockedChild.ParentID != lockedParent.ID ||
			lockedChild.ResellerID != nil || lockedChild.PaidAt == nil || !lockedChild.RefundedAmount.IsZero() ||
			lockedChild.Status != lockedParent.Status || len(lockedChild.Items) != 1 ||
			lockedChild.Items[0].FulfillmentType != constants.FulfillmentTypeAvanfinity {
			return orderapp.ErrOrderStatusInvalid
		}
		if _, exists, err := tx.Fulfillments().FindByOrderIDForUpdate(lockedChild.ID); err != nil {
			return err
		} else if exists {
			return orderapp.ErrOrderStatusInvalid
		}
		res, err := avanfinityapp.ReserveAttemptInTx(tx.Avanfinity(), lockedChild.ID, now, leaseUntil)
		if err != nil {
			return err
		}
		if res.Created && lockedParent.Status == constants.OrderStatusPaid {
			updates := map[string]any{"updated_at": now}
			if err := tx.Orders().UpdateStatus(lockedParent.ID, constants.OrderStatusFulfilling, updates); err != nil {
				return err
			}
			if err := tx.Orders().UpdateStatus(lockedChild.ID, constants.OrderStatusFulfilling, updates); err != nil {
				return err
			}
		}
		reservation = res
		return nil
	})
	if err != nil {
		return nil, err
	}
	return reservation, nil
}

func submitReservedSession(
	ctx context.Context,
	orders ordercontract.Store,
	records *avanfinityapp.DirectRecordService,
	gateway avanfinitycontract.DirectGateway,
	reservation *avanfinityapp.DirectReservation,
	session string,
	pollInterval time.Duration,
) (uint, bool, error) {
	if reservation == nil || !reservation.Created || reservation.Attempt == nil || reservation.Recharge == nil {
		return 0, false, nil
	}
	snapshot := reservation.Recharge.Snapshot
	attempt := reservation.Attempt
	checkCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	plansData, plansErr := gateway.Plans(checkCtx)
	var cards []avanfinitycontract.LiveCardProduct
	var cardsErr error
	if plansErr == nil {
		cards, cardsErr = gateway.Products(checkCtx)
	}
	var preflight *avanfinitycontract.PreflightResult
	var preflightErr error
	if plansErr == nil && cardsErr == nil {
		preflight, preflightErr = gateway.Preflight(checkCtx, avanfinitycontract.PreflightRequest{
			Session:         session,
			PaymentCountry:  snapshot.Country,
			PaymentCurrency: snapshot.Currency,
		})
	}
	cancel()

	recoverCtx, cancelRecovery := context.WithTimeout(context.WithoutCancel(ctx), submissionRecoveryTimeout)
	defer cancelRecovery()

	if plansErr != nil || cardsErr != nil || preflightErr != nil || ctx.Err() != nil {
		observedAt := time.Now().UTC()
		firstErr := firstError(plansErr, cardsErr, preflightErr, ctx.Err())
		var apiErr *avanfinitycontract.DirectAPIError
		switch {
		case errors.Is(firstErr, avanfinitycontract.ErrSessionInvalid):
			return 0, false, errors.Join(firstErr, records.RejectBeforeSubmit(recoverCtx, attempt.ID, avanfinitydomain.DirectReasonSessionInvalid, true, observedAt))
		case errors.As(firstErr, &apiErr) && (apiErr.HTTPStatus == http.StatusBadRequest || apiErr.HTTPStatus == http.StatusUnprocessableEntity):
			return 0, false, records.RejectBeforeSubmit(recoverCtx, attempt.ID, avanfinitydomain.DirectReasonCheckRejected, true, observedAt)
		default:
			return 0, false, errors.Join(ErrBuyerCheckRetry, records.RejectBeforeSubmit(recoverCtx, attempt.ID, avanfinitydomain.DirectReasonCheckInterrupted, true, observedAt))
		}
	}

	prepared, reasonCode, buildErr := avanfinityapp.BuildCheckedSubmission(snapshot, attempt, session, plansData, cards, preflight)
	if buildErr != nil {
		observedAt := time.Now().UTC()
		returnToWaiting := errors.Is(buildErr, avanfinitycontract.ErrSessionInvalid) || errors.Is(buildErr, avanfinitycontract.ErrQuoteExpired)
		_ = records.RejectBeforeSubmit(recoverCtx, attempt.ID, reasonCode, returnToWaiting, observedAt)
		return 0, false, buildErr
	}

	// Commit submitting state + quote costs BEFORE making the single chargeable POST /orders call.
	submitLease := time.Now().UTC().Add(time.Minute)
	if err := records.MarkSubmitting(ctx, attempt.ID, prepared.QuoteCosts, prepared.MaskedMail, submitLease); err != nil {
		return 0, false, err
	}
	if !time.Now().UTC().Before(prepared.ExpiresAt) || ctx.Err() != nil {
		_ = records.RejectBeforeSubmit(recoverCtx, attempt.ID, avanfinitydomain.DirectReasonQuoteExpired, true, time.Now().UTC())
		return 0, false, avanfinitycontract.ErrQuoteExpired
	}

	submitCtx, cancelSubmit := context.WithDeadline(ctx, prepared.ExpiresAt)
	result, createErr := gateway.CreateOrder(submitCtx, prepared.Request)
	cancelSubmit()

	now := time.Now().UTC()
	switch {
	case createErr == nil && result != nil:
		completed, applyErr := ApplyOrderResult(orders, attempt.OrderID, attempt.ID, *result, now, pollInterval, avanfinityapp.DefaultDirectPollReviewAfter)
		if applyErr == nil {
			return attempt.OrderID, completed, nil
		}
		_ = records.MarkOutcomeUnknown(recoverCtx, attempt.ID, avanfinitydomain.DirectReasonResultApplyFailed, now)
		return attempt.OrderID, false, applyErr
	case errors.Is(createErr, avanfinitycontract.ErrQuoteExpired):
		_ = records.RejectBeforeSubmit(recoverCtx, attempt.ID, avanfinitydomain.DirectReasonQuoteExpired, true, now)
		return 0, false, avanfinitycontract.ErrQuoteExpired
	case errors.Is(createErr, avanfinitycontract.ErrBalanceInsufficient):
		_ = records.RejectBeforeSubmit(recoverCtx, attempt.ID, avanfinitydomain.DirectReasonMerchantBalanceShort, false, now)
		return 0, false, avanfinitycontract.ErrBalanceInsufficient
	default:
		// Response lost or ambiguous after POST /orders -> hold ActiveOrderID in manual_review!
		_ = records.MarkOutcomeUnknown(recoverCtx, attempt.ID, avanfinitydomain.DirectReasonOutcomeUnknown, now)
		return attempt.OrderID, false, createErr
	}
}

func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}
