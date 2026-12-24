package gormstore

import (
	"crypto/hmac"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"gorm.io/gorm"
	"slices"
	"strconv"
	"strings"
	"time"
)

func offer(a d.Campaign) M {
	r := a.Rules
	return M{
		"campaign_id": a.ID, "rule_version": a.RuleVersion, "ends_at": a.EndsAt,
		"name": r.Name, "names": r.Names, "poster": r.Poster, "terms": r.Terms, "mode": r.Mode,
		"product_id": r.ProductID, "product_slug": r.Slug, "sku_ids": r.SKUs,
		"leader_reward": r.Leader, "member_reward": r.Member, "tiers": r.Tiers,
		"open_hours": r.OpenHours, "invite_hours": r.InviteHours, "confirm_hours": r.ConfirmHours,
		"allow_public": r.Public, "allow_existing_unpaid": r.ExistingUnpaid, "allow_existing_paid": r.ExistingPaid,
	}
}

// A new revision may change the rewards or audience, but must still offer
// every SKU a shopper can select from the original invitation.
func compatibleProducts(r, current d.Rules) bool {
	if r.ProductID != current.ProductID || r.Slug != current.Slug || r.Mode != current.Mode || len(r.SKUs) == 0 {
		return false
	}
	for _, id := range r.SKUs {
		if !slices.Contains(current.SKUs, id) {
			return false
		}
	}
	return true
}

// Only the audience follows a live revision. A signed private invitation
// can use the same audience without becoming eligible for public listing.
func joinAudience(g d.Group, a d.Campaign, flags d.Controls, now time.Time, in d.Intent) d.MemberAudience {
	if in.AcceptedAt != nil {
		if in.AcceptedAudience != nil {
			return *in.AcceptedAudience
		}
		return g.Rules.Audience()
	}
	if g.CampaignID == a.ID && g.RuleVersion < a.RuleVersion && g.CanJoin(flags, now) &&
		a.Available(flags, now) && compatibleProducts(g.Rules, a.Rules) {
		return a.Rules.Audience()
	}
	return g.Rules.Audience()
}

func groupOffer(g d.Group, a d.Campaign, audience d.MemberAudience) M {
	g.Rules.Public = g.Rules.Public && a.Rules.Public && compatibleProducts(g.Rules, a.Rules)
	g.Rules.ExistingUnpaid, g.Rules.ExistingPaid = audience.ExistingUnpaid, audience.ExistingPaid
	return offer(d.Campaign{ID: g.CampaignID, RuleVersion: g.RuleVersion, EndsAt: g.CampaignEndsAt, Rules: g.Rules})
}

func canPublish(r d.Rules, a d.Campaign, flags d.Controls, now time.Time) bool {
	return flags.Public && r.Public && a.Rules.Public && a.Available(flags, now) && (flags.Tiers || r.Size() == 2) && compatibleProducts(r, a.Rules)
}

func publicGroup(g d.Group, a d.Campaign, flags d.Controls, now time.Time) bool {
	return g.Public && g.CanJoin(flags, now) && canPublish(g.Rules, a, flags, now)
}

