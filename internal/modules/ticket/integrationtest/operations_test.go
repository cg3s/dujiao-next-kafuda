package integrationtest

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	app "github.com/dujiao-next/internal/modules/ticket/application"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	d "github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/stretchr/testify/require"
)

func TestLegacySettingsAndQuickReplyAudience(t *testing.T) {
	_, m, _ := setup(t)
	s := m.Service
	_, err := s.Settings.Upsert(constants.SettingKeyTickets, jsonmap.JSON{
		"mode": "open", "categories": []string{"payment"}, "guest_enabled": true, "member_enabled": true,
		"auto_close_hours": 0, "email_enabled": false,
	})
	require.NoError(t, err)
	cfg, err := s.Config()
	require.NoError(t, err)
	require.Zero(t, cfg.AutoCloseHours)
	require.False(t, cfg.AttachmentsEnabled)
	require.Empty(t, cfg.OpsEvents)
	require.Equal(t, 30, cfg.AttachmentRetentionDays)
	require.Equal(t, 120, cfg.ResponseMinutes)
	cfg.QuickReplies = []app.QuickReply{{Category: "payment", Title: "internal-title", Body: "draft text only"}}
	cfg.Hours.Enabled = true
	require.NoError(t, s.SaveConfig(cfg))
	buyer := guest("GUEST-1")
	staff := app.Actor{AdminID: 1}
	ref, err := s.Execute(buyer, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	f := contract.Filter{Page: 1, PageSize: 20}
	page, err := s.List(staff, f)
	require.NoError(t, err)
	require.Equal(t, cfg.QuickReplies, page.QuickReplies)
	require.NotNil(t, page.Items[0].DueAt)
	require.True(t, page.Hours.Enabled)
	customer, err := s.List(buyer, f)
	require.NoError(t, err)
	detail, err := s.Detail(t.Context(), buyer, app.Ref{No: ref.TicketNo})
	require.NoError(t, err)
	require.Len(t, detail.Messages, 1)
	for _, data := range []any{customer, detail, s.PublicConfig()} {
		raw, e := json.Marshal(data)
		require.NoError(t, e)
		for _, field := range []string{"quick_replies", "internal-title", "draft text only", "due_at", "ops_events", "overdue"} {
			require.NotContains(t, string(raw), field)
		}
	}
}

func TestOverdueQueueAndNotifications(t *testing.T) {
	db, m, mail := setup(t)
	s := m.Service
	ctx := t.Context()
	cfg := enable(t, s)
	cfg.EmailEnabled = false
	cfg.OpsEvents = []string{"overdue", "created", "reply"}
	require.NoError(t, s.SaveConfig(cfg))
	var sent []string
	s.NotifyOperators = func(_ context.Context, n app.OperatorNotice, prev []string) ([]string, error) {
		sent = append(sent, n.Kind)
		return []string{"fake-digest"}, nil
	}
	buyer := guest("GUEST-1")
	staff := app.Actor{AdminID: 1}
	create, err := s.Execute(buyer, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	_, err = s.Execute(buyer, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	require.NoError(t, m.Tick(ctx))
	require.Equal(t, []string{"created"}, sent)
	overdue := time.Now().UTC().Add(-3 * time.Hour)
	require.NoError(t, db.Model(&d.Ticket{}).Where("id = ?", 1).Update("waiting_since", overdue).Error)
	for range 2 {
		require.NoError(t, m.Tick(ctx))
	}
	require.Equal(t, []string{"created", "overdue"}, sent)
	_, err = s.Execute(staff, app.Ref{ID: 1}, "notes", app.Command{RequestID: "operator-note", Version: 1, Body: "Private draft"})
	require.NoError(t, err)
	_, err = s.Execute(buyer, app.Ref{No: create.TicketNo}, "messages", app.Command{RequestID: "more-info", Version: 1, Body: "Extra information"})
	require.NoError(t, err)
	require.NoError(t, m.Tick(ctx))
	require.Equal(t, []string{"created", "overdue", "reply"}, sent)
	page, err := s.List(staff, contract.Filter{Page: 1, PageSize: 20, Queue: "overdue"})
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	require.True(t, page.Items[0].Overdue)
	require.Equal(t, int64(1), page.Counts["overdue"])
	require.Equal(t, 0, mail.calls)
	report, err := s.Statistics(staff, "", "")
	require.NoError(t, err)
	require.Equal(t, 1, report.Total.Overdue)
	require.Equal(t, 1, report.Total.Waiting)
	require.Len(t, report.Items, 6)
	require.Equal(t, 1, report.Items[0].Total)
	_, err = s.Statistics(buyer, "", "")
	require.ErrorIs(t, err, app.ErrMissing)
	_, err = s.Statistics(staff, "2022-01-01", "2024-01-01")
	require.ErrorIs(t, err, app.ErrInvalid)
	_, err = s.Execute(staff, app.Ref{ID: 1}, "messages", app.Command{RequestID: "answer-buyer", Version: 3, Body: "Please check", Action: "waiting_customer"})
	require.NoError(t, err)
	_, err = s.Execute(buyer, app.Ref{No: create.TicketNo}, "messages", app.Command{RequestID: "new-reply", Version: 3, Body: "Still missing"})
	require.NoError(t, err)
	require.NoError(t, db.Model(&d.Ticket{}).Where("id = ?", 1).Update("waiting_since", overdue).Error)
	require.NoError(t, m.Tick(ctx))
	require.Equal(t, []string{"created", "overdue", "reply", "reply", "overdue"}, sent)
}

func TestOperatorRetriesAndSuppressesStaleAlerts(t *testing.T) {
	db, m, _ := setup(t)
	s := m.Service
	cfg := enable(t, s)
	cfg.OpsEvents = []string{"created"}
	require.NoError(t, s.SaveConfig(cfg))
	calls := 0
	s.NotifyOperators = func(_ context.Context, n app.OperatorNotice, done []string) ([]string, error) {
		calls++
		if calls > 1 {
			require.Equal(t, []string{"recipient-1"}, done)
		}
		return []string{"recipient-1"}, errors.New("unavailable")
	}
	_, err := s.Execute(guest("GUEST-1"), app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	for range 5 {
		require.NoError(t, db.Model(&d.OperatorAlert{}).Where("ticket_id = ?", 1).Update("next_attempt_at", time.Now().UTC().Add(-time.Minute)).Error)
		require.NoError(t, m.Tick(t.Context()))
	}
	require.Equal(t, 5, calls)
	count, err := s.Store.FailedCount(1)
	require.NoError(t, err)
	require.Equal(t, int64(1), count)
	require.NoError(t, s.Retry(app.Actor{AdminID: 1}, app.Ref{ID: 1}))
	_, err = s.Execute(app.Actor{AdminID: 1}, app.Ref{ID: 1}, "messages", app.Command{Version: 1, RequestID: "reply-now", Action: "resolved", Body: "Done"})
	require.NoError(t, err)
	require.NoError(t, m.Tick(t.Context()))
	require.Equal(t, 5, calls)
}
