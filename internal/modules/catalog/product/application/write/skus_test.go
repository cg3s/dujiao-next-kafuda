package productwrite

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"

	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"

	"github.com/dujiao-next/internal/constants"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

func TestSyncSingleProductSKUMultipleRowsKeepsSingleActive(t *testing.T) {
	service := NewWriteService(Options{})
	repo := newSyncSingleSKURepo(t)
	productID := uint(2001)

	inactiveDefault := productdomain.ProductSKU{
		ProductID:             productID,
		SKUCode:               productdomain.DefaultSKUCode,
		PriceAmount:           money.FromDecimal(decimal.NewFromInt(10)),
		DirectPaymentEstimate: money.FromDecimal(decimal.NewFromInt(1)),
		ManualStockTotal:      9,
		IsActive:              false,
		SortOrder:             0,
	}
	firstActive := productdomain.ProductSKU{
		ProductID:        productID,
		SKUCode:          "A",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(20)),
		ManualStockTotal: 2,
		IsActive:         true,
		SortOrder:        2,
	}
	secondActive := productdomain.ProductSKU{
		ProductID:        productID,
		SKUCode:          "B",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(30)),
		ManualStockTotal: 4,
		IsActive:         true,
		SortOrder:        1,
	}
	if err := repo.Create(&inactiveDefault); err != nil {
		t.Fatalf("create inactive default sku failed: %v", err)
	}
	inactiveDefault.IsActive = false
	if err := repo.Update(&inactiveDefault); err != nil {
		t.Fatalf("update inactive default sku failed: %v", err)
	}
	if err := repo.Create(&firstActive); err != nil {
		t.Fatalf("create first active sku failed: %v", err)
	}
	if err := repo.Create(&secondActive); err != nil {
		t.Fatalf("create second active sku failed: %v", err)
	}

	targetPrice := decimal.RequireFromString("88.88")
	if err := service.syncSingleProductSKU(repo, nil, productID, targetPrice, decimal.Zero, stockPtr(5)); err != nil {
		t.Fatalf("sync single sku failed: %v", err)
	}

	skus, err := repo.ListByProduct(productID, false)
	if err != nil {
		t.Fatalf("list sku failed: %v", err)
	}
	if len(skus) != 1 {
		t.Fatalf("expected exactly one sku row after collapsing to single spec, got %d: %+v", len(skus), skus)
	}
	// 存续的必须是 DEFAULT 行：单规格模式的唯一表示，且承载价格与库存。
	if skus[0].ID != inactiveDefault.ID {
		t.Fatalf("expected surviving row to be the DEFAULT sku id=%d, got id=%d", inactiveDefault.ID, skus[0].ID)
	}
	if !strings.EqualFold(skus[0].SKUCode, productdomain.DefaultSKUCode) {
		t.Fatalf("expected surviving row code DEFAULT, got %q", skus[0].SKUCode)
	}
	if !skus[0].IsActive {
		t.Fatalf("expected surviving DEFAULT row to be active: %+v", skus[0])
	}
	if !skus[0].DirectPaymentEstimate.IsZero() {
		t.Fatal("single-spec SKU retained an estimated direct payment fee")
	}
	if !skus[0].PriceAmount.Equal(targetPrice) || skus[0].ManualStockTotal != 5 {
		t.Fatalf("unexpected synchronized SKU: %+v", skus[0])
	}
}

