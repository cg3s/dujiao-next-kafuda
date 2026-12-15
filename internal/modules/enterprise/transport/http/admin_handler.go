package enterprisehttp

import (
	"errors"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"

	enterpriseapp "github.com/dujiao-next/internal/modules/enterprise/application"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// AdminHandler handles admin APIs for enterprises, domains, exclusive prices, coupon rules, grants, and settings.
type AdminHandler struct {
	enterprises   *enterpriseapp.EnterpriseService
	prices        *enterpriseapp.PriceService
	coupons       *enterpriseapp.CouponGrantService
	verifications *enterpriseapp.VerificationService
}

// NewAdminHandler constructs an enterprise AdminHandler.
func NewAdminHandler(
	enterprises *enterpriseapp.EnterpriseService,
	prices *enterpriseapp.PriceService,
	coupons *enterpriseapp.CouponGrantService,
	verifications *enterpriseapp.VerificationService,
) *AdminHandler {
	return &AdminHandler{
		enterprises:   enterprises,
		prices:        prices,
		coupons:       coupons,
		verifications: verifications,
	}
}

// --- DTOs ---

type enterpriseRequest struct {
	Slug                 string       `json:"slug" binding:"required"`
	Name                 jsonmap.JSON `json:"name" binding:"required"`
	BadgeText            jsonmap.JSON `json:"badge_text"`
	LogoURL              string       `json:"logo_url"`
	Description          jsonmap.JSON `json:"description"`
	DiscountRate         float64      `json:"discount_rate"`
	PriceStackMode       string       `json:"price_stack_mode"`
	AutoApprove          *bool        `json:"auto_approve"`
	ReverifyIntervalDays int          `json:"reverify_interval_days"`
	UnbindCooldownDays   *int         `json:"unbind_cooldown_days"`
	SortOrder            int          `json:"sort_order"`
	IsActive             *bool        `json:"is_active"`
}

type domainRequest struct {
	Domain    string `json:"domain"`
	MatchMode string `json:"match_mode"`
	IsActive  *bool  `json:"is_active"`
	Note      string `json:"note"`
}

type batchDomainsRequest struct {
	Domains   []string `json:"domains"`
	RawText   string   `json:"raw_text"`
	MatchMode string   `json:"match_mode"`
	Note      string   `json:"note"`
}

type priceItemRequest struct {
	ProductID    uint    `json:"product_id" binding:"required"`
	SKUID        uint    `json:"sku_id"`
	PriceAmount  float64 `json:"price_amount"`
	DiscountRate float64 `json:"discount_rate"`
	StartsAt     string  `json:"starts_at"`
	EndsAt       string  `json:"ends_at"`
	IsActive     *bool   `json:"is_active"`
}

type batchPricesRequest struct {
	Prices []priceItemRequest `json:"prices" binding:"required,min=1"`
}

type couponRuleRequest struct {
	Name                   jsonmap.JSON `json:"name" binding:"required"`
	Type                   string       `json:"type" binding:"required"`
	Value                  float64      `json:"value" binding:"required"`
	MinAmount              float64      `json:"min_amount"`
	MaxDiscount            float64      `json:"max_discount"`
	DisabledWholesalePrice bool         `json:"disabled_wholesale_price"`
	PerItemDiscount        bool         `json:"per_item_discount"`
	ScopeType              string       `json:"scope_type"`
	ScopeRefIDs            []uint       `json:"scope_ref_ids"`
	ScopeSKUIDs            []uint       `json:"scope_sku_ids"`
	MonthlyQuantity        int          `json:"monthly_quantity"`
	GrantDay               int          `json:"grant_day"`
	ValidityMode           string       `json:"validity_mode"`
	ValidityDays           int          `json:"validity_days"`
	GrantOnFirstVerify     *bool        `json:"grant_on_first_verify"`
	IsActive               *bool        `json:"is_active"`
}

type grantNowRequest struct {
	RuleID uint `json:"rule_id"`
}

type revokeVerificationRequest struct {
	Reason string `json:"reason"`
}

// --- Overview & Settings ---

func (h *AdminHandler) GetOverview(c *gin.Context) {
	stats, err := h.enterprises.GetOverviewStats()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_fetch_failed", err)
		return
	}
	response.Success(c, stats)
}

func (h *AdminHandler) GetSettings(c *gin.Context) {
	response.Success(c, h.enterprises.GetSettings())
}

