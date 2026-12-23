package memberview_test

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/httpserver/middleware"
	"github.com/dujiao-next/internal/authz"
	"github.com/dujiao-next/internal/bootstrap/memberview"
	auditapp "github.com/dujiao-next/internal/modules/auditlog/application"
	audit "github.com/dujiao-next/internal/modules/auditlog/domain"
	auditstore "github.com/dujiao-next/internal/modules/auditlog/infrastructure/gormstore"
	admin "github.com/dujiao-next/internal/modules/identity/admin/domain"
	adminstore "github.com/dujiao-next/internal/modules/identity/admin/infrastructure/gormstore"
	adminauth "github.com/dujiao-next/internal/modules/identity/adminauth/application"
	"github.com/dujiao-next/internal/modules/identity/memberview/domain"
	user "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	userauth "github.com/dujiao-next/internal/modules/identity/userauth/application"
	profiles "github.com/dujiao-next/internal/modules/identity/userauth/transport/http"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type noProfileWrites struct{ profiles.UserProfileService }

func TestStorefrontSession(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&domain.Session{}, &admin.Admin{}, &user.User{}, &audit.AuthzAuditLog{}))
	roles, err := authz.NewService(db)
	require.NoError(t, err)
	require.NoError(t, roles.BootstrapBuiltinRoles())
	require.NoError(t, roles.GrantRolePolicy("only_profiles", "/admin/users/:id", "GET"))
	require.NoError(t, roles.SetAdminRoles(8, []string{"only_profiles"}))
	require.NoError(t, db.Create(&admin.Admin{ID: 8, Username: "operator", TokenVersion: 7}).Error)
	require.NoError(t, db.Create(&user.User{ID: 23, Email: "member@example.test", PasswordHash: "hidden-credential", Status: "active", TokenVersion: 3}).Error)
	admins, users := adminstore.New(db), userstore.New(db)
	h := memberview.New(db, admins, users, roles, auditapp.NewAuthzService(auditstore.NewAuthzStore(db)))
	now := time.Now().UTC().Truncate(time.Second)
	h.Service.Now = func() time.Time { return now }
	r := gin.New()
	api := r.Group("/api/v1")
	const start = "/admin/users/23/storefront-session"
	const end = "/storefront-session"
	const adminKey = "storefront-test-admin"
	const memberKey = "storefront-test-member"
	api.POST("/admin/users/:id/storefront-session", middleware.JWTAuthMiddleware(adminKey, admins), middleware.AdminRBACMiddleware(roles), h.Start)
	api.POST("/machine", func(c *gin.Context) {
		c.Set("admin_id", uint(8))
		c.Set("admin_api_token_id", uint(1))
		c.Params = gin.Params{{Key: "id", Value: "23"}}
		h.Start(c)
	})
	member := api.Group("", func(c *gin.Context) {
		if c.Query("tenant") == "reseller" {
			ctx := reseller.WithTenantContext(c.Request.Context(), reseller.ResellerTenantContext("other.test", 1, 2, ""))
			c.Request = c.Request.WithContext(ctx)
		}
	}, middleware.UserJWTAuthMiddleware(memberKey, users, h.Authenticate))
	member.DELETE(end, h.End)
	member.GET("/me", profiles.NewUserProfileHandler(noProfileWrites{}, users).GetCurrentUser)
	check := func(c *gin.Context) {
		c.JSON(200, gin.H{"member": c.GetUint("user_id"), "view": c.GetBool("storefront_session")})
	}
	member.GET("/orders/:order_no", check)
	member.GET("/orders/:order_no/self-refund", check)
	member.POST("/orders/:order_no/self-refund", check)
	member.GET("/group-buys/eligibility", check)
	member.GET("/me/login-logs", check)
	member.GET("/me/2fa/status", check)
	member.POST("/me/2fa/setup", check)
	member.GET("/me/telegram", check)
	member.GET("/me/telegram/oidc/start", check)
	member.GET("/me/google", check)
	member.GET("/api-credential", check)
	member.POST("/api-credential/regenerate", check)
	member.GET("/affiliate/withdraws", check)
	member.POST("/affiliate/withdraws", check)
	member.GET("/wallet/payment-channels", check)
	member.POST("/wallet/recharge", check)
	member.GET("/tickets/:ticket_no", check)
	member.GET("/tickets/:ticket_no/messages", check)
	member.POST("/tickets/:ticket_no/read", check)
	member.GET("/ticket-sources", check)
	member.GET("/vcards", check)
	member.POST("/vcards/apply", check)
	member.GET("/points", check)
	member.GET("/points/ledger", check)
	member.GET("/points/redemptions", check)
	member.GET("/points/redemptions/:id/reveal", check)
	member.POST("/points/checkin", check)
	member.POST("/points/campaigns/:id/redeem", check)
	member.POST("/points/redemptions/:id/reveal", check)
	member.GET("/orders/:order_no/fulfillment/download", check)
	member.GET("/future-private-route", check)
	member.POST("/orders", check)
	member.PUT("/me", check)
	member.DELETE("/cart", check)
	request := func(method, path, token string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1"+path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	sign := func(key string, claims jwt.Claims) string {
		t.Helper()
		value, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
		require.NoError(t, err)
		return value
	}
	times := jwt.RegisteredClaims{IssuedAt: jwt.NewNumericDate(now.Add(-time.Minute)), ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour))}
	adminToken := sign(adminKey, &adminauth.JWTClaims{AdminID: 8, Username: "operator", TokenVersion: 7, RegisteredClaims: times})
	userToken := sign(memberKey, &userauth.UserJWTClaims{UserID: 23, Email: "member@example.test", TokenVersion: 3, RegisteredClaims: times})
	require.NotContains(t, request("POST", start, adminToken).Body.String(), "mv1_")
	require.NoError(t, roles.SetAdminRoles(8, []string{"support"}))
	require.NotContains(t, request("POST", start, userToken).Body.String(), "mv1_")
	require.Equal(t, 403, request("POST", "/machine", "").Code)
	issue := func() string {
		t.Helper()
		rec := request("POST", start, adminToken)
		require.Equal(t, 200, rec.Code, rec.Body.String())
		require.Contains(t, rec.Header().Get("Cache-Control"), "no-store")
		var reply struct {
			Data struct {
				Token   string
				UserID  uint `json:"user_id"`
				Seconds int  `json:"expires_in"`
			}
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &reply))
		require.Equal(t, uint(23), reply.Data.UserID)
		require.Equal(t, 600, reply.Data.Seconds)
		require.Contains(t, reply.Data.Token, "mv1_")
		return reply.Data.Token
	}
	token := issue()
	var stored domain.Session
	require.NoError(t, db.First(&stored).Error)
	require.Len(t, stored.Digest, 64)
	require.NotContains(t, stored.Digest, token)
	profile := request("GET", "/me?user_id=7", token)
	require.Contains(t, profile.Body.String(), "member@example.test")
	require.NotContains(t, profile.Body.String(), "hidden-credential")
	require.Contains(t, profile.Header().Get("Cache-Control"), "no-store")
	for _, path := range []string{
		"/group-buys/eligibility", "/orders/abc", "/orders/abc/self-refund",
		"/me/login-logs", "/me/2fa/status", "/me/telegram", "/me/google",
		"/api-credential", "/affiliate/withdraws", "/wallet/payment-channels?amount=10",
		"/tickets/TK1", "/tickets/TK1/messages", "/ticket-sources", "/vcards",
		"/points", "/points/ledger?user_id=7", "/points/redemptions",
	} {
		require.JSONEq(t, `{"member":23,"view":true}`, request("GET", path, token).Body.String())
	}
	for _, path := range []string{"/points/checkin", "/points/campaigns/1/redeem", "/points/redemptions/1/reveal"} {
		require.Equal(t, 403, request("POST", path, token).Code, path)
	}
	require.Equal(t, 403, request("GET", "/points/redemptions/1/reveal", token).Code)
	require.Equal(t, 403, request("GET", "/points?tenant=reseller", token).Code)
	for _, pair := range [][2]string{
		{"POST", "/orders"}, {"POST", "/orders/abc/self-refund"},
		{"PUT", "/me"}, {"DELETE", "/cart"},
		{"POST", "/me/2fa/setup"}, {"GET", "/me/telegram/oidc/start"},
		{"POST", "/api-credential/regenerate"}, {"POST", "/affiliate/withdraws"},
		{"POST", "/wallet/recharge"}, {"POST", "/tickets/TK1/read"},
		{"POST", "/vcards/apply"},
		{"GET", "/orders/abc/fulfillment/download"}, {"GET", "/future-private-route"}, {"GET", "/me?tenant=reseller"},
	} {
		require.Equal(t, 403, request(pair[0], pair[1], token).Code, pair)
	}
	require.JSONEq(t, `{"member":23,"view":false}`, request("POST", "/orders", userToken).Body.String())
	require.Equal(t, 403, request("DELETE", end, userToken).Code)
	require.Equal(t, 200, request("DELETE", end, token).Code)
	require.Equal(t, 401, request("GET", "/me", token).Code)
	require.Equal(t, 401, request("GET", "/points", token).Code)
	var logs []audit.AuthzAuditLog
	require.NoError(t, db.Order("id").Find(&logs).Error)
	require.Len(t, logs, 2)
	require.Equal(t, "storefront_session_start", logs[0].Action)
	require.Equal(t, "storefront_session_end", logs[1].Action)
	encoded, _ := json.Marshal(logs)
	require.NotContains(t, string(encoded), token)
	require.NotContains(t, string(encoded), "member@example.test")

	token = issue()
	require.NoError(t, roles.SetAdminRoles(8, nil))
	require.Equal(t, 401, request("GET", "/me", token).Code)
	require.NoError(t, roles.SetAdminRoles(8, []string{"support"}))
	require.NoError(t, db.Model(&user.User{}).Where("id=23").Update("status", "disabled").Error)
	require.Equal(t, 401, request("GET", "/me", token).Code)
	require.Equal(t, 403, request("POST", start, adminToken).Code)
	require.NoError(t, db.Model(&user.User{}).Where("id=23").Updates(map[string]any{"status": "active", "token_version": 4}).Error)
	require.Equal(t, 401, request("GET", "/me", token).Code)
	token = issue()
	now = now.Add(10 * time.Minute)
	require.Equal(t, 401, request("GET", "/me", token).Code)

	shortToken, row, err := h.Service.Start(8, 23, 7, now.Add(-time.Second), now.Add(20*time.Second), "")
	require.NoError(t, err)
	require.Equal(t, 20*time.Second, row.ExpiresAt.Sub(row.CreatedAt))
	require.NoError(t, db.Model(&admin.Admin{}).Where("id=8").Update("token_version", 8).Error)
	require.Equal(t, 401, request("GET", "/me", shortToken).Code)
	h.Service.Audit = func(*domain.Session, string, string, bool) error { return errors.New("audit failed") }
	failed, _, err := h.Service.Start(8, 23, 8, now, now.Add(time.Hour), "")
	require.Error(t, err)
	require.Empty(t, failed)
	var last domain.Session
	require.NoError(t, db.Last(&last).Error)
	require.NotNil(t, last.RevokedAt)
}
