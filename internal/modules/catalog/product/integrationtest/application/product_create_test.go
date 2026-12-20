package integrationtest

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"testing"
	"time"

	productwrite "github.com/dujiao-next/internal/modules/catalog/product/application/write"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"

	"github.com/dujiao-next/internal/constants"
	kafudaapp "github.com/dujiao-next/internal/modules/kafudagpt/application"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	kafudadomain "github.com/dujiao-next/internal/modules/kafudagpt/domain"
	kafudastore "github.com/dujiao-next/internal/modules/kafudagpt/infrastructure/gormstore"
	orbitcard "github.com/dujiao-next/internal/modules/orbitcard/contract"
	quefadomain "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type orbitCardCatalogFixture struct {
	options []orbitcard.SKUOption
}

func (f *orbitCardCatalogFixture) SKUOptionsForUpdate(tx any) ([]orbitcard.SKUOption, error) {
	db, ok := tx.(*gorm.DB)
	if !ok || db == nil {
		return nil, errors.New("missing OrbitCard transaction")
	}
	if _, ok := db.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil, errors.New("unbound OrbitCard transaction")
	}
	return f.options, nil
}

func TestOrbitCardDraftPricingAndCatalogRefresh(t *testing.T) {
	svc, db := newProductServiceForTest(t)
	pool, err := db.DB()
	require.NoError(t, err)
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	revision := uint64(7)
	quote := func(country string, cost *float64) orbitcard.SKUOption {
		return orbitcard.SKUOption{
			SKUCode: orbitcard.SKUCode("plus", country), Plan: "plus", Country: country,
			Available: true, EstimatedCostCNY: cost, CatalogRevision: revision,
		}
	}
	catalog := &orbitCardCatalogFixture{options: []orbitcard.SKUOption{
		quote("PH", new(100.2)), quote("JP", new(150.5)), quote("TH", nil),
	}}
	svc.Write.SetOrbitCardCatalog(catalog)
	input := productwrite.CreateProductInput{
		Slug: "orbit-subscription", TitleJSON: jsonmap.JSON{"zh-CN": "OrbitCard"},
		FulfillmentType:   constants.FulfillmentTypeOrbitCard,
		OrbitCardPricing:  &productdomain.DirectPricing{Percent: decimal.NewFromInt(10), MaxMarkup: decimal.NewFromInt(8)},
		AvanfinityPricing: &productdomain.DirectPricing{Percent: decimal.NewFromInt(88)},
	}
	for _, opt := range catalog.options {
		input.SKUs = append(input.SKUs, productwrite.ProductSKUInput{
			SKUCode: opt.SKUCode, DirectCatalogRevision: &revision, IsActive: new(true),
			PriceAmount: decimal.NewFromInt(1), CostPriceProvided: true, CostPriceAmount: decimal.NewFromInt(1),
		})
	}
	input.SKUs[1].DirectMarkupPercentSet = true
	input.SKUs[1].DirectMarkupPercent = new(decimal.NewFromInt(20))
	p, err := svc.Write.Create(input)
	require.NoError(t, err)
	id := fmt.Sprint(p.ID)
	require.False(t, p.IsActive)
	require.Equal(t, "109.00", p.PriceAmount.String())
	require.Equal(t, "100.20", p.CostPriceAmount.String())
	require.Nil(t, p.AvanfinityPricing)
	require.Equal(t, 1, p.MaxPurchaseQuantity)
	require.Equal(t, constants.ProductStockDisplayHidden, p.StockDisplayMode)
	get := func(country string) productdomain.ProductSKU {
		t.Helper()
		row, err := productgormstore.NewSKUStore(db).GetByProductAndCode(p.ID, orbitcard.SKUCode("plus", country))
		require.NoError(t, err)
		require.NotNil(t, row)
		return *row
	}
	jp := get("JP")
	require.True(t, jp.IsActive)
	require.Equal(t, "181.00", jp.PriceAmount.String())
	require.Equal(t, revision, jp.DirectCatalogRevision)
	th := get("TH")
	require.False(t, th.IsActive)
	require.False(t, th.DirectCostConfigured)
	require.True(t, th.CostPriceAmount.IsZero() && th.PriceAmount.IsZero())
	require.Equal(t, "TH", th.SpecValuesJSON["country"])

	// Other suppliers can use identical plan/region pairs.
	for _, typ := range []string{constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeAvanfinity, constants.FulfillmentTypeQuefaHosted} {
		other := productdomain.Product{Slug: typ, TitleJSON: jsonmap.JSON{"en-US": typ}, FulfillmentType: typ, PriceAmount: money.FromDecimal(decimal.NewFromInt(80))}
		require.NoError(t, db.Create(&other).Error)
		sku := productdomain.ProductSKU{ProductID: other.ID, SKUCode: jp.SKUCode, SpecValuesJSON: jp.SpecValuesJSON, PriceAmount: other.PriceAmount}
		require.NoError(t, db.Create(&sku).Error)
	}
	catalog.options = []orbitcard.SKUOption{quote("JP", new(123.4)), quote("PH", nil), quote("TH", new(111.11))}
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		apply, err := productgormstore.PrepareOrbitCardPriceRefresh(tx)
		if err != nil {
			return err
		}
		return apply(catalog.options)
	}))
	var changed int64
	require.NoError(t, db.Model(&productdomain.ProductSKU{}).Where("product_id <> ? AND price_amount <> 80", p.ID).Count(&changed).Error)
	require.Zero(t, changed)
	require.Equal(t, "109.00", get("PH").PriceAmount.String())
	require.Equal(t, "149.00", get("JP").PriceAmount.String())
	require.Equal(t, "123.40", get("JP").CostPriceAmount.String())
	require.Equal(t, "120.00", get("TH").PriceAmount.String())
	require.False(t, get("TH").IsActive)

	input.SKUs[1].DirectCatalogRevision = new(uint64(6))
	_, err = svc.Write.Update(id, input)
	require.ErrorIs(t, err, productcontract.ErrProductSKUInvalid)
	input.SKUs[1].DirectCatalogRevision = &revision
	input.OrbitCardPricing = nil
	input.SKUs[1].DirectMarkupPercentSet = false
	input.SKUs[1].DirectMarkupPercent = nil
	input.SKUs[2].IsActive = new(false)
	updated, err := svc.Write.Update(id, input)
	require.NoError(t, err)
	require.NotNil(t, updated.OrbitCardPricing)
	require.Equal(t, "109.00", get("PH").PriceAmount.String())
	require.Equal(t, "100.20", get("PH").CostPriceAmount.String())
	require.Equal(t, "149.00", get("JP").PriceAmount.String())
	require.Equal(t, jp.ID, get("JP").ID)
	require.False(t, updated.IsActive)
}

