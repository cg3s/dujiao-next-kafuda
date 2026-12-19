package integrationtest_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Exercise production policy and persistence with only an in-process operator.
// Product and card reads are independent of the write response so that
// inventory changes and mismatched settlement evidence can be simulated.
type opGateway struct {
	mock.Reader
	calls, flowReads atomic.Int32
	card             d.Card
	balance          d.Balance
	product          d.CardProduct
	flowKind         string
	flows            []d.Flow
	execute          func(context.Context, d.CardIntent) (d.CardResult, error)
}

func opAmount(s string) *d.Amount {
	a, err := d.ParseAmount(s)
	if err != nil {
		panic(err)
	}
	return &a
}

func opFake() *opGateway {
	return &opGateway{
		balance: d.Balance{
			AvailableBalance: *opAmount("200.00"), TotalBalance: *opAmount("200.00"), FrozenBalance: *opAmount("0.00"),
			PendingDepositAmount: *opAmount("0.00"), EstimatedCardBalance: *opAmount("50.00"),
		},
		product: d.CardProduct{
			ProductCode: "DEMO", CardType: "prepaid", OpenCardInventoryMode: "limited", RemainingOpenCardNum: new(int64(5)),
			MinInitialAmount: opAmount("10.00"), MinRetainedBalance: opAmount("1.00"),
		},
		card: d.Card{CardID: 42, ProductCode: "DEMO", Status: "ACTIVE", LastFour: "0042", Balance: opAmount("50.00")},
	}
}

func (f *opGateway) Balance(context.Context) (d.Balance, error) { return f.balance, nil }

func (f *opGateway) Products(context.Context) ([]d.CardProduct, error) {
	return []d.CardProduct{f.product}, nil
}

func (f *opGateway) Card(_ context.Context, id int64) (d.Card, error) {
	if id != f.card.CardID {
		return d.Card{}, d.ErrInvalid
	}
	return f.card, nil
}

func (f *opGateway) Flows(_ context.Context, id int64, kind string, page int) ([]d.Flow, error) {
	f.flowReads.Add(1)
	if id != f.card.CardID || kind != f.flowKind || page < 1 {
		return nil, d.ErrInvalid
	}
	if page > 1 {
		return []d.Flow{}, nil
	}
	return f.flows, nil
}

func (f *opGateway) Execute(ctx context.Context, in d.CardIntent) (d.CardResult, error) {
	f.calls.Add(1)
	if f.execute == nil {
		return d.CardResult{}, errors.New("unexpected card write")
	}
	return f.execute(ctx, in)
}

func (f *opGateway) live() app.Live {
	return app.Live{Scope: "merchant-1", Reader: f, Operator: f, AllowedActions: []string{"create", "recharge", "freeze", "unfreeze", "refund", "delete"}, MaxAmount: "100.00"}
}

func opService(db *gorm.DB, live app.Live) *app.Service {
	return app.New(gormstore.New(db), c.Simulation{}, live)
}

func opEnable(t *testing.T, s *app.Service) uint64 {
	t.Helper()
	cfg, err := s.Config(t.Context())
	readCheck(t, err)
	next, err := s.Configure(t.Context(), 1, app.ConfigInput{Version: cfg.Version, Mode: d.ModeProduction, Enabled: true, CardOperationsEnabled: true})
	readCheck(t, err)
	if !next.CardOperationsEnabled || !next.LiveWrites || next.SalesEnabled || next.Mode != d.ModeProduction || next.Version != cfg.Version+1 {
		t.Fatal("invalid card-operation capabilities")
	}
	return next.Version
}

func opRequest(v uint64, action string) app.CardRequest {
	req := app.CardRequest{Version: v, RequestID: uuid.NewString(), Action: action, CardID: 42}
	switch action {
	case "create":
		req.CardID, req.ProductCode, req.Amount = 0, "DEMO", "20.00"
	case "refund", "recharge":
		req.Amount = "20.00"
	}
	return req
}

