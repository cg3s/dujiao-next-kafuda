package settingsstorefront

import (
	"fmt"
	"strings"
	"testing"
)

func TestNormalizeSpotlightConfigDefaults(t *testing.T) {
	got := NormalizeSpotlightConfig(nil)

	if got["default_product_slug"] != "" {
		t.Fatalf("expected empty default_product_slug, got %v", got["default_product_slug"])
	}
	if got["header_max_products"] != 4 {
		t.Fatalf("expected default header_max_products=4, got %v", got["header_max_products"])
	}
	if got["show_all_products_entry"] != true {
		t.Fatalf("expected show_all_products_entry=true, got %v", got["show_all_products_entry"])
	}
	if got["hide_empty_categories"] != true {
		t.Fatalf("expected hide_empty_categories=true, got %v", got["hide_empty_categories"])
	}
	if got["details_display_mode"] != "drawer" {
		t.Fatalf("expected details_display_mode=drawer, got %v", got["details_display_mode"])
	}
	if _, exists := got["buy_card_promise"]; exists {
		t.Fatalf("expected omitted buy_card_promise to remain unset")
	}
}

func TestNormalizeSpotlightConfigClampingAndSanitization(t *testing.T) {
	raw := map[string]interface{}{
		"default_product_slug":    "  chatgpt  ",
		"header_max_products":     99,
		"pinned_product_slugs":    []interface{}{"chatgpt", "  ", "ChatGPT", "codex-sms"},
		"show_all_products_entry": false,
		"hide_empty_categories":   false,
		"details_display_mode":    "INVALID",
		"buy_card_promise": map[string]interface{}{
			"zh-CN": " 报价即结算价，无手续费 ",
			"en-US": "Final price",
		},
		"product_tutorial_links": []interface{}{
			map[string]interface{}{
				"product_slug":  "chatgpt",
				"tutorial_slug": "chatgpt-plus-recharge",
				"title":         map[string]interface{}{"zh-CN": "2 分钟原号直充教程"},
				"duration":      "02:15",
			},
			map[string]interface{}{
				"product_slug":  "",
				"category_slug": "",
				"tutorial_slug": "orphan-tutorial",
			},
		},
	}

	got := NormalizeSpotlightConfig(raw)

	if got["default_product_slug"] != "chatgpt" {
		t.Fatalf("expected trimmed default_product_slug, got %q", got["default_product_slug"])
	}
	if got["header_max_products"] != 6 {
		t.Fatalf("expected clamped header_max_products=6, got %v", got["header_max_products"])
	}
	pinned, ok := got["pinned_product_slugs"].([]interface{})
	if !ok || len(pinned) != 2 || pinned[0] != "chatgpt" || pinned[1] != "codex-sms" {
		t.Fatalf("expected deduplicated pinned_product_slugs, got %#v", got["pinned_product_slugs"])
	}
	if got["show_all_products_entry"] != false || got["hide_empty_categories"] != false {
		t.Fatalf("expected explicit false toggles preserved, got %#v", got)
	}
	if got["details_display_mode"] != "drawer" {
		t.Fatalf("expected invalid details_display_mode to fall back to drawer, got %v", got["details_display_mode"])
	}
	promise, ok := got["buy_card_promise"].(map[string]interface{})
	if !ok || promise["zh-CN"] != "报价即结算价，无手续费" || promise["en-US"] != "Final price" || promise["zh-TW"] != "" {
		t.Fatalf("unexpected normalized buy_card_promise: %#v", got["buy_card_promise"])
	}
	links, ok := got["product_tutorial_links"].([]interface{})
	if !ok || len(links) != 1 {
		t.Fatalf("expected 1 valid tutorial link, got %#v", got["product_tutorial_links"])
	}
}

func TestSpotlightConfigSlugAndLengthLimits(t *testing.T) {
	pins := []interface{}{"..", "a/b", "a?sku=1", "%23", "https://example.com", strings.Repeat("x", 121)}
	links := []interface{}{
		map[string]interface{}{"product_slug": "../product", "tutorial_slug": "unsafe"},
		map[string]interface{}{"category_slug": "cat", "tutorial_slug": "bad#t=5"},
		map[string]interface{}{"category_slug": "cat", "tutorial_slug": "bad_slug"},
	}
	for i := 0; i < 32; i++ {
		pins = append(pins, fmt.Sprintf("item-%d", i))
		links = append(links, map[string]interface{}{"category_slug": "cat", "tutorial_slug": fmt.Sprintf("Guide-%d", i)})
	}
	got := NormalizeSpotlightConfig(map[string]interface{}{
		"default_product_slug":   "../unsafe",
		"pinned_product_slugs":   pins,
		"product_tutorial_links": links,
		"buy_card_promise":       map[string]interface{}{"zh-CN": strings.Repeat("甲", 161)},
	})
	pinned := got["pinned_product_slugs"].([]interface{})
	tutorials := got["product_tutorial_links"].([]interface{})
	if got["default_product_slug"] != "" || len(pinned) != 12 || pinned[0] != "item-0" {
		t.Fatalf("unexpected slugs: %v", pinned)
	}
	if len(tutorials) != 30 || tutorials[0].(map[string]interface{})["tutorial_slug"] != "guide-0" {
		t.Fatalf("unexpected links: %v", tutorials)
	}
	if got["buy_card_promise"].(map[string]interface{})["zh-CN"] != strings.Repeat("甲", 160) {
		t.Fatal("promise should be limited by rune count")
	}
}
