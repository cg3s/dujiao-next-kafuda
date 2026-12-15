package consumer

import (
	"context"
	"time"

	"github.com/hibiken/asynq"

	"github.com/dujiao-next/internal/logger"
)

func (c *Consumer) handleEnterpriseGrantMonthlyCoupons(_ context.Context, _ *asynq.Task) error {
	if c == nil || c.Enterprise == nil || c.Enterprise.Coupons == nil {
		return nil
	}
	summary, err := c.Enterprise.Coupons.GrantAllDueMonthlyCoupons(time.Now())
	if err != nil {
		logger.Warnw("worker_enterprise_grant_monthly_coupons_failed", "error", err)
		return err
	}
	if summary.GrantedCount > 0 || summary.ErrorCount > 0 {
		logger.Infow("worker_enterprise_grant_monthly_coupons_ok",
			"grant_month", summary.GrantMonth,
			"granted", summary.GrantedCount,
			"skipped", summary.SkippedCount,
			"errors", summary.ErrorCount,
		)
	}
	return nil
}

func (c *Consumer) handleEnterpriseExpireVerifications(_ context.Context, _ *asynq.Task) error {
	if c == nil || c.Enterprise == nil || c.Enterprise.Verifications == nil {
		return nil
	}
	expired, err := c.Enterprise.Verifications.ExpireDueVerifications(time.Now())
	if err != nil {
		logger.Warnw("worker_enterprise_expire_verifications_failed", "error", err)
		return err
	}
	if expired > 0 {
		logger.Infow("worker_enterprise_expire_verifications_ok", "expired", expired)
	}
	return nil
}
