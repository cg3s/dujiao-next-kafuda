package orderwiring

import (
	"context"
	"errors"
	"time"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	avanfinitydomain "github.com/dujiao-next/internal/modules/avanfinity/domain"
	groupbuyapp "github.com/dujiao-next/internal/modules/groupbuy/application"
	kafudaapp "github.com/dujiao-next/internal/modules/kafudagpt/application"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	kafudadomain "github.com/dujiao-next/internal/modules/kafudagpt/domain"
	orderrefund "github.com/dujiao-next/internal/modules/order/application/refund"
	"github.com/dujiao-next/internal/modules/order/application/reissue"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderqueue "github.com/dujiao-next/internal/modules/order/infrastructure/queueadapter"
	ordertransport "github.com/dujiao-next/internal/modules/order/transport/http"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	avanfinityworkflow "github.com/dujiao-next/internal/workflows/avanfinity/application"
	kafudaworkflow "github.com/dujiao-next/internal/workflows/kafudagpt/application"
)

// Handlers contains every order HTTP entrypoint required by the router.
type Handlers struct {
	Admin       *ordertransport.AdminHandler
	AdminRefund *ordertransport.AdminRefundHandler
	User        *ordertransport.UserHandler
	Guest       *ordertransport.GuestHandler
	Preview     *ordertransport.PreviewHandler
	Create      *ordertransport.CreateHandler
}

