package contract

import (
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	settingsvalue "github.com/dujiao-next/internal/modules/settings/schema/value"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// RebateBarSetting 仅包含可公开的展示选项，与计佣、提现配置独立。
type RebateBarSetting struct {
	Enabled    bool               `json:"enabled"`
	Position   string             `json:"position"`
	Style      string             `json:"style"`
	Effect     string             `json:"effect"`
	IntervalMS int                `json:"interval_ms"`
	Color      string             `json:"color"`
	Radius     int                `json:"radius"`
	ShowAvatar bool               `json:"show_avatar"`
	ShowTime   bool               `json:"show_time"`
	ShowMore   bool               `json:"show_more"`
	Spotlight  RebateBarSpotlight `json:"spotlight"`
}

type RebateBarSpotlight struct {
	Mode          string                 `json:"mode"`
	Rotate        bool                   `json:"rotate"`
	IntervalMS    int                    `json:"interval_ms"`
	PageSize      int                    `json:"page_size"`
	InviteEnabled bool                   `json:"invite_enabled"`
	InviteImage   string                 `json:"invite_image"`
	InvitePath    string                 `json:"invite_path"`
	Copy          RebateBarLocalizedCopy `json:"copy"`
}

type RebateBarLocalizedCopy struct {
	ZHCN RebateBarCopy `json:"zh-CN"`
	ZHTW RebateBarCopy `json:"zh-TW"`
	ENUS RebateBarCopy `json:"en-US"`
}

type RebateBarCopy struct {
	Title       string `json:"title"`
	Earned      string `json:"earned"`
	Anonymous   string `json:"anonymous"`
	Invite      string `json:"invite"`
	Share       string `json:"share"`
	How         string `json:"how"`
	Guide       string `json:"guide"`
	Description string `json:"description"`
	Go          string `json:"go"`
}

func DefaultRebateBarSetting() RebateBarSetting {
	return RebateBarSetting{
		Position: "middle", Style: "strip", Effect: "up", IntervalMS: 4500,
		Color: "green", Radius: 16, ShowAvatar: true, ShowTime: true, ShowMore: true,
		Spotlight: RebateBarSpotlight{
			Mode: "stage", Rotate: true, IntervalMS: 10000, PageSize: 3,
			InviteEnabled: true, InvitePath: "/me/affiliate",
		},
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

// 结构体反序列化会忽略未知键及 null，这里校验每一级的字段名和完整性。
func hasRebateFields(raw map[string]any, keys ...string) bool {
	if len(raw) != len(keys) {
		return false
	}
	for _, key := range keys {
		if raw[key] == nil {
			return false
		}
	}
	return true
}

func validRebateSpotlightFields(value any) bool {
	spot := settingsvalue.ToStringAnyMap(value)
	if !hasRebateFields(spot, "mode", "rotate", "interval_ms", "page_size", "invite_enabled", "invite_image", "invite_path", "copy") {
		return false
	}
	text := settingsvalue.ToStringAnyMap(spot["copy"])
	if !hasRebateFields(text, "zh-CN", "zh-TW", "en-US") {
		return false
	}
	for _, lang := range text {
		fields := settingsvalue.ToStringAnyMap(lang)
		if !hasRebateFields(fields, "title", "earned", "anonymous", "invite", "share", "how", "guide", "description", "go") {
			return false
		}
		for key, raw := range fields {
			limit := 80
			if key == "description" {
				limit = 500
			}
			if v, ok := raw.(string); !ok || utf8.RuneCountInString(v) > limit {
				return false
			}
		}
	}
	return true
}

var rebateImagePath = regexp.MustCompile(`^/uploads/([\pL\pN_-]+/)*[\pL\pN_-]+(\.[\pL\pN_-]+)*\.(?i:png|jpe?g|gif|webp)$`)

func validRebateInvitePath(raw string) bool {
	if !strings.HasPrefix(raw, "/") || strings.IndexFunc(raw, unicode.IsSpace) >= 0 {
		return false
	}
	// 对路径、查询和锚点一起解码检查，阻止编码的跨站跳转、目录穿越和二次转义。
	decoded, err := url.PathUnescape(raw)
	if err != nil || !utf8.ValidString(decoded) || strings.ContainsAny(decoded, "\\%") ||
		strings.Contains(decoded, "//") || strings.IndexFunc(decoded, unicode.IsControl) >= 0 {
		return false
	}
	for _, segment := range strings.FieldsFunc(decoded, func(r rune) bool { return strings.ContainsRune("/?#&=", r) }) {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

// DecodeRebateBarSetting 兼容旧版十字段配置。新版的 spotlight 必须整体有效。
func DecodeRebateBarSetting(raw jsonmap.JSON) (RebateBarSetting, error) {
	fallback := DefaultRebateBarSetting()
	keys := []string{"enabled", "position", "style", "effect", "interval_ms", "color", "radius", "show_avatar", "show_time", "show_more"}
	spot, hasSpotlight := raw["spotlight"]
	if hasSpotlight {
		keys = append(keys, "spotlight")
		if !validRebateSpotlightFields(spot) {
			return fallback, ErrInvalidRebateBar
		}
	}
	if !hasRebateFields(raw, keys...) {
		return fallback, ErrInvalidRebateBar
	}
	v := fallback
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
	if !hasSpotlight {
		v.Spotlight.Rotate = v.Effect != "none"
	} else if sp := v.Spotlight; !slices.Contains([]string{"stage", "side", "inline"}, sp.Mode) ||
		sp.IntervalMS < 3000 || sp.IntervalMS > 30000 || sp.IntervalMS%500 != 0 ||
		!slices.Contains([]int{1, 2, 3, 4, 6, 12}, sp.PageSize) ||
		(sp.InviteImage != "" && !rebateImagePath.MatchString(sp.InviteImage)) || !validRebateInvitePath(sp.InvitePath) {
		return fallback, ErrInvalidRebateBar
	}
	return v, nil
}
