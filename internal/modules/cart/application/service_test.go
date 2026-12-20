package application

import (
	"errors"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/cart/contract"
	"github.com/dujiao-next/internal/modules/cart/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	promotioncontract "github.com/dujiao-next/internal/modules/promotion/contract"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type boundaryCartStore struct {
	records   []contract.StoredItem
	deleted   [][3]uint
	deleteErr error
	writes    []domain.Item
}

func (s *boundaryCartStore) ListByUser(uint) ([]contract.StoredItem, error) { return s.records, nil }
func (s *boundaryCartStore) Upsert(item *domain.Item) error {
	s.writes = append(s.writes, *item)
	return nil
}
func (s *boundaryCartStore) DeleteByUserAndProduct(uint, uint) error {
	panic("cart cleanup must target a single SKU")
}
func (s *boundaryCartStore) DeleteByUserProductSKU(u, p, k uint) error {
	s.deleted = append(s.deleted, [3]uint{u, p, k})
	return s.deleteErr
}

type boundaryProductReader struct{ product *productdomain.Product }

func (r boundaryProductReader) GetByID(string) (*productdomain.Product, error) { return r.product, nil }

type boundarySKUReader struct{ sku *productdomain.ProductSKU }

func (r boundarySKUReader) GetByID(uint) (*productdomain.ProductSKU, error) { return r.sku, nil }
func (r boundarySKUReader) ListByProduct(uint, bool) ([]productdomain.ProductSKU, error) {
	return []productdomain.ProductSKU{*r.sku}, nil
}

type boundaryPromotions struct{ promotioncontract.Repository }

func (boundaryPromotions) GetAllActiveByProduct(uint, time.Time) ([]promotiondomain.Promotion, error) {
	return nil, nil
}

func directCartRecord(kind string) contract.StoredItem {
	sku := &productdomain.ProductSKU{
		ID: 19, ProductID: 7, IsActive: true, SKUCode: "PLUS-PH",
		PriceAmount: money.FromDecimal(decimal.NewFromInt(128)),
	}
	if kind != constants.FulfillmentTypeQuefaHosted {
		sku.DirectCostConfigured = true
		sku.SpecValuesJSON = jsonmap.JSON{"plan": "plus", "country": "PH"}
	}
	return contract.StoredItem{
		Item:    domain.Item{UserID: 3, ProductID: 7, SKUID: 19, Quantity: 1, FulfillmentType: kind},
		Product: &productdomain.Product{ID: 7, FulfillmentType: kind, IsActive: true},
		SKU:     sku,
	}
}

func TestDirectCartUsesProductFulfillmentAndSKUPrice(t *testing.T) {
	for _, kind := range []string{constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeAvanfinity, constants.FulfillmentTypeQuefaHosted} {
		t.Run(kind, func(t *testing.T) {
			record := directCartRecord(kind)
			store := &boundaryCartStore{}
			svc := NewService(store, boundaryProductReader{record.Product}, boundarySKUReader{record.SKU}, boundaryPromotions{}, nil)
			err := svc.UpsertItem(UpsertItemInput{UserID: 3, ProductID: 7, SKUID: 19, Quantity: 1, FulfillmentType: constants.FulfillmentTypeManual})
			if err != nil || len(store.writes) != 1 {
				t.Fatalf("add direct item: writes=%+v err=%v", store.writes, err)
			}
			item := store.writes[0]
			if item.UserID != 3 || item.ProductID != 7 || item.SKUID != 19 || item.Quantity != 1 || item.FulfillmentType != kind {
				t.Fatalf("wrong stored selection: %+v", item)
			}
			store.records = []contract.StoredItem{{Item: item}}
			rows, err := svc.ListByUser(3)
			if err != nil || len(rows) != 1 || rows[0].FulfillmentType != kind || rows[0].SKUID != 19 ||
				rows[0].UnitPrice.String() != "128.00" || rows[0].OriginalPrice.String() != "128.00" || len(store.deleted) != 0 {
				t.Fatalf("direct selection was lost or mispriced: rows=%+v err=%v", rows, err)
			}
		})
	}
}

func TestOrbitCardDraftCannotBeAddedOrResumed(t *testing.T) {
	record := directCartRecord(constants.FulfillmentTypeOrbitCard)
	store := &boundaryCartStore{records: []contract.StoredItem{record}}
	svc := NewService(store, boundaryProductReader{record.Product}, boundarySKUReader{record.SKU}, boundaryPromotions{}, nil)
	err := svc.UpsertItem(UpsertItemInput{UserID: 3, ProductID: 7, SKUID: 19, Quantity: 1, FulfillmentType: constants.FulfillmentTypeManual})
	if !errors.Is(err, contract.ErrProductUnavailable) || len(store.writes) != 0 {
		t.Fatalf("unexpected OrbitCard cart update: writes=%+v err=%v", store.writes, err)
	}
	if items, err := svc.ListByUserReadOnly(3); err != nil || len(items) != 0 || len(store.deleted) != 0 {
		t.Fatalf("read-only cart should hide draft without deleting it: %+v %v", items, err)
	}
	if items, err := svc.ListByUser(3); err != nil || len(items) != 0 || len(store.deleted) != 1 {
		t.Fatalf("unexpected OrbitCard cart list: %+v %v", items, err)
	}
}

