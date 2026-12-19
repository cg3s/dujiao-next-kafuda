package carthttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/i18n"
	cartapp "github.com/dujiao-next/internal/modules/cart/application"
	cartcontract "github.com/dujiao-next/internal/modules/cart/contract"
	cartdomain "github.com/dujiao-next/internal/modules/cart/domain"
	cartpresenter "github.com/dujiao-next/internal/modules/cart/transport/presenter"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type directCartHTTPStore struct{ item *cartdomain.Item }

func (*directCartHTTPStore) ListByUser(uint) ([]cartcontract.StoredItem, error) { return nil, nil }
func (s *directCartHTTPStore) Upsert(item *cartdomain.Item) error               { s.item = item; return nil }
func (*directCartHTTPStore) DeleteByUserAndProduct(uint, uint) error            { return nil }
func (*directCartHTTPStore) DeleteByUserProductSKU(uint, uint, uint) error      { return nil }

type directCartHTTPProducts struct{}

func (directCartHTTPProducts) GetByID(string) (*productdomain.Product, error) {
	return &productdomain.Product{ID: 7, IsActive: true, FulfillmentType: constants.FulfillmentTypeKafudaGPT}, nil
}

type directCartHTTPSKUs struct{ cartcontract.SKUReader }

func (directCartHTTPSKUs) GetByID(id uint) (*productdomain.ProductSKU, error) {
	if id != 19 {
		return nil, nil
	}
	return &productdomain.ProductSKU{
		ID: 19, ProductID: 7, SKUCode: "plus-ph", IsActive: true, DirectCostConfigured: true,
		SpecValuesJSON: jsonmap.JSON{"plan": "plus", "country": "PH"},
		PriceAmount:    money.FromDecimal(decimal.NewFromInt(128)),
	}, nil
}

func TestUpsertCartItemValidatesDirectRegardlessOfClientFulfillment(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, locale := range []string{"zh-CN", "zh-TW", "en-US"} {
		for _, kind := range []string{constants.FulfillmentTypeManual, constants.FulfillmentTypeAuto, constants.FulfillmentTypeGPTDirect} {
			for _, tc := range []struct {
				sku      uint
				quantity int
				message  string
			}{
				{19, 1, ""},
				{0, 1, "error.order_item_invalid"},
				{20, 1, "error.order_item_invalid"},
				{19, 2, "error.product_max_purchase_exceeded"},
			} {
				t.Run(fmt.Sprintf("%s/%s/%d/%d", locale, kind, tc.sku, tc.quantity), func(t *testing.T) {
					store := &directCartHTTPStore{}
					h := NewUserHandler(cartapp.NewService(store, directCartHTTPProducts{}, directCartHTTPSKUs{}, nil, nil))
					recorder := httptest.NewRecorder()
					ctx, _ := gin.CreateTestContext(recorder)
					ctx.Set("user_id", uint(3))
					ctx.Request = httptest.NewRequest(http.MethodPost, "/cart/items", strings.NewReader(fmt.Sprintf(`{"product_id":7,"sku_id":%d,"quantity":%d,"fulfillment_type":%q}`, tc.sku, tc.quantity, kind)))
					ctx.Request.Header.Set("Content-Type", "application/json")
					ctx.Request.Header.Set("X-Lang", locale)
					h.UpsertCartItem(ctx)
					var body response.Response
					if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
						t.Fatal(err)
					}
					if tc.message == "" {
						if body.StatusCode != response.CodeOK || store.item == nil || store.item.FulfillmentType != constants.FulfillmentTypeKafudaGPT || store.item.SKUID != tc.sku {
							t.Fatalf("wrong direct selection: item=%+v response=%s", store.item, recorder.Body.String())
						}
						return
					}
					if body.StatusCode != response.CodeBadRequest || body.Msg != i18n.T(locale, tc.message) || store.item != nil {
						t.Fatalf("Direct cart request accepted or incorrect response: %s", recorder.Body.String())
					}
				})
			}
		}
	}
}

type listedDirectCart struct {
	Service
	kind string
}

