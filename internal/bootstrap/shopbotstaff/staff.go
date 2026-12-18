// Package shopbotstaff projects the existing main-store support service into
// Telegram. The bot has no independent privileges or payment operations.
package shopbotstaff

import (
	"errors"
	"strings"

	"github.com/dujiao-next/internal/authz"
	admin "github.com/dujiao-next/internal/modules/identity/admin/contract"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	ticket "github.com/dujiao-next/internal/modules/ticket/application"
	ticketstore "github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
)

type Dependencies struct {
	Admins  admin.Store
	Authz   *authz.Service
	Tickets *ticket.Service
}

type staff struct{ Dependencies }

func New(d Dependencies) contract.Staff { return &staff{d} }

const (
	listPath    = "/admin/tickets"
	ticketPath  = listPath + "/:id"
	messagePath = ticketPath + "/messages"
	claimPath   = ticketPath + "/claim"
	assignPath  = ticketPath + "/assign"
	imagePath   = ticketPath + "/attachments/:attachment_id"
	orderPath   = "/admin/orders/:id"
	statsPath   = "/admin/ticket-statistics"
)

type operator struct {
	contract.StaffIdentity
	super bool
	authz *authz.Service
}

func (op operator) allows(path, method string) bool {
	if op.super {
		return true
	}
	ok, err := op.authz.EnforceAdmin(op.ID, path, method)
	return err == nil && ok
}

// Resolve from the live store for each command, callback and alert. A stale
// binding must not survive password resets or an administrator losing access.
func (s *staff) operator(id uint) (operator, error) {
	if id == 0 || s.Admins == nil {
		return operator{}, contract.ErrDenied
	}
	a, err := s.Admins.GetByID(id)
	if err != nil {
		return operator{}, contract.ErrUnavailable
	}
	if a == nil || a.ID != id || a.DeletedAt != nil {
		return operator{}, contract.ErrDenied
	}
	if !a.IsSuper {
		for _, path := range []string{listPath, ticketPath} {
			ok, err := s.Authz.EnforceAdmin(id, path, "GET")
			if err != nil {
				return operator{}, contract.ErrUnavailable
			}
			if !ok {
				return operator{}, contract.ErrDenied
			}
		}
	}
	return operator{StaffIdentity: contract.StaffIdentity{ID: id, Version: a.TokenVersion, Name: a.Username}, super: a.IsSuper, authz: s.Authz}, nil
}

func (s *staff) Identity(id uint) (contract.StaffIdentity, error) {
	op, err := s.operator(id)
	return op.StaffIdentity, err
}

func (s *staff) check(actor contract.StaffIdentity) (operator, error) {
	op, err := s.operator(actor.ID)
	if err != nil {
		return operator{}, err
	}
	if op.Version != actor.Version {
		return operator{}, contract.ErrDenied
	}
	if s.Tickets == nil {
		return operator{}, contract.ErrUnavailable
	}
	return op, nil
}

func (s *staff) Agents(actor contract.StaffIdentity) ([]contract.StaffIdentity, error) {
	op, err := s.check(actor)
	if err != nil {
		return nil, err
	}
	if !op.allows(assignPath, "POST") {
		return nil, contract.ErrDenied
	}
	if cfg, err := s.Tickets.Config(); err != nil || cfg.Mode == "off" {
		return nil, contract.ErrUnavailable
	}
	agents, err := s.Tickets.Agents()
	if err != nil {
		return nil, contract.ErrUnavailable
	}
	out := make([]contract.StaffIdentity, 0, len(agents))
	for _, agent := range agents {
		if agent.ID == actor.ID {
			continue
		}
		candidate, err := s.operator(agent.ID)
		if errors.Is(err, contract.ErrDenied) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if candidate.allows(messagePath, "POST") {
			out = append(out, candidate.StaffIdentity)
		}
	}
	return out, nil
}

func (s *staff) Templates(actor contract.StaffIdentity) ([]contract.StaffTemplate, error) {
	op, err := s.check(actor)
	if err != nil {
		return nil, err
	}
	if !op.allows(messagePath, "POST") {
		return nil, contract.ErrDenied
	}
	cfg, err := s.Tickets.Config()
	if err != nil || cfg.Mode == "off" {
		return nil, contract.ErrUnavailable
	}
	out := make([]contract.StaffTemplate, 0, len(cfg.QuickReplies))
	for _, r := range cfg.QuickReplies {
		if secret.MatchString(r.Title) || secret.MatchString(r.Body) {
			continue
		}
		out = append(out, contract.StaffTemplate{Title: r.Title, Body: r.Body})
	}
	return out, nil
}

// Keep writes in the same transactional commands as the admin dashboard,
// including ownership, optimistic version checks and request deduplication.
func (s *staff) Execute(actor contract.StaffIdentity, a contract.StaffAction) error {
	op, err := s.check(actor)
	if err != nil {
		return err
	}
	if a.TicketID == 0 || a.Version == 0 || strings.TrimSpace(a.RequestID) == "" {
		return contract.ErrInvalidInput
	}
	cmd := ticket.Command{RequestID: a.RequestID, Version: a.Version}
	operation := a.Action
	switch a.Action {
	case "claim":
		if !op.allows(claimPath, "POST") {
			return contract.ErrDenied
		}
	case "assign":
		if !op.allows(assignPath, "POST") {
			return contract.ErrDenied
		}
		if a.AssigneeID == 0 || a.AssigneeID == actor.ID {
			return contract.ErrInvalidInput
		}
		candidate, err := s.operator(a.AssigneeID)
		if err != nil {
			return err
		}
		if !candidate.allows(messagePath, "POST") {
			return contract.ErrDenied
		}
		cmd.AssigneeID, cmd.Reason = a.AssigneeID, a.Body
	case domain.StatusProcessing, domain.StatusWaitingCustomer, domain.StatusResolved:
		if !op.allows(messagePath, "POST") {
			return contract.ErrDenied
		}
		operation = "messages"
		cmd.Action, cmd.Body = a.Action, a.Body
	default:
		return contract.ErrInvalidInput
	}
	if secret.MatchString(a.Body) {
		return contract.ErrSensitive
	}
	_, err = s.Tickets.Execute(ticket.Actor{AdminID: actor.ID}, ticket.Ref{ID: a.TicketID}, operation, cmd)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ticket.ErrOwner):
		return contract.ErrTaken
	case errors.Is(err, ticketstore.ErrConflict), errors.Is(err, ticket.ErrClosed), errors.Is(err, ticket.ErrMissing):
		return contract.ErrTicketChanged
	case errors.Is(err, ticket.ErrSensitive):
		return contract.ErrSensitive
	case errors.Is(err, ticket.ErrInvalid):
		return contract.ErrInvalidInput
	case errors.Is(err, ticket.ErrLimited):
		return contract.ErrLimited
	default:
		return contract.ErrUnavailable
	}
}
