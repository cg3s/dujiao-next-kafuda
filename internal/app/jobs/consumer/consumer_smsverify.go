package consumer

import (
	"context"
	"encoding/json"

	"github.com/dujiao-next/internal/logger"
	"github.com/dujiao-next/internal/queue"
	"github.com/hibiken/asynq"
)

func (c *Consumer) handleSmsVerifyPollOrder(ctx context.Context, task *asynq.Task) error {
	if c == nil || c.SmsVerify == nil || c.SmsVerify.Orders == nil {
		return nil
	}
	var payload queue.SmsVerifyPollOrderPayload
	if err := json.Unmarshal(task.Payload(), &payload); err != nil {
		logger.Errorw("smsverify_poll_order_unmarshal_failed", "error", err)
		return nil
	}
	if payload.OrderID == 0 {
		return nil
	}
	if _, err := c.SmsVerify.Orders.PollOrder(ctx, payload.OrderID); err != nil {
		logger.Warnw("smsverify_poll_order_failed", "order_id", payload.OrderID, "error", err)
		return err
	}
	return nil
}

func (c *Consumer) handleSmsVerifyRefreshCatalog(ctx context.Context, _ *asynq.Task) error {
	if c == nil || c.SmsVerify == nil || c.SmsVerify.Catalog == nil {
		return nil
	}
	refreshed, err := c.SmsVerify.Catalog.RefreshCatalogIfDue(ctx)
	if err != nil {
		logger.Warnw("smsverify_refresh_catalog_failed", "error", err)
		return nil
	}
	if refreshed {
		logger.Infow("smsverify_refresh_catalog_ok")
	}
	return nil
}
