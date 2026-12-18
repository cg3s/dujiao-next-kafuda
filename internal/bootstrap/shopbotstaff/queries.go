package shopbotstaff

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	ticket "github.com/dujiao-next/internal/modules/ticket/application"
	ticketstore "github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
)

const pageSize = 5

// Never copy arbitrary account data or contact information from the shop to
// Telegram. In particular, older free-text replies may predate ticket checks.
var (
	secret  = regexp.MustCompile(`(?i)(?:\b\d{1,19}:[a-z0-9_-]{20,}|(?:bearer\s+|eyJ[a-z0-9_-]{12,}\.|sk-)[a-z0-9._-]{8,}|(?:[a-z_-]*token|secret|password|authorization|session|api[_-]?key|验证码|驗證碼|密码|密碼|口令|密钥|金鑰|cvv|otp)["'\s]*[:=：]\s*\S+)`)
	contact = regexp.MustCompile(`(?i)https?://\S+|tg://\S+|[^\s@]*@[^\s@]+|\+?\d(?:[- \t.()]*\d){5,}|[a-z0-9_-]{36,}`)
)

func safe(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Cf, r) || unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
	if secret.MatchString(s) {
		return "***"
	}
	return contact.ReplaceAllString(s, "***")
}

func customer(id uint) string {
	if id == 0 {
		return ""
	}
	n := strconv.FormatUint(uint64(id), 10)
	if len(n) <= 2 {
		return "****"
	}
	return n[:1] + "****" + n[len(n)-1:]
}

type counter interface {
	CountResolved(site string, from, to time.Time) (int64, error)
}

func (s *staff) Queue(actor contract.StaffIdentity, queue string, page int) (contract.StaffQueue, error) {
	var out contract.StaffQueue
	op, err := s.check(actor)
	if err != nil {
		return out, err
	}
	switch queue {
	case "all", "mine", "pending", "overdue":
	default:
		return out, contract.ErrInvalidInput
	}
	result, err := s.Tickets.List(ticket.Actor{AdminID: actor.ID}, ticketstore.Filter{Queue: queue, Page: page, PageSize: pageSize})
	if err != nil || result.Mode == "off" {
		return out, contract.ErrUnavailable
	}
	out.Total = result.Total
	out.Pending = result.Counts[domain.StatusPending]
	out.Processing = result.Counts[domain.StatusProcessing]
	out.Mine = result.Counts["mine"]
	out.Overdue = result.Counts["overdue"]
	if counts, ok := s.Tickets.Store.(counter); ok && op.allows(statsPath, "GET") {
		zone, err := time.LoadLocation(result.Hours.Timezone)
		if err != nil {
			return contract.StaffQueue{}, contract.ErrUnavailable
		}
		now := time.Now().In(zone)
		start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, zone)
		out.ResolvedToday, err = counts.CountResolved("main", start, start.AddDate(0, 0, 1))
		if err != nil {
			return contract.StaffQueue{}, contract.ErrUnavailable
		}
		out.CanStats = true
	}
	for _, v := range result.Items {
		out.Items = append(out.Items, summary(v))
	}
	return out, nil
}

func summary(v ticket.TicketView) contract.StaffTicket {
	return contract.StaffTicket{ID: v.ID, Version: v.Version, Number: v.TicketNo, Business: v.Business, Status: v.Status,
		Product: safe(v.Product), Customer: customer(v.UserID), AssigneeID: v.AssigneeID, Overdue: v.Overdue}
}

func (s *staff) detail(ctx context.Context, op operator, id uint) (ticket.Detail, error) {
	if id == 0 {
		return ticket.Detail{}, contract.ErrInvalidInput
	}
	d, err := s.Tickets.Detail(ctx, ticket.Actor{AdminID: op.ID}, ticket.Ref{ID: id})
	if errors.Is(err, ticket.ErrMissing) {
		return ticket.Detail{}, contract.ErrTicketChanged
	}
	if err != nil || d.Mode == "off" {
		return ticket.Detail{}, contract.ErrUnavailable
	}
	return d, nil
}

