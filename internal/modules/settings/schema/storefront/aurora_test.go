package settingsstorefront

import (
	"testing"

	"github.com/dujiao-next/internal/shared/jsonmap"
)

func TestAuroraConfigNormalizationAndValidation(t *testing.T) {
	raw := map[string]interface{}{
		"hero": map[string]interface{}{
			"badge":              map[string]interface{}{"zh-CN": "正价开通"},
			"title":              map[string]interface{}{"zh-CN": "AI 直充"},
			"hot_category_slugs": []interface{}{"gpt", "", "grok"},
			"trust_badges": []interface{}{
				map[string]interface{}{"icon": "shield", "label": map[string]interface{}{"zh-CN": "账单可查"}},
			},
		},
		"pricing_matrix": map[string]interface{}{
			"enabled":     true,
			"title":       map[string]interface{}{"zh-CN": "热门 AI 订阅实时比价矩阵"},
			"footer_note": map[string]interface{}{"zh-CN": "报价即结算价，无手续费叠加"},
		},
		"welcome_modal": map[string]interface{}{
			"enabled":  true,
			"version":  "2026-12",
			"cta_href": "/products",
		},
		"floating_support": map[string]interface{}{
			"enabled":      true,
			"qr_image_url": "/uploads/qr.png",
			"action_url":   "https://example.com/support",
		},
	}

	normalized := NormalizeAuroraConfig(raw)
	if field := ValidateAuroraConfigField(normalized); field != "" {
		t.Fatalf("expected valid aurora_config, got invalid field %q", field)
	}
	matrixMap := normalized["pricing_matrix"].(map[string]interface{})
	footerNoteMap := matrixMap["footer_note"].(map[string]interface{})
	if footerNoteMap["zh-CN"] != "报价即结算价，无手续费叠加" {
		t.Fatalf("expected pricing_matrix.footer_note to be preserved, got %+v", footerNoteMap)
	}

	bad := NormalizeAuroraConfig(map[string]interface{}{
		"welcome_modal": map[string]interface{}{
			"enabled":  true,
			"cta_href": "javascript:alert(1)",
		},
	})
	if field := ValidateAuroraConfigField(bad); field != "aurora_welcome_cta_href" {
		t.Fatalf("expected aurora_welcome_cta_href for javascript URL, got %q", field)
	}

	validTheme := NormalizeAuroraConfig(map[string]interface{}{
		"theme": map[string]interface{}{
			"preset":    "Emerald",
			"primary":   "#10A37F",
			"secondary": "#059669",
		},
	})
	if field := ValidateAuroraConfigField(validTheme); field != "" {
		t.Fatalf("expected valid theme config, got invalid field %q", field)
	}
	themeMap := validTheme["theme"].(map[string]interface{})
	if themeMap["preset"] != "emerald" || themeMap["primary"] != "#10a37f" {
		t.Fatalf("expected lowercased theme values, got %+v", themeMap)
	}

	badThemeColor := NormalizeAuroraConfig(map[string]interface{}{
		"theme": map[string]interface{}{
			"preset":  "custom",
			"primary": "red;background:url(x)",
		},
	})
	if field := ValidateAuroraConfigField(badThemeColor); field != "aurora_theme_primary" {
		t.Fatalf("expected aurora_theme_primary for invalid hex, got %q", field)
	}

	badThemePreset := NormalizeAuroraConfig(map[string]interface{}{
		"theme": map[string]interface{}{
			"preset": "unknown-preset",
		},
	})
	if field := ValidateAuroraConfigField(badThemePreset); field != "aurora_theme_preset" {
		t.Fatalf("expected aurora_theme_preset for invalid preset, got %q", field)
	}
}

func TestStorefrontTutorialsNormalizationAndValidation(t *testing.T) {
	valid := NormalizeStorefrontTutorialsJSON(jsonmap.JSON{
		"items": []interface{}{
			map[string]interface{}{
				"slug":         "ChatGPT-Plus-Redeem",
				"title":        map[string]interface{}{"zh-CN": "兑换教程"},
				"video_url":    "https://cdn.example.com/guide.mp4",
				"poster_url":   "/uploads/poster.jpg",
				"is_published": true,
				"chapters": []interface{}{
					map[string]interface{}{"title": map[string]interface{}{"zh-CN": "获取 Session"}, "start_seconds": 15, "duration_label": "0:30"},
				},
				"steps": []interface{}{
					map[string]interface{}{"title": map[string]interface{}{"zh-CN": "打开链接"}, "timestamp_seconds": 15, "copy_value": "https://chatgpt.com/api/auth/session"},
				},
				"faqs": []interface{}{
					map[string]interface{}{"q": map[string]interface{}{"zh-CN": "失败怎么办？"}, "a": map[string]interface{}{"zh-CN": "免费重试"}},
				},
			},
		},
	})
	if field := ValidateStorefrontTutorialsField(valid); field != "" {
		t.Fatalf("expected valid tutorials, got invalid field %q", field)
	}
	items := valid["items"].([]interface{})
	first := items[0].(map[string]interface{})
	if first["slug"] != "chatgpt-plus-redeem" {
		t.Fatalf("expected lowercase slug, got %v", first["slug"])
	}

	dup := NormalizeStorefrontTutorialsJSON(jsonmap.JSON{
		"items": []interface{}{
			map[string]interface{}{"slug": "guide-1", "video_url": "https://cdn.example.com/a.mp4"},
			map[string]interface{}{"slug": "guide-1", "video_url": "https://cdn.example.com/b.mp4"},
		},
	})
	if field := ValidateStorefrontTutorialsField(dup); field != "tutorial_slug_duplicate" {
		t.Fatalf("expected tutorial_slug_duplicate, got %q", field)
	}

	unsafe := NormalizeStorefrontTutorialsJSON(jsonmap.JSON{
		"items": []interface{}{
			map[string]interface{}{"slug": "guide-bad", "video_url": "javascript:alert(1)"},
		},
	})
	if field := ValidateStorefrontTutorialsField(unsafe); field != "tutorial_video_url" {
		t.Fatalf("expected tutorial_video_url, got %q", field)
	}
}

