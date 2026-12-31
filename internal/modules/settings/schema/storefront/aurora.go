package settingsstorefront

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	settingsvalue "github.com/dujiao-next/internal/modules/settings/schema/value"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

var (
	tutorialSlugPattern       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,79}$`)
	auroraHexColorPattern     = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	auroraAllowedThemePresets = map[string]struct{}{
		"":        {},
		"indigo":  {},
		"emerald": {},
		"ocean":   {},
		"amber":   {},
		"rose":    {},
		"slate":   {},
		"custom":  {},
	}
)

const (
	auroraMaxTrustBadges       = 8
	auroraMaxHotSlugs          = 12
	auroraMaxMatrixTabs        = 8
	auroraMaxSpotlightTiers    = 6
	auroraMaxSpotlightTags     = 8
	auroraMaxTutorialLinks     = 30
	storefrontTutorialsMaxSize = 50
	tutorialChaptersMaxSize    = 30
	tutorialStepsMaxSize       = 40
	tutorialFAQsMaxSize        = 40
)

func normalizeAuroraTextLimit(raw interface{}, maxRunes int) string {
	text, ok := raw.(string)
	if !ok {
		return ""
	}
	trimmed := strings.TrimSpace(text)
	if maxRunes <= 0 || utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	return string([]rune(trimmed)[:maxRunes])
}

func normalizeAuroraLocalizedField(raw interface{}) map[string]interface{} {
	out := make(map[string]interface{}, len(constants.SupportedLocales))
	for _, lang := range constants.SupportedLocales {
		out[lang] = ""
	}
	rec, ok := raw.(map[string]interface{})
	if !ok {
		return out
	}
	for _, lang := range constants.SupportedLocales {
		out[lang] = normalizeAuroraTextLimit(rec[lang], 4000)
	}
	return out
}

func isSafeAuroraHrefValue(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	if strings.HasPrefix(trimmed, "/") {
		return !strings.HasPrefix(trimmed, "//")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	scheme := strings.ToLower(parsed.Scheme)
	return (scheme == "https" || scheme == "http") && parsed.Host != ""
}

func isSafeTutorialMediaURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return true
	}
	if strings.HasPrefix(trimmed, "/uploads/") {
		return !strings.Contains(trimmed, "..")
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	return strings.EqualFold(parsed.Scheme, "https") && parsed.Host != ""
}

func normalizeAuroraStringList(raw interface{}, maxCount, maxRunes int) []string {
	listRaw, ok := raw.([]interface{})
	if !ok {
		return []string{}
	}
	out := make([]string, 0, min(len(listRaw), maxCount))
	for _, item := range listRaw {
		val := normalizeAuroraTextLimit(item, maxRunes)
		if val == "" {
			continue
		}
		out = append(out, val)
		if len(out) >= maxCount {
			break
		}
	}
	return out
}

// NormalizeAuroraConfig 归一化 Aurora 模板视觉与运营配置。
func NormalizeAuroraConfig(raw interface{}) map[string]interface{} {
	cfg, ok := raw.(map[string]interface{})
	if !ok || len(cfg) == 0 {
		return map[string]interface{}{}
	}
	out := normalizeCatalogOptions(cfg)

	if themeRaw, ok := cfg["theme"].(map[string]interface{}); ok {
		out["theme"] = map[string]interface{}{
			"preset":    strings.ToLower(normalizeAuroraTextLimit(themeRaw["preset"], 32)),
			"primary":   strings.ToLower(normalizeAuroraTextLimit(themeRaw["primary"], 16)),
			"secondary": strings.ToLower(normalizeAuroraTextLimit(themeRaw["secondary"], 16)),
		}
	}

	if heroRaw, ok := cfg["hero"].(map[string]interface{}); ok {
		hero := map[string]interface{}{
			"badge":              normalizeAuroraLocalizedField(heroRaw["badge"]),
			"title":              normalizeAuroraLocalizedField(heroRaw["title"]),
			"highlight":          normalizeAuroraLocalizedField(heroRaw["highlight"]),
			"subtitle":           normalizeAuroraLocalizedField(heroRaw["subtitle"]),
			"hot_category_slugs": normalizeAuroraStringList(heroRaw["hot_category_slugs"], auroraMaxHotSlugs, 80),
		}
		if badgesRaw, ok := heroRaw["trust_badges"].([]interface{}); ok {
			badges := make([]map[string]interface{}, 0, min(len(badgesRaw), auroraMaxTrustBadges))
			for _, item := range badgesRaw {
				m, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				badges = append(badges, map[string]interface{}{
					"icon":  normalizeAuroraTextLimit(m["icon"], 40),
					"label": normalizeAuroraLocalizedField(m["label"]),
				})
				if len(badges) >= auroraMaxTrustBadges {
					break
				}
			}
			hero["trust_badges"] = badges
		}
		out["hero"] = hero
	}

	if matrixRaw, ok := cfg["pricing_matrix"].(map[string]interface{}); ok {
		tabs := make([]map[string]interface{}, 0)
		if tabsRaw, ok := matrixRaw["tabs"].([]interface{}); ok {
			for _, item := range tabsRaw {
				m, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				key := normalizeAuroraTextLimit(m["key"], 60)
				if key == "" {
					continue
				}
				collapsible := true
				if rawVal, exists := m["collapsible_credit_group"]; exists {
					collapsible = settingsvalue.ParseBool(rawVal)
				}
				tabs = append(tabs, map[string]interface{}{
					"key":                      key,
					"label":                    normalizeAuroraLocalizedField(m["label"]),
					"category_slug":            normalizeAuroraTextLimit(m["category_slug"], 80),
					"regions":                  normalizeAuroraStringList(m["regions"], 6, 16),
					"collapsible_credit_group": collapsible,
				})
				if len(tabs) >= auroraMaxMatrixTabs {
					break
				}
			}
		}
		enabled := true
		if rawVal, exists := matrixRaw["enabled"]; exists {
			enabled = settingsvalue.ParseBool(rawVal)
		}
		out["pricing_matrix"] = map[string]interface{}{
			"enabled":     enabled,
			"title":       normalizeAuroraLocalizedField(matrixRaw["title"]),
			"footer_note": normalizeAuroraLocalizedField(matrixRaw["footer_note"]),
			"tabs":        tabs,
		}
	}

	if spotRaw, ok := cfg["bento_spotlight"].(map[string]interface{}); ok {
		tiers := make([]map[string]interface{}, 0)
		if tiersRaw, ok := spotRaw["tiers"].([]interface{}); ok {
			for _, item := range tiersRaw {
				m, ok := item.(map[string]interface{})
				if !ok {
					continue
				}
				tiers = append(tiers, map[string]interface{}{
					"label": normalizeAuroraLocalizedField(m["label"]),
					"price": normalizeAuroraTextLimit(m["price"], 40),
				})
				if len(tiers) >= auroraMaxSpotlightTiers {
					break
				}
			}
		}
		tags := make([]map[string]interface{}, 0)
		if tagsRaw, ok := spotRaw["tags"].([]interface{}); ok {
			for _, item := range tagsRaw {
				tags = append(tags, normalizeAuroraLocalizedField(item))
				if len(tags) >= auroraMaxSpotlightTags {
					break
				}
			}
		}
		out["bento_spotlight"] = map[string]interface{}{
			"enabled":  settingsvalue.ParseBool(spotRaw["enabled"]),
			"badge":    normalizeAuroraLocalizedField(spotRaw["badge"]),
			"title":    normalizeAuroraLocalizedField(spotRaw["title"]),
			"subtitle": normalizeAuroraLocalizedField(spotRaw["subtitle"]),
			"href":     normalizeAuroraTextLimit(spotRaw["href"], 2000),
			"external": settingsvalue.ParseBool(spotRaw["external"]),
			"tiers":    tiers,
			"tags":     tags,
		}
	}

	if modalRaw, ok := cfg["welcome_modal"].(map[string]interface{}); ok {
		out["welcome_modal"] = map[string]interface{}{
			"enabled":          settingsvalue.ParseBool(modalRaw["enabled"]),
			"version":          normalizeAuroraTextLimit(modalRaw["version"], 40),
			"title":            normalizeAuroraLocalizedField(modalRaw["title"]),
			"content_markdown": normalizeAuroraLocalizedField(modalRaw["content_markdown"]),
			"cta_label":        normalizeAuroraLocalizedField(modalRaw["cta_label"]),
			"cta_href":         normalizeAuroraTextLimit(modalRaw["cta_href"], 2000),
		}
	}

	if supRaw, ok := cfg["floating_support"].(map[string]interface{}); ok {
		enabled := true
		if rawVal, exists := supRaw["enabled"]; exists {
			enabled = settingsvalue.ParseBool(rawVal)
		}
		out["floating_support"] = map[string]interface{}{
			"enabled":       enabled,
			"label":         normalizeAuroraLocalizedField(supRaw["label"]),
			"qr_image_url":  normalizeAuroraTextLimit(supRaw["qr_image_url"], 2000),
			"account_label": normalizeAuroraLocalizedField(supRaw["account_label"]),
			"account_value": normalizeAuroraTextLimit(supRaw["account_value"], 200),
			"action_label":  normalizeAuroraLocalizedField(supRaw["action_label"]),
			"action_url":    normalizeAuroraTextLimit(supRaw["action_url"], 2000),
		}
	}

	if tabRaw, ok := cfg["edge_promo_tab"].(map[string]interface{}); ok {
		out["edge_promo_tab"] = map[string]interface{}{
			"enabled": settingsvalue.ParseBool(tabRaw["enabled"]),
			"label":   normalizeAuroraLocalizedField(tabRaw["label"]),
			"href":    normalizeAuroraTextLimit(tabRaw["href"], 2000),
		}
	}

	if ctaRaw, ok := cfg["footer_cta"].(map[string]interface{}); ok {
		enabled := true
		if rawVal, exists := ctaRaw["enabled"]; exists {
			enabled = settingsvalue.ParseBool(rawVal)
		}
		out["footer_cta"] = map[string]interface{}{
			"enabled":         enabled,
			"title":           normalizeAuroraLocalizedField(ctaRaw["title"]),
			"subtitle":        normalizeAuroraLocalizedField(ctaRaw["subtitle"]),
			"primary_label":   normalizeAuroraLocalizedField(ctaRaw["primary_label"]),
			"primary_href":    normalizeAuroraTextLimit(ctaRaw["primary_href"], 2000),
			"secondary_label": normalizeAuroraLocalizedField(ctaRaw["secondary_label"]),
			"secondary_href":  normalizeAuroraTextLimit(ctaRaw["secondary_href"], 2000),
		}
	}

	if linksRaw, ok := cfg["product_tutorial_links"].([]interface{}); ok {
		links := make([]map[string]interface{}, 0, min(len(linksRaw), auroraMaxTutorialLinks))
		for _, item := range linksRaw {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			tSlug := strings.ToLower(normalizeAuroraTextLimit(m["tutorial_slug"], 80))
			if tSlug == "" {
				continue
			}
			links = append(links, map[string]interface{}{
				"category_slug":   strings.ToLower(normalizeAuroraTextLimit(m["category_slug"], 80)),
				"product_slug":    strings.ToLower(normalizeAuroraTextLimit(m["product_slug"], 120)),
				"tutorial_slug":   tSlug,
				"banner_title":    normalizeAuroraLocalizedField(m["banner_title"]),
				"banner_subtitle": normalizeAuroraLocalizedField(m["banner_subtitle"]),
				"duration":        normalizeAuroraTextLimit(m["duration"], 24),
			})
			if len(links) >= auroraMaxTutorialLinks {
				break
			}
		}
		out["product_tutorial_links"] = links
	}

	return out
}

// ValidateAuroraConfigField 返回第一个不合法字段名；合法返回空字符串。
func ValidateAuroraConfigField(cfg map[string]interface{}) string {
	if len(cfg) == 0 {
		return ""
	}
	checkURL := func(field string, raw interface{}) string {
		if raw == nil {
			return ""
		}
		if !isSafeAuroraHrefValue(fmt.Sprint(raw)) {
			return field
		}
		return ""
	}
	if theme, ok := cfg["theme"].(map[string]interface{}); ok {
		if rawPreset, ok := theme["preset"].(string); ok {
			preset := strings.ToLower(strings.TrimSpace(rawPreset))
			if _, allowed := auroraAllowedThemePresets[preset]; !allowed {
				return "aurora_theme_preset"
			}
		}
		if rawPrimary, ok := theme["primary"].(string); ok {
			primary := strings.ToLower(strings.TrimSpace(rawPrimary))
			if primary != "" && !auroraHexColorPattern.MatchString(primary) {
				return "aurora_theme_primary"
			}
		}
		if rawSecondary, ok := theme["secondary"].(string); ok {
			secondary := strings.ToLower(strings.TrimSpace(rawSecondary))
			if secondary != "" && !auroraHexColorPattern.MatchString(secondary) {
				return "aurora_theme_secondary"
			}
		}
	}
	if spot, ok := cfg["bento_spotlight"].(map[string]interface{}); ok {
		if f := checkURL("aurora_bento_spotlight_href", spot["href"]); f != "" {
			return f
		}
	}
	if modal, ok := cfg["welcome_modal"].(map[string]interface{}); ok {
		if f := checkURL("aurora_welcome_cta_href", modal["cta_href"]); f != "" {
			return f
		}
	}
	if sup, ok := cfg["floating_support"].(map[string]interface{}); ok {
		if f := checkURL("aurora_support_qr_url", sup["qr_image_url"]); f != "" {
			return f
		}
		if f := checkURL("aurora_support_action_url", sup["action_url"]); f != "" {
			return f
		}
	}
	if tab, ok := cfg["edge_promo_tab"].(map[string]interface{}); ok {
		if f := checkURL("aurora_edge_promo_href", tab["href"]); f != "" {
			return f
		}
	}
	if cta, ok := cfg["footer_cta"].(map[string]interface{}); ok {
		if f := checkURL("aurora_footer_cta_primary_href", cta["primary_href"]); f != "" {
			return f
		}
		if f := checkURL("aurora_footer_cta_secondary_href", cta["secondary_href"]); f != "" {
			return f
		}
	}
	return ""
}

func parseNonNegativeInt(raw interface{}) int {
	switch v := raw.(type) {
	case int:
		if v > 0 {
			return v
		}
	case int64:
		if v > 0 {
			return int(v)
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return 0
}

// NormalizeStorefrontTutorialsJSON 归一化互动视频教程配置。
func NormalizeStorefrontTutorialsJSON(value jsonmap.JSON) jsonmap.JSON {
	itemsRaw, ok := value["items"].([]interface{})
	if !ok {
		return jsonmap.JSON{"items": []interface{}{}}
	}
	items := make([]interface{}, 0, min(len(itemsRaw), storefrontTutorialsMaxSize))
	for _, rawItem := range itemsRaw {
		m, ok := rawItem.(map[string]interface{})
		if !ok {
			continue
		}
		slug := strings.ToLower(normalizeAuroraTextLimit(m["slug"], 80))
		if slug == "" {
			continue
		}

		chapters := make([]interface{}, 0)
		if chRaw, ok := m["chapters"].([]interface{}); ok {
			for _, chItem := range chRaw {
				cm, ok := chItem.(map[string]interface{})
				if !ok {
					continue
				}
				chapters = append(chapters, map[string]interface{}{
					"title":          normalizeAuroraLocalizedField(cm["title"]),
					"start_seconds":  parseNonNegativeInt(cm["start_seconds"]),
					"duration_label": normalizeAuroraTextLimit(cm["duration_label"], 24),
				})
				if len(chapters) >= tutorialChaptersMaxSize {
					break
				}
			}
		}

		steps := make([]interface{}, 0)
		if stRaw, ok := m["steps"].([]interface{}); ok {
			for _, stItem := range stRaw {
				sm, ok := stItem.(map[string]interface{})
				if !ok {
					continue
				}
				steps = append(steps, map[string]interface{}{
					"title":             normalizeAuroraLocalizedField(sm["title"]),
					"body":              normalizeAuroraLocalizedField(sm["body"]),
					"timestamp_seconds": parseNonNegativeInt(sm["timestamp_seconds"]),
					"copy_value":        normalizeAuroraTextLimit(sm["copy_value"], 500),
				})
				if len(steps) >= tutorialStepsMaxSize {
					break
				}
			}
		}

		faqs := make([]interface{}, 0)
		if faqRaw, ok := m["faqs"].([]interface{}); ok {
			for _, fItem := range faqRaw {
				fm, ok := fItem.(map[string]interface{})
				if !ok {
					continue
				}
				faqs = append(faqs, map[string]interface{}{
					"q": normalizeAuroraLocalizedField(fm["q"]),
					"a": normalizeAuroraLocalizedField(fm["a"]),
				})
				if len(faqs) >= tutorialFAQsMaxSize {
					break
				}
			}
		}

		items = append(items, map[string]interface{}{
			"slug":         slug,
			"title":        normalizeAuroraLocalizedField(m["title"]),
			"summary":      normalizeAuroraLocalizedField(m["summary"]),
			"video_url":    normalizeAuroraTextLimit(m["video_url"], 2000),
			"poster_url":   normalizeAuroraTextLimit(m["poster_url"], 2000),
			"chapters":     chapters,
			"steps":        steps,
			"faqs":         faqs,
			"is_published": settingsvalue.ParseBool(m["is_published"]),
			"sort_order":   parseNonNegativeInt(m["sort_order"]),
		})
		if len(items) >= storefrontTutorialsMaxSize {
			break
		}
	}
	return jsonmap.JSON{"items": items}
}

// ValidateStorefrontTutorialsField 校验互动教程 slug 唯一性与媒体链接安全性，返回首个不合法字段名。
func ValidateStorefrontTutorialsField(value jsonmap.JSON) string {
	itemsRaw, ok := value["items"].([]interface{})
	if !ok {
		return ""
	}
	seen := make(map[string]struct{}, len(itemsRaw))
	for _, rawItem := range itemsRaw {
		m, ok := rawItem.(map[string]interface{})
		if !ok {
			continue
		}
		slug, _ := m["slug"].(string)
		if !tutorialSlugPattern.MatchString(slug) {
			return "tutorial_slug"
		}
		if _, dup := seen[slug]; dup {
			return "tutorial_slug_duplicate"
		}
		seen[slug] = struct{}{}

		videoURL, _ := m["video_url"].(string)
		if !isSafeTutorialMediaURL(videoURL) {
			return "tutorial_video_url"
		}
		posterURL, _ := m["poster_url"].(string)
		if !isSafeTutorialMediaURL(posterURL) {
			return "tutorial_poster_url"
		}
	}
	return ""
}

// InvoiceConfig 站点开票附加费与规则配置。
type InvoiceConfig struct {
	Enabled                     bool                   `json:"enabled"`
	ShowMenuEntry               bool                   `json:"show_menu_entry"`
	PremiumRatePercent          float64                `json:"premium_rate_percent"`
	PremiumMaxAmount            float64                `json:"premium_max_amount"` // 每笔订单的溢价上限，0 表示不限
	SurchargeRatePercent        float64                `json:"surcharge_rate_percent"`
	SpecialSurchargeRatePercent float64                `json:"special_surcharge_rate_percent"`
	MinAmount                   float64                `json:"min_amount"`
	Notes                       map[string]interface{} `json:"notes"`
}

// DefaultInvoiceConfig 返回默认开票配置（默认关闭，溢价为 0，普票/专票税率默认 10%）。
func DefaultInvoiceConfig() InvoiceConfig {
	return InvoiceConfig{
		Enabled:                     false,
		ShowMenuEntry:               true,
		SurchargeRatePercent:        10,
		SpecialSurchargeRatePercent: 10,
		MinAmount:                   0,
		Notes:                       normalizeAuroraLocalizedField(nil),
	}
}

func parseClampedFloat(raw interface{}, minVal, maxVal, fallback float64) float64 {
	var parsed float64
	switch v := raw.(type) {
	case float64:
		parsed = v
	case float32:
		parsed = float64(v)
	case int:
		parsed = float64(v)
	case int64:
		parsed = float64(v)
	case string:
		p, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return fallback
		}
		parsed = p
	default:
		return fallback
	}
	if math.IsNaN(parsed) || math.IsInf(parsed, 0) {
		return fallback
	}
	if parsed < minVal {
		return minVal
	}
	if maxVal >= minVal && parsed > maxVal {
		return maxVal
	}
	return math.Round(parsed*100) / 100
}

// DecodeInvoiceConfig 解析并归一化开票配置。
func DecodeInvoiceConfig(raw interface{}) InvoiceConfig {
	cfg := DefaultInvoiceConfig()
	m, ok := raw.(map[string]interface{})
	if !ok || len(m) == 0 {
		return cfg
	}
	cfg.Enabled = settingsvalue.ParseBool(m["enabled"])
	// Existing stores keep their menu; the entry preference is independent of invoicing eligibility.
	if raw, exists := m["show_menu_entry"]; exists {
		cfg.ShowMenuEntry = settingsvalue.ParseBool(raw)
	}
	cfg.PremiumRatePercent = parseClampedFloat(m["premium_rate_percent"], 0, 100, 0)
	cfg.PremiumMaxAmount = parseClampedFloat(m["premium_max_amount"], 0, 100000000, 0)
	if rateRaw, exists := m["surcharge_rate_percent"]; exists {
		cfg.SurchargeRatePercent = parseClampedFloat(rateRaw, 0, 99.99, cfg.SurchargeRatePercent)
	}
	cfg.SpecialSurchargeRatePercent = cfg.SurchargeRatePercent
	if specialRaw, exists := m["special_surcharge_rate_percent"]; exists {
		cfg.SpecialSurchargeRatePercent = parseClampedFloat(specialRaw, 0, 99.99, cfg.SpecialSurchargeRatePercent)
	}
	if minRaw, exists := m["min_amount"]; exists {
		cfg.MinAmount = parseClampedFloat(minRaw, 0, 100000000, 0)
	}
	cfg.Notes = normalizeAuroraLocalizedField(m["notes"])
	return cfg
}

// NormalizeInvoiceConfig 归一化站点开票配置为 JSON Map。
func NormalizeInvoiceConfig(raw interface{}) map[string]interface{} {
	cfg := DecodeInvoiceConfig(raw)
	return map[string]interface{}{
		"enabled":                        cfg.Enabled,
		"show_menu_entry":                cfg.ShowMenuEntry,
		"premium_rate_percent":           cfg.PremiumRatePercent,
		"premium_max_amount":             cfg.PremiumMaxAmount,
		"surcharge_rate_percent":         cfg.SurchargeRatePercent,
		"special_surcharge_rate_percent": cfg.SpecialSurchargeRatePercent,
		"min_amount":                     cfg.MinAmount,
		"notes":                          cfg.Notes,
	}
}