func opAsk(t *testing.T, s *app.Service, req app.CardRequest) d.Operation {
	t.Helper()
	o, err := s.RequestCard(t.Context(), 1, req)
	readCheck(t, err)
	if o.ID == 0 || o.Status != d.AwaitingApproval || o.Actor != 1 || o.Approver != 0 || o.Action != req.Action || o.CardID != req.CardID {
		t.Fatal("request did not create the expected pending approval")
	}
	return o
}

func opDue(t *testing.T, db *gorm.DB, id uint) {
	t.Helper()
	res := db.Model(&d.Operation{}).Where("id = ?", id).UpdateColumn("next_check_at", time.Now().UTC().Add(-time.Minute))
	readCheck(t, res.Error)
	if res.RowsAffected != 1 {
		t.Fatal("missing operation")
	}
}

func opLoad(t *testing.T, db *gorm.DB, id uint) d.Operation {
	t.Helper()
	var op d.Operation
	readCheck(t, db.First(&op, id).Error)
	return op
}

func TestProductionNeverInheritsLegacySimulation(t *testing.T) {
	db := readDB(t)
	ctx := t.Context()
	old := d.Defaults()
	old.Mode, old.Enabled, old.Book = d.ModeMock, true, d.NewCardBook()
	readCheck(t, db.Create(&old).Error)
	f := opFake()
	s := opService(db, f.live())
	cfg, err := s.Config(ctx)
	readCheck(t, err)
	if cfg.Mode != d.ModeProduction || cfg.Enabled || cfg.LiveWrites || cfg.DetailReconcileEnabled {
		t.Fatal("legacy mode granted live access")
	}
	if _, err := s.Read(ctx, 1, app.Query{Resource: "balance", Version: cfg.Version}); !errors.Is(err, d.ErrBlocked) {
		t.Fatal("legacy mode switched to a live reader", err)
	}
	if _, err := s.Configure(ctx, 1, app.ConfigInput{Version: cfg.Version, Mode: d.ModeMock, Enabled: true}); err == nil {
		t.Fatal("production accepted a simulation mode")
	}
	v := opEnable(t, s)
	op := opAsk(t, s, opRequest(v, "create"))
	next := f.live()
	next.MaxAmount = "200"
	after := opService(db, next)
	cfg, err = after.Config(ctx)
	readCheck(t, err)
	if cfg.LiveWrites || !cfg.Enabled {
		t.Fatal("changed financial policy failed to isolate card access")
	}
	if _, err = after.ReviewCard(ctx, 2, v, op.ID, "approve"); err == nil {
		t.Fatal("changed limit inherited approval")
	}
	v = opEnable(t, after)
	ops, err := after.Operations(ctx, 2, v, 1)
	readCheck(t, err)
	if len(ops) != 1 || ops[0].CanApprove {
		t.Fatal("stale approval is actionable")
	}
	if _, err = after.ReviewCard(ctx, 2, v, op.ID, "approve"); !errors.Is(err, d.ErrConflict) {
		t.Fatal("stale approval bypassed settings version")
	}
	rejected, err := after.ReviewCard(ctx, 2, v, op.ID, "reject")
	readCheck(t, err)
	if rejected.Status != d.Rejected || f.calls.Load() != 0 {
		t.Fatal("stale request was dispatched")
	}
}

