package orderhttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/i18n"
	"github.com/dujiao-next/internal/logger"
	groupbuy "github.com/dujiao-next/internal/modules/groupbuy/contract"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	"github.com/dujiao-next/internal/modules/order/application/reissue"
	orderpresenter "github.com/dujiao-next/internal/modules/order/transport/presenter"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// RegisterGuestClaimRoute 仅挂载在会员鉴权和限流之后。
func RegisterGuestClaimRoute(user gin.IRoutes, orders *orderapp.OrderService) {
	user.POST("/orders/:order_no/claim-guest", guestClaimHandler(orders, false))
	user.POST("/orders/:order_no/claim-guest/code", guestClaimHandler(orders, true))
}

func guestClaimHandler(orders *orderapp.OrderService, sendCode bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		uid, ok := ginutil.GetUserID(c)
		if !ok {
			return
		}
		if c.GetBool("storefront_session") {
			ginutil.RespondError(c, response.CodeForbidden, "error.forbidden", nil)
			return
		}
		var input struct {
			Email    string `json:"email"`
			Password string `json:"order_password"`
			Code     string `json:"code"`
		}
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
		decoder.DisallowUnknownFields()
		if c.ContentType() != gin.MIMEJSON || decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF {
			ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
			return
		}
		orderNo := strings.TrimSpace(c.Param("order_no"))
		var err error
		var retryAfter int
		if sendCode {
			retryAfter, err = orders.SendGuestClaimCode(c.Request.Context(), tenantFromRequest(c), orderNo, uid, input.Email, input.Password, i18n.ResolveLocale(c))
		} else {
			err = orders.ClaimGuestOrder(tenantFromRequest(c), orderNo, uid, input.Email, input.Password, input.Code)
		}
		switch {
		case errors.Is(err, orderapp.ErrGuestOrderNotFound):
			ginutil.RespondError(c, response.CodeBadRequest, "error.guest_claim_invalid", nil)
		case errors.Is(err, orderapp.ErrOrderStatusInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.guest_claim_status", nil)
		case errors.Is(err, orderapp.ErrGuestClaimCodeInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.verify_code_invalid", nil)
		case errors.Is(err, orderapp.ErrGuestClaimCodeFrequent):
			ginutil.RespondError(c, response.CodeTooManyRequests, "error.verify_code_too_frequent", nil)
		case errors.Is(err, orderapp.ErrGuestClaimCodeSend):
			ginutil.RespondError(c, response.CodeInternal, "error.guest_claim_code_send", nil)
		case err != nil:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", nil)
		case sendCode:
			response.Success(c, gin.H{"retry_after": retryAfter})
		default:
			response.Success(c, gin.H{"order_no": orderNo})
		}
	}
}

// UserOrderListFilter 用户订单列表过滤。
type UserOrderListFilter struct {
	Page     int
	PageSize int
	UserID   uint
	Status   string
	OrderNo  string
	ReadOnly bool
}

// UserOrderQuery 用户订单查询与取消端口。
type UserOrderQuery interface {
	ListOrdersByUserForTenant(tenant reseller.TenantContext, filter UserOrderListFilter) ([]orderdomain.Order, int64, error)
	StatsOrdersByUserForTenant(tenant reseller.TenantContext, filter UserOrderListFilter) (map[string]int64, error)
	GetOrderByUserOrderNoForTenant(tenant reseller.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error)
	GetUserOrderSnapshotForTenant(tenant reseller.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error)
	GetAnyOrderByUserOrderNoForTenant(tenant reseller.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error)
	CancelOrder(orderID uint, userID uint) (*orderdomain.Order, error)
}

// AvailablePaymentChannelFilter 可用支付渠道过滤。
type AvailablePaymentChannelFilter struct {
	TargetAmount *money.Amount
	User         *userdomain.User
	PaymentType  string
}

// PaymentChannelPolicy 订单可用支付渠道端口。
type PaymentChannelPolicy interface {
	FrozenPayment(order *orderdomain.Order) *groupbuy.Frozen
	HostedPaymentWindow(ctx context.Context, orderID uint, expiresAt *time.Time) (bool, *time.Time, error)
	PendingPaymentReviewOrderIDs(orderIDs []uint) (map[uint]bool, error)
	HasPendingPaymentReview(orderID uint) (bool, error)
	GetAllowedChannelIDsForOrder(items []orderdomain.OrderItem) []uint
	GetAvailableChannels(filter AvailablePaymentChannelFilter) ([]map[string]interface{}, error)
}

// RefundRecordDirectory 退款记录查询端口。
type RefundRecordDirectory interface {
	ListByOrderIDs(orderIDs []uint) ([]orderdomain.OrderRefundRecord, error)
}

// UserLookup 用户查询端口。
type UserLookup interface {
	GetByID(id uint) (*userdomain.User, error)
}

// OrderPaymentChannelsRequest 查询订单可用支付渠道请求
type OrderPaymentChannelsRequest struct {
	Amount  string             `json:"amount" binding:"required"`
	OrderNo string             `json:"order_no"`
	Items   []OrderItemRequest `json:"items"`
}

// UserHandler 处理前台用户订单 HTTP（只读 + 取消 + 支付渠道查询）。
type UserHandler struct {
	orders          UserOrderQuery
	payments        PaymentChannelPolicy
	refunds         RefundRecordDirectory
	users           UserLookup
	direct          DirectStatusReader
	authorizeDirect DirectAuthorizer
	hostedStatus    HostedRechargeStatusReader
	hostedEntry     HostedRechargeEntryOpener
	hostedSubmit    HostedRechargeSubmitter
	invoiceReader   InvoiceFileReader
	invoiceSearcher UserInvoiceTitleSearcher
	groupRoles      groupbuy.OrderRoleDirectory
}

func (h *UserHandler) SetGroupBuyRoles(roles groupbuy.OrderRoleDirectory) {
	if h != nil {
		h.groupRoles = roles
	}
}

type HostedRechargeStatusReader func(ctx context.Context, orderNo string, userID uint) (*quefacontract.BuyerStatus, error)
type HostedRechargeEntryOpener func(ctx context.Context, orderNo string, userID uint) (*quefacontract.FulfillmentEntryResult, error)
type HostedRechargeSubmitter func(ctx context.Context, orderNo string, userID uint, input quefacontract.SubmitRedemptionInput) (*quefacontract.BuyerStatus, error)

func (h *UserHandler) SetHostedRecharge(status HostedRechargeStatusReader, entry HostedRechargeEntryOpener) {
	if h != nil {
		h.hostedStatus = status
		h.hostedEntry = entry
	}
}

func (h *UserHandler) SetHostedRechargeSubmitter(submit HostedRechargeSubmitter) {
	if h != nil {
		h.hostedSubmit = submit
	}
}

func (h *UserHandler) SetInvoiceFileReader(reader InvoiceFileReader) {
	if h != nil {
		h.invoiceReader = reader
	}
}

func (h *UserHandler) SetInvoiceTitleSearcher(searcher UserInvoiceTitleSearcher) {
	if h != nil {
		h.invoiceSearcher = searcher
	}
}

const maxHostedRechargeSubmitBodyBytes = 320 << 10

func decodeHostedRechargeSubmitRequest(c *gin.Context) (quefacontract.SubmitRedemptionInput, string) {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxHostedRechargeSubmitBodyBytes))
	decoder.DisallowUnknownFields()
	var body struct {
		CredentialMode         string `json:"credential_mode"`
		Session                string `json:"session"`
		AccessToken            string `json:"access_token"`
		CustomerConfirmedEmail bool   `json:"customer_confirmed_email"`
	}
	decodeErr := decoder.Decode(&body)
	if decodeErr == nil {
		decodeErr = decoder.Decode(new(json.RawMessage))
	} else if decodeErr == io.EOF {
		decodeErr = io.ErrUnexpectedEOF
	}
	if decodeErr != io.EOF {
		var oversized *http.MaxBytesError
		if errors.As(decodeErr, &oversized) {
			return quefacontract.SubmitRedemptionInput{}, "error.request_too_large"
		}
		return quefacontract.SubmitRedemptionInput{}, "error.bad_request"
	}
	return quefacontract.SubmitRedemptionInput{
		CredentialMode:         body.CredentialMode,
		Session:                body.Session,
		AccessToken:            body.AccessToken,
		CustomerConfirmedEmail: body.CustomerConfirmedEmail,
	}, ""
}

