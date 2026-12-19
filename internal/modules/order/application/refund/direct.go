package refund

import (
	"time"

	"github.com/dujiao-next/internal/constants"
	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	avanfinitydomain "github.com/dujiao-next/internal/modules/avanfinity/domain"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
)

// validateDirectRefund runs with the payment order already locked. Lock its
// fulfillment child before the recharge and attempt, as upstream completion does.
func validateDirectRefund(tx ordercontract.Transaction, parent *orderdomain.Order, confirmedAttemptID uint) error {
	if parent.Status == constants.OrderStatusRefundPending {
		return ErrOrderStatusInvalid
	}
	if parent.HasQuefaHosted() {
		return validateQuefaRefund(tx, parent)
	}
	if !parent.HasDirectRecharge() && confirmedAttemptID == 0 {
		return nil
	}
	if parent.ParentID != nil || parent.ResellerID != nil ||
		parent.PaidAt == nil || !parent.RefundedAmount.IsZero() || len(parent.Children) != 1 ||
		(parent.Status != constants.OrderStatusPaid && parent.Status != constants.OrderStatusFulfilling) {
		return ErrOrderStatusInvalid
	}
	child, err := tx.Orders().GetByIDForUpdateWithChildren(parent.Children[0].ID)
	if err != nil {
		return err
	}
	if child == nil || child.ParentID == nil || *child.ParentID != parent.ID || child.ResellerID != nil ||
		child.UserID != parent.UserID || child.PaidAt == nil || !child.RefundedAmount.IsZero() || child.Status != parent.Status ||
		len(child.Children) != 0 || len(child.Items) != 1 ||
		(child.Items[0].FulfillmentType != constants.FulfillmentTypeKafudaGPT && child.Items[0].FulfillmentType != constants.FulfillmentTypeAvanfinity) {
		return ErrOrderStatusInvalid
	}
	if child.Items[0].FulfillmentType == constants.FulfillmentTypeAvanfinity {
		recharges := tx.Avanfinity()
		if confirmedAttemptID == 0 {
			_, eligible, err := avanfinitycontract.CanManageUnsubmittedOrderInTx(recharges, child.ID)
			if err != nil {
				return err
			}
			if !eligible {
				return ErrOrderStatusInvalid
			}
		} else {
			record, err := recharges.GetRechargeForUpdate(child.ID)
			if err != nil {
				return err
			}
			if record == nil || record.OrderID != child.ID || record.CurrentAttemptID == nil || *record.CurrentAttemptID != confirmedAttemptID {
				return ErrOrderStatusInvalid
			}
			attempt, err := recharges.GetAttemptForUpdate(confirmedAttemptID)
			if err != nil {
				return err
			}
			if !avanfinitydomain.CanResolveManualAttempt(record, attempt) {
				return ErrOrderStatusInvalid
			}
		}
	} else {
		recharges := tx.KafudaGPT()
		if confirmedAttemptID == 0 {
			_, eligible, err := kafudacontract.CanManageUnsubmittedOrderInTx(recharges, child.ID)
			if err != nil {
				return err
			}
			if !eligible {
				return ErrOrderStatusInvalid
			}
		} else {
			record, err := recharges.GetRechargeForUpdate(child.ID)
			if err != nil {
				return err
			}
			if record == nil || record.OrderID != child.ID || record.CurrentAttemptID == nil || *record.CurrentAttemptID != confirmedAttemptID {
				return ErrOrderStatusInvalid
			}
			attempt, err := recharges.GetAttemptForUpdate(confirmedAttemptID)
			if err != nil {
				return err
			}
			if !kafudacontract.CanResolveManualAttempt(record, attempt) {
				return ErrOrderStatusInvalid
			}
		}
	}
	_, exists, err := tx.Fulfillments().FindByOrderIDForUpdate(child.ID)
	if err != nil {
		return err
	}
	if exists {
		return ErrOrderStatusInvalid
	}
	return nil
}

func validateQuefaRefund(tx ordercontract.Transaction, parent *orderdomain.Order) error {
	if parent == nil || parent.ParentID != nil || parent.ResellerID != nil ||
		parent.PaidAt == nil || len(parent.Children) != 1 ||
		(parent.Status != constants.OrderStatusPaid && parent.Status != constants.OrderStatusFulfilling) {
		return ErrOrderStatusInvalid
	}
	child, err := tx.Orders().GetByIDForUpdateWithChildren(parent.Children[0].ID)
	if err != nil {
		return err
	}
	if child == nil || child.ParentID == nil || *child.ParentID != parent.ID ||
		child.Status == constants.OrderStatusCompleted || child.Status == constants.OrderStatusRefunded {
		return ErrOrderStatusInvalid
	}
	_, exists, err := tx.Fulfillments().FindByOrderIDForUpdate(child.ID)
	if err != nil {
		return err
	}
	if exists {
		return ErrOrderStatusInvalid
	}
	qOrder, err := tx.Quefa().GetOrderByOrderIDForUpdate(child.ID)
	if err != nil {
		return err
	}
	if !quefacontract.CanRefundShopOrder(qOrder) {
		return ErrOrderStatusInvalid
	}
	if quefacontract.MarkOrderRefunded(qOrder, time.Now().UTC()) {
		if err := tx.Quefa().SaveOrder(qOrder); err != nil {
			return err
		}
	}
	return nil
}
