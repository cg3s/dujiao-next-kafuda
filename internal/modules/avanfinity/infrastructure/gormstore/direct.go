package gormstore

import (
	"context"
	"errors"
	"strings"
	"time"

	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func (s *Store) GetDirectSetting(ctx context.Context, profile string) (*d.DirectSetting, error) {
	var row d.DirectSetting
	err := s.db.WithContext(ctx).Where("profile = ?", profile).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) SaveDirectSetting(ctx context.Context, setting *d.DirectSetting) error {
	if setting == nil || strings.TrimSpace(setting.Profile) == "" {
		return d.ErrInvalid
	}
	now := time.Now().UTC()
	setting.UpdatedAt = now
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing d.DirectSetting
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("profile = ?", setting.Profile).Take(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			setting.Version = 1
			return tx.Create(setting).Error
		}
		if err != nil {
			return err
		}
		setting.Version = existing.Version + 1
		return tx.Save(setting).Error
	})
}

func (s *Store) GetCatalog(ctx context.Context, profile string) (*d.DirectCatalog, error) {
	var row d.DirectCatalog
	err := s.db.WithContext(ctx).Where("profile = ?", profile).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) GetCatalogForUpdate(profile string) (*d.DirectCatalog, error) {
	var row d.DirectCatalog
	err := s.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("profile = ?", profile).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) SaveCatalog(ctx context.Context, catalog *d.DirectCatalog) error {
	if catalog == nil || strings.TrimSpace(catalog.Profile) == "" {
		return d.ErrDirectInvalidCatalog
	}
	var existing d.DirectCatalog
	err := s.db.WithContext(ctx).Clauses(clause.Locking{Strength: "UPDATE"}).Where("profile = ?", catalog.Profile).Take(&existing).Error
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	}
	if err == nil && existing.SyncedAt.After(catalog.SyncedAt) {
		// Never allow a slower older sync to overwrite a newer catalog snapshot.
		return nil
	}
	revisions := make(map[string]uint64, len(existing.Revisions)+len(catalog.Options))
	for k, v := range existing.Revisions {
		revisions[k] = v
	}
	prevAvailable := make(map[string]bool, len(existing.Options))
	prevCurrency := make(map[string]string, len(existing.Options))
	for _, opt := range existing.Options {
		key := d.DirectOptionKey(opt.Plan, opt.Country)
		prevAvailable[key] = existing.Enabled && opt.Available
		prevCurrency[key] = opt.Currency
	}
	for _, opt := range catalog.Options {
		key := d.DirectOptionKey(opt.Plan, opt.Country)
		nextAvail := catalog.Enabled && opt.Available
		rev := revisions[key]
		if rev == 0 {
			if nextAvail {
				revisions[key] = 1
			}
			continue
		}
		if nextAvail && (!prevAvailable[key] || prevCurrency[key] != opt.Currency) {
			revisions[key] = rev + 1
		}
	}
	catalog.Revisions = revisions
	catalog.UpdatedAt = time.Now().UTC()
	return s.db.WithContext(ctx).Save(catalog).Error
}

