package integrationtest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	"github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type directRates map[string]float64

func (rates directRates) RatesToCNY(context.Context) (map[string]float64, time.Time, error) {
	if rates == nil {
		return nil, time.Time{}, errors.New("rates unavailable")
	}
	return rates, time.Unix(1700000000, 0).UTC(), nil
}
func (directRates) FXSource() string { return "test FX" }

func quoteReader(t *testing.T) *catalogReader {
	t.Helper()
	fee := func(text string) *d.Amount { a, err := d.ParseAmount(text); require.NoError(t, err); return &a }
	plans := d.Plans{Enabled: true, Plans: []d.Plan{{Type: "gpt-plus", Name: "Plus", ServiceCode: "chatgpt", ServiceFee: fee("0.15"), FeeConfigured: true}}}
	products := []d.CardProduct{
		{ProductCode: "other", Currency: "USD", OpenCardFee: fee("99.00"), RechargeFee: fee("19.00")},
		{ProductCode: "A1", Currency: "USD", OpenCardFee: fee("1.00"), RechargeFee: fee("0.10")},
	}
	return &catalogReader{
		plans:    func(context.Context) (d.Plans, error) { return plans, nil },
		products: func(context.Context) ([]d.CardProduct, error) { return products, nil },
		regions: func(context.Context, string) ([]d.Region, error) {
			return []d.Region{
				{Code: "US", QuotedCurrency: "USD", QuotedAmount: "20"},
				{Code: "PH", QuotedCurrency: "PHP", QuotedAmount: "1000"},
				{Code: "CL"},
			}, nil
		},
	}
}