func TestSyncSingleProductSKURenamesSurvivorToDefault(t *testing.T) {
	service := NewWriteService(Options{})
	repo := newSyncSingleSKURepo(t)
	productID := uint(2003)

	// 没有任何 DEFAULT 行时，退化挑一行现存规格改名，保证存续行编码为 DEFAULT。
	first := productdomain.ProductSKU{
		ProductID:        productID,
		SKUCode:          "A",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(20)),
		ManualStockTotal: 2,
		IsActive:         true,
		SortOrder:        2,
	}
	second := productdomain.ProductSKU{
		ProductID:        productID,
		SKUCode:          "B",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(30)),
		ManualStockTotal: 4,
		IsActive:         true,
		SortOrder:        1,
	}
	if err := repo.Create(&first); err != nil {
		t.Fatalf("create sku A failed: %v", err)
	}
	if err := repo.Create(&second); err != nil {
		t.Fatalf("create sku B failed: %v", err)
	}

	targetPrice := decimal.RequireFromString("12.34")
	if err := service.syncSingleProductSKU(repo, nil, productID, targetPrice, decimal.Zero, stockPtr(7)); err != nil {
		t.Fatalf("sync single sku failed: %v", err)
	}

	skus, err := repo.ListByProduct(productID, false)
	if err != nil {
		t.Fatalf("list sku failed: %v", err)
	}
	if len(skus) != 1 {
		t.Fatalf("expected exactly one sku row, got %d: %+v", len(skus), skus)
	}
	if !strings.EqualFold(skus[0].SKUCode, productdomain.DefaultSKUCode) {
		t.Fatalf("expected survivor renamed to DEFAULT, got %q", skus[0].SKUCode)
	}
	if !skus[0].PriceAmount.Equal(targetPrice) || skus[0].ManualStockTotal != 7 {
		t.Fatalf("unexpected synchronized SKU: %+v", skus[0])
	}
}

// 自动发货商品通过单规格路径删规格时，同样不能删掉还压着卡密库存的行。
func TestSyncSingleProductSKURejectsRemovingSKUWithCardSecretStock(t *testing.T) {
	service := NewWriteService(Options{})
	repo := newSyncSingleSKURepo(t)
	productID := uint(2004)

	target := productdomain.ProductSKU{
		ProductID:        productID,
		SKUCode:          productdomain.DefaultSKUCode,
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(10)),
		ManualStockTotal: 0,
		IsActive:         true,
		SortOrder:        0,
	}
	withStock := productdomain.ProductSKU{
		ProductID:        productID,
		SKUCode:          "A",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(20)),
		ManualStockTotal: 0,
		IsActive:         true,
		SortOrder:        1,
	}
	if err := repo.Create(&target); err != nil {
		t.Fatalf("create default sku failed: %v", err)
	}
	if err := repo.Create(&withStock); err != nil {
		t.Fatalf("create sku A failed: %v", err)
	}

	cardSecrets := &memoryCardSecretRepo{available: map[uint]int64{withStock.ID: 3}}
	err := service.syncSingleProductSKU(repo, cardSecrets, productID, decimal.NewFromInt(10), decimal.Zero, stockPtr(0))
	if !errors.Is(err, productcontract.ErrProductSKUHasCardSecretStock) {
		t.Fatalf("expected ErrProductSKUHasCardSecretStock, got %v", err)
	}

	// 拒绝时不应留下半删状态。
	skus, listErr := repo.ListByProduct(productID, false)
	if listErr != nil {
		t.Fatalf("list sku failed: %v", listErr)
	}
	if len(skus) != 2 {
		t.Fatalf("expected both rows to survive rejection, got %d: %+v", len(skus), skus)
	}
}

type memoryCardSecretRepo struct {
	available map[uint]int64
}

func (repo *memoryCardSecretRepo) CountByProduct(_ uint, skuID uint) (int64, int64, int64, error) {
	available := repo.available[skuID]
	return available, available, 0, nil
}