func (h *AdminHandler) UpdateSettings(c *gin.Context) {
	var req enterprisedomain.Settings
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	updated, err := h.enterprises.UpdateSettings(req)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_settings_save_failed", err)
		return
	}
	response.Success(c, updated)
}

// --- Enterprises CRUD ---

func (h *AdminHandler) ListEnterprises(c *gin.Context) {
	page, pageSize := ginutil.ParsePaginationWithKeys(c, "page", "page_size", 20)
	isActive, err := ginutil.ParseQueryBoolPtr(c, "is_active")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	items, total, err := h.enterprises.ListEnterprises(enterprisecontract.EnterpriseListFilter{
		Page:     page,
		PageSize: pageSize,
		Search:   strings.TrimSpace(c.Query("search")),
		IsActive: isActive,
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_fetch_failed", err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

func (h *AdminHandler) GetEnterprise(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	detail, err := h.enterprises.GetEnterpriseDetail(id)
	if err != nil {
		if errors.Is(err, enterprisecontract.ErrEnterpriseNotFound) {
			ginutil.RespondError(c, response.CodeNotFound, "error.enterprise_not_found", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_fetch_failed", err)
		return
	}
	response.Success(c, detail)
}

func (h *AdminHandler) CreateEnterprise(c *gin.Context) {
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	created, err := h.enterprises.CreateEnterprise(enterpriseapp.EnterpriseInput{
		Slug:                 req.Slug,
		NameJSON:             req.Name,
		BadgeTextJSON:        req.BadgeText,
		LogoURL:              req.LogoURL,
		DescriptionJSON:      req.Description,
		DiscountRate:         decimal.NewFromFloat(req.DiscountRate),
		PriceStackMode:       req.PriceStackMode,
		AutoApprove:          req.AutoApprove,
		ReverifyIntervalDays: req.ReverifyIntervalDays,
		UnbindCooldownDays:   req.UnbindCooldownDays,
		SortOrder:            req.SortOrder,
		IsActive:             req.IsActive,
	})
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_save_failed")
		return
	}
	response.Success(c, created)
}

func (h *AdminHandler) UpdateEnterprise(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req enterpriseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	updated, err := h.enterprises.UpdateEnterprise(id, enterpriseapp.EnterpriseInput{
		Slug:                 req.Slug,
		NameJSON:             req.Name,
		BadgeTextJSON:        req.BadgeText,
		LogoURL:              req.LogoURL,
		DescriptionJSON:      req.Description,
		DiscountRate:         decimal.NewFromFloat(req.DiscountRate),
		PriceStackMode:       req.PriceStackMode,
		AutoApprove:          req.AutoApprove,
		ReverifyIntervalDays: req.ReverifyIntervalDays,
		UnbindCooldownDays:   req.UnbindCooldownDays,
		SortOrder:            req.SortOrder,
		IsActive:             req.IsActive,
	})
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_save_failed")
		return
	}
	response.Success(c, updated)
}

func (h *AdminHandler) DeleteEnterprise(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.enterprises.DeleteEnterprise(id); err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_delete_failed")
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

// --- Domains ---

func (h *AdminHandler) ListDomains(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	items, err := h.enterprises.ListDomains(id)
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_fetch_failed")
		return
	}
	response.Success(c, items)
}

func (h *AdminHandler) AddDomain(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req domainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	dom, err := h.enterprises.AddDomain(id, enterpriseapp.DomainInput{
		Domain:    req.Domain,
		MatchMode: req.MatchMode,
		IsActive:  req.IsActive,
		Note:      req.Note,
	})
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_domain_save_failed")
		return
	}
	response.Success(c, dom)
}

func (h *AdminHandler) BatchAddDomains(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req batchDomainsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	rawList := append([]string{}, req.Domains...)
	if strings.TrimSpace(req.RawText) != "" {
		rawList = append(rawList, req.RawText)
	}
	if len(rawList) == 0 {
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_domain_invalid", nil)
		return
	}
	res, err := h.enterprises.BatchAddDomains(id, rawList, req.MatchMode, req.Note)
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_domain_save_failed")
		return
	}
	response.Success(c, res)
}

func (h *AdminHandler) UpdateDomain(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	domainID, err := ginutil.ParseParamUint(c, "domain_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req domainRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	dom, err := h.enterprises.UpdateDomain(enterpriseID, domainID, enterpriseapp.DomainInput{
		Domain:    req.Domain,
		MatchMode: req.MatchMode,
		IsActive:  req.IsActive,
		Note:      req.Note,
	})
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_domain_save_failed")
		return
	}
	response.Success(c, dom)
}

