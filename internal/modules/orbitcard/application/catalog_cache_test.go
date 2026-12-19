package application

import (
	"testing"
	"time"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

func TestCacheSchedule(t *testing.T) {
	synced := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	cfg := d.Settings{Enabled: true, Scope: "one", Mode: d.ModeProduction}
	if due(cfg, synced) {
		t.Fatal("unconfigured installs must not poll")
	}
	p := &cfg.CatalogRefresh
	p.CachePolicy = d.CachePolicy{PolicyVersion: 2, TTLSeconds: 3600}
	if !due(cfg, synced) {
		t.Fatal("empty cache")
	}
	p.SyncedAt = &synced
	p.LastAttemptAt = &synced
	for _, tc := range []struct{ ttl, interval, after int }{
		{3600, 0, 3480}, {60, 0, 30}, {3600, 180, 180}, {3600, 7200, 1800},
	} {
		p.TTLSeconds = tc.ttl
		p.RefreshIntervalSeconds = tc.interval
		at := synced.Add(time.Duration(tc.after) * time.Second)
		if due(cfg, at.Add(-time.Second)) || !due(cfg, at) {
			t.Fatalf("bad due date for %+v", tc)
		}
	}
	p.ConsecutiveFailures = 2
	if due(cfg, synced.Add(119*time.Second)) || !due(cfg, synced.Add(120*time.Second)) {
		t.Fatal("temporary failure retry")
	}
	p.RetryAt = new(synced.Add(5 * time.Minute))
	if due(cfg, synced.Add(4*time.Minute)) || !due(cfg, *p.RetryAt) {
		t.Fatal("upstream retry-after not respected")
	}
	p.RefreshIntervalSeconds = -1
	if due(cfg, *p.RetryAt) || nextRefresh(*p) != nil {
		t.Fatal("manual-only schedule")
	}
	p.RefreshIntervalSeconds = 0
	cfg.Enabled = false
	if due(cfg, *p.RetryAt) {
		t.Fatal("disabled merchant")
	}
}
