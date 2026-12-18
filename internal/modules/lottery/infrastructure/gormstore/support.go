package gormstore

import (
	"github.com/dujiao-next/internal/modules/lottery/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
	"gorm.io/gorm"
)

// An order grant's source_ref is the stable "order:<ID>" key. Remark is
// editable metadata, never evidence of ownership. SQLite and PostgreSQL both
// support text concatenation and CAST AS TEXT.
func supportGrants(q *gorm.DB, userID uint) *gorm.DB {
	return q.Joins("LEFT JOIN orders o ON g.source = ? AND o.user_id = g.user_id AND o.deleted_at IS NULL AND o.parent_id IS NULL AND o.reseller_id IS NULL AND g.source_ref = ('order:' || CAST(o.id AS TEXT))", domain.GrantSourceOrder).
		Where("g.user_id = ? AND (g.source = ? OR o.id IS NOT NULL)", userID, domain.GrantSourceAdmin)
}

type SupportGrant struct {
	domain.Grant
	OrderNo string
}

func (s *Store) SupportGrants(userID, id uint, page, size int) ([]SupportGrant, int64, error) {
	q := supportGrants(s.db.Table("lottery_grants g"), userID)
	if id != 0 {
		q = q.Where("g.id = ?", id)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []SupportGrant
	err := gormutil.ApplyPagination(q, page, size).Select("g.id,g.campaign_id,g.source,g.created_at,g.total_chances,g.used_chances,g.revoked_chances,g.expires_at,o.order_no").Order("g.id DESC").Scan(&rows).Error
	return rows, count, err
}

// SupportRecords intentionally excludes reward codes and private draw data.
func (s *Store) SupportRecords(userID, id uint, no string, page, size int) ([]domain.Record, int64, error) {
	q := s.db.Table("lottery_records r").
		Joins("JOIN lottery_grants g ON r.grant_id = g.id AND r.user_id = g.user_id AND r.campaign_id = g.campaign_id")
	q = supportGrants(q, userID)
	if id != 0 {
		q = q.Where("r.id = ?", id)
	}
	if no != "" {
		q = q.Where("r.record_no = ?", no)
	}
	var count int64
	if err := q.Count(&count).Error; err != nil {
		return nil, 0, err
	}
	var rows []domain.Record
	err := gormutil.ApplyPagination(q, page, size).Select("r.id,r.record_no,r.campaign_id,r.prize_type,r.prize_name_json,r.reward_amount,r.reward_currency,r.wallet_txn_id,r.coupon_id,r.status,r.created_at").Order("r.id DESC").Scan(&rows).Error
	return rows, count, err
}

// SupportOrderGrants receives a batch of already scoped main-store order references.
func (s *Store) SupportOrderGrants(userID uint, refs []string) ([]domain.Grant, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	var rows []domain.Grant
	err := s.db.Where("user_id = ? AND source = ? AND source_ref IN ?", userID, domain.GrantSourceOrder, refs).
		Select("source_ref,total_chances,used_chances,revoked_chances,expires_at").Find(&rows).Error
	return rows, err
}