func TestDirectCartRejectsAndCleansInvalidSelections(t *testing.T) {
	now := time.Now()
	for _, tc := range []struct {
		name   string
		change func(*contract.StoredItem)
		want   error
	}{
		{"missing SKU", func(r *contract.StoredItem) { r.SKUID = 0 }, contract.ErrSKURequired},
		{"multiple units", func(r *contract.StoredItem) { r.Quantity = 2 }, productdomain.ErrMaxPurchaseExceeded},
		{"minimum quantity", func(r *contract.StoredItem) { r.Product.MinPurchaseQuantity = 2 }, productdomain.ErrMinPurchaseNotMet},
		{"mapped product", func(r *contract.StoredItem) { r.Product.IsMapped = true }, contract.ErrProductUnavailable},
		{"another product", func(r *contract.StoredItem) { r.SKU.ProductID++ }, contract.ErrSKUInvalid},
		{"another SKU", func(r *contract.StoredItem) { r.SKU.ID++ }, contract.ErrSKUInvalid},
		{"inactive", func(r *contract.StoredItem) { r.SKU.IsActive = false }, contract.ErrSKUInvalid},
		{"deleted", func(r *contract.StoredItem) { r.SKU.DeletedAt = &now }, contract.ErrSKUInvalid},
		{"zero price", func(r *contract.StoredItem) { r.SKU.PriceAmount = money.Amount{} }, contract.ErrSKUInvalid},
		{"missing cost", func(r *contract.StoredItem) { r.SKU.DirectCostConfigured = false }, contract.ErrSKUInvalid},
		{"missing country", func(r *contract.StoredItem) { delete(r.SKU.SpecValuesJSON, "country") }, contract.ErrSKUInvalid},
		{"Avanfinity missing cost", func(r *contract.StoredItem) {
			*r = directCartRecord(constants.FulfillmentTypeAvanfinity)
			r.SKU.DirectCostConfigured = false
		}, contract.ErrSKUInvalid},
		{"Quefa missing product code", func(r *contract.StoredItem) {
			*r = directCartRecord(constants.FulfillmentTypeQuefaHosted)
			r.SKU.SKUCode = ""
		}, contract.ErrSKUInvalid},
		{"Quefa negative cost", func(r *contract.StoredItem) {
			*r = directCartRecord(constants.FulfillmentTypeQuefaHosted)
			r.SKU.CostPriceAmount = money.FromDecimal(decimal.NewFromInt(-1))
		}, contract.ErrSKUInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := directCartRecord(constants.FulfillmentTypeKafudaGPT)
			tc.change(&record)
			store := &boundaryCartStore{records: []contract.StoredItem{record}}
			svc := NewService(store, boundaryProductReader{record.Product}, boundarySKUReader{record.SKU}, boundaryPromotions{}, nil)
			err := svc.UpsertItem(UpsertItemInput{UserID: 3, ProductID: 7, SKUID: record.SKUID, Quantity: record.Quantity})
			if !errors.Is(err, tc.want) || len(store.writes) != 0 {
				t.Fatalf("invalid selection: writes=%+v err=%v, want %v", store.writes, err, tc.want)
			}
			rows, err := svc.ListByUser(3)
			if err != nil || len(rows) != 0 || len(store.deleted) != 1 || store.deleted[0] != [3]uint{3, 7, record.SKUID} {
				t.Fatalf("invalid row cleanup: rows=%+v deleted=%v err=%v", rows, store.deleted, err)
			}
		})
	}
}

func TestListByUserReadOnlyFiltersWithoutCleaningUp(t *testing.T) {
	valid := directCartRecord(constants.FulfillmentTypeKafudaGPT)
	inactive := directCartRecord(constants.FulfillmentTypeKafudaGPT)
	inactive.Product.IsActive = false
	stale := directCartRecord(constants.FulfillmentTypeKafudaGPT)
	stale.Product.FulfillmentType = constants.FulfillmentTypeAvanfinity
	missingSKU := directCartRecord(constants.FulfillmentTypeKafudaGPT)
	missingSKU.SKU = nil
	disabledSKU := directCartRecord(constants.FulfillmentTypeKafudaGPT)
	disabledSKU.SKU.IsActive = false
	outOfStock := directCartRecord(constants.FulfillmentTypeManual)
	outOfStock.SKU.ManualStockTotal = 0
	store := &boundaryCartStore{records: []contract.StoredItem{inactive, stale, missingSKU, disabledSKU, outOfStock, valid}}
	svc := NewService(store, nil, nil, boundaryPromotions{}, nil)
	rows, err := svc.ListByUserReadOnly(3)
	if err != nil || len(rows) != 1 || rows[0].SKU != valid.SKU || rows[0].UnitPrice.String() != "128.00" {
		t.Fatalf("unexpected visible items: %+v err=%v", rows, err)
	}
	if len(store.deleted) != 0 || len(store.writes) != 0 {
		t.Fatalf("read-only listing mutated cart: deleted=%v writes=%v", store.deleted, store.writes)
	}
}

