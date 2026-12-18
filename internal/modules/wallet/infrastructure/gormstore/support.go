package gormstore

import (
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
)

// SupportRecharges reads the member's own orders without loading payment
// credentials, client addresses or unstructured remarks.
func (s *Store) SupportRecharges(userID, id uint, no string, page, size int) ([]walletdomain.RechargeOrder, int64, error) {
	q := s.db.Model(&walletdomain.RechargeOrder{}).Where("user_id = ? AND deleted_at IS NULL", userID)
	if id != 0 {
		q = q.Where("id = ?", id)
	}
	if no != "" {
		q = q.Where("recharge_no = ?", no)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []walletdomain.RechargeOrder
	err := gormutil.ApplyPagination(q, page, size).Select("id,recharge_no,status,amount,payable_amount,fee_amount,refunded_amount,currency,channel_type,created_at,paid_at").Order("id DESC").Find(&rows).Error
	return rows, count, err
}

// SupportTransactions includes recharge credits (linked by reference),
// recharge refunds (linked by order ID) and wallet lottery rewards. Only
// signed-in members' own transactions are eligible for the projection.
func (s *Store) SupportTransactions(userID uint, rechargeIDs []uint, refs []string) ([]walletdomain.Transaction, error) {
	if userID == 0 || len(rechargeIDs)+len(refs) == 0 {
		return nil, nil
	}
	var rows []walletdomain.Transaction
	err := s.db.Select("id,recharge_order_id,type,direction,amount,currency,reference").
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Where("reference IN ? OR recharge_order_id IN ?", refs, rechargeIDs).Find(&rows).Error
	return rows, err
}
