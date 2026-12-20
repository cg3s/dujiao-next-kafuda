package orbitcardhttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	"github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

// Use the same declarations for registration and Casbin policy seeds.
type Route struct {
	Method, Path string
	Roles        []string
}

func Routes() []Route {
	var routes []Route
	add := func(method, path string, roles ...string) {
		routes = append(routes, Route{method, "/orbitcard/" + path, roles})
	}
	for _, key := range []string{"config", "balance", "transactions", "flows", "card-operations"} {
		add("GET", key, "integration", "finance")
	}
	for _, key := range []string{"plans", "regions", "products", "cards", "cards/:id", "orders", "snapshot", "catalog"} {
		add("GET", key, "integration")
	}
	add("PUT", "config", "integration")
	add("GET", "direct-catalog", "integration", "operations")
	add("GET", "pricing", "integration")
	add("PUT", "pricing", "integration")
	add("PUT", "catalog/cache", "integration")
	for _, key := range []string{"orders/verify", "card-operations", "card-operations/:id/reconcile", "catalog/sync"} {
		add("POST", key, "integration")
	}
	for _, decision := range []string{"approve", "reject", "replay"} {
		add("POST", "card-operations/:id/"+decision, "finance")
	}
	return routes
}

func RegisterAdminRoutes(g gin.IRoutes, s *app.Service) {
	for _, route := range Routes() {
		g.Handle(route.Method, route.Path, func(ctx *gin.Context) {
			ctx.Header("Cache-Control", "no-store")
			actor, ok := ginutil.GetAdminID(ctx)
			if !ok {
				return
			}
			if actor == 0 || s == nil {
				reply(ctx, nil, d.ErrForbidden)
				return
			}
			data, err := dispatch(ctx, s, actor, strings.TrimPrefix(route.Path, "/orbitcard/"))
			reply(ctx, data, err)
		})
	}
}

func dispatch(ctx *gin.Context, s *app.Service, actor uint, name string) (any, error) {
	c := ctx.Request.Context()
	switch name {
	case "config":
		if ctx.Request.Method == http.MethodGet {
			return s.Config(c)
		}
		var in app.ConfigInput
		if !decode(ctx, &in, "version", "mode", "enabled", "detail_reconcile_enabled", "card_operations_enabled") || in.Mode != d.ModeProduction {
			return nil, d.ErrInvalid
		}
		return s.Configure(c, actor, in)
	case "direct-catalog":
		return s.DirectCatalog(c, actor)
	case "pricing":
		if ctx.Request.Method == http.MethodGet {
			return s.Pricing(c, actor)
		}
		var in d.DirectPricing
		if !decode(ctx, &in, "version", "sales_enabled", "accounts_per_card", "card_product_code", "service_fee_usdt", "open_card_fee", "recharge_fee_percent", "payment_fee_percent") {
			return nil, d.ErrInvalid
		}
		return s.ConfigurePricing(c, actor, in)
	case "catalog/cache":
		var in struct {
			Version uint64 `json:"version"`
			d.CachePolicy
		}
		if !decode(ctx, &in, "version", "policy_version", "ttl_seconds", "refresh_interval_seconds") || in.Version == 0 {
			return nil, d.ErrInvalid
		}
		return s.ConfigureCatalogCache(c, actor, in.Version, in.CachePolicy)
	case "catalog/sync":
		var in struct {
			Version uint64 `json:"version"`
		}
		if !decode(ctx, &in, "version") || in.Version == 0 {
			return nil, d.ErrInvalid
		}
		return s.SyncCatalog(c, actor, in.Version)
	case "card-operations":
		if ctx.Request.Method == http.MethodPost {
			var in app.CardRequest
			if !decode(ctx, &in, "version", "request_id", "action") {
				return nil, d.ErrInvalid
			}
			return s.RequestCard(c, actor, in)
		}
	case "card-operations/:id/approve", "card-operations/:id/reject", "card-operations/:id/replay", "card-operations/:id/reconcile":
		var in struct {
			Version   uint64 `json:"version"`
			Confirmed bool   `json:"confirmed"`
		}
		id, err := strconv.ParseUint(ctx.Param("id"), 10, strconv.IntSize)
		if err != nil || id == 0 || !decode(ctx, &in, "version", "confirmed") || !in.Confirmed {
			return nil, d.ErrInvalid
		}
		return s.ReviewCard(c, actor, in.Version, uint(id), strings.TrimPrefix(name, "card-operations/:id/"))
	}
	version, err := strconv.ParseUint(ctx.Query("version"), 10, 64)
	if err != nil || version == 0 {
		return nil, d.ErrInvalid
	}
	if name == "orders/verify" {
		var in app.VerifyInput
		if !decode(ctx, &in, "task_no", "confirmed") {
			return nil, d.ErrInvalid
		}
		return s.Verify(c, actor, version, in)
	}
	q := app.Query{Resource: name, Version: version, Page: 1}
	switch name {
	case "catalog":
		return s.Catalog(c, actor, version)
	case "card-operations":
		page, err := strconv.Atoi(ctx.DefaultQuery("page", "1"))
		if err != nil {
			return nil, d.ErrInvalid
		}
		items, err := s.Operations(c, actor, version, page)
		return gin.H{"items": items, "admin_id": actor}, err
	case "snapshot":
		q.Resource = ctx.Query("resource")
		q.PlanType = ctx.Query("plan_type")
		snap, err := s.Snapshot(c, actor, q)
		if errors.Is(err, d.ErrInvalid) {
			if q.Resource == "balance" && ctx.Query("optional") == "1" {
				return nil, nil
			}
			return nil, errNoSnapshot
		}
		return snap, err
	case "cards/:id":
		q.Resource = "card"
		q.CardID, err = strconv.ParseInt(ctx.Param("id"), 10, 64)
		if err != nil || q.CardID <= 0 {
			return nil, d.ErrInvalid
		}
	case "regions":
		q.PlanType = ctx.Query("plan_type")
		if q.PlanType == "" || len(q.PlanType) > 128 {
			return nil, d.ErrInvalid
		}
	case "transactions", "flows", "orders", "cards":
		q.Page, err = strconv.Atoi(ctx.DefaultQuery("page", "1"))
		if err != nil || q.Page < 1 || q.Page > 100 {
			return nil, d.ErrInvalid
		}
		if name == "transactions" || name == "flows" {
			q.CardID, err = strconv.ParseInt(ctx.Query("card_id"), 10, 64)
			if err != nil || q.CardID <= 0 {
				return nil, d.ErrInvalid
			}
		}
		if name == "flows" {
			q.Kind = ctx.Query("type")
			if q.Kind != "recharge" && q.Kind != "refund" {
				return nil, d.ErrInvalid
			}
		}
	}
	out, err := s.Read(c, actor, q)
	switch q.Resource {
	case "plans", "balance", "card":
		return out, err
	default:
		return gin.H{"items": out}, err
	}
}

