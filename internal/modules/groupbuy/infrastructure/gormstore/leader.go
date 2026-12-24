package gormstore

import (
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"gorm.io/gorm"
	"slices"
	"time"
)

func freeUser(db *gorm.DB, uid uint) error {
	return freeOutsideGroup(db, uid, "")
}

func freeOutsideGroup(db *gorm.DB, uid uint, groupID string) error {
	var n int64
	e := db.Table("gb_members AS m").Joins("JOIN gb_groups g ON m.group_id=g.id").Where("m.user_id=? AND m.status<>? AND g.id<>? AND g.status NOT IN ?", uid, "released", groupID, []string{"expired", "void", "rewarded", "review_closed"}).Count(&n).Error
	if e != nil {
		return e
	}
	if n > 0 {
		return d.ErrEligibility
	}
	return nil
}

func leaderMonth(db *gorm.DB, uid uint, except string, now time.Time, limit int) (string, error) {
	month := now.In(time.FixedZone("Asia/Shanghai", 8*3600)).Format("2006-01")
	var count int64
	if e := db.Model(&d.Group{}).Where("leader_id=? AND month=? AND id<>? AND status NOT IN ?", uid, month, except, []string{"expired", "void"}).Count(&count).Error; e != nil {
		return "", e
	}
	if count >= int64(limit) {
		return "", nil
	}
	return month, nil
}

func deliveredLeader(v evidence, now time.Time) bool {
	return v.PaidAt != nil && !v.delivered.IsZero() && !v.refund && !v.hold && !v.delivered.After(now) && !v.PaidAt.After(v.delivered)
}

func leaderMatches(v evidence, a d.Campaign) bool {
	r := a.Rules
	return r.ProductID == v.ProductID && slices.Contains(r.SKUs, v.SKU) && !v.PaidAt.Before(a.StartsAt) && v.PaidAt.Before(a.EndsAt) && (r.Discounts || !v.discounted()) && (r.Mode == d.Platform) == (v.q.CollectionMode == d.Platform)
}

func (s *Store) leaderPricing(db *gorm.DB, v evidence, r d.Rules) (margin, commission int64, ready bool, err error) {
	commission = v.commission
	if v.AffiliateProfileID != nil && commission == 0 {
		_, commission, _, err = commissionTerms(db, v.SKU, v.goods)
		if err != nil {
			return 0, 0, false, err
		}
	}
	if v.cost <= 0 {
		return 0, 0, false, nil
	}
	margin = v.margin() - commission
	_, ready = s.preview(db, r, &margin)
	return margin, commission, ready, nil
}

func (s *Store) open(db *gorm.DB, c app.Command, flags d.Controls) (app.Result, error) {
	write := c.Op == "create"
	no := c.Query["order_no"]
	if write {
		no = c.Form.OrderNo
	}
	var row struct {
		ID       uint
		GroupBuy bool
	}
	if no == "" || db.Table("orders").Select("id, group_buy").Where("order_no=? AND user_id=? AND parent_id IS NULL AND reseller_id IS NULL AND deleted_at IS NULL", no, c.User).Take(&row).Error != nil {
		return fail(d.ErrUnavailable)
	}
	var prev d.Member
	if e := db.Where("order_id=? AND user_id=?", row.ID, c.User).Limit(1).Find(&prev).Error; e != nil {
		return fail(e)
	}
	if prev.ID > 0 {
		c.ID, c.Op = prev.GroupID, "mine.get"
		out, e := s.buyer(db, c)
		if e != nil {
			return fail(e)
		}
		if write {
			if prev.Role != "leader" {
				return fail(d.ErrConflict)
			}
			return out, nil
		}
		return ok(M{"eligible": false, "group": out.Body})
	}
	reject := func() (app.Result, error) {
		if write {
			return fail(d.ErrEligibility)
		}
		return ok(M{"eligible": false, "reason": "NOT_ELIGIBLE"})
	}
	if row.GroupBuy {
		return reject()
	}
	if !flags.Enabled || !flags.Payout || flags.Frozen || s.Secret == "" {
		return reject()
	}
	v, e := evidenceFor(db, row.ID, c.User, write)
	if e != nil || !deliveredLeader(v, c.Now) {
		return reject()
	}
	if _, e := activeUser(db, c.User, write); e != nil {
		return reject()
	}
	if e := freeUser(db, c.User); e != nil {
		return reject()
	}
	list, e := active(db, flags, c.Now)
	if e != nil {
		return fail(e)
	}
	for _, a := range list {
		r := a.Rules.CampaignPricing()
		if write && (a.ID != c.Form.CampaignID || a.RuleVersion != c.Form.RuleVersion) {
			continue
		}
		if !leaderMatches(v, a) {
			continue
		}
		until := v.delivered.Add(time.Duration(r.OpenHours) * time.Hour)
		if until.After(a.EndsAt) {
			until = a.EndsAt
		}
		if !c.Now.Before(until) {
			continue
		}
		month, e := leaderMonth(db, c.User, "", c.Now, r.Monthly)
		if e != nil {
			return fail(e)
		}
		if month == "" {
			continue
		}
		_, _, budget := r.Exposure()
		if a.Budget-a.Reserved-a.Spent < budget {
			continue
		}
		margin, commission, ready, err := s.leaderPricing(db, v, r)
		if err != nil {
			return fail(err)
		}
		if !ready {
			continue
		}
		participates := s.cohort(a, c.User)
		action := "eligible"
		if !participates {
			action = "control"
		}
		if !c.ReadOnly {
			if err := recordObservation(db, a.ID, c.User, row.ID, action); err != nil {
				return fail(err)
			}
		}
		if !participates {
			return reject()
		}
		if !write {
			return ok(M{"eligible": true, "offer": offer(a), "expires_at": until})
		}
		reserve := db.Model(&d.Campaign{}).Where("id=? AND version=? AND status=? AND budget-spent-reserved>=?", a.ID, a.Version, "active", budget).Update("reserved", gorm.Expr("reserved+?", budget))
		if reserve.Error != nil || reserve.RowsAffected != 1 {
			return fail(d.ErrConflict)
		}
		g := d.Group{
			ID: nonce(), LeaderID: c.User, Month: month,
			CampaignID: a.ID, RuleVersion: a.RuleVersion, CampaignEndsAt: a.EndsAt, Rules: r,
			Count: 1, Size: r.Size(), Status: "open", Version: 1, Reserved: budget,
			ExpiresAt: c.Now.Add(time.Duration(r.InviteHours) * time.Hour), NextCheck: c.Now, CreatedAt: c.Now,
		}
		if err := db.Create(&g).Error; err != nil {
			return fail(err)
		}
		base, _ := r.Rewards(2)
		m := d.Member{GroupID: g.ID, UserID: c.User, OrderID: row.ID, ChildID: v.child, Role: "leader", OrderNo: no, Status: "delivered", Amount: fen(v.TotalAmount), Wallet: fen(v.WalletPaidAmount), Online: fen(v.OnlinePaidAmount), Margin: margin, Reward: base, Commission: "ordinary", CommissionAmount: commission}
		if e := db.Create(&m).Error; e != nil {
			return fail(e)
		}
		if e := event(db, g, 0, "open", ""); e != nil {
			return fail(e)
		}
		out, e := s.view(db, c, g, a, flags)
		return app.Result{Body: out}, e
	}
	return reject()
}
