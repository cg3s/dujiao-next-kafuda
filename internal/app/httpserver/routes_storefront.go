package httpserver

import (
	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/app/httpserver/middleware"
	affiliatebootstrap "github.com/dujiao-next/internal/bootstrap/affiliate"
	"github.com/dujiao-next/internal/config"
	affiliatetransport "github.com/dujiao-next/internal/modules/affiliate/transport/http"
	apicredentialtransport "github.com/dujiao-next/internal/modules/apicredential/transport/http"
	auditlogtransport "github.com/dujiao-next/internal/modules/auditlog/transport/http"
	captchatransport "github.com/dujiao-next/internal/modules/captcha/transport/http"
	carttransport "github.com/dujiao-next/internal/modules/cart/transport/http"
	categoryhttp "github.com/dujiao-next/internal/modules/catalog/category/transport/http"
	producthttp "github.com/dujiao-next/internal/modules/catalog/product/transport/http"
	contenttransport "github.com/dujiao-next/internal/modules/content/transport/http"
	enterprisehttp "github.com/dujiao-next/internal/modules/enterprise/transport/http"
	giftcardtransport "github.com/dujiao-next/internal/modules/giftcard/transport/http"
	userauthtransport "github.com/dujiao-next/internal/modules/identity/userauth/transport/http"
	lotteryhttp "github.com/dujiao-next/internal/modules/lottery/transport/http"
	memberleveltransport "github.com/dujiao-next/internal/modules/memberlevel/transport/http"
	ordertransport "github.com/dujiao-next/internal/modules/order/transport/http"
	paymenttransport "github.com/dujiao-next/internal/modules/payment/transport/http"
	paymentcallbacktransport "github.com/dujiao-next/internal/modules/payment/transport/http/callback"
	quefahttp "github.com/dujiao-next/internal/modules/quefa/transport/http"
	resellertransport "github.com/dujiao-next/internal/modules/reseller/transport/http/user"
	reviewhttp "github.com/dujiao-next/internal/modules/review/transport/http"
	publicconfigtransport "github.com/dujiao-next/internal/modules/settings/transport/http/public"
	smsverifytransport "github.com/dujiao-next/internal/modules/smsverify/transport/http"
	tickethttp "github.com/dujiao-next/internal/modules/ticket/transport/http"
	vcardhttp "github.com/dujiao-next/internal/modules/vcard/transport/http"
	wallettransport "github.com/dujiao-next/internal/modules/wallet/transport/http"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
)

