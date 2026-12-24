package gormstore

import (
	"github.com/dujiao-next/internal/constants"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"slices"
	"time"
)

type parent struct {
	ID, UserID                                                                        uint
	OrderNo, Status, Currency                                                         string
	ParentID, ResellerID, AffiliateProfileID                                          *uint
	PaidAt, DeletedAt, ExpiresAt                                                      *time.Time
	TotalAmount, WalletPaidAmount, OnlinePaidAmount, RefundedAmount, InvoiceFeeAmount decimal.Decimal
	UpdatedAt                                                                         time.Time
}

const orderCols = "id,user_id,order_no,status,parent_id,reseller_id,affiliate_profile_id,currency,paid_at,expires_at,deleted_at,total_amount,wallet_paid_amount,online_paid_amount,refunded_amount,invoice_fee_amount,updated_at"

type item struct {
	ProductID                                                                                                       uint
	SKU                                                                                                             uint `gorm:"column:sku_id"`
	Quantity                                                                                                        int
	TotalPrice, CouponDiscount, CostPrice, MemberDiscount, EnterpriseDiscount, PromotionDiscount, WholesaleDiscount decimal.Decimal
	FulfillmentType                                                                                                 string
}
type upstream struct {
	Stage, CollectionMode, PaymentEvidenceIssue, ExceptionCode, ProcurementRefundRef   string
	OrderID, ParentOrderID                                                             uint
	SaleAmount, CostFloorAmount                                                        decimal.Decimal
	UpstreamSupplyAmount, UpstreamMerchantMargin                                       *decimal.Decimal
	PaymentVerifiedAt, UpstreamPaidAt, UpstreamExpiresAt, CompletedAt, FirstDispatchAt *time.Time
	Paused, RefundHold, CreateDispatched                                               bool
}
type evidence struct {
	parent
	item
	child                         uint
	delivered                     time.Time
	q                             upstream
	cost, goods, fee, commission  int64
	refund, hold                  bool
	verifiedClock, unpaidCanceled bool
}

func activeUser(db *gorm.DB, id uint, exclusive bool) (time.Time, error) {
	var v struct{ CreatedAt time.Time }
	if exclusive {
		db = lock(db)
	}
	if id == 0 || db.Table("users").Select("created_at").Where("id=? AND status=? AND deleted_at IS NULL", id, constants.UserStatusActive).Take(&v).Error != nil {
		return time.Time{}, d.ErrEligibility
	}
	return v.CreatedAt, nil
}

// Refunds and soft deletes do not restore first-purchase eligibility.
func paidOrders(db *gorm.DB, uid uint) *gorm.DB {
	return db.Table("orders").Where("user_id=? AND parent_id IS NULL AND reseller_id IS NULL AND paid_at IS NOT NULL AND total_amount>0", uid)
}

// Recheck on every quote and reservation, since an account can pay for
// another order between accepting the invitation and submitting this one.
func memberEligibility(db *gorm.DB, r d.MemberAudience, in d.Intent) (bool, error) {
	var prior struct{ ID uint }
	if err := paidOrders(db, in.UserID).Select("id").Limit(1).Find(&prior).Error; err != nil {
		return false, err
	}
	if prior.ID != 0 {
		if !r.ExistingPaid {
			return false, d.ErrExistingPaid
		}
		return true, nil
	}
	if in.ExistingUser && !r.ExistingUnpaid {
		return false, d.ErrExistingUnpaid
	}
	return false, nil
}

// A local expiry is not provider confirmation. Only release a dispatched
// merchant seat when the exact attempt and every other attempt are terminal
// with no successful receipt or unresolved exception.
func merchantPaymentClosed(db *gorm.DB, order, payment uint, independentlyVerified bool) (bool, error) {
	if payment == 0 {
		return false, nil
	}
	var rows []struct {
		ID                                            uint
		Status, ExceptionCode                         string
		PaidAt, ProviderPaidAt, CallbackAt, ExpiredAt *time.Time
	}
	if err := db.Table("payments").Select("id,status,exception_code,paid_at,provider_paid_at,callback_at,expired_at").Where("order_id=? AND COALESCE(invoice_reissue_no,'')=''", order).Find(&rows).Error; err != nil {
		return false, err
	}
	matched := false
	for _, p := range rows {
		if p.ID == payment {
			matched = true
		}
		if p.PaidAt != nil || p.ProviderPaidAt != nil || p.ExceptionCode != "" {
			return false, nil
		}
		if p.Status != constants.PaymentStatusFailed && p.Status != constants.PaymentStatusExpired {
			return false, nil
		}
		// The explicit two-admin resolution is the only path for a
		// provider without a terminal failure/expiry notification.
		if !independentlyVerified && (p.CallbackAt == nil || p.Status == constants.PaymentStatusExpired && (p.ExpiredAt == nil || p.CallbackAt.Before(*p.ExpiredAt))) {
			return false, nil
		}
	}
	return matched, nil
}

