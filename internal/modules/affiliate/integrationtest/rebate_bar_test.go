package integrationtest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"
	"time"

	affiliateapp "github.com/dujiao-next/internal/modules/affiliate/application"
	affiliatecontract "github.com/dujiao-next/internal/modules/affiliate/contract"
	affiliatehttp "github.com/dujiao-next/internal/modules/affiliate/transport/http"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	settingshttp "github.com/dujiao-next/internal/modules/settings/transport/http"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/testkit/memorysettings"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type rebateTestStore struct {
	affiliatecontract.Store
	calls int
	empty bool
}

func (r *rebateTestStore) ListPublicRebates(page, size int) ([]affiliatecontract.PublicRebate, int64, error) {
	r.calls++
	if r.empty {
		return nil, 0, nil
	}
	return []affiliatecontract.PublicRebate{{
		AffiliateProfileID: 784104, OrderID: uint(987650 + page),
		Amount: money.FromDecimal(decimal.New(128, -2)), Currency: "CNY",
		ConfirmedAt: time.Date(2026, 1, 2, 15, 4, 23, 0, time.FixedZone("UTC+8", 8*3600)),
	}}, 19, nil
}

func TestRebateBarAdminAndPublicRoutes(t *testing.T) {
	const admin = "/admin/settings/affiliate/rebate-bar"
	const public = "/public/affiliate/rebate-bar"
	settings := settingsapp.NewService(memorysettings.New())
	store := &rebateTestStore{}
	service := affiliateapp.NewService(store, nil, nil, nil, nil, settings)
	router := gin.New()
	settingshttp.RegisterAdminAffiliateRoutes(router.Group("/admin"), settingshttp.NewAffiliateHandler(settings))
	affiliatehttp.RegisterPublicRoutes(router.Group("/public"), affiliatehttp.NewHandler(service))
	call := func(method, url string, body any, code int, reseller bool) map[string]any {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, url, bytes.NewReader(payload))
		if reseller {
			tenant := resellercontract.ResellerTenantContext("test.example", 1, 2, "")
			req = req.WithContext(resellercontract.WithTenantContext(req.Context(), tenant))
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var result struct {
			Code int            `json:"status_code"`
			Data map[string]any `json:"data"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &result) != nil || result.Code != code {
			t.Fatalf("%s %s want %d, got %d %s", method, url, code, rec.Code, rec.Body.String())
		}
		return result.Data
	}
	get := func(path string) map[string]any { return call("GET", path, nil, 0, false) }
	cfg := get(admin)
	if cfg["enabled"] != false || cfg["interval_ms"] != float64(4500) || cfg["position"] != "middle" || cfg["max_items"] != float64(10) {
		t.Fatalf("unsafe defaults: %v", cfg)
	}
	spot := cfg["spotlight"].(map[string]any)
	if len(spot) != 8 || spot["mode"] != "stage" || spot["rotate"] != true ||
		spot["interval_ms"] != float64(10000) || spot["page_size"] != float64(3) ||
		spot["invite_enabled"] != true || spot["invite_image"] != "" || spot["invite_path"] != "/me/affiliate" {
		t.Fatalf("unexpected spotlight defaults: %v", spot)
	}
	localized := spot["copy"].(map[string]any)
	for _, lang := range []string{"zh-CN", "zh-TW", "en-US"} {
		fields := localized[lang].(map[string]any)
		for _, key := range []string{"title", "earned", "anonymous", "invite", "share", "how", "guide", "description", "go"} {
			if fields[key] != "" {
				t.Fatalf("missing or nonempty copy %s.%s", lang, key)
			}
		}
	}
	assertOff := func() {
		t.Helper()
		current := store.calls
		data := get(public)
		if data["settings"].(map[string]any)["enabled"] != false || len(data["items"].([]any)) != 0 || data["total"] != float64(0) || current != store.calls {
			t.Fatalf("disabled feed read or exposed commissions: %v", data)
		}
		hidden := data["settings"].(map[string]any)["spotlight"].(map[string]any)
		if hidden["invite_enabled"] != false || hidden["invite_image"] != "" ||
			hidden["copy"].(map[string]any)["zh-CN"].(map[string]any)["title"] != "" {
			t.Fatalf("disabled feed exposed invite data: %v", hidden)
		}
	}
	assertOff()
	cfg["enabled"], cfg["style"] = true, "cards"
	spot["mode"], spot["invite_image"] = "side", "/uploads/common/invite.png"
	localized["zh-CN"].(map[string]any)["title"] = "邀请好友"
	call("PUT", admin, cfg, 0, false)
	assertOff() // 返利总开关尚未启用
	if _, err := settings.UpdateAffiliateSetting(settingsintegration.AffiliateSetting{Enabled: true, CommissionRate: 8}); err != nil {
		t.Fatal(err)
	}
	call("GET", public, nil, response.CodeForbidden, true)
	call("GET", public+"?page=2147483647", nil, response.CodeBadRequest, false)
	feed := get(public)
	entry := feed["items"].([]any)[0].(map[string]any)
	if len(entry) != 4 || !regexp.MustCompile("^[A-Z2-7]{4}$").MatchString(entry["alias"].(string)) ||
		entry["confirmed_at"] != "2026-01-02T07:04:00Z" || entry["amount"] != "1.28" || entry["currency"] != "CNY" ||
		feed["total"] != float64(10) || feed["settings"].(map[string]any)["style"] != "cards" ||
		feed["settings"].(map[string]any)["max_items"] != float64(10) {
		t.Fatalf("unexpected public response: %v", feed)
	}
	cfg["show_time"], cfg["show_more"] = false, false
	call("PUT", admin, cfg, 0, false)
	limited := get(public)
	next := limited["items"].([]any)[0].(map[string]any)
	if len(next) != 3 || next["confirmed_at"] != nil || next["alias"] != entry["alias"] || limited["total"] != float64(1) ||
		len(get(public + "?page=2")["items"].([]any)) != 0 || store.calls != 1 {
		t.Fatalf("cached response ignored visibility changes: %v", limited)
	}
	store.empty = true
	// 使用非缓存页大小，确认没有返利记录时仍下发独立的邀请配置。
	empty := get(public + "?page_size=6")
	active := empty["settings"].(map[string]any)["spotlight"].(map[string]any)
	if len(empty["items"].([]any)) != 0 || empty["total"] != float64(0) ||
		active["invite_enabled"] != true || active["mode"] != "side" || active["invite_image"] != spot["invite_image"] ||
		active["copy"].(map[string]any)["zh-CN"].(map[string]any)["title"] != "邀请好友" {
		t.Fatalf("empty feed lost invitation settings: %v", empty)
	}
	spot["invite_path"] = "//invalid.example"
	call("PUT", admin, cfg, response.CodeBadRequest, false)
	if get(admin)["spotlight"].(map[string]any)["invite_path"] != "/me/affiliate" {
		t.Fatal("unsafe invite path overwrote settings")
	}
	spot["invite_path"] = "/me/affiliate"
	spot["mode"] = "activity"
	store.empty = false
	call("PUT", admin, cfg, 0, false)
	home := get(public + "?route=home&page_size=6")
	card := home["settings"].(map[string]any)["spotlight"].(map[string]any)
	record := home["items"].([]any)[0].(map[string]any)
	if card["mode"] != "activity" || card["invite_image"] != spot["invite_image"] || card["invite_enabled"] != true ||
		len(record) != 3 || record["alias"] != entry["alias"] || record["confirmed_at"] != nil || home["total"] != float64(1) {
		t.Fatalf("home activity card lost its settings or anonymous feed restrictions: %v", home)
	}
	// 非首页独立控制展示、翻页、时间和邀请卡，公开响应只包含本页配置。
	product := get(admin)
	product["position"], product["style"], product["show_time"] = "below", "list", true
	pages := map[string]any{"home_enabled": false, "routes": map[string]any{"product-detail": product}}
	cfg["pages"] = pages
	call("PUT", admin, cfg, response.CodeBadRequest, false)
	if get(admin)["pages"] != nil || get(public)["settings"].(map[string]any)["spotlight"].(map[string]any)["mode"] != "activity" {
		t.Fatal("a non-home activity card overwrote the saved home display")
	}
	product["spotlight"].(map[string]any)["mode"] = "side"
	call("PUT", admin, cfg, 0, false)
	assertOff()
	current := store.calls
	if get(public + "?route=cart")["settings"].(map[string]any)["enabled"] != false || store.calls != current {
		t.Fatal("unconfigured route queried rewards")
	}
	detail := get(public + "?route=product-detail")
	display := detail["settings"].(map[string]any)
	if display["style"] != "list" || display["position"] != "below" || display["pages"] != nil || display["spotlight"].(map[string]any)["mode"] != "side" ||
		detail["items"].([]any)[0].(map[string]any)["confirmed_at"] == nil {
		t.Fatalf("route settings not applied: %v", detail)
	}
	delete(cfg, "pages")
	call("PUT", admin, cfg, 0, false)
	assertOff()
	if get(admin)["pages"] == nil {
		t.Fatal("legacy save dropped route settings")
	}
	cfg["pages"] = pages
	cfg["enabled"] = false
	call("PUT", admin, cfg, 0, false)
	assertOff()
	if get(public + "?route=product-detail")["settings"].(map[string]any)["enabled"] != false {
		t.Fatal("route bypassed global switch")
	}
	cfg["style"] = "broken"
	call("PUT", admin, cfg, response.CodeBadRequest, false)
	if get(admin)["style"] != "cards" {
		t.Fatal("bad input overwrote saved configuration")
	}
	if master, err := settings.GetAffiliateSetting(); err != nil || !master.Enabled || master.CommissionRate != 8 {
		t.Fatalf("rebate bar affected affiliate settings: %v %v", master, err)
	}
}

type multiRebateTestStore struct {
	affiliatecontract.Store
	total int
}

func (m *multiRebateTestStore) ListPublicRebates(page, size int) ([]affiliatecontract.PublicRebate, int64, error) {
	offset := (page - 1) * size
	if offset >= m.total {
		return []affiliatecontract.PublicRebate{}, int64(m.total), nil
	}
	end := min(offset+size, m.total)
	rows := make([]affiliatecontract.PublicRebate, 0, end-offset)
	base := time.Date(2026, 1, 2, 15, 0, 0, 0, time.UTC)
	for i := offset; i < end; i++ {
		rows = append(rows, affiliatecontract.PublicRebate{
			AffiliateProfileID: uint(1000 + i),
			OrderID:            uint(2000 + i),
			Amount:             money.FromDecimal(decimal.New(int64(100+i), -2)),
			Currency:           "CNY",
			ConfirmedAt:        base.Add(-time.Duration(i) * time.Minute),
		})
	}
	return rows, int64(m.total), nil
}

func TestRebateBarMaxItemsCapAndPagination(t *testing.T) {
	settings := settingsapp.NewService(memorysettings.New())
	if _, err := settings.UpdateAffiliateSetting(settingsintegration.AffiliateSetting{Enabled: true, CommissionRate: 5}); err != nil {
		t.Fatal(err)
	}
	store := &multiRebateTestStore{total: 19}
	svc := affiliateapp.NewService(store, nil, nil, nil, nil, settings)

	cfg, err := settings.GetRebateBarSetting()
	if err != nil {
		t.Fatal(err)
	}
	cfg.Enabled = true
	raw, _ := json.Marshal(cfg)
	var payload map[string]any
	_ = json.Unmarshal(raw, &payload)
	if _, err := settings.UpdateRebateBarSetting(payload); err != nil {
		t.Fatal(err)
	}

	// Default max_items = 10: page 1 returns 10 items, total=10, page 2 is empty.
	bar, err := svc.GetPublicRebateBar("home", 1, 12)
	if err != nil || len(bar.Items) != 10 || bar.Total != 10 {
		t.Fatalf("expected 10 items and total 10, got len=%d total=%d err=%v", len(bar.Items), bar.Total, err)
	}
	page2, err := svc.GetPublicRebateBar("home", 2, 12)
	if err != nil || len(page2.Items) != 0 {
		t.Fatalf("expected empty page 2 beyond max_items=10, got len=%d err=%v", len(page2.Items), err)
	}

	// Increase max_items = 15: page 1 returns 12 items (total=15), page 2 returns remaining 3 items (total=15).
	payload["max_items"] = 15
	if _, err := settings.UpdateRebateBarSetting(payload); err != nil {
		t.Fatal(err)
	}
	bar, err = svc.GetPublicRebateBar("home", 1, 12)
	if err != nil || len(bar.Items) != 12 || bar.Total != 15 {
		t.Fatalf("expected 12 items and total 15 on page 1, got len=%d total=%d err=%v", len(bar.Items), bar.Total, err)
	}
	page2, err = svc.GetPublicRebateBar("home", 2, 12)
	if err != nil || len(page2.Items) != 3 || page2.Total != 15 {
		t.Fatalf("expected 3 items and total 15 on page 2, got len=%d total=%d err=%v", len(page2.Items), page2.Total, err)
	}
}
