package groupbuyhttp

import (
	"errors"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

type Handler struct {
	Service   app.Service
	Authorize func(uint, string, string) (bool, error)
	Bind      func(string, uint) error
}

const contextCookie = "gb_context"

func (h *Handler) AfterRegistration(c *gin.Context) {
	c.Next()
	if h.Bind == nil || c.IsAborted() {
		return
	}
	id, _ := c.Get("registered_user_id")
	uid, _ := id.(uint)
	if v, e := c.Cookie(contextCookie); e == nil && uid > 0 {
		_ = h.Bind(v, uid)
	}
}
func (h *Handler) handle(op, scope string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Header("Referrer-Policy", "no-referrer")
		input := app.Command{Op: op, ID: c.Param("id"), Key: c.GetHeader("Idempotency-Key"), Query: map[string]string{}}
		input.Cookie, _ = c.Cookie(contextCookie)
		for k, v := range c.Request.URL.Query() {
			if len(v) > 0 {
				input.Query[k] = v[0]
			}
		}
		input.Page, _ = strconv.Atoi(c.Query("page"))
		input.Limit, _ = strconv.Atoi(c.Query("page_size"))
		var yes bool
		if scope == "user" {
			input.ReadOnly = c.GetBool("storefront_session")
			input.User, yes = ginutil.GetUserID(c)
			if !yes {
				return
			}
			if c.Query("admin_assist") != "" || c.GetBool("admin_assist") {
				ginutil.RespondError(c, response.CodeForbidden, "error.forbidden", nil)
				return
			}
		}
		if scope == "admin" {
			input.Admin, yes = ginutil.GetAdminID(c)
			if !yes {
				return
			}
			allow := func(path, method string) bool {
				if ginutil.IsSuperAdmin(c) {
					return true
				}
				if h.Authorize == nil {
					return false
				}
				passed, e := h.Authorize(input.Admin, path, method)
				return e == nil && passed
			}
			if !allow(strings.TrimPrefix(c.Request.URL.Path, "/api/v1"), c.Request.Method) {
				ginutil.RespondError(c, response.CodeForbidden, "error.forbidden", nil)
				return
			}
			input.Finance = allow("/admin/group-buys/reconciliation", "GET")
			if op == "preview" {
				if input.ID == "0" {
					input.ReadOnly = !allow("/admin/group-buys/campaigns", "POST")
				} else {
					input.ReadOnly = !allow("/admin/group-buys/campaigns/"+input.ID, "PUT")
				}
			}
		}
		var body []byte
		write := c.Request.Method != "GET"
		if write {
			var err error
			body, err = io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, 65536))
			if err != nil {
				ginutil.RespondError(c, response.CodeBadRequest, "error.group_buy_invalid", nil)
				return
			}
		}
		out, e := h.Service.Execute(input, body, write)
		if e != nil {
			key := "error.group_buy_invalid"
			switch {
			case errors.Is(e, d.ErrExistingUnpaid):
				key = "error.group_buy_existing_unpaid"
			case errors.Is(e, d.ErrExistingPaid):
				key = "error.group_buy_existing_paid"
			case errors.Is(e, d.ErrReactivationBudget):
				key = "error.group_buy_reactivation_budget"
			case errors.Is(e, d.ErrEligibility):
				if op == "preview" {
					ginutil.RespondError(c, response.CodeForbidden, "error.forbidden", nil)
					return
				}
				key = "error.group_buy_eligibility"
				if op == "reactivate" {
					key = "error.group_buy_reactivation"
				}
				if op == "submit" || op == "decide" || op == "status" {
					key = "error.group_buy_pricing"
				}
			case errors.Is(e, d.ErrSource):
				key = "error.group_buy_source"
			case errors.Is(e, d.ErrUnavailable):
				key = "error.group_buy_unavailable"
			case errors.Is(e, d.ErrReview):
				key = "error.group_buy_verifying"
			case errors.Is(e, d.ErrConflict):
				key = "error.group_buy_conflict"
				if op == "accept" {
					key = "error.group_buy_requote"
				}
			}
			ginutil.RespondError(c, response.CodeBadRequest, key, nil)
			return
		}
		if out.Cookie != "" {
			c.SetSameSite(http.SameSiteLaxMode)
			c.SetCookie(contextCookie, out.Cookie, int(30*time.Minute/time.Second), "/api/v1", "", c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https", true)
		}
		response.Success(c, out.Body)
	}
}
func (h *Handler) Storefront(public, user gin.IRoutes) {
	const base = "/group-buys"
	public.GET(base+"/offers", h.handle("offers", "public"))
	public.GET(base+"/groups", h.handle("public", "public"))
	public.POST(base+"/resolve", h.handle("resolve", "public"))
	user.GET(base, h.handle("mine", "user"))
	user.POST(base, h.handle("create", "user"))
	user.GET(base+"/eligibility", h.handle("eligibility", "user"))
	user.POST(base+"/accept", h.handle("accept", "user"))
	user.POST(base+"/events", h.handle("observation", "user"))
	user.GET(base+"/preferences", h.handle("preferences", "user"))
	user.PUT(base+"/preferences", h.handle("preferences.update", "user"))
	user.GET(base+"/:id", h.handle("mine.get", "user"))
	user.POST(base+"/:id/visibility", h.handle("visibility", "user"))
}
func (h *Handler) Admin(r gin.IRoutes) {
	const base = "/group-buys"
	r.GET(base+"/campaigns", h.handle("campaigns", "admin"))
	r.GET(base+"/campaigns/:id", h.handle("campaign", "admin"))
	r.GET(base+"/campaigns/:id/metrics", h.handle("metrics", "admin"))
	r.POST(base+"/campaigns", h.handle("save", "admin"))
	r.PUT(base+"/campaigns/:id", h.handle("edit", "admin"))
	r.POST(base+"/campaigns/:id/preview", h.handle("preview", "admin"))
	r.POST(base+"/campaigns/:id/status", h.handle("status", "admin"))
	r.POST(base+"/approvals", h.handle("submit", "admin"))
	r.POST(base+"/approvals/:id/decide", h.handle("decide", "admin"))
	r.GET(base+"/groups", h.handle("groups", "admin"))
	r.GET(base+"/groups/:id", h.handle("details", "admin"))
	r.GET(base+"/reactivations", h.handle("reactivations", "admin"))
	r.POST(base+"/reactivations", h.handle("reactivate", "admin"))
	r.POST(base+"/cases", h.handle("case", "admin"))
	r.POST(base+"/cases/:id/resolve", h.handle("resolve.case", "admin"))
	r.GET(base+"/reconciliation", h.handle("reconciliation", "admin"))
	r.GET(base+"/export", h.handle("export", "admin"))
	r.POST(base+"/retries", h.handle("retry", "admin"))
	r.GET(base+"/audit", h.handle("audit", "admin"))
	r.GET(base+"/controls", h.handle("controls", "admin"))
	r.PUT(base+"/controls", h.handle("controls.update", "admin"))
}
