package avanfinityhttp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

func RegisterAdminRoutes(authorized gin.IRoutes, svc *app.Service) {
	registerLive(authorized, svc)
	authorized.GET("/avanfinity/catalog", func(ctx *gin.Context) {
		id, ok := operator(ctx, svc)
		if !ok {
			return
		}
		data, err := svc.State(ctx.Request.Context(), id)
		reply(ctx, data, err)
	})
	authorized.PUT("/avanfinity/config", command(svc, func(ctx *gin.Context, id uint, in app.SettingsInput) (any, error) {
		return true, svc.Configure(ctx.Request.Context(), id, in)
	}))
	authorized.POST("/avanfinity/catalog/sync", command(svc, func(ctx *gin.Context, id uint, in app.SyncInput) (any, error) {
		return true, svc.Sync(ctx.Request.Context(), id, in)
	}))
	authorized.POST("/avanfinity/products/preview", command(svc, func(ctx *gin.Context, id uint, in app.ProductInput) (any, error) {
		return svc.SaveProduct(ctx.Request.Context(), id, in, true)
	}))
	authorized.POST("/avanfinity/products/save", command(svc, func(ctx *gin.Context, id uint, in app.ProductInput) (any, error) {
		return svc.SaveProduct(ctx.Request.Context(), id, in, false)
	}))
	authorized.POST("/avanfinity/simulation/orders", command(svc, func(ctx *gin.Context, id uint, in app.Checkout) (any, error) {
		return svc.Create(ctx.Request.Context(), id, in)
	}))
	authorized.GET("/avanfinity/simulation/orders/:key", func(ctx *gin.Context) {
		id, ok := operator(ctx, svc)
		if !ok {
			return
		}
		row, err := svc.Order(ctx.Request.Context(), id, ctx.Param("key"))
		reply(ctx, preview(row), err)
	})
	authorized.POST("/avanfinity/simulation/advance", command(svc, func(ctx *gin.Context, id uint, in app.Command) (any, error) {
		row, err := svc.Advance(ctx.Request.Context(), id, in)
		return preview(row), err
	}))
}

// The storefront preview uses an admin session, but receives only buyer-facing fields.
func preview(o *d.Order) any {
	if o == nil {
		return nil
	}
	return gin.H{
		"mode": "mock", "order_no": o.OrderNo, "buyer": o.Buyer, "title": o.Title,
		"plan": o.SKU.Quote.Plan, "country": o.SKU.Quote.Country, "sale_cny": o.SKU.Price.SaleCNY,
		"stage": o.Stage, "version": o.Version, "reason": o.Reason, "completed_at": o.CompletedAt,
	}
}

func operator(ctx *gin.Context, svc *app.Service) (uint, bool) {
	ctx.Header("Cache-Control", "no-store")
	if svc == nil {
		reply(ctx, nil, d.ErrClosed)
		return 0, false
	}
	return ginutil.GetAdminID(ctx)
}

// Each endpoint accepts only its own input fields. In particular, simulator
// commands cannot carry live credentials, sales flags or custom sale amounts.
func command[T any](svc *app.Service, run func(*gin.Context, uint, T) (any, error)) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		id, ok := operator(ctx, svc)
		if !ok {
			return
		}
		var input *T
		decoder := json.NewDecoder(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 16384))
		decoder.DisallowUnknownFields()
		if ctx.ContentType() != "application/json" || decoder.Decode(&input) != nil || input == nil || decoder.Decode(new(any)) != io.EOF {
			reply(ctx, nil, d.ErrInvalid)
			return
		}
		data, err := run(ctx, id, *input)
		reply(ctx, data, err)
	}
}
func reply(ctx *gin.Context, data any, err error) {
	if err == nil {
		response.Success(ctx, data)
		return
	}
	code, key := response.CodeBadRequest, "error.bad_request"
	switch {
	case errors.Is(err, d.ErrLiveOff):
		code, key = response.CodeForbidden, "error.avanfinity_live_off"
	case errors.Is(err, d.ErrLiveKey):
		key = "error.avanfinity_live_key"
	case errors.Is(err, d.ErrLiveChanged):
		key = "error.avanfinity_live_changed"
	case errors.Is(err, d.ErrPermission):
		key = "error.avanfinity_permission"
	case errors.Is(err, d.ErrThrottle):
		key = "error.avanfinity_throttle"
	case errors.Is(err, d.ErrNotFound):
		key = "error.avanfinity_not_found"
	case errors.Is(err, d.ErrUpstream):
		key = "error.avanfinity_upstream"
	case errors.Is(err, d.ErrClosed):
		code, key = response.CodeForbidden, "error.avanfinity_closed"
	case errors.Is(err, d.ErrChanged):
		key = "error.avanfinity_changed"
	case errors.Is(err, d.ErrBudget):
		key = "error.avanfinity_budget"
	case !errors.Is(err, d.ErrInvalid):
		code, key = response.CodeInternal, "error.internal_error"
	}
	ginutil.RespondError(ctx, code, key, nil)
}
