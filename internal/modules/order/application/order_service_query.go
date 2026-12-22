package application

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	"github.com/dujiao-next/internal/constants"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/telegramidentity"

	"github.com/shopspring/decimal"
)

// GuestClaimCodes 复用账号验证码的发送间隔、尝试上限、过期和单次核销。
type GuestClaimCodes interface {
	SendGuestOrderCode(ctx context.Context, email string, orderID, userID uint, locale string) (int, error)
	VerifyGuestOrderCode(email string, orderID, userID uint, code string) error
}

var (
	ErrGuestClaimCodeInvalid  = errors.New("guest claim verification failed")
	ErrGuestClaimCodeSend     = errors.New("guest claim verification unavailable")
	ErrGuestClaimCodeFrequent = errors.New("guest claim verification throttled")
)

func validClaimTenant(tenant resellercontract.TenantContext) bool {
	return (tenant.IsMain && tenant.ResellerID == nil && !tenant.Unavailable) || (tenant.IsReseller() && *tenant.ResellerID != 0)
}

// ClaimVerifiedGuestOrders 仅由本次已验证邮箱所有权的注册或首次绑邮箱流程调用。
func (s *OrderService) ClaimVerifiedGuestOrders(tenant resellercontract.TenantContext, userID uint, email string) (int, error) {
	email, err := normalizeGuestEmail(email)
	if err != nil || !validClaimTenant(tenant) || userID == 0 || telegramidentity.IsPlaceholderEmail(email) {
		return 0, ErrGuestOrderNotFound
	}
	return s.orderStore.ClaimVerifiedGuestOrders(email, userID, orderScopeFromTenant(tenant))
}

// 跨邮箱绑定在发码和核销前都验证订单密码，归属更新时在事务内复查会员和订单。
func (s *OrderService) guestClaimChallenge(tenant resellercontract.TenantContext, orderNo string, userID uint, email, password string) (uint, string, error) {
	if s.guestClaimCodes == nil || s.userRepo == nil || !validClaimTenant(tenant) || userID == 0 || orderNo == "" || len(orderNo) > 64 ||
		password == "" || len(password) > 256 || len(email) > 320 || telegramidentity.IsPlaceholderEmail(email) {
		return 0, "", ErrGuestOrderNotFound
	}
	user, err := s.userRepo.GetByID(userID)
	if err != nil || user == nil || user.Status != constants.UserStatusActive || user.EmailVerifiedAt == nil {
		return 0, "", ErrGuestOrderNotFound
	}
	target, err := normalizeGuestEmail(user.Email)
	if err != nil || target == email || telegramidentity.IsPlaceholderEmail(target) {
		return 0, "", ErrGuestOrderNotFound
	}
	o, err := s.orderStore.GetByOrderNoAndGuestScoped(orderNo, email, password, orderScopeFromTenant(tenant))
	if err != nil || o == nil {
		return 0, "", ErrGuestOrderNotFound
	}
	if !o.CanClaimGuestOrder() {
		return 0, "", ErrOrderStatusInvalid
	}
	return o.ID, target, nil
}

func (s *OrderService) SendGuestClaimCode(ctx context.Context, tenant resellercontract.TenantContext, orderNo string, userID uint, email, password, locale string) (int, error) {
	email, err := normalizeGuestEmail(email)
	if err != nil {
		return 0, ErrGuestOrderNotFound
	}
	id, _, err := s.guestClaimChallenge(tenant, strings.TrimSpace(orderNo), userID, email, strings.TrimSpace(password))
	if err != nil {
		return 0, err
	}
	interval, err := s.guestClaimCodes.SendGuestOrderCode(ctx, email, id, userID, locale)
	if err != nil {
		if interval > 0 {
			return 0, ErrGuestClaimCodeFrequent
		}
		return 0, ErrGuestClaimCodeSend
	}
	return interval, nil
}