func TestSyncSingleProductSKUNoActivePrefersDefaultCode(t *testing.T) {
	service := NewWriteService(Options{})
	repo := newSyncSingleSKURepo(t)
	productID := uint(2002)

	inactiveA := productdomain.ProductSKU{
		ProductID:        productID,
		SKUCode:          "A",
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(10)),
		ManualStockTotal: 3,
		IsActive:         false,
		SortOrder:        1,
	}
	inactiveDefault := productdomain.ProductSKU{
		ProductID:        productID,
		SKUCode:          productdomain.DefaultSKUCode,
		PriceAmount:      money.FromDecimal(decimal.NewFromInt(20)),
		ManualStockTotal: 8,
		IsActive:         false,
		SortOrder:        0,
	}
	if err := repo.Create(&inactiveA); err != nil {
		t.Fatalf("create inactive sku A failed: %v", err)
	}
	inactiveA.IsActive = false
	if err := repo.Update(&inactiveA); err != nil {
		t.Fatalf("update inactive sku A failed: %v", err)
	}
	if err := repo.Create(&inactiveDefault); err != nil {
		t.Fatalf("create inactive default sku failed: %v", err)
	}
	inactiveDefault.IsActive = false
	if err := repo.Update(&inactiveDefault); err != nil {
		t.Fatalf("update inactive default sku failed: %v", err)
	}

	targetPrice := decimal.RequireFromString("19.90")
	if err := service.syncSingleProductSKU(repo, nil, productID, targetPrice, decimal.Zero, stockPtr(6)); err != nil {
		t.Fatalf("sync single sku failed: %v", err)
	}

	skus, err := repo.ListByProduct(productID, false)
	if err != nil {
		t.Fatalf("list sku failed: %v", err)
	}
	activeCount := 0
	for _, sku := range skus {
		if !sku.IsActive {
			continue
		}
		activeCount++
		if sku.ID != inactiveDefault.ID {
			t.Fatalf("expected default sku id=%d to be active, got id=%d", inactiveDefault.ID, sku.ID)
		}
		if !sku.PriceAmount.Equal(targetPrice) || sku.ManualStockTotal != 6 {
			t.Fatalf("unexpected synchronized DEFAULT SKU: %+v", sku)
		}
	}
	if activeCount != 1 {
		t.Fatalf("expected exactly one active sku, got %d", activeCount)
	}
}

type memorySKURepository struct {
	rows   []productdomain.ProductSKU
	nextID uint
}

func (repo *memorySKURepository) ListByProduct(productID uint, onlyActive bool) ([]productdomain.ProductSKU, error) {
	rows := make([]productdomain.ProductSKU, 0, len(repo.rows))
	for _, row := range repo.rows {
		if row.ProductID == productID && (!onlyActive || row.IsActive) {
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].SortOrder != rows[j].SortOrder {
			return rows[i].SortOrder > rows[j].SortOrder
		}
		return rows[i].ID < rows[j].ID
	})
	return rows, nil
}

func (repo *memorySKURepository) Create(item *productdomain.ProductSKU) error {
	if item.ID == 0 {
		repo.nextID++
		item.ID = repo.nextID
	}
	repo.rows = append(repo.rows, *item)
	return nil
}

func (repo *memorySKURepository) Update(item *productdomain.ProductSKU) error {
	for index := range repo.rows {
		if repo.rows[index].ID == item.ID {
			repo.rows[index] = *item
			return nil
		}
	}
	return nil
}

func (repo *memorySKURepository) UpdateForProductEdit(item *productdomain.ProductSKU, manualStockTotal *int) error {
	for index, existing := range repo.rows {
		if existing.ID == item.ID && existing.ProductID == item.ProductID {
			updated := *item
			updated.ManualStockTotal = existing.ManualStockTotal
			updated.ManualStockLocked = existing.ManualStockLocked
			updated.ManualStockSold = existing.ManualStockSold
			if manualStockTotal != nil {
				updated.ManualStockTotal = *manualStockTotal
			}
			repo.rows[index] = updated
			return nil
		}
	}
	return productcontract.ErrProductSKUInvalid
}

func (repo *memorySKURepository) Delete(id uint) error {
	for index := range repo.rows {
		if repo.rows[index].ID == id {
			repo.rows = append(repo.rows[:index], repo.rows[index+1:]...)
			break
		}
	}
	return nil
}

func (repo *memorySKURepository) PurgeSoftDeletedByProductAndCode(uint, string) error {
	return nil
}

func newSyncSingleSKURepo(t *testing.T) *memorySKURepository {
	t.Helper()
	return &memorySKURepository{}
}

