package avanfinityhttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type DirectCatalogUseCase interface {
	Cached(context.Context) (*d.DirectCatalog, error)
	Sync(context.Context) (*d.DirectCatalog, error)
}

type DirectConfigUseCase interface {
	Get(context.Context) (app.DirectConfigSnapshot, error)
	Update(context.Context, app.DirectConfigPatch) (app.DirectConfigSnapshot, error)
	TestConnection(context.Context, *app.DirectConfigPatch) (*app.DirectTestResult, error)
	KeyReady() bool
}

type DirectAdminHandler struct {
	Catalog                DirectCatalogUseCase
	Config                 DirectConfigUseCase
	IsConfigured           func() bool
	IsGatewayConfigInvalid func() bool
	WorkerReady            func(context.Context) bool
	SalesBlockReason       func(context.Context, *d.DirectCatalog) string
}

func RegisterDirectAdminRoutes(authorized gin.IRoutes, h *DirectAdminHandler) {
	if authorized == nil || h == nil {
		return
	}
	authorized.GET("/avanfinity/direct/config", h.GetConfig)
	authorized.PUT("/avanfinity/direct/config", h.UpdateConfig)
	authorized.POST("/avanfinity/direct/config/test", h.TestConfig)
	authorized.GET("/avanfinity/direct/catalog", h.GetCatalog)
	authorized.POST("/avanfinity/direct/catalog/sync", h.SyncCatalog)
}

func (h *DirectAdminHandler) isConfigured() bool {
	if h == nil || h.IsConfigured == nil {
		return false
	}
	return h.IsConfigured()
}

func (h *DirectAdminHandler) isGatewayConfigInvalid() bool {
	if h == nil || h.IsGatewayConfigInvalid == nil {
		return false
	}
	return h.IsGatewayConfigInvalid()
}

func (h *DirectAdminHandler) GetConfig(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	if h == nil || h.Config == nil {
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_not_configured", nil)
		return
	}
	snap, err := h.Config.Get(ctx.Request.Context())
	if err != nil && !snap.LoadError {
		ginutil.RespondError(ctx, response.CodeInternal, "error.avanfinity_config_load_failed", nil)
		return
	}
	response.Success(ctx, h.buildConfigResponse(ctx.Request.Context(), snap))
}

