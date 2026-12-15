package integrationtest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	quefa "github.com/dujiao-next/internal/modules/quefa/contract"
	quefadomain "github.com/dujiao-next/internal/modules/quefa/domain"
	quefastore "github.com/dujiao-next/internal/modules/quefa/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

func TestCatalogSyncRepricesBoundSKUsAtomically(t *testing.T) {
	db := openIntegrationDB(t)
	if err := db.AutoMigrate(&product.Product{}, &product.ProductSKU{}); err != nil {
		t.Fatal(err)
	}
	p := product.Product{Slug: "pricing", TitleJSON: jsonmap.JSON{}, FulfillmentType: constants.FulfillmentTypeQuefaHosted,
		QuefaPricing: &product.DirectPricing{Percent: decimal.NewFromInt(10), MaxMarkup: decimal.NewFromInt(150)}}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		code, bound string
		cost        int64
	}{
		{"local", "plus", 0}, {"cap", "pro", 0}, {"floor", "floor", 0}, {"cost", "plus", 150}, {"override", "plus", 0}, {"missing", "absent", 0},
	} {
		sku := product.ProductSKU{ProductID: p.ID, SKUCode: row.code, SpecValuesJSON: jsonmap.JSON{"product_code": row.bound}, PriceAmount: money.FromDecimal(decimal.NewFromInt(300)), CostPriceAmount: money.FromDecimal(decimal.NewFromInt(row.cost)), IsActive: true}
		if row.code == "override" {
			override := decimal.RequireFromString("20.01")
			sku.DirectMarkupPercent = &override
		}
		if err := db.Create(&sku).Error; err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	snapshot := quefadomain.Catalog{Profile: "default", SyncedAt: &now, ParsedJSON: `[
		{"product_code":"plus","supply_price":"100","currency":"CNY","available":true},
		{"product_code":"pro","supply_price":"3200","currency":"CNY","available":true},
		{"product_code":"floor","supply_price":"100","min_sale_price":"140","currency":"CNY","available":true}
	]`}
	store := quefastore.NewWithCatalogSync(db, productstore.RefreshQuefaPrices)
	save := func(tx quefa.Transaction) error { return tx.SaveCatalog(&snapshot) }
	if err := store.WithinTransaction(context.Background(), save); err != nil {
		t.Fatal(err)
	}
	rollback := errors.New("rollback")
	snapshot.ParsedJSON = `[{"product_code":"plus","supply_price":"200","currency":"CNY","available":true}]`
	if err := store.WithinTransaction(context.Background(), func(tx quefa.Transaction) error {
		if err := save(tx); err != nil {
			return err
		}
		return rollback
	}); !errors.Is(err, rollback) {
		t.Fatal(err)
	}

	var rows []product.ProductSKU
	if err := db.Where("product_id = ?", p.ID).Find(&rows).Error; err != nil {
		t.Fatal(err)
	}
	want := map[string]struct{ sale, cost int64 }{
		"local": {110, 100}, "cap": {3350, 3200}, "floor": {140, 100},
		"cost": {110, 100}, "override": {121, 100}, "missing": {300, 0},
	}
	if len(rows) != len(want) {
		t.Fatalf("got %d SKUs", len(rows))
	}
	for _, sku := range rows {
		expected := want[sku.SKUCode]
		if !sku.PriceAmount.Equal(decimal.NewFromInt(expected.sale)) || !sku.CostPriceAmount.Equal(decimal.NewFromInt(expected.cost)) {
			t.Errorf("%s: got sale %s, cost %s", sku.SKUCode, sku.PriceAmount, sku.CostPriceAmount)
		}
	}
	var fresh product.Product
	if err := db.First(&fresh, p.ID).Error; err != nil || !fresh.PriceAmount.Equal(decimal.NewFromInt(110)) || !fresh.CostPriceAmount.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("parent sale %s, cost %s, err = %v", fresh.PriceAmount, fresh.CostPriceAmount, err)
	}
}

func TestCatalogSyncRefreshesQuefaCostsWithoutChangingRoundedSale(t *testing.T) {
	db := openIntegrationDB(t)
	if err := db.AutoMigrate(&product.Product{}, &product.ProductSKU{}); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"listed", "unlisted"} {
		p := product.Product{Slug: slug, IsActive: slug == "listed", TitleJSON: jsonmap.JSON{}, FulfillmentType: constants.FulfillmentTypeQuefaHosted,
			QuefaPricing: &product.DirectPricing{Percent: decimal.RequireFromString("8.3"), MaxMarkup: decimal.NewFromInt(500)}}
		if err := db.Create(&p).Error; err != nil {
			t.Fatal(err)
		}
		sku := product.ProductSKU{ProductID: p.ID, SKUCode: "PRO", PriceAmount: money.FromDecimal(decimal.NewFromInt(691)), IsActive: true}
		if err := db.Create(&sku).Error; err != nil {
			t.Fatal(err)
		}
	}
	store := quefastore.NewWithCatalogSync(db, productstore.RefreshQuefaPrices)
	now := time.Now()
	snapshot := quefadomain.Catalog{Profile: "default", SyncedAt: &now}
	for _, step := range []struct{ catalog, cost string }{
		{`[{"product_code":"pro","supply_price":"638","currency":"CNY","available":true}]`, "638"},
		{`[{"product_code":"pro","supply_price":"638.01","currency":"CNY","available":true}]`, "638.01"},
		{`[{"product_code":"pro","supply_price":"10","currency":"USD","available":true}]`, "638.01"},
		{`[{"product_code":"pro","supply_price":"0","currency":"CNY","available":true}]`, "638.01"},
		{`[{"product_code":"pro","supply_price":"10","currency":"CNY","available":true,"quote_required":true}]`, "638.01"},
		{`[{"product_code":"pro","supply_price":"10","currency":"CNY","available":false}]`, "638.01"},
		{`[]`, "638.01"},
	} {
		snapshot.ParsedJSON = step.catalog
		if err := store.WithinTransaction(context.Background(), func(tx quefa.Transaction) error { return tx.SaveCatalog(&snapshot) }); err != nil {
			t.Fatal(err)
		}
		var products []product.Product
		if err := db.Preload("SKUs").Find(&products).Error; err != nil || len(products) != 2 {
			t.Fatalf("products = %d, err = %v", len(products), err)
		}
		cost := decimal.RequireFromString(step.cost)
		for _, p := range products {
			if len(p.SKUs) != 1 || !p.SKUs[0].CostPriceAmount.Equal(cost) || !p.CostPriceAmount.Equal(cost) ||
				!p.SKUs[0].PriceAmount.Equal(decimal.NewFromInt(691)) || !p.PriceAmount.Equal(decimal.NewFromInt(691)) ||
				p.IsActive != (p.Slug == "listed") || !p.SKUs[0].IsActive {
				t.Fatalf("%s: unexpected product after %s: %+v", p.Slug, step.catalog, p)
			}
		}
	}
}
