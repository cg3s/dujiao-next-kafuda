package gormstore

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func canonicalTags(db *gorm.DB, public bool) *gorm.DB {
	query := db.Model(&domain.PostTag{}).Where("deleted_at IS NULL AND merged_into_id IS NULL")
	if public {
		query = query.Where("is_active = ?", true)
	}
	return query
}

func literalSearch(db *gorm.DB, search string, fields ...string) (string, []any) {
	condition, n := gormutil.BuildLocalizedLikeCondition(db, []string{"slug"}, fields)
	escaped := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(search)
	return strings.ReplaceAll(condition, "?", "? ESCAPE '!'"), gormutil.RepeatLikeArgs("%"+escaped+"%", n)
}

func searchTags(db, query *gorm.DB, search string) *gorm.DB {
	condition, args := literalSearch(db, search, "name_json")
	aliasCondition, aliasArgs := literalSearch(db, search)
	aliases := db.Model(&domain.PostTag{}).Select("merged_into_id").
		Where("deleted_at IS NULL AND merged_into_id IS NOT NULL").Where(aliasCondition, aliasArgs...)
	return query.Where(db.Where(condition, args...).Or("id IN (?)", aliases))
}

func tagAliases(db *gorm.DB, tags []domain.PostTag) error {
	ids := make([]uint, 0, len(tags))
	byID := map[uint]*domain.PostTag{}
	for i := range tags {
		ids = append(ids, tags[i].ID)
		tags[i].Aliases = []string{}
		byID[tags[i].ID] = &tags[i]
	}
	if len(ids) == 0 {
		return nil
	}
	var aliases []domain.PostTag
	if err := db.Select("slug", "merged_into_id").Where("deleted_at IS NULL AND merged_into_id IN ?", ids).Order("slug").Find(&aliases).Error; err != nil {
		return err
	}
	for _, alias := range aliases {
		tag := byID[*alias.MergedIntoID]
		tag.Aliases = append(tag.Aliases, alias.Slug)
	}
	return nil
}

func (s *PostStore) ListTags(ctx context.Context, q contract.TagQuery) ([]domain.PostTag, int64, error) {
	db := withContext(s.db, ctx)
	query := canonicalTags(db, false)
	if term := strings.TrimSpace(q.Search); term != "" {
		query = searchTags(db, query, term)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	tags := []domain.PostTag{}
	if err := gormutil.ApplyPagination(query, q.Page, q.PageSize).Order("sort_order, id").Find(&tags).Error; err != nil {
		return nil, 0, err
	}
	if err := tagAliases(db, tags); err != nil {
		return nil, 0, err
	}
	counts, err := tagCounts(db, blogPosts(db, false))
	if err != nil {
		return nil, 0, err
	}
	for i := range tags {
		tags[i].PostCount = counts[tags[i].ID]
	}
	return tags, count, nil
}

func (s *PostStore) SaveTag(ctx context.Context, tag *domain.PostTag, active *bool) error {
	db := withContext(s.db, ctx)
	if tag.ID == 0 {
		if active != nil {
			tag.IsActive = *active
		}
		result := db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "slug"}}, DoNothing: true}).Create(tag)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return contract.ErrSlugExists
		}
		return nil
	}
	return db.Transaction(func(tx *gorm.DB) error {
		tags, err := lockTags(tx, []uint{tag.ID})
		if err != nil {
			return err
		}
		current := tags[tag.ID]
		if tag.Slug != "" && tag.Slug != current.Slug {
			return contract.ErrInvalidTag
		}
		current.NameJSON, current.SortOrder = tag.NameJSON, tag.SortOrder
		if active != nil {
			current.IsActive = *active
		}
		if err := tx.Model(&current).Select("name_json", "sort_order", "is_active").Updates(&current).Error; err != nil {
			return err
		}
		*tag = current
		return nil
	})
}

func (s *PostStore) SetTagActive(ctx context.Context, id uint, active bool) error {
	result := canonicalTags(withContext(s.db, ctx), false).Where("id = ?", id).Update("is_active", active)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return contract.ErrInvalidTag
	}
	return nil
}

