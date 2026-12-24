package gormstore

import (
	"encoding/json"
	"fmt"
	"github.com/dujiao-next/internal/constants"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"slices"
	"time"
)

func campaignView(a d.Campaign) M {
	var out M
	b, _ := json.Marshal(a.Rules.CampaignPricing())
	_ = json.Unmarshal(b, &out)
	out["id"], out["version"], out["status"] = a.ID, a.Version, a.Status
	out["budget"], out["reserved"], out["spent"] = d.Yuan(a.Budget), d.Yuan(a.Reserved), d.Yuan(a.Spent)
	out["starts_at"], out["ends_at"], out["rule_version"] = a.StartsAt, a.EndsAt, a.RuleVersion
	out["applicant_id"], out["approver_id"] = a.Applicant, a.Approver
	return out
}
func (s *Store) manage(db *gorm.DB, c app.Command) (app.Result, error) {
	if c.Admin == 0 {
		return fail(d.ErrEligibility)
	}
	f := c.Form
	switch c.Op {
	case "controls":
		v, err := controls(db)
		return app.Result{Body: v}, err
	case "controls.update":
		existing, e := writable(db)
		if e != nil {
			return fail(e)
		}
		v := c.Controls
		if existing.Version != v.Version || f.Reason == "" {
			return fail(d.ErrConflict)
		}
		// Older admin clients omit the menu-only flag; retain the saved preference.
		if v.MineMenuEnabled == nil {
			v.MineMenuEnabled = existing.MineMenuEnabled
		}
		v.ID = 1
		v.Version++
		if e := db.Save(&v).Error; e != nil {
			return fail(e)
		}
		fields, _ := json.Marshal(v)
		if e := event(db, d.Group{}, c.Admin, c.Op, f.Reason+" "+string(fields)); e != nil {
			return fail(e)
		}
		return ok(v)
	case "campaigns":
		q := db.Model(&d.Campaign{})
		if v := c.Query["status"]; v != "" {
			q = q.Where("status = ?", v)
		}
		var total int64
		var list []d.Campaign
		if e := q.Count(&total).Error; e != nil {
			return fail(e)
		}
		if e := q.Order("id DESC").Offset((c.Page - 1) * c.Limit).Limit(c.Limit).Find(&list).Error; e != nil {
			return fail(e)
		}
		items := []M{}
		for _, a := range list {
			items = append(items, campaignView(a))
		}
		return ok(M{"items": items, "total": total})
	}
	var a d.Campaign
	var flags d.Controls
	if c.Op == "status" {
		var e error
		flags, e = writable(db)
		if e != nil {
			return fail(e)
		}
	}
	newPreview := c.Op == "preview" && c.ID == "0" && f.Preview != nil && f.Version == 0
	if c.Op != "save" && !newPreview {
		id := num(c.ID)
		if c.Op == "submit" {
			id = f.CampaignID
		}
		q := db
		if c.Digest != "" {
			q = lock(db)
		}
		if id == 0 || q.First(&a, id).Error != nil {
			return fail(d.ErrUnavailable)
		}
		if c.Op == "campaign" {
			return ok(campaignView(a))
		}
		if f.Version != a.Version {
			return fail(d.ErrConflict)
		}
	}
	switch c.Op {
	case "save", "edit":
		if c.Op == "edit" && a.Status != "draft" {
			if a.Status != "active" && a.Status != "paused" {
				return fail(d.ErrConflict)
			}
			if f.Reason == "" {
				return fail(d.ErrInvalid)
			}
		}
		f.Rules = f.Rules.CampaignPricing()
		if !f.Rules.Valid() || !f.StartsAt.Before(f.EndsAt) || !c.Now.Before(f.EndsAt) {
			return fail(d.ErrInvalid)
		}
		_, _, budget := f.Rules.Exposure()
		// Existing groups retain their commitments when a campaign returns to draft.
		total := d.Fen(f.Budget)
		if total-a.Spent-a.Reserved < budget {
			return fail(d.ErrInvalid)
		}
		a.Author, a.Applicant, a.Approver = c.Admin, 0, 0
		a.Status, a.Rules, a.Budget = "draft", f.Rules, total
		a.StartsAt, a.EndsAt = f.StartsAt.UTC(), f.EndsAt.UTC()
		if e := db.Table("products").Where("id = ? AND deleted_at IS NULL", a.Rules.ProductID).Pluck("slug", &a.Rules.Slug).Error; e != nil || a.Rules.Slug == "" {
			return fail(d.ErrInvalid)
		}
		a.RuleVersion = a.Version + 1
	case "preview":
		// A draft preview never mutates the campaign or trusts client prices,
		// commitments or approval state.
		if f.Preview != nil {
			a.Rules = f.Preview.Rules
			a.Budget = max(0, d.Fen(f.Preview.Budget))
		}
		a.Rules = a.Rules.CampaignPricing()
		if !a.Rules.ValidPricing() {
			return fail(d.ErrInvalid)
		}
		items, _ := s.preview(db, a.Rules, nil)
		_, _, n := a.Rules.Exposure()
		return ok(M{"items": items, "max_groups": max(0, a.Budget-a.Spent-a.Reserved) / n, "reserve_per_group": d.Yuan(n)})
	case "submit":
		if a.Status != "draft" || f.Reason == "" {
			return fail(d.ErrConflict)
		}
		if _, ready := s.preview(db, a.Rules.CampaignPricing(), nil); !ready {
			return fail(d.ErrEligibility)
		}
		a.Status, a.Applicant = "pending", c.Admin
	case "decide":
		if a.Status != "pending" || a.Author == c.Admin || a.Applicant == c.Admin || f.Reason == "" {
			return fail(d.ErrConflict)
		}
		a.Status = "draft"
		if f.Approve {
			if _, ready := s.preview(db, a.Rules.CampaignPricing(), nil); !ready {
				return fail(d.ErrEligibility)
			}
			a.Status, a.Approver = "approved", c.Admin
		}
	case "status":
		if f.Reason == "" {
			return fail(d.ErrInvalid)
		}
		switch f.Status {
		case "active":
			if (a.Status != "approved" && a.Status != "paused") || a.Approver == 0 || !c.Now.Before(a.EndsAt) || a.Rules.Size() > 2 && !flags.Tiers || a.Rules.Mode == d.Platform && !flags.Quefa {
				return fail(d.ErrConflict)
			}
			if _, ready := s.preview(db, a.Rules.CampaignPricing(), nil); !ready {
				return fail(d.ErrEligibility)
			}
			var others []d.Campaign
			if e := db.Where("status = ? AND id <> ?", "active", a.ID).Find(&others).Error; e != nil {
				return fail(e)
			}
			for _, o := range others {
				if a.StartsAt.Before(o.EndsAt) && o.StartsAt.Before(a.EndsAt) && o.Rules.Mode == a.Rules.Mode {
					for _, id := range o.Rules.SKUs {
						if slices.Contains(a.Rules.SKUs, id) {
							return fail(d.ErrConflict)
						}
					}
				}
			}
		case "paused":
			if a.Status != "active" {
				return fail(d.ErrConflict)
			}
		case "ended":
			if a.Status != "active" && a.Status != "paused" {
				return fail(d.ErrConflict)
			}
		default:
			return fail(d.ErrInvalid)
		}
		a.Status = f.Status
	default:
		return fail(d.ErrInvalid)
	}
	a.Version++
	if e := db.Save(&a).Error; e != nil {
		return fail(e)
	}
	if e := event(db, d.Group{CampaignID: a.ID}, c.Admin, c.Op+"."+a.Status, fmt.Sprintf("v%d %s", a.Version, f.Reason)); e != nil {
		return fail(e)
	}
	return ok(campaignView(a))
}

