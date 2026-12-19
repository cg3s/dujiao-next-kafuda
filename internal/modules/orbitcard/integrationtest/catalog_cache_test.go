package integrationtest_test

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
)

func TestCatalogPolicyPreservesSnapshotsAndIsolatesMerchant(t *testing.T) {
	ctx := t.Context()
	db := readDB(t)
	base := mock.Reader{}
	var calls atomic.Int32
	reader := catalogReader{plans: func(ctx context.Context) (d.Plans, error) { calls.Add(1); return base.Plans(ctx) }, products: base.Products, regions: base.Regions}
	s := readService(db, app.Live{Reader: reader, Scope: "merchant"})
	v := readEnable(t, s, d.ModeProduction, false)
	readCheck(t, s.RefreshCatalogIfDue(ctx))
	if calls.Load() != 0 {
		t.Fatal("default contacted supplier")
	}
	first, err := s.SyncCatalog(ctx, 1, v)
	readCheck(t, err)
	if first.Cache.Status != "fresh" || first.Cache.SyncedAt == nil || first.Cache.ExpiresAt == nil || first.Cache.NextRefreshAt != nil {
		t.Fatal(first.Cache)
	}
	policy := d.CachePolicy{PolicyVersion: first.Cache.PolicyVersion, TTLSeconds: 600, RefreshIntervalSeconds: 120}
	cached, err := s.ConfigureCatalogCache(ctx, 1, v, policy)
	readCheck(t, err)
	if !reflect.DeepEqual(first.Plans, cached.Plans) || !reflect.DeepEqual(first.Regions, cached.Regions) || cached.Cache.NextRefreshAt == nil ||
		cached.Cache.NextRefreshAt.Sub(*first.Cache.SyncedAt) != 2*time.Minute || cached.Cache.ExpiresAt.Sub(*first.Cache.SyncedAt) != 10*time.Minute {
		t.Fatal("policy invalidated data or changed capture time", cached.Cache)
	}
	if _, err := s.ConfigureCatalogCache(ctx, 1, v, policy); !errors.Is(err, d.ErrConflict) {
		t.Fatal("stale policy succeeded")
	}
	readCheck(t, s.RefreshCatalogIfDue(ctx))
	if calls.Load() != 1 {
		t.Fatal("recent manual sync did not suppress scheduled fetch")
	}
	other := readService(db, app.Live{Reader: reader, Scope: "new-scope"})
	if _, err := other.ConfigureCatalogCache(ctx, 1, v, cached.Cache.CachePolicy); !errors.Is(err, d.ErrBlocked) {
		t.Fatal("wrong merchant accepted")
	}
	next := readEnable(t, other, d.ModeProduction, false)
	readCheck(t, other.RefreshCatalogIfDue(ctx))
	empty, err := other.Catalog(ctx, 1, next)
	readCheck(t, err)
	if empty.Cache.Status != "empty" || empty.Cache.RefreshIntervalSeconds != -1 || calls.Load() != 1 {
		t.Fatal("merchant inherited schedule or data")
	}
}

