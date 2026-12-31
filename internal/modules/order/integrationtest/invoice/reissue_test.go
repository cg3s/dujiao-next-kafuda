package invoice_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	fulfillment "github.com/dujiao-next/internal/modules/fulfillment/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	app "github.com/dujiao-next/internal/modules/order/application"
	"github.com/dujiao-next/internal/modules/order/application/reissue"
	"github.com/dujiao-next/internal/modules/order/contract"
	"github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	"github.com/dujiao-next/internal/modules/order/transport/presenter"
	pay "github.com/dujiao-next/internal/modules/payment/contract"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	settings "github.com/dujiao-next/internal/modules/settings/application"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type invoiceGateway struct {
	store   contract.Store
	service *reissue.Service
	calls   int
	fail    bool
	early   bool
	last    pay.InvoiceReissueInput
}

func (g *invoiceGateway) ListInvoiceReissueChannels(in pay.InvoiceReissueInput) ([]pay.InvoiceReissueChannel, error) {
	g.last.AllowedChannelIDs = in.AllowedChannelIDs
	var result []pay.InvoiceReissueChannel
	for _, id := range in.AllowedChannelIDs {
		result = append(result, pay.InvoiceReissueChannel{ID: id, PayableAmount: money.FromDecimal(in.Amount.Add(decimal.NewFromInt(1)))})
	}
	return result, nil
}

func (g *invoiceGateway) CreateInvoiceReissuePayment(ctx context.Context, in pay.InvoiceReissueInput) (*pay.InvoiceReissuePayment, error) {
	g.calls++
	g.last = in
	if g.fail {
		return nil, errors.New("gateway unavailable")
	}
	err := g.store.WithinTransaction(func(tx contract.Transaction) error {
		return g.service.Bind(tx, in.RequestNo, 99, in.ChannelID, in.Amount, in.Currency, in.ExpiresAt)
	})
	if err != nil {
		return nil, err
	}
	p, err := g.GetInvoiceReissuePayment(ctx, in.RequestNo, 99, g.early)
	if err == nil && g.early {
		p.Status = constants.PaymentStatusSuccess
	}
	return p, err
}

func (g *invoiceGateway) GetInvoiceReissuePayment(_ context.Context, no string, id uint, capture bool) (*pay.InvoiceReissuePayment, error) {
	if id != 99 || no != g.last.RequestNo {
		return nil, errors.New("wrong payment")
	}
	if capture {
		if _, err := g.settle(no, constants.PaymentStatusSuccess); err != nil {
			return nil, err
		}
	}
	return &pay.InvoiceReissuePayment{PaymentID: id, ChannelID: g.last.ChannelID, PayURL: "https://cashier.example.test/pay", Amount: g.last.ExpectedPayableAmount}, nil
}
func (g *invoiceGateway) settle(no, status string) (bool, error) {
	var applied bool
	err := g.store.WithinTransaction(func(tx contract.Transaction) error {
		var err error
		applied, err = g.service.Settle(tx, no, 99, status, time.Now().UTC())
		return err
	})
	return applied, err
}

