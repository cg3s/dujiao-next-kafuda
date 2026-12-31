package settingsstorefront

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/dujiao-next/internal/constants"
	settingsvalue "github.com/dujiao-next/internal/modules/settings/schema/value"
)

const (
	spotlightDefaultHeaderMaxProducts = 4
	spotlightMinHeaderMaxProducts     = 1
	spotlightMaxHeaderMaxProducts     = 6
	spotlightMaxPinnedSlugs           = 12
	spotlightMaxTutorialLinks         = 30
	spotlightMaxTagStyles             = 30
)

var spotlightSlugPattern = regexp.MustCompile(`^[\pL\pN][\pL\pN._-]{0,119}$`)
var spotlightHexColorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

var spotlightTagStyleAllowlist = map[string]struct{}{
	"neutral":         {},
	"restriction":     {},
	"benefit":         {},
	"feature_solid":   {},
	"feature_ring":    {},
	"feature_outline": {},
	"pill_soft":       {},
	"pill_solid":      {},
}

var spotlightTagIconAllowlist = map[string]struct{}{
	"zap":          {},
	"timer":        {},
	"shield_check": {},
	"tag":          {},
	"check_circle": {},
	"sparkles":     {},
	"flame":        {},
	"crown":        {},
	"headphones":   {},
	"lock":         {},
	"none":         {},
}

func normalizeSpotlightHexColor(raw interface{}) string {
	val, _ := raw.(string)
	val = strings.TrimSpace(val)
	if !spotlightHexColorPattern.MatchString(val) {
		return ""
	}
	return strings.ToLower(val)
}

func normalizeSpotlightSlug(raw interface{}) string {
	slug, _ := raw.(string)
	slug = strings.TrimSpace(slug)
	if !spotlightSlugPattern.MatchString(slug) {
		return ""
	}
	return slug
}

func parseSpotlightBoolDefault(raw interface{}, fallback bool) bool {
	if raw == nil {
		return fallback
	}
	return settingsvalue.ParseBool(raw)
}

func parseSpotlightIntClamped(raw interface{}, minVal, maxVal, fallback int) int {
	var parsed int
	var ok bool
	switch v := raw.(type) {
	case int:
		parsed, ok = v, true
	case int64:
		parsed, ok = int(v), true
	case float64:
		parsed, ok = int(v), true
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			parsed, ok = n, true
		}
	}
	if !ok {
		return fallback
	}
	if parsed < minVal {
		return minVal
	}
	if parsed > maxVal {
		return maxVal
	}
	return parsed
}

func normalizeSpotlightLocalizedShort(raw interface{}, maxRunes int) map[string]interface{} {
	out := make(map[string]interface{}, len(constants.SupportedLocales))
	for _, lang := range constants.SupportedLocales {
		out[lang] = ""
	}
	rec, ok := raw.(map[string]interface{})
	if !ok {
		return out
	}
	for _, lang := range constants.SupportedLocales {
		out[lang] = normalizeAuroraTextLimit(rec[lang], maxRunes)
	}
	return out
}

func normalizeSpotlightTagStyles(raw interface{}) []interface{} {
	items, _ := raw.([]interface{})
	styles := make([]interface{}, 0)
	seen := make(map[[2]string]bool)
	for _, rawItem := range items {
		item, _ := rawItem.(map[string]interface{})
		tag := normalizeAuroraTextLimit(item["tag"], 64)
		slug := normalizeSpotlightSlug(item["product_slug"])
		// 无效的商品范围不能退化成全站规则。
		if tag == "" || (slug == "" && item["product_slug"] != nil && item["product_slug"] != "") {
			continue
		}
		key := [2]string{slug, tag}
		if seen[key] {
			continue
		}
		seen[key] = true
		style, _ := item["style"].(string)
		style = strings.TrimSpace(style)
		if _, ok := spotlightTagStyleAllowlist[style]; !ok {
			style = "neutral"
		}
		icon, _ := item["icon"].(string)
		icon = strings.TrimSpace(icon)
		if _, ok := spotlightTagIconAllowlist[icon]; !ok {
			icon = ""
		}
		iconColor := normalizeSpotlightHexColor(item["icon_color"])
		textColor := normalizeSpotlightHexColor(item["text_color"])
		entry := map[string]interface{}{
			"tag":          tag,
			"product_slug": slug,
			"style":        style,
			"description":  normalizeSpotlightLocalizedShort(item["description"], 160),
		}
		if icon != "" {
			entry["icon"] = icon
		}
		if iconColor != "" {
			entry["icon_color"] = iconColor
		}
		if textColor != "" {
			entry["text_color"] = textColor
		}
		styles = append(styles, entry)
		if len(styles) >= spotlightMaxTagStyles {
			break
		}
	}
	return styles
}