func (s *PostStore) DeleteTag(ctx context.Context, id uint) error {
	return withContext(s.db, ctx).Transaction(func(tx *gorm.DB) error {
		if _, err := lockTags(tx, []uint{id}); err != nil {
			return err
		}
		var count int64
		if err := tx.Model(&domain.PostTagLink{}).Where("tag_id = ? AND post_id IN (?)", id, blogPosts(tx, false).Select("id")).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return contract.ErrTagInUse
		}
		if err := tx.Model(&domain.PostTag{}).Where("merged_into_id = ? AND deleted_at IS NULL", id).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return contract.ErrTagInUse
		}
		if err := tx.Where("tag_id = ?", id).Delete(&domain.PostTagLink{}).Error; err != nil {
			return err
		}
		return tx.Model(&domain.PostTag{}).Where("id = ?", id).Update("deleted_at", tx.NowFunc()).Error
	})
}

// MergeTags 预览和执行使用相同的查询。摘要包含匹配文章及版本，篇数相同也能发现并发修改。
func (s *PostStore) MergeTags(ctx context.Context, m contract.TagMerge) (contract.MergeResult, error) {
	var result contract.MergeResult
	err := withContext(s.db, ctx).Transaction(func(tx *gorm.DB) error {
		ids := []uint{m.SourceID, m.TargetID}
		tags, err := lockTags(tx, ids)
		if err != nil {
			return err
		}
		if !tags[m.TargetID].IsActive {
			return contract.ErrInvalidTag
		}
		linked := tx.Model(&domain.PostTagLink{}).Select("post_id").Where("tag_id IN ?", ids)
		var posts []domain.Post
		if err := blogPosts(tx, false).Clauses(clause.Locking{Strength: "UPDATE"}).Select("id", "updated_at").
			Where("id IN (?)", linked).Order("id").Find(&posts).Error; err != nil {
			return err
		}
		var links []domain.PostTagLink
		if err := tx.Where("tag_id IN ?", ids).Find(&links).Error; err != nil {
			return err
		}
		source, target := map[uint]bool{}, map[uint]bool{}
		for _, link := range links {
			if link.TagID == m.SourceID {
				source[link.PostID] = true
			} else {
				target[link.PostID] = true
			}
		}
		digest := sha256.New()
		for _, id := range ids {
			fmt.Fprintf(digest, "%d:%d;", id, tags[id].UpdatedAt.UnixNano())
		}
		additions := []domain.PostTagLink{}
		changed := []uint{}
		for _, post := range posts {
			id := post.ID
			fmt.Fprintf(digest, "%d:%d:%t:%t;", id, post.UpdatedAt.UnixNano(), source[id], target[id])
			if target[id] {
				result.TargetCount++
			}
			if source[id] {
				changed = append(changed, id)
				result.SourceCount++
				if target[id] {
					result.OverlapCount++
				} else {
					additions = append(additions, domain.PostTagLink{PostID: id, TagID: m.TargetID})
				}
			}
		}
		result.MergedCount = result.SourceCount + result.TargetCount - result.OverlapCount
		result.Token = fmt.Sprintf("%x", digest.Sum(nil))
		if m.Preview {
			return nil
		}
		if result.Token != m.Token {
			return contract.ErrPostConflict
		}
		if len(additions) > 0 {
			if err := tx.CreateInBatches(&additions, 250).Error; err != nil {
				return err
			}
		}
		if err := tx.Where("tag_id = ?", m.SourceID).Delete(&domain.PostTagLink{}).Error; err != nil {
			return err
		}
		if len(changed) > 0 {
			if err := tx.Model(&domain.Post{}).Where("type = ? AND id IN ?", constants.PostTypeBlog, changed).
				UpdateColumn("updated_at", nextVersion(tx, tags[m.SourceID].UpdatedAt)).Error; err != nil {
				return err
			}
		}
		return tx.Model(&domain.PostTag{}).Where("id = ? OR merged_into_id = ?", m.SourceID, m.SourceID).
			Updates(map[string]any{"merged_into_id": m.TargetID, "is_active": false}).Error
	})
	return result, err
}
