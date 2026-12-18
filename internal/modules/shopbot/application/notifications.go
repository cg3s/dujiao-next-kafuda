package application

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
)

func fingerprint(rows []contract.Record) string {
	h := sha256.New()
	for _, r := range rows {
		fmt.Fprintf(h, "%q/%q/%d\n", r.Number, r.Status, r.Revision)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func (s *Service) snapshot(sub *domain.Subscription) error {
	orders, err := s.data.Orders(sub.UserID, "")
	if err != nil {
		return err
	}
	tickets, err := s.data.Tickets(sub.UserID, "")
	if err != nil {
		return err
	}
	sub.Orders, sub.Tickets = fingerprint(orders), fingerprint(tickets)
	return nil
}

// Send only opt-in, content-free reminders. Re-check the binding on every
// cycle, including when the account has been deleted or suspended.
func (s *Service) notify(ctx context.Context, c domain.Config, token string, now int64) error {
	if !c.NotificationsEnabled {
		return nil
	}
	rows, err := s.store.Due(c.BotID, now, 10)
	if err != nil {
		return ErrStorage
	}
	for _, old := range rows {
		if err := ctx.Err(); err != nil {
			return err
		}
		sub := old
		sub.NextCheck = now + 60
		userID, lookupErr := s.data.User(sub.ChatID)
		if lookupErr == nil && (userID == 0 || userID != sub.UserID) {
			if err = s.store.Forget(sub.BotID, sub.ChatID); err != nil {
				return ErrStorage
			}
			continue
		}
		if lookupErr == nil && s.snapshot(&sub) == nil && (sub.Orders != old.Orders || sub.Tickets != old.Tickets) {
			current, err := s.store.Config()
			if err != nil {
				return ErrStorage
			}
			if current.Version != c.Version || current.Worker != c.Worker || !current.Enabled || !current.NotificationsEnabled || current.LeaseUntil <= now {
				return contract.ErrStale
			}
			m := contract.Message{ChatID: sub.ChatID, Text: s.translate(sub.Locale, "shopbot.updated")}
			if sub.Orders != old.Orders {
				m.Buttons = append(m.Buttons, contract.Button{Text: s.translate(sub.Locale, "shopbot.cmd.orders"), URL: c.SiteURL + "/me/orders"})
			}
			if sub.Tickets != old.Tickets {
				m.Buttons = append(m.Buttons, contract.Button{Text: s.translate(sub.Locale, "shopbot.cmd.tickets"), URL: c.SiteURL + "/me/tickets"})
			}
			err = s.telegram.Send(ctx, token, m)
			if errors.Is(err, contract.ErrBlocked) {
				if err = s.store.Forget(sub.BotID, sub.ChatID); err != nil {
					return ErrStorage
				}
				continue
			}
			if err != nil {
				old.NextCheck = now + 60
				if e := s.store.Reschedule(old); e != nil {
					return ErrStorage
				}
				return err
			}
		}
		if err = s.store.Reschedule(sub); err != nil {
			return ErrStorage
		}
	}
	return nil
}
