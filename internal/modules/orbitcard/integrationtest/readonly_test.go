package integrationtest_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	"github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Both simulated sources intentionally use the same task number. Access must
// come from the binding's source and merchant scope, not the identifier alone.
const readTask = "DEMO-SUB-001"

type readFake struct {
	mock.Reader
	lists, details atomic.Int32
	list           func(context.Context, int) ([]d.Summary, error)
	detail         func(context.Context, d.SubscriptionRef) (d.Subscription, error)
}

func (f *readFake) Orders(ctx context.Context, page int) ([]d.Summary, error) {
	f.lists.Add(1)
	if f.list != nil {
		return f.list(ctx, page)
	}
	return f.Reader.Orders(ctx, page)
}

func (f *readFake) Verify(ctx context.Context, ref d.SubscriptionRef) (d.Subscription, error) {
	f.details.Add(1)
	if f.detail != nil {
		return f.detail(ctx, ref)
	}
	return f.Reader.Verify(ctx, ref)
}

func readCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func readDB(t *testing.T) *gorm.DB {
	t.Helper()
	return readOpen(t, ":memory:")
}

func readOpen(t *testing.T, path string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	readCheck(t, err)
	pool, err := db.DB()
	readCheck(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	readCheck(t, db.AutoMigrate(gormstore.Models()...))
	readCheck(t, db.AutoMigrate(gormstore.Models()...))
	return db
}

func readService(db *gorm.DB, live app.Live) *app.Service {
	return app.New(gormstore.New(db), contract.Simulation{Reader: mock.Reader{}}, live)
}

func readEnable(t *testing.T, s *app.Service, mode string, detail bool) uint64 {
	t.Helper()
	cfg, err := s.Config(t.Context())
	readCheck(t, err)
	next, err := s.Configure(t.Context(), 1, app.ConfigInput{Version: cfg.Version, Enabled: true, Mode: mode, DetailReconcileEnabled: detail})
	readCheck(t, err)
	if next.Version != cfg.Version+1 || !next.Enabled || next.Mode != mode || next.DetailReconcileEnabled != detail || next.SalesEnabled || next.LiveWrites {
		t.Fatal("unexpected capabilities after opt-in")
	}
	return next.Version
}

func readOrders(t *testing.T, s *app.Service, v uint64) d.SubscriptionRef {
	t.Helper()
	data, err := s.Read(t.Context(), 1, app.Query{Resource: "orders", Version: v, Page: 1})
	readCheck(t, err)
	rows := data.([]d.Summary)
	if len(rows) != 1 || rows[0].TaskNo != readTask {
		t.Fatal("missing expected synthetic order")
	}
	return rows[0].SubscriptionRef
}

func readDenied(t *testing.T, s *app.Service, v uint64, want error) {
	t.Helper()
	got, err := s.Verify(t.Context(), 1, v, app.VerifyInput{TaskNo: readTask, Confirmed: true})
	if !errors.Is(err, want) || got != (d.Subscription{}) {
		t.Fatalf("expected empty verification and %v, got %v", want, err)
	}
}

func TestReadDefaultDisabledAndMockOnly(t *testing.T) {
	ctx := t.Context()
	db := readDB(t)
	s := readService(db, app.Live{})
	cfg, err := s.Config(ctx)
	readCheck(t, err)
	if cfg.Version != 1 || cfg.Mode != d.ModeProduction || cfg.Enabled || cfg.ReadReady || cfg.DetailReady ||
		cfg.LiveWrites || cfg.SalesEnabled || cfg.DetailReconcileEnabled {
		t.Fatal("fresh installation enabled a capability")
	}
	if _, err := s.Read(ctx, 1, app.Query{Version: 1, Resource: "balance"}); !errors.Is(err, d.ErrBlocked) {
		t.Fatal(err)
	}
	readDenied(t, s, 1, d.ErrBlocked)
	if _, err := s.Configure(ctx, 0, app.ConfigInput{Mode: d.ModeMock, Version: 1, Enabled: true}); !errors.Is(err, d.ErrForbidden) {
		t.Fatal(err)
	}
	for _, in := range []app.ConfigInput{
		{Mode: d.ModeReadOnly, Enabled: true, Version: 1},
		{Mode: d.ModeMock, Enabled: true, Version: 1, DetailReconcileEnabled: true},
		{Mode: d.ModeReadOnly, Version: 1, DetailReconcileEnabled: true},
	} {
		if _, err := s.Configure(ctx, 1, in); !errors.Is(err, d.ErrBlocked) {
			t.Fatal("invalid opt-in accepted", err)
		}
	}
	v := readEnable(t, s, d.ModeMock, false)
	if v != 2 {
		t.Fatal("rejected operations changed version")
	}
	if _, err := s.Read(ctx, 0, app.Query{Version: v, Resource: "balance"}); !errors.Is(err, d.ErrForbidden) {
		t.Fatal(err)
	}
	if _, err := s.Read(ctx, 1, app.Query{Version: v, Resource: "getSubscription"}); !errors.Is(err, d.ErrInvalid) {
		t.Fatal("detail lookup exposed as generic read")
	}
	for _, resource := range []string{"plans", "regions", "balance", "products", "cards", "card", "transactions", "flows"} {
		data, err := s.Read(ctx, 1, app.Query{Resource: resource, Version: v, Page: 1, CardID: 1, PlanType: "gpt-plus", Kind: "recharge"})
		if err != nil || data == nil {
			t.Fatalf("mock %s failed: %v", resource, err)
		}
	}
	readDenied(t, s, v, d.ErrForbidden)
	ref := readOrders(t, s, v)
	if _, err := s.Verify(ctx, 1, v, app.VerifyInput{TaskNo: readTask}); !errors.Is(err, d.ErrForbidden) {
		t.Fatal("missing explicit consent")
	}
	if _, err := s.Verify(ctx, 0, v, app.VerifyInput{TaskNo: readTask, Confirmed: true}); !errors.Is(err, d.ErrForbidden) {
		t.Fatal("missing actor")
	}
	if _, err := s.Verify(ctx, 1, v, app.VerifyInput{TaskNo: "unknown", Confirmed: true}); !errors.Is(err, d.ErrForbidden) {
		t.Fatal("unbound lookup accepted")
	}
	result, err := s.Verify(ctx, 1, v, app.VerifyInput{TaskNo: readTask, Confirmed: true})
	readCheck(t, err)
	if result.SubscriptionRef != ref || result.Outcome != d.Succeeded {
		t.Fatal("unexpected verification")
	}
	readDenied(t, s, v, d.ErrBusy)
	var events []d.Audit
	readCheck(t, db.Order("id").Find(&events).Error)
	if len(events) != 3 || events[0].Action != "configure" || events[1].Action != "verify" || events[2].Action != "verify_review" ||
		events[2].Reference != readTask || events[2].Actor != 1 || events[2].Version != v {
		t.Fatal("incomplete audit history")
	}
	var binding d.Binding
	readCheck(t, db.First(&binding).Error)
	if !binding.ReviewRequired || binding.LastSource != "upstream" || binding.LastOutcome != d.Succeeded || binding.LastFeeStatus != d.FeeChargePending {
		t.Fatal("pending fee must be reviewed independently of subscription success")
	}
}

func TestReadSourceOptInAndKeyRotation(t *testing.T) {
	ctx := t.Context()
	db := readDB(t)
	f := &readFake{}
	live := app.Live{Reader: f, Scope: "scope-a", AllowDetails: true}
	s := readService(db, live)
	mockVersion := readEnable(t, s, d.ModeMock, false)
	readOrders(t, s, mockVersion)
	withoutGrant := readService(db, app.Live{Reader: f, Scope: live.Scope})
	if _, err := withoutGrant.Configure(ctx, 1, app.ConfigInput{Version: mockVersion, Mode: d.ModeReadOnly, Enabled: true, DetailReconcileEnabled: true}); !errors.Is(err, d.ErrBlocked) {
		t.Fatal("UI bypassed deployment permission")
	}
	v := readEnable(t, s, d.ModeReadOnly, false)
	if _, err := s.Read(ctx, 1, app.Query{Version: mockVersion, Resource: "orders", Page: 1}); !errors.Is(err, d.ErrConflict) {
		t.Fatal("stale mock tab used live source")
	}
	readDenied(t, s, mockVersion, d.ErrConflict)
	readDenied(t, s, v, d.ErrBlocked)
	v = readEnable(t, s, d.ModeReadOnly, true)
	readDenied(t, s, v, d.ErrForbidden)
	if f.lists.Load() != 0 || f.details.Load() != 0 {
		t.Fatal("configuration or stale request triggered a call")
	}
	ref := readOrders(t, s, v)
	readOrders(t, s, v)
	readDenied(t, withoutGrant, v, d.ErrBlocked)
	if f.lists.Load() != 2 || f.details.Load() != 0 {
		t.Fatal("list unexpectedly verified orders")
	}
	result, err := s.Verify(ctx, 1, v, app.VerifyInput{TaskNo: readTask, Confirmed: true})
	readCheck(t, err)
	if result.SubscriptionRef != ref || f.details.Load() != 1 {
		t.Fatal("lookup was not scoped to original order")
	}
	readDenied(t, readService(db, live), v, d.ErrBusy)

	// A restarted server with different credentials must require a new
	// operator opt-in and a fresh source-specific order list.
	rotated := &readFake{}
	next := readService(db, app.Live{Reader: rotated, Scope: "scope-b", AllowDetails: true})
	cfg, err := next.Config(ctx)
	readCheck(t, err)
	if cfg.Enabled || cfg.DetailReconcileEnabled || !cfg.ReadReady || !cfg.DetailReady {
		t.Fatal("new key inherited previous consent")
	}
	if _, err := next.Read(ctx, 1, app.Query{Version: v, Resource: "orders", Page: 1}); !errors.Is(err, d.ErrBlocked) {
		t.Fatal(err)
	}
	readDenied(t, next, v, d.ErrBlocked)
	v = readEnable(t, next, d.ModeReadOnly, true)
	readDenied(t, next, v, d.ErrForbidden)
	readDenied(t, s, v, d.ErrBlocked)
	if rotated.lists.Load() != 0 || rotated.details.Load() != 0 {
		t.Fatal("old scope leaked to new merchant")
	}
	readOrders(t, next, v)
	if _, err := next.Verify(ctx, 1, v, app.VerifyInput{TaskNo: readTask, Confirmed: true}); err != nil {
		t.Fatal(err)
	}
	var count int64
	readCheck(t, db.Model(&d.Binding{}).Where("task_no = ?", readTask).Count(&count).Error)
	if count != 3 {
		t.Fatal("expected separate mock and merchant bindings")
	}
}

func TestReadConflictingOrderRollsBackList(t *testing.T) {
	db := readDB(t)
	f := &readFake{}
	s := readService(db, app.Live{Reader: f, Scope: "scope", AllowDetails: true})
	v := readEnable(t, s, d.ModeReadOnly, true)
	ref := readOrders(t, s, v)
	f.list = func(ctx context.Context, page int) ([]d.Summary, error) {
		original := d.Summary{SubscriptionRef: ref}
		another := original
		another.TaskNo = "OTHER"
		original.ClientOrderNo = "CHANGED"
		return []d.Summary{another, original}, nil
	}
	if rows, err := s.Read(t.Context(), 1, app.Query{Resource: "orders", Version: v, Page: 1}); !errors.Is(err, d.ErrEvidenceMismatch) || rows != nil {
		t.Fatal("replaced existing order binding", err)
	}
	var bindings []d.Binding
	readCheck(t, db.Find(&bindings).Error)
	if len(bindings) != 1 || bindings[0].Ref != ref {
		t.Fatal("partially committed an inconsistent merchant list")
	}
}

func TestReadVerificationRejectsMismatchedEvidence(t *testing.T) {
	db := readDB(t)
	f := &readFake{detail: func(ctx context.Context, ref d.SubscriptionRef) (d.Subscription, error) {
		ref.TaskNo = "OTHER"
		return d.Subscription{SubscriptionRef: ref, Outcome: d.Succeeded, QuerySource: "upstream"}, nil
	}}
	s := readService(db, app.Live{Reader: f, Scope: "scope", AllowDetails: true})
	v := readEnable(t, s, d.ModeReadOnly, true)
	readOrders(t, s, v)
	readDenied(t, s, v, d.ErrEvidenceMismatch)
	var last d.Audit
	readCheck(t, db.Last(&last).Error)
	if f.details.Load() != 1 || last.Action != "verify_failed" || last.Reference != readTask {
		t.Fatal("mismatched evidence was not audited as a failure")
	}
	readDenied(t, s, v, d.ErrBusy)
}

type readThrottle struct{}

func (readThrottle) Error() string             { return "synthetic throttle" }
func (readThrottle) Category() string          { return "rate_limited" }
func (readThrottle) RetryDelay() time.Duration { return 2 * time.Minute }

func TestReadRetryAfterSurvivesCancellationAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reader.db")
	db := readOpen(t, path)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f := &readFake{detail: func(context.Context, d.SubscriptionRef) (d.Subscription, error) {
		cancel()
		return d.Subscription{}, readThrottle{}
	}}
	live := app.Live{Reader: f, Scope: "scope", AllowDetails: true}
	s := readService(db, live)
	v := readEnable(t, s, d.ModeReadOnly, true)
	readOrders(t, s, v)
	start := time.Now().UTC()
	if _, err := s.Verify(ctx, 1, v, app.VerifyInput{TaskNo: readTask, Confirmed: true}); !errors.Is(err, readThrottle{}) {
		t.Fatal("lost throttle", err)
	}
	pool, err := db.DB()
	readCheck(t, err)
	readCheck(t, pool.Close())
	db = readOpen(t, path)
	var binding d.Binding
	readCheck(t, db.First(&binding).Error)
	if binding.NextCheckAt.Before(start.Add(2*time.Minute - time.Millisecond)) {
		t.Fatal("retry floor lost on disconnect")
	}
	restarted := readService(db, live)
	readOrders(t, restarted, v)
	readDenied(t, restarted, v, d.ErrBusy)
	if f.details.Load() != 1 {
		t.Fatal("retried detail during throttle")
	}
}

