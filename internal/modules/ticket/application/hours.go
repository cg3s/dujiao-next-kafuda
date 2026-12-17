package application

import (
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // the standalone server may run without a system zoneinfo database

	"github.com/dujiao-next/internal/modules/ticket/contract"
)

type QuickReply struct {
	Title    string `json:"title"`
	Category string `json:"category"`
	Body     string `json:"body"`
}

type BusinessHours struct {
	Enabled  bool   `json:"enabled"`
	Timezone string `json:"timezone"`
	Weekdays []int  `json:"weekdays"` // ISO weekdays, Monday = 1
	Start    string `json:"start"`
	End      string `json:"end"`
}

type HoursView struct {
	BusinessHours
	Open       bool       `json:"open"`
	NextOpenAt *time.Time `json:"next_open_at,omitempty"`
}

func (c Config) validSupportOptions() bool {
	if c.AttachmentRetentionDays < 1 || c.AttachmentRetentionDays > 365 || c.ResponseMinutes < 1 || c.ResponseMinutes > 7*24*60 || c.UrgentMinutes < 1 || c.UrgentMinutes > c.ResponseMinutes {
		return false
	}
	if len(c.QuickReplies) > 50 || len(c.OpsEvents) > 3 {
		return false
	}
	for i, k := range c.OpsEvents {
		if (k != "created" && k != "reply" && k != "overdue") || slices.Contains(c.OpsEvents[:i], k) {
			return false
		}
	}
	for _, r := range c.QuickReplies {
		if r.Category != "" && !slices.Contains(categories, r.Category) {
			return false
		}
		if validateText(strings.TrimSpace(r.Title), 1, 60) != nil || validateText(strings.TrimSpace(r.Body), 1, 2000) != nil {
			return false
		}
	}
	_, err := c.Hours.calendar()
	return err == nil
}

type calendar struct {
	hours      BusinessHours
	zone       *time.Location
	start, end int
}

func minuteOfDay(s string) int {
	if s == "24:00" {
		return 1440
	}
	t, err := time.Parse("15:04", s)
	if err != nil || len(s) != 5 {
		return -1
	}
	return t.Hour()*60 + t.Minute()
}
func (h BusinessHours) calendar() (calendar, error) {
	c := calendar{hours: h, start: minuteOfDay(h.Start), end: minuteOfDay(h.End)}
	if c.start < 0 || c.end <= c.start || len(h.Weekdays) == 0 || len(h.Weekdays) > 7 {
		return c, ErrInvalid
	}
	for i, day := range h.Weekdays {
		if day < 1 || day > 7 || slices.Contains(h.Weekdays[:i], day) {
			return c, ErrInvalid
		}
	}
	if h.Timezone == "" || h.Timezone == "Local" || len(h.Timezone) > 80 {
		return c, ErrInvalid
	}
	var err error
	c.zone, err = time.LoadLocation(h.Timezone)
	if err != nil {
		return c, ErrInvalid
	}
	return c, nil
}

// Construct local wall times independently. A calendar day can contain 23 or
// 25 hours. A boundary skipped by a forward transition starts at the gap's end.
func wall(day time.Time, minutes int) time.Time {
	y, m, d := day.Date()
	t := time.Date(y, m, d, minutes/60, minutes%60, 0, 0, day.Location())
	if minutes != 1440 && t.Hour()*60+t.Minute() != minutes {
		lo, hi := t.ZoneBounds()
		if t.Hour()*60+t.Minute() < minutes && !hi.IsZero() {
			return hi
		}
		if !lo.IsZero() {
			return lo
		}
	}
	return t
}

func (c calendar) window(day time.Time) (time.Time, time.Time) {
	if !slices.Contains(c.hours.Weekdays, (int(day.Weekday())+6)%7+1) {
		return time.Time{}, time.Time{}
	}
	return wall(day, c.start), wall(day, c.end)
}

func (c calendar) view(now time.Time) HoursView {
	v := HoursView{BusinessHours: c.hours, Open: !c.hours.Enabled}
	if v.Open {
		return v
	}
	day := now.In(c.zone)
	for range 15 {
		start, end := c.window(day)
		if start.Before(end) && now.Before(end) {
			v.Open = !now.Before(start)
			if !v.Open {
				next := start.UTC()
				v.NextOpenAt = &next
			}
			break
		}
		day = day.AddDate(0, 0, 1)
	}
	return v
}

// Walk in either direction over the same business intervals. Going forward
// computes a ticket deadline; going backward yields an indexed SQL cutoff for
// the whole queue, including tickets submitted outside business hours.
func (c calendar) shift(at time.Time, minutes int) time.Time {
	if !c.hours.Enabled || minutes == 0 {
		return at.Add(time.Duration(minutes) * time.Minute).UTC()
	}
	direction := 1
	if minutes < 0 {
		direction = -1
		minutes = -minutes
	}
	remaining := time.Duration(minutes) * time.Minute
	local := at.In(c.zone)
	y, m, d := local.Date()
	day := time.Date(y, m, d, 12, 0, 0, 0, c.zone)
	for {
		start, end := c.window(day)
		if start.Before(end) {
			if direction > 0 && start.Before(at) {
				start = at
			}
			if direction < 0 && end.After(at) {
				end = at
			}
			if span := end.Sub(start); span > 0 {
				if span >= remaining {
					if direction > 0 {
						return start.Add(remaining).UTC()
					}
					return end.Add(-remaining).UTC()
				}
				remaining -= span
			}
		}
		day = day.AddDate(0, 0, direction)
	}
}

func (c calendar) cutoffs(cfg Config, now time.Time) contract.Cutoffs {
	return contract.Cutoffs{Normal: c.shift(now, -cfg.ResponseMinutes), Urgent: c.shift(now, -cfg.UrgentMinutes)}
}

func (c calendar) decorate(v *TicketView, cfg Config, now time.Time) {
	if v.StaffFields == nil || v.WaitingSince == nil || (v.Status != "pending" && v.Status != "processing") {
		return
	}
	minutes := cfg.ResponseMinutes
	if v.Priority == "urgent" {
		minutes = cfg.UrgentMinutes
	}
	due := c.shift(*v.WaitingSince, minutes)
	v.DueAt = &due
	v.Overdue = !due.After(now)
}
