package gormstore

import (
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Store) DueTickets(site string, now time.Time, limit int) ([]domain.Ticket, error) {
	var rows []domain.Ticket
	err := s.db.Where("site = ? AND status = ? AND close_due_at <= ?", site, domain.StatusResolved, now.UTC()).
		Order("close_due_at ASC, id ASC").Limit(bounded(limit)).Find(&rows).Error
	return rows, err
}

func (s *Store) Unowned(site string, validIDs []uint, limit int) ([]domain.Ticket, error) {
	q := s.db.Where("site = ? AND status = ?", site, domain.StatusProcessing)
	if len(validIDs) > 0 {
		q = q.Where("assignee_id NOT IN ?", validIDs)
	}
	var rows []domain.Ticket
	err := q.Order("id ASC").Limit(bounded(limit)).Find(&rows).Error
	return rows, err
}

func (s *Store) Enqueue(row *domain.Outbox) error {
	return s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(row).Error
}

// ClaimOutbox grants a bounded lease without holding database locks during
// delivery. Workers that race on the same candidate compare its generation.
func (s *Store) ClaimOutbox(now, leaseUntil time.Time, limit int) ([]domain.Outbox, error) {
	if !leaseUntil.After(now) {
		return nil, contract.ErrConflict
	}
	now, leaseUntil = now.UTC(), leaseUntil.UTC()
	var claimed []domain.Outbox
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var due []domain.Outbox
		if err := tx.Where("next_attempt_at <= ? AND sent_at IS NULL", now).
			Order("next_attempt_at ASC, id ASC").Limit(bounded(limit)).Find(&due).Error; err != nil {
			return err
		}
		for _, row := range due {
			result := tx.Model(&domain.Outbox{}).
				Where("id = ? AND lease_version = ? AND next_attempt_at <= ? AND sent_at IS NULL", row.ID, row.LeaseVersion, now).
				Updates(map[string]any{
					"next_attempt_at": leaseUntil, "attempts": row.Attempts + 1, "lease_version": row.LeaseVersion + 1,
				})
			if result.Error != nil {
				return result.Error
			}
			if result.RowsAffected == 1 {
				row.NextAttemptAt = &leaseUntil
				row.Attempts++
				row.LeaseVersion++
				claimed = append(claimed, row)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return claimed, nil
}

func (s *Store) FinishOutbox(row *domain.Outbox) error {
	if row.Attempts < 1 {
		return contract.ErrConflict
	}
	next := row.NextAttemptAt
	if row.SentAt != nil {
		next = nil
	}
	result := s.db.Model(&domain.Outbox{}).
		Where("id = ? AND lease_version = ? AND attempts = ? AND sent_at IS NULL AND next_attempt_at IS NOT NULL",
			row.ID, row.LeaseVersion, row.Attempts).
		Updates(map[string]any{
			"sent_at": row.SentAt, "next_attempt_at": next, "lease_version": row.LeaseVersion + 1,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return contract.ErrConflict
	}
	return nil
}

func (s *Store) failed(ticketID uint) *gorm.DB {
	return s.db.Model(&domain.Outbox{}).
		Where("ticket_id = ? AND sent_at IS NULL AND next_attempt_at IS NULL AND attempts > 0", ticketID)
}

func (s *Store) FailedCount(ticketID uint) (int64, error) {
	var buyer, ops int64
	if err := s.failed(ticketID).Count(&buyer).Error; err != nil {
		return 0, err
	}
	if err := s.failedAlerts(ticketID).Count(&ops).Error; err != nil {
		return 0, err
	}
	return buyer + ops, nil
}

func (s *Store) RetryFailed(ticketID uint, now time.Time) error {
	if err := s.failedAlerts(ticketID).Updates(map[string]any{
		"next_attempt_at": now.UTC(), "attempts": 0, "lease_version": gorm.Expr("lease_version + 1"),
	}).Error; err != nil {
		return err
	}
	return s.failed(ticketID).Updates(map[string]any{
		"next_attempt_at": now.UTC(), "attempts": 0, "lease_version": gorm.Expr("lease_version + 1"),
	}).Error
}