func TestOrbitCardUnquotedDraftCannotPublish(t *testing.T) {
	svc, db := newProductServiceForTest(t)
	cat := categorydomain.Category{Slug: "subscriptions", NameJSON: jsonmap.JSON{"en-US": "Subscriptions"}, IsActive: true}
	require.NoError(t, db.Create(&cat).Error)
	svc.Write.SetOrbitCardCatalog(&orbitCardCatalogFixture{options: []orbitcard.SKUOption{
		{Plan: "plus", Country: "JP", SKUCode: "OC-PLUS-JP", Available: true},
	}})
	input := productwrite.CreateProductInput{
		CategoryID: cat.ID, Slug: "orbit-draft", TitleJSON: jsonmap.JSON{"zh-CN": "OrbitCard"},
		FulfillmentType: constants.FulfillmentTypeOrbitCard, IsActive: new(true),
	}
	_, err := svc.Write.Create(input)
	require.ErrorIs(t, err, productcontract.ErrOrbitCardSalesLocked)
	input.IsActive = new(false)
	p, err := svc.Write.Create(input)
	require.NoError(t, err)
	id := fmt.Sprint(p.ID)
	draft, err := svc.Read.GetAdminByID(id)
	require.NoError(t, err)
	require.Len(t, draft.SKUs, 1)
	require.False(t, draft.SKUs[0].IsActive)
	require.False(t, draft.SKUs[0].DirectCostConfigured)
	input.IsActive = new(true)
	_, err = svc.Write.Update(id, input)
	require.ErrorIs(t, err, productcontract.ErrOrbitCardSalesLocked)
	_, err = svc.Admin.QuickUpdate(id, map[string]any{"is_active": true})
	require.ErrorIs(t, err, productcontract.ErrOrbitCardSalesLocked)
	err = productgormstore.NewProductStore(db).QuickUpdate(id, map[string]any{"is_active": true})
	require.ErrorIs(t, err, productcontract.ErrOrbitCardSalesLocked)
	// The storefront and downstream API must also reject legacy active rows.
	require.NoError(t, db.Model(p).Update("is_active", true).Error)
	_, err = svc.Read.GetPublicBySlug(p.Slug)
	require.ErrorIs(t, err, productcontract.ErrNotFound)
	_, n, err := svc.Read.ListPublic("", "", 1, 20)
	require.NoError(t, err)
	require.Zero(t, n)
	_, n, err = svc.Read.ListForUpstreamSync(nil, true, 1, 20, 0)
	require.NoError(t, err)
	require.Zero(t, n)
}

