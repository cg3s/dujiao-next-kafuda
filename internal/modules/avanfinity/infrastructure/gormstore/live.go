package gormstore

import (
	"context"
	"errors"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Store) Connection(ctx context.Context) (d.LiveConfig, error) {
	var row d.LiveConfig
	err := s.db.WithContext(ctx).Take(&row, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d.LiveConfig{ID: 1}, nil
	}
	return row, err
}

// Optimistic locking prevents a stale enable request from reactivating
// a different merchant. There is never a supplier call inside a transaction.
func (s *Store) SaveConnection(ctx context.Context, cfg d.LiveConfig) error {
	cfg.Version++
	db := s.db.WithContext(ctx)
	var result *gorm.DB
	if cfg.Version == 1 {
		result = db.Clauses(clause.OnConflict{DoNothing: true}).Create(&cfg)
	} else {
		result = db.Model(&d.LiveConfig{}).Where("id = ? AND version = ?", 1, cfg.Version-1).
			Select("Version", "Enabled", "Encrypted", "WebhookEnabled", "WebhookEncrypted", "UpdatedBy", "UpdatedAt").Updates(&cfg)
	}
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return d.ErrLiveChanged
	}
	return nil
}
