package application

import (
	"context"
	"errors"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
)

// Maintain uses the same optimistic write as an interactive reply. Never
// close a conversation if its customer has replied since the scan.
func (s *Service) Maintain(ctx context.Context) error {
	cfg, err := s.Config()
	if err != nil {
		return err
	}
	// Closing intake must not suspend the configured privacy retention period.
	if err := s.CleanupAttachments(cfg.AttachmentRetentionDays); err != nil || cfg.Mode == "off" {
		return err
	}
	now := s.now()
	due, err := s.Store.DueTickets(site, now, 100)
	if err != nil {
		return err
	}
	for _, t := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if t.Status != domain.StatusResolved || t.CloseDueAt == nil || t.CloseDueAt.After(now) {
			continue
		}
		closeTicket(&t, "timeout", now)
		if err = s.systemUpdate(t, "close", domain.StatusResolved, now); err != nil {
			return err
		}
	}
	agents, err := s.Agents()
	if err != nil {
		return err
	}
	ids := make([]uint, 0, len(agents))
	for _, a := range agents {
		ids = append(ids, a.ID)
	}
	abandoned, err := s.Store.Unowned(site, ids, 100)
	if err != nil {
		return err
	}
	for _, t := range abandoned {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		t.AssigneeID = 0
		t.Status = domain.StatusPending
		if err = s.systemUpdate(t, "release", domain.StatusProcessing, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) systemUpdate(t domain.Ticket, action, from string, now time.Time) error {
	err := s.Store.WithinTransaction(func(tx contract.Store) error {
		t.PublicVersion++
		if err := tx.UpdateTicket(&t); err != nil {
			return err
		}
		return tx.AddEvent(&domain.Event{TicketID: t.ID, Role: domain.RoleSystem, Action: action, From: from, To: t.Status, CreatedAt: now})
	})
	if errors.Is(err, contract.ErrConflict) {
		return nil
	}
	return err
}

// Deliver leases one notification at a time. SMTP runs after the database
// transaction, and only the current lease holder can acknowledge delivery.
func (s *Service) Deliver(ctx context.Context) error {
	return errors.Join(s.deliverBuyer(ctx), s.deliverOperators(ctx))
}

func (s *Service) deliverBuyer(ctx context.Context) error {
	for range 20 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		cfg, err := s.Config()
		if err != nil || cfg.Mode == "off" || !cfg.EmailEnabled {
			return err
		}
		now := s.now()
		batch, err := s.Store.ClaimOutbox(now, now.Add(5*time.Minute), 1)
		if err != nil || len(batch) == 0 {
			return err
		}
		row := batch[0]
		t, err := s.Store.ByID(site, row.TicketID)
		if err == nil && t != nil {
			err = s.Notify(ctx, *t, row.Status)
		}
		done := s.now()
		row.NextAttemptAt = nil
		if err == nil {
			row.SentAt = &done
		} else if row.Attempts < 5 {
			retry := done.Add(time.Minute << uint(row.Attempts-1))
			row.NextAttemptAt = &retry
		}
		if err = s.Store.FinishOutbox(&row); err != nil {
			return err
		}
	}
	return nil
}
