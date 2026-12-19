package domain

import (
	"errors"
	"fmt"
	"github.com/shopspring/decimal"
	"slices"
	"strings"
	"time"
)

var (
	ErrInvalid     = errors.New("invalid group configuration")
	ErrUnavailable = errors.New("unavailable group")
	ErrEligibility = errors.New("ineligible")
	ErrConflict    = errors.New("stale or duplicate group request")
	ErrSource      = errors.New("conflicting attribution")
	ErrReview      = errors.New("review required")
)

const Platform = "platform_collect"

func Fen(v string) int64 {
	d, err := decimal.NewFromString(strings.TrimSpace(v))
	if err != nil || len(v) > 18 || strings.ContainsAny(v, "eE") || d.IsNegative() || d.GreaterThan(decimal.NewFromInt(100000000)) || !d.Equal(d.Round(2)) {
		return -1
	}
	return d.Shift(2).IntPart()
}
func Yuan(v int64) string { return decimal.New(v, -2).StringFixed(2) }
func (r Rules) Valid() bool {
	if len(r.Pilot) > 500 || slices.Contains(r.Pilot, uint(0)) || r.Rollout != nil && (*r.Rollout < 0 || *r.Rollout > 100) {
		return false
	}
	if strings.TrimSpace(r.Name) == "" || len(r.Name) > 200 || r.ProductID == 0 || len(r.SKUs) < 1 || len(r.SKUs) > 100 || r.Mode != "merchant" && r.Mode != Platform || r.Timezone != "Asia/Shanghai" || Fen(r.Profit) < 0 || Fen(r.Fee) < 0 {
		return false
	}
	for _, k := range []string{"zh-CN", "zh-TW", "en-US"} {
		if strings.TrimSpace(r.Terms[k]) == "" {
			return false
		}
	}
	for i, v := range r.SKUs {
		if v == 0 || slices.Contains(r.SKUs[:i], v) {
			return false
		}
	}
	for _, v := range []int{r.OpenHours, r.InviteHours, r.ConfirmHours} {
		if v < 1 || v > 24*30 {
			return false
		}
	}
	if r.Monthly < 1 || r.Monthly > 100 || len(r.Tiers) > 3 || Fen(r.Leader) <= 0 || Fen(r.Member) <= 0 {
		return false
	}
	prev := 0
	for i, t := range r.Tiers {
		if !slices.Contains([]int{2, 3, 5}, t.Size) || t.Size <= prev || Fen(t.Leader) <= 0 || Fen(t.Member) <= 0 || i == 0 && t.Size != 2 {
			return false
		}
		prev = t.Size
	}
	return true
}
func (r Rules) Size() int {
	if len(r.Tiers) == 0 {
		return 2
	}
	return r.Tiers[len(r.Tiers)-1].Size
}
func (r Rules) Rewards(n int) (int64, int64) {
	if n < 2 {
		return 0, 0
	}
	l, m := Fen(r.Leader), Fen(r.Member)
	for _, t := range r.Tiers {
		if t.Size <= n {
			l, m = Fen(t.Leader), Fen(t.Member)
		}
	}
	return l, m
}
func (r Rules) Exposure() (leader, member, total int64) {
	for i := 2; i <= r.Size(); i++ {
		l, m := r.Rewards(i)
		leader = max(l, leader)
		member = max(m, member)
		total = max(total, l+m*int64(i-1))
	}
	return
}
func (c Campaign) Available(f Controls, at time.Time) bool {
	return c.Status == "active" && f.Enabled && f.Payout && !f.Frozen && (f.Quefa || c.Rules.Mode != Platform) && (f.Tiers || c.Rules.Size() == 2) && !at.Before(c.StartsAt) && at.Before(c.EndsAt)
}

// Invitations are prepaid commitments. Stopping acquisition never invalidates
// an accepted invitation; emergency freeze and the channel kill switch do.
func (g Group) CanJoin(f Controls, at time.Time) bool {
	return g.Joinable(at.Add(2*time.Minute)) && !f.Frozen && (g.Rules.Mode != Platform || f.Quefa)
}
func (g Group) Joinable(at time.Time) bool {
	return g.Status == "open" && g.Count < g.Size && at.Before(g.ExpiresAt)
}
func (g Group) Ref(uid uint) string { return fmt.Sprintf("gb:%s:%d:balance:v1", g.ID, uid) }

type Estimate struct {
	Ordinary, Team, Margin int64
	Eligible               bool
}

func (r Rules) Estimate(total, goods, cost, balance, fees, reward int64) Estimate {
	if total < goods || goods <= 0 || cost <= 0 || fees < 0 || balance < 0 || reward <= 0 {
		return Estimate{}
	}
	e := Estimate{Ordinary: min(total, balance), Margin: goods - cost - fees - Fen(r.Fee)}
	e.Team = e.Ordinary
	if r.Mode == Platform {
		e.Ordinary = min(balance, max(0, total-cost))
		e.Team = min(e.Ordinary, max(0, e.Margin-Fen(r.Profit)-reward))
		e.Margin -= e.Team
	}
	e.Eligible = e.Margin >= reward+Fen(r.Profit)
	return e
}
