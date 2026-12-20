package container

// wireServiceDependencies 收口构造后才能建立的双向或延迟依赖。
func (c *Container) wireServiceDependencies() {
	c.UserAuthService.SetMemberLevelService(c.MemberLevelService)
	c.UserAuthService.SetVerifiedGuestOrderClaimer(c.OrderService)
	if c.Points != nil && c.Points.Service != nil {
		c.UserAuthService.SetVerifiedUserRewarder(c.Points.Service)
	}
	c.OrderRefundService.SetResellerAccounting(c.ResellerAccountingLedger)
	c.PaymentService.SetMemberLevelService(c.MemberLevelService)
	c.PaymentService.SetProcurementService(c.ProcurementOrderService)
	c.PaymentService.SetDownstreamCallbackService(c.DownstreamCallbackService)
	c.FulfillmentService.SetDownstreamCallbackService(c.DownstreamCallbackService)
	if c.Lottery != nil && c.Lottery.Service != nil {
		c.OrderRefundService.SetLotteryRefundHook(c.Lottery.Service)
	}
}