func registerStorefrontRoutes(
	apiV1 *gin.RouterGroup,
	cfg *config.Config,
	c *container.Container,
	publicContentHandler *contenttransport.PublicHandler,
	publicCatalogHandler *producthttp.PublicHandler,
	publicCategoryHandler *categoryhttp.PublicHandler,
	userResellerHandler *resellertransport.UserHandler,
	userResellerProductSettingHandler *resellertransport.UserProductSettingHandler,
	userResellerFinanceHandler *resellertransport.UserFinanceHandler,
	userResellerOrderHandler *resellertransport.UserOrderHandler,
	userApiCredentialHandler *apicredentialtransport.UserHandler,
	userAuditLogHandler *auditlogtransport.UserHandler,
	userGiftCardHandler *giftcardtransport.UserHandler,
	publicMemberLevelHandler *memberleveltransport.PublicHandler,
	userMemberLevelHandler *memberleveltransport.UserHandler,
	userProfileHandler *userauthtransport.UserProfileHandler,
	userEmailHandler *userauthtransport.UserEmailHandler,
	userPasswordHandler *userauthtransport.UserPasswordHandler,
	userVerifyHandler *userauthtransport.UserVerifyHandler,
	userTelegramOIDCHandler *userauthtransport.UserTelegramOIDCHandler,
	userTelegramHandler *userauthtransport.UserTelegramHandler,
	userGoogleHandler *userauthtransport.UserGoogleHandler,
	userLoginHandler *userauthtransport.UserLoginHandler,
	user2FAHandler *userauthtransport.User2FAHandler,
	userInviteHandler *userauthtransport.UserInviteHandler,
	publicConfigHandler *publicconfigtransport.Handler,
	userCartHandler *carttransport.UserHandler,
	userOrderHandler *ordertransport.UserHandler,
	guestOrderHandler *ordertransport.GuestHandler,
	orderPreviewHandler *ordertransport.PreviewHandler,
	orderCreateHandler *ordertransport.CreateHandler,
	paymentLatestHandler *paymenttransport.LatestHandler,
	paymentWriteHandler *paymenttransport.WriteHandler,
	userWalletHandler *wallettransport.UserHandler,
	redisClient *redis.Client,
	loginRule middleware.RateLimitRule,
	guestReadRule middleware.RateLimitRule,
	guestWriteRule middleware.RateLimitRule,
	giftCardRedeemRule middleware.RateLimitRule,
) {
	storefront := apiV1.Group("")
	storefront.Use(middleware.ResellerTenantMiddleware(c.ResellerDomainResolver))
	affiliateHandler := affiliatebootstrap.NewStorefrontHandler(c)

	// 公开接口
	public := storefront.Group("/public")
	if c.Tickets != nil && publicConfigHandler != nil {
		publicConfigHandler.SetTicketStorefront(c.Tickets.Service.PublicConfig)
	}
	{
		if c.SmsVerify != nil && c.SmsVerify.Config != nil && publicConfigHandler != nil {
			publicConfigHandler.SetSmsVerifyStorefront(c.SmsVerify.Config.StorefrontConfig)
		}
		publicconfigtransport.RegisterPublicRoutes(public, publicConfigHandler)
		producthttp.RegisterPublicRoutes(public, publicCatalogHandler)
		categoryhttp.RegisterPublicRoutes(public, publicCategoryHandler)
		contenttransport.RegisterPublicRoutes(public, publicContentHandler)
		captchatransport.RegisterPublicRoutes(public, captchatransport.NewPublicHandler(c.CaptchaService))
		affiliatetransport.RegisterPublicRoutes(public, affiliateHandler)
		memberleveltransport.RegisterPublicRoutes(public, publicMemberLevelHandler)
		if c.SmsVerify != nil && c.SmsVerify.Handler != nil {
			smsverifytransport.RegisterPublicRoutes(public, c.SmsVerify.Handler)
		}
		if c.Lottery != nil && c.Lottery.Handler != nil {
			lotteryhttp.RegisterPublicRoutes(public, c.Lottery.Handler)
		}
	}

	// 游客接口
	guest := storefront.Group("/guest")
	guestRead := guest.Group("")
	guestRead.Use(middleware.RateLimitMiddleware(redisClient, guestReadRule, middleware.KeyByIP))
	{
		ordertransport.RegisterGuestPreviewRoute(guestRead, orderPreviewHandler)
		ordertransport.RegisterGuestReadRoutes(guestRead, guestOrderHandler)
		paymenttransport.RegisterGuestLatestRoute(guestRead, paymentLatestHandler)
	}
	guestWrite := guest.Group("")
	guestWrite.Use(middleware.RateLimitMiddleware(redisClient, guestWriteRule, middleware.KeyByIP))
	{
		ordertransport.RegisterGuestCreateRoute(guestWrite, orderCreateHandler)
		ordertransport.RegisterInvoiceReissueRoutes(guestRead, guestWrite, c.InvoiceReissues, true)
		ordertransport.RegisterGuestCreateAndPayRoute(guestWrite, orderCreateHandler)
		guestDirectLimit := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":direct:guest", WindowSeconds: 60, MaxRequests: 12}
		ordertransport.RegisterGuestDirectAuthorizationRoute(guestWrite, guestOrderHandler,
			middleware.RateLimitMiddleware(redisClient, guestDirectLimit, middleware.KeyByIP),
		)
		paymenttransport.RegisterGuestWriteRoutes(guestWrite, paymentWriteHandler)
	}

	// 注册 / 忘记密码 / 发送验证码：按 IP 计数，共享出口 IP（NAT）下一次完整流程就要 2~4 次请求，
	// 不能照搬登录的 5 次/封 15 分钟，否则同网用户会被成批误封。
	authRule := middleware.RateLimitRule{
		Prefix:        loginRule.Prefix + ":auth",
		WindowSeconds: 300,
		MaxRequests:   20,
		BlockSeconds:  300,
		MessageKey:    "error.rate_limited",
	}
	authRateLimit := middleware.RateLimitMiddleware(redisClient, authRule, middleware.KeyByIP)

	// 用户认证接口
	auth := storefront.Group("/auth")
	if c.GroupBuy != nil && c.GroupBuy.Handler != nil {
		auth.Use(c.GroupBuy.Handler.AfterRegistration)
	}
	{
		userauthtransport.RegisterUserVerifyAuthRoutes(auth, userVerifyHandler, authRateLimit)
		userauthtransport.RegisterUserRegisterAuthRoutes(auth, userLoginHandler, authRateLimit)
		userauthtransport.RegisterUserLoginAuthRoutes(auth, userLoginHandler, middleware.RateLimitMiddleware(redisClient, loginRule, middleware.KeyByIPAndJSONField("email")))
		userauthtransport.RegisterUser2FAAuthRoutes(auth, user2FAHandler, middleware.RateLimitMiddleware(redisClient, loginRule, middleware.KeyByIP))
		userauthtransport.RegisterUserTelegramAuthRoutes(auth, userTelegramHandler, middleware.RateLimitMiddleware(redisClient, loginRule, middleware.KeyByIP))
		userauthtransport.RegisterUserTelegramOIDCAuthRoutes(auth, userTelegramOIDCHandler, middleware.RateLimitMiddleware(redisClient, loginRule, middleware.KeyByIP))
		userauthtransport.RegisterUserGoogleAuthRoutes(auth, userGoogleHandler, middleware.RateLimitMiddleware(redisClient, loginRule, middleware.KeyByIP))
		userauthtransport.RegisterUserInviteAuthRoutes(auth, userInviteHandler, middleware.RateLimitMiddleware(redisClient, loginRule, middleware.KeyByIP))
		userauthtransport.RegisterUserPasswordAuthRoutes(auth, userPasswordHandler, authRateLimit)
	}

	// 用户接口（需鉴权）
	user := storefront.Group("")
	user.Use(middleware.UserJWTAuthMiddleware(cfg.UserJWT.SecretKey, c.UserStore, c.StorefrontSessions.Authenticate))
	user.DELETE("/storefront-session", c.StorefrontSessions.End)
	if c.SelfRefunds != nil {
		mainOnly := middleware.RequireMainTenant("error.forbidden")
		rule := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":self-refunds", WindowSeconds: 60, MaxRequests: 12, BlockSeconds: 60, MessageKey: "error.rate_limited"}
		ordertransport.RegisterSelfRefundBuyer(user.Group("", mainOnly), user.Group("", mainOnly, middleware.RateLimitMiddleware(redisClient, rule, middleware.KeyByUserIDAndIP)), guestRead.Group("", mainOnly), guestWrite.Group("", mainOnly), c.OrderService, c.SelfRefunds)
	}
	if c.GroupBuy != nil && c.GroupBuy.Handler != nil {
		mainOnly := middleware.RequireMainTenant("error.forbidden")
		rule := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":groupbuy:public", WindowSeconds: 60, MaxRequests: 60, BlockSeconds: 60, MessageKey: "error.rate_limited"}
		pub := public.Group("", mainOnly, middleware.RateLimitMiddleware(redisClient, rule, middleware.KeyByIP))
		rule.Prefix = loginRule.Prefix + ":groupbuy:member"
		c.GroupBuy.Handler.Storefront(pub, user.Group("", mainOnly, middleware.RateLimitMiddleware(redisClient, rule, middleware.KeyByUserIDAndIP)))
	}
	if c.Points != nil && c.Points.Handler != nil {
		mainOnly := middleware.RequireMainTenant("error.forbidden")
		rule := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":points:public", WindowSeconds: 60, MaxRequests: 120, BlockSeconds: 60, MessageKey: "error.rate_limited"}
		pub := public.Group("", mainOnly, middleware.RateLimitMiddleware(redisClient, rule, middleware.KeyByIP))
		rule.Prefix = loginRule.Prefix + ":points:write"
		rule.MaxRequests = 30
		write := user.Group("", mainOnly, middleware.RateLimitMiddleware(redisClient, rule, middleware.KeyByUserID))
		c.Points.Handler.Storefront(pub, user.Group("", mainOnly), write)
	}
	if c.Reviews != nil && c.Reviews.Handler != nil {
		mainOnly := middleware.RequireMainTenant("error.forbidden")
		rule := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":review:write", WindowSeconds: 60, MaxRequests: 12, BlockSeconds: 60, MessageKey: "error.rate_limited"}
		reviewhttp.RegisterPublicRoutes(public.Group("", mainOnly), c.Reviews.Handler)
		reviewhttp.RegisterBuyerRoutes(user.Group("", mainOnly), user.Group("", mainOnly, middleware.RateLimitMiddleware(redisClient, rule, middleware.KeyByUserIDAndIP)), guestRead.Group("", mainOnly), guestWrite.Group("", mainOnly), c.Reviews.Handler)
	}
	if c.Tickets != nil && c.Tickets.Handler != nil {
		mainOnly := middleware.RequireMainTenant("error.forbidden")
		tickethttp.RegisterGuestRoutes(guestRead.Group("", mainOnly), guestWrite.Group("", mainOnly), c.Tickets.Handler)
		rule := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":ticket:write", WindowSeconds: 60, MaxRequests: 30, BlockSeconds: 60, MessageKey: "error.rate_limited"}
		tickethttp.RegisterUserRoutes(user.Group("", mainOnly), user.Group("", mainOnly, middleware.RateLimitMiddleware(redisClient, rule, middleware.KeyByUserIDAndIP)), c.Tickets.Handler)
	}
	{
		userauthtransport.RegisterUserProfileRoutes(user, userProfileHandler)
		auditlogtransport.RegisterUserRoutes(user, userAuditLogHandler)
		userauthtransport.RegisterUserPasswordRoutes(user, userPasswordHandler)
		userauthtransport.RegisterUserTelegramRoutes(user, userTelegramHandler)
		userauthtransport.RegisterUserTelegramOIDCRoutes(user, userTelegramOIDCHandler)
		userauthtransport.RegisterUserGoogleRoutes(
			user,
			userGoogleHandler,
			middleware.RateLimitMiddleware(redisClient, loginRule, middleware.KeyByUserIDAndIP),
		)
		userauthtransport.RegisterUserEmailRoutes(user, userEmailHandler)
		userauthtransport.RegisterUser2FARoutes(user, user2FAHandler)
		carttransport.RegisterUserRoutes(user, userCartHandler)
		ordertransport.RegisterUserCreateRoute(user, orderCreateHandler)
		reissueRead := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":invoice-reissue:read", WindowSeconds: 60, MaxRequests: 40, MessageKey: "error.rate_limited"}
		reissueWrite := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":invoice-reissue:write", WindowSeconds: 60, MaxRequests: 8, MessageKey: "error.rate_limited"}
		ordertransport.RegisterInvoiceReissueRoutes(
			user.Group("", middleware.RateLimitMiddleware(redisClient, reissueRead, middleware.KeyByUserID)),
			user.Group("", middleware.RateLimitMiddleware(redisClient, reissueWrite, middleware.KeyByUserID)),
			c.InvoiceReissues, false)
		ordertransport.RegisterUserCreateAndPayRoute(user, orderCreateHandler)
		ordertransport.RegisterUserPreviewRoute(user, orderPreviewHandler)
		ordertransport.RegisterUserPaymentChannelsRoute(user, userOrderHandler)
		ordertransport.RegisterUserReadRoutes(user, userOrderHandler)
		claimLimit := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":claim-guest:user", WindowSeconds: 60, MaxRequests: 6, BlockSeconds: 60, MessageKey: "error.rate_limited"}
		claimIPLimit := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":claim-guest:ip", WindowSeconds: 60, MaxRequests: 20, BlockSeconds: 60, MessageKey: "error.rate_limited"}
		ordertransport.RegisterGuestClaimRoute(user.Group("",
			middleware.RateLimitMiddleware(redisClient, claimLimit, middleware.KeyByUserID),
			middleware.RateLimitMiddleware(redisClient, claimIPLimit, middleware.KeyByIP),
		), c.OrderService)
		directLimit := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":direct:user", WindowSeconds: 60, MaxRequests: 12}
		orderLimit := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":direct:order", WindowSeconds: 60, MaxRequests: 6}
		ordertransport.RegisterUserDirectAuthorizationRoute(user, userOrderHandler,
			middleware.RateLimitMiddleware(redisClient, directLimit, middleware.KeyByUserID),
			middleware.RateLimitMiddleware(redisClient, orderLimit, middleware.KeyByUserIDAndOrderNo),
		)
		ordertransport.RegisterUserCancelRoute(user, userOrderHandler)
		paymenttransport.RegisterUserWriteRoutes(user, paymentWriteHandler)
		paymenttransport.RegisterUserLatestRoute(user, paymentLatestHandler)
		wallettransport.RegisterUserRoutes(user, userWalletHandler)
		memberleveltransport.RegisterUserRoutes(user, userMemberLevelHandler)
		giftCardRedeem := user.Group("", middleware.RateLimitMiddleware(redisClient, giftCardRedeemRule, middleware.KeyByUserIDAndIP))
		giftcardtransport.RegisterUserRoutes(giftCardRedeem, userGiftCardHandler)
		// 分销子站订单不参与主站推广返佣（见 order_service 的分销定价分支），
		// 子站不提供推广入口，直接拒绝相关接口，避免生成无效推广链接。
		affiliateUser := user.Group("", middleware.RequireMainTenant("error.affiliate_not_supported_on_reseller_site"))
		affiliatetransport.RegisterUserRoutes(affiliateUser, affiliateHandler)

		resellerConsole := user.Group("/reseller")
		resellerConsole.Use(middleware.RequireMainTenantForResellerConsole())
		{
			resellertransport.RegisterUserConsoleRoutes(resellerConsole, userResellerHandler)
			resellertransport.RegisterUserProductSettingRoutes(resellerConsole, userResellerProductSettingHandler)
			resellertransport.RegisterUserFinanceRoutes(resellerConsole, userResellerFinanceHandler)
			resellertransport.RegisterUserOrderRoutes(resellerConsole, userResellerOrderHandler)
		}

		// API 对接权限（用户中心）
		apicredentialtransport.RegisterUserRoutes(user, userApiCredentialHandler)

		// 接码专区（强制登录 + 限流）
		if c.SmsVerify != nil && c.SmsVerify.Handler != nil {
			smsLimit := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":sms:create", WindowSeconds: 60, MaxRequests: 10}
			smsverifytransport.RegisterUserRoutes(user, c.SmsVerify.Handler,
				middleware.RateLimitMiddleware(redisClient, smsLimit, middleware.KeyByUserID),
			)
		}

		if c.VCard != nil {
			rule := middleware.RateLimitRule{Prefix: loginRule.Prefix + ":vcard", WindowSeconds: 60, MaxRequests: 12, BlockSeconds: 60, MessageKey: "error.rate_limited"}
			vcardhttp.RegisterUserRoutes(user.Group("", middleware.RequireMainTenant("error.forbidden")), c.VCard.Handler, middleware.RateLimitMiddleware(redisClient, rule, middleware.KeyByUserID))
		}
		// 企业会员邮箱认证与个人优惠券（强制登录 + 限流）
		if c.Enterprise != nil && c.Enterprise.UserHandler != nil {
			entVerifyLimit := middleware.RateLimitRule{
				Prefix:        loginRule.Prefix + ":enterprise:verify",
				WindowSeconds: 300,
				MaxRequests:   15,
				BlockSeconds:  300,
				MessageKey:    "error.rate_limited",
			}
			enterprisehttp.RegisterUserRoutes(user, c.Enterprise.UserHandler,
				middleware.RateLimitMiddleware(redisClient, entVerifyLimit, middleware.KeyByUserIDAndIP),
			)
		}
		// 九宫格抽奖（强制登录 + 限流）
		if c.Lottery != nil && c.Lottery.Handler != nil {
			lotteryDrawLimit := middleware.RateLimitRule{
				Prefix:        loginRule.Prefix + ":lottery:draw",
				WindowSeconds: 60,
				MaxRequests:   30,
				BlockSeconds:  60,
				MessageKey:    "error.rate_limited",
			}
			lotteryhttp.RegisterUserRoutes(user, c.Lottery.Handler,
				middleware.RateLimitMiddleware(redisClient, lotteryDrawLimit, middleware.KeyByUserIDAndIP),
			)
		}
	}
}

func registerPaymentCallbackRoutes(apiV1 *gin.RouterGroup, callbackHandler *paymentcallbacktransport.Handler, webhookHandler *paymenttransport.WebhookHandler, epayRedirectHandler *paymenttransport.EpayRedirectHandler, quefaWebhookHandler *quefahttp.WebhookHandler, redisClient *redis.Client, callbackRule middleware.RateLimitRule) {
	callbacks := apiV1.Group("", middleware.RateLimitMiddleware(redisClient, callbackRule, middleware.KeyByIP))
	paymentcallbacktransport.RegisterRoutes(callbacks, callbackHandler)
	paymenttransport.RegisterWebhookRoutes(callbacks, webhookHandler)
	paymenttransport.RegisterEpayRedirectRoute(callbacks, epayRedirectHandler)
	if quefaWebhookHandler != nil {
		quefahttp.RegisterWebhookRoutes(callbacks, quefaWebhookHandler)
	}
}
