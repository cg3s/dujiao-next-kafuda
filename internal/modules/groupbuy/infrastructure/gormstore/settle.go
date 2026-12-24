package gormstore

import (
	"errors"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"slices"
	"time"
)

func (s *Store) Tick(now time.Time) error {
	var ids []string
	if e := s.DB.Model(&d.Group{}).Where("status NOT IN ? AND next_check<=?", []string{"expired", "void", "review_closed"}, now.UTC()).Order("next_check,id").Limit(80).Pluck("id", &ids).Error; e != nil {
		return e
	}
	var failure error
	for _, id := range ids {
		err := s.DB.Transaction(func(tx *gorm.DB) error { return s.check(tx, id, now.UTC(), false, false) })
		if err != nil {
			failure = err
			// A failed credit rolled back both members. Retry later with the same references.
			s.DB.Model(&d.Group{}).Where("id=? AND next_check<=?", id, now.UTC()).Update("next_check", now.UTC().Add(5*time.Minute))
		}
	}
	return errors.Join(failure, s.DeliverNotices(now.UTC()))
}

func (s *Store) check(tx *gorm.DB, id string, now time.Time, forceVoid, closeUnpaid bool) error {
	var before, g d.Group
	if e := tx.Where("id=?", id).Take(&before).Error; e != nil {
		return e
	}
	if before.Status == "void" || before.Status == "expired" || before.Status == "review_closed" {
		return nil
	}
	var members []d.Member
	if e := tx.Where("group_id=? AND status<>?", id, "released").Order("order_id").Find(&members).Error; e != nil {
		return e
	}
	// Keep the same lock order as payment: order first, group second. Recheck
	// the generation so a concurrent reservation cannot drop out of the scan.
	checks := make(map[uint]evidence)
	for _, m := range members {
		v, e := evidenceFor(tx, m.OrderID, m.UserID, true)
		if e != nil && !isMissing(e) && !errors.Is(e, d.ErrEligibility) && !errors.Is(e, d.ErrReview) {
			return e
		}
		if e != nil {
			v.hold = true
		}
		checks[m.ID] = v
	}
	if e := lock(tx).Where("id=?", id).Take(&g).Error; e != nil {
		return e
	}
	if before.Version != g.Version {
		return d.ErrConflict
	}
	review := func(reason string) error { return saveGroup(tx, &g, "review", reason, now) }
	if g.CaseBy != 0 {
		if g.Reason != "" {
			return review(g.Reason)
		}
		return review("MANUAL_REVIEW")
	}
	if len(members) == 0 || len(members) != g.Count {
		return review("MEMBER_MISMATCH")
	}
	// A reserved or paid group must agree with its campaign ledger before
	// closing the reservation. Never try to repair a balance by issuing credit.
	if g.Spent > 0 || forceVoid {
		if e := budgetOK(tx, g.CampaignID); e != nil {
			return review("BUDGET_MISMATCH")
		}
	}
	if g.Spent > 0 {
		var n int64
		if e := tx.Table("wallet_transactions").Where("substr(reference,1,?)=?", len("gb:"+g.ID+":"), "gb:"+g.ID+":").Count(&n).Error; e != nil {
			return e
		}
		if int(n) != len(members) {
			return review("POST_REWARD_DIFFERENCE")
		}
		for _, m := range members {
			v := checks[m.ID]
			if v.refund || v.hold || v.PaidAt == nil || v.commission > 0 && m.Role == "member" || !walletMatches(tx, m) {
				return review("POST_REWARD_DIFFERENCE")
			}
			if m.Role == "member" && !m.RepeatBuyer {
				if err := first(tx, m.UserID, m.OrderID); err != nil {
					if errors.Is(err, d.ErrEligibility) || errors.Is(err, d.ErrReview) {
						return review("POST_REWARD_DIFFERENCE")
					}
					return err
				}
			}
		}
		return saveGroup(tx, &g, "rewarded", "", now)
	}
	if g.Status == "review" && !forceVoid && g.Reason != "PAYMENT_VERIFYING" {
		return review(g.Reason)
	}
	var latest time.Time
	pending, dispatched, waiting, disqualified := false, false, false, false
	var good []d.Member
	confirmedUnpaid := false
	for _, m := range members {
		v := checks[m.ID]
		if v.hold && !v.refund || v.child != m.ChildID || v.ProductID != g.Rules.ProductID || !slices.Contains(g.Rules.SKUs, v.SKU) || fen(v.TotalAmount) != m.Amount {
			return review("ORDER_MISMATCH")
		}
		if _, e := activeUser(tx, m.UserID, true); e != nil {
			return review("ACCOUNT_REVIEW")
		}
		if v.PaidAt == nil {
			if m.Role == "leader" {
				return review("ORDER_MISMATCH")
			}
			closed := m.DispatchedAt == nil || g.Rules.Mode == d.Platform && v.q.Stage == "closed" && v.q.UpstreamPaidAt == nil && !v.q.RefundHold
			if v.unpaidCanceled && !v.refund && m.DispatchedAt != nil && g.Rules.Mode != d.Platform {
				var err error
				closed, err = merchantPaymentClosed(tx, m.OrderID, m.PaymentID, closeUnpaid)
				if err != nil {
					return err
				}
				if closeUnpaid && closed {
					confirmedUnpaid = true
				}
			}
			if v.unpaidCanceled && !v.refund && closed {
				m.Status, m.Commission = "released", "void"
				if e := tx.Save(&m).Error; e != nil {
					return e
				}
				g.Count--
				continue
			}
			pending = true
			dispatched = dispatched || m.DispatchedAt != nil
			if now.After(g.ExpiresAt.Add(24 * time.Hour)) {
				if forceVoid {
					return d.ErrReview
				}
				return review("PAYMENT_VERIFYING")
			}
			continue
		}
		if m.Role == "member" {
			if m.DispatchedAt == nil || !m.DispatchedAt.Before(g.ExpiresAt) || v.commission != 0 || m.Commission != "held" || (!v.refund && (fen(v.OnlinePaidAmount) != m.Online || fen(v.WalletPaidAmount) != m.Wallet)) {
				return review("PAYMENT_MISMATCH")
			}
			if g.Rules.Mode == d.Platform {
				if v.q.CollectionMode != d.Platform || v.q.FirstDispatchAt == nil || !v.q.FirstDispatchAt.Before(g.ExpiresAt) {
					return review("PAYMENT_VERIFYING")
				}
			} else if !v.PaidAt.Before(g.ExpiresAt) || v.ExpiresAt != nil && v.PaidAt.After(*v.ExpiresAt) {
				if !v.verifiedClock {
					return review("PAYMENT_VERIFYING")
				}
				disqualified = true
			}
			// RepeatBuyer records verified paid history and permission at reservation.
			// The opening snapshot may predate that permission.
			if !m.RepeatBuyer {
				if e := first(tx, m.UserID, m.OrderID); e != nil {
					if !errors.Is(e, d.ErrEligibility) || g.Rules.Mode == d.Platform {
						return review("FIRST_ORDER_REVIEW")
					}
					disqualified = true
				}
			}
		}
		if v.refund {
			if g.Size == 2 {
				disqualified = true
			} else if m.Role == "leader" {
				return review("LEADER_REFUND")
			} else {
				m.Status, m.Commission = "released", "void"
				if e := tx.Save(&m).Error; e != nil {
					return e
				}
				g.Count--
				continue
			}
		}
		if !done(v.Status) || v.delivered.IsZero() {
			waiting = true
			m.Status = "awaiting_delivery"
		} else {
			if v.delivered.After(now) || v.delivered.Before(*v.PaidAt) {
				return review("DELIVERY_MISMATCH")
			}
			if m.DeliveredAt == nil {
				m.DeliveredAt = &v.delivered
			}
			if m.DeliveredAt.After(latest) {
				latest = *m.DeliveredAt
			}
			m.Status = "delivered"
		}
		if e := tx.Save(&m).Error; e != nil {
			return e
		}
		good = append(good, m)
	}
	if pending {
		if forceVoid {
			return d.ErrReview
		}
		next := "reserved"
		if dispatched {
			next = "payment_verifying"
		}
		if g.Count < g.Size && now.Before(g.ExpiresAt) {
			next = "open"
		}
		return saveGroup(tx, &g, next, "", now)
	}
	if closeUnpaid && !confirmedUnpaid {
		return d.ErrReview
	}
	if disqualified || forceVoid {
		return finish(tx, &g, good, checks, "void", now)
	}
	if now.Before(g.ExpiresAt) && (g.Size > 2 || g.Count < 2) {
		// A routine poll of an unchanged solo invitation must not invalidate
		// the version a support agent is reviewing in the order list.
		if g.Status == "open" && g.Reason == "" && g.Count == 1 && before.Count == 1 {
			return tx.Model(&g).Update("next_check", now.Add(time.Minute)).Error
		}
		return saveGroup(tx, &g, "open", "", now)
	}
	if len(good) < 2 {
		return finish(tx, &g, good, checks, "expired", now)
	}
	if waiting {
		// Do not void or refund a paid order here. Escalate unusually long
		// non-delivery for independent review instead of holding silently.
		if now.After(g.ExpiresAt.Add(7 * 24 * time.Hour)) {
			return review("DELIVERY_TIMEOUT")
		}
		return saveGroup(tx, &g, "awaiting_delivery", "", now)
	}
	cutoff := latest.Add(time.Duration(g.Rules.ConfirmHours) * time.Hour)
	g.ConfirmAt = &cutoff
	flags, e := controls(lock(tx))
	if e != nil {
		return e
	}
	if now.Before(cutoff) || flags.Frozen || !flags.Payout {
		return saveGroup(tx, &g, "confirming", "", now)
	}
	if err := budgetOK(tx, g.CampaignID); err != nil {
		return review("BUDGET_MISMATCH")
	}
	// Old groups were committed under per-order limits. New groups must
	// clear the aggregate floor with the orders remaining after refunds.
	if g.Rules.Fee == "" {
		if !g.Rules.ValidPricing() || g.Size != g.Rules.Size() || len(good) > g.Size {
			return review("MEMBER_MISMATCH")
		}
		var margin int64
		leaders := 0
		for _, member := range good {
			v := checks[member.ID]
			if v.cost <= 0 || (v.q.CollectionMode == d.Platform) != (g.Rules.Mode == d.Platform) {
				return review("ORDER_MISMATCH")
			}
			margin += v.margin()
			switch {
			case member.Role == "leader" && member.UserID == g.LeaderID:
				leaders++
				margin -= max(v.commission, member.CommissionAmount)
			case member.Role != "member" || member.UserID == g.LeaderID:
				return review("MEMBER_MISMATCH")
			}
		}
		if leaders != 1 {
			return review("MEMBER_MISMATCH")
		}
		if margin < g.Rules.RequiredMargin(len(good)) {
			return review("MARGIN_LOW")
		}
	}
	if s.Credit == nil {
		return review("WALLET_UNAVAILABLE")
	}
	l, m := g.Rules.Rewards(len(good))
	slices.SortFunc(good, func(a, b d.Member) int {
		if a.UserID < b.UserID {
			return -1
		}
		if a.UserID == b.UserID {
			return 0
		}
		return 1
	})
	var total int64
	for i := range good {
		member := &good[i]
		member.Reward = m
		if member.Role == "leader" {
			member.Reward = l
		}
		if i > 0 && member.UserID == good[i-1].UserID {
			return review("DUPLICATE_ACCOUNT")
		}
		member.WalletRef = g.Ref(member.UserID)
		var n int64
		if e := tx.Table("wallet_transactions").Where("reference=?", member.WalletRef).Count(&n).Error; e != nil {
			return e
		}
		if n != 0 {
			return review("WALLET_MISMATCH")
		}
		total += member.Reward
	}
	if total <= 0 || total > g.Reserved {
		return review("BUDGET_MISMATCH")
	}
	for i := range good {
		mem := &good[i]
		if e := s.Credit(tx, *mem); e != nil {
			return e
		}
		if !walletMatches(tx, *mem) {
			return d.ErrReview
		}
		if mem.Role == "member" {
			mem.Commission = "excluded"
		}
		mem.Status = "rewarded"
		if e := tx.Save(mem).Error; e != nil {
			return e
		}
	}
	g.Spent = total
	return finish(tx, &g, good, checks, "rewarded", now)
}
func budgetOK(tx *gorm.DB, id uint) error {
	var a d.Campaign
	if e := lock(tx).First(&a, id).Error; e != nil {
		return e
	}
	var sums struct{ Reserved, Spent int64 }
	if e := tx.Model(&d.Group{}).Select("COALESCE(SUM(reserved),0) AS reserved,COALESCE(SUM(spent),0) AS spent").Where("campaign_id=?", id).Scan(&sums).Error; e != nil {
		return e
	}
	if a.Reserved < 0 || a.Spent < 0 || a.Spent+a.Reserved > a.Budget || a.Reserved != sums.Reserved || a.Spent != sums.Spent {
		return d.ErrReview
	}
	return nil
}
func walletMatches(tx *gorm.DB, m d.Member) bool {
	var rows []struct{ Amount decimal.Decimal }
	e := tx.Table("wallet_transactions").Select("amount").Where("reference=? AND user_id=? AND order_id=? AND type=? AND direction=? AND currency=?", m.WalletRef, m.UserID, m.OrderID, "group_buy_reward", "in", "CNY").Find(&rows).Error
	return e == nil && len(rows) == 1 && fen(rows[0].Amount) == m.Reward
}
func finish(tx *gorm.DB, g *d.Group, ms []d.Member, checks map[uint]evidence, state string, now time.Time) error {
	if state != "rewarded" {
		for _, m := range ms {
			if m.Role == "member" && m.Commission == "held" {
				if e := releaseCommission(tx, &m, checks[m.ID], now); e != nil {
					return e
				}
				m.Reward = 0
				if e := tx.Save(&m).Error; e != nil {
					return e
				}
			}
		}
	}
	res := tx.Model(&d.Campaign{}).Where("id=? AND reserved>=? AND budget>=spent+reserved", g.CampaignID, g.Reserved).Updates(map[string]any{"reserved": gorm.Expr("reserved-?", g.Reserved), "spent": gorm.Expr("spent+?", g.Spent)})
	if res.Error != nil || res.RowsAffected != 1 {
		return d.ErrConflict
	}
	g.Reserved = 0
	return saveGroup(tx, g, state, "", now)
}
