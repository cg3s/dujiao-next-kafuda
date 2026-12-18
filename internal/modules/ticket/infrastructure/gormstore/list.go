package gormstore

import (
	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
	"gorm.io/gorm"
)

func bounded(n int) int {
	if n < 1 {
		return 20
	}
	return min(n, 100)
}

// A guest cursor belongs to the ticket's single verified order, so actor_id
// zero is safe only in combination with the explicit order restriction.
func (s *Store) scoped(scope contract.Scope) (*gorm.DB, error) {
	if scope.Site == "" || (scope.AdminID == 0 && scope.UserID == 0 && scope.OrderID == 0) {
		return nil, contract.ErrScope
	}
	q := s.db.Model(&domain.Ticket{}).Where("site = ?", scope.Site)
	role, actorID := domain.RoleUser, scope.UserID
	if scope.AdminID > 0 {
		role, actorID = domain.RoleStaff, scope.AdminID
	} else {
		q = q.Where("user_id = ?", scope.UserID)
	}
	if scope.OrderID > 0 {
		q = q.Where("order_id = ?", scope.OrderID)
	}
	if scope.OrderNos != nil {
		q = q.Where("order_no IN ?", scope.OrderNos)
	}
	return q.Joins("LEFT JOIN support_ticket_reads r ON r.ticket_id = support_tickets.id AND r.role = ? AND r.actor_id = ?", role, actorID), nil
}

const ticketWithCursor = "support_tickets.*, COALESCE(r.seq, 0) AS read_seq"

func (s *Store) ByNo(scope contract.Scope, no string) (*domain.Ticket, error) {
	q, err := s.scoped(scope)
	if err != nil {
		return nil, err
	}
	return one[domain.Ticket](q.Where("ticket_no = ?", no).Select(ticketWithCursor))
}

func filterStatus(q *gorm.DB, status string) *gorm.DB {
	switch status {
	case "active":
		q = q.Where("status IN ?", []string{domain.StatusPending, domain.StatusProcessing})
	case "", "all":
	default:
		q = q.Where("status = ?", status)
	}
	return q
}

func filterList(q *gorm.DB, f contract.Filter) *gorm.DB {
	if f.Business != "" {
		q = q.Where("business = ?", f.Business)
	}
	if f.ReferenceType != "" {
		q = q.Where("target_type = ?", f.ReferenceType)
	}
	if f.ReferenceNo != "" {
		q = q.Where("reference_no = ?", f.ReferenceNo)
	}
	if f.Category != "" {
		q = q.Where("category = ?", f.Category)
	}
	if f.OrderNo != "" {
		q = q.Where("order_no = ?", f.OrderNo)
	}
	if f.TicketNo != "" {
		q = q.Where("ticket_no = ?", f.TicketNo)
	}
	if f.From != nil {
		q = q.Where("created_at >= ?", f.From.UTC())
	}
	if f.To != nil {
		q = q.Where("created_at < ?", f.To.UTC())
	}
	if f.AdminID > 0 {
		q = filterStatus(q, f.Status)
		if f.MemberID != 0 {
			q = q.Where("user_id = ?", f.MemberID)
		}
		if f.Priority != "" {
			q = q.Where("priority = ?", f.Priority)
		}
		if f.AssigneeID != 0 {
			q = q.Where("assignee_id = ?", f.AssigneeID)
		}
	}
	return q
}

func (s *Store) List(f contract.Filter) (*contract.Page, error) {
	q, err := s.scoped(f.Scope)
	if err != nil {
		return nil, err
	}
	p := &contract.Page{Counts: map[string]int64{
		"all": 0, domain.StatusPending: 0, domain.StatusProcessing: 0,
		domain.StatusWaitingCustomer: 0, domain.StatusResolved: 0, domain.StatusClosed: 0,
	}}
	unread := "last_staff_seq > COALESCE(r.seq, 0)"
	if f.AdminID > 0 {
		unread = "last_user_seq > COALESCE(r.seq, 0)"
		p.Counts["mine"] = 0
	}
	// The badge reflects the verified scope across all pages and statuses.
	if err := q.Session(&gorm.Session{}).Where(unread).Count(&p.Unread).Error; err != nil {
		return nil, err
	}
	q = filterList(q, f)
	var counts []struct {
		Status string
		Total  int64
		Mine   int64
	}
	err = q.Session(&gorm.Session{}).
		Select("status, COUNT(*) AS total, SUM(CASE WHEN assignee_id = ? THEN 1 ELSE 0 END) AS mine", f.AdminID).
		Group("status").Scan(&counts).Error
	if err != nil {
		return nil, err
	}
	for _, c := range counts {
		p.Counts[c.Status] = c.Total
		p.Counts["all"] += c.Total
		if f.AdminID > 0 && c.Status == domain.StatusProcessing {
			p.Counts["mine"] = c.Mine
		}
	}
	p.Total = p.Counts["all"]
	if f.AdminID == 0 {
		// The service center counters describe the selected business, not
		// just the active status tab or current page.
		p.Counts["active"] = p.Counts[domain.StatusProcessing] + p.Counts[domain.StatusPending]
		if f.Status != "" && f.Status != "all" {
			q = filterStatus(q, f.Status)
			p.Total = p.Counts[f.Status]
		}
	}
	if f.AdminID > 0 {
		var overdue int64
		if err := q.Session(&gorm.Session{}).Where(overdueSQL, f.Urgent.UTC(), f.Normal.UTC()).Count(&overdue).Error; err != nil {
			return nil, err
		}
		p.Counts["overdue"] = overdue
		switch f.Queue {
		case "", "all":
		case "overdue":
			q = q.Where(overdueSQL, f.Urgent.UTC(), f.Normal.UTC())
			p.Total = overdue
		case "mine":
			q = q.Where("status = ? AND assignee_id = ?", domain.StatusProcessing, f.AdminID)
			p.Total = p.Counts["mine"]
		default:
			q = q.Where("status = ?", f.Queue)
			p.Total = p.Counts[f.Queue]
		}
		q = q.Order("CASE WHEN priority = 'urgent' THEN 0 ELSE 1 END, CASE WHEN waiting_since IS NULL THEN 1 ELSE 0 END, waiting_since ASC")
	}
	q = q.Select(ticketWithCursor).Order("last_message_at DESC, support_tickets.id DESC")
	if err := gormutil.ApplyPagination(q, f.Page, bounded(f.PageSize)).Find(&p.Items).Error; err != nil {
		return nil, err
	}
	return p, nil
}
