package gormstore

import (
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct{ db *gorm.DB }

func New(db *gorm.DB) *Store { return &Store{db} }

var _ contract.Store = (*Store)(nil)

func (s *Store) Config() (domain.Config, error) {
	var c domain.Config
	err := s.db.Where("id = ?", 1).Limit(1).Find(&c).Error
	if c.ID == 0 {
		c.ID = 1
	}
	return c, err
}

func checked(r *gorm.DB) error {
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return contract.ErrStale
	}
	return nil
}

func (s *Store) Save(next domain.Config, expected uint, resetOffset bool) error {
	next.ID = 1
	next.Version = expected + 1
	if expected == 0 {
		return checked(s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&next))
	}
	return s.db.Transaction(func(tx *gorm.DB) error {
		var old domain.Config
		if err := checked(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = 1 AND version = ?", expected).Limit(1).Find(&old)); err != nil {
			return err
		}
		q := tx.Model(&domain.Config{}).Where("id = 1 AND version = ?", expected).Select("*").Omit("id")
		// Editing copy or switches during a poll must not roll back its cursor.
		if !resetOffset {
			q = q.Omit("id", "next_offset", "last_update_at")
		}
		if err := checked(q.Updates(&next)); err != nil {
			return err
		}
		if old.StaffEnabled {
			if err := tx.Where("config_version <= ?", expected).Delete(&domain.StaffPrompt{}).Error; err != nil {
				return err
			}
			if err := tx.Where("config_version <= ?", expected).Delete(&domain.StaffLink{}).Error; err != nil {
				return err
			}
		}
		// Never resurrect an old administrator relationship on a bot swap.
		if old.BotID != 0 && old.BotID != next.BotID {
			if err := tx.Where("bot_id = ?", old.BotID).Delete(&domain.StaffBinding{}).Error; err != nil {
				return err
			}
			if err := tx.Where("bot_id = ?", old.BotID).Delete(&domain.StaffLink{}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) owned(version uint, worker string) *gorm.DB {
	return s.db.Model(&domain.Config{}).Where("id = 1 AND enabled = ? AND version = ? AND worker = ?", true, version, worker)
}
func (s *Store) Lease(version uint, worker string, now int64) error {
	return checked(s.db.Model(&domain.Config{}).Where("id = 1 AND enabled = ? AND version = ? AND (worker = ? OR lease_until <= ?)", true, version, worker, now).
		Updates(map[string]any{"worker": worker, "lease_until": now + 60}))
}
func (s *Store) Release(version uint, worker string) error {
	return s.owned(version, worker).Updates(map[string]any{"worker": "", "lease_until": 0}).Error
}
func (s *Store) Report(version uint, worker string, seen int64, problem string) error {
	m := map[string]any{"last_error": problem}
	if seen > 0 {
		m["last_seen_at"] = seen
	}
	return checked(s.owned(version, worker).Updates(m))
}
func (s *Store) Advance(version uint, worker string, now, next int64) error {
	return checked(s.owned(version, worker).Where("lease_until > ? AND (next_offset < ? OR (last_update_at > 0 AND last_update_at < ?))", now, next, now-7*86400).Updates(map[string]any{"next_offset": next, "last_update_at": now}))
}

func (s *Store) Subscribe(sub domain.Subscription) error {
	return s.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "bot_id"}, {Name: "chat_id"}}, UpdateAll: true}).Create(&sub).Error
}

func (s *Store) Subscriptions(botID int64, userID uint) ([]domain.Subscription, error) {
	var rows []domain.Subscription
	err := s.db.Where("bot_id = ? AND user_id = ? AND chat_id > 0", botID, userID).Order("chat_id").Find(&rows).Error
	return rows, err
}

func (s *Store) Forget(botID, chatID int64) error {
	return s.db.Where("bot_id = ? AND chat_id = ?", botID, chatID).Delete(&domain.Subscription{}).Error
}
func (s *Store) Due(botID, now int64, limit int) ([]domain.Subscription, error) {
	var rows []domain.Subscription
	err := s.db.Where("bot_id = ? AND next_check <= ?", botID, now).Order("next_check, chat_id").Limit(limit).Find(&rows).Error
	return rows, err
}
func (s *Store) Reschedule(sub domain.Subscription) error {
	// Never resurrect a subscription removed while a notification was in flight.
	return s.db.Model(&domain.Subscription{}).Where("bot_id = ? AND chat_id = ? AND user_id = ?", sub.BotID, sub.ChatID, sub.UserID).
		Updates(map[string]any{"next_check": sub.NextCheck, "orders": sub.Orders, "tickets": sub.Tickets}).Error
}

func (s *Store) Language(botID, chatID int64) (string, error) {
	var p domain.ChatLanguage
	err := s.db.Where("bot_id = ? AND chat_id = ?", botID, chatID).Limit(1).Find(&p).Error
	return p.Locale, err
}

func (s *Store) SetLanguage(botID, chatID int64, lang string) error {
	return s.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "bot_id"}, {Name: "chat_id"}}, DoUpdates: clause.AssignmentColumns([]string{"locale"})}).Create(&domain.ChatLanguage{BotID: botID, ChatID: chatID, Locale: lang}).Error
}
