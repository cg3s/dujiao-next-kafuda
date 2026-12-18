package ticketsources

import (
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	coupon "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	lottery "github.com/dujiao-next/internal/modules/lottery/infrastructure/gormstore"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	wallet "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
)

func couponState(c coupondomain.Coupon, now time.Time) string {
	switch {
	case c.UsageLimit > 0 && c.UsedCount >= c.UsageLimit:
		return "used"
	case !c.IsActive:
		return "disabled"
	case c.EndsAt != nil && now.After(*c.EndsAt):
		return "expired"
	case c.StartsAt != nil && now.Before(*c.StartsAt):
		return "pending"
	default:
		return "available"
	}
}

func (d Reader) draws(q contract.SourceQuery) (contract.SourcePage, error) {
	rows, total, err := lottery.New(d.DB).SupportRecords(q.UserID, q.ID, q.Reference, q.Page, q.PageSize)
	out := contract.SourcePage{Total: total, Items: []contract.Source{}}
	if err != nil || len(rows) == 0 {
		return out, err
	}
	var ids []uint
	var refs []string
	for _, row := range rows {
		if row.PrizeType == lotterydomain.PrizeTypeCoupon && row.CouponID != nil {
			ids = append(ids, *row.CouponID)
		}
		if row.PrizeType == lotterydomain.PrizeTypeWalletBalance {
			refs = append(refs, "lottery:"+row.RecordNo)
		}
	}
	coupons, err := coupon.New(d.DB).ListByIDs(ids)
	if err != nil {
		return out, err
	}
	owned := map[uint]coupondomain.Coupon{}
	for _, c := range coupons {
		if c.OwnerUserID == q.UserID && c.SourceType == constants.CouponSourceLotteryReward {
			owned[c.ID] = c
		}
	}
	txns, err := wallet.New(d.DB).SupportTransactions(q.UserID, nil, refs)
	if err != nil {
		return out, err
	}
	credited := map[string]money.Amount{}
	for _, txn := range txns {
		if txn.Type == constants.WalletTxnTypeLotteryReward && txn.Direction == constants.WalletTxnDirectionIn {
			credited[txn.Reference] = txn.Amount
		}
	}
	now := time.Now().UTC()
	for _, row := range rows {
		title := ""
		for _, lang := range []string{constants.LocaleZhCN, constants.LocaleZhTW, constants.LocaleEnUS} {
			if name, ok := row.PrizeNameJSON[lang].(string); ok && strings.TrimSpace(name) != "" {
				title = name
				break
			}
		}
		r := source(q, row.ID, row.RecordNo, title, row.Status, row.CreatedAt)
		field(&r, "campaign_id", number(row.CampaignID))
		field(&r, "prize_type", row.PrizeType)
		switch row.PrizeType {
		case lotterydomain.PrizeTypeWalletBalance:
			field(&r, "amount", amount(row.RewardAmount, row.RewardCurrency))
			field(&r, "credited_amount", amount(credited["lottery:"+row.RecordNo], row.RewardCurrency))
		case lotterydomain.PrizeTypeCoupon:
			if row.CouponID != nil {
				if c, ok := owned[*row.CouponID]; ok {
					field(&r, "coupon_status", couponState(c, now))
					timestamp(&r, "expires_at", c.EndsAt)
				}
			}
		}
		out.Items = append(out.Items, r)
	}
	return out, nil
}

type chances struct{ total, used, revoked, remaining int }

func (c *chances) add(g lotterydomain.Grant, now time.Time) {
	c.total += g.TotalChances
	c.used += g.UsedChances
	c.revoked += g.RevokedChances
	if g.ExpiresAt == nil || g.ExpiresAt.After(now) {
		c.remaining += g.Remaining()
	}
}

func (c chances) show(r *contract.Source) {
	field(r, "total_chances", strconv.Itoa(c.total))
	field(r, "used_chances", strconv.Itoa(c.used))
	field(r, "revoked_chances", strconv.Itoa(c.revoked))
	field(r, "remaining_chances", strconv.Itoa(c.remaining))
}

func (d Reader) grants(q contract.SourceQuery) (contract.SourcePage, error) {
	rows, total, err := lottery.New(d.DB).SupportGrants(q.UserID, q.ID, q.Page, q.PageSize)
	out := contract.SourcePage{Total: total, Items: []contract.Source{}}
	if err != nil {
		return out, err
	}
	now := time.Now().UTC()
	for _, row := range rows {
		var count chances
		count.add(row.Grant, now)
		status := "available"
		switch {
		case row.Remaining() == 0 && row.RevokedChances > 0:
			status = "revoked"
		case row.Remaining() == 0:
			status = "exhausted"
		case count.remaining == 0:
			status = "expired"
		}
		r := source(q, row.ID, "", "", status, row.CreatedAt)
		field(&r, "campaign_id", number(row.CampaignID))
		field(&r, "source", row.Source)
		field(&r, "order_no", row.OrderNo)
		count.show(&r)
		timestamp(&r, "expires_at", row.ExpiresAt)
		out.Items = append(out.Items, r)
	}
	return out, nil
}

// Query order records even when zero grants exist. A missing chance is one
// of the reasons for opening the ticket. Never call the live checkout service.
func (d Reader) lotteryOrders(q contract.SourceQuery) (contract.SourcePage, error) {
	out := contract.SourcePage{Items: []contract.Source{}}
	if d.Orders == nil {
		return out, nil
	}
	scope := ordercontract.TenantScope{}
	var orders []orderdomain.Order
	var err error
	if q.Reference != "" || q.ID != 0 {
		var row *orderdomain.Order
		if q.ID != 0 {
			row, err = d.Orders.GetByIDAndUserScoped(q.ID, q.UserID, scope)
		} else {
			row, err = d.Orders.GetByOrderNoAndUserScoped(q.Reference, q.UserID, scope)
		}
		if err != nil || row == nil || q.Reference != "" && row.OrderNo != q.Reference {
			return out, err
		}
		orders = []orderdomain.Order{*row}
		out.Total = 1
	} else {
		orders, out.Total, err = d.Orders.ListByUserScoped(ordercontract.ListFilter{UserID: q.UserID, Page: q.Page, PageSize: q.PageSize}, scope)
		if err != nil {
			return out, err
		}
	}
	refs := make([]string, 0, len(orders))
	for _, o := range orders {
		refs = append(refs, "order:"+number(o.ID))
	}
	grants, err := lottery.New(d.DB).SupportOrderGrants(q.UserID, refs)
	if err != nil {
		return out, err
	}
	now := time.Now().UTC()
	totals := map[string]chances{}
	for _, g := range grants {
		count := totals[g.SourceRef]
		count.add(g, now)
		totals[g.SourceRef] = count
	}
	for i, o := range orders {
		r := source(q, o.ID, o.OrderNo, "", o.Status, o.CreatedAt)
		field(&r, "amount", amount(o.TotalAmount, o.Currency))
		timestamp(&r, "paid_at", o.PaidAt)
		totals[refs[i]].show(&r)
		out.Items = append(out.Items, r)
	}
	return out, nil
}
