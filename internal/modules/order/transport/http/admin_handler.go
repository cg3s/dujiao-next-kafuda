package orderhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"

	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"

	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"

	"github.com/dujiao-next/internal/logger"
	groupbuy "github.com/dujiao-next/internal/modules/groupbuy/contract"
	orderpresenter "github.com/dujiao-next/internal/modules/order/transport/presenter"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

var (
	ErrOrderNotFound              = errors.New("order not found")
	ErrOrderStatusInvalid         = errors.New("order status invalid")
	ErrGuestOrderNotFound         = errors.New("guest order not found")
	ErrOrderCancelNotAllowed      = errors.New("order cancel not allowed")
	ErrInvoiceFileInvalid         = errors.New("invoice file invalid")
	ErrInvoiceFileTooLarge        = errors.New("invoice file too large")
	ErrInvoiceFileNotFound        = errors.New("invoice file not found")
	ErrInvoiceEmailFailed         = errors.New("invoice email failed")
	ErrInvoiceLookupConfigInvalid = errors.New("invoice lookup config invalid")
	ErrInvoiceLookupFailed        = errors.New("invoice lookup failed")
)

const MaxInvoiceFileBytes = 10 << 20

// InvoiceUploadInput 描述管理员上传电子发票文件的参数。
type InvoiceUploadInput struct {
	OrderID        uint
	FileName       string
	Data           []byte
	AutoMarkIssued bool
	SendEmail      bool
}

// InvoiceUploadResult 描述上传或重发电子发票的结果。
type InvoiceUploadResult struct {
	Order      *orderdomain.Order `json:"order"`
	EmailSent  bool               `json:"email_sent"`
	EmailError string             `json:"email_error,omitempty"`
}

// InvoiceFileDownload 描述可下载的电子发票二进制内容。
type InvoiceFileDownload struct {
	FileName string
	MimeType string
	Data     []byte
}

// InvoiceFileReader 读取订单已上传的电子发票文件。
type InvoiceFileReader func(order *orderdomain.Order) (*InvoiceFileDownload, error)

// AdminInvoiceDelivery 管理员电子发票文件与邮件投递端口。
type AdminInvoiceDelivery interface {
	UploadInvoiceFile(ctx context.Context, input InvoiceUploadInput) (*InvoiceUploadResult, error)
	ReadInvoiceFileByOrder(order *orderdomain.Order) (*InvoiceFileDownload, error)
	ResendInvoiceEmail(ctx context.Context, orderID uint) (*InvoiceUploadResult, error)
}

// InvoiceTitleSuggestion 表示一条企业发票抬头自动补全建议。
type InvoiceTitleSuggestion struct {
	Title  string `json:"title"`
	TaxNo  string `json:"tax_no"`
	Source string `json:"source"`
}

