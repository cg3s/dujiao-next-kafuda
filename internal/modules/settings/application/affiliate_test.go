package settingsapp

import (
	"errors"
	"testing"

	"github.com/dujiao-next/internal/constants"
	settingscontract "github.com/dujiao-next/internal/modules/settings/contract"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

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
		"enabled": {"true", 1, nil}, "show_time": {nil}, "extra": {"value"},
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