func matches(c app.Command, r d.Rules) bool {
	p, k := num(c.Query["product_id"]), num(c.Query["sku_id"])
	return (p == 0 || r.ProductID == p) && (k == 0 || slices.Contains(r.SKUs, k))
}
func (s *Store) view(db *gorm.DB, c app.Command, g d.Group, a d.Campaign, flags d.Controls) (M, error) {
	var in d.Intent
	out := M{"id": g.ID, "role": "member", "count": g.Count, "size": g.Size, "expires_at": g.ExpiresAt, "confirm_at": g.ConfirmAt, "status": g.Status,
		"public": publicGroup(g, a, flags, c.Now), "previous_rules": g.RuleVersion != a.RuleVersion,
		"reward": g.Rules.Member, "server_time": c.Now}
	// Count includes reservations. Paid/delivered counts use the latest
	// verified member state from the settlement worker.
	var progress struct{ PaidCount, DeliveredCount int }
	if err := db.Model(&d.Member{}).Where("group_id=?", g.ID).Select("COUNT(CASE WHEN status IN ('awaiting_delivery','delivered','rewarded') THEN 1 END) AS paid_count, COUNT(CASE WHEN status IN ('delivered','rewarded') THEN 1 END) AS delivered_count").Scan(&progress).Error; err != nil {
		return nil, err
	}
	out["paid_count"], out["delivered_count"] = progress.PaidCount, progress.DeliveredCount
	if c.User == 0 {
		out["offer"] = groupOffer(g, a, joinAudience(g, a, flags, c.Now, in))
		return out, nil
	}
	var m d.Member
	if err := db.Where("group_id=? AND user_id=?", g.ID, c.User).Order("id DESC").Limit(1).Find(&m).Error; err != nil {
		return nil, err
	}
	rejoin := false
	if m.ID != 0 && m.Status == "released" && g.CanJoin(flags, c.Now) {
		var err error
		rejoin, err = releasedUnpaid(db, g.ID, c.User, m.OrderID)
		if err != nil {
			return nil, err
		}
	}
	if m.ID == 0 || rejoin {
		if e := db.Where("group_id=? AND user_id=?", g.ID, c.User).Order("created_at DESC,id DESC").Take(&in).Error; e != nil {
			return nil, d.ErrUnavailable
		}
		if !c.ReadOnly && in.AcceptedAt != nil && in.OrderID == 0 && in.ExpiresAt.After(c.Now) && g.CanJoin(flags, c.Now) {
			out["intent"] = in.ID
		}
	} else {
		out["role"], out["order_no"], out["reward"] = m.Role, m.OrderNo, d.Yuan(m.Reward)
		if m.Status == "released" {
			out["status"] = "expired"
		}
		if !c.ReadOnly && m.Role == "leader" && g.CanJoin(flags, c.Now) {
			out["share_token"] = g.ID + "." + s.sign("invite", g.ID)
		}
	}
	if g.Status == "review" {
		out["reason"] = "REVIEW_PENDING"
	}
	out["offer"] = groupOffer(g, a, joinAudience(g, a, flags, c.Now, in))
	return out, nil
}
func (s *Store) buyer(db *gorm.DB, c app.Command) (app.Result, error) {
	flags, e := controls(db)
	if e != nil {
		return fail(e)
	}
	switch c.Op {
	case "offers":
		list, e := active(db, flags, c.Now)
		if e != nil {
			return fail(e)
		}
		items := []M{}
		for _, a := range list {
			_, _, budget := a.Rules.Exposure()
			if len(a.Rules.Pilot) == 0 && (a.Rules.Rollout == nil || *a.Rules.Rollout == 100) && matches(c, a.Rules) && a.Budget-a.Spent-a.Reserved >= budget {
				items = append(items, offer(a))
			}
		}
		return ok(M{"enabled": flags.Enabled && flags.Payout && !flags.Frozen, "public_enabled": flags.Public && flags.Enabled && flags.Payout && !flags.Frozen, "items": items})
	case "public", "mine":
		return s.list(db, c, flags)
	case "resolve":
		return s.resolve(db, c, flags)
	}
	if c.User == 0 {
		return fail(d.ErrEligibility)
	}
	switch c.Op {
	case "preferences", "preferences.update":
		v := c.Preference
		v.UserID = c.User
		if c.Op == "preferences.update" {
			e = db.Save(&v).Error
		} else {
			e = db.Where("user_id=?", c.User).Limit(1).Find(&v).Error
		}
		return app.Result{Body: v}, e
	case "create", "eligibility":
		return s.open(db, c, flags)
	}
	var g d.Group
	var a d.Campaign
	q := db
	if c.Digest != "" {
		q = lock(q)
	}
	if err := q.Where("id=?", c.ID).Take(&g).Error; err != nil {
		return fail(d.ErrUnavailable)
	}
	if e = db.First(&a, g.CampaignID).Error; e != nil {
		return fail(e)
	}
	switch c.Op {
	case "accept":
		if c.Form.RuleVersion != 0 && c.Form.RuleVersion != g.RuleVersion {
			return fail(d.ErrConflict)
		}
		if !g.CanJoin(flags, c.Now) || g.LeaderID == c.User {
			return fail(d.ErrUnavailable)
		}
		in, e := s.acceptIntent(db, c, g)
		if e != nil {
			return fail(e)
		}
		if in.AcceptedAt == nil && in.Public && !publicGroup(g, a, flags, c.Now) {
			// An earlier plaza selection is not permission to join a private
			// group. Accept a fresh signed invitation without reassigning its
			// original public attribution to the leader.
			if id, err := s.invitationID(c.Form.Token); err != nil || id != g.ID {
				return fail(d.ErrUnavailable)
			}
		}
		if _, e := activeUser(db, c.User, true); e != nil {
			return fail(e)
		}
		if e := freeUser(db, c.User); e != nil {
			return fail(e)
		}
		audience := joinAudience(g, a, flags, c.Now, in)
		if _, e := memberEligibility(db, audience, in); e != nil {
			return fail(e)
		}
		code, e := attribution(db, c, g, &in)
		if e != nil {
			return fail(e)
		}
		in.AcceptedAt = &c.Now
		in.AcceptedAudience = &audience
		if in.ID == "" {
			in.ID, in.Digest = nonce(), app.Hash(nonce()+nonce())
			e = db.Create(&in).Error
		} else {
			e = db.Save(&in).Error
		}
		if e != nil {
			return fail(e)
		}
		return ok(M{"id": g.ID, "intent": in.ID, "offer": groupOffer(g, a, audience), "affiliate_code": code})
	case "visibility":
		if g.LeaderID != c.User || c.Form.Visible && (!g.CanJoin(flags, c.Now) || !canPublish(g.Rules, a, flags, c.Now)) {
			return fail(d.ErrEligibility)
		}
		if e := db.Model(&g).Update("public", c.Form.Visible).Error; e != nil {
			return fail(e)
		}
	}
	out, e := s.view(db, c, g, a, flags)
	return app.Result{Body: out}, e
}

