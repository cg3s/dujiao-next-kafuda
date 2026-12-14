package transport_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/container"
	orderwiring "github.com/dujiao-next/internal/bootstrap/order"
	"github.com/dujiao-next/internal/constants"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	promotiongormstore "github.com/dujiao-next/internal/modules/promotion/infrastructure/gormstore"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func TestGuestOrderPreviewHTTPAllowsEmptyCredentialsAndReturnsPromotionPrice(t *testing.T) {
	oldMode := gin.Mode()
	gin.SetMode(gin.TestMode)
	t.Cleanup(func() { gin.SetMode(oldMode) })

	dsn := fmt.Sprintf("file:guest_preview_http_promo_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&categorydomain.Category{}, &productdomain.Product{}, &productdomain.ProductSKU{}, &promotiondomain.Promotion{}); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}

	now := time.Now()
	category := categorydomain.Category{
		Slug:      "guest-http-promo-cat",
		NameJSON:  jsonmap.JSON{"zh-CN": "分类"},
		SortOrder: 0,
		CreatedAt: now,
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create category failed: %v", err)
	}
	product := productdomain.Product{
		CategoryID:      category.ID,
		Slug:            "guest-http-promo-prod",
		TitleJSON:       jsonmap.JSON{"zh-CN": "活动商品"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(100)),
		PurchaseType:    constants.ProductPurchaseGuest,
		FulfillmentType: constants.FulfillmentTypeManual,
		IsActive:        true,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product failed: %v", err)
	}
	sku := productdomain.ProductSKU{
		ProductID:         product.ID,
		SKUCode:           productdomain.DefaultSKUCode,
		PriceAmount:       money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:          true,
		ManualStockTotal:  constants.ManualStockUnlimited,
		ManualStockLocked: 0,
		ManualStockSold:   0,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	if err := db.Create(&sku).Error; err != nil {
		t.Fatalf("create sku failed: %v", err)
	}
	promotion := promotiondomain.Promotion{
		Name:       "guest-http-20-off",
		ScopeType:  constants.ScopeTypeProduct,
		ScopeRefID: product.ID,
		Type:       constants.PromotionTypeFixed,
		Value:      money.FromDecimal(decimal.NewFromInt(20)),
		MinAmount:  money.FromDecimal(decimal.Zero),
		IsActive:   true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	if err := db.Create(&promotion).Error; err != nil {
		t.Fatalf("create promotion failed: %v", err)
	}

	svc := orderapp.NewOrderService(orderapp.OrderServiceOptions{
		ProductStore:    productgormstore.NewProductStore(db),
		ProductSKUStore: productgormstore.NewSKUStore(db),
		PromotionRepo:   promotiongormstore.New(db),
		ExpireMinutes:   15,
	})
	handlers := orderwiring.New(&container.Container{OrderService: svc})

	body := fmt.Sprintf(`{"items":[{"product_id":%d,"sku_id":%d,"quantity":1}]}`, product.ID, sku.ID)

	previewRecorder := httptest.NewRecorder()
	previewCtx, _ := gin.CreateTestContext(previewRecorder)
	previewCtx.Request = httptest.NewRequest(http.MethodPost, "/api/v1/guest/orders/preview", strings.NewReader(body))
	previewCtx.Request.Header.Set("Content-Type", "application/json")
	previewCtx.Request.Header.Set("X-Lang", "zh-CN")
	handlers.Preview.PreviewGuestOrder(previewCtx)

	var previewResp struct {
		StatusCode int                    `json:"status_code"`
		Data       orderhttp.OrderPreview `json:"data"`
	}
	if err := json.Unmarshal(previewRecorder.Body.Bytes(), &previewResp); err != nil {
		t.Fatalf("unmarshal preview response failed: %v (%s)", err, previewRecorder.Body.String())
	}
	if previewResp.StatusCode != 0 {
		t.Fatalf("expected guest preview without credentials to succeed, got: %s", previewRecorder.Body.String())
	}
	if previewResp.Data.OriginalAmount.String() != "100.00" ||
		previewResp.Data.PromotionDiscountAmount.String() != "20.00" ||
		previewResp.Data.TotalAmount.String() != "80.00" {
		t.Fatalf("unexpected guest preview amounts: %+v", previewResp.Data)
	}
	if len(previewResp.Data.Items) != 1 || previewResp.Data.Items[0].TotalPrice.String() != "80.00" {
		t.Fatalf("unexpected guest preview items: %+v", previewResp.Data.Items)
	}

	// Create endpoints must still strictly require guest email and order_password.
	for _, endpoint := range []struct {
		path string
		fn   func(*gin.Context)
	}{
		{path: "/api/v1/guest/orders", fn: handlers.Create.CreateGuestOrder},
		{path: "/api/v1/guest/orders/create-and-pay", fn: handlers.Create.CreateGuestOrderAndPay},
	} {
		rec := httptest.NewRecorder()
		ctx, _ := gin.CreateTestContext(rec)
		ctx.Request = httptest.NewRequest(http.MethodPost, endpoint.path, strings.NewReader(body))
		ctx.Request.Header.Set("Content-Type", "application/json")
		ctx.Request.Header.Set("X-Lang", "zh-CN")
		endpoint.fn(ctx)
		var resp response.Response
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal %s response failed: %v", endpoint.path, err)
		}
		if resp.StatusCode != response.CodeBadRequest {
			t.Fatalf("expected %s without guest credentials to fail with 400, got: %s", endpoint.path, rec.Body.String())
		}
	}
}
