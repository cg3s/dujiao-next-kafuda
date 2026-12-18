package gormstore

import (
	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
)

// SupportOrders is deliberately local and read-only. Never poll or retrieve
// SMS content, provider IDs, coupon codes or upstream cost for a ticket.
func (s *Store) SupportOrders(userID, id uint, no string, page, size int) ([]domain.ActivationOrder, int64, error) {
	q := s.db.Model(&domain.ActivationOrder{}).Where("user_id = ?", userID)
	if id != 0 {
		q = q.Where("id = ?", id)
	}
	if no != "" {
		q = q.Where("order_no = ?", no)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []domain.ActivationOrder
	err := gormutil.ApplyPagination(q, page, size).
		Select("id,order_no,service_name,country_name,country_code,status,phone_number,sale_amount,currency,created_at,updated_at,expires_at,received_at,refunded_at").
		Order("id DESC").Find(&rows).Error
	return rows, count, err
}
