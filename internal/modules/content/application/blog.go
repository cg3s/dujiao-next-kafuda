package application

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

func (s *PostService) ListBlogs(ctx context.Context, q contract.BlogQuery) (contract.BlogPage, error) {
	if len(q.Tags) > contract.MaxPostTags ||
		(q.Status != "" && q.Status != "published" && q.Status != "draft") ||
		(q.MissingLocale != "" && q.MissingLocale != "any" && !slices.Contains(constants.SupportedLocales, q.MissingLocale)) {
		return contract.BlogPage{}, contract.ErrInvalidTaxonomy
	}
	return s.posts.ListBlogs(ctx, q)
}

func (s *PostService) PublicBlogMetadata(ctx context.Context, p domain.Post) (contract.BlogPost, []contract.BlogPost, error) {
	return s.posts.GetBlogMetadata(ctx, p, true)
}

func (s *PostService) GetAdminPost(ctx context.Context, id string) (contract.BlogPost, error) {
	post, err := s.posts.GetByID(ctx, id)
	if err != nil {
		return contract.BlogPost{}, err
	}
	if post == nil {
		return contract.BlogPost{}, contract.ErrNotFound
	}
	if post.Type != constants.PostTypeBlog {
		return contract.BlogPost{Post: *post}, nil
	}
	blog, _, err := s.posts.GetBlogMetadata(ctx, *post, false)
	return blog, err
}

func (s *PostService) ListTags(ctx context.Context, q contract.TagQuery) ([]domain.PostTag, int64, error) {
	return s.posts.ListTags(ctx, q)
}

type TagInput struct {
	Name      jsonmap.JSON `json:"name"`
	Slug      string       `json:"slug"`
	SortOrder int          `json:"sort_order"`
	IsActive  *bool        `json:"is_active"`
}

var tagSlugPattern = regexp.MustCompile("^[a-z0-9]+(-[a-z0-9]+)*$")

func (s *PostService) SaveTag(ctx context.Context, id uint, input TagInput) (*domain.PostTag, error) {
	slug := strings.TrimSpace(input.Slug)
	if (id == 0 || slug != "") && (len(slug) > 80 || !tagSlugPattern.MatchString(slug)) {
		return nil, contract.ErrInvalidTag
	}
	tag := domain.PostTag{ID: id, Slug: slug, NameJSON: jsonmap.JSON{}, SortOrder: input.SortOrder, IsActive: true, Aliases: []string{}}
	for _, locale := range constants.SupportedLocales {
		name, _ := input.Name[locale].(string)
		name = strings.TrimSpace(name)
		if name == "" || utf8.RuneCountInString(name) > 80 {
			return nil, contract.ErrInvalidTag
		}
		tag.NameJSON[locale] = name
	}
	if err := s.posts.SaveTag(ctx, &tag, input.IsActive); err != nil {
		return nil, err
	}
	return &tag, nil
}

func (s *PostService) SetTagActive(ctx context.Context, id uint, active bool) error {
	return s.posts.SetTagActive(ctx, id, active)
}

func (s *PostService) DeleteTag(ctx context.Context, id uint) error {
	return s.posts.DeleteTag(ctx, id)
}

func (s *PostService) MergeTags(ctx context.Context, merge contract.TagMerge) (contract.MergeResult, error) {
	if merge.SourceID == 0 || merge.TargetID == 0 || merge.SourceID == merge.TargetID || (!merge.Preview && merge.Token == "") {
		return contract.MergeResult{}, contract.ErrInvalidTaxonomy
	}
	return s.posts.MergeTags(ctx, merge)
}

func (s *PostService) BatchTaxonomy(ctx context.Context, batch contract.BatchTaxonomy) error {
	if len(batch.Posts) == 0 || len(batch.Posts) > 100 ||
		(!batch.SetCategory && len(batch.AddTagIDs)+len(batch.RemoveTagIDs) == 0) ||
		(batch.CategoryID != nil && *batch.CategoryID == 0) ||
		len(batch.AddTagIDs) > contract.MaxPostTags || len(batch.RemoveTagIDs) > contract.MaxPostTags {
		return contract.ErrInvalidTaxonomy
	}
	seen := map[uint]bool{}
	for _, p := range batch.Posts {
		if p.ID == 0 || p.UpdatedAt.IsZero() || seen[p.ID] {
			return contract.ErrInvalidTaxonomy
		}
		seen[p.ID] = true
	}
	for _, id := range batch.AddTagIDs {
		if slices.Contains(batch.RemoveTagIDs, id) {
			return contract.ErrInvalidTaxonomy
		}
	}
	return s.posts.ApplyTaxonomy(ctx, batch)
}
