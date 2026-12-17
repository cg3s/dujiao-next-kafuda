package domain

import (
	"regexp"
	"strings"
)

// DefaultStorefrontPath 同时是商品绑定和历史链接使用的固定标识。
const DefaultStorefrontPath = "/sms"

var storefrontPathPattern = regexp.MustCompile(`^(/[A-Za-z0-9_-]+)+/?$`)

// NormalizeStorefrontPath 只接受静态站内路径，避免占用前台页面、后台或 API。
// 前后台表单共用的前端规则见 frontend/shared/smsRoute.ts。
func NormalizeStorefrontPath(raw, adminPath string) (string, bool) {
	path := strings.TrimSpace(raw)
	if path == "" {
		path = DefaultStorefrontPath
	}
	if len(path) > 255 || !storefrontPathPattern.MatchString(path) {
		return "", false
	}
	path = strings.TrimSuffix(path, "/")
	lower := strings.ToLower(path)
	segment, _, _ := strings.Cut(lower[1:], "/")
	switch segment {
	case "api", "uploads", "health", "assets", "admin",
		"promotions", "products", "product", "categories", "cart", "checkout", "pay",
		"me", "vcards", "lottery", "reseller", "orders", "recharge-orders", "guest", "blog",
		"notice", "tutorials", "invoice", "about", "terms", "privacy", "auth":
		return "", false
	}
	admin := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(adminPath), "/"))
	if admin != "" && (lower == admin || strings.HasPrefix(lower, admin+"/") || strings.HasPrefix(admin, lower+"/")) {
		return "", false
	}
	if lower == DefaultStorefrontPath {
		return DefaultStorefrontPath, true
	}
	return path, true
}
