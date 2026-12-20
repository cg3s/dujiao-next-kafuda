package application

import (
	"context"
	"errors"
	"time"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

const manualCatalog = -1

func catalogPolicy(cfg d.Settings) d.CatalogRefresh {
	p := cfg.CatalogRefresh
	// Upgrades must not opt an existing merchant into new background traffic.
	if p.PolicyVersion == 0 {
		p.CachePolicy = d.CachePolicy{PolicyVersion: 1, TTLSeconds: 3600, RefreshIntervalSeconds: manualCatalog}
	}
	return p
}

func policyValid(p d.CachePolicy) bool {
	return p.TTLSeconds >= 60 && p.TTLSeconds <= 86400 &&
		(p.RefreshIntervalSeconds == manualCatalog || p.RefreshIntervalSeconds == 0 ||
			(p.RefreshIntervalSeconds >= 60 && p.RefreshIntervalSeconds <= 86400))
}

func later(t *time.Time, now time.Time) bool { return t != nil && now.Before(*t) }

// Refresh before expiry even when the configured interval exceeds the TTL.
// Like Kafuda, leave a scheduling lead of at most half the lifetime.
func nextRefresh(p d.CatalogRefresh) *time.Time {
	if p.RefreshIntervalSeconds == manualCatalog || !policyValid(p.CachePolicy) {
		return nil
	}
	due := p.ChangedAt
	switch {
	case p.ConsecutiveFailures > 0 && p.LastAttemptAt != nil:
		delay := min(15*time.Minute, time.Minute<<min(4, p.ConsecutiveFailures-1))
		due = new(p.LastAttemptAt.Add(delay))
	case p.SyncedAt != nil:
		ttl := time.Duration(p.TTLSeconds) * time.Second
		interval := time.Duration(p.RefreshIntervalSeconds) * time.Second
		delay := ttl - min(ttl/2, 2*time.Minute)
		if interval > 0 {
			delay = min(interval, ttl-min(ttl/2, max(interval/2, time.Minute)))
		}
		due = new(p.SyncedAt.Add(delay))
	}
	if p.RetryAt != nil && (due == nil || p.RetryAt.After(*due)) {
		due = p.RetryAt
	}
	return due
}

func hasFailures(f d.CatalogFailures) bool { return f.Plans || f.Products || len(f.Regions) > 0 }

// Older installations have a batch marker, but no scheduling metadata yet.
func inheritMarker(p *d.CatalogRefresh, marker *d.StoredSnapshot, version uint64) {
	if p.LastAttemptAt != nil || marker == nil || marker.Version != version || marker.Content.Failures == nil {
		return
	}
	p.LastAttemptAt = &marker.FetchedAt
	if hasFailures(*marker.Content.Failures) {
		p.ConsecutiveFailures = 1
	} else {
		p.SyncedAt = &marker.FetchedAt
	}
}

func cacheStatus(p d.CatalogRefresh, view d.Catalog, now time.Time) d.CatalogCache {
	status := d.CatalogCache{CachePolicy: p.CachePolicy, Status: "empty", SyncedAt: p.SyncedAt, LastAttemptAt: p.LastAttemptAt, NextRefreshAt: nextRefresh(p), Refreshing: later(p.LeaseUntil, now)}
	if later(p.RetryAt, now) {
		status.RetryAt = p.RetryAt
	}
	if p.SyncedAt != nil {
		status.ExpiresAt = new(p.SyncedAt.Add(time.Duration(p.TTLSeconds) * time.Second))
	}
	switch {
	case view.Failed.Plans && view.Failed.Products:
		status.Status = "failed"
	case hasFailures(view.Failed):
		status.Status = "partial"
	case view.Plans == nil && view.Products == nil:
	case view.Plans == nil || view.Products == nil || len(view.Regions) != len(view.Plans.Data.(d.Plans).Plans):
		status.Status = "partial"
	case status.ExpiresAt == nil:
		status.Status = "partial"
	case !now.Before(*status.ExpiresAt):
		status.Status = "stale"
	default:
		status.Status = "fresh"
	}
	return status
}

func (s *Service) ConfigureCatalogCache(ctx context.Context, actor uint, version uint64, in d.CachePolicy) (d.Catalog, error) {
	if actor == 0 {
		return d.Catalog{}, d.ErrForbidden
	}
	if !policyValid(in) {
		return d.Catalog{}, d.ErrInvalid
	}
	current, err := s.store.Settings(ctx)
	if err != nil {
		return d.Catalog{}, err
	}
	if _, _, err = s.forSettings(current).selectReader(current, version); err != nil {
		return d.Catalog{}, err
	}
	err = s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		p := catalogPolicy(*cfg)
		if cfg.Version != version || p.PolicyVersion != in.PolicyVersion {
			return d.ErrConflict
		}
		if !cfg.Enabled || cfg.Mode != d.ModeProduction || cfg.Scope == "" {
			return d.ErrBlocked
		}
		marker, err := r.Snapshot(d.SnapshotKey{Scope: cfg.Scope, Mode: cfg.Mode, Resource: "catalog"})
		if err != nil {
			return err
		}
		inheritMarker(&p, marker, version)
		in.PolicyVersion++
		p.CachePolicy = in
		p.ChangedAt = new(s.now().Truncate(time.Microsecond))
		cfg.CatalogRefresh = p
		return s.audit(r, actor, "catalog_cache", "", version)
	})
	if err != nil {
		return d.Catalog{}, err
	}
	return s.Catalog(ctx, actor, version)
}

