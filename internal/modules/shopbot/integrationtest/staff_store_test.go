package integrationtest

import (
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/shopbot/contract"
	"github.com/dujiao-next/internal/modules/shopbot/domain"
	"github.com/dujiao-next/internal/modules/shopbot/infrastructure/gormstore"
	"github.com/stretchr/testify/require"
)

func TestStaffStore(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			var s *gormstore.Store
			if driver == "postgres" {
				s, _, _ = setupDB(t, postgresDB(t))
			} else {
				s, _, _ = setup(t)
			}
			cfg := domain.Config{Enabled: true, StaffEnabled: true, BotID: 987}
			require.NoError(t, s.Save(cfg, 0, true))
			cfg = config(t, s)
			t.Run("link_expiry_replacement_and_start_once", func(t *testing.T) { checkStaffLink(t, s, cfg) })
			t.Run("confirmation_prompt_and_revocation", func(t *testing.T) { checkStaffBinding(t, s, cfg) })
			t.Run("configuration_fence_and_bot_swap", func(t *testing.T) { checkStaffSwap(t, s, cfg) })
		})
	}
}

func newLink(t *testing.T, s *gormstore.Store, c domain.Config, admin uint, digest string) domain.StaffLink {
	t.Helper()
	l := domain.StaffLink{AdminID: admin, AdminVersion: 8, BotID: c.BotID, ConfigVersion: c.Version, Digest: digest, ExpiresAt: time.Now().UTC().Truncate(time.Second).Add(5 * time.Minute)}
	require.NoError(t, s.StartLink(&l, domain.StaffLog{AdminID: admin, Action: "link"}))
	return l
}

func openForChat(t *testing.T, s *gormstore.Store, c domain.Config, admin uint, chat int64) domain.StaffLink {
	t.Helper()
	l := newLink(t, s, c, admin, fmt.Sprintf("ticket-link-%d-%d", admin, chat))
	require.NoError(t, s.OpenLink(c.Version, c.BotID, chat, l.Digest, "agent", "zh-CN", time.Now()))
	row, err := s.StaffLink(admin)
	require.NoError(t, err)
	require.NotNil(t, row)
	require.Equal(t, chat, row.ChatID)
	return *row
}

func proposedBinding(l domain.StaffLink) domain.StaffBinding {
	return domain.StaffBinding{AdminID: l.AdminID, AdminName: "staff", AdminVersion: l.AdminVersion, BotID: l.BotID, ChatID: l.ChatID, Username: l.Username, Locale: l.Locale, Nonce: "private"}
}

func checkStaffLink(t *testing.T, s *gormstore.Store, c domain.Config) {
	old := newLink(t, s, c, 1, "first")
	l := newLink(t, s, c, 1, "second")
	now := time.Now().UTC()
	require.ErrorIs(t, s.OpenLink(c.Version, c.BotID, 10, old.Digest, "", "", now), contract.ErrStale)
	require.ErrorIs(t, s.OpenLink(c.Version+1, c.BotID, 10, l.Digest, "", "", now), contract.ErrStale)
	require.ErrorIs(t, s.OpenLink(c.Version, c.BotID+1, 10, l.Digest, "", "", now), contract.ErrStale)
	require.ErrorIs(t, s.OpenLink(c.Version, c.BotID, 10, l.Digest, "", "", l.ExpiresAt), contract.ErrStale)
	require.NoError(t, s.OpenLink(c.Version, c.BotID, 10, l.Digest, "agent", "en-US", now))
	require.ErrorIs(t, s.OpenLink(c.Version, c.BotID, 11, l.Digest, "other", "", now), contract.ErrStale)
	row, err := s.StaffLink(1)
	require.NoError(t, err)
	require.NotNil(t, row)
	require.Equal(t, int64(10), row.ChatID)
	require.Equal(t, "agent", row.Username)
	b := proposedBinding(*row)
	require.ErrorIs(t, s.ConfirmLink(*row, &b, l.ExpiresAt), contract.ErrStale)
	require.NoError(t, s.Unbind(1, 0, domain.StaffLog{AdminID: 1, Action: "cancel"}))
	require.ErrorIs(t, s.ConfirmLink(*row, &b, now), contract.ErrStale)
}

func raceStaffStore(t *testing.T, call func() error) {
	t.Helper()
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; results <- call() }()
	}
	close(start)
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, second, contract.ErrStale)
}

