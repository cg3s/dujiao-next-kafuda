package integrationtest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/app/httpserver/middleware"
	"github.com/dujiao-next/internal/authz"
	"github.com/dujiao-next/internal/i18n"
	app "github.com/dujiao-next/internal/modules/shopbot/application"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"github.com/dujiao-next/internal/modules/shopbot/infrastructure/gormstore"
	shopbothttp "github.com/dujiao-next/internal/modules/shopbot/transport/http"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const selfPath = "/api/v1/admin/telegram-staff"
const overviewPath = adminPath + "/staff"

type bindingAccess struct {
	contract.Staff
	versions map[uint]uint64
}

func (access bindingAccess) Identity(admin uint) (contract.StaffIdentity, error) {
	if v, ok := access.versions[admin]; ok {
		return contract.StaffIdentity{ID: admin, Version: v, Name: fmt.Sprintf("support-%d", admin)}, nil
	}
	return contract.StaffIdentity{}, contract.ErrDenied
}

type staffWeb struct {
	router *gin.Engine
	actor  uint
	db     *gorm.DB
	store  *gormstore.Store
	access bindingAccess
}

// Only the logged-in identity is simulated. Exercise the real role policies,
// Gin routes, application service and storage together.
func newStaffWeb(t *testing.T) *staffWeb {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	s, _, bot := setupDB(t, db)
	w := &staffWeb{db: db, store: s, router: gin.New(), access: bindingAccess{versions: map[uint]uint64{2: 11, 3: 13}}}
	svc := app.New(s, bot, unusedData{}, "local-test-secret", i18n.T)
	svc.AttachStaff(w.access)
	auth, err := authz.NewService(db)
	require.NoError(t, err)
	require.NoError(t, auth.BootstrapBuiltinRoles())
	for id, role := range map[uint]string{2: "support", 3: "support", 7: "readonly_auditor", 9: "system_admin"} {
		require.NoError(t, auth.SetAdminRoles(id, []string{role}))
	}
	group := w.router.Group("/api/v1/admin", func(c *gin.Context) { c.Set("admin_id", w.actor) }, middleware.AdminRBACMiddleware(auth))
	shopbothttp.RegisterAdminRoutes(group, shopbothttp.New(svc))
	return w
}

func (w *staffWeb) call(t *testing.T, actor uint, method, path, body string, code int) map[string]any {
	t.Helper()
	w.actor = actor
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	w.router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code)
	var result struct {
		Code int            `json:"status_code"`
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
	require.Equal(t, code, result.Code, "%s %s", method, path)
	if code == 0 {
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		require.NotContains(t, rec.Body.String(), testToken)
		for _, key := range []string{"digest", "nonce", "admin_version", "token_encrypted", "bot_token"} {
			require.NotContains(t, rec.Body.String(), `"`+key+`"`)
		}
	}
	return result.Data
}

func (w *staffWeb) enable(t *testing.T) {
	t.Helper()
	data := w.call(t, 9, "PUT", adminPath, `{"enabled":true,"bot_token":"`+testToken+`","site_url":"https://shop.example.test","staff_enabled":true,"staff_created":true,"staff_reply":true,"staff_overdue":true}`, 0)
	require.Equal(t, true, data["staff_enabled"])
}

func (w *staffWeb) link(t *testing.T, actor uint) domain.StaffLink {
	t.Helper()
	before := time.Now().UTC()
	result := w.call(t, actor, "POST", selfPath+"/link", `{"admin_id":99}`, 0)
	u, err := url.Parse(result["url"].(string))
	require.NoError(t, err)
	require.Equal(t, "https", u.Scheme)
	require.Equal(t, "t.me", u.Host)
	require.Equal(t, "/shop_test_bot", u.Path)
	code, ok := strings.CutPrefix(u.Query().Get("start"), "staff_")
	require.True(t, ok)
	require.Len(t, code, 32)
	sum := sha256.Sum256([]byte(code))
	row, err := w.store.StaffLink(actor)
	require.NoError(t, err)
	require.NotNil(t, row)
	require.Equal(t, actor, row.AdminID)
	require.Equal(t, float64(row.ID), result["id"])
	require.Equal(t, hex.EncodeToString(sum[:]), row.Digest)
	require.True(t, !row.ExpiresAt.Before(before.Add(5*time.Minute)) && !row.ExpiresAt.After(time.Now().Add(5*time.Minute)))
	return *row
}

