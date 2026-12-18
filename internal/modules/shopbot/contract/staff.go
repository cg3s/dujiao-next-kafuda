package contract

import (
	"context"
	"errors"
)

var (
	ErrDenied        = errors.New("staff permission denied")
	ErrTicketChanged = errors.New("ticket changed")
	ErrTaken         = errors.New("ticket already assigned")
)

type StaffIdentity struct {
	ID      uint
	Version uint64
	Name    string
}
type StaffTicket struct {
	ID, Version, AssigneeID                                                   uint
	Number, Business, Status, Customer, Product, OrderNumber, Amount, Preview string
	Overdue                                                                   bool
	CanClaim, CanReply, CanAssign, CanOrder, CanHistory, CanAttach            bool
}
type StaffQueue struct {
	Items                                             []StaffTicket
	Total                                             int64
	Pending, Processing, Mine, Overdue, ResolvedToday int64
	// True when the operator may view service statistics.
	CanStats bool
}
type StaffLine struct {
	Seq    uint
	Staff  bool
	Body   string
	Images []uint
}
type StaffHistory struct {
	Lines  []StaffLine
	Before uint // cursor for older messages, zero if none
}
type StaffOrder struct{ Number, Status, Amount, Product, Region string }
type StaffTemplate struct{ Title, Body string }
type StaffAction struct {
	TicketID, Version, AssigneeID uint
	Action, Body, RequestID       string
}

// Staff exposes only the operations available in a private support chat.
// Every call must recheck the operator and the underlying route policy.
type Staff interface {
	Identity(adminID uint) (StaffIdentity, error)
	Queue(actor StaffIdentity, queue string, page int) (StaffQueue, error)
	Ticket(ctx context.Context, actor StaffIdentity, ticketID uint) (StaffTicket, error)
	History(actor StaffIdentity, ticketID, before uint) (StaffHistory, error)
	Order(ctx context.Context, actor StaffIdentity, ticketID uint) (StaffOrder, error)
	Attachment(actor StaffIdentity, ticketID, imageID uint) ([]byte, string, error)
	Agents(actor StaffIdentity) ([]StaffIdentity, error)
	Templates(actor StaffIdentity) ([]StaffTemplate, error)
	Execute(actor StaffIdentity, action StaffAction) error
}