func TestQuefaRuleUsesLockedCatalogOnCreateAndEdit(t *testing.T) {
	svc, db := newProductServiceForTest(t)
	if err := db.AutoMigrate(&quefadomain.Catalog{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	snapshot := quefadomain.Catalog{Profile: "default", SyncedAt: &now, ParsedJSON: `[{"product_code":"plus","currency":"CNY","available":true,"supply_price":"2000"}]`}
	if err := db.Create(&snapshot).Error; err != nil {
		t.Fatal(err)
	}
	category := categorydomain.Category{Slug: "ai", NameJSON: jsonmap.JSON{"zh-CN": "AI"}}
	if err := db.Create(&category).Error; err != nil {
		t.Fatal(err)
	}
	input := productwrite.CreateProductInput{CategoryID: category.ID, Slug: "plus", TitleJSON: jsonmap.JSON{"zh-CN": "Plus"}, FulfillmentType: constants.FulfillmentTypeQuefaHosted,
		QuefaPricing: &productdomain.DirectPricing{Percent: decimal.NewFromInt(10), MaxMarkup: decimal.NewFromInt(150)},
		SKUs:         []productwrite.ProductSKUInput{{SKUCode: "plus", PriceAmount: decimal.NewFromInt(9), CostPriceAmount: decimal.NewFromInt(3000), CostPriceProvided: true}}}
	created, err := svc.Write.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	if !created.PriceAmount.Equal(decimal.NewFromInt(2150)) || created.QuefaPricing == nil ||
		len(created.SKUs) != 1 || !created.SKUs[0].CostPriceAmount.Equal(decimal.NewFromInt(2000)) || !created.CostPriceAmount.Equal(decimal.NewFromInt(2000)) {
		t.Fatalf("unexpected created pricing: %+v", created)
	}
	id := strconv.FormatUint(uint64(created.ID), 10)
	input.QuefaPricing = nil // Older editors omit the rule and may send an outdated price.
	input.SKUs[0].CostPriceAmount = decimal.Zero
	updated, err := svc.Write.Update(id, input)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.PriceAmount.Equal(decimal.NewFromInt(2150)) || !updated.CostPriceAmount.Equal(decimal.NewFromInt(2000)) {
		t.Fatalf("stale sale or cost restored: %s / %s", updated.PriceAmount, updated.CostPriceAmount)
	}
	input.QuefaPricing = created.QuefaPricing
	override := decimal.RequireFromString("20.01")
	input.SKUs[0].DirectMarkupPercent = &override
	input.SKUs[0].DirectMarkupPercentSet = true
	updated, err = svc.Write.Update(id, input)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.PriceAmount.Equal(decimal.NewFromInt(2401)) {
		t.Fatalf("SKU markup ignored: %s", updated.PriceAmount)
	}
	input.SKUs[0].ID = created.SKUs[0].ID
	input.SKUs[0].CostPriceAmount = decimal.NewFromInt(2000)
	for _, catalog := range []string{
		`[{"product_code":"plus","currency":"CNY","available":true,"supply_price":"100.25"}]`,
		`[]`, // A missing quote must keep the last saved values even when the form is stale.
	} {
		if err := db.Model(&snapshot).Update("parsed_json", catalog).Error; err != nil {
			t.Fatal(err)
		}
		updated, err = svc.Write.Update(id, input)
		if err != nil {
			t.Fatal(err)
		}
		wantCost := decimal.RequireFromString("100.25")
		if len(updated.SKUs) != 1 || !updated.SKUs[0].CostPriceAmount.Equal(wantCost) || !updated.CostPriceAmount.Equal(wantCost) ||
			!updated.PriceAmount.Equal(decimal.NewFromInt(121)) {
			t.Fatalf("unexpected pricing after %s: %+v", catalog, updated)
		}
	}
}

func TestProductServiceCreateRejectsParentCategoryWithChildren(t *testing.T) {
	svc, db := newProductServiceForTest(t)

	parent := categorydomain.Category{
		Slug:     "games",
		NameJSON: jsonmap.JSON{"zh-CN": "games"},
	}
	if err := db.Create(&parent).Error; err != nil {
		t.Fatalf("create parent category failed: %v", err)
	}
	child := categorydomain.Category{
		ParentID: parent.ID,
		Slug:     "steam",
		NameJSON: jsonmap.JSON{"zh-CN": "steam"},
	}
	if err := db.Create(&child).Error; err != nil {
		t.Fatalf("create child category failed: %v", err)
	}

	_, err := svc.Write.Create(productwrite.CreateProductInput{
		CategoryID:      parent.ID,
		Slug:            "invalid-parent-product",
		TitleJSON:       map[string]interface{}{"zh-CN": "invalid-parent-product"},
		PriceAmount:     decimal.NewFromInt(10),
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeManual,
		ManualStockTotal: func() *int {
			value := 1
			return &value
		}(),
	})
	if err != productcontract.ErrProductCategoryInvalid {
		t.Fatalf("expected productcontract.ErrProductCategoryInvalid, got %v", err)
	}
}

func TestProductServiceCreateFiltersUnavailablePaymentChannels(t *testing.T) {
	svc, db := newProductServiceForTest(t)

	category := categorydomain.Category{
		Slug:     "payment-channel-category",
		NameJSON: jsonmap.JSON{"zh-CN": "payment-channel-category"},
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	activeChannel := createProductTestPaymentChannel(t, db, "Active", true, false)
	inactiveChannel := createProductTestPaymentChannel(t, db, "Inactive", false, false)
	deletedChannel := createProductTestPaymentChannel(t, db, "Deleted", true, true)

	product, err := svc.Write.Create(productwrite.CreateProductInput{
		CategoryID:        category.ID,
		Slug:              "payment-channel-create",
		TitleJSON:         map[string]interface{}{"zh-CN": "payment-channel-create"},
		PriceAmount:       decimal.NewFromInt(10),
		PurchaseType:      constants.ProductPurchaseMember,
		FulfillmentType:   constants.FulfillmentTypeAuto,
		PaymentChannelIDs: []uint{deletedChannel.ID, inactiveChannel.ID, activeChannel.ID},
		IsActive: func() *bool {
			value := true
			return &value
		}(),
	})
	if err != nil {
		t.Fatalf("create product failed: %v", err)
	}

	got := productdomain.DecodePaymentChannelIDs(product.PaymentChannelIDs)
	if len(got) != 1 || got[0] != activeChannel.ID {
		t.Fatalf("expected only active payment channel %d, got %v", activeChannel.ID, got)
	}
}

func TestProductServiceCreateRejectsInvalidPurchaseLimits(t *testing.T) {
	svc, db := newProductServiceForTest(t)

	cat := categorydomain.Category{Slug: "test-purchase-limit", NameJSON: jsonmap.JSON{"zh-CN": "test"}}
	if err := db.Create(&cat).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}

	intPtr := func(v int) *int { return &v }

	_, err := svc.Write.Create(productwrite.CreateProductInput{
		CategoryID:          cat.ID,
		Slug:                "invalid-limit-product",
		TitleJSON:           map[string]interface{}{"zh-CN": "invalid-limit-product"},
		PriceAmount:         decimal.NewFromInt(10),
		PurchaseType:        constants.ProductPurchaseMember,
		FulfillmentType:     constants.FulfillmentTypeManual,
		ManualStockTotal:    intPtr(1),
		MinPurchaseQuantity: intPtr(10),
		MaxPurchaseQuantity: intPtr(5),
	})
	if !errors.Is(err, productcontract.ErrProductPurchaseLimitInvalid) {
		t.Fatalf("expected productcontract.ErrProductPurchaseLimitInvalid, got %v", err)
	}
}

func TestProductServiceCreateRollsBackProductAndSKUWhenWholesaleValidationFails(t *testing.T) {
	svc, db := newProductServiceForTest(t)
	category := categorydomain.Category{
		Slug:     "write-rollback-category",
		NameJSON: jsonmap.JSON{"zh-CN": "write-rollback-category"},
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create category: %v", err)
	}

	_, err := svc.Write.Create(productwrite.CreateProductInput{
		CategoryID:      category.ID,
		Slug:            "write-rollback-product",
		TitleJSON:       map[string]interface{}{"zh-CN": "write-rollback-product"},
		PriceAmount:     decimal.NewFromInt(10),
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeAuto,
		WholesalePrices: &[]productdomain.WholesalePriceInput{{
			MinQuantity: 0,
			UnitPrice:   decimal.NewFromInt(8),
		}},
	})
	if !errors.Is(err, productdomain.ErrWholesalePriceInvalid) {
		t.Fatalf("expected productdomain.ErrWholesalePriceInvalid, got %v", err)
	}

	var productCount int64
	if err := db.Model(&productdomain.Product{}).Where("slug = ?", "write-rollback-product").Count(&productCount).Error; err != nil {
		t.Fatalf("count products: %v", err)
	}
	if productCount != 0 {
		t.Fatalf("transaction must roll back product, got %d rows", productCount)
	}
	var skuCount int64
	if err := db.Model(&productdomain.ProductSKU{}).Count(&skuCount).Error; err != nil {
		t.Fatalf("count product SKUs: %v", err)
	}
	if skuCount != 0 {
		t.Fatalf("transaction must roll back default SKU, got %d rows", skuCount)
	}
}

type directProductTestCatalog struct {
	options []kafudacontract.SKUOption
}

func (c *directProductTestCatalog) SKUOptions(context.Context) ([]kafudacontract.SKUOption, error) {
	return c.options, nil
}

func (*directProductTestCatalog) PurchaseTerms(context.Context, string, string, uint64) (*kafudacontract.PurchaseTerms, error) {
	return nil, fmt.Errorf("purchase terms are outside product configuration")
}

type directCreateCatalogReadHook struct {
	kafudacontract.Store
	afterRead func()
}

func (s *directCreateCatalogReadHook) GetCatalog(ctx context.Context, profile string) (*kafudadomain.Catalog, error) {
	catalog, err := s.Store.GetCatalog(ctx, profile)
	if err == nil && catalog != nil && s.afterRead != nil {
		afterRead := s.afterRead
		s.afterRead = nil
		afterRead()
	}
	return catalog, err
}

func TestDirectProductCreateUsesCurrentCatalogAfterPreflight(t *testing.T) {
	for _, scenario := range []string{"stale_explicit_approval", "new_variant", "option_stops_selling"} {
		t.Run(scenario, func(t *testing.T) {
			svc, db := newProductServiceForTest(t)
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			pool.SetMaxOpenConns(1)
			t.Cleanup(func() { _ = pool.Close() })
			if err := db.AutoMigrate(&kafudadomain.Catalog{}); err != nil {
				t.Fatal(err)
			}
			const profile = "direct-create-revision"
			store := kafudastore.New(db)
			ctx, now := t.Context(), time.Now().UTC().Add(-time.Minute)
			selected := kafudadomain.CatalogOption{Plan: "plus", Country: "PH", Product: "gpt", Available: true}
			added := kafudadomain.CatalogOption{Plan: "plus", Country: "JP", Product: "gpt", Available: true}
			selectedCode := kafudacontract.SKUCode(selected.Plan, selected.Country)
			addedCode := kafudacontract.SKUCode(added.Plan, added.Country)
			save := func(at time.Time, options ...kafudadomain.CatalogOption) {
				t.Helper()
				if err := store.SaveCatalog(ctx, &kafudadomain.Catalog{Profile: profile, Enabled: true, SyncedAt: at, ExpiresAt: at.Add(time.Hour), Options: options}); err != nil {
					t.Fatalf("save catalog: %v", err)
				}
			}
			save(now, selected)
			hook := &directCreateCatalogReadHook{Store: store, afterRead: func() {
				// The initial catalog has already been read and its connection released.
				switch scenario {
				case "stale_explicit_approval":
					save(now.Add(time.Second), []kafudadomain.CatalogOption{}...)
					save(now.Add(2*time.Second), selected)
				case "new_variant":
					save(now.Add(time.Second), selected, added)
				case "option_stops_selling":
					unavailable := selected
					unavailable.Available = false
					save(now.Add(time.Second), unavailable)
				}
			}}
			policy := kafudaapp.NewCommerceService(kafudaapp.CommerceOptions{Catalog: kafudaapp.NewCatalogService(hook, nil, profile, time.Hour)})
			svc.Write.SetDirectCatalog(policy)
			active, revision := true, uint64(0)
			price, cost := decimal.NewFromInt(120), decimal.NewFromInt(45)
			input := productwrite.CreateProductInput{
				Slug: "direct-create-under-current-catalog", TitleJSON: jsonmap.JSON{"zh-CN": "直充商品"},
				FulfillmentType: constants.FulfillmentTypeKafudaGPT,
				SKUs: []productwrite.ProductSKUInput{{
					SKUCode: selectedCode, PriceAmount: price, CostPriceAmount: cost, CostPriceProvided: true,
					IsActive: &active, DirectCatalogRevision: &revision, SortOrder: 13,
				}},
			}
			created, err := svc.Write.Create(input)
			if hook.afterRead != nil {
				t.Fatal("the initial catalog read did not trigger the refresh")
			}
			if scenario == "stale_explicit_approval" {
				if created != nil || !errors.Is(err, productcontract.ErrProductSKUInvalid) {
					t.Fatalf("creation accepted approval for an earlier revision: %+v, %v", created, err)
				}
				for _, model := range []any{&productdomain.Product{}, &productdomain.ProductSKU{}} {
					var count int64
					if err := db.Model(model).Count(&count).Error; err != nil || count != 0 {
						t.Fatalf("rejected creation left %d %T rows: %v", count, model, err)
					}
				}
				options, catalogErr := policy.SKUOptions(ctx)
				if catalogErr != nil || len(options) != 1 || !options[0].Available || options[0].CatalogRevision != revision+1 {
					t.Fatalf("restored option did not require a new revision: %+v, %v", options, catalogErr)
				}
				revision = options[0].CatalogRevision
				created, err = svc.Write.Create(input)
			}
			if err != nil || created == nil {
				t.Fatalf("create using current catalog: %+v, %v", created, err)
			}
			product, err := svc.Read.GetAdminByID(fmt.Sprint(created.ID))
			if err != nil || product == nil {
				t.Fatalf("load created direct product: %+v, %v", product, err)
			}
			wantActive := scenario != "option_stops_selling"
			wantRevision := revision
			if !wantActive {
				wantRevision++
			}
			if product.IsActive != wantActive || (wantActive && (!product.PriceAmount.Equal(price) || !product.CostPriceAmount.Equal(cost))) ||
				(!wantActive && (!product.PriceAmount.IsZero() || !product.CostPriceAmount.IsZero())) {
				t.Fatalf("product status and price did not reflect current catalog: %+v", product)
			}
			var configured, unconfigured bool
			for _, sku := range product.SKUs {
				switch sku.SKUCode {
				case selectedCode:
					if sku.IsActive != wantActive || !sku.DirectCostConfigured || !sku.PriceAmount.Equal(price) ||
						!sku.CostPriceAmount.Equal(cost) || sku.DirectCatalogRevision != wantRevision || sku.SortOrder != 13 || sku.ManualStockTotal != 0 {
						t.Fatalf("current catalog changed the configured SKU: %+v", sku)
					}
					configured = true
				case addedCode:
					if sku.IsActive || sku.DirectCostConfigured || !sku.PriceAmount.IsZero() || !sku.CostPriceAmount.IsZero() {
						t.Fatalf("new catalog option was auto-activated or configured: %+v", sku)
					}
					unconfigured = true
				default:
					t.Fatalf("unexpected stored SKU: %+v", sku)
				}
			}
			if !configured || unconfigured != (scenario == "new_variant") {
				t.Fatalf("product creation did not merge current options: %+v", product.SKUs)
			}
		})
	}
}

func TestDirectProductCreateKeepsUnconfiguredVariantsDisabled(t *testing.T) {
	for _, configureOne := range []bool{false, true} {
		t.Run(fmt.Sprintf("configured_%t", configureOne), func(t *testing.T) {
			svc, db := newProductServiceForTest(t)
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			pool.SetMaxOpenConns(1)
			t.Cleanup(func() { _ = pool.Close() })
			code := kafudacontract.SKUCode("plus", "PH")
			catalog := &directProductTestCatalog{options: []kafudacontract.SKUOption{
				{SKUCode: code, Plan: "plus", Country: "PH", Available: true},
				{SKUCode: kafudacontract.SKUCode("go", "US"), Plan: "go", Country: "US", Available: true},
			}}
			svc.Write.SetDirectCatalog(catalog)
			input := productwrite.CreateProductInput{
				Slug: "direct-defaults", TitleJSON: map[string]interface{}{"zh-CN": "Direct"},
				FulfillmentType: constants.FulfillmentTypeKafudaGPT,
			}
			if configureOne {
				active := true
				input.SKUs = []productwrite.ProductSKUInput{{
					SKUCode: code, PriceAmount: decimal.NewFromInt(100),
					CostPriceAmount: decimal.Zero, CostPriceProvided: true, IsActive: &active,
				}}
			}
			product, err := svc.Write.Create(input)
			if err != nil {
				t.Fatal(err)
			}
			product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
			if err != nil {
				t.Fatal(err)
			}
			if product.IsActive != configureOne {
				t.Errorf("product active = %t, want %t", product.IsActive, configureOne)
			}
			if len(product.SKUs) != 2 {
				t.Fatalf("got %d variants, want 2", len(product.SKUs))
			}
			for _, sku := range product.SKUs {
				wantActive := configureOne && sku.SKUCode == code
				if sku.DirectCostConfigured != wantActive {
					t.Errorf("variant %s cost confirmed = %t, want %t", sku.SKUCode, sku.DirectCostConfigured, wantActive)
				}
				if sku.IsActive != wantActive {
					t.Errorf("variant %s active = %t, want %t", sku.SKUCode, sku.IsActive, wantActive)
				}
			}

			// A later catalog addition must also stay disabled when saved.
			catalog.options = append(catalog.options, kafudacontract.SKUOption{
				SKUCode: kafudacontract.SKUCode("plus", "JP"), Plan: "plus", Country: "JP", Available: true,
			})
			updated, err := svc.Write.Update(fmt.Sprint(product.ID), input)
			if err != nil {
				t.Fatal(err)
			}
			updated, err = svc.Read.GetAdminByID(fmt.Sprint(updated.ID))
			if err != nil {
				t.Fatal(err)
			}
			if len(updated.SKUs) != 3 {
				t.Fatalf("got %d variants after update, want 3", len(updated.SKUs))
			}
			for _, sku := range updated.SKUs {
				wantActive := configureOne && sku.SKUCode == code
				if sku.IsActive != wantActive {
					t.Errorf("updated variant %s active = %t, want %t", sku.SKUCode, sku.IsActive, wantActive)
				}
			}
			var persisted productdomain.Product
			if err := db.First(&persisted, product.ID).Error; err != nil {
				t.Fatal(err)
			}
			if persisted.IsActive != configureOne {
				t.Errorf("persisted product active = %t, want %t", persisted.IsActive, configureOne)
			}
		})
	}
}

func TestProductDeliveryUISelection(t *testing.T) {
	svc, _ := newProductServiceForTest(t)
	svc.Write.SetDirectCatalog(&directProductTestCatalog{options: []kafudacontract.SKUOption{
		{SKUCode: kafudacontract.SKUCode("plus", "PH"), Plan: "plus", Country: "PH", Available: true},
	}})
	input := productwrite.CreateProductInput{
		Slug: "delivery-ui", TitleJSON: jsonmap.JSON{"zh-CN": "Direct"}, FulfillmentType: constants.FulfillmentTypeManual,
		DeliveryUIModule: new(productdomain.GPTStandardUI), PriceAmount: decimal.NewFromInt(100),
	}
	_, err := svc.Write.Create(input)
	require.ErrorIs(t, err, productcontract.ErrFulfillmentInvalid)
	input.FulfillmentType = constants.FulfillmentTypeKafudaGPT
	input.KafudaPricing = &productdomain.DirectPricing{Percent: decimal.NewFromInt(10)}
	created, err := svc.Write.Create(input)
	require.NoError(t, err)
	require.Equal(t, productdomain.GPTStandardUI, created.DeliveryUIModule)
	id := fmt.Sprint(created.ID)
	input.DeliveryUIModule = new("../unknown")
	_, err = svc.Write.Update(id, input)
	require.ErrorIs(t, err, productcontract.ErrFulfillmentInvalid)
	input.DeliveryUIModule = nil
	updated, err := svc.Write.Update(id, input)
	require.NoError(t, err)
	require.Equal(t, productdomain.GPTStandardUI, updated.DeliveryUIModule)
	input.DeliveryUIModule = new("")
	updated, err = svc.Write.Update(id, input)
	require.NoError(t, err)
	require.Empty(t, updated.DeliveryUIModule)
}

func TestDirectProductPersistsPricingAndSortSettings(t *testing.T) {
	svc, _ := newProductServiceForTest(t)
	svc.Write.SetDirectCatalog(&directProductTestCatalog{options: []kafudacontract.SKUOption{
		{SKUCode: kafudacontract.SKUCode("plus", "PH"), Plan: "plus", Country: "PH", Available: true},
	}})
	manualSort := true
	input := productwrite.CreateProductInput{
		Slug: "direct-pricing-settings", TitleJSON: map[string]interface{}{"zh-CN": "Direct"},
		FulfillmentType: constants.FulfillmentTypeKafudaGPT, DirectSKUManualSort: &manualSort,
		KafudaPricing: &productdomain.DirectPricing{
			Percent:   decimal.NewFromInt(10),
			MaxMarkup: decimal.NewFromInt(15),
		},
	}
	created, err := svc.Write.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	id := fmt.Sprint(created.ID)
	input.DirectSKUManualSort = nil
	input.KafudaPricing = nil
	updated, err := svc.Write.Update(id, input)
	if err != nil {
		t.Fatal(err)
	}
	if !updated.DirectSKUManualSort || updated.KafudaPricing == nil || !updated.KafudaPricing.MaxMarkup.Equal(decimal.NewFromInt(15)) {
		t.Fatalf("omitted settings were lost: %+v", updated)
	}

	manualSort = false
	input.DirectSKUManualSort = &manualSort
	input.KafudaPricing = &productdomain.DirectPricing{Percent: decimal.NewFromInt(5), MaxMarkup: decimal.Zero}
	updated, err = svc.Write.Update(id, input)
	if err != nil {
		t.Fatal(err)
	}
	if updated.DirectSKUManualSort || updated.KafudaPricing == nil || !updated.KafudaPricing.MaxMarkup.IsZero() {
		t.Fatalf("updated settings were not saved: %+v", updated)
	}
}

func TestDirectProductCostConfirmationSurvivesCatalogMerges(t *testing.T) {
	svc, db := newProductServiceForTest(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	code := kafudacontract.SKUCode("plus", "PH")
	catalog := &directProductTestCatalog{options: []kafudacontract.SKUOption{{SKUCode: code, Plan: "plus", Country: "PH", Available: true}}}
	svc.Write.SetDirectCatalog(catalog)
	active := false
	input := productwrite.CreateProductInput{
		Slug: "direct-cost", TitleJSON: map[string]interface{}{"zh-CN": "Direct"},
		FulfillmentType: constants.FulfillmentTypeKafudaGPT,
		SKUs:            []productwrite.ProductSKUInput{{SKUCode: code, PriceAmount: decimal.NewFromInt(100), IsActive: &active, SortOrder: 23}},
	}
	product, err := svc.Write.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	active = true
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); !errors.Is(err, productcontract.ErrProductPriceInvalid) {
		t.Fatalf("unconfirmed default zero allowed activation: %v", err)
	}
	input.SKUs[0].CostPriceProvided = true
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
		t.Fatalf("explicit zero cost rejected: %v", err)
	}
	product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
	if err != nil || len(product.SKUs) != 1 {
		t.Fatalf("read configured SKU: %v", err)
	}
	first := product.SKUs[0]
	if !first.DirectCostConfigured || !first.CostPriceAmount.IsZero() || !first.IsActive {
		t.Fatalf("explicit zero confirmation was lost: %+v", first)
	}
	input.SKUs[0].CostPriceAmount = decimal.NewFromInt(45)
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
		t.Fatal(err)
	}
	// A catalog-only save preserves the persisted cost, confirmation, ID and sort.
	input.SKUs = nil
	for _, available := range []bool{true, false, true} {
		catalog.options[0].Available = available
		if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
			t.Fatal(err)
		}
		product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
		if err != nil || len(product.SKUs) != 1 {
			t.Fatalf("read merged SKU: %v", err)
		}
		sku := product.SKUs[0]
		if sku.ID != first.ID || !sku.DirectCostConfigured || !sku.CostPriceAmount.Equal(decimal.NewFromInt(45)) || !sku.PriceAmount.Equal(decimal.NewFromInt(100)) || sku.SortOrder != 23 {
			t.Fatalf("catalog merge changed administrator configuration: %+v", sku)
		}
		if !available && sku.IsActive {
			t.Fatal("unavailable option stayed active")
		}
	}
	if product.SKUs[0].IsActive {
		t.Fatal("reappeared option was automatically re-enabled")
	}
	input.SKUs = []productwrite.ProductSKUInput{{SKUCode: code, PriceAmount: decimal.NewFromInt(100), IsActive: &active}}
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
		t.Fatalf("omitted cost failed to preserve confirmed cost: %v", err)
	}
	product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
	if err != nil || !product.SKUs[0].DirectCostConfigured || !product.SKUs[0].CostPriceAmount.Equal(decimal.NewFromInt(45)) || !product.SKUs[0].IsActive {
		t.Fatalf("reactivation lost confirmed cost: %+v, %v", product, err)
	}
}

