package application

import (
	"context"
	"github.com/dujiao-next/internal/logger"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"time"
)

func (r *ReadOnly) signal() {
	select {
	case r.wake <- struct{}{}:
	default:
	}
}

// SyncOne only queries the original upstream UUID. Neither embedded order
// data nor a webhook topic can change an order without an authoritative GET.
func (r *ReadOnly) SyncOne(ctx context.Context) (bool, error) {
	cfg, err := r.store.Connection(ctx)
	if err != nil || !cfg.Enabled || !cfg.WebhookEnabled {
		return false, err
	}
	id, key, err := r.credentials(cfg)
	if err != nil {
		return false, err
	}
	event, err := r.store.ClaimEvent(ctx, merchantScope(id), time.Now().Unix())
	if err != nil || event == nil {
		return false, err
	}
	current, err := r.store.Connection(ctx)
	if err != nil || current.Version != cfg.Version {
		return false, err
	}
	var result *d.SupplierOrder
	order, err := r.factory(id, key).Order(ctx, event.OrderID)
	if err == nil {
		result = &order
	}
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return true, r.store.FinishEvent(ctx, cfg.Version, event, result, time.Now().Unix())
}

// Run in the API process so callback recovery works without a separate
// queue deployment. The database owns the queue, the channel just wakes it.
func (r *ReadOnly) RunWebhooks(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		case <-r.wake:
		}
		processed, err := r.SyncOne(ctx)
		if ctx.Err() != nil {
			return
		}
		delay := 10 * time.Second
		if err != nil {
			logger.Warnw("avanfinity_sync_unavailable")
		} else if processed {
			delay = time.Second
		}
		timer.Reset(delay)
	}
}
