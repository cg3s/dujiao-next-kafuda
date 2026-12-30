package application

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	quefadomain "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// LifecycleHooks connects Quefa upstream transitions to shop order/payment/fulfillment/refund workflows.
type LifecycleHooks struct {
	// OnPlatformOrderPaid is invoked when Quefa platform_collect confirms paid with verified amount & currency.
	OnPlatformOrderPaid func(ctx context.Context, record *quefadomain.Order, snap *quefacontract.OrderSnapshot) error
	// OnOrderSucceeded atomically records fulfillment delivery and transitions child/parent order to completed.
	OnOrderSucceeded func(ctx context.Context, record *quefadomain.Order) error
	// OnPlatformRefundPending suspends a paid sale without recording a refund.
	OnPlatformRefundPending func(ctx context.Context, record *quefadomain.Order) error
	// OnPlatformOrderRefunded records a confirmed platform_collect buyer refund.
	OnPlatformOrderRefunded func(ctx context.Context, record *quefadomain.Order, refundRef string) error
	// OnOrderClosed closes an unpaid platform_collect order after upstream confirmed expired/closed.
	OnOrderClosed func(ctx context.Context, record *quefadomain.Order) error
	// EnqueueSync schedules asynchronous order polling/sync via queue worker.
	EnqueueSync func(ctx context.Context, childOrderID uint, delay time.Duration) error
}

// PaymentCreateOutput returns validated white-label payment credentials for platform_collect.
type PaymentCreateOutput struct {
	UpstreamOrderID string
	PayURL          string
	QRCode          string
	ExpiresAt       *time.Time
}

// CancelEvaluation describes whether a local Quefa order may be safely canceled/expired.
type CancelEvaluation struct {
	CanClose   bool
	Reason     string
	UpstreamID string
}

// OrderService coordinates Quefa order creation, webhook dedup, polling, hosted entry, cancel check, and refund tracking.
type OrderService struct {
	mu        sync.RWMutex
	store     quefacontract.Store
	configSvc *ConfigService
	hooks     LifecycleHooks
	now       func() time.Time
}

func NewOrderService(store quefacontract.Store, configSvc *ConfigService) *OrderService {
	return &OrderService{
		store:     store,
		configSvc: configSvc,
		now:       time.Now,
	}
}

func (s *OrderService) SetHooks(hooks LifecycleHooks) {
	s.mu.Lock()
	s.hooks = hooks
	s.mu.Unlock()
}

func (s *OrderService) getHooks() LifecycleHooks {
	s.mu.RLock()
	h := s.hooks
	s.mu.RUnlock()
	return h
}

func (s *OrderService) currentConfig() ConfigSnapshot {
	if s.configSvc == nil {
		return ConfigSnapshot{}
	}
	return s.configSvc.Snapshot()
}

// GetBuyerStatusByParentOrder returns sanitized buyer-facing status without exposing fulfillment_url, hosted portal links, or cost.
func (s *OrderService) GetBuyerStatusByParentOrder(ctx context.Context, parentOrderID uint) (*quefacontract.BuyerStatus, error) {
	record, err := s.store.GetOrderByParentOrderID(ctx, parentOrderID)
	if err != nil || record == nil {
		return nil, err
	}
	return toBuyerStatus(record, s.upstreamHostname()), nil
}

func (s *OrderService) upstreamHostname() string {
	raw := strings.TrimSpace(s.currentConfig().Config.APIBaseURL)
	if raw == "" {
		return ""
	}
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(parsed.Hostname()))
}

func sanitizeBuyerMessage(msg, upstreamHost string) string {
	trimmed := strings.TrimSpace(msg)
	if trimmed == "" {
		return ""
	}
	lower := strings.ToLower(trimmed)
	for _, forbidden := range []string{
		"http://",
		"https://",
		"tibo.ink",
		"quefa",
		"缺发",
		"托管页",
		"託管頁",
		"托管充值",
		"託管儲值",
		"hosted portal",
	} {
		if strings.Contains(lower, forbidden) {
			return ""
		}
	}
	if host := strings.ToLower(strings.TrimSpace(upstreamHost)); host != "" && strings.Contains(lower, host) {
		return ""
	}
	return trimmed
}

func toBuyerStatus(record *quefadomain.Order, upstreamHost string) *quefacontract.BuyerStatus {
	if record == nil {
		return nil
	}
	stage := record.Stage
	if record.RefundHold && !stage.IsTerminal() {
		stage = quefadomain.StageRefunding
	}
	var priceAdj, priceAdjCurrency string
	var priceAdjSyncedAt *time.Time
	if record.PriceAdjustmentAmount != nil && record.PriceAdjustmentAmount.Decimal.IsPositive() {
		priceAdj = record.PriceAdjustmentAmount.Decimal.StringFixed(2)
		priceAdjCurrency = strings.TrimSpace(record.SettlementCurrency)
		if priceAdjCurrency == "" {
			priceAdjCurrency = "CNY"
		}
		priceAdjSyncedAt = record.PriceAdjustmentSyncedAt
	}
	return &quefacontract.BuyerStatus{
		Stage:                   string(stage),
		ProgressStage:           record.ProgressStage,
		ProgressMessage:         sanitizeBuyerMessage(record.ProgressMessage, upstreamHost),
		ProgressUpdatedAt:       record.ProgressUpdatedAt,
		AccountEmailMasked:      record.AccountEmailMasked,
		AttemptNo:               record.AttemptNo,
		Paused:                  record.Paused,
		RetryAllowed:            record.RetryAllowed,
		NextAction:              record.NextAction,
		ErrorCategory:           record.ErrorCategory,
		FailureCode:             record.FailureCode,
		CanSubmitRedemption:     record.CanSubmitRedemption(),
		CanOpenFulfillment:      false,
		HasHostedEntry:          false,
		PriceAdjustmentAmount:   priceAdj,
		PriceAdjustmentCurrency: priceAdjCurrency,
		PriceAdjustmentSyncedAt: priceAdjSyncedAt,
		UpdatedAt:               record.UpdatedAt,
		CompletedAt:             record.CompletedAt,
	}
}

// GetAdminStatusByParentOrder returns operator-facing Quefa reconciliation status.
func (s *OrderService) GetAdminStatusByParentOrder(ctx context.Context, parentOrderID uint) (*quefacontract.AdminOrderStatus, error) {
	record, err := s.store.GetOrderByParentOrderID(ctx, parentOrderID)
	if err != nil || record == nil {
		return nil, err
	}
	return toAdminStatus(record), nil
}

// GetOrderByParentOrder returns the persisted Quefa order record for internal cross-module workflows.
func (s *OrderService) GetOrderByParentOrder(ctx context.Context, parentOrderID uint) (*quefadomain.Order, error) {
	return s.store.GetOrderByParentOrderID(ctx, parentOrderID)
}

func toAdminStatus(r *quefadomain.Order) *quefacontract.AdminOrderStatus {
	if r == nil {
		return nil
	}
	var upID string
	if r.UpstreamOrderID != nil {
		upID = *r.UpstreamOrderID
	}
	var priceAdj, upstreamRefundAmt string
	if r.PriceAdjustmentAmount != nil && r.PriceAdjustmentAmount.Decimal.IsPositive() {
		priceAdj = r.PriceAdjustmentAmount.Decimal.StringFixed(2)
	}
	if r.UpstreamRefundAmount != nil && r.UpstreamRefundAmount.Decimal.IsPositive() {
		upstreamRefundAmt = r.UpstreamRefundAmount.Decimal.StringFixed(2)
	}
	return &quefacontract.AdminOrderStatus{
		OrderID:                 r.OrderID,
		ParentOrderID:           r.ParentOrderID,
		ProductCode:             r.ProductCode,
		CollectionMode:          r.CollectionMode,
		DeliveryMode:            r.DeliveryMode,
		CostFloorAmount:         r.CostFloorAmount.Decimal.StringFixed(2),
		SaleAmount:              r.SaleAmount.Decimal.StringFixed(2),
		SettlementCurrency:      r.SettlementCurrency,
		MerchantOrderNo:         r.MerchantOrderNo,
		UpstreamOrderID:         upID,
		LatestRedemptionID:      r.LatestRedemptionID,
		AttemptNo:               r.AttemptNo,
		ProgressVersion:         r.ProgressVersion,
		ProgressStage:           r.ProgressStage,
		ProgressMessage:         r.ProgressMessage,
		ProgressUpdatedAt:       r.ProgressUpdatedAt,
		AccountEmailMasked:      r.AccountEmailMasked,
		Paused:                  r.Paused,
		ErrorCategory:           r.ErrorCategory,
		FailureCode:             r.FailureCode,
		Stage:                   string(r.Stage),
		UpstreamStatus:          r.UpstreamStatus,
		ResultCode:              r.ResultCode,
		RetryAllowed:            r.RetryAllowed,
		NextAction:              r.NextAction,
		RecoveryAction:          r.RecoveryAction,
		RefundRef:               r.RefundRef,
		ProcurementRefundRef:    r.ProcurementRefundRef,
		PriceAdjustmentAmount:   priceAdj,
		PriceAdjustmentSyncedAt: r.PriceAdjustmentSyncedAt,
		UpstreamRefundType:      r.UpstreamRefundType,
		UpstreamRefundAmount:    upstreamRefundAmt,
		ChargeAmountMinor:       r.ChargeAmountMinor,
		ChargeCurrency:          r.ChargeCurrency,
		CardLastFour:            r.CardLastFour,
		ExceptionCode:           r.ExceptionCode,
		ReviewRemark:            r.ReviewRemark,
		PollStopped:             r.PollStopped,
		NextPollAt:              r.NextPollAt,
		UpdatedAt:               r.UpdatedAt,
		CompletedAt:             r.CompletedAt,
	}
}

