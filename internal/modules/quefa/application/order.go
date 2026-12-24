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
	// OnPlatformOrderRefunded records a verified platform_collect buyer refund (refund.succeeded).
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
			if recovered, lookupErr := cfgSnap.Gateway.LookupOrderByMerchantNo(ctx, req.MerchantOrderNo); lookupErr == nil && recovered != nil {
				snap = recovered
				createErr = nil
			}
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
			if recovered, lookupErr := cfgSnap.Gateway.LookupOrderByMerchantNo(ctx, req.MerchantOrderNo); lookupErr == nil && recovered != nil {
				snap = recovered
				createErr = nil
			}
		}
	}
	if createErr != nil {
		nextDelay := cfgSnap.Config.PollInterval()
		var apiErr *quefacontract.APIError
		if errors.As(createErr, &apiErr) && apiErr.Hints.RetryAfter > nextDelay {
			nextDelay = apiErr.Hints.RetryAfter
		}
		s.schedulePollAfter(ctx, childOrderID, nextDelay)
		return createErr
	}
	return s.applyOrderSnapshot(ctx, childOrderID, snap, cfgSnap.Config)
}

// claimGroupPoll makes timeout workers, webhooks and cancellation checks share
// one read lease per upstream payment. A crashed worker cannot block future polls.
func (s *OrderService) claimGroupPoll(ctx context.Context, childID uint) (bool, error) {
	claimed := false
	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByOrderIDForUpdate(childID)
		if err != nil || record == nil {
			return err
		}
		now := s.now().UTC()
		if record.Stage.IsTerminal() || !record.CreateDispatched || record.PollStopped ||
			record.NextPollAt != nil && record.NextPollAt.After(now) {
			return nil
		}
		retry := now.Add(90 * time.Second)
		record.NextPollAt = &retry
		claimed = true
		return tx.SaveOrder(record)
	})
	return claimed, err
}

// SyncOrder queries the latest Quefa order (and latest redemption if present) outside DB transactions
// and applies monotonic state updates + side-effect hooks.
func (s *OrderService) SyncOrder(ctx context.Context, childOrderID uint) error {
	return s.syncOrder(ctx, childOrderID, false)
}

// RefreshOrder explicitly refreshes an order (including succeeded orders) from upstream so operators
// can pull post-completion price adjustments, refund evidence, and redemption charge details.
func (s *OrderService) RefreshOrder(ctx context.Context, childOrderID uint) error {
	return s.syncOrder(ctx, childOrderID, true)
}

