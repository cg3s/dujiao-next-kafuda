package http_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	contentapp "github.com/dujiao-next/internal/modules/content/application"
	contentdomain "github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/modules/content/infrastructure/gormstore"
	contenthttp "github.com/dujiao-next/internal/modules/content/transport/http"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type blogAPI struct {
	t      *testing.T
	router *gin.Engine
	db     *gorm.DB
}

func newBlogAPI(t *testing.T) blogAPI {
	t.Helper()
	handler, posts, db := setupAdminContentHandlerTest(t)
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { conn.Close() })
	router := adminContentTestRouter(handler)
	categories := contentapp.NewPostCategoryService(gormstore.NewPostCategoryStore(db))
	contenthttp.RegisterPublicRoutes(router.Group("/api/v1/public"), contenthttp.NewPublicHandler(posts, categories, nil))
	return blogAPI{t, router, db}
}

func (a blogAPI) call(want int, method, path, body string) map[string]any {
	a.t.Helper()
	res := requestAdminContent(a.t, a.router, method, "/api/v1/"+path, body)
	var data map[string]any
	if err := json.Unmarshal(res.Body.Bytes(), &data); err != nil || data["status_code"] != float64(want) {
		a.t.Fatalf("%s %s want %d, got %s", method, path, want, res.Body.String())
	}
	return data
}

func (a blogAPI) get(path string) map[string]any {
	a.t.Helper()
	return a.call(0, http.MethodGet, path, "")
}

func (a blogAPI) seed() {
	a.t.Helper()
	for _, body := range []string{
		`{"slug":"parent","name":{"zh-CN":"父级"}}`,
		`{"slug":"child","name":{"zh-CN":"分类"},"parent_id":1}`,
		`{"slug":"other","name":{"zh-CN":"其他"}}`,
	} {
		a.call(0, "POST", "admin/post-categories", body)
	}
	for _, slug := range []string{"model", "review", "private"} {
		a.call(0, "POST", "admin/post-tags", fmt.Sprintf(`{"slug":"%s","name":{"zh-CN":"简%s","zh-TW":"繁%s","en-US":"Tag%s"}}`, slug, slug, slug, slug))
	}
	for _, body := range []string{
		`{"type":"blog","slug":"first","is_published":true,"title":{"zh-CN":"第一篇","zh-TW":"第一篇","en-US":"First"},"summary":{"zh-TW":"100%_OK"},"content":{"zh-CN":"<p>中文</p>","zh-TW":"<p>繁體</p>","en-US":"<p>Original English body</p>"},"category_id":2,"tag_ids":[1,1,2,3],"product_ids":[99]}`,
		`{"type":"blog","slug":"second","is_published":true,"title":{"zh-CN":"第二篇"},"content":{"zh-CN":"第二篇"},"category_id":3,"tag_ids":[1]}`,
		`{"type":"blog","slug":"third","is_published":true,"title":{"zh-CN":"第三篇"},"tag_ids":[]}`,
		`{"type":"blog","slug":"draft","title":{"en-US":"Draft"},"content":{"en-US":"<p>&nbsp;<br></p>"},"category_id":2,"tag_ids":[1,2]}`,
		`{"type":"notice","slug":"notice","title":{"zh-CN":"公告"},"is_published":true}`,
	} {
		a.call(0, "POST", "admin/posts", body)
	}
	a.call(0, "PATCH", "admin/post-tags/3/status", `{"is_active":false}`)
}

