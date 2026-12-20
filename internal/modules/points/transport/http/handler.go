package pointshttp

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/dujiao-next/internal/modules/points/application"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

type Handler struct{ Service *application.Service }

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "private, no-store")
}

func private(c *gin.Context) {
	noStore(c)
	if c.GetBool("storefront_session") {
		ginutil.RespondError(c, response.CodeForbidden, "error.forbidden", nil)
		c.Abort()
		return
	}
	c.Next()
}

func (h *Handler) Storefront(pub, read, write gin.IRoutes) {
	pub.GET("/points", private, func(c *gin.Context) { data, err := h.Service.Overview(0); respond(c, data, err) })
	read.GET("/points", noStore, func(c *gin.Context) {
		uid, ok := member(c)
		if !ok {
			return
		}
		overview := h.Service.Overview
		if c.GetBool("storefront_session") {
			overview = h.Service.OverviewReadOnly
		}
		data, err := overview(uid)
		respond(c, data, err)
	})
	read.GET("/points/ledger", noStore, h.history("ledger", false))
	read.GET("/points/redemptions", noStore, h.history("redemptions", false))
	write.POST("/points/checkin", private, func(c *gin.Context) {
		uid, ok := member(c)
		if !ok {
			return
		}
		var empty struct{}
		if !bind(c, &empty, 4096) {
			return
		}
		data, err := h.Service.Checkin(uid)
		respond(c, data, err)
	})
	write.POST("/points/campaigns/:id/redeem", private, h.redeem)
	write.POST("/points/redemptions/:id/reveal", private, h.reveal)
}

func (h *Handler) Admin(r gin.IRoutes) {
	r.GET("/points/settings", private, h.settings)
	r.PUT("/points/settings", private, h.settings)
	r.GET("/points/campaigns", private, func(c *gin.Context) {
		rows, err := h.Service.Campaigns(0, true)
		respond(c, gin.H{"items": rows, "total": len(rows)}, err)
	})
	r.POST("/points/campaigns", private, h.save)
	r.PUT("/points/campaigns/:id", private, h.save)
	r.POST("/points/campaigns/:id/import", private, h.importCodes)
	r.GET("/points/batches", private, h.history("batches", true))
	r.GET("/points/ledger", private, h.history("ledger", true))
	r.GET("/points/redemptions", private, h.history("redemptions", true))
	r.POST("/points/backfill/preview", private, h.preview)
	r.POST("/points/backfill", private, h.backfill)
}

func member(c *gin.Context) (uint, bool) {
	uid, ok := ginutil.GetUserID(c)
	if ok && uid == 0 {
		ginutil.RespondError(c, response.CodeUnauthorized, "error.unauthorized", nil)
		return 0, false
	}
	return uid, ok
}

func respond(c *gin.Context, data any, err error) {
	if err == nil {
		response.Success(c, data)
		return
	}
	code, key := response.CodeBadRequest, "error.points_invalid"
	switch {
	case errors.Is(err, contract.ErrInvalid):
	case errors.Is(err, contract.ErrImage):
		key = "error.points_image"
	case errors.Is(err, contract.ErrMissing):
		code, key = response.CodeNotFound, "error.points_missing"
	case errors.Is(err, contract.ErrConflict):
		code, key = http.StatusConflict, "error.points_conflict"
	case errors.Is(err, contract.ErrDisabled):
		key = "error.points_disabled"
	case errors.Is(err, contract.ErrLimit):
		key = "error.points_limit"
	case errors.Is(err, contract.ErrStock):
		key = "error.points_stock"
	case errors.Is(err, contract.ErrBalance):
		key = "error.points_balance"
	case errors.Is(err, contract.ErrEmail):
		key = "error.points_email"
	case errors.Is(err, contract.ErrKey):
		key = "error.points_key"
	default:
		code, key = response.CodeInternal, "error.internal_error"
	}
	ginutil.RespondError(c, code, key, nil)
}

