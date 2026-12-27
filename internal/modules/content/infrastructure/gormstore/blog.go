package gormstore

import (
	"context"
	"slices"
	"strings"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func blogPosts(db *gorm.DB, public bool) *gorm.DB {
	query := db.Model(&domain.Post{}).Where("deleted_at IS NULL AND type = ?", constants.PostTypeBlog)
	if public {
		query = query.Where("is_published = ?", true)
	}
	return query
}

// 分类数在选定分类前计算。未归类或分类已隐藏的文章仍计入「全部」。
func categoryCounts(posts *gorm.DB, categories []domain.PostCategory) (int64, error) {
	var counts []contract.CategoryCount
	if err := posts.Select("COALESCE(category_id,0) AS id, COUNT(*) AS count").Group("category_id").Scan(&counts).Error; err != nil {
		return 0, err
	}
	var total int64
	byID := map[uint]int64{}
	for _, row := range counts {
		total += row.Count
		byID[row.ID] += row.Count
	}
	for _, category := range categories {
		if category.ParentID != nil && *category.ParentID != 0 {
			byID[*category.ParentID] += byID[category.ID]
		}
	}
	for i := range categories {
		categories[i].PostCount = byID[categories[i].ID]
	}
	return total, nil
}

func tagCounts(db, posts *gorm.DB) (map[uint]int64, error) {
	var rows []contract.CategoryCount
	if err := db.Model(&domain.PostTagLink{}).Select("tag_id AS id, COUNT(*) AS count").
		Where("post_id IN (?)", posts.Select("id")).Group("tag_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	byID := map[uint]int64{}
	for _, row := range rows {
		byID[row.ID] = row.Count
	}
	return byID, nil
}

type blogTerms struct {
	categories []domain.PostCategory
	tags       []domain.PostTag
}

func loadTerms(db *gorm.DB, public bool) (blogTerms, error) {
	var terms blogTerms
	query := db.Where("deleted_at IS NULL")
	if public {
		query = visibleCategories(db)
	}
	if err := query.Order("sort_order,id").Find(&terms.categories).Error; err != nil {
		return terms, err
	}
	if err := canonicalTags(db, public).Order("sort_order,id").Find(&terms.tags).Error; err != nil {
		return terms, err
	}
	return terms, tagAliases(db, terms.tags)
}

func tagTerm(tag domain.PostTag) contract.BlogTerm {
	return contract.BlogTerm{ID: tag.ID, Slug: tag.Slug, Name: tag.NameJSON}
}

// 页面内所有文章只查一次标签关系，分类和标签按运营排序展示。
func (t blogTerms) enrich(db *gorm.DB, posts []domain.Post) ([]contract.BlogPost, error) {
	ids := make([]uint, 0, len(posts))
	for _, post := range posts {
		ids = append(ids, post.ID)
	}
	links, err := postTagIDs(db, ids)
	if err != nil {
		return nil, err
	}
	results := make([]contract.BlogPost, 0, len(posts))
	for _, post := range posts {
		item := contract.BlogPost{Post: post, Tags: []contract.BlogTerm{}}
		for _, category := range t.categories {
			if post.CategoryID != nil && category.ID == *post.CategoryID {
				item.Category = &contract.BlogTerm{ID: category.ID, Name: category.NameJSON, Slug: category.Slug}
				break
			}
		}
		for _, tag := range t.tags {
			if slices.Contains(links[post.ID], tag.ID) {
				item.Tags = append(item.Tags, tagTerm(tag))
			}
		}
		results = append(results, item)
	}
	return results, nil
}

func (t blogTerms) filterTags(db, posts *gorm.DB, slugs []string, facets *contract.BlogFacets) *gorm.DB {
	bySlug := map[string]uint{}
	for _, tag := range t.tags {
		bySlug[tag.Slug] = tag.ID
		for _, alias := range tag.Aliases {
			bySlug[alias] = tag.ID
		}
	}
	ids := []uint{}
	for _, slug := range slugs {
		id := bySlug[slug]
		if id == 0 {
			facets.InvalidTags = append(facets.InvalidTags, slug)
		} else if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(facets.InvalidTags) > 0 {
		return posts.Where("1 = 0")
	}
	if len(ids) > 0 {
		matches := db.Model(&domain.PostTagLink{}).Select("post_id").Where("tag_id IN ?", ids).
			Group("post_id").Having("COUNT(DISTINCT tag_id) = ?", len(ids))
		posts = posts.Where("id IN (?)", matches)
	}
	return posts
}

func (t blogTerms) filterCategory(posts *gorm.DB, q contract.BlogQuery, facets *contract.BlogFacets) *gorm.DB {
	id := q.CategoryID
	if q.Category != "" {
		for _, category := range t.categories {
			if category.Slug == q.Category {
				id = &category.ID
				break
			}
		}
		if id == nil {
			facets.InvalidCategory = q.Category
			return posts.Where("1 = 0")
		}
	}
	if id == nil {
		return posts
	}
	if *id == 0 {
		return posts.Where("category_id IS NULL OR category_id = 0")
	}
	ids := []uint{*id}
	for _, category := range t.categories {
		if category.ParentID != nil && *category.ParentID == *id {
			ids = append(ids, category.ID)
		}
	}
	return posts.Where("category_id IN ?", ids)
}

func blogFilters(db *gorm.DB, q contract.BlogQuery) *gorm.DB {
	posts := blogPosts(db, q.Public)
	if !q.Public {
		if q.Status != "" {
			posts = posts.Where("is_published = ?", q.Status == "published")
		}
		if q.Untagged {
			posts = posts.Where("NOT EXISTS (SELECT 1 FROM post_tag_links WHERE post_id = posts.id)")
		}
		if q.MissingLocale != "" {
			conditions := []string{}
			// JSON 键只取自项目内的固定语言列表。
			for _, locale := range constants.SupportedLocales {
				if q.MissingLocale != locale && q.MissingLocale != "any" {
					continue
				}
				title := gormutil.JSONTextExpr(db, "title_json", locale)
				minutes := gormutil.JSONTextExpr(db, "reading_minutes_json", locale)
				conditions = append(conditions, "TRIM(COALESCE("+title+", '')) = '' OR COALESCE(CAST("+minutes+" AS INTEGER),0) = 0")
			}
			if len(conditions) > 0 {
				posts = posts.Where(strings.Join(conditions, " OR "))
			}
		}
	}
	if term := strings.TrimSpace(q.Search); term != "" {
		condition, args := literalSearch(db, term, "title_json", "summary_json")
		tags := searchTags(db, canonicalTags(db, q.Public), term).Select("id")
		matchingLinks := db.Model(&domain.PostTagLink{}).Select("post_id").Where("tag_id IN (?)", tags)
		posts = posts.Where(db.Where(condition, args...).Or("id IN (?)", matchingLinks))
	}
	return posts
}

func (s *PostStore) ListBlogs(ctx context.Context, q contract.BlogQuery) (contract.BlogPage, error) {
	db := withContext(s.db, ctx)
	var page contract.BlogPage
	terms, err := loadTerms(db, q.Public)
	if err != nil {
		return page, err
	}
	facets := &contract.BlogFacets{InvalidTags: []string{}, Categories: []contract.CategoryCount{}, Tags: []contract.TagCount{}}
	base := terms.filterTags(db, blogFilters(db, q), q.Tags, facets).Session(&gorm.Session{})
	filtered := terms.filterCategory(base, q, facets).Session(&gorm.Session{})
	if q.Facets {
		facets.Total, err = categoryCounts(base, terms.categories)
		if err != nil {
			return page, err
		}
		for _, category := range terms.categories {
			facets.Categories = append(facets.Categories, contract.CategoryCount{ID: category.ID, Count: category.PostCount})
		}
		counts, err := tagCounts(db, filtered)
		if err != nil {
			return page, err
		}
		for _, tag := range terms.tags {
			facets.Tags = append(facets.Tags, contract.TagCount{BlogTerm: tagTerm(tag), Count: counts[tag.ID], Aliases: tag.Aliases})
		}
		page.Facets = facets
	}
	if err = filtered.Count(&page.Total).Error; err != nil {
		return page, err
	}
	order := "created_at DESC, id DESC"
	if q.Public {
		order = "published_at DESC NULLS LAST, created_at DESC, id DESC"
		if q.Oldest {
			order = "published_at ASC NULLS LAST, created_at ASC, id ASC"
		}
	}
	data := gormutil.ApplyPagination(filtered, q.Page, q.PageSize).Order(order)
	if q.Card {
		data = data.Omit("content_json")
	}
	var posts []domain.Post
	if err := data.Find(&posts).Error; err != nil {
		return page, err
	}
	page.Posts, err = terms.enrich(db, posts)
	return page, err
}

func (s *PostStore) GetBlogMetadata(ctx context.Context, post domain.Post, public bool) (contract.BlogPost, []contract.BlogPost, error) {
	db := withContext(s.db, ctx)
	terms, err := loadTerms(db, public)
	if err != nil {
		return contract.BlogPost{}, nil, err
	}
	posts := []domain.Post{post}
	if public {
		// 先按共有启用标签数排序，再优先同一可见分类，剩余位置用最新文章补足。
		var categoryID uint
		for _, category := range terms.categories {
			if post.CategoryID != nil && category.ID == *post.CategoryID {
				categoryID = category.ID
				break
			}
		}
		shared := db.Model(&domain.PostTagLink{}).Select("tag_id").Where("post_id = ? AND tag_id IN (?)", post.ID, canonicalTags(db, true).Select("id"))
		order := clause.OrderBy{Expression: clause.Expr{
			SQL:  "(SELECT COUNT(*) FROM post_tag_links WHERE post_id = posts.id AND tag_id IN (?)) DESC, CASE WHEN category_id = ? THEN 0 ELSE 1 END, published_at DESC NULLS LAST, created_at DESC, id DESC",
			Vars: []any{shared, categoryID},
		}}
		var related []domain.Post
		if err := blogPosts(db, true).Where("id <> ?", post.ID).Omit("content_json").Clauses(order).Limit(3).Find(&related).Error; err != nil {
			return contract.BlogPost{}, nil, err
		}
		posts = append(posts, related...)
	}
	enriched, err := terms.enrich(db, posts)
	if err != nil {
		return contract.BlogPost{}, nil, err
	}
	return enriched[0], enriched[1:], nil
}