type formProductRepo struct{ product productdomain.Product }

func (r *formProductRepo) LockByIDs([]uint) error { return nil }

func (r *formProductRepo) GetByID(string) (*productdomain.Product, error) {
	p := r.product
	return &p, nil
}
func (r *formProductRepo) Create(p *productdomain.Product) error            { r.product = *p; return nil }
func (r *formProductRepo) Update(p *productdomain.Product) error            { r.product = *p; return nil }
func (r *formProductRepo) CountBySlug(string, *string) (int64, error)       { return 0, nil }
func (r *formProductRepo) QuickUpdate(string, map[string]interface{}) error { return nil }

type formUnitOfWork struct{ repos TransactionRepositories }

func (u formUnitOfWork) WithinTransaction(fn func(TransactionRepositories) error) error {
	return fn(u.repos)
}

// 后台编辑对接商品（如仅改价）不得清空上游同步下来的交付表单。
func TestUpdateMappedProductPreservesUpstreamManualForm(t *testing.T) {
	schema := jsonmap.JSON{"fields": []interface{}{map[string]interface{}{
		"key": "x_handle", "type": "text", "required": true,
	}}}
	for _, displayType := range []string{constants.FulfillmentTypeAuto, constants.FulfillmentTypeManual} {
		for _, inputSchema := range []map[string]interface{}{nil, {}, {"fields": []interface{}{}}} {
			repo := &formProductRepo{product: productdomain.Product{
				ID: 101, Slug: "mapped", IsMapped: true,
				FulfillmentType:      constants.FulfillmentTypeUpstream,
				ManualFormSchemaJSON: schema, PriceAmount: money.FromDecimal(decimal.NewFromInt(37)),
			}}
			skus := &memorySKURepository{}
			service := NewWriteService(Options{Products: repo, SKUs: skus, Transactions: formUnitOfWork{
				repos: TransactionRepositories{Products: repo, SKUs: skus},
			}})
			product, err := service.Update("101", CreateProductInput{
				Slug: "mapped", PriceAmount: decimal.NewFromInt(40),
				FulfillmentType: displayType, PurchaseType: constants.ProductPurchaseMember,
				StockDisplayMode: constants.ProductStockDisplayStatus, ManualFormSchemaJSON: inputSchema,
			})
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(product.ManualFormSchemaJSON, schema) {
				t.Fatalf("display=%s input=%v: schema erased, got %#v", displayType, inputSchema, product.ManualFormSchemaJSON)
			}
			if product.FulfillmentType != constants.FulfillmentTypeUpstream || !product.PriceAmount.Equal(decimal.NewFromInt(40)) {
				t.Fatalf("unexpected fulfillment type or price: %#v", product)
			}
		}
	}
}

// 多规格带返利比例 → 切单规格：存续行不能残留比例。
// 切回单规格后这行 SKU 在后台编辑框里是隐藏的（只有一行且编码为 DEFAULT），
// 残留比例既看不到也清不掉，却仍会被 ResolveAffiliateRate 优先采用去发佣金。
func TestSyncSingleProductSKUSingleModeClearsSurvivingAffiliateRate(t *testing.T) {
	service := NewWriteService(Options{})
	repo := newSyncSingleSKURepo(t)
	productID := uint(2011)

	rate := money.FromDecimal(decimal.NewFromInt(50))
	withRate := productdomain.ProductSKU{
		ProductID:            productID,
		SKUCode:              "A",
		PriceAmount:          money.FromDecimal(decimal.NewFromInt(20)),
		ManualStockTotal:     2,
		IsActive:             true,
		AffiliateRatePercent: &rate,
	}
	if err := repo.Create(&withRate); err != nil {
		t.Fatalf("create sku with affiliate rate failed: %v", err)
	}

	targetPrice := decimal.NewFromInt(20)
	if err := service.syncSingleProductSKU(repo, nil, productID, targetPrice, decimal.Zero, stockPtr(5)); err != nil {
		t.Fatalf("sync single sku failed: %v", err)
	}

	skus, err := repo.ListByProduct(productID, false)
	if err != nil {
		t.Fatalf("list sku failed: %v", err)
	}
	if len(skus) != 1 {
		t.Fatalf("expected exactly one sku after collapsing to single spec, got %d: %+v", len(skus), skus)
	}
	if skus[0].AffiliateRatePercent != nil {
		t.Fatalf("expected surviving sku affiliate rate cleared, got %s", skus[0].AffiliateRatePercent.String())
	}
}

