package gormstore

import (
	"slices"
	"time"

	"github.com/dujiao-next/internal/constants"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type metricOrder struct {
	ID, UserID, Referrer                                            uint
	Status, Currency                                                string
	PaidAt                                                          time.Time
	DeletedAt, Verified, UpstreamPaid                               *time.Time
	TotalAmount, InvoiceFeeAmount, OnlinePaidAmount, RefundedAmount decimal.Decimal
	CollectionMode, PaymentEvidenceIssue, Stage                     string
	UpstreamMerchantMargin                                          *decimal.Decimal
}

func (o metricOrder) isRefunded() bool {
	return o.RefundedAmount.IsPositive() || o.Status == constants.OrderStatusRefunded || o.Status == constants.OrderStatusPartiallyRefunded || o.PaymentEvidenceIssue == "ordinary_refund"
}

func (o metricOrder) complete() bool {
	return o.DeletedAt == nil && o.Currency == "CNY" && done(o.Status) && !o.isRefunded() &&
		(o.CollectionMode != d.Platform || o.Verified != nil && o.UpstreamPaid != nil && o.PaymentEvidenceIssue == "" && o.Stage == "succeeded")
}

func (s *Store) metrics(db *gorm.DB, c app.Command) (app.Result, error) {
	var campaign d.Campaign
	id := num(c.ID)
	if id == 0 {
		return fail(d.ErrInvalid)
	}
	if err := db.Take(&campaign, id).Error; err != nil {
		if isMissing(err) {
			return fail(d.ErrUnavailable)
		}
		return fail(err)
	}
	out := M{"lift_per_100": nil, "acquisition_cost": nil, "contribution": nil}
	var observations []d.Observation
	if err := db.Where("campaign_id=?", id).Find(&observations).Error; err != nil {
		return fail(err)
	}
	leaders := map[uint]d.Observation{}
	shares := map[uint]bool{}
	eligible, control, exposed := 0, 0, 0
	for _, v := range observations {
		switch v.Action {
		case "eligible", "control":
			leaders[v.UserID] = v
			if v.Action == "eligible" {
				eligible++
			} else {
				control++
			}
		case "copy", "poster":
			shares[v.UserID] = true
		case "exposed":
			exposed++
		}
	}
	out["eligible"], out["control"], out["exposed"], out["shared"] = eligible, control, exposed, len(shares)
	var groups struct{ Opened, Confirming int64 }
	if err := db.Model(&d.Group{}).Where("campaign_id=?", id).
		Select("COUNT(*) AS opened, COUNT(CASE WHEN status='confirming' THEN 1 END) AS confirming").Scan(&groups).Error; err != nil {
		return fail(err)
	}
	out["opened"], out["confirming"] = groups.Opened, groups.Confirming
	var visits struct{ Anonymous, Accounts, Registered int64 }
	if err := db.Table("gb_intents i").Joins("JOIN gb_groups g ON g.id=i.group_id").Where("g.campaign_id=?", id).
		Select(`COUNT(CASE WHEN i.user_id=0 THEN 1 END) AS anonymous,
			COUNT(DISTINCT NULLIF(i.user_id,0)) AS accounts,
			COUNT(DISTINCT CASE WHEN NOT i.existing_user THEN NULLIF(i.user_id,0) END) AS registered`).Scan(&visits).Error; err != nil {
		return fail(err)
	}
	out["visitors"], out["registered"] = visits.Anonymous+visits.Accounts, visits.Registered
	// A group status is not a wallet receipt. Require the original reference,
	// beneficiary, order, direction, currency and exact amount.
	var credits []struct {
		Reward int64
		Amount decimal.Decimal
	}
	if err := db.Table("gb_members m").Joins("JOIN gb_groups g ON g.id=m.group_id").
		Joins("JOIN wallet_transactions w ON w.reference=m.wallet_ref AND w.order_id=m.order_id AND w.user_id=m.user_id").
		Where("g.campaign_id=? AND m.wallet_ref<>'' AND m.reward>0 AND w.type='group_buy_reward' AND w.direction='in' AND w.currency='CNY' AND w.deleted_at IS NULL", id).
		Select("m.reward,w.amount").Scan(&credits).Error; err != nil {
		return fail(err)
	}
	var spent int64
	rewarded := 0
	for _, row := range credits {
		if row.Amount.Equal(decimal.New(row.Reward, -2)) {
			spent += row.Reward
			rewarded++
		}
	}
	out["rewarded"], out["spent"] = rewarded, d.Yuan(spent)

	type member struct {
		OrderID, LeaderID, UserID uint
		DeliveredAt               *time.Time
	}
	memberQuery := db.Table("gb_members m").Joins("JOIN gb_groups g ON g.id=m.group_id").Where("g.campaign_id=? AND m.role='member'", id)
	var members []member
	if err := memberQuery.Select("m.order_id,m.user_id,g.leader_id,m.delivered_at").Scan(&members).Error; err != nil {
		return fail(err)
	}
	byOrder := map[uint]member{}
	for _, m := range members {
		byOrder[m.OrderID] = m
	}
	history, err := metricHistory(db, campaign, c.Now)
	if err != nil {
		return fail(err)
	}
	paid, delivered, refunds := map[uint]bool{}, map[uint]bool{}, map[uint]bool{}
	acquired := map[uint]metricOrder{}
	controlOrders := map[uint]bool{}
	repeat7, repeat30 := 0, 0
	for uid, orders := range history {
		// Refunded and soft-deleted historical payments still consume first purchase.
		// A delayed platform callback may reverse local order; unknown times cannot win a tie.
		unknown := false
		for i := range orders {
			o := &orders[i]
			if o.CollectionMode == d.Platform {
				if o.Verified == nil || o.UpstreamPaid == nil {
					unknown = true
					continue
				}
				o.PaidAt = *o.UpstreamPaid
			}
			if m, yes := byOrder[o.ID]; yes && uid == m.UserID {
				paid[uid] = true
				if done(o.Status) || m.DeliveredAt != nil {
					delivered[uid] = true
				}
				if o.isRefunded() {
					refunds[uid] = true
				}
			}
		}
		if unknown {
			continue
		}
		slices.SortFunc(orders, func(a, b metricOrder) int { return a.PaidAt.Compare(b.PaidAt) })
		first := orders[0]
		if !first.complete() || first.PaidAt.Before(campaign.StartsAt) || !first.PaidAt.Before(campaign.EndsAt) ||
			len(orders) > 1 && first.PaidAt.Unix() == orders[1].PaidAt.Unix() {
			continue
		}
		leader := first.Referrer
		if m, yes := byOrder[first.ID]; yes {
			if uid != m.UserID || leader != 0 && leader != m.LeaderID {
				continue
			}
			leader = m.LeaderID
		}
		observed, ok := leaders[leader]
		if !ok || leader == uid || first.PaidAt.Before(observed.CreatedAt) {
			continue
		}
		acquired[first.ID] = first
		if observed.Action == "control" {
			controlOrders[first.ID] = true
			continue
		}
		for _, next := range orders[1:] {
			if !next.complete() {
				continue
			}
			delta := next.PaidAt.Sub(first.PaidAt)
			if delta <= 7*24*time.Hour {
				repeat7++
			}
			if delta <= 30*24*time.Hour {
				repeat30++
			}
			break
		}
	}
	n, base := len(acquired)-len(controlOrders), len(controlOrders)
	out["paid"], out["delivered"], out["refunded"] = len(paid), len(delivered), len(refunds)
	out["attributed"], out["control_attributed"], out["repeat_7d"], out["repeat_30d"] = n, base, repeat7, repeat30
	if eligible == 0 || control == 0 {
		return ok(out)
	}
	e, cnt := decimal.NewFromInt(int64(eligible)), decimal.NewFromInt(int64(control))
	difference := decimal.NewFromInt(int64(n)).Mul(cnt).Sub(decimal.NewFromInt(int64(base)).Mul(e))
	out["lift_per_100"] = difference.Shift(2).Div(e.Mul(cnt)).StringFixed(2)
	if difference.IsPositive() {
		out["acquisition_cost"] = decimal.New(spent, -2).Mul(cnt).Div(difference).StringFixed(2)
	}
	net, known, err := metricMargins(db, acquired)
	if err != nil {
		return fail(err)
	}
	if known {
		test, baseline := int64(0), int64(0)
		for id, margin := range net {
			if controlOrders[id] {
				baseline += margin
			} else {
				test += margin
			}
		}
		out["contribution"] = decimal.New(test-spent, -2).Sub(decimal.New(baseline, -2).Mul(e).Div(cnt)).StringFixed(2)
	}
	return ok(out)
}

// Identify relevant buyers by campaign membership or ordinary referral, then
// fetch their full paid history in one read. A prior refunded first order must
// never let a repeat buyer appear as a newly acquired customer.
func metricHistory(db *gorm.DB, a d.Campaign, now time.Time) (map[uint][]metricOrder, error) {
	members := db.Table("gb_members m").Select("m.user_id").Joins("JOIN gb_groups g ON g.id=m.group_id").Where("g.campaign_id=? AND m.role='member'", a.ID)
	referred := db.Table("orders r").Select("r.user_id").Joins("JOIN affiliate_profiles p ON p.id=r.affiliate_profile_id").
		Joins("JOIN gb_observations b ON b.user_id=p.user_id").Where("b.campaign_id=? AND b.action IN ('eligible','control') AND r.parent_id IS NULL AND r.paid_at>=?", a.ID, a.StartsAt.UTC().Add(-24*time.Hour))
	q := db.Table("orders o").Joins("LEFT JOIN affiliate_profiles p ON p.id=o.affiliate_profile_id").
		Where("o.parent_id IS NULL AND o.reseller_id IS NULL AND o.user_id>0 AND o.total_amount>0 AND o.paid_at IS NOT NULL").
		Where("(o.user_id IN (?) OR o.user_id IN (?))", members, referred)
	fields := "o.id,o.user_id,o.paid_at,o.deleted_at,o.status,o.currency,o.total_amount,o.invoice_fee_amount,o.online_paid_amount,o.refunded_amount,p.user_id AS referrer"
	if db.Migrator().HasTable("quefa_orders") {
		q = q.Joins("LEFT JOIN quefa_orders q ON q.parent_order_id=o.id AND q.collection_mode=?", d.Platform)
		fields += ",q.collection_mode,q.payment_verified_at AS verified,q.upstream_paid_at AS upstream_paid,q.upstream_merchant_margin,q.payment_evidence_issue,q.stage"
	}
	var orders []metricOrder
	if err := q.Select(fields).Scan(&orders).Error; err != nil {
		return nil, err
	}
	history := map[uint][]metricOrder{}
	for _, o := range orders {
		// SQLite compares timestamp text (including local offsets). Keep SQL
		// bounds coarse and decide both cutoffs using the actual instants.
		if !now.IsZero() && o.PaidAt.After(now) {
			continue
		}
		history[o.UserID] = append(history[o.UserID], o)
	}
	return history, nil
}

// Compute contribution in fen in bounded batches. The platform's verified
// margin already excludes supply and wallet deductions.
func metricMargins(db *gorm.DB, acquisitions map[uint]metricOrder) (map[uint]int64, bool, error) {
	net := map[uint]int64{}
	ids := make([]uint, 0, len(acquisitions))
	for id, o := range acquisitions {
		ids = append(ids, id)
		net[id] = fen(o.TotalAmount.Sub(o.InvoiceFeeAmount))
		if o.CollectionMode == d.Platform {
			if o.UpstreamMerchantMargin == nil {
				return nil, false, nil
			}
			net[id] = fen(o.UpstreamMerchantMargin.Sub(o.InvoiceFeeAmount))
		}
	}
	for batch := range slices.Chunk(ids, 400) {
		var costs []struct {
			Root      uint
			CostPrice decimal.Decimal
			Quantity  int64
		}
		if err := db.Table("orders o").Joins("JOIN order_items i ON i.order_id=o.id").
			Where("(o.id IN ? OR o.parent_id IN ?) AND o.deleted_at IS NULL AND i.deleted_at IS NULL", batch, batch).
			Select("COALESCE(o.parent_id,o.id) AS root,i.cost_price,i.quantity").Scan(&costs).Error; err != nil {
			return nil, false, err
		}
		costed := map[uint]bool{}
		for _, i := range costs {
			if acquisitions[i.Root].CollectionMode == d.Platform {
				continue
			}
			if !i.CostPrice.IsPositive() || i.Quantity <= 0 {
				return nil, false, nil
			}
			costed[i.Root] = true
			net[i.Root] -= fen(i.CostPrice) * i.Quantity
		}
		var fees []struct {
			OrderID                  uint
			FeePolicy, ExceptionCode string
			FeeAmount                decimal.Decimal
		}
		if err := db.Table("payments").Select("order_id,fee_policy,fee_amount,exception_code").
			Where("order_id IN ? AND status=? AND deleted_at IS NULL", batch, constants.PaymentStatusSuccess).Scan(&fees).Error; err != nil {
			return nil, false, err
		}
		paid := map[uint]bool{}
		for _, f := range fees {
			if paid[f.OrderID] || f.ExceptionCode != "" {
				return nil, false, nil
			}
			paid[f.OrderID] = true
			if f.FeePolicy == constants.PaymentFeePolicyMerchantAbsorbed {
				net[f.OrderID] -= fen(f.FeeAmount)
			}
		}
		for _, id := range batch {
			o := acquisitions[id]
			if o.CollectionMode != d.Platform && (!costed[id] || o.OnlinePaidAmount.IsPositive() && !paid[id]) {
				return nil, false, nil
			}
		}
		var commissions []struct {
			Root             uint
			CommissionAmount decimal.Decimal
		}
		if err := db.Table("orders o").Joins("JOIN affiliate_commissions c ON c.order_id=o.id").
			Where("(o.id IN ? OR o.parent_id IN ?) AND c.status<>?", batch, batch, constants.AffiliateCommissionStatusRejected).
			Select("COALESCE(o.parent_id,o.id) AS root,c.commission_amount").Scan(&commissions).Error; err != nil {
			return nil, false, err
		}
		for _, row := range commissions {
			net[row.Root] -= fen(row.CommissionAmount)
		}
	}
	return net, true, nil
}
