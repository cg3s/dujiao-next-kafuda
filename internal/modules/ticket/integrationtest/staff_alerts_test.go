package integrationtest

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/ticket/application"
	d "github.com/dujiao-next/internal/modules/ticket/domain"
	"github.com/stretchr/testify/require"
)

func TestPrivateStaffAlertsDoNotEnableNotificationCenter(t *testing.T) {
	db, m, mailer := setup(t)
	s := m.Service
	cfg := enable(t, s)
	require.Empty(t, cfg.OpsEvents)
	s.StaffEvents = func() []string {
		// Real configuration reads require a free connection before the write.
		require.NoError(t, db.Exec("SELECT 1").Error)
		return []string{"created", "reply", "overdue"}
	}
	s.NotifyOperators = func(context.Context, app.OperatorNotice, []string) ([]string, error) {
		t.Fatal("the notification center was not enabled for this event")
		return nil, nil
	}
	var delivered []string
	s.NotifyStaff = func(_ context.Context, id uint, kind string, done []string) ([]string, error) {
		require.Equal(t, uint(1), id)
		delivered = append(delivered, kind)
		return append(done, "staff-1"), nil
	}
	buyer := guest("GUEST-1")
	result, err := s.Execute(buyer, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	_, err = s.Execute(buyer, app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	require.NoError(t, m.Tick(t.Context()))
	require.Equal(t, []string{"created"}, delivered)
	_, err = s.Execute(buyer, app.Ref{No: result.TicketNo}, "messages", app.Command{RequestID: "follow-up", Body: "Any news?", Version: 1})
	require.NoError(t, err)
	require.NoError(t, m.Tick(t.Context()))
	require.NoError(t, db.Model(&d.Ticket{}).Where("id = ?", 1).Update("waiting_since", time.Now().UTC().Add(-3*time.Hour)).Error)
	for range 2 {
		require.NoError(t, m.Tick(t.Context()))
	}
	require.Equal(t, []string{"created", "reply", "overdue"}, delivered)
	saved, err := s.Config()
	require.NoError(t, err)
	require.Empty(t, saved.OpsEvents)
	require.Zero(t, mailer.calls)
}

func TestStaffAndOperatorAlertRetriesArePerRecipient(t *testing.T) {
	for _, failed := range []string{"center", "staff"} {
		t.Run(failed, func(t *testing.T) {
			db, m, _ := setup(t)
			s := m.Service
			cfg := enable(t, s)
			cfg.OpsEvents = []string{"created"}
			require.NoError(t, s.SaveConfig(cfg))
			s.StaffEvents = func() []string { return []string{"created"} }
			attempts := map[string]int{}
			// Use the same receipt contract as both real dispatchers. Successful
			// recipients must survive an error from the other dispatcher.
			dispatch := func(key string, done []string) ([]string, error) {
				if slices.Contains(done, key) {
					return done, nil
				}
				attempts[key]++
				if failed == key && attempts[key] == 1 {
					return done, errors.New("transient")
				}
				return append(done, key), nil
			}
			s.NotifyOperators = func(_ context.Context, n app.OperatorNotice, done []string) ([]string, error) {
				require.Equal(t, "created", n.Kind)
				return dispatch("center", done)
			}
			s.NotifyStaff = func(_ context.Context, _ uint, kind string, done []string) ([]string, error) {
				require.Equal(t, "created", kind)
				return dispatch("staff", done)
			}
			_, err := s.Execute(guest("GUEST-1"), app.Ref{}, "create", createCommand())
			require.NoError(t, err)
			require.NoError(t, m.Tick(t.Context()))
			require.Equal(t, map[string]int{"center": 1, "staff": 1}, attempts)
			require.NoError(t, db.Model(&d.OperatorAlert{}).Where("ticket_id = ?", 1).Update("next_attempt_at", time.Now().UTC().Add(-time.Minute)).Error)
			for range 2 {
				require.NoError(t, m.Tick(t.Context()))
			}
			want := map[string]int{"center": 1, "staff": 1}
			want[failed]++
			require.Equal(t, want, attempts)
			var row d.OperatorAlert
			require.NoError(t, db.First(&row).Error)
			require.NotNil(t, row.FinishedAt)
			require.ElementsMatch(t, []string{"center", "staff"}, strings.Fields(row.Delivered))
		})
	}
}

func TestPrivateStaffAlertsHonorRevocationAtDelivery(t *testing.T) {
	_, m, _ := setup(t)
	s := m.Service
	enable(t, s)
	events := []string{"created"}
	s.StaffEvents = func() []string { return events }
	s.NotifyStaff = func(context.Context, uint, string, []string) ([]string, error) {
		t.Fatal("delivery attempted after private alerts were disabled")
		return nil, nil
	}
	_, err := s.Execute(guest("GUEST-1"), app.Ref{}, "create", createCommand())
	require.NoError(t, err)
	events = nil
	require.NoError(t, m.Tick(t.Context()))
}

func TestAlertDestinationsCannotExpandAfterEnqueue(t *testing.T) {
	for _, source := range []string{"legacy", "center", "staff"} {
		t.Run(source, func(t *testing.T) {
			db, m, _ := setup(t)
			s := m.Service
			cfg := enable(t, s)
			created := []string{"created"}
			var staff []string
			if source == "staff" {
				staff = created
			} else {
				cfg.OpsEvents = created
			}
			require.NoError(t, s.SaveConfig(cfg))
			s.StaffEvents = func() []string { return staff }
			var sent []string
			s.NotifyOperators = func(_ context.Context, _ app.OperatorNotice, done []string) ([]string, error) {
				sent = append(sent, "center")
				return done, nil
			}
			s.NotifyStaff = func(_ context.Context, _ uint, _ string, done []string) ([]string, error) {
				sent = append(sent, "staff")
				return done, nil
			}
			_, err := s.Execute(guest("GUEST-1"), app.Ref{}, "create", createCommand())
			require.NoError(t, err)
			expected := source
			if source == "legacy" {
				require.NoError(t, db.Model(&d.OperatorAlert{}).Where("ticket_id = ?", 1).Update("routes", 0).Error)
				expected = "center"
			}
			cfg.OpsEvents = created
			staff = created
			require.NoError(t, s.SaveConfig(cfg))
			require.NoError(t, m.Tick(t.Context()))
			require.Equal(t, []string{expected}, sent)
		})
	}
}
