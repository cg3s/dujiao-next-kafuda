package contenthttp

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	contentapp "github.com/dujiao-next/internal/modules/content/application"
	contentcontract "github.com/dujiao-next/internal/modules/content/contract"
	contentdomain "github.com/dujiao-next/internal/modules/content/domain"
	contentpresenter "github.com/dujiao-next/internal/modules/content/transport/presenter"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
)

type BlogQueries interface {
	ListBlogs(context.Context, contentcontract.BlogQuery) (contentcontract.BlogPage, error)
}

type PublicBlogQueries interface {
	BlogQueries
	PublicBlogMetadata(context.Context, contentdomain.Post) (contentcontract.BlogPost, []contentcontract.BlogPost, error)
}

type AdminBlogUseCases interface {
	BlogQueries
	GetAdminPost(context.Context, string) (contentcontract.BlogPost, error)
	ListTags(context.Context, contentcontract.TagQuery) ([]contentdomain.PostTag, int64, error)
	SaveTag(context.Context, uint, contentapp.TagInput) (*contentdomain.PostTag, error)
	SetTagActive(context.Context, uint, bool) error
	DeleteTag(context.Context, uint) error
	MergeTags(context.Context, contentcontract.TagMerge) (contentcontract.MergeResult, error)
	BatchTaxonomy(context.Context, contentcontract.BatchTaxonomy) error
}

type blogMetadata struct {
	Category       *contentcontract.BlogTerm  `json:"category"`
	Tags           []contentcontract.BlogTerm `json:"tags"`
	ReadingMinutes jsonmap.JSON               `json:"reading_minutes"`
}

func metadataFor(item contentcontract.BlogPost) blogMetadata {
	return blogMetadata{Category: item.Category, Tags: item.Tags, ReadingMinutes: item.Post.ReadingMinutesJSON}
}

type blogCard struct {
	ID          uint         `json:"id"`
	Slug        string       `json:"slug"`
	Type        string       `json:"type"`
	Title       jsonmap.JSON `json:"title"`
	Summary     jsonmap.JSON `json:"summary"`
	Thumbnail   string       `json:"thumbnail,omitempty"`
	PublishedAt *time.Time   `json:"published_at"`
	blogMetadata
}

func blogCards(items []contentcontract.BlogPost) []blogCard {
	cards := make([]blogCard, 0, len(items))
	for _, item := range items {
		p := item.Post
		cards = append(cards, blogCard{ID: p.ID, Slug: p.Slug, Type: p.Type, Title: p.TitleJSON, Summary: p.SummaryJSON, Thumbnail: p.Thumbnail, PublishedAt: p.PublishedAt, blogMetadata: metadataFor(item)})
	}
	return cards
}

type blogDetail struct {
	contentpresenter.PostResp
	blogMetadata
	RelatedPosts []blogCard `json:"related_posts"`
}

type adminBlogPost struct {
	contentdomain.Post
	Content        *jsonmap.JSON   `json:"content,omitempty"`
	TagIDs         []uint          `json:"tag_ids"`
	Locales        map[string]bool `json:"locales"`
	SummaryLocales map[string]bool `json:"summary_locales"`
}

func adminBlog(item contentcontract.BlogPost, card bool) adminBlogPost {
	post := item.Post
	dto := adminBlogPost{Post: post, TagIDs: []uint{}, Locales: map[string]bool{}, SummaryLocales: map[string]bool{}}
	if !card {
		dto.Content = &post.ContentJSON
	}
	for _, tag := range item.Tags {
		dto.TagIDs = append(dto.TagIDs, tag.ID)
	}
	minutes := post.ReadingMinutesJSON
	if minutes == nil && !card {
		minutes = contentdomain.ReadingMinutes(post.ContentJSON)
	}
	for _, locale := range constants.SupportedLocales {
		title, _ := post.TitleJSON[locale].(string)
		summary, _ := post.SummaryJSON[locale].(string)
		duration := minutes[locale]
		dto.Locales[locale] = strings.TrimSpace(title) != "" && duration != nil && duration != 0 && duration != float64(0)
		dto.SummaryLocales[locale] = strings.TrimSpace(summary) != ""
	}
	return dto
}

