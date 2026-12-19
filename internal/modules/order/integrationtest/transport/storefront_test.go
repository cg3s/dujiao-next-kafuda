package transport_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/container"
	orderwiring "github.com/dujiao-next/internal/bootstrap/order"
	"github.com/dujiao-next/internal/constants"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type storefrontOrderStore struct {
	ordercontract.Store
	orders  []orderdomain.Order
	updates int
}

func (s *storefrontOrderStore) ListByUserScoped(f ordercontract.ListFilter, scope ordercontract.TenantScope) ([]orderdomain.Order, int64, error) {
	if f.UserID != 3 || scope.ResellerID != nil {
		return nil, 0, orderapp.ErrOrderFetchFailed
	}
	return append([]orderdomain.Order(nil), s.orders...), int64(len(s.orders)), nil
}

func (s *storefrontOrderStore) GetByOrderNoAndUserScoped(no string, uid uint, scope ordercontract.TenantScope) (*orderdomain.Order, error) {
	for _, o := range s.orders {
		if o.OrderNo == no && uid == o.UserID && scope.ResellerID == nil {
			return &o, nil
		}
	}
	return nil, nil
}

func (s *storefrontOrderStore) StatsByUserScoped(f ordercontract.ListFilter, scope ordercontract.TenantScope) (map[string]int64, error) {
	if f.UserID != 3 || scope.ResellerID != nil || f.OrderNo != "expired" {
		return nil, orderapp.ErrOrderFetchFailed
	}
	return map[string]int64{constants.OrderStatusPendingPayment: 1}, nil
}

func (s *storefrontOrderStore) UpdateStatus(uint, string, map[string]interface{}) error {
	s.updates++
	return nil
}

func (s *storefrontOrderStore) ListRefundRecordsByOrderIDs([]uint) ([]orderdomain.OrderRefundRecord, error) {
	return []orderdomain.OrderRefundRecord{{Remark: "private-refund", Currency: "CNY"}}, nil
}

func TestStorefrontOrdersSkipSyncAndRedactChildren(t *testing.T) {
	past := time.Now().Add(-time.Hour)
	amount := money.FromDecimal(decimal.NewFromInt(10))
	sensitive := orderdomain.Order{
		ID: 1, UserID: 3, OrderNo: "refund", Status: constants.OrderStatusRefunded, PaidAt: &past,
		TotalAmount: amount, RefundedAmount: amount, GuestEmail: "private-email@example.com",
		InvoiceRequested: true, InvoiceStatus: "issued", InvoiceInfoJSON: jsonmap.JSON{"title": "private-invoice"},
		Fulfillment: &fulfillmentdomain.Fulfillment{Payload: "private-code"},
		Items: []orderdomain.OrderItem{{
			TitleJSON:                    jsonmap.JSON{"en-US": "visible-product"},
			ManualFormSchemaSnapshotJSON: jsonmap.JSON{"field": "private-schema"},
			ManualFormSubmissionJSON:     jsonmap.JSON{"value": "private-submission"},
			InstructionsJSON:             jsonmap.JSON{"en-US": "private-instructions"},
		}},
	}
	child := sensitive
	child.ID, child.OrderNo = 2, "child"
	sensitive.Children = []orderdomain.Order{child}
	store := &storefrontOrderStore{orders: []orderdomain.Order{
		sensitive,
		{ID: 3, UserID: 3, OrderNo: "stale", Status: constants.OrderStatusCompleted, PaidAt: &past, TotalAmount: amount, RefundedAmount: amount},
		{ID: 4, UserID: 3, OrderNo: "expired", Status: constants.OrderStatusPendingPayment, ExpiresAt: &past,
			Items: []orderdomain.OrderItem{{FulfillmentType: constants.FulfillmentTypeQuefaHosted}}},
	}}
	svc := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: store})
	expirations := 0
	svc.SetQuefaCancelHooks(nil, func(uint) bool { expirations++; return true })
	handler := orderwiring.New(&container.Container{OrderService: svc, OrderStore: store}).User
	handler.SetHostedRecharge(func(context.Context, string, uint) (*quefacontract.BuyerStatus, error) {
		return &quefacontract.BuyerStatus{Stage: "waiting", ProgressMessage: "private-log", AccountEmailMasked: "private-email", CanSubmitRedemption: true}, nil
	}, nil)
	router := gin.New()
	readOnly := true
	router.Use(func(c *gin.Context) {
		c.Set("user_id", uint(3))
		c.Set("storefront_session", readOnly)
	})
	orderhttp.RegisterUserReadRoutes(router, handler)
	check := func(path string, want ...string) {
		t.Helper()
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
		body := recorder.Body.String()
		if recorder.Code != http.StatusOK || (readOnly && strings.Contains(body, "private-")) {
			t.Fatalf("%s: unexpected response %s", path, body)
		}
		for _, text := range want {
			if !strings.Contains(body, text) {
				t.Fatalf("%s: missing %s in %s", path, text, body)
			}
		}
	}
	check("/orders", "visible-product", "child", "expired", "stale")
	check("/orders/stats?order_no=expired", `"pending_payment":1`)
	check("/orders/refund", "visible-product", "child", "refund_records", "issued")
	check("/orders/expired", constants.OrderStatusPendingPayment)
	check("/orders/stale", constants.OrderStatusCompleted)
	check("/orders/expired/hosted-recharge/status", "waiting", `"can_submit_redemption":false`)
	if store.updates != 0 || expirations != 0 {
		t.Fatalf("read-only status writes=%d expiration checks=%d", store.updates, expirations)
	}
	readOnly = false
	check("/orders/refund", "private-code", "private-refund", "private-submission", "private-instructions", "private-email")
	check("/orders/expired", constants.OrderStatusPendingPayment)
	check("/orders/stale", constants.OrderStatusRefunded)
	check("/orders/expired/hosted-recharge/status", "private-log", `"can_submit_redemption":true`)
	if store.updates != 1 || expirations != 1 {
		t.Fatalf("ordinary status writes=%d expiration checks=%d", store.updates, expirations)
	}
}
