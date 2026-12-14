package application

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	promotiongormstore "github.com/dujiao-next/internal/modules/promotion/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func TestPreviewGuestOrderWithoutCredentialsReturnsPromotionPrice(t *testing.T) {
	dsn := fmt.Sprintf("file:order_service_guest_preview_promo_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(&categorydomain.Category{}, &productdomain.Product{}, &productdomain.ProductSKU{}, &promotiondomain.Promotion{}); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}

	now := time.Now()
	category := categorydomain.Category{
		Slug:      "guest-promo-category",
		NameJSON:  jsonmap.JSON{"zh-CN": "测试分类"},
		SortOrder: 0,
		CreatedAt: now,
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	product := productdomain.Product{
		CategoryID:      category.ID,
		Slug:            "guest-promo-product",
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
		Name:       "guest-20-off",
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

	svc := NewOrderService(OrderServiceOptions{
		ProductStore:    productgormstore.NewProductStore(db),
		ProductSKUStore: productgormstore.NewSKUStore(db),
		PromotionRepo:   promotiongormstore.New(db),
		ExpireMinutes:   15,
	})

	items := []CreateOrderItem{
		{
			ProductID: product.ID,
			SKUID:     sku.ID,
			Quantity:  1,
		},
	}

	preview, err := svc.PreviewGuestOrder(CreateGuestOrderInput{Items: items})
	if err != nil {
		t.Fatalf("preview guest order without credentials failed: %v", err)
	}
	if preview.OriginalAmount.String() != "100.00" {
		t.Fatalf("expected original amount 100.00, got %s", preview.OriginalAmount.String())
	}
	if preview.PromotionDiscountAmount.String() != "20.00" {
		t.Fatalf("expected promotion discount 20.00, got %s", preview.PromotionDiscountAmount.String())
	}
	if preview.TotalAmount.String() != "80.00" {
		t.Fatalf("expected total amount 80.00, got %s", preview.TotalAmount.String())
	}
	if len(preview.Items) != 1 {
		t.Fatalf("expected 1 preview item, got %d", len(preview.Items))
	}
	if preview.Items[0].OriginalTotalPrice.String() != "100.00" || preview.Items[0].TotalPrice.String() != "80.00" || preview.Items[0].PromotionDiscount.String() != "20.00" {
		t.Fatalf("unexpected preview item pricing: %+v", preview.Items[0])
	}

	if _, err := svc.CreateGuestOrder(CreateGuestOrderInput{Items: items}); !errors.Is(err, ErrGuestEmailRequired) {
		t.Fatalf("expected CreateGuestOrder to require email, got %v", err)
	}
	if _, err := svc.CreateGuestOrder(CreateGuestOrderInput{Email: "guest@example.test", OrderPassword: "short", Items: items}); !errors.Is(err, ErrGuestPasswordTooShort) {
		t.Fatalf("expected CreateGuestOrder to reject short password, got %v", err)
	}
}
