package orderhttp

import (
	"context"
	"errors"
	"net/url"
	"regexp"
	"strings"

	paymentpresenter "github.com/dujiao-next/internal/modules/payment/transport/presenter"

	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	"github.com/dujiao-next/internal/i18n"
	captcha "github.com/dujiao-next/internal/modules/captcha/contract"
	captchahttp "github.com/dujiao-next/internal/modules/captcha/transport/http"
	groupbuy "github.com/dujiao-next/internal/modules/groupbuy/contract"
	orderpresenter "github.com/dujiao-next/internal/modules/order/transport/presenter"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
)

// OrderCreateService 订单创建端口。
type OrderCreateService interface {
	CreateOrder(input CreateOrderInput) (*orderdomain.Order, error)
	CreateGuestOrder(input CreateGuestOrderInput) (*orderdomain.Order, error)
}

// GuestCreateCaptcha 游客下单验证码端口。
type GuestCreateCaptcha interface {
	VerifyGuestCreateOrder(payload captchahttp.CaptchaPayloadRequest, clientIP string) error
}

// CreatePaymentInput 创建支付输入。
type CreatePaymentInput struct {
	OrderID       uint
	ChannelID     uint
	UseBalance    bool
	ClientIP      string
	Context       context.Context
	RequestScheme string
}

// CreatePaymentResult 创建支付结果。
type CreatePaymentResult struct {
	Payment          *paymentdomain.Payment
	OrderPaid        bool
	WalletPaidAmount money.Amount
	OnlinePayAmount  money.Amount
}

// OrderPaymentCreator 订单支付创建端口。
type OrderPaymentCreator interface {
	CreatePayment(input CreatePaymentInput) (*CreatePaymentResult, error)
}

// CreateOrderAndPayRequest 创建订单并发起支付请求
type CreateOrderAndPayRequest struct {
	groupbuy.Selection
	Items               []OrderItemRequest      `json:"items" binding:"required"`
	CouponCode          string                  `json:"coupon_code"`
	AffiliateCode       string                  `json:"affiliate_code"`
	AffiliateVisitorKey string                  `json:"affiliate_visitor_key"`
	SourceDomain        string                  `json:"source_domain"`
	ManualFormData      map[string]jsonmap.JSON `json:"manual_form_data"`
	InvoiceRequested    bool                    `json:"invoice_requested"`
	InvoiceInfo         jsonmap.JSON            `json:"invoice_info"`
	ChannelID           uint                    `json:"channel_id"`
	UseBalance          bool                    `json:"use_balance"`
}

// CreateGuestOrderAndPayRequest 游客创建订单并发起支付请求
type CreateGuestOrderAndPayRequest struct {
	groupbuy.Selection
	Email               string                            `json:"email" binding:"required"`
	OrderPassword       string                            `json:"order_password" binding:"required"`
	Items               []OrderItemRequest                `json:"items" binding:"required"`
	CouponCode          string                            `json:"coupon_code"`
	AffiliateCode       string                            `json:"affiliate_code"`
	AffiliateVisitorKey string                            `json:"affiliate_visitor_key"`
	SourceDomain        string                            `json:"source_domain"`
	ManualFormData      map[string]jsonmap.JSON           `json:"manual_form_data"`
	InvoiceRequested    bool                              `json:"invoice_requested"`
	InvoiceInfo         jsonmap.JSON                      `json:"invoice_info"`
	CaptchaPayload      captchahttp.CaptchaPayloadRequest `json:"captcha_payload"`
	ChannelID           uint                              `json:"channel_id"`
}

// CreateHandler 处理前台订单创建与 create-and-pay HTTP。
type CreateHandler struct {
	orders   OrderCreateService
	payments PaymentChannelPolicy
	captcha  GuestCreateCaptcha
	pay      OrderPaymentCreator
}

