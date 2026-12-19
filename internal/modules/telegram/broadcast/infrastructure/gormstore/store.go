package broadcaststore

import (
	"errors"
	"time"

	"github.com/dujiao-next/internal/constants"
	broadcastcontract "github.com/dujiao-next/internal/modules/telegram/broadcast/contract"
	broadcastdomain "github.com/dujiao-next/internal/modules/telegram/broadcast/domain"

	"gorm.io/gorm"
)

type Store struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (r *Store) Create(broadcast *broadcastdomain.Broadcast) error {
	if broadcast == nil {
		return nil
	}
	return r.db.Create(broadcast).Error
}

func (r *Store) GetByID(id uint) (*broadcastdomain.Broadcast, error) {
	if id == 0 {
		return nil, nil
	}
	var broadcast broadcastdomain.Broadcast
	if err := r.db.Where("deleted_at IS NULL").First(&broadcast, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &broadcast, nil
}

func (r *Store) List(filter broadcastcontract.ListFilter) ([]broadcastdomain.Broadcast, int64, error) {
	query := r.db.Model(&broadcastdomain.Broadcast{}).Where("deleted_at IS NULL")

	if filter.Keyword != "" {
		query = query.Where("LOWER(title) LIKE LOWER(?)", "%"+filter.Keyword+"%")
	}
	if filter.RecipientType != "" {
		query = query.Where("recipient_type = ?", filter.RecipientType)
	}
	if filter.Status != "" {
		query = query.Where("status = ?", filter.Status)
	}
	if filter.CreatedFrom != nil {
		query = query.Where("created_at >= ?", *filter.CreatedFrom)
	}
	if filter.CreatedTo != nil {
		query = query.Where("created_at <= ?", *filter.CreatedTo)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if filter.PageSize > 0 {
		page := filter.Page
		if page < 1 {
			page = 1
		}
		query = query.Offset((page - 1) * filter.PageSize).Limit(filter.PageSize)
	}

	var items []broadcastdomain.Broadcast
	if err := query.Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Store) Update(broadcast *broadcastdomain.Broadcast) error {
	if broadcast == nil {
		return nil
	}
	return r.db.Model(broadcast).Where("deleted_at IS NULL").Select("*").Omit("id", "deleted_at").Updates(broadcast).Error
}

func (r *Store) DeleteFinished(id uint) (bool, error) {
	result := r.db.Model(&broadcastdomain.Broadcast{}).Where("id = ? AND deleted_at IS NULL AND status IN ?", id, []string{constants.TelegramBroadcastStatusCompleted, constants.TelegramBroadcastStatusFailed}).Update("deleted_at", time.Now())
	return result.RowsAffected == 1, result.Error
}