func TestDirectCatalogExpiryPreservesAdministratorConfiguration(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("enabled_%t", enabled), func(t *testing.T) {
			svc, db := newProductServiceForTest(t)
			pool, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			pool.SetMaxOpenConns(1)
			t.Cleanup(func() { _ = pool.Close() })
			if err := db.AutoMigrate(&kafudadomain.Catalog{}); err != nil {
				t.Fatal(err)
			}
			ctx, now := context.Background(), time.Now().UTC()
			store := kafudastore.New(db)
			catalog := &kafudadomain.Catalog{
				Profile: "default", Enabled: true, SyncedAt: now.Add(-2 * time.Hour), ExpiresAt: now.Add(time.Hour),
				Options: []kafudadomain.CatalogOption{{Plan: "plus", Country: "PH", Product: "gpt", Label: "Plus", Available: true}},
				Cards:   []kafudadomain.CardProduct{{ProductCode: "test-card"}},
			}
			if err := store.SaveCatalog(ctx, catalog); err != nil {
				t.Fatal(err)
			}
			policy := kafudaapp.NewCommerceService(kafudaapp.CommerceOptions{
				Catalog:      kafudaapp.NewCatalogService(store, nil, "default", time.Hour),
				SalesEnabled: true, ReferenceLookupVerified: true, ProductCode: "test-card",
				MaxCostCents: 2000, AllowedKinds: []string{"new"}, WorkerReady: func(context.Context) bool { return true },
			})
			svc.Write.SetDirectCatalog(policy)
			if _, err := policy.PurchaseTerms(ctx, "plus", "PH", 0); err != nil {
				t.Fatalf("fresh catalog rejected: %v", err)
			}
			input := productwrite.CreateProductInput{
				Slug: "expiry", TitleJSON: map[string]interface{}{"zh-CN": "Direct"},
				FulfillmentType: constants.FulfillmentTypeKafudaGPT,
				SKUs: []productwrite.ProductSKUInput{{
					SKUCode: kafudacontract.SKUCode("plus", "PH"), PriceAmount: decimal.NewFromInt(100),
					CostPriceAmount: decimal.NewFromInt(45), CostPriceProvided: true, IsActive: &enabled, SortOrder: 23,
				}},
			}
			product, err := svc.Write.Create(input)
			if err != nil {
				t.Fatal(err)
			}
			product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
			if err != nil || len(product.SKUs) != 1 {
				t.Fatalf("read created SKU: %v", err)
			}
			skuID := product.SKUs[0].ID
			catalog.SyncedAt, catalog.ExpiresAt = now.Add(-time.Hour), now.Add(-time.Second)
			if err := store.SaveCatalog(ctx, catalog); err != nil {
				t.Fatal(err)
			}
			if _, err := policy.PurchaseTerms(ctx, "plus", "PH", 0); !errors.Is(err, kafudaapp.ErrQuoteUnavailable) {
				t.Fatalf("expired catalog allowed purchase terms: %v", err)
			}
			input.SKUs = nil
			for _, refresh := range []bool{false, true} {
				if refresh {
					catalog.SyncedAt, catalog.ExpiresAt = now, now.Add(time.Hour)
					if err := store.SaveCatalog(ctx, catalog); err != nil {
						t.Fatal(err)
					}
				}
				if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
					t.Fatal(err)
				}
				product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
				if err != nil || len(product.SKUs) != 1 {
					t.Fatalf("read saved SKU: %v", err)
				}
				sku := product.SKUs[0]
				if sku.ID != skuID || sku.IsActive != enabled || !sku.DirectCostConfigured || !sku.CostPriceAmount.Equal(decimal.NewFromInt(45)) || !sku.PriceAmount.Equal(decimal.NewFromInt(100)) || sku.SortOrder != 23 {
					t.Fatalf("expiry/refresh changed administrator configuration: %+v", sku)
				}
			}
			catalog.Options[0].Available = false
			catalog.SyncedAt = now.Add(time.Second)
			if err := store.SaveCatalog(ctx, catalog); err != nil {
				t.Fatal(err)
			}
			if _, err := policy.PurchaseTerms(ctx, "plus", "PH", 0); !errors.Is(err, kafudaapp.ErrQuoteUnavailable) {
				t.Fatalf("unavailable plan allowed purchase terms: %v", err)
			}
			if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
				t.Fatal(err)
			}
			product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
			if err != nil || product.SKUs[0].IsActive {
				t.Fatalf("confirmed removal did not disable SKU on save: %+v, %v", product, err)
			}
		})
	}
}

