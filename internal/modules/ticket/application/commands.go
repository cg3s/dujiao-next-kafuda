package application

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
)

type Command struct {
	RequestID     string `json:"request_id"`
	Version       uint   `json:"version"`
	TargetType    string `json:"target_type"`
	TargetID      uint   `json:"target_id"`
	Category      string `json:"category"`
	Related       string `json:"related_ticket_no"`
	Body          string `json:"body"`
	Reason        string `json:"reason"`
	Action        string `json:"action"`
	Priority      string `json:"priority"`
	AssigneeID    uint   `json:"assignee_id"`
	Business      string `json:"business,omitempty"`
	ReferenceType string `json:"reference_type,omitempty"`
	ReferenceNo   string `json:"reference_no,omitempty"`
	// A missing choice keeps the link-only notification used by older clients.
	EmailReply *bool `json:"email_reply,omitempty"`
	images     []domain.Attachment
}
type Result struct {
	TicketNo  string `json:"ticket_no"`
	Duplicate bool   `json:"duplicate"`
}

func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func (x access) replay(db contract.Store, r domain.Request) (*Result, error) {
	prior, err := db.Request(r.Key)
	if err != nil || prior == nil {
		return nil, err
	}
	if prior.Hash != r.Hash {
		return nil, contract.ErrConflict
	}
	t, err := db.ByID(site, prior.TicketID)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrMissing
	}
	if x.actor.AdminID == 0 {
		if t.UserID != x.actor.UserID || (x.order != nil && t.OrderID != x.order.ID) {
			return nil, ErrMissing
		}
		if x.scope.OrderNos != nil && !slices.Contains(x.scope.OrderNos, t.OrderNo) {
			return nil, ErrMissing
		}
	}
	return &Result{TicketNo: t.TicketNo}, nil
}

func (s *Service) Execute(a Actor, ref Ref, op string, c Command) (Result, error) {
	x, err := s.authorize(a)
	if err != nil {
		return Result{}, err
	}
	return s.execute(x, ref, op, c, nil)
}

func (s *Service) execute(x access, ref Ref, op string, c Command, raw [][]byte) (Result, error) {
	var out Result
	var err error
	a := x.actor
	if x.cfg.Mode == "off" {
		return out, ErrUnavailable
	}
	if !keyPattern.MatchString(c.RequestID) {
		return out, ErrInvalid
	}
	c.Body = strings.TrimSpace(c.Body)
	c.Reason = strings.TrimSpace(c.Reason)
	c.ReferenceNo = strings.TrimSpace(c.ReferenceNo)
	now := s.now()
	role, id := a.identity()
	req := domain.Request{Key: digest([]any{site, role, id, x.scope.OrderID, ref, op, c.RequestID}), Hash: commandHash(c, raw), CreatedAt: now}
	if prior, e := x.replay(s.Store, req); e != nil {
		return out, e
	} else if prior != nil {
		return *prior, nil
	}
	if op == "create" {
		// Verify the business record before taking SQLite's writer.
		x.subject, err = s.resolveSubject(x, c)
		if err != nil {
			return out, err
		}
	}

	// Image decoding can be expensive. Complete it outside SQLite's write
	// transaction and skip it entirely for an idempotent retry.
	if len(raw) != 0 {
		c.images, err = prepareImages(raw)
		if err != nil {
			return out, err
		}
	}

	var agents []Agent
	// Read additional destinations before the write transaction. They share
	// the ticket outbox but do not enable notification-center recipients.
	if a.AdminID == 0 && (op == "create" || op == "messages") && s.StaffEvents != nil {
		x.staffEvents = s.StaffEvents()
	}
	if op == "assign" || op == "messages" && a.AdminID == 0 {
		agents, err = s.Agents()
		if err != nil {
			return out, err
		}
	}
	var t *domain.Ticket
	err = s.Store.WithinTransaction(func(tx contract.Store) error {
		var e error
		if op == "create" {
			t, e = x.create(tx, c, now)
		} else {
			t, e = x.lookup(tx, ref)
			if e == nil {
				e = x.change(tx, t, c, op, agents, now)
			}
		}
		if e != nil {
			return e
		}
		if len(c.images) > 0 && op != "notes" {
			if e = tx.AddAttachments(t.ID, t.LastSeq, 0, c.images); e != nil {
				return e
			}
		}
		req.TicketID = t.ID
		return tx.AddRequest(&req)
	})
	if err != nil {
		// Concurrent requests may have won the active slot or version check.
		// Resolve their idempotency record only after the failed transaction ends.
		if prior, e := x.replay(s.Store, req); e != nil {
			return out, e
		} else if prior != nil {
			return *prior, nil
		}
		if errors.Is(err, contract.ErrActive) && t != nil {
			existing, e := s.Store.FindActive(t)
			if e != nil {
				return out, e
			}
			if existing != nil && existing.UserID == a.UserID {
				return Result{TicketNo: existing.TicketNo, Duplicate: true}, nil
			}
		}
		return out, err
	}
	return Result{TicketNo: t.TicketNo}, nil
}

