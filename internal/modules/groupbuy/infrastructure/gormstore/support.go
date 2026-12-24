package gormstore

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"gorm.io/gorm"
)

// Only a solo invitation that expired or was superseded can be restarted.
// A normal, current invitation cannot be extended by repeatedly clicking.
func (s *Store) canReactivate(g d.Group, a d.Campaign, flags d.Controls, now time.Time) bool {
	if g.Count != 1 || g.CaseBy != 0 || g.Spent != 0 || g.ConfirmAt != nil || g.CampaignID != a.ID ||
		!a.Available(flags, now) || !s.cohort(a, g.LeaderID) || !a.Rules.CampaignPricing().Valid() {
		return false
	}
	switch g.Status {
	case "expired":
		return g.Reserved == 0 && !g.ExpiresAt.After(now)
	case "open":
		_, _, held := g.Rules.Exposure()
		return g.Reserved == held && (g.RuleVersion < a.RuleVersion || !g.ExpiresAt.After(now))
	}
	return false
}

// Preview a page of orders in batches. Payment, cost and account checks are
// repeated against the authoritative order in the write transaction.
func (s *Store) reactivations(db *gorm.DB, c app.Command) (app.Result, error) {
	raw := strings.Split(c.Query["order_ids"], ",")
	if len(raw) > 100 {
		return fail(d.ErrInvalid)
	}
	ids := make([]uint, len(raw))
	for j, value := range raw {
		id, err := strconv.ParseUint(value, 10, 32)
		if err != nil || id == 0 {
			return fail(d.ErrInvalid)
		}
		ids[j] = uint(id)
	}
	items := []M{}
	flags, err := controls(db)
	if err != nil {
		return fail(err)
	}
	if !flags.Enabled || !flags.Payout || flags.Frozen || s.Secret == "" {
		return ok(M{"items": items})
	}
	var rows []struct {
		d.Group
		OrderID, ProductID uint
		SKUID              uint `gorm:"column:sku_id"`
	}
	err = db.Table("gb_groups AS g").Select("g.*, m.order_id, i.product_id, i.sku_id").
		Joins("JOIN gb_members m ON m.group_id=g.id AND m.user_id=g.leader_id").
		Joins("JOIN orders o ON o.id=m.order_id AND o.user_id=m.user_id AND o.order_no=m.order_no").
		Joins("JOIN order_items i ON i.order_id=m.child_id AND i.deleted_at IS NULL").
		Where("m.order_id IN ? AND m.role=? AND m.status=? AND m.wallet_ref=?", ids, "leader", "delivered", "").
		Where("o.parent_id IS NULL AND o.reseller_id IS NULL AND o.deleted_at IS NULL AND o.paid_at IS NOT NULL AND o.status IN ?", []string{constants.OrderStatusDelivered, constants.OrderStatusCompleted}).
		Where("g.status IN ? AND g.count=1", []string{"open", "expired"}).
		Where("NOT EXISTS (SELECT 1 FROM gb_members other WHERE other.group_id=g.id AND other.id<>m.id AND other.status<>?)", "released").
		Find(&rows).Error
	if err != nil {
		return fail(err)
	}
	if len(rows) == 0 {
		return ok(M{"items": items})
	}
	campaignIDs := make([]uint, 0, len(rows))
	for _, row := range rows {
		campaignIDs = append(campaignIDs, row.CampaignID)
	}
	var campaigns []d.Campaign
	if err := db.Where("id IN ? AND status=?", campaignIDs, "active").Find(&campaigns).Error; err != nil {
		return fail(err)
	}
	byID := make(map[uint]d.Campaign, len(campaigns))
	for _, a := range campaigns {
		byID[a.ID] = a
	}
	for _, row := range rows {
		g, a := row.Group, byID[row.CampaignID]
		r := a.Rules
		if !s.canReactivate(g, a, flags, c.Now) || row.ProductID != r.ProductID || !slices.Contains(r.SKUs, row.SKUID) {
			continue
		}
		leader, member := r.Rewards(2)
		_, _, reserve := r.Exposure()
		items = append(items, M{
			"order_id": row.OrderID, "group_id": g.ID, "version": g.Version, "campaign_id": a.ID,
			"previous_rule_version": g.RuleVersion, "rule_version": a.RuleVersion, "name": r.Name,
			"invite_hours": r.InviteHours, "size": r.Size(), "public": g.Public && flags.Public && r.Public,
			"allow_existing_unpaid": r.ExistingUnpaid, "allow_existing_paid": r.ExistingPaid,
			"previous_reserved": d.Yuan(g.Reserved), "reserve_per_group": d.Yuan(reserve),
			"leader_reward": d.Yuan(leader), "member_reward": d.Yuan(member),
		})
	}
	return ok(M{"items": items})
}

