package application

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"

	groupbuy "github.com/dujiao-next/internal/modules/groupbuy/contract"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	quefa "github.com/dujiao-next/internal/modules/quefa/contract"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
)

func (s *PaymentService) SetGroupBuy(checkout groupbuy.Checkout) { s.groupBuy = checkout }

// FrozenPayment reads existing payment constraints without creating an attempt.
// The latest-payment endpoint and the order page must not re-expose an obsolete QR code.
func (s *PaymentService) FrozenPayment(order *orderdomain.Order) *groupbuy.Frozen {
	if order == nil || !order.GroupBuy {
		return nil
	}
	blocked := &groupbuy.Frozen{Verifying: true}
	if s.groupBuy == nil {
		return blocked
	}
	frozen, err := s.groupBuy.Frozen(nil, order.ID)
	if err != nil || frozen == nil {
		return blocked
	}
	if frozen.PaymentID == 0 || order.Status != constants.OrderStatusPendingPayment {
		return frozen
	}
	p, err := s.paymentRepo.GetLatestPendingByOrderChannel(order.ID, frozen.ChannelID, time.Now())
	if err != nil || !matchingFrozenPayment(order, frozen, p) {
		frozen.Verifying = true
		return frozen
	}
	channel, err := s.channelRepo.GetByID(frozen.ChannelID)
	if err != nil || channel == nil || !channel.IsActive || channel.ProviderType != p.ProviderType ||
		channel.ChannelType != p.ChannelType || validateOrderChannelEligibility(*channel, order) != nil ||
		validatePaymentAmountForChannel(frozen.Online.Decimal, channel) != nil ||
		(frozen.Mode == "platform_collect") != (p.ProviderType == constants.PaymentProviderQuefa) {
		frozen.Verifying = true
	}
	if frozen.Mode == "platform_collect" && !frozen.Verifying {
		if !channel.FeeRate.IsZero() || !channel.FixedFee.IsZero() || s.paymentRepo.WithinTransaction(func(tx paymentcontract.Transaction) error {
			record, err := tx.Quefa().GetOrderByParentOrderID(order.ID)
			if err != nil || !quefa.CanReusePayment(record, frozen.Online, time.Now()) {
				return groupbuy.ErrVerifying
			}
			return nil
		}) != nil {
			frozen.Verifying = true
		}
	}
	return frozen
}

func matchingFrozenPayment(o *orderdomain.Order, f *groupbuy.Frozen, p *paymentdomain.Payment) bool {
	return p != nil && p.ID == f.PaymentID && p.OrderID == o.ID && p.ChannelID == f.ChannelID &&
		p.Status == constants.PaymentStatusPending && hasProviderResult(p) &&
		(p.ExpiredAt == nil || p.ExpiredAt.After(time.Now())) &&
		p.FeeAmount.Equal(f.Fee.Decimal) && o.WalletPaidAmount.Equal(f.Wallet.Decimal) &&
		o.OnlinePaidAmount.Equal(f.Online.Decimal) && o.TotalAmount.Equal(f.Online.Add(f.Wallet.Decimal)) &&
		paymentCoveredOrderAmount(p, p.Amount.Decimal).Equal(f.Online.Decimal)
}

// CapturePaymentInput 捕获支付输入。
type CapturePaymentInput struct {
	PaymentID uint
	Context   context.Context
	// Set only by the order-authorized invoice status path.
	invoiceReissueNo string
}

