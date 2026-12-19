package review

import (
	"testing"

	"github.com/dujiao-next/internal/shared/jsonmap"
)

func TestSKUClassificationUsesPurchasedTier(t *testing.T) {
	for _, tc := range []struct {
		code         string
		spec         jsonmap.JSON
		label, group string
	}{
		{"chatgpt_plus_pro20x_ph_1m", nil, "Plus", "plus"},
		{"chatgpt_pro_20x_pro20x_ph_1m", nil, "Pro 200", "pro"},
		{"chatgpt_pro_5x_ph_1m", jsonmap.JSON{"plan_label_zh-CN": "Pro 100 1个月", "zh-CN": "Pro 5x 1M"}, "Pro 100 1个月", "pro"},
		{"codex_250", nil, "Codex 250", "codex"},
		{"sku", jsonmap.JSON{"plan": "credits_500"}, "Codex 500", "codex"},
		{"sku", jsonmap.JSON{"plan": "plus", "zh-CN": "Plus · 菲律宾 · 渠道2"}, "Plus", "plus"},
		{"internal-product-code", jsonmap.JSON{"country": "PH", "merchant_cost": "private"}, "", ""},
	} {
		label, group := sku(jsonmap.JSON{"sku_code": tc.code, "spec_values": tc.spec})
		if label != tc.label || group != tc.group {
			t.Errorf("%s: got %q/%q want %q/%q", tc.code, label, group, tc.label, tc.group)
		}
	}
}
