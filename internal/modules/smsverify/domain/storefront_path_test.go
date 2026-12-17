package domain

import (
	"strings"
	"testing"
)

func TestNormalizeStorefrontPath(t *testing.T) {
	const admin = "/control/shop"
	for raw, want := range map[string]string{
		"": DefaultStorefrontPath, "  ": DefaultStorefrontPath, "/SMS/": DefaultStorefrontPath,
		" /codex-sms/ ": "/codex-sms", "/tools/SMS_2": "/tools/SMS_2",
		"/sms/verify": "/sms/verify", "/control/shopper": "/control/shopper",
		"/api-tools": "/api-tools", "/" + strings.Repeat("s", 254): "/" + strings.Repeat("s", 254),
	} {
		if got, ok := NormalizeStorefrontPath(raw, admin); !ok || got != want {
			t.Errorf("NormalizeStorefrontPath(%q) = %q, %v, want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{
		"/", "sms", "https://example.com/sms", "//example.com", "/a//b", "/test//",
		"/a/../b", "/a/./b", "/a%b", "/a%2fb", "/a\\b", "/a b", "/x\ny", "/x?y", "/x#z",
		"/:id", "/pages/*", "/index.html", "/" + strings.Repeat("s", 255),
		"/API/v1", "/uploads", "/health/status", "/assets", "/admin", "/control",
		"/Control/SHOP/", "/control/shop/path", "/products/abc", "/categories/test",
		"/pay", "/orders/example", "/auth/login", "/me", "/invoice", "/checkout", "/guest/orders",
	} {
		if got, ok := NormalizeStorefrontPath(raw, admin); ok {
			t.Errorf("unexpected valid storefront path %q from %q", got, raw)
		}
	}
}
