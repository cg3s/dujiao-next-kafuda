package invoice_test

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	orderrefund "github.com/dujiao-next/internal/modules/order/application/refund"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	ordergormstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	orderpresenter "github.com/dujiao-next/internal/modules/order/transport/presenter"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	promotiongormstore "github.com/dujiao-next/internal/modules/promotion/infrastructure/gormstore"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type invoiceTestQueue struct{}

func (invoiceTestQueue) Enabled() bool                                  { return true }
func (invoiceTestQueue) EnqueueTimeoutCancel(uint, time.Duration) error { return nil }
func (invoiceTestQueue) EnqueueStatusEmail(uint, string) error          { return nil }

func TestOrderInvoiceSurchargeStatusAndRefundProtection(t *testing.T) {
	dsn := fmt.Sprintf("file:order_invoice_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(
		&settingsstore.SettingRecord{},
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&promotiondomain.Promotion{},
		&userdomain.User{},
		&orderdomain.Order{},
		&orderdomain.OrderItem{},
		&orderdomain.OrderRefundRecord{},
		&fulfillmentdomain.Fulfillment{},
	); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}

	now := time.Now()
	settingSvc := settingsapp.NewService(settingsstore.New(db))
	cat := categorydomain.Category{Slug: "ai", NameJSON: jsonmap.JSON{"zh-CN": "AI"}, CreatedAt: now}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	prod := productdomain.Product{
		CategoryID:      cat.ID,
		Slug:            "plus-plan",
		TitleJSON:       jsonmap.JSON{"zh-CN": "Plus 套餐"},
		PriceAmount:     money.FromDecimal(decimal.RequireFromString("158.00")),
		PurchaseType:    constants.ProductPurchaseGuest,
		FulfillmentType: constants.FulfillmentTypeManual,
		IsActive:        true,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := db.Create(&prod).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	sku := productdomain.ProductSKU{
		ProductID:        prod.ID,
		SKUCode:          productdomain.DefaultSKUCode,
		PriceAmount:      money.FromDecimal(decimal.RequireFromString("158.00")),
		IsActive:         true,
		ManualStockTotal: constants.ManualStockUnlimited,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := db.Create(&sku).Error; err != nil {
		t.Fatalf("create sku: %v", err)
	}
	user := userdomain.User{
		Email:        "buyer@example.com",
		PasswordHash: "hash",
		Status:       "active",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}

	orderStore := ordergormstore.New(db, "sqlite")
	svc := orderapp.NewOrderService(orderapp.OrderServiceOptions{
		OrderStore:      orderStore,
		UserStore:       userstore.New(db),
		ProductStore:    productgormstore.NewProductStore(db),
		ProductSKUStore: productgormstore.NewSKUStore(db),
		PromotionRepo:   promotiongormstore.New(db),
		Queue:           invoiceTestQueue{},
		SettingService:  settingSvc,
		ExpireMinutes:   15,
	})

	// 1. Disabled by default -> reject invoice request.
	if _, err := svc.PreviewOrder(orderapp.CreateOrderInput{
		UserID:           user.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
	}); !errors.Is(err, orderapp.ErrInvoiceDisabled) {
		t.Fatalf("expected ErrInvoiceDisabled when invoice_config disabled, got %v", err)
	}

	// 2. Enable invoice_config with 10% rate and min_amount 100.
	if _, err := settingSvc.Update(constants.SettingKeySiteConfig, map[string]interface{}{
		"invoice_config": map[string]interface{}{
			"enabled":                true,
			"surcharge_rate_percent": 10,
			"min_amount":             100,
		},
	}); err != nil {
		t.Fatalf("enable invoice config: %v", err)
	}

	// 3. Preview returns exact decimal surcharge: 158.00 * 10% = 15.80 -> total 173.80.
	preview, err := svc.PreviewOrder(orderapp.CreateOrderInput{
		UserID:           user.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
	})
	if err != nil {
		t.Fatalf("preview order with invoice: %v", err)
	}
	if !preview.InvoiceRequested || !preview.InvoiceFeeAmount.Decimal.Equal(decimal.RequireFromString("15.80")) || !preview.TotalAmount.Decimal.Equal(decimal.RequireFromString("173.80")) {
		t.Fatalf("unexpected preview amounts: requested=%v fee=%s total=%s", preview.InvoiceRequested, preview.InvoiceFeeAmount.String(), preview.TotalAmount.String())
	}

	// 4. Create rejects missing title/email.
	if _, err := svc.CreateOrder(orderapp.CreateOrderInput{
		UserID:           user.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
		InvoiceInfo:      jsonmap.JSON{"title": "测试公司"},
	}); !errors.Is(err, orderapp.ErrInvoiceInfoInvalid) {
		t.Fatalf("expected ErrInvoiceInfoInvalid for missing email, got %v", err)
	}

	// 5. Create succeeds with valid info and persists invoice fields.
	created, err := svc.CreateOrder(orderapp.CreateOrderInput{
		UserID:           user.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
		InvoiceInfo: jsonmap.JSON{
			"title":  "示例科技有限公司",
			"tax_no": "91110105MA0012345X",
			"email":  "finance@example.com",
			"remark": "电子普票",
		},
	})
	if err != nil {
		t.Fatalf("create order with invoice: %v", err)
	}
	if !created.InvoiceRequested || created.InvoiceStatus != constants.OrderInvoiceStatusPending {
		t.Fatalf("expected pending invoice status, got requested=%v status=%q", created.InvoiceRequested, created.InvoiceStatus)
	}
	if !created.InvoiceFeeAmount.Decimal.Equal(decimal.RequireFromString("15.80")) || !created.TotalAmount.Decimal.Equal(decimal.RequireFromString("173.80")) {
		t.Fatalf("unexpected created amounts: fee=%s total=%s", created.InvoiceFeeAmount.String(), created.TotalAmount.String())
	}

	// Verify buyer presenter masks email & tax_no.
	detail := orderpresenter.NewOrderDetail(created)
	if detail.InvoiceInfo["email"] != "fi***@example.com" {
		t.Fatalf("expected masked email, got %v", detail.InvoiceInfo["email"])
	}
	if detail.InvoiceInfo["tax_no"] != "9111****345X" {
		t.Fatalf("expected masked tax_no, got %v", detail.InvoiceInfo["tax_no"])
	}

	// 6. Mark order paid, mark invoice issued -> refund must be blocked until voided!
	paidAt := time.Now()
	if err := db.Model(&orderdomain.Order{}).Where("id = ?", created.ID).Updates(map[string]interface{}{
		"status":  constants.OrderStatusPaid,
		"paid_at": &paidAt,
	}).Error; err != nil {
		t.Fatalf("mark paid: %v", err)
	}
	if _, err := svc.UpdateOrderInvoiceStatus(created.ID, constants.OrderInvoiceStatusIssued); err != nil {
		t.Fatalf("mark invoice issued: %v", err)
	}

	refundSvc := orderrefund.New(orderStore, userstore.New(db), nil, settingSvc, nil, nil)
	if _, _, err := refundSvc.AdminManualRefund(orderrefund.AdminManualRefundInput{
		OrderID: created.ID,
		Amount:  money.FromDecimal(decimal.RequireFromString("173.80")),
		Remark:  "should fail while issued",
	}); !errors.Is(err, orderrefund.ErrOrderInvoiceIssuedRefundBlocked) {
		t.Fatalf("expected ErrOrderInvoiceIssuedRefundBlocked, got %v", err)
	}

	// 7. Void invoice -> full refund (including invoice surcharge) succeeds!
	if _, err := svc.UpdateOrderInvoiceStatus(created.ID, constants.OrderInvoiceStatusVoided); err != nil {
		t.Fatalf("void invoice: %v", err)
	}
	refundedOrder, _, err := refundSvc.AdminManualRefund(orderrefund.AdminManualRefundInput{
		OrderID: created.ID,
		Amount:  money.FromDecimal(decimal.RequireFromString("173.80")),
		Remark:  "full refund after void",
	})
	if err != nil {
		t.Fatalf("expected refund after voided invoice to succeed, got %v", err)
	}
	if refundedOrder.Status != constants.OrderStatusRefunded {
		t.Fatalf("expected refunded status, got %q", refundedOrder.Status)
	}
}
