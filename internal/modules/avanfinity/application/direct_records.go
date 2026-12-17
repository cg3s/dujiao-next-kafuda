package application

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

const DefaultDirectPollReviewAfter = 24 * time.Hour

var ErrDirectRateLimited = errors.New("avanfinity direct rate limited")

type DirectReservation struct {
	Created  bool
	Recharge *d.DirectRecharge
	Attempt  *d.DirectAttempt
}

type DirectRecordService struct {
	store c.DirectStore
}

func NewDirectRecordService(store c.DirectStore) *DirectRecordService {
	return &DirectRecordService{store: store}
}

// ReserveAttemptInTx atomically creates one active checking attempt for a paid Avanfinity child order.
func ReserveAttemptInTx(tx c.DirectTransaction, orderID uint, now, leaseUntil time.Time) (*DirectReservation, error) {
	record, err := tx.GetRechargeForUpdate(orderID)
	if err != nil {
		return nil, err
	}
	if record == nil || record.OrderID != orderID {
		return nil, d.ErrDirectNotFound
	}
	if record.CompletedAt != nil {
		return &DirectReservation{Created: false, Recharge: record}, nil
	}
	if record.Stage != d.DirectStageWaiting {
		return &DirectReservation{Created: false, Recharge: record}, nil
	}
	if record.CurrentAttemptID != nil {
		existing, err := tx.GetAttemptForUpdate(*record.CurrentAttemptID)
		if err != nil {
			return nil, err
		}
		if existing != nil && existing.ActiveOrderID != nil {
			return &DirectReservation{Created: false, Recharge: record, Attempt: existing}, nil
		}
	}
	nextSeq := record.AttemptCount + 1
	activeID := orderID
	ref := fmt.Sprintf("av_%d_%d_%s", orderID, nextSeq, strings.ReplaceAll(uuid.NewString(), "-", "")[:12])
	idemKey := uuid.NewString()
	attempt := &d.DirectAttempt{
		OrderID:         orderID,
		ActiveOrderID:   &activeID,
		Sequence:        nextSeq,
		Reference:       ref,
		IdempotencyKey:  idemKey,
		Status:          d.DirectAttemptChecking,
		CheckLeaseUntil: &leaseUntil,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := tx.CreateAttempt(attempt); err != nil {
		return nil, err
	}
	record.AttemptCount = nextSeq
	record.CurrentAttemptID = &attempt.ID
	record.Stage = d.DirectStageChecking
	record.ReasonCode = ""
	record.UpdatedAt = now
	if err := tx.SaveRecharge(record); err != nil {
		return nil, err
	}
	return &DirectReservation{Created: true, Recharge: record, Attempt: attempt}, nil
}

// PreparedSubmission holds the validated request payload ready to send to POST /gpt-direct/orders.
type PreparedSubmission struct {
	Request    c.CreateOrderRequest
	ExpiresAt  time.Time
	QuoteCosts *d.DirectQuoteCosts
	MaskedMail string
}

// BuildCheckedSubmission validates the preflight result, live plan pricing, and card
// product fees against the order's immutable snapshot and MaxCostCents cap.
func BuildCheckedSubmission(
	snapshot d.DirectSnapshot,
	attempt *d.DirectAttempt,
	session string,
	plansData c.LivePlansData,
	cards []c.LiveCardProduct,
	preflight *c.PreflightResult,
) (*PreparedSubmission, string, error) {
	if preflight == nil || preflight.HasLoginChallenge {
		return nil, d.DirectReasonCheckRejected, c.ErrSessionInvalid
	}
	if preflight.PreflightToken == "" || !time.Now().UTC().Before(preflight.PreflightExpiresAt) {
		return nil, d.DirectReasonQuoteExpired, c.ErrQuoteExpired
	}
	if qErr := strings.TrimSpace(preflight.QuoteErrors[snapshot.Plan]); qErr != "" {
		if len(preflight.UpgradeCurrencies) > 0 {
			if cur := strings.TrimSpace(preflight.UpgradeCurrencies[snapshot.Plan]); cur != "" && !strings.EqualFold(cur, snapshot.Currency) {
				return nil, d.DirectReasonQuoteRegionLocked, c.ErrQuoteRegionLocked
			}
		}
		return nil, d.DirectReasonQuoteUnavailable, c.ErrQuoteUnavailable
	}
	quote, hasQuote := preflight.Quotes[snapshot.Plan]
	usdRaw := strings.TrimSpace(preflight.QuoteEstimatesUSD[snapshot.Plan])
	if !hasQuote || usdRaw == "" {
		if len(preflight.UpgradeCurrencies) > 0 {
			if cur := strings.TrimSpace(preflight.UpgradeCurrencies[snapshot.Plan]); cur != "" && !strings.EqualFold(cur, snapshot.Currency) {
				return nil, d.DirectReasonQuoteRegionLocked, c.ErrQuoteRegionLocked
			}
		}
		return nil, d.DirectReasonQuoteUnavailable, c.ErrQuoteUnavailable
	}
	quotedUSD, err := decimal.NewFromString(usdRaw)
	if err != nil || !quotedUSD.IsPositive() {
		return nil, d.DirectReasonQuoteUnavailable, c.ErrQuoteUnavailable
	}

	var matchedPlan *c.LivePlanItem
	for i := range plansData.Plans {
		if plansData.Plans[i].Key == snapshot.Plan && plansData.Plans[i].Enabled {
			matchedPlan = &plansData.Plans[i]
			break
		}
	}
	if matchedPlan == nil {
		return nil, d.DirectReasonQuoteUnavailable, c.ErrQuoteUnavailable
	}
	serviceFee, err := decimal.NewFromString(strings.TrimSpace(matchedPlan.ServiceFee))
	if err != nil || serviceFee.IsNegative() {
		return nil, d.DirectReasonQuotePolicy, c.ErrQuotePolicy
	}

	var matchedCard *c.LiveCardProduct
	for i := range cards {
		if cards[i].Code == snapshot.ProductCode && !cards[i].Restricted {
			matchedCard = &cards[i]
			break
		}
	}
	if matchedCard == nil || matchedCard.OpenQuoteVersion == "" {
		return nil, d.DirectReasonQuotePolicy, c.ErrQuotePolicy
	}
	openFee, err1 := decimal.NewFromString(strings.TrimSpace(matchedCard.OpenFee))
	rate, err2 := decimal.NewFromString(strings.TrimSpace(matchedCard.Rate))
	minAmt, err3 := decimal.NewFromString(strings.TrimSpace(matchedCard.Min))
	maxAmt, err4 := decimal.NewFromString(strings.TrimSpace(matchedCard.Max))
	if err1 != nil || err2 != nil || err3 != nil || err4 != nil || openFee.IsNegative() || rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(1)) {
		return nil, d.DirectReasonQuotePolicy, c.ErrQuotePolicy
	}

	buffer := decimal.NewFromInt(3)
	if preflight.FundingBufferUSD != "" {
		if b, bErr := decimal.NewFromString(preflight.FundingBufferUSD); bErr == nil && b.GreaterThan(buffer) {
			buffer = b
		}
	}
	initAmount := decimal.Max(minAmt, quotedUSD.Add(buffer)).RoundCeil(2)
	if maxAmt.IsPositive() && initAmount.GreaterThan(maxAmt) {
		return nil, d.DirectReasonQuotePolicy, c.ErrQuotePolicy
	}
	initFee := initAmount.Mul(rate).RoundCeil(4)
	totalDebit := initAmount.Add(openFee).Add(initFee).Add(serviceFee)
	totalCents := totalDebit.Mul(decimal.NewFromInt(100)).RoundCeil(0).IntPart()

	costs := &d.DirectQuoteCosts{
		ServiceFeeCents:  serviceFee.Mul(decimal.NewFromInt(100)).Round(0).IntPart(),
		CardOpenFeeCents: openFee.Mul(decimal.NewFromInt(100)).Round(0).IntPart(),
		CardLoadCents:    initAmount.Mul(decimal.NewFromInt(100)).Round(0).IntPart(),
		FundingFeeCents:  initFee.Mul(decimal.NewFromInt(100)).RoundCeil(0).IntPart(),
		TotalCents:       totalCents,
	}
	if snapshot.MaxCostCents > 0 && totalCents > snapshot.MaxCostCents {
		return nil, d.DirectReasonCostLimitExceeded, c.ErrCostLimitExceeded
	}

	quoteCountry := preflight.PaymentCountry
	if quoteCountry == "" {
		quoteCountry = snapshot.Country
	}
	quoteCurrency := quote.Currency
	if quoteCurrency == "" {
		quoteCurrency = preflight.PaymentCurrency
	}
	if quoteCurrency == "" {
		quoteCurrency = snapshot.Currency
	}

	req := c.CreateOrderRequest{
		IdempotencyKey:             attempt.IdempotencyKey,
		Plan:                       snapshot.Plan,
		Session:                    session,
		PreflightToken:             preflight.PreflightToken,
		ClientRequestID:            attempt.Reference,
		PricingVersion:             plansData.Version,
		ExpectedCustomerServiceFee: matchedPlan.ServiceFee,
		AutoCard: c.AutoCardInput{
			ProductCode:                matchedCard.Code,
			InitAmount:                 initAmount.StringFixed(2),
			ExpectedOpenFee:            openFee.StringFixed(4),
			ExpectedInitialRechargeFee: initFee.StringFixed(4),
			OpenQuoteVersion:           matchedCard.OpenQuoteVersion,
			QuoteCountry:               quoteCountry,
			QuoteCurrency:              quoteCurrency,
			QuotedAmountUSD:            quotedUSD.StringFixed(2),
			ReuseExisting:              false,
			OneCardPerAccount:          true,
		},
	}
	return &PreparedSubmission{
		Request:    req,
		ExpiresAt:  preflight.PreflightExpiresAt,
		QuoteCosts: costs,
		MaskedMail: d.MaskEmail(preflight.Email),
	}, "", nil
}

