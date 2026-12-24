package gormstore

import (
	"crypto/hmac"
	"fmt"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	cp "github.com/dujiao-next/internal/modules/groupbuy/contract"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"slices"
	"strconv"
	"strings"
	"time"
)

var _ cp.Checkout = (*Store)(nil)
var _ cp.OrderRoleDirectory = (*Store)(nil)

func amount(f int64) money.Amount { return money.FromDecimal(decimal.New(f, -2)) }
func (s *Store) Preview(p cp.Pricing) (*cp.Quote, error) {
	q, _, _, e := s.price(s.DB, p, false)
	if e != nil {
		return nil, cp.ErrRequote
	}
	return q, nil
}

// Reserve holds the group lock. Use the frozen contributions here so we
// never lock other orders in reverse order relative to settlement.
func memberMinimum(db *gorm.DB, g d.Group, gross, commission int64) (int64, error) {
	var members []d.Member
	if err := db.Select("user_id", "role", "margin").Where("group_id=? AND status<>?", g.ID, "released").Find(&members).Error; err != nil {
		return 0, err
	}
	if len(members) != g.Count || g.Size != g.Rules.Size() {
		return 0, cp.ErrRequote
	}
	var leader int64
	var others []int64
	for _, m := range members {
		switch {
		case m.Role == "leader" && m.UserID == g.LeaderID:
			leader = m.Margin
		case m.Role == "member" && m.UserID != g.LeaderID:
			others = append(others, m.Margin)
		default:
			return 0, cp.ErrRequote
		}
	}
	if len(others)+1 != g.Count {
		return 0, cp.ErrRequote
	}
	// An unsuccessful invitation falls back to an ordinary affiliate order.
	minimum := max(g.Rules.MemberMinimum(leader, others), commission)
	if g.Rules.Mode == d.Platform && g.Count+1 < g.Size && minimum < gross {
		// Limit wallet deductions so the next tiers remain attainable if
		// later buyers contribute the same gross margin before wallet use.
		for len(others)+2 < g.Size {
			others = append(others, gross)
		}
		minimum = max(minimum, min(gross, g.Rules.MemberMinimum(leader, others)))
	}
	return minimum, nil
}

