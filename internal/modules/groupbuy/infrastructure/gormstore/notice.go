package gormstore

import (
	"time"

	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Store) queueReminders(now time.Time) error {
	var candidates []struct {
		ID       string
		LeaderID uint
	}
	err := s.DB.Table("gb_groups AS g").Select("g.id,g.leader_id").
		Joins("JOIN gb_preferences AS p ON p.user_id=g.leader_id AND p.telegram=? AND p.reminder=?", true, true).
		Where("g.status=? AND g.count < g.size AND g.expires_at > ? AND g.expires_at <= ?", "open", now.Add(2*time.Minute), now.Add(2*time.Hour)).
		Where("NOT EXISTS (SELECT 1 FROM gb_notices AS n WHERE n.group_id=g.id AND n.user_id=g.leader_id AND n.kind=?)", "reminder").
		Order("g.expires_at ASC, g.id ASC").Limit(50).Scan(&candidates).Error
	if err != nil || len(candidates) == 0 {
		return err
	}
	rows := make([]d.Notice, 0, len(candidates))
	for _, g := range candidates {
		rows = append(rows, d.Notice{UserID: g.LeaderID, GroupID: g.ID, Kind: "reminder", NextAt: &now, CreatedAt: now})
	}
	return s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(&rows).Error
}

// Recheck membership, consent and current stage just before delivery. A delayed
// job must not resurrect a released invitation or notify an opted-out member.
func noticeAllowed(db *gorm.DB, n d.Notice, now time.Time) (bool, error) {
	q := db.Table("gb_groups AS g").
		Joins("JOIN gb_controls AS c ON c.id=1 AND c.enabled=? AND c.notify=? AND c.frozen=?", true, true, false).
		Joins("JOIN gb_preferences AS p ON p.user_id=? AND p.telegram=?", n.UserID, true).
		Joins("JOIN gb_members AS m ON m.group_id=g.id AND m.user_id=p.user_id AND m.status <> ?", "released").
		Where("g.id=?", n.GroupID)
	if !n.CreatedAt.IsZero() {
		q = q.Where("p.updated_at <= ?", n.CreatedAt)
	}
	if n.Kind == "reminder" {
		q = q.Where("g.status=? AND p.reminder=? AND g.leader_id=p.user_id AND g.count < g.size AND g.expires_at > ? AND g.expires_at <= ?", "open", true, now.Add(2*time.Minute), now.Add(2*time.Hour))
	} else {
		q = q.Where("g.status=?", n.Kind)
	}
	var count int64
	err := q.Count(&count).Error
	return count > 0, err
}

// Claim before calling Telegram. An uncertain process exit must not cause a
// second worker to resend a completed message. Explicit failures retry with
// bounded backoff, independently of order and reward transactions.
func (s *Store) DeliverNotices(now time.Time) error {
	if s.Notify == nil {
		return nil
	}
	now = now.UTC()
	f, err := controls(s.DB)
	if err != nil || !f.Enabled || !f.Notify || f.Frozen {
		return err
	}
	if err = s.queueReminders(now); err != nil {
		return err
	}
	var queue []d.Notice
	if err = s.DB.Where("next_at <= ?", now).Order("next_at ASC, id ASC").Limit(10).Find(&queue).Error; err != nil {
		return err
	}
	for _, n := range queue {
		claim := s.DB.Model(&d.Notice{}).Where("id=? AND next_at <= ? AND attempts=?", n.ID, now, n.Attempts).
			Updates(map[string]any{"next_at": nil, "attempts": n.Attempts + 1})
		if claim.Error != nil {
			return claim.Error
		}
		if claim.RowsAffected != 1 {
			continue
		}
		allowed, lookupErr := noticeAllowed(s.DB, n, now)
		if lookupErr == nil && (!allowed || s.Notify(n.UserID, n.GroupID, n.Kind) == nil) {
			continue
		}
		if n.Attempts < 5 {
			retryAt := now.Add(time.Minute << n.Attempts)
			if err = s.DB.Model(&d.Notice{}).Where("id=? AND attempts=?", n.ID, n.Attempts+1).Update("next_at", retryAt).Error; err != nil {
				return err
			}
		}
		if lookupErr != nil {
			return lookupErr
		}
	}
	return nil
}
