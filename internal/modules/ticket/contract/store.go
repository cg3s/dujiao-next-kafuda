package contract

import (
	"errors"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/domain"
)

var (
	ErrConflict  = errors.New("ticket version conflict")
	ErrActive    = errors.New("active ticket already exists")
	ErrDuplicate = errors.New("ticket request already processed")
	ErrScope     = errors.New("invalid ticket scope")
)

// AdminID is set only by authenticated staff. Guests require a verified
// parent order, and members may optionally narrow their query to one order.
type Scope struct {
	Site                     string
	AdminID, UserID, OrderID uint
	OrderNos                 []string // nil = unrestricted, empty = deny all
}

type Filter struct {
	Business, ReferenceType, ReferenceNo string
	MemberID                             uint
	Scope
	Cutoffs
	FromDate, ToDate                                     string
	Status, Queue, Category, Priority, OrderNo, TicketNo string
	AssigneeID                                           uint
	From, To                                             *time.Time // [From,To) on created_at
	Page, PageSize                                       int
}

type Page struct {
	Items         []domain.Ticket
	Total, Unread int64
	Counts        map[string]int64
}

// Reads return (nil, nil) when no matching row exists. Operations on private
// child records require the caller to authorize the parent ticket first.
type Store interface {
	AttachmentStore
	OperationsStore
	WithinTransaction(func(Store) error) error
	List(Filter) (*Page, error)
	ByID(site string, id uint) (*domain.Ticket, error)
	ByNo(scope Scope, no string) (*domain.Ticket, error)
	FindActive(t *domain.Ticket) (*domain.Ticket, error)
	CreateTicket(t *domain.Ticket) error                                    // reserves active slot, returns ErrActive on duplicate
	UpdateTicket(t *domain.Ticket) error                                    // CAS on Version, increments in place, releases slot on close
	Messages(ticketID, beforeSeq uint, limit int) ([]domain.Message, error) // latest page in ascending order, beforeSeq=0 to start
	AddMessage(*domain.Message) error
	Notes(ticketID uint) ([]domain.Note, error)
	AddNote(*domain.Note) error
	Events(ticketID uint) ([]domain.Event, error)
	AddEvent(*domain.Event) error
	MarkRead(ticketID uint, role string, actorID, seq uint) error
	ReadSeq(ticketID uint, role string, actorID uint) (uint, error)
	CountRecentUserMessages(site string, orderID, userID uint, since time.Time) (int64, error)
	Request(key string) (*domain.Request, error)
	AddRequest(*domain.Request) error // ErrDuplicate aborts tx, re-read after rollback

	DueTickets(site string, now time.Time, limit int) ([]domain.Ticket, error)
	Unowned(site string, validIDs []uint, limit int) ([]domain.Ticket, error)
	Enqueue(*domain.Outbox) error                                              // set NextAttemptAt to schedule
	ClaimOutbox(now, leaseUntil time.Time, limit int) ([]domain.Outbox, error) // increments Attempts
	FinishOutbox(row *domain.Outbox) error                                     // guarded by Attempts and lease, set SentAt on success, NextAttemptAt for retry, both nil on exhaustion
	FailedCount(ticketID uint) (int64, error)
	RetryFailed(ticketID uint, now time.Time) error
}
