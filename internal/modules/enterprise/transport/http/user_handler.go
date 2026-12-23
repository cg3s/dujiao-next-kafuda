package enterprisehttp

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/dujiao-next/internal/i18n"
	enterpriseapp "github.com/dujiao-next/internal/modules/enterprise/application"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
)

// UserHandler handles authenticated storefront APIs for personal enterprise verification and personal coupons.
// Every endpoint is strictly scoped to the authenticated user_id with zero cross-user data leakage.
type UserHandler struct {
	verifications *enterpriseapp.VerificationService
	coupons       *enterpriseapp.CouponGrantService
}

// NewUserHandler constructs an enterprise UserHandler.
func NewUserHandler(
	verifications *enterpriseapp.VerificationService,
	coupons *enterpriseapp.CouponGrantService,
) *UserHandler {
	return &UserHandler{
		verifications: verifications,
		coupons:       coupons,
	}
}

type sendVerifyCodeRequest struct {
	WorkEmail string `json:"work_email" binding:"required"`
}

type confirmVerifyRequest struct {
	WorkEmail string `json:"work_email" binding:"required"`
	Code      string `json:"code" binding:"required"`
}

// GetMyEnterprise GET /api/v1/enterprise/me
func (h *UserHandler) GetMyEnterprise(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	status, err := h.verifications.GetMyStatus(userID)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.enterprise_fetch_failed", err)
		return
	}
	response.Success(c, status)
}

// SendVerifyCode POST /api/v1/enterprise/verify/send-code
func (h *UserHandler) SendVerifyCode(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	var req sendVerifyCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	locale := i18n.ResolveLocale(c)
	res, err := h.verifications.SendVerifyCode(c.Request.Context(), userID, req.WorkEmail, locale)
	if err != nil {
		h.respondVerifyError(c, err, "error.enterprise_verify_send_failed")
		return
	}
	response.Success(c, res)
}

// ConfirmVerify POST /api/v1/enterprise/verify/confirm
func (h *UserHandler) ConfirmVerify(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	var req confirmVerifyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	status, err := h.verifications.ConfirmVerification(c.Request.Context(), userID, req.WorkEmail, req.Code)
	if err != nil {
		h.respondVerifyError(c, err, "error.enterprise_verify_confirm_failed")
		return
	}
	response.Success(c, status)
}

// Unbind POST /api/v1/enterprise/unbind
func (h *UserHandler) Unbind(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	status, err := h.verifications.Unbind(userID)
	if err != nil {
		h.respondVerifyError(c, err, "error.enterprise_unbind_failed")
		return
	}
	response.Success(c, status)
}

// ListMyCoupons GET /api/v1/coupons/mine
func (h *UserHandler) ListMyCoupons(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	page, pageSize := ginutil.ParsePaginationWithKeys(c, "page", "page_size", 50)
	status := strings.TrimSpace(c.Query("status"))
	sourceType := strings.TrimSpace(c.Query("source_type"))
	items, total, err := h.coupons.ListMyPersonalCouponsBySource(userID, status, sourceType, page, pageSize)
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.coupon_fetch_failed", err)
		return
	}
	if c.GetBool("storefront_session") {
		for i := range items {
			items[i].Code = ""
		}
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

func (h *UserHandler) respondVerifyError(c *gin.Context, err error, fallbackKey string) {
	switch {
	case errors.Is(err, enterprisecontract.ErrFeatureDisabled):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_feature_disabled", nil)
	case errors.Is(err, enterprisecontract.ErrWorkEmailInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_work_email_invalid", nil)
	case errors.Is(err, enterprisecontract.ErrDomainPublicBlocked):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_domain_public_blocked", nil)
	case errors.Is(err, enterprisecontract.ErrDomainNotSupported):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_domain_not_supported", nil)
	case errors.Is(err, enterprisecontract.ErrWorkEmailAlreadyBound):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_work_email_already_bound", nil)
	case errors.Is(err, enterprisecontract.ErrAlreadyVerified):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_already_verified", nil)
	case errors.Is(err, enterprisecontract.ErrNotVerified):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_not_verified", nil)
	case errors.Is(err, enterprisecontract.ErrUnbindCooldownActive):
		ginutil.RespondError(c, response.CodeBadRequest, "error.enterprise_unbind_cooldown", nil)
	case errors.Is(err, enterprisecontract.ErrVerifyCodeTooFrequent):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.verify_code_too_frequent", nil)
	case errors.Is(err, enterprisecontract.ErrVerifyCodeRateLimited):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.enterprise_verify_rate_limited", nil)
	case errors.Is(err, enterprisecontract.ErrVerifyCodeExpired):
		ginutil.RespondError(c, response.CodeBadRequest, "error.verify_code_expired", nil)
	case errors.Is(err, enterprisecontract.ErrVerifyCodeAttemptsLimit):
		ginutil.RespondError(c, response.CodeTooManyRequests, "error.verify_code_attempts_exceeded", nil)
	case errors.Is(err, enterprisecontract.ErrVerifyCodeInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.verify_code_invalid", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, fallbackKey, err)
	}
}
