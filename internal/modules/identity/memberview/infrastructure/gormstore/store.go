package gormstore

import (
	"time"

	"github.com/dujiao-next/internal/modules/identity/memberview/domain"
	"gorm.io/gorm"
)

type Store struct{ db *gorm.DB }

func New(db *gorm.DB) *Store { return &Store{db} }

func (s *Store) Create(row *domain.Session) error {
	return s.db.Create(row).Error
}

func (s *Store) Lookup(digest string) (*domain.Session, error) {
	var row domain.Session
	if err := s.db.Where("digest = ?", digest).Take(&row).Error; err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) Revoke(id uint, now time.Time) error {
	result := s.db.Model(&domain.Session{}).Where("id = ? AND revoked_at IS NULL", id).Update("revoked_at", now)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return gorm.ErrRecordNotFound
	}
	return nil
}
