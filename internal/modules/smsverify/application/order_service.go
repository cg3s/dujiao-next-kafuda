package application

import (
	"context"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/smsverify/contract"
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/shared/serial"
	"github.com/shopspring/decimal"
)

const (
	initialPollDelay = 5 * time.Second
	repeatPollDelay  = 8 * time.Second
)

// OrderService orchestrates SMS activation purchase, polling, 2-min cancel, and idempotent wallet refund.
type OrderService struct {
	store   contract.Store
	config  *ConfigService
	catalog *CatalogService
	wallet  contract.WalletPort
	queue   contract.PollQueue
	coupons contract.CouponPort
	nowFn   func() time.Time
}

func NewOrderService(
	store contract.Store,
	config *ConfigService,
	catalog *CatalogService,
	wallet contract.WalletPort,
	queue contract.PollQueue,
) *OrderService {
	return &OrderService{
		store:   store,
		config:  config,
		catalog: catalog,
		wallet:  wallet,
		queue:   queue,
		nowFn:   time.Now,
	}
}

// SetCouponPort injects coupon preview, consume, and release support.
func (s *OrderService) SetCouponPort(port contract.CouponPort) {
	s.coupons = port
}

// SetNowFunc overrides clock for deterministic tests.
func (s *OrderService) SetNowFunc(fn func() time.Time) {
	if fn != nil {
		s.nowFn = fn
	}
}

func (s *OrderService) now() time.Time {
	if s != nil && s.nowFn != nil {
		return s.nowFn()
	}
	return time.Now()
}

// PreviewOrder calculates server-verified pricing for an SMS offer with an optional coupon code.
func (s *OrderService) PreviewOrder(userID uint, serviceCode, countryCode, couponCode string) (*contract.OrderPreview, error) {
	if userID == 0 {
		return nil, contract.ErrOrderStatusInvalid
	}
	if !s.config.IsEnabled() {
		return nil, contract.ErrDisabled
	}

	svcName, offer, found, err := s.catalog.FindOffer(serviceCode, countryCode)
	if err != nil {
		return nil, err
	}
	if !found || offer.Stock <= 0 {
		return nil, contract.ErrServiceUnavailable
	}

	saleDec, err := decimal.NewFromString(offer.SaleAmount)
	if err != nil || saleDec.LessThanOrEqual(decimal.Zero) {
		return nil, contract.ErrServiceUnavailable
	}
	originalDec := saleDec.Round(2)
	discountDec := decimal.Zero
	payDec := originalDec
	appliedCode := ""

	trimmedCode := strings.TrimSpace(couponCode)
	if trimmedCode != "" {
		if s.coupons == nil {
			return nil, contract.ErrCouponInvalid
		}
		quote, err := s.coupons.Preview(userID, trimmedCode, money.FromDecimal(originalDec))
		if err != nil {
			return nil, err
		}
		if quote != nil {
			appliedCode = quote.CouponCode
			discountDec = quote.DiscountAmount.Decimal.Round(2)
			if discountDec.IsNegative() {
				discountDec = decimal.Zero
			}
			if discountDec.GreaterThan(originalDec) {
				discountDec = originalDec
			}
			payDec = originalDec.Sub(discountDec).Round(2)
			if payDec.IsNegative() {
				payDec = decimal.Zero
			}
		}
	}

	return &contract.OrderPreview{
		ServiceCode:    strings.ToLower(strings.TrimSpace(serviceCode)),
		ServiceName:    svcName,
		CountryCode:    strings.ToLower(strings.TrimSpace(countryCode)),
		CountryName:    offer.CountryName,
		OriginalAmount: originalDec.StringFixed(2),
		CouponCode:     appliedCode,
		CouponDiscount: discountDec.StringFixed(2),
		PayAmount:      payDec.StringFixed(2),
		Currency:       offer.Currency,
	}, nil
}