// New assembles order transports and their composition-boundary adapters.
func New(c *container.Container) Handlers {
	var refundWindowExpired func(*orderdomain.Order) (bool, error)
	if c.OrderRefundService != nil {
		refundWindowExpired = c.OrderRefundService.RefundWindowExpired
	}
	buyerPayments := orderUserPaymentChannelAdapter{payments: c.PaymentService, reviews: c.PaymentStore}
	if c.Quefa != nil {
		buyerPayments.quefa = c.Quefa.Orders
	}
	handlers := Handlers{
		Admin: ordertransport.NewAdminHandler(
			orderAdminQueryAdapter{orders: c.OrderService},
			orderAdminUserAdapter{users: c.UserStore},
			orderAdminCouponAdapter{coupons: c.CouponRepo},
			orderAdminPromotionAdapter{promotions: c.PromotionRepo},
			orderAdminPaymentAdapter{payments: c.PaymentStore},
			orderAdminPaymentChannelAdapter{channels: c.PaymentChannelStore},
			orderAdminAccountingAdapter{settings: c.SettingService},
			refundWindowExpired,
			newAdminDirectStatusReader(c),
			func(childID, attemptID, adminID uint, confirmed bool) error {
				if c.OrderStore == nil {
					return ordertransport.ErrOrderNotFound
				}
				if isAvanfinityChildOrder(c, childID) {
					return mapOrderTransportError(avanfinityworkflow.CompleteManualAndNotify(context.Background(), c.OrderStore, avanfinityRecords(c), orderqueue.NewDirectCompletion(c.QueueClient),
						c.SettingService, c.Config, childID, attemptID, adminID, confirmed, time.Now().UTC()))
				}
				return mapOrderTransportError(kafudaworkflow.CompleteManualAndNotify(context.Background(), c.OrderStore, kafudaRecords(c), orderqueue.NewDirectCompletion(c.QueueClient),
					c.SettingService, c.Config, childID, attemptID, adminID, confirmed, time.Now().UTC()))
			},
			func(childID, attemptID, adminID uint, confirmed bool) error {
				if c.OrderStore == nil {
					return ordertransport.ErrOrderNotFound
				}
				if isAvanfinityChildOrder(c, childID) {
					return mapOrderTransportError(avanfinityworkflow.ReleaseManual(c.OrderStore, childID, attemptID, adminID, confirmed, time.Now().UTC()))
				}
				return mapOrderTransportError(kafudaworkflow.ReleaseManual(c.OrderStore, childID, attemptID, adminID, confirmed, time.Now().UTC()))
			},
			func(ctx context.Context, childID, attemptID, adminID uint, upstreamID uint64) error {
				if c.OrderStore == nil || c.KafudaGPT == nil {
					return ordertransport.ErrOrderNotFound
				}
				gw := c.KafudaGPT.CurrentGateway(ctx)
				if gw == nil {
					return ordertransport.ErrOrderNotFound
				}
				completed, err := kafudaworkflow.ReconcileUnknownOrder(ctx, c.OrderStore, gw, childID, attemptID, upstreamID, c.KafudaGPT.PollInterval(c.Config.KafudaPollInterval()))
				if err != nil {
					return mapOrderTransportError(err)
				}
				logger.Infow("kafuda_unknown_order_reconciled", "child_order_id", childID, "attempt_id", attemptID, "admin_id", adminID)
				if completed {
					kafudaworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, c.KafudaGPT.Store, orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID)
				}
				return nil
			},
			func(childID, attemptID, adminID uint, confirmed bool) error {
				if c.OrderStore == nil {
					return ordertransport.ErrOrderNotFound
				}
				if isAvanfinityChildOrder(c, childID) {
					records := avanfinityRecords(c)
					if records == nil {
						return ordertransport.ErrOrderNotFound
					}
					return mapOrderTransportError(avanfinityworkflow.ConfirmUpstreamCompletionAndNotify(context.Background(), c.OrderStore, records,
						orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID, attemptID, adminID, confirmed, time.Now().UTC()))
				}
				records := kafudaRecords(c)
				if records == nil {
					return ordertransport.ErrOrderNotFound
				}
				return mapOrderTransportError(kafudaworkflow.ConfirmUpstreamCompletionAndNotify(context.Background(), c.OrderStore, records,
					orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID, attemptID, adminID, confirmed, time.Now().UTC()))
			},
		),
		AdminRefund: NewAdminRefundHandler(c),
		User: ordertransport.NewUserHandler(
			orderUserQueryAdapter{orders: c.OrderService},
			buyerPayments,
			orderUserRefundRecordAdapter{records: c.OrderStore},
			orderUserLookupAdapter{users: c.UserStore},
			newDirectStatusReader(c),
		),
		Guest: ordertransport.NewGuestHandler(
			orderGuestQueryAdapter{orders: c.OrderService},
			buyerPayments,
			orderUserRefundRecordAdapter{records: c.OrderStore},
		),
		Preview: ordertransport.NewPreviewHandler(
			orderPreviewAdapter{orders: c.OrderService},
		),
		Create: ordertransport.NewCreateHandler(
			orderCreateAdapter{orders: c.OrderService},
			orderUserPaymentChannelAdapter{payments: c.PaymentService},
			orderGuestCreateCaptchaAdapter{captcha: c.CaptchaService},
			orderPaymentCreatorAdapter{payments: c.PaymentService},
		),
	}
	handlers.Admin.SetAvanfinityReconcile(func(ctx context.Context, childID, attemptID, adminID uint, upstreamUUID string) error {
		if c.OrderStore == nil || c.Avanfinity == nil {
			return ordertransport.ErrOrderNotFound
		}
		gw := c.Avanfinity.CurrentGateway(ctx)
		if gw == nil {
			return ordertransport.ErrOrderNotFound
		}
		completed, err := avanfinityworkflow.ReconcileUnknownOrder(ctx, c.OrderStore, gw, childID, attemptID, upstreamUUID, c.Avanfinity.PollInterval(10*time.Second))
		if err != nil {
			return mapOrderTransportError(err)
		}
		logger.Infow("avanfinity_unknown_order_reconciled", "child_order_id", childID, "attempt_id", attemptID, "admin_id", adminID)
		if completed {
			avanfinityworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, c.Avanfinity.Store, orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID)
		}
		return nil
	})
	handlers.User.SetDirectAuthorizer(newDirectAuthorizer(c))
	handlers.Guest.SetDirectStatusReader(newGuestDirectStatusReader(c))
	handlers.Guest.SetDirectAuthorizer(newGuestDirectAuthorizer(c))

	adminAssist := ordertransport.AdminOrderDeliveryAssist{
		Payments:        buyerPayments,
		Refunds:         orderUserRefundRecordAdapter{records: c.OrderStore},
		Preview:         newAdminOrderAssistPreview(c),
		DirectStatus:    newAdminDeliveryDirectStatusReader(c),
		AuthorizeDirect: newAdminDirectAuthorizer(c),
	}
	if c.OrderService != nil {
		adminAssist.GetByOrderNo = c.OrderService.GetOrderForDeliveryAssist
	} else if c.OrderStore != nil {
		adminAssist.GetByOrderNo = c.OrderStore.GetByOrderNo
	}
	if c.OrderStore != nil {
		adminAssist.GetAnyByOrderNo = c.OrderStore.GetAnyByOrderNo
	}
	if c.Quefa != nil && c.Quefa.Orders != nil && c.OrderStore != nil {
		qOrders := c.Quefa.Orders
		oStore := c.OrderStore
		adminAssist.HostedRechargeStatus = func(ctx context.Context, orderNo string) (*quefacontract.BuyerStatus, error) {
			order, err := oStore.GetByOrderNo(orderNo)
			if err != nil || order == nil || !order.HasQuefaHosted() {
				return nil, err
			}
			return qOrders.GetBuyerStatusByParentOrder(ctx, order.ID)
		}
		adminAssist.HostedRechargeEntry = func(ctx context.Context, orderNo string) (*quefacontract.FulfillmentEntryResult, error) {
			order, err := oStore.GetByOrderNo(orderNo)
			if err != nil {
				return nil, err
			}
			if order == nil || !order.HasQuefaHosted() {
				return nil, ordertransport.ErrOrderNotFound
			}
			return qOrders.OpenFulfillmentEntry(ctx, order.ID)
		}
		adminAssist.HostedRechargeSubmit = func(ctx context.Context, orderNo string, input quefacontract.SubmitRedemptionInput) (*quefacontract.BuyerStatus, error) {
			order, err := oStore.GetByOrderNo(orderNo)
			if err != nil {
				return nil, err
			}
			if order == nil || !order.HasQuefaHosted() {
				return nil, ordertransport.ErrOrderNotFound
			}
			return qOrders.SubmitRedemption(ctx, order.ID, input)
		}
		// Never expose upstream hosted fulfillment URLs to storefront buyers or guests.
		handlers.User.SetHostedRecharge(
			func(ctx context.Context, orderNo string, userID uint) (*quefacontract.BuyerStatus, error) {
				order, err := oStore.GetByOrderNoAndUser(orderNo, userID)
				if err != nil || order == nil || !order.HasQuefaHosted() {
					return nil, err
				}
				return qOrders.GetBuyerStatusByParentOrder(ctx, order.ID)
			},
			nil,
		)
		handlers.User.SetHostedRechargeSubmitter(
			func(ctx context.Context, orderNo string, userID uint, input quefacontract.SubmitRedemptionInput) (*quefacontract.BuyerStatus, error) {
				order, err := oStore.GetByOrderNoAndUser(orderNo, userID)
				if err != nil {
					return nil, err
				}
				if order == nil || !order.HasQuefaHosted() {
					return nil, ordertransport.ErrOrderNotFound
				}
				return qOrders.SubmitRedemption(ctx, order.ID, input)
			},
		)
		handlers.Guest.SetHostedRecharge(
			func(ctx context.Context, orderNo, email, password string) (*quefacontract.BuyerStatus, error) {
				order, err := oStore.GetByOrderNoAndGuest(orderNo, email, password)
				if err != nil || order == nil || !order.HasQuefaHosted() {
					return nil, err
				}
				return qOrders.GetBuyerStatusByParentOrder(ctx, order.ID)
			},
			nil,
		)
		handlers.Guest.SetHostedRechargeSubmitter(
			func(ctx context.Context, orderNo, email, password string, input quefacontract.SubmitRedemptionInput) (*quefacontract.BuyerStatus, error) {
				order, err := oStore.GetByOrderNoAndGuest(orderNo, email, password)
				if err != nil {
					return nil, err
				}
				if order == nil || !order.HasQuefaHosted() {
					return nil, ordertransport.ErrGuestOrderNotFound
				}
				return qOrders.SubmitRedemption(ctx, order.ID, input)
			},
		)
	}
	handlers.Admin.SetDeliveryAssist(adminAssist)
	if c.GroupBuy != nil && c.GroupBuy.Store != nil {
		handlers.User.SetGroupBuyRoles(c.GroupBuy.Store)
		handlers.Admin.SetGroupBuyRoles(c.GroupBuy.Store)
	}
	if invoiceDelivery := newInvoiceDeliveryManagerFromContainer(c); invoiceDelivery != nil {
		handlers.Admin.SetInvoiceDelivery(invoiceDelivery)
		handlers.User.SetInvoiceFileReader(invoiceDelivery.ReadInvoiceFileByOrder)
		handlers.Guest.SetInvoiceFileReader(invoiceDelivery.ReadInvoiceFileByOrder)
	}
	if invoiceLookup := newInvoiceLookupManagerFromContainer(c); invoiceLookup != nil {
		handlers.Admin.SetInvoiceLookup(invoiceLookup)
		handlers.User.SetInvoiceTitleSearcher(invoiceLookup.SearchForUser)
		handlers.Guest.SetInvoiceTitleSearcher(invoiceLookup.SearchForGuest)
	}
	return handlers
}

