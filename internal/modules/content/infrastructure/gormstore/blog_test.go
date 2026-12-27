package gormstore

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

func TestBackfillBlogMetadataAndStablePaging(t *testing.T) {
	db := setupContentStoreTest(t)
	when := time.Date(2025, 1, 1, 8, 0, 0, 0, time.UTC)
	var posts []domain.Post
	for i := 0; i < 292; i++ {
		posts = append(posts, domain.Post{Slug: fmt.Sprintf("post-%d", i), Type: "blog", TitleJSON: jsonmap.JSON{"zh-CN": "标题"}, ContentJSON: jsonmap.JSON{"zh-CN": "<p>内容</p>"},
			IsPublished: true, PublishedAt: &when, CreatedAt: when})
	}
	posts[0].ContentJSON = jsonmap.JSON{"zh-CN": strings.Repeat("字", 401), "zh-TW": "<p>&nbsp;<br/></p>", "en-US": strings.Repeat("word ", 201)}
	if err := db.CreateInBatches(&posts, 32).Error; err != nil {
		t.Fatal(err)
	}
	if err := BackfillBlogMetadata(db); err != nil {
		t.Fatal(err)
	}
	if err := BackfillBlogMetadata(db); err != nil {
		t.Fatal(err)
	}
	var first domain.Post
	if err := db.First(&first).Error; err != nil {
		t.Fatal(err)
	}
	if first.UpdatedAt.IsZero() || !first.PublishedAt.Equal(when) || first.ContentJSON["en-US"] != posts[0].ContentJSON["en-US"] || first.ReadingMinutesJSON["zh-CN"] != float64(2) || first.ReadingMinutesJSON["zh-TW"] != float64(0) || first.ReadingMinutesJSON["en-US"] != float64(2) {
		t.Fatalf("unexpected metadata %#v", first)
	}
	store := NewPostStore(db)
	seen := map[uint]bool{}
	for i := 1; i <= 25; i++ {
		page, err := store.ListBlogs(context.Background(), contract.BlogQuery{Public: true, Card: true, Page: i, PageSize: 12})
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 292 || len(page.Posts) != min(12, 292-(i-1)*12) {
			t.Fatalf("page %d returned %d/%d posts", i, len(page.Posts), page.Total)
		}
		for _, item := range page.Posts {
			if seen[item.Post.ID] || item.Post.ID != uint(292-len(seen)) || item.Post.ContentJSON != nil {
				t.Fatalf("duplicate, unstable or full-content row at page %d: %#v", i, item)
			}
			seen[item.Post.ID] = true
		}
	}
	if len(seen) != 292 {
		t.Fatalf("got %d posts", len(seen))
	}
}