// CreateOrder validates optional coupon, deducts net wallet balance, acquires an upstream number
// OUTSIDE any DB transaction, and immediately refunds wallet & releases coupon if acquisition fails.
func (s *OrderService) CreateOrder(ctx context.Context, userID uint, serviceCode, countryCode, couponCode string) (*domain.ActivationOrder, error) {
	if userID == 0 || s.wallet == nil {
		return nil, contract.ErrOrderStatusInvalid
	}
	if !s.config.IsEnabled() {
		return nil, contract.ErrDisabled
	}

	gw, setting, err := s.config.BuildGateway()
	if err != nil {
		return nil, err
	}

	svcName, offer, found, err := s.catalog.FindOffer(serviceCode, countryCode)
	if err != nil {
		return nil, err
	}
	if !found || offer.Stock <= 0 {
		return nil, contract.ErrServiceUnavailable
	}

	saleDec, err := decimal.NewFromString(offer.SaleAmount)
	if err != nil || saleDec.LessThanOrEqual(decimal.Zero) {
		return nil, contract.ErrServiceUnavailable
	}
	costDec, _ := decimal.NewFromString(offer.CostAmount)

	originalDec := saleDec.Round(2)
	discountDec := decimal.Zero
	payDec := originalDec
	var couponID uint
	appliedCode := ""

	now := s.now()
	orderNo := serial.Generate("SMS")

	trimmedCode := strings.TrimSpace(couponCode)
	if trimmedCode != "" {
		if s.coupons == nil {
			return nil, contract.ErrCouponInvalid
		}
		quote, err := s.coupons.Consume(userID, trimmedCode, orderNo, money.FromDecimal(originalDec))
		if err != nil {
			return nil, err
		}
		if quote != nil {
			couponID = quote.CouponID
			appliedCode = quote.CouponCode
			discountDec = quote.DiscountAmount.Decimal.Round(2)
			if discountDec.IsNegative() {
				discountDec = decimal.Zero
			}
			if discountDec.GreaterThan(originalDec) {
				discountDec = originalDec
			}
			payDec = originalDec.Sub(discountDec).Round(2)
			if payDec.IsNegative() {
				payDec = decimal.Zero
			}
		}
	}

	order := &domain.ActivationOrder{
		OrderNo:        orderNo,
		UserID:         userID,
		ServiceCode:    strings.ToLower(strings.TrimSpace(serviceCode)),
		ServiceName:    svcName,
		CountryCode:    strings.ToLower(strings.TrimSpace(countryCode)),
		CountryName:    offer.CountryName,
		CostAmount:     money.FromDecimal(costDec),
		OriginalAmount: money.FromDecimal(originalDec),
		CouponID:       couponID,
		CouponCode:     appliedCode,
		CouponDiscount: money.FromDecimal(discountDec),
		SaleAmount:     money.FromDecimal(payDec),
		Currency:       setting.Currency,
		Status:         domain.OrderStatusAcquiring,
		CancelAfterAt:  now.Add(time.Duration(setting.CancelMinSeconds) * time.Second),
		ExpiresAt:      now.Add(time.Duration(setting.ExpireSeconds) * time.Second),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.store.CreateOrder(order); err != nil {
		if order.CouponID > 0 && s.coupons != nil {
			_ = s.coupons.Release(order.OrderNo)
		}
		return nil, err
	}

	if order.SaleAmount.Decimal.GreaterThan(decimal.Zero) {
		debitRef := "smsverify:debit:" + orderNo
		if err := s.wallet.Debit(userID, order.SaleAmount, order.Currency, debitRef, buildSMSWalletRemark("接码消费", order.ServiceName, order.CountryName, orderNo)); err != nil {
			_, _ = s.store.TransitionOrderStatus(order.ID, []string{domain.OrderStatusAcquiring}, map[string]interface{}{
				"status":         domain.OrderStatusCancelled,
				"failure_reason": "wallet_debit_failed",
				"updated_at":     s.now(),
			})
			if order.CouponID > 0 && s.coupons != nil {
				_ = s.coupons.Release(order.OrderNo)
			}
			return nil, contract.ErrInsufficientBalance
		}
	}

	// Upstream network call strictly OUTSIDE DB transactions (SQLite MaxOpenConns=1 safe).
	activationID, phone, acquireErr := gw.AcquireNumber(ctx, order.ServiceCode, order.CountryCode)
	if acquireErr != nil || strings.TrimSpace(activationID) == "" || strings.TrimSpace(phone) == "" {
		reason := "upstream_acquire_failed"
		if acquireErr != nil {
			reason = acquireErr.Error()
		}
		_ = s.refundOrderAtomic(order, []string{domain.OrderStatusAcquiring}, reason)
		return nil, contract.ErrAcquireFailed
	}

	acquiredAt := s.now()
	cancelAfter := acquiredAt.Add(time.Duration(setting.CancelMinSeconds) * time.Second)
	expiresAt := acquiredAt.Add(time.Duration(setting.ExpireSeconds) * time.Second)
	ok, err := s.store.TransitionOrderStatus(order.ID, []string{domain.OrderStatusAcquiring}, map[string]interface{}{
		"upstream_activation_id": strings.TrimSpace(activationID),
		"phone_number":           strings.TrimSpace(phone),
		"status":                 domain.OrderStatusWaitingCode,
		"cancel_after_at":        cancelAfter,
		"expires_at":             expiresAt,
		"updated_at":             acquiredAt,
	})
	if err != nil || !ok {
		_ = gw.CancelActivation(ctx, activationID)
		_ = s.refundOrderAtomic(order, []string{domain.OrderStatusAcquiring}, "persist_activation_failed")
		return nil, contract.ErrAcquireFailed
	}

	if s.queue != nil {
		_ = s.queue.EnqueuePollOrder(order.ID, initialPollDelay)
	}
	updated, err := s.store.GetOrderByID(order.ID)
	if err == nil && updated != nil {
		return updated, nil
	}
	order.UpstreamActivationID = strings.TrimSpace(activationID)
	order.PhoneNumber = strings.TrimSpace(phone)
	order.Status = domain.OrderStatusWaitingCode
	order.CancelAfterAt = cancelAfter
	order.ExpiresAt = expiresAt
	return order, nil
}

// refundOrderAtomic transitions order status atomically, releases any consumed coupon, and issues
// an idempotent wallet refund ONLY for the single caller whose status transition wins.
func (s *OrderService) refundOrderAtomic(order *domain.ActivationOrder, allowedFrom []string, reason string) error {
	now := s.now()
	refundRef := "smsverify:refund:" + order.OrderNo
	won, err := s.store.TransitionOrderStatus(order.ID, allowedFrom, map[string]interface{}{
		"status":         domain.OrderStatusRefunded,
		"refunded_at":    &now,
		"refund_ref":     refundRef,
		"failure_reason": reason,
		"updated_at":     now,
	})
	if err != nil || !won {
		return err
	}
	var firstErr error
	if order.CouponID > 0 && s.coupons != nil {
		if relErr := s.coupons.Release(order.OrderNo); relErr != nil {
			firstErr = relErr
		}
	}
	if order.SaleAmount.Decimal.GreaterThan(decimal.Zero) {
		if refErr := s.wallet.Refund(order.UserID, order.SaleAmount, order.Currency, refundRef, buildSMSWalletRemark("接码退款", order.ServiceName, order.CountryName, order.OrderNo)); refErr != nil && firstErr == nil {
			firstErr = refErr
		}
	}
	return firstErr
}

func buildSMSWalletRemark(action, serviceName, countryName, orderNo string) string {
	svc := strings.TrimSpace(serviceName)
	country := strings.TrimSpace(countryName)
	detail := ""
	switch {
	case svc != "" && country != "":
		detail = svc + " · " + country
	case svc != "":
		detail = svc
	case country != "":
		detail = country
	}
	if detail != "" {
		return action + "（" + detail + "）：" + orderNo
	}
	return action + "：" + orderNo
}

// PollOrder checks upstream status for an active order, saves received code or refunds on expiry/cancel.
func (s *OrderService) PollOrder(ctx context.Context, orderID uint) (*domain.ActivationOrder, error) {
	order, err := s.store.GetOrderByID(orderID)
	if err != nil || order == nil {
		return nil, err
	}
	if order.Status != domain.OrderStatusWaitingCode {
		return order, nil
	}

	gw, _, err := s.config.BuildGateway()
	if err != nil {
		return order, err
	}

	status, code, checkErr := gw.CheckStatus(ctx, order.UpstreamActivationID)
	now := s.now()

	if checkErr == nil && status == contract.ProviderStatusReceived && strings.TrimSpace(code) != "" {
		won, err := s.store.TransitionOrderStatus(order.ID, []string{domain.OrderStatusWaitingCode}, map[string]interface{}{
			"status":      domain.OrderStatusReceived,
			"sms_code":    strings.TrimSpace(code),
			"received_at": &now,
			"updated_at":  now,
		})
		if err != nil {
			return order, err
		}
		if won {
			// Best-effort upstream completion callback outside any DB transaction.
			if order.UpstreamActivationID != "" {
				_ = gw.CompleteActivation(ctx, order.UpstreamActivationID)
			}
			if fresh, err := s.store.GetOrderByID(order.ID); err == nil && fresh != nil {
				return fresh, nil
			}
		}
		return s.store.GetOrderByID(order.ID)
	}

	if (checkErr == nil && status == contract.ProviderStatusCancelled) || !now.Before(order.ExpiresAt) {
		if !now.Before(order.ExpiresAt) && status != contract.ProviderStatusCancelled {
			_ = gw.CancelActivation(ctx, order.UpstreamActivationID)
		}
		reason := "expired_no_code"
		if status == contract.ProviderStatusCancelled {
			reason = "upstream_cancelled"
		}
		if err := s.refundOrderAtomic(order, []string{domain.OrderStatusWaitingCode}, reason); err != nil {
			return order, err
		}
		return s.store.GetOrderByID(order.ID)
	}

	if s.queue != nil {
		_ = s.queue.EnqueuePollOrder(order.ID, repeatPollDelay)
	}
	return order, nil
}

// CancelOrder allows the buyer to cancel and receive an automatic wallet refund after CancelAfterAt (2 min).
func (s *OrderService) CancelOrder(ctx context.Context, userID uint, orderNo string) (*domain.ActivationOrder, error) {
	order, err := s.store.GetOrderByOrderNoAndUser(orderNo, userID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, contract.ErrOrderNotFound
	}
	if order.Status != domain.OrderStatusWaitingCode {
		return nil, contract.ErrOrderStatusInvalid
	}
	if s.now().Before(order.CancelAfterAt) {
		return nil, contract.ErrCancelTooEarly
	}

	if gw, _, err := s.config.BuildGateway(); err == nil && order.UpstreamActivationID != "" {
		// Check one final time in case code just arrived before cancelling.
		if st, code, checkErr := gw.CheckStatus(ctx, order.UpstreamActivationID); checkErr == nil && st == contract.ProviderStatusReceived && strings.TrimSpace(code) != "" {
			now := s.now()
			won, _ := s.store.TransitionOrderStatus(order.ID, []string{domain.OrderStatusWaitingCode}, map[string]interface{}{
				"status":      domain.OrderStatusReceived,
				"sms_code":    strings.TrimSpace(code),
				"received_at": &now,
				"updated_at":  now,
			})
			if won {
				_ = gw.CompleteActivation(ctx, order.UpstreamActivationID)
			}
			return s.store.GetOrderByID(order.ID)
		}
		if cancelErr := gw.CancelActivation(ctx, order.UpstreamActivationID); cancelErr != nil {
			// Re-check once in case SMS arrived concurrently with the cancel request.
			if st, code, checkErr := gw.CheckStatus(ctx, order.UpstreamActivationID); checkErr == nil && st == contract.ProviderStatusReceived && strings.TrimSpace(code) != "" {
				now := s.now()
				won, _ := s.store.TransitionOrderStatus(order.ID, []string{domain.OrderStatusWaitingCode}, map[string]interface{}{
					"status":      domain.OrderStatusReceived,
					"sms_code":    strings.TrimSpace(code),
					"received_at": &now,
					"updated_at":  now,
				})
				if won {
					_ = gw.CompleteActivation(ctx, order.UpstreamActivationID)
				}
				return s.store.GetOrderByID(order.ID)
			}
			return nil, contract.ErrCancelRejected
		}
	}

	if err := s.refundOrderAtomic(order, []string{domain.OrderStatusWaitingCode}, "user_cancelled"); err != nil {
		return nil, err
	}
	return s.store.GetOrderByID(order.ID)
}

// AdminRefundOrder lets finance admins refund an unrefunded activation order idempotently.
func (s *OrderService) AdminRefundOrder(ctx context.Context, orderID uint, remark string) (*domain.ActivationOrder, error) {
	order, err := s.store.GetOrderByID(orderID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, contract.ErrOrderNotFound
	}
	if order.Status == domain.OrderStatusRefunded {
		return order, nil
	}
	if order.Status == domain.OrderStatusCancelled && order.FailureReason == "wallet_debit_failed" {
		return nil, contract.ErrOrderStatusInvalid
	}
	if order.Status == domain.OrderStatusWaitingCode && order.UpstreamActivationID != "" {
		if gw, _, err := s.config.BuildGateway(); err == nil {
			_ = gw.CancelActivation(ctx, order.UpstreamActivationID)
		}
	}
	reason := strings.TrimSpace(remark)
	if reason == "" {
		reason = "admin_manual_refund"
	}
	allowed := []string{
		domain.OrderStatusAcquiring,
		domain.OrderStatusWaitingCode,
		domain.OrderStatusExpired,
		domain.OrderStatusCancelled,
	}
	if err := s.refundOrderAtomic(order, allowed, reason); err != nil {
		return nil, err
	}
	return s.store.GetOrderByID(order.ID)
}

// GetUserOrder loads a buyer order and refreshes upstream status if still waiting_code.
func (s *OrderService) GetUserOrder(ctx context.Context, userID uint, orderNo string) (*domain.ActivationOrder, error) {
	order, err := s.store.GetOrderByOrderNoAndUser(orderNo, userID)
	if err != nil {
		return nil, err
	}
	if order == nil {
		return nil, contract.ErrOrderNotFound
	}
	if order.Status == domain.OrderStatusWaitingCode {
		if polled, pollErr := s.PollOrder(ctx, order.ID); pollErr == nil && polled != nil {
			return polled, nil
		}
	}
	return order, nil
}

func (s *OrderService) ListUserOrders(userID uint, page, pageSize int) ([]domain.ActivationOrder, int64, error) {
	return s.store.ListOrders(contract.OrderListFilter{
		UserID:   userID,
		Page:     page,
		PageSize: pageSize,
	})
}

func (s *OrderService) ListAdminOrders(filter contract.OrderListFilter) ([]domain.ActivationOrder, int64, error) {
	return s.store.ListOrders(filter)
}

// RecoverWaitingOrders re-enqueues or polls in-flight orders after worker restarts.
func (s *OrderService) RecoverWaitingOrders(ctx context.Context) error {
	orders, err := s.store.ListWaitingOrders(200)
	if err != nil {
		return err
	}
	for _, ord := range orders {
		if s.queue != nil {
			_ = s.queue.EnqueuePollOrder(ord.ID, initialPollDelay)
		} else {
			_, _ = s.PollOrder(ctx, ord.ID)
		}
	}
	return nil
}