func respondHostedRechargeSubmitError(c *gin.Context, err error, notFoundKey string) {
	var rejected *quefacontract.RedemptionRejectedError
	switch {
	case errors.Is(err, ErrOrderNotFound) || errors.Is(err, ErrGuestOrderNotFound):
		ginutil.RespondError(c, response.CodeNotFound, notFoundKey, nil)
	case errors.As(err, &rejected):
		if strings.TrimSpace(rejected.Message) != "" {
			response.Error(c, response.CodeBadRequest, rejected.Message)
			return
		}
		ginutil.RespondError(c, response.CodeBadRequest, "error.hosted_recharge_credential_invalid", nil)
	case errors.Is(err, quefacontract.ErrCredentialInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.hosted_recharge_credential_invalid", nil)
	case errors.Is(err, quefacontract.ErrRedemptionNotAllowed):
		ginutil.RespondError(c, response.CodeBadRequest, "error.hosted_recharge_submit_unavailable", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, "error.hosted_recharge_submit_pending", nil)
	}
}

func (h *UserHandler) SubmitHostedRecharge(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	tenant := tenantFromRequest(c)
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.hostedSubmit == nil || orderNo == "" || len(orderNo) > 64 || !tenant.IsMain || tenant.ResellerID != nil || tenant.Unavailable {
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
	status, err := h.hostedSubmit(c.Request.Context(), orderNo, uid, input)
	if err != nil {
		respondHostedRechargeSubmitError(c, err, "error.order_not_found")
		return
	}
	response.Success(c, status)
}

func (h *UserHandler) GetHostedRechargeStatus(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	tenant := tenantFromRequest(c)
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.hostedStatus == nil || orderNo == "" || !tenant.IsMain || tenant.ResellerID != nil || tenant.Unavailable {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	readOnly := c.GetBool("storefront_session")
	if readOnly {
		// 现有托管状态查询只按订单号和用户定位，代看时额外限定主站订单。
		order, err := h.orders.GetUserOrderSnapshotForTenant(tenant, orderNo, uid)
		if err != nil || order == nil {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
	}
	st, err := h.hostedStatus(c.Request.Context(), orderNo, uid)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", nil)
		return
	}
	if st == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	if readOnly {
		// 只展示进度，不返回上游自由文本、账号提示或可操作入口。
		st = &quefacontract.BuyerStatus{
			Stage: st.Stage, ProgressStage: st.ProgressStage, ProgressUpdatedAt: st.ProgressUpdatedAt,
			AttemptNo: st.AttemptNo, Paused: st.Paused, UpdatedAt: st.UpdatedAt, CompletedAt: st.CompletedAt,
		}
	}
	response.Success(c, st)
}

func (h *UserHandler) OpenHostedRechargeEntry(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	tenant := tenantFromRequest(c)
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.hostedEntry == nil || orderNo == "" || !tenant.IsMain || tenant.ResellerID != nil || tenant.Unavailable {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	c.Header("Cache-Control", "no-store")
	entry, err := h.hostedEntry(c.Request.Context(), orderNo, uid)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeBadRequest, "error.hosted_recharge_entry_unavailable", nil)
		return
	}
	response.Success(c, entry)
}

type DirectStatus struct {
	Stage            string    `json:"stage"`
	UpdatedAt        time.Time `json:"updated_at"`
	RenewalCancelled *bool     `json:"renewal_cancelled,omitempty"`
}

type DirectStatusReader func(context.Context, string, uint) (*DirectStatus, error)

func NewUserHandler(orders UserOrderQuery, payments PaymentChannelPolicy, refunds RefundRecordDirectory, users UserLookup, direct DirectStatusReader) *UserHandler {
	if orders == nil {
		panic("order user handler: orders is nil")
	}
	return &UserHandler{orders: orders, payments: payments, refunds: refunds, users: users, direct: direct}
}

func (h *UserHandler) SetDirectAuthorizer(authorize DirectAuthorizer) {
	h.authorizeDirect = authorize
}

func (h *UserHandler) GetDirectStatus(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	tenant := tenantFromRequest(c)
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.direct == nil || orderNo == "" || !tenant.IsMain || tenant.ResellerID != nil || tenant.Unavailable {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	status, err := h.direct(c.Request.Context(), orderNo, uid)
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

type DirectAuthorizer func(context.Context, string, uint, string) error

var (
	ErrDirectSessionInvalid = errors.New("direct recharge session invalid")
	ErrDirectRetry          = errors.New("direct recharge can be retried")
)

func (h *UserHandler) AuthorizeDirect(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	tenant := tenantFromRequest(c)
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if h.authorizeDirect == nil || orderNo == "" || len(orderNo) > 64 || !tenant.IsMain || tenant.ResellerID != nil || tenant.Unavailable {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		return
	}
	c.Header("Cache-Control", "no-store")
	session, errKey := decodeDirectAuthorizeSession(c)
	if errKey != "" {
		ginutil.RespondError(c, response.CodeBadRequest, errKey, nil)
		return
	}
	// The workflow may forward the token to the synchronous check. Never log
	// errors from this credential-bearing request or return their raw text.
	err := h.authorizeDirect(c.Request.Context(), orderNo, uid, session)
	switch {
	case err == nil:
		response.Success(c, nil)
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

const (
	maxDirectAuthorizeBodyBytes = 256 << 10
	nextAuthSessionCookiePrefix = "__Secure-next-auth.session-token="
)

func decodeDirectAuthorizeSession(c *gin.Context) (string, string) {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, maxDirectAuthorizeBodyBytes))
	decoder.DisallowUnknownFields()
	var input struct {
		Session string `json:"session"`
	}
	decodeErr := decoder.Decode(&input)
	if decodeErr == nil {
		decodeErr = decoder.Decode(new(json.RawMessage))
	} else if decodeErr == io.EOF {
		decodeErr = io.ErrUnexpectedEOF
	}
	if decodeErr != io.EOF {
		var oversized *http.MaxBytesError
		if errors.As(decodeErr, &oversized) {
			return "", "error.request_too_large"
		}
		return "", "error.bad_request"
	}
	return parseBuyerDirectSession(input.Session)
}

func extractNextAuthSessionCookie(value string) (string, bool) {
	idx := strings.Index(value, nextAuthSessionCookiePrefix)
	if idx < 0 {
		return "", false
	}
	if idx > 0 {
		prev := value[idx-1]
		if prev != ';' && prev != ' ' && prev != '\t' && prev != '\r' && prev != '\n' {
			return "", false
		}
	}
	rest := value[idx+len(nextAuthSessionCookiePrefix):]
	if sep := strings.IndexAny(rest, ";\r\n"); sep >= 0 {
		rest = rest[:sep]
	}
	rest = strings.TrimSpace(rest)
	if len(rest) >= 2 && rest[0] == '"' && rest[len(rest)-1] == '"' {
		rest = strings.TrimSpace(rest[1 : len(rest)-1])
	}
	return rest, true
}

func parseBuyerDirectSession(input string) (string, string) {
	value := strings.TrimSpace(input)
	explicit := false
	switch {
	case strings.HasPrefix(value, "{"):
		var session struct {
			Token            string `json:"sessionToken"`
			TokenSnake       string `json:"session_token"`
			AccessToken      string `json:"accessToken"`
			AccessTokenSnake string `json:"access_token"`
		}
		if json.Unmarshal([]byte(value), &session) != nil {
			return "", "error.direct_session_invalid"
		}
		// Forward only the session token, even if the pasted JSON contains
		// additional fields such as account details or an access token.
		value = strings.TrimSpace(session.Token)
		if value == "" {
			value = strings.TrimSpace(session.TokenSnake)
		}
		if value == "" {
			if strings.TrimSpace(session.AccessToken) != "" || strings.TrimSpace(session.AccessTokenSnake) != "" {
				return "", "error.direct_session_missing_token"
			}
			return "", "error.direct_session_invalid"
		}
		explicit = true
	default:
		if cookieToken, ok := extractNextAuthSessionCookie(value); ok {
			value = cookieToken
			explicit = true
		} else if len(value) >= 2 && value[0] == '"' && value[len(value)-1] == '"' {
			value = strings.TrimSpace(value[1 : len(value)-1])
		}
	}
	if value == "" || strings.ContainsAny(value, "{}[]\"\\") || strings.IndexFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r)
	}) >= 0 {
		return "", "error.direct_session_invalid"
	}
	if !explicit && strings.HasPrefix(value, "eyJ") && strings.Count(value, ".") == 2 {
		return "", "error.direct_session_missing_token"
	}
	return value, ""
}

func tenantFromRequest(c *gin.Context) reseller.TenantContext {
	return reseller.TenantOrMain(c.Request.Context())
}

// ListOrders 获取订单列表
func (h *UserHandler) ListOrders(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}

	page, pageSize := ginutil.ParsePagination(c)
	status := strings.TrimSpace(c.Query("status"))
	orderNo := strings.TrimSpace(c.Query("order_no"))

	readOnly := c.GetBool("storefront_session")
	orders, total, err := h.orders.ListOrdersByUserForTenant(tenantFromRequest(c), UserOrderListFilter{
		Page:     page,
		PageSize: pageSize,
		UserID:   uid,
		Status:   status,
		OrderNo:  orderNo,
		ReadOnly: readOnly,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}

	pagination := response.BuildPagination(page, pageSize, total)
	rows := orderSummariesWithReviews(h.payments, orders)
	enrichOrderSummaryGroupBuyRoles(h.groupRoles, orders, rows)
	if readOnly {
		for i := range rows {
			rows[i].RedactForStorefrontSession()
		}
	}
	response.SuccessWithPage(c, rows, pagination)
}

// OrderStats 按状态聚合当前用户订单数量（基于全量数据，仅复用关键词筛选）
func (h *UserHandler) OrderStats(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}

	orderNo := strings.TrimSpace(c.Query("order_no"))
	stats, err := h.orders.StatsOrdersByUserForTenant(tenantFromRequest(c), UserOrderListFilter{
		UserID:  uid,
		OrderNo: orderNo,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}

	var total int64
	for _, v := range stats {
		total += v
	}
	response.Success(c, gin.H{
		"total":     total,
		"by_status": stats,
	})
}

// GetOrderByOrderNo 按订单号获取订单详情
func (h *UserHandler) GetOrderByOrderNo(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}

	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	readOnly := c.GetBool("storefront_session")
	getOrder := h.orders.GetOrderByUserOrderNoForTenant
	if readOnly {
		getOrder = h.orders.GetUserOrderSnapshotForTenant
	}
	order, err := getOrder(tenantFromRequest(c), orderNo, uid)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}

	orderDetail := newBuyerOrderDetail(c.Request.Context(), order, h.payments, h.refunds)
	enrichOrderDetailGroupBuyRole(h.groupRoles, order, &orderDetail)
	if readOnly {
		orderDetail.RedactForStorefrontSession()
	}
	response.Success(c, orderDetail)
}

