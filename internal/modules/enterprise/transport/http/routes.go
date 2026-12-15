package enterprisehttp

import "github.com/gin-gonic/gin"

// RegisterAdminRoutes mounts enterprise management routes on the admin RBAC group.
// Top-level sibling prefixes avoid Casbin keyMatch2 collisions with /enterprises/:id.
func RegisterAdminRoutes(admin gin.IRoutes, handler *AdminHandler) {
	admin.GET("/enterprise-overview", handler.GetOverview)
	admin.GET("/enterprise-settings", handler.GetSettings)
	admin.PUT("/enterprise-settings", handler.UpdateSettings)

	admin.GET("/enterprises", handler.ListEnterprises)
	admin.POST("/enterprises", handler.CreateEnterprise)
	admin.GET("/enterprises/:id", handler.GetEnterprise)
	admin.PUT("/enterprises/:id", handler.UpdateEnterprise)
	admin.DELETE("/enterprises/:id", handler.DeleteEnterprise)

	admin.GET("/enterprises/:id/domains", handler.ListDomains)
	admin.POST("/enterprises/:id/domains", handler.AddDomain)
	admin.POST("/enterprises/:id/domains/batch", handler.BatchAddDomains)
	admin.PUT("/enterprises/:id/domains/:domain_id", handler.UpdateDomain)
	admin.DELETE("/enterprises/:id/domains/:domain_id", handler.DeleteDomain)

	admin.GET("/enterprises/:id/prices", handler.ListPrices)
	admin.POST("/enterprises/:id/prices/batch", handler.BatchUpsertPrices)
	admin.DELETE("/enterprises/:id/prices/:price_id", handler.DeletePrice)

	admin.GET("/enterprises/:id/coupon-rules", handler.ListCouponRules)
	admin.POST("/enterprises/:id/coupon-rules", handler.CreateCouponRule)
	admin.PUT("/enterprises/:id/coupon-rules/:rule_id", handler.UpdateCouponRule)
	admin.DELETE("/enterprises/:id/coupon-rules/:rule_id", handler.DeleteCouponRule)
	admin.POST("/enterprises/:id/coupon-rules/grant-now", handler.GrantCouponsNow)

	admin.GET("/enterprise-verifications", handler.ListVerifications)
	admin.POST("/enterprise-verifications/:id/revoke", handler.RevokeVerification)
	admin.GET("/users/:id/enterprise", handler.GetUserVerification)

	admin.GET("/enterprise-coupon-grants", handler.ListGrants)
	admin.GET("/enterprise-domain-requests", handler.ListDomainRequests)
	admin.DELETE("/enterprise-domain-requests/:domain", handler.DeleteDomainRequest)
}

// RegisterUserRoutes mounts authenticated member enterprise verification and personal coupon routes.
func RegisterUserRoutes(user gin.IRoutes, handler *UserHandler, verifyRateLimit gin.HandlerFunc) {
	user.GET("/enterprise/me", handler.GetMyEnterprise)
	if verifyRateLimit != nil {
		user.POST("/enterprise/verify/send-code", verifyRateLimit, handler.SendVerifyCode)
		user.POST("/enterprise/verify/confirm", verifyRateLimit, handler.ConfirmVerify)
	} else {
		user.POST("/enterprise/verify/send-code", handler.SendVerifyCode)
		user.POST("/enterprise/verify/confirm", handler.ConfirmVerify)
	}
	user.POST("/enterprise/unbind", handler.Unbind)
	user.GET("/coupons/mine", handler.ListMyCoupons)
}
