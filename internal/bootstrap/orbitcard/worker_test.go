package orbitcard

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
)

func TestCatalogWorkerRequiresOrbitCard(t *testing.T) {
	for _, instance := range []any{nil, (*app.Service)(nil), struct{}{}} {
		if NewCatalogWorker(instance) != nil {
			t.Fatal("created a worker for a missing or unrelated plugin")
		}
	}
	if w := NewCatalogWorker(&app.Service{}); w == nil || w.refresh == nil || w.Name() != "orbitcard-catalog" {
		t.Fatal("OrbitCard catalog worker not initialized")
	}
}

func TestCatalogWorkerChecksSeriallyUntilShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		calls := 0
		w := &CatalogWorker{done: make(chan struct{}), refresh: func(check context.Context) error {
			calls++
			if calls == 1 {
				return errors.New("temporary supplier failure")
			}
			<-check.Done()
			return check.Err()
		}}
		result := make(chan error, 1)
		go func() { result <- w.Start(ctx) }()
		synctest.Wait()
		if calls != 1 {
			t.Fatal("missing initial check")
		}
		time.Sleep(30 * time.Second)
		synctest.Wait()
		if calls != 2 {
			t.Fatal("worker did not retry after a failed check")
		}
		time.Sleep(31 * time.Second)
		synctest.Wait()
		if calls != 2 {
			t.Fatal("concurrent catalog check")
		}
		cancel()
		stopCtx, stop := context.WithTimeout(t.Context(), time.Second)
		defer stop()
		if err := w.Stop(stopCtx); err != nil {
			t.Fatal(err)
		}
		if err := <-result; err != nil || calls != 2 {
			t.Fatalf("unexpected shutdown: calls=%d, err=%v", calls, err)
		}
	})
}