// InvoiceLookupConfigView 返回给管理端的脱敏抬头查询配置（不回传明文密钥）。
type InvoiceLookupConfigView struct {
	Enabled        bool   `json:"enabled"`
	Provider       string `json:"provider"`
	EndpointURL    string `json:"endpoint_url"`
	HasAPIKey      bool   `json:"has_api_key"`
	AuthHeader     string `json:"auth_header"`
	AuthPrefix     string `json:"auth_prefix"`
	QueryParam     string `json:"query_param"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

// InvoiceLookupConfigUpdate 管理端更新抬头查询配置的参数。
type InvoiceLookupConfigUpdate struct {
	Enabled        bool   `json:"enabled"`
	Provider       string `json:"provider"`
	EndpointURL    string `json:"endpoint_url"`
	APIKey         string `json:"api_key"`
	ClearAPIKey    bool   `json:"clear_api_key"`
	AuthHeader     string `json:"auth_header"`
	AuthPrefix     string `json:"auth_prefix"`
	QueryParam     string `json:"query_param"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

// AdminInvoiceLookup 管理端抬头自动补全查询与配置端口。
type AdminInvoiceLookup interface {
	SearchForAdmin(ctx context.Context, keyword string) ([]InvoiceTitleSuggestion, error)
	GetConfig() (InvoiceLookupConfigView, error)
	UpdateConfig(input InvoiceLookupConfigUpdate) (InvoiceLookupConfigView, error)
	TestLookup(ctx context.Context, keyword string) ([]InvoiceTitleSuggestion, error)
}

// UserInvoiceTitleSearcher 登录用户发票抬头自动补全查询端口。
type UserInvoiceTitleSearcher func(ctx context.Context, userID uint, keyword string) ([]InvoiceTitleSuggestion, error)

// GuestInvoiceTitleSearcher 游客发票抬头自动补全查询端口（仅查询外部企业库，不返回他人历史）。
type GuestInvoiceTitleSearcher func(ctx context.Context, keyword string) ([]InvoiceTitleSuggestion, error)

// OrderListFilter 管理端订单列表过滤。
type OrderListFilter struct {
	CountOnly         bool
	InvoiceActionable bool

	Page           int
	PageSize       int
	UserID         uint
	UserKeyword    string
	Status         string
	InvoiceStatus  string
	OrderNo        string
	GuestEmail     string
	ProductKeyword string
	SourceDomain   string
	CreatedFrom    *time.Time
	CreatedTo      *time.Time
	SortBy         string
	SortOrder      string
	DirectReview   bool
}

// UpdateOrderInvoiceInfoInput 管理端更新开票信息参数。
type UpdateOrderInvoiceInfoInput struct {
	InvoiceType string
	Title       string
	TaxNo       string
	Email       string
	Remark      string
}

// OrderQuery 管理端订单查询与状态更新端口。
type OrderQuery interface {
	ListOrdersForAdmin(filter OrderListFilter) ([]orderdomain.Order, int64, error)
	GetOrderForAdmin(orderID uint) (*orderdomain.Order, error)
	UpdateOrderStatus(orderID uint, status string) (*orderdomain.Order, error)
	UpdateOrderInvoiceStatus(orderID uint, status string) (*orderdomain.Order, error)
	UpdateOrderInvoiceInfo(orderID uint, input UpdateOrderInvoiceInfoInput) (*orderdomain.Order, error)
	UpdateOrderInvoiceReissue(orderID uint, enabled bool, channelIDs []uint) (*orderdomain.Order, error)
}

// UserDirectory 用户目录端口。
type UserDirectory interface {
	ListByIDs(ids []uint) ([]userdomain.User, error)
	GetByID(id uint) (*userdomain.User, error)
}

// CouponLookup 优惠券查询端口。
type CouponLookup interface {
	GetByID(id uint) (*coupondomain.Coupon, error)
}

// PromotionLookup 活动价查询端口。
type PromotionLookup interface {
	GetByID(id uint) (*promotiondomain.Promotion, error)
}

// PaymentDirectory 支付记录查询端口。
type PaymentDirectory interface {
	ListByOrderID(orderID uint) ([]paymentdomain.Payment, error)
}

// PaymentChannelDirectory 支付渠道查询端口。
type PaymentChannelDirectory interface {
	ListByIDs(ids []uint) ([]paymentdomain.PaymentChannel, error)
}

// AccountingPolicy 订单利润统计口径端口。
type AccountingPolicy interface {
	// RefundReversesCost 退款时是否按比例冲回成本，与仪表盘利润口径保持一致。
	RefundReversesCost() bool
}

// AdminOrderAssistPreview 管理员预览用户交付页所需的只读模块聚合数据。
type AdminOrderAssistPreview struct {
	GroupBuy       any `json:"group_buy,omitempty"`
	Reviews        any `json:"reviews,omitempty"`
	LotteryChances int `json:"lottery_chances,omitempty"`
	Tickets        any `json:"tickets,omitempty"`
	SelfRefund     any `json:"self_refund,omitempty"`
	InvoiceReissue any `json:"invoice_reissue,omitempty"`
}

// AdminOrderDeliveryAssist 管理员代客访问/操作用户订单交付页所需的端口。
type AdminOrderDeliveryAssist struct {
	GetByOrderNo         func(orderNo string) (*orderdomain.Order, error)
	GetAnyByOrderNo      func(orderNo string) (*orderdomain.Order, error)
	Payments             PaymentChannelPolicy
	Refunds              RefundRecordDirectory
	Preview              func(ctx context.Context, order *orderdomain.Order, clientIP, scheme string) *AdminOrderAssistPreview
	DirectStatus         func(ctx context.Context, orderNo string) (*DirectStatus, error)
	AuthorizeDirect      func(ctx context.Context, orderNo, session string) error
	HostedRechargeStatus func(ctx context.Context, orderNo string) (*quefacontract.BuyerStatus, error)
	HostedRechargeEntry  func(ctx context.Context, orderNo string) (*quefacontract.FulfillmentEntryResult, error)
	HostedRechargeSubmit func(ctx context.Context, orderNo string, input quefacontract.SubmitRedemptionInput) (*quefacontract.BuyerStatus, error)
}

// AdminHandler 处理后台订单 HTTP。
type AdminHandler struct {
	orders              OrderQuery
	users               UserDirectory
	coupons             CouponLookup
	promotions          PromotionLookup
	payments            PaymentDirectory
	channels            PaymentChannelDirectory
	accounting          AccountingPolicy
	refundExpired       func(*orderdomain.Order) (bool, error)
	direct              AdminDirectStatusReader
	completeDirect      func(childID, attemptID, adminID uint, confirmed bool) error
	releaseDirect       func(childID, attemptID, adminID uint, confirmed bool) error
	reconcileDirect     func(context.Context, uint, uint, uint, uint64) error
	reconcileDirectUUID func(context.Context, uint, uint, uint, string) error
	confirmUpstream     func(childID, attemptID, adminID uint, confirmed bool) error
	deliveryAssist      AdminOrderDeliveryAssist
	invoiceDelivery     AdminInvoiceDelivery
	invoiceLookup       AdminInvoiceLookup
	groupRoles          groupbuy.OrderRoleDirectory
}

// SetGroupBuyRoles 注入拼团订单身份查询端口。
func (h *AdminHandler) SetGroupBuyRoles(roles groupbuy.OrderRoleDirectory) {
	if h != nil {
		h.groupRoles = roles
	}
}

// SetDeliveryAssist 注入管理员代客访问/操作订单交付页所需的端口。
func (h *AdminHandler) SetDeliveryAssist(assist AdminOrderDeliveryAssist) {
	if h != nil {
		h.deliveryAssist = assist
	}
}

// SetInvoiceDelivery 注入管理员电子发票文件存储与邮件发送端口。
func (h *AdminHandler) SetInvoiceDelivery(delivery AdminInvoiceDelivery) {
	if h != nil {
		h.invoiceDelivery = delivery
	}
}

// SetAvanfinityReconcile 注入 Avanfinity UUID 对账核验回调。
func (h *AdminHandler) SetAvanfinityReconcile(fn func(context.Context, uint, uint, uint, string) error) {
	if h != nil {
		h.reconcileDirectUUID = fn
	}
}

// SetInvoiceLookup 注入企业发票抬头自动补全与配置端口。
func (h *AdminHandler) SetInvoiceLookup(lookup AdminInvoiceLookup) {
	if h != nil {
		h.invoiceLookup = lookup
	}
}

func NewAdminHandler(
	orders OrderQuery,
	users UserDirectory,
	coupons CouponLookup,
	promotions PromotionLookup,
	payments PaymentDirectory,
	channels PaymentChannelDirectory,
	accounting AccountingPolicy,
	refundExpired func(*orderdomain.Order) (bool, error),
	direct AdminDirectStatusReader,
	completeDirect func(childID, attemptID, adminID uint, confirmed bool) error,
	releaseDirect func(childID, attemptID, adminID uint, confirmed bool) error,
	reconcileDirect func(context.Context, uint, uint, uint, uint64) error,
	confirmUpstream func(childID, attemptID, adminID uint, confirmed bool) error,
) *AdminHandler {
	if orders == nil || users == nil || coupons == nil || promotions == nil || payments == nil || channels == nil || accounting == nil {
		panic("order admin handler: required dependency is nil")
	}
	return &AdminHandler{
		orders:          orders,
		users:           users,
		coupons:         coupons,
		promotions:      promotions,
		payments:        payments,
		channels:        channels,
		accounting:      accounting,
		refundExpired:   refundExpired,
		direct:          direct,
		completeDirect:  completeDirect,
		releaseDirect:   releaseDirect,
		reconcileDirect: reconcileDirect,
		confirmUpstream: confirmUpstream,
	}
}

// AdminOrderListItem 管理端订单列表返回
type AdminOrderListItem struct {
	orderdomain.Order
	SourceDomain    string `json:"source_domain,omitempty"`
	UserEmail       string `json:"user_email,omitempty"`
	UserDisplayName string `json:"user_display_name,omitempty"`
	GroupBuyRole    string `json:"group_buy_role,omitempty"`
}

// AdminOrderPaymentItem 管理端订单详情中的支付项
type AdminOrderPaymentItem struct {
	paymentdomain.Payment
	ChannelName        string `json:"channel_name"`
	DisplayChannelType string `json:"display_channel_type,omitempty"`
}

// AdminOrderDetail 管理端订单详情返回
type AdminOrderDetail struct {
	orderdomain.Order
	SourceDomain    string                  `json:"source_domain,omitempty"`
	UserEmail       string                  `json:"user_email,omitempty"`
	UserDisplayName string                  `json:"user_display_name,omitempty"`
	GroupBuyRole    string                  `json:"group_buy_role,omitempty"`
	CouponCode      string                  `json:"coupon_code,omitempty"`
	PromotionName   string                  `json:"promotion_name,omitempty"`
	Payments        []AdminOrderPaymentItem `json:"payments,omitempty"`
	// RefundReversesCost 为 true 时，订单详情利润在退款时按比例冲回成本。
	RefundReversesCost  bool               `json:"refund_reverses_cost"`
	RefundWindowExpired *bool              `json:"refund_window_expired,omitempty"`
	DirectRecharge      *AdminDirectStatus `json:"direct_recharge,omitempty"`
}

type AdminDirectStatus struct {
	ChildID                      uint                `json:"child_id"`
	Stage                        string              `json:"stage"`
	UpdatedAt                    time.Time           `json:"updated_at"`
	Reason                       string              `json:"reason,omitempty"`
	Attempt                      *AdminDirectAttempt `json:"attempt,omitempty"`
	CanConfirmUpstreamCompletion bool                `json:"can_confirm_upstream_completion,omitempty"`
	CostLimitUSD                 *money.Amount       `json:"cost_limit_usd,omitempty"`
}

type AdminDirectAttempt struct {
	ID              uint                   `json:"id"`
	Sequence        uint                   `json:"sequence"`
	Active          bool                   `json:"active"`
	Reference       string                 `json:"reference,omitempty"`
	UpstreamOrderID string                 `json:"upstream_order_id,omitempty"`
	MaskedEmail     string                 `json:"masked_email,omitempty"`
	CardChargedUSD  *money.Amount          `json:"card_charged_usd,omitempty"`
	QuoteCosts      *AdminDirectQuoteCosts `json:"quote_costs,omitempty"`
}

type AdminDirectQuoteCosts struct {
	ServiceFeeUSD  money.Amount `json:"service_fee_usd"`
	CardOpenFeeUSD money.Amount `json:"card_open_fee_usd"`
	CardLoadUSD    money.Amount `json:"card_load_usd"`
	TotalUSD       money.Amount `json:"total_usd"`
}

type AdminDirectStatusReader func(context.Context, *orderdomain.Order) (*AdminDirectStatus, error)

func (h *AdminHandler) AdminCompleteDirect(c *gin.Context) {
	h.applyDirectManualAction(c, h.completeDirect)
}

func (h *AdminHandler) AdminReleaseDirect(c *gin.Context) {
	h.applyDirectManualAction(c, h.releaseDirect)
}

func (h *AdminHandler) AdminConfirmDirectUpstream(c *gin.Context) {
	h.applyDirectManualAction(c, h.confirmUpstream)
}

func (h *AdminHandler) AdminReconcileDirect(c *gin.Context) {
	adminID, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	childID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	var input struct {
		AttemptID  uint   `json:"attempt_id" binding:"required"`
		UpstreamID string `json:"upstream_order_id" binding:"required"`
	}
	if !bindAdminActionJSON(c, &input, true) {
		return
	}
	trimmedID := strings.TrimSpace(input.UpstreamID)
	if upstreamID, err := strconv.ParseUint(trimmedID, 10, 64); err == nil && upstreamID > 0 {
		if h.reconcileDirect == nil {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		respondDirectManualAction(c, h.reconcileDirect(c.Request.Context(), childID, input.AttemptID, adminID, upstreamID))
		return
	}
	if h.reconcileDirectUUID != nil && len(trimmedID) == 36 {
		respondDirectManualAction(c, h.reconcileDirectUUID(c.Request.Context(), childID, input.AttemptID, adminID, trimmedID))
		return
	}
	ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
}

func (h *AdminHandler) applyDirectManualAction(c *gin.Context, action func(childID, attemptID, adminID uint, confirmed bool) error) {
	adminID, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	childID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	var input struct {
		AttemptID uint `json:"attempt_id" binding:"required"`
		Confirmed bool `json:"confirmed" binding:"required"`
	}
	if !bindAdminActionJSON(c, &input, true) {
		return
	}
	respondDirectManualAction(c, action(childID, input.AttemptID, adminID, input.Confirmed))
}

const maxDirectAdminJSONBytes = 16 << 10

func bindAdminActionJSON(c *gin.Context, input any, restricted bool) bool {
	if !restricted {
		if err := c.ShouldBindJSON(input); err != nil {
			ginutil.RespondBindError(c, err)
			return false
		}
		return true
	}

	// Read the entire bounded body so trailing data also counts against the limit.
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxDirectAdminJSONBytes)
	body, err := io.ReadAll(c.Request.Body)
	if err == nil {
		err = json.Unmarshal(body, input)
	}
	if err == nil && binding.Validator != nil {
		err = binding.Validator.ValidateStruct(input)
	}
	if err != nil {
		// Decoding errors may include untrusted input. Return only the local message.
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return false
	}
	return true
}

func respondDirectManualAction(c *gin.Context, err error) {
	switch {
	case err == nil:
		response.Success(c, gin.H{})
	case errors.Is(err, ErrOrderNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
	case errors.Is(err, ErrOrderStatusInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_status_invalid", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", nil)
	}
}

// AdminListOrders 管理端订单列表
func (h *AdminHandler) AdminListOrders(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)
	directReview, supplied := c.GetQueryArray("direct_review")
	if supplied && (len(directReview) != 1 || (directReview[0] != "true" && directReview[0] != "false")) {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}

	invoiceStatus := ""
	if values := c.QueryArray("invoice_status"); len(values) > 0 {
		invoiceStatus = strings.TrimSpace(values[0])
		if len(values) != 1 || (invoiceStatus != constants.OrderInvoiceStatusPending && invoiceStatus != constants.OrderInvoiceStatusIssued) {
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_status_invalid", nil)
			return
		}
	}
	status := strings.TrimSpace(c.Query("status"))
	userIDRaw := c.Query("user_id")
	userKeyword := strings.TrimSpace(c.Query("user_keyword"))
	orderNo := strings.TrimSpace(c.Query("order_no"))
	guestEmail := strings.TrimSpace(c.Query("guest_email"))

	createdFrom, createdTo, err := ginutil.ParseQueryTimeRange(c, "created_from", "created_to")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var userID uint
	userID, _ = ginutil.ParseQueryUint(userIDRaw, false)

	productKeyword := strings.TrimSpace(c.Query("product_keyword"))
	sortBy := strings.TrimSpace(c.Query("sort_by"))
	sortOrder := strings.TrimSpace(c.Query("sort_order"))

	orders, total, err := h.orders.ListOrdersForAdmin(OrderListFilter{
		CountOnly:         c.Query("count_only") == "1",
		InvoiceActionable: invoiceStatus == constants.OrderInvoiceStatusPending && c.Query("invoice_actionable") == "1",

		Page:           page,
		PageSize:       pageSize,
		UserID:         userID,
		UserKeyword:    userKeyword,
		Status:         status,
		InvoiceStatus:  invoiceStatus,
		OrderNo:        orderNo,
		GuestEmail:     guestEmail,
		ProductKeyword: productKeyword,
		SourceDomain:   strings.TrimSpace(c.Query("source_domain")),
		CreatedFrom:    createdFrom,
		CreatedTo:      createdTo,
		SortBy:         sortBy,
		SortOrder:      sortOrder,
		DirectReview:   supplied && directReview[0] == "true",
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}

	pagination := response.BuildPagination(page, pageSize, total)
	if c.Query("count_only") == "1" {
		response.SuccessWithPage(c, []any{}, pagination)
		return
	}
	userMap := map[uint]userdomain.User{}
	userIDs := make([]uint, 0, len(orders))
	seen := map[uint]struct{}{}
	for _, order := range orders {
		if order.UserID == 0 {
			continue
		}
		if _, ok := seen[order.UserID]; ok {
			continue
		}
		seen[order.UserID] = struct{}{}
		userIDs = append(userIDs, order.UserID)
	}
	if len(userIDs) > 0 {
		users, err := h.users.ListByIDs(userIDs)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		for _, user := range users {
			userMap[user.ID] = user
		}
	}

	roleMap := resolveOrderGroupBuyRoles(h.groupRoles, orders)
	items := make([]AdminOrderListItem, 0, len(orders))
	for _, order := range orders {
		var email, displayName string
		if user, ok := userMap[order.UserID]; ok {
			email = user.Email
			displayName = user.DisplayName
		}
		items = append(items, AdminOrderListItem{
			Order:           order,
			SourceDomain:    order.SourceDomain,
			UserEmail:       email,
			UserDisplayName: displayName,
			GroupBuyRole:    roleMap[order.ID],
		})
	}

	response.SuccessWithPage(c, items, pagination)
}

// AdminGetOrder 管理端订单详情
func (h *AdminHandler) AdminGetOrder(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	order, err := h.orders.GetOrderForAdmin(orderID)
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		}
		return
	}
	var email, displayName string
	if order.UserID != 0 {
		user, err := h.users.GetByID(order.UserID)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		if user != nil {
			email = user.Email
			displayName = user.DisplayName
		}
	}

	var couponCode string
	if order.CouponID != nil && *order.CouponID > 0 {
		coupon, err := h.coupons.GetByID(*order.CouponID)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		if coupon != nil {
			couponCode = coupon.Code
		}
	}

	var promotionName string
	if order.PromotionID != nil && *order.PromotionID > 0 {
		promotion, err := h.promotions.GetByID(*order.PromotionID)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		if promotion != nil {
			promotionName = promotion.Name
		}
	}

	promotionNameMap := make(map[uint]string)
	for i := range order.Items {
		item := order.Items[i]
		if item.PromotionID == nil || *item.PromotionID == 0 {
			continue
		}
		promotionID := *item.PromotionID
		if _, ok := promotionNameMap[promotionID]; ok {
			continue
		}
		promotion, err := h.promotions.GetByID(promotionID)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
			return
		}
		if promotion != nil {
			promotionNameMap[promotionID] = promotion.Name
		} else {
			promotionNameMap[promotionID] = ""
		}
	}
	for i := range order.Children {
		for _, item := range order.Children[i].Items {
			if item.PromotionID == nil || *item.PromotionID == 0 {
				continue
			}
			promotionID := *item.PromotionID
			if _, ok := promotionNameMap[promotionID]; ok {
				continue
			}
			promotion, err := h.promotions.GetByID(promotionID)
			if err != nil {
				ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
				return
			}
			if promotion != nil {
				promotionNameMap[promotionID] = promotion.Name
			} else {
				promotionNameMap[promotionID] = ""
			}
		}
	}
	for i := range order.Items {
		item := &order.Items[i]
		if item.PromotionID == nil || *item.PromotionID == 0 {
			continue
		}
		item.PromotionName = promotionNameMap[*item.PromotionID]
	}
	for i := range order.Children {
		for j := range order.Children[i].Items {
			item := &order.Children[i].Items[j]
			if item.PromotionID == nil || *item.PromotionID == 0 {
				continue
			}
			item.PromotionName = promotionNameMap[*item.PromotionID]
		}
	}

	payments, err := h.payments.ListByOrderID(order.ID)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	channelNameMap, err := h.resolvePaymentChannelNames(payments)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	paymentItems := make([]AdminOrderPaymentItem, 0, len(payments))
	for _, payment := range payments {
		payment.PayerIPCheck = paymentdomain.ExtractPayerIPCheck(payment.ProviderPayload)
		paymentItems = append(paymentItems, AdminOrderPaymentItem{
			Payment:            payment,
			ChannelName:        channelNameMap[payment.ChannelID],
			DisplayChannelType: paymentDisplayChannelType(payment),
		})
	}

	var direct *AdminDirectStatus
	if h.direct != nil {
		direct, err = h.direct(c.Request.Context(), order)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", nil)
			return
		}
	}
	var refundWindowExpired *bool
	if order.PaidAt != nil && h.refundExpired != nil {
		expired, err := h.refundExpired(order)
		if err != nil {
			logger.Warnw("admin_order_refund_window_unavailable", "order_id", order.ID, "error", err)
		} else {
			refundWindowExpired = &expired
		}
	}
	roleMap := resolveOrderGroupBuyRoles(h.groupRoles, []orderdomain.Order{*order})
	order.TruncateFulfillmentPayload()
	response.Success(c, AdminOrderDetail{
		Order:           *order,
		SourceDomain:    order.SourceDomain,
		UserEmail:       email,
		UserDisplayName: displayName,
		GroupBuyRole:    roleMap[order.ID],
		CouponCode:      couponCode,
		PromotionName:   promotionName,
		Payments:        paymentItems,

		RefundReversesCost:  h.accounting.RefundReversesCost(),
		RefundWindowExpired: refundWindowExpired,
		DirectRecharge:      direct,
	})
}