func setupReissue(t *testing.T, guest bool, rate int) (*gorm.DB, *invoiceGateway, reissue.InvoiceBuyer, reissue.ReissueSubmission) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, db.AutoMigrate(&settingsstore.SettingRecord{}, &product.Product{}, &domain.Order{}, &domain.OrderItem{}, &domain.InvoiceReissue{}, &fulfillment.Fulfillment{}))
	cfg := settings.NewService(settingsstore.New(db))
	_, err = cfg.Update(constants.SettingKeySiteConfig, map[string]any{"invoice_config": map[string]any{"enabled": true, "min_amount": 100, "surcharge_rate_percent": rate, "special_surcharge_rate_percent": 8}})
	require.NoError(t, err)
	store := orderstore.New(db, "test-guest-credential-secret-with-32-bytes")
	products := productstore.NewProductStore(db)
	orders := app.NewOrderService(app.OrderServiceOptions{OrderStore: store, ProductStore: products, SettingService: cfg, ExpireMinutes: 15})
	g := &invoiceGateway{store: store}
	g.service = reissue.New(orders, store, products, g)
	b := reissue.InvoiceBuyer{OrderNo: "DJ-REISSUE", UserID: 88, IP: "192.0.2.5"}
	now := time.Now().UTC()
	o := domain.Order{OrderNo: b.OrderNo, UserID: b.UserID, Status: constants.OrderStatusCompleted, PaidAt: &now, Currency: "CNY",
		OriginalAmount: money.FromDecimal(decimal.NewFromInt(700)), TotalAmount: money.FromDecimal(decimal.NewFromInt(662)), GroupBuy: true}
	if guest {
		b.UserID, b.Email, b.Password = 0, "buyer@example.test", "guest-secret"
		o.UserID, o.GuestEmail, o.GuestPassword = 0, b.Email, b.Password
	}
	require.NoError(t, store.Create(&o, nil))
	for i, slug := range []string{"product-one", "product-two"} {
		p := product.Product{Slug: slug, TitleJSON: jsonmap.JSON{"en-US": slug}, InvoiceEnabled: new(true), InvoiceReissueEnabled: true, PaymentChannelIDs: "[1,2]"}
		if i == 1 {
			p.InvoiceReissuePaymentChannelIDs = "[2,3]"
		}
		require.NoError(t, db.Create(&p).Error)
		child := domain.Order{OrderNo: slug, ParentID: &o.ID, UserID: b.UserID, PaidAt: &now, Status: constants.OrderStatusDelivered, Currency: "CNY"}
		require.NoError(t, store.Create(&child, []domain.OrderItem{{ProductID: p.ID, TitleJSON: p.TitleJSON, Quantity: 1}}))
	}
	return db, g, b, reissue.ReissueSubmission{ChannelID: 2, ExpectedFee: "42.26", ExpectedPayable: "43.26", Info: jsonmap.JSON{
		"invoice_type": "normal", "title": "Example Co", "email": "accounting@example.test", "tax_no": "EXAMPLE123456789", "remark": "test", "file_path": "not-allowed",
	}}
}

