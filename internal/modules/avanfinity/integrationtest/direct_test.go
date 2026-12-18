package integrationtest

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	avanfinityapp "github.com/dujiao-next/internal/modules/avanfinity/application"
	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	avanfinitydomain "github.com/dujiao-next/internal/modules/avanfinity/domain"
	avanfinitygorm "github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	avanfinityhttp "github.com/dujiao-next/internal/modules/avanfinity/transport/http"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	productwrite "github.com/dujiao-next/internal/modules/catalog/product/application/write"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgorm "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	ordergorm "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	avanfinityworkflow "github.com/dujiao-next/internal/workflows/avanfinity/application"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeDirectGateway struct {
	plans         avanfinitycontract.LivePlansData
	cards         []avanfinitycontract.LiveCardProduct
	quotes        []avanfinitydomain.Reference
	quotesErr     error
	balance       avanfinitydomain.Balance
	preflightResp *avanfinitycontract.PreflightResult
	createResp    *avanfinitycontract.DirectOrderSnapshot
	createErr     error
	getResp       *avanfinitycontract.DirectOrderSnapshot
	lastCreateReq *avanfinitycontract.CreateOrderRequest
}

func (f *fakeDirectGateway) Plans(context.Context) (avanfinitycontract.LivePlansData, error) {
	return f.plans, nil
}
func (f *fakeDirectGateway) Products(context.Context) ([]avanfinitycontract.LiveCardProduct, error) {
	return f.cards, nil
}
func (f *fakeDirectGateway) Quotes(context.Context) ([]avanfinitydomain.Reference, error) {
	return f.quotes, f.quotesErr
}
func (f *fakeDirectGateway) Balance(context.Context) (avanfinitydomain.Balance, error) {
	return f.balance, nil
}
func (f *fakeDirectGateway) Preflight(context.Context, avanfinitycontract.PreflightRequest) (*avanfinitycontract.PreflightResult, error) {
	return f.preflightResp, nil
}
func (f *fakeDirectGateway) CreateOrder(_ context.Context, req avanfinitycontract.CreateOrderRequest) (*avanfinitycontract.DirectOrderSnapshot, error) {
	cp := req
	f.lastCreateReq = &cp
	if f.createErr != nil {
		return nil, f.createErr
	}
	return f.createResp, nil
}
func (f *fakeDirectGateway) GetOrder(context.Context, string) (*avanfinitycontract.DirectOrderSnapshot, error) {
	return f.getResp, nil
}

type fakeFX struct {
	rates     map[string]float64
	updatedAt time.Time
}

func (fakeFX) FXSource() string { return "test-fx" }

func (f fakeFX) RatesToCNY(context.Context) (map[string]float64, time.Time, error) {
	return f.rates, f.updatedAt, nil
}

type testPricedDirectStore struct {
	avanfinitycontract.DirectStore
	db *gorm.DB
}

func (s *testPricedDirectStore) SaveCatalog(ctx context.Context, catalog *avanfinitydomain.DirectCatalog) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		refresh, err := productgorm.PrepareAvanfinityPriceRefresh(tx)
		if err != nil {
			return err
		}
		store := avanfinitygorm.New(tx)
		if err := store.SaveCatalog(ctx, catalog); err != nil {
			return err
		}
		current, err := store.GetCatalog(ctx, catalog.Profile)
		if err != nil {
			return err
		}
		return refresh(avanfinityapp.CatalogSKUOptions(current))
	})
}

type testProductUOW struct {
	db *gorm.DB
}

func (u *testProductUOW) WithinTransaction(fn func(productwrite.TransactionRepositories) error) error {
	return u.db.Transaction(func(tx *gorm.DB) error {
		return fn(productwrite.TransactionRepositories{
			AvanfinityCatalog: avanfinitygorm.New(tx),
			Products:          productgorm.NewProductStore(tx),
			SKUs:              productgorm.NewSKUStore(tx),
		})
	})
}

func i64(v int64) *int64 { return &v }

func newDirectTestGateway() *fakeDirectGateway {
	return &fakeDirectGateway{
		plans: avanfinitycontract.LivePlansData{
			Version: 20261217,
			Plans: []avanfinitycontract.LivePlanItem{
				{Key: "plus", Label: "Plus", Enabled: true, Currency: "USD", ServiceFee: "1.00", Expected: i64(2000), Min: i64(1500), Max: i64(2500)},
				{Key: "pro_5x", Label: "Pro 5x", Enabled: true, Currency: "USD", ServiceFee: "2.00", Expected: i64(10000), Min: i64(9000), Max: i64(11000)},
			},
			Regions: []avanfinitydomain.Region{
				{Country: "US", Currency: "USD"},
				{Country: "JP", Currency: "JPY"},
			},
		},
		cards: []avanfinitycontract.LiveCardProduct{
			{
				Code:             "AV_CARD_01",
				Name:             "Avanfinity GPT Card",
				OpenFee:          "1.50",
				Rate:             "0.02",
				Min:              "5.00",
				Max:              "500.00",
				OpenQuoteVersion: "qv_1",
				CanOpen:          true,
				Restricted:       false,
			},
		},
		quotes: []avanfinitydomain.Reference{
			{Plan: "plus", Country: "US", Currency: "USD", Amount: "20.00", USD: "20.00"},
			{Plan: "plus", Country: "JP", Currency: "JPY", Amount: "3000", USD: "19.50"},
			{Plan: "pro_5x", Country: "US", Currency: "USD", Amount: "100.00", USD: "100.00"},
		},
		balance: avanfinitydomain.Balance{Available: "250.00", Total: "250.00"},
	}
}

