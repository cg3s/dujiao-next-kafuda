package lotteryhttp

import "github.com/gin-gonic/gin"

// RegisterPublicRoutes registers public lottery preview routes.
func RegisterPublicRoutes(public gin.IRoutes, handler *Handler) {
	if public == nil || handler == nil {
		return
	}
	public.GET("/lottery/active", handler.PublicGetActiveCampaign)
	public.GET("/lottery/entry", handler.PublicEntry)
	public.GET("/lottery/winners", handler.PublicListWinners)
}

// RegisterUserRoutes registers authenticated user lottery endpoints.
func RegisterUserRoutes(user gin.IRoutes, handler *Handler, drawLimits ...gin.HandlerFunc) {
	if user == nil || handler == nil {
		return
	}
	user.GET("/lottery/campaigns/:id", handler.UserGetCampaign)
	user.GET("/lottery/entry", handler.UserEntry)
	user.POST("/lottery/campaigns/:id/draw", append(drawLimits, handler.UserDraw)...)
	user.GET("/lottery/records", handler.UserListRecords)
	user.GET("/lottery/grants", handler.UserListGrants)
}

// RegisterAdminRoutes registers admin lottery campaign, prize CDK, grant, and record routes.
func RegisterAdminRoutes(authorized gin.IRoutes, handler *Handler) {
	if authorized == nil || handler == nil {
		return
	}
	authorized.GET("/lotteries", handler.AdminListCampaigns)
	authorized.POST("/lotteries", handler.AdminCreateCampaign)
	authorized.GET("/lotteries/:id", handler.AdminGetCampaign)
	authorized.PUT("/lotteries/:id", handler.AdminUpdateCampaign)
	authorized.DELETE("/lotteries/:id", handler.AdminDeleteCampaign)
	authorized.POST("/lotteries/:id/prizes/:prize_id/codes/import", handler.AdminImportPrizeCodes)
	authorized.GET("/lotteries/:id/prizes/:prize_id/codes", handler.AdminListPrizeCodes)
	authorized.DELETE("/lotteries/:id/prizes/:prize_id/codes/:code_id", handler.AdminDeletePrizeCode)
	authorized.POST("/lotteries/:id/grants", handler.AdminGrantChances)
	authorized.GET("/lotteries/:id/records", handler.AdminListRecords)
}