func reactivated(g d.Group) M {
	return M{"id": g.ID, "expires_at": g.ExpiresAt}
}

func (s *Store) reactivate(tx *gorm.DB, c app.Command) (app.Result, error) {
	f := c.Form
	if c.Digest == "" || f.OrderNo == "" || f.GroupID == "" || f.Version <= 0 || f.CampaignID == 0 || f.RuleVersion <= 0 || strings.TrimSpace(f.Reason) == "" {
		return fail(d.ErrInvalid)
	}
	// Use the same order -> group -> user lock order as settlement. Re-read
	// membership under the group lock before changing any commitments.
	var original d.Member
	if err := tx.Where("group_id=? AND order_no=? AND role=?", f.GroupID, f.OrderNo, "leader").Take(&original).Error; err != nil {
		return fail(d.ErrEligibility)
	}
	v, err := evidenceFor(tx, original.OrderID, original.UserID, true)
	if err != nil || !deliveredLeader(v, c.Now) || v.OrderNo != f.OrderNo || v.child != original.ChildID {
		return fail(d.ErrEligibility)
	}
	var g d.Group
	if err := lock(tx).Where("id=?", f.GroupID).Take(&g).Error; err != nil || g.Version != f.Version || g.CampaignID != f.CampaignID {
		return fail(d.ErrConflict)
	}
	var members []d.Member
	if err := tx.Where("group_id=? AND status<>?", g.ID, "released").Limit(2).Find(&members).Error; err != nil {
		return fail(err)
	}
	if len(members) != 1 {
		return fail(d.ErrEligibility)
	}
	m := &members[0]
	if m.ID != original.ID || m.Role != "leader" || m.UserID != g.LeaderID || m.UserID != v.UserID || m.OrderID != v.ID ||
		m.ChildID != v.child || m.Status != "delivered" || m.WalletRef != "" || m.Amount != fen(v.TotalAmount) {
		return fail(d.ErrEligibility)
	}
	if _, err := activeUser(tx, g.LeaderID, true); err != nil {
		return fail(err)
	}
	if err := freeOutsideGroup(tx, g.LeaderID, g.ID); err != nil {
		return fail(err)
	}
	flags, err := controls(lock(tx))
	if err != nil {
		return fail(err)
	}
	var a d.Campaign
	if err := lock(tx).First(&a, g.CampaignID).Error; err != nil || a.RuleVersion != f.RuleVersion {
		return fail(d.ErrConflict)
	}
	// The admin action replaces the original delivery-to-opening deadline.
	// All other rules, including the paid window, still apply.
	if s.Secret == "" || !s.canReactivate(g, a, flags, c.Now) || !leaderMatches(v, a) {
		return fail(d.ErrEligibility)
	}
	r := a.Rules.CampaignPricing()
	month, err := leaderMonth(tx, g.LeaderID, g.ID, c.Now, r.Monthly)
	if err != nil {
		return fail(err)
	}
	if month == "" {
		return fail(d.ErrEligibility)
	}
	margin, commission, ready, err := s.leaderPricing(tx, v, r)
	if err != nil {
		return fail(err)
	}
	if !ready {
		return fail(d.ErrEligibility)
	}
	if err := budgetOK(tx, a.ID); err != nil {
		return fail(err)
	}
	_, _, reserve := r.Exposure()
	delta := reserve - g.Reserved
	if a.Budget-a.Spent-a.Reserved < delta {
		return fail(d.ErrReactivationBudget)
	}
	if delta != 0 {
		res := tx.Model(&a).Where("reserved=? AND budget-spent-reserved>=?", a.Reserved, delta).Update("reserved", gorm.Expr("reserved+?", delta))
		if res.Error != nil || res.RowsAffected != 1 {
			return fail(d.ErrConflict)
		}
	}
	reason := fmt.Sprintf("v%d -> v%d, CNY %s -> %s, %s", g.RuleVersion, a.RuleVersion, d.Yuan(g.Reserved), d.Yuan(reserve), f.Reason)
	g.Rules, g.RuleVersion, g.CampaignEndsAt = r, a.RuleVersion, a.EndsAt
	g.Reserved, g.Size, g.Month = reserve, r.Size(), month
	g.Public = g.Public && flags.Public && r.Public
	g.ExpiresAt = c.Now.Add(time.Duration(r.InviteHours) * time.Hour)
	m.Margin, m.CommissionAmount = margin, commission
	m.Reward, _ = r.Rewards(2)
	if err := tx.Save(m).Error; err != nil {
		return fail(err)
	}
	// Keep registration attribution but require a fresh acceptance before
	// checkout. A member with a submitted order cannot reach this branch.
	if err := tx.Model(&d.Intent{}).Where("group_id=? AND order_id=0 AND user_id<>0", g.ID).
		Updates(map[string]any{"accepted_at": nil, "accepted_audience": nil, "expires_at": g.ExpiresAt}).Error; err != nil {
		return fail(err)
	}
	if err := saveGroup(tx, &g, "open", "", c.Now); err != nil {
		return fail(err)
	}
	if err := event(tx, g, c.Admin, "reactivate", reason); err != nil {
		return fail(err)
	}
	return ok(reactivated(g))
}

