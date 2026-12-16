package presenter

import (
	contentdomain "github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// BannerResp 前台 Banner 响应
type BannerResp struct {
	ID              uint         `json:"id"`
	Position        string       `json:"position"`
	DisplayStyle    string       `json:"display_style"`
	DisplayScope    string       `json:"display_scope"`
	IsSticky        bool         `json:"is_sticky"`
	AutoPlaySeconds int          `json:"auto_play_seconds"`
	Title           jsonmap.JSON `json:"title"`
	Subtitle        jsonmap.JSON `json:"subtitle"`
	Image           string       `json:"image"`
	MobileImage     string       `json:"mobile_image,omitempty"`
	LinkType        string       `json:"link_type"`
	LinkValue       string       `json:"link_value,omitempty"`
	OpenInNewTab    bool         `json:"open_in_new_tab"`
}

// NewBannerResp 从 Content 横幅领域对象构造响应。
func NewBannerResp(b *contentdomain.Banner) BannerResp {
	style := b.DisplayStyle
	if style == "" {
		style = "slim"
	}
	scope := b.DisplayScope
	if scope == "" {
		scope = "home_only"
	}
	return BannerResp{
		ID:              b.ID,
		Position:        b.Position,
		DisplayStyle:    style,
		DisplayScope:    scope,
		IsSticky:        b.IsSticky,
		AutoPlaySeconds: b.AutoPlaySeconds,
		Title:           b.TitleJSON,
		Subtitle:        b.SubtitleJSON,
		Image:           b.Image,
		MobileImage:     b.MobileImage,
		LinkType:        b.LinkType,
		LinkValue:       b.LinkValue,
		OpenInNewTab:    b.OpenInNewTab,
	}
	// 排除：Name(管理标识)、IsActive、StartAt、EndAt、SortOrder、CreatedAt、UpdatedAt
}

// NewBannerRespList 批量转换 Banner 列表
func NewBannerRespList(banners []contentdomain.Banner) []BannerResp {
	result := make([]BannerResp, 0, len(banners))
	for i := range banners {
		result = append(result, NewBannerResp(&banners[i]))
	}
	return result
}
