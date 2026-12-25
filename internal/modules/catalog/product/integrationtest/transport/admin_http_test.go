package integrationtest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"

	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
	memberleveldomain "github.com/dujiao-next/internal/modules/memberlevel/domain"

	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"

	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"

	"github.com/dujiao-next/internal/constants"
	cardsecretgormstore "github.com/dujiao-next/internal/modules/cardsecret/infrastructure/gormstore"
	cartdomain "github.com/dujiao-next/internal/modules/cart/domain"
	cartgormstore "github.com/dujiao-next/internal/modules/cart/infrastructure/gormstore"
	categorygormstore "github.com/dujiao-next/internal/modules/catalog/category/infrastructure/gormstore"
	mappinggormstore "github.com/dujiao-next/internal/modules/catalog/mapping/infrastructure/gormstore"
	productapplication "github.com/dujiao-next/internal/modules/catalog/product/application"
	productadmin "github.com/dujiao-next/internal/modules/catalog/product/application/admin"
	productwrite "github.com/dujiao-next/internal/modules/catalog/product/application/write"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	producthttp "github.com/dujiao-next/internal/modules/catalog/product/transport/http"
	memberlevelgormstore "github.com/dujiao-next/internal/modules/memberlevel/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type productHandlerFacade struct {
	*productapplication.Service
	*productadmin.AdminService
	*productwrite.WriteService
}

type productWriteUoW struct {
	products    *productgormstore.ProductStore
	skus        *productgormstore.SKUStore
	cardSecrets *cardsecretgormstore.Store
}

func (unit *productWriteUoW) WithinTransaction(fn func(productwrite.TransactionRepositories) error) error {
	if fn == nil {
		return nil
	}
	return unit.products.Transaction(func(tx *gorm.DB) error {
		return fn(productwrite.TransactionRepositories{
			Products:    unit.products.BindTx(tx),
			SKUs:        unit.skus.BindTx(tx),
			CardSecrets: unit.cardSecrets.BindTx(tx),
		})
	})
}

type productAdminUoW struct {
	products          *productgormstore.ProductStore
	productSKUs       *productgormstore.SKUStore
	cardSecrets       *cardsecretgormstore.Store
	cardSecretBatches *cardsecretgormstore.BatchStore
	memberLevelPrices *memberlevelgormstore.PriceStore
	carts             *cartgormstore.Store
	productMappings   *mappinggormstore.MappingStore
}

func (unit *productAdminUoW) WithinTransaction(fn func(productadmin.DeleteRepositories) error) error {
	if fn == nil {
		return nil
	}
	return unit.products.Transaction(func(tx *gorm.DB) error {
		return fn(productadmin.DeleteRepositories{
			Orders:            &orderHistoryStore{db: tx},
			Products:          unit.products.BindTx(tx),
			CardSecrets:       unit.cardSecrets.BindTx(tx),
			CardSecretBatches: unit.cardSecretBatches.BindTx(tx),
			SKUs:              unit.productSKUs.BindTx(tx),
			MemberLevelPrices: memberlevelgormstore.NewPriceStore(tx),
			Carts:             unit.carts.WithTx(tx),
			ProductMappings:   unit.productMappings.WithTx(tx),
		})
	})
}

type orderHistoryStore struct{ db *gorm.DB }

func (s *orderHistoryStore) CountOrderItemsByProduct(productID uint) (int64, error) {
	var count int64
	err := s.db.Model(&orderdomain.OrderItem{}).Where("product_id = ?", productID).Count(&count).Error
	return count, err
}

type paymentChannelStore struct{ db *gorm.DB }

func (s *paymentChannelStore) ListByIDs(ids []uint) ([]paymentdomain.PaymentChannel, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	var rows []paymentdomain.PaymentChannel
	err := s.db.Where("id IN ?", ids).Find(&rows).Error
	return rows, err
}

