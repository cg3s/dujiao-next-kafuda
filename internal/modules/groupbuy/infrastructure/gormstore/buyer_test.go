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

func TestPublicTeamsKeepTheirOfferAfterCampaignRevision(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	s := noticeStore(t, now)
	s.Secret = "test"
	db := s.DB
	require.NoError(t, db.Save(&d.Controls{ID: 1, Enabled: true, Public: true, Payout: true}).Error)
	r := d.Rules{Public: true, ProductID: 9, Slug: "pro", Mode: "merchant", SKUs: []uint{101, 102}, Member: "12", ExistingUnpaid: true}
	a := d.Campaign{ID: 1, Rules: r, RuleVersion: 3, Status: "active", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(48 * time.Hour)}
	require.NoError(t, db.Create(&a).Error)
	var old d.Group
	require.NoError(t, db.First(&old, "id=?", "g").Error)
	old.CampaignID, old.RuleVersion, old.CampaignEndsAt, old.Public = a.ID, 2, now.Add(24*time.Hour), true
	old.Rules = r
	old.Rules.SKUs, old.Rules.Member, old.Rules.ExistingUnpaid, old.Rules.ExistingPaid = []uint{101}, "5", false, true
	require.NoError(t, db.Save(&old).Error)
	removed := old
	removed.ID, removed.RuleVersion, removed.Rules.SKUs, removed.ExpiresAt = "removed", 1, []uint{101, 103}, now.Add(30*time.Minute)
	require.NoError(t, db.Create(&removed).Error)
	latest := old
	latest.ID, latest.RuleVersion, latest.Rules, latest.ExpiresAt = "latest", a.RuleVersion, a.Rules, now.Add(2*time.Hour)
	require.NoError(t, db.Create(&latest).Error)

	page := func(sku string, number int, total int64) M {
		t.Helper()
		result, err := s.Run(app.Command{Op: "public", Now: now, Page: number, Limit: 1, Query: map[string]string{"campaign_id": "1", "sku_id": sku}})
		require.NoError(t, err)
		body := result.Body.(M)
		require.Equal(t, total, body["total"])
		rows := body["items"].([]M)
		if total == 0 {
			require.Empty(t, rows)
			return nil
		}
		require.Len(t, rows, 1)
		return rows[0]
	}
	// The earliest expiring team has a removed SKU and cannot take a page slot.
	row := page("101", 1, 2)
	require.Equal(t, old.ID, row["id"])
	require.Equal(t, true, row["previous_rules"])
	require.Equal(t, true, row["public"])
	require.Equal(t, true, row["offer"].(M)["allow_public"])
	require.Equal(t, true, row["offer"].(M)["allow_existing_unpaid"])
	require.Equal(t, false, row["offer"].(M)["allow_existing_paid"])
	require.Equal(t, old.CampaignEndsAt, row["offer"].(M)["ends_at"])
	require.Equal(t, old.RuleVersion, row["offer"].(M)["rule_version"])
	require.Equal(t, "5", row["offer"].(M)["member_reward"])
	require.Equal(t, false, page("101", 2, 2)["previous_rules"])
	require.Equal(t, latest.ID, page("102", 1, 1)["id"])
	resolve := app.Command{Op: "resolve", ID: old.ID, Now: now}
	visible := app.Command{Op: "visibility", User: old.LeaderID, ID: old.ID, Now: now}
	_, err := s.Run(visible)
	require.NoError(t, err)
	_, err = s.Run(resolve)
	require.ErrorIs(t, err, d.ErrUnavailable)
	visible.Form.Visible = true
	_, err = s.Run(visible)
	require.NoError(t, err)
	resolved, err := s.Run(resolve)
	require.NoError(t, err)
	require.Equal(t, row, resolved.Body)

	accept := app.Command{Op: "accept", User: 10, ID: old.ID, Now: now, Form: app.Form{Visible: true, RuleVersion: a.RuleVersion}}
	_, err = s.Run(accept)
	require.ErrorIs(t, err, d.ErrConflict)
	accept.Form.RuleVersion = old.RuleVersion
	for _, status := range []string{"draft", "pending", "approved", "paused", "ended"} {
		require.NoError(t, db.Model(&a).Update("status", status).Error)
		page("101", 1, 0)
		_, err = s.Run(resolve)
		require.ErrorIs(t, err, d.ErrUnavailable, status)
		_, err = s.Run(visible)
		require.ErrorIs(t, err, d.ErrEligibility, status)
		_, err = s.Run(accept)
		require.ErrorIs(t, err, d.ErrUnavailable, status)
	}
	require.NoError(t, db.Model(&a).Update("status", "active").Error)
	for _, sql := range []string{
		"CREATE TABLE users (id INTEGER PRIMARY KEY, status TEXT, created_at DATETIME, deleted_at DATETIME)",
		"CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER, parent_id INTEGER, reseller_id INTEGER, paid_at DATETIME, total_amount NUMERIC)",
		"CREATE TABLE settings (key TEXT, value_json TEXT)",
	} {
		require.NoError(t, db.Exec(sql).Error)
	}
	require.NoError(t, db.Exec("INSERT INTO users(id, status, created_at) VALUES(10,'active',?)", now.Add(-time.Hour)).Error)
	accepted, err := s.Run(accept)
	require.NoError(t, err)
	require.Equal(t, row["offer"], accepted.Body.(M)["offer"])
	require.NoError(t, db.Model(&a).Update("status", "paused").Error)
	resumed, err := s.Run(accept)
	require.NoError(t, err)
	require.Equal(t, accepted.Body.(M)["intent"], resumed.Body.(M)["intent"])
	require.Equal(t, accepted.Body.(M)["offer"], resumed.Body.(M)["offer"])
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("frozen", true).Error)
	_, err = s.Run(accept)
	require.ErrorIs(t, err, d.ErrUnavailable)
}

