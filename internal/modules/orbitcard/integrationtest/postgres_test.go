package integrationtest_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func simPostgresSchema(t *testing.T, ctx context.Context, dsn string) *pgx.ConnConfig {
	t.Helper()
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid TEST_POSTGRES_DSN")
	}
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		t.Fatal(err)
	}
	schema := fmt.Sprintf("orbitcard_test_%x", suffix)
	name := pgx.Identifier{schema}.Sanitize()
	admin := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = admin.Close() })
	// Never reuse a schema. Only register cleanup after our own CREATE succeeds.
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+name); err != nil {
		t.Fatal("unable to create isolated PostgreSQL test schema")
	}
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.ExecContext(cleanup, "DROP SCHEMA "+name+" CASCADE"); err != nil {
			t.Errorf("could not clean up test schema %s", schema)
		}
	})
	isolated := cfg.Copy()
	isolated.RuntimeParams["search_path"] = schema
	return isolated
}

func simPostgresOpen(t *testing.T, ctx context.Context, cfg *pgx.ConnConfig) *simFixture {
	t.Helper()
	// Verify the isolated search path on every physical connection, including
	// those opened by concurrent workers after migration.
	pool := stdlib.OpenDB(*cfg, stdlib.OptionAfterConnect(func(ctx context.Context, conn *pgx.Conn) error {
		var current, path string
		if err := conn.QueryRow(ctx, "SELECT current_schema(), current_setting('search_path')").Scan(&current, &path); err != nil || current != cfg.RuntimeParams["search_path"] || path != current {
			return errors.New("PostgreSQL test schema not active")
		}
		return nil
	}))
	pool.SetMaxOpenConns(4)
	t.Cleanup(func() { _ = pool.Close() })
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: pool}), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal("cannot open isolated OrbitCard PostgreSQL connection")
	}
	if err := db.WithContext(ctx).AutoMigrate(gormstore.Models()...); err != nil {
		t.Fatal(err)
	}
	service := app.New(gormstore.New(db), c.Simulation{Reader: mock.Reader{}, Catalog: mock.Catalog, Result: mock.Result}, app.Live{})
	return &simFixture{t: t, ctx: ctx, db: db, s: service}
}

func TestOrbitCardPostgresMigrationAndRecovery(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_POSTGRES_DSN"))
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is empty")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cfg := simPostgresSchema(t, ctx, dsn)
	f := simPostgresOpen(t, ctx, cfg)
	f.enable(true)
	order := f.buy(1, simPlus, "late_success")
	before := f.read(1)

	// A rejected transaction must not leave writes in any of the four tables.
	abort := errors.New("simulated abort")
	err := gormstore.New(f.db).Change(ctx, func(r c.Records, settings *d.Settings) error {
		settings.Enabled = false
		w, err := r.Workspace(1)
		if err != nil {
			return err
		}
		w.Version++
		w.Orders = nil
		if err := r.SaveWorkspace(w); err != nil {
			return err
		}
		if err := r.SaveBinding(&d.Binding{Scope: d.ModeMock, TaskNo: "DEMO-ABORT"}); err != nil {
			return err
		}
		if err := r.Audit(&d.Audit{Actor: 1, Action: "abort"}); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) || !reflect.DeepEqual(before, f.read(1)) {
		t.Fatalf("transaction did not roll back: %v", err)
	}
	for _, model := range []any{&d.Binding{}, &d.Audit{Action: "abort"}} {
		var count int64
		if err := f.db.WithContext(ctx).Model(model).Where(model).Count(&count).Error; err != nil || count != 0 {
			t.Fatalf("rollback leaked %T: %d, %v", model, count, err)
		}
	}

	// The configuration row serializes concurrent authorizations. Only one
	// worker may reserve the card and service fee for this workspace version.
	cmd := app.Command{Action: "authorize", Version: before.Version, OrderID: order.ID, CardID: 1}
	start := make(chan struct{})
	const workers = 4
	results := make(chan error, workers)
	for range workers {
		go func() {
			<-start
			_, err := f.s.Advance(ctx, 1, cmd)
			results <- err
		}()
	}
	close(start)
	accepted := 0
	for range workers {
		switch err := <-results; err {
		case nil:
			accepted++
		case d.ErrConflict:
		default:
			t.Errorf("concurrent authorization: %v", err)
		}
	}
	if accepted != 1 {
		t.Fatalf("accepted %d authorizations", accepted)
	}
	f.step(1, app.Command{Action: "query", OrderID: order.ID}, nil)
	f.enable(false)
	pool, err := f.db.DB()
	if err != nil || pool.Close() != nil {
		t.Fatal("cannot close initial test pool")
	}

	// Reapply migrations to populated tables and recover using a new pool.
	f = simPostgresOpen(t, ctx, cfg)
	pending := f.read(1).Orders[0]
	b := f.cards()
	if pending.Stage != "uncertain" || pending.ChildNo != order.ChildNo || b.Cards[0].Held != "19.99" ||
		b.Cards[0].OrderID != order.ID || b.FeeReservedUSDT != "0.15" || len(b.Flows) != 0 {
		t.Fatal("lost unresolved order or hold across PostgreSQL migration")
	}
	f.step(1, app.Command{Action: "sync"}, d.ErrBlocked)
	cmd = app.Command{Action: "reconcile", OrderID: order.ID}
	done := f.step(1, cmd, nil).Orders[0]
	f.step(1, cmd, d.ErrConflict)
	b = f.cards()
	if !done.Delivered || done.FeeStatus != d.FeeReleased || b.Cards[0].Balance != "80.01" || b.Cards[0].OrderID != 0 ||
		b.FeeReservedUSDT != "0.00" || b.FeeBalanceUSDT != "50.00" || len(b.Flows) != 1 || b.Flows[0].OrderID != order.ID {
		t.Fatal("late success did not settle exactly once")
	}
}