// CreatePlatformCollectPayment creates or reuses a Quefa platform_collect order for a pending shop order.
// It persists merchant_order_no, Idempotency-Key and request snapshot BEFORE outbound HTTP,
// executes HTTP outside DB transactions, and strictly validates payment URL/QR domains.
func (s *OrderService) CreatePlatformCollectPayment(ctx context.Context, parentOrderID uint, onlineAmount decimal.Decimal, returnURL string) (*PaymentCreateOutput, error) {
	if s.configSvc != nil {
		s.configSvc.RefreshIfStale(ctx)
	}
	cfgSnap := s.currentConfig()
	if cfgSnap.Gateway == nil || cfgSnap.GatewayConfigInvalid || cfgSnap.LoadError {
		return nil, ErrGatewayNotConfigured
	}

	var childOrderID uint
	var req quefacontract.CreateOrderRequest
	var idemKey string
	var existingOut *PaymentCreateOutput
	var groupPayment bool
	now := s.now().UTC()

	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByParentOrderIDForUpdate(parentOrderID)
		if err != nil {
			return err
		}
		if record == nil {
			return quefadomain.ErrOrderNotFound
		}
		if record.CollectionMode != quefadomain.CollectionModePlatformCollect {
			return quefadomain.ErrInvalidOrderSnapshot
		}
		childOrderID = record.OrderID
		groupPayment = record.GroupBuy
		if groupPayment && (record.FirstDispatchAt == nil || record.CreateRequestSnapshot == "" ||
			record.IdempotencyKey != "quefa-order-"+record.MerchantOrderNo ||
			!record.SaleAmount.Equal(onlineAmount) || record.Stage != quefadomain.StageWaitingPayment) {
			return quefadomain.ErrInvalidOrderSnapshot
		}

		// Reuse already created valid white-label payment entry for the same order.
		if record.UpstreamOrderID != nil && (record.PayURL != "" || record.QRCode != "") {
			if groupPayment && !quefacontract.CanReusePayment(record, money.FromDecimal(onlineAmount), now) {
				return quefadomain.ErrInvalidOrderSnapshot
			}
			if err := validatePaymentArtifacts(record.PayURL, record.QRCode, cfgSnap.Config.AllowedPayDomains); err != nil {
				return err
			}
			existingOut = &PaymentCreateOutput{
				UpstreamOrderID: *record.UpstreamOrderID,
				PayURL:          record.PayURL,
				QRCode:          record.QRCode,
				ExpiresAt:       record.PayExpiresAt,
			}
			return nil
		}

		// Enforce cost floor on actual online payment amount.
		frozenAmount := onlineAmount.Round(2)
		if frozenAmount.LessThan(record.CostFloorAmount.Decimal.Round(2)) || frozenAmount.LessThanOrEqual(decimal.Zero) {
			return quefacontract.ErrBelowCostFloor
		}

		if record.IdempotencyKey != "" && record.CreateRequestSnapshot != "" {
			if err := json.Unmarshal([]byte(record.CreateRequestSnapshot), &req); err != nil {
				return err
			}
			idemKey = record.IdempotencyKey
			if groupPayment {
				if record.CreateDispatched || record.UpstreamOrderID != nil || req.SaleAmount != frozenAmount.StringFixed(2) ||
					req.MerchantOrderNo != record.MerchantOrderNo || req.ProductCode != record.ProductCode ||
					req.CollectionMode != record.CollectionMode || req.DeliveryMode != record.DeliveryMode || req.Quantity != 1 {
					return quefadomain.ErrInvalidOrderSnapshot
				}
				record.CreateDispatched, record.UpdatedAt = true, now
				record.NextPollAt = computeNextPoll(now, quefacontract.PollHints{}, cfgSnap.Config.PollInterval())
				return tx.SaveOrder(record)
			}
		} else {
			req = quefacontract.CreateOrderRequest{
				MerchantOrderNo: record.MerchantOrderNo,
				ProductCode:     record.ProductCode,
				Quantity:        1,
				SaleAmount:      frozenAmount.StringFixed(2),
				CollectionMode:  record.CollectionMode,
				DeliveryMode:    record.DeliveryMode,
			}
			_ = returnURL
			rawReq, err := json.Marshal(req)
			if err != nil {
				return err
			}
			idemKey = "quefa-order-" + record.MerchantOrderNo
			record.SaleAmount = money.FromDecimal(frozenAmount)
			record.IdempotencyKey = idemKey
			record.CreateRequestSnapshot = string(rawReq)
			record.CreateDispatched = true
			if record.FirstDispatchAt == nil {
				record.FirstDispatchAt = &now
			}
			record.UpdatedAt = now
			if err := tx.SaveOrder(record); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if existingOut != nil {
		return existingOut, nil
	}

	// Outbound HTTP strictly outside transaction.
	snap, createErr := cfgSnap.Gateway.CreateOrder(ctx, req, idemKey)
	if createErr != nil {
		// On timeout / 409 idempotency_in_progress / retryable error, look up original order by merchant_order_no first.
		if quefacontract.IsAPIErrorCategory(createErr, "network_error") ||
			quefacontract.IsAPIErrorCategory(createErr, "idempotency_in_progress") ||
			quefacontract.IsAPIErrorCategory(createErr, "upstream_error") {
			snap, createErr = recoverCreation(ctx, cfgSnap.Gateway, req.MerchantOrderNo, createErr)
		}
	}
	if createErr != nil {
		// Schedule async recovery poll because CreateDispatched is already persisted.
		if record, err := s.store.GetOrderByOrderID(ctx, childOrderID); err == nil && record != nil {
			s.handlePollError(ctx, record, createErr, cfgSnap.Config)
		}
		return nil, createErr
	}
	if snap == nil {
		return nil, quefadomain.ErrInvalidOrderSnapshot
	}
	if groupPayment && (snap.OrderID == "" || snap.MerchantOrderNo != req.MerchantOrderNo ||
		snap.ProductCode != req.ProductCode || snap.PaymentStatus != "pending" || snap.ExpiresAt == nil ||
		!snap.ExpiresAt.After(s.now()) || !validRetailOrder(snap, onlineAmount)) {
		s.schedulePollAfter(ctx, childOrderID, cfgSnap.Config.PollInterval())
		return nil, quefadomain.ErrInvalidOrderSnapshot
	}

	// Prefer official white-label direct payment code (POST /v1/orders/{id}/payment-code) when the
	// order's default qr_payload is absent or points to a non-whitelisted / tibo.ink domain.
	if validatePaymentArtifacts(snap.PayURL, snap.QRCode, cfgSnap.Config.AllowedPayDomains) != nil && strings.TrimSpace(snap.OrderID) != "" {
		if payCode, pcErr := cfgSnap.Gateway.CreateOrderPaymentCode(ctx, snap.OrderID, "quefa-paycode-"+req.MerchantOrderNo); pcErr == nil && payCode != nil {
			if groupPayment && (payCode.MerchantOrderNo != req.MerchantOrderNo || payCode.OrderID != snap.OrderID ||
				payCode.Amount == nil || !payCode.Amount.Equal(onlineAmount) || payCode.Currency != "CNY" ||
				payCode.ExpiresAt == nil || !payCode.ExpiresAt.After(s.now()) || payCode.PaymentStatus != "pending") {
				return nil, quefadomain.ErrInvalidOrderSnapshot
			}
			if strings.TrimSpace(payCode.PaymentCode) != "" {
				snap.QRCode = strings.TrimSpace(payCode.PaymentCode)
				snap.PayURL = ""
			} else if strings.TrimSpace(payCode.QRImageDataURL) != "" {
				snap.QRCode = strings.TrimSpace(payCode.QRImageDataURL)
				snap.PayURL = ""
			}
			if payCode.ExpiresAt != nil {
				snap.PayExpiresAt = payCode.ExpiresAt
			}
		}
	}

	// White-label payment domain validation BEFORE persisting or returning anything to buyer.
	if err := validatePaymentArtifacts(snap.PayURL, snap.QRCode, cfgSnap.Config.AllowedPayDomains); err != nil {
		_ = s.markException(ctx, childOrderID, "payment_domain_blocked", true)
		return nil, err
	}

	if err := s.applyOrderSnapshot(ctx, childOrderID, snap, cfgSnap.Config); err != nil {
		return nil, err
	}
	return &PaymentCreateOutput{
		UpstreamOrderID: snap.OrderID,
		PayURL:          snap.PayURL,
		QRCode:          snap.QRCode,
		ExpiresAt:       snap.PayExpiresAt,
	}, nil
}

// CreateAgentCollectProcurement executes Quefa order creation after shop payment succeeds under agent_collect.
func (s *OrderService) CreateAgentCollectProcurement(ctx context.Context, childOrderID uint) error {
	if s.configSvc != nil {
		s.configSvc.RefreshIfStale(ctx)
	}
	cfgSnap := s.currentConfig()
	if cfgSnap.Gateway == nil || cfgSnap.GatewayConfigInvalid || cfgSnap.LoadError {
		s.schedulePollAfter(ctx, childOrderID, cfgSnap.Config.PollInterval())
		return ErrGatewayNotConfigured
	}

	var req quefacontract.CreateOrderRequest
	var idemKey string
	var alreadyCreated bool
	now := s.now().UTC()

	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByOrderIDForUpdate(childOrderID)
		if err != nil {
			return err
		}
		if record == nil {
			return quefadomain.ErrOrderNotFound
		}
		if record.CollectionMode != quefadomain.CollectionModeAgentCollect {
			return nil
		}
		if record.Stage.IsTerminal() || record.RefundHold {
			alreadyCreated = true
			return nil
		}
		if record.UpstreamOrderID != nil && *record.UpstreamOrderID != "" {
			alreadyCreated = true
			return nil
		}
		if record.IdempotencyKey != "" && record.CreateRequestSnapshot != "" {
			if err := json.Unmarshal([]byte(record.CreateRequestSnapshot), &req); err != nil {
				return err
			}
			idemKey = record.IdempotencyKey
			return nil
		}

		req = quefacontract.CreateOrderRequest{
			MerchantOrderNo: record.MerchantOrderNo,
			ProductCode:     record.ProductCode,
			Quantity:        1,
			SaleAmount:      record.CostFloorAmount.Decimal.Round(2).StringFixed(2),
			CollectionMode:  record.CollectionMode,
			DeliveryMode:    record.DeliveryMode,
		}
		rawReq, err := json.Marshal(req)
		if err != nil {
			return err
		}
		idemKey = "quefa-proc-" + record.MerchantOrderNo
		record.SaleAmount = record.CostFloorAmount
		record.IdempotencyKey = idemKey
		record.CreateRequestSnapshot = string(rawReq)
		record.CreateDispatched = true
		record.UpdatedAt = now
		return tx.SaveOrder(record)
	})
	if err != nil {
		return err
	}
	if alreadyCreated {
		return s.SyncOrder(ctx, childOrderID)
	}

	snap, createErr := cfgSnap.Gateway.CreateOrder(ctx, req, idemKey)
	if createErr != nil {
		if quefacontract.IsAPIErrorCategory(createErr, "insufficient_balance") {
			return s.markProcurementBlocked(ctx, childOrderID, "procurement_insufficient_balance", cfgSnap.Config.PollInterval()*6)
		}
		if quefacontract.IsAPIErrorCategory(createErr, "network_error") ||
			quefacontract.IsAPIErrorCategory(createErr, "idempotency_in_progress") ||
			quefacontract.IsAPIErrorCategory(createErr, "upstream_error") {
			snap, createErr = recoverCreation(ctx, cfgSnap.Gateway, req.MerchantOrderNo, createErr)
		}
	}
	if createErr != nil {
		if record, err := s.store.GetOrderByOrderID(ctx, childOrderID); err == nil && record != nil {
			s.handlePollError(ctx, record, createErr, cfgSnap.Config)
		}
		return createErr
	}
	return s.applyOrderSnapshot(ctx, childOrderID, snap, cfgSnap.Config)
}

