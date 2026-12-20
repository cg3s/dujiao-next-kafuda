package gormstore

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

var _ contract.Store = (*Store)(nil)

type Store struct {
	db   *gorm.DB
	inTx bool
}

// The development GORM logger normally interpolates values. Keep conversations
// and staff notes out of SQL traces in every environment.
type privateLogger struct{ logger.Interface }

var _ gorm.ParamsFilter = privateLogger{}

func (privateLogger) ParamsFilter(_ context.Context, sql string, _ ...interface{}) (string, []interface{}) {
	return sql, nil
}

func New(db *gorm.DB) *Store {
	if db != nil {
		db = db.Session(&gorm.Session{Logger: privateLogger{db.Logger}})
	}
	return &Store{db: db}
}

func (s *Store) WithinTransaction(fn func(contract.Store) error) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		return fn(&Store{db: tx, inTx: true})
	})
}

func (s *Store) CreateTicket(t *domain.Ticket) error {
	if !s.inTx {
		return s.WithinTransaction(func(tx contract.Store) error { return tx.CreateTicket(t) })
	}
	if t.UserID == 0 {
		no, err := lockGuestParent(s.db, t.OrderID, 0)
		if err != nil {
			return err
		}
		if no != t.OrderNo {
			return contract.ErrScope
		}
	}
	t.Version = 1
	if err := s.db.Create(t).Error; err != nil {
		return err
	}
	active := domain.Active{
		TicketID: t.ID, Site: t.Site, OrderID: t.OrderID,
		TargetType: t.TargetType, TargetID: t.TargetID, Category: t.Category,
	}
	res := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&active)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return contract.ErrActive
	}
	return nil
}

func (s *Store) UpdateTicket(t *domain.Ticket) error {
	if !s.inTx {
		return s.WithinTransaction(func(tx contract.Store) error { return tx.UpdateTicket(t) })
	}
	// Preserve immutable ownership and target fields. Explicitly include zero
	// values when clearing an assignment, deadline, or waiting timestamp.
	next := *t
	next.Version++
	res := s.db.Model(&domain.Ticket{}).
		Where("id = ? AND site = ? AND order_id = ? AND user_id = ? AND version = ? AND status <> ?",
			t.ID, t.Site, t.OrderID, t.UserID, t.Version, domain.StatusClosed).
		Select("Status", "Priority", "AssigneeID", "Version", "PublicVersion", "LastSeq",
			"LastStaffSeq", "LastUserSeq", "LastMessageAt", "WaitingSince", "FirstResponseAt",
			"ResolvedAt", "CloseDueAt", "ClosedAt", "CloseReason", "UpdatedAt").Updates(&next)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return contract.ErrConflict
	}
	if next.Status == domain.StatusClosed {
		if err := s.db.Where("ticket_id = ? AND site = ?", next.ID, next.Site).Delete(&domain.Active{}).Error; err != nil {
			return err
		}
	}
	*t = next
	return nil
}

func (s *Store) FindActive(t *domain.Ticket) (*domain.Ticket, error) {
	return one[domain.Ticket](s.db.Model(&domain.Ticket{}).
		Joins("JOIN support_ticket_active a ON a.ticket_id = support_tickets.id AND a.site = support_tickets.site").
		Where("a.site = ? AND a.order_id = ? AND a.target_type = ? AND a.target_id = ? AND a.category = ? AND support_tickets.user_id = ?",
			t.Site, t.OrderID, t.TargetType, t.TargetID, t.Category, t.UserID).
		Select("support_tickets.*"))
}

func one[T any](q *gorm.DB) (*T, error) {
	var row T
	err := q.Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) ByID(site string, id uint) (*domain.Ticket, error) {
	return one[domain.Ticket](s.db.Where("site = ? AND id = ?", site, id))
}

func (s *Store) Messages(ticketID, beforeSeq uint, limit int) ([]domain.Message, error) {
	q := s.db.Where("ticket_id = ?", ticketID)
	if beforeSeq > 0 {
		q = q.Where("seq < ?", beforeSeq)
	}
	var rows []domain.Message
	err := q.Order("seq DESC").Limit(bounded(limit)).Find(&rows).Error
	slices.Reverse(rows)
	return rows, err
}

func (s *Store) AddMessage(m *domain.Message) error {
	return s.db.Create(m).Error
}

func (s *Store) Notes(ticketID uint) ([]domain.Note, error) {
	var rows []domain.Note
	err := s.db.Where("ticket_id = ?", ticketID).Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) AddNote(n *domain.Note) error {
	return s.db.Create(n).Error
}

func (s *Store) Events(ticketID uint) ([]domain.Event, error) {
	var rows []domain.Event
	err := s.db.Where("ticket_id = ?", ticketID).Order("id ASC").Find(&rows).Error
	return rows, err
}

func (s *Store) AddEvent(e *domain.Event) error {
	return s.db.Create(e).Error
}

func (s *Store) MarkRead(ticketID uint, role string, actorID, seq uint) error {
	if role == domain.RoleUser && actorID == 0 {
		// A stale guest lookup must not recreate the cursor after a claim.
		if !s.inTx {
			return s.WithinTransaction(func(tx contract.Store) error { return tx.MarkRead(ticketID, role, actorID, seq) })
		}
		t, err := one[domain.Ticket](s.db.Select("id").Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("id = ? AND user_id = 0", ticketID))
		if err != nil {
			return err
		}
		if t == nil {
			return contract.ErrConflict
		}
	}
	r := domain.Read{TicketID: ticketID, Role: role, ActorID: actorID, Seq: seq}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "ticket_id"}, {Name: "role"}, {Name: "actor_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"seq"}),
		Where:     clause.Where{Exprs: []clause.Expression{gorm.Expr("support_ticket_reads.seq < excluded.seq")}},
	}).Create(&r).Error
}

func (s *Store) ReadSeq(ticketID uint, role string, actorID uint) (uint, error) {
	var r domain.Read
	err := s.db.Where("ticket_id = ? AND role = ? AND actor_id = ?", ticketID, role, actorID).Find(&r).Error
	return r.Seq, err
}

func (s *Store) CountRecentUserMessages(site string, orderID, userID uint, since time.Time) (int64, error) {
	var n int64
	q := s.db.Model(&domain.Message{}).
		Joins("JOIN support_tickets t ON t.id = support_ticket_messages.ticket_id").
		Where("t.site = ? AND t.order_id = ? AND support_ticket_messages.role = ? AND support_ticket_messages.created_at >= ?",
			site, orderID, domain.RoleUser, since.UTC())
	if orderID == 0 {
		q = q.Where("t.user_id = ?", userID)
	}
	err := q.Count(&n).Error
	return n, err
}

func (s *Store) Request(key string) (*domain.Request, error) {
	return one[domain.Request](s.db.Where("key = ?", key))
}

func (s *Store) AddRequest(r *domain.Request) error {
	res := s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(r)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return contract.ErrDuplicate
	}
	return nil
}