// MarkSubmitting commits the attempt's submitting lease and cost quote BEFORE any
// chargeable POST /gpt-direct/orders network call.
func (s *DirectRecordService) MarkSubmitting(ctx context.Context, attemptID uint, costs *d.DirectQuoteCosts, maskedEmail string, leaseUntil time.Time) error {
	return s.store.WithinDirectTx(ctx, func(tx c.DirectTransaction) error {
		attempt, err := tx.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if attempt == nil || attempt.Status != d.DirectAttemptChecking || attempt.ActiveOrderID == nil {
			return d.ErrDirectInvalidTransition
		}
		record, err := tx.GetRechargeForUpdate(attempt.OrderID)
		if err != nil {
			return err
		}
		if record == nil || record.Stage != d.DirectStageChecking || record.CurrentAttemptID == nil || *record.CurrentAttemptID != attemptID {
			return d.ErrDirectInvalidTransition
		}
		now := time.Now().UTC()
		attempt.Status = d.DirectAttemptSubmitting
		attempt.CheckLeaseUntil = nil
		attempt.SubmitLeaseUntil = &leaseUntil
		attempt.QuoteCosts = costs
		if maskedEmail != "" {
			attempt.MaskedEmail = maskedEmail
		}
		attempt.UpdatedAt = now
		if err := tx.SaveAttempt(attempt); err != nil {
			return err
		}
		record.Stage = d.DirectStageSubmitting
		record.ReasonCode = ""
		record.UpdatedAt = now
		return tx.SaveRecharge(record)
	})
}