func (h *AdminHandler) resolvePaymentChannelNames(payments []paymentdomain.Payment) (map[uint]string, error) {
	channelIDs := make([]uint, 0, len(payments))
	seen := make(map[uint]struct{})
	for _, payment := range payments {
		if payment.ChannelID == 0 {
			continue
		}
		if _, ok := seen[payment.ChannelID]; ok {
			continue
		}
		seen[payment.ChannelID] = struct{}{}
		channelIDs = append(channelIDs, payment.ChannelID)
	}
	result := make(map[uint]string)
	if len(channelIDs) == 0 {
		return result, nil
	}
	channels, err := h.channels.ListByIDs(channelIDs)
	if err != nil {
		return nil, err
	}
	for _, channel := range channels {
		result[channel.ID] = channel.Name
	}
	return result, nil
}

func paymentDisplayChannelType(payment paymentdomain.Payment) string {
	if displayChannelType := strings.TrimSpace(payment.DisplayChannelType); displayChannelType != "" {
		return displayChannelType
	}
	value, ok := payment.ProviderPayload["display_channel_type"]
	if !ok || value == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(value))
}

// AdminUpdateOrderStatusRequest 管理端更新订单状态请求
type AdminUpdateOrderStatusRequest struct {
	Status string `json:"status" binding:"required"`
}