func TestProductionCardPermissionsAndScope(t *testing.T) {
	db := readDB(t)
	ctx := t.Context()
	f := opFake()
	s := opService(db, f.live())
	cfg, err := s.Config(ctx)
	readCheck(t, err)
	if cfg.Enabled || cfg.CardOperationsEnabled || cfg.LiveWrites || cfg.SalesEnabled {
		t.Fatal("card writes enabled on a fresh install")
	}
	if _, err = s.RequestCard(ctx, 1, opRequest(cfg.Version, "freeze")); err == nil {
		t.Fatal("card request accepted before opt-in")
	}
	for _, mutate := range []func(*app.Live){
		func(l *app.Live) { l.Operator = nil },
		func(l *app.Live) { l.MaxAmount = "0" },
		func(l *app.Live) { l.AllowedActions = nil },
		func(l *app.Live) { l.AllowedActions = []string{"recharge", "unknown"} },
	} {
		live := f.live()
		mutate(&live)
		_, err := opService(db, live).Configure(ctx, 1, app.ConfigInput{Version: cfg.Version, Mode: d.ModeProduction, Enabled: true, CardOperationsEnabled: true})
		if !errors.Is(err, d.ErrBlocked) {
			t.Fatal("admin bypassed invalid deployment grants", err)
		}
	}
	readOnly, err := s.Configure(ctx, 1, app.ConfigInput{Version: cfg.Version, Mode: d.ModeProduction, Enabled: true})
	readCheck(t, err)
	if readOnly.CardOperationsEnabled || readOnly.LiveWrites {
		t.Fatal("reads unexpectedly enabled card mutations")
	}
	if _, err = s.RequestCard(ctx, 1, opRequest(readOnly.Version, "freeze")); err == nil {
		t.Fatal("card request accepted with only reads enabled")
	}
	if _, err = s.Read(ctx, 1, app.Query{Resource: "balance", Version: readOnly.Version}); err != nil {
		t.Fatal(err)
	}
	v := opEnable(t, s)
	req := opRequest(v, "freeze")
	if _, err = s.RequestCard(ctx, 0, req); !errors.Is(err, d.ErrForbidden) {
		t.Fatal("anonymous card request", err)
	}
	if _, err = s.Operations(ctx, 0, v, 1); !errors.Is(err, d.ErrForbidden) {
		t.Fatal("anonymous operation history", err)
	}
	if _, err = s.RequestCard(ctx, 1, opRequest(v-1, "freeze")); err == nil {
		t.Fatal("stale request accepted")
	}
	limited := f.live()
	limited.AllowedActions = []string{"recharge"}
	if _, err = opService(db, limited).RequestCard(ctx, 1, req); err == nil {
		t.Fatal("action passed deployment allowlist")
	}
	op := opAsk(t, s, req)
	retry, err := s.RequestCard(ctx, 1, req)
	readCheck(t, err)
	if retry.ID != op.ID {
		t.Fatal("same request created duplicate approval")
	}
	modified := req
	modified.Action = "delete"
	if _, err = s.RequestCard(ctx, 1, modified); err == nil {
		t.Fatal("reused request id accepted a different action")
	}
	for _, actor := range []uint{0, 1} {
		if _, err = s.ReviewCard(ctx, actor, v, op.ID, "approve"); !errors.Is(err, d.ErrForbidden) {
			t.Fatalf("actor %d bypassed review separation: %v", actor, err)
		}
	}
	if _, err = s.ReviewCard(ctx, 2, v-1, op.ID, "approve"); err == nil {
		t.Fatal("stale review accepted")
	}
	if _, err = s.ReviewCard(ctx, 2, v, op.ID, "invalid"); err == nil {
		t.Fatal("unknown decision accepted")
	}
	rotated := f.live()
	rotated.Scope = "merchant-2"
	other := opService(db, rotated)
	cfg, err = other.Config(ctx)
	readCheck(t, err)
	if cfg.CardOperationsEnabled {
		t.Fatal("rotated merchant inherited opt-in")
	}
	if _, err = other.ReviewCard(ctx, 2, v, op.ID, "approve"); err == nil {
		t.Fatal("other merchant approved request")
	}
	v = opEnable(t, other)
	if rows, err := other.Operations(ctx, 2, v, 1); err != nil || len(rows) != 0 {
		t.Fatal("other merchant saw pending approvals", err)
	}
	if _, err = other.ReviewCard(ctx, 2, v, op.ID, "approve"); err == nil {
		t.Fatal("foreign operation accessible after re-enabling")
	}
	if f.calls.Load() != 0 || opLoad(t, db, op.ID).Status != d.AwaitingApproval {
		t.Fatal("unauthorized approval changed upstream state")
	}
}

func TestProductionCardApprovalAndRecovery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "operations.db")
	opApprovalAndRecovery(t, func() *gorm.DB { return readOpen(t, path) })
}