func (s *Store) CreateCheckout(input c.CheckoutInput) error {
	snap := d.DirectSnapshot{
		CatalogRevision: input.Snapshot.CatalogRevision,
		ProductID:       input.Snapshot.ProductID,
		SKUID:           input.Snapshot.SKUID,
		Plan:            input.Snapshot.Plan,
		Product:         input.Snapshot.Product,
		Country:         input.Snapshot.Country,
		Currency:        input.Snapshot.Currency,
		ProductCode:     input.Snapshot.ProductCode,
		PaymentProfile:  input.Snapshot.PaymentProfile,
		SellCurrency:    input.Snapshot.SellCurrency,
		CostPrice:       input.Snapshot.CostPrice,
		SellPrice:       input.Snapshot.SellPrice,
		MaxCostCents:    input.Snapshot.MaxCostCents,
	}
	if err := snap.Validate(); err != nil {
		return err
	}
	now := input.CreatedAt.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	record := &d.DirectRecharge{
		OrderID:   input.OrderID,
		Snapshot:  snap,
		Stage:     d.DirectStageWaiting,
		Version:   1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	return s.db.Create(record).Error
}

func (s *Store) GetRecharge(ctx context.Context, orderID uint) (*d.DirectRecharge, error) {
	var row d.DirectRecharge
	err := s.db.WithContext(ctx).Where("order_id = ?", orderID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) GetRechargeForUpdate(orderID uint) (*d.DirectRecharge, error) {
	var row d.DirectRecharge
	err := s.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_id = ?", orderID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) SaveRecharge(record *d.DirectRecharge) error {
	if record == nil || record.OrderID == 0 {
		return d.ErrDirectInvalidTransition
	}
	prev := record.Version
	record.Version = prev + 1
	res := s.db.Model(&d.DirectRecharge{}).
		Where("order_id = ? AND version = ?", record.OrderID, prev).
		Select("Stage", "AttemptCount", "CurrentAttemptID", "Version", "ReasonCode", "UpdatedAt", "CompletedAt", "CompletionEmailPending", "CompletionEmailRetryAt").
		Updates(record)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != 1 {
		return d.ErrDirectConflict
	}
	return nil
}

func (s *Store) CreateAttempt(attempt *d.DirectAttempt) error {
	return s.db.Create(attempt).Error
}

func (s *Store) GetAttempt(ctx context.Context, attemptID uint) (*d.DirectAttempt, error) {
	var row d.DirectAttempt
	err := s.db.WithContext(ctx).Where("id = ?", attemptID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) GetAttemptForUpdate(attemptID uint) (*d.DirectAttempt, error) {
	var row d.DirectAttempt
	err := s.db.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ?", attemptID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) GetAttemptByUpstreamID(ctx context.Context, upstreamOrderID string) (*d.DirectAttempt, error) {
	id := strings.ToLower(strings.TrimSpace(upstreamOrderID))
	if id == "" {
		return nil, nil
	}
	var row d.DirectAttempt
	err := s.db.WithContext(ctx).Where("upstream_order_id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) SaveAttempt(attempt *d.DirectAttempt) error {
	if attempt == nil || attempt.ID == 0 {
		return d.ErrDirectInvalidTransition
	}
	return s.db.Save(attempt).Error
}

func (s *Store) DueKnownOrderPolls(ctx context.Context, now time.Time, limit int) ([]d.DirectAttempt, error) {
	if limit <= 0 {
		limit = 10
	}
	var rows []d.DirectAttempt
	err := s.db.WithContext(ctx).
		Where("status IN ? AND upstream_order_id IS NOT NULL AND upstream_order_id <> '' AND next_poll_at IS NOT NULL AND next_poll_at <= ?",
			[]d.DirectAttemptStatus{d.DirectAttemptProcessing, d.DirectAttemptReview}, now).
		Where("(poll_lease_until IS NULL OR poll_lease_until <= ?)", now).
		Order("next_poll_at ASC, id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) PendingCompletionEmails(ctx context.Context, now time.Time, limit int) ([]uint, error) {
	if limit <= 0 {
		limit = 100
	}
	var ids []uint
	err := s.db.WithContext(ctx).Model(&d.DirectRecharge{}).
		Where("completion_email_pending = ? AND completed_at IS NOT NULL", true).
		Where("(completion_email_retry_at IS NULL OR completion_email_retry_at <= ?)", now).
		Order("completed_at ASC").
		Limit(limit).
		Pluck("order_id", &ids).Error
	return ids, err
}

func (s *Store) ClearCompletionEmailPending(ctx context.Context, orderID uint) error {
	return s.db.WithContext(ctx).Model(&d.DirectRecharge{}).
		Where("order_id = ?", orderID).
		Updates(map[string]any{"completion_email_pending": false, "completion_email_retry_at": nil}).Error
}

func (s *Store) DelayCompletionEmail(ctx context.Context, orderID uint, retryAt time.Time) error {
	return s.db.WithContext(ctx).Model(&d.DirectRecharge{}).
		Where("order_id = ?", orderID).
		Update("completion_email_retry_at", retryAt).Error
}

func (s *Store) WithinDirectTx(ctx context.Context, fn func(c.DirectTransaction) error) error {
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		return fn(&Store{db: tx})
	})
}

func (s *Store) ListExpiredChecks(ctx context.Context, now time.Time, limit int) ([]d.DirectAttempt, error) {
	if limit <= 0 {
		limit = 100
	}
	var rows []d.DirectAttempt
	err := s.db.WithContext(ctx).
		Where("status = ? AND check_lease_until IS NOT NULL AND check_lease_until <= ?", d.DirectAttemptChecking, now).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) ListExpiredSubmissions(ctx context.Context, now time.Time, limit int) ([]d.DirectAttempt, error) {
	if limit <= 0 {
		limit = 100
	}
	var rows []d.DirectAttempt
	err := s.db.WithContext(ctx).
		Where("status = ? AND submit_lease_until IS NOT NULL AND submit_lease_until <= ?", d.DirectAttemptSubmitting, now).
		Order("id ASC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}