func TestJoinAudienceFollowsOnlyCompatibleLiveRevisions(t *testing.T) {
	now := time.Now().UTC()
	flags := d.Controls{Enabled: true, Payout: true}
	r := d.Rules{ProductID: 9, Slug: "pro", Mode: "merchant", SKUs: []uint{101}}
	g := d.Group{Status: "open", Count: 1, Size: 2, CampaignID: 1, RuleVersion: 1, Rules: r, ExpiresAt: now.Add(time.Hour)}
	a := d.Campaign{ID: 1, RuleVersion: 2, Rules: r, Status: "active", StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)}
	a.Rules.ExistingPaid = true
	require.Equal(t, a.Rules.Audience(), joinAudience(g, a, flags, now, d.Intent{}))
	// Pre-upgrade acceptances had no snapshot and used the group's original rules.
	require.Equal(t, r.Audience(), joinAudience(g, a, flags, now, d.Intent{AcceptedAt: &now}))
	for name, change := range map[string]func(*d.Campaign){
		"other campaign": func(v *d.Campaign) { v.ID++ },
		"draft":          func(v *d.Campaign) { v.Status = "draft" },
		"pending":        func(v *d.Campaign) { v.Status = "pending" },
		"unpublished":    func(v *d.Campaign) { v.Status = "approved" },
		"future":         func(v *d.Campaign) { v.StartsAt = now.Add(time.Minute) },
		"expired":        func(v *d.Campaign) { v.EndsAt = now },
		"removed SKU":    func(v *d.Campaign) { v.Rules.SKUs = []uint{102} },
	} {
		changed := a
		change(&changed)
		require.Equal(t, r.Audience(), joinAudience(g, changed, flags, now, d.Intent{}), name)
	}
	g.Status = "confirming"
	require.Equal(t, r.Audience(), joinAudience(g, a, flags, now, d.Intent{}))
}

func TestPublicTeamNeedsCompatiblePublishedRules(t *testing.T) {
	now := time.Now().UTC()
	r := d.Rules{Public: true, ProductID: 9, Slug: "pro", Mode: "merchant", SKUs: []uint{102, 101}}
	a := d.Campaign{Status: "active", Rules: r, StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour)}
	f := d.Controls{Public: true, Enabled: true, Payout: true}
	require.True(t, canPublish(r, a, f, now))
	for name, change := range map[string]func(*d.Rules){
		"nonpublic": func(v *d.Rules) { v.Public = false },
		"product":   func(v *d.Rules) { v.ProductID = 8 },
		"slug":      func(v *d.Rules) { v.Slug = "other" },
		"mode":      func(v *d.Rules) { v.Mode = d.Platform },
		"sku":       func(v *d.Rules) { v.SKUs = []uint{101, 103} },
	} {
		changed := r
		change(&changed)
		require.False(t, canPublish(changed, a, f, now), name)
		revised := a
		revised.Rules = changed
		require.False(t, canPublish(r, revised, f, now), name)
	}
	require.False(t, canPublish(r, a, f, a.EndsAt))
	r.Tiers = []d.Tier{{Size: 2}, {Size: 3}}
	require.False(t, canPublish(r, a, f, now))
	f.Tiers = true
	require.True(t, canPublish(r, a, f, now))
	f.Public = false
	require.False(t, canPublish(r, a, f, now))
}