// Exercise the same crash, rollback and duplicate-submit invariants on a
// single SQLite connection and through independent PostgreSQL connections.
func opApprovalAndRecovery(t *testing.T, open func() *gorm.DB) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	db := open()
	f := opFake()
	s := opService(db, f.live())
	v := opEnable(t, s)
	req := opRequest(v, "recharge")
	op := opAsk(t, s, req)
	original := opLoad(t, db, op.ID)
	if original.Key == "" || original.Key == req.RequestID || f.calls.Load() != 0 {
		t.Fatal("missing independent key or premature card write")
	}
	rows, err := s.Operations(ctx, 2, v, 1)
	readCheck(t, err)
	if len(rows) != 1 || rows[0].ID != op.ID {
		t.Fatal("missing pending approval")
	}
	public, err := json.Marshal(rows)
	readCheck(t, err)
	for _, private := range []string{original.Key, req.RequestID, "merchant-1"} {
		if strings.Contains(string(public), private) {
			t.Fatal("approval history exposed internal merchant data")
		}
	}
	abort := errors.New("simulated transaction abort")
	err = gormstore.New(db).Change(ctx, func(r c.Records, cfg *d.Settings) error {
		claim, err := r.Operation(original.Scope, op.ID)
		if err != nil {
			return err
		}
		if claim == nil {
			return d.ErrInvalid
		}
		claim.Status = d.Submitting
		if err := r.SaveOperation(claim); err != nil {
			return err
		}
		if err := r.Audit(&d.Audit{Actor: 2, Action: "aborted_claim"}); err != nil {
			return err
		}
		return abort
	})
	var audits int64
	readCheck(t, db.Model(&d.Audit{}).Where("action = ?", "aborted_claim").Count(&audits).Error)
	if !errors.Is(err, abort) || opLoad(t, db, op.ID).Status != d.AwaitingApproval || audits != 0 {
		t.Fatal("aborted claim or audit persisted")
	}
	const orderNo = "TEST-FUND-1"
	f.execute = func(callCtx context.Context, intent d.CardIntent) (d.CardResult, error) {
		// Visibility from a separate read also proves the HTTP boundary
		// does not hold SQLite's sole connection during the gateway call.
		var saved d.Operation
		check, stop := context.WithTimeout(callCtx, 5*time.Second)
		defer stop()
		if err := db.WithContext(check).First(&saved, op.ID).Error; err != nil || saved.Status != d.Submitting || saved.Approver != 2 || intent != original.Intent() {
			t.Errorf("gateway called without a committed claim: %v", err)
			return d.CardResult{}, d.ErrConflict
		}
		return d.CardResult{Outcome: d.Pending, OrderNo: orderNo, FeeAmount: "0.20", TotalDebitAmount: "20.20", RetryAfterSeconds: 120}, nil
	}
	const workers = 4
	start := make(chan struct{})
	results := make(chan error, workers)
	for range workers {
		go func() {
			<-start
			_, err := s.ReviewCard(ctx, 2, v, op.ID, "approve")
			results <- err
		}()
	}
	earliestCheck := time.Now().UTC().Truncate(time.Microsecond).Add(120 * time.Second)
	close(start)
	accepted := 0
	for range workers {
		if err := <-results; err == nil {
			accepted++
		} else if !errors.Is(err, d.ErrConflict) && !errors.Is(err, d.ErrBusy) {
			t.Errorf("approval race: %v", err)
		}
	}
	pending := opLoad(t, db, op.ID)
	if accepted != 1 || f.calls.Load() != 1 || pending.Status != d.Processing || pending.OrderNo != orderNo ||
		pending.NextCheckAt == nil || pending.NextCheckAt.Before(earliestCheck) {
		t.Fatalf("approval race: accepted=%d calls=%d status=%s", accepted, f.calls.Load(), pending.Status)
	}
	if _, err = s.RequestCard(ctx, 1, opRequest(v, "freeze")); err == nil {
		t.Fatal("same card was not locked")
	}
	pool, err := db.DB()
	readCheck(t, err)
	readCheck(t, pool.Close())
	db = open()
	s = opService(db, f.live())
	persisted := opLoad(t, db, op.ID)
	if persisted.Intent() != original.Intent() || persisted.Status != d.Processing || persisted.OrderNo != orderNo {
		t.Fatal("restarting and migrating changed the approved intent")
	}
	if _, err = s.ReviewCard(ctx, 2, v, op.ID, "reconcile"); err == nil || f.flowReads.Load() != 0 {
		t.Fatal("restart ignored the retry delay")
	}
	f.flowKind = "recharge"
	correct := d.Flow{OrderNo: orderNo, Status: "success", Amount: opAmount("20.00"), FeeAmount: opAmount("0.20")}
	for _, mutate := range []func(*d.Flow){
		func(flow *d.Flow) { flow.OrderNo = "ANOTHER-ORDER" },
		func(flow *d.Flow) { flow.Amount = opAmount("20.01") },
		func(flow *d.Flow) { flow.FeeAmount = opAmount("0.19") },
		func(flow *d.Flow) { flow.Status = "processing" },
	} {
		flow := correct
		mutate(&flow)
		f.flows = []d.Flow{flow}
		opDue(t, db, op.ID)
		reads := f.flowReads.Load()
		_, err = s.ReviewCard(ctx, 2, v, op.ID, "reconcile")
		readCheck(t, err)
		if f.flowReads.Load() != reads+1 {
			t.Fatal("reconciliation did not check original order flow")
		}
		if status := opLoad(t, db, op.ID).Status; status != d.Processing && status != d.Uncertain {
			t.Fatalf("non-matching flow finalized as %s", status)
		}
	}
	f.flows = []d.Flow{correct}
	opDue(t, db, op.ID)
	done, err := s.ReviewCard(ctx, 2, v, op.ID, "reconcile")
	readCheck(t, err)
	if done.Status != d.OperationSucceeded || done.OrderNo != orderNo || done.Amount != req.Amount || done.FeeAmount != "0.20" || done.TotalDebitAmount != "20.20" || f.calls.Load() != 1 {
		t.Fatal("matching funding flow did not settle exactly once")
	}
	_, _ = s.ReviewCard(ctx, 2, v, op.ID, "approve")
	_, _ = s.ReviewCard(ctx, 2, v, op.ID, "replay")
	if f.calls.Load() != 1 || opLoad(t, db, op.ID).Status != d.OperationSucceeded {
		t.Fatal("terminal operation replayed")
	}
}