func (s *PaymentService) CapturePayment(input CapturePaymentInput) (*paymentdomain.Payment, error) {
	if input.PaymentID == 0 {
		return nil, ErrPaymentInvalid
	}
	payment, err := s.paymentRepo.GetByID(input.PaymentID)
	if err != nil {
		return nil, ErrPaymentUpdateFailed
	}
	if payment == nil || payment.InvoiceReissueNo != input.invoiceReissueNo {
		return nil, ErrPaymentNotFound
	}
	if payment.Status == constants.PaymentStatusSuccess {
		return payment, nil
	}

	channel, err := s.channelRepo.GetByID(payment.ChannelID)
	if err != nil {
		return nil, ErrPaymentUpdateFailed
	}
	if channel == nil {
		return nil, ErrPaymentChannelNotFound
	}
	if payment.InvoiceReissueNo != "" && (channel.ProviderType != payment.ProviderType || channel.ChannelType != payment.ChannelType) {
		return nil, ErrPaymentChannelConfigInvalid
	}

	providerType := strings.ToLower(strings.TrimSpace(channel.ProviderType))
	if providerType != constants.PaymentProviderOfficial {
		return nil, ErrPaymentProviderNotSupported
	}
	if strings.TrimSpace(payment.ProviderRef) == "" {
		return nil, ErrPaymentInvalid
	}

	// 统一通过 Registry 路由。Registry.Lookup 会返回 channel 对应的 adapter,
	// 如果 adapter 不实现 Capturer,type assertion 失败,返回 ErrPaymentProviderNotSupported。
	// 因此无需在此显式检查 channel 是否支持 capture。
	return s.captureViaRegistry(input, payment, channel)
}

// captureViaRegistry 通过 PaymentProviderRegistry 路由调用 QueryPayment。
// stripe + paypal + wechat 实现了 paymentcontract.GatewayCapturer 接口,其它 channel
// (alipay / epay / epusdt / bepusdt / tokenpay / okpay) 仅实现 webhook 回调,
// type assertion 失败时返回 ErrPaymentProviderNotSupported。
func (s *PaymentService) captureViaRegistry(input CapturePaymentInput, payment *paymentdomain.Payment, channel *paymentdomain.PaymentChannel) (*paymentdomain.Payment, error) {
	logger.Infow("payment_capture_via_registry",
		"payment_id", payment.ID,
		"provider_type", channel.ProviderType,
		"channel_type", channel.ChannelType,
	)
	if s.paymentProviderRegistry == nil {
		return nil, ErrPaymentProviderNotSupported
	}
	p, ok := s.paymentProviderRegistry.Lookup(channel.ProviderType, channel.ChannelType)
	if !ok {
		return nil, ErrPaymentProviderNotSupported
	}
	capturer, ok := p.(paymentcontract.GatewayCapturer)
	if !ok {
		logger.Warnw("payment_provider_capture_not_implemented",
			"provider_type", channel.ProviderType,
			"channel_type", channel.ChannelType,
		)
		return nil, ErrPaymentProviderNotSupported
	}

	// 第二参数是 interactionMode,不是 channelType。stripe/wechat adapter
	// 会拒绝任何非法 mode,传 channelType 会导致  一律 ErrConfigInvalid。
	if err := capturer.ValidateConfig(channel.ConfigJSON, channel.InteractionMode); err != nil {
		return nil, mapProviderErrorToService(err)
	}

	ctx, cancel := detachOutboundRequestContext(input.Context)
	defer cancel()

	queryResult, err := capturer.QueryPayment(ctx, channel.ConfigJSON, payment.ProviderRef)
	if err != nil {
		return nil, mapProviderErrorToService(err)
	}

	payload := jsonmap.JSON{}
	if queryResult.Payload != nil {
		payload = queryResult.Payload
	}
	status := strings.TrimSpace(queryResult.Status)
	if status == "" {
		status = constants.PaymentStatusPending
	}

	callbackInput := PaymentCallbackInput{
		PaymentID:   payment.ID,
		ChannelID:   channel.ID,
		Status:      status,
		ProviderRef: pickFirstNonEmpty(queryResult.ProviderRef, payment.ProviderRef),
		Amount:      queryResult.Amount,
		Currency:    strings.ToUpper(strings.TrimSpace(queryResult.Currency)),
		PaidAt:      queryResult.PaidAt,
		Payload:     payload,
	}
	return s.HandleCallback(callbackInput)
}

// mapProviderErrorToService 把 provider.ErrXxx 转换为 service 层的 ErrPaymentXxx。
func mapProviderErrorToService(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, paymentcontract.ErrGatewayConfigInvalid):
		return fmt.Errorf("%w: %v", ErrPaymentChannelConfigInvalid, err)
	case errors.Is(err, paymentcontract.ErrGatewayRequestFailed), errors.Is(err, paymentcontract.ErrGatewayAuthFailed):
		return fmt.Errorf("%w: %v", ErrPaymentGatewayRequestFailed, err)
	case errors.Is(err, paymentcontract.ErrGatewayResponseInvalid), errors.Is(err, paymentcontract.ErrGatewaySignatureInvalid):
		return fmt.Errorf("%w: %v", ErrPaymentGatewayResponseInvalid, err)
	case errors.Is(err, paymentcontract.ErrGatewayUnsupportedChannel), errors.Is(err, paymentcontract.ErrGatewayProviderNotFound):
		return ErrPaymentProviderNotSupported
	default:
		return fmt.Errorf("%w: %v", ErrPaymentGatewayRequestFailed, err)
	}
}

