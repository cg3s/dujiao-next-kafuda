package contract

import (
	"encoding/json"
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	settingsvalue "github.com/dujiao-next/internal/modules/settings/schema/value"
	uploadcontract "github.com/dujiao-next/internal/modules/upload/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// RebateBarSetting 仅包含可公开的展示选项，与计佣、提现配置独立。
type RebateBarSetting struct {
	RebateBarDisplay
	Pages *RebateBarPages `json:"pages,omitempty"`
}

// 顶层 enabled 是总开关，旧配置仅在首页展示。
type RebateBarPages struct {
	HomeEnabled bool                        `json:"home_enabled"`
	Routes      map[string]RebateBarDisplay `json:"routes"`
}

const (
	DefaultRebateBarMaxItems = 10
	MinRebateBarMaxItems     = 1
	MaxRebateBarMaxItems     = 100
)

type RebateBarDisplay struct {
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
	MaxItems   int                `json:"max_items"`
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
	return RebateBarSetting{RebateBarDisplay: RebateBarDisplay{
		Position: "middle", Style: "strip", Effect: "up", IntervalMS: 4500,
		Color: "green", Radius: 16, ShowAvatar: true, ShowTime: true, ShowMore: true,
		MaxItems: DefaultRebateBarMaxItems,
		Spotlight: RebateBarSpotlight{
			Mode: "stage", Rotate: true, IntervalMS: 10000, PageSize: 3,
			InviteEnabled: true, InvitePath: "/me/affiliate",
		},
	}}
}

// 只接受前台页面的路由名，不接收订单号、查询参数或任意 URL。
var rebateRoutes = []string{
	"promotions", "products", "category-products", "product-detail",
	"cart", "checkout", "payment", "virtual-cards",
	"lottery", "sms-verify", "personal-center", "personal-center-orders",
	"order-detail", "guest-orders", "guest-order-detail", "personal-center-tickets",
	"personal-center-wallet", "recharge-order-detail", "personal-center-gift-cards", "personal-center-affiliate",
	"personal-center-reseller", "personal-center-enterprise", "personal-center-profile", "personal-center-security",
	"personal-center-api", "blog", "blog-detail", "notice",
	"tutorial-detail", "invoice", "about", "terms",
	"privacy", "user-login", "user-register", "user-forgot",
}

func (s RebateBarSetting) DisplayFor(route string) RebateBarDisplay {
	if !s.Enabled {
		return RebateBarDisplay{}
	}
	if route == "" || route == "home" {
		if s.Pages == nil || s.Pages.HomeEnabled {
			return s.RebateBarDisplay
		}
	} else if s.Pages != nil {
		return s.Pages.Routes[route]
	}
	return RebateBarDisplay{}
}

func (s RebateBarSetting) EnabledRoutes() []string {
	var names []string
	for _, name := range rebateRoutes {
		if s.DisplayFor(name).Enabled {
			names = append(names, name)
		}
	}
	return names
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
	rawPages, hasPages := raw["pages"]
	if hasPages {
		raw = maps.Clone(raw)
		delete(raw, "pages")
	}
	display, err := decodeRebateDisplay(raw)
	if err != nil {
		return fallback, err
	}
	result := RebateBarSetting{RebateBarDisplay: display}
	if !hasPages {
		return result, nil
	}
	pages := settingsvalue.ToStringAnyMap(rawPages)
	home, ok := pages["home_enabled"].(bool)
	routes := settingsvalue.ToStringAnyMap(pages["routes"])
	if !ok || !hasRebateFields(pages, "home_enabled", "routes") || routes == nil || len(routes) > len(rebateRoutes) || raw["spotlight"] == nil {
		return fallback, ErrInvalidRebateBar
	}
	result.Pages = &RebateBarPages{HomeEnabled: home, Routes: make(map[string]RebateBarDisplay, len(routes))}
	for name, entry := range routes {
		fields := settingsvalue.ToStringAnyMap(entry)
		if !slices.Contains(rebateRoutes, name) || fields["spotlight"] == nil {
			return fallback, ErrInvalidRebateBar
		}
		page, err := decodeRebateDisplay(fields)
		if err != nil || page.Position == "middle" || page.Spotlight.Mode == "activity" {
			return fallback, ErrInvalidRebateBar
		}
		result.Pages.Routes[name] = page
	}
	return result, nil
}

func decodeRebateDisplay(raw jsonmap.JSON) (RebateBarDisplay, error) {
	fallback := DefaultRebateBarSetting().RebateBarDisplay
	keys := []string{"enabled", "position", "style", "effect", "interval_ms", "color", "radius", "show_avatar", "show_time", "show_more"}
	if _, hasMaxItems := raw["max_items"]; hasMaxItems {
		keys = append(keys, "max_items")
	}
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
		v.Radius < 0 || v.Radius > 24 ||
		v.MaxItems < MinRebateBarMaxItems || v.MaxItems > MaxRebateBarMaxItems {
		return fallback, ErrInvalidRebateBar
	}
	if !hasSpotlight {
		v.Spotlight.Rotate = v.Effect != "none"
	} else if sp := v.Spotlight; !slices.Contains([]string{"stage", "side", "inline", "activity"}, sp.Mode) ||
		sp.IntervalMS < 3000 || sp.IntervalMS > 30000 || sp.IntervalMS%500 != 0 ||
		!slices.Contains([]int{1, 2, 3, 4, 6, 12}, sp.PageSize) ||
		(sp.InviteImage != "" && !uploadcontract.IsImagePath(sp.InviteImage)) || !validRebateInvitePath(sp.InvitePath) {
		return fallback, ErrInvalidRebateBar
	}
	return v, nil
}
