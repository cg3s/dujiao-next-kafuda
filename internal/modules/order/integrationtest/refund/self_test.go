package refund_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	. "github.com/dujiao-next/internal/modules/order/application/refund"
	d "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	risk "github.com/dujiao-next/internal/modules/orderrisk/domain"
	pay "github.com/dujiao-next/internal/modules/payment/contract"
	pd "github.com/dujiao-next/internal/modules/payment/domain"
	ps "github.com/dujiao-next/internal/modules/payment/infrastructure/gormstore"
	q "github.com/dujiao-next/internal/modules/quefa/contract"
	qd "github.com/dujiao-next/internal/modules/quefa/domain"
	wd "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/money"
	quefaworkflow "github.com/dujiao-next/internal/workflows/quefa/application"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type upstreamFunc func(q.RefundInput) (q.RefundResult, error)

func (f upstreamFunc) ReconcileRefund(_ context.Context, in q.RefundInput) (q.RefundResult, error) {
	return f(in)
}

func setupClaim(t *testing.T, uid uint, platform bool) (*SelfService, *gorm.DB, *d.Order) {
	svc, db := setupOrderRefundWalletTest(t)
	sqlDB, _ := db.DB()
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(db.AutoMigrate(&d.SelfRefund{}, &d.RefundPolicy{}, &qd.Order{}, &risk.LockKey{}))
	s := &SelfService{Service: svc, Payments: ps.New(db, "test-guest-credential-secret-with-32-bytes")}
	p, e := s.Policy()
	check(e)
	if p.Enabled {
		t.Fatal("must opt in")
	}
	p.Enabled = true
	check(s.SavePolicy(p))
	if uid != 0 {
		createTestUser(t, db, uid)
	}
	o := createTestOrder(t, db, uid, "ORD-1", decimal.NewFromInt(100))
	child := createTestOrder(t, db, uid, "ORD-2", decimal.NewFromInt(100))
	child.ParentID = &o.ID
	now := time.Now()
	for _, r := range []*d.Order{o, child} {
		if uid == 0 {
			r.GuestEmail = "guest@example.com"
		} else {
			r.WalletPaidAmount = money.FromDecimal(decimal.NewFromInt(20))
			r.OnlinePaidAmount = money.FromDecimal(decimal.NewFromInt(80))
		}
		r.Status = constants.OrderStatusPaid
		r.PaidAt = &now
		check(db.Save(r).Error)
	}
	check(db.Create(&d.OrderItem{OrderID: child.ID, TitleJSON: map[string]any{"en-US": "topup"}, ProductID: 1, Quantity: 1, FulfillmentType: constants.FulfillmentTypeQuefaHosted}).Error)
	id := "QF1234"
	payment := pd.Payment{OrderID: o.ID, Amount: o.OnlinePaidAmount, ProviderRef: id, ChannelID: 2, Currency: o.Currency, PaidAt: &now, Status: constants.PaymentStatusSuccess, ProviderType: constants.PaymentProviderQuefa}
	rec := qd.Order{OrderID: child.ID, ParentOrderID: o.ID, Stage: qd.StageWaitingSubmit, CollectionMode: qd.CollectionModePlatformCollect, SaleAmount: o.OnlinePaidAmount, MerchantOrderNo: o.OrderNo, UpstreamOrderID: &id, SettlementCurrency: o.Currency}
	if !platform {
		payment.ProviderType = constants.PaymentProviderEpay
		rec.CollectionMode = qd.CollectionModeAgentCollect
		rec.SaleAmount = money.FromDecimal(decimal.NewFromInt(50))
		rec.CostFloorAmount = rec.SaleAmount
	}
	check(db.Create(&payment).Error)
	check(db.Create(&rec).Error)
	return s, db, o
}