func (w *staffWeb) nominate(t *testing.T, l domain.StaffLink) string {
	t.Helper()
	require.NoError(t, w.store.OpenLink(l.ConfigVersion, l.BotID, 4294967333, l.Digest, "private_operator", "zh-CN", time.Now().UTC()))
	data := w.call(t, l.AdminID, "GET", selfPath, "", 0)
	require.NotContains(t, data, "binding")
	pending := data["pending"].(map[string]any)
	require.NotContains(t, pending, "url")
	require.Equal(t, "4294967333", pending["telegram_id"])
	require.Equal(t, "private_operator", pending["telegram_username"])
	return fmt.Sprintf(`{"id":%d,"telegram_id":"4294967333","admin_id":99}`, l.ID)
}

func TestStaffBindingHTTPAndRoles(t *testing.T) {
	w := newStaffWeb(t)
	require.Equal(t, false, w.call(t, 2, "GET", selfPath, "", 0)["enabled"])
	w.call(t, 2, "POST", selfPath+"/link", "{}", response.CodeBadRequest)
	w.enable(t)
	require.Equal(t, false, w.call(t, 7, "GET", selfPath, "", 0)["can_bind"])
	w.call(t, 7, "POST", selfPath+"/link", "{}", response.CodeForbidden)
	w.call(t, 2, "PUT", adminPath, `{"staff_enabled":false}`, response.CodeForbidden)
	l := w.link(t, 2)
	w.call(t, 2, "POST", selfPath+"/confirm", fmt.Sprintf(`{"id":%d,"telegram_id":"0"}`, l.ID), response.CodeBadRequest)
	body := w.nominate(t, l)
	w.call(t, 3, "POST", selfPath+"/confirm", body, response.CodeBadRequest)
	w.call(t, 2, "POST", selfPath+"/confirm", strings.Replace(body, "4294967333", "4294967334", 1), response.CodeBadRequest)
	w.call(t, 2, "POST", selfPath+"/confirm", fmt.Sprintf(`{"id":%d,"telegram_id":"4294967333"}`, l.ID+1), response.CodeBadRequest)
	w.call(t, 2, "POST", selfPath+"/confirm", body, 0)
	w.call(t, 2, "POST", selfPath+"/confirm", body, response.CodeBadRequest)
	w.call(t, 2, "POST", selfPath+"/link", "{}", response.CodeBadRequest)
	w.call(t, 2, "PUT", selfPath, `{"created":false,"reply":true,"overdue":false,"admin_id":3}`, 0)
	own := w.call(t, 2, "GET", selfPath, "", 0)["binding"].(map[string]any)
	require.Equal(t, float64(2), own["admin_id"])
	require.Equal(t, true, own["reply"])
	require.Equal(t, false, own["created"])
	require.Equal(t, false, own["overdue"])
	require.NotContains(t, w.call(t, 3, "GET", selfPath, "", 0), "binding")
	revoke := fmt.Sprintf("%s/%.0f", overviewPath, own["id"])
	w.call(t, 2, "GET", overviewPath, "", response.CodeForbidden)
	w.call(t, 3, "DELETE", revoke, "", response.CodeForbidden)
	overview := w.call(t, 9, "GET", overviewPath, "", 0)
	require.Equal(t, []any{own}, overview["bindings"])
	w.call(t, 9, "DELETE", revoke, "", 0)
	require.NotContains(t, w.call(t, 2, "GET", selfPath, "", 0), "binding")
	logs := w.call(t, 9, "GET", overviewPath+"?page=1&page_size=1", "", 0)["logs"].([]any)
	require.Len(t, logs, 1)
	log := logs[0].(map[string]any)
	require.Equal(t, "revoke", log["action"])
	require.Equal(t, float64(9), log["admin_id"])
	require.Equal(t, float64(2), log["target_admin_id"])
}

