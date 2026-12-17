package consumer

import (
	"context"
	"errors"
	"time"

	"github.com/dujiao-next/internal/logger"
	avanfinityapp "github.com/dujiao-next/internal/modules/avanfinity/application"
	avanfinitydomain "github.com/dujiao-next/internal/modules/avanfinity/domain"
	avanfinityworkflow "github.com/dujiao-next/internal/workflows/avanfinity/application"
	"github.com/hibiken/asynq"
)

const avanfinityPollBatchSize = 10

func (c *Consumer) handleAvanfinityPollOrders(ctx context.Context, _ *asynq.Task) error {
	if c == nil || c.Container == nil || c.Avanfinity == nil || c.Avanfinity.Records == nil {
		return nil
	}
	module := c.Avanfinity
	now := time.Now().UTC()
	recoveryErr := errors.Join(
		module.Records.RecoverExpiredChecks(ctx, now, 100),
		module.Records.RecoverUnidentifiedSubmissions(ctx, now, 100),
	)
	if module.Store == nil || c.OrderStore == nil {
		return recoveryErr
	}
	if c.orderStatusQueue != nil && c.orderStatusQueue.Enabled() {
		pending, err := module.Store.PendingCompletionEmails(ctx, now, 100)
		recoveryErr = errors.Join(recoveryErr, err)
		for _, childID := range pending {
			avanfinityworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, module.Store, c.orderStatusQueue, c.SettingService, c.Config, childID)
		}
	}
	module.RefreshConfig(ctx)
	gw := module.GatewayRef()
	if gw == nil {
		return recoveryErr
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 55*time.Second)
	defer cancel()
	attempts, err := module.Store.DueKnownOrderPolls(lookupCtx, time.Now().UTC(), avanfinityPollBatchSize)
	if err != nil {
		return errors.Join(recoveryErr, err)
	}
	var failures []error
	if recoveryErr != nil {
		failures = append(failures, recoveryErr)
	}
	interval := module.PollInterval(10 * time.Second)
	reviewAfter := module.PollReviewAfter(avanfinityapp.DefaultDirectPollReviewAfter)
	for _, attempt := range attempts {
		if err := lookupCtx.Err(); err != nil {
			return errors.Join(append(failures, err)...)
		}
		pollNow := time.Now().UTC()
		snap, orderID, err := module.Records.PollKnownOrder(ctx, lookupCtx, gw, attempt.ID, pollNow, interval)
		if err != nil {
			if !errors.Is(err, avanfinitydomain.ErrDirectConflict) && !errors.Is(err, avanfinitydomain.ErrDirectNotFound) {
				failures = append(failures, err)
			}
			if errors.Is(err, avanfinityapp.ErrDirectRateLimited) {
				return errors.Join(failures...)
			}
			continue
		}
		if snap == nil {
			continue
		}
		completed, applyErr := avanfinityworkflow.ApplyOrderResult(c.OrderStore, orderID, attempt.ID, *snap, time.Now().UTC(), interval, reviewAfter)
		if completed {
			avanfinityworkflow.EnqueueCompletionEmail(ctx, c.OrderStore, module.Store, c.orderStatusQueue, c.SettingService, c.Config, orderID)
		}
		if applyErr != nil && !errors.Is(applyErr, avanfinitydomain.ErrDirectConflict) && !errors.Is(applyErr, avanfinitydomain.ErrDirectNotFound) {
			failures = append(failures, applyErr)
		}
	}
	return errors.Join(failures...)
}

func (c *Consumer) handleAvanfinityRefreshCatalog(ctx context.Context, _ *asynq.Task) error {
	if c == nil || c.Container == nil || c.Avanfinity == nil || c.Avanfinity.Catalog == nil {
		return nil
	}
	module := c.Avanfinity
	module.RefreshConfig(ctx)
	if module.GatewayRef() == nil {
		return nil
	}
	interval, fixed := module.CatalogRefreshSchedule()
	if interval == 0 {
		return nil
	}
	refreshCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	var (
		catalog *avanfinitydomain.DirectCatalog
		err     error
	)
	if fixed {
		catalog, err = module.Catalog.RefreshOnInterval(refreshCtx, interval)
	} else {
		catalog, err = module.Catalog.RefreshBeforeExpiryResult(refreshCtx, interval)
	}
	if err != nil {
		logger.Warnw("avanfinity_scheduled_catalog_refresh_failed")
		return nil
	}
	if catalog != nil {
		logger.Infow("avanfinity_scheduled_catalog_refresh_ok",
			"enabled", catalog.Enabled,
			"options_count", len(catalog.Options),
			"cards_count", len(catalog.Cards),
			"synced_at", catalog.SyncedAt,
			"expires_at", catalog.ExpiresAt,
		)
	}
	return nil
}
