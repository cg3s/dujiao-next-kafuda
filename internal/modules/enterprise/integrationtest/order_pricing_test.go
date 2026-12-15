package integrationtest

import (
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	"github.com/dujiao-next/internal/constants"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	couponcontract "github.com/dujiao-next/internal/modules/coupon/contract"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	. "github.com/dujiao-next/internal/modules/order/application"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	promotiongormstore "github.com/dujiao-next/internal/modules/promotion/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

type stubEnterprisePricingResolver struct {
	books map[uint]*enterprisecontract.PricingBook
}

func (s stubEnterprisePricingResolver) LoadUserEnterpriseBook(userID uint) (*enterprisecontract.PricingBook, error) {
	return s.books[userID], nil
}

func TestPreviewOrderEnterprisePricingAndPersonalCoupon(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&promotiondomain.Promotion{},
		&coupondomain.Coupon{},
		&coupondomain.CouponUsage{},
		&userdomain.User{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	now := time.Now()
	user1 := &userdomain.User{Email: "u1@example.com", PasswordHash: "x", Status: constants.UserStatusActive}
	user2 := &userdomain.User{Email: "u2@example.com", PasswordHash: "x", Status: constants.UserStatusActive}
	db.Create(user1)
	db.Create(user2)

	cat := &categorydomain.Category{Slug: "ai", NameJSON: jsonmap.JSON{"zh-CN": "AI"}}
	db.Create(cat)
	prod := &productdomain.Product{
		CategoryID:      cat.ID,
		Slug:            "chatgpt",
		TitleJSON:       jsonmap.JSON{"zh-CN": "ChatGPT"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(100)),
		FulfillmentType: constants.FulfillmentTypeManual,
		PurchaseType:    constants.ProductPurchaseMember,
		IsActive:        true,
	}
	db.Create(prod)
	sku := &productdomain.ProductSKU{
		ProductID:        prod.ID,
		SKUCode:          "PLUS",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(100)),
		ManualStockTotal: constants.ManualStockUnlimited,
		IsActive:         true,
	}
	db.Create(sku)

	// Add a 90-CNY promotion so we can test best_of vs stack_after_promo cleanly.
	promo := &promotiondomain.Promotion{
		Name:       "Promo90",
		ScopeType:  constants.ScopeTypeProduct,
		ScopeRefID: prod.ID,
		Type:       constants.PromotionTypeFixed,
		Value:      money.FromDecimal(decimal.NewFromInt(10)),
		IsActive:   true,
		StartsAt:   ptrTime(now.Add(-time.Hour)),
		EndsAt:     ptrTime(now.Add(time.Hour)),
	}
	db.Create(promo)

	// Mint personal enterprise coupon owned strictly by user1 (15 off, ScopeTypeAll).
	personalCoupon := &coupondomain.Coupon{
		Code:               "ENT-202612-USER1ONLY",
		Type:               constants.CouponTypeFixed,
		Value:              money.FromDecimal(decimal.NewFromInt(15)),
		MinAmount:          money.FromDecimal(decimal.NewFromInt(50)),
		UsageLimit:         1,
		PerUserLimit:       1,
		ScopeType:          constants.ScopeTypeAll,
		OwnerUserID:        user1.ID,
		SourceType:         enterprisedomain.CouponSourceEnterpriseMonthly,
		SourceEnterpriseID: 7,
		StartsAt:           ptrTime(now.Add(-time.Hour)),
		EndsAt:             ptrTime(now.Add(time.Hour)),
		IsActive:           true,
	}
	db.Create(personalCoupon)

	// Case 1: best_of mode with enterprise fixed price 80 beats promo 90; combined with user1 personal coupon 15 -> 65.
	svc := NewOrderService(OrderServiceOptions{
		UserStore:        userstore.New(db),
		ProductStore:     productgormstore.NewProductStore(db),
		ProductSKUStore:  productgormstore.NewSKUStore(db),
		CouponStore:      coupongormstore.New(db),
		CouponUsageStore: coupongormstore.NewUsageStore(db),
		PromotionRepo:    promotiongormstore.New(db),
		EnterprisePricing: stubEnterprisePricingResolver{
			books: map[uint]*enterprisecontract.PricingBook{
				user1.ID: {
					EnterpriseID:   7,
					DiscountRate:   decimal.NewFromInt(95),
					PriceStackMode: enterprisedomain.PriceStackModeBestOf,
					Rules: map[uint]map[uint]enterprisecontract.PriceRule{
						prod.ID: {
							sku.ID: {ProductID: prod.ID, SKUID: sku.ID, Fixed: decimal.NewFromInt(80)},
						},
					},
				},
			},
		},
	})

	preview, err := svc.PreviewOrder(CreateOrderInput{
		UserID:     user1.ID,
		Items:      []CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		CouponCode: personalCoupon.Code,
	})
	if err != nil {
		t.Fatalf("PreviewOrder user1: %v", err)
	}
	if !preview.OriginalAmount.Decimal.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("want original=100, got %s", preview.OriginalAmount.String())
	}
	if !preview.PromotionDiscountAmount.Decimal.IsZero() {
		t.Fatalf("best_of enterprise fixed price must replace promo discount, got promo=%s", preview.PromotionDiscountAmount.String())
	}
	if !preview.EnterpriseDiscountAmount.Decimal.Equal(decimal.NewFromInt(20)) {
		t.Fatalf("want enterprise_discount=20, got %s", preview.EnterpriseDiscountAmount.String())
	}
	if !preview.DiscountAmount.Decimal.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("want coupon discount=15, got %s", preview.DiscountAmount.String())
	}
	if !preview.TotalAmount.Decimal.Equal(decimal.NewFromInt(65)) {
		t.Fatalf("want total=65, got %s", preview.TotalAmount.String())
	}

	// Case 2: user2 cannot use user1's personal coupon.
	if _, err := svc.PreviewOrder(CreateOrderInput{
		UserID:     user2.ID,
		Items:      []CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
		CouponCode: personalCoupon.Code,
	}); !errors.Is(err, couponcontract.ErrOwnerMismatch) {
		t.Fatalf("expected ErrOwnerMismatch for user2, got %v", err)
	}

	// Case 3: stack_after_promo mode applies enterprise 90% on top of promo 90 -> 81 (promo=10, enterprise=9, total=81).
	svc.SetEnterprisePricing(stubEnterprisePricingResolver{
		books: map[uint]*enterprisecontract.PricingBook{
			user1.ID: {
				EnterpriseID:   7,
				DiscountRate:   decimal.NewFromInt(90),
				PriceStackMode: enterprisedomain.PriceStackModeStackAfterPromo,
			},
		},
	})
	stackPreview, err := svc.PreviewOrder(CreateOrderInput{
		UserID: user1.ID,
		Items:  []CreateOrderItem{{ProductID: prod.ID, SKUID: sku.ID, Quantity: 1}},
	})
	if err != nil {
		t.Fatalf("PreviewOrder stack_after_promo: %v", err)
	}
	if !stackPreview.PromotionDiscountAmount.Decimal.Equal(decimal.NewFromInt(10)) ||
		!stackPreview.EnterpriseDiscountAmount.Decimal.Equal(decimal.NewFromInt(9)) ||
		!stackPreview.TotalAmount.Decimal.Equal(decimal.NewFromInt(81)) {
		t.Fatalf("unexpected stack_after_promo breakdown: promo=%s ent=%s total=%s",
			stackPreview.PromotionDiscountAmount.String(),
			stackPreview.EnterpriseDiscountAmount.String(),
			stackPreview.TotalAmount.String(),
		)
	}
}

func ptrTime(t time.Time) *time.Time {
	return &t
}