func (h *AdminHandler) DeleteDomain(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	domainID, err := ginutil.ParseParamUint(c, "domain_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.enterprises.DeleteDomain(enterpriseID, domainID); err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_domain_delete_failed")
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

// --- Exclusive Product/SKU Prices ---

func (h *AdminHandler) ListPrices(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	items, err := h.prices.ListEnterprisePrices(enterpriseID)
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_price_fetch_failed")
		return
	}
	response.Success(c, items)
}

func (h *AdminHandler) BatchUpsertPrices(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req batchPricesRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	inputs := make([]enterpriseapp.PriceUpsertInput, 0, len(req.Prices))
	for _, p := range req.Prices {
		startsAt, err := ginutil.ParseTimeNullable(strings.TrimSpace(p.StartsAt))
		if err != nil {
			ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_price_invalid", err)
			return
		}
		endsAt, err := ginutil.ParseTimeNullable(strings.TrimSpace(p.EndsAt))
		if err != nil {
			ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_price_invalid", err)
			return
		}
		inputs = append(inputs, enterpriseapp.PriceUpsertInput{
			ProductID:    p.ProductID,
			SKUID:        p.SKUID,
			PriceAmount:  decimal.NewFromFloat(p.PriceAmount),
			DiscountRate: decimal.NewFromFloat(p.DiscountRate),
			StartsAt:     startsAt,
			EndsAt:       endsAt,
			IsActive:     p.IsActive,
		})
	}
	if err := h.prices.BatchUpsertPrices(enterpriseID, inputs); err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_price_save_failed")
		return
	}
	response.Success(c, gin.H{"saved": true})
}

func (h *AdminHandler) DeletePrice(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	priceID, err := ginutil.ParseParamUint(c, "price_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.prices.DeletePrice(enterpriseID, priceID); err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_price_delete_failed")
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

// --- Monthly Coupon Rules & Grants ---

func (h *AdminHandler) ListCouponRules(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	items, err := h.coupons.ListRules(enterpriseID)
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_coupon_rule_fetch_failed")
		return
	}
	response.Success(c, items)
}

func (h *AdminHandler) CreateCouponRule(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req couponRuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	rule, err := h.coupons.CreateRule(enterpriseID, toCouponRuleInput(req))
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_coupon_rule_save_failed")
		return
	}
	response.Success(c, rule)
}

func (h *AdminHandler) UpdateCouponRule(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	ruleID, err := ginutil.ParseParamUint(c, "rule_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req couponRuleRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	rule, err := h.coupons.UpdateRule(enterpriseID, ruleID, toCouponRuleInput(req))
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_coupon_rule_save_failed")
		return
	}
	response.Success(c, rule)
}

func (h *AdminHandler) DeleteCouponRule(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	ruleID, err := ginutil.ParseParamUint(c, "rule_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	if err := h.coupons.DeleteRule(enterpriseID, ruleID); err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_coupon_rule_delete_failed")
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func (h *AdminHandler) GrantCouponsNow(c *gin.Context) {
	enterpriseID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req grantNowRequest
	_ = c.ShouldBindJSON(&req)
	summary, err := h.coupons.AdminGrantCurrentMonth(enterpriseID, req.RuleID, time.Now())
	if err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_coupon_grant_failed")
		return
	}
	response.Success(c, summary)
}

func toCouponRuleInput(req couponRuleRequest) enterpriseapp.CouponRuleInput {
	return enterpriseapp.CouponRuleInput{
		NameJSON:               req.Name,
		Type:                   req.Type,
		Value:                  decimal.NewFromFloat(req.Value),
		MinAmount:              decimal.NewFromFloat(req.MinAmount),
		MaxDiscount:            decimal.NewFromFloat(req.MaxDiscount),
		DisabledWholesalePrice: req.DisabledWholesalePrice,
		PerItemDiscount:        req.PerItemDiscount,
		ScopeType:              req.ScopeType,
		ScopeRefIDs:            req.ScopeRefIDs,
		ScopeSKUIDs:            req.ScopeSKUIDs,
		MonthlyQuantity:        req.MonthlyQuantity,
		GrantDay:               req.GrantDay,
		ValidityMode:           req.ValidityMode,
		ValidityDays:           req.ValidityDays,
		GrantOnFirstVerify:     req.GrantOnFirstVerify,
		IsActive:               req.IsActive,
	}
}

