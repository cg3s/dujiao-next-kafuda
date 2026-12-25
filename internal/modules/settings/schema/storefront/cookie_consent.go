package settingsstorefront

import (
	"strconv"
	"strings"

	settingsvalue "github.com/dujiao-next/internal/modules/settings/schema/value"
)

// CookieConsentConfig 站点 Cookie / 本地存储同意授权配置（GDPR / ePrivacy / CCPA）。
type CookieConsentConfig struct {
	Enabled        bool              `json:"enabled"`
	Version        int               `json:"version"`
	DefaultScripts string            `json:"default_scripts"`
	Title          map[string]string `json:"title,omitempty"`
	Description    map[string]string `json:"description,omitempty"`
}

// DefaultCookieConsentConfig 返回默认 Cookie 同意授权配置。
func DefaultCookieConsentConfig() CookieConsentConfig {
	return CookieConsentConfig{
		Enabled:        true,
		Version:        1,
		DefaultScripts: "analytics",
		Title:          map[string]string{},
		Description:    map[string]string{},
	}
}

func parseConsentVersion(raw interface{}, fallback int) int {
	var parsed int
	switch v := raw.(type) {
	case int:
		parsed = v
	case int64:
		parsed = int(v)
	case float64:
		parsed = int(v)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return fallback
		}
		parsed = n
	default:
		return fallback
	}
	if parsed < 1 {
		return 1
	}
	if parsed > 999 {
		return 999
	}
	return parsed
}

func normalizeConsentScriptCategory(raw interface{}) string {
	switch strings.ToLower(strings.TrimSpace(normalizeAuroraTextLimit(raw, 20))) {
	case "necessary", "analytics", "marketing":
		return strings.ToLower(strings.TrimSpace(normalizeAuroraTextLimit(raw, 20)))
	default:
		return "analytics"
	}
}

func normalizeConsentLocalizedMap(raw interface{}, maxRunes int) map[string]string {
	src := normalizeSpotlightLocalizedShort(raw, maxRunes)
	out := make(map[string]string, len(src))
	for k, v := range src {
		if s, ok := v.(string); ok && s != "" {
			out[k] = s
		}
	}
	return out
}

// DecodeCookieConsentConfig 解析并归一化 Cookie 同意授权配置。
func DecodeCookieConsentConfig(raw interface{}) CookieConsentConfig {
	cfg := DefaultCookieConsentConfig()
	m, ok := raw.(map[string]interface{})
	if !ok || len(m) == 0 {
		return cfg
	}
	if enabledRaw, exists := m["enabled"]; exists {
		cfg.Enabled = settingsvalue.ParseBool(enabledRaw)
	}
	if versionRaw, exists := m["version"]; exists {
		cfg.Version = parseConsentVersion(versionRaw, cfg.Version)
	}
	if scriptsRaw, exists := m["default_scripts"]; exists {
		cfg.DefaultScripts = normalizeConsentScriptCategory(scriptsRaw)
	}
	cfg.Title = normalizeConsentLocalizedMap(m["title"], 160)
	cfg.Description = normalizeConsentLocalizedMap(m["description"], 600)
	return cfg
}

// NormalizeCookieConsentConfig 归一化 Cookie 同意授权配置为 JSON Map。
func NormalizeCookieConsentConfig(raw interface{}) map[string]interface{} {
	cfg := DecodeCookieConsentConfig(raw)
	return map[string]interface{}{
		"enabled":         cfg.Enabled,
		"version":         cfg.Version,
		"default_scripts": cfg.DefaultScripts,
		"title":           cfg.Title,
		"description":     cfg.Description,
	}
}