// Inputs are flat objects. Reject duplicate keys, nulls and partial settings.
// Only ConfigInput accepts merchant credentials.
func decode(ctx *gin.Context, dst any, required ...string) bool {
	if ctx.ContentType() != "application/json" {
		return false
	}
	raw, err := io.ReadAll(http.MaxBytesReader(ctx.Writer, ctx.Request.Body, 16384))
	if err != nil || !validFields(raw, required...) {
		return false
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode(dst) == nil
}

func validFields(raw []byte, required ...string) bool {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if tok, err := decoder.Token(); err != nil || tok != json.Delim('{') {
		return false
	}
	seen := map[string]bool{}
	for decoder.More() {
		tok, err := decoder.Token()
		key, ok := tok.(string)
		if err != nil || !ok || key != strings.ToLower(key) || seen[key] {
			return false
		}
		seen[key] = true
		var val json.RawMessage
		if decoder.Decode(&val) != nil || string(val) == "null" {
			return false
		}
	}
	if tok, err := decoder.Token(); err != nil || tok != json.Delim('}') {
		return false
	}
	for _, k := range required {
		if !seen[k] {
			return false
		}
	}
	return decoder.Decode(new(any)) == io.EOF
}

var errNoSnapshot = errors.New("no OrbitCard snapshot")

func reply(ctx *gin.Context, data any, err error) {
	if err == nil {
		response.Success(ctx, data)
		return
	}
	code, key := response.CodeBadRequest, "error.bad_request"
	var upstream contract.ReadError
	switch {
	case errors.Is(err, errNoSnapshot):
		key = "error.orbitcard_no_snapshot"
	case errors.Is(err, d.ErrConflict):
		key = "error.orbitcard_conflict"
	case errors.Is(err, d.ErrBlocked):
		key = "error.orbitcard_blocked"
	case errors.Is(err, d.ErrForbidden):
		code, key = response.CodeForbidden, "error.forbidden"
	case errors.Is(err, d.ErrBusy):
		code, key = response.CodeTooManyRequests, "error.orbitcard_busy"
	case errors.Is(err, d.ErrEvidenceMismatch), errors.Is(err, d.ErrInvalidEvidence), errors.Is(err, d.ErrUpstream):
		key = "error.orbitcard_response"
	case errors.As(err, &upstream):
		key = "error.orbitcard_response"
		if delay := upstream.RetryDelay(); delay > 0 {
			ctx.Header("Retry-After", strconv.Itoa(int((delay-1)/time.Second)+1))
		}
		switch upstream.Category() {
		case "rate_limited", "query_busy", "concurrency_limit":
			code, key = response.CodeTooManyRequests, "error.orbitcard_busy"
		case "permission", "authentication", "configuration":
			key = "error.orbitcard_permission"
		case "invalid_request":
			key = "error.bad_request"
		}
	case errors.Is(err, d.ErrInvalid), errors.Is(err, d.ErrAmount):
	default:
		code, key = response.CodeInternal, "error.internal_error"
	}
	ginutil.RespondError(ctx, code, key, nil)
}