func TestDirectProductRequiresReviewAfterCatalogOnlyRemoval(t *testing.T) {
	svc, db := newProductServiceForTest(t)
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	if err := db.AutoMigrate(&kafudadomain.Catalog{}); err != nil {
		t.Fatal(err)
	}
	ctx, now := context.Background(), time.Now().UTC()
	store := kafudastore.New(db)
	catalog := &kafudadomain.Catalog{
		Profile: "default", Enabled: true, SyncedAt: now, ExpiresAt: now.Add(time.Hour),
		Options: []kafudadomain.CatalogOption{{Plan: "plus", Country: "PH", Product: "gpt", Label: "Plus", Available: true}},
		Cards:   []kafudadomain.CardProduct{{ProductCode: "test-card"}},
	}
	if err := store.SaveCatalog(ctx, catalog); err != nil {
		t.Fatal(err)
	}
	policy := kafudaapp.NewCommerceService(kafudaapp.CommerceOptions{
		Catalog:      kafudaapp.NewCatalogService(store, nil, "default", time.Hour),
		SalesEnabled: true, ReferenceLookupVerified: true, ProductCode: "test-card",
		MaxCostCents: 2000, AllowedKinds: []string{"new"}, WorkerReady: func(context.Context) bool { return true },
	})
	svc.Write.SetDirectCatalog(policy)
	active := true
	input := productwrite.CreateProductInput{
		Slug: "review", TitleJSON: map[string]interface{}{"zh-CN": "Direct"}, FulfillmentType: constants.FulfillmentTypeKafudaGPT,
		SKUs: []productwrite.ProductSKUInput{{SKUCode: kafudacontract.SKUCode("plus", "PH"), PriceAmount: decimal.NewFromInt(100), CostPriceAmount: decimal.NewFromInt(45), CostPriceProvided: true, IsActive: &active, SortOrder: 23}},
	}
	product, err := svc.Write.Create(input)
	if err != nil {
		t.Fatal(err)
	}
	product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
	if err != nil {
		t.Fatal(err)
	}
	first := product.SKUs[0]
	removed := *catalog
	removed.SyncedAt, removed.Options = now.Add(time.Second), []kafudadomain.CatalogOption{}
	if err := store.SaveCatalog(ctx, &removed); err != nil {
		t.Fatal(err)
	}
	catalog.SyncedAt = now.Add(2 * time.Second)
	if err := store.SaveCatalog(ctx, catalog); err != nil {
		t.Fatal(err)
	}
	if _, err := policy.PurchaseTerms(ctx, "plus", "PH", first.DirectCatalogRevision); !errors.Is(err, kafudaapp.ErrQuoteUnavailable) {
		t.Fatalf("catalog restoration accepted old approval: %v", err)
	}
	// The pre-removal editor cannot silently acknowledge the new revision.
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); !errors.Is(err, productcontract.ErrProductSKUInvalid) {
		t.Fatalf("legacy stale editor re-enabled variant: %v", err)
	}
	oldRevision := uint64(0)
	input.SKUs[0].DirectCatalogRevision = &oldRevision
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); !errors.Is(err, productcontract.ErrProductSKUInvalid) {
		t.Fatalf("stale revision re-enabled variant: %v", err)
	}
	input.SKUs = nil
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
		t.Fatal(err)
	}
	product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
	if err != nil || product.SKUs[0].IsActive {
		t.Fatalf("catalog-only save re-enabled variant: %+v, %v", product, err)
	}
	options, err := policy.SKUOptions(ctx)
	if err != nil || len(options) != 1 {
		t.Fatalf("review options missing: %+v, %v", options, err)
	}
	revision := options[0].CatalogRevision
	if revision != 1 {
		t.Fatalf("revision = %d, want 1", revision)
	}
	input.SKUs = []productwrite.ProductSKUInput{{SKUCode: first.SKUCode, PriceAmount: decimal.NewFromInt(100), IsActive: &active, DirectCatalogRevision: &revision, SortOrder: 23}}
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
		t.Fatal(err)
	}
	rate := money.FromDecimal(decimal.NewFromInt(12))
	input.SKUs = []productwrite.ProductSKUInput{{
		ID: first.ID, SKUCode: first.SKUCode, DirectCatalogRevision: &revision,
		KeepPriceAmount: true, KeepSortOrder: true, AffiliateRatePercent: &rate, AffiliateRatePercentSet: true,
	}}
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
		t.Fatal(err)
	}
	input.SKUs = nil
	if _, err := svc.Write.Update(fmt.Sprint(product.ID), input); err != nil {
		t.Fatal(err)
	}
	product, err = svc.Read.GetAdminByID(fmt.Sprint(product.ID))
	if err != nil {
		t.Fatal(err)
	}
	sku := product.SKUs[0]
	if sku.AffiliateRatePercent == nil || !sku.AffiliateRatePercent.Equal(rate.Decimal) || !sku.IsActive || sku.DirectCatalogRevision != 1 || sku.ID != first.ID || !sku.CostPriceAmount.Equal(decimal.NewFromInt(45)) || !sku.PriceAmount.Equal(decimal.NewFromInt(100)) || sku.SortOrder != 23 {
		t.Fatalf("review lost configuration: %+v", sku)
	}
	if _, err := policy.PurchaseTerms(ctx, "plus", "PH", sku.DirectCatalogRevision); err != nil {
		t.Fatalf("reviewed variant rejected: %v", err)
	}
}

