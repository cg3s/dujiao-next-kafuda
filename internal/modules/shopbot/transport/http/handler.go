package shopbothttp

import (
	"errors"
	"net/http"

	app "github.com/dujiao-next/internal/modules/shopbot/application"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ s *app.Service }

func New(s *app.Service) *Handler { return &Handler{s} }

func RegisterAdminRoutes(r gin.IRoutes, h *Handler) {
	const path = "/settings/telegram-assistant"
	r.GET(path, h.settings)
	r.PUT(path, h.settings)
	r.POST(path+"/test", h.test)
	r.GET(path+"/staff", h.overview)
	r.DELETE(path+"/staff/:id", h.revoke)
	r.GET("/telegram-staff", h.self)
	r.PUT("/telegram-staff", h.self)
	r.DELETE("/telegram-staff", h.self)
	r.POST("/telegram-staff/link", h.link)
	r.POST("/telegram-staff/confirm", h.confirm)
}

func respond(c *gin.Context, v any, err error) {
	c.Header("Cache-Control", "no-store")
	if err == nil {
		response.Success(c, v)
		return
	}
	code, key := response.CodeBadRequest, "error.bad_request"
	switch {
	case errors.Is(err, contract.ErrDenied):
		code, key = response.CodeForbidden, "error.shopstaff_denied"
	case errors.Is(err, contract.ErrStale), errors.Is(err, contract.ErrDuplicate):
		key = "error.shopstaff_stale"
	case errors.Is(err, contract.ErrUnavailable):
		key = "error.shopstaff_off"
	case errors.Is(err, contract.ErrToken):
		key = "error.shopbot_token"
	case errors.Is(err, app.ErrWebhook):
		key = "error.shopbot_webhook"
	case errors.Is(err, contract.ErrLimited):
		code, key = response.CodeTooManyRequests, "error.rate_limited"
	case errors.Is(err, app.ErrStorage):
		code, key = response.CodeInternal, "error.shopbot_storage"
	case errors.Is(err, contract.ErrInvalidInput):
		key = "error.shopbot_input"
	default:
		key = "error.shopbot_network"
	}
	// Do not attach request bodies, Telegram URLs or credential errors.
	ginutil.RespondError(c, code, key, nil)
}

func bind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if c.ShouldBindJSON(v) != nil {
		respond(c, nil, contract.ErrInvalidInput)
		return false
	}
	return true
}

func (h *Handler) settings(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		result, err := h.s.Settings()
		respond(c, result, err)
		return
	}
	var in app.Input
	if !bind(c, &in) {
		return
	}
	result, err := h.s.Save(c.Request.Context(), in)
	respond(c, result, err)
}
func (h *Handler) test(c *gin.Context) {
	var in struct {
		BotToken string `json:"bot_token"`
	}
	if !bind(c, &in) {
		return
	}
	result, err := h.s.Test(c.Request.Context(), in.BotToken)
	respond(c, result, err)
}