func TestSelfRefundConcurrentClaim(t *testing.T) {
	for _, platform := range []bool{true, false} {
		s, db, o := setupClaim(t, 1, platform)
		var calls atomic.Int32
		s.Upstream = upstreamFunc(func(in q.RefundInput) (q.RefundResult, error) {
			calls.Add(1)
			var record qd.Order
			if e := db.First(&record).Error; e != nil || !record.RefundHold || record.CanSubmitRedemption() {
				t.Errorf("missing hold %v", e)
			}
			if platform && in.Amount != "80.00" || !platform && in.Amount != "50.00" {
				t.Errorf("bad upstream amount %s", in.Amount)
			}
			return q.RefundResult{Receipt: "receipt", State: "succeeded"}, nil
		})
		method := d.RefundBalance
		if platform {
			if _, e := s.Buyer(t.Context(), o, &BuyerInput{Method: method, Reason: "delay"}); !errors.Is(e, ErrSelfRefund) {
				t.Fatal(e)
			}
			method = d.RefundOriginal
		}
		var wg sync.WaitGroup
		for range 6 {
			wg.Go(func() {
				_, e := s.Buyer(t.Context(), o, &BuyerInput{Method: method, Reason: "delay"})
				if e != nil {
					t.Error(e)
				}
			})
		}
		wg.Wait()
		view, e := s.Buyer(t.Context(), o, nil)
		if e != nil || view.Status != d.RefundSucceeded || calls.Load() != 1 {
			t.Fatalf("view %+v, %v calls %v", view, e, calls.Load())
		}
		var credits []wd.Transaction
		expected := int64(100)
		if platform {
			expected = 20
		}
		if e = db.Find(&credits).Error; e != nil || len(credits) != 1 || !credits[0].Amount.Equal(decimal.NewFromInt(expected)) {
			t.Fatalf("credits %+v err %v", credits, e)
		}
	}
}
func TestClaimedGuestRefundKeepsOriginalBuyer(t *testing.T) {
	for _, mode := range []string{"self", "quefa"} {
		t.Run(mode, func(t *testing.T) {
			s, db, o := setupClaim(t, 0, mode == "quefa")
			check := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			user := userdomain.User{Email: "member@example.com", TotalSpent: money.FromDecimal(decimal.NewFromInt(250))}
			check(db.Create(&user).Error)
			check(db.Model(&d.Order{}).Where("id = ? OR parent_id = ?", o.ID, o.ID).
				Updates(map[string]any{"user_id": user.ID, "guest_claimed_at": time.Now(), "guest_password": ""}).Error)
			check(db.First(o, o.ID).Error)
			if mode == "quefa" {
				var rec qd.Order
				check(db.Where("parent_order_id = ?", o.ID).First(&rec).Error)
				store := orderstore.New(db, "test-guest-credential-secret-with-32-bytes")
				check(quefaworkflow.ApplyPlatformCollectRefunded(store, walletServiceForTest(db), &rec, "receipt"))
			} else {
				s.Upstream = upstreamFunc(func(q.RefundInput) (q.RefundResult, error) {
					return q.RefundResult{Receipt: "procurement", State: "succeeded"}, nil
				})
				policy, err := s.Policy()
				check(err)
				policy.Guest = false
				check(s.SavePolicy(policy))
				if _, err := s.Buyer(t.Context(), o, nil); !errors.Is(err, ErrSelfRefund) {
					t.Fatalf("bypassed guest refund policy: %v", err)
				}
				policy.Guest, policy.Member = true, false
				check(s.SavePolicy(policy))
				view, err := s.Buyer(t.Context(), o, nil)
				check(err)
				if len(view.Methods) != 1 || view.Methods[0] != d.RefundOriginal {
					t.Fatalf("claimed guest refund options: %v", view.Methods)
				}
				view, err = s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundOriginal, Reason: "delay"})
				check(err)
				var request d.SelfRefund
				check(db.Where("order_id = ?", o.ID).First(&request).Error)
				if request.Owner != fmt.Sprintf("%x", sha256.Sum256([]byte("guest:"+o.GuestEmail))) {
					t.Fatal("guest refund quota changed after claim")
				}
				check(s.Decide(t.Context(), o.ID, 1, Decision{Number: view.Number, Action: "confirm", Receipt: "paid"}))
				result, err := s.Buyer(t.Context(), o, nil)
				if err != nil || result.Status != d.RefundSucceeded || result.Number != view.Number {
					t.Fatalf("claimed order refund history: %+v error=%v", result, err)
				}
			}
			check(db.First(&user, user.ID).Error)
			var record d.OrderRefundRecord
			check(db.Where("order_id = ?", o.ID).First(&record).Error)
			if user.TotalSpent.String() != "250.00" || record.UserID != 0 || record.GuestEmail != o.GuestEmail {
				t.Fatalf("incorrect refund identity: spent=%s record=%+v", user.TotalSpent, record)
			}
		})
	}
}