// DownloadFulfillment 下载订单交付内容（登录用户）
func (h *UserHandler) DownloadFulfillment(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	order, err := h.orders.GetAnyOrderByUserOrderNoForTenant(tenantFromRequest(c), orderNo, uid)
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

// DownloadInvoiceFile 下载已开具订单的电子发票文件（登录用户）
func (h *UserHandler) DownloadInvoiceFile(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}
	if h.invoiceReader == nil {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_invoice_file_not_found", nil)
		return
	}
	order, err := h.orders.GetOrderByUserOrderNoForTenant(tenantFromRequest(c), orderNo, uid)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}
	if order == nil || !order.InvoiceRequested || order.InvoiceStatus != constants.OrderInvoiceStatusIssued {
		ginutil.RespondError(c, response.CodeNotFound, "error.order_invoice_file_not_found", nil)
		return
	}
	file, err := h.invoiceReader(order)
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

// SearchInvoiceTitles 登录用户搜索发票抬头自动补全（本人历史抬头 + 外部企业库）
func (h *UserHandler) SearchInvoiceTitles(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	if h.invoiceSearcher == nil {
		response.Success(c, []InvoiceTitleSuggestion{})
		return
	}
	keyword := strings.TrimSpace(c.Query("q"))
	items, err := h.invoiceSearcher(c.Request.Context(), uid, keyword)
	if err != nil {
		response.Success(c, []InvoiceTitleSuggestion{})
		return
	}
	if items == nil {
		items = []InvoiceTitleSuggestion{}
	}
	response.Success(c, items)
}

