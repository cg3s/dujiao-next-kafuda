package kafudawiring

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	kafudaapp "github.com/dujiao-next/internal/modules/kafudagpt/application"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	kafudadomain "github.com/dujiao-next/internal/modules/kafudagpt/domain"
	kafudastore "github.com/dujiao-next/internal/modules/kafudagpt/infrastructure/gormstore"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type pricingCatalogGateway struct {
	kafudacontract.Gateway
	usdCents int64
}

func (g *pricingCatalogGateway) Catalog(context.Context) (json.RawMessage, error) {
	return json.Marshal(map[string]any{
		"enabled": true,
		"plans": []any{map[string]any{
			"plan": "plus", "label": "Plus", "credit": false, "service_price_cents": 0,
			"regions": []any{map[string]any{
				"country": "PH", "currency": "PHP",
				"estimated_plan_usd_cents": g.usdCents, "estimated_local_minor": 80200,
			}},
		}},
		"auto_card_products": []any{map[string]any{"product_code": "CARD", "restriction_reason": nil, "open_fee_cents": 0}},
	})
}

type pricingFX struct{ err error }

func (f *pricingFX) RatesToCNY(context.Context) (map[string]float64, time.Time, error) {
	return map[string]float64{"PHP": 0.125, "USD": 7.2}, time.Time{}, f.err
}

func setupPricingProducts(t *testing.T) (*gorm.DB, func(map[string]int64, string)) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&productdomain.Product{}, &productdomain.ProductSKU{}, &kafudadomain.Catalog{}); err != nil {
		t.Fatal(err)
	}
	customMarkup := decimal.NewFromInt(25)
	for _, row := range []struct {
		slug     string
		rule     *productdomain.DirectPricing
		override *decimal.Decimal
	}{
		{slug: "legacy"},
		{slug: "default", rule: &productdomain.DirectPricing{Percent: decimal.NewFromInt(10), MaxMarkup: decimal.NewFromInt(150)}},
		{slug: "custom", override: &customMarkup},
	} {
		product := productdomain.Product{
			Slug: row.slug, TitleJSON: jsonmap.JSON{"en-US": row.slug},
			FulfillmentType: constants.FulfillmentTypeKafudaGPT, KafudaPricing: row.rule,
		}
		if err := db.Create(&product).Error; err != nil {
			t.Fatal(err)
		}
		sku := productdomain.ProductSKU{
			ProductID: product.ID, SKUCode: "custom-code", IsActive: true, DirectCostConfigured: row.slug != "legacy",
			DirectMarkupPercent: row.override, PriceAmount: money.FromDecimal(decimal.NewFromInt(300)),
			SpecValuesJSON: jsonmap.JSON{"plan": "plus", "country": "PH"},
		}
		if err := db.Create(&sku).Error; err != nil {
			t.Fatal(err)
		}
	}

	assertPrices := func(want map[string]int64, cost string) {
		t.Helper()
		var products []productdomain.Product
		if err := db.Preload("SKUs").Find(&products).Error; err != nil {
			t.Fatal(err)
		}
		if len(products) != len(want) {
			t.Fatalf("expected %d products, got %d", len(want), len(products))
		}
		for _, product := range products {
			expected := decimal.NewFromInt(want[product.Slug])
			if len(product.SKUs) != 1 || !product.SKUs[0].PriceAmount.Equal(expected) || !product.PriceAmount.Equal(expected) {
				t.Fatalf("product %s and its SKU should sell for %s, got %+v", product.Slug, expected, product)
			}
			sku := product.SKUs[0]
			expectedCost := decimal.RequireFromString(cost)
			if !sku.DirectCostConfigured || !sku.CostPriceAmount.Equal(expectedCost) || !product.CostPriceAmount.Equal(expectedCost) {
				t.Fatalf("%s: expected cost %s, got product %s, SKU %s, configured %v",
					product.Slug, cost, product.CostPriceAmount, sku.CostPriceAmount, sku.DirectCostConfigured)
			}
		}
	}
	return db, assertPrices
}

