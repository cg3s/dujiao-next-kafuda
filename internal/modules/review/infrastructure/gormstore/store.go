package gormstore

import (
	"errors"
	"math"
	"time"

	"github.com/dujiao-next/internal/modules/review/contract"
	"github.com/dujiao-next/internal/modules/review/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Bind the owning modules' order and lottery stores to the same handle as the review.
type Store struct {
	DB       *gorm.DB
	Resolve  func(*gorm.DB, contract.Actor) (*contract.Order, error)
	Campaign func(*gorm.DB, time.Time) (bool, error)
	Award    func(*gorm.DB, *contract.Order, int, time.Time) (bool, error)
}

func (s *Store) Order(a contract.Actor) (*contract.Order, error) { return s.Resolve(s.DB, a) }
func (s *Store) Available(now time.Time) (bool, error)           { return s.Campaign(s.DB, now) }
func (s *Store) Grant(order *contract.Order, n int, now time.Time) (bool, error) {
	return s.Award(s.DB, order, n, now)
}

func (s *Store) WithinOrder(a contract.Actor, fn func(*contract.Order, contract.Writer) error) error {
	return s.DB.Transaction(func(tx *gorm.DB) error {
		// Serialize all products on the same authorized parent, including against refunds.
		order, err := s.Resolve(tx.Clauses(clause.Locking{Strength: "UPDATE"}).Session(&gorm.Session{}), a)
		if err != nil {
			return err
		}
		bound := *s
		bound.DB = tx
		return fn(order, &bound)
	})
}

func (s *Store) ForOrder(id uint) ([]domain.Review, error) {
	var rows []domain.Review
	err := s.DB.Where("order_id = ?", id).Find(&rows).Error
	return rows, err
}

func (s *Store) Find(id uint) (*domain.Review, error) {
	var row domain.Review
	err := s.DB.First(&row, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, contract.ErrMissing
	}
	return &row, err
}

func (s *Store) SaveReview(row *domain.Review) error {
	var publishedAt *time.Time
	if row.Status == domain.Published {
		now := time.Now().UTC()
		publishedAt = &now
	}
	if row.ID == 0 {
		row.Version = 1
		row.FirstPublishedAt = publishedAt
		result := s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(row)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return contract.ErrConflict
		}
		return nil
	}
	version := row.Version
	row.Version++
	// Preserve the first public instant through edits, replies and re-approval.
	// Legacy public reviews predate this column and must not look newly published.
	result := s.DB.Model(&domain.Review{}).Where("id = ? AND version = ?", row.ID, version).
		Updates(map[string]any{
			"rating": row.Rating, "tags": row.Tags, "content": row.Content, "status": row.Status,
			"reason": row.Reason, "reply": row.Reply, "moderator_id": row.ModeratorID,
			"reply_admin_id": row.ReplyAdminID, "version": row.Version,
			"first_published_at": gorm.Expr(
				"COALESCE(first_published_at, CASE WHEN status = ? THEN created_at ELSE ? END)", domain.Published, publishedAt),
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return contract.ErrConflict
	}
	return nil
}

func (s *Store) Summary(id uint) (contract.Summary, error) {
	out := contract.Summary{Groups: []string{}}
	var counts []struct {
		Rating int
		N      int64
	}
	if err := s.DB.Model(&domain.Review{}).Select("rating, COUNT(*) AS n").Where("product_id = ?", id).Group("rating").Scan(&counts).Error; err != nil {
		return out, err
	}
	var sum int64
	for _, r := range counts {
		if r.Rating < 1 || r.Rating > 5 {
			continue
		}
		out.Distribution[r.Rating-1] = r.N
		out.Count += r.N
		sum += int64(r.Rating) * r.N
	}
	if out.Count == 0 {
		return out, nil
	}
	out.Average = math.Round(float64(sum)*10/float64(out.Count)) / 10
	var groups []struct {
		PlanGroup string
		N         int64
	}
	if err := s.DB.Model(&domain.Review{}).Select("plan_group, COUNT(*) AS n").
		Where("product_id = ? AND status = ?", id, domain.Published).Group("plan_group").Order("plan_group").Scan(&groups).Error; err != nil {
		return out, err
	}
	for _, g := range groups {
		out.PublicCount += g.N
		if g.PlanGroup != "" {
			out.Groups = append(out.Groups, g.PlanGroup)
		}
	}
	return out, nil
}

func (s *Store) List(f contract.Filter) ([]domain.Review, int64, error) {
	query := s.DB.Model(&domain.Review{})
	if f.ProductID > 0 {
		query = query.Where("product_id = ?", f.ProductID)
	}
	if f.OrderNo != "" {
		query = query.Where("order_no = ?", f.OrderNo)
	}
	if f.Status != "" {
		query = query.Where("status = ?", f.Status)
	}
	if f.LowRating > 0 {
		query = query.Where("rating <= ?", f.LowRating)
	}
	if f.Group != "" {
		query = query.Where("plan_group = ?", f.Group)
	}
	var total int64
	rows := []domain.Review{}
	if err := query.Count(&total).Error; err != nil || total == 0 {
		return rows, total, err
	}
	err := query.Order("id DESC").Offset((f.Page - 1) * f.Size).Limit(f.Size).Find(&rows).Error
	return rows, total, err
}

func (s *Store) Stats(low int) (contract.Stats, error) {
	stats := contract.Stats{LowRating: low}
	err := s.DB.Model(&domain.Review{}).Select("COUNT(CASE WHEN status = ? THEN 1 END) AS pending, COUNT(CASE WHEN rating <= ? THEN 1 END) AS low", domain.Pending, low).Scan(&stats).Error
	return stats, err
}
