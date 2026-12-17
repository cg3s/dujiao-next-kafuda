package smsverifyhttp

import (
	"errors"
	"strconv"
	"strings"
	"time"

	smsapp "github.com/dujiao-next/internal/modules/smsverify/application"
	"github.com/dujiao-next/internal/modules/smsverify/contract"
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

// Handler handles public, user, and admin HTTP endpoints for SMS verification.
type Handler struct {
	config  *smsapp.ConfigService
	catalog *smsapp.CatalogService
	orders  *smsapp.OrderService
}

func NewHandler(config *smsapp.ConfigService, catalog *smsapp.CatalogService, orders *smsapp.OrderService) *Handler {
	return &Handler{config: config, catalog: catalog, orders: orders}
}

func respondSmsError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, contract.ErrDisabled):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_disabled", nil)
	case errors.Is(err, contract.ErrProviderUnconfigured):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_unconfigured", nil)
	case errors.Is(err, contract.ErrServiceUnavailable):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_service_unavailable", nil)
	case errors.Is(err, contract.ErrInsufficientBalance):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_insufficient_balance", nil)
	case errors.Is(err, contract.ErrAcquireFailed):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_acquire_failed", nil)
	case errors.Is(err, contract.ErrOrderNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.sms_verify_order_not_found", nil)
	case errors.Is(err, contract.ErrCancelTooEarly):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_cancel_too_early", nil)
	case errors.Is(err, contract.ErrCancelRejected):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_cancel_rejected", nil)
	case errors.Is(err, contract.ErrOrderStatusInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_order_status_invalid", nil)
	case errors.Is(err, contract.ErrInvalidConfig):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_config_invalid", nil)
	case errors.Is(err, contract.ErrInvalidRoutePath):
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_storefront_path_invalid", nil)
	case errors.Is(err, contract.ErrCouponInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_invalid", nil)
	case errors.Is(err, contract.ErrCouponNotFound):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_not_found", nil)
	case errors.Is(err, contract.ErrCouponInactive):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_inactive", nil)
	case errors.Is(err, contract.ErrCouponNotStarted):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_not_started", nil)
	case errors.Is(err, contract.ErrCouponExpired):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_expired", nil)
	case errors.Is(err, contract.ErrCouponUsageLimit):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_usage_limit", nil)
	case errors.Is(err, contract.ErrCouponPerUserLimit):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_per_user_limit", nil)
	case errors.Is(err, contract.ErrCouponMinAmount):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_min_amount", nil)
	case errors.Is(err, contract.ErrCouponScopeInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_scope_invalid", nil)
	case errors.Is(err, contract.ErrCouponPaymentRoleNotAllowed):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_payment_role_not_allowed", nil)
	case errors.Is(err, contract.ErrCouponPaymentRoleGuestOnly):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_payment_role_guest_only", nil)
	case errors.Is(err, contract.ErrCouponPaymentRoleMemberOnly):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_payment_role_member_only", nil)
	case errors.Is(err, contract.ErrCouponMemberLevelNotAllowed):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_member_level_not_allowed", nil)
	case errors.Is(err, contract.ErrCouponOwnerMismatch):
		ginutil.RespondError(c, response.CodeBadRequest, "error.coupon_owner_mismatch", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, "error.bad_request", err)
	}
}

// BuyerOrderView is the white-labeled buyer representation (strips upstream activation ID & cost).
type BuyerOrderView struct {
	OrderNo        string     `json:"order_no"`
	ServiceCode    string     `json:"service_code"`
	ServiceName    string     `json:"service_name"`
	CountryCode    string     `json:"country_code"`
	CountryName    string     `json:"country_name"`
	PhoneNumber    string     `json:"phone_number"`
	SMSCode        string     `json:"sms_code"`
	OriginalAmount string     `json:"original_amount"`
	CouponCode     string     `json:"coupon_code,omitempty"`
	CouponDiscount string     `json:"coupon_discount"`
	SaleAmount     string     `json:"sale_amount"`
	Currency       string     `json:"currency"`
	Status         string     `json:"status"`
	CancelAfterAt  time.Time  `json:"cancel_after_at"`
	ExpiresAt      time.Time  `json:"expires_at"`
	ReceivedAt     *time.Time `json:"received_at,omitempty"`
	RefundedAt     *time.Time `json:"refunded_at,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

func toBuyerOrderView(o *domain.ActivationOrder) BuyerOrderView {
	origDec := o.OriginalAmount.Decimal.Round(2)
	if origDec.LessThanOrEqual(decimal.Zero) {
		origDec = o.SaleAmount.Decimal.Round(2)
	}
	return BuyerOrderView{
		OrderNo:        o.OrderNo,
		ServiceCode:    o.ServiceCode,
		ServiceName:    o.ServiceName,
		CountryCode:    o.CountryCode,
		CountryName:    o.CountryName,
		PhoneNumber:    o.PhoneNumber,
		SMSCode:        o.SMSCode,
		OriginalAmount: origDec.StringFixed(2),
		CouponCode:     o.CouponCode,
		CouponDiscount: o.CouponDiscount.Decimal.Round(2).StringFixed(2),
		SaleAmount:     o.SaleAmount.Decimal.Round(2).StringFixed(2),
		Currency:       o.Currency,
		Status:         o.Status,
		CancelAfterAt:  o.CancelAfterAt,
		ExpiresAt:      o.ExpiresAt,
		ReceivedAt:     o.ReceivedAt,
		RefundedAt:     o.RefundedAt,
		CreatedAt:      o.CreatedAt,
	}
}

// PublicListServices lists available services and min prices.
func (h *Handler) PublicListServices(c *gin.Context) {
	items, syncedAt, err := h.catalog.ListPublicServicesWithMeta()
	if err != nil {
		respondSmsError(c, err)
		return
	}
	cfg, _ := h.config.GetAdminConfig()
	c.Header("Cache-Control", "public, max-age=30, stale-while-revalidate=60")
	response.Success(c, gin.H{
		"enabled":            true,
		"cancel_min_seconds": cfg.CancelMinSeconds,
		"expire_seconds":     cfg.ExpireSeconds,
		"currency":           cfg.Currency,
		"synced_at":          syncedAt,
		"items":              items,
	})
}

// PublicListServiceCountries lists country offers for a service.
func (h *Handler) PublicListServiceCountries(c *gin.Context) {
	code := strings.TrimSpace(c.Param("code"))
	items, syncedAt, err := h.catalog.ListServiceCountriesWithMeta(code)
	if err != nil {
		respondSmsError(c, err)
		return
	}
	c.Header("Cache-Control", "public, max-age=30, stale-while-revalidate=60")
	response.Success(c, gin.H{
		"synced_at": syncedAt,
		"items":     items,
	})
}

// UserPreviewOrder previews net payable price and coupon discount for an SMS activation offer.
func (h *Handler) UserPreviewOrder(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	var req struct {
		ServiceCode string `json:"service_code" binding:"required"`
		CountryCode string `json:"country_code" binding:"required"`
		CouponCode  string `json:"coupon_code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	preview, err := h.orders.PreviewOrder(uid, req.ServiceCode, req.CountryCode, req.CouponCode)
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, preview)
}

// UserCreateOrder validates optional coupon, deducts net wallet balance, and acquires a phone number.
func (h *Handler) UserCreateOrder(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	var req struct {
		ServiceCode string `json:"service_code" binding:"required"`
		CountryCode string `json:"country_code" binding:"required"`
		CouponCode  string `json:"coupon_code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	order, err := h.orders.CreateOrder(c.Request.Context(), uid, req.ServiceCode, req.CountryCode, req.CouponCode)
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, toBuyerOrderView(order))
}

// UserListOrders lists current user's SMS activation orders.
func (h *Handler) UserListOrders(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	rows, total, err := h.orders.ListUserOrders(uid, page, pageSize)
	if err != nil {
		respondSmsError(c, err)
		return
	}
	items := make([]BuyerOrderView, 0, len(rows))
	for i := range rows {
		items = append(items, toBuyerOrderView(&rows[i]))
	}
	response.Success(c, gin.H{"items": items, "total": total})
}

// UserGetOrder fetches order status (and polls upstream if waiting_code).
func (h *Handler) UserGetOrder(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	order, err := h.orders.GetUserOrder(c.Request.Context(), uid, orderNo)
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, toBuyerOrderView(order))
}

// UserCancelOrder cancels an activation order after the 2-minute policy window and refunds wallet.
func (h *Handler) UserCancelOrder(c *gin.Context) {
	uid, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Param("order_no"))
	order, err := h.orders.CancelOrder(c.Request.Context(), uid, orderNo)
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, toBuyerOrderView(order))
}

// AdminGetConfig returns safe SMS verification config (API key masked).
func (h *Handler) AdminGetConfig(c *gin.Context) {
	view, err := h.config.GetAdminConfig()
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, view)
}

// AdminUpdateConfig updates encrypted SMS verification config and immediately recomputes cached catalog.
func (h *Handler) AdminUpdateConfig(c *gin.Context) {
	var req smsapp.UpdateConfigInput
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	view, err := h.config.UpdateConfig(req)
	if err != nil {
		respondSmsError(c, err)
		return
	}
	h.catalog.InvalidateCache()
	_, _ = h.catalog.RecomputeFromCache()
	response.Success(c, view)
}

// AdminTestConnection verifies upstream provider credentials and returns upstream balance and currency.
func (h *Handler) AdminTestConnection(c *gin.Context) {
	balance, upstreamCurrency, err := h.config.TestConnection(c.Request.Context())
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, gin.H{"ok": true, "balance": balance, "upstream_currency": upstreamCurrency})
}

// AdminCatalogServiceSummary is a lightweight admin catalog row that omits full per-country offer arrays
// so loading /admin/sms-verify/catalog stays fast even when thousands of upstream services are enabled.
type AdminCatalogServiceSummary struct {
	ServiceCode      string `json:"service_code"`
	ServiceName      string `json:"service_name"`
	FeaturedKey      string `json:"featured_key,omitempty"`
	CountryCount     int    `json:"country_count"`
	MinCost          string `json:"min_cost"`
	UpstreamCurrency string `json:"upstream_currency"`
	MinPrice         string `json:"min_price"`
	Currency         string `json:"currency"`
	TotalStock       int    `json:"total_stock"`
}

func summarizeAdminCatalogItems(items []contract.CatalogServiceItem) []AdminCatalogServiceSummary {
	out := make([]AdminCatalogServiceSummary, 0, len(items))
	for _, svc := range items {
		minCost := ""
		upstreamCurrency := ""
		if len(svc.Countries) > 0 {
			minCost = svc.Countries[0].CostAmount
			upstreamCurrency = svc.Countries[0].UpstreamCurrency
		}
		out = append(out, AdminCatalogServiceSummary{
			ServiceCode:      svc.ServiceCode,
			ServiceName:      svc.ServiceName,
			FeaturedKey:      svc.FeaturedKey,
			CountryCount:     len(svc.Countries),
			MinCost:          minCost,
			UpstreamCurrency: upstreamCurrency,
			MinPrice:         svc.MinPrice,
			Currency:         svc.Currency,
			TotalStock:       svc.TotalStock,
		})
	}
	return out
}

// AdminSyncCatalog syncs upstream catalog into local cache.
func (h *Handler) AdminSyncCatalog(c *gin.Context) {
	snapshot, err := h.catalog.SyncCatalog(c.Request.Context())
	if err != nil {
		respondSmsError(c, err)
		return
	}
	summaries := summarizeAdminCatalogItems(snapshot.Items)
	response.Success(c, gin.H{
		"count":               len(summaries),
		"items":               summaries,
		"available_services":  snapshot.AvailableServices,
		"available_countries": snapshot.AvailableCountries,
		"synced_at":           snapshot.SyncedAt,
	})
}

// AdminGetCatalog reads the cached catalog snapshot and full upstream service/country options.
func (h *Handler) AdminGetCatalog(c *gin.Context) {
	snapshot, err := h.catalog.GetAdminCatalogSnapshot()
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, gin.H{
		"items":               summarizeAdminCatalogItems(snapshot.Items),
		"available_services":  snapshot.AvailableServices,
		"available_countries": snapshot.AvailableCountries,
		"synced_at":           snapshot.SyncedAt,
	})
}

// AdminListOrders lists all SMS activation orders.
func (h *Handler) AdminListOrders(c *gin.Context) {
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	userID, _ := strconv.ParseUint(strings.TrimSpace(c.Query("user_id")), 10, 64)
	rows, total, err := h.orders.ListAdminOrders(contract.OrderListFilter{
		Page:        page,
		PageSize:    pageSize,
		UserID:      uint(userID),
		OrderNo:     strings.TrimSpace(c.Query("order_no")),
		ServiceCode: strings.TrimSpace(c.Query("service_code")),
		Status:      strings.TrimSpace(c.Query("status")),
	})
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, gin.H{"items": rows, "total": total})
}

// AdminRefundOrder manually refunds an unrefunded SMS activation order.
func (h *Handler) AdminRefundOrder(c *gin.Context) {
	orderID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.sms_verify_order_not_found", nil)
		return
	}
	var req struct {
		Remark string `json:"remark"`
	}
	_ = c.ShouldBindJSON(&req)
	order, err := h.orders.AdminRefundOrder(c.Request.Context(), orderID, req.Remark)
	if err != nil {
		respondSmsError(c, err)
		return
	}
	response.Success(c, order)
}
