package transport_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/container"
	groupbuywiring "github.com/dujiao-next/internal/bootstrap/groupbuy"
	orderwiring "github.com/dujiao-next/internal/bootstrap/order"
	quefawiring "github.com/dujiao-next/internal/bootstrap/quefa"
	"github.com/dujiao-next/internal/constants"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	groupbuydomain "github.com/dujiao-next/internal/modules/groupbuy/domain"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	ordergormstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	paymentcontract "github.com/dujiao-next/internal/modules/payment/contract"
	quefaapp "github.com/dujiao-next/internal/modules/quefa/application"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	quefadomain "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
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

func (s *storefrontOrderStore) ListAdmin(ordercontract.ListFilter) ([]orderdomain.Order, int64, error) {
	return append([]orderdomain.Order(nil), s.orders...), int64(len(s.orders)), nil
}

type storefrontUserStore struct{ usercontract.Store }

func (storefrontUserStore) ListByIDs([]uint) ([]userdomain.User, error) {
	return []userdomain.User{{ID: 3, Email: "buyer@example.com", DisplayName: "Buyer"}}, nil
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

func TestOrderListsReturnGroupBuyRoles(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err == nil && sqlDB != nil {
		sqlDB.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	models := append(groupbuydomain.Models(), &orderdomain.Order{}, &orderdomain.OrderItem{}, &orderdomain.OrderRefundRecord{}, &fulfillmentdomain.Fulfillment{})
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("AutoMigrate: %v", err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	seedOrders := []orderdomain.Order{
		{ID: 101, UserID: 3, OrderNo: "ORD-LEADER", Status: constants.OrderStatusCompleted, Currency: "CNY", PaidAt: &now},
		{ID: 102, UserID: 3, OrderNo: "ORD-MEMBER", Status: constants.OrderStatusCompleted, Currency: "CNY", PaidAt: &now, GroupBuy: true},
		{ID: 103, UserID: 3, OrderNo: "ORD-MEMBER-FALLBACK", Status: constants.OrderStatusPaid, Currency: "CNY", PaidAt: &now, GroupBuy: true},
		{ID: 104, UserID: 3, OrderNo: "ORD-NORMAL", Status: constants.OrderStatusCompleted, Currency: "CNY", PaidAt: &now},
	}
	for i := range seedOrders {
		if err := db.Create(&seedOrders[i]).Error; err != nil {
			t.Fatalf("insert order %s: %v", seedOrders[i].OrderNo, err)
		}
	}
	if err := db.Create(&groupbuydomain.Member{GroupID: "g-1", UserID: 3, OrderID: 101, OrderNo: "ORD-LEADER", Role: "leader", Status: "delivered"}).Error; err != nil {
		t.Fatalf("insert leader: %v", err)
	}
	if err := db.Create(&groupbuydomain.Member{GroupID: "g-1", UserID: 3, OrderID: 102, OrderNo: "ORD-MEMBER", Role: "member", Status: "delivered"}).Error; err != nil {
		t.Fatalf("insert member: %v", err)
	}

	realOrderStore := ordergormstore.New(db, "test-secret")
	svc := orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: realOrderStore})
	gb := groupbuywiring.New(db, "test-secret", nil, nil)
	handlers := orderwiring.New(&container.Container{
		OrderService: svc,
		OrderStore:   realOrderStore,
		UserStore:    storefrontUserStore{},
		GroupBuy:     gb,
	})

	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", uint(3)) })
	orderhttp.RegisterUserReadRoutes(router, handlers.User)
	router.GET("/admin/orders", handlers.Admin.AdminListOrders)

	for _, path := range []string{"/orders", "/admin/orders"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		var payload struct {
			Data []struct {
				OrderNo      string `json:"order_no"`
				GroupBuyRole string `json:"group_buy_role"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("%s decode: %v body=%s", path, err, rec.Body.String())
		}
		got := make(map[string]string, len(payload.Data))
		for _, row := range payload.Data {
			got[row.OrderNo] = row.GroupBuyRole
		}
		if got["ORD-LEADER"] != "leader" || got["ORD-MEMBER"] != "member" || got["ORD-MEMBER-FALLBACK"] != "member" || got["ORD-NORMAL"] != "" {
			t.Fatalf("%s unexpected roles: %+v raw=%s", path, got, rec.Body.String())
		}
	}

	// Verify user order detail also returns leader/member role.
	for orderNo, wantRole := range map[string]string{
		"ORD-LEADER":          "leader",
		"ORD-MEMBER":          "member",
		"ORD-MEMBER-FALLBACK": "member",
		"ORD-NORMAL":          "",
	} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/orders/"+orderNo, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("/orders/%s status=%d body=%s", orderNo, rec.Code, rec.Body.String())
		}
		var payload struct {
			Data struct {
				GroupBuyRole string `json:"group_buy_role"`
			} `json:"data"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatalf("/orders/%s decode: %v", orderNo, err)
		}
		if payload.Data.GroupBuyRole != wantRole {
			t.Fatalf("/orders/%s group_buy_role=%q want %q", orderNo, payload.Data.GroupBuyRole, wantRole)
		}
	}
}