func TestListByUserRemovesChangedDirectProviderOrDeliveryType(t *testing.T) {
	for _, kind := range []string{constants.FulfillmentTypeAvanfinity, constants.FulfillmentTypeQuefaHosted, constants.FulfillmentTypeAuto} {
		t.Run(kind, func(t *testing.T) {
			record := directCartRecord(constants.FulfillmentTypeKafudaGPT)
			record.Product.FulfillmentType = kind
			store := &boundaryCartStore{records: []contract.StoredItem{record}}
			rows, err := NewService(store, nil, nil, boundaryPromotions{}, nil).ListByUser(3)
			if err != nil || len(rows) != 0 || len(store.deleted) != 1 || store.deleted[0] != [3]uint{3, 7, 19} {
				t.Fatalf("stale selection: rows=%+v deleted=%v err=%v", rows, store.deleted, err)
			}
		})
	}
}

func TestListByUserRemovesLegacyDirectBeforeSKUAndPricing(t *testing.T) {
	for _, preloaded := range []bool{true, false} {
		for _, failDelete := range []bool{true, false} {
			t.Run(map[bool]string{true: "preloaded", false: "fallback"}[preloaded]+"/"+map[bool]string{true: "failure", false: "success"}[failDelete], func(t *testing.T) {
				product := &productdomain.Product{ID: 7, FulfillmentType: constants.FulfillmentTypeKafudaGPT, IsActive: true}
				record := contract.StoredItem{Item: domain.Item{UserID: 3, ProductID: 7, SKUID: 19, Quantity: 1, FulfillmentType: constants.FulfillmentTypeManual}}
				if preloaded {
					record.Product = product
				}
				store := &boundaryCartStore{records: []contract.StoredItem{record}}
				cleanupErr := errors.New("cleanup failed")
				if failDelete {
					store.deleteErr = cleanupErr
				}
				// Stale rows should be discarded before pricing the new delivery type.
				svc := NewService(store, boundaryProductReader{product}, nil, nil, nil)
				rows, err := svc.ListByUser(3)
				if failDelete {
					if !errors.Is(err, cleanupErr) {
						t.Fatalf("cleanup failure was hidden: %v", err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				if len(rows) != 0 || len(store.deleted) != 1 || store.deleted[0] != [3]uint{3, 7, 19} || len(store.writes) != 0 {
					t.Fatal("Direct row was returned or wrong cart row was removed")
				}
			})
		}
	}
}

func TestListByUserKeepsOrdinaryItemsWhenRemovingLegacyDirect(t *testing.T) {
	direct := &productdomain.Product{ID: 7, FulfillmentType: constants.FulfillmentTypeKafudaGPT, IsActive: true}
	records := []contract.StoredItem{{Item: domain.Item{UserID: 3, ProductID: 7, SKUID: 19, Quantity: 1}, Product: direct}}
	for i, kind := range []string{constants.FulfillmentTypeAuto, constants.FulfillmentTypeManual} {
		id := uint(i + 8)
		records = append(records, contract.StoredItem{Item: domain.Item{UserID: 3, ProductID: id, SKUID: id, Quantity: 1}, Product: &productdomain.Product{ID: id, FulfillmentType: kind, IsActive: true}, SKU: &productdomain.ProductSKU{ID: id, ProductID: id, IsActive: true, ManualStockTotal: 2, PriceAmount: money.FromDecimal(decimal.NewFromInt(10))}})
	}
	store := &boundaryCartStore{records: records}
	rows, err := NewService(store, nil, nil, boundaryPromotions{}, nil).ListByUser(3)
	if err != nil || len(rows) != 2 {
		t.Fatalf("ordinary cart items were lost: %+v, %v", rows, err)
	}
	if len(store.deleted) != 1 || store.deleted[0] != [3]uint{3, 7, 19} {
		t.Fatal("ordinary cart items were removed")
	}
	for _, row := range rows {
		if row.ProductID == 7 || row.UnitPrice.String() != "10.00" {
			t.Fatal("unexpected cart price or Direct row")
		}
	}
}
