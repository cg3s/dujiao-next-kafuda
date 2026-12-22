package domain

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestQuefaBudgetAndWalletBoundary(t *testing.T) {
	r := Rules{Mode: Platform, Profit: "8.00", Fee: "0.00"}
	for _, tc := range []struct{ balance, ordinary, team int64 }{{0, 0, 0}, {500, 500, 500}, {501, 501, 500}, {1000, 1000, 500}, {1801, 1800, 500}} {
		e := r.Estimate(12800, 12800, 11000, tc.balance, 0, 500)
		require.True(t, e.Eligible)
		require.Equal(t, tc.ordinary, e.Ordinary)
		require.Equal(t, tc.team, e.Team)
	}
	e := r.Estimate(13440, 12800, 11000, 1000, 0, 500)
	require.Equal(t, int64(500), e.Team, "invoice fees cannot finance a reward")
	require.False(t, r.Estimate(12800, 12299, 11000, 0, 0, 500).Eligible)
	require.False(t, r.Estimate(12800, 12800, 0, 0, 0, 500).Eligible)
	r.Mode = "merchant"
	require.True(t, r.Estimate(12800, 12800, 11000, 0, 500, 500).Eligible)
	require.False(t, r.Estimate(12800, 12800, 11000, 0, 501, 500).Eligible)
}
func TestTierCeilingAndRefund(t *testing.T) {
	r := Rules{Tiers: []Tier{{2, "5", "5"}, {3, "8", "8"}, {5, "13", "13"}}}
	l, m, max := r.Exposure()
	require.Equal(t, int64(6500), max)
	require.Equal(t, int64(1300), l)
	require.Equal(t, l, m)
	for n, total := range map[int]int64{1: 0, 2: 1000, 3: 2400, 4: 3200, 5: 6500} {
		l, m = r.Rewards(n)
		require.Equal(t, total, l+m*int64(n-1))
	}
	r.Tiers[0].Leader = "75"
	_, _, max = r.Exposure()
	require.Equal(t, int64(8000), max)
	for _, v := range []string{"-0.01", "0.001", "100000001", "NaN", "1e9", ""} {
		require.Equal(t, int64(-1), Fen(v))
	}
}

func TestFourPersonTierPricing(t *testing.T) {
	pair := Tier{2, "20", "10"}
	three := Tier{3, "40", "15"}
	four := Tier{4, "55", "17.50"}
	five := Tier{5, "70", "20"}
	r := Rules{ProductID: 1, SKUs: []uint{1}, Mode: "merchant", Profit: "20", Leader: pair.Leader, Member: pair.Member}

	r.Tiers = []Tier{pair, three, four, five}
	require.True(t, r.ValidPricing())
	require.Equal(t, 5, r.Size())
	leader, member := r.Rewards(4)
	require.Equal(t, int64(5500), leader)
	require.Equal(t, int64(1750), member)
	require.Equal(t, int64(10750), r.TotalReward(4))
	require.Equal(t, int64(18750), r.RequiredMargin(4))
	require.Equal(t, int64(3750), r.MemberMinimum(5000, []int64{5000, 5000}))
	require.Equal(t, int64(15000), r.TotalReward(5))

	// A refund can leave a more expensive four-person group than a full one.
	r.Tiers[2] = Tier{4, "100", "20"}
	_, _, reserve := r.Exposure()
	require.Equal(t, int64(16000), reserve)

	r.Tiers = []Tier{pair, four}
	require.True(t, r.ValidPricing())
	require.Equal(t, 4, r.Size())
	require.Equal(t, int64(4000), r.TotalReward(3))
	require.Equal(t, int64(10750), r.TotalReward(4))
	r.Tiers = []Tier{pair, three, five}
	require.True(t, r.ValidPricing())
	require.Equal(t, int64(8500), r.TotalReward(4))

	for _, tiers := range [][]Tier{
		{four}, {pair, four, four}, {pair, four, three}, {pair, {6, "1", "1"}},
		{pair, {4, "0", "1"}}, {pair, {4, "1", "0"}},
	} {
		r.Tiers = tiers
		require.False(t, r.ValidPricing(), "tiers: %v", tiers)
	}
}

func TestGroupMinimumProtectsRefundsAndRequiresPositiveProfit(t *testing.T) {
	r := Rules{Profit: "20", Tiers: []Tier{{2, "40", "12"}, {3, "40", "20"}, {5, "60", "20"}}}
	require.Equal(t, int64(4000), r.MemberMinimum(5200, nil))
	require.Equal(t, int64(4800), r.MemberMinimum(5200, []int64{4000}))
	// With the high-contributing buyer refunded, the three remaining
	// orders still need to cover ¥80 in rewards plus ¥60 in profit.
	require.Equal(t, int64(4800), r.MemberMinimum(5200, []int64{6200, 4000}))
	require.Equal(t, int64(5200), r.MemberMinimum(5200, []int64{4800, 4800, 4000}))
	r.Profit = "0"
	require.Equal(t, r.TotalReward(3)+1, r.RequiredMargin(3))
}

func TestLegacyCampaignShowsOneEffectiveFloor(t *testing.T) {
	old := Rules{Profit: "20.00", Fee: "10.00"}
	current := old.CampaignPricing()
	require.Equal(t, "30.00", current.Profit)
	require.Empty(t, current.Fee)
	require.Equal(t, current, current.CampaignPricing())
	require.Equal(t, "10.00", old.Fee)
}