func newAdminOrderAssistPreview(c *container.Container) func(context.Context, *orderdomain.Order, string, string) *ordertransport.AdminOrderAssistPreview {
	return func(ctx context.Context, order *orderdomain.Order, clientIP, scheme string) *ordertransport.AdminOrderAssistPreview {
		if order == nil || order.ParentID != nil || order.ResellerID != nil || order.DeletedAt != nil {
			return nil
		}
		out := &ordertransport.AdminOrderAssistPreview{}
		if c.GroupBuy != nil && c.GroupBuy.Handler != nil && order.UserID > 0 {
			if res, err := c.GroupBuy.Handler.Service.Execute(groupbuyapp.Command{
				Op:       "eligibility",
				User:     order.UserID,
				ReadOnly: true,
				Query:    map[string]string{"order_no": order.OrderNo},
			}, nil, false); err == nil {
				out.GroupBuy = res.Body
			}
		}
		if c.Reviews != nil && (order.Status == constants.OrderStatusCompleted || order.Status == constants.OrderStatusDelivered) {
			if view, err := c.Reviews.PreviewOrder(order); err == nil {
				out.Reviews = view
			}
		}
		if c.Lottery != nil && c.Lottery.Service != nil && order.UserID > 0 &&
			(order.Status == constants.OrderStatusCompleted || order.Status == constants.OrderStatusDelivered) {
			if entry, err := c.Lottery.Service.GetEntry(order.UserID, order.OrderNo); err == nil && entry != nil && entry.ShowEntry {
				if entry.OrderChances > 0 && entry.RemainingChances > 0 {
					out.LotteryChances = min(entry.OrderChances, entry.RemainingChances)
				}
			}
		}
		if c.Tickets != nil {
			if list, err := c.Tickets.PreviewOrder(order); err == nil {
				out.Tickets = list
			}
		}
		if c.SelfRefunds != nil {
			switch order.Status {
			case constants.OrderStatusPaid, constants.OrderStatusFulfilling, constants.OrderStatusRefundPending, constants.OrderStatusRefunded:
				if view, err := c.SelfRefunds.Buyer(ctx, order, nil); err == nil {
					out.SelfRefund = view
				} else if errors.Is(err, orderrefund.ErrSelfRefund) || errors.Is(err, orderrefund.ErrOrderStatusInvalid) {
					out.SelfRefund = map[string]any{"methods": []string{}}
				}
			}
		}
		if c.InvoiceReissues != nil && order.PaidAt != nil && !order.InvoiceRequested {
			quotes := map[string]reissue.ReissueView{}
			if v, err := c.InvoiceReissues.PreviewForOrder(ctx, order, clientIP, scheme, constants.OrderInvoiceTypeNormal); err == nil {
				quotes[constants.OrderInvoiceTypeNormal] = v
			}
			if v, err := c.InvoiceReissues.PreviewForOrder(ctx, order, clientIP, scheme, constants.OrderInvoiceTypeSpecial); err == nil {
				quotes[constants.OrderInvoiceTypeSpecial] = v
			}
			if len(quotes) > 0 {
				out.InvoiceReissue = quotes
			}
		}
		return out
	}
}

