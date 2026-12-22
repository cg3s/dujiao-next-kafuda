package application

import (
	"errors"
	"net/mail"
	"strings"
	"time"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	"github.com/dujiao-next/internal/constants"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/telegramidentity"
)

// SyncParentStatus 汇总父订单状态并写入
func SyncParentStatus(orderStore ordercontract.Store, parentID uint, now time.Time) (string, error) {
	if parentID == 0 {
		return "", nil
	}
	parent, err := orderStore.GetByID(parentID)
	if err != nil {
		return "", err
	}
	if parent == nil || parent.ParentID != nil {
		return "", nil
	}
	if parent.Status == constants.OrderStatusCanceled {
		return parent.Status, nil
	}
	newStatus := CalcParentStatus(parent.Children, parent.Status)
	if newStatus == "" || newStatus == parent.Status {
		return parent.Status, nil
	}
	updates := map[string]interface{}{
		"updated_at": now,
	}
	if err := orderStore.UpdateStatus(parent.ID, newStatus, updates); err != nil {
		return "", err
	}
	return newStatus, nil
}

func CalcParentStatus(children []orderdomain.Order, currentStatus string) string {
	if currentStatus == constants.OrderStatusRefundPending {
		return currentStatus
	}
	if len(children) == 0 {
		return currentStatus
	}
	var deliveredCount int
	var completedCount int
	var canceledCount int
	var refundedCount int
	var partiallyRefundedCount int
	var paidCount int
	var pendingCount int
	var fulfillingCount int
	for _, child := range children {
		switch strings.ToLower(strings.TrimSpace(child.Status)) {
		case constants.OrderStatusCanceled:
			canceledCount++
		case constants.OrderStatusRefunded:
			refundedCount++
		case constants.OrderStatusPartiallyRefunded:
			partiallyRefundedCount++
		case constants.OrderStatusCompleted:
			completedCount++
		case constants.OrderStatusDelivered:
			deliveredCount++
		case constants.OrderStatusPaid:
			paidCount++
		case constants.OrderStatusFulfilling:
			fulfillingCount++
		case constants.OrderStatusPendingPayment:
			pendingCount++
		}
	}
	if canceledCount == len(children) {
		return constants.OrderStatusCanceled
	}
	if refundedCount == len(children) {
		return constants.OrderStatusRefunded
	}
	if refundedCount > 0 || partiallyRefundedCount > 0 {
		return constants.OrderStatusPartiallyRefunded
	}
	if completedCount == len(children) {
		return constants.OrderStatusCompleted
	}
	if deliveredCount+completedCount == len(children) {
		return constants.OrderStatusDelivered
	}
	if deliveredCount+completedCount > 0 {
		return constants.OrderStatusPartiallyDelivered
	}
	if fulfillingCount > 0 {
		return constants.OrderStatusFulfilling
	}
	if paidCount > 0 {
		return constants.OrderStatusPaid
	}
	if pendingCount > 0 {
		return constants.OrderStatusPendingPayment
	}
	return currentStatus
}

// UpdateOrderInvoiceStatus 管理员更新已申请开票订单的开票状态（pending / issued / voided）。
func (s *OrderService) UpdateOrderInvoiceStatus(orderID uint, status string) (*orderdomain.Order, error) {
	if orderID == 0 || s.orderStore == nil {
		return nil, ErrOrderNotFound
	}
	normalized := strings.ToLower(strings.TrimSpace(status))
	switch normalized {
	case constants.OrderInvoiceStatusPending, constants.OrderInvoiceStatusIssued, constants.OrderInvoiceStatusVoided:
	default:
		return nil, ErrOrderInvoiceStatusInvalid
	}
	order, err := s.orderStore.GetByID(orderID)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if !order.InvoiceRequested {
		return nil, ErrOrderInvoiceStatusInvalid
	}
	now := time.Now()
	if err := s.orderStore.WithinTransaction(func(tx ordercontract.Transaction) error {
		locked, e := tx.Orders().GetByIDForUpdateWithChildren(order.ID)
		if e != nil {
			return e
		}
		if locked == nil || normalized == constants.OrderInvoiceStatusIssued && (locked.Status == constants.OrderStatusRefundPending || !locked.RefundedAmount.IsZero()) {
			return ErrOrderInvoiceStatusInvalid
		}
		return tx.Orders().UpdateFields(order.ID, map[string]interface{}{
			"invoice_status": normalized,
			"updated_at":     now,
		})
	}); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	updated, err := s.orderStore.GetByID(order.ID)
	if err == nil && updated != nil {
		return updated, nil
	}
	order.InvoiceStatus = normalized
	order.UpdatedAt = now
	return order, nil
}

// UpdateOrderInvoiceInfoInput 描述管理员人工修改开票信息的输入。
type UpdateOrderInvoiceInfoInput struct {
	InvoiceType string
	Title       string
	TaxNo       string
	Email       string
	Remark      string
}

