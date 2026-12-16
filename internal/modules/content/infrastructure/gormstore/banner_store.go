package gormstore

import (
	"context"
	"errors"
	"github.com/dujiao-next/internal/persistence/gormutil"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/content/contract"
	"github.com/dujiao-next/internal/modules/content/domain"
	"gorm.io/gorm"
)

// BannerStore 使用 GORM 持久化 Banner。
type BannerStore struct {
	db *gorm.DB
}

var _ contract.BannerStore = (*BannerStore)(nil)

// NewBannerStore 创建 Banner 持久化适配器。
func NewBannerStore(db *gorm.DB) *BannerStore {
	return &BannerStore{db: db}
}

func (s *BannerStore) List(ctx context.Context, query contract.BannerQuery) ([]domain.Banner, int64, error) {
	banners := make([]domain.Banner, 0)
	db := withContext(s.db, ctx)
	statement := db.Model(&domain.Banner{}).Where("deleted_at IS NULL")

	if query.Position != "" {
		statement = statement.Where("position = ?", query.Position)
	}
	if query.IsActive != nil {
		statement = statement.Where("is_active = ?", *query.IsActive)
	}
	if search := strings.TrimSpace(query.Search); search != "" {
		like := "%" + search + "%"
		condition, argCount := gormutil.BuildLocalizedLikeCondition(db, []string{"name"}, []string{"title_json"})
		statement = statement.Where(condition, gormutil.RepeatLikeArgs(like, argCount)...)
	}

	var total int64
	if err := statement.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	statement = gormutil.ApplyPagination(statement, query.Page, query.PageSize)
	if err := statement.Order("sort_order DESC, created_at DESC").Find(&banners).Error; err != nil {
		return nil, 0, err
	}
	return banners, total, nil
}

func (s *BannerStore) ListValidByPosition(ctx context.Context, position string, limit int, now time.Time) ([]domain.Banner, error) {
	banners := make([]domain.Banner, 0)
	statement := withContext(s.db, ctx).Model(&domain.Banner{}).
		Where("deleted_at IS NULL").
		Where("is_active = ?", true).
		Where("(start_at IS NULL OR start_at <= ?)", now).
		Where("(end_at IS NULL OR end_at >= ?)", now)
	if position != "" {
		statement = statement.Where("position = ?", position)
	}
	if limit > 0 {
		statement = statement.Limit(limit)
	}
	if err := statement.Order("sort_order DESC, created_at DESC").Find(&banners).Error; err != nil {
		return nil, err
	}
	return banners, nil
}

func (s *BannerStore) GetByID(ctx context.Context, id string) (*domain.Banner, error) {
	pk, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return nil, nil
	}
	var banner domain.Banner
	if err := withContext(s.db, ctx).Where("deleted_at IS NULL").First(&banner, pk).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &banner, nil
}

func (s *BannerStore) Create(ctx context.Context, banner *domain.Banner) error {
	requestedActive := banner.IsActive
	requestedAutoPlay := banner.AutoPlaySeconds
	return withContext(s.db, ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(banner).Error; err != nil {
			return err
		}
		// 带非零 default tag 的字段在 GORM Create 时会被零值省略并回填默认值，
		// 在同一事务内显式列更新以保留调用方传入的 false / 0 语义。
		updates := map[string]interface{}{}
		if !requestedActive {
			updates["is_active"] = false
		}
		if requestedAutoPlay == 0 {
			updates["auto_play_seconds"] = 0
		}
		if len(updates) == 0 {
			return nil
		}
		if err := tx.Model(banner).UpdateColumns(updates).Error; err != nil {
			return err
		}
		banner.IsActive = requestedActive
		banner.AutoPlaySeconds = requestedAutoPlay
		return nil
	})
}

func (s *BannerStore) Update(ctx context.Context, banner *domain.Banner) error {
	return withContext(s.db, ctx).Save(banner).Error
}

func (s *BannerStore) Delete(ctx context.Context, id string) error {
	return withContext(s.db, ctx).Model(&domain.Banner{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Update("deleted_at", s.db.NowFunc()).Error
}
