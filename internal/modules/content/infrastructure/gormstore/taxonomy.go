package gormstore

import (
	"context"
	"slices"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// BackfillBlogMetadata 只补旧博客缺少的派生字段。分批读取正文，保留历史发布日期和所有编辑字段。
func BackfillBlogMetadata(db *gorm.DB) error {
	var last uint
	for {
		var posts []domain.Post
		err := db.Select("id", "content_json", "created_at", "updated_at").
			Where("id > ? AND type = ? AND deleted_at IS NULL AND reading_minutes_json IS NULL", last, constants.PostTypeBlog).
			Order("id").Limit(64).Find(&posts).Error
		if err != nil || len(posts) == 0 {
			return err
		}
		for i := range posts {
			posts[i].ReadingMinutesJSON = domain.ReadingMinutes(posts[i].ContentJSON)
		}
		if err := db.Transaction(func(tx *gorm.DB) error {
			for _, post := range posts {
				fields := map[string]any{"reading_minutes_json": post.ReadingMinutesJSON}
				if post.UpdatedAt.IsZero() {
					stamp := post.CreatedAt
					if stamp.IsZero() {
						stamp = tx.NowFunc()
					}
					fields["updated_at"] = stamp.UTC().Truncate(time.Microsecond)
				}
				if err := tx.Model(&domain.Post{}).Where("id = ? AND reading_minutes_json IS NULL", post.ID).UpdateColumns(fields).Error; err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		last = posts[len(posts)-1].ID
	}
}

// PostgreSQL 时间戳精度为微秒。相同时间片内的两次变更也必须能被识别。
func nextVersion(db *gorm.DB, prev time.Time) time.Time {
	now := db.NowFunc().UTC().Truncate(time.Microsecond)
	if !now.After(prev) {
		return prev.Add(time.Microsecond)
	}
	return now
}

// ValidateCategory 在写事务中重新确认分类仍可分配。
func (s *PostStore) ValidateCategory(ctx context.Context, id uint) error {
	db := withContext(s.db, ctx)
	var categories []domain.PostCategory
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND is_active = ? AND deleted_at IS NULL", id, true).Find(&categories).Error; err != nil {
		return err
	}
	if len(categories) != 1 {
		return contract.ErrPostCategoryInvalid
	}
	children, err := NewPostCategoryStore(db).CountChildren(ctx, id)
	if err != nil {
		return err
	}
	if children > 0 {
		return contract.ErrPostCategoryInvalid
	}
	if parent := categories[0].ParentID; parent != nil && *parent != 0 {
		var count int64
		if err := db.Model(&domain.PostCategory{}).Where("id = ? AND is_active = ? AND deleted_at IS NULL", *parent, true).Count(&count).Error; err != nil {
			return err
		}
		if count == 0 {
			return contract.ErrPostCategoryInvalid
		}
	}
	return nil
}

func lockTags(db *gorm.DB, ids []uint) (map[uint]domain.PostTag, error) {
	out := make(map[uint]domain.PostTag)
	if len(ids) == 0 {
		return out, nil
	}
	var tags []domain.PostTag
	if err := db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id IN ? AND deleted_at IS NULL AND merged_into_id IS NULL", ids).
		Order("id").Find(&tags).Error; err != nil {
		return nil, err
	}
	for _, tag := range tags {
		out[tag.ID] = tag
	}
	for _, id := range ids {
		if id == 0 || out[id].ID == 0 {
			return nil, contract.ErrInvalidTag
		}
	}
	return out, nil
}

func postTagIDs(db *gorm.DB, postIDs []uint) (map[uint][]uint, error) {
	result := make(map[uint][]uint, len(postIDs))
	if len(postIDs) == 0 {
		return result, nil
	}
	var links []domain.PostTagLink
	if err := db.Where("post_id IN ?", postIDs).Order("tag_id").Find(&links).Error; err != nil {
		return nil, err
	}
	for _, link := range links {
		result[link.PostID] = append(result[link.PostID], link.TagID)
	}
	return result, nil
}

func replaceTags(db *gorm.DB, id uint, ids []uint) error {
	ids = slices.Compact(slices.Sorted(slices.Values(ids)))
	if len(ids) > contract.MaxPostTags {
		return contract.ErrInvalidTag
	}
	if err := db.Where("post_id = ?", id).Delete(&domain.PostTagLink{}).Error; err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	links := make([]domain.PostTagLink, 0, len(ids))
	for _, tagID := range ids {
		links = append(links, domain.PostTagLink{PostID: id, TagID: tagID})
	}
	return db.Create(&links).Error
}

// SetPostTags 调用方负责文章事务及版本校验。允许保留既有停用标签，拒绝新分配。
func (s *PostStore) SetPostTags(ctx context.Context, id uint, ids []uint) error {
	if len(ids) > contract.MaxPostTags {
		return contract.ErrInvalidTag
	}
	db := withContext(s.db, ctx)
	current, err := postTagIDs(db, []uint{id})
	if err != nil {
		return err
	}
	tags, err := lockTags(db, slices.Concat(current[id], ids))
	if err != nil {
		return err
	}
	for _, tagID := range ids {
		if !tags[tagID].IsActive && !slices.Contains(current[id], tagID) {
			return contract.ErrInvalidTag
		}
	}
	return replaceTags(db, id, ids)
}

// ApplyTaxonomy 整批按标签、文章 ID 的稳定顺序加锁。只写分类、标签关系与版本。
func (s *PostStore) ApplyTaxonomy(ctx context.Context, batch contract.BatchTaxonomy) error {
	return withContext(s.db, ctx).Transaction(func(tx *gorm.DB) error {
		if batch.SetCategory && batch.CategoryID != nil {
			if err := NewPostStore(tx).ValidateCategory(ctx, *batch.CategoryID); err != nil {
				return err
			}
		}
		tags, err := lockTags(tx, slices.Concat(batch.AddTagIDs, batch.RemoveTagIDs))
		if err != nil {
			return err
		}
		for _, id := range batch.AddTagIDs {
			if !tags[id].IsActive {
				return contract.ErrInvalidTag
			}
		}
		versions := map[uint]time.Time{}
		ids := make([]uint, 0, len(batch.Posts))
		for _, post := range batch.Posts {
			versions[post.ID] = post.UpdatedAt
			ids = append(ids, post.ID)
		}
		var posts []domain.Post
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "updated_at").
			Where("id IN ? AND type = ? AND deleted_at IS NULL", ids, constants.PostTypeBlog).
			Order("id").Find(&posts).Error; err != nil {
			return err
		}
		if len(posts) != len(ids) {
			return contract.ErrPostConflict
		}
		current, err := postTagIDs(tx, ids)
		if err != nil {
			return err
		}
		for _, post := range posts {
			if !versions[post.ID].Equal(post.UpdatedAt) {
				return contract.ErrPostConflict
			}
			fields := map[string]any{"updated_at": nextVersion(tx, post.UpdatedAt)}
			if batch.SetCategory {
				fields["category_id"] = batch.CategoryID
			}
			if len(tags) > 0 {
				tagIDs := slices.DeleteFunc(current[post.ID], func(id uint) bool { return slices.Contains(batch.RemoveTagIDs, id) })
				if err := replaceTags(tx, post.ID, append(tagIDs, batch.AddTagIDs...)); err != nil {
					return err
				}
			}
			if err := tx.Model(&domain.Post{}).Where("id = ?", post.ID).UpdateColumns(fields).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