// ManualConfirmPaymentInput 后台人工确认支付输入。
type ManualConfirmPaymentInput struct {
	OrderID     uint
	PaymentID   uint // 必填：明确要确认的那一条支付记录
	AdminID     uint
	ProviderRef string // 第三方支付流水号 / 链上交易 Hash（可选）
	Remark      string
}

// ManualConfirmPayment 管理员在支付渠道侧核实到账后，手动把订单恢复为已支付并继续履约。
//
// 它复用支付回调的事务路径（金额/币种校验、库存消耗、分销利润入账），
// 提交后同样触发自动发货、邮件、通知、采购等后续流程，不是简单改订单状态。
// 订单已被超时取消时，会在同一事务内重开订单并重新占用自动发货卡密，库存不足则整体回滚。
func (s *PaymentService) ManualConfirmPayment(input ManualConfirmPaymentInput) (*paymentdomain.Payment, error) {
	if input.OrderID == 0 || input.AdminID == 0 || input.PaymentID == 0 {
		return nil, ErrPaymentInvalid
	}
	order, err := s.orderRepo.GetByID(input.OrderID)
	if err != nil {
		return nil, orderapp.ErrOrderFetchFailed
	}
	if order == nil {
		return nil, orderapp.ErrOrderNotFound
	}
	if order.ParentID != nil || order.PaidAt != nil ||
		(order.Status != constants.OrderStatusPendingPayment && order.Status != constants.OrderStatusCanceled) {
		return nil, orderapp.ErrOrderStatusInvalid
	}

	payment, err := s.loadManualConfirmPayment(order.ID, input.PaymentID)
	if err != nil {
		return nil, err
	}

	ref := strings.TrimSpace(input.ProviderRef)
	callbackRef := ""
	if strings.TrimSpace(payment.ProviderRef) == "" {
		callbackRef = ref
	}
	now := time.Now()
	return s.HandleCallback(PaymentCallbackInput{
		PaymentID:   payment.ID,
		OrderNo:     order.OrderNo,
		ChannelID:   payment.ChannelID,
		Status:      constants.PaymentStatusSuccess,
		ProviderRef: callbackRef,
		Amount:      payment.Amount,
		Currency:    payment.Currency,
		Payload: jsonmap.JSON{
			"manual_confirm": jsonmap.JSON{
				"admin_id":                input.AdminID,
				"remark":                  strings.TrimSpace(input.Remark),
				"provider_ref":            ref,
				"previous_order_status":   order.Status,
				"previous_payment_status": payment.Status,
				"confirmed_at":            now.Format(time.RFC3339),
			},
		},
		manualConfirm: true,
	})
}

// loadManualConfirmPayment 取出管理员明确指定要确认的支付记录：必须属于该订单。
// 异常码为 underpaid_payment_succeeded 的记录，款项已转入用户余额，不能再拿来履约，否则会重复给付。
func (s *PaymentService) loadManualConfirmPayment(orderID, paymentID uint) (*paymentdomain.Payment, error) {
	payment, err := s.paymentRepo.GetByID(paymentID)
	if err != nil {
		return nil, ErrPaymentUpdateFailed
	}
	if payment == nil {
		return nil, ErrPaymentNotFound
	}
	if payment.OrderID != orderID {
		return nil, ErrPaymentInvalid
	}
	if payment.ExceptionCode == constants.PaymentExceptionUnderpaidSucceeded {
		return nil, ErrPaymentUnderpaidCredited
	}
	return payment, nil
}

