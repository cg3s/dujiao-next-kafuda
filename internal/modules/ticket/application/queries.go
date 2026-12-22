package application

import (
	"context"
	"slices"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
)

type TicketView struct {
	Business      string     `json:"business"`
	ReferenceType string     `json:"reference_type"`
	ReferenceNo   string     `json:"reference_no"`
	TicketNo      string     `json:"ticket_no"`
	Related       string     `json:"related_ticket_no,omitempty"`
	OrderNo       string     `json:"order_no"`
	TargetType    string     `json:"target_type"`
	TargetID      uint       `json:"target_id"`
	Category      string     `json:"category"`
	Product       string     `json:"product"`
	Status        string     `json:"status"`
	Version       uint       `json:"version"`
	LastSeq       uint       `json:"last_seq"`
	Unread        bool       `json:"unread"`
	LastMessageAt time.Time  `json:"last_message_at"`
	CreatedAt     time.Time  `json:"created_at"`
	CloseDueAt    *time.Time `json:"close_due_at,omitempty"`
	ClosedAt      *time.Time `json:"closed_at,omitempty"`
	CloseReason   string     `json:"close_reason,omitempty"`
	*StaffFields
}
type StaffFields struct {
	DueAt           *time.Time `json:"due_at,omitempty"`
	Overdue         bool       `json:"overdue"`
	ID              uint       `json:"id"`
	OrderID         uint       `json:"order_id"`
	UserID          uint       `json:"user_id"`
	Priority        string     `json:"priority"`
	AssigneeID      uint       `json:"assignee_id"`
	WaitingSince    *time.Time `json:"waiting_since,omitempty"`
	FirstResponseAt *time.Time `json:"first_response_at,omitempty"`
}

func view(t domain.Ticket, staff bool) TicketView {
	v := TicketView{
		Business: t.Business, ReferenceNo: t.ReferenceNo,
		TicketNo: t.TicketNo, Related: t.RelatedTicketNo, OrderNo: t.OrderNo,
		TargetType: t.TargetType, TargetID: t.TargetID, Category: t.Category, Product: t.Product,
		Status: t.Status, Version: t.PublicVersion, LastSeq: t.LastSeq, Unread: t.LastStaffSeq > t.ReadSeq,
		LastMessageAt: t.LastMessageAt, CreatedAt: t.CreatedAt, CloseDueAt: t.CloseDueAt,
		ClosedAt: t.ClosedAt, CloseReason: t.CloseReason,
	}
	if t.ReferenceNo != "" {
		v.ReferenceType = t.TargetType
	}
	if t.Business != "order" {
		v.TargetID = 0
	}
	if staff {
		v.StaffFields = &StaffFields{ID: t.ID, OrderID: t.OrderID, UserID: t.UserID, Priority: t.Priority, AssigneeID: t.AssigneeID, WaitingSince: t.WaitingSince, FirstResponseAt: t.FirstResponseAt}
		v.Version = t.Version
		v.Unread = t.LastUserSeq > t.ReadSeq
	}
	return v
}

type TargetView struct {
	Kind    string `json:"target_type"`
	ID      uint   `json:"target_id"`
	Name    string `json:"product"`
	OrderNo string `json:"order_no"`
	Direct  bool   `json:"direct"`
}

type ConversationOptions struct {
	Hours              HoursView    `json:"hours"`
	AttachmentsEnabled bool         `json:"attachments_enabled"`
	QuickReplies       []QuickReply `json:"quick_replies,omitempty"`
}

func (x access) options(cal calendar, now time.Time) ConversationOptions {
	v := ConversationOptions{Hours: cal.view(now), AttachmentsEnabled: x.cfg.AttachmentsEnabled}
	if x.actor.AdminID != 0 {
		v.QuickReplies = x.cfg.QuickReplies
	}
	return v
}

type ListResult struct {
	ConversationOptions
	Businesses Businesses       `json:"businesses"`
	Targets    []TargetView     `json:"targets,omitempty"`
	Items      []TicketView     `json:"items"`
	Total      int64            `json:"total"`
	Unread     int64            `json:"unread_count"`
	CanCreate  bool             `json:"can_create"`
	Categories []string         `json:"categories"`
	Counts     map[string]int64 `json:"counts,omitempty"`
	Agents     []Agent          `json:"agents,omitempty"`
	AdminID    uint             `json:"admin_id,omitempty"`
	Mode       string           `json:"mode"`
}

