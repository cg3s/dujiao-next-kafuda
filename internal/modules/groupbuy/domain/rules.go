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
	ErrInvalid            = errors.New("invalid group configuration")
	ErrUnavailable        = errors.New("unavailable group")
	ErrEligibility        = errors.New("ineligible")
	ErrReactivationBudget = errors.New("insufficient budget to reactivate group")
	ErrExistingUnpaid     = fmt.Errorf("%w: existing account without a paid order", ErrEligibility)
	ErrExistingPaid       = fmt.Errorf("%w: prior paid order", ErrEligibility)
	ErrConflict           = errors.New("stale or duplicate group request")
	ErrSource             = errors.New("conflicting attribution")
	ErrReview             = errors.New("review required")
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
	if strings.TrimSpace(r.Name) == "" || len(r.Name) > 200 || r.Timezone != "Asia/Shanghai" || !r.ValidPricing() {
		return false
	}
	for _, k := range []string{"zh-CN", "zh-TW", "en-US"} {
		if strings.TrimSpace(r.Terms[k]) == "" {
			return false
		}
	}
	for _, v := range []int{r.OpenHours, r.InviteHours, r.ConfirmHours} {
		if v < 1 || v > 24*30 {
			return false
		}
	}
	return r.Monthly >= 1 && r.Monthly <= 100
}

// ValidPricing also applies to a live preview before the copy and dates are filled in.
func (r Rules) ValidPricing() bool {
	if r.ProductID == 0 || len(r.SKUs) < 1 || len(r.SKUs) > 100 || r.Mode != "merchant" && r.Mode != Platform || Fen(r.Profit) < 0 {
		return false
	}
	for i, v := range r.SKUs {
		if v == 0 || slices.Contains(r.SKUs[:i], v) {
			return false
		}
	}
	if len(r.Tiers) > 4 || Fen(r.Leader) <= 0 || Fen(r.Member) <= 0 {
		return false
	}
	prev := 0
	for i, t := range r.Tiers {
		if t.Size < 2 || t.Size > 5 || t.Size <= prev || Fen(t.Leader) <= 0 || Fen(t.Member) <= 0 || i == 0 && t.Size != 2 {
			return false
		}
		prev = t.Size
	}
	return true
}

// Before the separate reserve was retired it reduced the available margin
// on every order. Preserve the approved floor in one visible amount.
func (r Rules) CampaignPricing() Rules {
	if r.Fee == "" {
		return r
	}
	profit, fee := Fen(r.Profit), Fen(r.Fee)
	if profit < 0 || fee < 0 {
		r.Profit = "" // fail pricing validation, including for older editors
	} else {
		r.Profit = Yuan(profit + fee)
	}
	r.Fee = ""
	return r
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

func (r Rules) TotalReward(n int) int64 {
	leader, member := r.Rewards(n)
	return leader + int64(n-1)*member
}

// RequiredMargin is the total contribution before rewards. Compare whole
// fen, never the rounded per-order figure displayed in the admin UI.
func (r Rules) RequiredMargin(n int) int64 {
	return r.TotalReward(n) + max(1, int64(n)*Fen(r.Profit))
}

// A refund can leave the new buyer with just the leader or any subset of
// other buyers. For each size only the lowest contributing subset matters.
func (r Rules) MemberMinimum(leader int64, others []int64) int64 {
	slices.Sort(others)
	required := r.RequiredMargin(2) - leader
	for i, margin := range others {
		leader += margin
		required = max(required, r.RequiredMargin(i+3)-leader)
	}
	return max(0, required)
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

// Estimate preserves the per-order calculation for existing invitations.
func (r Rules) Estimate(total, goods, cost, balance, fees, reward int64) Estimate {
	if reward <= 0 || fees < 0 || Fen(r.Fee) < 0 {
		return Estimate{}
	}
	return r.EstimateContribution(total, goods, cost, balance, fees+Fen(r.Fee), Fen(r.Profit)+reward)
}

func (r Rules) EstimateContribution(total, goods, cost, balance, fees, minimum int64) Estimate {
	if total < goods || goods <= 0 || cost <= 0 || fees < 0 || balance < 0 || minimum < 0 {
		return Estimate{}
	}
	e := Estimate{Ordinary: min(total, balance), Margin: goods - cost - fees}
	e.Team = e.Ordinary
	if r.Mode == Platform {
		e.Ordinary = min(balance, max(0, total-cost))
		e.Team = min(e.Ordinary, max(0, e.Margin-minimum))
		e.Margin -= e.Team
	}
	e.Eligible = e.Margin >= minimum
	return e
}
