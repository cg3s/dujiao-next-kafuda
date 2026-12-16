package contract

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/dujiao-next/internal/shared/jsonmap"
)

// RebateBarSetting 仅包含可公开的展示选项，与计佣、提现配置独立。
type RebateBarSetting struct {
	Enabled    bool   `json:"enabled"`
	Position   string `json:"position"`
	Style      string `json:"style"`
	Effect     string `json:"effect"`
	IntervalMS int    `json:"interval_ms"`
	Color      string `json:"color"`
	Radius     int    `json:"radius"`
	ShowAvatar bool   `json:"show_avatar"`
	ShowTime   bool   `json:"show_time"`
	ShowMore   bool   `json:"show_more"`
}

func DefaultRebateBarSetting() RebateBarSetting {
	return RebateBarSetting{
		Position: "middle", Style: "strip", Effect: "up", IntervalMS: 4500,
		Color: "green", Radius: 16, ShowAvatar: true, ShowTime: true, ShowMore: true,
	}
}

var ErrInvalidRebateBar = errors.New("invalid rebate bar settings")

func NormalizeRebateBarJSON(raw jsonmap.JSON) jsonmap.JSON {
	out := maps.Clone(raw)
	for _, key := range []string{"position", "style", "effect", "color"} {
		if v, ok := raw[key].(string); ok {
			out[key] = strings.ToLower(strings.TrimSpace(v))
		}
	}
	return out
}

// DecodeRebateBarSetting 校验完整配置，防止缺失开关、非法 CSS 值或过短的轮播间隔。
func DecodeRebateBarSetting(raw jsonmap.JSON) (RebateBarSetting, error) {
	fallback := DefaultRebateBarSetting()
	keys := [...]string{"enabled", "position", "style", "effect", "interval_ms", "color", "radius", "show_avatar", "show_time", "show_more"}
	if len(raw) != len(keys) {
		return fallback, ErrInvalidRebateBar
	}
	for _, key := range keys {
		if raw[key] == nil {
			return fallback, ErrInvalidRebateBar
		}
	}
	var v RebateBarSetting
	data, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(data, &v) != nil ||
		!slices.Contains([]string{"above", "middle", "below"}, v.Position) ||
		!slices.Contains([]string{"strip", "cards", "list"}, v.Style) ||
		!slices.Contains([]string{"up", "left", "fade", "none"}, v.Effect) ||
		!slices.Contains([]string{"green", "blue", "purple", "gold"}, v.Color) ||
		v.IntervalMS < 3000 || v.IntervalMS > 12000 || v.IntervalMS%500 != 0 ||
		v.Radius < 0 || v.Radius > 24 {
		return fallback, ErrInvalidRebateBar
	}
	return v, nil
}