func bind(c *gin.Context, input any, limit int64) bool {
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, limit))
	decoder.DisallowUnknownFields()
	if c.ContentType() != gin.MIMEJSON || decoder.Decode(input) != nil || decoder.Decode(new(any)) != io.EOF {
		respond(c, nil, contract.ErrInvalid)
		return false
	}
	return true
}

func id(s string) uint {
	v, err := strconv.ParseUint(strings.TrimSpace(s), 10, 63)
	if err != nil {
		return 0
	}
	return uint(v)
}

func (h *Handler) redeem(c *gin.Context) {
	uid, ok := member(c)
	if !ok {
		return
	}
	var input application.RedeemInput
	if !bind(c, &input, 4096) {
		return
	}
	data, err := h.Service.Redeem(uid, id(c.Param("id")), input)
	respond(c, data, err)
}

func (h *Handler) reveal(c *gin.Context) {
	uid, ok := member(c)
	if !ok {
		return
	}
	code, err := h.Service.Reveal(uid, id(c.Param("id")))
	respond(c, gin.H{"code": code}, err)
}

func (h *Handler) settings(c *gin.Context) {
	if c.Request.Method == http.MethodGet {
		data, err := h.Service.Settings()
		respond(c, data, err)
		return
	}
	admin, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	var input domain.Settings
	if !bind(c, &input, 4096) {
		return
	}
	data, err := h.Service.SaveSettings(admin, input)
	respond(c, data, err)
}

func (h *Handler) save(c *gin.Context) {
	admin, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	var input domain.Campaign
	if !bind(c, &input, 16384) {
		return
	}
	cid := id(c.Param("id"))
	if (c.Request.Method == http.MethodPut && cid == 0) || (input.ID != 0 && input.ID != cid) {
		respond(c, nil, contract.ErrInvalid)
		return
	}
	data, err := h.Service.SaveCampaign(admin, cid, input)
	respond(c, data, err)
}

func (h *Handler) importCodes(c *gin.Context) {
	admin, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	var input struct {
		Codes []string `json:"codes"`
	}
	if !bind(c, &input, 2<<20) {
		return
	}
	data, err := h.Service.Import(admin, id(c.Param("id")), input.Codes)
	respond(c, data, err)
}

func (h *Handler) history(kind string, admin bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		page, size := ginutil.ParsePaginationWithBounds(c, "page", "page_size", 20, 100)
		f := contract.Filter{Page: page, Size: size, CampaignID: id(c.Query("campaign_id"))}
		if admin {
			f.UserID = id(c.Query("user_id"))
		} else {
			uid, ok := member(c)
			if !ok {
				return
			}
			f.UserID = uid
		}
		if page > 10000000 || c.Query("campaign_id") != "" && f.CampaignID == 0 || admin && c.Query("user_id") != "" && f.UserID == 0 {
			respond(c, nil, contract.ErrInvalid)
			return
		}
		var rows any
		var total int64
		var err error
		switch kind {
		case "batches":
			rows, total, err = h.Service.Batches(f)
		case "redemptions":
			rows, total, err = h.Service.Redemptions(f)
		case "ledger":
			readOnly := c.GetBool("storefront_session")
			ledger := h.Service.Ledger
			if readOnly {
				ledger = h.Service.LedgerReadOnly
			}
			var entries []domain.Entry
			entries, total, err = ledger(f)
			if !admin {
				for i := range entries {
					entries[i].AdminID = 0
					if readOnly {
						entries[i].SourceID = 0
					}
				}
			}
			rows = entries
		}
		respond(c, gin.H{"items": rows, "total": total}, err)
	}
}

func (h *Handler) preview(c *gin.Context) {
	admin, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	data, err := h.Service.PreviewBackfill(admin)
	respond(c, data, err)
}

func (h *Handler) backfill(c *gin.Context) {
	admin, ok := ginutil.GetAdminID(c)
	if !ok {
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if !bind(c, &in, 4096) {
		return
	}
	data, err := h.Service.Backfill(admin, in.Token)
	respond(c, data, err)
}