func (s *Service) List(a Actor, f contract.Filter) (ListResult, error) {
	var out ListResult
	x, err := s.authorize(a)
	if err != nil {
		return out, err
	}
	f.Scope = x.scope
	if f.Business != "" && f.Business != "order" && !slices.Contains(serviceChannels, f.Business) {
		return out, ErrInvalid
	}
	if f.ReferenceNo != "" && !orderPattern.MatchString(f.ReferenceNo) {
		return out, ErrInvalid
	}
	if f.ReferenceType != "" && (referenceChannel(f.ReferenceType) == "" || f.Business != "" && referenceChannel(f.ReferenceType) != f.Business) {
		return out, ErrInvalid
	}
	now := s.now()
	cal, err := x.cfg.Hours.calendar()
	if err != nil {
		return out, err
	}
	if a.AdminID == 0 {
		f = contract.Filter{Scope: x.scope, Status: f.Status, Page: f.Page, PageSize: f.PageSize, Business: f.Business, ReferenceNo: f.ReferenceNo, ReferenceType: f.ReferenceType}
	} else {
		f.Cutoffs = cal.cutoffs(x.cfg, now)
		f.From, f.To, err = cal.dateBounds(f.FromDate, f.ToDate)
		if err != nil {
			return out, err
		}
	}
	if f.Page < 1 || f.Page > 1000000 || f.PageSize < 1 || f.PageSize > 100 {
		return out, ErrInvalid
	}
	p, err := s.Store.List(f)
	if err != nil {
		return out, err
	}
	out = ListResult{Total: p.Total, Unread: p.Unread, Items: make([]TicketView, 0, len(p.Items)), Categories: []string{}, Mode: x.cfg.Mode}
	out.ConversationOptions = x.options(cal, now)
	out.Counts = p.Counts
	out.Businesses = x.memberIntake()
	for _, t := range p.Items {
		item := view(t, a.AdminID != 0)
		cal.decorate(&item, x.cfg, now)
		out.Items = append(out.Items, item)
	}
	if a.AdminID != 0 {
		out.AdminID = a.AdminID
		out.Agents, err = s.Agents()
	} else if x.order != nil {
		out.Categories = x.available(x.order.target("order", 0))
		out.CanCreate = len(out.Categories) > 0
		for _, target := range x.order.Targets {
			out.Targets = append(out.Targets, TargetView{Kind: target.Kind, ID: target.ID, Name: target.Name, OrderNo: target.OrderNo, Direct: target.Direct != ""})
		}
	} else {
		out.CanCreate = out.Businesses.hasServices()
		if f.Business != "" {
			out.CanCreate = out.Businesses.enabled(f.Business)
		}
	}
	return out, err
}

// PreviewOrder builds the read-only buyer ticket list and entry options for an already authorized order.
func (s *Service) PreviewOrder(order *Order, userID uint) (ListResult, error) {
	var out ListResult
	cfg, err := s.Config()
	if err != nil {
		return out, err
	}
	if cfg.Mode == "off" || order == nil || order.ID == 0 {
		return out, ErrUnavailable
	}
	if cfg.Gray && !slices.Contains(cfg.UserIDs, userID) && !slices.Contains(cfg.OrderNos, order.No) {
		return out, ErrMissing
	}
	x := access{
		actor: Actor{UserID: userID, OrderNo: order.No},
		cfg:   cfg,
		scope: contract.Scope{Site: site, UserID: userID, OrderID: order.ID},
		order: order,
	}
	now := s.now()
	cal, err := cfg.Hours.calendar()
	if err != nil {
		return out, err
	}
	p, err := s.Store.List(contract.Filter{Scope: x.scope, Page: 1, PageSize: 10})
	if err != nil {
		return out, err
	}
	out = ListResult{Total: p.Total, Unread: p.Unread, Items: make([]TicketView, 0, len(p.Items)), Categories: []string{}, Mode: cfg.Mode}
	out.ConversationOptions = x.options(cal, now)
	out.Counts = p.Counts
	for _, t := range p.Items {
		item := view(t, false)
		cal.decorate(&item, cfg, now)
		out.Items = append(out.Items, item)
	}
	out.Categories = x.available(order.target("order", 0))
	out.CanCreate = len(out.Categories) > 0
	for _, target := range order.Targets {
		out.Targets = append(out.Targets, TargetView{Kind: target.Kind, ID: target.ID, Name: target.Name, OrderNo: target.OrderNo, Direct: target.Direct != ""})
	}
	return out, nil
}

type Ref struct {
	ID uint
	No string
}

func (x access) lookup(db contract.Store, ref Ref) (*domain.Ticket, error) {
	var t *domain.Ticket
	var err error
	if x.actor.AdminID != 0 {
		if ref.ID == 0 {
			return nil, ErrMissing
		}
		t, err = db.ByID(site, ref.ID)
	} else {
		if ref.No == "" || len(ref.No) > 64 {
			return nil, ErrMissing
		}
		t, err = db.ByNo(x.scope, ref.No)
	}
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, ErrMissing
	}
	return t, nil
}