func TestInvoiceReissueIndependentCollection(t *testing.T) {
	_, g, b, cmd := setupReissue(t, false, 6)
	ctx := t.Context()
	v, err := g.service.Preview(ctx, b, "normal")
	require.NoError(t, err)
	require.True(t, v.Available)
	require.Equal(t, "42.26", v.FeeAmount.StringFixed(2))
	require.Equal(t, []uint{2}, g.last.AllowedChannelIDs)
	require.Len(t, v.Channels, 1)
	v, err = g.service.Submit(ctx, b, cmd)
	require.NoError(t, err)
	require.Equal(t, domain.ReissuePending, v.Status)
	require.NotNil(t, v.Payment)
	require.Equal(t, "43.26", v.Payment.Amount.StringFixed(2))
	// Retrying an unchanged request can only recover the existing payment.
	resumed, err := g.service.Submit(ctx, b, cmd)
	require.NoError(t, err)
	require.Equal(t, v.RequestNo, resumed.RequestNo)
	other := cmd
	other.Info = jsonmap.JSON{"invoice_type": "normal", "title": "Other company", "tax_no": "91110105MA0088888X", "email": "other@example.test"}
	_, err = g.service.Submit(ctx, b, other)
	require.ErrorIs(t, err, reissue.ErrReissueChanged)
	require.Equal(t, 1, g.calls)
	o, err := g.store.GetByOrderNo(b.OrderNo)
	require.NoError(t, err)
	require.False(t, o.InvoiceRequested)
	require.Empty(t, o.InvoiceInfoJSON)
	require.NoError(t, g.store.WithinTransaction(func(tx contract.Transaction) error {
		_, err := g.service.Settle(tx, v.RequestNo, 100, "success", time.Now())
		require.ErrorIs(t, err, reissue.ErrReissueChanged)
		return nil
	}))
	v, err = g.service.Status(ctx, b, v.RequestNo)
	require.NoError(t, err)
	require.Equal(t, domain.ReissueSubmitted, v.Status)
	ok, err := g.settle(v.RequestNo, "success")
	require.NoError(t, err)
	require.True(t, ok)
	o, err = g.store.GetByOrderNo(b.OrderNo)
	require.NoError(t, err)
	require.True(t, o.InvoiceRequested)
	require.Equal(t, "pending", o.InvoiceStatus)
	require.Equal(t, v.RequestNo, o.InvoiceReissueNo)
	require.Equal(t, "42.26", o.InvoiceReissueFeeAmount.StringFixed(2))
	require.Equal(t, "662.00", o.TotalAmount.StringFixed(2))
	require.True(t, o.InvoiceFeeAmount.IsZero())
	require.True(t, o.GroupBuy)
	require.Equal(t, constants.OrderStatusCompleted, o.Status)
	require.Equal(t, "Example Co", o.InvoiceInfoJSON["title"])
	require.NotContains(t, o.InvoiceInfoJSON, "file_path")
	detail := presenter.NewOrderDetail(o)
	require.Equal(t, v.RequestNo, detail.InvoiceReissueNo)
	require.NotEqual(t, cmd.Info["tax_no"], detail.InvoiceInfo["tax_no"])
	record, err := g.store.InvoiceReissueByNo(v.RequestNo)
	require.NoError(t, err)
	require.Empty(t, record.Info)
	_, err = g.service.Submit(ctx, b, cmd)
	require.ErrorIs(t, err, reissue.ErrReissueUnavailable)
	require.Equal(t, 1, g.calls)
}

func TestInvoiceReissuePremiumSnapshot(t *testing.T) {
	db, g, b, cmd := setupReissue(t, false, 6)
	cfg := settings.NewService(settingsstore.New(db))
	_, err := cfg.Update(constants.SettingKeySiteConfig, map[string]any{
		"invoice_config": map[string]any{
			"enabled": true, "premium_rate_percent": 7.25, "surcharge_rate_percent": 6, "special_surcharge_rate_percent": 13,
		},
	})
	require.NoError(t, err)
	ctx := t.Context()
	// The previous tax-only quote is no longer sufficient to create a payment.
	_, err = g.service.Submit(ctx, b, cmd)
	require.ErrorIs(t, err, reissue.ErrReissueChanged)
	require.Zero(t, g.calls)

	// Discounted goods 662.00 × 7.25% = 47.995, rounded to 48.00 before tax.
	assertBreakdown := func(v reissue.ReissueView) {
		t.Helper()
		require.Equal(t, "662.00", v.NetAmount.StringFixed(2))
		require.Equal(t, "7.25", v.PremiumRatePercent.StringFixed(2))
		require.Equal(t, "48.00", v.PremiumAmount.StringFixed(2))
		require.Equal(t, "13.00", v.FeeRatePercent.StringFixed(2))
		require.Equal(t, "106.10", v.TaxAmount.StringFixed(2))
		require.Equal(t, "154.10", v.FeeAmount.StringFixed(2))
	}
	quote, err := g.service.Preview(ctx, b, "special")
	require.NoError(t, err)
	assertBreakdown(quote)
	require.Len(t, quote.Channels, 1)
	require.Equal(t, "155.10", quote.Channels[0].PayableAmount.StringFixed(2))
	cmd.Info["invoice_type"] = "special"
	cmd.ExpectedFee, cmd.ExpectedPayable = "154.10", "155.10"
	pending, err := g.service.Submit(ctx, b, cmd)
	require.NoError(t, err)
	assertBreakdown(pending)
	require.Equal(t, "154.10", g.last.Amount.StringFixed(2))

	// A new rate must not change the pending charge or the eventual invoice.
	_, err = cfg.Update(constants.SettingKeySiteConfig, map[string]any{
		"invoice_config": map[string]any{"enabled": true, "premium_rate_percent": 12, "surcharge_rate_percent": 8},
	})
	require.NoError(t, err)
	resumed, err := g.service.Preview(ctx, b, "special")
	require.NoError(t, err)
	require.Equal(t, pending.RequestNo, resumed.RequestNo)
	assertBreakdown(resumed)
	ok, err := g.settle(pending.RequestNo, constants.PaymentStatusSuccess)
	require.NoError(t, err)
	require.True(t, ok)
	submitted, err := g.service.Status(ctx, b, pending.RequestNo)
	require.NoError(t, err)
	require.Equal(t, domain.ReissueSubmitted, submitted.Status)
	assertBreakdown(submitted)
	order, err := g.store.GetByOrderNo(b.OrderNo)
	require.NoError(t, err)
	require.Equal(t, "662.00", order.TotalAmount.StringFixed(2))
	require.True(t, order.InvoiceFeeAmount.IsZero())
	require.Equal(t, "154.10", order.InvoiceReissueFeeAmount.StringFixed(2))
	require.Equal(t, "7.25", order.InvoiceInfoJSON["premium_rate_percent"])
	require.Equal(t, "48.00", order.InvoiceInfoJSON["premium_amount"])
	require.Equal(t, "106.10", order.InvoiceInfoJSON["tax_amount"])
	require.Equal(t, 1, g.calls)
}

