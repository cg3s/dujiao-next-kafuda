package integrationtest_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
)

func readNoSnapshot(t *testing.T, s *app.Service, actor uint, q app.Query, want error) {
	t.Helper()
	got, err := s.Snapshot(t.Context(), actor, q)
	if !errors.Is(err, want) || got.Data != nil || !got.FetchedAt.IsZero() {
		t.Fatalf("expected no %s and %v, got %v", q.Resource, want, err)
	}
}

func TestReadSnapshotSafeModelsAndPersistence(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "snapshots.db")
	db := readOpen(t, path)
	s := readService(db, app.Live{})
	v := readEnable(t, s, d.ModeMock, false)
	queries := []app.Query{
		{Version: v, Resource: "plans"},
		{Version: v, Resource: "products"},
		{Version: v, Resource: "balance"},
		{Version: v, Resource: "regions", PlanType: "gpt-plus"},
		{Version: v, Resource: "regions", PlanType: "credits-250"},
	}
	want := make([]d.Snapshot, len(queries))
	for i, q := range queries {
		readNoSnapshot(t, s, 1, q, d.ErrInvalid)
		before := time.Now().UTC().Truncate(time.Microsecond)
		data, err := s.Read(ctx, 1, q)
		readCheck(t, err)
		saved, err := s.Snapshot(ctx, 1, q)
		readCheck(t, err)
		if saved.FetchedAt.Before(before) || !reflect.DeepEqual(data, saved.Data) {
			t.Fatalf("changed %s in snapshot", q.Resource)
		}
		want[i] = saved
	}
	for _, resource := range []string{"orders", "cards", "card", "transactions", "flows"} {
		q := app.Query{Version: v, Resource: resource, Page: 1, CardID: 1, Kind: "refund"}
		_, err := s.Read(ctx, 1, q)
		readCheck(t, err)
		readNoSnapshot(t, s, 1, q, d.ErrInvalid)
	}
	var count int64
	readCheck(t, db.Model(&d.StoredSnapshot{}).Count(&count).Error)
	if count != int64(len(queries)) {
		t.Fatal("unexpected data persisted")
	}
	pool, err := db.DB()
	readCheck(t, err)
	readCheck(t, pool.Close())
	s = readService(readOpen(t, path), app.Live{})
	for i, q := range queries {
		got, err := s.Snapshot(ctx, 1, q)
		readCheck(t, err)
		if !got.FetchedAt.Equal(want[i].FetchedAt) || !reflect.DeepEqual(got.Data, want[i].Data) {
			t.Fatal("restart changed stored data")
		}
		b, err := json.Marshal(got)
		readCheck(t, err)
		var fields map[string]json.RawMessage
		readCheck(t, json.Unmarshal(b, &fields))
		data, err := json.Marshal(want[i].Data)
		readCheck(t, err)
		if len(fields) != 2 || fields["fetched_at"] == nil || string(fields["data"]) != string(data) {
			t.Fatal("unexpected public snapshot fields")
		}
	}
}

type readSnapshotGateway struct {
	mock.Reader
	fetch func(context.Context, string) ([]d.Region, error)
}

func (f readSnapshotGateway) Regions(ctx context.Context, plan string) ([]d.Region, error) {
	return f.fetch(ctx, plan)
}

