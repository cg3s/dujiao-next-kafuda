package contract

import (
	"context"
	"github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"time"
)

const MaxPostTags = 100

type BlogQuery struct {
	Page, PageSize                          int
	Search, Category, Status, MissingLocale string
	CategoryID                              *uint
	Tags                                    []string
	Untagged, Public, Card, Facets, Oldest  bool
}

type BlogTerm struct {
	ID   uint         `json:"id"`
	Slug string       `json:"slug"`
	Name jsonmap.JSON `json:"name"`
}

type CategoryCount struct {
	ID    uint  `json:"id"`
	Count int64 `json:"count"`
}

type TagCount struct {
	BlogTerm
	Count   int64    `json:"count"`
	Aliases []string `json:"aliases"`
}

type BlogFacets struct {
	Categories      []CategoryCount `json:"categories"`
	Tags            []TagCount      `json:"tags"`
	Total           int64           `json:"total"`
	InvalidCategory string          `json:"invalid_category"`
	InvalidTags     []string        `json:"invalid_tags"`
}

type BlogPost struct {
	Post     domain.Post
	Category *BlogTerm
	Tags     []BlogTerm
}

type BlogPage struct {
	Posts  []BlogPost
	Total  int64
	Facets *BlogFacets
}

type PostVersion struct {
	ID        uint      `json:"id"`
	UpdatedAt time.Time `json:"updated_at"`
}

type BatchTaxonomy struct {
	Posts                   []PostVersion
	SetCategory             bool
	CategoryID              *uint
	AddTagIDs, RemoveTagIDs []uint
}

type TagQuery struct {
	Page, PageSize int
	Search         string
}

type TagMerge struct {
	SourceID, TargetID uint
	Preview            bool
	Token              string
}

type MergeResult struct {
	SourceCount  int    `json:"source_count"`
	TargetCount  int    `json:"target_count"`
	OverlapCount int    `json:"overlap_count"`
	MergedCount  int    `json:"merged_count"`
	Token        string `json:"token"`
}

// BlogStore 所有文章写入调用均使用事务绑定的存储。
type BlogStore interface {
	ListBlogs(context.Context, BlogQuery) (BlogPage, error)
	GetBlogMetadata(context.Context, domain.Post, bool) (BlogPost, []BlogPost, error)
	ListTags(context.Context, TagQuery) ([]domain.PostTag, int64, error)
	SaveTag(context.Context, *domain.PostTag, *bool) error
	SetTagActive(context.Context, uint, bool) error
	DeleteTag(context.Context, uint) error
	MergeTags(context.Context, TagMerge) (MergeResult, error)
	ApplyTaxonomy(context.Context, BatchTaxonomy) error
	SetPostTags(context.Context, uint, []uint) error
	ValidateCategory(context.Context, uint) error
}
