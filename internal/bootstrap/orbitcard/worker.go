package orbitcard

import (
	"context"
	"time"

	"github.com/dujiao-next/internal/logger"
	app "github.com/dujiao-next/internal/modules/orbitcard/application"
)

// CatalogWorker uses the API's plugin instance, including its merchant scope
// and in-process sync guard. It has no dependency on Redis or card operations.
type CatalogWorker struct {
	refresh func(context.Context) error
	done    chan struct{}
}

func NewCatalogWorker(instance any) *CatalogWorker {
	s, ok := instance.(*app.Service)
	if !ok || s == nil {
		return nil
	}
	return &CatalogWorker{refresh: s.RefreshCatalogIfDue, done: make(chan struct{})}
}

func (*CatalogWorker) Name() string { return "orbitcard-catalog" }

func (w *CatalogWorker) Start(ctx context.Context) error {
	defer close(w.done)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	// Check once at startup, then serially. A failed refresh must never stop
	// the API. The service checks the saved policy and supplier backoff.
	for ctx.Err() == nil {
		refreshCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
		err := w.refresh(refreshCtx)
		cancel()
		if err != nil && ctx.Err() == nil {
			logger.Warnw("orbitcard_catalog_refresh_failed")
		}
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
		}
	}
	return nil
}

func (w *CatalogWorker) Stop(ctx context.Context) error {
	// Runner cancels Start's context first, including any in-flight request.
	select {
	case <-w.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