// 两套模板共用商品展示规则，各自保留独立的教程格式与配置值。
func normalizeCatalogOptions(cfg map[string]interface{}) map[string]interface{} {
	pinned := make([]interface{}, 0)
	seenPinned := make(map[string]struct{})
	if rawPinned, ok := cfg["pinned_product_slugs"].([]interface{}); ok {
		for _, item := range rawPinned {
			slug := normalizeSpotlightSlug(item)
			if slug == "" {
				continue
			}
			key := strings.ToLower(slug)
			if _, exists := seenPinned[key]; exists {
				continue
			}
			seenPinned[key] = struct{}{}
			pinned = append(pinned, slug)
			if len(pinned) >= spotlightMaxPinnedSlugs {
				break
			}
		}
	}

	detailsMode := strings.ToLower(normalizeAuroraTextLimit(cfg["details_display_mode"], 20))
	if detailsMode != "drawer" && detailsMode != "inline" {
		detailsMode = "drawer"
	}

	activitiesPosition := strings.ToLower(normalizeAuroraTextLimit(cfg["activities_position"], 20))
	if activitiesPosition != "top" && activitiesPosition != "bottom" && activitiesPosition != "menu" && activitiesPosition != "hidden" {
		activitiesPosition = "top"
	}

	out := map[string]interface{}{
		"default_product_slug":    normalizeSpotlightSlug(cfg["default_product_slug"]),
		"header_max_products":     parseSpotlightIntClamped(cfg["header_max_products"], spotlightMinHeaderMaxProducts, spotlightMaxHeaderMaxProducts, spotlightDefaultHeaderMaxProducts),
		"pinned_product_slugs":    pinned,
		"show_all_products_entry": parseSpotlightBoolDefault(cfg["show_all_products_entry"], true),
		"hide_empty_categories":   parseSpotlightBoolDefault(cfg["hide_empty_categories"], true),
		"rebate_dock":             parseSpotlightBoolDefault(cfg["rebate_dock"], true),
		"details_display_mode":    detailsMode,
		"activities_position":     activitiesPosition,
		"product_tag_styles":      normalizeSpotlightTagStyles(cfg["product_tag_styles"]),
	}

	if rawPromise, exists := cfg["buy_card_promise"]; exists && rawPromise != nil {
		out["buy_card_promise"] = normalizeSpotlightLocalizedShort(rawPromise, 160)
	}

	return out
}

// NormalizeSpotlightConfig 归一化 Spotlight 聚焦展台模板配置，所有字段均提供安全默认值。
func NormalizeSpotlightConfig(raw interface{}) map[string]interface{} {
	cfg, _ := raw.(map[string]interface{})
	out := normalizeCatalogOptions(cfg)
	tutorialLinks := make([]interface{}, 0)
	if rawLinks, ok := cfg["product_tutorial_links"].([]interface{}); ok {
		for _, itemRaw := range rawLinks {
			item, ok := itemRaw.(map[string]interface{})
			if !ok {
				continue
			}
			productSlug := normalizeSpotlightSlug(item["product_slug"])
			categorySlug := normalizeSpotlightSlug(item["category_slug"])
			tutorialSlug := strings.ToLower(normalizeSpotlightSlug(item["tutorial_slug"]))
			if !tutorialSlugPattern.MatchString(tutorialSlug) || (productSlug == "" && categorySlug == "") {
				continue
			}
			tutorialLinks = append(tutorialLinks, map[string]interface{}{
				"product_slug":  productSlug,
				"category_slug": categorySlug,
				"tutorial_slug": tutorialSlug,
				"title":         normalizeSpotlightLocalizedShort(item["title"], 160),
				"duration":      normalizeAuroraTextLimit(item["duration"], 24),
			})
			if len(tutorialLinks) >= spotlightMaxTutorialLinks {
				break
			}
		}
	}

	out["product_tutorial_links"] = tutorialLinks
	return out
}