func TestSelfRefundGuestPendingAndReplay(t *testing.T) {
	s, db, o := setupClaim(t, 0, true)
	var number string
	s.Upstream = upstreamFunc(func(in q.RefundInput) (q.RefundResult, error) {
		if number == "" {
			number = in.Number
			return q.RefundResult{Receipt: "A"}, context.DeadlineExceeded
		}
		if in.Number != number || in.Receipt != "A" {
			t.Fatal("must query existing refund")
		}
		return q.RefundResult{Receipt: "A", State: "succeeded"}, nil
	})
	if _, e := s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundBalance, Reason: "delay"}); !errors.Is(e, ErrSelfRefund) {
		t.Fatal(e)
	}
	view, e := s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundOriginal, Reason: "delay"})
	if e != nil || view.Status != d.RefundUpstream {
		t.Fatal(view, e)
	}
	if _, _, e = s.AdminManualRefund(AdminManualRefundInput{OrderID: o.ID, Amount: o.TotalAmount}); e == nil {
		t.Fatal("parallel manual refund allowed")
	}
	if e = db.Model(&d.SelfRefund{}).Where("order_id=?", o.ID).Update("next_check", time.Now().UTC().Add(-time.Hour)).Error; e != nil {
		t.Fatal(e)
	}
	if e = s.Process(t.Context(), o.ID, false); e != nil {
		t.Fatal(e)
	}
	view, e = s.Buyer(t.Context(), o, nil)
	if e != nil || view.Status != d.RefundSucceeded {
		t.Fatal(view, e)
	}
}

func TestSelfRefundQuefaWaitAndStopKeepClaimPending(t *testing.T) {
	s, db, o := setupClaim(t, 0, true)
	calls := 0
	s.Upstream = upstreamFunc(func(in q.RefundInput) (q.RefundResult, error) {
		calls++
		if calls > 1 && in.Receipt != "rf_held" {
			t.Fatal("must query the original receipt")
		}
		hints := q.PollHints{RetryAfter: 12 * time.Minute, PollAfter: time.Minute}
		if calls == 2 {
			hints.RetryAfter, hints.PollAfter = time.Minute, 15*time.Minute
		} else if calls == 3 {
			hints.PollStop = true
		}
		return q.RefundResult{Receipt: "rf_held"}, fmt.Errorf("lookup: %w", &q.APIError{StatusCode: 429, Hints: hints})
	})
	for i, wait := range []time.Duration{12 * time.Minute, 15 * time.Minute, 0} {
		start := time.Now().UTC()
		if i == 0 {
			if _, err := s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundOriginal, Reason: "delay"}); err != nil {
				t.Fatal(err)
			}
		} else {
			if err := db.Model(&d.SelfRefund{}).Where("order_id = ?", o.ID).Update("next_check", start.Add(-time.Second)).Error; err != nil {
				t.Fatal(err)
			}
			if err := s.Process(t.Context(), o.ID, false); err != nil {
				t.Fatal(err)
			}
		}
		var row d.SelfRefund
		if err := db.Where("order_id = ?", o.ID).First(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.UpstreamDone || row.UpstreamRef != "rf_held" {
			t.Fatalf("lost or settled unverified receipt: %+v", row)
		}
		if wait > 0 {
			if row.Status != d.RefundUpstream || row.NextCheck == nil || row.NextCheck.Before(start.Add(wait)) || row.NextCheck.After(time.Now().Add(wait)) {
				t.Fatalf("expected %s backoff, got %+v", wait, row)
			}
		} else if row.Status != d.RefundException || row.NextCheck != nil {
			t.Fatalf("stop must park the claim for review: %+v", row)
		}
		if err := s.Process(t.Context(), o.ID, false); err != nil || calls != i+1 {
			t.Fatalf("unexpected automatic retry, calls=%d err=%v", calls, err)
		}
	}
	var rec qd.Order
	if err := db.First(&rec).Error; err != nil || !rec.RefundHold || rec.Stage == qd.StageRefunded {
		t.Fatalf("unverified refund must retain its hold: %+v err=%v", rec, err)
	}
	if err := db.First(o, o.ID).Error; err != nil || o.Status != constants.OrderStatusRefundPending {
		t.Fatalf("shop order status=%s err=%v", o.Status, err)
	}
}