func (s *staff) Ticket(ctx context.Context, actor contract.StaffIdentity, id uint) (contract.StaffTicket, error) {
	var out contract.StaffTicket
	op, err := s.check(actor)
	if err != nil {
		return out, err
	}
	d, err := s.detail(ctx, op, id)
	if err != nil {
		return out, err
	}
	out = summary(d.Ticket)
	open := out.Status != domain.StatusClosed
	out.CanClaim = out.AssigneeID == 0 && out.Status == domain.StatusPending && op.allows(claimPath, "POST")
	out.CanReply = open && (out.AssigneeID == 0 || out.AssigneeID == op.ID) && op.allows(messagePath, "POST")
	out.CanAssign = open && op.allows(assignPath, "POST")
	out.CanHistory = op.allows(messagePath, "GET")
	out.CanAttach = out.CanHistory && d.AttachmentsEnabled && op.allows(imagePath, "GET")
	if out.CanHistory {
		for i := len(d.Messages) - 1; i >= 0; i-- {
			if d.Messages[i].Role == domain.RoleUser {
				out.Preview = safe(d.Messages[i].Body)
				break
			}
		}
	}
	if d.Order != nil && op.allows(orderPath, "GET") {
		out.CanOrder = true
		out.OrderNumber = d.Order.No
		out.Amount = strings.TrimSpace(d.Order.Amount + " " + d.Order.Currency)
	}
	return out, nil
}

func (s *staff) Order(ctx context.Context, actor contract.StaffIdentity, id uint) (contract.StaffOrder, error) {
	var out contract.StaffOrder
	op, err := s.check(actor)
	if err != nil {
		return out, err
	}
	if !op.allows(orderPath, "GET") {
		return out, contract.ErrDenied
	}
	d, err := s.detail(ctx, op, id)
	if err != nil {
		return out, err
	}
	if d.Order == nil {
		return out, contract.ErrUnavailable
	}
	return contract.StaffOrder{Number: d.Order.No, Status: d.Order.Status, Amount: strings.TrimSpace(d.Order.Amount + " " + d.Order.Currency), Product: safe(d.Ticket.Product), Region: d.Order.Region}, nil
}

func (s *staff) History(actor contract.StaffIdentity, id, before uint) (contract.StaffHistory, error) {
	var out contract.StaffHistory
	op, err := s.check(actor)
	if err != nil {
		return out, err
	}
	if !op.allows(messagePath, "GET") {
		return out, contract.ErrDenied
	}
	cfg, err := s.Tickets.Config()
	if err != nil || cfg.Mode == "off" {
		return out, contract.ErrUnavailable
	}
	history, err := s.Tickets.Messages(ticket.Actor{AdminID: actor.ID}, ticket.Ref{ID: id}, before)
	if err != nil {
		return out, contract.ErrUnavailable
	}
	rows := history.Messages
	if len(rows) > pageSize {
		rows = rows[len(rows)-pageSize:]
		out.Before = rows[0].Seq
	}
	images := cfg.AttachmentsEnabled && op.allows(imagePath, "GET")
	for _, m := range rows {
		if m.Role != domain.RoleUser && m.Role != domain.RoleStaff {
			continue
		}
		item := contract.StaffLine{Seq: m.Seq, Staff: m.Role == domain.RoleStaff, Body: safe(m.Body)}
		if images {
			for _, image := range m.Attachments {
				item.Images = append(item.Images, image.ID)
			}
		}
		out.Lines = append(out.Lines, item)
	}
	return out, nil
}

func (s *staff) Attachment(actor contract.StaffIdentity, id, imageID uint) ([]byte, string, error) {
	op, err := s.check(actor)
	if err != nil {
		return nil, "", err
	}
	if !op.allows(messagePath, "GET") || !op.allows(imagePath, "GET") {
		return nil, "", contract.ErrDenied
	}
	cfg, err := s.Tickets.Config()
	if err != nil || cfg.Mode == "off" || !cfg.AttachmentsEnabled {
		return nil, "", contract.ErrUnavailable
	}
	img, err := s.Tickets.Attachment(ticket.Actor{AdminID: actor.ID}, ticket.Ref{ID: id}, imageID)
	// Website staff can also see private note images. They must never be sent to
	// Telegram, even if an operator already knows the opaque attachment ID.
	if err != nil || img == nil || img.TicketID != id || img.ID != imageID || img.MessageSeq == 0 || img.NoteID != 0 ||
		(img.MIME != "image/jpeg" && img.MIME != "image/png") || len(img.Data) == 0 || len(img.Data) > ticket.MaxAttachmentBytes {
		return nil, "", contract.ErrUnavailable
	}
	return img.Data, img.MIME, nil
}