// SyncOrder queries the latest Quefa order (and latest redemption if present) outside DB transactions
// and applies monotonic state updates + side-effect hooks.
func (s *OrderService) SyncOrder(ctx context.Context, childOrderID uint) error {
	return s.syncOrder(ctx, childOrderID, scheduledPoll)
}

// RefreshOrder explicitly refreshes an order (including succeeded orders) from upstream so operators
// can pull post-completion price adjustments, refund evidence, and redemption charge details.
func (s *OrderService) RefreshOrder(ctx context.Context, childOrderID uint) error {
	return s.syncOrder(ctx, childOrderID, operatorPoll)
}

// ReconcileLocalRefund repairs a missed post-commit hook without any upstream I/O.
func (s *OrderService) ReconcileLocalRefund(ctx context.Context, childOrderID uint) error {
	record, err := s.store.GetOrderByOrderID(ctx, childOrderID)
	if err != nil {
		return err
	}
	return s.applyLocalRefund(ctx, record)
}

func (s *OrderService) applyLocalRefund(ctx context.Context, record *quefadomain.Order) error {
	hooks := s.getHooks()
	if quefacontract.VerifiedPlatformRefund(record) && hooks.OnPlatformOrderRefunded != nil {
		return hooks.OnPlatformOrderRefunded(ctx, record, record.RefundRef)
	}
	if quefacontract.PendingPlatformRefund(record) && hooks.OnPlatformRefundPending != nil {
		return hooks.OnPlatformRefundPending(ctx, record)
	}
	return nil
}

func (s *OrderService) syncOrder(ctx context.Context, childOrderID uint, source pollSource) error {
	if source == operatorPoll {
		record, err := s.store.GetOrderByOrderID(ctx, childOrderID)
		if err != nil {
			return err
		}
		if quefacontract.VerifiedPlatformRefund(record) || quefacontract.PendingPlatformRefund(record) {
			if err := s.applyLocalRefund(ctx, record); err != nil || record.Stage == quefadomain.StageRefunded {
				return err
			}
		}
	}
	if s.configSvc != nil {
		s.configSvc.RefreshIfStale(ctx)
	}
	cfgSnap := s.currentConfig()
	if cfgSnap.Gateway == nil || cfgSnap.GatewayConfigInvalid || cfgSnap.LoadError {
		return ErrGatewayNotConfigured
	}

	record, err := s.claimPoll(ctx, childOrderID, source)
	if err != nil || record == nil {
		return err
	}
	defer s.releasePoll(ctx, record)

	// If agent_collect procurement never succeeded yet and no upstream order exists, check merchant_order_no or retry create.
	if record.UpstreamOrderID == nil || *record.UpstreamOrderID == "" {
		if !record.CreateDispatched {
			if record.CollectionMode == quefadomain.CollectionModeAgentCollect &&
				(record.Stage == quefadomain.StageWaitingProcurement || record.Stage == quefadomain.StageProcurementBlocked) {
				return s.CreateAgentCollectProcurement(ctx, childOrderID)
			}
			return nil
		}
		snap, lookupErr := cfgSnap.Gateway.LookupOrderByMerchantNo(ctx, record.MerchantOrderNo)
		if lookupErr != nil {
			if quefacontract.IsAPIErrorCategory(lookupErr, "not_found") && !queryRestricted(lookupErr) &&
				record.CollectionMode == quefadomain.CollectionModeAgentCollect {
				return s.CreateAgentCollectProcurement(ctx, childOrderID)
			}
			s.handlePollError(ctx, record, lookupErr, cfgSnap.Config)
			return lookupErr
		}
		lookupRefund := source == operatorPoll && fullRefundStatus(snap) && snap.Hints.PollAfter <= 0 && snap.Hints.RetryAfter <= 0
		if (record.GroupBuy || lookupRefund) && record.CollectionMode == quefadomain.CollectionModePlatformCollect {
			if snap == nil || snap.OrderID == "" || snap.MerchantOrderNo != record.MerchantOrderNo {
				s.handlePollError(ctx, record, quefadomain.ErrInvalidOrderSnapshot, cfgSnap.Config)
				return quefadomain.ErrInvalidOrderSnapshot
			}
			// Search results only locate the original order. They are never proof of payment.
			if orderPollHints(snap).PollStop && source != operatorPoll {
				return s.markException(ctx, childOrderID, "payment_evidence_unverified", true)
			}
			record.UpstreamOrderID = &snap.OrderID
		} else {
			if err := s.applyOrderSnapshot(ctx, childOrderID, snap, cfgSnap.Config); err != nil {
				return err
			}
			record, err = s.store.GetOrderByOrderID(ctx, childOrderID)
			if err != nil || record == nil || record.Stage.IsTerminal() || record.PollStopped || snap != nil && (snap.Hints.PollAfter > 0 || snap.Hints.RetryAfter > 0) {
				return err
			}
		}
	}

	if record.UpstreamOrderID == nil || *record.UpstreamOrderID == "" {
		return nil
	}

	orderSnap, err := cfgSnap.Gateway.GetOrder(ctx, *record.UpstreamOrderID)
	if err != nil {
		s.handlePollError(ctx, record, err, cfgSnap.Config)
		return err
	}
	if orderSnap == nil || orderSnap.OrderID != *record.UpstreamOrderID || orderSnap.MerchantOrderNo != "" && orderSnap.MerchantOrderNo != record.MerchantOrderNo {
		s.handlePollError(ctx, record, quefadomain.ErrInvalidOrderSnapshot, cfgSnap.Config)
		return quefadomain.ErrInvalidOrderSnapshot
	}
	orderSnap.DetailResponse = true
	if quefacontract.PendingPlatformRefund(record) && !fullRefundStatus(orderSnap) {
		// A stale paid/queued lookup must not reactivate fulfillment after a refund.
		return quefadomain.ErrInvalidOrderSnapshot
	}
	if source == operatorPoll && fullRefundStatus(orderSnap) {
		// A manual refresh uses the original order detail alone, even if a
		// webhook or the response also happens to include a refund reference.
		orderSnap.VerifiedRefund = matchesFullPlatformRefund(record, orderSnap)
		orderSnap.RefundRef = ""
	} else if record.CollectionMode == quefadomain.CollectionModePlatformCollect && !record.RefundHold &&
		(orderSnap.PaymentStatus == "refunded" || orderSnap.PaymentStatus == "partially_refunded" || record.PaymentEvidenceIssue == "refund_verify") {
		receipt := strings.TrimSpace(orderSnap.RefundRef)
		if receipt == "" {
			receipt = record.RefundRef
		}
		if gateway, ok := cfgSnap.Gateway.(quefacontract.RefundReader); ok && receipt != "" &&
			orderSnap.Currency == "CNY" && orderSnap.MerchantOrderNo == record.MerchantOrderNo && orderSnap.SaleAmount != nil &&
			orderSnap.SaleAmount.Equal(record.SaleAmount.Decimal) && (orderSnap.CollectionMode == "" || orderSnap.CollectionMode == record.CollectionMode) {
			verified, err := gateway.ReadRefund(ctx, orderSnap.OrderID, receipt)
			if err != nil {
				s.handlePollError(ctx, record, err, cfgSnap.Config, orderPollHints(orderSnap))
				// A receipt lookup failure cannot make a refunded order active again.
				if orderSnap.PaymentStatus == "refunded" && !record.Stage.IsTerminal() {
					if applyErr := s.applyOrderSnapshot(ctx, childOrderID, orderSnap, cfgSnap.Config); applyErr != nil {
						return applyErr
					}
				} else if orderSnap.PaymentStatus == "partially_refunded" || orderSnap.FulfillmentResolution == "refunded" {
					_ = s.markException(ctx, childOrderID, "refund_verify", true)
				}
				return err
			}
			if verified != nil && verified.Receipt == receipt && verified.Amount.IsPositive() && !verified.Amount.GreaterThan(record.SaleAmount.Decimal) {
				orderSnap.RefundEvidence = verified
				orderSnap.RefundRef = receipt
				orderSnap.VerifiedRefund = quefacontract.ValidRefundReceipt(receipt) && verified.Kind == "full" &&
					verified.Amount.Equal(record.SaleAmount.Decimal) && orderSnap.PaymentStatus == "refunded" &&
					matchesFullPlatformRefund(record, orderSnap)
			}
		}
	}
	if err := s.applyOrderSnapshot(ctx, childOrderID, orderSnap, cfgSnap.Config); err != nil {
		return err
	}
	current, err := s.store.GetOrderByOrderID(ctx, childOrderID)
	if err != nil || current == nil {
		return err
	}
	if orderPollHints(orderSnap).PollStop || current.RefundHold ||
		(current.PollStopped || current.Stage.IsTerminal()) && !(source == operatorPoll && current.Stage == quefadomain.StageSucceeded) {
		return nil
	}

	// Follow latest_redemption_id to retrieve detailed progress, retry_allowed, recovery_action, and actual charge info.
	redemptionID := strings.TrimSpace(orderSnap.LatestRedemptionID)
	if redemptionID == "" {
		redemptionID = strings.TrimSpace(record.LatestRedemptionID)
	}
	if redemptionID != "" {
		redSnap, rErr := cfgSnap.Gateway.GetRedemption(ctx, redemptionID)
		if rErr != nil {
			s.handlePollError(ctx, current, rErr, cfgSnap.Config, orderPollHints(orderSnap))
			return rErr
		}
		if redSnap == nil {
			return nil
		}
		redSnap.Hints = mergePollHints(orderPollHints(orderSnap), redSnap.Hints)
		if nextID := strings.TrimSpace(redSnap.LatestRedemptionID); nextID != "" && nextID != redemptionID &&
			!redSnap.Hints.PollStop && !redemptionRefunded(redSnap) {
			newer, nErr := cfgSnap.Gateway.GetRedemption(ctx, nextID)
			if nErr != nil {
				s.handlePollError(ctx, current, nErr, cfgSnap.Config, redSnap.Hints)
				return nErr
			}
			if newer == nil {
				return nil
			}
			newer.Hints = mergePollHints(redSnap.Hints, newer.Hints)
			redSnap = newer
		}
		return s.applyRedemptionSnapshot(ctx, childOrderID, redSnap, cfgSnap.Config)
	}
	return nil
}

