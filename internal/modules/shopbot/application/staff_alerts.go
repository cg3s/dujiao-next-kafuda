package application

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

func staffEvents(c domain.Config) []string {
	if !staffOn(c) {
		return nil
	}
	var events []string
	if !c.StaffSkipCreated {
		events = append(events, "created")
	}
	if !c.StaffSkipReply {
		events = append(events, "reply")
	}
	if !c.StaffSkipOverdue {
		events = append(events, "overdue")
	}
	return events
}
func (s *Service) StaffEvents() []string {
	c, err := s.store.Config()
	if err != nil || s.staff == nil {
		return nil
	}
	return staffEvents(c)
}
func willing(b domain.StaffBinding, kind string) bool {
	switch kind {
	case "created":
		return b.Created
	case "reply":
		return b.Reply
	case "overdue":
		return b.Overdue
	}
	return false
}

// The existing ticket outbox leases, retries and deduplicates each event.
// No customer text, chat identifier or Telegram token enters that queue.
func (s *Service) NotifyStaff(ctx context.Context, id uint, kind string, delivered []string) ([]string, error) {
	c, err := s.store.Config()
	if err != nil {
		return delivered, ErrStorage
	}
	if !slices.Contains(staffEvents(c), kind) {
		return delivered, nil
	}
	token, err := s.token(c, "")
	if err != nil {
		return delivered, err
	}
	rows, err := s.store.Bindings()
	if err != nil {
		return delivered, ErrStorage
	}
	retry := false
	for _, b := range rows {
		if ctx.Err() != nil {
			return delivered, ctx.Err()
		}
		if b.BotID != c.BotID || !willing(b, kind) {
			continue
		}
		key := hashLink(fmt.Sprintf("shopstaff:%d:%d:%s", c.BotID, b.ID, b.Nonce))
		if slices.Contains(delivered, key) {
			continue
		}
		d, err := s.staffChat(c, b.ChatID, b.Locale)
		if errors.Is(err, contract.ErrDenied) {
			continue
		}
		if err != nil {
			retry = true
			continue
		}
		if d.b.ID != b.ID || !willing(d.b, kind) {
			continue
		}
		t, err := s.staff.Ticket(ctx, d.actor, id)
		if errors.Is(err, contract.ErrDenied) || errors.Is(err, contract.ErrTicketChanged) {
			continue
		}
		if err != nil {
			retry = true
			continue
		}
		if t.AssigneeID != 0 && t.AssigneeID != b.AdminID {
			continue
		}
		if t.Status != "pending" && t.Status != "processing" || kind == "overdue" && !t.Overdue {
			continue
		}
		m := d.card(t)
		m.Text = d.t("alert."+kind) + "\n\n" + m.Text
		if err = d.current(); err != nil {
			if !errors.Is(err, contract.ErrDenied) {
				retry = true
			}
			continue
		}
		if err = s.telegram.Send(ctx, token, m); err != nil {
			if errors.Is(err, contract.ErrBlocked) {
				continue
			}
			retry = true
			if errors.Is(err, contract.ErrLimited) {
				break
			}
			continue
		}
		delivered = append(delivered, key)
	}
	if retry {
		return delivered, contract.ErrUnavailable
	}
	return delivered, nil
}
