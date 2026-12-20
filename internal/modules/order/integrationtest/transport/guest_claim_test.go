package transport_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	fulfillment "github.com/dujiao-next/internal/modules/fulfillment/domain"
	verification "github.com/dujiao-next/internal/modules/identity/emailverification/domain"
	codestore "github.com/dujiao-next/internal/modules/identity/emailverification/infrastructure/gormstore"
	user "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	userauth "github.com/dujiao-next/internal/modules/identity/userauth/application"
	app "github.com/dujiao-next/internal/modules/order/application"
	"github.com/dujiao-next/internal/modules/order/contract"
	"github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	orderhttp "github.com/dujiao-next/internal/modules/order/transport/http"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	tickets "github.com/dujiao-next/internal/modules/ticket/infrastructure/gormstore"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/mailbrand"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

const claimMail = "guest@example.test"
const claimPassword = "test-order-secret"

func claimFixture(t *testing.T) (*gorm.DB, *orderstore.Store, *app.OrderService) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&user.User{}, &domain.Order{}, &domain.OrderItem{}, &fulfillment.Fulfillment{}))
	store := orderstore.New(db, "testing").WithGuestTicketClaim(tickets.ClaimGuestOrder)
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Second)
	require.NoError(t, db.Create(&user.User{ID: 1, Email: claimMail, EmailVerifiedAt: &at}).Error)
	require.NoError(t, db.Create(&user.User{ID: 2, Email: "other@example.test", EmailVerifiedAt: &at}).Error)
	var rootID uint
	for _, no := range []string{"G1", "G1-1", "G1-2", "G2"} {
		o := domain.Order{OrderNo: no, GuestEmail: claimMail, GuestPassword: claimPassword,
			Currency: "CNY", TotalAmount: money.FromDecimal(decimal.NewFromInt(128)),
			Status: constants.OrderStatusCompleted, PaidAt: &at, UpdatedAt: at}
		if strings.HasPrefix(no, "G1-") {
			o.ParentID = &rootID
		}
		require.NoError(t, store.Create(&o, nil))
		if no == "G1" {
			rootID = o.ID
		}
	}
	return db, store, app.NewOrderService(app.OrderServiceOptions{OrderStore: store})
}

func TestGuestClaimHTTPAndAccess(t *testing.T) {
	_, store, svc := claimFixture(t)
	const body = `{"email":"GUEST@example.test","order_password":"test-order-secret"}`
	call := func(uid uint, readOnly bool, no, data string) response.Response {
		t.Helper()
		router := gin.New()
		router.Use(func(c *gin.Context) {
			if uid > 0 {
				c.Set("user_id", uid)
			}
			c.Set("storefront_session", readOnly)
		})
		orderhttp.RegisterGuestClaimRoute(router, svc)
		req := httptest.NewRequest(http.MethodPost, "/orders/"+no+"/claim-guest", strings.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Contains(t, w.Header().Get("Cache-Control"), "no-store")
		require.NotContains(t, w.Body.String(), claimPassword)
		var out response.Response
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &out))
		return out
	}
	require.Equal(t, 401, call(0, false, "G1", body).StatusCode)
	require.Equal(t, 403, call(1, true, "G1", body).StatusCode)
	require.Equal(t, 400, call(1, false, "G1", body+"{}").StatusCode)
	require.Equal(t, 400, call(2, false, "G1", `{"user_id":1,"email":"guest@example.test","order_password":"test-order-secret"}`).StatusCode)
	require.Equal(t, 400, call(1, false, "G1-1", body).StatusCode)
	rejected := call(2, false, "G1", body)
	require.Equal(t, 400, rejected.StatusCode)
	require.Equal(t, rejected, call(1, false, "missing", body))
	require.Equal(t, rejected, call(1, false, "G1", strings.ReplaceAll(body, claimPassword, "wrong")))
	result := call(1, false, "G1", body)
	require.Equal(t, 0, result.StatusCode, result.Msg)
	require.Equal(t, map[string]any{"order_no": "G1"}, result.Data)
	require.Equal(t, rejected, call(1, false, "G1", body))
	scope := contract.TenantScope{}
	for _, no := range []string{"G1", "G1-1", "G1-2"} {
		guest, err := store.GetAnyByOrderNoAndGuestScoped(no, claimMail, claimPassword, scope)
		require.NoError(t, err)
		require.Nil(t, guest)
		o, err := store.GetAnyByOrderNoAndUserScoped(no, 1, scope)
		require.NoError(t, err)
		require.NotNil(t, o)
		require.NotNil(t, o.GuestClaimedAt)
		require.Equal(t, claimMail, o.GuestEmail)
		require.Empty(t, o.GuestPassword)
		require.Zero(t, o.PurchaseUserID())
		require.Equal(t, constants.OrderStatusCompleted, o.Status)
		require.True(t, o.PaidAt.Equal(o.UpdatedAt))
		require.Equal(t, money.FromDecimal(decimal.NewFromInt(128)).String(), o.TotalAmount.String())
	}
	remaining, err := store.GetByOrderNoAndGuestScoped("G2", claimMail, claimPassword, scope)
	require.NoError(t, err)
	require.NotNil(t, remaining)
	orders, total, err := store.ListByUserScoped(contract.ListFilter{UserID: 1, Page: 1, PageSize: 10}, scope)
	require.NoError(t, err)
	require.EqualValues(t, 1, total)
	require.Len(t, orders[0].Children, 2)
}