// OpenFulfillmentEntry validates eligibility and returns the hosted fulfillment_url for an authorized buyer.
func (s *OrderService) OpenFulfillmentEntry(ctx context.Context, parentOrderID uint) (*quefacontract.FulfillmentEntryResult, error) {
	record, err := s.store.GetOrderByParentOrderID(ctx, parentOrderID)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, quefadomain.ErrOrderNotFound
	}
	if record.RefundHold || record.RecoveryAction == "refund" || !record.Stage.CanOpenFulfillmentEntry() {
		return nil, quefadomain.ErrFulfillmentNotAllowed
	}

	// Refresh from upstream when fulfillment_url is missing or resubmit was newly enabled.
	if strings.TrimSpace(record.FulfillmentURL) == "" || record.Stage == quefadomain.StageResubmitRequired {
		_ = s.SyncOrder(ctx, record.OrderID)
		record, err = s.store.GetOrderByParentOrderID(ctx, parentOrderID)
		if err != nil {
			return nil, err
		}
		if record == nil {
			return nil, quefadomain.ErrOrderNotFound
		}
		if record.RefundHold || record.RecoveryAction == "refund" || !record.Stage.CanOpenFulfillmentEntry() {
			return nil, quefadomain.ErrFulfillmentNotAllowed
		}
	}

	if err := quefadomain.ValidateFulfillmentURL(record.FulfillmentURL); err != nil {
		return nil, quefadomain.ErrFulfillmentNotAllowed
	}
	return &quefacontract.FulfillmentEntryResult{
		FulfillmentURL: record.FulfillmentURL,
		Stage:          string(record.Stage),
	}, nil
}

const maxQuefaCredentialBytes = 256 * 1024

// SubmitRedemption submits or retries buyer-supplied credentials in-page via POST /v1/redemptions.
// Credentials are never persisted or logged, outbound HTTP runs strictly outside DB transactions,
// and unknown/timeout failures keep the order in recharging state to avoid duplicate blind retries.
func (s *OrderService) SubmitRedemption(ctx context.Context, parentOrderID uint, input quefacontract.SubmitRedemptionInput) (*quefacontract.BuyerStatus, error) {
	if !input.CustomerConfirmedEmail {
		return nil, &quefacontract.RedemptionRejectedError{Code: "confirmation_required"}
	}
	mode := strings.ToLower(strings.TrimSpace(input.CredentialMode))
	if mode == "" {
		mode = "session"
	}
	var cred quefacontract.RedemptionCredential
	switch mode {
	case "session", "session_json":
		raw := strings.TrimSpace(input.Session)
		if raw == "" || len(raw) > maxQuefaCredentialBytes {
			return nil, &quefacontract.RedemptionRejectedError{Code: "credential_invalid"}
		}
		cred = quefacontract.RedemptionCredential{Mode: mode, Session: raw}
	case "access_token":
		raw := strings.TrimSpace(input.AccessToken)
		if raw == "" {
			raw = strings.TrimSpace(input.Session)
		}
		if raw == "" || len(raw) > maxQuefaCredentialBytes {
			return nil, &quefacontract.RedemptionRejectedError{Code: "credential_invalid"}
		}
		cred = quefacontract.RedemptionCredential{Mode: "access_token", AccessToken: raw}
	default:
		return nil, &quefacontract.RedemptionRejectedError{Code: "credential_mode_invalid"}
	}

	if s.configSvc != nil {
		s.configSvc.RefreshIfStale(ctx)
	}
	cfgSnap := s.currentConfig()
	if cfgSnap.Gateway == nil || cfgSnap.GatewayConfigInvalid || cfgSnap.LoadError {
		return nil, ErrGatewayNotConfigured
	}

	var (
		childOrderID     uint
		upstreamOrderID  string
		idemKey          string
		previous         quefadomain.Order
		claimedAttemptNo int
	)
	now := s.now().UTC()

	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByParentOrderIDForUpdate(parentOrderID)
		if err != nil {
			return err
		}
		if record == nil {
			return quefadomain.ErrOrderNotFound
		}
		if !record.CanSubmitRedemption() {
			return quefacontract.ErrRedemptionNotAllowed
		}
		childOrderID = record.OrderID
		upstreamOrderID = strings.TrimSpace(*record.UpstreamOrderID)
		previous = *record
		// The locked row version advances even on a pre-acceptance rejection.
		// Keep this submission key independent of Quefa's accepted attempt number.
		idemKey = fmt.Sprintf("quefa-redeem-%s-v%d", record.MerchantOrderNo, record.Version)
		claimedAttemptNo = record.AttemptNo + 1
		record.AttemptNo = claimedAttemptNo
		record.ProgressVersion, record.ProgressUpdatedAt = 0, &now
		record.Stage = quefadomain.StageRecharging
		record.RetryAllowed = false
		record.NextAction = "wait"
		record.ProgressStage = "queued"
		record.ProgressMessage = ""
		record.FailureCode = ""
		record.ErrorCategory = ""
		record.PollStopped = false
		nextPoll := now.Add(cfgSnap.Config.PollInterval())
		record.NextPollAt = &nextPoll
		record.UpdatedAt = now
		return tx.SaveOrder(record)
	})
	if err != nil {
		return nil, err
	}

	req := quefacontract.CreateRedemptionRequest{
		Mode:                   quefadomain.DeliveryModeAutoRecharge,
		OrderID:                upstreamOrderID,
		Credential:             cred,
		CustomerConfirmedEmail: true,
	}

	redSnap, submitErr := cfgSnap.Gateway.CreateRedemption(ctx, req, idemKey)
	if submitErr != nil {
		var apiErr *quefacontract.APIError
		if errors.As(submitErr, &apiErr) && (apiErr.StatusCode == http.StatusBadRequest || apiErr.StatusCode == http.StatusUnprocessableEntity) {
			// Explicit pre-acceptance validation rejection: keep buyer on form without leaving order stuck in recharging.
			_ = s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
				record, txErr := tx.GetOrderByOrderIDForUpdate(childOrderID)
				if txErr != nil || record == nil || record.Stage != quefadomain.StageRecharging || record.RefundHold ||
					record.RecoveryAction == "refund" || record.AttemptNo != claimedAttemptNo {
					return txErr
				}
				record.Stage, record.AttemptNo = previous.Stage, previous.AttemptNo
				record.RetryAllowed, record.NextAction = previous.RetryAllowed, previous.NextAction
				record.PollStopped, record.NextPollAt = previous.PollStopped, previous.NextPollAt
				record.ProgressVersion, record.ProgressUpdatedAt = previous.ProgressVersion, previous.ProgressUpdatedAt
				record.ProgressStage, record.ErrorCategory = previous.ProgressStage, previous.ErrorCategory
				if apiErr.Hints.PollStop {
					stopPolling(record)
				}
				if apiErr.Code != "" {
					record.FailureCode = apiErr.Code
				} else {
					record.FailureCode = previous.FailureCode
				}
				if apiErr.Message != "" {
					record.ProgressMessage = apiErr.Message
				} else {
					record.ProgressMessage = previous.ProgressMessage
				}
				record.UpdatedAt = s.now().UTC()
				return tx.SaveOrder(record)
			})
			return nil, &quefacontract.RedemptionRejectedError{
				Code:    apiErr.Code,
				Message: sanitizeBuyerMessage(apiErr.Message, s.upstreamHostname()),
			}
		}
		// Unknown / timeout / 5xx / 409 error: keep recharging stage and poll upstream; never allow blind retry.
		if record, err := s.store.GetOrderByOrderID(ctx, childOrderID); err == nil && record != nil {
			s.handlePollError(ctx, record, submitErr, cfgSnap.Config)
		}
		return nil, submitErr
	}

	if redSnap != nil {
		if redSnap.AttemptNo == 0 {
			redSnap.AttemptNo = claimedAttemptNo
		}
		if err := s.applyRedemptionSnapshot(ctx, childOrderID, redSnap, cfgSnap.Config); err != nil {
			return nil, err
		}
		// A successful write permits a single adjustment lookup, unless explicitly stopped.
		if !redSnap.Hints.PollStop && !redemptionRefunded(redSnap) && redSnap.Hints.RetryAfter == 0 && redSnap.Hints.PollAfter == 0 &&
			(strings.EqualFold(redSnap.Status, "succeeded") || strings.EqualFold(redSnap.Status, "completed")) {
			if freshOrder, fErr := cfgSnap.Gateway.GetOrder(ctx, upstreamOrderID); fErr == nil && freshOrder != nil && freshOrder.OrderID == upstreamOrderID {
				freshOrder.DetailResponse = true
				_ = s.applyOrderSnapshot(ctx, childOrderID, freshOrder, cfgSnap.Config)
			} else if fErr != nil {
				if record, err := s.store.GetOrderByOrderID(ctx, childOrderID); err == nil && record != nil {
					s.handlePollError(ctx, record, fErr, cfgSnap.Config)
				}
			}
		}
	}
	return s.GetBuyerStatusByParentOrder(ctx, parentOrderID)
}

