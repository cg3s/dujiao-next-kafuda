package groupbuyhttp

import (
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type recorder struct{ calls []app.Command }

func (r *recorder) Run(c app.Command) (app.Result, error) {
	r.calls = append(r.calls, c)
	return app.Result{Body: map[string]bool{"ok": true}}, nil
}

func TestPreviewingUnsavedRulesRequiresCampaignWritePermission(t *testing.T) {
	r := &recorder{}
	write := false
	h := Handler{Service: app.Service{Store: r}, Authorize: func(_ uint, path, method string) (bool, error) {
		if strings.HasSuffix(path, "/preview") && method == "POST" {
			return true, nil
		}
		return write && (path == "/admin/group-buys/campaigns" && method == "POST" ||
			path == "/admin/group-buys/campaigns/7" && method == "PUT"), nil
	}}
	router := gin.New()
	h.Admin(router.Group("/api/v1/admin", func(c *gin.Context) { c.Set("admin_id", uint(7)) }))
	send := func(id, body string) {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/group-buys/campaigns/"+id+"/preview", strings.NewReader(body))
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
	send("7", `{"version":1}`)
	send("7", `{"version":1,"rules":{}}`)
	send("0", `{"rules":{}}`)
	require.Len(t, r.calls, 1)
	require.Nil(t, r.calls[0].Form.Preview)
	write = true
	send("7", `{"version":1,"rules":{}}`)
	send("0", `{"rules":{}}`)
	require.Len(t, r.calls, 3)
}

func TestGroupActionsDoNotTrustClientIdentity(t *testing.T) {
	r := &recorder{}
	h := Handler{Service: app.Service{Store: r}, Authorize: func(id uint, path, method string) (bool, error) {
		return id == 7 && path == "/admin/group-buys/groups" && method == "GET", nil
	}}
	router := gin.New()
	v1 := router.Group("/api/v1")
	admin := v1.Group("/admin", func(c *gin.Context) { c.Set("admin_id", uint(7)) })
	h.Admin(admin)
	h.Storefront(v1.Group("/public"), v1.Group("", func(c *gin.Context) { c.Set("user_id", uint(8)) }))
	send := func(method, path, key, payload string) {
		req := httptest.NewRequest(method, "/api/v1"+path, strings.NewReader(payload))
		req.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, "private, no-store", w.Header().Get("Cache-Control"))
	}
	send(http.MethodGet, "/admin/group-buys/reconciliation", "", "")
	send(http.MethodPost, "/admin/group-buys/approvals/11/decide", "request", `{"approve":true,"reason":"example"}`)
	send(http.MethodPost, "/group-buys?admin_assist=1", "request", `{}`)
	send(http.MethodPost, "/group-buys/accept", "", `{"id":"private"}`)
	require.Empty(t, r.calls)
	send(http.MethodGet, "/admin/group-buys/groups", "", "")
	require.Len(t, r.calls, 1)
	require.False(t, r.calls[0].Finance)
	send(http.MethodPost, "/group-buys/accept", "test", `{"id":"private","user_id":99,"admin":999}`)
	require.Len(t, r.calls, 2)
	require.Equal(t, uint(8), r.calls[1].User)
	require.Zero(t, r.calls[1].Admin)
	send(http.MethodPost, "/public/group-buys/resolve", "", `{"id":"public","user_id":88}`)
	require.Len(t, r.calls, 3)
	require.Zero(t, r.calls[2].User)
}

func TestOrderReactivationUsesSupportPermissionsAndIdempotency(t *testing.T) {
	r := &recorder{}
	const path = "/admin/group-buys/reactivations"
	allowed := map[string]bool{}
	h := Handler{Service: app.Service{Store: r}, Authorize: func(id uint, requestPath, method string) (bool, error) {
		return id == 7 && requestPath == path && allowed[method], nil
	}}
	router := gin.New()
	h.Admin(router.Group("/api/v1/admin", func(c *gin.Context) { c.Set("admin_id", uint(7)) }))
	send := func(method, key string) {
		const payload = `{"admin":99,"user":8,"order_no":"TEST11","group_id":"g","campaign_id":3,"version":9,"rule_version":5,"reason":" request "}`
		req := httptest.NewRequest(method, "/api/v1"+path+"?order_ids=11,12", strings.NewReader(payload))
		req.Header.Set("Idempotency-Key", key)
		router.ServeHTTP(httptest.NewRecorder(), req)
	}
	send("GET", "")
	allowed["GET"] = true
	send("GET", "")
	send("POST", "key")
	require.Len(t, r.calls, 1)
	require.Equal(t, "reactivations", r.calls[0].Op)
	require.Equal(t, "11,12", r.calls[0].Query["order_ids"])
	allowed["POST"] = true
	send("POST", "")
	require.Len(t, r.calls, 1)
	send("POST", "once")
	require.Len(t, r.calls, 2)
	c := r.calls[1]
	require.Equal(t, "reactivate", c.Op)
	require.Equal(t, uint(7), c.Admin)
	require.Zero(t, c.User)
	require.NotEmpty(t, c.Digest)
	require.Equal(t, "TEST11", c.Form.OrderNo)
	require.Equal(t, 5, c.Form.RuleVersion)
	require.Equal(t, "request", c.Form.Reason)
}
