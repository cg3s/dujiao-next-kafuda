package refund

import (
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

// applyParentRefundChildStatusUpdates 根据父订单退款结果统一更新子订单状态。
// 规则:子订单退款状态始终跟随父订单,避免分支逻辑造成状态混乱。
//
// orderStore 必须来自订单工作单元，确保父子状态在同一事务中更新。
func applyParentRefundChildStatusUpdates(orderStore ordercontract.Store, parentOrderID uint, parentTargetStatus string, now time.Time) error {
	if orderStore == nil || parentOrderID == 0 {
		return nil
	}

	target := strings.ToLower(strings.TrimSpace(parentTargetStatus))
	if target != constants.OrderStatusPartiallyRefunded && target != constants.OrderStatusRefunded {
		return nil
	}

	affected, err := orderStore.UpdateChildrenStatus(parentOrderID, target, now)
	if err != nil {
		return err
	}
	if affected > 0 {
		logger.Debugw("refund_child_status_propagated",
			"parent_order_id", parentOrderID,
			"target_status", target,
			"rows_affected", affected,
		)
	}
	return nil
}

// reserveParentRefund 子订单退款同时受父订单剩余可退金额约束，并累加到父订单已退金额。
// 仅在本次退款用尽父订单剩余金额时返回父订单 ID，供事务提交后回收该单的抽奖机会。
// 子单全部退款时父单仍可能有发票附加费未退，不能只依据子单状态判断。
func reserveParentRefund(orderStore ordercontract.Store, order *orderdomain.Order, amount decimal.Decimal, now time.Time) (uint, error) {
	if order == nil {
		return 0, nil
	}
	parent := order
	child := order.ParentID != nil && *order.ParentID > 0
	if child {
		var err error
		parent, err = orderStore.GetByIDForUpdate(*order.ParentID)
		if err != nil {
			return 0, err
		}
		if parent == nil {
			return 0, ErrOrderNotFound
		}
		if parent.Status == constants.OrderStatusRefundPending {
			return 0, ErrOrderStatusInvalid
		}
		if parent.InvoiceRequested && parent.InvoiceStatus == constants.OrderInvoiceStatusIssued {
			return 0, ErrOrderInvoiceIssuedRefundBlocked
		}
	}
	parentRefunded := parent.RefundedAmount.Decimal.Round(2)
	remaining := parent.TotalAmount.Decimal.Sub(parentRefunded).Round(2)
	if amount.GreaterThan(remaining) {
		return 0, walletcontract.ErrRefundExceeded
	}
	if child {
		if err := orderStore.UpdateFields(parent.ID, map[string]interface{}{
			"refunded_amount": money.FromDecimal(parentRefunded.Add(amount).Round(2)),
			"updated_at":      now,
		}); err != nil {
			return 0, err
		}
	}
	if amount.Equal(remaining) {
		return parent.ID, nil
	}
	return 0, nil
}