func (x access) create(tx contract.Store, c Command, now time.Time) (*domain.Ticket, error) {
	if x.actor.AdminID != 0 || x.subject == nil {
		return nil, ErrMissing
	}
	target := x.subject.target
	var orderNo string
	if x.order != nil {
		orderNo = x.order.No
	}
	if err := validateText(c.Body, 5, 2000); err != nil {
		return nil, err
	}
	if c.Related != "" {
		prior, err := x.lookup(tx, Ref{No: c.Related})
		if err != nil {
			return nil, err
		}
		if prior.Status != domain.StatusClosed || prior.OrderID != x.scope.OrderID || prior.Business != x.subject.business {
			return nil, ErrInvalid
		}
		if x.order == nil && (prior.TargetType != target.Kind || prior.TargetID != target.ID || prior.ReferenceNo != x.subject.reference) {
			return nil, ErrInvalid
		}
	}
	var random [12]byte
	if _, err := rand.Read(random[:]); err != nil {
		return nil, err
	}
	t := &domain.Ticket{
		Site: site, TicketNo: "TK" + strings.ToUpper(hex.EncodeToString(random[:])), RelatedTicketNo: c.Related,
		Business: x.subject.business, ReferenceNo: x.subject.reference,
		OrderID: x.scope.OrderID, OrderNo: orderNo, UserID: x.actor.UserID,
		TargetType: target.Kind, TargetID: target.ID, Category: c.Category, Product: target.Name,
		Status: domain.StatusPending, Priority: "normal", PublicVersion: 1, WaitingSince: &now,
		LastSeq: 1, LastUserSeq: 1, LastMessageAt: now, CreatedAt: now,
	}
	if err := tx.CreateTicket(t); err != nil {
		return t, err
	}
	if err := x.message(tx, t, c.Body, nil, now); err != nil {
		return t, err
	}
	return t, tx.AddEvent(&domain.Event{TicketID: t.ID, Role: domain.RoleUser, ActorID: t.UserID, Action: "create", To: t.Status, CreatedAt: now})
}

func (x access) message(tx contract.Store, t *domain.Ticket, body string, emailReply *bool, now time.Time) error {
	role, id := x.actor.identity()
	if role == domain.RoleUser {
		n, err := tx.CountRecentUserMessages(site, t.OrderID, t.UserID, now.Add(-time.Minute))
		if err != nil {
			return err
		}
		if n >= 10 {
			return ErrLimited
		}
	}
	msg := domain.Message{TicketID: t.ID, Role: role, ActorID: id, Body: body, Seq: t.LastSeq, CreatedAt: now}
	if err := tx.AddMessage(&msg); err != nil {
		return err
	}
	if role == domain.RoleStaff && x.cfg.EmailEnabled && (emailReply == nil || *emailReply) {
		return tx.Enqueue(&domain.Outbox{
			TicketID: t.ID, Seq: t.LastSeq, Status: t.Status, Channel: "email",
			IncludeReply: emailReply != nil && *emailReply, NextAttemptAt: &now, CreatedAt: now,
		})
	}
	if role == domain.RoleUser {
		kind := "reply"
		if t.LastSeq == 1 {
			kind = "created"
		}
		if routes := alertRoutes(kind, x.cfg.OpsEvents, x.staffEvents); routes != 0 {
			return tx.QueueAlert(&domain.OperatorAlert{Routes: routes, TicketID: t.ID, Seq: t.LastSeq, Kind: kind, NextAttemptAt: &now, CreatedAt: now})
		}
	}
	return nil
}

func hasAgent(agents []Agent, id uint) bool {
	return id != 0 && slices.ContainsFunc(agents, func(a Agent) bool { return a.ID == id })
}
func closeTicket(t *domain.Ticket, reason string, now time.Time) {
	t.Status = domain.StatusClosed
	t.ClosedAt = &now
	t.WaitingSince = nil
	t.CloseDueAt = nil
	t.CloseReason = reason
}