// RecordWebhookEvent persists event_id deduplication and resolves the local child order ID for async sync.
func (s *OrderService) RecordWebhookEvent(ctx context.Context, env quefacontract.WebhookEnvelope) (duplicate bool, childOrderID uint, err error) {
	now := s.now().UTC()
	eventType := strings.ToLower(strings.TrimSpace(env.EffectiveType()))
	var checkAt *time.Time
	err = s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		inserted, txErr := tx.InsertWebhookEventIfAbsent(&quefadomain.WebhookEvent{
			EventID:         strings.TrimSpace(env.EventID),
			EventType:       eventType,
			UpstreamOrderID: strings.TrimSpace(env.OrderID),
			MerchantOrderNo: strings.TrimSpace(env.MerchantOrderNo),
			Status:          quefadomain.WebhookStatusReceived,
			ReceivedAt:      now,
		})
		if txErr != nil {
			return txErr
		}
		if !inserted {
			duplicate = true
			return nil
		}

		var order *quefadomain.Order
		if strings.TrimSpace(env.OrderID) != "" {
			order, txErr = tx.GetOrderByUpstreamIDForUpdate(env.OrderID)
			if txErr != nil {
				return txErr
			}
		}
		if order == nil && strings.TrimSpace(env.MerchantOrderNo) != "" {
			order, txErr = tx.GetOrderByMerchantNoForUpdate(env.MerchantOrderNo)
			if txErr != nil {
				return txErr
			}
		}
		if order != nil {
			childOrderID = order.OrderID
			refundEvent := eventType == "refund.succeeded" && strings.TrimSpace(env.RefundRef) != "" &&
				order.UpstreamOrderID != nil && *order.UpstreamOrderID == env.OrderID &&
				(order.RefundRef != strings.TrimSpace(env.RefundRef) || order.PaymentEvidenceIssue == "refund_verify")
			// A signed callback is a lookup hint, not proof of a full refund.
			if refundEvent && (!order.Stage.IsTerminal() || order.Stage == quefadomain.StageSucceeded) {
				if order.CollectionMode == quefadomain.CollectionModePlatformCollect {
					order.RefundRef = strings.TrimSpace(env.RefundRef)
					if order.PaymentEvidenceIssue != "ordinary_refund" {
						order.PaymentEvidenceIssue = "refund_verify"
					}
					if !order.Stage.IsTerminal() {
						order.RecoveryAction = "refund"
					}
				} else if order.Stage == quefadomain.StageSucceeded {
					order.RefundRef = strings.TrimSpace(env.RefundRef)
					order.PriceAdjustmentSyncedAt = nil
					order.UpdatedAt = now
				}
			}
			// Record procurement.refunded strictly for procurement reconciliation, never buyer refund.
			if eventType == "procurement.refunded" && strings.TrimSpace(env.RefundRef) != "" {
				order.ProcurementRefundRef = strings.TrimSpace(env.RefundRef)
				order.UpdatedAt = now
			}
			// Never re-open the regular timer for a late event. A new refund
			// receipt may still need verifying after successful fulfillment.
			check := !order.Stage.IsTerminal() && !order.PollStopped && order.Stage != quefadomain.StageResubmitRequired
			switch eventType {
			case "webhook.test":
				return nil
			case "refund.succeeded":
				check = refundEvent && (!order.Stage.IsTerminal() || order.Stage == quefadomain.StageSucceeded)
			case "order.paid", "order.closed", "order.expired":
				check = order.Stage == quefadomain.StageWaitingPayment
			case "fulfillment.failed", "fulfillment.cancelled":
				check = order.Stage == quefadomain.StageRecharging
			case "fulfillment.succeeded", "procurement.refunded":
				check = !order.Stage.IsTerminal()
			}
			if check && !order.RefundHold && (order.CreateDispatched || order.UpstreamOrderID != nil) {
				due := now
				if order.PollRetryAt != nil && order.PollRetryAt.After(due) {
					due = *order.PollRetryAt
				}
				order.WebhookSyncAt, checkAt = &due, &due
			}
			if checkAt != nil || refundEvent || eventType == "procurement.refunded" {
				return tx.SaveOrder(order)
			}
		}
		return nil
	})
	if err != nil || duplicate {
		return duplicate, 0, err
	}

	if eventType == "webhook.test" {
		doneAt := s.now().UTC()
		_ = s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
			return tx.UpdateWebhookEventStatus(env.EventID, quefadomain.WebhookStatusProcessed, "test_ok", &doneAt)
		})
		return false, 0, nil
	}

	if childOrderID > 0 && checkAt != nil {
		hooks := s.getHooks()
		if hooks.EnqueueSync != nil {
			_ = hooks.EnqueueSync(ctx, childOrderID, checkAt.Sub(now))
		}
	}
	return false, childOrderID, nil
}

// PendingPaymentWindow is a read-only display hint. It never changes the shop expiry or checks the gateway.
func (s *OrderService) PendingPaymentWindow(ctx context.Context, parentOrderID uint, shopExpiresAt *time.Time) (bool, *time.Time, error) {
	record, err := s.store.GetOrderByParentOrderID(ctx, parentOrderID)
	if err != nil || !record.HasDispatchedCollection() {
		return false, nil, err
	}
	var deadline *time.Time
	// The shop order can remain pending briefly after the gateway has finished.
	// Never offer its payment link again while waiting for the local transition.
	if record.Stage.IsTerminal() && !record.UpdatedAt.IsZero() {
		deadline = &record.UpdatedAt
	}
	for _, candidate := range []*time.Time{shopExpiresAt, record.UpstreamExpiresAt, record.PayExpiresAt} {
		if candidate != nil && !candidate.IsZero() && (deadline == nil || candidate.Before(*deadline)) {
			deadline = candidate
		}
	}
	return true, deadline, nil
}

// DeferLazyExpiry keeps an expired shop order open until upstream closure is confirmed.
// Detail/list reads can only enqueue a due sync, never make a synchronous gateway request.
func (s *OrderService) DeferLazyExpiry(ctx context.Context, parentOrderID uint) (bool, error) {
	record, err := s.store.GetOrderByParentOrderID(ctx, parentOrderID)
	if err != nil {
		return true, err
	}
	if !record.HasDispatchedCollection() || record.Stage == quefadomain.StageClosed {
		return false, nil
	}
	if record.Stage.IsTerminal() || record.PollStopped || (record.NextPollAt != nil && record.NextPollAt.After(s.now())) ||
		(!record.CreateDispatched && (record.UpstreamOrderID == nil || *record.UpstreamOrderID == "")) {
		return true, nil
	}
	if enqueue := s.getHooks().EnqueueSync; enqueue != nil {
		return true, enqueue(ctx, record.OrderID, 0)
	}
	return true, nil
}

// EvaluateCancelOrExpire verifies upstream Quefa status before allowing a local platform_collect order to close.
// Because Quefa does not allow partners to actively cancel an order, active/pending or unknown upstream orders
// block immediate local cancellation.
func (s *OrderService) EvaluateCancelOrExpire(ctx context.Context, parentOrderID uint) (CancelEvaluation, error) {
	record, err := s.store.GetOrderByParentOrderID(ctx, parentOrderID)
	if err != nil {
		return CancelEvaluation{}, err
	}
	if record == nil {
		return CancelEvaluation{CanClose: true}, nil
	}
	if record.CollectionMode != quefadomain.CollectionModePlatformCollect {
		// In agent_collect, upstream order is only created AFTER local payment succeeds.
		return CancelEvaluation{CanClose: true}, nil
	}
	if !record.CreateDispatched && (record.UpstreamOrderID == nil || *record.UpstreamOrderID == "") {
		if record.GroupBuy && record.FirstDispatchAt != nil {
			return CancelEvaluation{Reason: "dispatch_pending"}, quefadomain.ErrCancelBlockedByActive
		}
		return CancelEvaluation{CanClose: true}, nil
	}
	if record.Stage == quefadomain.StageClosed {
		return CancelEvaluation{CanClose: true}, nil
	}
	record, err = s.claimPoll(ctx, record.OrderID, cancellationPoll)
	if err != nil || record == nil {
		return CancelEvaluation{Reason: "await_confirmation"}, quefadomain.ErrCancelBlockedByActive
	}
	defer s.releasePoll(ctx, record)

	if s.configSvc != nil {
		s.configSvc.RefreshIfStale(ctx)
	}
	cfgSnap := s.currentConfig()
	if cfgSnap.Gateway == nil {
		s.schedulePollAfter(ctx, record.OrderID, cfgSnap.Config.PollInterval())
		return CancelEvaluation{CanClose: false, Reason: "gateway_unavailable"}, quefadomain.ErrCancelBlockedByActive
	}

	var snap *quefacontract.OrderSnapshot
	if record.UpstreamOrderID != nil && *record.UpstreamOrderID != "" {
		snap, err = cfgSnap.Gateway.GetOrder(ctx, *record.UpstreamOrderID)
	} else {
		snap, err = cfgSnap.Gateway.LookupOrderByMerchantNo(ctx, record.MerchantOrderNo)
		if !record.GroupBuy && quefacontract.IsAPIErrorCategory(err, "not_found") && !queryRestricted(err) {
			// Confirmed upstream never created the order.
			return CancelEvaluation{CanClose: true, Reason: "upstream_not_found"}, nil
		}
	}
	if err != nil || snap == nil {
		s.handlePollError(ctx, record, err, cfgSnap.Config)
		return CancelEvaluation{CanClose: false, Reason: "upstream_unknown"}, quefadomain.ErrCancelBlockedByActive
	}

	if record.GroupBuy && (record.UpstreamOrderID == nil || *record.UpstreamOrderID == "") {
		if orderPollHints(snap).PollStop {
			_ = s.markException(ctx, record.OrderID, "payment_evidence_unverified", true)
			return CancelEvaluation{Reason: "await_confirmation"}, quefadomain.ErrCancelBlockedByActive
		}
		if snap.MerchantOrderNo != record.MerchantOrderNo || snap.OrderID == "" {
			return CancelEvaluation{Reason: "order_identity_unknown"}, quefadomain.ErrCancelBlockedByActive
		}
		originalID := snap.OrderID
		snap, err = cfgSnap.Gateway.GetOrder(ctx, originalID)
		if err != nil || snap == nil || snap.OrderID != originalID {
			s.handlePollError(ctx, record, err, cfgSnap.Config)
			return CancelEvaluation{Reason: "upstream_unknown"}, quefadomain.ErrCancelBlockedByActive
		}
		snap.DetailResponse = true
	} else if record.UpstreamOrderID != nil && *record.UpstreamOrderID != "" {
		if *record.UpstreamOrderID != snap.OrderID {
			return CancelEvaluation{Reason: "order_identity_unknown"}, quefadomain.ErrCancelBlockedByActive
		}
		snap.DetailResponse = true
	}
	if err := s.applyOrderSnapshot(ctx, record.OrderID, snap, cfgSnap.Config); err != nil {
		return CancelEvaluation{Reason: "upstream_unknown"}, quefadomain.ErrCancelBlockedByActive
	}
	status := strings.ToLower(strings.TrimSpace(snap.Status))
	if status == "expired" || status == "closed" {
		if record.GroupBuy {
			current, err := s.store.GetOrderByOrderID(ctx, record.OrderID)
			if err != nil || current == nil || current.Stage != quefadomain.StageClosed {
				return CancelEvaluation{Reason: "await_confirmation"}, quefadomain.ErrCancelBlockedByActive
			}
		}
		return CancelEvaluation{CanClose: true, Reason: status, UpstreamID: snap.OrderID}, nil
	}
	return CancelEvaluation{CanClose: false, Reason: status, UpstreamID: snap.OrderID}, quefadomain.ErrCancelBlockedByActive
}

