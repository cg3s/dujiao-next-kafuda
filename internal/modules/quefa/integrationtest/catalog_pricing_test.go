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
	want := map[string]int64{"local": 110, "cap": 3350, "floor": 140, "cost": 150, "override": 121, "missing": 300}
	if len(rows) != len(want) {
		t.Fatalf("got %d SKUs", len(rows))
	}
	for _, sku := range rows {
		if !sku.PriceAmount.Equal(decimal.NewFromInt(want[sku.SKUCode])) {
			t.Errorf("%s: got %s", sku.SKUCode, sku.PriceAmount)
		}
	}
	var fresh product.Product
	if err := db.First(&fresh, p.ID).Error; err != nil || !fresh.PriceAmount.Equal(decimal.NewFromInt(110)) {
		t.Fatalf("parent minimum = %s, err = %v", fresh.PriceAmount, err)
	}
}