func TestDirectFeeConfig(t *testing.T) {
	_, db := setup(t)
	store := avanfinitygorm.New(db)
	opts := avanfinityapp.DirectConfigServiceOptions{Store: store}
	svc := avanfinityapp.NewDirectConfigService(t.Context(), opts)
	router := gin.New()
	avanfinityhttp.RegisterDirectAdminRoutes(router.Group("/admin"), &avanfinityhttp.DirectAdminHandler{Config: svc})
	type feeConfig struct {
		OpenFeeShares     int    `json:"open_fee_shares"`
		ServiceFeeCents   *int64 `json:"service_fee_cents"`
		OpenFeeCents      *int64 `json:"open_fee_cents"`
		FundingFeeRateBPS *int   `json:"funding_fee_rate_bps"`
		PaymentFeeRateBPS *int   `json:"payment_fee_rate_bps"`
	}
	request := func(method, payload string, expectedCode int) feeConfig {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/admin/avanfinity/direct/config", strings.NewReader(payload)))
		var body struct {
			Code int       `json:"status_code"`
			Data feeConfig `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Equal(t, expectedCode, body.Code)
		return body.Data
	}
	want := feeConfig{OpenFeeShares: 3, PaymentFeeRateBPS: new(0)}
	require.Equal(t, want, request("GET", "", response.CodeOK))
	want.ServiceFeeCents, want.OpenFeeCents, want.FundingFeeRateBPS = i64(0), i64(0), new(0)
	require.Equal(t, want, request("PUT", `{"service_fee_cents":0,"open_fee_cents":0,"funding_fee_rate_bps":0}`, response.CodeOK))
	require.Equal(t, want, request("GET", "", response.CodeOK))
	want.OpenFeeShares = 2
	require.Equal(t, want, request("PUT", `{"open_fee_shares":2}`, response.CodeOK))
	want.PaymentFeeRateBPS = new(10_000)
	require.Equal(t, want, request("PUT", `{"payment_fee_rate_bps":10000}`, response.CodeOK))
	want.ServiceFeeCents, want.OpenFeeCents, want.FundingFeeRateBPS, want.PaymentFeeRateBPS = i64(20), i64(100), new(150), new(65)
	require.Equal(t, want, request("PUT", `{"service_fee_cents":20,"open_fee_cents":100,"funding_fee_rate_bps":150,"payment_fee_rate_bps":65}`, response.CodeOK))
	require.Equal(t, want, request("PUT", `{"max_cost_cents":3000}`, response.CodeOK))
	for _, invalid := range []string{
		`{"open_fee_shares":0}`, `{"open_fee_shares":4}`, `{"open_fee_shares":1.5}`,
		`{"service_fee_cents":-1}`, `{"service_fee_cents":100000001}`, `{"service_fee_cents":1.5}`,
		`{"open_fee_cents":-1}`, `{"open_fee_cents":100000001}`, `{"open_fee_cents":1.5}`,
		`{"funding_fee_rate_bps":-1}`, `{"funding_fee_rate_bps":10001}`, `{"funding_fee_rate_bps":1.5}`,
		`{"service_fee_cents":0,"clear_service_fee":true}`, `{"open_fee_cents":0,"clear_open_fee":true}`,
		`{"funding_fee_rate_bps":0,"clear_funding_fee_rate":true}`,
		`{"payment_fee_rate_bps":-1}`, `{"payment_fee_rate_bps":10001}`, `{"payment_fee_rate_bps":1.5}`,
	} {
		request("PUT", invalid, response.CodeBadRequest)
	}
	restored := avanfinityapp.NewDirectConfigService(t.Context(), opts).Snapshot()
	require.Equal(t, 2, restored.Config.OpenFeeShares)
	require.Equal(t, want.ServiceFeeCents, restored.Config.ServiceFeeCents)
	require.Equal(t, want.OpenFeeCents, restored.Config.OpenFeeCents)
	require.Equal(t, want.FundingFeeRateBPS, restored.Config.FundingFeeRateBPS)
	require.Equal(t, 65, restored.Config.PaymentFeeRateBPS)
	require.Equal(t, int64(3000), restored.Config.MaxCostCents)
	require.False(t, restored.Config.SalesEnabled)
	want.OpenFeeCents = nil
	require.Equal(t, want, request("PUT", `{"clear_open_fee":true}`, response.CodeOK))
	want.ServiceFeeCents, want.FundingFeeRateBPS, want.PaymentFeeRateBPS = nil, nil, new(0)
	require.Equal(t, want, request("PUT", `{"clear_service_fee":true,"clear_funding_fee_rate":true,"payment_fee_rate_bps":0}`, response.CodeOK))
	require.Equal(t, want, request("GET", "", response.CodeOK))
}

func TestDirectFeeChangePreservesCredentials(t *testing.T) {
	_, db := setup(t)
	ctx := t.Context()
	opts := avanfinityapp.DirectConfigServiceOptions{Store: avanfinitygorm.New(db), AppSecretKey: "test-key"}
	svc := avanfinityapp.NewDirectConfigService(ctx, opts)
	id, secret := "app_"+strings.Repeat("a", 32), "sk_"+strings.Repeat("b", 64)
	_, err := svc.Update(ctx, avanfinityapp.DirectConfigPatch{AppID: &id, AppSecret: &secret})
	check(t, err)
	_, err = svc.Update(ctx, avanfinityapp.DirectConfigPatch{PaymentFeeRateBPS: new(60)})
	check(t, err)
	opts.AppSecretKey = "different-test-key"
	rotated := avanfinityapp.NewDirectConfigService(ctx, opts)
	_, err = rotated.Update(ctx, avanfinityapp.DirectConfigPatch{PaymentFeeRateBPS: new(75)})
	require.ErrorIs(t, err, avanfinityapp.ErrDirectConfigLoadFailed)
	saved, err := svc.Get(ctx)
	check(t, err)
	require.Equal(t, id, saved.Config.AppID)
	require.Equal(t, secret, saved.Config.AppSecret)
	require.Equal(t, 60, saved.Config.PaymentFeeRateBPS)
}

func TestDirectConfigEncryptSyncRepriceAndLifecycle(t *testing.T) {
	_, db := setup(t)
	if err := db.AutoMigrate(
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&orderdomain.Order{},
		&orderdomain.OrderItem{},
		&fulfillmentdomain.Fulfillment{},
	); err != nil {
		t.Fatalf("automigrate extra models: %v", err)
	}
	ctx := t.Context()
	gw := newDirectTestGateway()
	fx := fakeFX{rates: map[string]float64{"USD": 7.2}}
	store := avanfinitygorm.New(db)
	pricedStore := &testPricedDirectStore{DirectStore: store, db: db}

	const appKey = "test-only-avanfinity-direct-32b!"
	catalogSvc := avanfinityapp.NewDirectCatalogService(pricedStore, gw, avanfinitydomain.DefaultDirectProfile, time.Hour).WithPricingFX(fx)
	workerUp := false
	commerceSvc := avanfinityapp.NewDirectCommerceService(avanfinityapp.DirectCommerceOptions{
		Catalog:      catalogSvc,
		SalesEnabled: false,
		WorkerReady:  func(context.Context) bool { return workerUp },
	})

	// 1. DirectConfigService rejects weak key and encrypts credentials when key is strong.
	weakCfg := avanfinityapp.NewDirectConfigService(ctx, avanfinityapp.DirectConfigServiceOptions{
		Store:        store,
		Profile:      avanfinitydomain.DefaultDirectProfile,
		AppSecretKey: "change-me-32-byte-secret-key!!",
	})
	appID := "app_" + strings.Repeat("a", 32)
	appSecret := "sk_" + strings.Repeat("b", 64)
	if _, err := weakCfg.Update(ctx, avanfinityapp.DirectConfigPatch{AppID: &appID, AppSecret: &appSecret}); err != avanfinityapp.ErrDirectConfigKeyUnavailable {
		t.Fatalf("expected ErrDirectConfigKeyUnavailable, got %v", err)
	}

	var applied avanfinityapp.DirectRuntimeConfig
	cfgSvc := avanfinityapp.NewDirectConfigService(ctx, avanfinityapp.DirectConfigServiceOptions{
		Store:        store,
		Profile:      avanfinitydomain.DefaultDirectProfile,
		AppSecretKey: appKey,
		GatewayFactory: func(_ string, gotID, gotSecret string) (avanfinitycontract.DirectGateway, error) {
			if gotID != appID || gotSecret != appSecret {
				t.Fatalf("unexpected credentials passed to gateway factory")
			}
			return gw, nil
		},
	})
	cfgSvc.SetOnApply(func(snap avanfinityapp.DirectConfigSnapshot) {
		applied = snap.Config
		catalogSvc.ApplyRuntime(snap.Gateway, snap.Config)
		commerceSvc.UpdatePolicy(snap.Config.SalesEnabled && snap.Gateway != nil, snap.Config.ProductCode, snap.Config.MaxCostCents)
	})

	cardCode := "AV_CARD_01"
	maxCost := int64(5000)
	salesOff := false
	snap, err := cfgSvc.Update(ctx, avanfinityapp.DirectConfigPatch{
		AppID:        &appID,
		AppSecret:    &appSecret,
		ProductCode:  &cardCode,
		MaxCostCents: &maxCost,
		SalesEnabled: &salesOff,
	})
	check(t, err)
	if !snap.Configured || snap.Config.AppIDSuffix != "aaaaaa" || applied.ProductCode != "AV_CARD_01" {
		t.Fatalf("unexpected config snapshot: %+v", snap)
	}
	rawSetting, err := store.GetDirectSetting(ctx, avanfinitydomain.DefaultDirectProfile)
	check(t, err)
	require.Equal(t, 3, rawSetting.OpenFeeShares)
	if strings.Contains(rawSetting.EncryptedCredentials, appID) || strings.Contains(rawSetting.EncryptedCredentials, appSecret) {
		t.Fatal("credentials stored in plaintext")
	}

	testRes, err := cfgSvc.TestConnection(ctx, nil)
	check(t, err)
	if !testRes.Enabled || len(testRes.Cards) != 1 || testRes.OptionsCount != 4 || testRes.Balance.Available != "250.00" {
		t.Fatalf("unexpected test result: %+v", testRes)
	}

	// 2. Sync catalog and verify fail-closed reasons until worker & sales are both enabled.
	cat, err := catalogSvc.Sync(ctx)
	check(t, err)
	if !cat.Enabled || len(cat.Options) != 4 {
		t.Fatalf("expected 4 options (2 plans x 2 regions), got %d", len(cat.Options))
	}
	if opt, ok := cat.FindOption("pro_5x", "JP"); !ok || !opt.Available || opt.AmountUSD != "" || opt.EstimatedLocalMinor != nil || opt.EstimatedCostCNY != nil {
		t.Fatalf("unquoted pro_5x/JP must remain selectable without a fabricated cost: %+v", opt)
	}
	plusUS, ok := cat.FindOption("plus", "US")
	if !ok || !plusUS.Available || plusUS.EstimatedCostCNY == nil || *plusUS.EstimatedCostCNY <= 0 {
		t.Fatalf("expected available plus/US with CNY cost, got %+v", plusUS)
	}
	if reason := commerceSvc.CatalogSalesBlockReason(ctx, cat); reason != "sales_disabled" {
		t.Fatalf("expected sales_disabled, got %q", reason)
	}
	salesOn := true
	_, err = cfgSvc.Update(ctx, avanfinityapp.DirectConfigPatch{SalesEnabled: &salesOn})
	check(t, err)
	if reason := commerceSvc.CatalogSalesBlockReason(ctx, cat); reason != "worker_not_ready" {
		t.Fatalf("expected worker_not_ready, got %q", reason)
	}
	workerUp = true
	if reason := commerceSvc.CatalogSalesBlockReason(ctx, cat); reason != "" {
		t.Fatalf("expected ready for sales, got %q", reason)
	}

	// 3. Create a real mall product with fulfillment_type=avanfinity & automatic avanfinity_pricing.
	category := &categorydomain.Category{Slug: "gpt", NameJSON: jsonmap.JSON{"zh-CN": "GPT"}}
	check(t, db.Create(category).Error)

	writeSvc := productwrite.NewWriteService(productwrite.Options{
		Products:     productgorm.NewProductStore(db),
		SKUs:         productgorm.NewSKUStore(db),
		Categories:   &stubCategoryRepo{category: category},
		Transactions: &testProductUOW{db: db},
	})
	writeSvc.SetAvanfinityCatalog(commerceSvc)

	rev := cat.Revision("plus", "US")
	active := true
	created, err := writeSvc.Create(productwrite.CreateProductInput{
		CategoryID:      category.ID,
		Slug:            "chatgpt-avanfinity",
		TitleJSON:       map[string]any{"zh-CN": "ChatGPT Avanfinity 直充"},
		FulfillmentType: constants.FulfillmentTypeAvanfinity,
		PurchaseType:    constants.ProductPurchaseMember,
		IsActive:        &active,
		AvanfinityPricing: &productdomain.DirectPricing{
			Percent:   decimal.RequireFromString("10"),
			MaxMarkup: decimal.RequireFromString("50"),
		},
		SKUs: []productwrite.ProductSKUInput{{
			SKUCode:               avanfinitycontract.SKUCode("plus", "US"),
			SpecValuesJSON:        map[string]any{"plan": "plus", "country": "US"},
			IsActive:              &active,
			DirectCatalogRevision: &rev,
		}},
	})
	check(t, err)
	if created.FulfillmentType != constants.FulfillmentTypeAvanfinity || len(created.SKUs) != 1 {
		t.Fatalf("unexpected created product: %+v", created)
	}
	if constants.BuyerFulfillmentType(created.FulfillmentType) != constants.FulfillmentTypeGPTDirect {
		t.Fatalf("buyer projection must mask avanfinity as gpt_direct")
	}
	initialPrice := created.SKUs[0].PriceAmount.Decimal
	require.Equal(t, "158.11", created.SKUs[0].CostPriceAmount.String())
	require.Equal(t, "174.00", initialPrice.StringFixed(2))
	// Only a new sync applies a different share count to the saved SKU.
	for _, tc := range []struct {
		shares      int
		cost, price string
	}{{1, "165.31", "182.00"}, {2, "159.91", "176.00"}, {3, "158.11", "174.00"}} {
		_, err = cfgSvc.Update(ctx, avanfinityapp.DirectConfigPatch{OpenFeeShares: &tc.shares})
		check(t, err)
		_, err = catalogSvc.Sync(ctx)
		check(t, err)
		var sku productdomain.ProductSKU
		check(t, db.First(&sku, created.SKUs[0].ID).Error)
		require.Equal(t, tc.cost, sku.CostPriceAmount.String())
		require.Equal(t, tc.price, sku.PriceAmount.String())
	}

	// Fee overrides apply to the next sync. The quote and card data used for
	// actual supplier operations must keep their original values.
	override, err := cfgSvc.Update(ctx, avanfinityapp.DirectConfigPatch{
		ServiceFeeCents: i64(50), OpenFeeCents: i64(90), FundingFeeRateBPS: new(100), PaymentFeeRateBPS: new(200),
	})
	check(t, err)
	*override.Config.OpenFeeCents = 900
	require.Equal(t, i64(90), cfgSvc.Snapshot().Config.OpenFeeCents)
	assertPrice := func(cost, sale, paymentEstimate string) {
		t.Helper()
		var sku productdomain.ProductSKU
		check(t, db.First(&sku, created.SKUs[0].ID).Error)
		require.Equal(t, cost, sku.CostPriceAmount.String())
		require.Equal(t, sale, sku.PriceAmount.String())
		require.Equal(t, paymentEstimate, sku.DirectPaymentEstimate.String())
	}
	assertPrice("158.11", "174.00", "0.00")
	for range 2 {
		withFees, err := catalogSvc.Sync(ctx)
		check(t, err)
		// (20 + 0.50 + 0.90/3 + 23*1%) * 7.2 * 1.02 = 154.44432.
		// The 3.02 saved on the SKU reconciles its cost to the rounded subtotal,
		// even though the independently rounded payment fee is 3.03.
		assertPrice("154.44", "170.00", "3.02")
		opt, ok := withFees.FindOption("plus", "US")
		require.True(t, ok)
		require.Equal(t, "1.00", opt.ServiceFeeUSD)
		require.Equal(t, "1.50", withFees.Cards[0].OpenFee)
		require.Equal(t, "0.02", withFees.Cards[0].RechargeRate)
		b := opt.CostBreakdown
		require.NotNil(t, b)
		require.Equal(t, "3.60", b.ServiceFeeCNY.String())
		require.Equal(t, "2.16", b.OpenFeeCNY.String())
		require.Equal(t, "23.00", b.FundingAmountUSD)
		require.Equal(t, new(100.0), b.FundingFeeRateBPS)
		require.Equal(t, "1.66", b.FundingFeeCNY.String())
		require.Equal(t, new(200), b.PaymentFeeRateBPS)
		require.Equal(t, "151.42", b.SubtotalCNY.String())
		require.Equal(t, "3.03", b.PaymentFeeCNY.String())
	}
	_, err = cfgSvc.Update(ctx, avanfinityapp.DirectConfigPatch{
		ServiceFeeCents: i64(0), OpenFeeCents: i64(0), FundingFeeRateBPS: new(0), PaymentFeeRateBPS: new(0),
	})
	check(t, err)
	_, err = catalogSvc.Sync(ctx)
	check(t, err)
	assertPrice("144.00", "159.00", "0.00")
	_, err = cfgSvc.Update(ctx, avanfinityapp.DirectConfigPatch{
		ClearServiceFee: true, ClearOpenFee: true, ClearFundingFeeRate: true,
	})
	check(t, err)
	_, err = catalogSvc.Sync(ctx)
	check(t, err)
	assertPrice("158.11", "174.00", "0.00")

	// Re-sync with higher quote -> SKU price automatically reprices atomically!
	gw.quotes[0].USD = "25.00"
	_, err = catalogSvc.Sync(ctx)
	check(t, err)
	var updatedSKU productdomain.ProductSKU
	check(t, db.First(&updatedSKU, created.SKUs[0].ID).Error)
	if !updatedSKU.PriceAmount.Decimal.GreaterThan(initialPrice) {
		t.Fatalf("expected repriced SKU > %s, got %s", initialPrice, updatedSKU.PriceAmount.Decimal)
	}

	// An absent US quote must not reset the SKU to the plan baseline.
	gw.quotes = gw.quotes[1:]
	gw.quotes[0].USD = "16.83"
	partial, err := catalogSvc.Sync(ctx)
	check(t, err)
	us, _ := partial.FindOption("plus", "US")
	jp, _ := partial.FindOption("plus", "JP")
	if !us.Available || us.EstimatedLocalMinor != nil || us.EstimatedCostCNY != nil || jp.AmountUSD != "16.83" || jp.EstimatedCostCNY == nil {
		t.Fatalf("unexpected partial sync: US=%+v JP=%+v", us, jp)
	}
	var retained productdomain.ProductSKU
	check(t, db.First(&retained, updatedSKU.ID).Error)
	if !retained.PriceAmount.Decimal.Equal(updatedSKU.PriceAmount.Decimal) || !retained.CostPriceAmount.Decimal.Equal(updatedSKU.CostPriceAmount.Decimal) {
		t.Fatal("missing regional quote changed the SKU price or cost")
	}
	gw.quotesErr = avanfinitydomain.ErrThrottle
	if _, err := catalogSvc.Sync(ctx); err != gw.quotesErr {
		t.Fatalf("quote failure not propagated: %v", err)
	}
	preserved, err := catalogSvc.Cached(ctx)
	check(t, err)
	if preserved == nil || !preserved.SyncedAt.Equal(partial.SyncedAt) {
		t.Fatal("failed quote fetch replaced the last successful snapshot")
	}
	gw.quotesErr = nil

	// 4. End-to-end SubmitBuyerSession + ApplyOrderResult + completion.
	orderStore := ordergorm.New(db, appKey)
	recordsSvc := avanfinityapp.NewDirectRecordService(store)

	now := time.Now().UTC()
	parent := &orderdomain.Order{
		OrderNo:        "AVORD0001",
		UserID:         7,
		Status:         constants.OrderStatusPaid,
		Currency:       "CNY",
		OriginalAmount: updatedSKU.PriceAmount,
		TotalAmount:    updatedSKU.PriceAmount,
		PaidAt:         &now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	check(t, db.Create(parent).Error)
	child := &orderdomain.Order{
		OrderNo:        "AVORD0001-1",
		ParentID:       &parent.ID,
		UserID:         7,
		Status:         constants.OrderStatusPaid,
		Currency:       "CNY",
		OriginalAmount: updatedSKU.PriceAmount,
		TotalAmount:    updatedSKU.PriceAmount,
		PaidAt:         &now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	check(t, db.Create(child).Error)
	check(t, db.Create(&orderdomain.OrderItem{
		OrderID:         child.ID,
		ProductID:       created.ID,
		SKUID:           updatedSKU.ID,
		TitleJSON:       jsonmap.JSON{"zh-CN": "ChatGPT Plus"},
		UnitPrice:       updatedSKU.PriceAmount,
		Quantity:        1,
		TotalPrice:      updatedSKU.PriceAmount,
		FulfillmentType: constants.FulfillmentTypeAvanfinity,
	}).Error)
	check(t, db.Create(&avanfinitydomain.DirectRecharge{
		OrderID: child.ID,
		Stage:   avanfinitydomain.DirectStageWaiting,
		Snapshot: avanfinitydomain.DirectSnapshot{
			Plan:           "plus",
			Country:        "US",
			Currency:       "USD",
			ProductCode:    "AV_CARD_01",
			PaymentProfile: avanfinitydomain.DefaultDirectProfile,
			MaxCostCents:   5000,
		},
		CreatedAt: now,
		UpdatedAt: now,
	}).Error)

	gw.preflightResp = &avanfinitycontract.PreflightResult{
		Email:              "alice@example.com",
		PreflightToken:     "pf_tok_123",
		PreflightExpiresAt: time.Now().UTC().Add(5 * time.Minute),
		PaymentCountry:     "US",
		PaymentCurrency:    "USD",
		Quotes:             map[string]avanfinitycontract.PreflightQuote{"plus": {Currency: "USD", AmountMinor: 2000}},
		QuoteEstimatesUSD:  map[string]string{"plus": "20.00"},
	}
	// With the full $1.50 opening fee the debit is $25.96. Incorrectly sharing
	// that fee here would let a $24.96 debit slip through the $25 cap.
	_, reason, err := avanfinityapp.BuildCheckedSubmission(avanfinitydomain.DirectSnapshot{
		Plan: "plus", Country: "US", Currency: "USD", ProductCode: cardCode, MaxCostCents: 2500,
	}, &avanfinitydomain.DirectAttempt{}, "", gw.plans, gw.cards, gw.preflightResp)
	require.ErrorIs(t, err, avanfinitycontract.ErrCostLimitExceeded)
	require.Equal(t, avanfinitydomain.DirectReasonCostLimitExceeded, reason)

	charged := int64(2596)
	gw.createResp = &avanfinitycontract.DirectOrderSnapshot{
		ID:               "11111111-2222-3333-4444-555555555555",
		Status:           "completed",
		OperationStatus:  "SUCCEEDED",
		PaymentStatus:    "paid",
		TargetConfirmed:  true,
		ProcessingActive: false,
		ProcessingStatus: "finished",
		ChargedUSDCents:  &charged,
	}

	childID, completed, err := avanfinityworkflow.SubmitBuyerSession(ctx, orderStore, recordsSvc, gw, parent.OrderNo, 7, `{"accessToken":"tok"}`, 10*time.Second)
	check(t, err)
	if childID != child.ID || !completed {
		t.Fatalf("expected completed child %d, got child=%d completed=%v", child.ID, childID, completed)
	}
	if gw.lastCreateReq == nil || gw.lastCreateReq.AutoCard.ProductCode != "AV_CARD_01" || gw.lastCreateReq.IdempotencyKey == "" {
		t.Fatalf("unexpected upstream create request: %+v", gw.lastCreateReq)
	}
	require.Equal(t, "1.5000", gw.lastCreateReq.AutoCard.ExpectedOpenFee)
	var refreshedParent orderdomain.Order
	check(t, db.First(&refreshedParent, parent.ID).Error)
	if refreshedParent.Status != constants.OrderStatusCompleted {
		t.Fatalf("expected completed parent order, got %s", refreshedParent.Status)
	}
}

func TestClassifyUpstreamOrderConservativeRules(t *testing.T) {
	now := time.Now().UTC()
	// Paid but targetConfirmed=false -> manual_review (never auto-complete, never auto-refund)
	unconfirmed := avanfinityapp.ClassifyUpstreamOrder(avanfinitycontract.DirectOrderSnapshot{
		Status:          "completed",
		OperationStatus: "SUCCEEDED",
		PaymentStatus:   "paid",
		TargetConfirmed: false,
	}, now, now, time.Hour)
	if unconfirmed.RechargeStage != avanfinitydomain.DirectStageManualReview || unconfirmed.ReasonCode != avanfinitydomain.DirectReasonTargetUnconfirmed || unconfirmed.ReleaseActive {
		t.Fatalf("unexpected unconfirmed classification: %+v", unconfirmed)
	}

	// Partially paid -> manual_review, ActiveOrderID stays locked
	partial := avanfinityapp.ClassifyUpstreamOrder(avanfinitycontract.DirectOrderSnapshot{
		Status:          "failed",
		OperationStatus: "RECONCILE_REQUIRED",
		PaymentStatus:   "partially_paid",
	}, now, now, time.Hour)
	if partial.RechargeStage != avanfinitydomain.DirectStageManualReview || partial.ReleaseActive {
		t.Fatalf("unexpected partial classification: %+v", partial)
	}

	// Declined before payment & compensated -> manual_delivery & releases active lock
	declined := avanfinityapp.ClassifyUpstreamOrder(avanfinitycontract.DirectOrderSnapshot{
		Status:           "declined",
		OperationStatus:  "COMPENSATED",
		PaymentStatus:    "not_submitted",
		ProcessingActive: false,
	}, now, now, time.Hour)
	if declined.RechargeStage != avanfinitydomain.DirectStageManualDelivery || !declined.ReleaseActive {
		t.Fatalf("unexpected declined classification: %+v", declined)
	}
}

type failedDirectConfigRead struct {
	avanfinityhttp.DirectConfigUseCase
}

func (failedDirectConfigRead) Get(context.Context) (avanfinityapp.DirectConfigSnapshot, error) {
	return avanfinityapp.DirectConfigSnapshot{}, avanfinityapp.ErrDirectConfigLoadFailed
}

func TestAdminDirectSyncReloadsOtherInstanceConfig(t *testing.T) {
	_, db := setup(t)
	ctx := t.Context()
	store := avanfinitygorm.New(db)
	gw := newDirectTestGateway()
	opts := avanfinityapp.DirectConfigServiceOptions{
		Store: store, AppSecretKey: "test-key",
		GatewayFactory: func(string, string, string) (avanfinitycontract.DirectGateway, error) { return gw, nil },
	}
	writer := avanfinityapp.NewDirectConfigService(ctx, opts)
	reader := avanfinityapp.NewDirectConfigService(ctx, opts)
	catalog := avanfinityapp.NewDirectCatalogService(store, nil, "", time.Hour).WithPricingFX(fakeFX{rates: map[string]float64{"USD": 7.2}})
	catalog.WithAutoSyncConfig(reader)
	reader.SetOnApply(func(snap avanfinityapp.DirectConfigSnapshot) {
		catalog.ApplyRuntime(snap.Gateway, snap.Config)
	})
	handler := &avanfinityhttp.DirectAdminHandler{
		Config: reader, Catalog: catalog, IsConfigured: func() bool { return reader.Snapshot().Configured },
	}
	router := gin.New()
	avanfinityhttp.RegisterDirectAdminRoutes(router.Group("/admin"), handler)
	sync := func(expectedCode int) {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("POST", "/admin/avanfinity/direct/catalog/sync", nil))
		var body struct {
			Code int `json:"status_code"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Equal(t, expectedCode, body.Code)
	}
	_, err := writer.Update(ctx, avanfinityapp.DirectConfigPatch{
		AppID: new("app_" + strings.Repeat("a", 32)), AppSecret: new("sk_" + strings.Repeat("b", 64)),
		ProductCode: &gw.cards[0].Code, PaymentFeeRateBPS: new(200),
	})
	check(t, err)
	require.False(t, reader.Snapshot().Configured)
	sync(response.CodeOK)
	current, err := catalog.Cached(ctx)
	check(t, err)
	quote, ok := current.FindOption("plus", "US")
	require.True(t, ok)
	require.Equal(t, new(161.27), quote.EstimatedCostCNY)
	require.Equal(t, new(200), quote.CostBreakdown.PaymentFeeRateBPS)
	handler.Config = failedDirectConfigRead{reader}
	sync(response.CodeInternal)
	retained, err := catalog.Cached(ctx)
	check(t, err)
	require.Equal(t, current.SyncedAt, retained.SyncedAt)
	_, err = writer.Update(ctx, avanfinityapp.DirectConfigPatch{PaymentFeeRateBPS: new(0)})
	check(t, err)
	updated, err := catalog.SyncOnDemand(ctx, 0)
	check(t, err)
	quote, ok = updated.FindOption("plus", "US")
	require.True(t, ok)
	require.Equal(t, new(158.11), quote.EstimatedCostCNY)
	require.Equal(t, new(0), quote.CostBreakdown.PaymentFeeRateBPS)
}

func TestDirectCatalogCostBreakdownSnapshot(t *testing.T) {
	_, db := setup(t)
	gw := newDirectTestGateway()
	gw.plans.Plans = gw.plans.Plans[:1]
	gw.plans.Plans[0].ServiceFee = "0.20"
	gw.plans.Regions[0] = avanfinitydomain.Region{Country: "KR", Currency: "KRW"}
	gw.quotes = []avanfinitydomain.Reference{
		{Plan: "plus", Country: "KR", Currency: "KRW", Amount: "26364", USD: "19.54416048"},
	}
	gw.cards[0].OpenFee, gw.cards[0].Rate = "1", "0.015123"
	fx := fakeFX{rates: map[string]float64{"USD": 7.2}, updatedAt: time.Date(2026, 12, 17, 0, 0, 0, 0, time.UTC)}
	store := avanfinitygorm.New(db)
	svc := avanfinityapp.NewDirectCatalogService(store, gw, "", time.Hour).WithPricingFX(fx)
	svc.ApplyRuntime(gw, avanfinityapp.DirectRuntimeConfig{ProductCode: gw.cards[0].Code, OpenFeeShares: 3})
	router := gin.New()
	avanfinityhttp.RegisterDirectAdminRoutes(router.Group("/admin"), &avanfinityhttp.DirectAdminHandler{
		Catalog: svc, IsConfigured: func() bool { return true },
	})
	type row struct {
		Country string          `json:"country"`
		Total   *float64        `json:"estimated_cost_cny"`
		Details json.RawMessage `json:"cost_breakdown"`
	}
	request := func(method, path string) []row {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, "/admin/avanfinity/direct/catalog"+path, nil))
		var body struct {
			Data struct {
				Options []row `json:"options"`
			} `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Len(t, body.Data.Options, 2)
		return body.Data.Options
	}
	rows := request("POST", "/sync")
	require.Equal(t, "KR", rows[0].Country)
	// Funding is 22.55 USD, the funding fee rounds up to 0.3411 USD.
	// Individually rounded display amounts sum to 147.02, not the pricing total.
	require.Equal(t, new(147.01), rows[0].Total)
	require.JSONEq(t, `{
		"base_cny":"140.72","service_fee_cny":"1.44","open_fee_cny":"2.40","open_fee_shares":3,"funding_fee_cny":"2.46",
		"funding_amount_usd":"22.55","funding_fee_rate_bps":151.23,"subtotal_cny":"147.01","payment_fee_cny":"0.00","payment_fee_rate_bps":0,
		"fx_currency":"USD","fx_rate":7.2,"fx_amount":"19.54416048","fx_source":"test-fx","fx_updated_at":"2026-12-17T00:00:00Z"
	}`, string(rows[0].Details))
	require.Nil(t, rows[1].Details)
	require.Nil(t, rows[1].Total)

	// A later read must not recompute historical fees with new rates or card settings.
	fx.rates["USD"] = 9
	svc.ApplyRuntime(gw, avanfinityapp.DirectRuntimeConfig{OpenFeeShares: 1})
	require.Equal(t, rows, request("GET", ""))

	// Existing snapshots predate the breakdown. Keep the total without inventing fees.
	legacy, err := svc.Cached(t.Context())
	check(t, err)
	legacy.Options[0].CostBreakdown = nil
	check(t, store.SaveCatalog(t.Context(), legacy))
	old := request("GET", "")
	require.Equal(t, rows[0].Total, old[0].Total)
	require.Nil(t, old[0].Details)
}

func TestDirectCatalogCreditsKeepFullOpeningFee(t *testing.T) {
	gw := newDirectTestGateway()
	gw.plans.Plans[0].Key = "credits_500"
	gw.quotes[0].Plan = "credits_500"
	now := time.Now()
	pricing := avanfinityapp.DirectCatalogPricing{ProductCode: gw.cards[0].Code, OpenFeeShares: 3}
	cat := avanfinityapp.BuildDirectCatalog("test", gw.plans, gw.cards, gw.quotes, pricing, map[string]float64{"USD": 7.2}, now, now.Add(time.Hour))
	quote, ok := cat.FindOption("credits_500", "US")
	require.True(t, ok)
	require.Equal(t, new(165.31), quote.EstimatedCostCNY)
	require.Equal(t, 1, quote.CostBreakdown.OpenFeeShares)
	require.Equal(t, "10.80", quote.CostBreakdown.OpenFeeCNY.String())
}

func TestDirectCatalogAppliedZeroFees(t *testing.T) {
	gw := newDirectTestGateway()
	gw.plans.Plans[0].ServiceFee = "0"
	gw.cards[0].OpenFee, gw.cards[0].Rate = "0", "0"
	now := time.Now().UTC()
	for _, code := range []string{"", gw.cards[0].Code} {
		pricing := avanfinityapp.DirectCatalogPricing{ProductCode: code}
		cat := avanfinityapp.BuildDirectCatalog("test", gw.plans, gw.cards, gw.quotes, pricing, map[string]float64{"USD": 7.2}, now, now.Add(time.Hour))
		quote, ok := cat.FindOption("plus", "US")
		require.True(t, ok)
		require.Equal(t, new(144.0), quote.EstimatedCostCNY)
		details := quote.CostBreakdown
		require.NotNil(t, details)
		require.NotNil(t, details.ServiceFeeCNY)
		require.Equal(t, "0.00", details.ServiceFeeCNY.String())
		if code == "" {
			require.Zero(t, details.OpenFeeShares)
			require.Nil(t, details.OpenFeeCNY)
			require.Nil(t, details.FundingFeeCNY)
		} else {
			require.Equal(t, 3, details.OpenFeeShares)
			require.NotNil(t, details.OpenFeeCNY)
			require.NotNil(t, details.FundingFeeCNY)
			require.Equal(t, "0.00", details.OpenFeeCNY.String())
			require.Equal(t, "0.00", details.FundingFeeCNY.String())
		}
	}
}

func TestDirectCatalogFeeOverridesKeepFundingLimits(t *testing.T) {
	gw := newDirectTestGateway()
	gw.cards[0].Min, gw.cards[0].Max = "30", "50"
	pricing := avanfinityapp.DirectCatalogPricing{
		ProductCode: gw.cards[0].Code, OpenFeeCents: i64(0), FundingFeeRateBPS: new(100),
	}
	now := time.Now()
	build := func() *avanfinitydomain.DirectCatalog {
		return avanfinityapp.BuildDirectCatalog("test", gw.plans, gw.cards, gw.quotes, pricing, map[string]float64{"USD": 7.2}, now, now.Add(time.Hour))
	}
	cat := build()
	plus, ok := cat.FindOption("plus", "US")
	require.True(t, ok)
	require.Equal(t, "30.00", plus.CostBreakdown.FundingAmountUSD)
	require.Equal(t, "2.16", plus.CostBreakdown.FundingFeeCNY.String())
	require.Equal(t, new(153.36), plus.EstimatedCostCNY)
	pro, ok := cat.FindOption("pro_5x", "US")
	require.True(t, ok)
	require.False(t, pro.Available)
	require.Nil(t, pro.EstimatedCostCNY)
	gw.cards[0].Restricted = true
	blocked, ok := build().FindOption("plus", "US")
	require.True(t, ok)
	require.True(t, blocked.Available)
	require.Nil(t, blocked.EstimatedCostCNY)
}

func TestBuildDirectCatalogPricesByPlanCountryAndCurrency(t *testing.T) {
	now := time.Now().UTC()
	plans := avanfinitycontract.LivePlansData{
		Version: 1,
		Plans: []avanfinitycontract.LivePlanItem{
			{Key: "plus", Enabled: true, Currency: "PHP", ServiceFee: "0.20", Expected: i64(98214)},
			{Key: "pro_5x", Enabled: true, Currency: "PHP", ServiceFee: "0.20", Expected: i64(579464)},
		},
	}
	cases := []struct {
		country, currency, local, usd string
		minor                         int64
		cny                           float64
	}{
		{"PH", "PHP", "982.14", "15.33", 98214, 111.82},
		{"EG", "EGP", "877.18", "16.18", 87718, 117.94},
		{"CL", "CLP", "16798", "16.52", 16798, 120.38},
		{"JP", "JPY", "2727", "16.83", 2727, 122.62},
		{"IN", "INR", "1694.07", "18.41", 169407, 133.99},
		{"KR", "KRW", "26364", "19.54416048", 26364, 142.16},
		{"US", "USD", "20.00", "20.00", 2000, 145.44},
	}
	quotes := []avanfinitydomain.Reference{
		{Plan: "pro_5x", Country: "CL", Currency: "CLP", Amount: "86364.78", USD: "84.92"},
		{Plan: "pro_5x", Country: "KR", Currency: "PHP", Amount: "5794.64", USD: "90.00"},
	}
	for _, tc := range cases {
		plans.Regions = append(plans.Regions, avanfinitydomain.Region{Country: tc.country, Currency: tc.currency})
		quotes = append(quotes, avanfinitydomain.Reference{Plan: "plus", Country: tc.country, Currency: tc.currency, Amount: tc.local, USD: tc.usd})
	}
	cat := avanfinityapp.BuildDirectCatalog("test", plans, nil, quotes, avanfinityapp.DirectCatalogPricing{}, map[string]float64{"USD": 7.2, "PHP": 0.11}, now, now.Add(time.Hour))
	for _, tc := range cases {
		opt, ok := cat.FindOption("plus", tc.country)
		if !ok || opt.EstimatedLocalMinor == nil || *opt.EstimatedLocalMinor != tc.minor || opt.EstimatedCostCNY == nil || *opt.EstimatedCostCNY != tc.cny {
			t.Errorf("wrong local amount or cost for %s: %+v", tc.country, opt)
		}
	}
	cl, _ := cat.FindOption("pro_5x", "CL")
	if cl.LocalExponent == nil || *cl.LocalExponent != 2 || cl.EstimatedLocalMinor == nil || *cl.EstimatedLocalMinor != 8636478 {
		t.Errorf("lost fractional CLP quote: %+v", cl)
	}
	kr, _ := cat.FindOption("pro_5x", "KR")
	if !kr.Available || kr.EstimatedLocalMinor != nil || kr.EstimatedCostCNY != nil {
		t.Errorf("applied PHP or another plan's quote to pro_5x/KR: %+v", kr)
	}
}

func TestBuildDirectCatalogAvailabilityWithoutObservedQuotes(t *testing.T) {
	now := time.Now().UTC()
	plans := avanfinitycontract.LivePlansData{
		Version: 20261217,
		Plans: []avanfinitycontract.LivePlanItem{
			{Key: "go", Label: "Go", Enabled: true, Currency: "USD", ServiceFee: "0.50", Expected: nil},
			{Key: "pro_5x", Label: "Pro 5x", Enabled: true, Currency: "USD", ServiceFee: "2.00", Expected: i64(10000)},
			{Key: "pro_25x", Label: "Pro 25x", Enabled: true, Currency: "USD", ServiceFee: "5.00", Expected: i64(50000)},
		},
		Regions: []avanfinitydomain.Region{
			{Country: "PH", Currency: "PHP"},
			{Country: "US", Currency: "USD"},
			{Country: "JP", Currency: "JPY"},
		},
	}
	cards := []avanfinitycontract.LiveCardProduct{
		{
			Code:       "AV_CARD_01",
			Name:       "Standard Card",
			OpenFee:    "1.50",
			Rate:       "0.02",
			Min:        "5.00",
			Max:        "500.00",
			CanOpen:    true,
			Restricted: false,
		},
	}
	observed := []avanfinitydomain.Reference{
		{Plan: "go", Country: "PH", Currency: "PHP", Amount: "267.86", USD: "4.60", ObservedAt: "2026-12-17T00:00:00Z"},
		{Plan: "pro_25x", Country: "US", Currency: "USD", Amount: "500", USD: "500"},
	}
	catalog := avanfinityapp.BuildDirectCatalog(
		avanfinitydomain.DefaultDirectProfile,
		plans,
		cards,
		observed,
		avanfinityapp.DirectCatalogPricing{ProductCode: "AV_CARD_01"},
		map[string]float64{"USD": 7.2},
		now,
		now.Add(time.Hour),
	)

	// Go PH has observed quote; Go US/JP have no observed quote and no expectedAmountMinor,
	// yet remain available upstream without fabricating cross-region low costs.
	goPH, ok := catalog.FindOption("go", "PH")
	if !ok || !goPH.Available || goPH.EstimatedLocalMinor == nil || *goPH.EstimatedLocalMinor != 26786 || goPH.EstimatedCostCNY == nil || *goPH.EstimatedCostCNY <= 0 {
		t.Fatalf("expected quoted go/PH with local price and CNY cost, got %+v", goPH)
	}
	for _, country := range []string{"US", "JP"} {
		opt, ok := catalog.FindOption("go", country)
		if !ok || !opt.Available || opt.EstimatedLocalMinor != nil || opt.EstimatedCostCNY != nil {
			t.Fatalf("expected unquoted go/%s to remain available with empty cost estimate, got %+v", country, opt)
		}
	}

	// Even a baseline in the same currency is not an observed regional quote.
	for _, country := range []string{"US", "JP"} {
		opt, ok := catalog.FindOption("pro_5x", country)
		if !ok || !opt.Available || opt.AmountUSD != "" || opt.EstimatedLocalMinor != nil || opt.EstimatedCostCNY != nil {
			t.Fatalf("unexpected baseline applied to pro_5x/%s: %+v", country, opt)
		}
	}

	// Pro 25x ($500 + $3 funding = $503) exceeds selected card max ($500) -> unavailable.
	pro25US, ok := catalog.FindOption("pro_25x", "US")
	if !ok || pro25US.Available || pro25US.CostBreakdown != nil {
		t.Fatalf("expected pro_25x/US exceeding card maxAmount to be unavailable, got %+v", pro25US)
	}
}

type stubCategoryRepo struct {
	category *categorydomain.Category
}

func (s *stubCategoryRepo) GetByID(string) (*categorydomain.Category, error) {
	return s.category, nil
}
func (s *stubCategoryRepo) CountChildren(string) (int64, error) { return 0, nil }
