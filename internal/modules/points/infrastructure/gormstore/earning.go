package gormstore

import (
	"time"

	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func saveRevision(tx *gorm.DB, v *domain.Settings) error {
	return tx.Create(&domain.Revision{Version: v.Version, Enabled: v.Enabled, EffectiveAt: time.Now().UTC(), Rules: v.EarningRules}).Error
}

func (s *Store) Revisions() ([]domain.Revision, error) {
	var rows []domain.Revision
	err := s.DB.Order("version DESC").Find(&rows).Error
	return rows, err
}

func (s *Store) Allocations(kinds []string, uid, after uint, limit int) ([]domain.Allocation, error) {
	var rows []domain.Allocation
	q := s.DB.Where("kind IN ? AND source_id > ?", kinds, after)
	if uid > 0 {
		q = q.Where("user_id=?", uid)
	}
	err := q.Order("source_id ASC,kind ASC").Limit(limit).Find(&rows).Error
	return rows, err
}

func (s *Store) SaveAllocation(a *domain.Allocation) error {
	if a.Changes == 1 {
		return checkUpdate(s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(a), 1)
	}
	return checkUpdate(s.DB.Model(&domain.Allocation{}).
		Where("kind=? AND source_id=? AND user_id=? AND changes=?", a.Kind, a.SourceID, a.UserID, a.Changes-1).
		Select("net", "changes").Updates(a), 1)
}

// This is a coarse filter for the page scan, not the pricing boundary.
// Leave room for UTC offsets in SQLite's textual timestamps. The application
// checks exact instants, including for records under the transaction lock.
func (s *Store) Sources(kind string, uid, after uint, limit int, since time.Time) ([]contract.Source, error) {
	if !since.IsZero() && s.DB.Dialector.Name() == "sqlite" {
		since = since.UTC().Add(-24 * time.Hour)
	}
	switch kind {
	case domain.Order, domain.Recharge:
		return s.payments(kind, uid, after, 0, limit, since)
	case domain.Commission:
		return s.commissions(uid, after, 0, limit, since)
	default:
		return s.readSocial(kind, uid, after, 0, limit, since)
	}
}

func (s *Store) Source(kind string, id uint) (contract.Source, error) {
	var rows []contract.Source
	var err error
	switch kind {
	case domain.Order, domain.Recharge:
		rows, err = s.payments(kind, 0, 0, id, 1, time.Time{})
	case domain.Commission:
		rows, err = s.commissions(0, 0, id, 1, time.Time{})
	default:
		return s.socialSource(kind, id)
	}
	if err != nil {
		return contract.Source{}, err
	}
	if len(rows) == 0 {
		return contract.Source{}, contract.ErrMissing
	}
	return rows[0], nil
}