func (s *Store) price(db *gorm.DB, p cp.Pricing, reserve bool) (*cp.Quote, d.Group, d.Member, error) {
	now := time.Now().UTC()
	var g d.Group
	var in d.Intent
	var a d.Campaign
	var m d.Member
	bad := func() (*cp.Quote, d.Group, d.Member, error) { return nil, g, m, cp.ErrRequote }
	if s.Secret == "" || p.Currency != "CNY" || p.UserID == 0 || p.Intent == "" || db.Where("id=? AND user_id=? AND accepted_at IS NOT NULL AND order_id=0", p.Intent, p.UserID).Take(&in).Error != nil || !in.ExpiresAt.After(now) {
		return bad()
	}
	q := db
	if reserve {
		q = lock(db)
	}
	if q.Where("id=?", in.GroupID).Take(&g).Error != nil || g.LeaderID == p.UserID || db.First(&a, g.CampaignID).Error != nil {
		return bad()
	}
	f, e := controls(db)
	r := g.Rules
	if e != nil || !g.CanJoin(f, now) || r.ProductID != p.ProductID || !slices.Contains(r.SKUs, p.SKUID) || (p.Mode == d.Platform) != (r.Mode == d.Platform) || p.HasDiscount && !r.Discounts {
		return bad()
	}
	if _, e = activeUser(db, p.UserID, reserve); e != nil || freeUser(db, p.UserID) != nil {
		return bad()
	}
	m.RepeatBuyer, e = memberEligibility(db, joinAudience(g, a, f, now, in), in)
	if e != nil {
		return bad()
	}
	if (in.ProfileID != 0 && p.AffiliateProfileID == nil) || (p.AffiliateProfileID != nil && *p.AffiliateProfileID != in.ProfileID) {
		return bad()
	}
	total, goods, cost := fen(p.Total.Decimal), fen(p.Goods.Decimal), max(fen(p.Cost.Decimal), fen(p.Floor.Decimal))
	if total <= 0 || goods <= 0 || cost <= 0 {
		return bad()
	}
	var balance struct{ Balance decimal.Decimal }
	if p.UseBalance {
		if db.Table("wallet_accounts").Select("balance").Where("user_id=?", p.UserID).Limit(1).Find(&balance).Error != nil {
			return bad()
		}
	}
	if in.ProfileID > 0 {
		m.Rate, m.CommissionAmount, m.ConfirmDays, e = commissionTerms(db, p.SKUID, goods)
		if e != nil {
			return bad()
		}
	}
	if !r.ValidPricing() {
		return bad()
	}
	var minimum int64
	if r.Fee == "" {
		minimum, e = memberMinimum(db, g, goods-cost, m.CommissionAmount)
		if e != nil {
			return bad()
		}
	}
	available := fen(balance.Balance)
	if p.FulfillmentType == "quefa_hosted" {
		available = min(available, max(0, total-fen(p.Floor.Decimal)))
	}
	estimate := func(fee int64) d.Estimate {
		if r.Fee != "" {
			_, reward, _ := r.Exposure()
			return r.Estimate(total, goods, cost, available, fee, max(reward, m.CommissionAmount))
		}
		return r.EstimateContribution(total, goods, cost, available, fee, minimum)
	}
	est := estimate(0)
	online := total - est.Team
	if online > 0 {
		var ch struct {
			ProviderType                            string
			FeeRate, FixedFee, MinAmount, MaxAmount decimal.Decimal
		}
		if p.ChannelID == 0 || db.Table("payment_channels").Select("provider_type,fee_rate,fixed_fee,min_amount,max_amount").Where("id=? AND is_active=? AND deleted_at IS NULL", p.ChannelID, true).Take(&ch).Error != nil {
			return bad()
		}
		if (ch.ProviderType == "quefa") != (p.Mode == d.Platform) || ch.FeeRate.IsNegative() || ch.FixedFee.IsNegative() || online < fen(ch.MinAmount) || ch.MaxAmount.IsPositive() && online > fen(ch.MaxAmount) {
			return bad()
		}
		m.Fee = fen(ch.FixedFee.Add(decimal.New(online, -2).Mul(ch.FeeRate).Shift(-2)))
		if p.Mode == d.Platform && (!ch.FeeRate.IsZero() || !ch.FixedFee.IsZero()) {
			return bad()
		}
		if !p.CustomerFeeEnabled {
			est = estimate(m.Fee)
		}
	}
	exp := now.Add(120 * time.Second).Unix()
	if reserve {
		raw, _, _ := strings.Cut(p.QuoteID, ".")
		exp, e = strconv.ParseInt(raw, 10, 64)
		if e != nil || exp <= now.Unix() || exp > now.Unix()+120 || !est.Eligible || !p.Confirmed {
			return bad()
		}
	}
	exp = min(exp, in.ExpiresAt.Unix(), g.ExpiresAt.Add(-2*time.Minute).Unix())
	_, base := r.Rewards(2)
	quote := &cp.Quote{Eligible: est.Eligible, RuleVersion: g.RuleVersion, Mode: p.Mode, Currency: p.Currency, Total: p.Total, ExpiresAt: time.Unix(exp, 0).UTC(), Ordinary: cp.Breakdown{Wallet: amount(est.Ordinary), Online: amount(total - est.Ordinary)}, Team: cp.Breakdown{Wallet: amount(est.Team), Online: amount(online), Reward: amount(base)}}
	if !est.Eligible {
		quote.Reason = "NOT_ELIGIBLE"
	}
	proof := []any{p.Intent, p.UserID, p.ProductID, p.SKUID, p.ChannelID, p.UseBalance, p.CustomerFeeEnabled, p.HasDiscount, p.MemberLevelID, goods, cost, m.Rate, m.ConfirmDays, m.Fee, quote}
	quote.QuoteID = fmt.Sprintf("%d.%s", exp, s.sign("quote", proof))
	if reserve && !hmac.Equal([]byte(p.QuoteID), []byte(quote.QuoteID)) {
		return bad()
	}
	m.Status, m.GroupID, m.UserID, m.Role = "reserved", g.ID, p.UserID, "member"
	m.ProfileID, m.Base, m.Commission, m.Reward = in.ProfileID, goods, "held", base
	m.RequestKey, m.Fingerprint = app.Hash(p.IdempotencyKey), p.Fingerprint
	m.Wallet, m.Online, m.ChannelID, m.UseBalance, m.Amount, m.Margin, m.CustomerFeeEnabled = est.Team, online, p.ChannelID, p.UseBalance, total, est.Margin, p.CustomerFeeEnabled
	return quote, g, m, nil
}
func (s *Store) FindCreated(uid uint, sel cp.Selection) (uint, error) {
	var in d.Intent
	if e := s.DB.Where("id=? AND user_id=? AND accepted_at IS NOT NULL", sel.Intent, uid).Take(&in).Error; e != nil {
		return 0, cp.ErrRequote
	}
	var v d.Member
	if e := s.DB.Where("user_id=? AND request_key=?", uid, app.Hash(sel.IdempotencyKey)).Limit(1).Find(&v).Error; e != nil {
		return 0, e
	}
	if v.ID > 0 && (v.OrderID != in.OrderID || v.Fingerprint != sel.Fingerprint) {
		return 0, cp.ErrRequote
	}
	if in.OrderID != 0 {
		// A fresh request key may retry the same submitted checkout, but
		// cannot silently substitute an old order for changed input.
		var created d.Member
		if err := s.DB.Where("order_id=? AND user_id=? AND role=?", in.OrderID, uid, "member").Take(&created).Error; err != nil || created.Fingerprint != sel.Fingerprint {
			return 0, cp.ErrRequote
		}
	}
	return in.OrderID, nil
}
func (s *Store) Reserve(raw any, p cp.Pricing, order, child uint) error {
	tx, ok := raw.(*gorm.DB)
	if !ok || tx == nil || order == 0 || child == 0 || p.IdempotencyKey == "" {
		return cp.ErrRequote
	}
	_, g, m, e := s.price(tx, p, true)
	if e != nil {
		return e
	}
	m.OrderID, m.ChildID = order, child
	if e := tx.Table("orders").Where("id=? AND user_id=?", order, p.UserID).Pluck("order_no", &m.OrderNo).Error; e != nil || m.OrderNo == "" {
		return cp.ErrRequote
	}
	if r := tx.Model(&d.Intent{}).Where("id=? AND order_id=0 AND user_id=? AND accepted_at IS NOT NULL", p.Intent, p.UserID).Update("order_id", order); r.Error != nil || r.RowsAffected != 1 {
		return cp.ErrRequote
	}
	if e := tx.Create(&m).Error; e != nil {
		return e
	}
	g.Count++
	status := "open"
	if g.Count == g.Size {
		status = "reserved"
	}
	return saveGroup(tx, &g, status, "", time.Now().UTC())
}
func (s *Store) Frozen(raw any, order uint) (*cp.Frozen, error) {
	db := s.DB
	if raw != nil {
		var ok bool
		db, ok = raw.(*gorm.DB)
		if !ok || db == nil {
			return nil, cp.ErrVerifying
		}
	}
	var m d.Member
	var g d.Group
	if e := db.Where("order_id=? AND role=?", order, "member").Take(&m).Error; e != nil {
		return nil, cp.ErrVerifying
	}
	if e := db.Where("id=?", m.GroupID).Take(&g).Error; e != nil {
		return nil, cp.ErrVerifying
	}
	mode := "agent_collect"
	if g.Rules.Mode == d.Platform {
		mode = d.Platform
	}
	verify := g.Status == "review" || g.Status == "review_closed" || m.Status == "released" || g.Status == "void" || g.Status == "expired" || m.DispatchedAt == nil && !time.Now().Before(g.ExpiresAt)
	if m.DispatchedAt == nil {
		f, err := controls(db)
		if err != nil {
			return nil, cp.ErrVerifying
		}
		verify = verify || f.Frozen || g.Rules.Mode == d.Platform && !f.Quefa
	}
	return &cp.Frozen{Mode: mode, PaymentID: m.PaymentID, ChannelID: m.ChannelID, UseBalance: m.UseBalance, Wallet: amount(m.Wallet), Online: amount(m.Online), Fee: amount(m.Fee), CustomerFeeEnabled: m.CustomerFeeEnabled, Verifying: verify}, nil
}
func (s *Store) Dispatch(raw any, order, payment uint, at time.Time) error {
	db, yes := raw.(*gorm.DB)
	if !yes || db == nil || payment == 0 {
		return cp.ErrVerifying
	}
	var m d.Member
	var g d.Group
	if e := db.Where("order_id=? AND role=?", order, "member").Take(&m).Error; e != nil {
		return cp.ErrVerifying
	}
	if e := lock(db).Where("id=?", m.GroupID).Take(&g).Error; e != nil || !at.Before(g.ExpiresAt) || !time.Now().Before(g.ExpiresAt) || !slices.Contains([]string{"open", "reserved", "payment_verifying"}, g.Status) {
		return cp.ErrVerifying
	}
	flags, err := controls(lock(db))
	if err != nil || flags.Frozen || g.Rules.Mode == d.Platform && !flags.Quefa {
		return cp.ErrVerifying
	}
	r := db.Model(&d.Member{}).Where("id=? AND payment_id=0 AND status=?", m.ID, "reserved").Updates(map[string]any{"payment_id": payment, "dispatched_at": at.UTC(), "status": "payment_verifying"})
	if r.Error != nil || r.RowsAffected != 1 {
		return cp.ErrVerifying
	}
	if g.Count == g.Size {
		return saveGroup(db, &g, "payment_verifying", "", at)
	}
	return event(db, g, 0, "dispatch", "")
}

// OrderRoles resolves group-buy membership roles ("leader" or "member") for the given parent order IDs.
func (s *Store) OrderRoles(orderIDs []uint) (map[uint]string, error) {
	roles := make(map[uint]string, len(orderIDs))
	if s == nil || s.DB == nil || len(orderIDs) == 0 {
		return roles, nil
	}
	type orderRoleRow struct {
		OrderID uint   `gorm:"column:order_id"`
		Role    string `gorm:"column:role"`
	}
	var rows []orderRoleRow
	if err := s.DB.Table("gb_members").Select("order_id, role").Where("order_id IN ?", orderIDs).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.OrderID == 0 {
			continue
		}
		if row.Role == "leader" || row.Role == "member" {
			roles[row.OrderID] = row.Role
		}
	}
	return roles, nil
}