func mapDirectAuthorizationError(err error) error {
	switch {
	case errors.Is(err, kafudacontract.ErrCheckSessionInvalid), errors.Is(err, avanfinitycontract.ErrSessionInvalid):
		return ordertransport.ErrDirectSessionInvalid
	case errors.Is(err, kafudaworkflow.ErrBuyerCheckRetry), errors.Is(err, kafudaapp.ErrQuoteExpired),
		errors.Is(err, avanfinityworkflow.ErrBuyerCheckRetry), errors.Is(err, avanfinitycontract.ErrQuoteExpired):
		return ordertransport.ErrDirectRetry
	case errors.Is(err, kafudadomain.ErrNotFound), errors.Is(err, avanfinitydomain.ErrDirectNotFound):
		return ordertransport.ErrOrderNotFound
	case errors.Is(err, kafudadomain.ErrInvalidTransition), errors.Is(err, avanfinitydomain.ErrDirectInvalidTransition):
		return ordertransport.ErrOrderStatusInvalid
	case err == kafudaapp.ErrQuotePolicy, err == kafudaapp.ErrQuoteUnavailable, err == kafudaapp.ErrQuoteRegionLocked,
		err == kafudacontract.ErrMerchantBalanceInsufficient,
		errors.Is(err, avanfinitycontract.ErrQuotePolicy), errors.Is(err, avanfinitycontract.ErrQuoteUnavailable),
		errors.Is(err, avanfinitycontract.ErrQuoteRegionLocked), errors.Is(err, avanfinitycontract.ErrBalanceInsufficient),
		errors.Is(err, avanfinitycontract.ErrCostLimitExceeded):
		return nil
	default:
		return mapOrderTransportError(err)
	}
}

