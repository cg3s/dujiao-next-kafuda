package application

import (
	"context"
	"net/http"
	"testing"
	"time"

	q "github.com/dujiao-next/internal/modules/quefa/contract"
	d "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/dujiao-next/internal/modules/quefa/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

func pollFixture(t *testing.T, gw *stubGateway, stage d.Stage) (*OrderService, *gormstore.Store, *time.Time) {
	t.Helper()
	store, _, _, svc := setupAppTest(t, gw)
	now := time.Now().UTC().Truncate(time.Second)
	svc.now = func() time.Time { return now }
	id := "up"
	sale := money.FromDecimal(decimal.NewFromInt(100))
	r := &d.Order{OrderID: 2, ParentOrderID: 1, ProductID: 1, SKUID: 1, ProductCode: "plan", MerchantOrderNo: "local",
		CollectionMode: d.CollectionModePlatformCollect, DeliveryMode: d.DeliveryModeAutoRecharge, SettlementCurrency: "CNY",
		CostFloorAmount: sale, SaleAmount: sale, Stage: stage, CreatedAt: now, UpstreamOrderID: &id, CreateDispatched: true}
	if err := store.CreateOrder(r); err != nil {
		t.Fatal(err)
	}
	return svc, store, &now
}

func TestOrdinaryPollCoalescesWorkersAndDefersWebhookOn429(t *testing.T) {
	ctx := t.Context()
	gw := &stubGateway{}
	svc, store, now := pollFixture(t, gw, d.StageWaitingPayment)
	calls := 0
	gw.getOrderFn = func(context.Context, string) (*q.OrderSnapshot, error) {
		calls++
		if calls == 1 {
			if err := svc.SyncOrder(ctx, 2); err != nil {
				t.Fatal(err)
			}
			if result, _ := svc.EvaluateCancelOrExpire(ctx, 1); result.CanClose {
				t.Fatal("concurrent cancellation")
			}
			return nil, &q.APIError{StatusCode: 429, Hints: q.PollHints{RetryAfter: time.Minute, PollAfter: 2 * time.Minute}}
		}
		return &q.OrderSnapshot{OrderID: "up", Status: "expired", LatestRedemptionID: "old"}, nil
	}
	if err := svc.SyncOrder(ctx, 2); err == nil || calls != 1 {
		t.Fatalf("expected a single throttled read: %v calls=%d", err, calls)
	}
	*now = now.Add(time.Minute)
	svc.SetHooks(LifecycleHooks{EnqueueSync: func(_ context.Context, id uint, delay time.Duration) error {
		if id != 2 || delay != time.Minute {
			t.Fatalf("webhook bypassed cooldown: id=%d delay=%s", id, delay)
		}
		return nil
	}})
	if _, _, err := svc.RecordWebhookEvent(ctx, q.WebhookEnvelope{EventID: "evt", OrderID: "up", Event: "order.expired"}); err != nil {
		t.Fatal(err)
	}
	_ = svc.SyncOrder(ctx, 2)
	_ = svc.RefreshOrder(ctx, 2)
	_, _ = svc.EvaluateCancelOrExpire(ctx, 1)
	if ids, err := store.ListDuePollOrderIDs(ctx, *now, 50); err != nil || len(ids) != 0 || calls != 1 {
		t.Fatalf("early query: ids=%v calls=%d err=%v", ids, calls, err)
	}
	*now = now.Add(time.Minute)
	if ids, err := store.ListDuePollOrderIDs(ctx, *now, 50); err != nil || len(ids) != 1 {
		t.Fatalf("check not recovered after cooldown: %v %v", ids, err)
	}
	if err := svc.SyncOrder(ctx, 2); err != nil {
		t.Fatal(err)
	}
	r, err := store.GetOrderByOrderID(ctx, 2)
	if err != nil || r.Stage != d.StageClosed || !r.PollStopped || r.NextPollAt != nil || r.WebhookSyncAt != nil || calls != 2 {
		t.Fatalf("did not close once: %+v calls=%d err=%v", r, calls, err)
	}
}

func TestPollHintsAndRedemptionRetries(t *testing.T) {
	ctx := t.Context()
	gw := &stubGateway{}
	svc, store, now := pollFixture(t, gw, d.StageRecharging)
	orders, tasks := 0, 0
	gw.getOrderFn = func(context.Context, string) (*q.OrderSnapshot, error) {
		orders++
		return &q.OrderSnapshot{OrderID: "up", Status: "running", LatestRedemptionID: "task",
			Hints: q.PollHints{PollAfter: 5 * time.Second}}, nil
	}
	gw.getRedemptionFn = func(context.Context, string) (*q.RedemptionSnapshot, error) {
		tasks++
		switch tasks {
		case 1:
			return &q.RedemptionSnapshot{Status: "running", Hints: q.PollHints{PollAfter: 3 * time.Second}}, nil
		case 2:
			return nil, &q.APIError{StatusCode: http.StatusTooManyRequests, Hints: q.PollHints{RetryAfter: 75 * time.Second}}
		default:
			return &q.RedemptionSnapshot{Status: "failed", RetryAllowed: true, NextAction: "resubmit", AttemptNo: 1, ProgressVersion: 32}, nil
		}
	}
	checkNext := func(delay time.Duration) {
		t.Helper()
		r, err := store.GetOrderByOrderID(ctx, 2)
		if err != nil || r.NextPollAt == nil || !r.NextPollAt.Equal(now.Add(delay)) || r.PollStopped {
			t.Fatalf("want delay %s, got %+v %v", delay, r, err)
		}
	}
	if err := svc.SyncOrder(ctx, 2); err != nil {
		t.Fatal(err)
	}
	checkNext(5 * time.Second)
	*now = now.Add(5 * time.Second)
	if err := svc.SyncOrder(ctx, 2); err == nil {
		t.Fatal("missing task throttle")
	}
	checkNext(75 * time.Second)
	*now = now.Add(74 * time.Second)
	_ = svc.SyncOrder(ctx, 2)
	if orders != 2 || tasks != 2 {
		t.Fatal("early order/task request")
	}
	*now = now.Add(time.Second)
	if err := svc.SyncOrder(ctx, 2); err != nil {
		t.Fatal(err)
	}
	*now = now.Add(14 * 24 * time.Hour)
	checkStopped := func() {
		t.Helper()
		_ = svc.SyncOrder(ctx, 2)
		r, err := store.GetOrderByOrderID(ctx, 2)
		if err != nil || !r.PollStopped || r.NextPollAt != nil || !r.CanSubmitRedemption() || orders != 3 || tasks != 3 {
			t.Fatalf("retryable failure queried: %+v %v orders=%d tasks=%d", r, err, orders, tasks)
		}
	}
	checkStopped()
	input := q.SubmitRedemptionInput{Session: "mock", CustomerConfirmedEmail: true}
	gw.createRedemptionFn = func(context.Context, q.CreateRedemptionRequest, string) (*q.RedemptionSnapshot, error) {
		return nil, &q.APIError{StatusCode: 422}
	}
	if _, err := svc.SubmitRedemption(ctx, 1, input); err == nil {
		t.Fatal("expected input rejection")
	}
	checkStopped()
	gw.createRedemptionFn = func(context.Context, q.CreateRedemptionRequest, string) (*q.RedemptionSnapshot, error) {
		return &q.RedemptionSnapshot{Status: "queued", RedemptionID: "new", AttemptNo: 2, ProgressVersion: 1, Hints: q.PollHints{PollAfter: time.Minute}}, nil
	}
	if _, err := svc.SubmitRedemption(ctx, 1, input); err != nil {
		t.Fatal(err)
	}
	checkNext(time.Minute)
	if r, err := store.GetOrderByOrderID(ctx, 2); err != nil || r.AttemptNo != 2 || r.LatestRedemptionID != "new" || r.ProgressVersion != 1 {
		t.Fatalf("first accepted retry was mistaken for stale progress: %+v err=%v", r, err)
	}
}

func TestPollStopsBeforeFollowingHistory(t *testing.T) {
	for _, status := range []string{"succeeded", "failed", "closed", "expired", "pending", "running", "rate_limited"} {
		t.Run(status, func(t *testing.T) {
			gw := &stubGateway{}
			svc, store, now := pollFixture(t, gw, d.StageWaitingPayment)
			ctx := t.Context()
			calls := 0
			gw.getOrderFn = func(context.Context, string) (*q.OrderSnapshot, error) {
				calls++
				if status == "rate_limited" {
					return nil, &q.APIError{StatusCode: 429, Hints: q.PollHints{PollStop: true, RetryAfter: time.Minute}}
				}
				return &q.OrderSnapshot{OrderID: "up", Status: status, PollStop: status == "running", LatestRedemptionID: "historical",
					PayExpiresAt: now, RetryAllowed: true, NextAction: "resubmit"}, nil
			}
			gw.getRedemptionFn = func(context.Context, string) (*q.RedemptionSnapshot, error) {
				t.Fatal("followed a stopped order to a historical task")
				return nil, nil
			}
			_ = svc.SyncOrder(ctx, 2)
			*now = now.Add(14 * 24 * time.Hour)
			_ = svc.SyncOrder(ctx, 2)
			_, _ = svc.EvaluateCancelOrExpire(ctx, 1)
			r, err := store.GetOrderByOrderID(ctx, 2)
			if err != nil || calls != 1 || !r.PollStopped || r.NextPollAt != nil ||
				status == "failed" && !r.CanSubmitRedemption() || status == "rate_limited" && r.Stage != d.StageWaitingPayment {
				t.Fatalf("unexpected result: %+v calls=%d err=%v", r, calls, err)
			}
		})
	}
}

func TestLateRefundCallbackOnCompletedOrderHasBoundedRecovery(t *testing.T) {
	ctx := t.Context()
	gw := &stubGateway{}
	svc, store, now := pollFixture(t, gw, d.StageSucceeded)
	calls := 0
	gw.getOrderFn = func(context.Context, string) (*q.OrderSnapshot, error) {
		calls++
		return nil, &q.APIError{StatusCode: 503, Retryable: true}
	}
	if _, _, err := svc.RecordWebhookEvent(ctx, q.WebhookEnvelope{EventID: "late", Event: "refund.succeeded", OrderID: "up", RefundRef: "rf_new"}); err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if ids, err := store.ListDuePollOrderIDs(ctx, *now, 50); err != nil || len(ids) != 1 {
			t.Fatalf("missing recovery %d: %v %v", i, ids, err)
		}
		if err := svc.SyncOrder(ctx, 2); err == nil {
			t.Fatal("missing verification failure")
		}
		_ = svc.SyncOrder(ctx, 2)
		*now = now.Add(time.Minute)
	}
	r, err := store.GetOrderByOrderID(ctx, 2)
	if err != nil || calls != 2 || r.Stage != d.StageSucceeded || r.ExceptionCode != "refund_verify" ||
		r.WebhookSyncAt != nil || r.NextPollAt != nil || !r.PollStopped {
		t.Fatalf("unbounded or lost verification: %+v err=%v calls=%d", r, err, calls)
	}
}