func TestSelfRefundManualReceipt(t *testing.T) {
	s, db, o := setupClaim(t, 0, false)
	s.Upstream = upstreamFunc(func(in q.RefundInput) (q.RefundResult, error) {
		return q.RefundResult{Receipt: "procurement", State: "succeeded"}, nil
	})
	view, e := s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundOriginal, Reason: "delay"})
	if e != nil || view.Status != d.RefundManual {
		t.Fatal(view, e)
	}
	in := Decision{Number: view.Number, Action: "confirm"}
	if e = s.Decide(t.Context(), o.ID, 1, in); e == nil {
		t.Fatal("missing receipt")
	}
	in.Receipt = "paid"
	if e = s.Decide(t.Context(), o.ID, 1, in); e != nil {
		t.Fatal(e)
	}
	if e = s.Decide(t.Context(), o.ID, 1, in); e == nil {
		t.Fatal("duplicate")
	}
	var n int64
	if e = db.Model(&d.OrderRefundRecord{}).Count(&n).Error; e != nil || n != 1 {
		t.Fatal(n, e)
	}
}

func TestSelfRefundBlocksLegacyRefundAndUnsafeDelivery(t *testing.T) {
	for _, kind := range []string{"legacy", "active", "invoice", "amount", "partial", "guest"} {
		t.Run(kind, func(t *testing.T) {
			s, db, o := setupClaim(t, 0, true)
			s.Upstream = upstreamFunc(func(q.RefundInput) (q.RefundResult, error) {
				t.Fatal("unexpected dispatch")
				return q.RefundResult{}, nil
			})
			var err error
			switch kind {
			case "legacy":
				err = db.Create(&d.OrderRefundRecord{OrderID: o.ID, Currency: "CNY", Amount: o.TotalAmount}).Error
			case "active":
				err = db.Model(&qd.Order{}).Where("parent_order_id=?", o.ID).Update("stage", qd.StageRecharging).Error
			case "invoice":
				err = db.Model(o).Update("invoice_status", constants.OrderInvoiceStatusIssued).Error
			case "amount":
				err = db.Model(&pd.Payment{}).Where("order_id=?", o.ID).Update("amount", 99).Error
			case "partial":
				err = db.Model(o).Update("refunded_amount", 1).Error
			case "guest":
				p, _ := s.Policy()
				p.Guest = false
				err = s.SavePolicy(p)
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundOriginal, Reason: "delay"}); !errors.Is(err, ErrSelfRefund) {
				t.Fatal(err)
			}
		})
	}
}

func TestSelfRefundPolicyReviewAndReject(t *testing.T) {
	s, db, o := setupClaim(t, 1, false)
	s.Upstream = upstreamFunc(func(q.RefundInput) (q.RefundResult, error) {
		t.Fatal("unexpected dispatch")
		return q.RefundResult{}, nil
	})
	p, _ := s.Policy()
	p.Products = map[uint]string{1: "review"}
	if err := s.SavePolicy(p); err != nil {
		t.Fatal(err)
	}
	view, err := s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundBalance, Reason: "delay"})
	if err != nil || view.Status != d.RefundReview {
		t.Fatal(view, err)
	}
	if err = s.Decide(t.Context(), o.ID, 1, Decision{Number: view.Number, Action: "reject", Note: "verify"}); err != nil {
		t.Fatal(err)
	}
	var rec qd.Order
	if db.First(&rec).Error != nil || rec.RefundHold {
		t.Fatal("hold retained after pre-dispatch rejection")
	}
	var n int64
	if db.Model(&d.Order{}).Where("status=?", constants.OrderStatusPaid).Count(&n).Error != nil || n != 2 {
		t.Fatal("order not restored")
	}
}