func TestBlogPublicSearchFacetsDetailAndVisibility(t *testing.T) {
	a := newBlogAPI(t)
	a.seed()
	const base = "public/posts?type=blog&view=card&include=facets"
	data := a.get(base + "&category=parent&tags=model&page_size=1")
	cards := data["data"].([]any)
	facets := data["facets"].(map[string]any)
	if len(cards) != 1 || cards[0].(map[string]any)["slug"] != "first" || facets["total"] != float64(2) {
		t.Fatalf("bad filtered page %#v", data)
	}
	card := cards[0].(map[string]any)
	if _, ok := card["content"]; ok || len(card["tags"].([]any)) != 2 || card["category"].(map[string]any)["slug"] != "child" || card["reading_minutes"].(map[string]any)["en-US"] != float64(1) {
		t.Fatalf("bad card %#v", card)
	}
	for _, row := range facets["categories"].([]any) {
		if row.(map[string]any)["count"] != float64(1) {
			t.Fatalf("categories should ignore parent filter %#v", facets)
		}
	}
	if tags := facets["tags"].([]any); len(tags) != 2 || tags[1].(map[string]any)["count"] != float64(1) {
		t.Fatalf("bad tags %#v", tags)
	}
	for query, want := range map[string]int{
		"&tags=model,review,model": 1, "&tags=model&search=繁review": 1,
		"&search=100%25_OK": 1, "&search=%25": 1, "&search=_": 1,
		"&search=First": 1, "&search=Original": 0, "&search=private": 0,
		"&tags=private": 0, "&category=unknown": 0, "&tags=missing,model": 0,
		"&page_size=1&page=2": 3,
	} {
		res := a.get(base + query)
		if res["pagination"].(map[string]any)["total"] != float64(want) {
			t.Errorf("%s want %d, got %#v", query, want, res)
		}
	}
	invalid := a.get(base + "&tags=private&category=unknown")["facets"].(map[string]any)
	if invalid["invalid_category"] != "unknown" || len(invalid["invalid_tags"].([]any)) != 1 {
		t.Fatalf("invalid terms not reported %#v", invalid)
	}
	detail := a.get("public/posts/first")["data"].(map[string]any)
	related := detail["related_posts"].([]any)
	if len(related) != 2 || related[0].(map[string]any)["slug"] != "second" || detail["content"] == nil {
		t.Fatalf("bad detail %#v", detail)
	}
	legacy := a.get("public/posts?type=blog")["data"].([]any)
	if len(legacy) != 3 || legacy[2].(map[string]any)["content"] == nil {
		t.Fatalf("legacy response lost body %#v", legacy)
	}
	if got := a.get("public/post-categories")["data"].([]any)[0].(map[string]any)["post_count"]; got != float64(1) {
		t.Fatalf("public count %v", got)
	}
	a.call(0, "PATCH", "admin/post-categories/1/status", `{"is_active":false}`)
	if got := a.get("public/posts/first")["data"].(map[string]any)["category"]; got != nil {
		t.Fatalf("inactive parent should hide child: %#v", got)
	}
	if got := a.get(base + "&category=child")["data"].([]any); len(got) != 0 {
		t.Fatalf("inactive category still filterable %#v", got)
	}
}

func TestBlogAdminFiltersVersionsAndBatchRollback(t *testing.T) {
	a := newBlogAPI(t)
	a.seed()
	const base = "admin/posts?type=blog&view=card"
	for query, want := range map[string]int{
		"&category_id=1": 2, "&category_id=0": 1, "&untagged=true": 1, "&tags=private": 1,
		"&status=draft": 1, "&missing_locale=any": 3, "&missing_locale=en-US&status=published": 2,
	} {
		page := a.get(base + query)
		if page["pagination"].(map[string]any)["total"] != float64(want) {
			t.Errorf("%s want %d, got %#v", query, want, page)
		}
		for _, post := range page["data"].([]any) {
			if _, ok := post.(map[string]any)["content"]; ok {
				t.Fatal("admin list returned body")
			}
		}
	}
	if got := a.get("admin/post-categories?tree=1")["data"].([]any)[0].(map[string]any)["post_count"]; got != float64(2) {
		t.Fatalf("admin count %v", got)
	}
	first := a.get("admin/posts/1")["data"].(map[string]any)
	second := a.get("admin/posts/2")["data"].(map[string]any)
	if first["locales"].(map[string]any)["en-US"] != true || first["summary_locales"].(map[string]any)["en-US"] != false {
		t.Fatalf("bad locale map %#v", first)
	}
	const path = "admin/posts/batch-taxonomy"
	batch := fmt.Sprintf(`{"posts":[{"id":1,"updated_at":%q},{"id":2,"updated_at":%q}],"category_id":3,"add_tag_ids":[2],"remove_tag_ids":[1]}`, first["updated_at"], second["updated_at"])
	a.call(409, "PATCH", path, strings.Replace(batch, second["updated_at"].(string), "2025-01-01T00:00:00Z", 1))
	a.call(400, "PATCH", path, strings.Replace(batch, `"category_id":3`, `"category_id":1`, 1))
	a.call(400, "PATCH", path, strings.Replace(batch, `"add_tag_ids":[2]`, `"add_tag_ids":[3]`, 1))
	if got := a.get("admin/posts/1")["data"].(map[string]any); got["category_id"] != float64(2) || got["updated_at"] != first["updated_at"] || len(got["tag_ids"].([]any)) != 3 {
		t.Fatalf("partial update %#v", got)
	}
	a.call(0, "PATCH", path, batch)
	a.call(409, "PATCH", path, batch)
	updated := a.get("admin/posts/1")["data"].(map[string]any)
	if updated["category_id"] != float64(3) || updated["published_at"] != first["published_at"] || updated["slug"] != first["slug"] || len(updated["tag_ids"].([]any)) != 2 || updated["content"].(map[string]any)["en-US"] != first["content"].(map[string]any)["en-US"] {
		t.Fatalf("changed protected data %#v", updated)
	}
	var products []contentdomain.PostProduct
	if err := a.db.Where("post_id = 1").Find(&products).Error; err != nil || len(products) != 1 || products[0].ProductID != 99 {
		t.Fatalf("lost product: %#v %v", products, err)
	}
	a.call(0, "PATCH", path, fmt.Sprintf(`{"posts":[{"id":1,"updated_at":%q}],"category_id":null}`, updated["updated_at"]))
	if got := a.get("admin/posts/1")["data"].(map[string]any)["category_id"]; got != nil {
		t.Fatalf("did not clear category: %v", got)
	}
}

