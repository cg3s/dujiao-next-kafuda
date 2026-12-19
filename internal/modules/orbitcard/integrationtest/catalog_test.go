package integrationtest_test

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	"github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
)

// Unimplemented methods deliberately panic if catalog sync touches anything
// other than the plan list, per-plan regions and product list.
type catalogReader struct {
	contract.Reader
	plans    func(context.Context) (d.Plans, error)
	products func(context.Context) ([]d.CardProduct, error)
	regions  func(context.Context, string) ([]d.Region, error)
}

func (r catalogReader) Plans(ctx context.Context) (d.Plans, error)            { return r.plans(ctx) }
func (r catalogReader) Products(ctx context.Context) ([]d.CardProduct, error) { return r.products(ctx) }
func (r catalogReader) Regions(ctx context.Context, plan string) ([]d.Region, error) {
	return r.regions(ctx, plan)
}

func TestCatalogRetainsSuccessfulSnapshotsAndFiltersRemovedPlans(t *testing.T) {
	db := readDB(t)
	ctx := t.Context()
	base := mock.Reader{}
	provider := &catalogReader{plans: base.Plans, products: base.Products, regions: base.Regions}
	s := readService(db, app.Live{Reader: provider, Scope: "merchant"})
	v := readEnable(t, s, d.ModeProduction, false)
	for _, fn := range []func(context.Context, uint, uint64) (d.Catalog, error){s.Catalog, s.SyncCatalog} {
		if _, err := fn(ctx, 0, v); !errors.Is(err, d.ErrForbidden) {
			t.Fatal(err)
		}
		if _, err := fn(ctx, 1, v-1); !errors.Is(err, d.ErrConflict) {
			t.Fatal(err)
		}
	}
	first, err := s.SyncCatalog(ctx, 1, v)
	readCheck(t, err)
	if first.Plans == nil || first.Products == nil || len(first.Regions) != 4 || first.Failed.Plans || first.Failed.Products || len(first.Failed.Regions) != 0 {
		t.Fatal("missing initial directory rows")
	}
	provider.products = func(context.Context) ([]d.CardProduct, error) { return nil, d.ErrUpstream }
	provider.plans = func(ctx context.Context) (d.Plans, error) {
		saved, _ := base.Plans(ctx)
		saved.Plans = saved.Plans[:2]
		return saved, nil
	}
	provider.regions = func(ctx context.Context, plan string) ([]d.Region, error) {
		if plan == "gpt-plus" {
			return nil, d.ErrUpstream
		}
		if plan != "credits-250" {
			t.Error("queried a removed plan")
		}
		return []d.Region{}, nil
	}
	partial, err := s.SyncCatalog(ctx, 1, v)
	readCheck(t, err)
	if partial.Failed.Plans || !partial.Failed.Products || !reflect.DeepEqual(partial.Failed.Regions, []string{"gpt-plus"}) ||
		!reflect.DeepEqual(first.Products, partial.Products) || !reflect.DeepEqual(first.Regions["gpt-plus"], partial.Regions["gpt-plus"]) ||
		!reflect.DeepEqual(partial.Regions["credits-250"].Data, []d.Region{}) || len(partial.Regions) != 2 {
		t.Fatal("failure replaced usable data, backfilled a region or kept a removed plan")
	}
	local := readService(db, app.Live{Reader: catalogReader{}, Scope: "merchant"})
	cached, err := local.Catalog(ctx, 1, v)
	readCheck(t, err)
	if !reflect.DeepEqual(partial, cached) {
		t.Fatal("local read lost failure markers")
	}
	provider.products = base.Products
	_, err = s.Read(ctx, 1, app.Query{Resource: "products", Version: v})
	readCheck(t, err)
	cached, err = local.Catalog(ctx, 1, v)
	readCheck(t, err)
	if cached.Failed.Products || len(cached.Failed.Regions) != 1 {
		t.Fatal("individual read cleared unrelated error")
	}
	provider.plans = func(context.Context) (d.Plans, error) { return d.Plans{}, d.ErrUpstream }
	provider.regions = nil
	last, err := s.SyncCatalog(ctx, 1, v)
	readCheck(t, err)
	if !last.Failed.Plans || !reflect.DeepEqual(last.Plans, partial.Plans) || !reflect.DeepEqual(last.Regions, partial.Regions) {
		t.Fatal("failed plan list lost local data")
	}
	rotated := readService(db, app.Live{Reader: catalogReader{}, Scope: "other"})
	if _, err := rotated.Catalog(ctx, 1, v); !errors.Is(err, d.ErrBlocked) {
		t.Fatal("wrong merchant read")
	}
	if _, err := rotated.SyncCatalog(ctx, 1, v); !errors.Is(err, d.ErrBlocked) {
		t.Fatal("wrong merchant sync")
	}
	v = readEnable(t, rotated, d.ModeProduction, false)
	empty, err := rotated.Catalog(ctx, 1, v)
	readCheck(t, err)
	if empty.Plans != nil || empty.Products != nil || len(empty.Regions) != 0 || empty.Failed.Plans {
		t.Fatal("old merchant catalog leaked")
	}
}

func TestCatalogSyncClaimAndStaleResult(t *testing.T) {
	for _, action := range []string{"newer", "disabled"} {
		t.Run(action, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			db := readDB(t)
			base := mock.Reader{}
			started, release := make(chan struct{}), make(chan struct{})
			var calls atomic.Int32
			provider := catalogReader{plans: base.Plans, products: base.Products, regions: func(ctx context.Context, id string) ([]d.Region, error) {
				if calls.Add(1) == 3 {
					close(started)
				}
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-release:
					return []d.Region{{Code: "DE"}}, nil
				}
			}}
			s := readService(db, app.Live{Reader: provider, Scope: "merchant"})
			next := readService(db, app.Live{Reader: base, Scope: "merchant"})
			v := readEnable(t, s, d.ModeProduction, false)
			done := make(chan error, 1)
			go func() { _, err := s.SyncCatalog(ctx, 1, v); done <- err }()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("region queries not running")
			}
			if _, err := s.SyncCatalog(ctx, 2, v); !errors.Is(err, d.ErrBusy) {
				t.Fatal("duplicate sync was accepted")
			}
			var expected d.Catalog
			var err error
			if action == "newer" {
				expected, err = next.SyncCatalog(ctx, 2, v)
			} else {
				_, err = next.Configure(ctx, 2, app.ConfigInput{Mode: d.ModeProduction, Version: v})
			}
			readCheck(t, err)
			close(release)
			select {
			case err := <-done:
				if !errors.Is(err, d.ErrConflict) {
					t.Fatal("stale result returned", err)
				}
			case <-ctx.Done():
				t.Fatal("blocked")
			}
			if action == "newer" {
				got, err := next.Catalog(ctx, 2, v)
				readCheck(t, err)
				if !reflect.DeepEqual(got, expected) {
					t.Fatal("older sync overwrote newer success")
				}
			} else {
				if calls.Load() != 3 {
					t.Fatal("region query escaped bounded batch or continued after disable")
				}
				if _, err := next.Catalog(ctx, 2, v+1); !errors.Is(err, d.ErrBlocked) {
					t.Fatal("disabled catalog")
				}
				var count int64
				readCheck(t, db.Model(&d.StoredSnapshot{}).Count(&count).Error)
				if count != 0 {
					t.Fatal("disabled sync committed partial snapshots")
				}
			}
		})
	}
}