func listBlogPosts(c *gin.Context, svc BlogQueries, public bool) {
	page, size := ginutil.ParsePagination(c)
	q := contentcontract.BlogQuery{Public: public, Card: c.Query("view") == "card", Search: c.Query("search"), Page: page, PageSize: size}
	if tags := c.Query("tags"); tags != "" {
		for _, slug := range strings.Split(tags, ",") {
			q.Tags = append(q.Tags, strings.TrimSpace(slug))
		}
	}
	if public {
		q.Category = c.Query("category")
		q.Facets = c.Query("include") == "facets"
		q.Oldest = c.Query("sort") == "oldest"
		if q.Card && c.Query("page_size") == "" {
			q.PageSize = 12
		}
	} else {
		q.Status = c.Query("status")
		q.MissingLocale = c.Query("missing_locale")
		q.Untagged = c.Query("untagged") == "true" || c.Query("untagged") == "1"
		if raw := c.Query("category_id"); raw != "" {
			id, err := strconv.ParseUint(raw, 10, 63)
			if err != nil {
				respondBlogError(c, contentcontract.ErrInvalidTaxonomy)
				return
			}
			value := uint(id)
			q.CategoryID = &value
		}
	}
	result, err := svc.ListBlogs(c.Request.Context(), q)
	if err != nil {
		respondBlogError(c, err)
		return
	}
	pagination := response.BuildPagination(q.Page, q.PageSize, result.Total)
	if !public {
		posts := make([]adminBlogPost, 0, len(result.Posts))
		for _, item := range result.Posts {
			posts = append(posts, adminBlog(item, q.Card))
		}
		response.SuccessWithPage(c, posts, pagination)
		return
	}
	var data any = blogCards(result.Posts)
	if !q.Card {
		posts := make([]contentdomain.Post, 0, len(result.Posts))
		for _, item := range result.Posts {
			posts = append(posts, item.Post)
		}
		data = contentpresenter.NewPostRespList(posts)
	}
	if result.Facets == nil {
		response.SuccessWithPage(c, data, pagination)
		return
	}
	c.JSON(http.StatusOK, struct {
		response.PageResponse
		Facets *contentcontract.BlogFacets `json:"facets"`
	}{response.PageResponse{StatusCode: response.CodeOK, Msg: "success", Data: data, Pagination: pagination}, result.Facets})
}

func (h *AdminHandler) GetAdminPost(c *gin.Context) {
	post, err := h.posts.GetAdminPost(c.Request.Context(), c.Param("id"))
	if err != nil {
		respondBlogError(c, err)
		return
	}
	response.Success(c, adminBlog(post, false))
}

func respondBlogError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, contentcontract.ErrPostConflict):
		ginutil.RespondError(c, http.StatusConflict, "error.post_conflict", nil)
	case errors.Is(err, contentcontract.ErrInvalidTaxonomy):
		ginutil.RespondError(c, response.CodeBadRequest, "error.post_taxonomy_invalid", nil)
	case errors.Is(err, contentcontract.ErrInvalidTag):
		ginutil.RespondError(c, response.CodeBadRequest, "error.post_tag_invalid", nil)
	case errors.Is(err, contentcontract.ErrTagInUse):
		ginutil.RespondError(c, response.CodeBadRequest, "error.post_tag_in_use", nil)
	case errors.Is(err, contentcontract.ErrPostCategoryInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.post_category_invalid", nil)
	case errors.Is(err, contentcontract.ErrSlugExists):
		ginutil.RespondError(c, response.CodeBadRequest, "error.slug_exists", nil)
	case errors.Is(err, contentcontract.ErrNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.post_not_found", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, "error.post_taxonomy_failed", err)
	}
}