func (x access) change(tx contract.Store, t *domain.Ticket, c Command, op string, agents []Agent, now time.Time) error {
	role, id := x.actor.identity()
	staff := role == domain.RoleStaff
	if staff && c.Version != t.Version || !staff && c.Version != t.PublicVersion {
		return contract.ErrConflict
	}
	if t.Status == domain.StatusClosed {
		return ErrClosed
	}
	if !staff && op != "messages" && op != "close" {
		return ErrInvalid
	}
	previousStatus := t.Status
	event := domain.Event{TicketID: t.ID, Role: role, ActorID: id, Action: op, From: t.Status, CreatedAt: now}
	var msg string
	var emailReply *bool
	if staff && (op == "messages" || op == "close" || op == "claim") {
		if t.AssigneeID != 0 && (t.AssigneeID != id || op == "claim") {
			return ErrOwner
		}
		t.AssigneeID = id
	}
	if staff && (op == "assign" || op == "priority" || op == "close") {
		if err := validateText(c.Reason, 1, 300); err != nil {
			return err
		}
		event.Reason = c.Reason
	}
	switch op {
	case "claim":
		if t.Status != domain.StatusPending {
			return ErrInvalid
		}
		t.Status = domain.StatusProcessing
	case "assign":
		if !hasAgent(agents, c.AssigneeID) || t.AssigneeID == c.AssigneeID {
			return ErrInvalid
		}
		event.From = strconv.Itoa(int(t.AssigneeID))
		event.To = strconv.Itoa(int(c.AssigneeID))
		t.AssigneeID = c.AssigneeID
		if t.Status == domain.StatusPending {
			t.Status = domain.StatusProcessing
		}
	case "priority":
		if c.Priority != "urgent" && c.Priority != "normal" || c.Priority == t.Priority {
			return ErrInvalid
		}
		event.From, event.To = t.Priority, c.Priority
		t.Priority = c.Priority
	case "notes":
		if err := validateText(c.Body, 1, 2000); err != nil {
			return err
		}
		note := &domain.Note{TicketID: t.ID, ActorID: id, Body: c.Body, CreatedAt: now}
		if err := tx.AddNote(note); err != nil {
			return err
		}
		if len(c.images) > 0 {
			if err := tx.AddAttachments(t.ID, 0, note.ID, c.images); err != nil {
				return err
			}
		}
		event.Action = "note"
	case "close":
		reason := "withdrawn"
		if staff {
			msg = c.Reason
			reason = "staff"
		} else if t.Status == domain.StatusResolved {
			reason = "confirmed"
		}
		closeTicket(t, reason, now)
	case "messages":
		if err := validateText(c.Body, 1, 2000); err != nil {
			return err
		}
		msg = c.Body
		t.ResolvedAt = nil
		t.CloseDueAt = nil
		if staff {
			emailReply = c.EmailReply
			switch c.Action {
			case domain.StatusProcessing, domain.StatusWaitingCustomer:
			case domain.StatusResolved:
				t.ResolvedAt = &now
				if x.cfg.AutoCloseHours > 0 {
					due := now.Add(time.Duration(x.cfg.AutoCloseHours) * time.Hour)
					t.CloseDueAt = &due
				}
			default:
				return ErrInvalid
			}
			event.Action = c.Action
			t.Status = c.Action
			t.WaitingSince = nil
		} else {
			event.Action = "reply"
			if t.Status == domain.StatusResolved {
				event.Action = "reopen"
			}
			if !hasAgent(agents, t.AssigneeID) {
				t.AssigneeID = 0
				t.Status = domain.StatusPending
			} else {
				t.Status = domain.StatusProcessing
			}
			if t.WaitingSince == nil {
				t.WaitingSince = &now
			}
		}
	default:
		return ErrInvalid
	}
	if event.To == "" {
		event.To = t.Status
	}
	if msg != "" {
		t.LastSeq++
		t.LastMessageAt = now
		if staff {
			t.LastStaffSeq = t.LastSeq
			if t.FirstResponseAt == nil {
				t.FirstResponseAt = &now
			}
		} else {
			t.LastUserSeq = t.LastSeq
		}
	}
	if msg != "" || previousStatus != t.Status {
		t.PublicVersion++
	}
	if err := tx.UpdateTicket(t); err != nil {
		return err
	}
	if msg != "" {
		if err := x.message(tx, t, msg, emailReply, now); err != nil {
			return err
		}
	}
	return tx.AddEvent(&event)
}

func (s *Service) Retry(a Actor, ref Ref) error {
	if a.AdminID == 0 {
		return ErrInvalid
	}
	x, err := s.authorize(a)
	if err != nil {
		return err
	}
	if x.cfg.Mode == "off" || (!x.cfg.EmailEnabled && len(x.cfg.OpsEvents) == 0 && (s.StaffEvents == nil || len(s.StaffEvents()) == 0)) {
		return ErrUnavailable
	}
	t, err := x.lookup(s.Store, ref)
	if err != nil {
		return err
	}
	now := s.now()
	return s.Store.WithinTransaction(func(tx contract.Store) error {
		if err := tx.RetryFailed(t.ID, now); err != nil {
			return err
		}
		return tx.AddEvent(&domain.Event{TicketID: t.ID, Role: domain.RoleStaff, ActorID: a.AdminID, Action: "retry", CreatedAt: now})
	})
}