func (s *OrderService) syncOrder(ctx context.Context, childOrderID uint, forceTerminal bool) error {
	if s.configSvc != nil {
		s.configSvc.RefreshIfStale(ctx)
	}
	cfgSnap := s.currentConfig()
	if cfgSnap.Gateway == nil || cfgSnap.GatewayConfigInvalid || cfgSnap.LoadError {
		return ErrGatewayNotConfigured
	}

	record, err := s.store.GetOrderByOrderID(ctx, childOrderID)
	if err != nil {
		return err
	}
	if record == nil {
		return quefadomain.ErrOrderNotFound
	}
	allowSucceededRefresh := record.Stage == quefadomain.StageSucceeded && (forceTerminal || record.PaymentEvidenceIssue == "refund_verify" || (record.RefundRef != "" && record.PriceAdjustmentSyncedAt == nil))
	if record.Stage.IsTerminal() && !allowSucceededRefresh {
		return nil
	}
	if record.GroupBuy && record.CollectionMode == quefadomain.CollectionModePlatformCollect && !record.Stage.IsTerminal() {
		if claimed, err := s.claimGroupPoll(ctx, childOrderID); err != nil || !claimed {
			return err
		}
	}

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
			if quefacontract.IsAPIErrorCategory(lookupErr, "not_found") &&
				record.CollectionMode == quefadomain.CollectionModeAgentCollect {
				return s.CreateAgentCollectProcurement(ctx, childOrderID)
			}
			s.handlePollError(ctx, record, lookupErr, cfgSnap.Config)
			return lookupErr
		}
		if record.GroupBuy && record.CollectionMode == quefadomain.CollectionModePlatformCollect {
			if snap == nil || snap.OrderID == "" || snap.MerchantOrderNo != record.MerchantOrderNo {
				s.handlePollError(ctx, record, quefadomain.ErrInvalidOrderSnapshot, cfgSnap.Config)
				return quefadomain.ErrInvalidOrderSnapshot
			}
			// Search results only locate the original order. They are never proof of payment.
			record.UpstreamOrderID = &snap.OrderID
		} else {
			if err := s.applyOrderSnapshot(ctx, childOrderID, snap, cfgSnap.Config); err != nil {
				return err
			}
			record, err = s.store.GetOrderByOrderID(ctx, childOrderID)
			if err != nil || record == nil || record.Stage.IsTerminal() {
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
	if record.CollectionMode == quefadomain.CollectionModePlatformCollect && !record.RefundHold &&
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
				s.handlePollError(ctx, record, err, cfgSnap.Config)
				return err
			}
			if verified != nil && verified.Receipt == receipt && verified.Amount.IsPositive() && !verified.Amount.GreaterThan(record.SaleAmount.Decimal) {
				orderSnap.RefundEvidence = verified
				orderSnap.RefundRef = receipt
				orderSnap.VerifiedRefund = verified.Kind == "full" && verified.Amount.Equal(record.SaleAmount.Decimal) &&
					orderSnap.PaymentStatus == "refunded" && (orderSnap.RefundedAmount == nil || orderSnap.RefundedAmount.Equal(verified.Amount)) &&
					orderSnap.FulfillmentStatus != "succeeded" && orderSnap.FulfillmentStatus != "completed"
			}
		}
	}
	if err := s.applyOrderSnapshot(ctx, childOrderID, orderSnap, cfgSnap.Config); err != nil {
		return err
	}
	if record.Stage.IsTerminal() && !forceTerminal {
		return nil
	}

	// Follow latest_redemption_id to retrieve detailed progress, retry_allowed, recovery_action, and actual charge info.
	redemptionID := strings.TrimSpace(orderSnap.LatestRedemptionID)
	if redemptionID == "" {
		redemptionID = strings.TrimSpace(record.LatestRedemptionID)
	}
	if redemptionID != "" {
		redSnap, rErr := cfgSnap.Gateway.GetRedemption(ctx, redemptionID)
		if rErr == nil && redSnap != nil {
			// If Quefa points to an even newer redemption attempt, follow it once.
			if nextID := strings.TrimSpace(redSnap.LatestRedemptionID); nextID != "" && nextID != redemptionID {
				if newer, nErr := cfgSnap.Gateway.GetRedemption(ctx, nextID); nErr == nil && newer != nil {
					redSnap = newer
				}
			}
			if err := s.applyRedemptionSnapshot(ctx, childOrderID, redSnap, cfgSnap.Config); err != nil {
				return err
			}
			// Once redemption succeeds, pull a fresh order snapshot to capture any upgrade price_adjustment_amount
			// finalized during fulfillment without blocking completion if the secondary read fails.
			if !record.Stage.IsTerminal() &&
				(strings.EqualFold(redSnap.Status, "succeeded") || strings.EqualFold(redSnap.Status, "completed")) &&
				(orderSnap.PriceAdjustmentAmount == nil || !orderSnap.PriceAdjustmentAmount.IsPositive()) {
				if freshOrder, fErr := cfgSnap.Gateway.GetOrder(ctx, *record.UpstreamOrderID); fErr == nil && freshOrder != nil && freshOrder.OrderID == *record.UpstreamOrderID {
					freshOrder.DetailResponse = true
					_ = s.applyOrderSnapshot(ctx, childOrderID, freshOrder, cfgSnap.Config)
				}
			}
		}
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
		prevStage        quefadomain.Stage
		prevRetryAllowed bool
		prevNextAction   string
		prevProgressMsg  string
		prevFailureCode  string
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
		prevStage = record.Stage
		prevRetryAllowed = record.RetryAllowed
		prevNextAction = record.NextAction
		prevProgressMsg = record.ProgressMessage
		prevFailureCode = record.FailureCode

		claimedAttemptNo = record.AttemptNo + 1
		idemKey = fmt.Sprintf("quefa-redeem-%s-a%d", record.MerchantOrderNo, claimedAttemptNo)
		record.AttemptNo = claimedAttemptNo
		record.Stage = quefadomain.StageRecharging
		record.RetryAllowed = false
		record.NextAction = "wait"
		record.ProgressStage = "queued"
		record.ProgressMessage = ""
		record.FailureCode = ""
		record.ErrorCategory = ""
		record.PollStopped = false
		nextPoll := now.Add(3 * time.Second)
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
				if txErr != nil || record == nil || record.Stage.IsTerminal() || record.AttemptNo != claimedAttemptNo {
					return txErr
				}
				record.Stage = prevStage
				record.RetryAllowed = prevRetryAllowed
				record.NextAction = prevNextAction
				if apiErr.Code != "" {
					record.FailureCode = apiErr.Code
				} else {
					record.FailureCode = prevFailureCode
				}
				if apiErr.Message != "" {
					record.ProgressMessage = apiErr.Message
				} else {
					record.ProgressMessage = prevProgressMsg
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
		s.schedulePollAfter(ctx, childOrderID, 3*time.Second)
		return nil, submitErr
	}

	if redSnap != nil {
		if redSnap.AttemptNo == 0 {
			redSnap.AttemptNo = claimedAttemptNo
		}
		if err := s.applyRedemptionSnapshot(ctx, childOrderID, redSnap, cfgSnap.Config); err != nil {
			return nil, err
		}
		if strings.EqualFold(redSnap.Status, "succeeded") || strings.EqualFold(redSnap.Status, "completed") {
			if freshOrder, fErr := cfgSnap.Gateway.GetOrder(ctx, upstreamOrderID); fErr == nil && freshOrder != nil && freshOrder.OrderID == upstreamOrderID {
				freshOrder.DetailResponse = true
				_ = s.applyOrderSnapshot(ctx, childOrderID, freshOrder, cfgSnap.Config)
			}
		} else {
			s.schedulePollAfter(ctx, childOrderID, 3*time.Second)
		}
	}
	return s.GetBuyerStatusByParentOrder(ctx, parentOrderID)
}