// Groups in one campaign revision share an immutable offer. Count them by
// snapshot, then walk only the ordered IDs needed to fill the requested page.
// Neither the rule text nor an unbounded list of revisions becomes SQL input.
func publicPage(q *gorm.DB, c app.Command, f d.Controls, campaigns map[uint]d.Campaign) ([]string, int64, error) {
	type revision struct {
		campaign uint
		version  int
	}
	var snapshots []struct {
		CampaignID  uint
		RuleVersion int
		Rules       d.Rules `gorm:"serializer:json"`
		Total       int64
	}
	err := q.Session(&gorm.Session{}).Select("campaign_id, rule_version, rules, COUNT(*) AS total").
		Group("campaign_id, rule_version, rules").Find(&snapshots).Error
	if err != nil {
		return nil, 0, err
	}
	var total int64
	allowed := make(map[revision]bool)
	for _, v := range snapshots {
		if canPublish(v.Rules, campaigns[v.CampaignID], f, c.Now) && matches(c, v.Rules) {
			allowed[revision{v.CampaignID, v.RuleVersion}] = true
			total += v.Total
		}
	}
	offset := (c.Page - 1) * c.Limit
	if int64(offset) >= total {
		return nil, total, nil
	}
	rows, err := q.Session(&gorm.Session{}).Select("id, campaign_id, rule_version").Order(publicOrder).Rows()
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	ids := make([]string, 0, c.Limit)
	for len(ids) < c.Limit && rows.Next() {
		var id string
		var key revision
		if err := rows.Scan(&id, &key.campaign, &key.version); err != nil {
			return nil, 0, err
		}
		if !allowed[key] {
			continue
		}
		if offset > 0 {
			offset--
			continue
		}
		ids = append(ids, id)
	}
	return ids, total, rows.Err()
}

const publicOrder = "expires_at ASC, created_at ASC, id"