func isAvanfinityChildOrder(c *container.Container, childID uint) bool {
	if c == nil || c.OrderStore == nil || childID == 0 {
		return false
	}
	child, err := c.OrderStore.GetByID(childID)
	if err != nil || child == nil || len(child.Items) != 1 {
		return false
	}
	return child.Items[0].FulfillmentType == constants.FulfillmentTypeAvanfinity
}

func orderDirectFulfillmentType(order *orderdomain.Order) string {
	if order == nil || len(order.Children) != 1 || len(order.Children[0].Items) != 1 {
		return ""
	}
	return order.Children[0].Items[0].FulfillmentType
}

func newDirectAuthorizer(c *container.Container) ordertransport.DirectAuthorizer {
	hasKafuda := c.KafudaGPT != nil && c.KafudaGPT.Records != nil && c.KafudaGPT.Store != nil
	hasAvanfinity := c.Avanfinity != nil && c.Avanfinity.Records != nil && c.Avanfinity.Store != nil
	if c.OrderStore == nil || (!hasKafuda && !hasAvanfinity) {
		return nil
	}
	return func(ctx context.Context, orderNo string, userID uint, session string) error {
		order, err := c.OrderStore.GetByOrderNoAndUser(orderNo, userID)
		if err != nil {
			return mapOrderTransportError(err)
		}
		if order == nil || order.HasOrbitCardDirect() {
			return ordertransport.ErrOrderNotFound
		}
		if orderDirectFulfillmentType(order) == constants.FulfillmentTypeAvanfinity {
			if !hasAvanfinity {
				return ordertransport.ErrOrderNotFound
			}
			gw := c.Avanfinity.CurrentGateway(ctx)
			if gw == nil {
				return ordertransport.ErrDirectRetry
			}
			childID, completed, err := avanfinityworkflow.SubmitBuyerSession(ctx, c.OrderStore, c.Avanfinity.Records, gw,
				orderNo, userID, session, c.Avanfinity.PollInterval(10*time.Second))
			if completed {
				avanfinityworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, c.Avanfinity.Store, orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID)
			}
			return mapDirectAuthorizationError(err)
		}
		if !hasKafuda {
			return ordertransport.ErrOrderNotFound
		}
		gw := c.KafudaGPT.CurrentGateway(ctx)
		if gw == nil {
			return ordertransport.ErrDirectRetry
		}
		childID, completed, err := kafudaworkflow.SubmitBuyerSession(ctx, c.OrderStore, c.KafudaGPT.Records, gw,
			orderNo, userID, session, c.KafudaGPT.PollInterval(c.Config.KafudaPollInterval()))
		if completed {
			kafudaworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, c.KafudaGPT.Store, orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID)
		}
		return mapDirectAuthorizationError(err)
	}
}

