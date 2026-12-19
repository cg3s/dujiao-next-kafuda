package gormstore

import (
	"encoding/base64"
	"encoding/binary"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"slices"
)

// A leader stays in the same cohort for the entire published rule. An explicit
// pilot list takes precedence. Never transfer this list to a public offer.
func (s *Store) cohort(a d.Campaign, uid uint) bool {
	if len(a.Rules.Pilot) > 0 {
		return slices.Contains(a.Rules.Pilot, uid)
	}
	if a.Rules.Rollout == nil {
		return true
	}
	code := s.sign("cohort", []uint{a.ID, uint(a.RuleVersion), uid})
	raw, err := base64.RawURLEncoding.DecodeString(code)
	return err == nil && len(raw) >= 8 && int(binary.BigEndian.Uint64(raw[:8])%100) < *a.Rules.Rollout
}
func recordObservation(db *gorm.DB, campaign, uid, order uint, action string) error {
	row := d.Observation{CampaignID: campaign, UserID: uid, OrderID: order, Action: action}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}
func observeAction(db *gorm.DB, c app.Command) (app.Result, error) {
	if c.User == 0 {
		return fail(d.ErrEligibility)
	}
	f := c.Form
	var id, order uint
	switch f.Action {
	case "exposed":
		var seen d.Observation
		if db.Table("gb_observations o").Select("o.*").Joins("JOIN orders a ON a.id=o.order_id").Where("o.action=? AND o.campaign_id=? AND o.user_id=? AND a.order_no=? AND a.user_id=?", "eligible", f.CampaignID, c.User, f.OrderNo, c.User).Take(&seen).Error != nil {
			return fail(d.ErrEligibility)
		}
		id, order = seen.CampaignID, seen.OrderID
	case "copy", "poster":
		var g d.Group
		q := db.Table("gb_groups g").Select("g.*").Joins("JOIN gb_members m ON m.group_id=g.id AND m.role=?", "leader").Where("g.leader_id=? AND m.user_id=?", c.User, c.User)
		if f.GroupID != "" {
			q = q.Where("g.id=?", f.GroupID)
		} else {
			q = q.Where("m.order_no=? AND g.campaign_id=?", f.OrderNo, f.CampaignID)
		}
		if q.Take(&g).Error != nil {
			return fail(d.ErrEligibility)
		}
		var leader d.Member
		if db.Where("group_id=? AND role=? AND user_id=?", g.ID, "leader", c.User).Take(&leader).Error != nil {
			return fail(d.ErrEligibility)
		}
		id, order = g.CampaignID, leader.OrderID
	default:
		return fail(d.ErrInvalid)
	}
	if err := recordObservation(db, id, c.User, order, f.Action); err != nil {
		return fail(err)
	}
	return ok(M{"ok": true})
}