func (h *DirectAdminHandler) UpdateConfig(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	if h == nil || h.Config == nil {
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_not_configured", nil)
		return
	}
	var patch app.DirectConfigPatch
	if err := ctx.ShouldBindJSON(&patch); err != nil {
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	snap, err := h.Config.Update(ctx.Request.Context(), patch)
	if err != nil {
		respondDirectConfigError(ctx, err)
		return
	}
	response.Success(ctx, h.buildConfigResponse(ctx.Request.Context(), snap))
}

func (h *DirectAdminHandler) TestConfig(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	if h == nil || h.Config == nil {
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_not_configured", nil)
		return
	}
	var patch *app.DirectConfigPatch
	if ctx.Request.Body != nil {
		var body app.DirectConfigPatch
		if err := ctx.ShouldBindJSON(&body); err != nil && !errors.Is(err, io.EOF) {
			ginutil.RespondError(ctx, response.CodeBadRequest, "error.bad_request", nil)
			return
		} else if err == nil {
			patch = &body
		}
	}
	res, err := h.Config.TestConnection(ctx.Request.Context(), patch)
	if err != nil {
		if isDirectConfigValidationError(err) {
			respondDirectConfigError(ctx, err)
			return
		}
		respondDirectCatalogError(ctx, err)
		return
	}
	response.Success(ctx, gin.H{
		"ok":            true,
		"enabled":       res.Enabled,
		"options_count": res.OptionsCount,
		"cards":         res.Cards,
		"balance":       res.Balance,
	})
}

func (h *DirectAdminHandler) GetCatalog(ctx *gin.Context)  { h.catalog(ctx, false) }
func (h *DirectAdminHandler) SyncCatalog(ctx *gin.Context) { h.catalog(ctx, true) }

func (h *DirectAdminHandler) catalog(ctx *gin.Context, sync bool) {
	ctx.Header("Cache-Control", "no-store")
	if h == nil || h.Catalog == nil {
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_not_configured", nil)
		return
	}
	// Reload immediately before pricing, even if another process saved the
	// fees within the background refresh interval.
	if sync && h.Config != nil {
		if snap, err := h.Config.Get(ctx.Request.Context()); err != nil || snap.LoadError {
			respondDirectConfigError(ctx, app.ErrDirectConfigLoadFailed)
			return
		}
	}
	configured := h.isConfigured()
	gatewayInvalid := h.isGatewayConfigInvalid()
	if sync && (!configured || gatewayInvalid) {
		key := "error.avanfinity_not_configured"
		if gatewayInvalid {
			key = "error.avanfinity_config_invalid"
		}
		ginutil.RespondError(ctx, response.CodeBadRequest, key, nil)
		return
	}
	var catalog *d.DirectCatalog
	var err error
	if sync {
		catalog, err = h.Catalog.Sync(ctx.Request.Context())
	} else {
		catalog, err = h.Catalog.Cached(ctx.Request.Context())
	}
	if err != nil {
		respondDirectCatalogError(ctx, err)
		return
	}
	data := gin.H{
		"options":    []c.SKUOption{},
		"cards":      []d.DirectCardProduct{},
		"stale":      true,
		"configured": configured,
	}
	if gatewayInvalid {
		data["sales_block_reason"] = "gateway_config_invalid"
	} else if !configured {
		data["sales_block_reason"] = "gateway_not_configured"
	} else if h.SalesBlockReason != nil {
		if reason := h.SalesBlockReason(ctx.Request.Context(), catalog); reason != "" {
			data["sales_block_reason"] = reason
		}
	}
	if catalog != nil {
		data["options"] = app.CatalogSKUOptions(catalog)
		data["cards"] = catalog.Cards
		data["enabled"] = catalog.Enabled
		data["pricing_version"] = catalog.PricingVersion
		data["synced_at"] = catalog.SyncedAt
		data["expires_at"] = catalog.ExpiresAt
		data["stale"] = !time.Now().Before(catalog.ExpiresAt)
	}
	response.Success(ctx, data)
}

func (h *DirectAdminHandler) buildConfigResponse(ctx context.Context, snap app.DirectConfigSnapshot) gin.H {
	cfg := snap.Config
	configured := snap.Configured
	if h.IsConfigured != nil {
		configured = h.IsConfigured()
	}
	gatewayInvalid := snap.GatewayConfigInvalid
	if h.IsGatewayConfigInvalid != nil {
		gatewayInvalid = h.IsGatewayConfigInvalid()
	}
	workerReady := false
	if h.WorkerReady != nil {
		workerReady = h.WorkerReady(ctx)
	}
	var catalog *d.DirectCatalog
	if h.Catalog != nil {
		if cached, err := h.Catalog.Cached(ctx); err == nil {
			catalog = cached
		}
	}
	reason := ""
	switch {
	case gatewayInvalid:
		reason = "gateway_config_invalid"
	case !configured:
		reason = "gateway_not_configured"
	case h.SalesBlockReason != nil:
		reason = h.SalesBlockReason(ctx, catalog)
	}
	data := gin.H{
		"api_base_url":                     cfg.APIBaseURL,
		"has_credentials":                  cfg.AppID != "" && cfg.AppSecret != "",
		"app_id_suffix":                    cfg.AppIDSuffix,
		"key_ready":                        h.Config != nil && h.Config.KeyReady(),
		"product_code":                     cfg.ProductCode,
		"open_fee_shares":                  cfg.OpenFeeShares,
		"service_fee_cents":                cfg.ServiceFeeCents,
		"open_fee_cents":                   cfg.OpenFeeCents,
		"funding_fee_rate_bps":             cfg.FundingFeeRateBPS,
		"payment_fee_rate_bps":             cfg.PaymentFeeRateBPS,
		"max_cost_cents":                   cfg.MaxCostCents,
		"sales_enabled":                    cfg.SalesEnabled,
		"catalog_ttl_seconds":              cfg.CatalogTTLSeconds,
		"catalog_refresh_interval_seconds": cfg.CatalogRefreshIntervalSeconds,
		"poll_interval_seconds":            cfg.PollIntervalSeconds,
		"poll_review_after_seconds":        cfg.PollReviewAfterSeconds,
		"config_source":                    snap.Source,
		"version":                          snap.Version,
		"configured":                       configured,
		"gateway_config_invalid":           gatewayInvalid,
		"worker_ready":                     workerReady,
		"sales_block_reason":               reason,
		"catalog_stale":                    true,
		"catalog_enabled":                  false,
		"catalog_options_count":            0,
		"cards":                            []d.DirectCardProduct{},
	}
	if !snap.UpdatedAt.IsZero() {
		data["updated_at"] = snap.UpdatedAt
	}
	if catalog != nil {
		data["catalog_enabled"] = catalog.Enabled
		data["catalog_synced_at"] = catalog.SyncedAt
		data["catalog_expires_at"] = catalog.ExpiresAt
		data["catalog_stale"] = !time.Now().Before(catalog.ExpiresAt)
		data["catalog_options_count"] = len(catalog.Options)
		data["cards"] = catalog.Cards
	}
	return data
}

func isDirectConfigValidationError(err error) bool {
	return errors.Is(err, app.ErrDirectConfigBaseURLInvalid) ||
		errors.Is(err, app.ErrDirectConfigCredsInvalid) ||
		errors.Is(err, app.ErrDirectConfigCredsRequired) ||
		errors.Is(err, app.ErrDirectConfigInvalid) ||
		errors.Is(err, app.ErrDirectConfigKeyUnavailable)
}

func respondDirectConfigError(ctx *gin.Context, err error) {
	switch {
	case errors.Is(err, app.ErrDirectConfigBaseURLInvalid):
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_config_base_url_invalid", nil)
	case errors.Is(err, app.ErrDirectConfigCredsInvalid):
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_config_credentials_invalid", nil)
	case errors.Is(err, app.ErrDirectConfigCredsRequired):
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_not_configured", nil)
	case errors.Is(err, app.ErrDirectConfigKeyUnavailable):
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_live_key", nil)
	case errors.Is(err, app.ErrDirectConfigInvalid):
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_config_invalid", nil)
	case errors.Is(err, app.ErrDirectConfigLoadFailed):
		ginutil.RespondError(ctx, response.CodeInternal, "error.avanfinity_config_load_failed", nil)
	default:
		ginutil.RespondError(ctx, response.CodeInternal, "error.avanfinity_config_save_failed", nil)
	}
}

func respondDirectCatalogError(ctx *gin.Context, err error) {
	var apiErr *c.DirectAPIError
	switch {
	case errors.As(err, &apiErr) && (apiErr.HTTPStatus == http.StatusUnauthorized || apiErr.HTTPStatus == http.StatusForbidden):
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_permission", nil)
	case errors.As(err, &apiErr) && apiErr.HTTPStatus == http.StatusTooManyRequests:
		ginutil.RespondError(ctx, response.CodeTooManyRequests, "error.avanfinity_throttle", nil)
	case errors.Is(err, c.ErrCatalogFXUnavailable):
		ginutil.RespondError(ctx, response.CodeInternal, "error.avanfinity_fx_unavailable", nil)
	case errors.Is(err, d.ErrDirectInvalidCatalog):
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_upstream", nil)
	default:
		ginutil.RespondError(ctx, response.CodeBadRequest, "error.avanfinity_upstream", nil)
	}
}