// MarkManualReview records an operator review note / transitions non-terminal anomalous orders to manual_review.
func (s *OrderService) MarkManualReview(ctx context.Context, parentOrderID uint, remark string) (*quefacontract.AdminOrderStatus, error) {
	now := s.now().UTC()
	var updated *quefadomain.Order
	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByParentOrderIDForUpdate(parentOrderID)
		if err != nil {
			return err
		}
		if record == nil {
			return quefadomain.ErrOrderNotFound
		}
		record.ReviewRemark = strings.TrimSpace(remark)
		if !record.Stage.IsTerminal() && record.Stage != quefadomain.StageManualReview {
			record.Stage = quefadomain.StageManualReview
		}
		record.UpdatedAt = now
		if err := tx.SaveOrder(record); err != nil {
			return err
		}
		updated = record
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toAdminStatus(updated), nil
}

// MarkAgentCollectRefunded records shop-side refund completion for an agent_collect order after confirming
// upstream will not fulfill.
func (s *OrderService) MarkAgentCollectRefunded(ctx context.Context, parentOrderID uint, refundRef string) error {
	now := s.now().UTC()
	return s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByParentOrderIDForUpdate(parentOrderID)
		if err != nil || record == nil {
			return err
		}
		if record.RefundHold || record.Stage == quefadomain.StageSucceeded {
			return quefadomain.ErrConflict
		}
		record.Stage = quefadomain.StageRefunded
		record.RetryAllowed = false
		record.PollStopped = true
		record.NextPollAt = nil
		if strings.TrimSpace(refundRef) != "" {
			record.RefundRef = strings.TrimSpace(refundRef)
		}
		record.UpdatedAt = now
		return tx.SaveOrder(record)
	})
}

// CanRefundAgentCollect reports whether an agent_collect Quefa order is safe for shop-side refund.
func (s *OrderService) CanRefundAgentCollect(ctx context.Context, parentOrderID uint) (bool, error) {
	record, err := s.store.GetOrderByParentOrderID(ctx, parentOrderID)
	if err != nil || record == nil {
		return false, err
	}
	if record.RefundHold || record.Stage == quefadomain.StageSucceeded || record.Stage == quefadomain.StageRecharging {
		return false, nil
	}
	if record.CollectionMode == quefadomain.CollectionModePlatformCollect {
		return false, nil
	}
	return record.Stage == quefadomain.StageProcurementBlocked ||
		record.Stage == quefadomain.StageManualReview ||
		record.Stage == quefadomain.StageRefunding ||
		record.Stage == quefadomain.StageClosed ||
		record.Stage == quefadomain.StageResubmitRequired, nil
}

func validRetailOrder(snap *quefacontract.OrderSnapshot, sale decimal.Decimal) bool {
	return snap != nil && !snap.InvalidEvidence && snap.Currency == "CNY" && snap.Purpose == "subscription" &&
		snap.Quantity == 1 && snap.CollectionMode == quefadomain.CollectionModePlatformCollect &&
		(snap.PaymentScope == "" || snap.PaymentScope == "retail") && snap.SaleAmount != nil && sale.IsPositive() &&
		snap.SaleAmount.Equal(sale) && (snap.PaidAmount == nil || snap.PaidAmount.Equal(sale))
}

// The payment state is authoritative. Older order details with only a
// lifecycle status must additionally report the full refunded amount.
func fullRefundStatus(snap *quefacontract.OrderSnapshot) bool {
	return snap != nil && (snap.PaymentStatus == "refunded" ||
		snap.PaymentStatus == "" && snap.Status == "refunded" && snap.RefundedAmount != nil &&
			snap.SaleAmount != nil && snap.RefundedAmount.Equal(*snap.SaleAmount))
}

// Confirm the retail portion against the frozen sale, not the shop total
// (which may include wallet funds). Fulfillment text and poll_stop are not proof.
func matchesFullPlatformRefund(r *quefadomain.Order, snap *quefacontract.OrderSnapshot) bool {
	return fullRefundStatus(snap) && snap.DetailResponse && !snap.InvalidRefundEvidence &&
		r.CollectionMode == quefadomain.CollectionModePlatformCollect && !r.RefundHold && r.CompletedAt == nil &&
		r.UpstreamOrderID != nil && *r.UpstreamOrderID != "" && snap.OrderID == *r.UpstreamOrderID &&
		r.MerchantOrderNo != "" && snap.MerchantOrderNo == r.MerchantOrderNo &&
		(snap.ProductCode == "" || snap.ProductCode == r.ProductCode) &&
		(snap.CollectionMode == "" || snap.CollectionMode == r.CollectionMode) &&
		(snap.PaymentScope == "" || snap.PaymentScope == "retail") &&
		r.SettlementCurrency == "CNY" && snap.Currency == r.SettlementCurrency &&
		r.SaleAmount.IsPositive() && snap.SaleAmount != nil && snap.SaleAmount.Equal(r.SaleAmount.Decimal) &&
		(snap.PaidAmount == nil || snap.PaidAmount.Equal(r.SaleAmount.Decimal)) &&
		(snap.RefundedAmount == nil || snap.RefundedAmount.Equal(r.SaleAmount.Decimal)) &&
		(snap.PriceAdjustmentAmount == nil || snap.PriceAdjustmentAmount.IsZero()) &&
		(r.PriceAdjustmentAmount == nil || r.PriceAdjustmentAmount.IsZero()) &&
		(r.UpstreamRefundType == "" || r.UpstreamRefundType == "full") &&
		(r.UpstreamRefundAmount == nil || r.UpstreamRefundAmount.Equal(r.SaleAmount.Decimal)) &&
		snap.FulfillmentStatus != "succeeded" && snap.FulfillmentStatus != "completed"
}

// recordPaymentEvidence stores only allowlisted fields. Neither a search result nor a
// checkout response can certify a payment. The local callback time is never a paid_at.
func recordPaymentEvidence(r *quefadomain.Order, snap *quefacontract.OrderSnapshot, now time.Time) bool {
	if r.CollectionMode != quefadomain.CollectionModePlatformCollect {
		return true
	}
	if r.PaymentEvidenceIssue == "ordinary_refund" {
		return false
	}
	valid := validRetailOrder(snap, r.SaleAmount.Decimal) && r.SettlementCurrency == "CNY" &&
		snap.OrderID != "" && (r.UpstreamOrderID == nil || *r.UpstreamOrderID == snap.OrderID) &&
		snap.MerchantOrderNo == r.MerchantOrderNo && snap.ProductCode == r.ProductCode
	if !valid {
		r.PaymentEvidenceIssue = "order_mismatch"
		return false
	}
	if snap.ExpiresAt != nil && r.UpstreamExpiresAt == nil {
		r.UpstreamExpiresAt = snap.ExpiresAt
	}
	if snap.PaymentStatus == "pending" {
		if r.PaymentVerifiedAt != nil {
			return false
		}
		r.PaymentEvidenceIssue = ""
		return true
	}
	if !snap.DetailResponse {
		r.PaymentEvidenceIssue = "detail_required"
		return false
	}
	verifiedAdjustment := false
	if proof := snap.RefundEvidence; proof != nil && (r.RefundRef == "" || proof.Receipt == r.RefundRef) {
		value := money.FromDecimal(proof.Amount)
		r.UpstreamRefundType, r.UpstreamRefundAmount = proof.Kind, &value
		r.RefundRef = proof.Receipt
		switch proof.Kind {
		case "price_adjustment":
			if snap.PriceAdjustmentAmount == nil || !snap.PriceAdjustmentAmount.Equal(proof.Amount) ||
				snap.RefundedAmount != nil && !snap.RefundedAmount.IsZero() && !snap.RefundedAmount.Equal(proof.Amount) ||
				(snap.PaymentStatus != "paid" && snap.PaymentStatus != "partially_refunded") {
				r.PaymentEvidenceIssue = "refund_verify"
				return false
			}
			// Preserve the sale and original commission basis for a verified pure adjustment.
			verifiedAdjustment = true
			r.PaymentEvidenceIssue = ""
		case "full", "partial":
			r.PaymentEvidenceIssue = "ordinary_refund"
			return false
		}
	} else if r.PaymentEvidenceIssue == "refund_verify" {
		return false
	}
	if snap.PaymentStatus == "expired" || snap.PaymentStatus == "closed" {
		if r.PaymentVerifiedAt != nil || r.UpstreamPaidAt != nil || snap.PaidAt != nil {
			r.PaymentEvidenceIssue = "paid_close_conflict"
			return false
		}
		r.PaymentEvidenceIssue = ""
		return true
	}
	if (snap.PaymentStatus != "paid" && !verifiedAdjustment) || snap.RefundedAmount != nil && snap.RefundedAmount.IsPositive() &&
		!(r.UpstreamRefundType == "price_adjustment" && r.UpstreamRefundAmount != nil && r.UpstreamRefundAmount.Equal(*snap.RefundedAmount)) {
		r.PaymentEvidenceIssue = "payment_unverified"
		return false
	}
	if snap.PaidAt != nil && r.UpstreamPaidAt != nil && !snap.PaidAt.Equal(*r.UpstreamPaidAt) ||
		snap.ExpiresAt != nil && r.UpstreamExpiresAt != nil && !snap.ExpiresAt.Equal(*r.UpstreamExpiresAt) {
		r.PaymentEvidenceIssue = "payment_time_conflict"
		return false
	}
	if snap.PaidAt != nil {
		r.UpstreamPaidAt = snap.PaidAt
	}
	if r.PaymentVerifiedAt == nil {
		r.PaymentVerifiedAt = &now
	}
	if snap.SupplyAmount == nil || snap.MerchantMargin == nil || snap.SupplyAmount.IsNegative() || r.UpstreamExpiresAt == nil {
		r.PaymentEvidenceIssue = "cost_or_deadline_unknown"
		return true // missing marketing evidence cannot reverse an otherwise verified payment
	}
	supply, margin := money.FromDecimal(*snap.SupplyAmount), money.FromDecimal(*snap.MerchantMargin)
	r.UpstreamSupplyAmount, r.UpstreamMerchantMargin = &supply, &margin
	r.PaymentEvidenceIssue = ""
	return true
}