func stockPtr(value int) *int { return &value }

func TestMinActiveCostPriceSkipsUnknownCostsOnlyForQuefa(t *testing.T) {
	rows := []normalizedProductSKU{
		{IsActive: true, CostPriceAmount: money.FromDecimal(decimal.Zero)},
		{IsActive: false, CostPriceAmount: money.FromDecimal(decimal.NewFromInt(45))},
		{IsActive: true, CostPriceAmount: money.FromDecimal(decimal.NewFromInt(200))},
		{IsActive: true, CostPriceAmount: money.FromDecimal(decimal.NewFromInt(100))},
	}
	if got := minActiveCostPrice(rows, constants.FulfillmentTypeQuefaHosted); !got.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("Quefa minimum cost = %s", got)
	}
	for _, kind := range []string{constants.FulfillmentTypeManual, constants.FulfillmentTypeKafudaGPT} {
		if got := minActiveCostPrice(rows, kind); !got.IsZero() {
			t.Fatalf("%s minimum cost = %s", kind, got)
		}
	}
}

func TestDirectSKUPaymentEstimateFollowsCatalogCost(t *testing.T) {
	svc := NewWriteService(Options{})
	// 76.776 + 0.76776 rounds to 77.54. Subtracting the displayed fee
	// of 0.77 would incorrectly leave 76.77 instead of the 76.78 subtotal.
	total, detail := (money.CatalogCost{
		BaseUSD: decimal.New(1003, -2), ServiceUSD: decimal.New(20, -2), OpenUSD: decimal.NewFromInt(1),
		OpenFeeShares: 3, FundingFeeUSD: decimal.New(10, -2), PaymentFeeRateBPS: 100,
	}).EstimateCNY(7.2)
	for _, kind := range []string{constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeAvanfinity} {
		t.Run(kind, func(t *testing.T) {
			repo := newSyncSingleSKURepo(t)
			options := []kafudacontract.SKUOption{{
				SKUCode: "PLUS", Plan: "plus", Country: "PH", Available: true, EstimatedCostCNY: &total, CostBreakdown: detail,
			}}
			if kind == constants.FulfillmentTypeAvanfinity {
				options = avanfinityToDirectOptions([]avanfinitycontract.SKUOption{{
					SKUCode: "PLUS", Plan: "plus", Country: "PH", Available: true, EstimatedCostCNY: &total, CostBreakdown: detail,
				}})
			}
			existing := make(map[uint]productdomain.ProductSKU)
			save := func(inputs []ProductSKUInput, quotes []kafudacontract.SKUOption, wantCost, wantEstimate string) {
				t.Helper()
				prepared, err := prepareDirectSKUs(inputs, existing, quotes)
				if err != nil {
					t.Fatal(err)
				}
				priceKafudaInputs(nil, prepared, quotes)
				rows, _, _, err := svc.normalizeProductSKUInputs(prepared, kind, existing)
				if err != nil {
					t.Fatal(err)
				}
				if err := svc.applyProductSKUsWithStockGuard(repo, nil, 1, kind, rows); err != nil {
					t.Fatal(err)
				}
				if len(repo.rows) != 1 || repo.rows[0].CostPriceAmount.String() != wantCost || repo.rows[0].DirectPaymentEstimate.String() != wantEstimate {
					t.Fatalf("wanted cost %s with fee %s, got %+v", wantCost, wantEstimate, repo.rows)
				}
				existing[repo.rows[0].ID] = repo.rows[0]
			}
			save([]ProductSKUInput{{SKUCode: "PLUS", IsActive: new(true)}}, options, "77.54", "0.76")
			missing := []kafudacontract.SKUOption{{SKUCode: "PLUS", Plan: "plus", Country: "PH", Available: true}}
			save(nil, missing, "77.54", "0.76")
			save(nil, nil, "77.54", "0.76")
			save([]ProductSKUInput{{SKUCode: "PLUS", CostPriceProvided: true, CostPriceAmount: decimal.NewFromInt(80)}}, missing, "80.00", "0.00")
			save(nil, options, "77.54", "0.76")
			options[0].CostBreakdown = nil
			save(nil, options, "77.54", "0.00")
		})
	}
}

