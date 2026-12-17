package gormstore

import (
	"context"
	"errors"

	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Models() []any {
	return []any{
		&d.Config{}, &d.Product{}, &d.Order{}, &d.LiveConfig{}, &d.WebhookEvent{}, &d.SyncedOrder{},
		&d.DirectSetting{}, &d.DirectCatalog{}, &d.DirectRecharge{}, &d.DirectAttempt{},
	}
}

type Store struct{ db *gorm.DB }

func New(db *gorm.DB) *Store { return &Store{db: db} }

func (s *Store) Read(ctx context.Context, read func(c.Records, d.Config) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var cfg d.Config
		if err := tx.Where("id = ?", 1).Take(&cfg).Error; errors.Is(err, gorm.ErrRecordNotFound) {
			cfg = d.DefaultConfig()
		} else if err != nil {
			return err
		}
		return read(&Store{tx}, cfg)
	})
}

// All simulator mutations acquire the same configuration row before touching
// products, reservations or orders. The first write also serializes SQLite.
func (s *Store) Write(ctx context.Context, write func(c.Records, *d.Config) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		initial := d.DefaultConfig()
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&initial).Error; err != nil {
			return err
		}
		var cfg d.Config
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&cfg, 1).Error; err != nil {
			return err
		}
		if err := write(&Store{tx}, &cfg); err != nil {
			return err
		}
		return tx.Save(&cfg).Error
	})
}
func (s *Store) Products() ([]d.Product, error) {
	var rows []d.Product
	err := s.db.Order("id desc").Find(&rows).Error
	return rows, err
}
func (s *Store) Product(id uint) (*d.Product, error) {
	var p d.Product
	if err := s.db.First(&p, id).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, d.ErrInvalid
		}
		return nil, err
	}
	return &p, nil
}
func (s *Store) SaveProduct(p *d.Product) error { return s.db.Save(p).Error }
func (s *Store) RecentOrders(actor uint) ([]d.Order, error) {
	var rows []d.Order
	recent := s.db.Model(&d.Order{}).Select("id").Where("created_by = ?", actor).Order("id desc").Limit(30)
	err := s.db.Where("created_by = ? AND (held = ? OR id IN (?))", actor, true, recent).Order("id desc").Find(&rows).Error
	return rows, err
}
func (s *Store) FindOrder(actor uint, key string) (*d.Order, error) {
	var o d.Order
	err := s.db.Where("created_by = ? AND checkout_key = ?", actor, key).Take(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &o, nil
}
func (s *Store) SaveOrder(o *d.Order) error { return s.db.Save(o).Error }
