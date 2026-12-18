package application

import (
	"math"
	"slices"
	"time"

	"github.com/dujiao-next/internal/modules/ticket/contract"
)

type CategoryStats struct {
	Category      string   `json:"category"`
	Total         int      `json:"total"`
	Waiting       int      `json:"waiting"`
	Overdue       int      `json:"overdue"`
	Resolved      int      `json:"resolved"`
	Reopened      int      `json:"reopened"`
	FirstResponse *float64 `json:"first_response_minutes"`
	Resolution    *float64 `json:"resolution_minutes"`
}

type Statistics struct {
	From     string          `json:"from"`
	To       string          `json:"to"`
	Timezone string          `json:"timezone"`
	Total    CategoryStats   `json:"total"`
	Items    []CategoryStats `json:"items"`
}

// The dashboard and drill-down queue use identical inclusive local dates,
// translated to a half-open UTC interval for storage.
func (c calendar) dateBounds(from, to string) (start, end *time.Time, err error) {
	if from != "" {
		t, e := time.ParseInLocation(time.DateOnly, from, c.zone)
		if e != nil {
			return nil, nil, ErrInvalid
		}
		start = &t
	}
	if to != "" {
		t, e := time.ParseInLocation(time.DateOnly, to, c.zone)
		if e != nil {
			return nil, nil, ErrInvalid
		}
		t = t.AddDate(0, 0, 1)
		end = &t
	}
	if start != nil && end != nil && !start.Before(*end) {
		return nil, nil, ErrInvalid
	}
	return start, end, nil
}

func (s *Service) Statistics(a Actor, from, to string) (Statistics, error) {
	var result Statistics
	if a.AdminID == 0 {
		return result, ErrMissing
	}
	x, err := s.authorize(a)
	if err != nil {
		return result, err
	}
	cal, err := x.cfg.Hours.calendar()
	if err != nil {
		return result, err
	}
	now := s.now()
	if to == "" {
		to = now.In(cal.zone).Format(time.DateOnly)
	}
	start, end, err := cal.dateBounds(from, to)
	if err != nil {
		return result, err
	}
	if start == nil {
		t := end.AddDate(0, 0, -30)
		start = &t
	}
	if start.AddDate(0, 0, 366).Before(*end) {
		return result, ErrInvalid
	}
	rows, err := s.Store.Activity(site, *start, *end, cal.cutoffs(x.cfg, now))
	if err != nil {
		return result, err
	}
	result.From = start.Format(time.DateOnly)
	result.To = to
	result.Timezone = cal.zone.String()
	// Include disabled categories, so changing intake settings preserves history.
	result.Total = aggregate("", rows)
	for _, category := range categories {
		result.Items = append(result.Items, aggregate(category, rows))
	}
	for _, kind := range serviceChannels {
		for _, key := range serviceCategories[kind] {
			if key == "other" {
				continue
			}
			stats := aggregate(key, rows)
			if stats.Total > 0 || x.cfg.Businesses.enabled(kind) {
				result.Items = append(result.Items, stats)
			}
		}
	}
	return result, nil
}

func minutes(v float64) *float64 {
	value := math.Round(v*10) / 10
	return &value
}
func aggregate(category string, rows []contract.Activity) CategoryStats {
	stats := CategoryStats{Category: category}
	var first []float64
	var resolution float64
	for _, r := range rows {
		if category != "" && r.Category != category {
			continue
		}
		stats.Total++
		if r.Waiting {
			stats.Waiting++
		}
		if r.Overdue {
			stats.Overdue++
		}
		if r.Reopened {
			stats.Reopened++
		}
		if r.FirstResponseAt != nil {
			first = append(first, max(0, r.FirstResponseAt.Sub(r.CreatedAt).Minutes()))
		}
		if r.ResolvedAt != nil {
			stats.Resolved++
			resolution += max(0, r.ResolvedAt.Sub(r.CreatedAt).Minutes())
		}
	}
	if n := len(first); n > 0 {
		slices.Sort(first)
		stats.FirstResponse = minutes((first[(n-1)/2] + first[n/2]) / 2)
	}
	if stats.Resolved > 0 {
		stats.Resolution = minutes(resolution / float64(stats.Resolved))
	}
	return stats
}
