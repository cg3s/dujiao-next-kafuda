package orderhttp

import (
	"errors"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	refund "github.com/dujiao-next/internal/modules/order/application/refund"
	d "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
	"strconv"
)

// RegisterAdminRoutes 注册后台订单路由（列表/详情/状态更新）。
func RegisterAdminRoutes(authorized gin.IRoutes, handler *AdminHandler) {
	if authorized == nil || handler == nil {
		panic("order admin routes: required dependency is nil")
	}
	authorized.GET("/orders", handler.AdminListOrders)
	authorized.GET("/orders/invoice-titles", handler.AdminSearchInvoiceTitles)
	authorized.GET("/orders/:id", handler.AdminGetOrder)
	authorized.PATCH("/orders/:id", handler.AdminUpdateOrderStatus)
	authorized.PATCH("/orders/:id/invoice-status", handler.AdminUpdateOrderInvoiceStatus)
	authorized.PATCH("/orders/:id/invoice-info", handler.AdminUpdateOrderInvoiceInfo)
	authorized.PATCH("/orders/:id/invoice-reissue", handler.AdminUpdateOrderInvoiceReissue)
	authorized.POST("/orders/:id/invoice-file", handler.AdminUploadOrderInvoiceFile)
	authorized.GET("/orders/:id/invoice-file", handler.AdminDownloadOrderInvoiceFile)
	authorized.POST("/orders/:id/invoice-send-email", handler.AdminResendOrderInvoiceEmail)
	authorized.GET("/settings/invoice-lookup", handler.AdminGetInvoiceLookupConfig)
	authorized.PUT("/settings/invoice-lookup", handler.AdminUpdateInvoiceLookupConfig)
	authorized.POST("/settings/invoice-lookup/test", handler.AdminTestInvoiceLookup)
	authorized.POST("/orders/:id/direct-complete", handler.AdminCompleteDirect)
	authorized.POST("/orders/:id/direct-release", handler.AdminReleaseDirect)
	authorized.POST("/orders/:id/direct-reconcile", handler.AdminReconcileDirect)
	authorized.POST("/orders/:id/direct-confirm-upstream", handler.AdminConfirmDirectUpstream)
	authorized.GET("/order-delivery/:order_no", handler.AdminGetOrderDelivery)
	authorized.GET("/order-delivery/:order_no/fulfillment/download", handler.AdminDownloadOrderDeliveryFulfillment)
	authorized.GET("/order-delivery/:order_no/direct-status", handler.AdminGetOrderDeliveryDirectStatus)
	authorized.POST("/order-delivery/:order_no/direct-authorize", handler.AdminAuthorizeOrderDeliveryDirect)
	authorized.GET("/order-delivery/:order_no/hosted-recharge/status", handler.AdminGetOrderDeliveryHostedRechargeStatus)
	authorized.POST("/order-delivery/:order_no/hosted-recharge/entry", handler.AdminOpenOrderDeliveryHostedRechargeEntry)
	authorized.POST("/order-delivery/:order_no/hosted-recharge/submit", handler.AdminSubmitOrderDeliveryHostedRecharge)
}

// RegisterAdminRefundRoutes 注册后台退款只读路由。
func RegisterAdminRefundRoutes(authorized gin.IRoutes, handler *AdminRefundHandler) {
	if authorized == nil || handler == nil {
		panic("order admin refund routes: required dependency is nil")
	}
	authorized.GET("/order-refunds", handler.GetAdminOrderRefunds)
	authorized.GET("/order-refunds/:id", handler.GetAdminOrderRefund)
}

// RegisterAdminRefundWriteRoutes 注册后台退款写路由。
func RegisterAdminRefundWriteRoutes(authorized gin.IRoutes, handler *AdminRefundHandler) {
	if authorized == nil || handler == nil {
		panic("order admin refund write routes: required dependency is nil")
	}
	authorized.POST("/orders/:id/refund-to-wallet", handler.AdminRefundOrderToWallet)
	authorized.POST("/orders/:id/manual-refund", handler.AdminManualRefundOrder)
	authorized.POST("/orders/:id/direct-refund-to-wallet", handler.AdminRefundOrderToWalletDirect)
	authorized.POST("/orders/:id/direct-manual-refund", handler.AdminManualRefundOrderDirect)
	authorized.PATCH("/order-refunds/:id/payment-fee", handler.UpdateAdminOrderRefundPaymentFee)
}

