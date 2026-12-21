package transport_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/container"
	orderwiring "github.com/dujiao-next/internal/bootstrap/order"
	quefawiring "github.com/dujiao-next/internal/bootstrap/quefa"
	"github.com/dujiao-next/internal/constants"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	quefaapp "github.com/dujiao-next/internal/modules/quefa/application"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	quefadomain "github.com/dujiao-next/internal/modules/quefa/domain"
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

func (s *storefrontOrderStore) GetByOrderNoAndGuestScoped(no, email, password string, scope ordercontract.TenantScope) (*orderdomain.Order, error) {
	if email != "guest@example.com" || password != "test" {
		return nil, nil
	}
	return s.GetByOrderNoAndUserScoped(no, 0, scope)
}

type storefrontHostedStore struct {
	quefacontract.Store
	deadline time.Time
	reads    int
}

func (s *storefrontHostedStore) GetOrderByParentOrderID(_ context.Context, id uint) (*quefadomain.Order, error) {
	s.reads++
	key := "private-id"
	return &quefadomain.Order{ParentOrderID: id, CollectionMode: quefadomain.CollectionModePlatformCollect,
		UpstreamOrderID: &key, PayURL: "private-url", PayExpiresAt: &s.deadline, Stage: quefadomain.StageWaitingPayment}, nil
}

type storefrontReviewStore struct{ paymentcontract.Store }

func (storefrontReviewStore) HasPendingPaymentReview(id uint) (bool, error) { return id == 5, nil }

func TestStorefrontHostedPaymentWindow(t *testing.T) {
	shopEnd := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	remote := &storefrontHostedStore{deadline: shopEnd.Add(-time.Minute)}
	hosted := []orderdomain.OrderItem{{FulfillmentType: constants.FulfillmentTypeQuefaHosted}}
	store := &storefrontOrderStore{orders: []orderdomain.Order{
		{ID: 1, OrderNo: "member", UserID: 3, Status: constants.OrderStatusPendingPayment, ExpiresAt: &shopEnd, Children: []orderdomain.Order{{Items: hosted}}},
		{ID: 2, OrderNo: "guest", Status: constants.OrderStatusPendingPayment, ExpiresAt: &shopEnd, Items: hosted},
		{ID: 3, OrderNo: "other", UserID: 3, Status: constants.OrderStatusPendingPayment, Items: []orderdomain.OrderItem{{FulfillmentType: constants.FulfillmentTypeManual}}},
		{ID: 4, OrderNo: "paid", UserID: 3, Status: constants.OrderStatusPaid, Items: hosted},
		{ID: 5, OrderNo: "review", UserID: 3, Status: constants.OrderStatusPendingPayment, Items: hosted},
		{ID: 6, OrderNo: "verifying", UserID: 3, Status: constants.OrderStatusPendingPayment, GroupBuy: true, Items: hosted},
	}}
	orders := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: store})
	handlers := orderwiring.New(&container.Container{
		OrderService: orders, OrderStore: store, PaymentStore: storefrontReviewStore{},
		Quefa: &quefawiring.Module{Store: remote, Orders: quefaapp.NewOrderService(remote, nil)},
	})
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", uint(3)) })
	orderhttp.RegisterUserReadRoutes(router, handlers.User)
	orderhttp.RegisterGuestReadRoutes(router.Group("/guest"), handlers.Guest)
	for _, path := range []string{"/orders/member", "/guest/orders/guest", "/orders/other", "/orders/paid", "/orders/review", "/orders/verifying"} {
		request := httptest.NewRequest(http.MethodGet, path, nil)
		if path == "/guest/orders/guest" {
			request.Header.Set("Authorization", "Guest "+base64.RawURLEncoding.EncodeToString([]byte("guest@example.com\ntest")))
		}
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		body := recorder.Body.String()
		wait := path == "/orders/member" || path == "/guest/orders/guest"
		if recorder.Code != http.StatusOK || !strings.Contains(body, `"order_no"`) || strings.Contains(body, "private-") ||
			strings.Contains(body, `"payment_awaiting_closure":true`) != wait ||
			strings.Contains(body, `"payment_deadline":"`+remote.deadline.Format(time.RFC3339)+`"`) != wait ||
			(wait && !strings.Contains(body, `"expires_at":"`+shopEnd.Format(time.RFC3339)+`"`)) ||
			(path == "/orders/review" && !strings.Contains(body, `"payment_review_pending":true`)) {
			t.Fatalf("unexpected order detail for %s: %s", path, body)
		}
	}
	if remote.reads != 2 || store.updates != 0 {
		t.Fatalf("hosted reads=%d updates=%d", remote.reads, store.updates)
	}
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