func TestOrderRolesAndMemberOrderCannotOpenNewGroup(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	s := noticeStore(t, now)
	s.Secret = "test"
	db := s.DB
	require.NoError(t, db.Save(&d.Controls{ID: 1, Enabled: true, Public: true, Payout: true}).Error)
	require.NoError(t, db.Exec("CREATE TABLE orders (id INTEGER PRIMARY KEY, order_no TEXT, user_id INTEGER, parent_id INTEGER, reseller_id INTEGER, group_buy BOOLEAN, deleted_at DATETIME)").Error)
	require.NoError(t, db.Exec("INSERT INTO orders(id, order_no, user_id, group_buy) VALUES(501,'ORD-MEMBER',20,1)").Error)

	// Even without a gb_members row, an order marked group_buy=true must never become eligible to open a group.
	res, err := s.Run(app.Command{Op: "eligibility", User: 20, Query: map[string]string{"order_no": "ORD-MEMBER"}, Now: now})
	require.NoError(t, err)
	require.Equal(t, false, res.Body.(M)["eligible"])
	require.Nil(t, res.Body.(M)["offer"])

	_, err = s.Run(app.Command{Op: "create", User: 20, Form: app.Form{OrderNo: "ORD-MEMBER"}, Now: now})
	require.ErrorIs(t, err, d.ErrEligibility)

	require.NoError(t, db.Create(&d.Member{GroupID: "g", UserID: 10, OrderID: 500, OrderNo: "ORD-LEADER", Role: "leader", Status: "delivered"}).Error)
	require.NoError(t, db.Create(&d.Member{GroupID: "g", UserID: 20, OrderID: 501, OrderNo: "ORD-MEMBER", Role: "member", Status: "delivered"}).Error)

	roles, err := s.OrderRoles([]uint{500, 501, 999})
	require.NoError(t, err)
	require.Equal(t, map[uint]string{500: "leader", 501: "member"}, roles)
}

func TestMineMenuControlPreservesHistoryAndLegacyUpdates(t *testing.T) {
	now := time.Now().UTC()
	s := noticeStore(t, now)
	require.NoError(t, s.DB.Create(&d.Campaign{ID: 1, Status: "ended", EndsAt: now.Add(-time.Hour)}).Error)
	require.NoError(t, s.DB.Model(&d.Group{}).Where("id=?", "g").Updates(map[string]any{"campaign_id": 1, "status": "rewarded"}).Error)
	service := app.Service{Store: s}
	read := func() d.Controls {
		t.Helper()
		result, err := service.Execute(app.Command{Op: "controls", Admin: 1}, nil, false)
		require.NoError(t, err)
		return result.Body.(d.Controls)
	}
	check := func(visible bool) {
		t.Helper()
		for _, uid := range []uint{42, 43} {
			result, err := service.Execute(app.Command{Op: "mine", User: uid}, nil, false)
			require.NoError(t, err)
			row := result.Body.(M)
			require.Equal(t, visible, row["mine_menu_visible"])
			if uid == 42 {
				require.Equal(t, int64(1), row["total"])
				require.Equal(t, "g", row["items"].([]M)[0]["id"])
				_, err = service.Execute(app.Command{Op: "mine.get", ID: "g", User: uid}, nil, false)
				require.NoError(t, err)
			} else {
				require.Zero(t, row["total"])
			}
		}
	}
	update := func(key, raw string) {
		t.Helper()
		_, err := service.Execute(app.Command{Op: "controls.update", Admin: 1, Key: key}, []byte(raw), true)
		require.NoError(t, err)
	}
	require.True(t, *read().MineMenuEnabled)
	check(true)
	update("hide", `{"version":0,"enabled":true,"payout_enabled":true,"mine_menu_enabled":false,"reason":"hide menu"}`)
	require.False(t, *read().MineMenuEnabled)
	require.True(t, read().Payout)
	check(false)
	update("legacy", `{"version":1,"enabled":true,"payout_enabled":true,"reason":"legacy client"}`)
	require.False(t, *read().MineMenuEnabled)
	check(false)
	update("disabled", `{"version":2,"enabled":false,"payout_enabled":true,"mine_menu_enabled":true,"reason":"disable groups"}`)
	require.True(t, *read().MineMenuEnabled)
	check(false)
	update("restore", `{"version":3,"enabled":true,"payout_enabled":false,"frozen":true,"reason":"restore menu"}`)
	require.True(t, *read().MineMenuEnabled)
	check(true)
}