// GetOrderPaymentChannels 获取当前用户订单可用支付渠道（按金额与商品范围过滤）
func (h *UserHandler) GetOrderPaymentChannels(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}

	var req OrderPaymentChannelsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	amount, err := decimal.NewFromString(strings.TrimSpace(req.Amount))
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if amount.LessThanOrEqual(decimal.Zero) {
		response.Success(c, []map[string]interface{}{})
		return
	}

	var user *userdomain.User
	if h.users != nil {
		user, _ = h.users.GetByID(uid)
	}
	if h.payments == nil {
		ginutil.RespondError(c, response.CodeInternal, "error.payment_fetch_failed", nil)
		return
	}
	channels, err := h.payments.GetAvailableChannels(AvailablePaymentChannelFilter{
		TargetAmount: &money.Amount{Decimal: amount},
		User:         user,
		PaymentType:  constants.PaymentTypeOrder,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.payment_fetch_failed", err)
		return
	}

	var allowedIDs []uint
	orderNo := strings.TrimSpace(req.OrderNo)
	switch {
	case orderNo != "":
		order, orderErr := h.orders.GetOrderByUserOrderNoForTenant(tenantFromRequest(c), orderNo, uid)
		if orderErr != nil {
			if errors.Is(orderErr, ErrOrderNotFound) {
				ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
				return
			}
			ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", orderErr)
			return
		}
		allItems := append([]orderdomain.OrderItem{}, order.Items...)
		for _, child := range order.Children {
			allItems = append(allItems, child.Items...)
		}
		allowedIDs = h.payments.GetAllowedChannelIDsForOrder(allItems)
		if order.GroupBuy {
			allowedIDs = frozenChannels(allowedIDs, h.payments.FrozenPayment(order))
		}
	case len(req.Items) > 0:
		orderItems := make([]orderdomain.OrderItem, 0, len(req.Items))
		for _, item := range req.Items {
			if item.ProductID == 0 {
				continue
			}
			orderItems = append(orderItems, orderdomain.OrderItem{ProductID: item.ProductID})
		}
		allowedIDs = h.payments.GetAllowedChannelIDsForOrder(orderItems)
	}

	// nil 表示商品未限制渠道；空切片表示限制后无可用渠道。
	if allowedIDs != nil {
		allowedSet := make(map[uint]struct{}, len(allowedIDs))
		for _, id := range allowedIDs {
			allowedSet[id] = struct{}{}
		}
		filtered := make([]map[string]interface{}, 0, len(channels))
		for _, channel := range channels {
			channelID, ok := channel["id"].(uint)
			if !ok {
				continue
			}
			if _, matched := allowedSet[channelID]; matched {
				filtered = append(filtered, channel)
			}
		}
		channels = filtered
	}

	response.Success(c, channels)
}