func setupAdminProductHandlerTest(t *testing.T) (*producthttp.AdminProductHandler, *gorm.DB) {
	t.Helper()
	gin.SetMode(gin.TestMode)

	dsn := fmt.Sprintf("file:admin_product_handler_test_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	if err := db.AutoMigrate(
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&cardsecretdomain.Secret{},
		&cardsecretdomain.Batch{},
		&memberleveldomain.MemberLevelPrice{},
		&cartdomain.Item{},
		&mappingdomain.Mapping{},
		&mappingdomain.SKUMapping{},
		&orderdomain.Order{},
		&orderdomain.OrderItem{},
		&paymentdomain.PaymentChannel{},
	); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}

	productStore := productgormstore.NewProductStore(db)
	skuStore := productgormstore.NewSKUStore(db)
	cardSecretStore := cardsecretgormstore.New(db)
	cardSecretBatchStore := cardsecretgormstore.NewBatch(db)
	categoryStore := categorygormstore.NewCategoryStore(db)
	memberLevelPriceStore := memberlevelgormstore.NewPriceStore(db)
	mappingStore := mappinggormstore.NewMappingStore(db)
	skuMappingStore := mappinggormstore.NewSKUMappingStore(db)
	cartStore := cartgormstore.New(db)

	facade := &productHandlerFacade{
		Service: productapplication.NewService(productapplication.Options{
			Products:   productStore,
			Categories: categoryStore,
			Stock:      cardSecretStore,
		}),
		AdminService: productadmin.NewAdminService(productadmin.Options{
			Products:    productStore,
			Categories:  categoryStore,
			CardSecrets: cardSecretStore,
			Orders:      &orderHistoryStore{db: db},
			Transactions: &productAdminUoW{
				products:          productStore,
				productSKUs:       skuStore,
				cardSecrets:       cardSecretStore,
				cardSecretBatches: cardSecretBatchStore,
				memberLevelPrices: memberLevelPriceStore,
				carts:             cartStore,
				productMappings:   mappingStore,
			},
		}),
		WriteService: productwrite.NewWriteService(productwrite.Options{
			Products:        productStore,
			SKUs:            skuStore,
			Categories:      categoryStore,
			PaymentChannels: &paymentChannelStore{db: db},
			Transactions: &productWriteUoW{
				products:    productStore,
				skus:        skuStore,
				cardSecrets: cardSecretStore,
			},
		}),
	}

	h := producthttp.NewAdminProductHandler(facade, facade, facade, nil, mappingStore, skuMappingStore)
	return h, db
}