func TestGuestClaimValidationAndRollback(t *testing.T) {
	db, store, svc := claimFixture(t)
	main := reseller.MainTenantContext("")
	claim := func() error { return svc.ClaimGuestOrder(main, "G1", 1, claimMail, claimPassword, "") }
	require.ErrorIs(t, svc.ClaimGuestOrder(reseller.TenantContext{Unavailable: true}, "G1", 1, claimMail, claimPassword, ""), app.ErrGuestOrderNotFound)
	other := reseller.ResellerTenantContext("", 42, 3, "")
	require.ErrorIs(t, svc.ClaimGuestOrder(other, "G1", 1, claimMail, claimPassword, ""), app.ErrGuestOrderNotFound)
	member := db.Model(&user.User{}).Where("id = 1")
	require.NoError(t, member.UpdateColumn("email_verified_at", nil).Error)
	require.ErrorIs(t, claim(), app.ErrGuestOrderNotFound)
	require.NoError(t, member.UpdateColumns(map[string]any{"email_verified_at": time.Now(), "status": "disabled"}).Error)
	require.ErrorIs(t, claim(), app.ErrGuestOrderNotFound)
	require.NoError(t, member.UpdateColumn("status", constants.UserStatusActive).Error)
	for _, status := range []string{"pending_payment", "canceled", "refund_pending", "unknown"} {
		require.NoError(t, db.Model(&domain.Order{}).Where("order_no = ?", "G1").UpdateColumn("status", status).Error)
		require.ErrorIs(t, claim(), app.ErrOrderStatusInvalid)
	}
	require.NoError(t, db.Model(&domain.Order{}).Where("order_no = ?", "G1").UpdateColumn("status", "paid").Error)
	require.NoError(t, db.Model(&domain.Order{}).Where("order_no = ?", "G1-2").UpdateColumn("reseller_id", 42).Error)
	require.ErrorIs(t, claim(), app.ErrGuestOrderNotFound)
	require.NoError(t, db.Model(&domain.Order{}).Where("order_no = ?", "G1-2").UpdateColumn("reseller_id", nil).Error)
	store.WithGuestTicketClaim(func(tx *gorm.DB, id, userID uint) error {
		var parent domain.Order
		require.NoError(t, tx.First(&parent, id).Error)
		require.Equal(t, userID, parent.UserID)
		return errors.New("ticket transfer failed")
	})
	require.ErrorIs(t, claim(), app.ErrOrderUpdateFailed)
	guest, err := store.GetByOrderNoAndGuestScoped("G1", claimMail, claimPassword, contract.TenantScope{})
	require.NoError(t, err)
	require.NotNil(t, guest)
	require.Len(t, guest.Children, 2)
	for _, child := range guest.Children {
		require.Zero(t, child.UserID)
		require.Nil(t, child.GuestClaimedAt)
		require.Equal(t, guest.GuestPassword, child.GuestPassword)
	}
	require.NoError(t, db.Model(&domain.Order{}).Where("order_no = ?", "G2").UpdateColumn("reseller_id", 42).Error)
	require.ErrorIs(t, svc.ClaimGuestOrder(main, "G2", 1, claimMail, claimPassword, ""), app.ErrGuestOrderNotFound)
	require.NoError(t, svc.ClaimGuestOrder(other, "G2", 1, claimMail, claimPassword, ""))
}

type claimOutbox struct {
	email string
	code  string
}

func (m *claimOutbox) SendVerifyCode(email, code, purpose, locale string, brand mailbrand.Brand) error {
	m.email, m.code = email, code
	return nil
}

