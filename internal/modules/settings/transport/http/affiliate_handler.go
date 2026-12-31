package settingshttp

import (
	"errors"

	"github.com/dujiao-next/internal/cache"
	ginutil "github.com/dujiao-next/internal/platform/http/ginutil"

	settingscontract "github.com/dujiao-next/internal/modules/settings/contract"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"

	"github.com/gin-gonic/gin"
)

// AffiliateAdminService 是后台推广返利设置端口。
type AffiliateAdminService interface {
	GetAffiliateSetting() (settingsintegration.AffiliateSetting, error)
	UpdateAffiliateSetting(setting settingsintegration.AffiliateSetting) (settingsintegration.AffiliateSetting, error)
	GetRebateBarSetting() (settingscontract.RebateBarSetting, error)
	UpdateRebateBarSetting(value jsonmap.JSON) (settingscontract.RebateBarSetting, error)
}

// AffiliateHandler 处理后台推广返利设置请求。
type AffiliateHandler struct {
	affiliate AffiliateAdminService
}

func NewAffiliateHandler(affiliate AffiliateAdminService) *AffiliateHandler {
	if affiliate == nil {
		panic("settings affiliate handler: affiliate is nil")
	}
	return &AffiliateHandler{affiliate: affiliate}
}

func (h *AffiliateHandler) GetRebateBar(c *gin.Context) {
	setting, err := h.affiliate.GetRebateBarSetting()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.settings_fetch_failed", err)
		return
	}
	response.Success(c, setting)
}

func (h *AffiliateHandler) UpdateRebateBar(c *gin.Context) {
	var req jsonmap.JSON
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	setting, err := h.affiliate.UpdateRebateBarSetting(req)
	if errors.Is(err, settingscontract.ErrInvalidRebateBar) {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.settings_save_failed", err)
		return
	}
	response.Success(c, setting)
}

// GetAffiliate 获取推广返利设置。
func (h *AffiliateHandler) GetAffiliate(c *gin.Context) {
	setting, err := h.affiliate.GetAffiliateSetting()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.settings_fetch_failed", err)
		return
	}
	response.Success(c, setting)
}

// UpdateAffiliate 更新推广返利设置。
func (h *AffiliateHandler) UpdateAffiliate(c *gin.Context) {
	// 兼容旧版后台，缺失的转入字段沿用当前设置。
	req, err := h.affiliate.GetAffiliateSetting()
	if err != nil {
		ginutil.RespondError(c, response.CodeInternal, "error.settings_fetch_failed", err)
		return
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	if err := settingsintegration.ValidateAffiliateSetting(req); err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}

	setting, err := h.affiliate.UpdateAffiliateSetting(req)
	if err != nil {
		if errors.Is(err, settingsintegration.ErrAffiliateConfigInvalid) {
			ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
			return
		}
		ginutil.RespondError(c, response.CodeInternal, "error.settings_save_failed", err)
		return
	}
	_ = cache.DelAllPublicConfig(c.Request.Context())
	response.Success(c, setting)
}
