package points

import (
	"context"
	"github.com/dujiao-next/internal/logger"
	"time"
)

// Reconcile against committed business records even on installations without
// Redis. Loss of a cursor only causes a rescan, never a second grant.
type Worker struct {
	module *Module
	done   chan struct{}
}

func NewWorker(m *Module) *Worker { return &Worker{module: m, done: make(chan struct{})} }
func (*Worker) Name() string      { return "points-rewards" }
func (w *Worker) Start(ctx context.Context) error {
	defer close(w.done)
	cursors := map[string]uint{}
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			if err := w.module.Service.Reconcile(0, cursors); err != nil && ctx.Err() == nil {
				logger.Warnw("points_reconciliation_failed", "error", err)
			}
		}
	}
}
func (w *Worker) Stop(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-w.done:
		return nil
	}
}