// AdminUpdateOrderStatus 管理端更新订单状态
func (h *AdminHandler) AdminUpdateOrderStatus(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	var req AdminUpdateOrderStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	order, err := h.orders.UpdateOrderStatus(orderID, req.Status)
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		case errors.Is(err, ErrOrderStatusInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_status_invalid", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
		}
		return
	}

	response.Success(c, order)
}

// AdminUpdateOrderInvoiceStatusRequest 管理端更新订单开票状态请求
type AdminUpdateOrderInvoiceStatusRequest struct {
	InvoiceStatus string `json:"invoice_status" binding:"required"`
}

// AdminUpdateOrderInvoiceStatus 管理端更新订单开票状态（pending / issued / voided）
func (h *AdminHandler) AdminUpdateOrderInvoiceStatus(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	var req AdminUpdateOrderInvoiceStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	order, err := h.orders.UpdateOrderInvoiceStatus(orderID, req.InvoiceStatus)
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		case errors.Is(err, ErrOrderInvoiceStatusInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_status_invalid", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
		}
		return
	}

	response.Success(c, order)
}

// AdminUpdateOrderInvoiceInfoRequest 管理端人工修改订单开票信息请求
type AdminUpdateOrderInvoiceInfoRequest struct {
	InvoiceType string `json:"invoice_type"`
	Title       string `json:"title" binding:"required"`
	TaxNo       string `json:"tax_no"`
	Email       string `json:"email" binding:"required"`
	Remark      string `json:"remark"`
}

