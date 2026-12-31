package invoice_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/container"
	orderwiring "github.com/dujiao-next/internal/bootstrap/order"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/i18n"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	notificationcontract "github.com/dujiao-next/internal/modules/notification/contract"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	orderrefund "github.com/dujiao-next/internal/modules/order/application/refund"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	ordergormstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	orderpresenter "github.com/dujiao-next/internal/modules/order/transport/presenter"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	promotiongormstore "github.com/dujiao-next/internal/modules/promotion/infrastructure/gormstore"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type invoiceTestQueue struct{}

func (invoiceTestQueue) Enabled() bool                                  { return true }
func (invoiceTestQueue) EnqueueTimeoutCancel(uint, time.Duration) error { return nil }
func (invoiceTestQueue) EnqueueStatusEmail(uint, string) error          { return nil }

func TestChatGPTBillingUsesCurrentProductSetting(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&productdomain.Product{}, &orderdomain.Order{}, &orderdomain.OrderItem{}, &fulfillmentdomain.Fulfillment{}); err != nil {
		t.Fatal(err)
	}
	product := productdomain.Product{Slug: "subscription", TitleJSON: jsonmap.JSON{"en-US": "Subscription"}, InvoiceEnabled: new(false)}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	store := ordergormstore.New(db, "test-guest-credential-secret-with-32-bytes")
	service := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: store, ProductStore: productgormstore.NewProductStore(db)})
	now := time.Now()
	for i, kind := range []string{constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeAvanfinity, constants.FulfillmentTypeQuefaHosted, constants.FulfillmentTypeManual} {
		no := fmt.Sprintf("billing-%d", i)
		parent := orderdomain.Order{OrderNo: no, Status: constants.OrderStatusCompleted, PaidAt: &now, UserID: uint(i)}
		if i == 0 {
			parent.GuestEmail, parent.GuestPassword = "guest@example.com", "test-password"
		}
		if err := store.Create(&parent, nil); err != nil {
			t.Fatal(err)
		}
		child := orderdomain.Order{OrderNo: no + "-1", ParentID: &parent.ID, Status: parent.Status, PaidAt: &now, UserID: parent.UserID}
		if err := store.Create(&child, []orderdomain.OrderItem{{ProductID: product.ID, TitleJSON: product.TitleJSON, FulfillmentType: kind, Quantity: 1}}); err != nil {
			t.Fatal(err)
		}
		check := func(want bool) {
			t.Helper()
			var order *orderdomain.Order
			var err error
			if i == 0 {
				order, err = service.GetOrderByGuestOrderNoForTenant(reseller.TenantContext{}, no, parent.GuestEmail, "test-password")
			} else {
				order, err = service.GetOrderByUserOrderNoForTenant(reseller.TenantContext{}, no, parent.UserID)
			}
			if err != nil || order == nil || orderpresenter.NewOrderDetailTruncated(order).ChatGPTBilling != want {
				t.Fatalf("%s: want billing %v, query error %v", kind, want, err)
			}
		}
		check(kind != constants.FulfillmentTypeManual)
		for _, enabled := range []bool{false, true} {
			if err := db.Model(&product).Update("chatgpt_billing_enabled", enabled).Error; err != nil {
				t.Fatal(err)
			}
			check(enabled && kind != constants.FulfillmentTypeManual)
		}
	}
}

