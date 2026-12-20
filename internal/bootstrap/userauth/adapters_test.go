package userauthwiring

import (
	"context"
	"fmt"
	userauthgormstore "github.com/dujiao-next/internal/modules/identity/userauth/infrastructure/gormstore"
	"testing"
	"time"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	emailverificationdomain "github.com/dujiao-next/internal/modules/identity/emailverification/domain"
	emailverificationstore "github.com/dujiao-next/internal/modules/identity/emailverification/infrastructure/gormstore"
	externalidentitydomain "github.com/dujiao-next/internal/modules/identity/externalidentity/domain"
	externalidentitystore "github.com/dujiao-next/internal/modules/identity/externalidentity/infrastructure/gormstore"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	userauthapp "github.com/dujiao-next/internal/modules/identity/userauth/application"
	orderapp "github.com/dujiao-next/internal/modules/order/application"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	ticketstore "github.com/dujiao-next/internal/modules/ticket/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/mailbrand"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type noopVerifySender struct{}

func (noopVerifySender) SendVerifyCode(_, _, _, _ string, _ mailbrand.Brand) error { return nil }

func newLoginAdapter(t *testing.T) (userLoginTransportAdapter, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:userauth_wiring_%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite failed: %v", err)
	}
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	if err := db.AutoMigrate(&userdomain.User{}, &externalidentitydomain.Identity{}, &emailverificationdomain.Code{}, &settingsstore.SettingRecord{}); err != nil {
		t.Fatalf("auto migrate failed: %v", err)
	}
	cfg := &config.Config{
		App:     config.AppConfig{SecretKey: "test-app-secret-wiring"},
		UserJWT: config.JWTConfig{SecretKey: "user-jwt-wiring-secret", ExpireHours: 24},
	}
	settings := settingsapp.NewService(settingsstore.New(db))
	auth := userauthapp.NewService(cfg, userstore.New(db), externalidentitystore.New(db), emailverificationstore.New(db), settings, noopVerifySender{}, nil)
	auth.SetAuthUnitOfWork(userauthgormstore.New(db))
	return userLoginTransportAdapter{auth: auth, settings: settings}, db
}

// 在分销站注册/登录拿到的凭证必须带上该站点标识，否则中间件会把分销站用户全部拒之门外。
func TestLoginAdapterBindsTokenToRequestReseller(t *testing.T) {
	adapter, _ := newLoginAdapter(t)
	ctx := resellercontract.WithTenantContext(context.Background(), resellercontract.ResellerTenantContext("shop.example.test", 7, 70, "shop.example.test"))

	assertRID := func(name, token string) {
		t.Helper()
		claims, err := adapter.auth.ParseUserJWT(token)
		if err != nil || claims.ResellerID != 7 {
			t.Fatalf("%s token must carry rid=7, got claims=%+v err=%v", name, claims, err)
		}
	}
	_, token, _, err := adapter.Register(ctx, "wiring@example.com", "Secret123", "", "", true, false)
	if err != nil {
		t.Fatalf("register failed: %v", err)
	}
	assertRID("register", token)

	result, err := adapter.LoginStep1(ctx, "wiring@example.com", "Secret123", false)
	if err != nil || result == nil {
		t.Fatalf("login failed: %v", err)
	}
	assertRID("login", result.Token)
}

type guestClaimRecorder struct {
	calls  int
	tenant resellercontract.TenantContext
	userID uint
	email  string
}

func (r *guestClaimRecorder) ClaimVerifiedGuestOrders(tenant resellercontract.TenantContext, userID uint, email string) (int, error) {
	r.calls++
	r.tenant, r.userID, r.email = tenant, userID, email
	return 0, fmt.Errorf("claim unavailable")
}