// 创建商品时返利比例的默认值：未携带字段存 0（不参与返利），显式 null 才跟随全站，数值按请求覆盖。
// API 脚本和仍发送旧字段 is_affiliate_enabled 的客户端不会带 affiliate_rate_percent，不能因此悄悄跟随全站比例。
func TestProductServiceCreateAffiliateRateDefaults(t *testing.T) {
	svc, db := newProductServiceForTest(t)
	category := categorydomain.Category{
		Slug:     "affiliate-default-category",
		NameJSON: jsonmap.JSON{"zh-CN": "affiliate-default-category"},
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	create := func(t *testing.T, slug string, rate *money.Amount, set bool) *productdomain.Product {
		t.Helper()
		product, err := svc.Write.Create(productwrite.CreateProductInput{
			CategoryID:              category.ID,
			Slug:                    slug,
			TitleJSON:               map[string]interface{}{"zh-CN": slug},
			PriceAmount:             decimal.NewFromInt(10),
			PurchaseType:            constants.ProductPurchaseMember,
			FulfillmentType:         constants.FulfillmentTypeAuto,
			AffiliateRatePercent:    rate,
			AffiliateRatePercentSet: set,
		})
		if err != nil {
			t.Fatalf("create product %s failed: %v", slug, err)
		}
		return product
	}

	if got := create(t, "affiliate-default-missing", nil, false); got.AffiliateRatePercent == nil || !got.AffiliateRatePercent.IsZero() {
		t.Fatalf("missing field should default to 0, got %+v", got.AffiliateRatePercent)
	}
	if got := create(t, "affiliate-default-null", nil, true); got.AffiliateRatePercent != nil {
		t.Fatalf("explicit null should follow the site-wide rate, got %+v", got.AffiliateRatePercent)
	}
	custom := money.FromDecimal(decimal.NewFromInt(25))
	if got := create(t, "affiliate-default-custom", &custom, true); got.AffiliateRatePercent == nil || !got.AffiliateRatePercent.Equal(decimal.NewFromInt(25)) {
		t.Fatalf("explicit rate should be stored, got %+v", got.AffiliateRatePercent)
	}
}

func TestCreateAndUpdateProductRoutePath(t *testing.T) {
	svc, db := newProductServiceForTest(t)
	category := categorydomain.Category{
		Slug:     "value-added",
		NameJSON: jsonmap.JSON{"zh-CN": "增值服务"},
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	// Reject external URL as route_path
	if _, err := svc.Write.Create(productwrite.CreateProductInput{
		CategoryID:      category.ID,
		Slug:            "bad-route",
		TitleJSON:       map[string]interface{}{"zh-CN": "Bad"},
		PriceAmount:     decimal.Zero,
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeManual,
		RoutePath:       "https://evil.example/sms",
		RoutePathSet:    true,
	}); !errors.Is(err, productcontract.ErrProductRoutePathInvalid) {
		t.Fatalf("expected ErrProductRoutePathInvalid, got %v", err)
	}

	// Allow creating a 0-priced /sms entry product and normalize trailing slash
	created, err := svc.Write.Create(productwrite.CreateProductInput{
		CategoryID:      category.ID,
		Slug:            "codex-sms",
		TitleJSON:       map[string]interface{}{"zh-CN": "Codex接码"},
		PriceAmount:     decimal.Zero,
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeManual,
		RoutePath:       "/sms/",
		RoutePathSet:    true,
	})
	if err != nil {
		t.Fatalf("create route_path product failed: %v", err)
	}
	if created.RoutePath != "/sms" {
		t.Fatalf("created route_path = %q, want /sms", created.RoutePath)
	}

	// Update omitting RoutePathSet preserves existing /sms route_path
	preserved, err := svc.Write.Update(strconv.FormatUint(uint64(created.ID), 10), productwrite.CreateProductInput{
		CategoryID:      category.ID,
		Slug:            "codex-sms",
		TitleJSON:       map[string]interface{}{"zh-CN": "Codex接码"},
		PriceAmount:     decimal.Zero,
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeManual,
	})
	if err != nil {
		t.Fatalf("update preserving route_path failed: %v", err)
	}
	if preserved.RoutePath != "/sms" {
		t.Fatalf("preserved route_path = %q, want /sms", preserved.RoutePath)
	}

	// Update with RoutePathSet=true and empty string clears route_path
	cleared, err := svc.Write.Update(strconv.FormatUint(uint64(created.ID), 10), productwrite.CreateProductInput{
		CategoryID:      category.ID,
		Slug:            "codex-sms",
		TitleJSON:       map[string]interface{}{"zh-CN": "Codex接码"},
		PriceAmount:     decimal.NewFromFloat(4.5),
		PurchaseType:    constants.ProductPurchaseMember,
		FulfillmentType: constants.FulfillmentTypeManual,
		RoutePath:       "",
		RoutePathSet:    true,
	})
	if err != nil {
		t.Fatalf("update clearing route_path failed: %v", err)
	}
	if cleared.RoutePath != "" {
		t.Fatalf("cleared route_path = %q, want empty", cleared.RoutePath)
	}
}
