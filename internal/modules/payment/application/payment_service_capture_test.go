package application

import (
	"context"
	"errors"
	"testing"
	"time"

	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"

	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/provider"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

// recordingCapturer 捕获传入 ValidateConfig 的第二参数,用于回归测试。
type recordingCapturer struct {
	receivedMode string
}

func (r *recordingCapturer) Type() string { return "test_capturer" }

func (r *recordingCapturer) ValidateConfig(_ jsonmap.JSON, mode string) error {
	r.receivedMode = mode
	return errors.New("stop-test")
}

func (r *recordingCapturer) CreatePayment(_ context.Context, _ jsonmap.JSON, _ paymentcontract.GatewayCreateInput) (*paymentcontract.GatewayCreateResult, error) {
	return nil, errors.New("not-implemented")
}

func (r *recordingCapturer) QueryPayment(_ context.Context, _ jsonmap.JSON, _ string) (*paymentcontract.GatewayQueryResult, error) {
	return nil, errors.New("not-implemented")
}

// 防止重新引入 stripe/wechat capture 全部失败的回归:
// captureViaRegistry 必须把 channel.InteractionMode(而非 channel.ChannelType)
// 传给 Capturer.ValidateConfig,否则 stripe/wechat adapter 会判定 mode 非法。
func TestCaptureViaRegistry_PassesInteractionModeNotChannelType(t *testing.T) {
	cap := &recordingCapturer{}
	reg := provider.NewRegistry()
	reg.Register("test_provider", "test_channel", cap)

	svc := &PaymentService{paymentProviderRegistry: reg}

	channel := &paymentdomain.PaymentChannel{
		ID:              1,
		ProviderType:    "test_provider",
		ChannelType:     "test_channel",
		InteractionMode: constants.PaymentInteractionQR,
	}
	payment := &paymentdomain.Payment{
		ID:          1,
		ChannelID:   1,
		ProviderRef: "ref-123",
	}

	_, _ = svc.captureViaRegistry(CapturePaymentInput{}, payment, channel)

	if cap.receivedMode != channel.InteractionMode {
		t.Fatalf("ValidateConfig received mode=%q, want %q (channel.InteractionMode)",
			cap.receivedMode, channel.InteractionMode)
	}
	if cap.receivedMode == channel.ChannelType {
		t.Fatalf("regression: ValidateConfig received channel.ChannelType=%q", cap.receivedMode)
	}
}

type reissuePort struct {
	bound  uint
	amount money.Amount
	events []string
	reject bool
	fail   bool
}

func (f *reissuePort) Bind(tx ordercontract.Transaction, no string, id, channel uint, base money.Amount, currency string, expiry time.Time) error {
	if f.bound != 0 || no != "RI-1" || channel == 0 || currency != "CNY" || !expiry.After(time.Now()) {
		return ErrPaymentInvalid
	}
	p, err := tx.(paymentcontract.Transaction).Payments().GetByID(id)
	if err != nil || p == nil || p.InvoiceReissueNo != no || p.GatewayOrderNo == "" || p.OrderID != 0 {
		return ErrPaymentInvalid
	}
	f.bound, f.amount = id, base
	return nil
}

func (f *reissuePort) Settle(_ ordercontract.Transaction, no string, id uint, status string, at time.Time) (bool, error) {
	if no != "RI-1" || id != f.bound || at.IsZero() || f.fail {
		return false, ErrPaymentUpdateFailed
	}
	f.events = append(f.events, status)
	return !f.reject && status == constants.PaymentStatusSuccess, nil
}

type reissueCaptureGateway struct{ emptyProviderRefProvider }

func (reissueCaptureGateway) QueryPayment(context.Context, jsonmap.JSON, string) (*paymentcontract.GatewayQueryResult, error) {
	return &paymentcontract.GatewayQueryResult{Amount: money.FromDecimal(decimal.NewFromInt(103)), Currency: "CNY", Status: constants.PaymentStatusSuccess}, nil
}

func reissueFixture(t *testing.T) (*PaymentService, *reissuePort, paymentcontract.InvoiceReissueInput) {
	t.Helper()
	s, db := setupPaymentServiceWalletTest(t)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	ch, order := createFeePolicyOrderFixture(t, db, "Invoice gateway", "DJ-ORIGINAL")
	port := &reissuePort{}
	s.SetInvoiceReissuePayments(port)
	registerTestGateway(t, s, ch.ProviderType, ch.ChannelType, emptyProviderRefProvider{})
	return s, port, paymentcontract.InvoiceReissueInput{
		OrderNo: order.OrderNo, RequestNo: "RI-1", ChannelID: ch.ID, AllowedChannelIDs: []uint{ch.ID},
		Amount: order.TotalAmount, Currency: order.Currency, ExpiresAt: time.Now().Add(time.Minute),
		GuestEmail: "test@example.com", ClientIP: "192.0.2.10",
	}
}

func TestInvoiceReissuePaymentCaptureAndReplay(t *testing.T) {
	s, port, input := reissueFixture(t)
	preview, err := s.ListInvoiceReissueChannels(input)
	require.NoError(t, err)
	require.Len(t, preview, 1)
	require.True(t, preview[0].FeeAmount.IsZero())
	require.Equal(t, "100.00", preview[0].PayableAmount.StringFixed(2))
	_, err = s.settingService.Update(constants.SettingKeyPaymentConfig, map[string]any{constants.SettingFieldCustomerFeeEnabled: true})
	require.NoError(t, err)
	preview, err = s.ListInvoiceReissueChannels(input)
	require.NoError(t, err)
	require.Len(t, preview, 1)
	require.Equal(t, "3.00", preview[0].FeeAmount.StringFixed(2))
	require.Equal(t, "103.00", preview[0].PayableAmount.StringFixed(2))
	input.ExpectedPayableAmount = input.Amount
	_, err = s.CreateInvoiceReissuePayment(t.Context(), input)
	require.ErrorIs(t, err, ErrPaymentAmountMismatch)
	require.Zero(t, port.bound)
	input.ExpectedPayableAmount = preview[0].PayableAmount
	var sent paymentcontract.GatewayCreateInput
	registerTestGateway(t, s, constants.PaymentProviderOfficial, constants.PaymentChannelTypeWechat,
		reissueCaptureGateway{emptyProviderRefProvider{onCreate: func(in paymentcontract.GatewayCreateInput) {
			sent = in
			// The binding is visible before the gateway request, outside any transaction.
			record, e := s.GetPayment(port.bound)
			require.NoError(t, e)
			require.Equal(t, record.GatewayOrderNo, in.OrderNo)
		}}})
	p, err := s.CreateInvoiceReissuePayment(t.Context(), input)
	require.NoError(t, err)
	require.NotEmpty(t, p.QRCode)
	require.Zero(t, sent.OrderID)
	require.NotEqual(t, input.OrderNo, sent.OrderNo)
	require.Equal(t, "103.00", sent.Amount.StringFixed(2))
	require.Equal(t, "100.00", port.amount.StringFixed(2))
	require.Equal(t, "invoice_reissue", sent.ReturnURLQuery["biz_type"])
	require.Equal(t, input.OrderNo, sent.ReturnURLQuery["order_no"])
	require.Equal(t, "1", sent.ReturnURLQuery["guest"])
	require.NotContains(t, sent.ReturnURLQuery, "email")
	_, err = s.CreateInvoiceReissuePayment(t.Context(), input)
	require.ErrorIs(t, err, ErrPaymentInvalid)
	_, err = s.GetInvoiceReissuePayment(t.Context(), "different", p.PaymentID, true)
	require.ErrorIs(t, err, ErrPaymentNotFound)
	_, err = s.CapturePayment(CapturePaymentInput{PaymentID: p.PaymentID, Context: t.Context()})
	require.ErrorIs(t, err, ErrPaymentNotFound)
	require.Empty(t, port.events)
	got, err := s.GetInvoiceReissuePayment(t.Context(), input.RequestNo, p.PaymentID, true)
	require.NoError(t, err)
	require.Equal(t, constants.PaymentStatusSuccess, got.Status)
	require.Empty(t, got.QRCode)
	require.False(t, got.ReviewRequired)
	for _, status := range []string{constants.PaymentStatusSuccess, constants.PaymentStatusFailed} {
		updated, err := s.HandleCallback(PaymentCallbackInput{PaymentID: p.PaymentID, ChannelID: input.ChannelID, OrderNo: sent.OrderNo, Amount: sent.Amount, Currency: "CNY", Status: status})
		require.NoError(t, err)
		require.Equal(t, constants.PaymentStatusSuccess, updated.Status)
	}
	require.Equal(t, []string{"success"}, port.events)
	order, err := s.orderRepo.GetByOrderNo(input.OrderNo)
	require.NoError(t, err)
	require.Equal(t, constants.OrderStatusPendingPayment, order.Status)
	recharge, err := s.walletRepo.GetRechargeOrderByPaymentID(p.PaymentID)
	require.NoError(t, err)
	require.Nil(t, recharge)
}

func TestInvoiceReissuePaymentRejectsIneligibleChannels(t *testing.T) {
	s, port, input := reissueFixture(t)
	for _, allowed := range [][]uint{{}, {input.ChannelID + 1}} {
		blocked := input
		blocked.AllowedChannelIDs = allowed
		channels, err := s.ListInvoiceReissueChannels(blocked)
		require.NoError(t, err)
		require.Empty(t, channels)
		_, err = s.CreateInvoiceReissuePayment(t.Context(), blocked)
		require.ErrorIs(t, err, ErrPaymentChannelNotAllowedForProduct)
	}
	ch, err := s.GetChannel(input.ChannelID)
	require.NoError(t, err)
	for _, change := range []func(*paymentdomain.PaymentChannel){
		func(c *paymentdomain.PaymentChannel) { c.ProviderType = constants.PaymentProviderWallet },
		func(c *paymentdomain.PaymentChannel) { c.ProviderType = constants.PaymentProviderQuefa },
		func(c *paymentdomain.PaymentChannel) { c.PaymentRoles = jsonslice.Strings{constants.PaymentRoleMember} },
		func(c *paymentdomain.PaymentChannel) { c.PaymentTypes = jsonslice.Strings{constants.PaymentTypeWallet} },
		func(c *paymentdomain.PaymentChannel) { c.MemberLevels = jsonslice.Uints{8} },
		func(c *paymentdomain.PaymentChannel) { c.MinAmount = money.FromDecimal(decimal.NewFromInt(101)) },
		func(c *paymentdomain.PaymentChannel) { c.MaxAmount = money.FromDecimal(decimal.NewFromInt(99)) },
		func(c *paymentdomain.PaymentChannel) { c.IsActive = false },
	} {
		other := *ch
		change(&other)
		require.NoError(t, s.channelRepo.Update(&other))
		channels, err := s.ListInvoiceReissueChannels(input)
		require.NoError(t, err)
		require.Empty(t, channels)
		_, err = s.CreateInvoiceReissuePayment(t.Context(), input)
		require.Error(t, err)
	}
	require.Zero(t, port.bound)
}

func TestInvoiceReissueRejectsWrongPaymentFactsAndRollsBack(t *testing.T) {
	s, port, input := reissueFixture(t)
	out, err := s.CreateInvoiceReissuePayment(t.Context(), input)
	require.NoError(t, err)
	p, err := s.GetPayment(out.PaymentID)
	require.NoError(t, err)
	ip, err := s.loadExpectedOrderClientIP(p)
	require.NoError(t, err)
	require.Equal(t, input.ClientIP, ip)
	valid := PaymentCallbackInput{PaymentID: p.ID, ChannelID: p.ChannelID, OrderNo: p.GatewayOrderNo, Status: "success", Amount: p.Amount, Currency: p.Currency}
	for _, tamper := range []func(*PaymentCallbackInput){
		func(in *PaymentCallbackInput) { in.Amount = money.FromDecimal(decimal.NewFromInt(1)) },
		func(in *PaymentCallbackInput) { in.ChannelID++ },
		func(in *PaymentCallbackInput) { in.Currency = "USD" },
		func(in *PaymentCallbackInput) { in.OrderNo = input.OrderNo },
		func(in *PaymentCallbackInput) { in.manualConfirm = true },
	} {
		bad := valid
		tamper(&bad)
		_, err = s.HandleCallback(bad)
		require.Error(t, err)
	}
	require.Empty(t, port.events)
	port.fail = true
	_, err = s.HandleCallback(valid)
	require.ErrorIs(t, err, ErrPaymentUpdateFailed)
	stillPending, err := s.GetPayment(p.ID)
	require.NoError(t, err)
	require.Equal(t, constants.PaymentStatusPending, stillPending.Status)
	port.fail = false
	valid.payerIPMismatch = true
	updated, err := s.HandleCallback(valid)
	require.NoError(t, err)
	require.Equal(t, constants.PaymentExceptionPayerIPMismatch, updated.ExceptionCode)
	require.Equal(t, []string{"review"}, port.events)
}

func TestInvoiceReissueLateAndConflictingReceipts(t *testing.T) {
	for _, scenario := range []string{"gateway failure", "expired", "order changed", "early webhook"} {
		t.Run(scenario, func(t *testing.T) {
			s, port, input := reissueFixture(t)
			if scenario == "gateway failure" {
				registerTestGateway(t, s, constants.PaymentProviderOfficial, constants.PaymentChannelTypeWechat, emptyProviderRefProvider{createErr: errors.New("gateway error")})
			}
			if scenario == "early webhook" {
				registerTestGateway(t, s, constants.PaymentProviderOfficial, constants.PaymentChannelTypeWechat, emptyProviderRefProvider{onCreate: func(in paymentcontract.GatewayCreateInput) {
					_, e := s.HandleCallback(PaymentCallbackInput{PaymentID: in.PaymentID, OrderNo: in.OrderNo, Amount: in.Amount, Currency: in.Currency, Status: "success"})
					require.NoError(t, e)
				}})
			}
			out, err := s.CreateInvoiceReissuePayment(t.Context(), input)
			if scenario == "gateway failure" {
				require.ErrorIs(t, err, ErrPaymentGatewayRequestFailed)
				require.Equal(t, []string{"failed"}, port.events)
			} else {
				require.NoError(t, err)
			}
			if scenario == "early webhook" {
				require.Equal(t, constants.PaymentStatusSuccess, out.Status)
				require.Equal(t, []string{"success"}, port.events)
				return
			}
			p, err := s.GetPayment(port.bound)
			require.NoError(t, err)
			if scenario == "expired" {
				past := time.Now().Add(-time.Minute)
				p.ExpiredAt = &past
				require.NoError(t, s.paymentRepo.Update(p))
				expired, err := s.GetInvoiceReissuePayment(t.Context(), input.RequestNo, p.ID, true)
				require.NoError(t, err)
				require.Empty(t, expired.QRCode)
				require.Equal(t, []string{"expired"}, port.events)
			}
			port.reject = scenario == "order changed"
			receipt, err := s.HandleCallback(PaymentCallbackInput{PaymentID: p.ID, Amount: p.Amount, Currency: p.Currency, Status: "success"})
			require.NoError(t, err)
			require.Equal(t, constants.PaymentExceptionClosedOrderSucceeded, receipt.ExceptionCode)
			if !port.reject {
				require.Equal(t, "review", port.events[len(port.events)-1])
			}
			require.Equal(t, constants.PaymentStatusSuccess, receipt.Status)
		})
	}
}
