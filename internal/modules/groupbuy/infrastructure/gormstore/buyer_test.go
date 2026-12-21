package gormstore

import (
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/stretchr/testify/require"
)

func TestPublicCampaignOffersAndGroupFilter(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	s := noticeStore(t, now)
	require.NoError(t, s.DB.Save(&d.Controls{ID: 1, Enabled: true, Public: true, Payout: true}).Error)
	end := now.Add(24 * time.Hour)
	for id := uint(1); id <= 4; id++ {
		r := d.Rules{ProductID: 9, SKUs: []uint{100 + id}, Public: id != 3, OpenHours: 48, InviteHours: 168, Leader: "8", Member: "2"}
		a := d.Campaign{ID: id, Rules: r, RuleVersion: 2, Status: "active", StartsAt: now.Add(-time.Hour), EndsAt: end, Budget: 2000}
		if id == 2 {
			a.Reserved = a.Budget // Existing groups can still fill when no new groups can open.
		}
		if id == 4 {
			a.Status = "paused"
		}
		require.NoError(t, s.DB.Create(&a).Error)
	}
	for _, group := range []d.Group{
		{ID: "listed", CampaignID: 1, Public: true},
		{ID: "prior", CampaignID: 1, Public: true, LeaderID: 42},
		{ID: "private", CampaignID: 1},
		{ID: "other", CampaignID: 2, Public: true},
		{ID: "disallowed", CampaignID: 3, Public: true},
		{ID: "paused", CampaignID: 4, Public: true},
	} {
		var a d.Campaign
		require.NoError(t, s.DB.First(&a, group.CampaignID).Error)
		group.Rules, group.RuleVersion, group.CampaignEndsAt = a.Rules, a.RuleVersion, a.EndsAt
		if group.ID == "prior" {
			group.RuleVersion, group.Rules.ProductID, group.Rules.Mode = 1, 17, "merchant"
		}
		group.Status, group.Count, group.Size = "open", 1, 2
		group.ExpiresAt = now.Add(3 * 24 * time.Hour)
		require.NoError(t, s.DB.Create(&group).Error)
	}

	list := func(op string, query map[string]string) M {
		t.Helper()
		result, err := s.Run(app.Command{Op: op, Query: query, Page: 1, Limit: 20, Now: now})
		require.NoError(t, err)
		return result.Body.(M)
	}
	offers := list("offers", nil)["items"].([]M)
	require.Len(t, offers, 2)
	require.Equal(t, uint(1), offers[0]["campaign_id"])
	require.Equal(t, 48, offers[0]["open_hours"])
	require.Equal(t, end, offers[0]["ends_at"])
	require.NotContains(t, offers[0], "budget")

	require.Equal(t, int64(2), list("public", nil)["total"])
	filtered := list("public", map[string]string{"campaign_id": "1", "sku_id": "101"})
	require.Equal(t, int64(1), filtered["total"])
	rows := filtered["items"].([]M)
	require.Len(t, rows, 1)
	require.Equal(t, "listed", rows[0]["id"])
	require.Equal(t, offers[0], rows[0]["offer"])
	require.NotContains(t, rows[0], "share_token")
	require.NotContains(t, rows[0], "leader_id")
	require.Equal(t, int64(1), list("public", map[string]string{"campaign_id": "2"})["total"])
	_, err := s.Run(app.Command{Op: "resolve", ID: "prior", Now: now})
	require.ErrorIs(t, err, d.ErrUnavailable)
	_, err = s.Run(app.Command{Op: "visibility", ID: "prior", User: 42, Form: app.Form{Visible: true}, Now: now})
	require.ErrorIs(t, err, d.ErrEligibility)
	result, err := s.Run(app.Command{Op: "groups", Admin: 1, Query: map[string]string{"mode": "merchant"}, Page: 1, Limit: 20})
	require.NoError(t, err)
	require.Equal(t, int64(1), result.Body.(M)["total"])
	require.Equal(t, "prior", result.Body.(M)["items"].([]M)[0]["id"])
	for _, query := range []map[string]string{
		{"campaign_id": "1", "sku_id": "102"}, {"campaign_id": "1", "product_id": "8"},
		{"campaign_id": "3"}, {"campaign_id": "4"}, {"campaign_id": "5"},
	} {
		result := list("public", query)
		require.Empty(t, result["items"], query)
		require.Zero(t, result["total"], query)
	}
	for _, id := range []string{"", "0", "-1", "abc", "4294967296"} {
		_, err := s.Run(app.Command{Op: "public", Query: map[string]string{"campaign_id": id}, Now: now})
		require.ErrorIs(t, err, d.ErrInvalid, id)
	}
}