// ClaimGuestOrder 将一笔已支付的游客订单绑定到当前登录的会员。
func (s *OrderService) ClaimGuestOrder(tenant resellercontract.TenantContext, orderNo string, userID uint, email, password, code string) error {
	orderNo = strings.TrimSpace(orderNo)
	password = strings.TrimSpace(password)
	email, err := normalizeGuestEmail(email)
	if err != nil || email == "" || len(email) > 320 || userID == 0 || orderNo == "" || len(orderNo) > 64 ||
		password == "" || len(password) > 256 || !validClaimTenant(tenant) {
		return ErrGuestOrderNotFound
	}
	targetEmail := email
	if code = strings.TrimSpace(code); code != "" {
		id, target, checkErr := s.guestClaimChallenge(tenant, orderNo, userID, email, password)
		if checkErr != nil {
			return checkErr
		}
		if err := s.guestClaimCodes.VerifyGuestOrderCode(email, id, userID, code); err != nil {
			return ErrGuestClaimCodeInvalid
		}
		targetEmail = target
	}
	err = s.orderStore.ClaimGuestOrder(orderNo, email, password, targetEmail, userID, orderScopeFromTenant(tenant))
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ordercontract.ErrGuestClaimRejected):
		return ErrGuestOrderNotFound
	case errors.Is(err, ordercontract.ErrGuestClaimStatus):
		return ErrOrderStatusInvalid
	default:
		return ErrOrderUpdateFailed
	}
}

// BuildLocalRefundRecordsForOrder 构建订单关联的本地退款记录列表。
// 仅返回本地 order_refund_records 数据，不透传更上游退款记录。
func (s *OrderService) BuildLocalRefundRecordsForOrder(order *orderdomain.Order) ([]jsonmap.JSON, error) {
	recordsJSON := make([]jsonmap.JSON, 0)
	if order == nil || s.orderStore == nil {
		return recordsJSON, nil
	}

	idSet := make(map[uint]struct{}, 4)
	idSet[order.ID] = struct{}{}
	if order.ParentID != nil && *order.ParentID > 0 {
		idSet[*order.ParentID] = struct{}{}
	}
	for i := range order.Children {
		if order.Children[i].ID > 0 {
			idSet[order.Children[i].ID] = struct{}{}
		}
	}

	orderIDs := make([]uint, 0, len(idSet))
	for id := range idSet {
		orderIDs = append(orderIDs, id)
	}

	records, err := s.orderStore.ListRefundRecordsByOrderIDs(orderIDs)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return recordsJSON, nil
	}

	sort.SliceStable(records, func(i, j int) bool {
		if records[i].CreatedAt.Equal(records[j].CreatedAt) {
			return records[i].ID < records[j].ID
		}
		return records[i].CreatedAt.Before(records[j].CreatedAt)
	})

	recordsJSON = make([]jsonmap.JSON, 0, len(records))
	for idx, record := range records {
		recordsJSON = append(recordsJSON, jsonmap.JSON{
			// 不暴露内部退款主键，统一返回列表序号。
			"id":          idx + 1,
			"user_id":     record.UserID,
			"guest_email": record.GuestEmail,
			"order_id":    record.OrderID,
			"type":        record.Type,
			"amount":      record.Amount,
			"currency":    record.Currency,
			"remark":      record.Remark,
			"created_at":  record.CreatedAt,
			"updated_at":  record.UpdatedAt,
		})
	}
	return recordsJSON, nil
}

// ensureOrderCanceledIfExpired 读取时懒同步过期订单状态
func (s *OrderService) ensureOrderCanceledIfExpired(order *orderdomain.Order) error {
	if order == nil {
		return nil
	}
	if order.Status != constants.OrderStatusPendingPayment {
		return nil
	}
	if order.ExpiresAt == nil {
		return nil
	}
	if order.ExpiresAt.After(time.Now()) {
		return nil
	}
	if order.HasQuefaHosted() && s.quefaLazyExpireHook != nil && s.quefaLazyExpireHook(order.ID) {
		// Never issue synchronous upstream HTTP inside order list/detail GET; async worker verifies upstream state.
		return nil
	}
	if err := s.cancelOrderWithChildren(order, true); err != nil {
		if errors.Is(err, errPaymentUnderReview) {
			return nil
		}
		return err
	}
	return nil
}