func TestOrbitCardSyncRepricesOnlyOwnDraftAndKeepsLastRegionalQuote(t *testing.T) {
	db := readDB(t)
	ctx := t.Context()
	require.NoError(t, db.AutoMigrate(&product.Product{}, &product.ProductSKU{}))
	const oc = constants.FulfillmentTypeOrbitCard
	for i, kind := range []string{oc, constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeQuefaHosted, constants.FulfillmentTypeAvanfinity} {
		id := uint(i + 1)
		item := product.Product{ID: id, Slug: kind, CategoryID: 1, FulfillmentType: kind, TitleJSON: jsonmap.JSON{"en-US": "sample"}}
		if kind == oc {
			item.OrbitCardPricing = &product.DirectPricing{Percent: decimal.NewFromInt(10), MaxMarkup: decimal.NewFromInt(150)}
		}
		require.NoError(t, db.Create(&item).Error)
		require.NoError(t, db.Model(&item).Update("is_active", false).Error)
		for _, region := range []string{"US", "PH", "CL"} {
			sku := product.ProductSKU{ProductID: id, SKUCode: contract.SKUCode("gpt-plus", region), IsActive: true,
				SpecValuesJSON: jsonmap.JSON{"plan": "gpt-plus", "country": region}, PriceAmount: money.FromDecimal(decimal.NewFromInt(199)),
				CostPriceAmount: money.FromDecimal(decimal.NewFromInt(170)), DirectCostConfigured: true}
			if region == "PH" {
				sku.DirectMarkupPercent = new(decimal.NewFromInt(15))
			}
			require.NoError(t, db.Create(&sku).Error)
		}
	}
	reader := quoteReader(t)
	rates := directRates{"USD": 7, "PHP": 0.12}
	store := gormstore.New(db).WithPricing(productstore.PrepareOrbitCardPriceRefresh, productstore.ErrOrbitCardPriceProductsChanged)
	s := app.New(store, contract.Simulation{}, app.Live{Reader: reader, Scope: "merchant"}).WithPricingFX(rates)
	version := readEnable(t, s, d.ModeProduction, false)
	sync := func() {
		t.Helper()
		_, err := s.SyncCatalog(ctx, 8, version)
		require.NoError(t, err)
	}
	read := func() app.DirectCatalog {
		t.Helper()
		got, err := s.DirectCatalog(ctx, 8)
		require.NoError(t, err)
		require.False(t, got.Ready)
		require.False(t, got.SalesEffective)
		return got
	}
	check := func(id uint, region, cost, price string) {
		t.Helper()
		var sku product.ProductSKU
		require.NoError(t, db.Where("product_id=? AND sku_code=?", id, contract.SKUCode("gpt-plus", region)).First(&sku).Error)
		require.Equal(t, cost, sku.CostPriceAmount.StringFixed(2))
		require.Equal(t, price, sku.PriceAmount.StringFixed(2))
	}
	sync()
	first := read()
	require.Equal(t, 3, first.Pricing.AccountsPerCard)
	require.False(t, first.Pricing.SalesEnabled)
	require.Len(t, first.Options, 3)
	require.Nil(t, first.Options[0].EstimatedCostCNY, "no card selected")
	check(1, "US", "170.00", "199.00")

	policy := first.Pricing
	policy.SalesEnabled = true
	policy.CardProductCode = "A1"
	policy.RechargeFeePercent = "1"
	policy.PaymentFeePercent = "2"
	saved, err := s.ConfigurePricing(ctx, 8, policy)
	require.NoError(t, err)
	require.Equal(t, policy.Version+1, saved.Version)
	_, err = s.ConfigurePricing(ctx, 8, policy)
	require.ErrorIs(t, err, d.ErrConflict)
	sync()
	view := read()
	require.True(t, view.Pricing.SalesEnabled)
	require.Len(t, view.Options, 3)
	us := view.Options[0]
	require.True(t, us.Available)
	var synced product.ProductSKU
	require.NoError(t, db.Where("product_id=? AND sku_code=?", 1, us.SKUCode).First(&synced).Error)
	require.True(t, synced.IsActive)
	require.Equal(t, us.CatalogRevision, synced.DirectCatalogRevision)
	require.True(t, us.USDTApproximated)
	require.Equal(t, "test FX", us.CostBreakdown.FXSource)
	require.Equal(t, "2.33", us.CostBreakdown.OpenFeeCNY.StringFixed(2))
	require.Equal(t, "1.05", us.CostBreakdown.ServiceFeeCNY.StringFixed(2))
	require.Equal(t, "1.40", us.CostBreakdown.FundingFeeCNY.StringFixed(2))
	require.Equal(t, "2.90", us.CostBreakdown.PaymentFeeCNY.StringFixed(2))
	require.Equal(t, "PHP", view.Options[1].CostBreakdown.FXCurrency)
	require.Nil(t, view.Options[2].EstimatedCostCNY)
	check(1, "US", "147.68", "163.00")
	check(1, "PH", "127.08", "147.00")
	check(1, "CL", "170.00", "199.00")
	for id := uint(2); id <= 4; id++ {
		check(id, "US", "170.00", "199.00")
	}
	var item product.Product
	require.NoError(t, db.First(&item, 1).Error)
	require.False(t, item.IsActive)
	require.Equal(t, "147.00", item.PriceAmount.StringFixed(2))
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error {
		opts, err := s.SKUOptionsForUpdate(tx)
		if err != nil {
			return err
		}
		require.Equal(t, view.Options, opts)
		return nil
	}))

	// Scheduled sync uses the same quote publisher and never substitutes the
	// cheaper country when the US quote vanishes.
	reader.regions = func(context.Context, string) ([]d.Region, error) {
		return []d.Region{{Code: "US"}, {Code: "PH", QuotedAmount: "900", QuotedCurrency: "PHP"}}, nil
	}
	_, err = s.ConfigureCatalogCache(ctx, 8, version, d.CachePolicy{PolicyVersion: 1, TTLSeconds: 3600, RefreshIntervalSeconds: 0})
	require.NoError(t, err)
	row, err := store.Settings(ctx)
	require.NoError(t, err)
	row.CatalogRefresh.SyncedAt = new(time.Now().Add(-2 * time.Hour))
	require.NoError(t, db.Save(&row).Error)
	require.NoError(t, s.RefreshCatalogIfDue(ctx))
	require.Nil(t, read().Options[0].EstimatedCostCNY)
	check(1, "US", "147.68", "163.00")
	check(1, "PH", "114.71", "132.00")
	reader.regions = func(context.Context, string) ([]d.Region, error) { return nil, d.ErrUpstream }
	sync()
	for _, opt := range read().Options {
		require.Nil(t, opt.EstimatedCostCNY)
	}
	check(1, "PH", "114.71", "132.00")
}

