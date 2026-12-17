package ticket

import (
	"context"
	"errors"
	"time"

	"github.com/dujiao-next/internal/logger"
)

func (m *Module) Tick(ctx context.Context) error {
	return errors.Join(m.Service.Maintain(ctx), m.Service.Deliver(ctx))
}

// Worker runs in API-only installations without the Redis scheduler.
type Worker struct {
	module *Module
	done   chan struct{}
}

func NewWorker(m *Module) *Worker { return &Worker{module: m, done: make(chan struct{})} }
func (*Worker) Name() string      { return "ticket-maintenance" }
func (w *Worker) Start(ctx context.Context) error {
	defer close(w.done)
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			if err := w.module.Tick(ctx); err != nil && ctx.Err() == nil {
				logger.Warnw("ticket_maintenance_failed")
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
