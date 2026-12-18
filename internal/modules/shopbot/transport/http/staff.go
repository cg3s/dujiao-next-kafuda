package shopbothttp

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/gin-gonic/gin"
)

func human(c *gin.Context) (uint, bool) {
	c.Header("Cache-Control", "no-store")
	if c.GetUint("admin_api_token_id") != 0 {
		respond(c, nil, contract.ErrDenied)
		return 0, false
	}
	id, ok := ginutil.GetAdminID(c)
	if ok && id == 0 {
		respond(c, nil, contract.ErrDenied)
		return 0, false
	}
	return id, ok
}

func staffResult(c *gin.Context, value any, err error) {
	if err != nil && !errors.Is(err, contract.ErrDenied) && !errors.Is(err, contract.ErrUnavailable) && !errors.Is(err, contract.ErrStale) && !errors.Is(err, contract.ErrDuplicate) && !errors.Is(err, contract.ErrInvalidInput) {
		err = contract.ErrUnavailable
	}
	respond(c, value, err)
}
func done(c *gin.Context, err error) { staffResult(c, gin.H{"ok": true}, err) }
func (h *Handler) self(c *gin.Context) {
	admin, ok := human(c)
	if !ok {
		return
	}
	switch c.Request.Method {
	case http.MethodGet:
		v, err := h.s.StaffStatus(admin)
		staffResult(c, v, err)
	case http.MethodPut:
		var prefs domain.StaffPreferences
		if !bind(c, &prefs) {
			return
		}
		done(c, h.s.StaffPreferences(admin, prefs))
	case http.MethodDelete:
		done(c, h.s.UnbindStaff(admin))
	}
}
func (h *Handler) link(c *gin.Context) {
	admin, ok := human(c)
	if !ok {
		return
	}
	v, err := h.s.StaffLink(admin)
	staffResult(c, v, err)
}
func (h *Handler) confirm(c *gin.Context) {
	admin, ok := human(c)
	if !ok {
		return
	}
	var req struct {
		ID         uint   `json:"id"`
		TelegramID string `json:"telegram_id"`
	}
	if !bind(c, &req) {
		return
	}
	done(c, h.s.ConfirmStaff(admin, req.ID, req.TelegramID))
}
func (h *Handler) overview(c *gin.Context) {
	if _, ok := human(c); !ok {
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	v, err := h.s.StaffOverview(page, size)
	staffResult(c, v, err)
}
func (h *Handler) revoke(c *gin.Context) {
	admin, ok := human(c)
	if !ok {
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 32)
	if err != nil || id == 0 {
		respond(c, nil, contract.ErrStale)
		return
	}
	done(c, h.s.RevokeStaff(admin, uint(id)))
}