func (s *Store) list(db *gorm.DB, c app.Command, f d.Controls) (app.Result, error) {
	items := []M{}
	q := db.Model(&d.Group{})
	campaigns := make(map[uint]d.Campaign)
	var total int64
	if c.Op == "public" {
		if raw, ok := c.Query["campaign_id"]; ok {
			id, err := strconv.ParseUint(raw, 10, 32)
			if err != nil || id == 0 {
				return fail(d.ErrInvalid)
			}
			q = q.Where("campaign_id = ?", id)
		}
		if !f.Public || !f.Enabled || !f.Payout || f.Frozen {
			return ok(M{"items": items, "total": int64(0), "enabled": f.Enabled && f.Payout && !f.Frozen})
		}
		list, e := active(db, f, c.Now)
		if e != nil {
			return fail(e)
		}
		for _, a := range list {
			if matches(c, a.Rules) && a.Rules.Public {
				campaigns[a.ID] = a
			}
		}
		if len(campaigns) == 0 {
			return ok(M{"items": items, "total": int64(0), "enabled": true})
		}
		current := db.Model(&d.Campaign{}).Select("id").Where("status = ?", "active")
		q = q.Where("public=? AND campaign_id IN (?) AND status=? AND count < size AND expires_at>?", true, current, "open", c.Now.Add(2*time.Minute))
		var ids []string
		ids, total, e = publicPage(q, c, f, campaigns)
		if e != nil {
			return fail(e)
		}
		if len(ids) == 0 {
			return ok(M{"items": items, "total": total, "enabled": true})
		}
		q = q.Where("id IN ?", ids).Order(publicOrder)
	} else {
		if c.User == 0 {
			return fail(d.ErrEligibility)
		}
		q = q.Where("(id IN (?) OR id IN (?))", db.Model(&d.Member{}).Select("group_id").Where("user_id=?", c.User), db.Model(&d.Intent{}).Select("group_id").Where("user_id=?", c.User)).Order("created_at DESC")
		if st := c.Query["status"]; st != "" {
			q = q.Where("status=?", st)
		}
		if role := c.Query["role"]; role == "leader" {
			q = q.Where("leader_id=?", c.User)
		} else if role == "member" {
			q = q.Where("leader_id<>?", c.User)
		}
		if e := q.Count(&total).Error; e != nil {
			return fail(e)
		}
		q = q.Offset((c.Page - 1) * c.Limit).Limit(c.Limit)
	}
	var list []d.Group
	if e := q.Find(&list).Error; e != nil {
		return fail(e)
	}
	for _, g := range list {
		a, found := campaigns[g.CampaignID]
		if c.Op == "public" && (!found || !publicGroup(g, a, f, c.Now) || !matches(c, g.Rules)) {
			continue
		}
		if !found {
			if e := db.First(&a, g.CampaignID).Error; e != nil {
				return fail(e)
			}
			campaigns[g.CampaignID] = a
		}
		row, e := s.view(db, c, g, a, f)
		if e != nil {
			return fail(e)
		}
		items = append(items, row)
	}
	result := M{"items": items, "total": total, "enabled": f.Enabled && f.Payout && !f.Frozen}
	if c.Op == "mine" {
		// Menu visibility is independent of eligibility, payout and historical records.
		result["mine_menu_visible"] = f.Enabled && (f.MineMenuEnabled == nil || *f.MineMenuEnabled)
	}
	return ok(result)
}
func (s *Store) invitationID(token string) (string, error) {
	id, sig, yes := strings.Cut(token, ".")
	if !yes || id == "" || s.Secret == "" || !hmac.Equal([]byte(sig), []byte(s.sign("invite", id))) {
		return "", d.ErrUnavailable
	}
	return id, nil
}

// A registration or a previous acceptance already identifies the invitation.
// Otherwise an existing account needs a signed link, the anonymous selection
// saved before login, or a currently public group. Browsing never binds a user.
// A paid/refunded order never restores eligibility. Only a released
// reservation with an actually canceled, unpaid order can start again.
func releasedUnpaid(db *gorm.DB, groupID string, uid, orderID uint) (bool, error) {
	var n int64
	err := db.Table("gb_members AS m").Joins("JOIN orders o ON o.id=m.order_id AND o.user_id=m.user_id").Where("m.group_id=? AND m.user_id=? AND m.order_id=? AND m.role='member' AND m.status='released' AND o.status='canceled' AND o.paid_at IS NULL AND o.deleted_at IS NULL", groupID, uid, orderID).Count(&n).Error
	return n == 1, err
}

