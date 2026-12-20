package domain

import "time"

type Snapshot struct {
	FetchedAt time.Time `json:"fetched_at"`
	Data      any       `json:"data"`
}

// Failed records which parts of the last directory refresh could not be
// replaced. Neither supplier messages nor credentials are persisted.
type CatalogFailures struct {
	Plans    bool     `json:"plans"`
	Products bool     `json:"products"`
	Regions  []string `json:"regions"`
}

type Catalog struct {
	Cache    CatalogCache        `json:"cache"`
	Plans    *Snapshot           `json:"plans"`
	Products *Snapshot           `json:"products"`
	Regions  map[string]Snapshot `json:"regions"`
	Failed   CatalogFailures     `json:"failed"`
}

// Cache policy has a separate revision: changing it must never invalidate
// merchant snapshots or affect the version used to authorize card operations.
type CachePolicy struct {
	PolicyVersion          uint64 `json:"policy_version"`
	TTLSeconds             int    `json:"ttl_seconds"`
	RefreshIntervalSeconds int    `json:"refresh_interval_seconds"`
}

type CatalogRefresh struct {
	CachePolicy
	ChangedAt           *time.Time
	SyncedAt            *time.Time
	LastAttemptAt       *time.Time
	RetryAt             *time.Time
	ConsecutiveFailures int
	LeaseUntil          *time.Time
	LeaseSequence       uint64
	Automatic           bool
}

type CatalogCache struct {
	CachePolicy
	Status        string     `json:"status"`
	LastAttemptAt *time.Time `json:"last_attempt_at,omitempty"`
	SyncedAt      *time.Time `json:"synced_at,omitempty"`
	ExpiresAt     *time.Time `json:"expires_at,omitempty"`
	NextRefreshAt *time.Time `json:"next_refresh_at,omitempty"`
	RetryAt       *time.Time `json:"retry_at,omitempty"`
	Refreshing    bool       `json:"refreshing"`
}

type SnapshotKey struct {
	Scope    string `gorm:"uniqueIndex:idx_orbitcard_snapshot"`
	Mode     string `gorm:"uniqueIndex:idx_orbitcard_snapshot"`
	Resource string `gorm:"uniqueIndex:idx_orbitcard_snapshot"`
	PlanType string `gorm:"uniqueIndex:idx_orbitcard_snapshot"`
}

func NewSnapshotKey(scope, mode, resource, plan string) (SnapshotKey, error) {
	key := SnapshotKey{Scope: scope, Mode: mode, Resource: resource}
	switch resource {
	case "plans", "balance", "products":
	case "regions":
		if !evidenceID.MatchString(plan) {
			return SnapshotKey{}, ErrInvalid
		}
		key.PlanType = plan
	default:
		return SnapshotKey{}, ErrInvalid
	}
	return key, nil
}

// SnapshotData is intentionally closed to card, order, and transaction data.
// Explicit empty lists are successful reads and must survive serialization.
type SnapshotData struct {
	Direct   *CatalogFX     `json:"direct,omitempty"`
	Plans    *Plans         `json:"plans,omitempty"`
	Regions  *[]Region      `json:"regions,omitempty"`
	Products *[]CardProduct `json:"products,omitempty"`
	Balance  *Balance       `json:"balance,omitempty"`
	// Internal sync marker, never exposed via the single-resource endpoint.
	Failures *CatalogFailures `json:"failures,omitempty"`
}

type StoredSnapshot struct {
	ID          uint `gorm:"primaryKey"`
	SnapshotKey `gorm:"embedded" json:"-"`
	Version     uint64
	Sequence    uint64
	FetchedAt   time.Time
	Content     SnapshotData `gorm:"serializer:json;type:json" json:"-"`
}

func (StoredSnapshot) TableName() string { return "orbitcard_snapshots" }

func (s StoredSnapshot) View() (Snapshot, error) {
	var data any
	switch {
	case s.Resource == "plans" && s.Content.Plans != nil && s.Content.Plans.Plans != nil:
		data = *s.Content.Plans
	case s.Resource == "regions" && s.Content.Regions != nil && *s.Content.Regions != nil:
		data = *s.Content.Regions
	case s.Resource == "products" && s.Content.Products != nil && *s.Content.Products != nil:
		data = *s.Content.Products
	case s.Resource == "balance" && s.Content.Balance != nil:
		b := s.Content.Balance
		if !b.AvailableBalance.IsSet() || !b.FrozenBalance.IsSet() || !b.TotalBalance.IsSet() ||
			!b.PendingDepositAmount.IsSet() || !b.EstimatedCardBalance.IsSet() {
			return Snapshot{}, ErrInvalid
		}
		data = *b
	default:
		return Snapshot{}, ErrInvalid
	}
	return Snapshot{FetchedAt: s.FetchedAt, Data: data}, nil
}