// UpdateOrderInvoiceInfo 管理员人工修改已申请开票订单的开票抬头、税号、收票邮箱与备注，
// 同时保留已上传的电子发票文件及邮件发送记录等服务端元数据。
func (s *OrderService) UpdateOrderInvoiceInfo(orderID uint, input UpdateOrderInvoiceInfoInput) (*orderdomain.Order, error) {
	if orderID == 0 || s.orderStore == nil {
		return nil, ErrOrderNotFound
	}
	order, err := s.orderStore.GetByID(orderID)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if !order.InvoiceRequested {
		return nil, ErrOrderInvoiceStatusInvalid
	}

	var invoiceType string
	if strings.TrimSpace(input.InvoiceType) != "" {
		normalized, ok := normalizeInvoiceType(input.InvoiceType)
		if !ok {
			return nil, ErrInvoiceInfoInvalid
		}
		invoiceType = normalized
	} else if existing, ok := normalizeInvoiceType(order.InvoiceInfoJSON["invoice_type"]); ok {
		invoiceType = existing
	} else {
		invoiceType = constants.OrderInvoiceTypeNormal
	}

	title := trimInvoiceRuneLimit(input.Title, 120)
	taxNo := trimInvoiceRuneLimit(input.TaxNo, 64)
	email := trimInvoiceRuneLimit(input.Email, 160)
	remark := trimInvoiceRuneLimit(input.Remark, 300)
	if title == "" || taxNo == "" || email == "" || telegramidentity.IsPlaceholderEmail(email) {
		return nil, ErrInvoiceInfoInvalid
	}
	parsed, err := mail.ParseAddress(email)
	if err != nil || parsed == nil || !strings.Contains(parsed.Address, "@") {
		return nil, ErrInvoiceInfoInvalid
	}
	email = parsed.Address

	nextInfo := make(jsonmap.JSON, len(order.InvoiceInfoJSON)+5)
	for k, v := range order.InvoiceInfoJSON {
		nextInfo[k] = v
	}
	nextInfo["invoice_type"] = invoiceType
	nextInfo["title"] = title
	nextInfo["tax_no"] = taxNo
	nextInfo["email"] = email
	nextInfo["remark"] = remark

	now := time.Now()
	if err := s.orderStore.UpdateFields(order.ID, map[string]interface{}{
		"invoice_info_json": nextInfo,
		"updated_at":        now,
	}); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	updated, err := s.orderStore.GetByID(order.ID)
	if err == nil && updated != nil {
		return updated, nil
	}
	order.InvoiceInfoJSON = nextInfo
	order.UpdatedAt = now
	return order, nil
}

func isPaidStatusForOrderInvoiceReissue(status string) bool {
	switch status {
	case constants.OrderStatusPaid, constants.OrderStatusFulfilling, constants.OrderStatusPartiallyDelivered, constants.OrderStatusDelivered, constants.OrderStatusCompleted:
		return true
	}
	return false
}

// UpdateOrderInvoiceReissue 管理员对指定已支付父订单单独开启或关闭补开发票（可绕过商品开票关闭限制）。
func (s *OrderService) UpdateOrderInvoiceReissue(orderID uint, enabled bool, channelIDs []uint) (*orderdomain.Order, error) {
	if orderID == 0 || s.orderStore == nil {
		return nil, ErrOrderNotFound
	}
	var encoded string
	if enabled && len(channelIDs) > 0 {
		unique := make([]uint, 0, len(channelIDs))
		seen := make(map[uint]struct{}, len(channelIDs))
		for _, id := range channelIDs {
			if id == 0 {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			unique = append(unique, id)
		}
		encoded = orderdomain.EncodeInvoiceReissueChannelIDs(unique)
	}

	now := time.Now()
	if err := s.orderStore.WithinTransaction(func(tx ordercontract.Transaction) error {
		locked, err := tx.Orders().GetByIDForUpdateWithChildren(orderID)
		if err != nil {
			return err
		}
		if locked == nil {
			return ErrOrderNotFound
		}
		if locked.ParentID != nil || locked.ResellerID != nil ||
			locked.InvoiceRequested || locked.InvoiceStatus != "" || locked.InvoiceReissueNo != "" || !locked.InvoiceFeeAmount.Decimal.IsZero() {
			return ErrOrderInvoiceStatusInvalid
		}
		if enabled {
			if locked.PaidAt == nil || !locked.TotalAmount.Decimal.IsPositive() || !locked.RefundedAmount.Decimal.IsZero() || !isPaidStatusForOrderInvoiceReissue(locked.Status) {
				return ErrOrderInvoiceStatusInvalid
			}
			for _, child := range locked.Children {
				if !isPaidStatusForOrderInvoiceReissue(child.Status) || !child.RefundedAmount.Decimal.IsZero() {
					return ErrOrderInvoiceStatusInvalid
				}
			}
		}
		return tx.Orders().UpdateFields(locked.ID, map[string]interface{}{
			"invoice_reissue_enabled":             enabled,
			"invoice_reissue_payment_channel_ids": encoded,
			"updated_at":                          now,
		})
	}); err != nil {
		if errors.Is(err, ErrOrderNotFound) || errors.Is(err, ErrOrderInvoiceStatusInvalid) {
			return nil, err
		}
		return nil, ErrOrderUpdateFailed
	}

	updated, err := s.orderStore.GetByID(orderID)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if updated == nil {
		return nil, ErrOrderNotFound
	}
	return updated, nil
}
