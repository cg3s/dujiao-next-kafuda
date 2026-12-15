package gormstore

import (
	"errors"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	db     *gorm.DB
	bridge func(*gorm.DB) c.Wallet
	locked bool
}

func Models() []any {
	return []any{&d.Settings{}, &d.Account{}, &d.Product{}, &d.Event{}, &d.Hook{}, &d.Card{}, &d.Operation{}}
}
func New(db *gorm.DB, bridge func(*gorm.DB) c.Wallet) *Store { return &Store{db: db, bridge: bridge} }
func (s *Store) Wallet() c.Wallet                            { return s.bridge(s.db) }
func (s *Store) Within(fn func(c.Tx) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return fn(&Store{db: tx, bridge: s.bridge, locked: true})
	})
}
func (s *Store) read() *gorm.DB {
	if s.locked {
		return s.db.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	return s.db
}

// Writers take this row first, including on first use. No seed or settings write on startup.
func (s *Store) Settings() (d.Settings, error) {
	def := d.Settings{ID: 1, TopupBPS: 300, TransferBPS: 200}
	if s.locked {
		if err := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&def).Error; err != nil {
			return d.Settings{}, err
		}
	}
	var r d.Settings
	result := s.read().Where("id = ?", 1).Limit(1).Find(&r)
	err := result.Error
	if !s.locked && err == nil && result.RowsAffected == 0 {
		return def, nil
	}
	return r, err
}
func (s *Store) Account(uid uint) (d.Account, error) {
	var a d.Account
	result := s.read().Where("user_id = ?", uid).Limit(1).Find(&a)
	err := result.Error
	if err == nil && result.RowsAffected == 0 {
		return d.Account{UserID: uid}, nil
	}
	return a, err
}
func (s *Store) SaveSettings(x *d.Settings) error { x.Version++; return s.db.Save(x).Error }
func (s *Store) SaveAccount(x *d.Account) error   { x.Version++; return s.db.Save(x).Error }
func (s *Store) Log(x *d.Event) error             { return s.db.Create(x).Error }
func (s *Store) Products() ([]d.Product, error) {
	items := []d.Product{}
	err := s.db.Order("code").Find(&items).Error
	return items, err
}
func (s *Store) SaveProducts(items []d.Product) error {
	if len(items) == 0 {
		return d.ErrInvalid
	}
	if err := s.db.Where("code <> ?", "").Delete(&d.Product{}).Error; err != nil {
		return err
	}
	return s.db.CreateInBatches(items, 50).Error
}
func (s *Store) Accounts(state string, page int) ([]d.Account, error) {
	rows := []d.Account{}
	db := s.db.Order("updated_at DESC, user_id").Limit(50).Offset((page - 1) * 50)
	if state != "" {
		db = db.Where("status = ?", state)
	}
	err := db.Find(&rows).Error
	return rows, err
}
func (s *Store) Events(uid uint) ([]d.Event, error) {
	rows := []d.Event{}
	db := s.db.Order("id DESC").Limit(50)
	if uid != 0 {
		db = db.Where("user_id = ?", uid)
	}
	err := db.Find(&rows).Error
	return rows, err
}
func (s *Store) CardByRemote(id string) (d.Card, error) {
	var card d.Card
	err := s.db.Where("remote_id = ?", id).Limit(1).Find(&card).Error
	return card, err
}
func (s *Store) HasHook(id string) (bool, error) {
	var n int64
	err := s.db.Model(&d.Hook{}).Where("id = ?", id).Count(&n).Error
	return n > 0, err
}
func (s *Store) AddHook(x d.Hook) (bool, error) {
	r := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&x)
	return r.RowsAffected == 1, r.Error
}
func (s *Store) Cards(uid uint) ([]d.Card, error) {
	rows := []d.Card{}
	db := s.read().Order("id DESC")
	if uid != 0 {
		db = db.Where("user_id = ?", uid)
	} else {
		db = db.Limit(100)
	}
	err := db.Find(&rows).Error
	return rows, err
}
func (s *Store) Operations(uid uint) ([]d.Operation, error) {
	rows := []d.Operation{}
	db := s.db.Order("created_at DESC").Limit(100)
	if uid != 0 {
		db = db.Where("user_id = ?", uid)
	}
	err := db.Find(&rows).Error
	return rows, err
}
func (s *Store) SaveCard(x *d.Card) error           { x.Version++; return s.db.Save(x).Error }
func (s *Store) AddOperation(x *d.Operation) error  { return s.db.Create(x).Error }
func (s *Store) SaveOperation(x *d.Operation) error { return s.db.Save(x).Error }
func (s *Store) Operation(ref string) (d.Operation, error) {
	var o d.Operation
	err := s.read().Where("ref = ?", ref).Take(&o).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return o, d.ErrConflict
	}
	return o, err
}
