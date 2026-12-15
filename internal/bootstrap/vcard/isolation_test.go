package vcardwiring

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	transport "github.com/dujiao-next/internal/modules/vcard/transport/http"
	"github.com/gin-gonic/gin"
)

// Exercise the real composition root, not just the fake-based unit of work.
// The site wallet starts with ¥500. It must never receive any journal entries.
func TestMountedSimulationNeverTouchesSiteWallet(t *testing.T) {
	_, _, db := setup(t)
	m := New(db)
	router := gin.New()
	uid := uint(1)
	user := router.Group("", func(ctx *gin.Context) { ctx.Set("user_id", uid) })
	admin := router.Group("/admin", func(ctx *gin.Context) { ctx.Set("admin_id", uint(7)) })
	transport.RegisterAdminRoutes(admin, m.Handler)
	transport.RegisterUserRoutes(user, m.Handler, func(ctx *gin.Context) { ctx.Next() })
	request := func(method, path, body string) string {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		router.ServeHTTP(w, r)
		var result struct {
			Code int             `json:"status_code"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Code != 0 || w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected response %s %s", path, w.Body.String())
		}
		return string(result.Data)
	}
	if request("GET", "/vcards/visibility", "") != `{"visible":false}` {
		t.Fatal("not off by default")
	}
	request("PUT", "/admin/vcards/settings", `{"enabled":true,"members":"1","topup_bps":300,"transfer_bps":200,"version":0}`)
	uid = 2
	if request("GET", "/vcards/visibility", "") != `{"visible":false}` {
		t.Fatal("visible outside pilot")
	}
	uid = 1
	request("POST", "/vcards/apply", `{"agreement":"v1","purpose":"ai","version":0,"settings_version":1}`)
	request("POST", "/admin/vcards/accounts/1/approve", `{"version":1,"quota":1}`)
	request("POST", "/vcards/open", `{"code":"DEMO_USD","amount":2000,"expected":15500,"version":1,"account_version":2}`)
	state := request("GET", "/vcards", "")
	if !strings.Contains(state, `"wallet":24500`) || !strings.Contains(state, `"simulation":true`) || strings.Contains(state, "remote_id") {
		t.Fatal(state)
	}
	request("PUT", "/admin/vcards/settings", `{"enabled":false,"version":1,"topup_bps":300,"transfer_bps":200}`)
	if request("GET", "/vcards/visibility", "") != `{"visible":true}` {
		t.Fatal("servicing hidden")
	}
	balance(t, db, 500, 0)
}
