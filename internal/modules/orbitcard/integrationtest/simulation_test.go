package integrationtest_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const (
	simPlus    = "OCSIM:chatgpt:gpt-plus:US:"
	simCredits = "OCSIM:chatgpt:credits-250:US:"
)

type simFixture struct {
	t    *testing.T
	ctx  context.Context
	path string
	db   *gorm.DB
	s    *app.Service
}

func simNew(t *testing.T) *simFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	f := &simFixture{t: t, ctx: ctx, path: filepath.Join(t.TempDir(), "mock.db")}
	f.restart()
	return f
}

// Exercise recovery from disk without retaining a service, connection or in-memory state.
func (f *simFixture) restart() {
	f.t.Helper()
	if f.db != nil {
		sqlDB, err := f.db.DB()
		if err != nil || sqlDB.Close() != nil {
			f.t.Fatal("failed to close fixture database")
		}
	}
	db, err := gorm.Open(sqlite.Open(f.path), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		f.t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		f.t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	f.t.Cleanup(func() { _ = sqlDB.Close() })
	if err = db.AutoMigrate(gormstore.Models()...); err != nil {
		f.t.Fatal(err)
	}
	f.db = db
	f.s = app.New(gormstore.New(db), c.Simulation{Reader: mock.Reader{}, Catalog: mock.Catalog, Result: mock.Result}, app.Live{})
}

func (f *simFixture) enable(on bool) {
	f.t.Helper()
	cfg, err := f.s.Config(f.ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	next, err := f.s.Configure(f.ctx, 1, app.ConfigInput{Version: cfg.Version, Mode: d.ModeMock, Enabled: on})
	if err != nil || next.Enabled != on || next.LiveWrites || next.SalesEnabled || next.ReadReady {
		f.t.Fatalf("unexpected mock capabilities: %+v, %v", next, err)
	}
}

func (f *simFixture) read(actor uint) *d.Workspace {
	f.t.Helper()
	w, err := f.s.Simulation(f.ctx, actor)
	if err != nil || w.Actor != actor {
		f.t.Fatalf("workspace %d: %v", actor, err)
	}
	return w
}

func (f *simFixture) step(actor uint, cmd app.Command, want error) *d.Workspace {
	f.t.Helper()
	before := f.read(actor)
	cmd.Version = before.Version
	w, err := f.s.Advance(f.ctx, actor, cmd)
	if !errors.Is(err, want) {
		f.t.Fatalf("%s: got %v, want %v", cmd.Action, err, want)
	}
	if want != nil {
		if w != nil || !reflect.DeepEqual(before, f.read(actor)) {
			f.t.Fatalf("rejected %s changed workspace", cmd.Action)
		}
		return before
	}
	if w.Version != before.Version+1 {
		f.t.Fatalf("%s version changed incorrectly", cmd.Action)
	}
	return w
}

func (f *simFixture) cards() d.CardBook {
	f.t.Helper()
	b, err := f.s.Cards(f.ctx)
	if err != nil || b.Mode != d.ModeMock || b.Currency != "USD" || len(b.Cards) == 0 || b.Operations == nil || b.Flows == nil {
		f.t.Fatalf("invalid card book: %+v, %v", b, err)
	}
	return b
}

func (f *simFixture) buy(actor uint, sku, scenario string) d.SimOrder {
	f.t.Helper()
	f.step(actor, app.Command{Action: "sync"}, nil)
	f.step(actor, app.Command{Action: "add", SKU: sku}, nil)
	w := f.step(actor, app.Command{Action: "checkout", SKU: sku, Buyer: "guest", Scenario: scenario}, nil)
	o := w.Orders[0]
	if o.Stage != "pending_payment" || o.OrderNo == "" || o.ChildNo != o.OrderNo+"-1" || o.Buyer != "guest" {
		f.t.Fatalf("checkout: %+v", o)
	}
	w = f.step(actor, app.Command{Action: "pay", OrderID: o.ID}, nil)
	if w.Orders[0].Stage != "awaiting_authorization" {
		f.t.Fatal("payment skipped authorization")
	}
	return w.Orders[0]
}

func TestSimulationRecoveryAndVerificationRotation(t *testing.T) {
	f := simNew(t)
	f.enable(true)
	o := f.buy(1, simPlus, "captcha_rotate")
	recoverNext := app.Command{Action: "recover"}
	f.step(1, recoverNext, d.ErrConflict)
	f.step(1, app.Command{Action: "authorize", OrderID: o.ID, CardID: 1}, nil)
	other := f.buy(1, simCredits, "success")
	f.enable(false)
	f.restart()
	f.step(2, recoverNext, d.ErrConflict)
	var stale app.Command
	for round := range 2 {
		w := f.step(1, recoverNext, nil)
		if w.Orders[0].ID != other.ID || w.Orders[0].Stage != "awaiting_authorization" ||
			w.Orders[1].Stage != "awaiting_captcha" || w.Orders[1].VerificationRound != round {
			t.Fatal("recovery reached the wrong order or round")
		}
		f.step(1, recoverNext, d.ErrConflict)
		if round > 0 {
			if _, err := f.s.Advance(f.ctx, 1, stale); !errors.Is(err, d.ErrConflict) {
				t.Fatal("old challenge accepted")
			}
		}
		stale = app.Command{Action: "verify", OrderID: o.ID, Version: w.Version}
		f.step(1, stale, nil)
		f.restart()
	}
	if got := f.step(1, recoverNext, nil).Orders[1]; !got.Delivered || got.ID != o.ID {
		t.Fatal("lost delivery")
	}
	f.step(1, recoverNext, d.ErrConflict)
	if len(f.cards().Flows) != 1 {
		t.Fatal("duplicate settlement")
	}
}

func TestSimulationOutcomes(t *testing.T) {
	for _, tc := range []struct {
		scenario  string
		delivered bool
		fee       d.FeeStatus
	}{
		{"success", true, d.FeeSettled},
		{"failed", false, d.FeeReleased},
		{"timeout", false, d.FeeReleased},
		{"late_success", true, d.FeeReleased},
		{"captcha", true, d.FeeSettled},
		{"fee_pending", true, d.FeeChargePending},
	} {
		t.Run(tc.scenario, func(t *testing.T) {
			f := simNew(t)
			f.enable(true)
			o := f.buy(1, simPlus, tc.scenario)
			step := func(action string, want error) d.SimOrder {
				cmd := app.Command{Action: action, OrderID: o.ID}
				if action == "authorize" {
					cmd.CardID = 1
				}
				return f.step(1, cmd, want).Orders[0]
			}
			held := func() {
				t.Helper()
				b := f.cards()
				if b.Cards[0].OrderID != o.ID || b.Cards[0].Held != "19.99" || b.Cards[0].Balance != "100.00" || len(b.Flows) != 0 {
					t.Fatalf("lost hold: %+v", b)
				}
			}
			if next := step("authorize", nil); next.Stage != "processing" || next.FeeStatus != d.FeeFrozen {
				t.Fatalf("authorization: %+v", next)
			}
			step("refund", d.ErrConflict)
			held()
			next := step("query", nil)
			switch tc.scenario {
			case "captcha":
				if next.Stage != "awaiting_captcha" || next.Delivered {
					t.Fatal("missing verification stage")
				}
				held()
				step("query", d.ErrConflict)
				if next = step("verify", nil); next.VerificationRound != 1 || next.Stage != "processing" {
					t.Fatal("wrong verification round")
				}
				step("verify", d.ErrConflict)
				next = step("query", nil)
			case "timeout", "late_success":
				if next.Stage != "uncertain" || next.Delivered {
					t.Fatal("snapshot must not resolve an order")
				}
				step("refund", d.ErrConflict)
				f.enable(false)
				f.restart()
				held()
				step("authorize", d.ErrBlocked)
				next = step("reconcile", nil)
			}
			if next.Delivered != tc.delivered || (next.CompletedAt != nil) != tc.delivered || next.FeeStatus != tc.fee || next.ChildNo != o.ChildNo {
				t.Fatalf("unexpected outcome: %+v", next)
			}
			action, balance := "spend", "80.01"
			if tc.delivered {
				if next.Stage != "completed" {
					t.Fatal("missing fulfillment")
				}
				step("refund", d.ErrConflict)
			} else {
				action, balance = "release", "100.00"
				if next.Stage != "failed" || step("refund", nil).Stage != "refunded" {
					t.Fatal("failed order did not refund")
				}
				step("refund", d.ErrConflict)
			}
			step("query", d.ErrConflict)
			if tc.fee == d.FeeChargePending {
				if f.cards().FeeReservedUSDT != "0.15" {
					t.Fatal("pending fee was not held")
				}
				if settled := step("reconcile", nil); settled.FeeStatus != d.FeeSettled || !settled.Delivered || !settled.CompletedAt.Equal(*next.CompletedAt) {
					t.Fatal("fee settlement changed delivery")
				}
			}
			step("reconcile", d.ErrConflict)
			b := f.cards()
			wantFee := "50.00"
			if tc.fee == d.FeeSettled || tc.fee == d.FeeChargePending {
				wantFee = "49.85"
			}
			if b.FeeBalanceUSDT != wantFee || b.FeeReservedUSDT != "0.00" {
				t.Fatalf("fee book: %+v", b)
			}
			if b.Cards[0].OrderID != 0 || b.Cards[0].Held != "0.00" || b.Cards[0].Balance != balance || len(b.Flows) != 1 ||
				b.Flows[0].Action != action || b.Flows[0].OrderID != o.ID || b.Flows[0].Amount != "19.99" {
				t.Fatalf("settlement: %+v", b)
			}
		})
	}
}

func TestSimulationPricingCartAndIsolation(t *testing.T) {
	f := simNew(t)
	if _, err := f.s.Simulation(f.ctx, 0); err != d.ErrForbidden {
		t.Fatal("anonymous actor read a workspace")
	}
	if _, err := f.s.Advance(f.ctx, 0, app.Command{Action: "sync"}); err != d.ErrForbidden {
		t.Fatal("anonymous actor modified a workspace")
	}
	f.step(1, app.Command{Action: "sync"}, d.ErrBlocked)
	f.enable(true)
	w := f.step(1, app.Command{Action: "sync"}, nil)
	skus := map[string]d.SKU{}
	for _, sku := range w.SKUs {
		skus[sku.Code] = sku
	}
	ph := "OCSIM:chatgpt:gpt-plus:PH:"
	if len(skus) != 5 || skus[ph].Code == "" || skus[ph].Available || skus[ph].SaleCNY != "" || skus[simCredits].Pricing.Shares != 1 {
		t.Fatal("missing quote acquired a fallback price or credits shared an opening fee")
	}
	f.step(1, app.Command{Action: "add", SKU: ph}, d.ErrBlocked)
	initial := skus[simPlus]
	if initial.SubtotalCNY != "148.85" || initial.PaymentFeeCNY != "0.89" || initial.CostCNY != "149.74" || initial.SaleCNY != "165.00" {
		t.Fatalf("default cost: %+v", initial)
	}
	p := d.Pricing{ServiceFeeUSDT: "0.50", OpenFeeUSD: "2", FundingBPS: 200, PaymentBPS: 100, Shares: 2, MarkupPercent: "15"}
	f.step(1, app.Command{Action: "price", SKU: simPlus, Pricing: &p}, nil)
	f.step(1, app.Command{Action: "sync"}, nil)
	f.step(1, app.Command{Action: "add", SKU: simPlus}, nil)
	f.step(1, app.Command{Action: "add", SKU: simCredits}, nil)
	f.step(1, app.Command{Action: "add", SKU: simPlus}, d.ErrConflict)
	f.step(1, app.Command{Action: "checkout", SKU: simPlus, Buyer: "member", Scenario: "invalid"}, d.ErrInvalid)
	w = f.step(1, app.Command{Action: "checkout", SKU: simPlus, Buyer: "member", Scenario: "success"}, nil)
	if len(w.Cart) != 1 || w.Cart[0] != simCredits || len(w.Orders) != 1 || w.Orders[0].Buyer != "member" {
		t.Fatal("checkout touched other cart items")
	}
	o := w.Orders[0]
	if sku := o.SKU; sku.Pricing != p || sku.SubtotalCNY != "157.60" || sku.PaymentFeeCNY != "1.58" || sku.CostCNY != "159.17" || sku.SaleCNY != "184.00" {
		t.Fatalf("pricing overrides not preserved: %+v", sku)
	}
	f.step(1, app.Command{Action: "remove", SKU: simCredits}, nil)
	f.step(1, app.Command{Action: "price", SKU: simPlus, Pricing: &initial.Pricing}, nil)
	f.step(1, app.Command{Action: "pay", OrderID: o.ID}, d.ErrConflict)
	if f.read(1).Orders[0].SKU != o.SKU {
		t.Fatal("repricing rewrote order snapshot")
	}
	if other := f.read(2); len(other.Orders)+len(other.Cart)+len(other.SKUs) != 0 {
		t.Fatal("workspaces leaked between administrators")
	}
	f.step(2, app.Command{Action: "pay", OrderID: o.ID}, d.ErrInvalid)
	other := f.buy(2, simCredits, "success")
	if other.ID == o.ID {
		t.Fatal("global order id reused")
	}
	f.step(2, app.Command{Action: "refund", OrderID: other.ID}, nil)
	if len(f.cards().Flows) != 0 {
		t.Fatal("unauthorized order touched card ledger")
	}
}

func TestSimulationConcurrentCommandsAndSharedCard(t *testing.T) {
	f := simNew(t)
	f.enable(true)
	o := f.buy(1, simPlus, "success")
	other := f.buy(2, simCredits, "success")
	cmd := app.Command{Action: "authorize", Version: f.read(1).Version, OrderID: o.ID, CardID: 1}
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() {
			<-start
			_, err := f.s.Advance(f.ctx, 1, cmd)
			results <- err
		}()
	}
	close(start)
	a, b := <-results, <-results
	if !((a == nil && b == d.ErrConflict) || (a == d.ErrConflict && b == nil)) {
		t.Fatalf("duplicate authorization: %v, %v", a, b)
	}
	cmd.OrderID = other.ID
	f.step(2, cmd, d.ErrConflict)
	charge := d.CardCommand{Action: "recharge", CardID: 1, Amount: "10.00", Scenario: "timeout", Key: "test-recharge-001"}
	change := func(actor uint, cmd d.CardCommand, want error) d.CardBook {
		t.Helper()
		book, err := f.s.ChangeCard(f.ctx, actor, cmd)
		if !errors.Is(err, want) {
			t.Fatalf("%s: got %v, want %v", cmd.Action, err, want)
		}
		raw, err := json.Marshal(book)
		if err != nil || strings.Contains(string(raw), charge.Key) || strings.Contains(string(raw), "key_hash") || strings.Contains(string(raw), "fingerprint") {
			t.Fatal("card response contained internal idempotency state")
		}
		return book
	}
	change(1, charge, d.ErrConflict)
	f.step(1, app.Command{Action: "query", OrderID: o.ID}, nil)
	change(1, charge, nil)
	approve := d.CardCommand{Action: "approve", ID: 1}
	change(1, approve, d.ErrForbidden)
	if book := change(2, approve, nil); book.Reserved != "10.00" || book.Operations[0].Status != "pending_confirm" {
		t.Fatal("lost pending card operation")
	}
	f.restart()
	f.step(2, cmd, d.ErrConflict)
	change(1, charge, nil)
	changed := charge
	changed.Amount = "20.00"
	change(1, changed, d.ErrConflict)
	f.enable(false)
	change(2, approve, d.ErrBlocked)
	verify := d.CardCommand{Action: "verify", ID: 1}
	change(2, verify, nil)
	change(2, verify, nil)
	f.enable(true)
	f.step(2, cmd, nil)
	done := f.step(2, app.Command{Action: "query", OrderID: other.ID}, nil).Orders[0]
	if !done.Delivered || done.FeeStatus != d.FeeNone {
		t.Fatal("credit order should have no service fee")
	}
	book := f.cards()
	if book.Balance != "990.00" || book.Reserved != "0.00" || len(book.Operations) != 1 || len(book.Flows) != 3 ||
		book.Flows[0].OrderID != o.ID || book.Flows[1].Action != "recharge" || book.Flows[2].OrderID != other.ID || book.Cards[0].Balance != "82.01" {
		t.Fatalf("shared ledger: %+v", book)
	}
}

func TestSimulationDisputedEvidenceAndAuditRollback(t *testing.T) {
	f := simNew(t)
	f.enable(true)
	o := f.buy(1, "OCSIM:chatgpt:team-month:US:2-1", "success")
	f.step(1, app.Command{Action: "authorize", OrderID: o.ID, CardID: 1}, nil)
	query := app.Command{Action: "query", OrderID: o.ID}
	before := f.cards()
	for _, mismatch := range []func(*d.Subscription){
		func(r *d.Subscription) { r.ClientOrderNo = "OCSIM-other" },
		func(r *d.Subscription) { r.TaskNo = "DEMO-other" },
		func(r *d.Subscription) { r.ServiceCode = "grok" },
		func(r *d.Subscription) { r.PlanType = "gpt-plus" },
		func(r *d.Subscription) { r.Region = "PH" },
		func(r *d.Subscription) { r.SeatConfiguration = "1-1" },
		func(r *d.Subscription) { r.QuerySource = "snapshot" },
		func(r *d.Subscription) { r.Payment = nil },
		func(r *d.Subscription) { r.Payment.Currency = "CNY" },
		func(r *d.Subscription) { r.Payment.Amount = r.Payment.Amount.Shift(1) },
		func(r *d.Subscription) { r.ServiceFee = nil },
	} {
		f.s = app.New(gormstore.New(f.db), c.Simulation{Result: func(o d.SimOrder) (d.Subscription, error) {
			result, err := mock.Result(o)
			mismatch(&result)
			return result, err
		}}, app.Live{})
		f.step(1, query, d.ErrEvidenceMismatch)
		if !reflect.DeepEqual(before, f.cards()) {
			t.Fatal("unrelated evidence changed a card hold")
		}
	}
	f.restart()
	// A failing audit occurs after workspace save, while both the order and
	// the shared ledger are still part of the same transaction.
	errAudit := errors.New("simulated audit failure")
	if err := f.db.Callback().Create().Before("gorm:create").Register("sim:audit_failure", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*d.Audit); ok {
			tx.AddError(errAudit)
		}
	}); err != nil {
		t.Fatal(err)
	}
	f.step(1, query, errAudit)
	if _, err := f.s.ChangeCard(f.ctx, 1, d.CardCommand{Action: "create", Amount: "25.00", Key: "test-audit-001"}); !errors.Is(err, errAudit) {
		t.Fatalf("card approval request ignored audit failure: %v", err)
	}
	f.restart()
	if !reflect.DeepEqual(before, f.cards()) || f.read(1).Orders[0].Stage != "processing" {
		t.Fatal("failed audit left a partial financial transition")
	}
	f.step(1, query, nil)
	if b := f.cards(); len(b.Flows) != 1 || b.Cards[0].Balance != "25.00" {
		t.Fatal("recovery did not settle exactly once")
	}
}
