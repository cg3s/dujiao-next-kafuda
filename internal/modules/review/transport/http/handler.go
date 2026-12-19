package reviewhttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	app "github.com/dujiao-next/internal/modules/review/application"
	"github.com/dujiao-next/internal/modules/review/contract"
	"github.com/dujiao-next/internal/modules/review/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ Service *app.Service }

func RegisterPublicRoutes(r gin.IRoutes, h *Handler) {
	// Reuse the catalog wildcard name. The reviews API takes the numeric product ID.
	r.GET("/products/:slug/reviews", noStore, h.public)
}
func RegisterBuyerRoutes(read, write, guestRead, guestWrite gin.IRoutes, h *Handler) {
	const path = "/orders/:order_no/reviews"
	read.GET(path, noStore, h.buyer(false, false))
	write.POST(path, noStore, h.buyer(false, true))
	guestRead.POST(path+"/query", noStore, h.buyer(true, false))
	guestWrite.POST(path, noStore, h.buyer(true, true))
}
func RegisterAdminRoutes(r gin.IRoutes, h *Handler) {
	r.GET("/reviews", noStore, h.list)
	r.GET("/review-stats", noStore, h.stats)
	r.POST("/reviews/:id/moderate", noStore, h.moderate(false))
	r.POST("/reviews/:id/reply", noStore, h.moderate(true))
	r.GET("/settings/reviews", noStore, h.settings)
	r.PUT("/settings/reviews", noStore, h.settings)
}

func noStore(c *gin.Context) { c.Header("Cache-Control", "private, no-store"); c.Next() }

func respond(c *gin.Context, v any, err error) {
	if err == nil {
		response.Success(c, v)
		return
	}
	code, key := response.CodeBadRequest, "error.review_invalid"
	switch {
	case errors.Is(err, app.ErrInput):
	case errors.Is(err, app.ErrSensitive):
		key = "error.review_sensitive"
	case errors.Is(err, app.ErrDisabled):
		code, key = response.CodeForbidden, "error.review_disabled"
	case errors.Is(err, contract.ErrMissing):
		code, key = response.CodeNotFound, "error.review_missing"
	case errors.Is(err, contract.ErrConflict):
		code, key = http.StatusConflict, "error.review_conflict"
	default:
		code, key = response.CodeInternal, "error.internal_error"
	}
	ginutil.RespondError(c, code, key, nil)
}

func bind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(v); err != nil {
		respond(c, nil, app.ErrInput)
		return false
	}
	return true
}
func id(raw string) uint {
	v, err := strconv.ParseUint(strings.TrimSpace(raw), 10, strconv.IntSize)
	if err != nil {
		return 0
	}
	return uint(v)
}
func paged(c *gin.Context) contract.Filter {
	page, size := ginutil.ParsePaginationWithBounds(c, "page", "page_size", 20, 100)
	return contract.Filter{Page: page, Size: size}
}
func (h *Handler) public(c *gin.Context) {
	f := paged(c)
	f.ProductID = id(c.Param("slug"))
	f.Group = strings.TrimSpace(c.Query("group"))
	switch f.Group {
	case "", "plus", "pro", "codex":
	default:
		respond(c, nil, app.ErrInput)
		return
	}
	data, err := h.Service.Public(f, c.Query("low") == "true")
	respond(c, data, err)
}

func (h *Handler) buyer(guest, submit bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		a := contract.Actor{OrderNo: strings.TrimSpace(c.Param("order_no"))}
		var ok bool
		if guest {
			a.Email, a.Password, ok = ginutil.GetGuestCredentials(c)
			if !ok {
				respond(c, nil, contract.ErrMissing)
				return
			}
		} else {
			a.UserID, ok = ginutil.GetUserID(c)
			if !ok {
				return
			}
			if a.UserID == 0 {
				respond(c, nil, contract.ErrMissing)
				return
			}
		}
		if !submit {
			data, err := h.Service.Order(a)
			respond(c, data, err)
			return
		}
		var input app.Input
		if !bind(c, &input) {
			return
		}
		data, err := h.Service.Submit(a, input)
		respond(c, data, err)
	}
}

func (h *Handler) settings(c *gin.Context) {
	cfg, err := h.Service.Config()
	if err == nil && c.Request.Method == http.MethodPut {
		if !bind(c, &cfg) {
			return
		}
		err = h.Service.SaveConfig(cfg)
	}
	respond(c, cfg, err)
}
func (h *Handler) list(c *gin.Context) {
	f := paged(c)
	f.Status = c.Query("status")
	switch f.Status {
	case "", domain.Rating, domain.Published, domain.Pending, domain.Returned:
	default:
		respond(c, nil, app.ErrInput)
		return
	}
	f.OrderNo = strings.TrimSpace(c.Query("order_no"))
	if raw := c.Query("product_id"); raw != "" {
		f.ProductID = id(raw)
		if f.ProductID == 0 {
			respond(c, nil, app.ErrInput)
			return
		}
	}
	rows, total, err := h.Service.Admin(f, c.Query("low") == "true")
	if err != nil {
		respond(c, nil, err)
		return
	}
	response.SuccessWithPage(c, rows, response.BuildPagination(f.Page, f.Size, total))
}
func (h *Handler) stats(c *gin.Context) {
	data, err := h.Service.Stats()
	respond(c, data, err)
}
func (h *Handler) moderate(reply bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		admin, ok := ginutil.GetAdminID(c)
		if !ok {
			return
		}
		var decision app.Decision
		if !bind(c, &decision) {
			return
		}
		err := h.Service.Moderate(admin, id(c.Param("id")), decision, reply)
		respond(c, gin.H{}, err)
	}
}