func syncPriceAdjustmentFields(record *quefadomain.Order, snap *quefacontract.OrderSnapshot, now time.Time) {
	if record == nil || snap == nil {
		return
	}
	if snap.PriceAdjustmentAmount != nil && snap.PriceAdjustmentAmount.IsPositive() {
		amt := money.FromDecimal(snap.PriceAdjustmentAmount.Round(2))
		record.PriceAdjustmentAmount = &amt
		record.PriceAdjustmentSyncedAt = &now
	}
	if proof := snap.RefundEvidence; proof != nil && proof.Amount.IsPositive() {
		val := money.FromDecimal(proof.Amount.Round(2))
		record.UpstreamRefundType = proof.Kind
		record.UpstreamRefundAmount = &val
		if strings.TrimSpace(proof.Receipt) != "" {
			record.RefundRef = strings.TrimSpace(proof.Receipt)
		}
		if proof.Kind == "price_adjustment" {
			record.PriceAdjustmentAmount = &val
			record.PriceAdjustmentSyncedAt = &now
		}
	}
}

func (s *OrderService) applyOrderSnapshot(ctx context.Context, childOrderID uint, snap *quefacontract.OrderSnapshot, cfg RuntimeConfig) error {
	if snap == nil {
		return nil
	}
	now := s.now().UTC()
	var (
		triggerPaid       bool
		triggerSuccess    bool
		triggerRefundSync bool
		triggerClosed     bool
		snapshotCopy      *quefadomain.Order
	)

	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByOrderIDForUpdate(childOrderID)
		if err != nil {
			return err
		}
		if record == nil {
			return quefadomain.ErrOrderNotFound
		}

		status := strings.ToLower(strings.TrimSpace(snap.Status))
		hints := orderPollHints(snap)
		if snap.PaymentStatus == "refunded" || snap.FulfillmentResolution == "refunded" {
			status = "refunded"
		} else if snap.PaymentStatus == "partially_refunded" && snap.RefundEvidence != nil && snap.RefundEvidence.Kind != "price_adjustment" {
			status = "partially_refunded"
		}
		syncPriceAdjustmentFields(record, snap, now)

		if record.Stage == quefadomain.StageSucceeded && record.PaymentEvidenceIssue == "refund_verify" && snap.DetailResponse {
			recordPaymentEvidence(record, snap, now)
			if record.ExceptionCode == "refund_verify" && record.PaymentEvidenceIssue == "" {
				record.ExceptionCode = ""
			}
			record.UpdatedAt = now
			return tx.SaveOrder(record)
		}
		if !record.Stage.IsTerminal() && !recordPaymentEvidence(record, snap, now) && record.GroupBuy &&
			(isPaidOrBeyond(status) || status == "closed" || status == "expired" || status == "pending") {
			if hints.PollStop || pollReviewDue(record, now, cfg) || status == "succeeded" || status == "completed" || status == "closed" || status == "expired" {
				record.Stage, record.ExceptionCode = quefadomain.StageManualReview, "payment_evidence_unverified"
				stopPolling(record)
			} else {
				setPollSchedule(record, now, hints, cfg)
			}
			record.UpdatedAt = now
			return tx.SaveOrder(record)
		}
		if strings.TrimSpace(snap.OrderID) != "" && (record.UpstreamOrderID == nil || *record.UpstreamOrderID == "") {
			id := strings.TrimSpace(snap.OrderID)
			record.UpstreamOrderID = &id
		}
		if strings.TrimSpace(snap.ProcurementRefundRef) != "" {
			record.ProcurementRefundRef = strings.TrimSpace(snap.ProcurementRefundRef)
		}
		if record.Stage.IsTerminal() || record.RefundHold {
			record.UpdatedAt = now
			return tx.SaveOrder(record)
		}
		stale := record.ShouldIgnoreProgress(snap.AttemptNo, snap.ProgressVersion)
		if stale && status != "refunded" && status != "partially_refunded" {
			setPollSchedule(record, now, hints, cfg)
			return tx.SaveOrder(record)
		}

		if strings.TrimSpace(snap.PayURL) != "" && validatePaymentArtifacts(snap.PayURL, "", cfg.AllowedPayDomains) == nil {
			record.PayURL = strings.TrimSpace(snap.PayURL)
		}
		if strings.TrimSpace(snap.QRCode) != "" && validatePaymentArtifacts("", snap.QRCode, cfg.AllowedPayDomains) == nil {
			record.QRCode = strings.TrimSpace(snap.QRCode)
		}
		if snap.PayExpiresAt != nil {
			record.PayExpiresAt = snap.PayExpiresAt
		}
		if strings.TrimSpace(snap.FulfillmentURL) != "" && quefadomain.ValidateFulfillmentURL(snap.FulfillmentURL) == nil {
			record.FulfillmentURL = strings.TrimSpace(snap.FulfillmentURL)
		}
		if strings.TrimSpace(snap.LatestRedemptionID) != "" {
			record.LatestRedemptionID = strings.TrimSpace(snap.LatestRedemptionID)
		}

		if !stale {
			if snap.AttemptNo > 0 {
				record.AttemptNo = snap.AttemptNo
			}
			if snap.ProgressVersion > 0 {
				record.ProgressVersion = snap.ProgressVersion
			}
			if snap.ProgressStage != "" {
				record.ProgressStage = snap.ProgressStage
			}
			if snap.ProgressMessage != "" {
				record.ProgressMessage = snap.ProgressMessage
			}
			if snap.ProgressUpdatedAt != nil {
				record.ProgressUpdatedAt = snap.ProgressUpdatedAt
			}
			record.Paused = snap.FulfillmentPaused
			record.RetryAllowed = snap.RetryAllowed && !snap.FulfillmentPaused
			record.NextAction = snap.NextAction
			record.RecoveryAction = snap.RecoveryAction
		}

		record.UpstreamStatus = status
		if snap.ResultCode != "" {
			record.ResultCode = snap.ResultCode
		}

		// Verify amount & currency for platform_collect before acknowledging paid.
		amountMismatch := false
		if record.CollectionMode == quefadomain.CollectionModePlatformCollect && (isPaidOrBeyond(status) || status == "refunded") {
			if snap.Currency != "" && !strings.EqualFold(snap.Currency, record.SettlementCurrency) {
				amountMismatch = true
			}
			checkAmt := snap.PaidAmount
			if checkAmt == nil {
				checkAmt = snap.SaleAmount
			}
			if checkAmt != nil && !checkAmt.Round(2).Equal(record.SaleAmount.Decimal.Round(2)) {
				amountMismatch = true
			}
		}
		if status == "refunded" && record.CollectionMode == quefadomain.CollectionModePlatformCollect &&
			(snap.RefundedAmount != nil && !snap.RefundedAmount.Equal(record.SaleAmount.Decimal) ||
				snap.SaleAmount != nil && !snap.SaleAmount.Equal(record.SaleAmount.Decimal) ||
				snap.PaymentStatus == "partially_refunded" || snap.PaymentScope != "" && snap.PaymentScope != "retail" ||
				snap.CollectionMode != "" && snap.CollectionMode != record.CollectionMode ||
				snap.ProductCode != "" && snap.ProductCode != record.ProductCode) {
			record.Stage, record.ExceptionCode = quefadomain.StageManualReview, "refund_verify"
			record.RetryAllowed = false
			stopPolling(record)
			record.UpdatedAt = now
			return tx.SaveOrder(record)
		}

		if amountMismatch {
			record.Stage = quefadomain.StageManualReview
			record.ExceptionCode = "payment_amount_or_currency_mismatch"
			record.RetryAllowed = false
			record.PollStopped = true
			record.NextPollAt = nil
			record.UpdatedAt = now
			if err := tx.SaveOrder(record); err != nil {
				return err
			}
			return nil
		}

		prevStage := record.Stage
		switch {
		case snap.VerifiedRefund && status == "refunded" && matchesFullPlatformRefund(record, snap):
			record.Stage = quefadomain.StageRefunded
			record.RetryAllowed = false
			stopPolling(record)
			// Commit enough evidence with the terminal state for local replay
			// if the shop transaction fails after this transaction commits.
			refundAmount := record.SaleAmount
			record.UpstreamRefundType, record.UpstreamRefundAmount = "full", &refundAmount
			record.PaymentEvidenceIssue = "ordinary_refund"
			record.ExceptionCode = ""
			if strings.TrimSpace(snap.RefundRef) != "" {
				record.RefundRef = strings.TrimSpace(snap.RefundRef)
			}
			triggerRefundSync = true
		case status == "partially_refunded":
			record.Stage = quefadomain.StageManualReview
			record.ExceptionCode = "order_partially_refunded"
			record.RetryAllowed = false
			stopPolling(record)
		case status == "refunded" || snap.SyncMark == "cancelled_refunded":
			// An upstream refund blocks fulfillment but cannot by itself credit a buyer.
			record.Stage = quefadomain.StageRefunding
			record.RetryAllowed = false
			stopPolling(record)
			triggerRefundSync = true
		case snap.RecoveryAction == "refund":
			record.Stage = quefadomain.StageRefunding
			record.RetryAllowed = false
			if failedAttempt(status) || status == "succeeded" || status == "completed" || status == "expired" || status == "closed" {
				stopPolling(record)
			}
		case status == "succeeded" || status == "completed":
			record.Stage = quefadomain.StageSucceeded
			record.RetryAllowed = false
			record.PollStopped = true
			record.NextPollAt = nil
			record.CompletedAt = &now
			record.CompletionEmailPending = true
			triggerSuccess = true
			if prevStage == quefadomain.StageWaitingPayment && record.CollectionMode == quefadomain.CollectionModePlatformCollect {
				triggerPaid = true
			}
		case status == "expired" || status == "closed":
			record.Stage = quefadomain.StageClosed
			record.RetryAllowed = false
			record.PollStopped = true
			record.NextPollAt = nil
			if record.CollectionMode == quefadomain.CollectionModePlatformCollect {
				triggerClosed = true
			}
		case status == "running" || status == "queued" || status == "review" || status == "processing":
			record.Stage = quefadomain.StageRecharging
			if prevStage == quefadomain.StageWaitingPayment && record.CollectionMode == quefadomain.CollectionModePlatformCollect {
				triggerPaid = true
			}
		case status == "paid":
			if prevStage == quefadomain.StageWaitingPayment && record.CollectionMode == quefadomain.CollectionModePlatformCollect {
				triggerPaid = true
			}
			if record.Stage != quefadomain.StageResubmitRequired && record.Stage != quefadomain.StageManualReview {
				record.Stage = quefadomain.StageWaitingSubmit
			}
		case failedAttempt(status):
			stopPolling(record)
			if !snap.FulfillmentPaused && snap.RetryAllowed && snap.NextAction == "resubmit" {
				record.Stage = quefadomain.StageResubmitRequired
			} else {
				record.Stage = quefadomain.StageManualReview
				record.RetryAllowed = false
				record.ExceptionCode = "upstream_failed"
			}
		default: // pending or accepted async
			if record.Stage == quefadomain.StageWaitingProcurement || record.Stage == quefadomain.StageProcurementBlocked {
				record.Stage = quefadomain.StageWaitingSubmit
			}
		}
		setPollSchedule(record, now, hints, cfg)

		record.UpdatedAt = now
		if err := tx.SaveOrder(record); err != nil {
			return err
		}
		cp := *record
		snapshotCopy = &cp
		return nil
	})
	if err != nil {
		return err
	}

	// Execute cross-module side-effect hooks strictly OUTSIDE the Quefa store transaction.
	hooks := s.getHooks()
	if triggerPaid && hooks.OnPlatformOrderPaid != nil && snapshotCopy != nil {
		if err := hooks.OnPlatformOrderPaid(ctx, snapshotCopy, snap); err != nil {
			return err
		}
	}
	if triggerSuccess && hooks.OnOrderSucceeded != nil && snapshotCopy != nil {
		if err := hooks.OnOrderSucceeded(ctx, snapshotCopy); err != nil {
			return err
		}
	}
	if triggerRefundSync {
		if err := s.applyLocalRefund(ctx, snapshotCopy); err != nil {
			return err
		}
	}
	if triggerClosed && hooks.OnOrderClosed != nil && snapshotCopy != nil {
		if err := hooks.OnOrderClosed(ctx, snapshotCopy); err != nil {
			return err
		}
	}
	return nil
}

