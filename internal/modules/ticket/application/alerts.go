package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
)

// OperatorNotice is deliberately small. No order data, uploaded images,
// customer addresses or conversation text may enter notification logs.
type OperatorNotice struct {
	TicketID uint
	TicketNo string
	Kind     string
}

func alertRoutes(kind string, center, staff []string) uint8 {
	var routes uint8
	if slices.Contains(center, kind) {
		routes |= domain.AlertCenter
	}
	if slices.Contains(staff, kind) {
		routes |= domain.AlertStaff
	}
	return routes
}
func (s *Service) deliverOperators(ctx context.Context) error {
	cfg, err := s.Config()
	if err != nil || cfg.Mode == "off" || (s.NotifyOperators == nil && s.NotifyStaff == nil) {
		return err
	}
	var staff []string
	if s.StaffEvents != nil && s.NotifyStaff != nil {
		staff = s.StaffEvents()
	}
	if routes := alertRoutes("overdue", cfg.OpsEvents, staff); routes != 0 {
		cal, e := cfg.Hours.calendar()
		if e != nil {
			return e
		}
		now := s.now()
		if err = s.Store.ScheduleOverdue(site, now, cal.cutoffs(cfg, now), 100, routes); err != nil {
			return err
		}
	}
	for i := 0; i < 50; i++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if i > 0 {
			cfg, err = s.Config()
			if err != nil || cfg.Mode == "off" {
				return err
			}
		}
		now := s.now()
		row, e := s.Store.ClaimAlert(now, now.Add(5*time.Minute))
		if e != nil || row == nil {
			return e
		}
		t, e := s.Store.ByID(site, row.TicketID)
		if e == nil && t != nil && shouldNotify(*row, *t, cfg, now) {
			delivered := strings.Fields(row.Delivered)
			if row.Routes == 0 {
				row.Routes = domain.AlertCenter
			}
			routes := row.Routes & alertRoutes(row.Kind, cfg.OpsEvents, staff)
			if s.NotifyOperators != nil && routes&domain.AlertCenter != 0 {
				delivered, e = s.NotifyOperators(ctx, OperatorNotice{TicketID: t.ID, TicketNo: t.TicketNo, Kind: row.Kind}, delivered)
			}
			if routes&domain.AlertStaff != 0 {
				var staffErr error
				delivered, staffErr = s.NotifyStaff(ctx, t.ID, row.Kind, delivered)
				e = errors.Join(e, staffErr)
			}
			row.Delivered = strings.Join(delivered, " ")
		}
		done := s.now()
		row.NextAttemptAt = nil
		if e == nil {
			row.FinishedAt = &done
		} else if row.Attempts < 5 {
			retry := done.Add(time.Minute << uint(row.Attempts-1))
			row.NextAttemptAt = &retry
		}
		if err = s.Store.FinishAlert(row); err != nil {
			return err
		}
	}
	return nil
}

func shouldNotify(row domain.OperatorAlert, t domain.Ticket, cfg Config, now time.Time) bool {
	if t.WaitingSince == nil || (t.Status != domain.StatusPending && t.Status != domain.StatusProcessing) {
		return false
	}
	if row.Kind != "overdue" {
		return t.LastStaffSeq < row.Seq
	}
	// A later reply, priority change or schedule adjustment may invalidate
	// a queued reminder. Never notify the staff about a completed wait.
	if row.Seq != t.LastStaffSeq {
		return false
	}
	cal, err := cfg.Hours.calendar()
	if err != nil {
		return false
	}
	return isOverdue(t, cal.cutoffs(cfg, now))
}

func isOverdue(t domain.Ticket, c contract.Cutoffs) bool {
	limit := c.Normal
	if t.Priority == "urgent" {
		limit = c.Urgent
	}
	return t.WaitingSince != nil && !t.WaitingSince.After(limit)
}