func NewCreateHandler(orders OrderCreateService, payments PaymentChannelPolicy, captcha GuestCreateCaptcha, pay OrderPaymentCreator) *CreateHandler {
	if orders == nil {
		panic("order create handler: orders is nil")
	}
	return &CreateHandler{orders: orders, payments: payments, captcha: captcha, pay: pay}
}

var sourceDomainLabel = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var sourceNumericSuffix = regexp.MustCompile(`^(?:[0-9]+|0x[a-f0-9]+)$`)

// orderSourceDomain 仅接收前台上报的站外域名，用于来源统计，不作为分佣依据。
// 无效来源直接丢弃，避免将地址中的路径、参数或凭据写入订单。
func orderSourceDomain(c *gin.Context, raw string) string {
	host := strings.TrimSuffix(strings.TrimSpace(raw), ".")
	if host == "" || len(host) > 253 {
		return ""
	}
	host = strings.ToLower(host)
	labels := strings.Split(host, ".")
	suffix := labels[len(labels)-1]
	if len(labels) < 2 || len(suffix) < 2 || sourceNumericSuffix.MatchString(suffix) {
		return ""
	}
	for _, label := range labels {
		if !sourceDomainLabel.MatchString(label) {
			return ""
		}
	}
	switch suffix {
	case "localhost", "local", "internal", "lan":
		return ""
	}
	if host == "home.arpa" || strings.HasSuffix(host, ".home.arpa") {
		return ""
	}

	tenant := tenantFromRequest(c)
	site := strings.TrimPrefix(host, "www.")
	sameSite := func(other string) bool {
		return site == strings.TrimPrefix(reseller.NormalizeHost(other), "www.")
	}
	if sameSite(c.Request.Host) || sameSite(tenant.Host) || sameSite(tenant.PrimaryDomain) {
		return ""
	}
	if origin, err := url.Parse(c.GetHeader("Origin")); err == nil && sameSite(origin.Hostname()) {
		return ""
	}
	return host
}

// CreateOrder 创建订单
func (h *CreateHandler) CreateOrder(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}

	var req CreateOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	if req.Requested() && c.Query("admin_assist") != "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.group_buy_requote", nil)
		return
	}
	req.IdempotencyKey = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	order, err := h.orders.CreateOrder(CreateOrderInput{
		GroupBuy:            req.Selection,
		UserID:              uid,
		Tenant:              tenantFromRequest(c),
		Items:               mapOrderItems(req.Items),
		CouponCode:          req.CouponCode,
		AffiliateCode:       req.AffiliateCode,
		AffiliateVisitorKey: req.AffiliateVisitorKey,
		ClientIP:            c.ClientIP(),
		SourceDomain:        orderSourceDomain(c, req.SourceDomain),
		ManualFormData:      req.ManualFormData,
		InvoiceRequested:    req.InvoiceRequested,
		InvoiceInfo:         req.InvoiceInfo,
	})
	if err != nil {
		respondUserOrderCreateError(c, err)
		return
	}

	orderDetail := orderpresenter.NewOrderDetail(order)
	enrichOrderWithAllowedChannels(h.payments, order, &orderDetail)
	response.Success(c, orderDetail)
}

// CreateGuestOrder 游客创建订单
func (h *CreateHandler) CreateGuestOrder(c *gin.Context) {
	var req CreateGuestOrderRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	if req.Requested() {
		ginutil.RespondError(c, response.CodeBadRequest, "error.group_buy_requote", nil)
		return
	}
	if !h.verifyGuestCreateCaptcha(c, req.CaptchaPayload) {
		return
	}

	order, err := h.orders.CreateGuestOrder(CreateGuestOrderInput{
		Email:               req.Email,
		OrderPassword:       req.OrderPassword,
		Locale:              i18n.ResolveLocale(c),
		Tenant:              tenantFromRequest(c),
		Items:               mapOrderItems(req.Items),
		CouponCode:          req.CouponCode,
		AffiliateCode:       req.AffiliateCode,
		AffiliateVisitorKey: req.AffiliateVisitorKey,
		ClientIP:            c.ClientIP(),
		SourceDomain:        orderSourceDomain(c, req.SourceDomain),
		ManualFormData:      req.ManualFormData,
		InvoiceRequested:    req.InvoiceRequested,
		InvoiceInfo:         req.InvoiceInfo,
	})
	if err != nil {
		respondGuestOrderCreateError(c, err)
		return
	}
	orderDetail := orderpresenter.NewOrderDetail(order)
	enrichOrderWithAllowedChannels(h.payments, order, &orderDetail)
	response.Success(c, orderDetail)
}