func newGuestDirectAuthorizer(c *container.Container) ordertransport.GuestDirectAuthorizer {
	hasKafuda := c.KafudaGPT != nil && c.KafudaGPT.Records != nil && c.KafudaGPT.Store != nil
	hasAvanfinity := c.Avanfinity != nil && c.Avanfinity.Records != nil && c.Avanfinity.Store != nil
	if c.OrderStore == nil || (!hasKafuda && !hasAvanfinity) {
		return nil
	}
	return func(ctx context.Context, orderNo, email, password, session string) error {
		order, err := c.OrderStore.GetByOrderNoAndGuest(orderNo, email, password)
		if err != nil {
			return mapOrderTransportError(err)
		}
		if order == nil || order.HasOrbitCardDirect() {
			return ordertransport.ErrOrderNotFound
		}
		if orderDirectFulfillmentType(order) == constants.FulfillmentTypeAvanfinity {
			if !hasAvanfinity {
				return ordertransport.ErrOrderNotFound
			}
			gw := c.Avanfinity.CurrentGateway(ctx)
			if gw == nil {
				return ordertransport.ErrDirectRetry
			}
			childID, completed, err := avanfinityworkflow.SubmitGuestSession(ctx, c.OrderStore, c.Avanfinity.Records, gw,
				orderNo, email, password, session, c.Avanfinity.PollInterval(10*time.Second))
			if completed {
				avanfinityworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, c.Avanfinity.Store, orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID)
			}
			return mapDirectAuthorizationError(err)
		}
		if !hasKafuda {
			return ordertransport.ErrOrderNotFound
		}
		gw := c.KafudaGPT.CurrentGateway(ctx)
		if gw == nil {
			return ordertransport.ErrDirectRetry
		}
		childID, completed, err := kafudaworkflow.SubmitGuestSession(ctx, c.OrderStore, c.KafudaGPT.Records, gw,
			orderNo, email, password, session, c.KafudaGPT.PollInterval(c.Config.KafudaPollInterval()))
		if completed {
			kafudaworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, c.KafudaGPT.Store, orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID)
		}
		return mapDirectAuthorizationError(err)
	}
}

func newAdminDirectAuthorizer(c *container.Container) func(context.Context, string, string) error {
	hasKafuda := c.KafudaGPT != nil && c.KafudaGPT.Records != nil && c.KafudaGPT.Store != nil
	hasAvanfinity := c.Avanfinity != nil && c.Avanfinity.Records != nil && c.Avanfinity.Store != nil
	if c.OrderStore == nil || (!hasKafuda && !hasAvanfinity) {
		return nil
	}
	return func(ctx context.Context, orderNo, session string) error {
		order, err := c.OrderStore.GetByOrderNo(orderNo)
		if err != nil {
			return mapOrderTransportError(err)
		}
		if order == nil || order.HasOrbitCardDirect() {
			return ordertransport.ErrOrderNotFound
		}
		if orderDirectFulfillmentType(order) == constants.FulfillmentTypeAvanfinity {
			if !hasAvanfinity {
				return ordertransport.ErrOrderNotFound
			}
			gw := c.Avanfinity.CurrentGateway(ctx)
			if gw == nil {
				return ordertransport.ErrDirectRetry
			}
			childID, completed, err := avanfinityworkflow.SubmitAdminSession(ctx, c.OrderStore, c.Avanfinity.Records, gw,
				orderNo, session, c.Avanfinity.PollInterval(10*time.Second))
			if completed {
				avanfinityworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, c.Avanfinity.Store, orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID)
			}
			return mapDirectAuthorizationError(err)
		}
		if !hasKafuda {
			return ordertransport.ErrOrderNotFound
		}
		gw := c.KafudaGPT.CurrentGateway(ctx)
		if gw == nil {
			return ordertransport.ErrDirectRetry
		}
		childID, completed, err := kafudaworkflow.SubmitAdminSession(ctx, c.OrderStore, c.KafudaGPT.Records, gw,
			orderNo, session, c.KafudaGPT.PollInterval(c.Config.KafudaPollInterval()))
		if completed {
			kafudaworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, c.KafudaGPT.Store, orderqueue.NewDirectCompletion(c.QueueClient), c.SettingService, c.Config, childID)
		}
		return mapDirectAuthorizationError(err)
	}
}

func kafudaRecords(c *container.Container) kafudacontract.Store {
	if c.KafudaGPT == nil {
		return nil
	}
	return c.KafudaGPT.Store
}

func avanfinityRecords(c *container.Container) avanfinitycontract.DirectStore {
	if c.Avanfinity == nil {
		return nil
	}
	return c.Avanfinity.Store
}

// NewAdminRefundHandler exposes the focused refund composition for integration
// tests and command surfaces that do not need the complete order handler set.
func NewAdminRefundHandler(c *container.Container) *ordertransport.AdminRefundHandler {
	refunds := orderAdminRefundAdapter{refunds: c.OrderRefundService}
	return ordertransport.NewAdminRefundHandler(
		refunds,
		refunds,
		orderAdminWalletRefundAdapter{refunds: c.OrderRefundService},
		orderAdminOrderLookupAdapter{orders: c.OrderStore},
		orderAdminStatusEmailAdapter{queue: c.QueueClient},
	)
}