// GetWalletRechargeDetail 根据充值单 ID 查询充值单及其关联的支付记录。
// 充值单不存在时返回 ErrRechargeNotFound；关联支付查询失败时保留充值单并返回错误。
func (s *PaymentService) GetWalletRechargeDetail(id uint) (*walletdomain.RechargeOrder, *paymentdomain.Payment, error) {
	recharge, err := s.walletRepo.GetRechargeOrderByID(id)
	if err != nil {
		return nil, nil, ErrPaymentUpdateFailed
	}
	if recharge == nil {
		return nil, nil, walletcontract.ErrRechargeNotFound
	}
	payment, err := s.GetPayment(recharge.PaymentID)
	return recharge, payment, err
}

// ManualConfirmWalletRechargeInput 管理端人工确认充值支付的输入。
type ManualConfirmWalletRechargeInput struct {
	RechargeID  uint
	PaymentID   uint
	AdminID     uint
	ProviderRef string
	Remark      string
}

// ManualConfirmWalletRecharge 在管理员核实渠道到账后，人工确认充值支付并将充值金额计入用户钱包。
func (s *PaymentService) ManualConfirmWalletRecharge(input ManualConfirmWalletRechargeInput) (*paymentdomain.Payment, error) {
	if input.RechargeID == 0 || input.AdminID == 0 || input.PaymentID == 0 {
		return nil, ErrPaymentInvalid
	}
	recharge, payment, err := s.GetWalletRechargeDetail(input.RechargeID)
	if err != nil {
		return nil, err
	}
	if payment == nil || payment.OrderID != 0 || payment.InvoiceReissueNo != "" || payment.ID != input.PaymentID {
		return nil, ErrPaymentInvalid
	}
	ref := strings.TrimSpace(input.ProviderRef)
	callbackRef := ""
	if strings.TrimSpace(payment.ProviderRef) == "" {
		callbackRef = ref
	}
	return s.HandleCallback(PaymentCallbackInput{
		PaymentID: payment.ID, ChannelID: payment.ChannelID, OrderNo: recharge.RechargeNo,
		ProviderRef: callbackRef, Status: constants.PaymentStatusSuccess, Amount: payment.Amount, Currency: payment.Currency,
		Payload:       jsonmap.JSON{"manual_confirm": jsonmap.JSON{"admin_id": input.AdminID, "remark": strings.TrimSpace(input.Remark), "provider_ref": ref, "confirmed_at": time.Now().Format(time.RFC3339)}},
		manualConfirm: true,
	})
}

// GetWalletRechargeRefundFeeSnapshot 查询充值退款可冲回的商家承担渠道手续费快照。
// 仅返回与充值单币种一致、无支付异常的成功在线支付；客户承担的手续费不属于商家成本。
func (s *PaymentService) GetWalletRechargeRefundFeeSnapshot(id uint) (walletcontract.RechargeRefundFeeSnapshot, error) {
	recharge, payment, err := s.GetWalletRechargeDetail(id)
	if err != nil {
		return walletcontract.RechargeRefundFeeSnapshot{}, err
	}
	if payment != nil && payment.Status == constants.PaymentStatusSuccess &&
		payment.ProviderType != constants.PaymentProviderWallet && payment.FeePolicy == constants.PaymentFeePolicyMerchantAbsorbed &&
		strings.TrimSpace(payment.ExceptionCode) == "" && strings.EqualFold(payment.Currency, recharge.Currency) {
		return walletcontract.RechargeRefundFeeSnapshot{PaymentAmount: payment.Amount, PaymentFee: payment.FeeAmount}, nil
	}
	return walletcontract.RechargeRefundFeeSnapshot{}, nil
}

// The original paid order is never a target of this collection. Only its
// customer snapshot is needed by the eligibility and gateway adapters.
func invoiceReissueGatewayOrder(input paymentcontract.InvoiceReissueInput) *orderdomain.Order {
	return &orderdomain.Order{
		OrderNo: input.RequestNo, UserID: input.UserID, GuestEmail: input.GuestEmail, MemberLevelID: input.MemberLevelID,
	}
}

var _ paymentcontract.InvoiceReissueGateway = (*PaymentService)(nil)

func (s *PaymentService) SetInvoiceReissuePayments(port ordercontract.InvoiceReissuePayments) {
	s.invoiceReissues = port
}