func TestInvoiceReissuePremiumCap(t *testing.T) {
	db, g, buyer, cmd := setupReissue(t, false, 6)
	cfg := settings.NewService(settingsstore.New(db))
	_, err := cfg.Update(constants.SettingKeySiteConfig, map[string]any{
		"invoice_config": map[string]any{
			"enabled": true, "premium_rate_percent": 5, "premium_max_amount": 16.60, "special_surcharge_rate_percent": 13,
		},
	})
	require.NoError(t, err)
	// (662.00 + 16.60) / (1 - 13%) = 780.00. Only the difference is collected.
	quote, err := g.service.Preview(t.Context(), buyer, "special")
	require.NoError(t, err)
	require.Equal(t, "16.60", quote.PremiumAmount.StringFixed(2))
	require.Equal(t, "101.40", quote.TaxAmount.StringFixed(2))
	require.Equal(t, "118.00", quote.FeeAmount.StringFixed(2))
	cmd.Info["invoice_type"] = "special"
	cmd.ExpectedFee, cmd.ExpectedPayable = "118.00", "119.00"
	pending, err := g.service.Submit(t.Context(), buyer, cmd)
	require.NoError(t, err)
	require.Equal(t, "118.00", g.last.Amount.StringFixed(2))
	require.Equal(t, "16.60", pending.PremiumAmount.StringFixed(2))
}

func TestInvoiceReissueEarlyCallback(t *testing.T) {
	_, g, b, cmd := setupReissue(t, true, 6)
	g.early = true
	v, err := g.service.Submit(t.Context(), b, cmd)
	require.NoError(t, err)
	require.Equal(t, domain.ReissueSubmitted, v.Status)
	require.Nil(t, v.Payment)
}

