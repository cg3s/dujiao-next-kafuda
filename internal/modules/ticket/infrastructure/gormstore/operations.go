package gormstore

import (
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const waitingSQL = "(waiting_since IS NOT NULL AND status IN ('pending','processing'))"
const overdueSQL = "(" + waitingSQL + " AND ((priority = 'urgent' AND waiting_since <= ?) OR (priority <> 'urgent' AND waiting_since <= ?)))"

// Load only the fields needed for portable duration and median calculations.
// The correlated EXISTS counts each reopened ticket once, even after multiple rounds.
func (s *Store) Activity(site string, from, to time.Time, c contract.Cutoffs) ([]contract.Activity, error) {
	var rows []contract.Activity
	err := s.db.Model(&domain.Ticket{}).
		Select("category,status,created_at,first_response_at,resolved_at,"+waitingSQL+" AS waiting,"+
			overdueSQL+" AS overdue, EXISTS (SELECT 1 FROM support_ticket_events e WHERE e.ticket_id = support_tickets.id AND e.action = 'reopen') AS reopened",
			c.Urgent.UTC(), c.Normal.UTC()).
		Where("site = ? AND created_at >= ? AND created_at < ?", site, from.UTC(), to.UTC()).Scan(&rows).Error
	return rows, err
}

func (s *Store) QueueAlert(alert *domain.OperatorAlert) error {
	return s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(alert).Error
}

func (s *Store) ScheduleOverdue(site string, now time.Time, c contract.Cutoffs, limit int, routes uint8) error {
	var rows []domain.Ticket
	err := s.db.Model(&domain.Ticket{}).Select("id,last_staff_seq").Where("site = ?", site).
		Where(overdueSQL, c.Urgent.UTC(), c.Normal.UTC()).
		Where("NOT EXISTS (SELECT 1 FROM support_ticket_alerts a WHERE a.ticket_id = support_tickets.id AND a.kind = ? AND a.seq = support_tickets.last_staff_seq)", "overdue").
		Order("waiting_since ASC,id ASC").Limit(bounded(limit)).Find(&rows).Error
	if err != nil || len(rows) == 0 {
		return err
	}
	alerts := make([]domain.OperatorAlert, 0, len(rows))
	for _, t := range rows {
		alerts = append(alerts, domain.OperatorAlert{Routes: routes, TicketID: t.ID, Kind: "overdue", Seq: t.LastStaffSeq, NextAttemptAt: &now, CreatedAt: now})
	}
	return s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&alerts).Error
}

// The atomic version check prevents competing API and queue workers from
// delivering the same event. No transaction is held during outbound calls.
func (s *Store) ClaimAlert(now, leaseUntil time.Time) (*domain.OperatorAlert, error) {
	if !leaseUntil.After(now) {
		return nil, contract.ErrConflict
	}
	row, err := one[domain.OperatorAlert](s.db.Where("next_attempt_at <= ? AND finished_at IS NULL", now.UTC()).Order("next_attempt_at ASC,id ASC"))
	if err != nil || row == nil {
		return nil, err
	}
	res := s.db.Model(&domain.OperatorAlert{}).Where("id = ? AND lease_version = ? AND next_attempt_at <= ? AND finished_at IS NULL", row.ID, row.LeaseVersion, now.UTC()).
		Updates(map[string]any{"attempts": row.Attempts + 1, "lease_version": row.LeaseVersion + 1, "next_attempt_at": leaseUntil.UTC()})
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, res.Error
	}
	row.Attempts++
	row.LeaseVersion++
	row.NextAttemptAt = &leaseUntil
	return row, nil
}

func (s *Store) FinishAlert(row *domain.OperatorAlert) error {
	res := s.db.Model(&domain.OperatorAlert{}).Where("id = ? AND lease_version = ? AND finished_at IS NULL", row.ID, row.LeaseVersion).
		Updates(map[string]any{"next_attempt_at": row.NextAttemptAt, "finished_at": row.FinishedAt, "delivered": row.Delivered, "lease_version": gorm.Expr("lease_version + 1")})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return contract.ErrConflict
	}
	return nil
}

func (s *Store) failedAlerts(ticketID uint) *gorm.DB {
	return s.db.Model(&domain.OperatorAlert{}).Where("ticket_id = ? AND finished_at IS NULL AND next_attempt_at IS NULL AND attempts > 0", ticketID)
}

// CountResolved uses resolution time, so a ticket opened yesterday and solved
// today is counted. Confirmation/auto-close keeps ResolvedAt, reopening clears it.
func (s *Store) CountResolved(site string, from, to time.Time) (int64, error) {
	var count int64
	err := s.db.Model(&domain.Ticket{}).Where("site = ? AND resolved_at >= ? AND resolved_at < ?", site, from.UTC(), to.UTC()).Count(&count).Error
	return count, err
}
