package smsverifyhttp

import "github.com/gin-gonic/gin"

// RegisterPublicRoutes registers storefront public SMS catalog endpoints.
func RegisterPublicRoutes(public gin.IRoutes, handler *Handler) {
	if public == nil || handler == nil {
		return
	}
	public.GET("/sms/services", handler.PublicListServices)
	public.GET("/sms/services/:code/countries", handler.PublicListServiceCountries)
}

// RegisterUserRoutes registers authenticated user SMS order endpoints.
func RegisterUserRoutes(user gin.IRoutes, handler *Handler, createLimits ...gin.HandlerFunc) {
	if user == nil || handler == nil {
		return
	}
	user.POST("/sms/orders/preview", handler.UserPreviewOrder)
	user.POST("/sms/orders", append(createLimits, handler.UserCreateOrder)...)
	user.GET("/sms/orders", handler.UserListOrders)
	user.GET("/sms/orders/:order_no", handler.UserGetOrder)
	user.POST("/sms/orders/:order_no/cancel", handler.UserCancelOrder)
}

// RegisterAdminRoutes registers admin SMS verification configuration, catalog, and order endpoints.
func RegisterAdminRoutes(authorized gin.IRoutes, handler *Handler) {
	if authorized == nil || handler == nil {
		return
	}
	authorized.GET("/sms-verify/config", handler.AdminGetConfig)
	authorized.PUT("/sms-verify/config", handler.AdminUpdateConfig)
	authorized.POST("/sms-verify/test", handler.AdminTestConnection)
	authorized.POST("/sms-verify/catalog/sync", handler.AdminSyncCatalog)
	authorized.GET("/sms-verify/catalog", handler.AdminGetCatalog)
	authorized.GET("/sms-verify/orders", handler.AdminListOrders)
	authorized.POST("/sms-verify/orders/:id/refund", handler.AdminRefundOrder)
}