func TestProductionCardRejectAndLimits(t *testing.T) {
	ctx := t.Context()
	db := readDB(t)
	f := opFake()
	s := opService(db, f.live())
	v := opEnable(t, s)
	request := opRequest(v, "freeze")
	pending := opAsk(t, s, request)
	rejected, err := s.ReviewCard(ctx, 2, v, pending.ID, "reject")
	readCheck(t, err)
	if rejected.Status != d.Rejected || rejected.Approver != 2 {
		t.Fatal("rejection not attributed to the reviewer")
	}
	if _, err := s.ReviewCard(ctx, 2, v, pending.ID, "approve"); err == nil {
		t.Fatal("approved a rejected operation")
	}
	for _, mutate := range []func(*app.CardRequest){
		func(r *app.CardRequest) { r.RequestID = "not-a-uuid" },
		func(r *app.CardRequest) { r.Action = "unknown" },
		func(r *app.CardRequest) { r.CardID = 0 },
		func(r *app.CardRequest) { r.ProductCode = "DEMO" },
		func(r *app.CardRequest) { r.Amount = "0.00" },
		func(r *app.CardRequest) { r.Amount = "100.01" },
		func(r *app.CardRequest) { r.Amount = "1e2" },
	} {
		in := opRequest(v, "recharge")
		mutate(&in)
		if _, err = s.RequestCard(ctx, 1, in); err == nil {
			t.Fatal("accepted malformed or over-limit request")
		}
	}
	if f.calls.Load() != 0 {
		t.Fatal("rejected operation reached operator")
	}
}

func TestProductionCardChecksFreshEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, action string
		change       func(*opGateway)
	}{
		{"inactive card", "unfreeze", func(f *opGateway) { f.card.Status = "DELETED" }},
		{"frozen card", "recharge", func(f *opGateway) { f.card.Status = "CANCELLED" }},
		{"minimum retained", "refund", func(f *opGateway) { f.card.Balance = opAmount("20.99") }},
		{"unknown minimum", "refund", func(f *opGateway) { f.product.MinRetainedBalance = nil }},
		{"no inventory", "create", func(f *opGateway) { f.product.RemainingOpenCardNum = new(int64(0)) }},
		{"increased minimum", "create", func(f *opGateway) { f.product.MinInitialAmount = opAmount("20.01") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := opFake()
			if tc.action == "unfreeze" {
				f.card.Status = "CANCELLED"
			}
			s := opService(readDB(t), f.live())
			v := opEnable(t, s)
			o := opAsk(t, s, opRequest(v, tc.action))
			tc.change(f)
			_, err := s.ReviewCard(t.Context(), 2, v, o.ID, "approve")
			if err == nil || f.calls.Load() != 0 {
				t.Fatal("changed upstream limits were ignored")
			}
		})
	}
}

func TestProductionCardTimeoutUsesOnlyReadEvidence(t *testing.T) {
	ctx := t.Context()
	db := readDB(t)
	f := opFake()
	f.execute = func(context.Context, d.CardIntent) (d.CardResult, error) {
		return d.CardResult{}, context.DeadlineExceeded
	}
	s := opService(db, f.live())
	v := opEnable(t, s)
	o := opAsk(t, s, opRequest(v, "freeze"))
	_, err := s.ReviewCard(ctx, 2, v, o.ID, "approve")
	readCheck(t, err)
	pending := opLoad(t, db, o.ID)
	if pending.Status != d.Uncertain || f.calls.Load() != 1 {
		t.Fatal("timeout lost pending claim")
	}
	if _, err := s.RequestCard(ctx, 1, opRequest(v, "delete")); err == nil {
		t.Fatal("unresolved freeze did not block new operation")
	}
	opDue(t, db, o.ID)
	if _, err := s.ReviewCard(ctx, 2, v, o.ID, "replay"); err == nil {
		t.Fatal("unexpected state mutation replay")
	}
	// Turning off card mutations must still permit independent read-only recovery.
	cfg, err := s.Configure(ctx, 1, app.ConfigInput{Version: v, Mode: d.ModeProduction, Enabled: true})
	readCheck(t, err)
	if cfg.LiveWrites {
		t.Fatal("writes remained enabled")
	}
	v = cfg.Version
	s = opService(db, app.Live{Reader: f, Scope: f.live().Scope})
	f.card.Status = "CANCELLED"
	resolved, err := s.ReviewCard(ctx, 2, v, o.ID, "reconcile")
	readCheck(t, err)
	if resolved.Status != d.OperationSucceeded || f.calls.Load() != 1 {
		t.Fatal("card state was not reconciled read-only")
	}
}

func TestProductionCardRefundAndDeleteEvidence(t *testing.T) {
	ctx := t.Context()
	db := readDB(t)
	f := opFake()
	f.card.Status = "CANCELLED"
	f.flowKind = "refund"
	f.flows = []d.Flow{{OrderNo: "TEST-RETURN-1", Status: "success", Amount: opAmount("20.00"), FeeAmount: opAmount("0.15")}}
	f.execute = func(_ context.Context, in d.CardIntent) (d.CardResult, error) {
		switch in.Action {
		case "unfreeze":
			return d.CardResult{Outcome: d.Succeeded, CardID: 42}, nil
		case "refund":
			return d.CardResult{OrderNo: "TEST-RETURN-1", FeeAmount: "0.15", CreditAmount: "19.85"}, nil
		case "delete":
			return d.CardResult{Outcome: d.Succeeded, CardID: 42, RefundedAmount: "0.95"}, nil
		default:
			return d.CardResult{}, d.ErrInvalid
		}
	}
	s := opService(db, f.live())
	v := opEnable(t, s)
	approve := func(action string) d.Operation {
		t.Helper()
		pending := opAsk(t, s, opRequest(v, action))
		approved, err := s.ReviewCard(ctx, 2, v, pending.ID, "approve")
		readCheck(t, err)
		return approved
	}
	if op := approve("unfreeze"); op.Status != d.OperationSucceeded || op.CardID != 42 {
		t.Fatal("unfreeze did not match card")
	}
	f.card.Status = "ACTIVE"
	f.card.Balance = opAmount("21.00")
	pending := approve("refund")
	if pending.Status != d.Uncertain || pending.OrderNo != "TEST-RETURN-1" {
		t.Fatal("unconfirmed refund treated as final")
	}
	opDue(t, db, pending.ID)
	done, err := s.ReviewCard(ctx, 2, v, pending.ID, "reconcile")
	readCheck(t, err)
	if done.Status != d.OperationSucceeded || done.CreditAmount != "19.85" || done.FeeAmount != "0.15" || f.calls.Load() != 2 {
		t.Fatal("refund not resolved through fee-adjusted flow")
	}
	f.card.Balance = opAmount("1.00")
	deleted := approve("delete")
	if deleted.Status != d.OperationSucceeded || deleted.RefundedAmount != "0.95" || f.calls.Load() != 3 {
		t.Fatal("used a balance snapshot instead of the actual deletion refund")
	}
}