func TestReadSnapshotPreservesLastSuccessAndIsolatesScopes(t *testing.T) {
	db := readDB(t)
	ctx := t.Context()
	calls := 0
	f := readSnapshotGateway{fetch: func(context.Context, string) ([]d.Region, error) {
		calls++
		switch calls {
		case 1:
			return []d.Region{{Code: "US", Default: true}}, nil
		case 2:
			return nil, d.ErrUpstream
		case 3:
			return []d.Region{}, nil
		default:
			t.Fatal("unexpected network access on snapshot read")
			return nil, d.ErrUpstream
		}
	}}
	s := readService(db, app.Live{Reader: f, Scope: "a"})
	q := app.Query{Version: readEnable(t, s, d.ModeReadOnly, false), Resource: "regions", PlanType: "gpt-plus"}
	_, err := s.Read(ctx, 1, q)
	readCheck(t, err)
	before, err := s.Snapshot(ctx, 1, q)
	readCheck(t, err)
	if rows, err := s.Read(ctx, 1, q); !errors.Is(err, d.ErrUpstream) || rows != nil {
		t.Fatal("masked refresh failure")
	}
	after, err := s.Snapshot(ctx, 1, q)
	readCheck(t, err)
	if !reflect.DeepEqual(before, after) {
		t.Fatal("failed read erased last success or changed its age")
	}
	_, err = s.Read(ctx, 1, q)
	readCheck(t, err)
	empty, err := s.Snapshot(ctx, 1, q)
	readCheck(t, err)
	if !reflect.DeepEqual(empty.Data, []d.Region{}) || calls != 3 {
		t.Fatal("explicit empty region list was not saved")
	}
	readNoSnapshot(t, s, 0, q, d.ErrForbidden)
	readNoSnapshot(t, s, 1, app.Query{Version: q.Version, Resource: "regions"}, d.ErrInvalid)
	readNoSnapshot(t, s, 1, app.Query{Version: q.Version, Resource: "regions", PlanType: "other"}, d.ErrInvalid)
	rotated := readService(db, app.Live{Reader: f, Scope: "b"})
	readNoSnapshot(t, rotated, 1, q, d.ErrBlocked)
	next := readEnable(t, rotated, d.ModeReadOnly, false)
	readNoSnapshot(t, rotated, 1, q, d.ErrConflict)
	q.Version = next
	readNoSnapshot(t, rotated, 1, q, d.ErrInvalid)
	q.Version = readEnable(t, s, d.ModeMock, false)
	readNoSnapshot(t, s, 1, q, d.ErrInvalid)
	q.Version = readEnable(t, s, d.ModeReadOnly, false)
	readNoSnapshot(t, s, 1, q, d.ErrInvalid)
}

func TestReadSnapshotPreventsStaleWritesAcrossServices(t *testing.T) {
	for _, action := range []string{"newer_success", "disable"} {
		t.Run(action, func(t *testing.T) {
			db := readDB(t)
			ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
			defer cancel()
			started, release := make(chan struct{}), make(chan struct{})
			f := readSnapshotGateway{fetch: func(ctx context.Context, _ string) ([]d.Region, error) {
				close(started)
				select {
				case <-release:
					return []d.Region{{Code: "DE"}}, nil
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			}}
			old := readService(db, app.Live{Reader: f, Scope: "scope"})
			newer := readService(db, app.Live{Reader: mock.Reader{}, Scope: "scope"})
			q := app.Query{Version: readEnable(t, old, d.ModeReadOnly, false), Resource: "regions", PlanType: "gpt-plus"}
			done := make(chan error, 1)
			go func() {
				got, err := old.Read(ctx, 1, q)
				if got != nil {
					err = errors.New("returned stale result")
				}
				done <- err
			}()
			select {
			case <-started:
			case <-ctx.Done():
				t.Fatal("read did not start")
			}
			var expected any
			var err error
			if action == "newer_success" {
				expected, err = newer.Read(ctx, 2, q)
			} else {
				_, err = newer.Configure(ctx, 2, app.ConfigInput{Version: q.Version, Mode: d.ModeReadOnly})
			}
			readCheck(t, err)
			close(release)
			select {
			case err := <-done:
				if !errors.Is(err, d.ErrConflict) {
					t.Fatal("expected stale response conflict", err)
				}
			case <-ctx.Done():
				t.Fatal("database transaction held during read")
			}
			if action == "disable" {
				q.Version++
				readNoSnapshot(t, newer, 1, q, d.ErrBlocked)
				var count int64
				readCheck(t, db.Model(&d.StoredSnapshot{}).Count(&count).Error)
				if count != 0 {
					t.Fatal("disabled source wrote stale data")
				}
				return
			}
			got, err := newer.Snapshot(ctx, 1, q)
			readCheck(t, err)
			if !reflect.DeepEqual(got.Data, expected) {
				t.Fatal("older response replaced newer snapshot")
			}
		})
	}
}
