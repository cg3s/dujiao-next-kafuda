package avanfinityhttp

import (
	"strconv"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/gin-gonic/gin"
)

func registerLive(router gin.IRoutes, svc *app.Service) {
	const root = "/avanfinity/live/"
	router.PUT(root+"webhook", command(svc, func(ctx *gin.Context, id uint, in app.HookInput) (any, error) {
		return true, svc.Live.ConfigureHook(ctx.Request.Context(), id, in)
	}))
	router.POST(root+"webhook/retry", command(svc, func(ctx *gin.Context, id uint, in app.RetryInput) (any, error) {
		return true, svc.Live.Retry(ctx.Request.Context(), id, in)
	}))
	router.GET(root+"webhook/events", func(ctx *gin.Context) {
		actor, ok := operator(ctx, svc)
		if !ok {
			return
		}
		version, err := strconv.ParseUint(ctx.Query("version"), 10, 64)
		if err != nil {
			reply(ctx, nil, d.ErrInvalid)
			return
		}
		result, err := svc.Live.Events(ctx.Request.Context(), actor, version)
		reply(ctx, result, err)
	})
	router.GET(root+"config", func(ctx *gin.Context) {
		id, ok := operator(ctx, svc)
		if !ok {
			return
		}
		data, err := svc.Live.Status(ctx.Request.Context(), id)
		reply(ctx, data, err)
	})
	router.PUT(root+"credentials", command(svc, func(ctx *gin.Context, id uint, input app.MerchantInput) (any, error) {
		return true, svc.Live.SaveMerchant(ctx.Request.Context(), id, input)
	}))
	router.PUT(root+"config", command(svc, func(ctx *gin.Context, id uint, input app.AccessInput) (any, error) {
		return true, svc.Live.SetAccess(ctx.Request.Context(), id, input)
	}))
	for _, resource := range []string{"plans", "products", "quotes", "balance", "orders"} {
		router.GET(root+resource, readLive(svc, resource))
	}
	router.GET(root+"orders/:id", readLive(svc, "order"))
}

func readLive(svc *app.Service, resource string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		actor, ok := operator(ctx, svc)
		if !ok {
			return
		}
		version, err := strconv.ParseUint(ctx.Query("version"), 10, 64)
		if err != nil {
			reply(ctx, nil, d.ErrInvalid)
			return
		}
		page := 1
		if resource == "orders" {
			page, err = strconv.Atoi(ctx.DefaultQuery("page", "1"))
			if err != nil || page < 1 || page > 100000 {
				reply(ctx, nil, d.ErrInvalid)
				return
			}
		}
		data, err := svc.Live.Query(ctx.Request.Context(), actor, version, resource, page, ctx.Param("id"))
		reply(ctx, data, err)
	}
}