func TestSelfRefundDuplicateReceiptRollsBack(t *testing.T) {
	s, db, o := setupClaim(t, 1, false)
	s.Upstream = upstreamFunc(func(q.RefundInput) (q.RefundResult, error) {
		return q.RefundResult{Receipt: "T1", State: "succeeded"}, nil
	})
	v, e := s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundOriginal, Reason: "delay"})
	if e != nil || v.Status != d.RefundManual {
		t.Fatal(v, e)
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte("2:paid")))
	if e = db.Create(&d.SelfRefund{OrderID: 999, Number: "old", ReceiptKey: &key, Status: d.RefundSucceeded}).Error; e != nil {
		t.Fatal(e)
	}
	if e = s.Decide(t.Context(), o.ID, 1, Decision{Number: v.Number, Action: "confirm", Receipt: "paid"}); e == nil {
		t.Fatal("duplicate receipt accepted")
	}
	var n int64
	if db.Model(&wd.Transaction{}).Count(&n).Error != nil || n != 0 {
		t.Fatal("wallet credit was not rolled back")
	}
}

type refundChannel struct {
	posts, queries int
	number         string
}

func (*refundChannel) SupportsRefund(pay.RefundPayment) bool { return true }
func (f *refundChannel) Refund(_ context.Context, p pay.RefundPayment, query bool) (string, bool, error) {
	if query {
		f.queries++
		return "retail-1", p.Number == f.number && p.Amount == "80.00", nil
	}
	f.posts++
	f.number = p.Number
	return "", false, context.DeadlineExceeded
}

func TestSelfRefundPaymentTimeoutOnlyQueries(t *testing.T) {
	s, db, o := setupClaim(t, 1, false)
	if e := db.AutoMigrate(&pd.PaymentChannel{}); e != nil {
		t.Fatal(e)
	}
	if e := db.Create(&pd.PaymentChannel{ID: 2, IsActive: true, ProviderType: constants.PaymentProviderEpay, ConfigJSON: map[string]any{"mock": true}}).Error; e != nil {
		t.Fatal(e)
	}
	p, _ := s.Policy()
	p.Channels = []uint{2}
	if e := s.SavePolicy(p); e != nil {
		t.Fatal(e)
	}
	s.Upstream = upstreamFunc(func(q.RefundInput) (q.RefundResult, error) {
		return q.RefundResult{Receipt: "T1", State: "succeeded"}, nil
	})
	f := &refundChannel{}
	s.Gateway = f
	v, e := s.Buyer(t.Context(), o, &BuyerInput{Method: d.RefundOriginal, Reason: "delay"})
	if e != nil || v.Status != d.RefundChecking || f.posts != 1 {
		t.Fatal(v, e, f)
	}
	var n int64
	if db.Model(&wd.Transaction{}).Count(&n).Error != nil || n != 0 {
		t.Fatal("wallet credited before confirmation")
	}
	if e = s.Decide(t.Context(), o.ID, 1, Decision{Number: v.Number, Action: "confirm", Receipt: "unknown"}); e == nil {
		t.Fatal("staff cannot override an uncertain payment")
	}
	if e = db.Model(&d.SelfRefund{}).Where("order_id=?", o.ID).Update("next_check", time.Now().UTC().Add(-time.Hour)).Error; e != nil {
		t.Fatal(e)
	}
	if e = s.Process(t.Context(), o.ID, false); e != nil {
		t.Fatal(e)
	}
	v, e = s.Buyer(t.Context(), o, nil)
	if e != nil || v.Status != d.RefundSucceeded || f.posts != 1 || f.queries != 1 {
		t.Fatal(v, e, f)
	}
	var credit wd.Transaction
	if db.First(&credit).Error != nil || !credit.Amount.Equal(decimal.NewFromInt(20)) {
		t.Fatal("wrong wallet allocation")
	}
}
