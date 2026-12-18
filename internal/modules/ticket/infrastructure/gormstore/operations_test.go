package gormstore

import (
	"errors"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/stretchr/testify/require"
)

func checkOperations(t *testing.T, s *Store) {
	now := time.Date(2026, 12, 18, 8, 0, 0, 0, time.UTC)
	waiting := now.Add(-time.Hour)
	normal, urgent, closed := testTicket(620, 40), testTicket(621, 40), testTicket(622, 40)
	urgent.Priority = "urgent"
	for _, r := range []*domain.Ticket{&normal, &urgent, &closed} {
		r.Site = "report"
		r.CreatedAt = waiting
		r.WaitingSince = &waiting
		must(t, s.CreateTicket(r))
	}
	closed.Status = domain.StatusClosed
	closed.ClosedAt = &now
	closed.ResolvedAt = &now
	closed.FirstResponseAt = &now
	closed.WaitingSince = nil
	must(t, s.UpdateTicket(&closed))
	for range 2 {
		must(t, s.AddEvent(&domain.Event{TicketID: closed.ID, Action: "reopen", Role: "user", CreatedAt: now}))
	}
	c := contract.Cutoffs{Normal: now.Add(-2 * time.Hour), Urgent: waiting}
	rows, err := s.Activity("report", waiting, now, c)
	must(t, err)
	require.Len(t, rows, 3)
	var overdue, reopened, waitingCount int
	for _, r := range rows {
		if r.Overdue {
			overdue++
		}
		if r.Reopened {
			reopened++
		}
		if r.Waiting {
			waitingCount++
		}
	}
	require.Equal(t, 1, overdue)
	require.Equal(t, 1, reopened)
	require.Equal(t, 2, waitingCount)
	page, err := s.List(contract.Filter{Scope: contract.Scope{Site: "report", AdminID: 1}, Queue: "overdue", Cutoffs: c, Page: 1, PageSize: 20})
	must(t, err)
	require.Len(t, page.Items, 1)
	require.Equal(t, urgent.ID, page.Items[0].ID)
	require.Equal(t, int64(1), page.Counts["overdue"])
	for range 2 {
		must(t, s.ScheduleOverdue("report", now, c, 10, domain.AlertCenter))
	}
	alert, err := s.ClaimAlert(now, now.Add(time.Minute))
	must(t, err)
	require.NotNil(t, alert)
	require.Equal(t, urgent.ID, alert.TicketID)
	dup, err := s.ClaimAlert(now, now.Add(time.Minute))
	must(t, err)
	require.Nil(t, dup)
	later := now.Add(2 * time.Minute)
	leased, err := s.ClaimAlert(later, later.Add(time.Minute))
	must(t, err)
	require.NotNil(t, leased)
	require.True(t, errors.Is(s.FinishAlert(alert), contract.ErrConflict))
	leased.NextAttemptAt = nil
	must(t, s.FinishAlert(leased))
	failed, err := s.FailedCount(urgent.ID)
	must(t, err)
	require.Equal(t, int64(1), failed)
	must(t, s.RetryFailed(urgent.ID, later))
	retried, err := s.ClaimAlert(later, later.Add(time.Minute))
	must(t, err)
	require.NotNil(t, retried)
	require.Equal(t, 1, retried.Attempts)
	retried.FinishedAt = &later
	retried.NextAttemptAt = nil
	must(t, s.FinishAlert(retried))
	must(t, s.ScheduleOverdue("report", later, c, 10, domain.AlertCenter))
	again, err := s.ClaimAlert(later, later.Add(time.Minute))
	must(t, err)
	require.Nil(t, again)
}