func TestBatchUpdateProductStatusReturnsFailureReasons(t *testing.T) {
	h, db := setupAdminProductHandlerTest(t)

	product := productdomain.Product{
		CategoryID:      0,
		Slug:            "batch-uncategorized-product",
		TitleJSON:       jsonmap.JSON{"zh-CN": "batch-uncategorized-product"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(10)),
		FulfillmentType: constants.FulfillmentTypeUpstream,
		IsMapped:        true,
		IsActive:        false,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create uncategorized product failed: %v", err)
	}

	body := fmt.Sprintf(`{"ids":[%d],"is_active":true}`, product.ID)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/products/batch-status", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req

	h.BatchUpdateProductStatus(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Data struct {
			Total        int `json:"total"`
			SuccessCount int `json:"success_count"`
			FailedItems  []struct {
				ID        uint   `json:"id"`
				ErrorCode string `json:"error_code"`
				Message   string `json:"message"`
			} `json:"failed_items"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response failed: %v body=%s", err, w.Body.String())
	}
	if resp.Data.Total != 1 || resp.Data.SuccessCount != 0 {
		t.Fatalf("unexpected counts: total=%d success=%d", resp.Data.Total, resp.Data.SuccessCount)
	}
	if len(resp.Data.FailedItems) != 1 {
		t.Fatalf("expected one failed item, got %+v", resp.Data.FailedItems)
	}
	if resp.Data.FailedItems[0].ID != product.ID {
		t.Fatalf("expected failed product id %d, got %d", product.ID, resp.Data.FailedItems[0].ID)
	}
	if resp.Data.FailedItems[0].ErrorCode != "product_category_invalid" {
		t.Fatalf("expected product_category_invalid, got %q", resp.Data.FailedItems[0].ErrorCode)
	}
}

func TestBatchUpdateProductRespectsDirectSettings(t *testing.T) {
	for _, tc := range []struct {
		field         string
		path          string
		handler       func(*producthttp.AdminProductHandler, *gin.Context)
		ordinaryValue string
		directValue   string
		directError   string
		getValue      func(productdomain.Product) string
	}{
		{
			"stock_display_mode", "batch-stock-display", (*producthttp.AdminProductHandler).BatchUpdateProductStockDisplay,
			constants.ProductStockDisplayRange, constants.ProductStockDisplayHidden, "bad_request",
			func(product productdomain.Product) string { return product.StockDisplayMode },
		},
		{
			"purchase_type", "batch-purchase-type", (*producthttp.AdminProductHandler).BatchUpdateProductPurchaseType,
			constants.ProductPurchaseGuest, constants.ProductPurchaseMember, "",
			func(product productdomain.Product) string { return product.PurchaseType },
		},
	} {
		t.Run(tc.field, func(t *testing.T) {
			h, db := setupAdminProductHandlerTest(t)
			products := []productdomain.Product{
				{Slug: "mapped", TitleJSON: jsonmap.JSON{"zh-CN": "mapped"}, FulfillmentType: constants.FulfillmentTypeUpstream, IsMapped: true},
				{Slug: "direct", TitleJSON: jsonmap.JSON{"zh-CN": "direct"}, FulfillmentType: constants.FulfillmentTypeKafudaGPT,
					PurchaseType: constants.ProductPurchaseMember, StockDisplayMode: constants.ProductStockDisplayHidden},
			}
			if err := db.Create(&products).Error; err != nil {
				t.Fatal(err)
			}
			type batchResponse struct {
				StatusCode int `json:"status_code"`
				Data       struct {
					Total        int `json:"total"`
					SuccessCount int `json:"success_count"`
					FailedItems  []struct {
						ID        uint   `json:"id"`
						ErrorCode string `json:"error_code"`
					} `json:"failed_items"`
				} `json:"data"`
			}
			post := func(value string) batchResponse {
				t.Helper()
				body := fmt.Sprintf(`{"ids":[%d,%d],%q:%q}`, products[0].ID, products[1].ID, tc.field, value)
				req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/products/"+tc.path, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				rec := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(rec)
				c.Request = req
				tc.handler(h, c)
				var response batchResponse
				if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
					t.Fatalf("decode batch response: %v, body=%s", err, rec.Body.String())
				}
				return response
			}
			if response := post("bogus"); response.StatusCode == 0 {
				t.Fatal("invalid value accepted")
			}
			response := post(tc.ordinaryValue)
			failed := response.Data.FailedItems
			wantDirect, wantFailures := tc.ordinaryValue, 0
			if tc.directError != "" {
				wantDirect, wantFailures = tc.directValue, 1
			}
			if response.StatusCode != 0 || response.Data.Total != 2 || response.Data.SuccessCount != 2-wantFailures || len(failed) != wantFailures {
				t.Fatalf("unexpected batch result: %+v", response)
			}
			if wantFailures == 1 && (failed[0].ID != products[1].ID || failed[0].ErrorCode != tc.directError) {
				t.Fatalf("unexpected failed item: %+v", failed[0])
			}
			for i, want := range []string{tc.ordinaryValue, wantDirect} {
				var stored productdomain.Product
				if err := db.First(&stored, products[i].ID).Error; err != nil {
					t.Fatal(err)
				}
				if got := tc.getValue(stored); got != want {
					t.Fatalf("product %d %s: got %q, want %q", stored.ID, tc.field, got, want)
				}
			}
			if response := post(tc.directValue); response.StatusCode != 0 || response.Data.SuccessCount != 2 || len(response.Data.FailedItems) != 0 {
				t.Fatalf("compatible batch failed: %+v", response)
			}
		})
	}
}

func TestUpdateProductWholesalePricesHandlerUpdatesTiers(t *testing.T) {
	h, db := setupAdminProductHandlerTest(t)

	product := productdomain.Product{
		CategoryID:  1,
		Slug:        "handler-wholesale-product",
		TitleJSON:   jsonmap.JSON{"zh-CN": "handler-wholesale-product"},
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:    true,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product failed: %v", err)
	}

	body := `{"wholesale_prices":[{"min_quantity":10,"unit_price":70},{"min_quantity":5,"unit_price":80}]}`
	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/products/1/wholesale-prices", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", product.ID)}}

	h.UpdateProductWholesalePrices(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		Data productdomain.Product `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response failed: %v body=%s", err, w.Body.String())
	}
	if len(resp.Data.WholesalePrices) != 2 {
		t.Fatalf("expected 2 wholesale tiers, got %+v", resp.Data.WholesalePrices)
	}
	if resp.Data.WholesalePrices[0].MinQuantity != 5 || resp.Data.WholesalePrices[0].UnitPrice.String() != "80.00" {
		t.Fatalf("expected sorted first tier min=5 price=80.00, got %+v", resp.Data.WholesalePrices[0])
	}
}

func TestUpdateProductWholesalePricesHandlerAllowsClear(t *testing.T) {
	h, db := setupAdminProductHandlerTest(t)

	product := productdomain.Product{
		CategoryID:  1,
		Slug:        "handler-wholesale-clear",
		TitleJSON:   jsonmap.JSON{"zh-CN": "handler-wholesale-clear"},
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		WholesalePrices: productdomain.WholesalePriceTiers{
			{MinQuantity: 5, UnitPrice: money.FromDecimal(decimal.NewFromInt(80))},
		},
		IsActive: true,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/products/1/wholesale-prices", strings.NewReader(`{"wholesale_prices":[]}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", product.ID)}}

	h.UpdateProductWholesalePrices(c)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d body=%s", w.Code, w.Body.String())
	}
	var got productdomain.Product
	if err := db.First(&got, product.ID).Error; err != nil {
		t.Fatalf("reload product failed: %v", err)
	}
	if len(got.WholesalePrices) != 0 {
		t.Fatalf("expected wholesale prices cleared, got %+v", got.WholesalePrices)
	}
}

