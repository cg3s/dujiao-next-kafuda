package gormstore

import (
	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Both paths lock the parent before the tickets. A guest can have passed
// password verification before the claim transaction took ownership.
func lockGuestParent(tx *gorm.DB, orderID, userID uint) (string, error) {
	var parent struct{ OrderNo string }
	q := tx.Table("orders").Select("order_no").
		Where("id = ? AND user_id = ? AND parent_id IS NULL AND reseller_id IS NULL AND deleted_at IS NULL", orderID, userID)
	if userID != 0 {
		q = q.Where("guest_claimed_at IS NOT NULL")
	}
	res := q.Clauses(clause.Locking{Strength: "UPDATE"}).Limit(1).Find(&parent)
	if res.Error != nil {
		return "", res.Error
	}
	if parent.OrderNo == "" {
		return "", contract.ErrConflict
	}
	return parent.OrderNo, nil
}

// ClaimGuestOrder runs inside the order claim transaction after ownership has
// changed. Messages and audit events retain their original authors.
func ClaimGuestOrder(tx *gorm.DB, orderID, userID uint) error {
	if tx == nil || orderID == 0 || userID == 0 {
		return contract.ErrScope
	}
	if _, ok := tx.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return gorm.ErrInvalidTransaction
	}
	if !tx.Migrator().HasTable(&domain.Ticket{}) {
		return nil
	}
	no, err := lockGuestParent(tx, orderID, userID)
	if err != nil {
		return err
	}
	var ids []uint
	err = tx.Model(&domain.Ticket{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("site = ? AND business = ? AND order_id = ? AND order_no = ? AND user_id = 0", "main", "order", orderID, no).
		Order("id").Pluck("id", &ids).Error
	if err != nil || len(ids) == 0 {
		return err
	}
	res := tx.Model(&domain.Ticket{}).Where("id IN ? AND user_id = 0", ids).
		UpdateColumns(map[string]any{"user_id": userID, "version": gorm.Expr("version + 1")})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != int64(len(ids)) {
		return contract.ErrConflict
	}
	return tx.Model(&domain.Read{}).
		Where("ticket_id IN ? AND role = ? AND actor_id = 0", ids, domain.RoleUser).
		UpdateColumn("actor_id", userID).Error
}