func TestProductionCardReplayBoundToOriginalApproval(t *testing.T) {
	ctx := t.Context()
	db := readDB(t)
	f := opFake()
	s := opService(db, f.live())
	v := opEnable(t, s)
	o := opAsk(t, s, opRequest(v, "create"))
	initial := opLoad(t, db, o.ID).Intent()
	f.execute = func(_ context.Context, in d.CardIntent) (d.CardResult, error) {
		if in != initial {
			t.Error("changed idempotency key or card arguments during recovery")
		}
		if f.calls.Load() == 1 {
			return d.CardResult{Outcome: d.Pending, OrderNo: "TEST-CREATE-1", RetryAfterSeconds: 20, OpenCardFee: "0.40", RechargeFee: "0.10", FeeAmount: "0.50"}, nil
		}
		return d.CardResult{Outcome: d.Succeeded, OrderNo: "TEST-CREATE-1", CardID: 80, OpenCardFee: "0.50000000", RechargeFee: "0.00000000", FeeAmount: "0.50", TotalDebitAmount: "20.50"}, nil
	}
	pending, err := s.ReviewCard(ctx, 2, v, o.ID, "approve")
	readCheck(t, err)
	if pending.Status != d.Processing || pending.CardID != 0 || pending.OpenCardFee != "" || pending.RechargeFee != "" {
		t.Fatal("processing issued a card or recorded unsettled fees")
	}
	if _, err = s.ReviewCard(ctx, 2, v, o.ID, "replay"); err == nil {
		t.Fatal("replayed before retry lower bound")
	}
	opDue(t, db, o.ID)
	for _, actor := range []uint{1, 3} {
		if _, err = s.ReviewCard(ctx, actor, v, o.ID, "replay"); err == nil {
			t.Fatal("replay allowed without original approval")
		}
	}
	if _, err = s.ReviewCard(ctx, 2, v, o.ID, "reconcile"); err == nil || f.calls.Load() != 1 {
		t.Fatal("read-only reconciliation triggered card creation")
	}
	done, err := s.ReviewCard(ctx, 2, v, o.ID, "replay")
	readCheck(t, err)
	if done.Status != d.OperationSucceeded || done.CardID != 80 || f.calls.Load() != 2 {
		t.Fatal("missing original card result")
	}
	receipt, err := json.Marshal(opLoad(t, db, o.ID))
	readCheck(t, err)
	if !strings.Contains(string(receipt), `"open_card_fee":"0.50000000"`) || !strings.Contains(string(receipt), `"recharge_fee":"0.00000000"`) {
		t.Fatal("lost the final fee breakdown or explicit zero after replay")
	}
	next := opAsk(t, s, opRequest(v, "create"))
	f.execute = func(context.Context, d.CardIntent) (d.CardResult, error) {
		return d.CardResult{Outcome: d.Succeeded, OrderNo: "TEST-CREATE-2", CardID: 80, OpenCardFee: "0.40", RechargeFee: "0.10", FeeAmount: "0.50", TotalDebitAmount: "20.50"}, nil
	}
	duplicate, err := s.ReviewCard(ctx, 2, v, next.ID, "approve")
	readCheck(t, err)
	if duplicate.Status != d.Uncertain || duplicate.CardID != 0 || duplicate.OpenCardFee != "" || duplicate.RechargeFee != "" {
		t.Fatal("card id or fees assigned to two create operations")
	}
}
