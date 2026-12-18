package gormstore

import (
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"time"
)

func first[T any](q *gorm.DB) (*T, error) {
	var row T
	r := q.Limit(1).Find(&row)
	if r.Error != nil || r.RowsAffected == 0 {
		return nil, r.Error
	}
	return &row, nil
}
func (s *Store) StaffLink(id uint) (*domain.StaffLink, error) {
	return first[domain.StaffLink](s.db.Where("admin_id = ?", id))
}
func (s *Store) Binding(id uint) (*domain.StaffBinding, error) {
	return first[domain.StaffBinding](s.db.Where("admin_id = ?", id))
}
func (s *Store) BoundChat(bot, chat int64) (*domain.StaffBinding, error) {
	return first[domain.StaffBinding](s.db.Where("bot_id = ? AND chat_id = ?", bot, chat))
}
func (s *Store) Bindings() ([]domain.StaffBinding, error) {
	items := []domain.StaffBinding{}
	err := s.db.Order("id DESC").Find(&items).Error
	return items, err
}
func (s *Store) Logs(page, size int) ([]domain.StaffLog, int64, error) {
	logs := []domain.StaffLog{}
	var total int64
	if err := s.db.Model(&domain.StaffLog{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := s.db.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&logs).Error
	return logs, total, err
}
func (s *Store) Log(l domain.StaffLog) error { return s.db.Create(&l).Error }

func staffConfig(tx *gorm.DB, v uint, bot int64) error {
	q := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("id").Where("id = 1 AND enabled = ? AND staff_enabled = ? AND version = ? AND bot_id = ?", true, true, v, bot)
	return checked(q.Limit(1).Find(&domain.Config{}))
}
func (s *Store) StartLink(l *domain.StaffLink, log domain.StaffLog) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := staffConfig(tx, l.ConfigVersion, l.BotID); err != nil {
			return err
		}
		b, err := first[domain.StaffBinding](tx.Where("admin_id = ?", l.AdminID))
		if err != nil {
			return err
		}
		if b != nil {
			return contract.ErrDuplicate
		}
		if err = tx.Where("admin_id = ? OR expires_at <= ?", l.AdminID, time.Now().UTC()).Delete(&domain.StaffLink{}).Error; err != nil {
			return err
		}
		if err = tx.Create(l).Error; err != nil {
			return err
		}
		return tx.Create(&log).Error
	})
}
func (s *Store) OpenLink(v uint, bot, chat int64, digest, user, locale string, now time.Time) error {
	return checked(s.db.Model(&domain.StaffLink{}).Where("config_version = ? AND bot_id = ? AND digest = ? AND chat_id = 0 AND expires_at > ?", v, bot, digest, now.UTC()).
		Updates(map[string]any{"chat_id": chat, "username": user, "locale": locale}))
}
func (s *Store) ConfirmLink(link domain.StaffLink, b *domain.StaffBinding, now time.Time) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := staffConfig(tx, link.ConfigVersion, b.BotID); err != nil {
			return err
		}
		q := tx.Where("id = ? AND admin_id = ? AND admin_version = ? AND bot_id = ? AND chat_id = ? AND config_version = ? AND digest = ? AND expires_at > ?", link.ID, b.AdminID, b.AdminVersion, b.BotID, b.ChatID, link.ConfigVersion, link.Digest, now.UTC())
		if err := checked(q.Delete(&domain.StaffLink{})); err != nil {
			return err
		}
		r := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(b)
		if r.Error != nil {
			return r.Error
		}
		if r.RowsAffected == 0 {
			return contract.ErrDuplicate
		}
		return tx.Create(&domain.StaffLog{AdminID: b.AdminID, AdminName: b.AdminName, Action: "bind"}).Error
	})
}
func (s *Store) ChangePreferences(id uint, p domain.StaffPreferences, l domain.StaffLog) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := checked(tx.Model(&domain.StaffBinding{}).Where("id = ? AND admin_id = ?", id, l.AdminID).Updates(map[string]any{"created": p.Created, "reply": p.Reply, "overdue": p.Overdue})); err != nil {
			return err
		}
		return tx.Create(&l).Error
	})
}
func (s *Store) Unbind(adminID, id uint, l domain.StaffLog) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if id != 0 {
			q := tx.Where("id = ?", id)
			if adminID != 0 {
				q = q.Where("admin_id = ?", adminID)
			}
			b, err := first[domain.StaffBinding](q)
			if err != nil {
				return err
			}
			if b == nil {
				return contract.ErrStale
			}
			adminID = b.AdminID
			if err = checked(tx.Where("id = ? AND admin_id = ?", id, adminID).Delete(&domain.StaffBinding{})); err != nil {
				return err
			}
			if err = tx.Where("binding_id = ?", id).Delete(&domain.StaffPrompt{}).Error; err != nil {
				return err
			}
		}
		if adminID == 0 {
			return contract.ErrDenied
		}
		l.TargetAdminID = adminID
		result := tx.Where("admin_id = ?", adminID).Delete(&domain.StaffLink{})
		if result.Error != nil {
			return result.Error
		}
		if id == 0 && result.RowsAffected == 0 {
			return contract.ErrStale
		}
		return tx.Create(&l).Error
	})
}
func (s *Store) Remember(p domain.StaffPrompt) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var c domain.Config
		if err := checked(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = 1 AND version = ? AND enabled = ? AND staff_enabled = ?", p.ConfigVersion, true, true).Limit(1).Find(&c)); err != nil {
			return err
		}
		if err := checked(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND bot_id = ?", p.BindingID, c.BotID).Limit(1).Find(&domain.StaffBinding{})); err != nil {
			return err
		}
		if err := tx.Where("expires_at <= ?", time.Now().UTC()).Delete(&domain.StaffPrompt{}).Error; err != nil {
			return err
		}
		return tx.Create(&p).Error
	})
}
func (s *Store) TakePrompt(id, v uint, msg int64, now time.Time) (domain.StaffPrompt, error) {
	var p domain.StaffPrompt
	err := s.db.Transaction(func(tx *gorm.DB) error {
		q := tx.Where("binding_id = ? AND config_version = ? AND message_id = ? AND expires_at > ?", id, v, msg, now.UTC())
		if err := checked(q.Limit(1).Find(&p)); err != nil {
			return err
		}
		return checked(tx.Where("binding_id = ? AND message_id = ?", id, msg).Delete(&domain.StaffPrompt{}))
	})
	return p, err
}
