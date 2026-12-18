package tickethttp

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	app "github.com/dujiao-next/internal/modules/ticket/application"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ s *app.Service }

func New(s *app.Service) *Handler { return &Handler{s: s} }

func respond(c *gin.Context, data any, err error) {
	if err == nil {
		response.Success(c, data)
		return
	}
	code, key := response.CodeBadRequest, "error.bad_request"
	switch {
	case errors.Is(err, app.ErrAttachmentInvalid):
		key = "error.ticket_attachment_invalid"
	case errors.Is(err, app.ErrSensitive):
		key = "error.ticket_sensitive"
	case errors.Is(err, app.ErrUnavailable):
		code, key = response.CodeForbidden, "error.ticket_unavailable"
	case errors.Is(err, app.ErrOwner):
		code, key = response.CodeForbidden, "error.ticket_owner"
	case errors.Is(err, app.ErrSourceMissing):
		code, key = response.CodeNotFound, "error.ticket_source_missing"
	case errors.Is(err, app.ErrMissing), errors.Is(err, contract.ErrScope):
		code, key = response.CodeNotFound, "error.ticket_missing"
	case errors.Is(err, app.ErrClosed):
		key = "error.ticket_closed"
	case errors.Is(err, app.ErrLimited):
		code, key = response.CodeTooManyRequests, "error.rate_limited"
	case errors.Is(err, contract.ErrConflict), errors.Is(err, contract.ErrActive), errors.Is(err, contract.ErrDuplicate):
		code, key = http.StatusConflict, "error.ticket_conflict"
	case errors.Is(err, app.ErrInvalid):
	default:
		code, key = response.CodeInternal, "error.internal_error"
	}
	// Database and parser errors may contain conversation text.
	ginutil.RespondError(c, code, key, nil)
}

func bind(c *gin.Context, v any) bool {
	maxSize := int64(64 << 10)
	if c.Request.Method == http.MethodPut {
		maxSize = 1 << 20
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxSize)
	if err := c.ShouldBindJSON(v); err != nil {
		respond(c, nil, app.ErrInvalid)
		return false
	}
	return true
}

func (h *Handler) settings(c *gin.Context) {
	if c.Request.Method == http.MethodPut {
		cfg, err := h.s.Config()
		if err != nil {
			respond(c, nil, err)
			return
		}
		if !bind(c, &cfg) {
			return
		}
		if err := h.s.SaveConfig(cfg); err != nil {
			respond(c, nil, err)
			return
		}
	}
	result, err := h.s.Config()
	respond(c, result, err)
}

func (h *Handler) statistics(c *gin.Context) {
	id, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	result, err := h.s.Statistics(app.Actor{AdminID: id}, c.Query("from"), c.Query("to"))
	respond(c, result, err)
}

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
	c.Next()
}

func (h *Handler) handle(kind, op string) gin.HandlerFunc {
	return func(c *gin.Context) {
		var a app.Actor
		var ok bool
		ref := app.Ref{No: c.Param("ticket_no")}
		switch kind {
		case "guest":
			a.Email, a.Password, ok = ginutil.GetGuestCredentials(c)
			if !ok {
				respond(c, nil, app.ErrMissing)
				return
			}
			a.OrderNo = c.Param("order_no")
			if a.OrderNo == "" {
				respond(c, nil, app.ErrMissing)
				return
			}
		case "user":
			a.UserID, ok = ginutil.GetUserID(c)
			if !ok {
				return
			}
			if a.UserID == 0 {
				respond(c, nil, app.ErrMissing)
				return
			}
			a.OrderNo = c.Param("order_no")
		case "staff":
			a.AdminID, ok = ginutil.GetAdminID(c)
			if !ok {
				return
			}
			if a.AdminID == 0 {
				respond(c, nil, app.ErrMissing)
				return
			}
			if op != "list" {
				id, err := ginutil.ParseParamUint(c, "id")
				if err != nil || id == 0 {
					respond(c, nil, app.ErrMissing)
					return
				}
				ref.ID = id
			}
		}
		switch op {
		case "sources":
			page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
			size, _ := strconv.Atoi(c.DefaultQuery("page_size", "10"))
			result, err := h.s.ListSources(a, c.Query("reference_type"), strings.TrimSpace(c.Query("reference_no")), page, size)
			respond(c, result, err)
		case "list":
			f, err := filter(c)
			if err != nil {
				respond(c, nil, err)
				return
			}
			result, err := h.s.List(a, f)
			respond(c, result, err)
		case "detail":
			result, err := h.s.Detail(c.Request.Context(), a, ref)
			respond(c, result, err)
		case "attachment":
			h.download(c, a, ref)
		case "history":
			seq, err := strconv.ParseUint(c.DefaultQuery("before_seq", "0"), 10, 32)
			if err != nil {
				respond(c, nil, app.ErrInvalid)
				return
			}
			result, err := h.s.Messages(a, ref, uint(seq))
			respond(c, result, err)
		case "read":
			var req struct {
				Seq uint `json:"seq"`
			}
			if bind(c, &req) {
				respond(c, gin.H{}, h.s.MarkRead(a, ref, req.Seq))
			}
		case "retry":
			respond(c, gin.H{}, h.s.Retry(a, ref))
		default:
			if c.ContentType() == "multipart/form-data" {
				h.upload(c, a, ref, op)
				return
			}
			var cmd app.Command
			if !bind(c, &cmd) {
				return
			}
			result, err := h.s.Execute(a, ref, op, cmd)
			respond(c, result, err)
		}
	}
}

func filter(c *gin.Context) (contract.Filter, error) {
	f := contract.Filter{Status: c.Query("status"), Queue: c.Query("queue"), Priority: c.Query("priority"), Category: c.Query("category"), OrderNo: strings.TrimSpace(c.Query("order_no")), TicketNo: strings.TrimSpace(c.Query("ticket_no"))}
	f.Page, _ = strconv.Atoi(c.DefaultQuery("page", "1"))
	f.PageSize, _ = strconv.Atoi(c.DefaultQuery("page_size", "20"))
	f.Business = c.Query("business")
	f.ReferenceType = c.Query("reference_type")
	f.ReferenceNo = strings.TrimSpace(c.Query("reference_no"))
	if value := c.Query("user_id"); value != "" {
		id, err := strconv.ParseUint(value, 10, 63)
		if err != nil || id == 0 {
			return f, app.ErrInvalid
		}
		f.MemberID = uint(id)
	}
	if v := c.Query("assignee_id"); v != "" {
		n, e := strconv.ParseUint(v, 10, 32)
		if e != nil {
			return f, app.ErrInvalid
		}
		f.AssigneeID = uint(n)
	}
	f.FromDate, f.ToDate = c.Query("from"), c.Query("to")
	return f, nil
}