func (s *Store) support(db *gorm.DB, c app.Command) (app.Result, error) {
	if c.Admin == 0 {
		return fail(d.ErrEligibility)
	}
	switch c.Op {
	case "reactivations":
		return s.reactivations(db, c)
	case "reactivate":
		return s.reactivate(db, c)
	}
	query := c.Query
	var total int64
	if c.Op == "audit" {
		q := db.Model(&d.Event{})
		if v := query["group_id"]; v != "" {
			q = q.Where("group_id=?", v)
		}
		if v := num(query["campaign_id"]); v != 0 {
			q = q.Where("campaign_id=?", v)
		}
		var items []d.Event
		if e := q.Count(&total).Error; e != nil {
			return fail(e)
		}
		if e := q.Order("id DESC").Offset((c.Page - 1) * c.Limit).Limit(c.Limit).Find(&items).Error; e != nil {
			return fail(e)
		}
		return ok(M{"items": items, "total": total})
	}
	if c.Op == "groups" || c.Op == "reconciliation" || c.Op == "export" {
		if c.Op == "export" {
			if !c.Finance {
				return fail(d.ErrEligibility)
			}
			if e := event(db, d.Group{}, c.Admin, "export", "reconciliation"); e != nil {
				return fail(e)
			}
		}
		q := db.Model(&d.Group{})
		if v := query["status"]; v != "" {
			q = q.Where("status=?", v)
		}
		if v := query["reason"]; v != "" {
			q = q.Where("reason=?", v)
		}
		if v := num(query["campaign_id"]); v > 0 {
			q = q.Where("campaign_id=?", v)
		}
		if v := query["mode"]; v != "" {
			q = q.Where("rules LIKE ?", "%\"mode\":\""+v+"\"%")
		}
		if v := strings.TrimSpace(query["q"]); v != "" {
			q = q.Where("(id=? OR id IN (?))", v, db.Model(&d.Member{}).Select("group_id").Where("user_id=? OR order_no=?", num(v), v))
		}
		if at, e := time.Parse(time.RFC3339, query["from"]); e == nil {
			q = q.Where("created_at>=?", at.UTC())
		}
		if at, e := time.Parse(time.RFC3339, query["to"]); e == nil {
			q = q.Where("created_at<?", at.UTC())
		}
		var groups []d.Group
		if e := q.Count(&total).Error; e != nil {
			return fail(e)
		}
		if e := q.Order("created_at DESC,id").Offset((c.Page - 1) * c.Limit).Limit(c.Limit).Find(&groups).Error; e != nil {
			return fail(e)
		}
		items := []M{}
		for _, g := range groups {
			m, e := summary(db, g, c.Finance, false)
			if e != nil {
				return fail(e)
			}
			items = append(items, m)
		}
		return ok(M{"items": items, "total": total})
	}
	if c.Op == "case" || c.Op == "retry" {
		c.ID = c.Form.GroupID
	}
	var g d.Group
	if e := db.Where("id=?", c.ID).Take(&g).Error; e != nil {
		return fail(d.ErrUnavailable)
	}
	if c.Op != "details" {
		if c.Form.Reason == "" || g.Status == "expired" || g.Status == "void" || g.Status == "review_closed" {
			return fail(d.ErrInvalid)
		}
		switch c.Op {
		case "case":
			if g.CaseBy != 0 {
				return fail(d.ErrConflict)
			}
			reason := g.Reason
			if reason == "" {
				reason = "MANUAL_REVIEW"
			}
			r := db.Model(&d.Group{}).Where("id=? AND version=? AND case_by=0", g.ID, g.Version).Updates(map[string]any{"case_by": c.Admin, "status": "review", "version": g.Version + 1, "public": false, "reason": reason})
			if r.Error != nil || r.RowsAffected != 1 {
				return fail(d.ErrConflict)
			}
		case "resolve.case", "retry":
			if !c.Finance {
				return fail(d.ErrEligibility)
			}
			if c.Op == "resolve.case" {
				if g.CaseBy == 0 || g.CaseBy == c.Admin || g.Status != "review" || (c.Form.Action != "resume" && c.Form.Action != "void" && c.Form.Action != "close_loss" && c.Form.Action != "close_unpaid") || g.Spent != 0 && c.Form.Action == "void" {
					return fail(d.ErrConflict)
				}
				if c.Form.Action == "close_unpaid" && (g.Spent != 0 || g.Reason != "PAYMENT_VERIFYING" || g.Rules.Mode == d.Platform) {
					return fail(d.ErrConflict)
				}
				// Settlement and the payment path lock orders before the group.
				// Maintain that order even for an administrator's decision.
				var orders []struct{ ID uint }
				if e := lock(db).Table("orders").Select("id").Where("id IN (?)", db.Model(&d.Member{}).Select("order_id").Where("group_id=? AND status<>?", g.ID, "released")).Order("id").Find(&orders).Error; e != nil {
					return fail(e)
				}
				var current d.Group
				if e := lock(db).Where("id=?", g.ID).Take(&current).Error; e != nil || current.Version != g.Version {
					return fail(d.ErrConflict)
				}
				if c.Form.Action == "close_loss" {
					// A second finance operator may acknowledge a post-payout
					// loss, without changing spent or debiting any customer.
					if g.Spent <= 0 || g.Reserved != 0 || g.Reason != "POST_REWARD_DIFFERENCE" {
						return fail(d.ErrConflict)
					}
					if err := budgetOK(db, g.CampaignID); err != nil {
						return fail(err)
					}
					g.CaseBy = 0
					if err := saveGroup(db, &g, "review_closed", "POST_REWARD_DIFFERENCE", c.Now); err != nil {
						return fail(err)
					}
					if err := event(db, g, c.Admin, "resolve.case.close_loss", c.Form.Reason); err != nil {
						return fail(err)
					}
					m, err := summary(db, g, c.Finance, true)
					return app.Result{Body: m}, err
				}
				r := db.Model(&d.Group{}).Where("id=? AND version=?", g.ID, g.Version).Updates(map[string]any{"case_by": 0, "status": "reserved", "version": g.Version + 1})
				if r.Error != nil || r.RowsAffected != 1 {
					return fail(d.ErrConflict)
				}
			} else if g.CaseBy != 0 || g.Status == "review" {
				return fail(d.ErrConflict)
			}
			closeUnpaid := c.Op == "resolve.case" && c.Form.Action == "close_unpaid"
			forceVoid := c.Op == "resolve.case" && (c.Form.Action == "void" || closeUnpaid)
			if e := s.check(db, g.ID, c.Now, forceVoid, closeUnpaid); e != nil {
				return fail(e)
			}
			if forceVoid {
				var result d.Group
				if e := db.Where("id=?", g.ID).Take(&result).Error; e != nil {
					return fail(e)
				}
				if result.Status != "void" && result.Status != "expired" {
					return fail(d.ErrReview)
				}
			}
		default:
			return fail(d.ErrInvalid)
		}
		if e := event(db, g, c.Admin, c.Op+"."+c.Form.Action, c.Form.Reason); e != nil {
			return fail(e)
		}
		if e := db.Where("id=?", g.ID).Take(&g).Error; e != nil {
			return fail(e)
		}
	}
	m, e := summary(db, g, c.Finance, true)
	return app.Result{Body: m}, e
}
func summary(db *gorm.DB, g d.Group, finance, details bool) (M, error) {
	row := M{"id": g.ID, "campaign_id": g.CampaignID, "name": g.Rules.Name, "mode": g.Rules.Mode, "status": g.Status, "count": g.Count, "size": g.Size, "expires_at": g.ExpiresAt, "confirm_at": g.ConfirmAt, "reason": g.Reason, "public": g.Public, "created_at": g.CreatedAt, "case_pending": g.CaseBy != 0}
	if finance {
		row["reserved"], row["spent"] = d.Yuan(g.Reserved), d.Yuan(g.Spent)
	}
	if details || finance {
		var members []d.Member
		if e := db.Where("group_id=?", g.ID).Order("id ASC").Find(&members).Error; e != nil {
			return nil, e
		}
		list := []M{}
		for _, m := range members {
			no := m.OrderNo
			if !finance && len(no) > 8 {
				no = no[:3] + "***" + no[len(no)-4:]
			}
			entry := M{"role": m.Role, "order_id": m.OrderID, "order_no": no, "status": m.Status, "reward": d.Yuan(m.Reward), "delivered_at": m.DeliveredAt}
			if finance {
				entry["user_id"], entry["amount"], entry["margin"] = m.UserID, d.Yuan(m.Amount), d.Yuan(m.Margin)
				entry["online"], entry["wallet"], entry["commission"], entry["wallet_ref"] = d.Yuan(m.Online), d.Yuan(m.Wallet), m.Commission, m.WalletRef
				entry["commission_amount"], entry["payment_id"] = d.Yuan(m.CommissionAmount), m.PaymentID
				if g.Rules.Mode == d.Platform {
					var q upstream
					if e := db.Table("quefa_orders").Select("upstream_merchant_margin,upstream_supply_amount,upstream_paid_at,payment_verified_at").Where("order_id=? AND parent_order_id=?", m.ChildID, m.OrderID).Limit(1).Find(&q).Error; e != nil {
						return nil, e
					}
					entry["settled"] = nil
					if q.PaymentVerifiedAt != nil {
						entry["upstream_paid_at"] = q.UpstreamPaidAt
						if q.UpstreamMerchantMargin != nil {
							entry["upstream_margin"] = q.UpstreamMerchantMargin.StringFixed(2)
						}
						if q.UpstreamSupplyAmount != nil {
							entry["upstream_supply"] = q.UpstreamSupplyAmount.StringFixed(2)
						}
					}
				}
			}
			list = append(list, entry)
		}
		row["members"] = list
	}
	if details {
		var events []d.Event
		if e := db.Where("group_id=?", g.ID).Order("id DESC").Limit(100).Find(&events).Error; e != nil {
			return nil, e
		}
		if !finance {
			for i := range events {
				events[i].AdminID = 0
			}
		}
		row["events"] = events
	}
	return row, nil
}