func TestUpdateProductWholesalePricesHandlerRejectsInvalidTier(t *testing.T) {
	h, db := setupAdminProductHandlerTest(t)

	product := productdomain.Product{
		CategoryID:  1,
		Slug:        "handler-wholesale-invalid",
		TitleJSON:   jsonmap.JSON{"zh-CN": "handler-wholesale-invalid"},
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:    true,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product failed: %v", err)
	}

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/products/1/wholesale-prices", strings.NewReader(`{"wholesale_prices":[{"min_quantity":0,"unit_price":80}]}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", product.ID)}}

	h.UpdateProductWholesalePrices(c)

	if w.Code != http.StatusOK {
		t.Fatalf("project response wrapper should still return HTTP 200, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		StatusCode int    `json:"status_code"`
		Msg        string `json:"msg"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response failed: %v body=%s", err, w.Body.String())
	}
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected wholesale invalid response, got status_code=%d body=%s", resp.StatusCode, w.Body.String())
	}
}

func TestUpdateProductWholesalePricesHandlerReturnsNotFound(t *testing.T) {
	h, _ := setupAdminProductHandlerTest(t)

	req := httptest.NewRequest(http.MethodPatch, "/api/v1/admin/products/999999/wholesale-prices", strings.NewReader(`{"wholesale_prices":[{"min_quantity":5,"unit_price":80}]}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: "999999"}}

	h.UpdateProductWholesalePrices(c)

	if w.Code != http.StatusOK {
		t.Fatalf("project response wrapper should still return HTTP 200, got %d body=%s", w.Code, w.Body.String())
	}
	var resp struct {
		StatusCode int `json:"status_code"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response failed: %v body=%s", err, w.Body.String())
	}
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected product not found response, got body=%s", w.Body.String())
	}
}

// 后台商品列表的上架状态筛选：is_active=1 只看已上架，is_active=0 只看已下架。
func TestAdminProductListFiltersByActiveState(t *testing.T) {
	h, db := setupAdminProductHandlerTest(t)

	seed := func(slug string, isActive bool) productdomain.Product {
		row := productdomain.Product{
			CategoryID:       1,
			Slug:             slug,
			TitleJSON:        jsonmap.JSON{"zh-CN": "上架状态筛选商品"},
			PriceAmount:      money.FromDecimal(decimal.NewFromInt(10)),
			FulfillmentType:  constants.FulfillmentTypeManual,
			ManualStockTotal: 5,
			IsActive:         isActive,
		}
		if err := db.Create(&row).Error; err != nil {
			t.Fatalf("create product %s failed: %v", slug, err)
		}
		return row
	}
	active := seed("api-state-active", true)
	inactive := seed("api-state-inactive", false)

	listSlugs := func(query string) map[string]bool {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/admin/products?"+query, nil)
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req

		h.GetAdminProducts(c)

		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200 for %q, got %d body=%s", query, w.Code, w.Body.String())
		}
		var resp struct {
			Data []productdomain.Product `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatalf("decode response failed: %v body=%s", err, w.Body.String())
		}
		got := make(map[string]bool, len(resp.Data))
		for _, row := range resp.Data {
			got[row.Slug] = true
		}
		return got
	}

	got := listSlugs("is_active=1")
	if !got[active.Slug] || got[inactive.Slug] {
		t.Fatalf("is_active=1 should return only active rows, got %+v", got)
	}

	got = listSlugs("is_active=0")
	if !got[inactive.Slug] || got[active.Slug] {
		t.Fatalf("is_active=0 should return only inactive rows, got %+v", got)
	}

	got = listSlugs("is_active=all")
	if !got[active.Slug] || !got[inactive.Slug] {
		t.Fatalf("is_active=all should return both rows, got %+v", got)
	}

	// 与其他条件联动：is_active=0 叠加 search，仍应 AND 生效
	got = listSlugs("is_active=0&search=" + url.QueryEscape("上架状态筛选"))
	if !got[inactive.Slug] || got[active.Slug] {
		t.Fatalf("is_active=0 + search should still exclude active rows, got %+v", got)
	}

	got = listSlugs("is_active=0&search=" + url.QueryEscape("绝不匹配的关键词"))
	if len(got) != 0 {
		t.Fatalf("is_active=0 + non-matching search should be empty, got %+v", got)
	}
}