// Resolve settings and current membership outside the write transaction.
func (s *PaymentService) invoicePaymentRules(in *paymentcontract.InvoiceReissueInput) (bool, error) {
	if !in.Amount.IsPositive() || !in.Amount.Equal(in.Amount.Round(2)) {
		return false, ErrPaymentInvalid
	}
	in.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
	if s.settingService != nil && s.settingService.GetWalletOnlyPayment() {
		return false, ErrPaymentChannelNotAllowedForProduct
	}
	in.MemberLevelID = nil
	if in.UserID != 0 {
		if s.userRepo == nil {
			return false, ErrPaymentInvalid
		}
		user, err := s.userRepo.GetByID(in.UserID)
		if err != nil || user == nil || user.ID != in.UserID {
			return false, ErrPaymentInvalid
		}
		in.MemberLevelID = &user.MemberLevelID
	}
	return s.settingService != nil && s.settingService.GetPaymentFeeConfig().CustomerFeeEnabled, nil
}

// Run the same eligibility checks and fee calculation for preview and creation.
func (s *PaymentService) invoicePaymentQuote(in paymentcontract.InvoiceReissueInput, ch *paymentdomain.PaymentChannel, customerFee bool) (*paymentdomain.Payment, error) {
	if ch == nil || ch.ID == 0 {
		return nil, ErrPaymentChannelNotFound
	}
	if !ch.IsActive || ch.DeletedAt != nil {
		return nil, ErrPaymentChannelInactive
	}
	provider := strings.ToLower(strings.TrimSpace(ch.ProviderType))
	if provider == constants.PaymentProviderWallet || provider == constants.PaymentProviderQuefa ||
		(in.AllowedChannelIDs != nil && !slices.Contains(in.AllowedChannelIDs, ch.ID)) {
		return nil, ErrPaymentChannelNotAllowedForProduct
	}
	if err := validateOrderChannelEligibility(*ch, invoiceReissueGatewayOrder(in)); err != nil {
		return nil, err
	}
	if err := validatePaymentAmountForChannel(in.Amount.Decimal, ch); err != nil {
		return nil, err
	}
	if err := validatePaymentCurrencyForChannel(in.Currency, ch); err != nil {
		return nil, err
	}
	if s.paymentProviderRegistry == nil {
		return nil, ErrPaymentProviderNotSupported
	}
	if _, ok := s.paymentProviderRegistry.Lookup(ch.ProviderType, ch.ChannelType); !ok {
		return nil, ErrPaymentProviderNotSupported
	}
	rate, fixed := ch.FeeRate.Round(2), ch.FixedFee.Round(2)
	if rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(100)) || fixed.IsNegative() || fixed.GreaterThanOrEqual(decimal.NewFromInt(10000)) {
		return nil, ErrPaymentChannelConfigInvalid
	}
	total, fee, policy := calculatePaymentAmounts(in.Amount.Decimal, rate, fixed, customerFee)
	return &paymentdomain.Payment{
		InvoiceReissueNo: in.RequestNo, InvoiceReissueIP: strings.TrimSpace(in.ClientIP),
		ChannelID: ch.ID, ProviderType: ch.ProviderType, ChannelType: ch.ChannelType,
		InteractionMode: ch.InteractionMode, Currency: in.Currency, Amount: money.FromDecimal(total),
		FeeRate: money.FromDecimal(rate), FixedFee: money.FromDecimal(fixed), FeeAmount: money.FromDecimal(fee), FeePolicy: policy,
	}, nil
}

