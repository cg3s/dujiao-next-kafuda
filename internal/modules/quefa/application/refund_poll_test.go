package application

import (
	"context"
	"errors"
	"testing"
	"time"

	q "github.com/dujiao-next/internal/modules/quefa/contract"
	d "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

type refundPollGateway struct {
	*stubGateway
	proof *q.RefundEvidence
	reads int
}

func (g *refundPollGateway) ReadRefund(_ context.Context, id, receipt string) (*q.RefundEvidence, error) {
	g.reads++
	if id != "ord_test" || g.proof == nil || receipt != g.proof.Receipt {
		return nil, d.ErrInvalidOrderSnapshot
	}
	return g.proof, nil
}

func TestStoppedPlatformRefundOrderRefreshAndLocalRetry(t *testing.T) {
	ctx := t.Context()
	sale := decimal.NewFromInt(627)
	gw := &refundPollGateway{stubGateway: &stubGateway{}}
	store, cfg, _, svc := setupAppTest(t, gw.stubGateway)
	config := cfg.Snapshot()
	config.Gateway = gw
	cfg.commitSnapshot(config)
	snap := q.OrderSnapshot{
		OrderID: "ord_test", MerchantOrderNo: "merchant_test", ProductCode: "pro", Currency: "CNY",
		CollectionMode: d.CollectionModePlatformCollect, PaymentScope: "retail",
		SaleAmount: &sale, RefundedAmount: &sale, PaymentStatus: "refunded", Status: "refunded", PollStop: true,
	}
	var queries, holds, credits int
	gw.getOrderFn = func(context.Context, string) (*q.OrderSnapshot, error) {
		queries++
		out := snap
		return &out, nil
	}
	rec := &d.Order{
		OrderID: 11, ParentOrderID: 10, ProductID: 1, SKUID: 1, ProductCode: snap.ProductCode,
		MerchantOrderNo: snap.MerchantOrderNo, UpstreamOrderID: &snap.OrderID, CreateDispatched: true,
		CollectionMode: snap.CollectionMode, DeliveryMode: d.DeliveryModeAutoRecharge, SettlementCurrency: "CNY",
		SaleAmount: money.FromDecimal(sale), CostFloorAmount: money.FromDecimal(decimal.NewFromInt(600)),
		Stage: d.StageRecharging, CreatedAt: time.Now().UTC(),
	}
	if err := store.CreateOrder(rec); err != nil {
		t.Fatal(err)
	}
	localErr := errors.New("shop transaction rolled back")
	svc.SetHooks(LifecycleHooks{
		OnPlatformRefundPending: func(_ context.Context, r *d.Order) error {
			holds++
			if !q.PendingPlatformRefund(r) || r.RefundRef != "" {
				t.Fatal("unverified receipt persisted")
			}
			return nil
		},
		OnPlatformOrderRefunded: func(_ context.Context, r *d.Order, receipt string) error {
			credits++
			if !q.VerifiedPlatformRefund(r) || receipt != "" || r.PaymentEvidenceIssue != "ordinary_refund" {
				t.Fatal("unverified settlement")
			}
			if credits == 1 {
				return localErr
			}
			return nil
		},
	})
	if err := svc.SyncOrder(ctx, rec.OrderID); err != nil || holds != 1 || queries != 1 || credits != 0 {
		t.Fatalf("missing receipt should hold only: %v, holds=%d queries=%d credits=%d", err, holds, queries, credits)
	}
	snap.MerchantOrderNo = "different_order"
	if err := svc.RefreshOrder(ctx, rec.OrderID); err == nil || credits != 0 {
		t.Fatal("mismatched merchant order")
	}
	snap.MerchantOrderNo = rec.MerchantOrderNo
	snap.RefundRef = "rf_not_needed"
	if err := svc.RefreshOrder(ctx, rec.OrderID); !errors.Is(err, localErr) || credits != 1 || gw.reads != 0 {
		t.Fatalf("expected failed local commit, got %v credits=%d", err, credits)
	}
	before, reads := queries, gw.reads
	if err := svc.ReconcileLocalRefund(ctx, rec.OrderID); err != nil || queries != before || gw.reads != reads || credits != 2 {
		t.Fatalf("local repair must not contact Quefa: %v queries=%d reads=%d credits=%d", err, queries, gw.reads, credits)
	}
}

func TestOperatorRefundRequiresMatchingRetailOrder(t *testing.T) {
	sale, partial := decimal.NewFromInt(627), decimal.NewFromInt(91)
	for _, tc := range []struct {
		name   string
		change func(*d.Order, *q.OrderSnapshot)
		want   bool
	}{
		{"refunded without receipt or amount", func(*d.Order, *q.OrderSnapshot) {}, true},
		{"stored webhook hint is ignored", func(r *d.Order, _ *q.OrderSnapshot) {
			r.RefundRef, r.PaymentEvidenceIssue = "rf_hint", "refund_verify"
		}, true},
		{"recover missing platform ID", func(r *d.Order, _ *q.OrderSnapshot) { r.UpstreamOrderID = nil }, true},
		{"legacy explicit full total", func(_ *d.Order, s *q.OrderSnapshot) { s.PaymentStatus, s.RefundedAmount = "", &sale }, true},
		{"partial amount", func(_ *d.Order, s *q.OrderSnapshot) { s.RefundedAmount = &partial }, false},
		{"sale mismatch", func(_ *d.Order, s *q.OrderSnapshot) { s.SaleAmount = &partial }, false},
		{"paid mismatch", func(_ *d.Order, s *q.OrderSnapshot) { s.PaidAmount = &partial }, false},
		{"malformed amount", func(_ *d.Order, s *q.OrderSnapshot) { s.InvalidRefundEvidence = true }, false},
		{"currency mismatch", func(_ *d.Order, s *q.OrderSnapshot) { s.Currency = "USD" }, false},
		{"missing merchant", func(_ *d.Order, s *q.OrderSnapshot) { s.MerchantOrderNo = "" }, false},
		{"different product", func(_ *d.Order, s *q.OrderSnapshot) { s.ProductCode = "other" }, false},
		{"procurement", func(r *d.Order, s *q.OrderSnapshot) {
			r.CollectionMode, s.CollectionMode = d.CollectionModeAgentCollect, d.CollectionModeAgentCollect
		}, false},
		{"wrong payment scope", func(_ *d.Order, s *q.OrderSnapshot) { s.PaymentScope = "procurement" }, false},
		{"self refund", func(r *d.Order, _ *q.OrderSnapshot) { r.RefundHold = true }, false},
		{"completed", func(_ *d.Order, s *q.OrderSnapshot) { s.FulfillmentStatus = "succeeded" }, false},
		{"upgrade adjustment", func(_ *d.Order, s *q.OrderSnapshot) { s.PriceAdjustmentAmount = &partial }, false},
		{"stored adjustment", func(r *d.Order, _ *q.OrderSnapshot) {
			a := money.FromDecimal(partial)
			r.PriceAdjustmentAmount = &a
		}, false},
		{"partial refund", func(_ *d.Order, s *q.OrderSnapshot) {
			s.Status, s.PaymentStatus = "partially_refunded", "partially_refunded"
		}, false},
		{"resolution alone", func(_ *d.Order, s *q.OrderSnapshot) {
			s.Status, s.PaymentStatus, s.FulfillmentResolution = "paid", "paid", "refunded"
		}, false},
		{"text alone", func(_ *d.Order, s *q.OrderSnapshot) {
			s.Status, s.PaymentStatus, s.ProgressMessage = "queued", "paid", "订单已全额退款"
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			gw := &refundPollGateway{stubGateway: &stubGateway{}}
			store, cfg, _, svc := setupAppTest(t, gw.stubGateway)
			config := cfg.Snapshot()
			config.Gateway = gw
			cfg.commitSnapshot(config)
			id := "ord_test"
			r := &d.Order{
				OrderID: 11, ParentOrderID: 10, ProductID: 1, SKUID: 1, ProductCode: "pro",
				MerchantOrderNo: "merchant_test", UpstreamOrderID: &id, CreateDispatched: true,
				CollectionMode: d.CollectionModePlatformCollect, DeliveryMode: d.DeliveryModeAutoRecharge,
				SettlementCurrency: "CNY", SaleAmount: money.FromDecimal(sale),
				CostFloorAmount: money.FromDecimal(decimal.NewFromInt(608)), Stage: d.StageRecharging, CreatedAt: time.Now().UTC(),
			}
			snap := q.OrderSnapshot{
				OrderID: id, MerchantOrderNo: r.MerchantOrderNo, ProductCode: r.ProductCode, Currency: "CNY",
				CollectionMode: r.CollectionMode, PaymentScope: "retail", SaleAmount: &sale,
				PaymentStatus: "refunded", Status: "refunded", PollStop: true,
			}
			tc.change(r, &snap)
			if err := store.CreateOrder(r); err != nil {
				t.Fatal(err)
			}
			var details, credits int
			gw.lookupMerchantFn = func(context.Context, string) (*q.OrderSnapshot, error) {
				out := snap
				return &out, nil
			}
			gw.getOrderFn = func(context.Context, string) (*q.OrderSnapshot, error) {
				details++
				out := snap
				return &out, nil
			}
			svc.SetHooks(LifecycleHooks{OnPlatformOrderRefunded: func(context.Context, *d.Order, string) error { credits++; return nil }})
			if err := svc.RefreshOrder(ctx, r.OrderID); err != nil {
				t.Fatal(err)
			}
			got, err := store.GetOrderByOrderID(ctx, r.OrderID)
			if err != nil || got == nil || (got.Stage == d.StageRefunded) != tc.want || (credits == 1) != tc.want ||
				gw.reads != 0 || tc.want && (details != 1 || !q.VerifiedPlatformRefund(got)) {
				t.Fatalf("order=%+v err=%v detail=%d credits=%d receipt reads=%d", got, err, details, credits, gw.reads)
			}
		})
	}
}

func TestSyncOrderRefundStopsPollingWithoutReplayingFulfillment(t *testing.T) {
	sale, supply, margin := decimal.NewFromInt(135), decimal.NewFromInt(110), decimal.NewFromInt(25)
	difference := decimal.NewFromInt(10)
	for _, tc := range []struct {
		name            string
		order           q.OrderSnapshot
		proof           *q.RefundEvidence
		procurement     bool
		groupBuy        bool
		lateReceipt     bool
		wantRedemptions int
		wantRefund      int
		wantCompletion  int
	}{
		{
			name:       "verified retail refund",
			order:      q.OrderSnapshot{Status: "refunded", PaymentStatus: "refunded", RefundedAmount: &sale},
			proof:      &q.RefundEvidence{Receipt: "rf_full", Kind: "full", Amount: sale},
			wantRefund: 1,
		},
		{
			name:        "unverified refund stops until a receipt arrives by webhook",
			order:       q.OrderSnapshot{Status: "refunded", PaymentStatus: "refunded", RefundedAmount: &sale},
			lateReceipt: true,
		},
		{
			name:  "conflicting refund total is not a full buyer refund",
			order: q.OrderSnapshot{Status: "refunded", PaymentStatus: "refunded", RefundedAmount: &difference},
			proof: &q.RefundEvidence{Receipt: "rf_full", Kind: "full", Amount: sale},
		},
		{
			name:        "procurement refund is not a buyer refund",
			order:       q.OrderSnapshot{Status: "refunded", PaymentStatus: "refunded", ProcurementRefundRef: "pr_test"},
			procurement: true,
		},
		{
			name: "verified group purchase adjustment preserves margin",
			order: q.OrderSnapshot{Status: "succeeded", PaymentStatus: "partially_refunded", FulfillmentStatus: "succeeded",
				RefundedAmount: &difference, PriceAdjustmentAmount: &difference},
			proof:    &q.RefundEvidence{Receipt: "rf_adjustment", Kind: "price_adjustment", Amount: difference},
			groupBuy: true, wantCompletion: 1,
		},
		{
			name: "ordinary partial refund is not a successful upgrade",
			order: q.OrderSnapshot{Status: "partially_refunded", PaymentStatus: "partially_refunded",
				FulfillmentStatus: "cancelled", RefundedAmount: &difference, SyncMark: "cancelled_refunded"},
			proof: &q.RefundEvidence{Receipt: "rf_partial", Kind: "partial", Amount: difference},
		},
		{
			name:  "refund resolution overrides historical successful attempt on order",
			order: q.OrderSnapshot{Status: "succeeded", PaymentStatus: "paid", FulfillmentStatus: "succeeded", FulfillmentResolution: "refunded"},
		},
		{
			name:            "refund resolution overrides historical successful attempt on redemption",
			order:           q.OrderSnapshot{Status: "running", PaymentStatus: "paid", FulfillmentStatus: "running"},
			wantRedemptions: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			gw := &refundPollGateway{stubGateway: &stubGateway{}, proof: tc.proof}
			store, cfg, _, svc := setupAppTest(t, gw.stubGateway)
			config := cfg.Snapshot()
			config.Gateway = gw
			cfg.commitSnapshot(config)
			now := time.Now().UTC().Truncate(time.Second)
			svc.now = func() time.Time { return now }
			paid, expires := now.Add(-time.Minute), now.Add(time.Minute)
			snap := tc.order
			snap.OrderID, snap.MerchantOrderNo, snap.LatestRedemptionID = "ord_test", "merchant_test", "red_test"
			snap.Purpose, snap.ProductCode, snap.Quantity, snap.Currency = "subscription", "plus", 1, "CNY"
			snap.SaleAmount, snap.SupplyAmount, snap.MerchantMargin = &sale, &supply, &margin
			snap.PaidAt, snap.ExpiresAt = &paid, &expires
			snap.CollectionMode, snap.PaymentScope = d.CollectionModePlatformCollect, "retail"
			if tc.procurement {
				snap.CollectionMode, snap.PaymentScope = d.CollectionModeAgentCollect, "procurement"
			}
			if tc.proof != nil {
				snap.RefundRef = tc.proof.Receipt
			}
			record := &d.Order{
				OrderID: 101, ParentOrderID: 100, ProductID: 1, SKUID: 1, ProductCode: snap.ProductCode,
				MerchantOrderNo: snap.MerchantOrderNo, UpstreamOrderID: &snap.OrderID, CreateDispatched: true,
				GroupBuy: tc.groupBuy, CollectionMode: snap.CollectionMode, DeliveryMode: d.DeliveryModeAutoRecharge,
				SettlementCurrency: snap.Currency, SaleAmount: money.FromDecimal(sale), CostFloorAmount: money.FromDecimal(supply),
				Stage: d.StageRecharging, CreatedAt: paid, NextPollAt: &paid,
			}
			if err := store.CreateOrder(record); err != nil {
				t.Fatal(err)
			}
			var orders, redemptions, refunds, completions, enqueued int
			gw.getOrderFn = func(context.Context, string) (*q.OrderSnapshot, error) {
				orders++
				out := snap
				return &out, nil
			}
			gw.getRedemptionFn = func(context.Context, string) (*q.RedemptionSnapshot, error) {
				redemptions++
				return &q.RedemptionSnapshot{OrderID: snap.OrderID, RedemptionID: snap.LatestRedemptionID,
					Status: "succeeded", FulfillmentResolution: "refunded"}, nil
			}
			svc.SetHooks(LifecycleHooks{
				EnqueueSync: func(_ context.Context, id uint, delay time.Duration) error {
					enqueued++
					if id != record.OrderID || delay != 0 {
						t.Errorf("unexpected webhook job: order=%d delay=%s", id, delay)
					}
					return nil
				},
				OnPlatformOrderRefunded: func(_ context.Context, _ *d.Order, receipt string) error {
					refunds++
					if receipt != "rf_full" {
						t.Errorf("unverified buyer refund %q", receipt)
					}
					return nil
				},
				OnOrderSucceeded: func(context.Context, *d.Order) error { completions++; return nil },
			})
			// A delayed duplicate job must not query the same historical order again.
			for range 2 {
				if err := svc.SyncOrder(ctx, record.OrderID); err != nil {
					t.Fatal(err)
				}
				now = now.Add(14 * 24 * time.Hour)
			}
			got, err := store.GetOrderByOrderID(ctx, record.OrderID)
			if err != nil || got == nil {
				t.Fatalf("load order: %v", err)
			}
			if !got.PollStopped || got.NextPollAt != nil || got.CanSubmitRedemption() {
				t.Errorf("still active: stage=%s stopped=%v next=%v", got.Stage, got.PollStopped, got.NextPollAt)
			}
			if tc.order.PaymentStatus == "refunded" && q.PendingPlatformRefund(got) != tc.lateReceipt {
				t.Fatalf("unexpected pending refund: stage=%s exception=%s", got.Stage, got.ExceptionCode)
			}
			wantReceipts := 0
			if tc.proof != nil {
				wantReceipts = 1
			}
			if orders != 1 || redemptions != tc.wantRedemptions || gw.reads != wantReceipts {
				t.Errorf("unexpected reads: orders=%d redemptions=%d receipts=%d", orders, redemptions, gw.reads)
			}
			if refunds != tc.wantRefund || completions != tc.wantCompletion || (got.Stage == d.StageRefunded) != (tc.wantRefund == 1) ||
				(got.Stage == d.StageSucceeded) != (tc.wantCompletion == 1) {
				t.Errorf("stage=%s buyer refunds=%d completions=%d", got.Stage, refunds, completions)
			}
			if tc.groupBuy && (got.PaymentEvidenceIssue != "" || got.PaymentVerifiedAt == nil ||
				got.UpstreamMerchantMargin == nil || !got.UpstreamMerchantMargin.Equal(margin) ||
				got.PriceAdjustmentAmount == nil || !got.PriceAdjustmentAmount.Equal(difference) || !got.SaleAmount.Equal(sale)) {
				t.Errorf("incorrect group adjustment: issue=%q margin=%v adjustment=%v sale=%v", got.PaymentEvidenceIssue,
					got.UpstreamMerchantMargin, got.PriceAdjustmentAmount, got.SaleAmount)
			}
			if !tc.lateReceipt {
				return
			}

			// The order response still lacks a receipt. Only the new signed event supplies it.
			gw.proof = &q.RefundEvidence{Receipt: "rf_full", Kind: "full", Amount: sale}
			event := q.WebhookEnvelope{EventID: "ev_refund", Event: "refund.succeeded", OrderID: snap.OrderID, RefundRef: gw.proof.Receipt}
			for i := range 2 {
				duplicate, _, err := svc.RecordWebhookEvent(ctx, event)
				if err != nil || duplicate != (i > 0) {
					t.Fatalf("webhook %d: duplicate=%v err=%v", i, duplicate, err)
				}
				if i == 0 && (refunds != 0 || gw.reads != 0) {
					t.Fatal("webhook must enqueue verification, not settle the refund directly")
				}
				if err := svc.SyncOrder(ctx, record.OrderID); err != nil {
					t.Fatal(err)
				}
			}
			got, err = store.GetOrderByOrderID(ctx, record.OrderID)
			if err != nil || got == nil || got.Stage != d.StageRefunded || !got.PollStopped || enqueued != 1 ||
				got.NextPollAt != nil || got.WebhookSyncAt != nil || refunds != 1 || completions != 0 ||
				orders != 2 || gw.reads != 1 || redemptions != 0 {
				t.Fatalf("late refund verification: jobs=%d orders=%d receipts=%d redemptions=%d refunds=%d completions=%d err=%v",
					enqueued, orders, gw.reads, redemptions, refunds, completions, err)
			}
		})
	}
}