func TestAdminOrderInvoiceStatusFilter(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:invoice_filter_%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&orderdomain.Order{}, &orderdomain.OrderItem{}, &fulfillmentdomain.Fulfillment{}); err != nil {
		t.Fatal(err)
	}
	orders := []orderdomain.Order{
		{OrderNo: "unrequested", Status: "completed"},
		{OrderNo: "waiting", Status: "completed", InvoiceRequested: true, InvoiceStatus: "pending"},
		{OrderNo: "legacy", Status: "paid", InvoiceRequested: true},
		{OrderNo: "issued", Status: "completed", InvoiceRequested: true, InvoiceStatus: "issued"},
		{OrderNo: "voided", Status: "completed", InvoiceRequested: true, InvoiceStatus: "voided"},
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatal(err)
	}
	child := orderdomain.Order{OrderNo: "child", ParentID: &orders[0].ID, Status: "completed", InvoiceRequested: true, InvoiceStatus: "pending"}
	if err := db.Create(&child).Error; err != nil {
		t.Fatal(err)
	}
	store := ordergormstore.New(db, "test-guest-credential-secret-with-32-bytes")
	service := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: store})
	handlers := orderwiring.New(&container.Container{OrderStore: store, OrderService: service})
	router := gin.New()
	orderhttp.RegisterAdminRoutes(router.Group("/admin"), handlers.Admin)

	check := func(query string, code, total int, want string) {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/admin/orders?page_size=1&"+query, nil))
		var result struct {
			Code       int                            `json:"status_code"`
			Data       []orderhttp.AdminOrderListItem `json:"data"`
			Pagination struct {
				Total int `json:"total"`
			} `json:"pagination"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Code != code || result.Pagination.Total != total {
			t.Fatalf("query %q: %v, %s", query, err, rec.Body.String())
		}
		if want == "" && len(result.Data) != 0 || want != "" && (len(result.Data) != 1 || result.Data[0].OrderNo != want) {
			t.Fatalf("query %q: want order %q, got %s", query, want, rec.Body.String())
		}
	}
	check("", 0, 5, "voided")
	check("invoice_status=pending", 0, 2, "legacy")
	check("invoice_status=pending&page=2", 0, 2, "waiting")
	check("invoice_status=pending&status=completed", 0, 1, "waiting")
	check("invoice_status=issued", 0, 1, "issued")
	check("invoice_status=issued&status=paid", 0, 0, "")
	check("invoice_status=invalid", 400, 0, "")
	check("invoice_status=pending&invoice_status=issued", 400, 0, "")
	if _, err := service.UpdateOrderInvoiceStatus(orders[1].ID, constants.OrderInvoiceStatusIssued); err != nil {
		t.Fatal(err)
	}
	check("invoice_status=pending", 0, 1, "legacy")
	check("invoice_status=issued&order_no=waiting", 0, 1, "waiting")
}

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
	plain, err := svc.PreviewGuestOrder(orderapp.CreateGuestOrderInput{
		Items: []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
	})
	if err != nil || !plain.InvoiceAllowed || plain.InvoiceRequested {
		t.Fatalf("product eligibility must be independent of the site switch: %+v, %v", plain, err)
	}
	if _, err := svc.PreviewOrder(orderapp.CreateOrderInput{
		UserID:           user.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
	}); !errors.Is(err, orderapp.ErrInvoiceDisabled) {
		t.Fatalf("expected ErrInvoiceDisabled when invoice_config disabled, got %v", err)
	}

	// 2. Enable invoicing with the public menu hidden, 10% rate and min_amount 100.
	if _, err := settingSvc.Update(constants.SettingKeySiteConfig, map[string]interface{}{
		"invoice_config": map[string]interface{}{
			"enabled":                true,
			"show_menu_entry":        false,
			"surcharge_rate_percent": 10,
			"min_amount":             100,
		},
	}); err != nil {
		t.Fatalf("enable invoice config: %v", err)
	}

	// 3. Preview returns exact gross-up surcharge: ceil(158.00 / (1 - 0.10), 2dp) = 175.56 -> fee 17.56.
	preview, err := svc.PreviewOrder(orderapp.CreateOrderInput{
		UserID:           user.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
	})
	if err != nil {
		t.Fatalf("preview order with invoice: %v", err)
	}
	if !preview.InvoiceAllowed || !preview.InvoiceRequested || !preview.InvoiceFeeAmount.Decimal.Equal(decimal.RequireFromString("17.56")) || !preview.TotalAmount.Decimal.Equal(decimal.RequireFromString("175.56")) {
		t.Fatalf("unexpected preview amounts: requested=%v fee=%s total=%s", preview.InvoiceRequested, preview.InvoiceFeeAmount.String(), preview.TotalAmount.String())
	}

	// 4. Create rejects missing title/tax_no/email.
	if _, err := svc.CreateOrder(orderapp.CreateOrderInput{
		UserID:           user.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
		InvoiceInfo:      jsonmap.JSON{"title": "测试公司", "tax_no": "91110105MA0012345X"},
	}); !errors.Is(err, orderapp.ErrInvoiceInfoInvalid) {
		t.Fatalf("expected ErrInvoiceInfoInvalid for missing email, got %v", err)
	}
	if _, err := svc.CreateOrder(orderapp.CreateOrderInput{
		UserID:           user.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
		InvoiceInfo:      jsonmap.JSON{"title": "测试公司", "email": "finance@example.com"},
	}); !errors.Is(err, orderapp.ErrInvoiceInfoInvalid) {
		t.Fatalf("expected ErrInvoiceInfoInvalid for normal invoice missing tax_no, got %v", err)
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
	if !created.InvoiceFeeAmount.Decimal.Equal(decimal.RequireFromString("17.56")) || !created.TotalAmount.Decimal.Equal(decimal.RequireFromString("175.56")) {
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

	// Verify TEXT-typed SQL values (as returned by PostgreSQL text columns via pgx and SQLite TEXT) scan back intact.
	if err := db.Exec(`UPDATE orders SET invoice_info_json = CAST(invoice_info_json AS TEXT) WHERE id = ?`, created.ID).Error; err != nil {
		t.Fatalf("cast invoice_info_json to text: %v", err)
	}
	reloadedFromText, err := svc.GetOrderForAdmin(created.ID)
	if err != nil || reloadedFromText == nil {
		t.Fatalf("reload order after text cast: %v", err)
	}
	if reloadedFromText.InvoiceInfoJSON["title"] != "示例科技有限公司" || reloadedFromText.InvoiceInfoJSON["email"] != "finance@example.com" {
		t.Fatalf("expected invoice_info_json decoded from TEXT column, got %#v", reloadedFromText.InvoiceInfoJSON)
	}

	// Disabling the product affects new checkouts, not the existing paid invoice request.
	if err := db.Model(&prod).Update("invoice_enabled", false).Error; err != nil {
		t.Fatal(err)
	}
	t.Run("product invoice restrictions", func(t *testing.T) {
		other := prod
		other.ID, other.Slug, other.InvoiceEnabled = 0, "allows-invoice", new(true)
		if err := db.Create(&other).Error; err != nil {
			t.Fatal(err)
		}
		otherSKU := sku
		otherSKU.ID, otherSKU.ProductID = 0, other.ID
		if err := db.Create(&otherSKU).Error; err != nil {
			t.Fatal(err)
		}
		allowed := orderhttp.OrderItemRequest{ProductID: other.ID, SKUID: otherSKU.ID, Quantity: 1}
		blocked := orderhttp.OrderItemRequest{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}
		handlers := orderwiring.New(&container.Container{OrderStore: orderStore, OrderService: svc})
		post := func(handler gin.HandlerFunc, items []orderhttp.OrderItemRequest, requestInvoice bool, lang string) []byte {
			t.Helper()
			payload, err := json.Marshal(orderhttp.CreateGuestOrderRequest{
				Email: "guest@example.com", OrderPassword: "order-password", Items: items,
				InvoiceRequested: requestInvoice, InvoiceInfo: jsonmap.JSON{"title": "Example", "tax_no": "91110105MA0012345X", "email": "billing@example.com"},
			})
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(rec)
			ctx.Set("user_id", user.ID)
			ctx.Request = httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(payload))
			ctx.Request.Header.Set("X-Lang", lang)
			handler(ctx)
			return rec.Body.Bytes()
		}
		for _, tc := range []struct {
			items []orderhttp.OrderItemRequest
			want  bool
		}{
			{[]orderhttp.OrderItemRequest{allowed}, true},
			{[]orderhttp.OrderItemRequest{blocked}, false},
			{[]orderhttp.OrderItemRequest{allowed, blocked}, false},
		} {
			body := post(handlers.Preview.PreviewGuestOrder, tc.items, false, "zh-CN")
			var preview struct {
				Code int `json:"status_code"`
				Data struct {
					InvoiceAllowed *bool `json:"invoice_allowed"`
				} `json:"data"`
			}
			if err := json.Unmarshal(body, &preview); err != nil || preview.Code != 0 || preview.Data.InvoiceAllowed == nil || *preview.Data.InvoiceAllowed != tc.want {
				t.Fatalf("expected invoice_allowed=%v on plain preview, got %s", tc.want, body)
			}
			if tc.want {
				continue
			}
			for _, endpoint := range []struct {
				handler gin.HandlerFunc
				locale  string
			}{
				{handlers.Preview.PreviewGuestOrder, "zh-CN"}, {handlers.Create.CreateGuestOrder, "zh-TW"}, {handlers.Create.CreateGuestOrderAndPay, "en-US"},
				{handlers.Preview.PreviewOrder, "en-US"}, {handlers.Create.CreateOrder, "zh-CN"}, {handlers.Create.CreateOrderAndPay, "zh-TW"},
			} {
				body := post(endpoint.handler, tc.items, true, endpoint.locale)
				var result response.Response
				if err := json.Unmarshal(body, &result); err != nil || result.StatusCode != response.CodeBadRequest || result.Msg != i18n.T(endpoint.locale, "error.product_invoice_disabled") {
					t.Fatalf("expected translated product invoice rejection, got %s", body)
				}
			}
		}
		mixed, err := svc.CreateOrder(orderapp.CreateOrderInput{
			UserID: user.ID,
			Items: []orderapp.CreateOrderItem{
				{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1},
				{ProductID: other.ID, SKUID: otherSKU.ID, Quantity: 1},
			},
		})
		if err != nil || len(mixed.Children) != 2 || mixed.InvoiceRequested || !mixed.InvoiceFeeAmount.Decimal.IsZero() || !mixed.TotalAmount.Decimal.Equal(decimal.NewFromInt(316)) {
			t.Fatalf("mixed checkout without invoice: %+v, %v", mixed, err)
		}
	})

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
		Amount:  money.FromDecimal(decimal.RequireFromString("175.56")),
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
		Amount:  money.FromDecimal(decimal.RequireFromString("175.56")),
		Remark:  "full refund after void",
	})
	if err != nil {
		t.Fatalf("expected refund after voided invoice to succeed, got %v", err)
	}
	if refundedOrder.Status != constants.OrderStatusRefunded {
		t.Fatalf("expected refunded status, got %q", refundedOrder.Status)
	}

	t.Run("invoice premium applies once to discounted goods before tax", func(t *testing.T) {
		require.NoError(t, db.Model(&prod).Update("invoice_enabled", true).Error)
		require.NoError(t, db.Create(&promotiondomain.Promotion{
			Name: "invoice discount", ScopeType: constants.ScopeTypeProduct, ScopeRefID: prod.ID,
			Type: constants.PromotionTypeFixed, Value: money.FromDecimal(decimal.NewFromInt(58)), IsActive: true,
		}).Error)
		setRates := func(premium, minimum int) {
			t.Helper()
			_, err := settingSvc.Update(constants.SettingKeySiteConfig, map[string]any{
				"invoice_config": map[string]any{
					"enabled": true, "premium_rate_percent": premium, "surcharge_rate_percent": 6, "min_amount": minimum,
				},
			})
			require.NoError(t, err)
		}
		setRates(10, 101)
		input := orderapp.CreateOrderInput{
			UserID: user.ID, Items: []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
			InvoiceInfo: jsonmap.JSON{
				"title": "Example Co", "tax_no": "EXAMPLE123456789", "email": "billing@example.test",
				"premium_rate_percent": "0.00", "premium_amount": "0.00", "tax_amount": "0.01",
			},
		}
		plain, err := svc.PreviewOrder(input)
		require.NoError(t, err)
		require.Equal(t, "100.00", plain.TotalAmount.StringFixed(2))
		require.True(t, plain.InvoicePremiumAmount.IsZero() && plain.InvoiceTaxAmount.IsZero() && plain.InvoiceFeeAmount.IsZero())
		input.InvoiceRequested = true
		_, err = svc.PreviewOrder(input)
		require.ErrorIs(t, err, orderapp.ErrInvoiceMinAmountNotMet)

		setRates(10, 100)
		quote, err := svc.PreviewOrder(input)
		require.NoError(t, err)
		require.Equal(t, "10.00", quote.InvoicePremiumRatePercent.StringFixed(2))
		require.Equal(t, "10.00", quote.InvoicePremiumAmount.StringFixed(2))
		require.Equal(t, "6.00", quote.InvoiceFeeRatePercent.StringFixed(2))
		require.Equal(t, "7.03", quote.InvoiceTaxAmount.StringFixed(2))
		require.Equal(t, "17.03", quote.InvoiceFeeAmount.StringFixed(2))
		require.Equal(t, "117.03", quote.TotalAmount.StringFixed(2))

		invoiced, err := svc.CreateOrder(input)
		require.NoError(t, err)
		require.Equal(t, "117.03", invoiced.TotalAmount.StringFixed(2))
		require.Equal(t, "17.03", invoiced.InvoiceFeeAmount.StringFixed(2))
		require.Len(t, invoiced.Children, 1)
		require.Equal(t, "100.00", invoiced.Children[0].TotalAmount.StringFixed(2))
		setRates(0, 0)
		saved, err := svc.GetOrderForAdmin(invoiced.ID)
		require.NoError(t, err)
		detail := orderpresenter.NewOrderDetail(saved)
		require.Equal(t, "10.00", detail.InvoiceInfo["premium_rate_percent"])
		require.Equal(t, "10.00", detail.InvoiceInfo["premium_amount"])
		require.Equal(t, "7.03", detail.InvoiceInfo["tax_amount"])
		require.NotEqual(t, input.InvoiceInfo["tax_no"], detail.InvoiceInfo["tax_no"])

		// The discounted item and a second full-price item share one order cap.
		other := prod
		other.ID, other.Slug = 0, "second-plan"
		require.NoError(t, db.Create(&other).Error)
		otherSKU := sku
		otherSKU.ID, otherSKU.ProductID = 0, other.ID
		require.NoError(t, db.Create(&otherSKU).Error)
		_, err = settingSvc.Update(constants.SettingKeySiteConfig, map[string]any{
			"invoice_config": map[string]any{
				"enabled": true, "premium_rate_percent": 10, "premium_max_amount": 5.20, "surcharge_rate_percent": 6,
			},
		})
		require.NoError(t, err)
		input.Items = append(input.Items, orderapp.CreateOrderItem{ProductID: other.ID, SKUID: otherSKU.ID, Quantity: 1})
		input.InvoiceInfo["premium_max_amount"] = "0.01"
		capped, err := svc.PreviewOrder(input)
		require.NoError(t, err)
		require.Equal(t, "5.20", capped.InvoicePremiumAmount.StringFixed(2))
		require.Equal(t, "16.80", capped.InvoiceTaxAmount.StringFixed(2))
		require.Equal(t, "280.00", capped.TotalAmount.StringFixed(2))
		mixed, err := svc.CreateOrder(input)
		require.NoError(t, err)
		require.Len(t, mixed.Children, 2)
		require.Equal(t, "280.00", mixed.TotalAmount.StringFixed(2))
		require.Equal(t, "22.00", mixed.InvoiceFeeAmount.StringFixed(2))
		require.Equal(t, "5.20", mixed.InvoiceInfoJSON["premium_amount"])
		require.Equal(t, "16.80", mixed.InvoiceInfoJSON["tax_amount"])
	})
}

type invoiceTestOrderQuery struct {
	svc *orderapp.OrderService
}

func (q invoiceTestOrderQuery) ListOrdersForAdmin(orderhttp.OrderListFilter) ([]orderdomain.Order, int64, error) {
	return nil, 0, nil
}
func (q invoiceTestOrderQuery) GetOrderForAdmin(id uint) (*orderdomain.Order, error) {
	o, err := q.svc.GetOrderForAdmin(id)
	if errors.Is(err, orderapp.ErrOrderNotFound) {
		return nil, orderhttp.ErrOrderNotFound
	}
	return o, err
}
func (q invoiceTestOrderQuery) UpdateOrderStatus(id uint, status string) (*orderdomain.Order, error) {
	return q.svc.UpdateOrderStatus(id, status)
}
func (q invoiceTestOrderQuery) UpdateOrderInvoiceStatus(id uint, status string) (*orderdomain.Order, error) {
	return q.svc.UpdateOrderInvoiceStatus(id, status)
}
func (q invoiceTestOrderQuery) UpdateOrderInvoiceInfo(id uint, input orderhttp.UpdateOrderInvoiceInfoInput) (*orderdomain.Order, error) {
	o, err := q.svc.UpdateOrderInvoiceInfo(id, orderapp.UpdateOrderInvoiceInfoInput{
		InvoiceType: input.InvoiceType,
		Title:       input.Title,
		TaxNo:       input.TaxNo,
		Email:       input.Email,
		Remark:      input.Remark,
	})
	switch {
	case errors.Is(err, orderapp.ErrOrderNotFound):
		return nil, orderhttp.ErrOrderNotFound
	case errors.Is(err, orderapp.ErrOrderInvoiceStatusInvalid):
		return nil, orderhttp.ErrOrderInvoiceStatusInvalid
	case errors.Is(err, orderapp.ErrInvoiceInfoInvalid):
		return nil, orderhttp.ErrInvoiceInfoInvalid
	default:
		return o, err
	}
}
func (q invoiceTestOrderQuery) UpdateOrderInvoiceReissue(id uint, enabled bool, channelIDs []uint) (*orderdomain.Order, error) {
	o, err := q.svc.UpdateOrderInvoiceReissue(id, enabled, channelIDs)
	switch {
	case errors.Is(err, orderapp.ErrOrderNotFound):
		return nil, orderhttp.ErrOrderNotFound
	case errors.Is(err, orderapp.ErrOrderInvoiceStatusInvalid):
		return nil, orderhttp.ErrOrderInvoiceStatusInvalid
	default:
		return o, err
	}
}
func (q invoiceTestOrderQuery) ListOrdersByUserForTenant(reseller.TenantContext, orderhttp.UserOrderListFilter) ([]orderdomain.Order, int64, error) {
	return nil, 0, nil
}
func (q invoiceTestOrderQuery) StatsOrdersByUserForTenant(reseller.TenantContext, orderhttp.UserOrderListFilter) (map[string]int64, error) {
	return nil, nil
}
func (q invoiceTestOrderQuery) GetOrderByUserOrderNoForTenant(tenant reseller.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error) {
	o, err := q.svc.GetOrderByUserOrderNoForTenant(tenant, orderNo, userID)
	if errors.Is(err, orderapp.ErrOrderNotFound) {
		return nil, orderhttp.ErrOrderNotFound
	}
	return o, err
}
func (q invoiceTestOrderQuery) GetUserOrderSnapshotForTenant(tenant reseller.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error) {
	return q.svc.GetUserOrderSnapshotForTenant(tenant, orderNo, userID)
}
func (q invoiceTestOrderQuery) GetAnyOrderByUserOrderNoForTenant(tenant reseller.TenantContext, orderNo string, userID uint) (*orderdomain.Order, error) {
	o, err := q.svc.GetAnyOrderByUserOrderNoForTenant(tenant, orderNo, userID)
	if errors.Is(err, orderapp.ErrOrderNotFound) {
		return nil, orderhttp.ErrOrderNotFound
	}
	return o, err
}
func (q invoiceTestOrderQuery) CancelOrder(id uint, userID uint) (*orderdomain.Order, error) {
	return q.svc.CancelOrder(id, userID)
}
func (q invoiceTestOrderQuery) ListOrdersByGuestForTenant(reseller.TenantContext, string, string, int, int) ([]orderdomain.Order, int64, error) {
	return nil, 0, nil
}
func (q invoiceTestOrderQuery) GetOrderByGuestOrderNoForTenant(tenant reseller.TenantContext, orderNo, email, password string) (*orderdomain.Order, error) {
	o, err := q.svc.GetOrderByGuestOrderNoForTenant(tenant, orderNo, email, password)
	if errors.Is(err, orderapp.ErrGuestOrderNotFound) {
		return nil, orderhttp.ErrGuestOrderNotFound
	}
	return o, err
}
func (q invoiceTestOrderQuery) GetAnyOrderByGuestOrderNoForTenant(tenant reseller.TenantContext, orderNo, email, password string) (*orderdomain.Order, error) {
	o, err := q.svc.GetAnyOrderByGuestOrderNoForTenant(tenant, orderNo, email, password)
	if errors.Is(err, orderapp.ErrGuestOrderNotFound) {
		return nil, orderhttp.ErrGuestOrderNotFound
	}
	return o, err
}

func TestOrderInvoiceFileUploadDownloadResendAndMasking(t *testing.T) {
	gin.SetMode(gin.TestMode)
	dsn := fmt.Sprintf("file:order_invoice_file_%d?mode=memory&cache=shared", time.Now().UnixNano())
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
	if _, err := settingSvc.Update(constants.SettingKeySiteConfig, map[string]interface{}{
		"invoice_config": map[string]interface{}{
			"enabled":                true,
			"surcharge_rate_percent": 10,
			"min_amount":             0,
		},
	}); err != nil {
		t.Fatalf("enable invoice config: %v", err)
	}

	cat := categorydomain.Category{Slug: "ai", NameJSON: jsonmap.JSON{"zh-CN": "AI"}, CreatedAt: now}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}
	prod := productdomain.Product{
		CategoryID:      cat.ID,
		Slug:            "pro-plan",
		TitleJSON:       jsonmap.JSON{"zh-CN": "Pro 套餐"},
		PriceAmount:     money.FromDecimal(decimal.RequireFromString("200.00")),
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
		PriceAmount:      money.FromDecimal(decimal.RequireFromString("200.00")),
		IsActive:         true,
		ManualStockTotal: constants.ManualStockUnlimited,
		CreatedAt:        now,
		UpdatedAt:        now,
	}
	if err := db.Create(&sku).Error; err != nil {
		t.Fatalf("create sku: %v", err)
	}
	owner := userdomain.User{Email: "owner@example.com", PasswordHash: "hash", Status: "active", Locale: "zh-CN", CreatedAt: now, UpdatedAt: now}
	otherUser := userdomain.User{Email: "other@example.com", PasswordHash: "hash", Status: "active", Locale: "en-US", CreatedAt: now, UpdatedAt: now}
	if err := db.Create(&owner).Error; err != nil {
		t.Fatalf("create owner: %v", err)
	}
	if err := db.Create(&otherUser).Error; err != nil {
		t.Fatalf("create other user: %v", err)
	}

	orderStore := ordergormstore.New(db, "sqlite")
	uStore := userstore.New(db)
	orderSvc := orderapp.NewOrderService(orderapp.OrderServiceOptions{
		OrderStore:      orderStore,
		UserStore:       uStore,
		ProductStore:    productgormstore.NewProductStore(db),
		ProductSKUStore: productgormstore.NewSKUStore(db),
		PromotionRepo:   promotiongormstore.New(db),
		Queue:           invoiceTestQueue{},
		SettingService:  settingSvc,
		ExpireMinutes:   15,
	})

	memberOrder, err := orderSvc.CreateOrder(orderapp.CreateOrderInput{
		UserID:           owner.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
		InvoiceInfo: jsonmap.JSON{
			"title":  "示例科技有限公司",
			"tax_no": "91110105MA0012345X",
			"email":  "finance@example.com",
		},
	})
	if err != nil {
		t.Fatalf("create member order: %v", err)
	}

	guestOrder, err := orderSvc.CreateGuestOrder(orderapp.CreateGuestOrderInput{
		Email:            "guest@example.com",
		OrderPassword:    "secret123",
		Locale:           "en-US",
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		InvoiceRequested: true,
		InvoiceInfo: jsonmap.JSON{
			"title":  "Guest Corp",
			"tax_no": "91110105MA0054321X",
			"email":  "guest-billing@example.com",
		},
	})
	if err != nil {
		t.Fatalf("create guest order: %v", err)
	}

	storageDir := t.TempDir()
	var sentEmails []struct {
		to     string
		input  notificationcontract.InvoiceEmailInput
		locale string
	}
	var nextSendErr error
	deliveryMgr := orderwiring.NewInvoiceDeliveryManager(orderwiring.InvoiceDeliveryOptions{
		StorageRoot:    storageDir,
		OrderStore:     orderStore,
		UserStore:      uStore,
		SettingService: settingSvc,
		CustomEmailSender: func(toEmail string, input notificationcontract.InvoiceEmailInput, locale string) error {
			if nextSendErr != nil {
				return nextSendErr
			}
			sentEmails = append(sentEmails, struct {
				to     string
				input  notificationcontract.InvoiceEmailInput
				locale string
			}{to: toEmail, input: input, locale: locale})
			return nil
		},
	})

	// 1. Reject invalid file magic bytes.
	if _, err := deliveryMgr.UploadInvoiceFile(context.Background(), orderhttp.InvoiceUploadInput{
		OrderID:  memberOrder.ID,
		FileName: "fake.pdf",
		Data:     []byte("not a real pdf"),
	}); !errors.Is(err, orderhttp.ErrInvoiceFileInvalid) {
		t.Fatalf("expected ErrInvoiceFileInvalid for spoofed PDF, got %v", err)
	}

	// 2. Upload valid PDF -> auto-mark issued + email sent + masked presenter hides storage key.
	pdfV1 := []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
	res1, err := deliveryMgr.UploadInvoiceFile(context.Background(), orderhttp.InvoiceUploadInput{
		OrderID:        memberOrder.ID,
		FileName:       "电子发票-001.pdf",
		Data:           pdfV1,
		AutoMarkIssued: true,
		SendEmail:      true,
	})
	if err != nil {
		t.Fatalf("upload pdf v1 failed: %v", err)
	}
	if !res1.EmailSent || res1.EmailError != "" {
		t.Fatalf("expected EmailSent=true, got sent=%v err=%q", res1.EmailSent, res1.EmailError)
	}
	if res1.Order.InvoiceStatus != constants.OrderInvoiceStatusIssued {
		t.Fatalf("expected auto-marked issued, got %q", res1.Order.InvoiceStatus)
	}
	if len(sentEmails) != 1 || sentEmails[0].to != "finance@example.com" || sentEmails[0].locale != "zh-CN" || !bytes.Equal(sentEmails[0].input.AttachmentData, pdfV1) {
		t.Fatalf("unexpected email capture: %+v", sentEmails)
	}
	storageKeyV1, _ := res1.Order.InvoiceInfoJSON["file_storage_key"].(string)
	if storageKeyV1 == "" {
		t.Fatalf("expected file_storage_key persisted")
	}
	if _, statErr := os.Stat(filepath.Join(storageDir, filepath.FromSlash(storageKeyV1))); statErr != nil {
		t.Fatalf("expected invoice file stored privately in storageDir: %v", statErr)
	}

	// Buyer presenter must expose has_file & file_name without leaking file_storage_key or email_sent_to.
	masked := orderpresenter.NewOrderDetail(res1.Order)
	if masked.InvoiceInfo["has_file"] != true || masked.InvoiceInfo["file_name"] != "电子发票-001.pdf" {
		t.Fatalf("expected has_file=true and file_name in buyer view, got %+v", masked.InvoiceInfo)
	}
	if _, leaked := masked.InvoiceInfo["file_storage_key"]; leaked {
		t.Fatalf("file_storage_key must never leak to buyer presenter")
	}
	if _, leaked := masked.InvoiceInfo["email_sent_to"]; leaked {
		t.Fatalf("unmasked email_sent_to must never leak to buyer presenter")
	}

	// 3. Replace PDF when SMTP fails -> file saved, old file removed, EmailSent=false, then Resend succeeds.
	nextSendErr = notificationcontract.ErrEmailServiceDisabled
	pdfV2 := []byte("%PDF-1.7\n%revised invoice\n%%EOF\n")
	res2, err := deliveryMgr.UploadInvoiceFile(context.Background(), orderhttp.InvoiceUploadInput{
		OrderID:        memberOrder.ID,
		FileName:       "电子发票-002.pdf",
		Data:           pdfV2,
		AutoMarkIssued: true,
		SendEmail:      true,
	})
	if err != nil {
		t.Fatalf("upload pdf v2 should succeed even if SMTP fails, got %v", err)
	}
	if res2.EmailSent || res2.EmailError == "" {
		t.Fatalf("expected EmailSent=false with error message, got sent=%v err=%q", res2.EmailSent, res2.EmailError)
	}
	if _, statErr := os.Stat(filepath.Join(storageDir, filepath.FromSlash(storageKeyV1))); !os.IsNotExist(statErr) {
		t.Fatalf("expected replaced old invoice file to be deleted, stat err=%v", statErr)
	}

	nextSendErr = nil
	resendRes, err := deliveryMgr.ResendInvoiceEmail(context.Background(), memberOrder.ID)
	if err != nil || !resendRes.EmailSent {
		t.Fatalf("resend invoice email failed: res=%+v err=%v", resendRes, err)
	}
	if len(sentEmails) != 2 || !bytes.Equal(sentEmails[1].input.AttachmentData, pdfV2) {
		t.Fatalf("expected resend to attach latest pdfV2, got %d emails", len(sentEmails))
	}

	// 4. Upload PDF for guest order too.
	if _, err := deliveryMgr.UploadInvoiceFile(context.Background(), orderhttp.InvoiceUploadInput{
		OrderID:        guestOrder.ID,
		FileName:       "guest-invoice.pdf",
		Data:           pdfV1,
		AutoMarkIssued: true,
		SendEmail:      true,
	}); err != nil {
		t.Fatalf("upload guest invoice failed: %v", err)
	}

	// 5. Verify HTTP download handlers (member owner, wrong user, guest valid/invalid, admin upload + download).
	query := invoiceTestOrderQuery{svc: orderSvc}
	userHandler := orderhttp.NewUserHandler(query, nil, nil, nil, nil)
	userHandler.SetInvoiceFileReader(deliveryMgr.ReadInvoiceFileByOrder)
	guestHandler := orderhttp.NewGuestHandler(query, nil, nil)
	guestHandler.SetInvoiceFileReader(deliveryMgr.ReadInvoiceFileByOrder)

	router := gin.New()
	router.GET("/user/orders/:order_no/invoice-file", func(c *gin.Context) {
		if uid := c.GetHeader("X-Test-User-ID"); uid == "owner" {
			c.Set("user_id", owner.ID)
		} else {
			c.Set("user_id", otherUser.ID)
		}
		userHandler.DownloadInvoiceFile(c)
	})
	router.GET("/guest/orders/:order_no/invoice-file", guestHandler.DownloadGuestInvoiceFile)

	// Member owner downloads issued invoice -> 200 with pdfV2.
	req := httptest.NewRequest(http.MethodGet, "/user/orders/"+memberOrder.OrderNo+"/invoice-file", nil)
	req.Header.Set("X-Test-User-ID", "owner")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), pdfV2) {
		t.Fatalf("expected 200 + pdfV2 for member owner, got code=%d len=%d", rec.Code, rec.Body.Len())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("expected nosniff header")
	}

	// Different member cannot download owner's invoice -> business 404 envelope, no PDF leaked.
	reqOther := httptest.NewRequest(http.MethodGet, "/user/orders/"+memberOrder.OrderNo+"/invoice-file", nil)
	reqOther.Header.Set("X-Test-User-ID", "other")
	recOther := httptest.NewRecorder()
	router.ServeHTTP(recOther, reqOther)
	if bytes.Equal(recOther.Body.Bytes(), pdfV2) || !strings.Contains(recOther.Body.String(), `"status_code":404`) {
		t.Fatalf("expected 404 envelope for non-owner user, got code=%d body=%s", recOther.Code, recOther.Body.String())
	}

	// Voided invoice cannot be downloaded by buyer.
	if _, err := orderSvc.UpdateOrderInvoiceStatus(memberOrder.ID, constants.OrderInvoiceStatusVoided); err != nil {
		t.Fatalf("void invoice: %v", err)
	}
	reqVoided := httptest.NewRequest(http.MethodGet, "/user/orders/"+memberOrder.OrderNo+"/invoice-file", nil)
	reqVoided.Header.Set("X-Test-User-ID", "owner")
	recVoided := httptest.NewRecorder()
	router.ServeHTTP(recVoided, reqVoided)
	if bytes.Equal(recVoided.Body.Bytes(), pdfV2) || !strings.Contains(recVoided.Body.String(), `"status_code":404`) {
		t.Fatalf("expected 404 envelope for voided invoice download, got code=%d body=%s", recVoided.Code, recVoided.Body.String())
	}

	// Guest downloads with valid Guest Authorization header -> 200 with pdfV1.
	guestToken := base64.RawURLEncoding.EncodeToString([]byte("guest@example.com\nsecret123"))
	reqGuest := httptest.NewRequest(http.MethodGet, "/guest/orders/"+guestOrder.OrderNo+"/invoice-file", nil)
	reqGuest.Header.Set("Authorization", "Guest "+guestToken)
	recGuest := httptest.NewRecorder()
	router.ServeHTTP(recGuest, reqGuest)
	if recGuest.Code != http.StatusOK || !bytes.Equal(recGuest.Body.Bytes(), pdfV1) {
		t.Fatalf("expected 200 + pdfV1 for guest buyer, got code=%d body=%s", recGuest.Code, recGuest.Body.String())
	}

	// Verify multipart HTTP upload handler parses file & form flags cleanly.
	var bodyBuf bytes.Buffer
	mw := multipart.NewWriter(&bodyBuf)
	fw, _ := mw.CreateFormFile("file", "http-upload.pdf")
	_, _ = fw.Write(pdfV1)
	_ = mw.WriteField("auto_mark_issued", "true")
	_ = mw.WriteField("send_email", "false")
	_ = mw.Close()

	// Exercise AdminUploadOrderInvoiceFile via gin context.
	adminHandler := &orderhttp.AdminHandler{}
	adminHandler.SetInvoiceDelivery(deliveryMgr)
	adminRouter := gin.New()
	adminRouter.POST("/admin/orders/:id/invoice-file", adminHandler.AdminUploadOrderInvoiceFile)
	reqUpload := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/admin/orders/%d/invoice-file", memberOrder.ID), &bodyBuf)
	reqUpload.Header.Set("Content-Type", mw.FormDataContentType())
	recUpload := httptest.NewRecorder()
	adminRouter.ServeHTTP(recUpload, reqUpload)
	if recUpload.Code != http.StatusOK {
		t.Fatalf("admin multipart upload failed: code=%d body=%s", recUpload.Code, recUpload.Body.String())
	}
	var uploadResp struct {
		Data struct {
			EmailSent bool `json:"email_sent"`
			Order     struct {
				InvoiceStatus string `json:"invoice_status"`
			} `json:"order"`
		} `json:"data"`
	}
	if err := json.Unmarshal(recUpload.Body.Bytes(), &uploadResp); err != nil {
		t.Fatalf("unmarshal upload response: %v", err)
	}
	if uploadResp.Data.EmailSent || uploadResp.Data.Order.InvoiceStatus != constants.OrderInvoiceStatusIssued || !strings.Contains(recUpload.Body.String(), "http-upload.pdf") {
		t.Fatalf("unexpected upload response: %s", recUpload.Body.String())
	}

	// Admin updates invoice info manually -> updates invoice_type/title/tax_no/email/remark while preserving uploaded file metadata.
	// Both normal and special VAT invoices require a non-empty tax_no.
	if _, err := orderSvc.UpdateOrderInvoiceInfo(memberOrder.ID, orderapp.UpdateOrderInvoiceInfoInput{
		InvoiceType: constants.OrderInvoiceTypeNormal,
		Title:       "无税号普票测试",
		TaxNo:       "",
		Email:       "new-finance@example.com",
	}); !errors.Is(err, orderapp.ErrInvoiceInfoInvalid) {
		t.Fatalf("expected ErrInvoiceInfoInvalid for normal invoice without tax_no, got %v", err)
	}
	if _, err := orderSvc.UpdateOrderInvoiceInfo(memberOrder.ID, orderapp.UpdateOrderInvoiceInfoInput{
		InvoiceType: constants.OrderInvoiceTypeSpecial,
		Title:       "无税号专票测试",
		TaxNo:       "",
		Email:       "new-finance@example.com",
	}); !errors.Is(err, orderapp.ErrInvoiceInfoInvalid) {
		t.Fatalf("expected ErrInvoiceInfoInvalid for special invoice without tax_no, got %v", err)
	}
	updatedBySvc, err := orderSvc.UpdateOrderInvoiceInfo(memberOrder.ID, orderapp.UpdateOrderInvoiceInfoInput{
		InvoiceType: constants.OrderInvoiceTypeSpecial,
		Title:       "更新后科技有限公司",
		TaxNo:       "91310115MA1K99999X",
		Email:       "new-finance@example.com",
		Remark:      "更正抬头",
	})
	if err != nil {
		t.Fatalf("UpdateOrderInvoiceInfo failed: %v", err)
	}
	if updatedBySvc.InvoiceInfoJSON["invoice_type"] != constants.OrderInvoiceTypeSpecial ||
		updatedBySvc.InvoiceInfoJSON["title"] != "更新后科技有限公司" ||
		updatedBySvc.InvoiceInfoJSON["tax_no"] != "91310115MA1K99999X" ||
		updatedBySvc.InvoiceInfoJSON["email"] != "new-finance@example.com" ||
		updatedBySvc.InvoiceInfoJSON["remark"] != "更正抬头" {
		t.Fatalf("expected updated invoice fields, got %#v", updatedBySvc.InvoiceInfoJSON)
	}
	if masked := orderdomain.MaskInvoiceInfo(updatedBySvc.InvoiceInfoJSON); masked["invoice_type"] != constants.OrderInvoiceTypeSpecial {
		t.Fatalf("expected MaskInvoiceInfo to preserve invoice_type=special, got %#v", masked)
	}
	if updatedBySvc.InvoiceInfoJSON["file_name"] != "http-upload.pdf" || updatedBySvc.InvoiceInfoJSON["file_storage_key"] == "" {
		t.Fatalf("expected existing uploaded file metadata preserved, got %#v", updatedBySvc.InvoiceInfoJSON)
	}
	if _, err := orderSvc.UpdateOrderInvoiceInfo(memberOrder.ID, orderapp.UpdateOrderInvoiceInfoInput{
		Title: "Bad Email Co",
		Email: "telegram_123@login.local",
	}); !errors.Is(err, orderapp.ErrInvoiceInfoInvalid) {
		t.Fatalf("expected ErrInvoiceInfoInvalid for placeholder email, got %v", err)
	}

	// Verify invoice title autocomplete (history privacy + Aliyun Market external API + TTL cache).
	var upstreamHits int
	var gotAuthHeader string
	upstreamSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upstreamHits++
		gotAuthHeader = r.Header.Get("Authorization")
		kw := r.URL.Query().Get("keyword")
		w.Header().Set("Content-Type", "application/json")
		if strings.Contains(kw, "腾讯") {
			_, _ = w.Write([]byte(`{"data":{"items":[{"companyName":"深圳市腾讯计算机系统有限公司","creditCode":"91440300708461136T"}]}}`))
			return
		}
		_, _ = w.Write([]byte(`{"data":{"items":[]}}`))
	}))
	t.Cleanup(upstreamSrv.Close)

	lookupMgr := orderwiring.NewInvoiceLookupManager(orderwiring.InvoiceLookupOptions{
		OrderStore:     orderStore,
		SettingService: settingSvc,
		HTTPClient:     upstreamSrv.Client(),
	})

	// Reject invalid URL.
	if _, err := lookupMgr.UpdateConfig(orderhttp.InvoiceLookupConfigUpdate{
		Enabled:     true,
		Provider:    "aliyun_market",
		EndpointURL: "ftp://invalid.example.com",
	}); !errors.Is(err, orderhttp.ErrInvoiceLookupConfigInvalid) {
		t.Fatalf("expected ErrInvoiceLookupConfigInvalid for non-http scheme, got %v", err)
	}

	cfgView, err := lookupMgr.UpdateConfig(orderhttp.InvoiceLookupConfigUpdate{
		Enabled:        true,
		Provider:       "aliyun_market",
		EndpointURL:    upstreamSrv.URL + "/search",
		APIKey:         "test-appcode-123",
		QueryParam:     "keyword",
		TimeoutSeconds: 5,
	})
	if err != nil {
		t.Fatalf("save lookup config failed: %v", err)
	}
	if !cfgView.Enabled || !cfgView.HasAPIKey {
		t.Fatalf("expected enabled & HasAPIKey=true, got %+v", cfgView)
	}
	// Blank APIKey on subsequent update must preserve stored secret.
	cfgView2, err := lookupMgr.UpdateConfig(orderhttp.InvoiceLookupConfigUpdate{
		Enabled:        true,
		Provider:       "aliyun_market",
		EndpointURL:    upstreamSrv.URL + "/search",
		QueryParam:     "keyword",
		TimeoutSeconds: 5,
	})
	if err != nil || !cfgView2.HasAPIKey {
		t.Fatalf("expected blank api_key update to preserve secret, got %+v err=%v", cfgView2, err)
	}

	// Member owner sees own updated history title + tax_no.
	ownerItems, err := lookupMgr.SearchForUser(context.Background(), owner.ID, "更新后")
	if err != nil || len(ownerItems) != 1 || ownerItems[0].Title != "更新后科技有限公司" || ownerItems[0].TaxNo != "91310115MA1K99999X" {
		t.Fatalf("expected owner history match, got %+v err=%v", ownerItems, err)
	}
	// Another user must NEVER see owner's history!
	otherItems, err := lookupMgr.SearchForUser(context.Background(), otherUser.ID, "更新后")
	if err != nil || len(otherItems) != 0 {
		t.Fatalf("other user must not see owner invoice history, got %+v err=%v", otherItems, err)
	}
	// Guest must NEVER see any user's history, but DOES get external API matches.
	guestHistItems, err := lookupMgr.SearchForGuest(context.Background(), "更新后")
	if err != nil || len(guestHistItems) != 0 {
		t.Fatalf("guest must not see member history, got %+v err=%v", guestHistItems, err)
	}
	guestExtItems, err := lookupMgr.SearchForGuest(context.Background(), "腾讯")
	if err != nil || len(guestExtItems) != 1 || guestExtItems[0].Title != "深圳市腾讯计算机系统有限公司" || guestExtItems[0].TaxNo != "91440300708461136T" || guestExtItems[0].Source != "external" {
		t.Fatalf("expected external API match for guest, got %+v err=%v", guestExtItems, err)
	}
	if gotAuthHeader != "APPCODE test-appcode-123" {
		t.Fatalf("expected Aliyun APPCODE header, got %q", gotAuthHeader)
	}
	hitsBeforeCache := upstreamHits
	// Second search with same keyword must hit TTL cache, not upstream.
	cachedItems, err := lookupMgr.SearchForAdmin(context.Background(), "腾讯")
	if err != nil || len(cachedItems) != 1 || upstreamHits != hitsBeforeCache {
		t.Fatalf("expected cached lookup without extra upstream hit: hits %d->%d items=%+v err=%v", hitsBeforeCache, upstreamHits, cachedItems, err)
	}
	// Admin sees store history too.
	adminHistItems, err := lookupMgr.SearchForAdmin(context.Background(), "更新后")
	if err != nil || len(adminHistItems) != 1 || adminHistItems[0].TaxNo != "91310115MA1K99999X" {
		t.Fatalf("expected admin store history match, got %+v err=%v", adminHistItems, err)
	}

	// Verify distinct surcharge rates for normal vs special invoices and special tax_no enforcement on create.
	_, err = settingSvc.Update(constants.SettingKeySiteConfig, map[string]interface{}{
		"invoice_config": map[string]interface{}{
			"enabled":                        true,
			"surcharge_rate_percent":         6,
			"special_surcharge_rate_percent": 13,
			"min_amount":                     0,
		},
	})
	if err != nil {
		t.Fatalf("update distinct invoice rates: %v", err)
	}
	if _, err := orderSvc.CreateOrder(orderapp.CreateOrderInput{
		UserID:           owner.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, Quantity: 1}},
		InvoiceRequested: true,
		InvoiceInfo: map[string]interface{}{
			"invoice_type": constants.OrderInvoiceTypeSpecial,
			"title":        "专票缺税号测试公司",
			"tax_no":       "",
			"email":        "special@example.com",
		},
	}); !errors.Is(err, orderapp.ErrInvoiceInfoInvalid) {
		t.Fatalf("expected ErrInvoiceInfoInvalid when special invoice omits tax_no, got %v", err)
	}
	specialOrder, err := orderSvc.CreateOrder(orderapp.CreateOrderInput{
		UserID:           owner.ID,
		Items:            []orderapp.CreateOrderItem{{ProductID: prod.ID, Quantity: 1}},
		InvoiceRequested: true,
		InvoiceInfo: map[string]interface{}{
			"invoice_type": constants.OrderInvoiceTypeSpecial,
			"title":        "专票企业有限公司",
			"tax_no":       "91110105MA0099999Z",
			"email":        "special@example.com",
		},
	})
	if err != nil {
		t.Fatalf("create special invoice order failed: %v", err)
	}
	if specialOrder.InvoiceFeeRatePercent.Decimal.StringFixed(2) != "13.00" ||
		specialOrder.InvoiceFeeAmount.Decimal.StringFixed(2) != "29.89" ||
		specialOrder.TotalAmount.Decimal.StringFixed(2) != "229.89" ||
		specialOrder.InvoiceInfoJSON["invoice_type"] != constants.OrderInvoiceTypeSpecial {
		t.Fatalf("unexpected special invoice pricing/info: rate=%s fee=%s total=%s info=%#v",
			specialOrder.InvoiceFeeRatePercent.String(), specialOrder.InvoiceFeeAmount.String(), specialOrder.TotalAmount.String(), specialOrder.InvoiceInfoJSON)
	}
}