func TestGuestOrdersClaimOnlyAfterFirstVerifiedEmail(t *testing.T) {
	login, db := newLoginAdapter(t)
	claims := &guestClaimRecorder{}
	login.auth.SetVerifiedGuestOrderClaimer(claims)
	tenant := resellercontract.ResellerTenantContext("shop.example.test", 7, 70, "shop.example.test")
	ctx := resellercontract.WithTenantContext(t.Context(), tenant)
	seed := func(email, purpose, code string) {
		t.Helper()
		now := time.Now()
		require.NoError(t, db.Create(&emailverificationdomain.Code{
			Email: email, Purpose: purpose, Code: code, ExpiresAt: now.Add(time.Minute), SentAt: now,
		}).Error)
	}
	// This site option sets EmailVerifiedAt without proof of ownership.
	u, _, _, err := login.Register(ctx, "unverified@example.com", "Secret123", "123456", "", true, false)
	require.NoError(t, err)
	require.NotNil(t, u.EmailVerifiedAt)
	require.Zero(t, claims.calls)
	for i, missing := range []context.Context{
		t.Context(),
		resellercontract.WithTenantContext(t.Context(), resellercontract.UnavailableTenantContext("disabled.example.test", "disabled")),
	} {
		email := fmt.Sprintf("skip-%d@example.com", i)
		seed(email, constants.VerifyPurposeRegister, "123456")
		_, _, _, err = login.Register(missing, email, "Secret123", "123456", "", true, true)
		require.NoError(t, err)
		require.Zero(t, claims.calls)
	}
	seed("buyer@example.com", constants.VerifyPurposeRegister, "123456")
	_, _, _, err = login.Register(ctx, "buyer@example.com", "Secret123", "111111", "", true, true)
	require.Error(t, err)
	require.Zero(t, claims.calls)
	owner, token, _, err := login.Register(ctx, "BUYER@example.com", "Secret123", "123456", "", true, true)
	require.NoError(t, err)
	require.NotEmpty(t, token)
	require.Equal(t, guestClaimRecorder{1, tenant, owner.ID, "buyer@example.com"}, *claims)
	_, err = login.LoginStep1(ctx, owner.Email, "Secret123", false)
	require.NoError(t, err)
	require.Equal(t, 1, claims.calls)

	main := resellercontract.MainTenantContext("main.example.test")
	ctx = resellercontract.WithTenantContext(t.Context(), main)
	emails := userEmailTransportAdapter{service: login.auth}
	placeholder := userdomain.User{Email: "telegram_123@login.local", PasswordSetupRequired: true}
	require.NoError(t, db.Create(&placeholder).Error)
	seed("bound@example.com", constants.VerifyPurposeChangeEmailNew, "234567")
	_, err = emails.ChangeEmail(ctx, placeholder.ID, "bound@example.com", "", "000000")
	require.Error(t, err)
	require.Equal(t, 1, claims.calls)
	_, err = emails.ChangeEmail(ctx, placeholder.ID, "bound@example.com", "", "234567")
	require.NoError(t, err)
	require.Equal(t, guestClaimRecorder{2, main, placeholder.ID, "bound@example.com"}, *claims)
	seed("bound@example.com", constants.VerifyPurposeChangeEmailOld, "345678")
	seed("other@example.com", constants.VerifyPurposeChangeEmailNew, "456789")
	_, err = emails.ChangeEmail(ctx, placeholder.ID, "other@example.com", "345678", "456789")
	require.NoError(t, err)
	require.Equal(t, 2, claims.calls)
}

func TestVerifiedRegistrationClaimsAllMatchingOrdersInCurrentSite(t *testing.T) {
	login, db := newLoginAdapter(t)
	require.NoError(t, db.AutoMigrate(&orderdomain.Order{}))
	orders := orderstore.New(db, "guest-test-key").WithGuestTicketClaim(ticketstore.ClaimGuestOrder)
	login.auth.SetVerifiedGuestOrderClaimer(orderapp.NewOrderService(orderapp.OrderServiceOptions{OrderStore: orders}))
	now := time.Now().UTC()
	otherSite := uint(7)
	const email = "verified@example.com"
	for i, site := range []*uint{nil, nil, &otherSite} {
		require.NoError(t, orders.Create(&orderdomain.Order{
			OrderNo: fmt.Sprintf("test-%d", i), UserID: 0, ResellerID: site, GuestEmail: email,
			GuestPassword: "test-password", Status: constants.OrderStatusCompleted, PaidAt: &now,
		}, nil))
	}
	require.NoError(t, db.Create(&emailverificationdomain.Code{
		Email: email, Purpose: constants.VerifyPurposeRegister, Code: "123456", SentAt: now, ExpiresAt: now.Add(time.Minute),
	}).Error)
	ctx := resellercontract.WithTenantContext(t.Context(), resellercontract.MainTenantContext("main.example.test"))
	owner, _, _, err := login.Register(ctx, email, "Secret123", "123456", "", true, true)
	require.NoError(t, err)
	var rows []orderdomain.Order
	require.NoError(t, db.Order("id").Find(&rows).Error)
	require.Len(t, rows, 3)
	for _, o := range rows[:2] {
		require.Equal(t, owner.ID, o.UserID)
		require.NotNil(t, o.GuestClaimedAt)
		require.Empty(t, o.GuestPassword)
	}
	require.Zero(t, rows[2].UserID)
	require.Nil(t, rows[2].GuestClaimedAt)
	require.NotEmpty(t, rows[2].GuestPassword)
}
