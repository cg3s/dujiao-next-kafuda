package application

import (
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
	"github.com/stretchr/testify/require"
)

func TestResponseWindows(t *testing.T) {
	cfg := defaultConfig()
	cfg.Hours.Enabled = true
	cal, err := cfg.Hours.calendar()
	require.NoError(t, err)
	local := func(d, h, m int) time.Time { return time.Date(2026, 12, d, h, m, 0, 0, cal.zone) }
	friday := local(18, 17, 30)
	saturday := local(19, 14, 0)
	monday := local(21, 9, 0)
	require.True(t, cal.view(friday).Open)
	for _, now := range []time.Time{local(18, 18, 0), saturday, local(21, 8, 59)} {
		state := cal.view(now)
		require.False(t, state.Open)
		require.True(t, state.NextOpenAt.Equal(monday))
	}
	require.True(t, cal.view(monday).Open)
	require.True(t, cal.shift(friday, 120).Equal(local(21, 10, 30)))
	require.True(t, cal.shift(friday, 30).Equal(local(18, 18, 0)))
	require.True(t, cal.shift(saturday, 30).Equal(local(21, 9, 30)))
	require.True(t, cal.shift(local(21, 10, 30), -120).Equal(friday))
	require.True(t, cal.shift(local(21, 9, 30), -30).Equal(monday))
	// Every deadline and the inverse SQL cutoff must agree to the exact instant.
	for _, stamp := range []time.Time{friday, saturday, monday, local(18, 18, 0)} {
		for _, minutes := range []int{1, 30, 120, 540, 900, 10080} {
			due := cal.shift(stamp, minutes)
			require.False(t, stamp.After(cal.shift(due, -minutes)))
			require.True(t, stamp.After(cal.shift(due.Add(-time.Nanosecond), -minutes)))
		}
	}
	cfg.Hours.Enabled = false
	all, err := cfg.Hours.calendar()
	require.NoError(t, err)
	require.True(t, all.view(saturday).Open)
	require.Equal(t, saturday.Add(2*time.Hour).UTC(), all.shift(saturday, 120))
}

func TestDaylightSavingAndStatisticsBoundaries(t *testing.T) {
	hours := BusinessHours{Enabled: true, Timezone: "America/New_York", Weekdays: []int{7}, Start: "00:00", End: "24:00"}
	cal, err := hours.calendar()
	require.NoError(t, err)
	for date, hoursInDay := range map[string]int{"2026-03-08": 23, "2026-11-01": 25} {
		start, end, err := cal.dateBounds(date, date)
		require.NoError(t, err)
		require.Equal(t, time.Duration(hoursInDay)*time.Hour, end.Sub(*start))
		require.True(t, cal.shift(*start, hoursInDay*60).Equal(*end))
	}
	_, _, err = cal.dateBounds("2026-02-29", "")
	require.ErrorIs(t, err, ErrInvalid)
	_, _, err = cal.dateBounds("2026-07-01", "2026-06-30")
	require.ErrorIs(t, err, ErrInvalid)
}

func TestSupportOptionValidation(t *testing.T) {
	cfg := defaultConfig()
	require.True(t, cfg.valid())
	for _, change := range []func(*Config){
		func(c *Config) { c.Hours.Timezone = "Unknown/Somewhere" },
		func(c *Config) { c.Hours.Weekdays = []int{1, 1} },
		func(c *Config) { c.Hours.Start = "19:00" },
		func(c *Config) { c.Hours.End = "24:01" },
		func(c *Config) { c.Hours.Weekdays = []int{0} },
		func(c *Config) { c.UrgentMinutes = c.ResponseMinutes + 1 },
		func(c *Config) { c.AttachmentRetentionDays = 0 },
		func(c *Config) { c.QuickReplies = []QuickReply{{Title: "note", Body: "password: test"}} },
		func(c *Config) { c.OpsEvents = []string{"reply", "reply"} },
	} {
		c := defaultConfig()
		change(&c)
		require.False(t, c.valid())
	}
}

func TestStatsExcludeUnansweredAndUnresolvedFromDurations(t *testing.T) {
	created := time.Now().UTC()
	after := func(minutes int) *time.Time {
		stamp := created.Add(time.Duration(minutes) * time.Minute)
		return &stamp
	}
	rows := []contract.Activity{
		{Category: "delivery", CreatedAt: created, FirstResponseAt: after(30), ResolvedAt: after(150), Reopened: true},
		{Category: "delivery", CreatedAt: created, FirstResponseAt: after(5), ResolvedAt: after(20)},
		{Category: "delivery", CreatedAt: created, Waiting: true, Overdue: true},
		{Category: "payment", CreatedAt: created, FirstResponseAt: after(11)},
	}
	stats := aggregate("delivery", rows)
	require.Equal(t, 17.5, *stats.FirstResponse)
	require.Equal(t, 85.0, *stats.Resolution)
	require.Equal(t, 1, stats.Reopened)
	require.Equal(t, 11.0, *aggregate("", rows).FirstResponse)
	require.Nil(t, aggregate("direct", rows).FirstResponse)
	require.Nil(t, aggregate("payment", rows).Resolution)
}