// RegisterUserReadRoutes 注册前台用户订单只读路由。
func RegisterUserReadRoutes(user gin.IRoutes, handler *UserHandler) {
	if user == nil || handler == nil {
		panic("order user read routes: required dependency is nil")
	}
	user.GET("/orders", handler.ListOrders)
	user.GET("/orders/stats", handler.OrderStats)
	user.GET("/orders/invoice-titles", handler.SearchInvoiceTitles)
	user.GET("/orders/:order_no", handler.GetOrderByOrderNo)
	user.GET("/orders/:order_no/direct-status", handler.GetDirectStatus)
	user.GET("/orders/:order_no/hosted-recharge/status", handler.GetHostedRechargeStatus)
	user.GET("/orders/:order_no/fulfillment/download", handler.DownloadFulfillment)
	user.GET("/orders/:order_no/invoice-file", handler.DownloadInvoiceFile)
}

// RegisterUserPaymentChannelsRoute 注册前台用户订单可用支付渠道查询路由。
func RegisterUserPaymentChannelsRoute(user gin.IRoutes, handler *UserHandler) {
	if user == nil || handler == nil {
		panic("order user payment channels route: required dependency is nil")
	}
	user.POST("/order/payment-channels", handler.GetOrderPaymentChannels)
}

// RegisterUserCancelRoute 注册前台用户取消订单路由。
func RegisterUserCancelRoute(user gin.IRoutes, handler *UserHandler) {
	if user == nil || handler == nil {
		panic("order user cancel route: required dependency is nil")
	}
	user.POST("/orders/:order_no/cancel", handler.CancelOrder)
}

// RegisterUserDirectAuthorizationRoute registers the authenticated submission endpoint.
func RegisterUserDirectAuthorizationRoute(user gin.IRoutes, handler *UserHandler, limits ...gin.HandlerFunc) {
	user.POST("/orders/:order_no/direct-authorize", append(limits, handler.AuthorizeDirect)...)
	user.POST("/orders/:order_no/hosted-recharge/entry", append(limits, handler.OpenHostedRechargeEntry)...)
	user.POST("/orders/:order_no/hosted-recharge/submit", append(limits, handler.SubmitHostedRecharge)...)
}

// RegisterGuestReadRoutes 注册前台游客订单只读路由。
func RegisterGuestReadRoutes(guest gin.IRoutes, handler *GuestHandler) {
	if guest == nil || handler == nil {
		panic("order guest read routes: required dependency is nil")
	}
	guest.GET("/orders", handler.ListGuestOrders)
	guest.GET("/orders/invoice-titles", handler.SearchGuestInvoiceTitles)
	guest.GET("/orders/:order_no", handler.GetGuestOrderByOrderNo)
	guest.GET("/orders/:order_no/direct-status", handler.GetGuestDirectStatus)
	guest.GET("/orders/:order_no/hosted-recharge/status", handler.GetGuestHostedRechargeStatus)
	guest.GET("/orders/:order_no/fulfillment/download", handler.DownloadGuestFulfillment)
	guest.GET("/orders/:order_no/invoice-file", handler.DownloadGuestInvoiceFile)
}

// RegisterGuestDirectAuthorizationRoute registers the guest direct recharge submission endpoint.
func RegisterGuestDirectAuthorizationRoute(guest gin.IRoutes, handler *GuestHandler, limits ...gin.HandlerFunc) {
	guest.POST("/orders/:order_no/direct-authorize", append(limits, handler.AuthorizeGuestDirect)...)
	guest.POST("/orders/:order_no/hosted-recharge/entry", append(limits, handler.OpenGuestHostedRechargeEntry)...)
	guest.POST("/orders/:order_no/hosted-recharge/submit", append(limits, handler.SubmitGuestHostedRecharge)...)
}

// RegisterUserPreviewRoute 注册前台用户订单预览路由。
func RegisterUserPreviewRoute(user gin.IRoutes, handler *PreviewHandler) {
	if user == nil || handler == nil {
		panic("order user preview route: required dependency is nil")
	}
	user.POST("/orders/preview", handler.PreviewOrder)
}

// RegisterGuestPreviewRoute 注册前台游客订单预览路由。
func RegisterGuestPreviewRoute(guest gin.IRoutes, handler *PreviewHandler) {
	if guest == nil || handler == nil {
		panic("order guest preview route: required dependency is nil")
	}
	guest.POST("/orders/preview", handler.PreviewGuestOrder)
}