func (s *Store) preview(db *gorm.DB, r d.Rules, leaderMargin *int64) ([]M, bool) {
	if !r.ValidPricing() {
		return nil, false
	}
	items := []M{}
	valid := true
	for _, sku := range r.SKUs {
		var row struct {
			PriceAmount, CostPriceAmount, DirectPaymentEstimate decimal.Decimal
			FulfillmentType                                     string
			DirectCostConfigured                                bool
			UpdatedAt                                           time.Time
		}
		err := db.Table("product_skus AS s").Select("s.updated_at,s.price_amount,s.cost_price_amount,s.direct_cost_configured,s.direct_payment_estimate,p.fulfillment_type").Joins("JOIN products p ON p.id=s.product_id").Where("s.id=? AND s.product_id=? AND p.is_active=? AND s.is_active=? AND s.deleted_at IS NULL AND p.deleted_at IS NULL", sku, r.ProductID, true, true).Take(&row).Error
		price, cost := fen(row.PriceAmount), fen(row.CostPriceAmount)
		reason := ""
		switch {
		case err != nil || price <= 0:
			reason = "SKU_UNAVAILABLE"
		case row.FulfillmentType == constants.FulfillmentTypeQuefaHosted:
			if s.Catalog == nil {
				reason = "COST_MISSING"
				break
			}
			floor, mode, e := s.Catalog(db, sku)
			if e != nil || floor <= 0 {
				reason = "COST_MISSING"
			} else if (mode == d.Platform) != (r.Mode == d.Platform) {
				reason = "MODE_MISMATCH"
			} else {
				cost = max(cost, floor)
			}
		case r.Mode == d.Platform:
			reason = "MODE_MISMATCH"
		case row.FulfillmentType == constants.FulfillmentTypeKafudaGPT || row.FulfillmentType == constants.FulfillmentTypeAvanfinity:
			if !row.DirectCostConfigured {
				reason = "COST_MISSING"
			}
			cost -= fen(row.DirectPaymentEstimate)
		default:
			reason = "SKU_UNAVAILABLE"
		}
		if reason == "" && cost <= 0 {
			reason = "COST_MISSING"
		}
		if reason == "" && r.Mode == d.Platform {
			var n int64
			if e := db.Table("payment_channels").Where("is_active=? AND deleted_at IS NULL AND provider_type=? AND fee_rate=0 AND fixed_fee=0", true, constants.PaymentProviderQuefa).Count(&n).Error; e != nil || n == 0 {
				reason = "CHANNEL_UNAVAILABLE"
			}
		}
		outcomes := []M{}
		if reason == "" {
			for size := 2; size <= r.Size(); size++ {
				n := int64(size)
				margin := n * (price - cost)
				if leaderMargin != nil {
					margin = *leaderMargin + (n-1)*(price-cost)
				}
				shortfall := max(0, r.RequiredMargin(size)-margin)
				if shortfall > 0 {
					reason = "MARGIN_LOW"
				}
				if leaderMargin == nil {
					l, m := r.Rewards(size)
					rewards := r.TotalReward(size)
					profit := margin - rewards
					outcomes = append(outcomes, M{
						"size": size, "leader_reward": d.Yuan(l), "member_reward": d.Yuan(m),
						"total_reward": d.Yuan(rewards), "profit": d.Yuan(profit),
						"average_profit": decimal.New(profit, -2).Div(decimal.NewFromInt(n)).StringFixed(2),
						"shortfall":      d.Yuan(shortfall),
					})
				}
			}
		}
		if reason != "" {
			valid = false
		}
		items = append(items, M{
			"sku_id": sku, "cost_source": row.FulfillmentType, "cost_at": row.UpdatedAt,
			"price": d.Yuan(price), "cost": d.Yuan(cost), "outcomes": outcomes,
			"eligible": reason == "", "reason": reason,
		})
	}
	return items, valid
}

func active(db *gorm.DB, flags d.Controls, now time.Time) ([]d.Campaign, error) {
	if !flags.Enabled || flags.Frozen {
		return nil, nil
	}
	var list []d.Campaign
	if e := db.Where("status = ?", "active").Order("id ASC").Find(&list).Error; e != nil {
		return nil, e
	}
	return slices.DeleteFunc(list, func(a d.Campaign) bool { return !a.Available(flags, now) }), nil
}