func TestInvoiceConfigNormalization(t *testing.T) {
	def := DefaultInvoiceConfig()
	if def.Enabled || !def.ShowMenuEntry || def.SurchargeRatePercent != 10 || def.SpecialSurchargeRatePercent != 10 || def.MinAmount != 0 {
		t.Fatalf("unexpected default invoice config: %+v", def)
	}
	clamped := DecodeInvoiceConfig(map[string]interface{}{
		"enabled":                true,
		"surcharge_rate_percent": 150.556,
		"min_amount":             -20,
		"notes":                  map[string]interface{}{"zh-CN": "开票说明"},
	})
	if !clamped.Enabled || !clamped.ShowMenuEntry || clamped.SurchargeRatePercent != 99.99 || clamped.SpecialSurchargeRatePercent != 99.99 || clamped.MinAmount != 0 {
		t.Fatalf("unexpected clamped invoice config: %+v", clamped)
	}
	distinct := DecodeInvoiceConfig(map[string]interface{}{
		"enabled":                        true,
		"surcharge_rate_percent":         6,
		"special_surcharge_rate_percent": 13,
	})
	if distinct.SurchargeRatePercent != 6 || distinct.SpecialSurchargeRatePercent != 13 {
		t.Fatalf("expected distinct normal/special rates 6/13, got %+v", distinct)
	}
	if clamped.Notes["zh-CN"] != "开票说明" {
		t.Fatalf("expected localized note, got %+v", clamped.Notes)
	}
}

func TestInvoicePremiumRateNormalization(t *testing.T) {
	for _, tc := range []struct {
		input any
		want  float64
	}{
		{nil, 0}, {"invalid", 0}, {"NaN", 0}, {-1, 0}, {"7.256", 7.26}, {100, 100}, {101, 100},
	} {
		raw := map[string]interface{}{"surcharge_rate_percent": 6, "special_surcharge_rate_percent": 13}
		if tc.input != nil {
			raw["premium_rate_percent"] = tc.input
		}
		normalized := NormalizeInvoiceConfig(raw)
		cfg := DecodeInvoiceConfig(normalized)
		if normalized["premium_rate_percent"] != tc.want || cfg.PremiumRatePercent != tc.want ||
			cfg.SurchargeRatePercent != 6 || cfg.SpecialSurchargeRatePercent != 13 {
			t.Errorf("input %v: unexpected invoice rates %+v", tc.input, cfg)
		}
	}
}

func TestInvoicePremiumMaxAmountNormalization(t *testing.T) {
	for _, tc := range []struct {
		input any
		want  float64
	}{
		{nil, 0}, {"invalid", 0}, {"NaN", 0}, {-1, 0}, {0, 0}, {"123.456", 123.46}, {100000001, 100000000},
	} {
		raw := map[string]any{"premium_rate_percent": 5}
		if tc.input != nil {
			raw["premium_max_amount"] = tc.input
		}
		normalized := NormalizeInvoiceConfig(raw)
		cfg := DecodeInvoiceConfig(normalized)
		if normalized["premium_max_amount"] != tc.want || cfg.PremiumMaxAmount != tc.want || cfg.PremiumRatePercent != 5 {
			t.Errorf("input %v: unexpected invoice config %+v", tc.input, cfg)
		}
	}
}

func TestInvoiceMenuEntryIsIndependentOfInvoicing(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		for _, showMenu := range []bool{false, true} {
			raw := map[string]interface{}{"enabled": enabled, "show_menu_entry": showMenu, "surcharge_rate_percent": 6, "special_surcharge_rate_percent": 13, "min_amount": 100}
			cfg := DecodeInvoiceConfig(raw)
			if cfg.Enabled != enabled || cfg.ShowMenuEntry != showMenu || cfg.SurchargeRatePercent != 6 || cfg.SpecialSurchargeRatePercent != 13 || cfg.MinAmount != 100 {
				t.Fatalf("unexpected normalized config: %+v", cfg)
			}
			normalized := NormalizeInvoiceConfig(raw)
			if normalized["show_menu_entry"] != showMenu || normalized["enabled"] != enabled {
				t.Fatalf("menu and billing flags must round-trip independently: %#v", normalized)
			}
		}
	}
}
