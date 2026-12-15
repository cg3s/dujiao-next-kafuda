package gormstore

import (
	"context"
	"errors"

	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Every transaction writes first (SQLite) and checks the connection on
// the transaction itself. A concurrent disable/rotation invalidates the write.
func checkHookVersion(tx *gorm.DB, version uint64) error {
	var cfg d.LiveConfig
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Select("version", "webhook_enabled", "enabled").Take(&cfg, 1).Error; err != nil {
		return err
	}
	if version != cfg.Version || !cfg.Enabled || !cfg.WebhookEnabled {
		return d.ErrLiveChanged
	}
	return nil
}

func (s *Store) RecordEvent(ctx context.Context, version uint64, event *d.WebhookEvent) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "merchant"}, {Name: "event_id"}}, DoNothing: true,
		}).Create(event).Error; err != nil {
			return err
		}
		return checkHookVersion(tx, version)
	})
}

// CAS plus a lease keeps parallel API instances from dispatching a receipt
// twice and makes interrupted jobs recoverable after process restart.
func (s *Store) ClaimEvent(ctx context.Context, merchant string, now int64) (*d.WebhookEvent, error) {
	db := s.db.WithContext(ctx)
	var e d.WebhookEvent
	result := db.Where("merchant = ? AND state IN ? AND due_unix <= ?", merchant,
		[]string{d.HookPending, d.HookRetry, d.HookWorking}, now).Order("due_unix, id").Limit(1).Find(&e)
	if result.Error != nil || result.RowsAffected == 0 {
		return nil, result.Error
	}
	claim := db.Model(&d.WebhookEvent{}).Where("id = ? AND state = ? AND attempts = ? AND due_unix = ?", e.ID, e.State, e.Attempts, e.DueUnix).
		Updates(map[string]any{"state": d.HookWorking, "due_unix": now + 45, "attempts": e.Attempts + 1})
	if claim.Error != nil || claim.RowsAffected != 1 {
		return nil, claim.Error
	}
	e.State = d.HookWorking
	e.DueUnix = now + 45
	e.Attempts++
	return &e, nil
}

func (s *Store) FinishEvent(ctx context.Context, version uint64, event *d.WebhookEvent, next *d.SupplierOrder, now int64) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		lock := tx.Model(&d.WebhookEvent{}).Where("id = ? AND state = ? AND attempts = ? AND due_unix = ?", event.ID, d.HookWorking, event.Attempts, event.DueUnix).
			UpdateColumn("due_unix", 0)
		if lock.Error != nil || lock.RowsAffected == 0 {
			return lock.Error
		}
		if err := checkHookVersion(tx, version); err != nil {
			return err
		}
		var current d.SyncedOrder
		var prev *d.SupplierOrder
		err := tx.Where("merchant = ? AND order_id = ?", event.Merchant, event.OrderID).Take(&current).Error
		if err == nil {
			prev = &current.Snapshot
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		state, write := d.MergeOrder(*event, prev, next)
		if write {
			current.Merchant = event.Merchant
			current.OrderID = event.OrderID
			current.Snapshot = *next
			if err := tx.Save(&current).Error; err != nil {
				return err
			}
		}
		due := int64(0)
		if state == d.HookRetry {
			if event.Attempts >= 6 {
				state = d.HookReview
			} else {
				due = now + (5 << (event.Attempts - 1))
			}
		}
		return tx.Model(&d.WebhookEvent{}).Where("id = ?", event.ID).Updates(map[string]any{"state": state, "due_unix": due}).Error
	})
}

func (s *Store) RetryEvent(ctx context.Context, version uint64, merchant, eventID string) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&d.WebhookEvent{}).Where("merchant = ? AND event_id = ? AND state = ? AND order_id <> ''", merchant, eventID, d.HookReview).
			Updates(map[string]any{"state": d.HookPending, "due_unix": 0, "attempts": 0})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected != 1 {
			return d.ErrInvalid
		}
		return checkHookVersion(tx, version)
	})
}

func (s *Store) History(ctx context.Context, merchant string) (d.WebhookHistory, error) {
	db := s.db.WithContext(ctx)
	view := d.WebhookHistory{Events: []d.WebhookEvent{}, Orders: []d.SyncedOrder{}}
	recent := db.Model(&d.WebhookEvent{}).Select("id").Where("merchant = ?", merchant).Order("id DESC").Limit(20)
	if err := db.Where("merchant = ? AND (id IN (?) OR state = ?)", merchant, recent, d.HookReview).
		Order("id DESC").Limit(100).Find(&view.Events).Error; err != nil {
		return view, err
	}
	ids := make([]string, 0, len(view.Events))
	for _, event := range view.Events {
		if event.OrderID != "" {
			ids = append(ids, event.OrderID)
		}
	}
	if len(ids) > 0 {
		if err := db.Where("merchant = ? AND order_id IN ?", merchant, ids).Find(&view.Orders).Error; err != nil {
			return view, err
		}
	}
	return view, nil
}