// CancelOrder 用户取消订单
func (h *UserHandler) CancelOrder(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}

	orderNo := strings.TrimSpace(c.Param("order_no"))
	if orderNo == "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.order_item_invalid", nil)
		return
	}

	tenant := tenantFromRequest(c)
	found, err := h.orders.GetOrderByUserOrderNoForTenant(tenant, orderNo, uid)
	if err != nil {
		if errors.Is(err, ErrOrderNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.order_fetch_failed", err)
		return
	}

	order, err := h.orders.CancelOrder(found.ID, uid)
	if err != nil {
		switch {
		case errors.Is(err, ErrOrderNotFound):
			ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
		case errors.Is(err, ErrOrderCancelNotAllowed):
			ginutil.RespondError(c, response.CodeBadRequest, "error.order_cancel_not_allowed", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", err)
		}
		return
	}

	response.Success(c, orderpresenter.NewOrderDetail(order))
}

func orderSummariesWithReviews(payments PaymentChannelPolicy, orders []orderdomain.Order) []orderpresenter.OrderSummary {
	rows := orderpresenter.NewOrderSummaryList(orders)
	if payments == nil {
		return rows
	}
	var ids []uint
	for _, order := range orders {
		if order.Status == constants.OrderStatusPendingPayment {
			ids = append(ids, order.ID)
		}
	}
	if len(ids) == 0 {
		return rows
	}
	reviews, err := payments.PendingPaymentReviewOrderIDs(ids)
	if err != nil {
		logger.Warnw("order_list_payment_review_lookup_failed", "error", err)
		return rows
	}
	for i := range rows {
		rows[i].PaymentReviewPending = reviews[orders[i].ID]
	}
	return rows
}

func resolveOrderGroupBuyRoles(roles groupbuy.OrderRoleDirectory, orders []orderdomain.Order) map[uint]string {
	out := make(map[uint]string, len(orders))
	ids := make([]uint, 0, len(orders))
	for _, o := range orders {
		if o.ID == 0 {
			continue
		}
		if o.GroupBuy {
			out[o.ID] = "member"
		}
		ids = append(ids, o.ID)
	}
	if roles == nil || len(ids) == 0 {
		return out
	}
	found, err := roles.OrderRoles(ids)
	if err != nil {
		logger.Warnw("order_group_buy_roles_lookup_failed", "error", err)
		return out
	}
	for id, role := range found {
		if role == "leader" || role == "member" {
			out[id] = role
		}
	}
	return out
}

func enrichOrderSummaryGroupBuyRoles(roles groupbuy.OrderRoleDirectory, orders []orderdomain.Order, rows []orderpresenter.OrderSummary) {
	if len(orders) == 0 || len(rows) == 0 {
		return
	}
	roleMap := resolveOrderGroupBuyRoles(roles, orders)
	for i := range rows {
		if i < len(orders) {
			if role := roleMap[orders[i].ID]; role != "" {
				rows[i].GroupBuyRole = role
			}
		}
	}
}

func enrichOrderDetailGroupBuyRole(roles groupbuy.OrderRoleDirectory, order *orderdomain.Order, detail *orderpresenter.OrderDetail) {
	if order == nil || detail == nil {
		return
	}
	roleMap := resolveOrderGroupBuyRoles(roles, []orderdomain.Order{*order})
	if role := roleMap[order.ID]; role != "" {
		detail.GroupBuyRole = role
	}
}

func newBuyerOrderDetail(ctx context.Context, order *orderdomain.Order, payments PaymentChannelPolicy, refunds RefundRecordDirectory) orderpresenter.OrderDetail {
	detail := orderpresenter.NewOrderDetailTruncated(order)
	enrichOrderWithAllowedChannels(payments, order, &detail)
	enrichOrderWithRefundRecords(refunds, order, &detail)
	if payments == nil || order.Status != constants.OrderStatusPendingPayment || !order.HasQuefaHosted() ||
		detail.PaymentReviewPending || (detail.GroupBuy != nil && detail.GroupBuy.Verifying) {
		return detail
	}
	waiting, deadline, err := payments.HostedPaymentWindow(ctx, order.ID, order.ExpiresAt)
	if err != nil {
		logger.Warnw("order_hosted_payment_window_lookup_failed", "order_id", order.ID, "error", err)
	} else if waiting {
		detail.PaymentAwaitingClosure = true
		detail.PaymentDeadline = deadline
	}
	return detail
}

func enrichOrderWithAllowedChannels(payments PaymentChannelPolicy, order *orderdomain.Order, detail *orderpresenter.OrderDetail) {
	if payments == nil || order == nil || detail == nil {
		return
	}
	if order.Status == constants.OrderStatusPendingPayment {
		if order.GroupBuy {
			detail.GroupBuy = payments.FrozenPayment(order)
			if detail.GroupBuy == nil {
				detail.GroupBuy = &groupbuy.Frozen{Verifying: true}
			}
		}
		pending, err := payments.HasPendingPaymentReview(order.ID)
		if err != nil {
			logger.Warnw("order_payment_review_lookup_failed", "order_id", order.ID, "error", err)
		} else if pending {
			detail.PaymentReviewPending = true
			detail.AllowedPaymentChannelIDs = &[]uint{}
			return
		}
	}
	allItems := order.Items
	for _, child := range order.Children {
		allItems = append(allItems, child.Items...)
	}
	allowed := payments.GetAllowedChannelIDsForOrder(allItems)
	if order.GroupBuy {
		allowed = frozenChannels(allowed, detail.GroupBuy)
	}
	if allowed != nil {
		detail.AllowedPaymentChannelIDs = &allowed
	}
}

func frozenChannels(allowed []uint, f *groupbuy.Frozen) []uint {
	if f == nil || f.Verifying || f.ChannelID == 0 {
		return []uint{}
	}
	if allowed == nil {
		return []uint{f.ChannelID}
	}
	for _, id := range allowed {
		if id == f.ChannelID {
			return []uint{id}
		}
	}
	f.Verifying = true
	return []uint{}
}

func collectRefundRelevantOrderIDs(order *orderdomain.Order) []uint {
	if order == nil || order.ID == 0 {
		return nil
	}
	seen := map[uint]struct{}{}
	ids := make([]uint, 0, 1+len(order.Children))
	appendID := func(id uint) {
		if id == 0 {
			return
		}
		if _, ok := seen[id]; ok {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	appendID(order.ID)
	for _, child := range order.Children {
		appendID(child.ID)
	}
	return ids
}

func enrichOrderWithRefundRecords(refunds RefundRecordDirectory, order *orderdomain.Order, detail *orderpresenter.OrderDetail) {
	if order == nil || detail == nil || refunds == nil {
		return
	}
	status := strings.ToLower(strings.TrimSpace(detail.Status))
	if status != constants.OrderStatusRefunded && status != constants.OrderStatusPartiallyRefunded {
		return
	}

	orderIDs := collectRefundRelevantOrderIDs(order)
	if len(orderIDs) == 0 {
		return
	}
	records, err := refunds.ListByOrderIDs(orderIDs)
	if err != nil {
		logger.Warnw("public_order_refund_records_fetch_failed",
			"order_id", order.ID,
			"order_no", order.OrderNo,
			"error", err,
		)
		return
	}
	if len(records) == 0 {
		return
	}

	detail.RefundRecords = make([]orderpresenter.OrderRefundResp, 0, len(records))
	for _, record := range records {
		detail.RefundRecords = append(detail.RefundRecords, orderpresenter.OrderRefundResp{
			Type:      strings.TrimSpace(record.Type),
			Amount:    record.Amount,
			Currency:  strings.TrimSpace(record.Currency),
			Remark:    strings.TrimSpace(record.Remark),
			CreatedAt: record.CreatedAt,
		})
	}
}

func respondFulfillmentDownload(c *gin.Context, order *orderdomain.Order) {
	payload := collectFulfillmentPayload(order)
	if payload == "" {
		ginutil.RespondError(c, response.CodeNotFound, "error.fulfillment_not_found", nil)
		return
	}
	filename := "fulfillment-" + order.OrderNo + ".txt"
	c.Header("Content-Type", "text/plain; charset=utf-8")
	c.Header("Content-Disposition", "attachment; filename=\""+filename+"\"")
	c.Data(200, "text/plain; charset=utf-8", []byte(payload))
}

func collectFulfillmentPayload(order *orderdomain.Order) string {
	if order.Fulfillment != nil && order.Fulfillment.Payload != "" {
		return order.Fulfillment.Payload
	}
	var parts []string
	for _, child := range order.Children {
		if child.Fulfillment != nil && child.Fulfillment.Payload != "" {
			parts = append(parts, child.Fulfillment.Payload)
		}
	}
	return strings.Join(parts, "\n")
}

func RegisterInvoiceReissueRoutes(read, write gin.IRoutes, service *reissue.Service, guest bool) {
	const path = "/orders/:order_no/invoice-reissue"
	read.POST(path+"/preview", invoiceReissueHandler(service, guest, "preview"))
	read.POST(path+"/status", invoiceReissueHandler(service, guest, "status"))
	write.POST(path, invoiceReissueHandler(service, guest, "submit"))
}

func invoiceReissueHandler(service *reissue.Service, guest bool, action string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		tenant := tenantFromRequest(c)
		if c.GetBool("storefront_session") || !tenant.IsMain || tenant.ResellerID != nil || tenant.Unavailable {
			ginutil.RespondError(c, response.CodeForbidden, "error.forbidden", nil)
			return
		}
		b := reissue.InvoiceBuyer{OrderNo: strings.TrimSpace(c.Param("order_no")), IP: c.ClientIP(), Scheme: ginutil.RequestScheme(c)}
		var ok bool
		if guest {
			b.Email, b.Password, ok = ginutil.GetGuestCredentials(c)
			if !ok {
				ginutil.RespondError(c, response.CodeNotFound, "error.guest_order_not_found", nil)
				return
			}
		} else {
			b.UserID, ok = ginutil.GetUserID(c)
			if !ok {
				return
			}
		}
		decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 8192))
		decoder.DisallowUnknownFields()
		bind := func(target any) bool {
			return service != nil && b.OrderNo != "" && len(b.OrderNo) <= 64 && c.ContentType() == gin.MIMEJSON && decoder.Decode(target) == nil && decoder.Decode(new(any)) == io.EOF
		}
		var v reissue.ReissueView
		var err error
		ctx := c.Request.Context()
		switch action {
		case "preview":
			var input struct {
				Kind string `json:"invoice_type"`
			}
			if !bind(&input) {
				ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
				return
			}
			v, err = service.Preview(ctx, b, input.Kind)
		case "status":
			var input struct {
				No string `json:"request_no"`
			}
			if !bind(&input) || input.No == "" || len(input.No) > 48 {
				ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
				return
			}
			v, err = service.Status(ctx, b, input.No)
		case "submit":
			var input reissue.ReissueSubmission
			if !bind(&input) {
				ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
				return
			}
			v, err = service.Submit(ctx, b, input)
		}
		switch {
		case err == nil:
			response.Success(c, v)
		case errors.Is(err, orderapp.ErrOrderNotFound):
			key := "error.order_not_found"
			if guest {
				key = "error.guest_order_not_found"
			}
			ginutil.RespondError(c, response.CodeNotFound, key, nil)
		case errors.Is(err, reissue.ErrReissueChanged):
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_reissue_changed", nil)
		case errors.Is(err, reissue.ErrReissueUnavailable):
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_reissue_unavailable", nil)
		case errors.Is(err, orderapp.ErrInvoiceInfoInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_info_invalid", nil)
		case errors.Is(err, orderapp.ErrInvoiceDisabled):
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_disabled", nil)
		case errors.Is(err, orderapp.ErrInvoiceMinAmountNotMet):
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_min_amount_not_met", nil)
		case errors.Is(err, reissue.ErrReissuePayment):
			ginutil.RespondError(c, response.CodeBadRequest, "error.invoice_reissue_payment", nil)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.order_update_failed", nil)
		}
	}
}