// --- Verifications, Grants, Unlisted Domain Requests ---

func (h *AdminHandler) ListVerifications(c *gin.Context) {
	page, pageSize := ginutil.ParsePaginationWithKeys(c, "page", "page_size", 20)
	enterpriseID, err := ginutil.ParseQueryUint(c.Query("enterprise_id"), false)
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	userID, err := ginutil.ParseQueryUint(c.Query("user_id"), false)
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	items, total, err := h.verifications.AdminListVerifications(enterprisecontract.VerificationListFilter{
		Page:         page,
		PageSize:     pageSize,
		EnterpriseID: enterpriseID,
		UserID:       userID,
		Status:       strings.TrimSpace(c.Query("status")),
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_fetch_failed", err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

func (h *AdminHandler) GetUserVerification(c *gin.Context) {
	userID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	view, err := h.verifications.AdminGetUserVerification(userID)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_fetch_failed", err)
		return
	}
	response.Success(c, view)
}

func (h *AdminHandler) RevokeVerification(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	var req revokeVerificationRequest
	_ = c.ShouldBindJSON(&req)
	if err := h.verifications.AdminRevokeVerification(id, req.Reason); err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_revoke_failed")
		return
	}
	response.Success(c, gin.H{"revoked": true})
}

func (h *AdminHandler) ListGrants(c *gin.Context) {
	page, pageSize := ginutil.ParsePaginationWithKeys(c, "page", "page_size", 20)
	enterpriseID, err := ginutil.ParseQueryUint(c.Query("enterprise_id"), false)
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	ruleID, err := ginutil.ParseQueryUint(c.Query("rule_id"), false)
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	userID, err := ginutil.ParseQueryUint(c.Query("user_id"), false)
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", err)
		return
	}
	items, total, err := h.coupons.ListGrants(enterprisecontract.GrantListFilter{
		Page:         page,
		PageSize:     pageSize,
		EnterpriseID: enterpriseID,
		RuleID:       ruleID,
		UserID:       userID,
		GrantMonth:   strings.TrimSpace(c.Query("grant_month")),
	})
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_fetch_failed", err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

func (h *AdminHandler) ListDomainRequests(c *gin.Context) {
	page, pageSize := ginutil.ParsePaginationWithKeys(c, "page", "page_size", 20)
	items, total, err := h.enterprises.ListDomainRequests(page, pageSize)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_fetch_failed", err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

func (h *AdminHandler) DeleteDomainRequest(c *gin.Context) {
	domain := strings.TrimSpace(c.Param("domain"))
	if err := h.enterprises.DeleteDomainRequest(domain); err != nil {
		h.respondEnterpriseError(c, err, "error.enterprise_domain_delete_failed")
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func (h *AdminHandler) respondEnterpriseError(c *gin.Context, err error, fallbackKey string) {
	switch {
	case errors.Is(err, enterprisecontract.ErrEnterpriseNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.enterprise_not_found", nil)
	case errors.Is(err, enterprisecontract.ErrEnterpriseSlugExists):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_slug_exists", nil)
	case errors.Is(err, enterprisecontract.ErrEnterpriseInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_invalid", nil)
	case errors.Is(err, enterprisecontract.ErrDomainInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_domain_invalid", nil)
	case errors.Is(err, enterprisecontract.ErrDomainPublicBlocked):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_domain_public_blocked", nil)
	case errors.Is(err, enterprisecontract.ErrDomainAlreadyBound):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_domain_already_bound", nil)
	case errors.Is(err, enterprisecontract.ErrDomainNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.enterprise_domain_not_found", nil)
	case errors.Is(err, enterprisecontract.ErrPriceRuleInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_price_invalid", nil)
	case errors.Is(err, enterprisecontract.ErrPriceNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.enterprise_price_not_found", nil)
	case errors.Is(err, enterprisecontract.ErrProductNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.product_not_found", nil)
	case errors.Is(err, enterprisecontract.ErrCouponRuleInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_coupon_rule_invalid", nil)
	case errors.Is(err, enterprisecontract.ErrCouponRuleNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.enterprise_coupon_rule_not_found", nil)
	case errors.Is(err, enterprisecontract.ErrVerificationNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.enterprise_verification_not_found", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, fallbackKey, err)
	}
}
