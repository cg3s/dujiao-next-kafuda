package settingsstorefront

import "testing"

func TestCookieConsentConfigNormalization(t *testing.T) {
	def := DefaultCookieConsentConfig()
	if !def.Enabled || def.Version != 1 || def.DefaultScripts != "analytics" {
		t.Fatalf("unexpected default cookie consent config: %+v", def)
	}

	decoded := DecodeCookieConsentConfig(map[string]interface{}{
		"enabled":         false,
		"version":         "1200",
		"default_scripts": "MARKETING",
		"title":           map[string]interface{}{"zh-CN": "隐私与 Cookie 设置", "en-US": "Privacy & Cookies"},
		"description":     map[string]interface{}{"zh-CN": "自定义说明"},
	})
	if decoded.Enabled || decoded.Version != 999 || decoded.DefaultScripts != "marketing" {
		t.Fatalf("unexpected decoded cookie consent config: %+v", decoded)
	}
	if decoded.Title["zh-CN"] != "隐私与 Cookie 设置" || decoded.Description["zh-CN"] != "自定义说明" {
		t.Fatalf("unexpected localized fields: %+v", decoded)
	}

	fallback := NormalizeCookieConsentConfig(map[string]interface{}{
		"version":         0,
		"default_scripts": "invalid",
	})
	if fallback["enabled"] != true || fallback["version"] != 1 || fallback["default_scripts"] != "analytics" {
		t.Fatalf("unexpected fallback normalized config: %#v", fallback)
	}
}