// ensureOrdersCanceledIfExpired 批量懒同步过期订单状态
func (s *OrderService) ensureOrdersCanceledIfExpired(orders []orderdomain.Order) error {
	if len(orders) == 0 {
		return nil
	}
	for i := range orders {
		if err := s.ensureOrderCanceledIfExpired(&orders[i]); err != nil {
			return err
		}
	}
	return nil
}

// expectedRefundStatus 根据订单总额与已退款金额计算应处于的退款状态。
func expectedRefundStatus(order *orderdomain.Order) string {
	if order == nil {
		return ""
	}
	if strings.ToLower(strings.TrimSpace(order.Status)) == constants.OrderStatusCanceled {
		return ""
	}
	if order.PaidAt == nil {
		return ""
	}
	total := order.TotalAmount.Decimal.Round(2)
	if total.LessThanOrEqual(decimal.Zero) {
		return ""
	}
	refunded := order.RefundedAmount.Decimal.Round(2)
	if refunded.LessThanOrEqual(decimal.Zero) {
		return ""
	}
	if refunded.GreaterThanOrEqual(total) {
		return constants.OrderStatusRefunded
	}
	return constants.OrderStatusPartiallyRefunded
}

// resolvedParentStatus 计算父订单当前应同步的状态（优先退款状态）。
func resolvedParentStatus(order *orderdomain.Order) string {
	if order == nil {
		return ""
	}
	if refundStatus := expectedRefundStatus(order); refundStatus != "" {
		return refundStatus
	}
	return CalcParentStatus(order.Children, order.Status)
}

// ensureSingleOrderRefundStatusSynced 懒同步单条订单退款状态到最新值。
func (s *OrderService) ensureSingleOrderRefundStatusSynced(order *orderdomain.Order, now time.Time) (bool, error) {
	target := expectedRefundStatus(order)
	if target == "" || strings.EqualFold(strings.TrimSpace(order.Status), target) {
		return false, nil
	}
	if err := s.orderStore.UpdateStatus(order.ID, target, map[string]interface{}{
		"updated_at": now,
	}); err != nil {
		return false, err
	}
	order.Status = target
	order.UpdatedAt = now
	return true, nil
}

// ensureOrderRefundStatusSynced 读取时懒同步退款相关状态
func (s *OrderService) ensureOrderRefundStatusSynced(order *orderdomain.Order) error {
	if order == nil {
		return nil
	}

	now := time.Now()
	orderChanged, err := s.ensureSingleOrderRefundStatusSynced(order, now)
	if err != nil {
		return err
	}

	for i := range order.Children {
		changed, childErr := s.ensureSingleOrderRefundStatusSynced(&order.Children[i], now)
		if childErr != nil {
			return childErr
		}
		if changed {
			orderChanged = true
		}
	}

	if len(order.Children) > 0 {
		parentStatus := resolvedParentStatus(order)
		if !strings.EqualFold(strings.TrimSpace(order.Status), parentStatus) {
			if err := s.orderStore.UpdateStatus(order.ID, parentStatus, map[string]interface{}{
				"updated_at": now,
			}); err != nil {
				return err
			}
			order.Status = parentStatus
			order.UpdatedAt = now
		}
		return nil
	}

	if order.ParentID != nil && orderChanged {
		if _, err := SyncParentStatus(s.orderStore, *order.ParentID, now); err != nil {
			return err
		}
	}
	return nil
}

// ensureOrdersRefundStatusSynced 批量懒同步退款相关状态
func (s *OrderService) ensureOrdersRefundStatusSynced(orders []orderdomain.Order) error {
	if len(orders) == 0 {
		return nil
	}
	for i := range orders {
		if err := s.ensureOrderRefundStatusSynced(&orders[i]); err != nil {
			return err
		}
	}
	return nil
}