func TestInvoiceReissueValidationAndRefundRace(t *testing.T) {
	db, g, b, cmd := setupReissue(t, false, 6)
	ctx := t.Context()
	for _, field := range []string{"channel", "fee", "total", "normal_tax", "tax", "email"} {
		bad := cmd
		switch field {
		case "channel":
			bad.ChannelID = 1
		case "fee":
			bad.ExpectedFee = "0.01"
		case "total":
			bad.ExpectedPayable = "42.26"
		case "normal_tax":
			bad.Info = jsonmap.JSON{"invoice_type": "normal", "title": "Test", "email": "example@example.test"}
		case "tax":
			bad.Info = jsonmap.JSON{"invoice_type": "special", "title": "Test", "email": "example@example.test"}
		case "email":
			bad.Info = jsonmap.JSON{"title": "Test", "tax_no": "EXAMPLE123456789", "email": "invalid"}
		}
		_, err := g.service.Submit(ctx, b, bad)
		require.Error(t, err, field)
	}
	require.Zero(t, g.calls)
	g.fail = true
	_, err := g.service.Submit(ctx, b, cmd)
	require.ErrorIs(t, err, reissue.ErrReissuePayment)
	g.fail = false
	v, err := g.service.Submit(ctx, b, cmd)
	require.NoError(t, err)
	require.NoError(t, db.Model(&domain.Order{}).Where("order_no = ?", b.OrderNo).Update("status", constants.OrderStatusRefundPending).Error)
	ok, err := g.settle(v.RequestNo, "success")
	require.NoError(t, err)
	require.False(t, ok)
	r, err := g.store.InvoiceReissueByNo(v.RequestNo)
	require.NoError(t, err)
	require.Equal(t, domain.ReissueReview, r.Status)
	o, err := g.store.GetByOrderNo(b.OrderNo)
	require.NoError(t, err)
	require.False(t, o.InvoiceRequested)
}