// RecordWebhookEvent persists event_id deduplication and resolves the local child order ID for async sync.
func (s *OrderService) RecordWebhookEvent(ctx context.Context, env quefacontract.WebhookEnvelope) (duplicate bool, childOrderID uint, err error) {
	now := s.now().UTC()
	eventType := strings.ToLower(strings.TrimSpace(env.EffectiveType()))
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
			// A signed callback is a lookup hint, not proof of a full refund.
			if eventType == "refund.succeeded" && env.RefundRef != "" && order.UpstreamOrderID != nil && *order.UpstreamOrderID == env.OrderID && (!order.Stage.IsTerminal() || order.Stage == quefadomain.StageSucceeded) {
				if order.CollectionMode == quefadomain.CollectionModePlatformCollect {
					order.RefundRef = strings.TrimSpace(env.RefundRef)
					if order.PaymentEvidenceIssue != "ordinary_refund" {
						order.PaymentEvidenceIssue = "refund_verify"
					}
					if !order.Stage.IsTerminal() {
						order.RecoveryAction = "refund"
					}
					if err := tx.SaveOrder(order); err != nil {
						return err
					}
				} else if order.Stage == quefadomain.StageSucceeded {
					order.RefundRef = strings.TrimSpace(env.RefundRef)
					order.PriceAdjustmentSyncedAt = nil
					order.UpdatedAt = now
					if err := tx.SaveOrder(order); err != nil {
						return err
					}
				}
			}
			// Record procurement.refunded strictly for procurement reconciliation, never buyer refund.
			if eventType == "procurement.refunded" && strings.TrimSpace(env.RefundRef) != "" {
				order.ProcurementRefundRef = strings.TrimSpace(env.RefundRef)
				order.UpdatedAt = now
				if saveErr := tx.SaveOrder(order); saveErr != nil {
					return saveErr
				}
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

	if childOrderID > 0 {
		hooks := s.getHooks()
		if hooks.EnqueueSync != nil {
			_ = hooks.EnqueueSync(ctx, childOrderID, 0)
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
	if record.GroupBuy {
		if claimed, err := s.claimGroupPoll(ctx, record.OrderID); err != nil || !claimed {
			return CancelEvaluation{Reason: "await_confirmation"}, quefadomain.ErrCancelBlockedByActive
		}
	}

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
		if !record.GroupBuy && quefacontract.IsAPIErrorCategory(err, "not_found") {
			// Confirmed upstream never created the order.
			return CancelEvaluation{CanClose: true, Reason: "upstream_not_found"}, nil
		}
	}
	if err != nil || snap == nil {
		s.handlePollError(ctx, record, err, cfgSnap.Config)
		return CancelEvaluation{CanClose: false, Reason: "upstream_unknown"}, quefadomain.ErrCancelBlockedByActive
	}

	if record.GroupBuy && (record.UpstreamOrderID == nil || *record.UpstreamOrderID == "") {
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
	if proof := snap.RefundEvidence; proof != nil && (r.RefundRef == "" || proof.Receipt == r.RefundRef) {
		value := money.FromDecimal(proof.Amount)
		r.UpstreamRefundType, r.UpstreamRefundAmount = proof.Kind, &value
		r.RefundRef = proof.Receipt
		switch proof.Kind {
		case "price_adjustment":
			if snap.PriceAdjustmentAmount == nil || !snap.PriceAdjustmentAmount.Equal(proof.Amount) ||
				snap.RefundedAmount != nil && !snap.RefundedAmount.IsZero() && !snap.RefundedAmount.Equal(proof.Amount) ||
				snap.PaymentStatus != "paid" {
				r.PaymentEvidenceIssue = "refund_verify"
				return false
			}
			// Preserve the sale and original commission basis for a verified pure adjustment.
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
	if snap.PaymentStatus != "paid" || snap.RefundedAmount != nil && snap.RefundedAmount.IsPositive() &&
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
		triggerPaid     bool
		triggerSuccess  bool
		triggerRefunded bool
		triggerClosed   bool
		snapshotCopy    *quefadomain.Order
	)

	err := s.store.WithinTransaction(ctx, func(tx quefacontract.Transaction) error {
		record, err := tx.GetOrderByOrderIDForUpdate(childOrderID)
		if err != nil {
			return err
		}
		if record == nil {
			return quefadomain.ErrOrderNotFound
		}

		syncPriceAdjustmentFields(record, snap, now)

		if record.Stage == quefadomain.StageSucceeded && record.PaymentEvidenceIssue == "refund_verify" && snap.DetailResponse {
			recordPaymentEvidence(record, snap, now)
			record.UpdatedAt = now
			return tx.SaveOrder(record)
		}
		if !record.Stage.IsTerminal() && !recordPaymentEvidence(record, snap, now) && record.GroupBuy &&
			(isPaidOrBeyond(snap.Status) || snap.Status == "closed" || snap.Status == "expired" || snap.Status == "pending") {
			record.NextPollAt = computeNextPoll(now, snap.Hints, cfg.PollInterval())
			record.PollStopped = snap.Hints.PollStop
			reviewAfter := time.Duration(cfg.PollReviewAfterSeconds) * time.Second
			if reviewAfter <= 0 {
				reviewAfter = 24 * time.Hour
			}
			if record.PollStopped || now.Sub(record.CreatedAt) >= reviewAfter {
				record.Stage, record.ExceptionCode = quefadomain.StageManualReview, "payment_evidence_unverified"
				record.NextPollAt, record.PollStopped = nil, true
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
		if record.Stage.IsTerminal() {
			record.UpdatedAt = now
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

		if !record.ShouldIgnoreProgress(snap.AttemptNo, snap.ProgressVersion) {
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

		status := strings.ToLower(strings.TrimSpace(snap.Status))
		record.UpstreamStatus = status
		if snap.ResultCode != "" {
			record.ResultCode = snap.ResultCode
		}

		// Verify amount & currency for platform_collect before acknowledging paid.
		amountMismatch := false
		if record.CollectionMode == quefadomain.CollectionModePlatformCollect && isPaidOrBeyond(status) {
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
		case snap.VerifiedRefund && !record.RefundHold && status == "refunded":
			record.Stage = quefadomain.StageRefunded
			record.RetryAllowed = false
			record.PollStopped = true
			record.NextPollAt = nil
			if strings.TrimSpace(snap.RefundRef) != "" {
				record.RefundRef = strings.TrimSpace(snap.RefundRef)
			}
			if record.CollectionMode == quefadomain.CollectionModePlatformCollect {
				triggerRefunded = true
			}
		case status == "partially_refunded":
			record.Stage = quefadomain.StageManualReview
			record.ExceptionCode = "order_partially_refunded"
			record.RetryAllowed = false
			next := computeNextPoll(now, snap.Hints, cfg.PollInterval())
			record.NextPollAt = next
			record.PollStopped = snap.Hints.PollStop
		case snap.RecoveryAction == "refund" || status == "refunded" || snap.SyncMark == "cancelled_refunded":
			record.Stage = quefadomain.StageRefunding
			record.RetryAllowed = false
			next := computeNextPoll(now, snap.Hints, cfg.PollInterval())
			record.NextPollAt = next
			record.PollStopped = snap.Hints.PollStop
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
			next := computeNextPoll(now, snap.Hints, cfg.PollInterval())
			record.NextPollAt = next
			record.PollStopped = snap.Hints.PollStop
		case status == "paid":
			if prevStage == quefadomain.StageWaitingPayment && record.CollectionMode == quefadomain.CollectionModePlatformCollect {
				triggerPaid = true
			}
			if record.Stage != quefadomain.StageResubmitRequired && record.Stage != quefadomain.StageManualReview {
				record.Stage = quefadomain.StageWaitingSubmit
			}
			next := computeNextPoll(now, snap.Hints, cfg.PollInterval())
			record.NextPollAt = next
			record.PollStopped = snap.Hints.PollStop
		case status == "failed" || status == "cancelled" || status == "canceled":
			if snap.RetryAllowed && snap.NextAction == "resubmit" && snap.RecoveryAction != "refund" {
				record.Stage = quefadomain.StageResubmitRequired
				next := computeNextPoll(now, snap.Hints, cfg.PollInterval())
				record.NextPollAt = next
				record.PollStopped = snap.Hints.PollStop
			} else {
				record.Stage = quefadomain.StageManualReview
				record.RetryAllowed = false
				record.ExceptionCode = "upstream_failed"
				record.PollStopped = true
				record.NextPollAt = nil
			}
		default: // pending or accepted async
			if record.Stage == quefadomain.StageWaitingProcurement || record.Stage == quefadomain.StageProcurementBlocked {
				record.Stage = quefadomain.StageWaitingSubmit
			}
			next := computeNextPoll(now, snap.Hints, cfg.PollInterval())
			record.NextPollAt = next
			record.PollStopped = snap.Hints.PollStop
		}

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
	if triggerRefunded && hooks.OnPlatformOrderRefunded != nil && snapshotCopy != nil {
		if err := hooks.OnPlatformOrderRefunded(ctx, snapshotCopy, snapshotCopy.RefundRef); err != nil {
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
		if record.ShouldIgnoreProgress(red.AttemptNo, red.ProgressVersion) {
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
		case red.RecoveryAction == "refund":
			record.Stage = quefadomain.StageRefunding
			record.RetryAllowed = false
			record.NextPollAt = computeNextPoll(now, red.Hints, cfg.PollInterval())
			record.PollStopped = red.Hints.PollStop
		case status == "succeeded" || status == "completed":
			record.Stage = quefadomain.StageSucceeded
			record.RetryAllowed = false
			record.PollStopped = true
			record.NextPollAt = nil
			record.CompletedAt = &now
			record.CompletionEmailPending = true
			triggerSuccess = true
		case status == "running" || status == "queued" || status == "review" || status == "pending":
			record.Stage = quefadomain.StageRecharging
			record.NextPollAt = computeNextPoll(now, red.Hints, cfg.PollInterval())
			record.PollStopped = red.Hints.PollStop
		case status == "failed" || status == "cancelled" || status == "canceled":
			if !red.Paused && red.RetryAllowed && red.NextAction == "resubmit" {
				record.Stage = quefadomain.StageResubmitRequired
				record.NextPollAt = computeNextPoll(now, red.Hints, cfg.PollInterval())
				record.PollStopped = red.Hints.PollStop
			} else {
				record.Stage = quefadomain.StageManualReview
				record.RetryAllowed = false
				record.ExceptionCode = "redemption_failed"
				record.PollStopped = true
				record.NextPollAt = nil
			}
		}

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

func (s *OrderService) handlePollError(ctx context.Context, record *quefadomain.Order, err error, cfg RuntimeConfig) {
	now := s.now().UTC()
	reviewAfter := time.Duration(cfg.PollReviewAfterSeconds) * time.Second
	if reviewAfter <= 0 {
		reviewAfter = 24 * time.Hour
	}
	if now.Sub(record.CreatedAt) >= reviewAfter {
		_ = s.markException(ctx, record.OrderID, "poll_review_timeout", true)
		return
	}
	delay := cfg.PollInterval() * 2
	var apiErr *quefacontract.APIError
	if errors.As(err, &apiErr) {
		if apiErr.Hints.PollStop {
			_ = s.markException(ctx, record.OrderID, "poll_stopped", true)
			return
		}
		if apiErr.Hints.RetryAfter > delay {
			delay = apiErr.Hints.RetryAfter
		}
		if apiErr.Hints.PollAfter > delay {
			delay = apiErr.Hints.PollAfter
		}
	}
	s.schedulePollAfter(ctx, record.OrderID, delay)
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

func computeNextPoll(now time.Time, hints quefacontract.PollHints, defaultInterval time.Duration) *time.Time {
	if hints.PollStop {
		return nil
	}
	d := defaultInterval
	if d < 5*time.Second {
		d = 5 * time.Second
	}
	if hints.PollAfter > d {
		d = hints.PollAfter
	}
	if hints.RetryAfter > d {
		d = hints.RetryAfter
	}
	t := now.Add(d)
	return &t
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
