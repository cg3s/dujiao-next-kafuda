package domain

import (
	"errors"
	"strings"
	"time"
)

var ErrSignature = errors.New("invalid webhook signature")

const (
	HookTest     = "test"
	HookUnlinked = "unlinked"
	HookPending  = "pending"
	HookWorking  = "working"
	HookRetry    = "retry"
	HookSynced   = "synced"
	HookStale    = "stale"
	HookReview   = "review"
)

// One durable receipt is also the job. Never persist the signed body or
// the supplier's embedded order (which may contain private billing links).
type WebhookEvent struct {
	ID        uint      `json:"-"`
	Merchant  string    `gorm:"size:64;uniqueIndex:av_hook_event;index:av_hook_due" json:"-"`
	EventID   string    `gorm:"size:40;uniqueIndex:av_hook_event" json:"event_id"`
	Topic     string    `gorm:"size:48" json:"topic"`
	OrderID   string    `gorm:"size:36" json:"order_id"`
	Revision  *int64    `json:"revision"`
	State     string    `gorm:"size:16;index:av_hook_due" json:"state"`
	Attempts  int       `json:"attempts"`
	DueUnix   int64     `gorm:"index:av_hook_due" json:"-"`
	CreatedAt time.Time `json:"received_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (WebhookEvent) TableName() string { return "avanfinity_webhook_events" }

// The local projection is per merchant and upstream order UUID. It has no
// authority to grant entitlements or change a storefront payment.
type SyncedOrder struct {
	Merchant  string        `gorm:"size:64;primaryKey" json:"-"`
	OrderID   string        `gorm:"size:36;primaryKey" json:"-"`
	Snapshot  SupplierOrder `gorm:"serializer:json" json:"order"`
	UpdatedAt time.Time     `json:"synced_at"`
}

func (SyncedOrder) TableName() string { return "avanfinity_synced_orders" }

type WebhookHistory struct {
	Events []WebhookEvent `json:"events"`
	Orders []SyncedOrder  `json:"orders"`
}

// Avanfinity may return database timestamps for order reads. Compare
// zone-less timestamps only with others using the same clock.
func OrderTime(value string) (time.Time, bool) {
	if ts, err := time.Parse(time.RFC3339, value); err == nil {
		return ts, true
	}
	ts, _ := time.Parse(time.DateTime, value)
	return ts, false
}

func terminal(status string) bool {
	switch status {
	case "completed", "declined", "failed", "failed_precharge", "cancelled":
		return true
	}
	return false
}

// MergeOrder returns whether a new projection should be written. A delayed
// GET may be older than the notification or another worker's committed GET.
func MergeOrder(event WebhookEvent, prev, next *SupplierOrder) (string, bool) {
	if next == nil || next.Revision == nil || *next.Revision < 0 || !strings.EqualFold(next.ID, event.OrderID) {
		return HookRetry, false
	}
	rev := *next.Revision
	if event.Revision != nil && rev < *event.Revision {
		if prev != nil && prev.Revision != nil && *prev.Revision >= *event.Revision {
			return HookStale, false
		}
		return HookRetry, false
	}
	if prev == nil {
		return HookSynced, true
	}
	if prev.Revision == nil || prev.Plan != next.Plan {
		return HookReview, false
	}
	if rev < *prev.Revision {
		return HookStale, false
	}
	if (terminal(prev.Status) && prev.Status != next.Status) ||
		(prev.Payment.TargetConfirmed != nil && *prev.Payment.TargetConfirmed && (next.Payment.TargetConfirmed == nil || !*next.Payment.TargetConfirmed)) {
		return HookReview, false
	}
	if rev == *prev.Revision {
		if prev.Status == next.Status && prev.Operation == next.Operation && prev.Payment.Status == next.Payment.Status &&
			prev.Processing.Status == next.Processing.Status && prev.Processing.Active != nil && next.Processing.Active != nil &&
			*prev.Processing.Active == *next.Processing.Active && prev.Payment.TargetConfirmed != nil && next.Payment.TargetConfirmed != nil &&
			*prev.Payment.TargetConfirmed == *next.Payment.TargetConfirmed {
			return HookSynced, false
		}
		if rev != 0 {
			return HookRetry, false
		}
		before, zoned := OrderTime(prev.Updated)
		after, zonedNext := OrderTime(next.Updated)
		if before.IsZero() || after.IsZero() || zoned != zonedNext || after.Equal(before) {
			return HookRetry, false
		}
		if after.Before(before) {
			return HookStale, false
		}
	}
	return HookSynced, true
}