func TestInvoiceReissueGuestFreeAndAuthorization(t *testing.T) {
	db, g, b, cmd := setupReissue(t, true, 0)
	router := gin.New()
	group := router.Group("/guest")
	orderhttp.RegisterInvoiceReissueRoutes(group, group, g.service, true)
	post := func(password string, body any) string {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		req := httptest.NewRequest(http.MethodPost, "/guest/orders/"+b.OrderNo+"/invoice-reissue", strings.NewReader(string(raw)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Guest "+base64.RawURLEncoding.EncodeToString([]byte(b.Email+"\n"+password)))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec.Body.String()
	}
	cmd.ChannelID, cmd.ExpectedFee, cmd.ExpectedPayable = 0, "0.00", ""
	require.NotContains(t, post("wrong-password", cmd), `"submitted"`)
	require.Contains(t, post(b.Password, cmd), `"status":"submitted"`)
	require.Zero(t, g.calls)
	o, err := g.store.GetByOrderNo(b.OrderNo)
	require.NoError(t, err)
	require.True(t, o.InvoiceRequested)
	require.NotEmpty(t, o.InvoiceReissueNo)
	require.True(t, o.InvoiceReissueFeeAmount.IsZero())
	records, total, err := g.store.ListAdmin(contract.ListFilter{InvoiceStatus: "pending", InvoiceActionable: true, CountOnly: true})
	require.NoError(t, err)
	require.Empty(t, records)
	require.EqualValues(t, 1, total)
	require.NoError(t, db.Model(&domain.Order{}).Where("id = ?", o.ID).Update("status", constants.OrderStatusRefunded).Error)
	_, total, err = g.store.ListAdmin(contract.ListFilter{InvoiceStatus: "pending", InvoiceActionable: true, CountOnly: true})
	require.NoError(t, err)
	require.Zero(t, total)
}

func TestInvoiceReissueRequiresAllProductsAndOwnership(t *testing.T) {
	db, g, b, cmd := setupReissue(t, false, 6)
	ctx := t.Context()
	wrong := b
	wrong.UserID++
	_, err := g.service.Submit(ctx, wrong, cmd)
	require.ErrorIs(t, err, app.ErrOrderNotFound)
	require.NoError(t, db.Model(&product.Product{}).Where("slug = ?", "product-two").Update("invoice_reissue_payment_channel_ids", "[3]").Error)
	v, err := g.service.Preview(ctx, b, "normal")
	require.NoError(t, err)
	require.True(t, v.Available)
	require.Empty(t, v.Channels)
	_, err = g.service.Submit(ctx, b, cmd)
	require.ErrorIs(t, err, reissue.ErrReissueChanged)
	require.NoError(t, db.Model(&product.Product{}).Where("slug = ?", "product-two").Update("invoice_reissue_enabled", false).Error)
	v, err = g.service.Preview(ctx, b, "normal")
	require.NoError(t, err)
	require.False(t, v.Available)
	require.Zero(t, g.calls)
}

type reissueTestChannels struct {
	channels []paymentdomain.PaymentChannel
}

func (c reissueTestChannels) ListByIDs(ids []uint) ([]paymentdomain.PaymentChannel, error) {
	var out []paymentdomain.PaymentChannel
	for _, ch := range c.channels {
		for _, id := range ids {
			if ch.ID == id {
				out = append(out, ch)
				break
			}
		}
	}
	return out, nil
}

type reissueTestUsers struct{}

func (reissueTestUsers) ListByIDs([]uint) ([]userdomain.User, error) { return nil, nil }
func (reissueTestUsers) GetByID(uint) (*userdomain.User, error)      { return nil, nil }

type reissueTestCoupons struct{}

func (reissueTestCoupons) GetByID(uint) (*coupondomain.Coupon, error) { return nil, nil }

type reissueTestPromotions struct{}

func (reissueTestPromotions) GetByID(uint) (*promotiondomain.Promotion, error) { return nil, nil }

type reissueTestPayments struct{}

func (reissueTestPayments) ListByOrderID(uint) ([]paymentdomain.Payment, error) { return nil, nil }

type reissueTestAccounting struct{}

func (reissueTestAccounting) RefundReversesCost() bool { return false }

func TestOrderLevelInvoiceReissueOverride(t *testing.T) {
	db, g, b, cmd := setupReissue(t, false, 6)
	ctx := t.Context()

	// 关闭全部商品的开票与补开开关，并给商品设置各自的商品支付渠道。
	require.NoError(t, db.Model(&product.Product{}).Where("1 = 1").Updates(map[string]any{
		"invoice_enabled":                     false,
		"invoice_reissue_enabled":             false,
		"invoice_reissue_payment_channel_ids": "",
		"payment_channel_ids":                 "[2,3]",
	}).Error)

	// 默认情况下商品已关票，订单不能补开。
	v, err := g.service.Preview(ctx, b, "normal")
	require.NoError(t, err)
	require.False(t, v.Available)

	order, err := g.store.GetByOrderNo(b.OrderNo)
	require.NoError(t, err)
	require.NotNil(t, order)

	products := productstore.NewProductStore(db)
	cfg := settings.NewService(settingsstore.New(db))
	orderSvc := app.NewOrderService(app.OrderServiceOptions{OrderStore: g.store, ProductStore: products, SettingService: cfg, ExpireMinutes: 15})
	handler := orderhttp.NewAdminHandler(
		invoiceTestOrderQuery{svc: orderSvc},
		reissueTestUsers{},
		reissueTestCoupons{},
		reissueTestPromotions{},
		reissueTestPayments{},
		reissueTestChannels{channels: []paymentdomain.PaymentChannel{
			{ID: 2, Name: "Alipay", ProviderType: "epay", PaymentTypes: []string{constants.PaymentTypeOrder}, IsActive: true},
			{ID: 7, Name: "Wechat", ProviderType: "wechat", PaymentTypes: []string{constants.PaymentTypeOrder}, IsActive: true},
			{ID: 8, Name: "Inactive", ProviderType: "epay", PaymentTypes: []string{constants.PaymentTypeOrder}, IsActive: false},
			{ID: 9, Name: "WalletOnly", ProviderType: "epay", PaymentTypes: []string{constants.PaymentTypeWallet}, IsActive: true},
			{ID: 10, Name: "Quefa", ProviderType: constants.PaymentProviderQuefa, PaymentTypes: []string{constants.PaymentTypeOrder}, IsActive: true},
		}},
		reissueTestAccounting{},
		nil, nil, nil, nil, nil, nil,
	)
	router := gin.New()
	adminGroup := router.Group("/admin")
	orderhttp.RegisterAdminRoutes(adminGroup, handler)

	patchReissue := func(orderID uint, body string) int {
		req := httptest.NewRequest(http.MethodPatch, "/admin/orders/"+strconv.FormatUint(uint64(orderID), 10)+"/invoice-reissue", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, http.StatusOK, rec.Code)
		var env struct {
			StatusCode int `json:"status_code"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &env))
		return env.StatusCode
	}

	// 非法渠道（禁用/仅充值/代收/0）应被拒绝。
	for _, badID := range []string{"[0]", "[8]", "[9]", "[10]", "[999]"} {
		code := patchReissue(order.ID, `{"invoice_reissue_enabled":true,"invoice_reissue_payment_channel_ids":`+badID+`}`)
		require.Equal(t, 400, code, "channel %s should fail", badID)
	}

	// 单独指定渠道 [7]：即使商品关票也应开放补开并仅展示渠道 7。
	require.Equal(t, 0, patchReissue(order.ID, `{"invoice_reissue_enabled":true,"invoice_reissue_payment_channel_ids":[7]}`))
	v, err = g.service.Preview(ctx, b, "normal")
	require.NoError(t, err)
	require.True(t, v.Available)
	require.Equal(t, []uint{7}, g.last.AllowedChannelIDs)
	require.Len(t, v.Channels, 1)
	require.Equal(t, uint(7), v.Channels[0].ID)

	// 切换为沿用商品支付方式（空数组）：应沿用商品的 [2,3]，不检查商品 invoice_enabled。
	require.Equal(t, 0, patchReissue(order.ID, `{"invoice_reissue_enabled":true,"invoice_reissue_payment_channel_ids":[]}`))
	v, err = g.service.Preview(ctx, b, "normal")
	require.NoError(t, err)
	require.True(t, v.Available)
	require.Equal(t, []uint{2, 3}, g.last.AllowedChannelIDs)

	// 关闭订单级补开后恢复商品限制。
	require.Equal(t, 0, patchReissue(order.ID, `{"invoice_reissue_enabled":false,"invoice_reissue_payment_channel_ids":[]}`))
	v, err = g.service.Preview(ctx, b, "normal")
	require.NoError(t, err)
	require.False(t, v.Available)

	// 再次开启并实际完成一次补开提交与回调，确认关票商品可完整走通补开。
	require.Equal(t, 0, patchReissue(order.ID, `{"invoice_reissue_enabled":true,"invoice_reissue_payment_channel_ids":[2]}`))
	submitted, err := g.service.Submit(ctx, b, cmd)
	require.NoError(t, err)
	require.Equal(t, domain.ReissuePending, submitted.Status)
	applied, err := g.settle(submitted.RequestNo, constants.PaymentStatusSuccess)
	require.NoError(t, err)
	require.True(t, applied)

	// 已开票订单禁止再修改订单级补开配置。
	require.Equal(t, 400, patchReissue(order.ID, `{"invoice_reissue_enabled":false,"invoice_reissue_payment_channel_ids":[]}`))

	// 未支付订单禁止开启订单级补开。
	unpaid := domain.Order{OrderNo: "DJ-UNPAID-REISSUE", UserID: 88, Status: constants.OrderStatusPendingPayment, Currency: "CNY",
		OriginalAmount: money.FromDecimal(decimal.NewFromInt(200)), TotalAmount: money.FromDecimal(decimal.NewFromInt(200))}
	require.NoError(t, g.store.Create(&unpaid, nil))
	_, err = orderSvc.UpdateOrderInvoiceReissue(unpaid.ID, true, []uint{2})
	require.ErrorIs(t, err, app.ErrOrderInvoiceStatusInvalid)
}