func TestProductInvoiceReissuePaymentChannels(t *testing.T) {
	h, db := setupAdminProductHandlerTest(t)
	category := categorydomain.Category{Slug: "invoice-reissue", NameJSON: jsonmap.JSON{"zh-CN": "补开"}}
	require.NoError(t, db.Create(&category).Error)
	channels := []paymentdomain.PaymentChannel{
		{Name: "normal", ProviderType: "official", ChannelType: "alipay", InteractionMode: "qr"},
		{Name: "reissue", ProviderType: "official", ChannelType: "wechat", InteractionMode: "qr", PaymentTypes: []string{constants.PaymentTypeOrder}},
		{Name: "recharge", ProviderType: "official", ChannelType: "wechat", InteractionMode: "qr", PaymentTypes: []string{constants.PaymentTypeWallet}},
		{Name: "hosted", ProviderType: constants.PaymentProviderQuefa, ChannelType: "wechat", InteractionMode: "qr"},
		{Name: "wallet", ProviderType: constants.PaymentProviderWallet, ChannelType: "wallet", InteractionMode: "balance"},
	}
	require.NoError(t, db.Create(&channels).Error)
	router := gin.New()
	producthttp.RegisterAdminRoutes(router.Group("/admin"), h)
	request := func(method, path, fields string, valid bool) productdomain.Product {
		t.Helper()
		body := fmt.Sprintf(`{"category_id":%d,"slug":"supplement","title":{"zh-CN":"商品"},"price_amount":10,"purchase_type":"guest","fulfillment_type":"manual","payment_channel_ids":[%d]%s}`, category.ID, channels[0].ID, fields)
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var result struct {
			StatusCode int                   `json:"status_code"`
			Data       productdomain.Product `json:"data"`
		}
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
		if valid {
			require.Zero(t, result.StatusCode, w.Body.String())
			require.NotZero(t, result.Data.ID)
		} else {
			require.NotZero(t, result.StatusCode, w.Body.String())
		}
		return result.Data
	}
	product := request(http.MethodPost, "/admin/products", "", true)
	require.False(t, product.AllowsInvoiceReissue())
	path := fmt.Sprintf("/admin/products/%d", product.ID)
	custom := func(id uint) string {
		return fmt.Sprintf(`,"invoice_reissue_enabled":true,"invoice_reissue_payment_channel_ids":[%d]`, id)
	}
	request(http.MethodPut, path, custom(channels[1].ID), true)
	// 保存旧版表单时保留独立渠道，禁用的渠道不可静默回退到其他渠道。
	product = request(http.MethodPut, path, "", true)
	require.True(t, product.AllowsInvoiceReissue())
	require.Equal(t, []uint{channels[0].ID}, productdomain.DecodePaymentChannelIDs(product.PaymentChannelIDs))
	require.Equal(t, []uint{channels[1].ID}, product.InvoiceReissueChannels())
	for _, id := range []uint{channels[2].ID, channels[3].ID, channels[4].ID, 0, 99999} {
		request(http.MethodPut, path, custom(id), false)
	}
	product = request(http.MethodGet, path, "", true)
	require.Equal(t, []uint{channels[1].ID}, product.InvoiceReissueChannels())
	product = request(http.MethodPut, path, `,"invoice_reissue_payment_channel_ids":[]`, true)
	require.Equal(t, []uint{channels[0].ID}, product.InvoiceReissueChannels())
	product = request(http.MethodPut, path, `,"invoice_enabled":false,"invoice_reissue_enabled":true`, true)
	require.False(t, product.InvoiceReissueEnabled)
}