func TestPriceKafudaInputsUsesCatalogCostEvenWithStaleFormValues(t *testing.T) {
	cost := 100.25
	options := []kafudacontract.SKUOption{
		{Plan: "plus", Country: "PH", Available: true, EstimatedCostCNY: &cost},
		{Plan: "plus", Country: "US", Available: false, EstimatedCostCNY: &cost},
	}
	markup := decimal.NewFromInt(10)
	for _, row := range []struct {
		name     string
		provided bool
		previous int64
	}{{"new", false, 0}, {"configured zero", true, 0}, {"stale edit", true, 125}} {
		t.Run(row.name, func(t *testing.T) {
			inputs := []ProductSKUInput{
				{SpecValuesJSON: map[string]interface{}{"plan": "plus", "country": "PH"},
					CostPriceAmount: decimal.NewFromInt(row.previous), CostPriceProvided: row.provided, DirectMarkupPercent: &markup},
				{SpecValuesJSON: map[string]interface{}{"plan": "plus", "country": "US"},
					CostPriceAmount: decimal.NewFromInt(80), CostPriceProvided: true, PriceAmount: decimal.NewFromInt(90)},
			}
			priceKafudaInputs(nil, inputs, options)
			if !inputs[0].CostPriceProvided || !inputs[0].CostPriceAmount.Equal(decimal.RequireFromString("100.25")) ||
				!inputs[0].PriceAmount.Equal(decimal.NewFromInt(111)) {
				t.Fatalf("unexpected collected SKU prices: %+v", inputs[0])
			}
			if !inputs[1].CostPriceAmount.Equal(decimal.NewFromInt(80)) || !inputs[1].PriceAmount.Equal(decimal.NewFromInt(90)) {
				t.Fatalf("unavailable SKU changed: %+v", inputs[1])
			}
		})
	}
}

func TestPriceKafudaInputsFallsBackToManualCostWhenAutomaticPricingLacksQuote(t *testing.T) {
	options := []kafudacontract.SKUOption{
		{Plan: "go", Country: "US", Available: true, AutomaticPricing: true},
		{Plan: "go", Country: "JP", Available: true, AutomaticPricing: false},
	}
	rule := &productdomain.DirectPricing{
		Percent:   decimal.NewFromInt(10),
		MaxMarkup: decimal.NewFromInt(150),
	}
	inputs := []ProductSKUInput{
		{
			SpecValuesJSON:    map[string]interface{}{"plan": "go", "country": "US"},
			CostPriceAmount:   decimal.NewFromInt(60),
			CostPriceProvided: true,
			PriceAmount:       decimal.Zero,
		},
		{
			SpecValuesJSON:    map[string]interface{}{"plan": "go", "country": "JP"},
			CostPriceAmount:   decimal.NewFromInt(60),
			CostPriceProvided: true,
			PriceAmount:       decimal.NewFromInt(100),
		},
	}
	priceKafudaInputs(rule, inputs, options)
	if !inputs[0].PriceAmount.Equal(decimal.NewFromInt(66)) {
		t.Fatalf("expected auto-priced manual cost SKU = 66, got %s", inputs[0].PriceAmount)
	}
	if !inputs[1].PriceAmount.Equal(decimal.NewFromInt(100)) {
		t.Fatalf("expected manual-pricing SKU price preserved at 100, got %s", inputs[1].PriceAmount)
	}
}

