package paymentbootstrap_test

import (
	"context"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	fulfillment "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	"github.com/dujiao-next/internal/modules/order/application/reissue"
	order "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	paymentapp "github.com/dujiao-next/internal/modules/payment/application"
	pay "github.com/dujiao-next/internal/modules/payment/contract"
	payment "github.com/dujiao-next/internal/modules/payment/domain"
	"github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/provider"
	paymentstore "github.com/dujiao-next/internal/modules/payment/infrastructure/gormstore"
	settings "github.com/dujiao-next/internal/modules/settings/application"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type invoiceGateway struct {
	created []pay.GatewayCreateInput
}

func (*invoiceGateway) Type() string                              { return constants.PaymentProviderOfficial }
func (*invoiceGateway) ValidateConfig(jsonmap.JSON, string) error { return nil }
func (g *invoiceGateway) CreatePayment(_ context.Context, _ jsonmap.JSON, in pay.GatewayCreateInput) (*pay.GatewayCreateResult, error) {
	g.created = append(g.created, in)
	return &pay.GatewayCreateResult{QRCodeURL: "weixin://example-test"}, nil
}

// Exercise real payment and order transactions with a single SQLite writer.
// Only the outbound provider is replaced; even retry and webhook use the DB.
func TestInvoiceReissueCollectionWritesBackOnce(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, db.AutoMigrate(&settingsstore.SettingRecord{}, &product.Product{}, &order.Order{}, &order.OrderItem{},
		&order.InvoiceReissue{}, &fulfillment.Fulfillment{}, &payment.PaymentChannel{}, &payment.Payment{}))
	cfg := settings.NewService(settingsstore.New(db))
	_, err = cfg.Update(constants.SettingKeySiteConfig, map[string]any{"invoice_config": map[string]any{"enabled": true, "surcharge_rate_percent": 6}})
	require.NoError(t, err)
	_, err = cfg.Update(constants.SettingKeyPaymentConfig, map[string]any{constants.SettingFieldCustomerFeeEnabled: true})
	require.NoError(t, err)
	const secret = "invoice-reissue-test-only-guest-secret"
	orders := orderstore.New(db, secret)
	products := productstore.NewProductStore(db)
	payments := paymentstore.New(db, secret)
	channel := payment.PaymentChannel{ID: 7, Name: "Test", ProviderType: constants.PaymentProviderOfficial, ChannelType: constants.PaymentChannelTypeWechat,
		InteractionMode: constants.PaymentInteractionQR, IsActive: true, FixedFee: money.FromDecimal(decimal.NewFromInt(1))}
	require.NoError(t, db.Create(&channel).Error)
	pr := product.Product{Slug: "invoice-item", TitleJSON: jsonmap.JSON{"en-US": "Invoice item"}, InvoiceReissueEnabled: true,
		PaymentChannelIDs: "[2]", InvoiceReissuePaymentChannelIDs: "[7]"}
	require.NoError(t, db.Create(&pr).Error)
	now := time.Now().UTC()
	base := money.FromDecimal(decimal.NewFromInt(662))
	original := order.Order{OrderNo: "DJ-INVOICE-TEST", Status: constants.OrderStatusCompleted, PaidAt: &now, TotalAmount: base, OriginalAmount: base,
		OnlinePaidAmount: base, Currency: "CNY", GuestEmail: "guest@example.com", GuestPassword: "guest-password"}
	require.NoError(t, orders.Create(&original, []order.OrderItem{{ProductID: pr.ID, Quantity: 1, TitleJSON: pr.TitleJSON}}))
	fake := &invoiceGateway{}
	registry := provider.NewRegistry()
	registry.Register(channel.ProviderType, channel.ChannelType, fake)
	paySvc := paymentapp.NewPaymentService(paymentapp.PaymentServiceOptions{OrderStore: orders, PaymentStore: payments, ChannelStore: paymentstore.NewChannelStore(db),
		SettingService: cfg, PaymentProviderRegistry: registry})
	orderSvc := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: orders, SettingService: cfg})
	invoices := reissue.New(orderSvc, orders, products, paySvc)
	paySvc.SetInvoiceReissuePayments(invoices)
	buyer := reissue.InvoiceBuyer{OrderNo: original.OrderNo, Email: original.GuestEmail, Password: "guest-password", IP: "192.0.2.13"}
	quote, err := invoices.Preview(t.Context(), buyer, "normal")
	require.NoError(t, err)
	require.Len(t, quote.Channels, 1)
	require.Equal(t, "42.26", quote.FeeAmount.StringFixed(2))
	require.Equal(t, "43.26", quote.Channels[0].PayableAmount.StringFixed(2))
	input := reissue.ReissueSubmission{Info: jsonmap.JSON{"title": "Test Company", "tax_no": "91110105MA0012345X", "invoice_type": "normal", "email": "billing@example.com"},
		ExpectedFee: "42.26", ExpectedPayable: "43.26", ChannelID: channel.ID}
	v, err := invoices.Submit(t.Context(), buyer, input)
	require.NoError(t, err)
	require.NotNil(t, v.Payment)
	again, err := invoices.Submit(t.Context(), buyer, input)
	require.NoError(t, err)
	require.Equal(t, v.RequestNo, again.RequestNo)
	require.Len(t, fake.created, 1)
	before, err := orders.GetByID(original.ID)
	require.NoError(t, err)
	require.False(t, before.InvoiceRequested)
	gw := fake.created[0]
	require.Equal(t, "43.26", gw.Amount.StringFixed(2))
	callback := paymentapp.PaymentCallbackInput{PaymentID: gw.PaymentID, ChannelID: channel.ID, OrderNo: gw.OrderNo,
		Amount: gw.Amount, Currency: gw.Currency, Status: constants.PaymentStatusSuccess}
	for range 2 {
		paid, err := paySvc.HandleCallback(callback)
		require.NoError(t, err)
		require.Empty(t, paid.ExceptionCode)
		require.Zero(t, paid.OrderID)
	}
	after, err := orders.GetByID(original.ID)
	require.NoError(t, err)
	require.True(t, after.InvoiceRequested)
	require.Equal(t, constants.OrderInvoiceStatusPending, after.InvoiceStatus)
	require.Equal(t, v.RequestNo, after.InvoiceReissueNo)
	require.Equal(t, "Test Company", after.InvoiceInfoJSON["title"])
	require.Equal(t, "42.26", after.InvoiceReissueFeeAmount.StringFixed(2))
	require.True(t, after.InvoiceFeeAmount.IsZero())
	require.Equal(t, "662.00", after.TotalAmount.StringFixed(2))
	require.Equal(t, original.Status, after.Status)
	final, err := invoices.Status(t.Context(), buyer, v.RequestNo)
	require.NoError(t, err)
	require.Equal(t, order.ReissueSubmitted, final.Status)
	require.Nil(t, final.Payment)
}