// RegisterUserCreateRoute 注册前台用户创建订单路由。
func RegisterUserCreateRoute(user gin.IRoutes, handler *CreateHandler) {
	if user == nil || handler == nil {
		panic("order user create route: required dependency is nil")
	}
	user.POST("/orders", handler.CreateOrder)
}

// RegisterUserCreateAndPayRoute 注册前台用户创建订单并发起支付路由。
func RegisterUserCreateAndPayRoute(user gin.IRoutes, handler *CreateHandler) {
	if user == nil || handler == nil {
		panic("order user create-and-pay route: required dependency is nil")
	}
	user.POST("/orders/create-and-pay", handler.CreateOrderAndPay)
}

// RegisterGuestCreateRoute 注册前台游客创建订单路由。
func RegisterGuestCreateRoute(guest gin.IRoutes, handler *CreateHandler) {
	if guest == nil || handler == nil {
		panic("order guest create route: required dependency is nil")
	}
	guest.POST("/orders", handler.CreateGuestOrder)
}

// RegisterGuestCreateAndPayRoute 注册前台游客创建订单并发起支付路由。
func RegisterGuestCreateAndPayRoute(guest gin.IRoutes, handler *CreateHandler) {
	if guest == nil || handler == nil {
		panic("order guest create-and-pay route: required dependency is nil")
	}
	guest.POST("/orders/create-and-pay", handler.CreateGuestOrderAndPay)
}

func refundError(c *gin.Context) {
	ginutil.RespondError(c, response.CodeBadRequest, "error.self_refund", nil)
}

func RegisterSelfRefundBuyer(user, write, guest, guestWrite gin.IRoutes, orders *orderapp.OrderService, s *refund.SelfService) {
	handler := func(isGuest bool) gin.HandlerFunc {
		return func(c *gin.Context) {
			no := c.Param("order_no")
			var order *d.Order
			var err error
			if isGuest {
				email, password, ok := ginutil.GetGuestCredentials(c)
				if ok {
					order, err = orders.GetOrderByGuestOrderNoForTenant(tenantFromRequest(c), no, email, password)
				}
			} else if uid, ok := ginutil.GetUserID(c); ok && uid != 0 {
				order, err = orders.GetOrderByUserOrderNoForTenant(tenantFromRequest(c), no, uid)
			}
			if err != nil || order == nil || isGuest != (order.UserID == 0) {
				ginutil.RespondError(c, response.CodeNotFound, "error.order_not_found", nil)
				return
			}
			var in *refund.BuyerInput
			if c.Request.Method == "POST" {
				in = &refund.BuyerInput{}
				if c.ShouldBindJSON(in) != nil {
					refundError(c)
					return
				}
			}
			view, err := s.Buyer(c.Request.Context(), order, in)
			if err != nil {
				if in == nil && (errors.Is(err, refund.ErrSelfRefund) || errors.Is(err, refund.ErrOrderStatusInvalid)) {
					response.Success(c, gin.H{"methods": []string{}})
					return
				}
				refundError(c)
				return
			}
			response.Success(c, view)
		}
	}
	const path = "/orders/:order_no/self-refund"
	user.GET(path, handler(false))
	write.POST(path, handler(false))
	guest.GET(path, handler(true))
	guestWrite.POST(path, handler(true))
}

func RegisterSelfRefundAdmin(g gin.IRoutes, s *refund.SelfService) {
	g.GET("/self-refunds", func(c *gin.Context) {
		page, size := ginutil.ParsePagination(c)
		rows, n, err := s.List(c.Query("status"), page, size)
		if err != nil {
			refundError(c)
			return
		}
		response.SuccessWithPage(c, rows, response.BuildPagination(page, size, n))
	})
	g.POST("/self-refunds/:id", func(c *gin.Context) {
		admin, ok := ginutil.GetAdminID(c)
		id, err := strconv.ParseUint(c.Param("id"), 10, 32)
		var in refund.Decision
		if !ok || err != nil || c.ShouldBindJSON(&in) != nil || s.Decide(c.Request.Context(), uint(id), admin, in) != nil {
			refundError(c)
			return
		}
		response.Success(c, true)
	})
	g.GET("/settings/self-refunds", func(c *gin.Context) {
		p, err := s.Policy()
		if err != nil {
			refundError(c)
			return
		}
		response.Success(c, p)
	})
	g.PUT("/settings/self-refunds", func(c *gin.Context) {
		var p d.RefundPolicy
		if c.ShouldBindJSON(&p) != nil || s.SavePolicy(p) != nil {
			refundError(c)
			return
		}
		response.Success(c, true)
	})
}
