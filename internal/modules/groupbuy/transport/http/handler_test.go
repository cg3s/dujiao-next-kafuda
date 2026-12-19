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
