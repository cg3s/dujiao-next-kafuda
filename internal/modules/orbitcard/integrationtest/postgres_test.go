package integrationtest_test

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func opPostgresSchema(t *testing.T, ctx context.Context, dsn string) *pgx.ConnConfig {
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

func opPostgresOpen(t *testing.T, ctx context.Context, cfg *pgx.ConnConfig) *gorm.DB {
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
	if err := db.WithContext(ctx).AutoMigrate(gormstore.ProductionModels()...); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestOrbitCardPostgresMigrationAndRecovery(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("TEST_POSTGRES_DSN"))
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is empty")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	cfg := opPostgresSchema(t, ctx, dsn)
	opApprovalAndRecovery(t, func() *gorm.DB { return opPostgresOpen(t, ctx, cfg) })
}
