package gormstore

import (
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"gorm.io/gorm"
)

// Only the simulation event journal determines the demo balance. No account,
// payment, wallet, order, coupon or fulfillment tables participate.
const initialFen int64 = 50000

func NewSimulation(db *gorm.DB) *Store {
	return New(db, func(tx *gorm.DB) c.Wallet { return simulatedWallet{&Store{db: tx}} })
}
func (s *Store) SimulatedBalance(uid uint) (int64, error) {
	if uid == 0 {
		return 0, d.ErrInvalid
	}
	var total int64
	err := s.db.Model(&d.Event{}).Where("user_id = ?", uid).Select("COALESCE(SUM(amount),0)").Scan(&total).Error
	return total + initialFen, err
}

type simulatedWallet struct{ store *Store }

func (w simulatedWallet) Change(uid uint, fen int64, ref, kind string) error {
	balance, err := w.store.SimulatedBalance(uid)
	if err != nil {
		return err
	}
	if balance+fen < 0 {
		return d.ErrBalance
	}
	// The enclosing transaction posts the signed event once, after validation.
	return nil
}