// GetOrderByUser 获取订单详情
func (s *OrderService) GetOrderByUser(orderID uint, userID uint) (*orderdomain.Order, error) {
	order, err := s.orderStore.GetByIDAndUser(orderID, userID)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// GetOrderByUserForTenant 获取当前租户上下文中的用户订单详情。
func (s *OrderService) GetOrderByUserForTenant(tenant resellercontract.TenantContext, orderID uint, userID uint) (*orderdomain.Order, error) {
	order, err := s.orderStore.GetByIDAndUserScoped(orderID, userID, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// GetOrderByUserOrderNo 按订单号获取用户订单详情
func (s *OrderService) GetOrderByUserOrderNo(orderNo string, userID uint) (*orderdomain.Order, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return nil, ErrOrderNotFound
	}
	order, err := s.orderStore.GetByOrderNoAndUser(orderNo, userID)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// 商品开关对历史订单同样生效。商品已删除或读取失败时仅隐藏入口，不阻断查单。
func (s *OrderService) fillChatGPTBilling(order *orderdomain.Order) {
	if order.Status != constants.OrderStatusCompleted || order.PaidAt == nil || len(order.Items) != 1 || s.productRepo == nil {
		return
	}
	item := order.Items[0]
	if !constants.IsDirectRechargeFulfillment(item.FulfillmentType) || item.ProductID == 0 {
		return
	}
	products, err := s.productRepo.ListByIDs([]uint{item.ProductID})
	if err == nil && len(products) == 1 {
		enabled := products[0].ChatGPTBilling
		order.ChatGPTBilling = enabled == nil || *enabled
	}
}

// GetOrderByUserOrderNoForTenant 按订单号获取当前租户上下文中的用户订单详情。
func (s *OrderService) GetOrderByUserOrderNoForTenant(tenant resellercontract.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error) {
	return s.getUserOrderForTenant(tenant, orderNo, userID, true)
}

// GetUserOrderSnapshotForTenant 仅读取已保存的用户订单，不触发过期取消或退款状态同步。
func (s *OrderService) GetUserOrderSnapshotForTenant(tenant resellercontract.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error) {
	if userID == 0 {
		return nil, ErrOrderNotFound
	}
	return s.getUserOrderForTenant(tenant, orderNo, userID, false)
}

func (s *OrderService) getUserOrderForTenant(tenant resellercontract.TenantContext, orderNo string, userID uint, syncStatus bool) (*orderdomain.Order, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return nil, ErrOrderNotFound
	}
	order, err := s.orderStore.GetByOrderNoAndUserScoped(orderNo, userID, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if syncStatus {
		if err := s.ensureOrderCanceledIfExpired(order); err != nil {
			return nil, ErrOrderUpdateFailed
		}
		if err := s.ensureOrderRefundStatusSynced(order); err != nil {
			return nil, ErrOrderUpdateFailed
		}
	}
	FillOrderItemsFromChildren(order)
	s.fillChatGPTBilling(order)
	return order, nil
}

// GetOrderForDeliveryAssist 管理员按订单号读取与买家视角一致的订单详情，不触发状态写操作。
func (s *OrderService) GetOrderForDeliveryAssist(orderNo string) (*orderdomain.Order, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" || s.orderStore == nil {
		return nil, ErrOrderNotFound
	}
	order, err := s.orderStore.GetByOrderNo(orderNo)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	FillOrderItemsFromChildren(order)
	s.fillChatGPTBilling(order)
	return order, nil
}

// GetAnyOrderByUserOrderNoForTenant 支持父订单或子订单号获取当前租户上下文中的用户订单。
func (s *OrderService) GetAnyOrderByUserOrderNoForTenant(tenant resellercontract.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderNo == "" {
		return nil, ErrOrderNotFound
	}
	order, err := s.orderStore.GetAnyByOrderNoAndUserScoped(orderNo, userID, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// GetOrderByGuest 获取游客订单详情
func (s *OrderService) GetOrderByGuest(orderID uint, email, password string) (*orderdomain.Order, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	order, err := s.orderStore.GetByIDAndGuest(orderID, email, password)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrGuestOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// GetOrderByGuestForTenant 获取当前租户上下文中的游客订单详情。
func (s *OrderService) GetOrderByGuestForTenant(tenant resellercontract.TenantContext, orderID uint, email, password string) (*orderdomain.Order, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	order, err := s.orderStore.GetByIDAndGuestScoped(orderID, email, password, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrGuestOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// GetOrderByGuestOrderNo 获取游客订单详情（按订单号）
func (s *OrderService) GetOrderByGuestOrderNo(orderNo, email, password string) (*orderdomain.Order, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	order, err := s.orderStore.GetByOrderNoAndGuest(orderNo, email, password)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrGuestOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// GetOrderByGuestOrderNoForTenant 获取当前租户上下文中的游客订单详情（按订单号）。
func (s *OrderService) GetOrderByGuestOrderNoForTenant(tenant resellercontract.TenantContext, orderNo, email, password string) (*orderdomain.Order, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	order, err := s.orderStore.GetByOrderNoAndGuestScoped(orderNo, email, password, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrGuestOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	s.fillChatGPTBilling(order)
	return order, nil
}

// GetAnyOrderByGuestOrderNoForTenant 支持父订单或子订单号获取当前租户上下文中的游客订单。
func (s *OrderService) GetAnyOrderByGuestOrderNoForTenant(tenant resellercontract.TenantContext, orderNo, email, password string) (*orderdomain.Order, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	order, err := s.orderStore.GetAnyByOrderNoAndGuestScoped(orderNo, email, password, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	if order == nil {
		return nil, ErrGuestOrderNotFound
	}
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

// ListOrdersByUser 获取订单列表
func (s *OrderService) ListOrdersByUser(filter ordercontract.ListFilter) ([]orderdomain.Order, int64, error) {
	if filter.UserID == 0 {
		return nil, 0, ErrOrderFetchFailed
	}
	orders, total, err := s.orderStore.ListByUser(filter)
	if err != nil {
		return nil, 0, ErrOrderFetchFailed
	}
	if err := s.ensureOrdersCanceledIfExpired(orders); err != nil {
		return nil, 0, ErrOrderUpdateFailed
	}
	if err := s.ensureOrdersRefundStatusSynced(orders); err != nil {
		return nil, 0, ErrOrderUpdateFailed
	}
	FillOrdersItemsFromChildren(orders)
	return orders, total, nil
}

// ListOrdersByUserForTenant 获取当前租户上下文中的用户订单列表。
func (s *OrderService) ListOrdersByUserForTenant(tenant resellercontract.TenantContext, filter ordercontract.ListFilter) ([]orderdomain.Order, int64, error) {
	return s.listUserOrdersForTenant(tenant, filter, true)
}

// ListUserOrderSnapshotsForTenant 使用正常订单列表的用户、租户和分页范围，跳过状态回写。
func (s *OrderService) ListUserOrderSnapshotsForTenant(tenant resellercontract.TenantContext, filter ordercontract.ListFilter) ([]orderdomain.Order, int64, error) {
	return s.listUserOrdersForTenant(tenant, filter, false)
}

func (s *OrderService) listUserOrdersForTenant(tenant resellercontract.TenantContext, filter ordercontract.ListFilter, syncStatus bool) ([]orderdomain.Order, int64, error) {
	if filter.UserID == 0 {
		return nil, 0, ErrOrderFetchFailed
	}
	orders, total, err := s.orderStore.ListByUserScoped(filter, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, 0, ErrOrderFetchFailed
	}
	if syncStatus {
		if err := s.ensureOrdersCanceledIfExpired(orders); err != nil {
			return nil, 0, ErrOrderUpdateFailed
		}
		if err := s.ensureOrdersRefundStatusSynced(orders); err != nil {
			return nil, 0, ErrOrderUpdateFailed
		}
	}
	FillOrdersItemsFromChildren(orders)
	return orders, total, nil
}

// StatsOrdersByUser 按状态聚合用户订单数量（基于全量数据，仅复用关键词筛选）
func (s *OrderService) StatsOrdersByUser(filter ordercontract.ListFilter) (map[string]int64, error) {
	if filter.UserID == 0 {
		return nil, ErrOrderFetchFailed
	}
	stats, err := s.orderStore.StatsByUser(filter)
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	return stats, nil
}

// StatsOrdersByUserForTenant 按状态聚合当前租户上下文中的用户订单数量。
func (s *OrderService) StatsOrdersByUserForTenant(tenant resellercontract.TenantContext, filter ordercontract.ListFilter) (map[string]int64, error) {
	if filter.UserID == 0 {
		return nil, ErrOrderFetchFailed
	}
	stats, err := s.orderStore.StatsByUserScoped(filter, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, ErrOrderFetchFailed
	}
	return stats, nil
}

// ListOrdersByGuest 获取游客订单列表
func (s *OrderService) ListOrdersByGuest(email, password string, page, pageSize int) ([]orderdomain.Order, int64, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	orders, total, err := s.orderStore.ListByGuest(email, password, page, pageSize)
	if err != nil {
		return nil, 0, ErrOrderFetchFailed
	}
	if err := s.ensureOrdersCanceledIfExpired(orders); err != nil {
		return nil, 0, ErrOrderUpdateFailed
	}
	if err := s.ensureOrdersRefundStatusSynced(orders); err != nil {
		return nil, 0, ErrOrderUpdateFailed
	}
	FillOrdersItemsFromChildren(orders)
	return orders, total, nil
}

// ListOrdersByGuestForTenant 获取当前租户上下文中的游客订单列表。
func (s *OrderService) ListOrdersByGuestForTenant(tenant resellercontract.TenantContext, email, password string, page, pageSize int) ([]orderdomain.Order, int64, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	orders, total, err := s.orderStore.ListByGuestScoped(email, password, page, pageSize, orderScopeFromTenant(tenant))
	if err != nil {
		return nil, 0, ErrOrderFetchFailed
	}
	if err := s.ensureOrdersCanceledIfExpired(orders); err != nil {
		return nil, 0, ErrOrderUpdateFailed
	}
	if err := s.ensureOrdersRefundStatusSynced(orders); err != nil {
		return nil, 0, ErrOrderUpdateFailed
	}
	FillOrdersItemsFromChildren(orders)
	return orders, total, nil
}

func orderScopeFromTenant(tenant resellercontract.TenantContext) ordercontract.TenantScope {
	if isResellerOrderContext(tenant) && tenant.ResellerID != nil {
		return ordercontract.TenantScope{ResellerID: tenant.ResellerID}
	}
	return ordercontract.TenantScope{}
}

// ListOrdersForAdmin 管理端订单列表
func (s *OrderService) ListOrdersForAdmin(filter ordercontract.ListFilter) ([]orderdomain.Order, int64, error) {
	orders, total, err := s.orderStore.ListAdmin(filter)
	if err != nil {
		return nil, 0, ErrOrderFetchFailed
	}
	if err := s.ensureOrdersCanceledIfExpired(orders); err != nil {
		return nil, 0, ErrOrderUpdateFailed
	}
	if err := s.ensureOrdersRefundStatusSynced(orders); err != nil {
		return nil, 0, ErrOrderUpdateFailed
	}
	FillOrdersItemsFromChildren(orders)
	return orders, total, nil
}

// GetOrderForAdmin 管理端订单详情
func (s *OrderService) GetOrderForAdmin(orderID uint) (*orderdomain.Order, error) {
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
	if err := s.ensureOrderCanceledIfExpired(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	if err := s.ensureOrderRefundStatusSynced(order); err != nil {
		return nil, ErrOrderUpdateFailed
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}