// RejectBeforeSubmit returns an attempt that failed preflight/validation (before POST /orders)
// cleanly back to waiting_session (or manual_delivery for cost/policy rejections) without locking funds.
func (s *DirectRecordService) RejectBeforeSubmit(ctx context.Context, attemptID uint, reasonCode string, returnToWaiting bool, observedAt time.Time) error {
	return s.store.WithinDirectTx(ctx, func(tx c.DirectTransaction) error {
		attempt, err := tx.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if attempt == nil || (attempt.Status != d.DirectAttemptChecking && attempt.Status != d.DirectAttemptSubmitting) {
			return nil
		}
		record, err := tx.GetRechargeForUpdate(attempt.OrderID)
		if err != nil {
			return err
		}
		if record == nil || record.CurrentAttemptID == nil || *record.CurrentAttemptID != attemptID {
			return nil
		}
		attempt.Status = d.DirectAttemptRejected
		attempt.ActiveOrderID = nil
		attempt.CheckLeaseUntil = nil
		attempt.SubmitLeaseUntil = nil
		attempt.NextPollAt = nil
		attempt.UpdatedAt = observedAt
		if err := tx.SaveAttempt(attempt); err != nil {
			return err
		}
		if returnToWaiting {
			record.Stage = d.DirectStageWaiting
		} else {
			record.Stage = d.DirectStageManualDelivery
		}
		record.ReasonCode = reasonCode
		record.UpdatedAt = observedAt
		return tx.SaveRecharge(record)
	})
}

