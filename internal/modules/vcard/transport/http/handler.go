package vcardhttp

import (
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	app "github.com/dujiao-next/internal/modules/vcard/application"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type Handler struct {
	Service *app.Service
	verify  func(string, []byte, time.Time) (d.Hook, error)
}

func New(s *app.Service, verify func(string, []byte, time.Time) (d.Hook, error)) *Handler {
	return &Handler{Service: s, verify: verify}
}

func RegisterUserRoutes(r gin.IRoutes, h *Handler, limit gin.HandlerFunc) {
	r.GET("/vcards", h.state)
	r.GET("/vcards/visibility", h.visibility)
	r.POST("/vcards/apply", limit, h.userAction("apply"))
	r.POST("/vcards/withdraw", limit, h.userAction("withdraw"))
	r.POST("/vcards/exit", limit, h.userAction("exit"))
	r.POST("/vcards/open", limit, h.open)
	r.POST("/vcards/:id/simulate", limit, h.simulate)
}
func RegisterAdminRoutes(r gin.IRoutes, h *Handler) {
	r.GET("/vcards/settings", h.settings)
	r.PUT("/vcards/settings", h.update)
	r.GET("/vcards/products", h.products)
	r.POST("/vcards/products/sync", h.sync)
	r.GET("/vcards/accounts", h.accounts)
	r.GET("/vcards/cards", h.cards)
	r.POST("/vcards/cards/:id/review", h.review)
	r.POST("/vcards/accounts/:id/approve", h.adminAction("approve"))
	r.POST("/vcards/accounts/:id/reject", h.adminAction("reject"))
	r.POST("/vcards/accounts/:id/quota", h.adminAction("quota"))
	r.POST("/vcards/accounts/:id/release", h.adminAction("release"))
	r.GET("/vcards/operations", h.operations)
	r.GET("/vcards/audit", h.audit)
}
func answer(ctx *gin.Context, v any, err error) {
	ctx.Header("Cache-Control", "no-store")
	if err == nil {
		response.Success(ctx, v)
		return
	}
	key, code := "error.bad_request", response.CodeBadRequest
	switch {
	case errors.Is(err, d.ErrClosed):
		key = "error.vcard_closed"
		code = response.CodeForbidden
	case errors.Is(err, d.ErrConflict):
		key = "error.vcard_changed"
	case errors.Is(err, d.ErrProvider):
		key = "error.vcard_provider"
	case errors.Is(err, d.ErrBalance):
		key = "error.vcard_balance"
	case !errors.Is(err, d.ErrInvalid):
		key = "error.internal_error"
		code = response.CodeInternal
	}
	ginutil.RespondError(ctx, code, key, nil)
}
func bind(ctx *gin.Context, in any) bool {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 16384)
	if ctx.ShouldBindJSON(in) != nil {
		answer(ctx, nil, d.ErrInvalid)
		return false
	}
	return true
}
func (h *Handler) visibility(ctx *gin.Context) {
	uid, ok := ginutil.GetUserID(ctx)
	if !ok {
		return
	}
	visible, err := h.Service.Visible(uid)
	answer(ctx, gin.H{"visible": visible}, err)
}
func (h *Handler) state(ctx *gin.Context) {
	uid, ok := ginutil.GetUserID(ctx)
	if !ok {
		return
	}
	state, err := h.Service.State(uid)
	answer(ctx, state, err)
}
func (h *Handler) userAction(action string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		uid, ok := ginutil.GetUserID(ctx)
		if !ok {
			return
		}
		var input app.Decision
		if !bind(ctx, &input) {
			return
		}
		var err error
		if action == "apply" {
			err = h.Service.Apply(ctx.Request.Context(), uid, input)
		} else {
			err = h.Service.Decide(uid, 0, action, input)
		}
		answer(ctx, true, err)
	}
}
func (h *Handler) open(ctx *gin.Context) {
	uid, ok := ginutil.GetUserID(ctx)
	if !ok {
		return
	}
	var req app.OpenInput
	if !bind(ctx, &req) {
		return
	}
	req.First, req.Last = "Demo", "Member"
	op, err := h.Service.Open(ctx.Request.Context(), uid, req)
	answer(ctx, op, err)
}
func (h *Handler) simulate(ctx *gin.Context) {
	uid, ok := ginutil.GetUserID(ctx)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil || id == 0 {
		answer(ctx, nil, d.ErrInvalid)
		return
	}
	var input app.Simulation
	if !bind(ctx, &input) {
		return
	}
	answer(ctx, true, h.Service.Simulate(uid, uint(id), input))
}
func (h *Handler) cards(ctx *gin.Context) {
	cards, err := h.Service.Store.Cards(0)
	answer(ctx, cards, err)
}
func (h *Handler) review(ctx *gin.Context) {
	admin, ok := ginutil.GetAdminID(ctx)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
	if err != nil || id == 0 {
		answer(ctx, nil, d.ErrInvalid)
		return
	}
	var in struct {
		UserID  uint   `json:"user_id"`
		Version uint64 `json:"version"`
	}
	if !bind(ctx, &in) {
		return
	}
	answer(ctx, true, h.Service.Review(admin, in.UserID, uint(id), in.Version))
}
func (h *Handler) settings(ctx *gin.Context) {
	cfg, err := h.Service.Store.Settings()
	answer(ctx, gin.H{"settings": cfg, "configured": h.Service.Gateway != nil}, err)
}
func (h *Handler) update(ctx *gin.Context) {
	admin, ok := ginutil.GetAdminID(ctx)
	if !ok {
		return
	}
	var v d.Settings
	if !bind(ctx, &v) {
		return
	}
	answer(ctx, true, h.Service.Configure(admin, v))
}
func (h *Handler) products(ctx *gin.Context) {
	items, err := h.Service.Store.Products()
	answer(ctx, items, err)
}
func (h *Handler) sync(ctx *gin.Context) {
	admin, ok := ginutil.GetAdminID(ctx)
	if !ok {
		return
	}
	m, err := h.Service.Sync(ctx.Request.Context(), admin)
	answer(ctx, m, err)
}
func (h *Handler) accounts(ctx *gin.Context) {
	page, err := strconv.Atoi(ctx.DefaultQuery("page", "1"))
	if err != nil || page < 1 || page > 100000 || len(ctx.Query("status")) > 24 {
		answer(ctx, nil, d.ErrInvalid)
		return
	}
	rows, err := h.Service.Store.Accounts(ctx.Query("status"), page)
	answer(ctx, rows, err)
}
func (h *Handler) adminAction(action string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		admin, ok := ginutil.GetAdminID(ctx)
		if !ok {
			return
		}
		uid, err := strconv.ParseUint(ctx.Param("id"), 10, 32)
		if err != nil || uid == 0 {
			answer(ctx, nil, d.ErrInvalid)
			return
		}
		var in app.Decision
		if !bind(ctx, &in) {
			return
		}
		answer(ctx, true, h.Service.Decide(uint(uid), admin, action, in))
	}
}
func (h *Handler) operations(ctx *gin.Context) {
	ops, err := h.Service.Store.Operations(0)
	answer(ctx, ops, err)
}
func (h *Handler) audit(ctx *gin.Context) {
	events, err := h.Service.Store.Events(0)
	answer(ctx, events, err)
}
func (h *Handler) Webhook(ctx *gin.Context) {
	if h.verify == nil || h.Service.Gateway == nil {
		ctx.Status(http.StatusNotFound)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 65536))
	if err != nil {
		ctx.Status(http.StatusBadRequest)
		return
	}
	event, err := h.verify(ctx.GetHeader("X-VCard-Signature"), body, time.Now())
	if err != nil {
		ctx.Status(http.StatusUnauthorized)
		return
	}
	if event.ID != "" {
		if err = h.Service.Notify(ctx.Request.Context(), event); err != nil {
			ctx.Status(http.StatusServiceUnavailable)
			return
		}
	}
	ctx.Status(http.StatusOK)
}