type MessageView struct {
	Attachments []domain.AttachmentInfo `json:"attachments,omitempty"`
	Seq         uint                    `json:"seq"`
	Body        string                  `json:"body"`
	Role        string                  `json:"role"`
	ActorID     uint                    `json:"actor_id,omitempty"`
	CreatedAt   time.Time               `json:"created_at"`
}
type History struct {
	Messages []MessageView `json:"messages"`
	More     bool          `json:"has_more"`
}
type Detail struct {
	ConversationOptions
	Source *contract.Source `json:"source,omitempty"`
	History
	Ticket TicketView `json:"ticket"`
	Order  *Order     `json:"order,omitempty"`
	Mode   string     `json:"mode"`
	*StaffDetail
}
type StaffDetail struct {
	EmailEnabled bool           `json:"email_enabled"`
	Notes        []domain.Note  `json:"notes"`
	Events       []domain.Event `json:"events"`
	Failed       int64          `json:"failed_notifications"`
}

func (s *Service) history(x access, t *domain.Ticket, before uint) (History, error) {
	if before == 0 || before > t.LastSeq {
		before = t.LastSeq + 1
	}
	rows, err := s.Store.Messages(t.ID, before, 51)
	out := History{More: len(rows) > 50, Messages: []MessageView{}}
	if err != nil || len(rows) == 0 {
		return out, err
	}
	if out.More {
		rows = rows[1:]
	}
	var images map[uint][]domain.AttachmentInfo
	if !imagesExpired(t, x.cfg, s.now()) {
		images, err = s.Store.MessageImages(t.ID, rows[0].Seq, rows[len(rows)-1].Seq)
		if err != nil {
			return out, err
		}
	}
	for _, r := range rows {
		m := MessageView{Seq: r.Seq, Role: r.Role, Body: r.Body, CreatedAt: r.CreatedAt, Attachments: images[r.Seq]}
		if x.actor.AdminID != 0 {
			m.ActorID = r.ActorID
		}
		out.Messages = append(out.Messages, m)
	}
	return out, err
}

func (s *Service) Messages(a Actor, ref Ref, before uint) (History, error) {
	x, err := s.authorize(a)
	if err != nil {
		return History{}, err
	}
	t, err := x.lookup(s.Store, ref)
	if err != nil {
		return History{}, err
	}
	return s.history(x, t, before)
}

func (s *Service) Detail(ctx context.Context, a Actor, ref Ref) (Detail, error) {
	var out Detail
	x, err := s.authorize(a)
	if err != nil {
		return out, err
	}
	t, err := x.lookup(s.Store, ref)
	if err != nil {
		return out, err
	}
	role, id := a.identity()
	t.ReadSeq, err = s.Store.ReadSeq(t.ID, role, id)
	if err != nil {
		return out, err
	}
	out.Ticket = view(*t, a.AdminID != 0)
	now := s.now()
	cal, err := x.cfg.Hours.calendar()
	if err != nil {
		return out, err
	}
	out.ConversationOptions = x.options(cal, now)
	cal.decorate(&out.Ticket, x.cfg, now)
	out.Mode = x.cfg.Mode
	out.History, err = s.history(x, t, 0)
	if err != nil {
		return out, err
	}
	if a.AdminID != 0 {
		out.StaffDetail = &StaffDetail{EmailEnabled: x.cfg.EmailEnabled}
		if out.Notes, err = s.Store.Notes(t.ID); err != nil {
			return out, err
		}
		if len(out.Notes) > 0 && !imagesExpired(t, x.cfg, s.now()) {
			images, e := s.Store.NoteImages(t.ID)
			if e != nil {
				return out, e
			}
			for i := range out.Notes {
				note := &out.Notes[i]
				note.Attachments = images[note.ID]
			}
		}
		if out.Events, err = s.Store.Events(t.ID); err != nil {
			return out, err
		}
		if out.Failed, err = s.Store.FailedCount(t.ID); err != nil {
			return out, err
		}
	}
	if t.Business != "order" {
		out.Source = s.linkedSource(a, t)
		return out, nil
	}
	if x.order == nil {
		a.OrderNo = t.OrderNo
		x.order, err = s.Order(a)
		if err != nil {
			return out, err
		}
	}
	if x.order != nil && x.order.ID == t.OrderID {
		out.Order = x.order
		if target := x.order.target(t.TargetType, t.TargetID); target != nil && target.Direct != "" {
			out.Order.Region = target.Region
			if s.Progress != nil {
				out.Order.DirectStatus = s.Progress(ctx, *target)
			}
		}
	}
	return out, nil
}

func (s *Service) MarkRead(a Actor, ref Ref, seq uint) error {
	x, err := s.authorize(a)
	if err != nil {
		return err
	}
	t, err := x.lookup(s.Store, ref)
	if err != nil {
		return err
	}
	if seq == 0 || seq > t.LastSeq {
		return ErrInvalid
	}
	role, id := a.identity()
	return s.Store.MarkRead(t.ID, role, id, seq)
}