// CreateOrderAndPay 创建订单并发起支付（合并接口）
func (h *CreateHandler) CreateOrderAndPay(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}

	var req CreateOrderAndPayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}

	if req.Requested() && c.Query("admin_assist") != "" {
		ginutil.RespondError(c, response.CodeBadRequest, "error.group_buy_requote", nil)
		return
	}
	req.IdempotencyKey = strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	req.Selection.ChannelID, req.Selection.UseBalance = req.ChannelID, req.UseBalance
	order, err := h.orders.CreateOrder(CreateOrderInput{
		GroupBuy:            req.Selection,
		UserID:              uid,
		Tenant:              tenantFromRequest(c),
		Items:               mapOrderItems(req.Items),
		CouponCode:          req.CouponCode,
		AffiliateCode:       req.AffiliateCode,
		AffiliateVisitorKey: req.AffiliateVisitorKey,
		ClientIP:            c.ClientIP(),
		SourceDomain:        orderSourceDomain(c, req.SourceDomain),
		ManualFormData:      req.ManualFormData,
		InvoiceRequested:    req.InvoiceRequested,
		InvoiceInfo:         req.InvoiceInfo,
	})
	if err != nil {
		respondUserOrderCreateError(c, err)
		return
	}

	orderResp := orderpresenter.NewOrderDetail(order)
	enrichOrderWithAllowedChannels(h.payments, order, &orderResp)

	if order.GroupBuy && order.PaidAt != nil {
		response.Success(c, gin.H{"order": orderResp, "order_no": order.OrderNo, "order_paid": true})
		return
	}
	if req.ChannelID == 0 && !req.UseBalance {
		response.Success(c, gin.H{
			"order":    orderResp,
			"order_no": order.OrderNo,
		})
		return
	}

	h.respondCreateAndPay(c, order, orderResp, req.ChannelID, req.UseBalance)
}

// CreateGuestOrderAndPay 游客创建订单并发起支付（合并接口）
func (h *CreateHandler) CreateGuestOrderAndPay(c *gin.Context) {
	var req CreateGuestOrderAndPayRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	if req.Requested() {
		ginutil.RespondError(c, response.CodeBadRequest, "error.group_buy_requote", nil)
		return
	}
	if !h.verifyGuestCreateCaptcha(c, req.CaptchaPayload) {
		return
	}

	order, err := h.orders.CreateGuestOrder(CreateGuestOrderInput{
		Email:               req.Email,
		OrderPassword:       req.OrderPassword,
		Locale:              i18n.ResolveLocale(c),
		Tenant:              tenantFromRequest(c),
		Items:               mapOrderItems(req.Items),
		CouponCode:          req.CouponCode,
		AffiliateCode:       req.AffiliateCode,
		AffiliateVisitorKey: req.AffiliateVisitorKey,
		ClientIP:            c.ClientIP(),
		SourceDomain:        orderSourceDomain(c, req.SourceDomain),
		ManualFormData:      req.ManualFormData,
		InvoiceRequested:    req.InvoiceRequested,
		InvoiceInfo:         req.InvoiceInfo,
	})
	if err != nil {
		respondGuestOrderCreateError(c, err)
		return
	}
	orderResp := orderpresenter.NewOrderDetail(order)
	enrichOrderWithAllowedChannels(h.payments, order, &orderResp)

	if req.ChannelID == 0 {
		response.Success(c, gin.H{
			"order":    orderResp,
			"order_no": order.OrderNo,
		})
		return
	}

	h.respondCreateAndPay(c, order, orderResp, req.ChannelID, false)
}