func TestCatalogSyncIncludesServiceAndConfiguredCardFeesOnceBeforeMarkup(t *testing.T) {
	db, assertPrices := setupPricingProducts(t)
	if err := db.AutoMigrate(&orderdomain.Order{}, &kafudadomain.Recharge{}); err != nil {
		t.Fatal(err)
	}
	supplier := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/v1/gpt/catalog" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"enabled":true,"fx_buffer_bps":300,
			"plans":[{"plan":"plus","label":"Plus","credit":false,"service_price_cents":20,"regions":[
				{"country":"PH","currency":"PHP","estimated_plan_usd_cents":1537,"estimated_local_minor":98214,"local_exponent":2}
			]}],"auto_card_products":[
				{"product_code":"OTHER","restriction_reason":null,"gpt_recommended":true,"open_fee_cents":300},
				{"product_code":"SELECTED","restriction_reason":null,"open_fee_cents":100}
			]}}`))
	}))
	t.Cleanup(supplier.Close)
	previous := http.DefaultTransport
	http.DefaultTransport = supplier.Client().Transport
	t.Cleanup(func() { http.DefaultTransport = previous })
	module, err := New(db, config.KafudaGPTConfig{
		APIBaseURL: supplier.URL, APIKey: "test-key", ProductCode: "SELECTED", CatalogTTLSeconds: 3600,
	}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	module.Catalog.WithPricingFX(&pricingFX{})
	for range 2 {
		if _, err := module.Catalog.Sync(t.Context()); err != nil {
			t.Fatal(err)
		}
		// (15.37 + 0.20 + 1.00 / 3 + 0.1537) × 7.2, then 0%, 10% or 25% and round up.
		assertPrices(map[string]int64{"legacy": 116, "default": 128, "custom": 145}, "115.61")
	}
	cfg := kafudaapp.RuntimeConfig{ProductCode: "SELECTED", OpenFeeShares: 1, CatalogTTLSeconds: 3600}
	module.Catalog.ApplyRuntime(module.GatewayRef(), cfg)
	if _, err := module.Catalog.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertPrices(map[string]int64{"legacy": 121, "default": 133, "custom": 151}, "120.41")
	cfg.ServiceFeeCents, cfg.OpenFeeCents = new(int64(30)), new(int64(90))
	cfg.OpenFeeShares, cfg.FundingFeeRateBPS, cfg.PaymentFeeRateBPS = 3, new(200), 150
	module.Catalog.ApplyRuntime(module.GatewayRef(), cfg)
	assertPrices(map[string]int64{"legacy": 121, "default": 133, "custom": 151}, "120.41")
	for range 2 {
		if _, err := module.Catalog.Sync(t.Context()); err != nil {
			t.Fatal(err)
		}
		// (15.37 + .30 + .90/3 + 15.37 × 2%) × 7.2 × 1.015 = 118.96.
		assertPrices(map[string]int64{"legacy": 119, "default": 131, "custom": 149}, "118.96")
	}
	cfg.ProductCode = "ABSENT"
	module.Catalog.ApplyRuntime(module.GatewayRef(), cfg)
	incomplete, err := module.Catalog.Sync(t.Context())
	if err != nil || !incomplete.Options[0].FeesIncomplete || incomplete.Options[0].EstimatedCostCNY != nil {
		t.Fatalf("missing card must leave the new estimate blank: %+v, %v", incomplete, err)
	}
	assertPrices(map[string]int64{"legacy": 119, "default": 131, "custom": 149}, "118.96")
	var skus []productdomain.ProductSKU
	if err := db.Find(&skus).Error; err != nil {
		t.Fatal(err)
	}
	for _, sku := range skus {
		if sku.DirectPaymentEstimate.String() != "1.76" {
			t.Fatalf("missing quote must retain the last pricing fee for order accounting: %+v", sku)
		}
	}
}

func TestCatalogSyncUpdatesKafudaPricesAndKeepsLastGoodSnapshotOnFailure(t *testing.T) {
	db, assertPrices := setupPricingProducts(t)
	gateway := &pricingCatalogGateway{usdCents: 1392}
	fx := &pricingFX{}
	store := &pricedCatalogStore{Store: kafudastore.New(db), db: db}
	catalog := kafudaapp.NewCatalogService(store, gateway, kafudadomain.DefaultProfile, time.Hour).WithPricingFX(fx)
	catalog.ApplyRuntime(gateway, kafudaapp.RuntimeConfig{ProductCode: "CARD", OpenFeeShares: 3, CatalogTTLSeconds: 3600})
	if _, err := catalog.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	original := map[string]int64{"legacy": 102, "default": 112, "custom": 127}
	assertPrices(original, "101.23")
	// The new estimate changes the cost but not any of the rounded sales.
	gateway.usdCents = 1394
	if _, err := catalog.Sync(t.Context()); err != nil {
		t.Fatal(err)
	}
	assertPrices(original, "101.37")
	gateway.usdCents = 694
	second, err := catalog.Sync(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int64{"legacy": 51, "default": 56, "custom": 64}
	assertPrices(want, "50.47")

	assertSnapshot := func() {
		t.Helper()
		cached, err := catalog.Cached(t.Context())
		if err != nil || cached == nil || !cached.SyncedAt.Equal(second.SyncedAt) {
			t.Fatalf("last good snapshot not retained: %+v, %v", cached, err)
		}
		assertPrices(want, "50.47")
	}

	fx.err = errors.New("exchange rates unavailable")
	gateway.usdCents = 2800
	if _, err := catalog.Sync(t.Context()); !errors.Is(err, kafudacontract.ErrCatalogFXUnavailable) {
		t.Fatalf("expected FX error, got %v", err)
	}
	assertSnapshot()

	fx.err = nil
	if err := db.Exec(`CREATE TRIGGER fail_price_update BEFORE UPDATE OF price_amount ON product_skus
		BEGIN SELECT RAISE(ABORT, 'price write failed'); END`).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Sync(t.Context()); !errors.Is(err, kafudacontract.ErrCatalogWriteFailed) {
		t.Fatalf("expected price write error, got %v", err)
	}
	assertSnapshot()
}

func TestKafudaSyncUsesActiveCostsAndPreservesMissingQuotes(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&productdomain.Product{}, &productdomain.ProductSKU{}, &kafudadomain.Catalog{}); err != nil {
		t.Fatal(err)
	}
	product := productdomain.Product{
		Slug: "mixed", TitleJSON: jsonmap.JSON{"en-US": "Mixed"}, FulfillmentType: constants.FulfillmentTypeKafudaGPT,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	for _, country := range []string{"US", "PH", "JP", "DE"} {
		sku := productdomain.ProductSKU{
			ProductID: product.ID, SKUCode: country, IsActive: true,
			SpecValuesJSON:  jsonmap.JSON{"plan": "plus", "country": country},
			CostPriceAmount: money.FromDecimal(decimal.NewFromInt(130)), DirectCostConfigured: true,
		}
		if err := db.Create(&sku).Error; err != nil {
			t.Fatal(err)
		}
		if country == "JP" {
			if err := db.Model(&sku).Update("is_active", false).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	now := time.Now()
	us, ph, jp := 120.25, 90.50, 70.0
	snapshot := &kafudadomain.Catalog{
		Profile: kafudadomain.DefaultProfile, Enabled: true, SyncedAt: now, ExpiresAt: now.Add(time.Hour),
		Options: []kafudadomain.CatalogOption{
			{Plan: "plus", Country: "US", Available: true, EstimatedCostCNY: &us},
			{Plan: "plus", Country: "PH", Available: true, EstimatedCostCNY: &ph},
			{Plan: "plus", Country: "JP", Available: true, EstimatedCostCNY: &jp},
		},
	}
	store := &pricedCatalogStore{Store: kafudastore.New(db), db: db}
	if err := store.SaveCatalog(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	if err := db.Preload("SKUs").First(&product, product.ID).Error; err != nil {
		t.Fatal(err)
	}
	if len(product.SKUs) != 4 || !product.CostPriceAmount.Equal(decimal.NewFromFloat(ph)) {
		t.Fatalf("expected four SKUs and lowest active cost %.2f, got %+v", ph, product)
	}
	want := map[string]float64{"US": us, "PH": ph, "JP": jp, "DE": 130}
	for _, sku := range product.SKUs {
		if !sku.CostPriceAmount.Equal(decimal.NewFromFloat(want[sku.SKUCode])) || sku.IsActive != (sku.SKUCode != "JP") {
			t.Errorf("unexpected synced SKU: %+v", sku)
		}
	}
}

func TestNewBackfillsLegacyManualOrderStatuses(t *testing.T) {
	for _, scenario := range []struct {
		name, status, fulfillmentType string
		stage                         kafudadomain.Stage
		wantFulfilling                bool
	}{
		{"manual_review", constants.OrderStatusPaid, constants.FulfillmentTypeKafudaGPT, kafudadomain.StageManualReview, true},
		{"manual_delivery", constants.OrderStatusPaid, constants.FulfillmentTypeKafudaGPT, kafudadomain.StageManualDelivery, true},
		{"waiting", constants.OrderStatusPaid, constants.FulfillmentTypeKafudaGPT, kafudadomain.StageWaiting, false},
		{"refunded", constants.OrderStatusRefunded, constants.FulfillmentTypeKafudaGPT, kafudadomain.StageManualDelivery, false},
		{"other_fulfillment", constants.OrderStatusPaid, constants.FulfillmentTypeManual, kafudadomain.StageManualReview, false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = pool.Close() })
			pool.SetMaxOpenConns(1)
			if err := db.AutoMigrate(&orderdomain.Order{}, &orderdomain.OrderItem{}, &fulfillmentdomain.Fulfillment{}, &kafudadomain.Recharge{}); err != nil {
				t.Fatal(err)
			}
			paidAt := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
			price := money.FromDecimal(decimal.NewFromInt(100))
			parent := orderdomain.Order{OrderNo: "legacy-direct-parent", UserID: 1, Currency: "CNY", Status: scenario.status,
				PaidAt: &paidAt, TotalAmount: price, OnlinePaidAmount: price, UpdatedAt: paidAt}
			if scenario.status == constants.OrderStatusRefunded {
				parent.RefundedAmount = price
			}
			if err := db.Create(&parent).Error; err != nil {
				t.Fatal(err)
			}
			child := orderdomain.Order{OrderNo: "legacy-direct-child", ParentID: &parent.ID, UserID: parent.UserID,
				Currency: parent.Currency, Status: scenario.status, PaidAt: &paidAt, TotalAmount: price, UpdatedAt: paidAt}
			if err := db.Create(&child).Error; err != nil {
				t.Fatal(err)
			}
			item := orderdomain.OrderItem{OrderID: child.ID, ProductID: 1, SKUID: 2, Quantity: 1,
				FulfillmentType: scenario.fulfillmentType, TitleJSON: jsonmap.JSON{"en-US": "GPT"}}
			recharge := kafudadomain.Recharge{OrderID: child.ID, Stage: scenario.stage, Version: 4, UpdatedAt: paidAt,
				Snapshot: kafudadomain.Snapshot{ProductID: item.ProductID, SKUID: item.SKUID, Plan: "plus", SellPrice: price}}
			for _, row := range []any{&item, &recharge} {
				if err := db.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			store := orderstore.New(db, "legacy-direct-order-test-credential-secret")
			wantStatus := scenario.status
			if scenario.wantFulfilling {
				wantStatus = constants.OrderStatusFulfilling
			}
			var previousUpdates [2]time.Time
			for i := range 2 {
				module, err := New(db, config.KafudaGPTConfig{}, store, nil)
				if err != nil {
					t.Fatalf("initialize module %d: %v", i+1, err)
				}
				stored, err := store.GetByID(parent.ID)
				if err != nil || stored == nil || len(stored.Children) != 1 || len(stored.Children[0].Items) != 1 {
					t.Fatalf("load parent and child: %+v, %v", stored, err)
				}
				for j, order := range []*orderdomain.Order{stored, &stored.Children[0]} {
					if order.Status != wantStatus || order.PaidAt == nil || !order.PaidAt.Equal(paidAt) || !order.TotalAmount.Decimal.Equal(price.Decimal) {
						t.Fatalf("backfill changed payment details or status for %s: %+v", order.OrderNo, order)
					}
					if !scenario.wantFulfilling && !order.UpdatedAt.Equal(paidAt) || i == 1 && !order.UpdatedAt.Equal(previousUpdates[j]) {
						t.Fatalf("backfill made an unnecessary write for %s", order.OrderNo)
					}
					previousUpdates[j] = order.UpdatedAt
				}
				if !stored.RefundedAmount.Decimal.Equal(parent.RefundedAmount.Decimal) ||
					!stored.OnlinePaidAmount.Decimal.Equal(parent.OnlinePaidAmount.Decimal) ||
					!stored.Children[0].RefundedAmount.IsZero() || stored.Children[0].Items[0].FulfillmentType != scenario.fulfillmentType {
					t.Fatalf("backfill changed payment amounts or fulfillment type: %+v", stored)
				}
				latest, err := module.Store.GetRecharge(context.Background(), child.ID)
				if err != nil || latest == nil || latest.Stage != recharge.Stage || latest.Version != recharge.Version ||
					!latest.UpdatedAt.Equal(paidAt) || latest.Snapshot.SKUID != item.SKUID || !latest.Snapshot.SellPrice.Decimal.Equal(price.Decimal) {
					t.Fatalf("backfill changed the recharge or snapshot: %+v, %v", latest, err)
				}
			}
		})
	}
}
