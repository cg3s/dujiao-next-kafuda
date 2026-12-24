package settingsstorefront

import (
	"fmt"
	"strings"
	"testing"
)

func TestSpotlightTagStyles(t *testing.T) {
	rules := []interface{}{
		nil, "bad", map[string]interface{}{"tag": " "},
		map[string]interface{}{"tag": "限新购", "product_slug": "../unsafe"},
		map[string]interface{}{"tag": " 限新购 ", "style": "restriction", "description": map[string]interface{}{
			"zh-CN": " 限首次购买 ", "en-US": strings.Repeat("a", 161), "fr": "abc",
		}},
		map[string]interface{}{"tag": "限新购", "style": "benefit"},
		map[string]interface{}{"tag": "限新购", "product_slug": " chatgpt ", "style": "unknown"},
	}
	for i := 0; i < 32; i++ {
		rules = append(rules, map[string]interface{}{"tag": fmt.Sprint(i), "style": "benefit"})
	}
	cfg := NormalizeSpotlightConfig(map[string]interface{}{"product_tag_styles": rules})
	got := NormalizeSpotlightConfig(cfg)["product_tag_styles"].([]interface{})
	if len(got) != 30 {
		t.Fatalf("got %d tag styles", len(got))
	}
	first := got[0].(map[string]interface{})
	desc := first["description"].(map[string]interface{})
	if first["tag"] != "限新购" || first["style"] != "restriction" || first["product_slug"] != "" ||
		len(desc) != 3 || desc["zh-CN"] != "限首次购买" || desc["zh-TW"] != "" || desc["en-US"] != strings.Repeat("a", 160) {
		t.Fatalf("unexpected global tag style: %#v", first)
	}
	second := got[1].(map[string]interface{})
	if second["product_slug"] != "chatgpt" || second["style"] != "neutral" || got[2].(map[string]interface{})["style"] != "benefit" {
		t.Fatalf("unexpected scoped or fallback styles: %#v", got[:3])
	}
}

func TestSpotlightTagStylesRichTemplatesAndColors(t *testing.T) {
	raw := map[string]interface{}{
		"product_tag_styles": []interface{}{
			map[string]interface{}{
				"tag":        "自动直充",
				"style":      "feature_solid",
				"icon":       "zap",
				"icon_color": " #10B981 ",
				"text_color": "#1D1D1F",
			},
			map[string]interface{}{
				"tag":        "秒级开通",
				"style":      "feature_ring",
				"icon":       "timer",
				"icon_color": "not-a-color",
				"text_color": "#047857",
			},
			map[string]interface{}{
				"tag":        "失败全额退款",
				"style":      "pill_solid",
				"icon":       "invalid_icon",
				"icon_color": "#10b981",
			},
		},
	}
	got := NormalizeSpotlightConfig(raw)["product_tag_styles"].([]interface{})
	if len(got) != 3 {
		t.Fatalf("expected 3 rules, got %d", len(got))
	}
	r0 := got[0].(map[string]interface{})
	if r0["style"] != "feature_solid" || r0["icon"] != "zap" || r0["icon_color"] != "#10b981" || r0["text_color"] != "#1d1d1f" {
		t.Fatalf("unexpected rule 0: %#v", r0)
	}
	r1 := got[1].(map[string]interface{})
	if r1["style"] != "feature_ring" || r1["icon"] != "timer" || r1["text_color"] != "#047857" {
		t.Fatalf("unexpected rule 1: %#v", r1)
	}
	if _, exists := r1["icon_color"]; exists {
		t.Fatalf("expected invalid icon_color to be dropped, got %#v", r1)
	}
	r2 := got[2].(map[string]interface{})
	if r2["style"] != "pill_solid" || r2["icon_color"] != "#10b981" {
		t.Fatalf("unexpected rule 2: %#v", r2)
	}
	if _, exists := r2["icon"]; exists {
		t.Fatalf("expected invalid icon to be dropped, got %#v", r2)
	}
}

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
	if got["rebate_dock"] != true {
		t.Fatalf("expected rebate_dock=true, got %v", got["rebate_dock"])
	}
	if got["details_display_mode"] != "drawer" {
		t.Fatalf("expected details_display_mode=drawer, got %v", got["details_display_mode"])
	}
	if got["activities_position"] != "top" {
		t.Fatalf("expected activities_position=top, got %v", got["activities_position"])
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
		"activities_position":     "INVALID",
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
	if got["activities_position"] != "top" {
		t.Fatalf("expected invalid activities_position to fall back to top, got %v", got["activities_position"])
	}
	if gotBottom := NormalizeSpotlightConfig(map[string]interface{}{"activities_position": "BOTTOM"}); gotBottom["activities_position"] != "bottom" {
		t.Fatalf("expected activities_position=bottom, got %v", gotBottom["activities_position"])
	}
	if gotMenu := NormalizeSpotlightConfig(map[string]interface{}{"activities_position": "MENU"}); gotMenu["activities_position"] != "menu" {
		t.Fatalf("expected activities_position=menu, got %v", gotMenu["activities_position"])
	}
	if gotHidden := NormalizeSpotlightConfig(map[string]interface{}{"activities_position": "hidden"}); gotHidden["activities_position"] != "hidden" {
		t.Fatalf("expected activities_position=hidden, got %v", gotHidden["activities_position"])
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
