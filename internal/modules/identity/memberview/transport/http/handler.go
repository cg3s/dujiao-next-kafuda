package http

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/i18n"
	app "github.com/dujiao-next/internal/modules/identity/memberview/application"
	reseller "github.com/dujiao-next/internal/modules/reseller/contract"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ Service *app.Service }

func reject(c *gin.Context, status int, key string) {
	response.ErrorWithHTTPStatus(c, status, status, i18n.T(i18n.ResolveLocale(c), key))
	c.Abort()
}

func (h *Handler) Start(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	id, err := strconv.ParseUint(c.Param("id"), 10, strconv.IntSize)
	if err != nil || id == 0 {
		reject(c, http.StatusBadRequest, "error.bad_request")
		return
	}
	if h == nil || h.Service == nil || c.GetUint("admin_api_token_id") != 0 || c.GetTime("admin_access_expires_at").IsZero() {
		reject(c, http.StatusForbidden, "error.forbidden")
		return
	}
	token, row, err := h.Service.Start(c.GetUint("admin_id"), uint(id), c.GetUint64("admin_token_version"), c.GetTime("admin_access_issued_at"), c.GetTime("admin_access_expires_at"), c.GetString("request_id"))
	if errors.Is(err, app.ErrDenied) {
		reject(c, http.StatusForbidden, "error.forbidden")
		return
	}
	if err != nil {
		reject(c, http.StatusInternalServerError, "error.internal_error")
		return
	}
	response.Success(c, gin.H{"user_id": row.UserID, "token": token, "expires_at": row.ExpiresAt, "expires_in": int(row.ExpiresAt.Sub(row.CreatedAt) / time.Second)})
}

const endPath = "/api/v1/storefront-session"

// Use the matched Gin template, never a URL prefix or the client-provided path.
// Some GETs expose credentials, initiate payments or have unrelated side effects.
func allowedRead(path string) bool {
	switch path {
	case "/api/v1/me", "/api/v1/me/product-prices", "/api/v1/me/login-logs",
		"/api/v1/me/2fa/status", "/api/v1/me/telegram", "/api/v1/me/google",
		"/api/v1/enterprise/me", "/api/v1/cart", "/api/v1/api-credential",
		"/api/v1/orders", "/api/v1/orders/stats", "/api/v1/orders/:order_no", "/api/v1/orders/:order_no/direct-status",
		"/api/v1/orders/:order_no/hosted-recharge/status", "/api/v1/orders/:order_no/reviews", "/api/v1/orders/:order_no/tickets",
		"/api/v1/orders/:order_no/self-refund",
		"/api/v1/group-buys", "/api/v1/group-buys/:id", "/api/v1/group-buys/preferences", "/api/v1/group-buys/eligibility",
		"/api/v1/points", "/api/v1/points/ledger", "/api/v1/points/redemptions",
		"/api/v1/tickets", "/api/v1/tickets/:ticket_no", "/api/v1/tickets/:ticket_no/messages", "/api/v1/ticket-sources",
		"/api/v1/wallet", "/api/v1/wallet/transactions", "/api/v1/wallet/payment-channels",
		"/api/v1/wallet/recharges", "/api/v1/wallet/recharges/stats",
		"/api/v1/coupons/mine", "/api/v1/vcards", "/api/v1/vcards/visibility", "/api/v1/lottery/entry", "/api/v1/lottery/campaigns/:id",
		"/api/v1/lottery/records", "/api/v1/lottery/grants", "/api/v1/affiliate/dashboard", "/api/v1/affiliate/products/:id/rates",
		"/api/v1/affiliate/commissions", "/api/v1/affiliate/withdraws":
		return true
	}
	return false
}

func (h *Handler) Authenticate(c *gin.Context) {
	header := c.GetHeader("Authorization")
	c.Header("Cache-Control", "private, no-store")
	tenant, _ := reseller.TenantFromContext(c.Request.Context())
	if h == nil || h.Service == nil || tenant.IsReseller() || tenant.Unavailable {
		reject(c, http.StatusForbidden, "error.forbidden")
		return
	}
	view, err := h.Service.Authenticate(strings.TrimPrefix(header, "Bearer "))
	if err != nil {
		reject(c, http.StatusUnauthorized, "error.token_invalid")
		return
	}
	if c.Request.Method == http.MethodDelete && c.FullPath() == endPath {
		c.Set("storefront_view", view)
	} else if c.Request.Method == http.MethodGet && allowedRead(c.FullPath()) {
		c.Set("storefront_session", true)
		c.Set("user_id", view.Session.UserID)
		c.Set("user_email", view.Email)
	} else {
		reject(c, http.StatusForbidden, "error.storefront_read_only")
		return
	}
	c.Next()
}

func (h *Handler) End(c *gin.Context) {
	v, _ := c.Get("storefront_view")
	view, ok := v.(*app.View)
	if !ok {
		reject(c, http.StatusForbidden, "error.forbidden")
		return
	}
	if err := h.Service.End(view, c.GetString("request_id")); err != nil {
		reject(c, http.StatusInternalServerError, "error.internal_error")
		return
	}
	response.Success(c, nil)
}
