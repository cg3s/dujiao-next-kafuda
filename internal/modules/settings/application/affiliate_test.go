package settingsapp

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/dujiao-next/internal/constants"
	settingscontract "github.com/dujiao-next/internal/modules/settings/contract"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

func rebateBarPayload(t *testing.T, cfg settingscontract.RebateBarSetting) jsonmap.JSON {
	t.Helper()
	buf, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	var raw jsonmap.JSON
	if err := json.Unmarshal(buf, &raw); err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestRebateBarSpotlightLegacyFallbackAndPersistence(t *testing.T) {
	repo := newMockSettingRepo()
	svc := NewService(repo)
	template := map[string]any{"rebate_dock": false}
	repo.store[constants.SettingKeySiteConfig] = jsonmap.JSON{"spotlight_config": template}
	defaults := settingscontract.DefaultRebateBarSetting()
	off, err := svc.GetRebateBarSetting()
	if err != nil || off.Enabled || off.Spotlight.Mode != "inline" || len(repo.store) != 1 {
		t.Fatalf("missing config must remain disabled with read-only fallback: %+v %v", off, err)
	}

	legacy := rebateBarPayload(t, defaults)
	delete(legacy, "spotlight")
	delete(legacy, "max_items")
	legacy["enabled"], legacy["effect"] = true, "none"
	repo.store[constants.SettingKeyAffiliateRebateBar] = legacy
	got, err := svc.GetRebateBarSetting()
	if err != nil || !got.Enabled || got.Spotlight.Mode != "inline" || got.Spotlight.Rotate || len(legacy) != 10 {
		t.Fatalf("legacy disabled motion and inline mode not respected: %+v %v", got, err)
	}
	delete(template, "rebate_dock")
	legacy["effect"] = "fade"
	if got, err := svc.GetRebateBarSetting(); err != nil || got.Spotlight != defaults.Spotlight {
		t.Fatalf("legacy default mode or rotation: %+v %v", got, err)
	}

	template["rebate_dock"] = false
	want := defaults
	want.Enabled = true
	want.Effect = "none"
	want.Spotlight.Mode = "side"
	want.Spotlight.IntervalMS = 30000
	want.Spotlight.PageSize = 6
	want.Spotlight.InviteImage = "/uploads/common/2026/12/card-123.webp"
	want.Spotlight.InvitePath = "/me/affiliate?from=邀约&tab=1#details"
	want.Spotlight.Copy.ZHCN.Title = strings.Repeat("返", 80)
	want.Spotlight.Copy.ZHTW.Description = strings.Repeat("獎", 500)
	want.Spotlight.Copy.ENUS.Go = "Join"
	if saved, err := svc.UpdateRebateBarSetting(rebateBarPayload(t, want)); err != nil || saved != want {
		t.Fatalf("new config was not saved: %+v %v", saved, err)
	}
	if got, err := NewService(repo).GetRebateBarSetting(); err != nil || got != want {
		t.Fatalf("independent config should take precedence: %+v %v", got, err)
	}
	if saved, err := svc.UpdateRebateBarSetting(legacy); err != nil || saved.Spotlight != want.Spotlight || saved.Effect != "fade" {
		t.Fatalf("legacy update lost spotlight options: %+v %v", saved, err)
	}
	if site := repo.store[constants.SettingKeySiteConfig]; len(site) != 1 || site["spotlight_config"].(map[string]any)["rebate_dock"] != false || len(legacy) != 10 {
		t.Fatalf("update mutated unrelated settings or input: %+v %+v", site, legacy)
	}
}

func TestRebateBarRoutes(t *testing.T) {
	svc := NewService(newMockSettingRepo())
	raw := rebateBarPayload(t, settingscontract.DefaultRebateBarSetting())
	raw["enabled"] = true
	raw["spotlight"].(map[string]any)["mode"] = "activity"
	page := rebateBarPayload(t, settingscontract.DefaultRebateBarSetting())
	page["position"], page["enabled"] = "above", true
	routes := map[string]any{"products": page}
	raw["pages"] = map[string]any{"home_enabled": false, "routes": routes}
	got, err := svc.UpdateRebateBarSetting(raw)
	if err != nil || got.DisplayFor("home").Enabled || !got.DisplayFor("products").Enabled || strings.Join(got.EnabledRoutes(), ",") != "products" {
		t.Fatalf("unexpected route settings: %+v, %v", got, err)
	}
	reject := func() {
		t.Helper()
		if _, err := svc.UpdateRebateBarSetting(raw); !errors.Is(err, settingscontract.ErrInvalidRebateBar) {
			t.Fatalf("accepted malformed route settings: %v", raw)
		}
	}
	for _, key := range []string{"home", "admin-user-view", "/orders/123", "not-found", "__proto__"} {
		routes[key] = page
		reject()
		delete(routes, key)
	}
	page["position"] = "middle"
	reject()
	page["position"] = "below"
	page["spotlight"].(map[string]any)["mode"] = "activity"
	reject()
	page["spotlight"].(map[string]any)["mode"] = "inline"
	page["pages"] = map[string]any{}
	reject()
	delete(page, "pages")
	page["spotlight"].(map[string]any)["invite_path"] = "//invalid.example"
	reject()
	raw["pages"] = map[string]any{"home_enabled": true, "routes": map[string]any{}}
	got, err = svc.UpdateRebateBarSetting(raw)
	if err != nil || !got.DisplayFor("").Enabled || got.DisplayFor("home").Spotlight.Mode != "activity" || got.DisplayFor("products").Enabled {
		t.Fatal("explicit route removal failed")
	}
	delete(raw, "spotlight")
	delete(raw, "pages")
	if saved, err := svc.UpdateRebateBarSetting(raw); err != nil || saved.DisplayFor("").Spotlight.Mode != "activity" {
		t.Fatalf("legacy update lost the home activity card: %+v %v", saved, err)
	}
}

func TestRebateBarSpotlightRejectsMalformedInput(t *testing.T) {
	repo := newMockSettingRepo()
	svc := NewService(repo)
	cfg := settingscontract.DefaultRebateBarSetting()
	cfg.Enabled = true
	for key, values := range map[string][]any{
		"spotlight":                        {nil, true, map[string]any{}},
		"spotlight.extra":                  {1},
		"spotlight.mode":                   {"footer", true, nil},
		"spotlight.rotate":                 {0, "true", nil},
		"spotlight.interval_ms":            {2999, 3001, 30500, 4500.5, "3000"},
		"spotlight.page_size":              {0, 5, 7, 13, 3.1},
		"spotlight.invite_enabled":         {"false", 1, nil},
		"spotlight.invite_image":           {nil, "https://outside.example/a.png", "/uploads/a.svg", "/uploads/../a.png", "/uploads/a.png?next", "/uploads/%2e%2e/a.jpg", "/uploads//a.png"},
		"spotlight.invite_path":            {nil, "", "relative", "https://outside.example", "//outside.example", "/a//b", "/a\\b", "/a/../b", "/%2e%2e/b", "/%252e%252e/b", "/%2Foutside", "/%5coutside", "/%zz", "/?x=%0a", "/a\tb"},
		"spotlight.copy":                   {nil, []any{}},
		"spotlight.copy.de-DE":             {map[string]any{}},
		"spotlight.copy.zh-TW":             {nil, false},
		"spotlight.copy.zh-CN.title":       {nil, 1, strings.Repeat("字", 81)},
		"spotlight.copy.zh-CN.description": {strings.Repeat("文", 501)},
		"spotlight.copy.en-US.unknown":     {""},
	} {
		for _, value := range values {
			raw := rebateBarPayload(t, cfg)
			obj := map[string]any(raw)
			keys := strings.Split(key, ".")
			for _, field := range keys[:len(keys)-1] {
				obj = obj[field].(map[string]any)
			}
			obj[keys[len(keys)-1]] = value
			if _, err := svc.UpdateRebateBarSetting(raw); !errors.Is(err, settingscontract.ErrInvalidRebateBar) {
				t.Fatalf("accepted %s=%v: %v", key, value, err)
			}
		}
	}
	raw := rebateBarPayload(t, cfg)
	delete(raw["spotlight"].(map[string]any)["copy"].(map[string]any)["en-US"].(map[string]any), "share")
	if _, err := svc.UpdateRebateBarSetting(raw); !errors.Is(err, settingscontract.ErrInvalidRebateBar) || len(repo.store) != 0 {
		t.Fatalf("invalid settings saved: %+v %v", repo.store, err)
	}
	repo.store[constants.SettingKeyAffiliateRebateBar] = raw
	if got, err := svc.GetRebateBarSetting(); err != nil || got != settingscontract.DefaultRebateBarSetting() {
		t.Fatalf("malformed nested storage must fail closed: %+v %v", got, err)
	}
}

func TestRebateBarSettingsAreValidatedBeforeWriting(t *testing.T) {
	repo := newMockSettingRepo()
	svc := NewService(repo)
	raw := jsonmap.JSON{
		"enabled": true, "position": " above ", "style": "list", "effect": "left",
		"interval_ms": 3000, "color": "purple", "radius": 0,
		"show_avatar": false, "show_time": true, "show_more": false,
	}
	want, err := svc.UpdateRebateBarSetting(raw)
	if err != nil || !want.Enabled || want.Position != "above" || want.ShowMore || want.Radius != 0 {
		t.Fatalf("save settings: %+v %v", want, err)
	}
	for key, values := range map[string][]any{
		"position": {"footer"}, "style": {"inline"}, "effect": {"bounce"}, "color": {"url()"},
		"interval_ms": {0, 2999, 3001, 12500}, "radius": {-1, 25, 0.5},
		"max_items": {0, -5, 101, 10.5, "10", nil},
		"enabled":   {"true", 1, nil}, "show_time": {nil}, "extra": {"value"},
	} {
		for _, v := range values {
			data := settingscontract.NormalizeRebateBarJSON(raw)
			data[key] = v
			if _, err := svc.UpdateRebateBarSetting(data); !errors.Is(err, settingscontract.ErrInvalidRebateBar) {
				t.Fatalf("accepted %s=%v: %v", key, v, err)
			}
		}
	}
	if got, err := svc.GetRebateBarSetting(); err != nil || got != want {
		t.Fatalf("expected previous configuration: %+v %v", got, err)
	}
	repo.store[constants.SettingKeyAffiliateRebateBar] = jsonmap.JSON{"enabled": true}
	if got, err := svc.GetRebateBarSetting(); err != nil || got != settingscontract.DefaultRebateBarSetting() {
		t.Fatalf("malformed storage must fail closed: %+v %v", got, err)
	}
}

func TestGetAffiliateSettingFallback(t *testing.T) {
	repo := newMockSettingRepo()
	svc := NewService(repo)

	setting, err := svc.GetAffiliateSetting()
	if err != nil {
		t.Fatalf("get affiliate setting failed: %v", err)
	}
	if setting.Enabled {
		t.Fatalf("expected default enabled false")
	}
	if setting.CommissionRate != 0 {
		t.Fatalf("expected default commission rate 0, got %v", setting.CommissionRate)
	}
	if setting.ConfirmDays != 0 {
		t.Fatalf("expected default confirm days 0, got %d", setting.ConfirmDays)
	}
	if setting.MinWithdrawAmount != 0 {
		t.Fatalf("expected default min withdraw amount 0, got %v", setting.MinWithdrawAmount)
	}
	if len(setting.WithdrawChannels) != 0 {
		t.Fatalf("expected default withdraw channels empty, got %v", setting.WithdrawChannels)
	}
	if !setting.WalletTransferEnabled || setting.MinWalletTransferAmount != 0.01 || setting.WalletTransferBonusPercent != 0 {
		t.Fatalf("unexpected default wallet transfer rules: %+v", setting)
	}
}

func TestAffiliateWalletTransferSettings(t *testing.T) {
	repo := newMockSettingRepo()
	repo.store[constants.SettingKeyAffiliateConfig] = jsonmap.JSON{"enabled": true, "min_withdraw_amount": 80}
	svc := NewService(repo)
	setting, err := svc.GetAffiliateSetting()
	if err != nil || !setting.WalletTransferEnabled || setting.MinWalletTransferAmount != 0.01 || setting.WalletTransferBonusPercent != 0 {
		t.Fatalf("legacy wallet transfer defaults: %+v %v", setting, err)
	}
	setting.WalletTransferEnabled = false
	setting.MinWalletTransferAmount = 12.34
	setting.WalletTransferBonusPercent = 5.25
	if _, err := svc.UpdateAffiliateSetting(setting); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateAffiliateSetting(settingsintegration.AffiliateSetting{Enabled: true, MinWithdrawAmount: 88}); err != nil {
		t.Fatal(err)
	}
	got, err := svc.GetAffiliateSetting()
	if err != nil || got.WalletTransferEnabled || got.MinWalletTransferAmount != 12.34 || got.WalletTransferBonusPercent != 5.25 || got.MinWithdrawAmount != 88 {
		t.Fatalf("legacy update changed wallet transfer settings: %+v %v", got, err)
	}

	setting.WalletTransferEnabled = true
	setting.WalletTransferBonusPercent = 100
	if _, err := svc.UpdateAffiliateSetting(setting); err != nil {
		t.Fatal(err)
	}
	for _, amount := range []float64{0, -1, 1.001, math.NaN(), math.Inf(1)} {
		invalid := setting
		invalid.MinWalletTransferAmount = amount
		if _, err := svc.UpdateAffiliateSetting(invalid); !errors.Is(err, settingsintegration.ErrAffiliateConfigInvalid) {
			t.Fatalf("accepted minimum %v: %v", amount, err)
		}
	}
	for _, percent := range []float64{-1, 100.01, 4.567, math.NaN(), math.Inf(1)} {
		invalid := setting
		invalid.WalletTransferBonusPercent = percent
		if _, err := svc.UpdateAffiliateSetting(invalid); !errors.Is(err, settingsintegration.ErrAffiliateConfigInvalid) {
			t.Fatalf("accepted bonus %v: %v", percent, err)
		}
	}
	got, err = svc.GetAffiliateSetting()
	if err != nil || !got.WalletTransferEnabled || got.MinWalletTransferAmount != 12.34 || got.WalletTransferBonusPercent != 100 {
		t.Fatalf("invalid request overwrote rules: %+v %v", got, err)
	}
}

func TestUpdateAffiliateSettingNormalize(t *testing.T) {
	repo := newMockSettingRepo()
	svc := NewService(repo)

	setting, err := svc.UpdateAffiliateSetting(settingsintegration.AffiliateSetting{
		Enabled:           true,
		CommissionRate:    123.456,
		ConfirmDays:       -10,
		MinWithdrawAmount: -100.239,
		WithdrawChannels:  []string{"  usdt  ", "USDT", "", "paypal"},
	})
	if err != nil {
		t.Fatalf("update affiliate setting failed: %v", err)
	}
	if !setting.Enabled {
		t.Fatalf("expected enabled true")
	}
	if setting.CommissionRate != 100 {
		t.Fatalf("expected commission rate clamp to 100, got %v", setting.CommissionRate)
	}
	if setting.ConfirmDays != 0 {
		t.Fatalf("expected confirm days clamp to 0, got %d", setting.ConfirmDays)
	}
	if setting.MinWithdrawAmount != 0 {
		t.Fatalf("expected min withdraw amount clamp to 0, got %v", setting.MinWithdrawAmount)
	}
	if len(setting.WithdrawChannels) != 2 {
		t.Fatalf("expected 2 withdraw channels, got %v", setting.WithdrawChannels)
	}
	if setting.WithdrawChannels[0] != "usdt" || setting.WithdrawChannels[1] != "paypal" {
		t.Fatalf("unexpected withdraw channels: %v", setting.WithdrawChannels)
	}

	saved, ok := repo.store[constants.SettingKeyAffiliateConfig]
	if !ok {
		t.Fatalf("expected affiliate setting saved")
	}
	if saved["commission_rate"] != 100.0 {
		t.Fatalf("expected saved commission rate 100, got %v", saved["commission_rate"])
	}
}