func first(db *gorm.DB, uid, order uint) error {
	var list []struct {
		ID     uint
		PaidAt time.Time
	}
	e := paidOrders(db, uid).Select("id,paid_at").Order("paid_at,id").Find(&list).Error
	if e != nil {
		return e
	}
	// Payment callbacks may arrive after fulfillment. Resolve ranking against
	// the verified upstream payment clock before comparing competing orders.
	if len(list) > 1 {
		ids := make([]uint, len(list))
		for i := range list {
			ids[i] = list[i].ID
		}
		// Merchant callbacks retain the provider clock in payments.paid_at.
		var payments []struct {
			OrderID                uint
			PaidAt, ProviderPaidAt *time.Time
		}
		if err := db.Table("payments").Select("order_id,paid_at,provider_paid_at").Where("order_id IN ? AND status=? AND COALESCE(exception_code,'')='' AND COALESCE(invoice_reissue_no,'')='' AND deleted_at IS NULL", ids, constants.PaymentStatusSuccess).Find(&payments).Error; err != nil {
			return err
		}
		times := map[uint]time.Time{}
		for _, p := range payments {
			if p.ProviderPaidAt != nil {
				p.PaidAt = p.ProviderPaidAt
			}
			if p.PaidAt == nil {
				continue
			}
			if _, exists := times[p.OrderID]; exists {
				return d.ErrReview
			}
			times[p.OrderID] = *p.PaidAt
		}
		for i := range list {
			if at, ok := times[list[i].ID]; ok {
				list[i].PaidAt = at
			}
		}
		if db.Migrator().HasTable("quefa_orders") {
			var rows []struct {
				ParentOrderID                     uint
				UpstreamPaidAt, PaymentVerifiedAt *time.Time
			}
			if err := db.Table("quefa_orders").Select("parent_order_id,upstream_paid_at,payment_verified_at").Where("parent_order_id IN ? AND collection_mode=?", ids, d.Platform).Find(&rows).Error; err != nil {
				return err
			}
			upstreamTimes := map[uint]time.Time{}
			for _, r := range rows {
				if r.UpstreamPaidAt == nil || r.PaymentVerifiedAt == nil {
					return d.ErrReview
				}
				upstreamTimes[r.ParentOrderID] = *r.UpstreamPaidAt
			}
			for i := range list {
				if at, ok := upstreamTimes[list[i].ID]; ok {
					list[i].PaidAt = at
				}
			}
		}
		slices.SortStableFunc(list, func(a, b struct {
			ID     uint
			PaidAt time.Time
		}) int {
			return a.PaidAt.Compare(b.PaidAt)
		})
	}
	if len(list) > 1 && list[0].PaidAt.Unix() == list[1].PaidAt.Unix() {
		return d.ErrReview
	}
	if len(list) == 0 || list[0].ID != order {
		return d.ErrEligibility
	}
	return nil
}
func done(s string) bool {
	return s == constants.OrderStatusDelivered || s == constants.OrderStatusCompleted
}
func refunded(o parent) bool {
	return o.Status == constants.OrderStatusRefunded || o.Status == constants.OrderStatusPartiallyRefunded || o.RefundedAmount.IsPositive()
}