func (s *PaymentService) ListInvoiceReissueChannels(in paymentcontract.InvoiceReissueInput) ([]paymentcontract.InvoiceReissueChannel, error) {
	out := []paymentcontract.InvoiceReissueChannel{}
	customerFee, err := s.invoicePaymentRules(&in)
	if errors.Is(err, ErrPaymentChannelNotAllowedForProduct) {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	channels, _, err := s.ListChannels(paymentcontract.ChannelListFilter{Page: 1, PageSize: 200, ActiveOnly: true})
	if err != nil {
		return nil, err
	}
	for i := range channels {
		ch := &channels[i]
		p, err := s.invoicePaymentQuote(in, ch, customerFee)
		if err != nil {
			continue
		}
		out = append(out, paymentcontract.InvoiceReissueChannel{
			ID: ch.ID, Name: ch.Name, Icon: ch.Icon, ProviderType: ch.ProviderType,
			ChannelType: ch.ChannelType, InteractionMode: ch.InteractionMode,
			PayableAmount: p.Amount, FeeAmount: money.FromDecimal(p.Amount.Sub(in.Amount.Decimal)),
		})
	}
	return out, nil
}

func (s *PaymentService) CreateInvoiceReissuePayment(ctx context.Context, in paymentcontract.InvoiceReissueInput) (*paymentcontract.InvoiceReissuePayment, error) {
	if s.invoiceReissues == nil || in.ChannelID == 0 || strings.TrimSpace(in.RequestNo) == "" ||
		strings.TrimSpace(in.OrderNo) == "" || !in.ExpiresAt.After(time.Now()) {
		return nil, ErrPaymentInvalid
	}
	customerFee, err := s.invoicePaymentRules(&in)
	if err != nil {
		return nil, err
	}
	var p *paymentdomain.Payment
	var ch *paymentdomain.PaymentChannel
	err = s.paymentRepo.WithinTransaction(func(tx paymentcontract.Transaction) error {
		var err error
		ch, err = tx.PaymentChannels().GetByID(in.ChannelID)
		if err != nil {
			return err
		}
		p, err = s.invoicePaymentQuote(in, ch, customerFee)
		if err != nil {
			return err
		}
		if in.ExpectedPayableAmount.IsPositive() && !in.ExpectedPayableAmount.Equal(p.Amount.Decimal) {
			return ErrPaymentAmountMismatch
		}
		now := time.Now()
		p.CreatedAt, p.UpdatedAt, p.ExpiredAt = now, now, &in.ExpiresAt
		p.Status = constants.PaymentStatusInitiated
		p.GatewayOrderNo = resolveGatewayOrderNo(ch, p)
		if err := tx.Payments().Create(p); err != nil {
			return ErrPaymentCreateFailed
		}
		return s.invoiceReissues.Bind(tx, in.RequestNo, p.ID, ch.ID, in.Amount, in.Currency, in.ExpiresAt)
	})
	if err != nil {
		return nil, err
	}
	// Commit the unique gateway reference and request binding before any HTTP.
	err = s.applyProviderPayment(CreatePaymentInput{
		ChannelID: ch.ID, ClientIP: in.ClientIP, Context: ctx, RequestScheme: in.RequestScheme,
		ReturnBizType: "invoice_reissue", ReturnBusinessNo: in.OrderNo, ReturnGuest: in.UserID == 0,
	}, invoiceReissueGatewayOrder(in), ch, p)
	if err == nil && !hasProviderResult(p) {
		err = ErrPaymentGatewayResponseInvalid
	}
	if err == nil && !paymentCoveredOrderAmount(p, p.Amount.Decimal).Equal(in.Amount.Decimal) {
		err = ErrPaymentAmountMismatch
	}
	if err != nil {
		// A verified callback may have arrived before the create response.
		current, closeErr := s.handleInvoiceReissueCallback(p, constants.PaymentStatusFailed, PaymentCallbackInput{})
		if closeErr != nil {
			return nil, closeErr
		}
		if current.Status != constants.PaymentStatusSuccess {
			return nil, err
		}
		p = current
	}
	return invoiceReissuePaymentView(p), nil
}

func invoiceReissuePaymentView(p *paymentdomain.Payment) *paymentcontract.InvoiceReissuePayment {
	out := &paymentcontract.InvoiceReissuePayment{
		PaymentID: p.ID, ChannelID: p.ChannelID, ProviderType: p.ProviderType, ChannelType: p.ChannelType,
		InteractionMode: p.InteractionMode, Amount: p.Amount, Currency: p.Currency, Status: p.Status,
		ExpiresAt: p.ExpiredAt, ReviewRequired: p.ExceptionCode != "",
	}
	if p.Status == constants.PaymentStatusPending && p.ExpiredAt != nil && time.Now().Before(*p.ExpiredAt) {
		out.PayURL, out.QRCode = p.PayURL, p.QRCode
	}
	return out
}

func (s *PaymentService) GetInvoiceReissuePayment(ctx context.Context, requestNo string, paymentID uint, capture bool) (*paymentcontract.InvoiceReissuePayment, error) {
	if strings.TrimSpace(requestNo) == "" || paymentID == 0 {
		return nil, ErrPaymentInvalid
	}
	p, err := s.GetPayment(paymentID)
	if err != nil {
		return nil, err
	}
	if p.OrderID != 0 || p.InvoiceReissueNo != requestNo {
		return nil, ErrPaymentNotFound
	}
	if p.Status == constants.PaymentStatusPending || p.Status == constants.PaymentStatusInitiated {
		if p.ExpiredAt == nil || !p.ExpiredAt.After(time.Now()) {
			p, err = s.handleInvoiceReissueCallback(p, constants.PaymentStatusExpired, PaymentCallbackInput{})
		} else if capture && p.Status == constants.PaymentStatusPending && p.ProviderType == constants.PaymentProviderOfficial {
			updated, captureErr := s.CapturePayment(CapturePaymentInput{PaymentID: p.ID, Context: ctx, invoiceReissueNo: requestNo})
			if captureErr == nil {
				p = updated
			} else if !errors.Is(captureErr, ErrPaymentProviderNotSupported) {
				return nil, captureErr
			}
		}
	}
	if err != nil {
		return nil, err
	}
	return invoiceReissuePaymentView(p), nil
}

func (s *PaymentService) handleInvoiceReissueCallback(p *paymentdomain.Payment, status string, in PaymentCallbackInput) (*paymentdomain.Payment, error) {
	if s.invoiceReissues == nil || p.OrderID != 0 || p.InvoiceReissueNo == "" || in.manualConfirm {
		return nil, ErrPaymentInvalid
	}
	var result *paymentdomain.Payment
	err := s.paymentRepo.WithinTransaction(func(tx paymentcontract.Transaction) error {
		current, err := tx.Payments().GetByIDForUpdate(p.ID)
		if err != nil {
			return ErrPaymentUpdateFailed
		}
		if current == nil || current.InvoiceReissueNo != p.InvoiceReissueNo || current.OrderID != 0 {
			return ErrPaymentNotFound
		}
		// Reissues are always new transactions, never legacy in-flight payments.
		in.verifiedLegacyDujiaoPayCurrency = ""
		if err := validateCallbackPaymentFacts(current, current.InvoiceReissueNo, status, in); err != nil {
			return err
		}
		result = current
		if current.Status == constants.PaymentStatusSuccess || status == constants.PaymentStatusPending || status == constants.PaymentStatusInitiated {
			return nil
		}
		closed := current.Status == constants.PaymentStatusFailed || current.Status == constants.PaymentStatusExpired
		if closed && status != constants.PaymentStatusSuccess {
			return nil
		}
		now := time.Now()
		event, eventTime := status, now
		if status == constants.PaymentStatusSuccess {
			if in.PaidAt != nil && !in.PaidAt.IsZero() {
				eventTime = *in.PaidAt
			}
			current.PaidAt = &eventTime
			switch {
			case in.payerIPMismatch:
				current.ExceptionCode = constants.PaymentExceptionPayerIPMismatch
			case closed || current.ExpiredAt == nil || !current.ExpiredAt.After(now) || !current.ExpiredAt.After(eventTime):
				current.ExceptionCode = constants.PaymentExceptionClosedOrderSucceeded
			}
			if current.ExceptionCode != "" {
				event = "review"
			}
		}
		applied, err := s.invoiceReissues.Settle(tx, current.InvoiceReissueNo, current.ID, event, eventTime)
		if err != nil {
			return err
		}
		if status == constants.PaymentStatusSuccess && !applied && current.ExceptionCode == "" {
			current.ExceptionCode = constants.PaymentExceptionClosedOrderSucceeded
		}
		current.Status, current.CallbackAt, current.UpdatedAt = status, &now, now
		if in.ProviderRef != "" {
			current.ProviderRef = in.ProviderRef
		}
		if in.Payload != nil {
			current.ProviderPayload = mergeProviderPayload(current.ProviderPayload, in.Payload)
		}
		if err := tx.Payments().Update(current); err != nil {
			return ErrPaymentUpdateFailed
		}
		return nil
	})
	return result, err
}
