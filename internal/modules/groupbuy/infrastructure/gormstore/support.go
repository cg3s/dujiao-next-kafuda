package gormstore

import (
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"gorm.io/gorm"
	"strings"
	"time"
)

func (s *Store) support(db *gorm.DB, c app.Command) (app.Result, error) {
	if c.Admin == 0 {
		return fail(d.ErrEligibility)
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
			q = q.Where("campaign_id IN (?)", db.Model(&d.Campaign{}).Select("id").Where("rules LIKE ?", "%\"mode\":\""+v+"\"%"))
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
		if c.Form.Reason == "" || g.Status == "expired" || g.Status == "void" {
			return fail(d.ErrInvalid)
		}
		switch c.Op {
		case "case":
			if g.CaseBy != 0 {
				return fail(d.ErrConflict)
			}
			r := db.Model(&d.Group{}).Where("id=? AND version=? AND case_by=0", g.ID, g.Version).Updates(map[string]any{"case_by": c.Admin, "status": "review", "version": g.Version + 1, "public": false, "reason": "MANUAL_REVIEW"})
			if r.Error != nil || r.RowsAffected != 1 {
				return fail(d.ErrConflict)
			}
		case "resolve.case", "retry":
			if !c.Finance {
				return fail(d.ErrEligibility)
			}
			if c.Op == "resolve.case" {
				if g.CaseBy == 0 || g.CaseBy == c.Admin || g.Status != "review" || (c.Form.Action != "resume" && c.Form.Action != "void") || g.Spent != 0 && c.Form.Action == "void" {
					return fail(d.ErrConflict)
				}
				r := db.Model(&d.Group{}).Where("id=? AND version=?", g.ID, g.Version).Updates(map[string]any{"case_by": 0, "status": "reserved", "version": g.Version + 1})
				if r.Error != nil || r.RowsAffected != 1 {
					return fail(d.ErrConflict)
				}
			} else if g.CaseBy != 0 || g.Status == "review" {
				return fail(d.ErrConflict)
			}
			if e := s.check(db, g.ID, c.Now, c.Op == "resolve.case" && c.Form.Action == "void"); e != nil {
				return fail(e)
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
