package gormstore

import (
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"gorm.io/gorm"
)

// Only read source identity, eligibility and time. Prize codes, review content,
// corporate email and other private data do not belong in the points ledger.
type socialRow struct {
	ID, UserID uint
	OccurredAt time.Time
	ExpiresAt  *time.Time
	Valid      bool
}

const eligibleParent = `o.parent_id IS NULL AND o.reseller_id IS NULL AND o.guest_claimed_at IS NULL
	AND o.deleted_at IS NULL AND o.paid_at IS NOT NULL AND o.refunded_amount = 0 AND o.status IN ?`

func (s *Store) socialSource(kind string, id uint) (contract.Source, error) {
	if id == 0 {
		return contract.Source{}, contract.ErrMissing
	}
	rows, err := s.readSocial(kind, 0, 0, id, 1, time.Time{})
	if err != nil {
		return contract.Source{}, err
	}
	if len(rows) == 0 {
		return contract.Source{}, contract.ErrMissing
	}
	return rows[0], nil
}

func (s *Store) readSocial(kind string, uid, after, id uint, limit int, since time.Time) ([]contract.Source, error) {
	if limit < 1 {
		return nil, contract.ErrInvalid
	}
	var q *gorm.DB
	var key, owner string
	delivered := []string{constants.OrderStatusDelivered, constants.OrderStatusCompleted}
	switch kind {
	case domain.Review:
		// All products in a parent order share one entitlement. Keep the
		// source visible even if every public review is later returned.
		key, owner = "r.order_id", "o.user_id"
		q = s.DB.Table("product_reviews AS r").
			Joins("JOIN orders AS o ON o.id = r.order_id").
			Where("r.first_published_at IS NOT NULL OR r.status = 'published'").
			Select("DISTINCT r.order_id AS id, o.user_id, ("+eligibleParent+") AS valid", delivered)
	case domain.GroupBuy:
		// The group is checked periodically, so updated_at moves even after
		// settlement. Its wallet credit is unique and timestamps the payout.
		key, owner = "m.id", "m.user_id"
		q = s.DB.Table("gb_members AS m").
			Joins("JOIN gb_groups AS g ON g.id = m.group_id").
			Joins("JOIN orders AS o ON o.id = m.order_id AND o.user_id = m.user_id").
			Joins("JOIN wallet_transactions AS w ON w.reference = m.wallet_ref AND w.user_id = m.user_id AND w.order_id = m.order_id").
			Select(`m.id, m.user_id, w.created_at AS occurred_at,
				(m.status = 'rewarded' AND g.status = 'rewarded' AND m.reward > 0
				AND w.deleted_at IS NULL AND w.type = 'group_buy_reward' AND w.direction = 'in'
				AND w.currency = 'CNY' AND ROUND(w.amount * 100) = m.reward AND `+eligibleParent+") AS valid", delivered)
	case domain.Enterprise:
		// SaveVerification creates the unique user row on first approval.
		// Re-verification overwrites verified_at but keeps id and created_at.
		key, owner = "v.id", "v.user_id"
		q = s.DB.Table("user_enterprise_verifications AS v").
			Select(`v.id, v.user_id, v.created_at AS occurred_at, v.expires_at,
				(v.status = 'verified' AND v.verified_at IS NOT NULL) AS valid`)
	case domain.Lottery:
		// A grant is a chance, not a completed draw. Check the same stable
		// order reference as the lottery's support views (never the remark).
		key, owner = "r.id", "r.user_id"
		paid := append(delivered, constants.OrderStatusPaid, constants.OrderStatusFulfilling, constants.OrderStatusPartiallyDelivered)
		q = s.DB.Table("lottery_records AS r").
			Joins("JOIN lottery_grants AS g ON g.id = r.grant_id AND g.user_id = r.user_id AND g.campaign_id = r.campaign_id").
			Joins(`LEFT JOIN orders AS o ON g.source IN ('order','review') AND o.user_id = r.user_id
				AND g.source_ref = ('order:' || CAST(o.id AS TEXT))`).
			Select(`r.id, r.user_id, r.created_at AS occurred_at,
				(r.status = 'issued' AND (g.source = 'admin' OR (o.id IS NOT NULL AND `+eligibleParent+"))) AS valid", paid)
	default:
		return nil, contract.ErrInvalid
	}
	if !since.IsZero() {
		date := map[string]string{domain.Review: "r.first_published_at", domain.GroupBuy: "w.created_at", domain.Enterprise: "v.created_at", domain.Lottery: "r.created_at"}[kind]
		q = q.Where(date+" >= ?", since)
	}
	if uid != 0 {
		q = q.Where(owner+" = ?", uid)
	} else {
		q = q.Where(owner + " > 0")
	}
	if id != 0 {
		q = q.Where(key+" = ?", id)
	} else {
		q = q.Where(key+" > ?", after)
	}
	var rows []socialRow
	if err := q.Order(key + " ASC").Limit(limit).Scan(&rows).Error; err != nil {
		return nil, err
	}
	if kind == domain.Review && len(rows) > 0 {
		if err := s.reviewPublications(rows); err != nil {
			return nil, err
		}
	}
	out := make([]contract.Source, len(rows))
	now := time.Now()
	for i, row := range rows {
		out[i] = contract.Source{
			ID: row.ID, UserID: row.UserID, At: row.OccurredAt.UTC(),
			Valid: row.Valid && !row.OccurredAt.IsZero() && (row.ExpiresAt == nil || row.ExpiresAt.After(now)),
		}
	}
	return out, nil
}

// Compare the first publication instants in Go. SQLite MIN on timestamp
// strings would give different answers for mixed UTC and offset timestamps.
func (s *Store) reviewPublications(rows []socialRow) error {
	ids := make([]uint, len(rows))
	for i, r := range rows {
		ids[i] = r.ID
	}
	var history []struct {
		OrderID          uint
		Status           string
		CreatedAt        time.Time
		FirstPublishedAt *time.Time
	}
	err := s.DB.Table("product_reviews").
		Select("order_id,status,created_at,first_published_at").
		Where("order_id IN ? AND (first_published_at IS NOT NULL OR status = 'published')", ids).
		Scan(&history).Error
	if err != nil {
		return err
	}
	type publication struct {
		at     time.Time
		active bool
	}
	first := make(map[uint]publication, len(rows))
	for _, r := range history {
		at := r.CreatedAt // Legacy published rows have no first_published_at.
		if r.FirstPublishedAt != nil {
			at = *r.FirstPublishedAt
		}
		p := first[r.OrderID]
		if p.at.IsZero() || at.Before(p.at) {
			p.at = at
		}
		p.active = p.active || r.Status == "published"
		first[r.OrderID] = p
	}
	for i := range rows {
		p := first[rows[i].ID]
		rows[i].OccurredAt = p.at
		rows[i].Valid = rows[i].Valid && p.active
	}
	return nil
}