func TestReadConcurrentVerificationAndDisable(t *testing.T) {
	db := readDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	f := &readFake{detail: func(ctx context.Context, ref d.SubscriptionRef) (d.Subscription, error) {
		select {
		case started <- struct{}{}:
		case <-ctx.Done():
			return d.Subscription{}, ctx.Err()
		}
		select {
		case <-release:
			return (mock.Reader{}).Verify(ctx, ref)
		case <-ctx.Done():
			return d.Subscription{}, ctx.Err()
		}
	}}
	live := app.Live{Reader: f, Scope: "scope", AllowDetails: true}
	s := readService(db, live)
	v := readEnable(t, s, d.ModeReadOnly, true)
	readOrders(t, s, v)
	in := app.VerifyInput{TaskNo: readTask, Confirmed: true}
	done := make(chan error, 1)
	go func() {
		got, err := s.Verify(ctx, 1, v, in)
		if got != (d.Subscription{}) {
			err = errors.New("returned details after disable")
		}
		done <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("detail lookup failed to start")
	}
	// A second service sharing one SQLite connection can read the lease
	// and turn the feature off while the first network call is blocked.
	other := readService(db, live)
	if _, err := other.Verify(ctx, 2, v, in); !errors.Is(err, d.ErrBusy) {
		t.Fatal("concurrent verification bypassed lease", err)
	}
	off, err := other.Configure(ctx, 2, app.ConfigInput{Version: v, Mode: d.ModeReadOnly})
	readCheck(t, err)
	close(release)
	select {
	case err = <-done:
		if !errors.Is(err, d.ErrConflict) {
			t.Fatal("disabled during verification", err)
		}
	case <-ctx.Done():
		t.Fatal("pending verification held database transaction")
	}
	if f.details.Load() != 1 || off.Enabled || off.DetailReconcileEnabled {
		t.Fatal("disable did not stop detail lookups")
	}
	readDenied(t, s, off.Version, d.ErrBlocked)
}