func TestTagValidationMergeAliasesAndPostEdit(t *testing.T) {
	a := newBlogAPI(t)
	a.seed()
	a.call(400, "POST", "admin/post-tags", `{"slug":"new","name":{"zh-CN":"缺翻译"}}`)
	a.call(400, "POST", "admin/post-tags", `{"slug":"review","name":{"zh-CN":"简","zh-TW":"繁","en-US":"EN"}}`)
	a.call(400, "PUT", "admin/post-tags/1", `{"slug":"changed","name":{"zh-CN":"简","zh-TW":"繁","en-US":"EN"}}`)
	a.call(400, "DELETE", "admin/post-tags/1", "")
	a.call(400, "POST", "admin/posts", `{"slug":"bad","type":"notice","title":{"zh-CN":"公告"},"tag_ids":[1]}`)
	a.call(400, "POST", "admin/posts", `{"slug":"bad","type":"blog","title":{"zh-CN":"文章"},"tag_ids":[3]}`)
	const merge = "admin/post-tags/2/merge"
	preview := a.call(0, "POST", merge, `{"target_id":1,"preview":true}`)["data"].(map[string]any)
	if preview["overlap_count"] != float64(2) || preview["merged_count"] != float64(3) {
		t.Fatalf("wrong preview %#v", preview)
	}
	a.call(409, "POST", merge, `{"target_id":1,"preview":false,"token":"stale"}`)
	a.call(0, "POST", merge, fmt.Sprintf(`{"target_id":1,"preview":false,"token":%q}`, preview["token"]))
	got := a.get("admin/post-tags?search=review")["data"].([]any)
	if len(got) != 1 || got[0].(map[string]any)["post_count"] != float64(3) || got[0].(map[string]any)["aliases"].([]any)[0] != "review" {
		t.Fatalf("bad aliases %#v", got)
	}
	if got := a.get("public/posts?type=blog&view=card&tags=review,model")["data"].([]any); len(got) != 2 {
		t.Fatalf("alias should resolve once %#v", got)
	}
	first := a.get("admin/posts/1")["data"].(map[string]any)
	delete(first, "tag_ids")
	first["is_published"] = false
	body, _ := json.Marshal(first)
	a.call(0, "PUT", "admin/posts/1", string(body))
	a.call(409, "PUT", "admin/posts/1", string(body))
	edited := a.get("admin/posts/1")["data"].(map[string]any)
	if len(edited["tag_ids"].([]any)) != 2 {
		t.Fatalf("omitting tags should preserve inactive tags %#v", edited)
	}
	edited["tag_ids"] = []uint{}
	edited["is_published"] = true
	body, _ = json.Marshal(edited)
	a.call(0, "PUT", "admin/posts/1", string(body))
	edited = a.get("admin/posts/1")["data"].(map[string]any)
	if len(edited["tag_ids"].([]any)) != 0 || edited["published_at"] != first["published_at"] {
		t.Fatalf("failed to clear tags or original date changed %#v", edited)
	}
	a.call(0, "DELETE", "admin/post-tags/3", "")
}
