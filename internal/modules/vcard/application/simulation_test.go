package application_test

import (
	"fmt"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/vcard/application"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"github.com/dujiao-next/internal/modules/vcard/infrastructure/gormstore"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestSimulationOnly(t *testing.T) {
	db, e := gorm.Open(sqlite.Open(fmt.Sprintf("file:testvc%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	check(e)
	sql, e := db.DB()
	check(e)
	sql.SetMaxOpenConns(1)
	defer sql.Close()
	check(db.AutoMigrate(gormstore.Models()...))
	now := time.Now()
	s := app.NewSimulation(gormstore.NewSimulation(db), func() time.Time { return now })
	state := func() app.State { t.Helper(); v, e := s.State(1); check(e); return v }
	if state().Visible {
		t.Fatal("default not off")
	}
	cfg := d.Settings{Enabled: true, Members: "1", TopupBPS: 300, TransferBPS: 200}
	check(s.Configure(1, cfg))
	if ok, e := s.Visible(2); ok || e != nil {
		t.Fatal("outside pilot", e)
	}
	check(s.Apply(t.Context(), 1, app.Decision{Agreement: d.Agreement, Purpose: "ai", SettingsVersion: 1}))
	check(s.Decide(1, 3, "approve", app.Decision{Version: 1}))
	_, e = s.Open(t.Context(), 1, app.OpenInput{Version: 1, AccountVersion: 2, First: "Demo", Last: "Member", Code: "DEMO_USD", Amount: 2000, Expected: 15500})
	check(e)
	verify := func(wallet, balance int64) {
		t.Helper()
		v := state()
		if v.Wallet != wallet || v.Cards[0].Balance != balance || !v.Simulation {
			t.Fatalf("wallet=%d card=%d", v.Wallet, v.Cards[0].Balance)
		}
	}
	verify(24500, 2000)
	op := func(kind string, cents, fen int64, result string) app.Simulation {
		v := state()
		return app.Simulation{Action: kind, Version: v.Cards[0].Version, SettingsVersion: v.Version, Amount: cents, Expected: fen, Result: result, Service: "Cursor"}
	}
	do := func(in app.Simulation) { t.Helper(); check(s.Simulate(1, 1, in)) }
	deny := func(in app.Simulation) {
		t.Helper()
		if s.Simulate(1, 1, in) == nil {
			t.Fatal("allowed", in.Action)
		}
	}
	replay := op("recharge", 2000, 14900, "pending")
	if s.Simulate(2, 1, replay) == nil {
		t.Fatal("cross user")
	}
	do(replay)
	deny(replay)
	verify(9600, 2000)
	deny(op("close", 2000, 14072, "success"))
	do(op("reverse", 0, 0, ""))
	verify(24500, 2000)
	do(op("recharge", 2000, 14900, "success"))
	verify(9600, 4000)
	deny(op("refund", 4000, 28145, "success"))
	do(op("refund", 2000, 14072, "pending"))
	verify(9600, 4000)
	settle := op("settle", 0, 0, "")
	do(settle)
	deny(settle)
	verify(23672, 2000)
	for _, action := range []string{"bind", "decline", "decline"} {
		do(op(action, 0, 0, ""))
	}
	deny(op("unlock", 0, 0, ""))
	do(op("appeal", 0, 0, ""))
	check(s.Review(6, 1, 1, state().Cards[0].Version))
	do(op("unlock", 0, 0, ""))
	now = now.Add(16 * time.Minute)
	if state().Cards[0].Status != "frozen" {
		t.Fatal("window expired")
	}
	deny(op("spend", 100, 0, ""))
	do(op("unlock", 0, 0, ""))
	do(op("spend", 100, 0, ""))
	verify(23672, 1900)
	do(op("unbind", 0, 0, ""))
	deny(op("close", 1900, 13369, "success"))
	now = now.Add(73 * time.Hour)
	cfg.Version = 1
	cfg.Enabled = false
	check(s.Configure(1, cfg))
	deny(op("recharge", 2000, 14900, "success"))
	do(op("close", 1900, 13369, "success"))
	verify(37041, 0)
	if s.Decide(1, 0, "exit", app.Decision{Version: state().Account.Version}) == nil {
		t.Fatal("ignored cooling")
	}
	now = now.Add(7 * 24 * time.Hour)
	check(s.Decide(1, 0, "exit", app.Decision{Version: state().Account.Version}))
	check(s.Decide(1, 7, "release", app.Decision{Version: state().Account.Version}))
	if state().Visible {
		t.Fatal("closed and fully released")
	}
	bal, e := s.Store.SimulatedBalance(1)
	check(e)
	if bal != 47041 {
		t.Fatal(bal)
	}
	for _, name := range []string{"wallet_accounts", "wallet_transactions", "orders", "payments"} {
		if db.Migrator().HasTable(name) {
			t.Fatal("touched real tables", name)
		}
	}
}