// MarkOutcomeUnknown moves a submitting attempt whose POST /orders response was lost or
// ambiguous into manual_review while keeping ActiveOrderID held to prevent double charges.
func (s *DirectRecordService) MarkOutcomeUnknown(ctx context.Context, attemptID uint, reasonCode string, observedAt time.Time) error {
	if reasonCode == "" {
		reasonCode = d.DirectReasonOutcomeUnknown
	}
	return s.store.WithinDirectTx(ctx, func(tx c.DirectTransaction) error {
		attempt, err := tx.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if attempt == nil || attempt.Status != d.DirectAttemptSubmitting {
			return nil
		}
		record, err := tx.GetRechargeForUpdate(attempt.OrderID)
		if err != nil {
			return err
		}
		if record == nil || record.CurrentAttemptID == nil || *record.CurrentAttemptID != attemptID {
			return nil
		}
		attempt.Status = d.DirectAttemptReview
		attempt.SubmitLeaseUntil = nil
		attempt.UpdatedAt = observedAt
		if err := tx.SaveAttempt(attempt); err != nil {
			return err
		}
		record.Stage = d.DirectStageManualReview
		record.ReasonCode = reasonCode
		record.UpdatedAt = observedAt
		return tx.SaveRecharge(record)
	})
}

// ClassifiedOrderOutcome translates an authoritative GET /gpt-direct/orders/{id} snapshot
// using the conservative completion rules in docs/avanfinity-development-plan.md §5.3.
type ClassifiedOrderOutcome struct {
	RechargeStage d.DirectStage
	AttemptStatus d.DirectAttemptStatus
	ReasonCode    string
	ReleaseActive bool
	ContinuePoll  bool
	Completed     bool
}

