package gormstore

import (
	"errors"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/smsverify/contract"
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Store implements contract.Store using GORM (SQLite + PostgreSQL compatible).
type Store struct {
	db *gorm.DB
}

// New creates a new GORM-backed smsverify Store.
func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (s *Store) GetSetting(profile string) (*domain.Setting, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	var rec domain.Setting
	if err := s.db.Where("profile = ?", profile).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (s *Store) SaveSetting(setting *domain.Setting) error {
	if setting == nil {
		return nil
	}
	setting.UpdatedAt = time.Now()
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "profile"}},
		UpdateAll: true,
	}).Create(setting).Error
}

func (s *Store) GetCatalogCache(profile string) (*domain.CatalogCache, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	var rec domain.CatalogCache
	if err := s.db.Where("profile = ?", profile).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (s *Store) GetCatalogCacheMetadata(profile string) (*domain.CatalogCacheMetadata, error) {
	if s == nil || s.db == nil {
		return nil, nil
	}
	var rec domain.CatalogCacheMetadata
	if err := s.db.Model(&domain.CatalogCache{}).
		Select("profile", "synced_at", "updated_at").
		Where("profile = ?", profile).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (s *Store) SaveCatalogCache(cache *domain.CatalogCache) error {
	if cache == nil {
		return nil
	}
	cache.UpdatedAt = time.Now()
	return s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "profile"}},
		// Keep the saved version identical to cache.UpdatedAt on inserts and
		// updates; UpdateAll would generate a separate auto-update timestamp.
		DoUpdates: clause.AssignmentColumns([]string{"services_json", "synced_at", "updated_at"}),
	}).Create(cache).Error
}

func (s *Store) CreateOrder(order *domain.ActivationOrder) error {
	return s.db.Create(order).Error
}

func (s *Store) GetOrderByID(id uint) (*domain.ActivationOrder, error) {
	var rec domain.ActivationOrder
	if err := s.db.Where("id = ?", id).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (s *Store) GetOrderByOrderNo(orderNo string) (*domain.ActivationOrder, error) {
	var rec domain.ActivationOrder
	if err := s.db.Where("order_no = ?", strings.TrimSpace(orderNo)).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (s *Store) GetOrderByOrderNoAndUser(orderNo string, userID uint) (*domain.ActivationOrder, error) {
	var rec domain.ActivationOrder
	if err := s.db.Where("order_no = ? AND user_id = ?", strings.TrimSpace(orderNo), userID).First(&rec).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

func (s *Store) TransitionOrderStatus(id uint, allowedFrom []string, updates map[string]interface{}) (bool, error) {
	if id == 0 || len(allowedFrom) == 0 {
		return false, nil
	}
	res := s.db.Model(&domain.ActivationOrder{}).
		Where("id = ? AND status IN ?", id, allowedFrom).
		Updates(updates)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected == 1, nil
}

func (s *Store) ListOrders(filter contract.OrderListFilter) ([]domain.ActivationOrder, int64, error) {
	q := s.db.Model(&domain.ActivationOrder{})
	if filter.UserID > 0 {
		q = q.Where("user_id = ?", filter.UserID)
	}
	if strings.TrimSpace(filter.OrderNo) != "" {
		q = q.Where("order_no LIKE ?", "%"+strings.TrimSpace(filter.OrderNo)+"%")
	}
	if strings.TrimSpace(filter.ServiceCode) != "" {
		q = q.Where("service_code = ?", strings.TrimSpace(filter.ServiceCode))
	}
	if strings.TrimSpace(filter.Status) != "" {
		q = q.Where("status = ?", strings.TrimSpace(filter.Status))
	}

	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	var rows []domain.ActivationOrder
	if err := q.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Store) ListWaitingOrders(limit int) ([]domain.ActivationOrder, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var rows []domain.ActivationOrder
	if err := s.db.Where("status = ?", domain.OrderStatusWaitingCode).Order("id ASC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}