func (s *OrderService) applyRedemptionSnapshot(ctx context.Context, childOrderID uint, red *quefacontract.RedemptionSnapshot, cfg RuntimeConfig) error {
	if red == nil {
		return nil
	}
	now := s.now().UTC()
	var (
		triggerSuccess bool
		snapshotCopy   *quefadomain.Order
	)

	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByOrderIDForUpdate(childOrderID)
		if err != nil || record == nil {
			return err
		}
		if red.ChargeAmountMinor != nil && *red.ChargeAmountMinor >= 0 {
			v := *red.ChargeAmountMinor
			record.ChargeAmountMinor = &v
		}
		if strings.TrimSpace(red.ChargeCurrency) != "" {
			record.ChargeCurrency = strings.ToUpper(strings.TrimSpace(red.ChargeCurrency))
		}
		if strings.TrimSpace(red.CardLastFour) != "" {
			record.CardLastFour = strings.TrimSpace(red.CardLastFour)
		}
		if record.RefundHold || record.Stage.IsTerminal() || !redemptionRefunded(red) && record.ShouldIgnoreProgress(red.AttemptNo, red.ProgressVersion) {
			if red.Hints.PollStop {
				stopPolling(record)
			}
			record.UpdatedAt = now
			return tx.SaveOrder(record)
		}
		if red.RedemptionID != "" {
			record.LatestRedemptionID = red.RedemptionID
		}
		if red.AttemptNo > 0 {
			record.AttemptNo = red.AttemptNo
		}
		if red.ProgressVersion > 0 {
			record.ProgressVersion = red.ProgressVersion
		}
		if red.ProgressStage != "" {
			record.ProgressStage = red.ProgressStage
		}
		if red.ProgressMessage != "" {
			record.ProgressMessage = red.ProgressMessage
		}
		if red.ProgressUpdatedAt != nil {
			record.ProgressUpdatedAt = red.ProgressUpdatedAt
		}
		if red.AccountEmailMasked != "" {
			record.AccountEmailMasked = red.AccountEmailMasked
		}
		if red.ResultCode != "" {
			record.ResultCode = red.ResultCode
		}
		record.Paused = red.Paused
		record.FailureCode = red.FailureCode
		record.ErrorCategory = red.ErrorCategory
		record.RetryAllowed = red.RetryAllowed && !red.Paused
		record.NextAction = red.NextAction
		record.RecoveryAction = red.RecoveryAction
		if strings.TrimSpace(red.FulfillmentURL) != "" && quefadomain.ValidateFulfillmentURL(red.FulfillmentURL) == nil {
			record.FulfillmentURL = strings.TrimSpace(red.FulfillmentURL)
		}

		status := strings.ToLower(strings.TrimSpace(red.Status))
		switch {
		case redemptionRefunded(red) || red.RecoveryAction == "refund":
			record.Stage = quefadomain.StageRefunding
			record.RetryAllowed = false
			if redemptionRefunded(red) || failedAttempt(status) {
				stopPolling(record)
			}
		case status == "succeeded" || status == "completed":
			record.Stage = quefadomain.StageSucceeded
			record.RetryAllowed = false
			record.PollStopped = true
			record.NextPollAt = nil
			record.CompletedAt = &now
			record.CompletionEmailPending = true
			triggerSuccess = true
		case status == "running" || status == "queued" || status == "review" || status == "pending" || status == "processing":
			record.Stage = quefadomain.StageRecharging
		case failedAttempt(status):
			stopPolling(record)
			if !red.Paused && red.RetryAllowed && red.NextAction == "resubmit" {
				record.Stage = quefadomain.StageResubmitRequired
			} else {
				record.Stage = quefadomain.StageManualReview
				record.RetryAllowed = false
				record.ExceptionCode = "redemption_failed"
			}
		}
		setPollSchedule(record, now, red.Hints, cfg)

		record.UpdatedAt = now
		if err := tx.SaveOrder(record); err != nil {
			return err
		}
		cp := *record
		snapshotCopy = &cp
		return nil
	})
	if err != nil {
		return err
	}
	if triggerSuccess && snapshotCopy != nil {
		if hooks := s.getHooks(); hooks.OnOrderSucceeded != nil {
			return hooks.OnOrderSucceeded(ctx, snapshotCopy)
		}
	}
	return nil
}

func (s *OrderService) markProcurementBlocked(ctx context.Context, childOrderID uint, code string, retryAfter time.Duration) error {
	now := s.now().UTC()
	next := now.Add(retryAfter)
	return s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByOrderIDForUpdate(childOrderID)
		if err != nil || record == nil || record.Stage.IsTerminal() {
			return err
		}
		record.Stage = quefadomain.StageProcurementBlocked
		record.ExceptionCode = code
		record.NextPollAt = &next
		record.PollStopped = false
		record.UpdatedAt = now
		return tx.SaveOrder(record)
	})
}

func (s *OrderService) markException(ctx context.Context, childOrderID uint, code string, stopPoll bool) error {
	now := s.now().UTC()
	return s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByOrderIDForUpdate(childOrderID)
		if err != nil || record == nil || record.Stage.IsTerminal() {
			return err
		}
		record.Stage = quefadomain.StageManualReview
		record.ExceptionCode = code
		record.RetryAllowed = false
		record.PollStopped = stopPoll
		if stopPoll {
			record.NextPollAt = nil
		}
		record.UpdatedAt = now
		return tx.SaveOrder(record)
	})
}

func (s *OrderService) schedulePollAfter(ctx context.Context, childOrderID uint, delay time.Duration) {
	if delay < 5*time.Second {
		delay = 5 * time.Second
	}
	now := s.now().UTC()
	next := now.Add(delay)
	_ = s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByOrderIDForUpdate(childOrderID)
		if err != nil || record == nil || record.Stage.IsTerminal() || record.PollStopped {
			return err
		}
		record.NextPollAt = &next
		record.UpdatedAt = now
		return tx.SaveOrder(record)
	})
}

func validatePaymentArtifacts(payURL, qrCode string, allowedDomains []string) error {
	if strings.TrimSpace(payURL) == "" && strings.TrimSpace(qrCode) == "" {
		return quefadomain.ErrPaymentURLInvalid
	}
	if strings.TrimSpace(payURL) != "" {
		if err := quefadomain.ValidatePaymentEntryURL(payURL, allowedDomains); err != nil {
			return err
		}
	}
	if strings.TrimSpace(qrCode) != "" {
		if err := quefadomain.ValidatePaymentQRCode(qrCode, allowedDomains); err != nil {
			return err
		}
	}
	return nil
}

func isPaidOrBeyond(status string) bool {
	switch status {
	case "paid", "running", "queued", "review", "processing", "succeeded", "completed":
		return true
	default:
		return false
	}
}

func (s *OrderService) ReconcileRefund(ctx context.Context, in quefacontract.RefundInput) (quefacontract.RefundResult, error) {
	if s.configSvc != nil {
		s.configSvc.RefreshIfStale(ctx)
	}
	cfg := s.currentConfig()
	gateway, ok := cfg.Gateway.(quefacontract.RefundGateway)
	if !ok || cfg.GatewayConfigInvalid || cfg.LoadError {
		return quefacontract.RefundResult{}, ErrGatewayNotConfigured
	}
	return gateway.ReconcileRefund(ctx, in)
}
