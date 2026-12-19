package application

import (
	"errors"
	"strings"
	"time"

	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	cardsecretcontract "github.com/dujiao-next/internal/modules/cardsecret/contract"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
)

var errPaymentUnderReview = errors.New("payment pending review")

func checkCancellationPayment(tx ordercontract.Transaction, orderID uint) error {
	pending, err := tx.HasPendingPaymentReview(orderID)
	if err != nil {
		return err
	}
	if pending {
		return errPaymentUnderReview
	}
	return nil
}

// cancelOrderWithChildren 取消父订单并级联子订单
func (s *OrderService) cancelOrderWithChildren(order *orderdomain.Order, rollbackCoupon bool) error {
	if order == nil {
		return ErrOrderNotFound
	}
	now := time.Now()
	err := s.orderStore.WithinTransaction(func(tx ordercontract.Transaction) error {
		orderStore := tx.Orders()
		productRepo := tx.Products()
		productSKURepo := tx.ProductSKUs()
		// 事务内加锁复核状态，避免与并发的支付回调竞争
		locked, err := orderStore.GetByIDForUpdate(order.ID)
		if err != nil {
			return ErrOrderFetchFailed
		}
		if locked == nil {
			return ErrOrderNotFound
		}
		// 只有未支付订单可以取消：已支付订单取消会退回钱包、释放已消耗库存，必须走退款流程
		if locked.Status != order.Status || locked.Status != constants.OrderStatusPendingPayment {
			return ErrOrderCancelNotAllowed
		}
		if err := checkCancellationPayment(tx, locked.ID); err != nil {
			return err
		}
		if locked.GroupBuy {
			// The gateway guard ran outside this transaction. Recheck after acquiring
			// the parent lock so a concurrent dispatch cannot release its own wallet hold.
			if blocked, err := tx.GroupBuyDispatchPending(locked.ID); err != nil || blocked {
				return errPaymentUnderReview
			}
			order.WalletPaidAmount = locked.WalletPaidAmount
		}
		updates := map[string]interface{}{
			"canceled_at": now,
			"updated_at":  now,
		}
		if err := orderStore.UpdateStatus(order.ID, constants.OrderStatusCanceled, updates); err != nil {
			return ErrOrderUpdateFailed
		}
		for _, child := range order.Children {
			if err := orderStore.UpdateStatus(child.ID, constants.OrderStatusCanceled, updates); err != nil {
				return ErrOrderUpdateFailed
			}
		}
		secretRepo := tx.CardSecrets()
		if len(order.Children) > 0 {
			for _, child := range order.Children {
				if err := releaseOrderSecrets(secretRepo, child.ID, child.Items); err != nil {
					return err
				}
			}
		} else {
			if err := releaseOrderSecrets(secretRepo, order.ID, order.Items); err != nil {
				return err
			}
		}
		if len(order.Children) > 0 {
			for _, child := range order.Children {
				if err := releaseManualStockByItems(productRepo, productSKURepo, child.Items); err != nil {
					return err
				}
			}
		} else {
			if err := releaseManualStockByItems(productRepo, productSKURepo, order.Items); err != nil {
				return err
			}
		}

		if rollbackCoupon {
			couponRepo := tx.Coupons()
			usageRepo := tx.CouponUsages()
			usages, err := usageRepo.ListByOrderID(order.ID)
			if err != nil {
				return err
			}
			if len(usages) > 0 {
				if err := usageRepo.DeleteByOrderID(order.ID); err != nil {
					return err
				}
				counts := make(map[uint]int)
				for _, usage := range usages {
					counts[usage.CouponID]++
				}
				for couponID, count := range counts {
					if count <= 0 {
						continue
					}
					if err := couponRepo.DecrementUsedCount(couponID, count); err != nil {
						return err
					}
				}
			}
		}
		if s.walletService != nil {
			if _, err := ReleaseWalletBalance(s.walletService, tx, order, constants.WalletTxnTypeOrderRefund, "订单取消退回余额"); err != nil {
				return err
			}
		}
		orderIDs := []uint{order.ID}
		for _, child := range order.Children {
			if child.ID > 0 {
				orderIDs = append(orderIDs, child.ID)
			}
		}
		if _, err := tx.ExpirePendingPaymentsByOrderIDs(orderIDs, now); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	order.Status = constants.OrderStatusCanceled
	order.CanceledAt = &now
	order.UpdatedAt = now
	for i := range order.Children {
		order.Children[i].Status = constants.OrderStatusCanceled
		order.Children[i].CanceledAt = &now
		order.Children[i].UpdatedAt = now
	}
	return nil
}

// CancelOrder 用户取消订单
func (s *OrderService) CancelOrder(orderID uint, userID uint) (*orderdomain.Order, error) {
	order, err := s.orderStore.GetByIDAndUser(orderID, userID)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if order.Status != constants.OrderStatusPendingPayment {
		return nil, ErrOrderCancelNotAllowed
	}
	if order.HasQuefaHosted() && s.quefaCancelGuard != nil && !s.quefaCancelGuard(order.ID) {
		return nil, ErrOrderCancelNotAllowed
	}
	// 未支付订单取消时同步回滚优惠券用量
	if err := s.cancelOrderWithChildren(order, true); err != nil {
		if errors.Is(err, errPaymentUnderReview) {
			return nil, ErrOrderCancelNotAllowed
		}
		if errors.Is(err, ErrOrderCancelNotAllowed) {
			return nil, err
		}
		return nil, ErrOrderUpdateFailed
	}
	if s.affiliateSvc != nil {
		if err := s.affiliateSvc.HandleOrderCanceled(order.ID, "order_canceled_by_user"); err != nil {
			logger.Warnw("affiliate_handle_order_canceled_failed",
				"order_id", order.ID,
				"error", err,
			)
		}
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// UpdateOrderStatus 管理端更新订单状态
func (s *OrderService) UpdateOrderStatus(orderID uint, targetStatus string) (*orderdomain.Order, error) {
	order, err := s.orderStore.GetByID(orderID)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}

	if order.Status == constants.OrderStatusRefundPending {
		return nil, ErrOrderStatusInvalid
	}
	target := strings.TrimSpace(targetStatus)
	if target == "" {
		return nil, ErrOrderStatusInvalid
	}
	if order.Status == target {
		return order, nil
	}
	if order.HasQuefaHosted() && target != constants.OrderStatusCanceled {
		return nil, ErrOrderStatusInvalid
	}
	if order.HasQuefaHosted() && target == constants.OrderStatusCanceled && s.quefaCancelGuard != nil && !s.quefaCancelGuard(order.ID) {
		return nil, ErrOrderCancelNotAllowed
	}
	// “已支付”只能由钱包原子扣款或经过验签、金额校验的支付回调驱动。
	// 管理端通用状态接口不得绕过支付事实直接触发库存、累计消费和交付副作用。
	if target == constants.OrderStatusPaid {
		return nil, ErrOrderStatusInvalid
	}
	if order.HasDirectRecharge() && target != constants.OrderStatusCanceled {
		return s.updateUnsubmittedDirectOrderStatus(order, target)
	}
	isParent := order.ParentID == nil && len(order.Children) > 0
	if isParent {
		switch target {
		case constants.OrderStatusCanceled:
			if order.Status != constants.OrderStatusPendingPayment {
				return nil, ErrOrderStatusInvalid
			}
			if err := s.cancelOrderWithChildren(order, true); err != nil {
				if errors.Is(err, errPaymentUnderReview) {
					return nil, ErrOrderCancelNotAllowed
				}
				return nil, ErrOrderUpdateFailed
			}
			if s.affiliateSvc != nil {
				if err := s.affiliateSvc.HandleOrderCanceled(order.ID, "order_canceled_by_admin"); err != nil {
					logger.Warnw("affiliate_handle_order_canceled_failed",
						"order_id", order.ID,
						"error", err,
					)
				}
			}
			return order, nil
		case constants.OrderStatusCompleted:
			if !canCompleteParentOrder(order) {
				return nil, ErrOrderStatusInvalid
			}
			now := time.Now()
			err = s.orderStore.WithinTransaction(func(tx ordercontract.Transaction) error {
				return s.completeParentOrderInTx(tx, order, now)
			})
			if err != nil {
				if errors.Is(err, ErrOrderStatusInvalid) {
					return nil, ErrOrderStatusInvalid
				}
				return nil, ErrOrderUpdateFailed
			}
			order.Status = constants.OrderStatusCompleted
			order.UpdatedAt = now
			for i := range order.Children {
				if order.Children[i].Status == constants.OrderStatusDelivered {
					order.Children[i].Status = constants.OrderStatusCompleted
					order.Children[i].UpdatedAt = now
				}
			}
			if s.queueClient != nil {
				if _, err := EnqueueStatusEmailTaskIfEligible(s.orderStore, s.queueClient, s.settingService, s.defaultEmailConfig, order.ID, constants.OrderStatusCompleted); err != nil {
					logger.Warnw("order_enqueue_status_email_failed",
						"order_id", order.ID,
						"target_order_id", order.ID,
						"status", constants.OrderStatusCompleted,
						"error", err,
					)
				}
			}
			return order, nil
		case constants.OrderStatusPartiallyRefunded, constants.OrderStatusRefunded:
			now := time.Now()
			err = s.orderStore.WithinTransaction(func(tx ordercontract.Transaction) error {
				orderStore := tx.Orders()
				updates := map[string]interface{}{"updated_at": now}
				if err := orderStore.UpdateStatus(order.ID, target, updates); err != nil {
					return ErrOrderUpdateFailed
				}
				for _, child := range order.Children {
					if child.Status == target {
						continue
					}
					if !IsTransitionAllowed(child.Status, target) {
						return ErrOrderStatusInvalid
					}
					if err := orderStore.UpdateStatus(child.ID, target, updates); err != nil {
						return ErrOrderUpdateFailed
					}
				}
				return nil
			})
			if err != nil {
				if errors.Is(err, ErrOrderStatusInvalid) {
					return nil, ErrOrderStatusInvalid
				}
				return nil, ErrOrderUpdateFailed
			}
			order.Status = target
			order.UpdatedAt = now
			for i := range order.Children {
				order.Children[i].Status = target
				order.Children[i].UpdatedAt = now
			}
			if s.queueClient != nil {
				if _, err := EnqueueStatusEmailTaskIfEligible(s.orderStore, s.queueClient, s.settingService, s.defaultEmailConfig, order.ID, target); err != nil {
					logger.Warnw("order_enqueue_status_email_failed",
						"order_id", order.ID,
						"target_order_id", order.ID,
						"status", target,
						"error", err,
					)
				}
			}
			return order, nil
		default:
			return nil, ErrOrderStatusInvalid
		}
	}
	if !IsTransitionAllowed(order.Status, target) {
		return nil, ErrOrderStatusInvalid
	}
	// 子订单不能单独取消：父订单的钱包扣款与优惠券不会随之回滚，
	// 且父订单后续支付会把已取消的子订单重新置为已支付。取消须针对父订单。
	if target == constants.OrderStatusCanceled && order.ParentID != nil {
		return nil, ErrOrderStatusInvalid
	}

	now := time.Now()
	updates := map[string]interface{}{
		"updated_at": now,
	}
	if target == constants.OrderStatusCanceled {
		updates["canceled_at"] = now
	}

	if target == constants.OrderStatusCanceled {
		err = s.orderStore.WithinTransaction(func(tx ordercontract.Transaction) error {
			return s.cancelSingleOrderInTx(tx, order, target, updates)
		})
	} else {
		err = s.orderStore.UpdateStatus(order.ID, target, updates)
	}
	if err != nil {
		if errors.Is(err, ErrOrderStatusInvalid) {
			return nil, ErrOrderStatusInvalid
		}
		return nil, ErrOrderUpdateFailed
	}
	if target == constants.OrderStatusCanceled && s.affiliateSvc != nil {
		if err := s.affiliateSvc.HandleOrderCanceled(order.ID, "order_canceled_by_admin"); err != nil {
			logger.Warnw("affiliate_handle_order_canceled_failed",
				"order_id", order.ID,
				"error", err,
			)
		}
	}
	order.Status = target
	order.UpdatedAt = now
	if v, ok := updates["canceled_at"]; ok {
		if t, ok := v.(time.Time); ok {
			order.CanceledAt = &t
		}
	}
	if order.ParentID != nil {
		parentStatus, syncErr := SyncParentStatus(s.orderStore, *order.ParentID, now)
		if syncErr != nil {
			logger.Warnw("order_sync_parent_status_failed",
				"order_id", order.ID,
				"parent_order_id", *order.ParentID,
				"target_status", target,
				"error", syncErr,
			)
		} else if s.queueClient != nil {
			status := parentStatus
			if status == "" {
				status = target
			}
			if status != constants.OrderStatusCanceled {
				if _, err := EnqueueStatusEmailTaskIfEligible(s.orderStore, s.queueClient, s.settingService, s.defaultEmailConfig, *order.ParentID, status); err != nil {
					logger.Warnw("order_enqueue_status_email_failed",
						"order_id", order.ID,
						"target_order_id", *order.ParentID,
						"status", status,
						"error", err,
					)
				}
			}
		}
	} else if s.queueClient != nil && target != constants.OrderStatusCanceled {
		if _, err := EnqueueStatusEmailTaskIfEligible(s.orderStore, s.queueClient, s.settingService, s.defaultEmailConfig, order.ID, target); err != nil {
			logger.Warnw("order_enqueue_status_email_failed",
				"order_id", order.ID,
				"target_order_id", order.ID,
				"status", target,
				"error", err,
			)
		}
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

func (s *OrderService) updateUnsubmittedDirectOrderStatus(order *orderdomain.Order, target string) (*orderdomain.Order, error) {
	if order == nil || order.ParentID != nil || order.ResellerID != nil || len(order.Children) != 1 || order.PaidAt == nil {
		return nil, ErrOrderStatusInvalid
	}
	now := time.Now()
	childID := order.Children[0].ID
	var changed bool
	err := s.orderStore.WithinTransaction(func(tx ordercontract.Transaction) error {
		orderStore := tx.Orders()
		lockedParent, err := orderStore.GetByIDForUpdateWithChildren(order.ID)
		if err != nil {
			return err
		}
		if lockedParent == nil || lockedParent.ParentID != nil || lockedParent.ResellerID != nil ||
			len(lockedParent.Children) != 1 || lockedParent.Children[0].ID != childID || lockedParent.PaidAt == nil {
			return ErrOrderStatusInvalid
		}
		if lockedParent.Status == target {
			return nil
		}
		if !isUnsubmittedDirectTransitionAllowed(lockedParent.Status, target) {
			return ErrOrderStatusInvalid
		}
		lockedChild, err := orderStore.GetByIDForUpdateWithChildren(childID)
		if err != nil {
			return err
		}
		if lockedChild == nil || lockedChild.ParentID == nil || *lockedChild.ParentID != lockedParent.ID ||
			lockedChild.ResellerID != nil || lockedChild.UserID != lockedParent.UserID || lockedChild.PaidAt == nil ||
			len(lockedChild.Children) != 0 || len(lockedChild.Items) != 1 ||
			(lockedChild.Items[0].FulfillmentType != constants.FulfillmentTypeKafudaGPT && lockedChild.Items[0].FulfillmentType != constants.FulfillmentTypeAvanfinity) ||
			lockedChild.Status != lockedParent.Status {
			return ErrOrderStatusInvalid
		}
		isAvanfinity := lockedChild.Items[0].FulfillmentType == constants.FulfillmentTypeAvanfinity
		var markCompleted func() error
		if isAvanfinity {
			avRecharges := tx.Avanfinity()
			avRecord, eligible, err := avanfinitycontract.CanManageUnsubmittedOrderInTx(avRecharges, lockedChild.ID)
			if err != nil {
				return err
			}
			if !eligible {
				return ErrOrderStatusInvalid
			}
			markCompleted = func() error {
				if avanfinitycontract.MarkUnsubmittedOrderCompleted(avRecord, now) {
					return avRecharges.SaveRecharge(avRecord)
				}
				return nil
			}
		} else {
			recharges := tx.KafudaGPT()
			record, eligible, err := kafudacontract.CanManageUnsubmittedOrderInTx(recharges, lockedChild.ID)
			if err != nil {
				return err
			}
			if !eligible {
				return ErrOrderStatusInvalid
			}
			markCompleted = func() error {
				if kafudacontract.MarkUnsubmittedOrderCompleted(record, now) {
					return recharges.SaveRecharge(record)
				}
				return nil
			}
		}
		updates := map[string]interface{}{"updated_at": now}
		if err := orderStore.UpdateStatus(lockedParent.ID, target, updates); err != nil {
			return ErrOrderUpdateFailed
		}
		if err := orderStore.UpdateStatus(lockedChild.ID, target, updates); err != nil {
			return ErrOrderUpdateFailed
		}
		if target == constants.OrderStatusCompleted {
			if _, exists, err := tx.Fulfillments().FindByOrderIDForUpdate(lockedChild.ID); err != nil {
				return err
			} else if !exists {
				if err := tx.Fulfillments().Create(&fulfillmentdomain.Fulfillment{
					OrderID:     lockedChild.ID,
					Type:        constants.FulfillmentTypeManual,
					Status:      constants.FulfillmentStatusDelivered,
					DeliveredAt: &now,
					CreatedAt:   now,
					UpdatedAt:   now,
				}); err != nil {
					return err
				}
			}
			if err := markCompleted(); err != nil {
				return err
			}
		}
		changed = true
		return nil
	})
	if err != nil {
		if errors.Is(err, ErrOrderStatusInvalid) {
			return nil, ErrOrderStatusInvalid
		}
		return nil, ErrOrderUpdateFailed
	}
	order.Status = target
	order.UpdatedAt = now
	order.Children[0].Status = target
	order.Children[0].UpdatedAt = now
	if changed && s.queueClient != nil {
		if _, err := EnqueueStatusEmailTaskIfEligible(s.orderStore, s.queueClient, s.settingService, s.defaultEmailConfig, order.ID, target); err != nil {
			logger.Warnw("order_enqueue_status_email_failed",
				"order_id", order.ID,
				"target_order_id", order.ID,
				"status", target,
				"error", err,
			)
		}
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

func isUnsubmittedDirectTransitionAllowed(current, target string) bool {
	if current == target {
		return true
	}
	if target == constants.OrderStatusCompleted {
		return current == constants.OrderStatusPaid ||
			current == constants.OrderStatusFulfilling ||
			current == constants.OrderStatusPartiallyDelivered ||
			current == constants.OrderStatusDelivered
	}
	return IsTransitionAllowed(current, target)
}

func (s *OrderService) completeParentOrderInTx(tx ordercontract.Transaction, order *orderdomain.Order, now time.Time) error {
	if order == nil {
		return ErrOrderNotFound
	}
	orderStore := tx.Orders()
	updates := map[string]interface{}{"updated_at": now}
	if err := orderStore.UpdateStatus(order.ID, constants.OrderStatusCompleted, updates); err != nil {
		return ErrOrderUpdateFailed
	}
	for _, child := range order.Children {
		if child.Status == constants.OrderStatusCompleted {
			continue
		}
		if child.Status != constants.OrderStatusDelivered {
			return ErrOrderStatusInvalid
		}
		if err := orderStore.UpdateStatus(child.ID, constants.OrderStatusCompleted, updates); err != nil {
			return ErrOrderUpdateFailed
		}
	}
	return nil
}

func (s *OrderService) cancelSingleOrderInTx(tx ordercontract.Transaction, order *orderdomain.Order, target string, updates map[string]interface{}) error {
	if order == nil {
		return ErrOrderNotFound
	}
	orderStore := tx.Orders()
	locked, err := orderStore.GetByIDForUpdateWithChildren(order.ID)
	if err != nil {
		return err
	}
	if locked == nil || locked.Status != constants.OrderStatusPendingPayment || locked.PaidAt != nil || locked.ParentID != nil || len(locked.Children) != 0 {
		return ErrOrderStatusInvalid
	}
	if err := checkCancellationPayment(tx, locked.ID); err != nil {
		if errors.Is(err, errPaymentUnderReview) {
			return ErrOrderStatusInvalid
		}
		return err
	}
	locked.Fulfillment = order.Fulfillment // Preserve the association loaded for the admin response.
	*order = *locked

	productRepo := tx.Products()
	productSKURepo := tx.ProductSKUs()
	if err := orderStore.UpdateStatus(order.ID, target, updates); err != nil {
		return ErrOrderUpdateFailed
	}
	secretRepo := tx.CardSecrets()
	if err := releaseOrderSecrets(secretRepo, order.ID, order.Items); err != nil {
		return err
	}
	if err := releaseManualStockByItems(productRepo, productSKURepo, order.Items); err != nil {
		return err
	}
	if s.walletService != nil {
		if _, err := ReleaseWalletBalance(s.walletService, tx, order, constants.WalletTxnTypeOrderRefund, "订单取消退回余额"); err != nil {
			return err
		}
	}
	if target == constants.OrderStatusCanceled {
		expiredAt := time.Now()
		if v, ok := updates["canceled_at"]; ok {
			if t, ok := v.(time.Time); ok {
				expiredAt = t
			}
		}
		if _, err := tx.ExpirePendingPaymentsByOrderIDs([]uint{order.ID}, expiredAt); err != nil {
			return err
		}
	}
	return nil
}

// CancelExpiredOrder 超时取消订单
func (s *OrderService) CancelExpiredOrder(orderID uint) (*orderdomain.Order, error) {
	if orderID == 0 {
		return nil, ErrOrderNotFound
	}
	order, err := s.orderStore.GetByID(orderID)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if order.Status != constants.OrderStatusPendingPayment {
		return order, nil
	}
	if order.ExpiresAt == nil {
		return order, nil
	}
	now := time.Now()
	if order.ExpiresAt.After(now) {
		return order, nil
	}
	if order.HasQuefaHosted() && s.quefaCancelGuard != nil && !s.quefaCancelGuard(order.ID) {
		return order, nil
	}
	if err := s.cancelOrderWithChildren(order, true); err != nil {
		if errors.Is(err, errPaymentUnderReview) {
			return order, nil
		}
		return nil, err
	}
	if s.affiliateSvc != nil {
		if err := s.affiliateSvc.HandleOrderCanceled(order.ID, "order_expired_canceled"); err != nil {
			logger.Warnw("affiliate_handle_order_canceled_failed",
				"order_id", order.ID,
				"error", err,
			)
		}
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

func canCompleteParentOrder(order *orderdomain.Order) bool {
	if order == nil {
		return false
	}
	if order.Status != constants.OrderStatusDelivered {
		return false
	}
	for _, child := range order.Children {
		if child.Status != constants.OrderStatusDelivered && child.Status != constants.OrderStatusCompleted {
			return false
		}
	}
	return true
}

func IsTransitionAllowed(current, target string) bool {
	if current == target {
		return true
	}
	nexts, ok := allowedTransitions[current]
	if !ok {
		return false
	}
	return nexts[target]
}

// ReopenCanceledOrderInTx 在调用方事务内把已取消（且从未支付）的父订单重开为待支付：
// 父子订单状态回到 pending_payment，并重新占用自动发货卡密与优惠券用量。
//
// 它只做"撤销取消"，不处理支付事实；调用方必须在同一事务内紧接着把订单标记为已支付。
// 卡密库存不足时返回 ErrCardSecretInsufficient，由事务整体回滚。
// 优惠券用量不重新校验上限：订单下单时已合规，客户也已付款，不能因为名额被后来者占满而拒绝履约。
func ReopenCanceledOrderInTx(tx ordercontract.Transaction, order *orderdomain.Order, now time.Time) error {
	if tx == nil || order == nil {
		return ErrOrderNotFound
	}
	if order.ParentID != nil || order.PaidAt != nil || order.Status != constants.OrderStatusCanceled {
		return ErrOrderStatusInvalid
	}

	productRepo := tx.Products()
	if productRepo != nil {
		// Keep manual stock rows stable while checking unlimited inventory,
		// which has no reservation write to protect a surviving SKU.
		owners := order.Children
		if len(owners) == 0 {
			owners = []orderdomain.Order{*order}
		}
		var manualProductIDs []uint
		for _, owner := range owners {
			for productID := range summarizeManualStockItems(owner.Items).ByProductAll {
				manualProductIDs = append(manualProductIDs, productID)
			}
		}
		if len(manualProductIDs) > 0 {
			if err := productRepo.LockByIDs(manualProductIDs); err != nil {
				return err
			}
		}
	}
	orderStore := tx.Orders()
	reopenUpdates := func() map[string]interface{} {
		return map[string]interface{}{"canceled_at": nil, "updated_at": now}
	}
	if err := orderStore.UpdateStatus(order.ID, constants.OrderStatusPendingPayment, reopenUpdates()); err != nil {
		return ErrOrderUpdateFailed
	}
	order.Status = constants.OrderStatusPendingPayment
	order.CanceledAt = nil
	order.UpdatedAt = now

	// 重新占用自动发货卡密与人工库存：取消时两者都已释放。
	// 人工库存必须在这里重新占用，否则随后 markOrderPaid 的 ConsumeManualStock 只看 locked 总量，
	// 会扣掉其他待支付订单占着的库存。库存不足时整体回滚。
	secretRepo := tx.CardSecrets()
	productSKURepo := tx.ProductSKUs()
	if len(order.Children) > 0 {
		for idx := range order.Children {
			child := &order.Children[idx]
			if err := orderStore.UpdateStatus(child.ID, constants.OrderStatusPendingPayment, reopenUpdates()); err != nil {
				return ErrOrderUpdateFailed
			}
			child.Status = constants.OrderStatusPendingPayment
			child.CanceledAt = nil
			child.UpdatedAt = now
			if err := reserveAutoSecretsByItems(secretRepo, child.ID, child.Items, now); err != nil {
				return err
			}
			if err := reserveManualStockByItems(productRepo, productSKURepo, child.Items); err != nil {
				return err
			}
		}
	} else {
		if err := reserveAutoSecretsByItems(secretRepo, order.ID, order.Items, now); err != nil {
			return err
		}
		if err := reserveManualStockByItems(productRepo, productSKURepo, order.Items); err != nil {
			return err
		}
	}

	return restoreCouponUsageInTx(tx, order, now)
}

// reserveAutoSecretsByItems 为自动发货订单项占用可用卡密。
// 先释放该订单名下残留的占用，避免与新占用叠加造成泄漏。
func reserveAutoSecretsByItems(secretRepo cardsecretcontract.Repository, ownerOrderID uint, items []orderdomain.OrderItem, now time.Time) error {
	if err := releaseOrderSecrets(secretRepo, ownerOrderID, items); err != nil {
		return err
	}
	for _, item := range items {
		if strings.TrimSpace(item.FulfillmentType) != constants.FulfillmentTypeAuto {
			continue
		}
		if item.ProductID == 0 || item.Quantity <= 0 {
			continue
		}
		rows, err := secretRepo.ListAvailableByProductForUpdate(item.ProductID, item.SKUID, item.Quantity)
		if err != nil {
			return err
		}
		if len(rows) < item.Quantity {
			return ErrCardSecretInsufficient
		}
		ids := make([]uint, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		affected, err := secretRepo.Reserve(ids, ownerOrderID, now)
		if err != nil {
			return err
		}
		if int(affected) != len(ids) {
			return ErrCardSecretInsufficient
		}
	}
	return nil
}

func releaseOrderSecrets(secretRepo cardsecretcontract.Repository, orderID uint, items []orderdomain.OrderItem) error {
	// Direct recharge orders never reserve card secrets.
	if len(items) == 1 && constants.IsDirectRechargeFulfillment(items[0].FulfillmentType) {
		return nil
	}
	_, err := secretRepo.ReleaseByOrder(orderID)
	return err
}

// restoreCouponUsageInTx 恢复取消订单时回滚掉的优惠券使用记录与计数。
// 已存在使用记录（例如单订单取消并未回滚优惠券）或优惠券已被删除时不重复处理。
func restoreCouponUsageInTx(tx ordercontract.Transaction, order *orderdomain.Order, now time.Time) error {
	if order.CouponID == nil || *order.CouponID == 0 {
		return nil
	}
	usageRepo := tx.CouponUsages()
	usages, err := usageRepo.ListByOrderID(order.ID)
	if err != nil {
		return err
	}
	if len(usages) > 0 {
		return nil
	}
	couponRepo := tx.Coupons()
	coupon, err := couponRepo.GetByIDForUpdate(*order.CouponID)
	if err != nil {
		return err
	}
	if coupon == nil {
		return nil
	}
	if err := usageRepo.Create(&coupondomain.CouponUsage{
		CouponID:       coupon.ID,
		UserID:         order.UserID,
		OrderID:        order.ID,
		DiscountAmount: order.DiscountAmount,
		CreatedAt:      now,
	}); err != nil {
		return err
	}
	return couponRepo.IncrementUsedCount(coupon.ID, 1)
}