func TestOrbitCardBatchRollbackAndPolicyRace(t *testing.T) {
	db := readDB(t)
	ctx := t.Context()
	reader := quoteReader(t)
	rates := directRates{"USD": 7, "PHP": 0.12}
	store := gormstore.New(db)
	s := app.New(store, contract.Simulation{}, app.Live{Reader: reader, Scope: "merchant"}).WithPricingFX(rates)
	version := readEnable(t, s, d.ModeProduction, false)
	sync := func() error { _, err := s.SyncCatalog(ctx, 1, version); return err }
	require.NoError(t, sync())
	input, err := s.Pricing(ctx, 1)
	require.NoError(t, err)
	input.CardProductCode = "A1"
	policy, err := s.ConfigurePricing(ctx, 1, input)
	require.NoError(t, err)
	require.NoError(t, sync())
	initial, err := s.DirectCatalog(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, 144.08, *initial.Options[0].EstimatedCostCNY)
	require.Equal(t, "0.70", initial.Options[0].CostBreakdown.FundingFeeCNY.StringFixed(2))

	// A failed product update rolls the directory and its FX marker back too.
	fail := errors.New("price write failed")
	store.WithPricing(func(tx *gorm.DB) (func([]contract.SKUOption) error, error) {
		return func(opts []contract.SKUOption) error { return fail }, nil
	}, nil)
	rates["USD"] = 8
	require.ErrorIs(t, sync(), fail)
	after, err := s.DirectCatalog(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, initial, after)
	store.WithPricing(nil, nil)

	// A concurrent pricing edit during remote I/O must abort publication
	// without deadlocking the single-connection SQLite writer.
	before := reader.regions
	reader.regions = func(ctx context.Context, plan string) ([]d.Region, error) {
		policy.OpenCardFee = "0"
		if _, err := s.ConfigurePricing(ctx, 1, policy); err != nil {
			return nil, err
		}
		return before(ctx, plan)
	}
	require.ErrorIs(t, sync(), d.ErrConflict)
	reader.regions = before
	require.NoError(t, sync())
	after, err = s.DirectCatalog(ctx, 1)
	require.NoError(t, err)
	require.Equal(t, "0.00", after.Options[0].CostBreakdown.OpenFeeCNY.StringFixed(2))
	require.Equal(t, 162.00, *after.Options[0].EstimatedCostCNY)
	s.WithPricingFX(directRates(nil))
	require.NoError(t, sync())
	after, err = s.DirectCatalog(ctx, 1)
	require.NoError(t, err)
	require.Nil(t, after.Options[0].EstimatedCostCNY)
}

func TestOrbitCardPricingOverrideAndAuthorizationIsolation(t *testing.T) {
	db := readDB(t)
	ctx := t.Context()
	reader := quoteReader(t)
	s := readService(db, app.Live{Reader: reader, Scope: "merchant"}).WithPricingFX(directRates{"USD": 7, "USDT": 6.9})
	version := readEnable(t, s, d.ModeProduction, false)
	policy, err := s.Pricing(ctx, 1)
	require.NoError(t, err)
	_, err = s.ConfigurePricing(ctx, 0, policy)
	require.ErrorIs(t, err, d.ErrForbidden)
	for _, edit := range []func(*d.DirectPricing){
		func(p *d.DirectPricing) { p.AccountsPerCard = 4 },
		func(p *d.DirectPricing) { p.ServiceFeeUSDT = "1e5" },
		func(p *d.DirectPricing) { p.OpenCardFee = "-0.1" },
		func(p *d.DirectPricing) { p.RechargeFeePercent = "0.001" },
		func(p *d.DirectPricing) { p.PaymentFeePercent = "100.01" },
		func(p *d.DirectPricing) { p.CardProductCode = "unknown" },
	} {
		bad := policy
		edit(&bad)
		_, err = s.ConfigurePricing(ctx, 1, bad)
		require.ErrorIs(t, err, d.ErrInvalid)
	}
	policy.OpenCardFee, policy.ServiceFeeUSDT, policy.RechargeFeePercent = "0", "1", "0"
	saved, err := s.ConfigurePricing(ctx, 1, policy)
	require.NoError(t, err)
	_, err = s.SyncCatalog(ctx, 1, version)
	require.NoError(t, err)
	view, err := s.DirectCatalog(ctx, 1)
	require.NoError(t, err)
	require.False(t, view.Options[0].USDTApproximated)
	require.Equal(t, 146.90, *view.Options[0].EstimatedCostCNY)
	require.Nil(t, view.Options[1].EstimatedCostCNY)
	saved.OpenCardFee = ""
	_, err = s.ConfigurePricing(ctx, 1, saved)
	require.NoError(t, err)
	view, err = s.DirectCatalog(ctx, 1)
	require.NoError(t, err)
	require.Nil(t, view.Options[0].EstimatedCostCNY, "policy changes require a fresh sync")
	_, err = s.Configure(ctx, 1, app.ConfigInput{Version: version, Mode: d.ModeProduction, Enabled: false})
	require.NoError(t, err)
	view, err = s.DirectCatalog(ctx, 1)
	require.NoError(t, err)
	require.Empty(t, view.Options)
}