func due(cfg d.Settings, now time.Time) bool {
	if !cfg.Enabled || cfg.Mode != d.ModeProduction || cfg.Scope == "" {
		return false
	}
	p := catalogPolicy(cfg)
	if !policyValid(p.CachePolicy) || p.RefreshIntervalSeconds == manualCatalog || later(p.LeaseUntil, now) {
		return false
	}
	return !later(nextRefresh(p), now)
}

func (s *Service) RefreshCatalogIfDue(ctx context.Context) error {
	cfg, err := s.store.Settings(ctx)
	if err != nil || !due(cfg, s.now()) {
		return err
	}
	err = s.syncCatalog(ctx, cfg, true)
	if errors.Is(err, d.ErrBusy) || errors.Is(err, d.ErrConflict) {
		return nil
	}
	return err
}

// The same row lock guards manual sync, policy edits and competing API nodes.
// A crashed worker can only hold the claim for one minute (fetch timeout 40s).
func (s *Service) claimCatalog(ctx context.Context, version uint64, auto bool) (uint64, error) {
	var seq uint64
	err := s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		if cfg.Version != version {
			return d.ErrConflict
		}
		p := catalogPolicy(*cfg)
		now := s.now()
		if later(p.RetryAt, now) || (auto && !due(*cfg, now)) || (p.Automatic && later(p.LeaseUntil, now)) {
			return d.ErrBusy
		}
		// Preserve the last complete sync on the first failed refresh after an upgrade.
		if p.LastAttemptAt == nil {
			marker, err := r.Snapshot(d.SnapshotKey{Scope: cfg.Scope, Mode: cfg.Mode, Resource: "catalog"})
			if err != nil {
				return err
			}
			inheritMarker(&p, marker, version)
		}
		cfg.NextSnapshot++
		seq = cfg.NextSnapshot
		p.LeaseUntil = new(now.Add(time.Minute))
		p.LeaseSequence = seq
		p.Automatic = auto
		cfg.CatalogRefresh = p
		return nil
	})
	return seq, err
}

// Release only this attempt's claim when a request is cancelled or superseded.
// The lease timeout remains a fallback if the database itself is unavailable.
func (s *Service) releaseCatalog(ctx context.Context, version, seq uint64, throttle time.Duration) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	_ = s.store.Change(ctx, func(_ c.Records, cfg *d.Settings) error {
		p := &cfg.CatalogRefresh
		if cfg.Version != version || p.LeaseSequence != seq {
			return d.ErrConflict
		}
		p.LeaseUntil = nil
		if throttle > 0 {
			p.RetryAt = new(s.now().Add(throttle))
		}
		return nil
	})
}

func (s *Service) publishCatalog(ctx context.Context, version uint64, entries []d.StoredSnapshot, throttle time.Duration, options []c.SKUOption) error {
	return s.store.ChangeCatalog(ctx, options, func(r c.Records, cfg *d.Settings) error {
		marker := entries[0]
		if marker.Content.Direct == nil || cfg.PricingPolicy().Version != marker.Content.Direct.PricingVersion {
			return d.ErrConflict
		}
		p := catalogPolicy(*cfg)
		if cfg.Version != version || p.LeaseSequence != marker.Sequence || (p.Automatic && p.RefreshIntervalSeconds == manualCatalog) {
			return d.ErrConflict
		}
		if err := writeSnapshots(r, append([]d.StoredSnapshot(nil), entries...)); err != nil {
			return err
		}
		p.LeaseUntil = nil
		p.LastAttemptAt = &marker.FetchedAt
		p.RetryAt = nil
		if throttle > 0 {
			p.RetryAt = new(marker.FetchedAt.Add(throttle))
		}
		if hasFailures(*marker.Content.Failures) {
			p.ConsecutiveFailures = min(p.ConsecutiveFailures+1, 5)
		} else {
			p.ConsecutiveFailures = 0
			p.SyncedAt = &marker.FetchedAt
		}
		cfg.CatalogRefresh = p
		return nil
	})
}
