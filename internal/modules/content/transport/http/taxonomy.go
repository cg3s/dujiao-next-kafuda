package contenthttp

import (
	"encoding/json"
	"net/http"

	contentapp "github.com/dujiao-next/internal/modules/content/application"
	contentcontract "github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/gin-gonic/gin"
)

func (h *AdminHandler) BatchTaxonomy(c *gin.Context) {
	var req struct {
		Posts        []contentcontract.PostVersion `json:"posts"`
		CategoryID   json.RawMessage               `json:"category_id"`
		AddTagIDs    []uint                        `json:"add_tag_ids"`
		RemoveTagIDs []uint                        `json:"remove_tag_ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	batch := contentcontract.BatchTaxonomy{Posts: req.Posts, SetCategory: req.CategoryID != nil, AddTagIDs: req.AddTagIDs, RemoveTagIDs: req.RemoveTagIDs}
	// 省略分类不修改，显式 null 清空，非零 ID 设置目标分类。
	if batch.SetCategory {
		if err := json.Unmarshal(req.CategoryID, &batch.CategoryID); err != nil {
			respondBlogError(c, contentcontract.ErrInvalidTaxonomy)
			return
		}
	}
	if err := h.posts.BatchTaxonomy(c.Request.Context(), batch); err != nil {
		respondBlogError(c, err)
		return
	}
	response.Success(c, gin.H{"updated": len(req.Posts)})
}

func (h *AdminHandler) GetTags(c *gin.Context) {
	page, size := ginutil.ParsePagination(c)
	all := c.Query("all") == "true"
	if all {
		size = 0
		page = 1
	}
	tags, total, err := h.posts.ListTags(c.Request.Context(), contentcontract.TagQuery{Page: page, PageSize: size, Search: c.Query("search")})
	if err != nil {
		respondBlogError(c, err)
		return
	}
	if all {
		size = max(len(tags), 1)
	}
	response.SuccessWithPage(c, tags, response.BuildPagination(page, size, total))
}

func tagID(c *gin.Context) (uint, bool) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil || id == 0 {
		ginutil.RespondError(c, response.CodeBadRequest, "error.invalid_id", nil)
		return 0, false
	}
	return id, true
}

func (h *AdminHandler) SaveTag(c *gin.Context) {
	var id uint
	if c.Request.Method == http.MethodPut {
		parsed, ok := tagID(c)
		if !ok {
			return
		}
		id = parsed
	}
	var input contentapp.TagInput
	if err := c.ShouldBindJSON(&input); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	tag, err := h.posts.SaveTag(c.Request.Context(), id, input)
	if err != nil {
		respondBlogError(c, err)
		return
	}
	response.Success(c, tag)
}

func (h *AdminHandler) PatchTagStatus(c *gin.Context) {
	id, ok := tagID(c)
	if !ok {
		return
	}
	var req struct {
		IsActive *bool `json:"is_active" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	if err := h.posts.SetTagActive(c.Request.Context(), id, *req.IsActive); err != nil {
		respondBlogError(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AdminHandler) DeleteTag(c *gin.Context) {
	id, ok := tagID(c)
	if !ok {
		return
	}
	if err := h.posts.DeleteTag(c.Request.Context(), id); err != nil {
		respondBlogError(c, err)
		return
	}
	response.Success(c, nil)
}

func (h *AdminHandler) MergeTags(c *gin.Context) {
	id, ok := tagID(c)
	if !ok {
		return
	}
	var req struct {
		TargetID uint   `json:"target_id"`
		Preview  *bool  `json:"preview" binding:"required"`
		Token    string `json:"token"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	result, err := h.posts.MergeTags(c.Request.Context(), contentcontract.TagMerge{SourceID: id, TargetID: req.TargetID, Preview: *req.Preview, Token: req.Token})
	if err != nil {
		respondBlogError(c, err)
		return
	}
	response.Success(c, result)
}
