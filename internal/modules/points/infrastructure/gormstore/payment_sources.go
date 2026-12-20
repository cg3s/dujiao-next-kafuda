package gormstore

import (
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"github.com/dujiao-next/internal/shared/money"
	"gorm.io/gorm"
)

var paidStates = []string{
	constants.OrderStatusPaid, constants.OrderStatusFulfilling, constants.OrderStatusPartiallyDelivered,
	constants.OrderStatusDelivered, constants.OrderStatusCompleted, constants.OrderStatusPartiallyRefunded, constants.OrderStatusRefundPending,
}

// The first online payment stays first even after a refund. Never count
// child orders, wallet spending, previously guest purchases or reseller sales.
func (s *Store) paidRows(kind, alias string) *gorm.DB {
	table := "orders"
	if kind == domain.Recharge {
		table = "wallet_recharge_orders"
	}
	q := s.DB.Table(table+" AS "+alias).Where(alias+".user_id > 0 AND "+alias+".paid_at IS NOT NULL AND "+alias+".currency = ?", "CNY")
	if kind == domain.Order {
		return q.Where(alias+".parent_id IS NULL AND "+alias+".guest_claimed_at IS NULL AND "+alias+".reseller_id IS NULL AND "+alias+".online_paid_amount > 0").
			Where(alias+".status IN ?", append(paidStates, constants.OrderStatusRefunded, constants.OrderStatusCanceled))
	}
	return q.Where(alias+".amount > 0 AND "+alias+".status IN ?", []string{constants.WalletRechargeStatusSuccess, constants.WalletRechargeStatusPartiallyRefunded, constants.WalletRechargeStatusRefunded})
}

func (s *Store) payments(kind string, uid, after, id uint, limit int, since time.Time) ([]contract.Source, error) {
	q := s.paidRows(kind, "p").Where("p.id > ? AND p.deleted_at IS NULL", after)
	if !since.IsZero() {
		q = q.Where("p.paid_at >= ?", since)
	}
	if uid != 0 {
		q = q.Where("p.user_id = ?", uid)
	}
	if id != 0 {
		q = q.Where("p.id = ?", id)
	}
	base := "p.online_paid_amount"
	if kind == domain.Recharge {
		base = "p.amount"
	}
	prev, cur := "prev.paid_at", "p.paid_at"
	if s.DB.Dialector.Name() == "sqlite" {
		prev, cur = "julianday(prev.paid_at)", "julianday(p.paid_at)"
	}
	earlier := s.paidRows(kind, "prev").Select("1").Where("prev.user_id=p.user_id").
		Where("(" + prev + " < " + cur + " OR (" + prev + " = " + cur + " AND prev.id < p.id))")
	var rows []struct {
		ID, UserID                uint
		Status                    string
		PaidAt                    time.Time
		Principal, RefundedAmount money.Amount
		IsFirst                   bool
	}
	err := q.Select("p.id,p.user_id,p.status,p.paid_at,"+base+" AS principal,p.refunded_amount, NOT EXISTS (?) AS is_first", earlier).
		Order("p.id ASC").Limit(limit).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	result := make([]contract.Source, 0, len(rows))
	for _, r := range rows {
		net := money.FromDecimal(r.Principal.Sub(r.RefundedAmount.Decimal))
		valid := net.IsPositive() && !r.RefundedAmount.IsNegative() && r.Status != constants.OrderStatusCanceled && r.Status != constants.OrderStatusRefunded && r.Status != constants.WalletRechargeStatusRefunded
		result = append(result, contract.Source{ID: r.ID, UserID: r.UserID, At: r.PaidAt, First: r.IsFirst, Valid: valid, Amount: net})
	}
	return result, nil
}

// Partial withdrawals split a commission into multiple rows. The original row
// anchors one entitlement per referrer and order. Sum only confirmed parts,
// including withdrawn amounts, and use the original confirmation instant.
func (s *Store) commissions(uid, after, id uint, limit int, since time.Time) ([]contract.Source, error) {
	q := s.DB.Table("affiliate_commissions AS c").
		Joins("JOIN affiliate_profiles AS p ON p.id=c.affiliate_profile_id AND p.deleted_at IS NULL").
		Joins("JOIN orders AS o ON o.id=c.order_id AND o.reseller_id IS NULL AND o.parent_id IS NULL AND o.deleted_at IS NULL").
		Where("c.id > ? AND o.currency = ? AND o.paid_at IS NOT NULL AND o.status IN ? AND o.refunded_amount < o.total_amount", after, "CNY", paidStates).
		Where("(o.user_id <> p.user_id OR o.guest_claimed_at IS NOT NULL) AND p.user_id > 0").
		Where("NOT EXISTS (SELECT 1 FROM affiliate_commissions AS older WHERE older.affiliate_profile_id=c.affiliate_profile_id AND older.order_id=c.order_id AND older.id<c.id)")
	if !since.IsZero() {
		q = q.Where("EXISTS (SELECT 1 FROM affiliate_commissions fc WHERE fc.affiliate_profile_id=c.affiliate_profile_id AND fc.order_id=c.order_id AND fc.available_at>=?)", since)
	}
	if uid != 0 {
		q = q.Where("p.user_id=?", uid)
	}
	if id != 0 {
		q = q.Where("c.id=?", id)
	}
	var heads []struct {
		ID, UserID, OrderID, AffiliateProfileID uint
	}
	err := q.Select("c.id,p.user_id,c.order_id,c.affiliate_profile_id").Order("c.id ASC").Limit(limit).Scan(&heads).Error
	if err != nil || len(heads) == 0 {
		return nil, err
	}
	type key struct{ profile, order uint }
	orderIDs := make([]uint, 0, len(heads))
	idx := make(map[key]int, len(heads))
	result := make([]contract.Source, len(heads))
	for i, h := range heads {
		orderIDs = append(orderIDs, h.OrderID)
		idx[key{h.AffiliateProfileID, h.OrderID}] = i
		result[i] = contract.Source{ID: h.ID, UserID: h.UserID}
	}
	var parts []struct {
		AffiliateProfileID, OrderID uint
		CommissionAmount            money.Amount
		AvailableAt                 time.Time
	}
	err = s.DB.Table("affiliate_commissions").
		Select("affiliate_profile_id,order_id,commission_amount,available_at").
		Where("order_id IN ? AND deleted_at IS NULL AND available_at IS NOT NULL AND commission_amount > 0", orderIDs).
		Where("status IN ?", []string{constants.AffiliateCommissionStatusAvailable, constants.AffiliateCommissionStatusWithdrawn}).Scan(&parts).Error
	if err != nil {
		return nil, err
	}
	for _, p := range parts {
		i, ok := idx[key{p.AffiliateProfileID, p.OrderID}]
		if !ok {
			continue
		}
		r := &result[i]
		if !r.Valid || r.At.After(p.AvailableAt) {
			r.At = p.AvailableAt
		}
		r.Valid = true
		r.Amount = money.FromDecimal(r.Amount.Add(p.CommissionAmount.Decimal))
	}
	return result, nil
}