func TestPrepareDirectSKUsDefaultsAndCustomEdits(t *testing.T) {
	option := kafudacontract.SKUOption{
		CatalogRevision: 2,
		SKUCode:         kafudacontract.SKUCode("plus", "US"),
		Plan:            "plus",
		Country:         "US",
		Label:           "ChatGPT Plus (US)",
		Available:       true,
	}

	// 1. Create with no explicit inputs: defaults SKUCode to GPT-PLUS-US and localized spec names to option.Label.
	created, err := prepareDirectSKUs(nil, nil, []kafudacontract.SKUOption{option})
	if err != nil {
		t.Fatalf("prepareDirectSKUs create failed: %v", err)
	}
	if len(created) != 1 {
		t.Fatalf("expected 1 SKU, got %d", len(created))
	}
	if created[0].SKUCode != "GPT-PLUS-US" {
		t.Fatalf("default SKUCode = %q, want GPT-PLUS-US", created[0].SKUCode)
	}
	if created[0].SpecValuesJSON["zh-CN"] != "ChatGPT Plus (US)" ||
		created[0].SpecValuesJSON["zh-TW"] != "ChatGPT Plus (US)" ||
		created[0].SpecValuesJSON["en-US"] != "ChatGPT Plus (US)" ||
		created[0].SpecValuesJSON["plan"] != "plus" ||
		created[0].SpecValuesJSON["country"] != "US" {
		t.Fatalf("unexpected default SpecValuesJSON: %#v", created[0].SpecValuesJSON)
	}

	// 2. Edit an existing legacy KGPT_ SKU: allow custom SKUCode and custom localized spec names,
	// while preserving plan/country and dropping unknown private keys.
	existing := map[uint]productdomain.ProductSKU{
		7: {
			ID:                    7,
			SKUCode:               "KGPT_legacyhash",
			SpecValuesJSON:        jsonmap.JSON{"plan": "plus", "country": "US"},
			PriceAmount:           money.FromDecimal(decimal.NewFromInt(120)),
			CostPriceAmount:       money.FromDecimal(decimal.NewFromInt(80)),
			DirectCostConfigured:  true,
			DirectCatalogRevision: 2,
			IsActive:              true,
		},
	}
	active := true
	rev := uint64(2)
	updated, err := prepareDirectSKUs([]ProductSKUInput{
		{
			ID:                    7,
			SKUCode:               "MY-GPT-PLUS-US",
			SpecValuesJSON:        map[string]interface{}{"plan": "plus", "country": "US", "zh-CN": "美区 Plus 月卡", "en-US": "US Plus Monthly", "merchant_cost": "secret"},
			PriceAmount:           decimal.NewFromInt(120),
			CostPriceAmount:       decimal.NewFromInt(80),
			CostPriceProvided:     true,
			DirectCatalogRevision: &rev,
			IsActive:              &active,
		},
	}, existing, []kafudacontract.SKUOption{option})
	if err != nil {
		t.Fatalf("prepareDirectSKUs update failed: %v", err)
	}
	if len(updated) != 1 {
		t.Fatalf("expected 1 SKU, got %d", len(updated))
	}
	if updated[0].ID != 7 || updated[0].SKUCode != "MY-GPT-PLUS-US" {
		t.Fatalf("updated SKU = (%d, %q), want (7, MY-GPT-PLUS-US)", updated[0].ID, updated[0].SKUCode)
	}
	if updated[0].SpecValuesJSON["zh-CN"] != "美区 Plus 月卡" || updated[0].SpecValuesJSON["en-US"] != "US Plus Monthly" {
		t.Fatalf("localized spec names not preserved: %#v", updated[0].SpecValuesJSON)
	}
	if _, leaked := updated[0].SpecValuesJSON["merchant_cost"]; leaked {
		t.Fatalf("private key leaked into SpecValuesJSON: %#v", updated[0].SpecValuesJSON)
	}
}