func TestCatalogUpgradeAndCancelledRefresh(t *testing.T) {
	ctx := t.Context()
	db := readDB(t)
	base := mock.Reader{}
	service := readService(db, app.Live{Scope: "merchant", Reader: base})
	v := readEnable(t, service, d.ModeProduction, false)
	saved, err := service.SyncCatalog(ctx, 1, v)
	readCheck(t, err)
	// Existing installations have a catalog marker and a NULL policy column.
	readCheck(t, db.Model(&d.Settings{}).Where("id = ?", 1).Update("catalog_refresh", nil).Error)
	view, err := service.Catalog(ctx, 1, v)
	readCheck(t, err)
	if !reflect.DeepEqual(saved, view) {
		t.Fatal("failed to recover the pre-upgrade snapshot")
	}
	fail := readService(db, app.Live{Scope: "merchant", Reader: catalogReader{
		plans:    func(context.Context) (d.Plans, error) { return d.Plans{}, d.ErrUpstream },
		products: base.Products,
	}})
	partial, err := fail.SyncCatalog(ctx, 1, v)
	readCheck(t, err)
	if partial.Cache.Status != "partial" || !reflect.DeepEqual(partial.Cache.SyncedAt, saved.Cache.SyncedAt) {
		t.Fatal("legacy sync time lost on partial update", partial.Cache)
	}

	short, cancel := context.WithCancel(ctx)
	defer cancel()
	interrupted := readService(db, app.Live{Scope: "merchant", Reader: catalogReader{
		plans:    func(context.Context) (d.Plans, error) { cancel(); return d.Plans{}, context.Canceled },
		products: base.Products,
	}})
	if _, err = interrupted.SyncCatalog(short, 1, v); !errors.Is(err, context.Canceled) {
		t.Fatal("expected cancellation", err)
	}
	unchanged, err := service.Catalog(ctx, 1, v)
	readCheck(t, err)
	if unchanged.Cache.Refreshing || !reflect.DeepEqual(unchanged, partial) {
		t.Fatal("interrupted request kept a lease or changed the previous snapshot")
	}
}

func TestScheduledCatalogClaimAndThrottleSurviveRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	db := readDB(t)
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	base := mock.Reader{}
	live := app.Live{Scope: "merchant", Reader: catalogReader{plans: func(ctx context.Context) (d.Plans, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		select {
		case <-release:
			return base.Plans(ctx)
		case <-ctx.Done():
			return d.Plans{}, ctx.Err()
		}
	}, products: base.Products, regions: base.Regions}}
	first, other := readService(db, live), readService(db, live)
	v := readEnable(t, first, d.ModeProduction, false)
	_, err := first.ConfigureCatalogCache(ctx, 1, v, d.CachePolicy{PolicyVersion: 1, TTLSeconds: 120, RefreshIntervalSeconds: 0})
	readCheck(t, err)
	done := make(chan error, 1)
	go func() { done <- first.RefreshCatalogIfDue(ctx) }()
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("no scheduled fetch")
	}
	view, err := other.Catalog(ctx, 2, v)
	readCheck(t, err)
	if !view.Cache.Refreshing {
		t.Fatal("second API node missed claim")
	}
	readCheck(t, other.RefreshCatalogIfDue(ctx))
	if _, err = other.SyncCatalog(ctx, 2, v); !errors.Is(err, d.ErrBusy) {
		t.Fatal("manual fetch overlapped worker", err)
	}
	close(release)
	readCheck(t, <-done)
	original, err := first.Catalog(ctx, 1, v)
	readCheck(t, err)
	if original.Cache.Status != "fresh" || calls.Load() != 1 {
		t.Fatal("repeated fetch", original.Cache)
	}
	limit := readService(db, app.Live{Scope: "merchant", Reader: catalogReader{
		plans: func(context.Context) (d.Plans, error) { return d.Plans{}, readThrottle{} }, products: base.Products,
	}})
	failed, err := limit.SyncCatalog(ctx, 1, v)
	readCheck(t, err)
	if !failed.Failed.Plans || failed.Cache.RetryAt == nil || failed.Cache.RetryAt.Sub(*failed.Cache.LastAttemptAt) < 2*time.Minute ||
		!reflect.DeepEqual(original.Plans, failed.Plans) || !failed.Cache.SyncedAt.Equal(*original.Cache.SyncedAt) {
		t.Fatal("failure lost snapshot or retry window", failed.Cache)
	}
	restarted := readService(db, live)
	readCheck(t, restarted.RefreshCatalogIfDue(ctx))
	if _, err = restarted.SyncCatalog(ctx, 1, v); !errors.Is(err, d.ErrBusy) || calls.Load() != 1 {
		t.Fatal("bypassed rate limit", err)
	}
}