func ClassifyUpstreamOrder(snap c.DirectOrderSnapshot, createdAt, now time.Time, reviewAfter time.Duration) ClassifiedOrderOutcome {
	// Strict auto-completion gate: order completed + operation SUCCEEDED + paid + targetConfirmed + processing finished.
	if snap.Status == "completed" &&
		snap.OperationStatus == "SUCCEEDED" &&
		snap.PaymentStatus == "paid" &&
		snap.TargetConfirmed &&
		!snap.ProcessingActive &&
		(snap.ProcessingStatus == "finished" || snap.ProcessingStatus == "completed" || snap.ProcessingStatus == "") {
		return ClassifiedOrderOutcome{
			RechargeStage: d.DirectStageCompleted,
			AttemptStatus: d.DirectAttemptCompleted,
			ReleaseActive: true,
			Completed:     true,
		}
	}

	// Paid but entitlement not yet confirmed -> manual_review, never auto-refund or retry!
	if snap.Status == "completed" && (!snap.TargetConfirmed || snap.PaymentStatus != "paid" || snap.OperationStatus != "SUCCEEDED") {
		return ClassifiedOrderOutcome{
			RechargeStage: d.DirectStageManualReview,
			AttemptStatus: d.DirectAttemptReview,
			ReasonCode:    d.DirectReasonTargetUnconfirmed,
			ContinuePoll:  snap.ProcessingActive,
		}
	}

	if snap.OperationStatus == "RECONCILE_REQUIRED" || snap.PaymentStatus == "partially_paid" {
		return ClassifiedOrderOutcome{
			RechargeStage: d.DirectStageManualReview,
			AttemptStatus: d.DirectAttemptReview,
			ReasonCode:    d.DirectReasonPartialPayment,
		}
	}

	if snap.Status == "requires_action" {
		return ClassifiedOrderOutcome{
			RechargeStage: d.DirectStageManualReview,
			AttemptStatus: d.DirectAttemptReview,
			ReasonCode:    d.DirectReasonRequiresAction,
			ContinuePoll:  true,
		}
	}

	// Definite terminal failure with verified no-payment / compensated status -> manual_delivery (eligible for after-sales/release/refund).
	switch snap.Status {
	case "declined", "failed_precharge", "cancelled":
		if !snap.ProcessingActive &&
			(snap.PaymentStatus == "not_submitted" || snap.PaymentStatus == "declined" || snap.PaymentStatus == "failed" || snap.PaymentStatus == "cancelled" || snap.PaymentStatus == "unpaid") &&
			(snap.OperationStatus == "COMPENSATED" || snap.OperationStatus == "FAILED" || snap.OperationStatus == "CANCELLED") {
			st := d.DirectAttemptFailed
			reason := d.DirectReasonUpstreamFailed
			if snap.Status == "cancelled" {
				st = d.DirectAttemptCancelled
				reason = d.DirectReasonUpstreamCancelled
			}
			return ClassifiedOrderOutcome{
				RechargeStage: d.DirectStageManualDelivery,
				AttemptStatus: st,
				ReasonCode:    reason,
				ReleaseActive: true,
			}
		}
		return ClassifiedOrderOutcome{
			RechargeStage: d.DirectStageManualReview,
			AttemptStatus: d.DirectAttemptReview,
			ReasonCode:    d.DirectReasonUpstreamReview,
		}
	case "failed":
		// Conservative: failed may require reconciliation unless clearly unpaid and compensated.
		if !snap.ProcessingActive &&
			(snap.PaymentStatus == "not_submitted" || snap.PaymentStatus == "declined" || snap.PaymentStatus == "unpaid") &&
			snap.OperationStatus == "COMPENSATED" {
			return ClassifiedOrderOutcome{
				RechargeStage: d.DirectStageManualDelivery,
				AttemptStatus: d.DirectAttemptFailed,
				ReasonCode:    d.DirectReasonUpstreamFailed,
				ReleaseActive: true,
			}
		}
		return ClassifiedOrderOutcome{
			RechargeStage: d.DirectStageManualReview,
			AttemptStatus: d.DirectAttemptReview,
			ReasonCode:    d.DirectReasonUpstreamFailed,
		}
	}

	// Active / in-progress states.
	if reviewAfter > 0 && !createdAt.IsZero() && now.Sub(createdAt) >= reviewAfter {
		return ClassifiedOrderOutcome{
			RechargeStage: d.DirectStageManualReview,
			AttemptStatus: d.DirectAttemptReview,
			ReasonCode:    d.DirectReasonProcessingDeadline,
			ContinuePoll:  true,
		}
	}
	return ClassifiedOrderOutcome{
		RechargeStage: d.DirectStageProcessing,
		AttemptStatus: d.DirectAttemptProcessing,
		ContinuePoll:  true,
	}
}

