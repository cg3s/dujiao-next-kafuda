package gormstore

import (
	"errors"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"sync/atomic"
	"testing"
	"time"
)

func noticeStore(t *testing.T, now time.Time) *Store {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, db.AutoMigrate(d.Models()...))
	require.NoError(t, db.Create(&d.Controls{ID: 1, Enabled: true, Notify: true}).Error)
	require.NoError(t, db.Create(&d.Preference{UserID: 42, Telegram: true, Reminder: true, UpdatedAt: now.Add(-time.Hour)}).Error)
	require.NoError(t, db.Create(&d.Group{ID: "g", LeaderID: 42, Count: 1, Size: 2, Status: "open", ExpiresAt: now.Add(time.Hour)}).Error)
	require.NoError(t, db.Create(&d.Member{UserID: 42, GroupID: "g", Role: "leader", OrderID: 99, Status: "delivered"}).Error)
	return &Store{DB: db}
}

func TestReminderOptInRetryAndDeduplication(t *testing.T) {
	now := time.Now().UTC()
	s := noticeStore(t, now)
	attempts := 0
	s.Notify = func(uid uint, g, kind string) error {
		require.Equal(t, uint(42), uid)
		require.Equal(t, "g", g)
		require.Equal(t, "reminder", kind)
		// Single SQLite connection. The dispatcher must call out only after commit.
		require.NoError(t, s.DB.First(&d.Controls{}).Error)
		attempts++
		if attempts == 1 {
			return errors.New("temporarily unavailable")
		}
		return nil
	}
	require.NoError(t, s.DB.Model(&d.Controls{}).Where("id=?", 1).Update("notify", false).Error)
	require.NoError(t, s.DeliverNotices(now))
	require.Zero(t, attempts)
	require.NoError(t, s.DB.Model(&d.Controls{}).Where("id=?", 1).Update("notify", true).Error)
	require.NoError(t, s.DeliverNotices(now))
	require.NoError(t, s.DeliverNotices(now.Add(30*time.Second)))
	require.Equal(t, 1, attempts)
	require.NoError(t, s.DeliverNotices(now.Add(time.Minute)))
	require.NoError(t, s.DeliverNotices(now.Add(5*time.Minute)))
	require.Equal(t, 2, attempts)
}

func TestGroupNoticesEnforceLatestConsentAndOneClaim(t *testing.T) {
	now := time.Now().UTC()
	s := noticeStore(t, now)
	var calls atomic.Int64
	s.Notify = func(uid uint, g, kind string) error { calls.Add(1); return nil }
	require.NoError(t, s.DB.Model(&d.Group{}).Where("id=?", "g").Update("status", "confirming").Error)
	for _, notice := range []d.Notice{
		{UserID: 42, GroupID: "g", Kind: "open", NextAt: &now},
		{UserID: 42, GroupID: "g", Kind: "confirming", NextAt: &now},
		{UserID: 33, GroupID: "g", Kind: "confirming", NextAt: &now},
	} {
		require.NoError(t, s.DB.Create(&notice).Error)
	}
	ch := make(chan error, 2)
	for range 2 {
		go func() { ch <- s.DeliverNotices(now) }()
	}
	require.NoError(t, <-ch)
	require.NoError(t, <-ch)
	require.Equal(t, int64(1), calls.Load())
	require.NoError(t, s.DB.Model(&d.Group{}).Where("id=?", "g").Update("status", "rewarded").Error)
	require.NoError(t, s.DB.Create(&d.Notice{UserID: 42, GroupID: "g", Kind: "rewarded", NextAt: &now}).Error)
	require.NoError(t, s.DB.Model(&d.Preference{}).Where("user_id=?", 42).Update("telegram", false).Error)
	require.NoError(t, s.DeliverNotices(now))
	require.Equal(t, int64(1), calls.Load())
}