func TestGuestClaimCrossEmailChallenge(t *testing.T) {
	db, store, _ := claimFixture(t)
	require.NoError(t, db.AutoMigrate(&verification.Code{}))
	main := reseller.MainTenantContext("")
	outbox := &claimOutbox{}
	users := userstore.New(db)
	auth := userauth.NewService(&config.Config{}, users, nil, codestore.New(db), nil, outbox, nil)
	svc := app.NewOrderService(app.OrderServiceOptions{OrderStore: store, UserStore: users, GuestClaimCodes: auth})
	send := func(no, password string) (int, error) {
		return svc.SendGuestClaimCode(t.Context(), main, no, 2, claimMail, password, "zh-CN")
	}
	_, err := send("G1", "wrong")
	require.ErrorIs(t, err, app.ErrGuestOrderNotFound)
	require.Empty(t, outbox.email)
	require.ErrorIs(t, svc.ClaimGuestOrder(main, "G1", 2, claimMail, claimPassword, ""), app.ErrGuestOrderNotFound)
	delay, err := send("G1", claimPassword)
	require.NoError(t, err)
	require.Equal(t, 60, delay)
	require.Equal(t, claimMail, outbox.email)
	require.Len(t, outbox.code, 6)
	_, err = send("G1", claimPassword)
	require.ErrorIs(t, err, app.ErrGuestClaimCodeFrequent)
	var original domain.Order
	require.NoError(t, db.Where("order_no = ?", "G1").First(&original).Error)
	require.Error(t, auth.VerifyGuestOrderCode(claimMail, original.ID, 3, outbox.code))
	require.ErrorIs(t, svc.ClaimGuestOrder(main, "G2", 2, claimMail, claimPassword, outbox.code), app.ErrGuestClaimCodeInvalid)
	require.ErrorIs(t, svc.ClaimGuestOrder(main, "G1", 2, claimMail, claimPassword, "invalid"), app.ErrGuestClaimCodeInvalid)
	require.NoError(t, svc.ClaimGuestOrder(main, "G1", 2, claimMail, claimPassword, outbox.code))
	require.Error(t, auth.VerifyGuestOrderCode(claimMail, original.ID, 2, outbox.code), "single use")
	o, err := store.GetByOrderNoAndUserScoped("G1", 2, contract.TenantScope{})
	require.NoError(t, err)
	require.NotNil(t, o)
	require.Equal(t, claimMail, o.GuestEmail)
	require.EqualValues(t, 2, o.Children[0].UserID)
	_, err = send("G2", claimPassword)
	require.NoError(t, err)
	require.NoError(t, db.Model(&verification.Code{}).Where("verified_at IS NULL").UpdateColumn("expires_at", time.Now().Add(-time.Minute)).Error)
	require.ErrorIs(t, svc.ClaimGuestOrder(main, "G2", 2, claimMail, claimPassword, outbox.code), app.ErrGuestClaimCodeInvalid)
}

func TestVerifiedGuestOrderBatch(t *testing.T) {
	_, store, svc := claimFixture(t)
	main := reseller.MainTenantContext("")
	at := time.Now().UTC()
	resellerID := uint(42)
	for _, order := range []domain.Order{
		{OrderNo: "pending", Status: constants.OrderStatusPendingPayment},
		{OrderNo: "refund", Status: constants.OrderStatusRefundPending, PaidAt: &at},
		{OrderNo: "other", Status: constants.OrderStatusPaid, PaidAt: &at, ResellerID: &resellerID},
		{OrderNo: "elsewhere", GuestEmail: "elsewhere@example.test", Status: constants.OrderStatusPaid, PaidAt: &at},
		{OrderNo: "paid", Status: constants.OrderStatusPaid, PaidAt: &at},
	} {
		if order.GuestEmail == "" {
			order.GuestEmail = claimMail
		}
		order.GuestPassword = "a different guest password"
		require.NoError(t, store.Create(&order, nil))
	}
	n, err := svc.ClaimVerifiedGuestOrders(main, 2, claimMail)
	require.NoError(t, err)
	require.Zero(t, n)
	n, err = svc.ClaimVerifiedGuestOrders(main, 1, strings.ToUpper(claimMail))
	require.NoError(t, err)
	require.Equal(t, 3, n)
	n, err = svc.ClaimVerifiedGuestOrders(main, 1, claimMail)
	require.NoError(t, err)
	require.Zero(t, n)
	for _, no := range []string{"G1", "G1-1", "G1-2", "G2", "paid", "pending", "refund", "other", "elsewhere"} {
		o, err := store.GetAnyByOrderNo(no)
		require.NoError(t, err)
		require.NotNil(t, o)
		if strings.HasPrefix(no, "G") || no == "paid" {
			require.EqualValues(t, 1, o.UserID)
			require.NotNil(t, o.GuestClaimedAt)
			require.Empty(t, o.GuestPassword)
		} else {
			require.Zero(t, o.UserID)
			require.Nil(t, o.GuestClaimedAt)
			require.NotEmpty(t, o.GuestPassword)
		}
	}
}

func TestGuestClaimOnce(t *testing.T) {
	_, _, svc := claimFixture(t)
	done := make(chan error, 2)
	for range 2 {
		go func() {
			done <- svc.ClaimGuestOrder(reseller.MainTenantContext(""), "G1", 1, claimMail, claimPassword, "")
		}()
	}
	first, second := <-done, <-done
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, second, app.ErrGuestOrderNotFound)
}