// AdminUpdateOrderInvoiceInfo 管理端人工修改订单开票信息（票种/抬头/税号/邮箱/备注）
func (h *AdminHandler) AdminUpdateOrderInvoiceInfo(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	var req AdminUpdateOrderInvoiceInfoRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	order, err := h.orders.UpdateOrderInvoiceInfo(orderID, UpdateOrderInvoiceInfoInput{
		InvoiceType: req.InvoiceType,
		Title:       req.Title,
		TaxNo:       req.TaxNo,
		Email:       req.Email,
		Remark:      req.Remark,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		case errors.Is(err, ErrOrderInvoiceStatusInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_status_invalid", nil)
		case errors.Is(err, ErrInvoiceInfoInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_info_invalid", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
		}
		return
	}

	response.Success(c, order)
}

// AdminUpdateOrderInvoiceReissueRequest 管理端配置订单级补开发票请求
type AdminUpdateOrderInvoiceReissueRequest struct {
	InvoiceReissueEnabled           bool   `json:"invoice_reissue_enabled"`
	InvoiceReissuePaymentChannelIDs []uint `json:"invoice_reissue_payment_channel_ids"`
}

// AdminUpdateOrderInvoiceReissue 管理端对指定订单单独开启或关闭补开发票及支付渠道
func (h *AdminHandler) AdminUpdateOrderInvoiceReissue(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	var req AdminUpdateOrderInvoiceReissueRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	var channelIDs []uint
	if req.InvoiceReissueEnabled && len(req.InvoiceReissuePaymentChannelIDs) > 0 {
		uniqueIDs := make([]uint, 0, len(req.InvoiceReissuePaymentChannelIDs))
		seen := make(map[uint]struct{}, len(req.InvoiceReissuePaymentChannelIDs))
		for _, id := range req.InvoiceReissuePaymentChannelIDs {
			if id == 0 {
				ginutil.RespondError(c, response.CodeBadRequest, "error.payment_channel_invalid", nil)
				return
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			uniqueIDs = append(uniqueIDs, id)
		}
		if h.channels == nil {
			ginutil.RespondError(c, response.CodeBadRequest, "error.payment_channel_invalid", nil)
			return
		}
		channels, err := h.channels.ListByIDs(uniqueIDs)
		if err != nil {
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
			return
		}
		valid := make(map[uint]struct{}, len(channels))
		for _, channel := range channels {
			if !channel.IsActive ||
				strings.EqualFold(channel.ProviderType, constants.PaymentProviderQuefa) ||
				strings.EqualFold(channel.ProviderType, constants.PaymentProviderWallet) ||
				(len(channel.PaymentTypes) > 0 && !slices.Contains(channel.PaymentTypes, constants.PaymentTypeOrder)) {
				continue
			}
			valid[channel.ID] = struct{}{}
		}
		for _, id := range uniqueIDs {
			if _, ok := valid[id]; !ok {
				ginutil.RespondError(c, response.CodeBadRequest, "error.payment_channel_invalid", nil)
				return
			}
		}
		channelIDs = uniqueIDs
	}

	order, err := h.orders.UpdateOrderInvoiceReissue(orderID, req.InvoiceReissueEnabled, channelIDs)
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		case errors.Is(err, ErrOrderInvoiceStatusInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_status_invalid", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
		}
		return
	}

	response.Success(c, order)
}

func parseOptionalFormBool(raw string, defaultVal bool) bool {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if trimmed == "" {
		return defaultVal
	}
	switch trimmed {
	case "false", "0", "no", "off":
		return false
	case "true", "1", "yes", "on":
		return true
	default:
		return defaultVal
	}
}

func respondInvoiceFileDownload(c *gin.Context, file *InvoiceFileDownload) {
	if file == nil || len(file.Data) == 0 {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_invoice_file_not_found", nil)
		return
	}
	mimeType := strings.TrimSpace(file.MimeType)
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	displayName := strings.TrimSpace(strings.NewReplacer("\r", "", "\n", "", "\"", "").Replace(file.FileName))
	if displayName == "" {
		displayName = "invoice.pdf"
	}
	ext := filepath.Ext(displayName)
	asciiFallback := "invoice" + ext
	escapedUTF8 := url.PathEscape(displayName)
	c.Header("X-Content-Type-Options", "nosniff")
	c.Header("Cache-Control", "private, no-store")
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", asciiFallback, escapedUTF8))
	c.Data(http.StatusOK, mimeType, file.Data)
}

// AdminUploadOrderInvoiceFile 管理端上传订单电子发票文件（可选自动标记已开票并发送邮件）
func (h *AdminHandler) AdminUploadOrderInvoiceFile(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	if h.invoiceDelivery == nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", nil)
		return
	}

	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, MaxInvoiceFileBytes+(1<<20))
	fileHeader, err := c.FormFile("file")
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_too_large", nil)
			return
		}
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_invalid", nil)
		return
	}
	if fileHeader.Size <= 0 {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_invalid", nil)
		return
	}
	if fileHeader.Size > MaxInvoiceFileBytes {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_too_large", nil)
		return
	}

	opened, err := fileHeader.Open()
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_invalid", nil)
		return
	}
	defer opened.Close()

	data, err := io.ReadAll(io.LimitReader(opened, MaxInvoiceFileBytes+1))
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_invalid", nil)
		return
	}
	if len(data) == 0 {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_invalid", nil)
		return
	}
	if len(data) > MaxInvoiceFileBytes {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_too_large", nil)
		return
	}

	autoMarkIssued := parseOptionalFormBool(c.PostForm("auto_mark_issued"), true)
	sendEmail := parseOptionalFormBool(c.PostForm("send_email"), true)

	res, err := h.invoiceDelivery.UploadInvoiceFile(c.Request.Context(), InvoiceUploadInput{
		OrderID:        orderID,
		FileName:       fileHeader.Filename,
		Data:           data,
		AutoMarkIssued: autoMarkIssued,
		SendEmail:      sendEmail,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		case errors.Is(err, ErrOrderInvoiceStatusInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_status_invalid", nil)
		case errors.Is(err, ErrInvoiceFileTooLarge):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_too_large", nil)
		case errors.Is(err, ErrInvoiceFileInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_file_invalid", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
		}
		return
	}

	response.Success(c, res)
}

// AdminDownloadOrderInvoiceFile 管理端下载已上传的订单电子发票文件
func (h *AdminHandler) AdminDownloadOrderInvoiceFile(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	if h.invoiceDelivery == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_invoice_file_not_found", nil)
		return
	}
	order, err := h.orders.GetOrderForAdmin(orderID)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	if order == nil || !order.InvoiceRequested {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_invoice_file_not_found", nil)
		return
	}
	file, err := h.invoiceDelivery.ReadInvoiceFileByOrder(order)
	if err != nil {
		if errors.Is(err, ErrInvoiceFileNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_invoice_file_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	respondInvoiceFileDownload(c, file)
}

// AdminResendOrderInvoiceEmail 管理端重发订单电子发票邮件
func (h *AdminHandler) AdminResendOrderInvoiceEmail(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	if h.invoiceDelivery == nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", nil)
		return
	}
	res, err := h.invoiceDelivery.ResendInvoiceEmail(c.Request.Context(), orderID)
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		case errors.Is(err, ErrOrderInvoiceStatusInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_status_invalid", nil)
		case errors.Is(err, ErrInvoiceFileNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_invoice_file_not_found", nil)
		case errors.Is(err, ErrInvoiceEmailFailed):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_invoice_email_failed", err)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
		}
		return
	}
	response.Success(c, res)
}

// AdminSearchInvoiceTitles 管理端搜索企业发票抬头自动补全建议（历史订单 + 外部企业库）
func (h *AdminHandler) AdminSearchInvoiceTitles(c *gin.Context) {
	if h.invoiceLookup == nil {
		response.Success(c, []InvoiceTitleSuggestion{})
		return
	}
	keyword := strings.TrimSpace(c.Query("q"))
	items, err := h.invoiceLookup.SearchForAdmin(c.Request.Context(), keyword)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	if items == nil {
		items = []InvoiceTitleSuggestion{}
	}
	response.Success(c, items)
}

// AdminGetInvoiceLookupConfig 获取企业发票抬头自动补全 API 配置（脱敏）
func (h *AdminHandler) AdminGetInvoiceLookupConfig(c *gin.Context) {
	if h.invoiceLookup == nil {
		response.Success(c, InvoiceLookupConfigView{
			Provider:       "aliyun_market",
			AuthHeader:     "Authorization",
			AuthPrefix:     "Bearer ",
			QueryParam:     "keyword",
			TimeoutSeconds: 5,
		})
		return
	}
	cfg, err := h.invoiceLookup.GetConfig()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.settings_fetch_failed", err)
		return
	}
	response.Success(c, cfg)
}