func checkStaffBinding(t *testing.T, s *gormstore.Store, c domain.Config) {
	const chatID int64 = 4294967333
	l := openForChat(t, s, c, 2, chatID)
	now := time.Now().UTC()
	for _, alter := range []func(*domain.StaffBinding){
		func(b *domain.StaffBinding) { b.AdminVersion++ },
		func(b *domain.StaffBinding) { b.AdminID++ },
		func(b *domain.StaffBinding) { b.ChatID++ },
	} {
		b := proposedBinding(l)
		alter(&b)
		require.ErrorIs(t, s.ConfirmLink(l, &b, now), contract.ErrStale)
	}
	raceStaffStore(t, func() error {
		b := proposedBinding(l)
		return s.ConfirmLink(l, &b, now)
	})
	b, err := s.BoundChat(c.BotID, chatID)
	require.NoError(t, err)
	require.NotNil(t, b)
	require.Equal(t, l.AdminID, b.AdminID)
	require.Equal(t, l.AdminVersion, b.AdminVersion)
	require.ErrorIs(t, s.StartLink(&l, domain.StaffLog{}), contract.ErrDuplicate)
	collision := openForChat(t, s, c, 3, chatID)
	other := proposedBinding(collision)
	require.ErrorIs(t, s.ConfirmLink(collision, &other, now), contract.ErrDuplicate)
	pending, err := s.StaffLink(3)
	require.NoError(t, err)
	require.NotNil(t, pending, "failed confirmation rolls back link removal")
	rows, err := s.Bindings()
	require.NoError(t, err)
	require.Len(t, rows, 1)
	pref := domain.StaffPreferences{Created: true, Overdue: true}
	require.ErrorIs(t, s.ChangePreferences(b.ID, pref, domain.StaffLog{AdminID: 3, Action: "not_mine"}), contract.ErrStale)
	require.NoError(t, s.ChangePreferences(b.ID, pref, domain.StaffLog{AdminID: 2, Action: "preferences"}))
	saved, err := s.Binding(2)
	require.NoError(t, err)
	require.NotNil(t, saved)
	require.Equal(t, pref, saved.StaffPreferences)

	// Reverse order replies must preserve the selected ticket, action and revision.
	p := domain.StaffPrompt{BindingID: b.ID, ConfigVersion: c.Version, TicketID: 61, Version: 8, Action: "reply", MessageID: 811, ExpiresAt: now.Add(3 * time.Minute)}
	q := p
	q.TicketID, q.Version, q.Action, q.MessageID = 62, 4, "resolve", 812
	require.NoError(t, s.Remember(p))
	require.NoError(t, s.Remember(q))
	_, err = s.TakePrompt(b.ID+1, c.Version, p.MessageID, now)
	require.ErrorIs(t, err, contract.ErrStale)
	_, err = s.TakePrompt(b.ID, c.Version+1, p.MessageID, now)
	require.ErrorIs(t, err, contract.ErrStale)
	_, err = s.TakePrompt(b.ID, c.Version, p.MessageID, p.ExpiresAt.Add(time.Second))
	require.ErrorIs(t, err, contract.ErrStale)
	got, err := s.TakePrompt(b.ID, c.Version, q.MessageID, now)
	require.NoError(t, err)
	require.Equal(t, q.TicketID, got.TicketID)
	require.Equal(t, q.Version, got.Version)
	require.Equal(t, q.Action, got.Action)
	_, err = s.TakePrompt(b.ID, c.Version, q.MessageID, now)
	require.ErrorIs(t, err, contract.ErrStale)
	raceStaffStore(t, func() error {
		row, err := s.TakePrompt(b.ID, c.Version, p.MessageID, now)
		if err == nil && (row.TicketID != p.TicketID || row.Action != p.Action || row.Version != p.Version) {
			return fmt.Errorf("prompt routed to another ticket")
		}
		return err
	})
	p.MessageID = 813
	require.NoError(t, s.Remember(p))
	require.ErrorIs(t, s.Unbind(3, b.ID, domain.StaffLog{AdminID: 3, Action: "not_mine"}), contract.ErrStale)
	require.NoError(t, s.Unbind(0, b.ID, domain.StaffLog{AdminID: 9, Action: "revoke"}))
	_, err = s.TakePrompt(b.ID, c.Version, p.MessageID, now)
	require.ErrorIs(t, err, contract.ErrStale)
	require.Error(t, s.Remember(p))
	revoked, err := s.BoundChat(c.BotID, chatID)
	require.NoError(t, err)
	require.Nil(t, revoked)
	logs, total, err := s.Logs(1, 100)
	require.NoError(t, err)
	require.EqualValues(t, len(logs), total)
	require.Equal(t, "revoke", logs[0].Action)
	require.Equal(t, uint(9), logs[0].AdminID)
	require.Equal(t, b.AdminID, logs[0].TargetAdminID)
	bound := 0
	for _, e := range logs {
		require.NotEqual(t, "not_mine", e.Action)
		if e.Action == "bind" {
			bound++
		}
	}
	require.Equal(t, 1, bound)
}

func checkStaffSwap(t *testing.T, s *gormstore.Store, c domain.Config) {
	now := time.Now().UTC()
	l := openForChat(t, s, c, 4, 2104)
	b := proposedBinding(l)
	require.NoError(t, s.ConfirmLink(l, &b, now))
	waiting := openForChat(t, s, c, 5, 2105)
	next := c
	next.StaffEnabled = false
	require.NoError(t, s.Save(next, c.Version, false))
	blocked := proposedBinding(waiting)
	require.ErrorIs(t, s.ConfirmLink(waiting, &blocked, now), contract.ErrStale)
	next = config(t, s)
	require.ErrorIs(t, s.StartLink(&domain.StaffLink{ConfigVersion: next.Version, AdminID: 7, BotID: next.BotID}, domain.StaffLog{}), contract.ErrStale)
	next.StaffEnabled = true
	require.NoError(t, s.Save(next, next.Version, false))
	next = config(t, s)
	p := domain.StaffPrompt{BindingID: b.ID, ConfigVersion: next.Version, TicketID: 65, Version: 1, Action: "reply", MessageID: 44, ExpiresAt: now.Add(3 * time.Minute)}
	require.NoError(t, s.Remember(p))
	openForChat(t, s, next, 6, 2106)
	next.BotID++
	require.NoError(t, s.Save(next, next.Version, true))
	old, err := s.Binding(4)
	require.NoError(t, err)
	require.Nil(t, old)
	link, err := s.StaffLink(6)
	require.NoError(t, err)
	require.Nil(t, link)
	_, err = s.TakePrompt(b.ID, p.ConfigVersion, p.MessageID, now)
	require.ErrorIs(t, err, contract.ErrStale)
	require.Error(t, s.Remember(p))
}