func (s listedDirectCart) ListByUser(uint) ([]cartapp.ItemDetail, error) {
	return []cartapp.ItemDetail{{
		ProductID: 7, SKUID: 19, Quantity: 1, FulfillmentType: s.kind,
		Product: &productdomain.Product{ID: 7, FulfillmentType: s.kind, IsActive: true},
		SKU:     &productdomain.ProductSKU{ID: 19, ProductID: 7, SKUCode: "private-code"},
	}}, nil
}

type storefrontCart struct {
	Service
	userID uint
}

func (s *storefrontCart) ListByUserReadOnly(userID uint) ([]cartapp.ItemDetail, error) {
	s.userID = userID
	return nil, nil
}

func TestStorefrontCartUsesReadOnlyListing(t *testing.T) {
	recorder := httptest.NewRecorder()
	ctx, _ := gin.CreateTestContext(recorder)
	ctx.Set("user_id", uint(3))
	ctx.Set("storefront_session", true)
	ctx.Request = httptest.NewRequest(http.MethodGet, "/cart", nil)
	cart := &storefrontCart{}
	NewUserHandler(cart).GetCart(ctx)
	if recorder.Code != http.StatusOK || cart.userID != 3 {
		t.Fatalf("unexpected storefront cart: user=%d response=%s", cart.userID, recorder.Body.String())
	}
}

func TestGetCartReturnsBuyerFulfillmentOnItemAndProduct(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct{ kind, public string }{
		{constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeGPTDirect},
		{constants.FulfillmentTypeAvanfinity, constants.FulfillmentTypeGPTDirect},
		{constants.FulfillmentTypeQuefaHosted, constants.FulfillmentTypeHostedRecharge},
		{constants.FulfillmentTypeUpstream, constants.FulfillmentTypeManual},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			ctx, _ := gin.CreateTestContext(recorder)
			ctx.Set("user_id", uint(3))
			ctx.Request = httptest.NewRequest(http.MethodGet, "/cart", nil)
			NewUserHandler(listedDirectCart{kind: tc.kind}).GetCart(ctx)
			var body struct {
				Data struct{ Items []cartpresenter.CartItemResp }
			}
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if len(body.Data.Items) != 1 || body.Data.Items[0].FulfillmentType != tc.public ||
				body.Data.Items[0].Product.FulfillmentType != tc.public || body.Data.Items[0].SKUID != 19 ||
				strings.Contains(recorder.Body.String(), tc.kind) || strings.Contains(recorder.Body.String(), "private-code") {
				t.Fatalf("unexpected buyer payload: %s", recorder.Body.String())
			}
		})
	}
}

func TestRespondCartItemUpdateError(t *testing.T) {
	gin.SetMode(gin.TestMode)

	tests := []struct {
		name string
		err  error
		code int
		msg  string
	}{
		{
			name: "invalid fulfillment",
			err:  cartcontract.ErrFulfillmentInvalid,
			code: response.CodeBadRequest,
			msg:  "交付信息不合法",
		},
		{
			name: "manual stock insufficient",
			err:  cartcontract.ErrManualStockInsufficient,
			code: response.CodeBadRequest,
			msg:  "人工库存不足",
		},
		{
			name: "unknown error",
			err:  errors.New("boom"),
			code: response.CodeInternal,
			msg:  "更新订单失败",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(recorder)
			c.Request = httptest.NewRequest(http.MethodPost, "/cart/items", nil)

			respondCartItemUpdateError(c, tt.err)

			if recorder.Code != http.StatusOK {
				t.Fatalf("HTTP status = %d, want %d", recorder.Code, http.StatusOK)
			}
			var body response.Response
			if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.StatusCode != tt.code {
				t.Fatalf("status_code = %d, want %d; body=%s", body.StatusCode, tt.code, recorder.Body.String())
			}
			if body.Msg != tt.msg {
				t.Fatalf("msg = %q, want %q; body=%s", body.Msg, tt.msg, recorder.Body.String())
			}
		})
	}
}