// RecoverExpiredChecks moves abandoned preflight attempts back to waiting_session.
func (s *DirectRecordService) RecoverExpiredChecks(ctx context.Context, now time.Time, limit int) error {
	attempts, err := s.store.ListExpiredChecks(ctx, now, limit)
	if err != nil {
		return err
	}
	var errs []error
	for _, attempt := range attempts {
		errs = append(errs, s.RejectBeforeSubmit(ctx, attempt.ID, d.DirectReasonCheckInterrupted, true, now))
	}
	return errors.Join(errs...)
}

// RecoverUnidentifiedSubmissions moves crashed POST /orders attempts into manual_review
// so an operator can reconcile before any retry.
func (s *DirectRecordService) RecoverUnidentifiedSubmissions(ctx context.Context, now time.Time, limit int) error {
	attempts, err := s.store.ListExpiredSubmissions(ctx, now, limit)
	if err != nil {
		return err
	}
	var errs []error
	for _, attempt := range attempts {
		errs = append(errs, s.MarkOutcomeUnknown(ctx, attempt.ID, d.DirectReasonSubmissionInterrupted, now))
	}
	return errors.Join(errs...)
}

// PollKnownOrder leases one attempt, queries GET /gpt-direct/orders/{uuid} outside any DB tx,
// and returns the authoritative snapshot for the workflow to apply atomically with shop orders.
func (s *DirectRecordService) PollKnownOrder(
	ctx, lookupCtx context.Context,
	gw c.DirectGateway,
	attemptID uint,
	now time.Time,
	pollInterval time.Duration,
) (*c.DirectOrderSnapshot, uint, error) {
	if gw == nil || attemptID == 0 {
		return nil, 0, d.ErrDirectNotFound
	}
	var upstreamID string
	var orderID uint
	leaseUntil := now.Add(time.Minute)
	err := s.store.WithinDirectTx(ctx, func(tx c.DirectTransaction) error {
		attempt, err := tx.GetAttemptForUpdate(attemptID)
		if err != nil {
			return err
		}
		if attempt == nil || attempt.UpstreamOrderID == nil || strings.TrimSpace(*attempt.UpstreamOrderID) == "" {
			return d.ErrDirectNotFound
		}
		if attempt.Status != d.DirectAttemptProcessing && attempt.Status != d.DirectAttemptReview {
			return d.ErrDirectConflict
		}
		if attempt.PollLeaseUntil != nil && attempt.PollLeaseUntil.After(now) {
			return d.ErrDirectConflict
		}
		upstreamID = strings.TrimSpace(*attempt.UpstreamOrderID)
		orderID = attempt.OrderID
		attempt.PollLeaseUntil = &leaseUntil
		attempt.UpdatedAt = now
		return tx.SaveAttempt(attempt)
	})
	if err != nil {
		return nil, 0, err
	}

	snap, getErr := gw.GetOrder(lookupCtx, upstreamID)
	if getErr != nil {
		retryDelay := pollInterval
		var apiErr *c.DirectAPIError
		if errors.As(getErr, &apiErr) && apiErr.HTTPStatus == http.StatusTooManyRequests {
			if apiErr.RetryAfter > retryDelay {
				retryDelay = apiErr.RetryAfter
			}
			_ = s.releasePollLease(ctx, attemptID, now.Add(retryDelay))
			return nil, orderID, ErrDirectRateLimited
		}
		_ = s.releasePollLease(ctx, attemptID, now.Add(retryDelay))
		return nil, orderID, getErr
	}
	return snap, orderID, nil
}

func (s *DirectRecordService) releasePollLease(ctx context.Context, attemptID uint, nextPoll time.Time) error {
	return s.store.WithinDirectTx(ctx, func(tx c.DirectTransaction) error {
		attempt, err := tx.GetAttemptForUpdate(attemptID)
		if err != nil || attempt == nil {
			return err
		}
		attempt.PollLeaseUntil = nil
		if attempt.Status == d.DirectAttemptProcessing || attempt.Status == d.DirectAttemptReview {
			attempt.NextPollAt = &nextPoll
		}
		attempt.UpdatedAt = time.Now().UTC()
		return tx.SaveAttempt(attempt)
	})
}