func TestStaffBindingExpiryAndPrivilegeLossHTTP(t *testing.T) {
	w := newStaffWeb(t)
	w.enable(t)
	l := w.link(t, 2)
	body := w.nominate(t, l)
	require.NoError(t, w.db.Model(&domain.StaffLink{}).Where("id = ?", l.ID).Update("expires_at", time.Now().UTC().Add(-time.Minute)).Error)
	require.NotContains(t, w.call(t, 2, "GET", selfPath, "", 0), "pending")
	w.call(t, 2, "POST", selfPath+"/confirm", body, response.CodeBadRequest)

	body = w.nominate(t, w.link(t, 2))
	w.access.versions[2]++
	require.NotContains(t, w.call(t, 2, "GET", selfPath, "", 0), "pending")
	w.call(t, 2, "POST", selfPath+"/confirm", body, response.CodeBadRequest)
	w.call(t, 2, "DELETE", selfPath, "", 0)
	body = w.nominate(t, w.link(t, 2))
	w.call(t, 2, "POST", selfPath+"/confirm", body, 0)
	w.access.versions[2]++
	w.call(t, 2, "PUT", selfPath, `{"reply":false}`, response.CodeBadRequest)
	delete(w.access.versions, 2)
	w.call(t, 2, "PUT", selfPath, `{"reply":false}`, response.CodeForbidden)
	w.call(t, 9, "PUT", adminPath, `{"enabled":false,"staff_enabled":false}`, 0)
	status := w.call(t, 2, "GET", selfPath, "", 0)
	require.Equal(t, false, status["enabled"])
	require.Equal(t, false, status["can_bind"])
	require.Contains(t, status, "binding")
	w.call(t, 2, "DELETE", selfPath, "", 0)
	require.NotContains(t, w.call(t, 2, "GET", selfPath, "", 0), "binding")
}

func TestStaffBindingRejectsMissingHumanSession(t *testing.T) {
	s, _, bot := setup(t)
	svc := app.New(s, bot, unusedData{}, "local-test-secret", i18n.T)
	// Exercise the handler guard directly, including a valid machine token
	// associated with an otherwise permitted administrator.
	for _, kind := range []string{"missing", "zero", "machine"} {
		t.Run(kind, func(t *testing.T) {
			r := gin.New()
			g := r.Group("/api/v1/admin", func(c *gin.Context) {
				switch kind {
				case "zero":
					c.Set("admin_id", uint(0))
				case "machine":
					c.Set("admin_id", uint(9))
					c.Set("admin_api_token_id", uint(1))
				}
			})
			shopbothttp.RegisterAdminRoutes(g, shopbothttp.New(svc))
			for _, route := range []struct{ method, path string }{
				{"GET", selfPath}, {"PUT", selfPath}, {"DELETE", selfPath}, {"POST", selfPath + "/link"},
				{"POST", selfPath + "/confirm"}, {"GET", overviewPath}, {"DELETE", overviewPath + "/1"},
			} {
				req := httptest.NewRequest(route.method, route.path, strings.NewReader(`{"admin_id":9}`))
				rec := httptest.NewRecorder()
				r.ServeHTTP(rec, req)
				var result struct {
					Code int `json:"status_code"`
				}
				require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &result))
				require.Contains(t, []int{response.CodeUnauthorized, response.CodeForbidden}, result.Code, route.method+" "+route.path)
			}
		})
	}
}