// AdminUpdateInvoiceLookupConfig 更新企业发票抬头自动补全 API 配置
func (h *AdminHandler) AdminUpdateInvoiceLookupConfig(c *gin.Context) {
	if h.invoiceLookup == nil {
		ginutil.RespondError(c, response.CodeInternal, "error.settings_save_failed", nil)
		return
	}
	var req InvoiceLookupConfigUpdate
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	cfg, err := h.invoiceLookup.UpdateConfig(req)
	if err != nil {
		if errors.Is(err, ErrInvoiceLookupConfigInvalid) {
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_lookup_config_invalid", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.settings_save_failed", err)
		return
	}
	response.Success(c, cfg)
}

// AdminTestInvoiceLookup 测试企业发票抬头查询 API 连通性与返回解析
func (h *AdminHandler) AdminTestInvoiceLookup(c *gin.Context) {
	if h.invoiceLookup == nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_lookup_config_invalid", nil)
		return
	}
	var req struct {
		Keyword string `json:"keyword" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	items, err := h.invoiceLookup.TestLookup(c.Request.Context(), strings.TrimSpace(req.Keyword))
	if err != nil {
		switch {
		case errors.Is(err, ErrInvoiceLookupConfigInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_lookup_config_invalid", nil)
		default:
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_lookup_failed", err)
		}
		return
	}
	if items == nil {
		items = []InvoiceTitleSuggestion{}
	}
	response.Success(c, gin.H{"items": items})
}

// AdminGetOrderDelivery 管理员按订单号获取前台订单交付视图（支持会员与游客订单）。
func (h *AdminHandler) AdminGetOrderDelivery(c *gin.Context) {
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" || len(orderNo) > 64 {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	if h.deliveryAssist.GetByOrderNo == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	order, err := h.deliveryAssist.GetByOrderNo(orderNo)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	if order == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	orderDetail := newBuyerOrderDetail(c.Request.Context(), order, h.deliveryAssist.Payments, h.deliveryAssist.Refunds)
	enrichOrderDetailGroupBuyRole(h.groupRoles, order, &orderDetail)
	// Only the assist view needs the ID for the existing RBAC-protected admin download.
	if orderDetail.InvoiceRequested && orderDetail.InvoiceStatus == constants.OrderInvoiceStatusIssued && orderDetail.InvoiceInfo["has_file"] == true {
		orderDetail.InvoiceInfo["admin_order_id"] = order.ID
	}
	if h.deliveryAssist.Preview != nil {
		response.Success(c, struct {
			orderpresenter.OrderDetail
			AssistPreview *AdminOrderAssistPreview `json:"assist_preview,omitempty"`
		}{
			OrderDetail:   orderDetail,
			AssistPreview: h.deliveryAssist.Preview(c.Request.Context(), order, c.ClientIP(), ginutil.RequestScheme(c)),
		})
		return
	}
	response.Success(c, orderDetail)
}

// AdminDownloadOrderDeliveryFulfillment 管理员按订单号下载订单交付内容（支持父/子订单）。
func (h *AdminHandler) AdminDownloadOrderDeliveryFulfillment(c *gin.Context) {
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" || len(orderNo) > 64 {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	if h.deliveryAssist.GetAnyByOrderNo == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	order, err := h.deliveryAssist.GetAnyByOrderNo(orderNo)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	if order == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	respondFulfillmentDownload(c, order)
}

// AdminGetOrderDeliveryDirectStatus 管理员获取直充订单交付进度。
func (h *AdminHandler) AdminGetOrderDeliveryDirectStatus(c *gin.Context) {
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.deliveryAssist.DirectStatus == nil || orderNo == "" || len(orderNo) > 64 {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	status, err := h.deliveryAssist.DirectStatus(c.Request.Context(), orderNo)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", nil)
		return
	}
	if status == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	response.Success(c, status)
}

// AdminAuthorizeOrderDeliveryDirect 管理员协助买家提交直充 Session。
func (h *AdminHandler) AdminAuthorizeOrderDeliveryDirect(c *gin.Context) {
	adminID, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.deliveryAssist.AuthorizeDirect == nil || orderNo == "" || len(orderNo) > 64 {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	c.Header("Cache-Control", "no-store")
	session, errKey := decodeDirectAuthorizeSession(c)
	if errKey != "" {
		ginutil.RespondError(c, response.CodeBadRequest, errKey, nil)
		return
	}
	// Never log errors or raw body from credential-bearing submissions.
	err := h.deliveryAssist.AuthorizeDirect(c.Request.Context(), orderNo, session)
	if err == nil {
		logger.Infow("admin_order_delivery_direct_authorized", "admin_id", adminID, "order_no", orderNo)
		response.Success(c, nil)
		return
	}
	switch {
	case errors.Is(err, ErrOrderNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
	case errors.Is(err, ErrOrderStatusInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_status_invalid", nil)
	case errors.Is(err, ErrDirectSessionInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.direct_session_invalid", nil)
	case errors.Is(err, ErrDirectRetry):
		ginutil.RespondError(c, response.CodeBadRequest, "error.direct_retry", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, "error.direct_check_progress", nil)
	}
}

// AdminGetOrderDeliveryHostedRechargeStatus 管理员获取托管直充订单买家进度。
func (h *AdminHandler) AdminGetOrderDeliveryHostedRechargeStatus(c *gin.Context) {
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.deliveryAssist.HostedRechargeStatus == nil || orderNo == "" || len(orderNo) > 64 {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	st, err := h.deliveryAssist.HostedRechargeStatus(c.Request.Context(), orderNo)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", nil)
		return
	}
	if st == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	response.Success(c, st)
}

// AdminOpenOrderDeliveryHostedRechargeEntry 管理员协助获取托管直充入口链接。
func (h *AdminHandler) AdminOpenOrderDeliveryHostedRechargeEntry(c *gin.Context) {
	adminID, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.deliveryAssist.HostedRechargeEntry == nil || orderNo == "" || len(orderNo) > 64 {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	c.Header("Cache-Control", "no-store")
	entry, err := h.deliveryAssist.HostedRechargeEntry(c.Request.Context(), orderNo)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeBadRequest, "error.hosted_recharge_entry_unavailable", nil)
		return
	}
	logger.Infow("admin_order_delivery_hosted_entry_opened", "admin_id", adminID, "order_no", orderNo)
	response.Success(c, entry)
}

// AdminSubmitOrderDeliveryHostedRecharge 管理员协助提交托管直充凭据。
func (h *AdminHandler) AdminSubmitOrderDeliveryHostedRecharge(c *gin.Context) {
	adminID, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.deliveryAssist.HostedRechargeSubmit == nil || orderNo == "" || len(orderNo) > 64 {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	c.Header("Cache-Control", "no-store")
	input, errKey := decodeHostedRechargeSubmitRequest(c)
	if errKey != "" {
		ginutil.RespondError(c, response.CodeBadRequest, errKey, nil)
		return
	}
	// Never log errors or raw body from credential-bearing submissions.
	status, err := h.deliveryAssist.HostedRechargeSubmit(c.Request.Context(), orderNo, input)
	if err != nil {
		respondHostedRechargeSubmitError(c, err, "error.order_not_found")
		return
	}
	logger.Infow("admin_order_delivery_hosted_submitted", "admin_id", adminID, "order_no", orderNo)
	response.Success(c, status)
}