// Only read columns used in the decision. In particular fulfillment payloads
// and payment credentials must never be copied to a group record or audit log.
func evidenceFor(db *gorm.DB, id, uid uint, exclusive bool) (evidence, error) {
	var v evidence
	q := db
	if exclusive {
		q = lock(db)
	}
	if e := q.Table("orders").Select(orderCols).Where("id=? AND user_id=? AND parent_id IS NULL AND reseller_id IS NULL AND deleted_at IS NULL", id, uid).Take(&v.parent).Error; e != nil {
		return v, e
	}
	if v.Currency != "CNY" || !v.TotalAmount.IsPositive() {
		return v, d.ErrEligibility
	}
	var kids []parent
	if e := q.Table("orders").Select(orderCols).Where("parent_id=?", id).Order("id").Limit(2).Find(&kids).Error; e != nil {
		return v, e
	}
	if len(kids) != 1 || kids[0].UserID != uid || kids[0].DeletedAt != nil || kids[0].ResellerID != nil {
		return v, d.ErrEligibility
	}
	ch := kids[0]
	v.child = ch.ID
	v.unpaidCanceled = v.Status == constants.OrderStatusCanceled && ch.Status == constants.OrderStatusCanceled && v.PaidAt == nil && ch.PaidAt == nil && v.WalletPaidAmount.IsZero() && ch.WalletPaidAmount.IsZero()
	var entries []item
	if e := db.Table("order_items").Select("product_id,sku_id,quantity,total_price,coupon_discount,cost_price,member_discount,enterprise_discount,promotion_discount,wholesale_discount,fulfillment_type").Where("order_id=? AND deleted_at IS NULL", ch.ID).Limit(2).Find(&entries).Error; e != nil {
		return v, e
	}
	if len(entries) != 1 || entries[0].Quantity != 1 || entries[0].FulfillmentType == constants.FulfillmentTypeOrbitCard {
		return v, d.ErrEligibility
	}
	v.item = entries[0]
	v.goods = fen(v.TotalPrice.Sub(v.CouponDiscount))
	v.cost = fen(v.CostPrice)
	if v.goods <= 0 || v.goods+fen(v.InvoiceFeeAmount) != fen(v.TotalAmount) {
		return v, d.ErrReview
	}
	v.refund = refunded(ch) || refunded(v.parent)
	v.hold = ch.Status == constants.OrderStatusRefundPending || v.Status == constants.OrderStatusRefundPending
	ids := []uint{id, ch.ID}
	var n int64
	if e := db.Table("order_self_refunds").Where("order_id IN ? AND status NOT IN ?", ids, []string{"rejected", "withdrawn", "canceled"}).Count(&n).Error; e != nil {
		return v, e
	}
	v.hold = v.hold || n > 0
	if e := db.Table("order_refund_records").Where("order_id IN ?", ids).Count(&n).Error; e != nil {
		return v, e
	}
	v.hold = v.hold || n > 0
	if done(v.Status) && done(ch.Status) {
		var f struct{ DeliveredAt *time.Time }
		if e := db.Table("fulfillments").Select("delivered_at").Where("order_id=? AND status=?", ch.ID, "delivered").Limit(1).Find(&f).Error; e != nil {
			return v, e
		}
		if f.DeliveredAt != nil {
			v.delivered = *f.DeliveredAt
		}
	}
	if v.FulfillmentType == constants.FulfillmentTypeQuefaHosted {
		e := q.Table("quefa_orders").Select("stage,collection_mode,payment_evidence_issue,exception_code,procurement_refund_ref,order_id,parent_order_id,sale_amount,cost_floor_amount,upstream_supply_amount,upstream_merchant_margin,payment_verified_at,upstream_paid_at,upstream_expires_at,completed_at,first_dispatch_at,paused,refund_hold,create_dispatched").Where("order_id=? AND parent_order_id=?", ch.ID, id).Take(&v.q).Error
		if e != nil {
			return v, e
		}
		a := v.q
		if a.PaymentEvidenceIssue == "ordinary_refund" {
			v.refund = true
		}
		v.cost = max(v.cost, fen(a.CostFloorAmount))
		v.hold = v.hold || a.Paused || a.RefundHold || a.ProcurementRefundRef != "" || a.Stage == "refunding" || a.Stage == "manual_review" || a.ExceptionCode != "" || a.PaymentEvidenceIssue != ""
		if a.Stage != "succeeded" {
			v.delivered = time.Time{}
		} else if done(ch.Status) && done(v.Status) && a.CompletedAt != nil {
			v.delivered = *a.CompletedAt
		}
	}
	if v.PaidAt == nil {
		return v, nil
	}
	if ch.PaidAt == nil || ch.Currency != v.Currency || !v.WalletPaidAmount.Add(v.OnlinePaidAmount).Equal(v.TotalAmount) || v.WalletPaidAmount.IsNegative() || v.OnlinePaidAmount.IsNegative() {
		v.hold = true
	}
	if v.q.CollectionMode == d.Platform {
		a := v.q
		if a.PaymentVerifiedAt != nil && a.UpstreamPaidAt != nil {
			v.PaidAt = a.UpstreamPaidAt
		}
		if a.PaymentVerifiedAt == nil || a.UpstreamPaidAt == nil || a.UpstreamExpiresAt == nil || a.UpstreamPaidAt.After(*a.UpstreamExpiresAt) || a.UpstreamMerchantMargin == nil || a.UpstreamSupplyAmount == nil || !a.UpstreamSupplyAmount.IsPositive() || !a.UpstreamSupplyAmount.Add(*a.UpstreamMerchantMargin).Equal(v.OnlinePaidAmount) || !a.SaleAmount.Equal(v.OnlinePaidAmount) {
			v.hold = true
		} else {
			v.cost = max(v.cost, fen(*a.UpstreamSupplyAmount))
		}
	} else if v.OnlinePaidAmount.IsPositive() {
		var paid []struct {
			FeePolicy, ExceptionCode, Currency string
			Amount                             decimal.Decimal
			FeeAmount                          decimal.Decimal
			PaidAt, ProviderPaidAt             *time.Time
		}
		if e := db.Table("payments").Select("fee_policy,fee_amount,exception_code,amount,currency,paid_at,provider_paid_at").Where("order_id=? AND status=? AND COALESCE(invoice_reissue_no,'')='' AND deleted_at IS NULL", id, constants.PaymentStatusSuccess).Limit(2).Find(&paid).Error; e != nil {
			return v, e
		}
		if len(paid) != 1 || paid[0].ExceptionCode != "" || paid[0].Currency != v.Currency || paid[0].FeeAmount.IsNegative() {
			v.hold = true
		} else {
			expected := v.OnlinePaidAmount
			switch paid[0].FeePolicy {
			case constants.PaymentFeePolicyMerchantAbsorbed:
				v.fee = fen(paid[0].FeeAmount)
			case constants.PaymentFeePolicyCustomerSurcharge, constants.PaymentFeePolicyLegacyCustomerSurcharge:
				expected = expected.Add(paid[0].FeeAmount)
			default:
				if !paid[0].FeeAmount.IsZero() {
					v.hold = true
				}
			}
			if !paid[0].Amount.Equal(expected) {
				v.hold = true
			} else {
				// A known receipt time is an upper bound, not proof that a
				// payment happened late. Keep that distinction for eligibility.
				clock := paid[0].PaidAt
				if paid[0].ProviderPaidAt != nil {
					clock = paid[0].ProviderPaidAt
					v.verifiedClock = true
				}
				if clock != nil {
					if clock.After(*v.PaidAt) {
						v.hold = true
					} else {
						v.PaidAt = clock
					}
				}
			}
		}
	}
	if !v.OnlinePaidAmount.IsPositive() {
		v.verifiedClock = true
	} // internal wallet debit is synchronous
	var commissions []struct{ CommissionAmount decimal.Decimal }
	if e := db.Table("affiliate_commissions").Select("commission_amount").Where("order_id IN ? AND status<>?", ids, constants.AffiliateCommissionStatusRejected).Find(&commissions).Error; e != nil {
		return v, e
	}
	for _, a := range commissions {
		v.commission += fen(a.CommissionAmount)
	}
	return v, nil
}
func (v evidence) discounted() bool {
	return v.CouponDiscount.IsPositive() || v.MemberDiscount.IsPositive() || v.PromotionDiscount.IsPositive() || v.EnterpriseDiscount.IsPositive() || v.WholesaleDiscount.IsPositive()
}

// Only verified goods revenue can fund rewards. Quefa settles the online
// portion, and the actual supply charge may exceed the quoted cost floor.
func (v evidence) margin() int64 {
	revenue := v.goods
	if v.q.CollectionMode == d.Platform {
		revenue -= fen(v.WalletPaidAmount)
	}
	return revenue - v.cost - v.fee
}