func (s *Store) acceptIntent(db *gorm.DB, c app.Command, g d.Group) (d.Intent, error) {
	var in d.Intent
	if err := lock(db).Where("user_id=? AND group_id=?", c.User, g.ID).Order("created_at DESC,id DESC").Limit(1).Find(&in).Error; err != nil {
		return in, err
	}
	if in.ID != "" {
		if in.OrderID != 0 {
			allowed, err := releasedUnpaid(db, g.ID, c.User, in.OrderID)
			if err != nil {
				return in, err
			}
			if !allowed {
				return in, d.ErrEligibility
			}
			// Keep the original registration and attribution. The consumed
			// intention is immutable, so delayed checkout retries still
			// resolve their original order rather than the replacement.
			in.ID, in.Digest, in.OrderID = "", "", 0
			in.CreatedAt, in.ExpiresAt = c.Now, g.ExpiresAt
		}
		if !in.ExpiresAt.After(c.Now) {
			return in, d.ErrEligibility
		}
		return in, nil
	}
	if c.Form.Token != "" {
		if id, err := s.invitationID(c.Form.Token); err != nil || id != g.ID {
			return in, d.ErrUnavailable
		}
	} else if !c.Form.Visible && c.Cookie != "" {
		// Only a login redirect needs the cookie. An explicit plaza selection
		// must not inherit a private referral from an earlier visit.
		if err := lock(db).Where("digest=? AND group_id=? AND user_id=0", app.Hash(c.Cookie), g.ID).Limit(1).Find(&in).Error; err != nil {
			return in, err
		}
		if in.ID != "" && (!in.ExpiresAt.After(c.Now) || c.Now.Sub(in.CreatedAt) > 30*time.Minute) {
			return in, d.ErrUnavailable
		}
	}
	if in.ID == "" {
		in = d.Intent{GroupID: g.ID, Public: c.Form.Token == "", CreatedAt: c.Now, ExpiresAt: g.ExpiresAt}
	}
	in.UserID, in.ExistingUser = c.User, true
	return in, nil
}

func (s *Store) resolve(db *gorm.DB, c app.Command, f d.Controls) (app.Result, error) {
	public := c.ID != ""
	if c.Form.Token != "" {
		id, err := s.invitationID(c.Form.Token)
		if err != nil {
			return fail(err)
		}
		c.ID = id
		public = false
	} else if c.ID == "" {
		var in d.Intent
		if c.Cookie == "" || db.Where("digest=?", app.Hash(c.Cookie)).Take(&in).Error != nil || !in.ExpiresAt.After(c.Now) || c.Now.Sub(in.CreatedAt) > 30*time.Minute {
			return fail(d.ErrUnavailable)
		}
		c.ID = in.GroupID
		public = in.Public
		c.Form.Select = false
	}
	var g d.Group
	var a d.Campaign
	if db.Where("id=?", c.ID).Take(&g).Error != nil || !g.CanJoin(f, c.Now) || db.First(&a, g.CampaignID).Error != nil || public && !publicGroup(g, a, f, c.Now) {
		return fail(d.ErrUnavailable)
	}
	row, e := s.view(db, c, g, a, f)
	if e != nil {
		return fail(e)
	}
	out := app.Result{Body: row}
	if c.Form.Select {
		var prev d.Intent
		if c.Cookie != "" && db.Where("digest=? AND user_id=0", app.Hash(c.Cookie)).Take(&prev).Error == nil && c.Now.Sub(prev.CreatedAt) < 30*time.Minute && prev.GroupID == g.ID && prev.ExpiresAt.After(c.Now) && prev.Public == public {
			return out, nil
		}
		out.Cookie = nonce() + nonce()
		in := d.Intent{ID: nonce(), Digest: app.Hash(out.Cookie), GroupID: g.ID, CreatedAt: c.Now, ExpiresAt: g.ExpiresAt, Public: public}
		if e := db.Create(&in).Error; e != nil {
			return fail(e)
		}
	}
	return out, nil
}

// BindRegistration runs only on successful registration or identity-provider
// return. The auth callback supplies the account ID, never the browser.
func (s *Store) BindRegistration(cookie string, uid uint) error {
	if cookie == "" || uid == 0 {
		return nil
	}
	return s.DB.Transaction(func(tx *gorm.DB) error {
		var i d.Intent
		if e := lock(tx).Where("digest=? AND user_id=0", app.Hash(cookie)).Take(&i).Error; e != nil {
			return e
		}
		registered, e := activeUser(tx, uid, true)
		if e != nil || registered.Before(i.CreatedAt) || !registered.Before(i.ExpiresAt) || !time.Now().Before(i.ExpiresAt) || time.Since(i.CreatedAt) > 30*time.Minute {
			return d.ErrEligibility
		}
		var n int64
		if e := tx.Model(&d.Intent{}).Where("user_id=?", uid).Count(&n).Error; e != nil || n > 0 {
			return d.ErrEligibility
		}
		return tx.Model(&i).Update("user_id", uid).Error
	})
}
