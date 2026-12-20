package gormstore

import (
	"context"
	"errors"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	db      *gorm.DB
	prepare func(*gorm.DB) (func([]c.SKUOption) error, error)
	retry   error
}

func (s *Store) WithPricing(prepare func(*gorm.DB) (func([]c.SKUOption) error, error), retry error) *Store {
	s.prepare, s.retry = prepare, retry
	return s
}

func New(db *gorm.DB) *Store { return &Store{db: db} }

func Models() []any {
	return append(ProductionModels(), &d.Workspace{})
}

func ProductionModels() []any {
	return []any{&d.Settings{}, &d.Binding{}, &d.Audit{}, &d.StoredSnapshot{}, &d.Operation{}}
}

func (s *Store) Settings(ctx context.Context) (d.Settings, error) {
	var cfg d.Settings
	err := s.db.WithContext(ctx).First(&cfg, 1).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return d.Defaults(), nil
	}
	return cfg, err
}

func (s *Store) Workspace(ctx context.Context, actor uint) (*d.Workspace, error) {
	return records{s.db.WithContext(ctx)}.Workspace(actor)
}

func (s *Store) Snapshot(ctx context.Context, key d.SnapshotKey) (*d.StoredSnapshot, error) {
	return records{s.db.WithContext(ctx)}.Snapshot(key)
}

func (s *Store) CatalogSnapshots(ctx context.Context, scope, mode string, version uint64) ([]d.StoredSnapshot, error) {
	var rows []d.StoredSnapshot
	err := s.db.WithContext(ctx).Where("scope = ? AND mode = ? AND version = ? AND resource IN ?",
		scope, mode, version, []string{"catalog", "plans", "products", "regions"}).Find(&rows).Error
	return rows, err
}

// A product edit already owns its product row. Read only from that transaction
// and lock the merchant before reading the quote batch used by the edit.
func (s *Store) CatalogForUpdate(handle any) (d.Settings, []d.StoredSnapshot, error) {
	tx, ok := handle.(*gorm.DB)
	if !ok || tx == nil {
		return d.Settings{}, nil, d.ErrInvalid
	}
	var cfg d.Settings
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&cfg, 1).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return d.Defaults(), nil, nil
		}
		return cfg, nil, err
	}
	rows, err := New(tx).CatalogSnapshots(tx.Statement.Context, cfg.Scope, cfg.Mode, cfg.Version)
	return cfg, rows, err
}

func (s *Store) Change(ctx context.Context, f func(c.Records, *d.Settings) error) error {
	return s.change(ctx, nil, f)
}

func (s *Store) ChangeCatalog(ctx context.Context, options []c.SKUOption, apply func(c.Records, *d.Settings) error) error {
	var err error
	for range 3 {
		err = s.change(ctx, options, apply)
		if s.retry == nil || !errors.Is(err, s.retry) {
			break
		}
	}
	return err
}

func (s *Store) change(ctx context.Context, options []c.SKUOption, f func(c.Records, *d.Settings) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Match product edits' lock order. A stale directory never overwrites a
		// concurrent edit, and switching fee policy invalidates an in-flight batch.
		var refresh func([]c.SKUOption) error
		if s.prepare != nil && len(options) > 0 {
			var err error
			refresh, err = s.prepare(tx)
			if err != nil {
				return err
			}
		}
		// First write serializes SQLite too. All commands use the same lock order.
		first := d.Defaults()
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&first).Error; err != nil {
			return err
		}
		var cfg d.Settings
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&cfg, 1).Error; err != nil {
			return err
		}
		if err := f(records{tx}, &cfg); err != nil {
			return err
		}
		if refresh != nil {
			if err := refresh(options); err != nil {
				return err
			}
		}
		return tx.Save(&cfg).Error
	})
}

type records struct{ tx *gorm.DB }

func (r records) Workspace(actor uint) (*d.Workspace, error) {
	var w d.Workspace
	err := r.tx.Where("actor = ?", actor).Take(&w).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return &d.Workspace{Actor: actor, Version: 1, SKUs: []d.SKU{}, Cart: []string{}, Orders: []d.SimOrder{}}, nil
	}
	return &w, err
}
func (r records) SaveWorkspace(w *d.Workspace) error { return r.tx.Save(w).Error }
func (r records) Binding(scope, task string) (*d.Binding, error) {
	var b d.Binding
	err := r.tx.Where("scope = ? AND task_no = ?", scope, task).Take(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &b, err
}
func (r records) SaveBinding(b *d.Binding) error { return r.tx.Save(b).Error }
func (r records) Snapshot(key d.SnapshotKey) (*d.StoredSnapshot, error) {
	var saved d.StoredSnapshot
	err := r.tx.Where("scope = ? AND mode = ? AND resource = ? AND plan_type = ?", key.Scope, key.Mode, key.Resource, key.PlanType).Take(&saved).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &saved, err
}
func (r records) SaveSnapshot(snapshot *d.StoredSnapshot) error { return r.tx.Save(snapshot).Error }
func (r records) Audit(a *d.Audit) error                        { return r.tx.Create(a).Error }