func TestProductInvoiceSwitchRoundTrip(t *testing.T) {
	h, db := setupAdminProductHandlerTest(t)
	category := categorydomain.Category{Slug: "invoices", NameJSON: jsonmap.JSON{"zh-CN": "发票"}}
	if err := db.Create(&category).Error; err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	producthttp.RegisterAdminRoutes(router.Group("/admin"), h)

	billing := true
	check := func(method, path, body string, allowed bool) uint {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		var got struct {
			StatusCode int `json:"status_code"`
			Data       struct {
				ID             uint  `json:"id"`
				InvoiceEnabled *bool `json:"invoice_enabled"`
				ChatGPTBilling *bool `json:"chatgpt_billing_enabled"`
			} `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.StatusCode != 0 ||
			got.Data.ID == 0 || got.Data.InvoiceEnabled == nil || *got.Data.InvoiceEnabled != allowed {
			t.Fatalf("%s %s expected invoice_enabled=%t, got %s", method, path, allowed, w.Body.String())
		}
		if got.Data.ChatGPTBilling == nil || *got.Data.ChatGPTBilling != billing {
			t.Fatalf("%s %s expected chatgpt_billing_enabled=%t, got %s", method, path, billing, w.Body.String())
		}
		return got.Data.ID
	}
	body := func(slug, field string) string {
		return fmt.Sprintf(`{"category_id":%d,"slug":%q,"title":{"zh-CN":"商品"},"price_amount":10,"purchase_type":"guest","fulfillment_type":"manual"%s}`, category.ID, slug, field)
	}
	other := check(http.MethodPost, "/admin/products", body("default", ""), true)
	billing = false
	id := check(http.MethodPost, "/admin/products", body("limited", `,"invoice_enabled":false,"chatgpt_billing_enabled":false`), false)
	path := fmt.Sprintf("/admin/products/%d", id)
	check(http.MethodPut, path, body("limited", ""), false) // 旧后台保存时不得重新开启。
	check(http.MethodPut, path, body("limited", `,"invoice_enabled":true`), true)
	check(http.MethodGet, path, "", true)
	billing = true
	check(http.MethodPut, path, body("limited", `,"invoice_enabled":false,"chatgpt_billing_enabled":true`), false)
	check(http.MethodGet, path, "", false)
	check(http.MethodGet, fmt.Sprintf("/admin/products/%d", other), "", true)

	var product productdomain.Product
	if err := db.First(&product, id).Error; err != nil {
		t.Fatal(err)
	}
	public := producthttp.NewPublicHandler(staticPublicProductQueries{product: product}, nil, nil, nil, nil, nil, emptyRelatedPostReader{}, nil)
	producthttp.RegisterPublicRoutes(router, public)
	check(http.MethodGet, "/products/limited", "", false)

	// Verify self_check_config normalization, update, preservation when omitted, and public exposure.
	req := httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"self_check_config":{"enabled":true,"position":"right","trigger_mode":"auto_once","entry_position":"bottom_actions"}`)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"position":"right"`)
	require.Contains(t, w.Body.String(), `"trigger_mode":"auto_once"`)
	require.Contains(t, w.Body.String(), `"entry_position":"bottom_actions"`)

	// Omitting self_check_config preserves saved values.
	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", "")))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"position":"right"`)

	// Invalid enum values normalize safely to defaults while preserving enabled=false.
	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"self_check_config":{"enabled":false,"position":"weird","trigger_mode":"invalid","entry_position":"invalid"}`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"enabled":false`)
	require.Contains(t, w.Body.String(), `"position":"bottom"`)
	require.Contains(t, w.Body.String(), `"trigger_mode":"manual"`)
	require.Contains(t, w.Body.String(), `"entry_position":"plan_header"`)

	if err := db.First(&product, id).Error; err != nil {
		t.Fatal(err)
	}
	require.False(t, product.EffectiveSelfCheckConfig().Enabled)
	require.Equal(t, "bottom", product.EffectiveSelfCheckConfig().Position)

	// Verify details_display_mode normalization, preservation when omitted, and reset to empty.
	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"details_display_mode":"expand"`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"details_display_mode":"expand"`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", "")))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"details_display_mode":"expand"`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"details_display_mode":"invalid"`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	if err := db.First(&product, id).Error; err != nil {
		t.Fatal(err)
	}
	require.Equal(t, "", product.EffectiveDetailsDisplayMode())
	require.Equal(t, "cards", product.EffectivePlanGroupTabStyle())

	// Verify plan_group_tab_style normalization, preservation when omitted, and fallback to cards.
	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"plan_group_tab_style":"underline"`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"plan_group_tab_style":"underline"`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", "")))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"plan_group_tab_style":"underline"`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"plan_group_tab_style":"bad"`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	if err := db.First(&product, id).Error; err != nil {
		t.Fatal(err)
	}
	require.Equal(t, "cards", product.EffectivePlanGroupTabStyle())
	require.Equal(t, 42, product.EffectiveShowcaseSplitRatio())

	// Verify showcase_split_ratio clamping, preservation when omitted, and reset to default.
	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"showcase_split_ratio":52`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"showcase_split_ratio":52`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", "")))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"showcase_split_ratio":52`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"showcase_split_ratio":85`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	if err := db.First(&product, id).Error; err != nil {
		t.Fatal(err)
	}
	require.Equal(t, 65, product.EffectiveShowcaseSplitRatio())

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"showcase_split_ratio":0`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	if err := db.First(&product, id).Error; err != nil {
		t.Fatal(err)
	}
	require.Equal(t, 42, product.EffectiveShowcaseSplitRatio())

	// Verify stage_footer_config normalization, preservation when omitted, and clamping.
	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"stage_footer_config":{"mode":"slide","interval_seconds":5,"flip_effect":"flip_card","slide_effect":"slide_fade"}`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"mode":"slide"`)
	require.Contains(t, w.Body.String(), `"interval_seconds":5`)
	require.Contains(t, w.Body.String(), `"slide_effect":"slide_fade"`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", "")))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"mode":"slide"`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"stage_footer_config":{"mode":"weird","interval_seconds":99,"flip_effect":"bad","slide_effect":"bad"}`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	if err := db.First(&product, id).Error; err != nil {
		t.Fatal(err)
	}
	footerCfg := product.EffectiveStageFooterConfig()
	require.Equal(t, "flip", footerCfg.Mode)
	require.Equal(t, 30, footerCfg.IntervalSeconds)
	require.Equal(t, "flip_up", footerCfg.FlipEffect)
	require.Equal(t, "slide_up", footerCfg.SlideEffect)

	// Verify mobile_card_transition normalization, preservation when omitted, and fallback to droplet_tension.
	require.Equal(t, "droplet_tension", product.EffectiveMobileCardTransition())
	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"mobile_card_transition":"droplet_gooey"`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"mobile_card_transition":"droplet_gooey"`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", "")))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	require.Contains(t, w.Body.String(), `"mobile_card_transition":"droplet_gooey"`)

	req = httptest.NewRequest(http.MethodPut, path, strings.NewReader(body("limited", `,"mobile_card_transition":"unknown"`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusOK, w.Code)
	if err := db.First(&product, id).Error; err != nil {
		t.Fatal(err)
	}
	require.Equal(t, "droplet_tension", product.EffectiveMobileCardTransition())
}

// 返利比例字段遵循三态语义：未携带保留原值，显式 null 清除为继承，数值表示覆盖。
// 旧后台页面与只改价格的脚本不会发送该字段，此时不能把「不参与返利」的商品改成发佣金。
func TestUpdateProductAffiliateRateTriState(t *testing.T) {
	h, db := setupAdminProductHandlerTest(t)

	category := categorydomain.Category{
		Slug:     "affiliate-tri-state-category",
		NameJSON: jsonmap.JSON{"zh-CN": "affiliate-tri-state-category"},
	}
	if err := db.Create(&category).Error; err != nil {
		t.Fatalf("create category failed: %v", err)
	}

	rate := money.FromDecimal(decimal.Zero)
	product := productdomain.Product{
		CategoryID:           category.ID,
		Slug:                 "affiliate-tri-state",
		TitleJSON:            jsonmap.JSON{"zh-CN": "affiliate-tri-state"},
		PriceAmount:          money.FromDecimal(decimal.NewFromInt(10)),
		FulfillmentType:      constants.FulfillmentTypeManual,
		PurchaseType:         constants.ProductPurchaseMember,
		ManualStockTotal:     0,
		IsActive:             true,
		AffiliateRatePercent: &rate,
	}
	if err := db.Create(&product).Error; err != nil {
		t.Fatalf("create product failed: %v", err)
	}

	update := func(t *testing.T, extra string) *productdomain.Product {
		t.Helper()
		body := fmt.Sprintf(`{"category_id":%d,"slug":"affiliate-tri-state","title":{"zh-CN":"affiliate-tri-state"},"price_amount":10,"purchase_type":"member","fulfillment_type":"manual","manual_stock_total":0,%s"sort_order":0}`, category.ID, extra)
		req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/admin/products/%d", product.ID), strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = req
		c.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", product.ID)}}

		h.UpdateProduct(c)
		if w.Code != http.StatusOK {
			t.Fatalf("expected status 200, got %d body=%s", w.Code, w.Body.String())
		}
		reloaded, err := productgormstore.NewProductStore(db).GetByID(fmt.Sprintf("%d", product.ID))
		if err != nil {
			t.Fatalf("reload product failed: %v", err)
		}
		return reloaded
	}

	// 未携带字段：保留原来的 0（不参与返利）。
	if got := update(t, ""); got.AffiliateRatePercent == nil || !got.AffiliateRatePercent.IsZero() {
		t.Fatalf("missing field should keep 0, got %+v", got.AffiliateRatePercent)
	}

	// 数值：覆盖为自定义比例。
	if got := update(t, `"affiliate_rate_percent":25,`); got.AffiliateRatePercent == nil || !got.AffiliateRatePercent.Equal(decimal.NewFromInt(25)) {
		t.Fatalf("explicit rate should be stored, got %+v", got.AffiliateRatePercent)
	}

	// 显式 null：清除为继承。
	if got := update(t, `"affiliate_rate_percent":null,`); got.AffiliateRatePercent != nil {
		t.Fatalf("explicit null should clear the override, got %+v", got.AffiliateRatePercent)
	}

	// 旧开关 is_affiliate_enabled：未刷新的旧后台页面只会发它，false 必须真的关掉返利。
	if got := update(t, `"is_affiliate_enabled":false,`); got.AffiliateRatePercent == nil || !got.AffiliateRatePercent.IsZero() {
		t.Fatalf("legacy false should store 0, got %+v", got.AffiliateRatePercent)
	}
	if got := update(t, `"is_affiliate_enabled":true,`); got.AffiliateRatePercent != nil {
		t.Fatalf("legacy true should follow the site-wide rate, got %+v", got.AffiliateRatePercent)
	}
	// 两个字段同时出现时以新字段为准。
	if got := update(t, `"is_affiliate_enabled":false,"affiliate_rate_percent":25,`); got.AffiliateRatePercent == nil || !got.AffiliateRatePercent.Equal(decimal.NewFromInt(25)) {
		t.Fatalf("new field should win over the legacy switch, got %+v", got.AffiliateRatePercent)
	}

	// 超出范围仍返回 400 而不是 500。
	body := fmt.Sprintf(`{"category_id":%d,"slug":"affiliate-tri-state","title":{"zh-CN":"affiliate-tri-state"},"price_amount":10,"purchase_type":"member","fulfillment_type":"manual","manual_stock_total":0,"affiliate_rate_percent":150,"sort_order":0}`, category.ID)
	req := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/v1/admin/products/%d", product.ID), strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = req
	c.Params = gin.Params{{Key: "id", Value: fmt.Sprintf("%d", product.ID)}}
	h.UpdateProduct(c)
	// 接口统一用响应体里的 status_code 表达业务错误码。
	var errResp struct {
		StatusCode int    `json:"status_code"`
		Msg        string `json:"msg"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode error response failed: %v body=%s", err, w.Body.String())
	}
	if errResp.StatusCode != http.StatusBadRequest {
		t.Fatalf("out-of-range rate should return 400, got %d body=%s", errResp.StatusCode, w.Body.String())
	}
	if !strings.Contains(errResp.Msg, "0-100") {
		t.Fatalf("expected affiliate rate error message, got %q", errResp.Msg)
	}
}