func (h *CreateHandler) verifyGuestCreateCaptcha(c *gin.Context, payload captchahttp.CaptchaPayloadRequest) bool {
	if h.captcha == nil {
		return true
	}
	if captchaErr := h.captcha.VerifyGuestCreateOrder(payload, c.ClientIP()); captchaErr != nil {
		switch {
		case errors.Is(captchaErr, captcha.ErrRequired):
			ginutil.RespondError(c, response.CodeBadRequest, "error.captcha_required", nil)
		case errors.Is(captchaErr, captcha.ErrInvalid):
			ginutil.RespondError(c, response.CodeBadRequest, "error.captcha_invalid", nil)
		case errors.Is(captchaErr, captcha.ErrConfigInvalid):
			ginutil.RespondError(c, response.CodeInternal, "error.captcha_config_invalid", captchaErr)
		default:
			ginutil.RespondError(c, response.CodeInternal, "error.captcha_verify_failed", captchaErr)
		}
		return false
	}
	return true
}

func (h *CreateHandler) respondCreateAndPay(c *gin.Context, order *orderdomain.Order, orderResp orderpresenter.OrderDetail, channelID uint, useBalance bool) {
	if h.pay == nil {
		response.Success(c, gin.H{
			"order":         orderResp,
			"order_no":      order.OrderNo,
			"payment_error": "payment creator unavailable",
		})
		return
	}
	result, err := h.pay.CreatePayment(CreatePaymentInput{
		OrderID:       order.ID,
		ChannelID:     channelID,
		UseBalance:    useBalance,
		ClientIP:      c.ClientIP(),
		Context:       c.Request.Context(),
		RequestScheme: ginutil.RequestScheme(c),
	})
	if err != nil {
		paymentError := err.Error()
		if order.GroupBuy {
			paymentError = "REQUOTE_REQUIRED"
			if errors.Is(err, groupbuy.ErrVerifying) {
				paymentError = "PAYMENT_VERIFYING"
			}
			enrichOrderWithAllowedChannels(h.payments, order, &orderResp)
		}
		response.Success(c, gin.H{
			"order":         orderResp,
			"order_no":      order.OrderNo,
			"payment_error": paymentError,
		})
		return
	}

	resp := gin.H{
		"order":              orderResp,
		"order_no":           order.OrderNo,
		"order_paid":         result.OrderPaid,
		"wallet_paid_amount": result.WalletPaidAmount,
		"online_pay_amount":  result.OnlinePayAmount,
	}
	if result.Payment != nil {
		resp["payment_id"] = result.Payment.ID
		resp["provider_type"] = result.Payment.ProviderType
		resp["channel_type"] = result.Payment.ChannelType
		resp["interaction_mode"] = result.Payment.InteractionMode
		resp["pay_url"] = result.Payment.PayURL
		resp["qr_code"] = result.Payment.QRCode
		if info := paymentpresenter.ExtractCryptoWalletInfo(result.Payment.ProviderType, result.Payment.InteractionMode, result.Payment.ProviderPayload); info.HasAny() {
			if info.Address != "" {
				resp["wallet_address"] = info.Address
			}
			if info.ChainAmount != "" {
				resp["chain_amount"] = info.ChainAmount
			}
			if info.Chain != "" {
				resp["chain"] = info.Chain
			}
			if info.TokenID != "" {
				resp["token_id"] = info.TokenID
			}
		}
		resp["expires_at"] = result.Payment.ExpiredAt
	}
	response.Success(c, resp)
}
