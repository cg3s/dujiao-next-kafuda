package application

import (
	"context"
	"errors"
	"sync"
	"time"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// Catalog is a local read. Only regions belonging to the currently listed
// plans are visible, even when older snapshots still exist for removed plans.
func (s *Service) Catalog(ctx context.Context, actor uint, version uint64) (d.Catalog, error) {
	if actor == 0 {
		return d.Catalog{}, d.ErrForbidden
	}
	cfg, err := s.store.Settings(ctx)
	if err != nil {
		return d.Catalog{}, err
	}
	_, scope, err := s.forSettings(cfg).selectReader(cfg, version)
	if err != nil {
		return d.Catalog{}, err
	}
	rows, err := s.store.CatalogSnapshots(ctx, scope, cfg.Mode, version)
	if err != nil {
		return d.Catalog{}, err
	}
	current, err := s.store.Settings(ctx)
	if err != nil {
		return d.Catalog{}, err
	}
	if current.Version != version {
		return d.Catalog{}, d.ErrConflict
	}
	view, err := catalogView(rows)
	if err != nil {
		return d.Catalog{}, err
	}
	p := catalogPolicy(current)
	for i := range rows {
		if rows[i].Resource == "catalog" {
			inheritMarker(&p, &rows[i], version)
			break
		}
	}
	view.Cache = cacheStatus(p, view, s.now())
	return view, nil
}

func catalogView(rows []d.StoredSnapshot) (d.Catalog, error) {
	out := d.Catalog{Regions: map[string]d.Snapshot{}, Failed: d.CatalogFailures{Regions: []string{}}}
	var marker, plans, products uint64
	regions := map[string]d.StoredSnapshot{}
	var failures d.CatalogFailures
	for _, row := range rows {
		switch row.Resource {
		case "catalog":
			if row.Content.Failures != nil {
				marker, failures = row.Sequence, *row.Content.Failures
			}
		case "regions":
			regions[row.PlanType] = row
		case "plans", "products":
			v, err := row.View()
			if err != nil {
				return d.Catalog{}, err
			}
			if row.Resource == "plans" {
				out.Plans, plans = &v, row.Sequence
			} else {
				out.Products, products = &v, row.Sequence
			}
		}
	}
	// A successful standalone refresh after a failed batch clears the warning
	// for just that resource. The original capture time remains authoritative.
	out.Failed.Plans = failures.Plans && marker > plans
	out.Failed.Products = failures.Products && marker > products
	if out.Plans != nil {
		missed := map[string]bool{}
		for _, id := range failures.Regions {
			missed[id] = true
		}
		for _, p := range out.Plans.Data.(d.Plans).Plans {
			row, exists := regions[p.Type]
			if missed[p.Type] && marker > row.Sequence {
				out.Failed.Regions = append(out.Failed.Regions, p.Type)
			}
			if exists {
				v, err := row.View()
				if err != nil {
					return d.Catalog{}, err
				}
				out.Regions[p.Type] = v
			}
		}
	}
	return out, nil
}

// SyncCatalog reserves one sequence before I/O and publishes all confirmed
// reads and a failure marker in one short transaction. Failed parts leave
// existing snapshots intact. No card, order or billable endpoint is called.
func (s *Service) SyncCatalog(ctx context.Context, actor uint, version uint64) (d.Catalog, error) {
	if actor == 0 {
		return d.Catalog{}, d.ErrForbidden
	}
	cfg, err := s.store.Settings(ctx)
	if err != nil {
		return d.Catalog{}, err
	}
	if cfg.Version != version {
		return d.Catalog{}, d.ErrConflict
	}
	if err := s.syncCatalog(ctx, cfg, false); err != nil {
		return d.Catalog{}, err
	}
	return s.Catalog(ctx, actor, version)
}

func (s *Service) syncCatalog(ctx context.Context, cfg d.Settings, auto bool) (err error) {
	version := cfg.Version
	reader, scope, err := s.forSettings(cfg).selectReader(cfg, version)
	if err != nil {
		return err
	}
	if !s.syncing.CompareAndSwap(false, true) {
		return d.ErrBusy
	}
	defer s.syncing.Store(false)
	seq, err := s.claimCatalog(ctx, version, auto)
	if err != nil {
		return err
	}

	// Keep time for the commit and readback within the admin client's timeout.
	fetchCtx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	var backoff time.Duration
	defer func() {
		if err != nil {
			s.releaseCatalog(ctx, version, seq, backoff)
		}
	}()
	var mu sync.Mutex
	fetch := func(resource, plan string) *d.StoredSnapshot {
		key, err := d.NewSnapshotKey(scope, cfg.Mode, resource, plan)
		if err != nil || fetchCtx.Err() != nil {
			return nil
		}
		entry := d.StoredSnapshot{SnapshotKey: key, Version: version, Sequence: seq}
		if _, err := s.fetchSnapshot(fetchCtx, reader, &entry); err != nil {
			var failure c.ReadError
			if errors.As(err, &failure) && (failure.Category() == "rate_limited" || failure.RetryDelay() > 0) {
				mu.Lock()
				backoff = max(backoff, time.Minute, failure.RetryDelay())
				mu.Unlock()
				cancel()
			}
			return nil
		}
		return &entry
	}
	var plans, products *d.StoredSnapshot
	var group sync.WaitGroup
	group.Go(func() { plans = fetch("plans", "") })
	group.Go(func() { products = fetch("products", "") })
	group.Wait()
	failed := d.CatalogFailures{Plans: plans == nil, Products: products == nil, Regions: []string{}}
	marker := d.StoredSnapshot{
		SnapshotKey: d.SnapshotKey{Scope: scope, Mode: cfg.Mode, Resource: "catalog"},
		Version:     version, Sequence: seq, Content: d.SnapshotData{Failures: &failed},
	}
	entries := []d.StoredSnapshot{marker}
	if products != nil {
		entries = append(entries, *products)
	}
	if plans != nil {
		entries = append(entries, *plans)
		// Limit concurrency and recheck the operator's opt-in between batches.
		// Never substitute regions from a different plan, including on timeout.
		remaining := plans.Content.Plans.Plans
		for len(remaining) > 0 {
			if fetchCtx.Err() != nil {
				for _, p := range remaining {
					failed.Regions = append(failed.Regions, p.Type)
				}
				break
			}
			current, err := s.store.Settings(ctx)
			if err != nil {
				return err
			}
			if current.Version != version || current.CatalogRefresh.LeaseSequence != seq ||
				(auto && catalogPolicy(current).RefreshIntervalSeconds == manualCatalog) {
				return d.ErrConflict
			}
			n := min(3, len(remaining))
			batch := make([]*d.StoredSnapshot, n)
			for i, p := range remaining[:n] {
				group.Go(func() { batch[i] = fetch("regions", p.Type) })
			}
			group.Wait()
			for i, row := range batch {
				if row == nil {
					failed.Regions = append(failed.Regions, remaining[i].Type)
				} else {
					entries = append(entries, *row)
				}
			}
			remaining = remaining[n:]
		}
	}
	entries[0].Content.Direct = s.pricingFX(fetchCtx, cfg, entries)
	entries[0].FetchedAt = s.now().Truncate(time.Microsecond)
	options := directOptions(cfg, entries, s.now())
	return s.publishCatalog(ctx, version, entries, backoff, options)
}