func TestReadConcurrentSourceSwitchRejectsStaleBindings(t *testing.T) {
	db := readDB(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	f := &readFake{list: func(ctx context.Context, page int) ([]d.Summary, error) {
		close(started)
		select {
		case <-release:
			return (mock.Reader{}).Orders(ctx, page)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}}
	s := readService(db, app.Live{Reader: f, Scope: "scope", AllowDetails: true})
	v := readEnable(t, s, d.ModeReadOnly, true)
	done := make(chan error, 1)
	go func() {
		rows, err := s.Read(ctx, 1, app.Query{Version: v, Resource: "orders", Page: 1})
		if rows != nil {
			err = errors.New("returned stale merchant data")
		}
		done <- err
	}()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("list failed to start")
	}
	input := app.ConfigInput{Version: v, Mode: d.ModeMock, Enabled: true}
	changes := make(chan error, 2)
	for range 2 {
		go func() {
			_, err := s.Configure(ctx, 1, input)
			changes <- err
		}()
	}
	first, second := <-changes, <-changes
	if !(first == nil && errors.Is(second, d.ErrConflict) || second == nil && errors.Is(first, d.ErrConflict)) {
		t.Fatal("config writes must compare versions atomically", first, second)
	}
	close(release)
	select {
	case err := <-done:
		if !errors.Is(err, d.ErrConflict) {
			t.Fatal("expected source change conflict", err)
		}
	case <-ctx.Done():
		t.Fatal("list held database transaction")
	}
	var count int64
	readCheck(t, db.Model(&d.Binding{}).Count(&count).Error)
	if count != 0 || f.details.Load() != 0 {
		t.Fatal("stored stale merchant order or performed a detail lookup")
	}
}
