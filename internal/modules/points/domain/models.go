package domain

import "time"

// Registration awards and paid order accounting deliberately have separate ledgers.
type Settings struct {
	ID                  uint      `gorm:"primaryKey" json:"-"`
	Enabled             bool      `json:"enabled"`
	RegistrationEnabled bool      `json:"registration_enabled"`
	RegistrationPoints  int64     `json:"registration_points"`
	EarningRules        Rules     `gorm:"serializer:json;type:text" json:"earning_rules"`
	LegacyMaxUserID     uint      `json:"-"`
	LegacyMaxIdentityID *uint     `json:"-"`
	Version             uint      `json:"version"`
	AdminID             uint      `json:"-"`
	UpdatedAt           time.Time `json:"-"`
}

func (Settings) TableName() string { return "points_settings" }

type Account struct {
	UserID      uint  `gorm:"primaryKey;autoIncrement:false"`
	Balance     int64 `gorm:"not null;check:balance >= 0"`
	Debt        int64 `gorm:"not null;default:0"`
	HasActivity bool  `gorm:"not null;default:false"`
	Awarded     bool  `gorm:"not null"`
	VerifiedAt  *time.Time
	UpdatedAt   time.Time
}

func (Account) TableName() string { return "points_accounts" }

type Campaign struct {
	ID           uint              `gorm:"primaryKey" json:"id"`
	Name         map[string]string `gorm:"serializer:json;type:text;not null" json:"name"`
	ImageURL     *string           `gorm:"size:512;not null;default:''" json:"image_url"`
	StartsAt     time.Time         `gorm:"not null" json:"starts_at"`
	EndsAt       time.Time         `gorm:"not null" json:"ends_at"`
	Enabled      bool              `json:"enabled"`
	Cost         int64             `gorm:"not null" json:"cost"`
	PerUserLimit int               `gorm:"not null" json:"per_user_limit"`
	Version      uint              `gorm:"not null" json:"version"`
	AdminID      uint              `json:"-"`
	CreatedAt    time.Time         `json:"-"`
	UpdatedAt    time.Time         `json:"-"`
}

func (Campaign) TableName() string { return "points_campaigns" }

type Batch struct {
	ID         uint              `gorm:"primaryKey" json:"id"`
	CampaignID uint              `gorm:"index;not null" json:"campaign_id"`
	Name       map[string]string `gorm:"serializer:json;type:text" json:"name"`
	AdminID    uint              `json:"admin_id"`
	Imported   int               `json:"imported"`
	Duplicates int               `json:"duplicates"`
	CreatedAt  time.Time         `json:"created_at"`
}

func (Batch) TableName() string { return "points_batches" }

// An unassigned card belongs to the pool (UserID = 0). Card secrets never
// appear in a listing or ledger, even after issuance.
type Card struct {
	ID         uint   `gorm:"primaryKey" json:"id"`
	CampaignID uint   `gorm:"not null;index:idx_points_pool,priority:1" json:"campaign_id"`
	BatchID    uint   `gorm:"not null;index" json:"-"`
	Digest     string `gorm:"size:64;not null;uniqueIndex" json:"-"`
	Ciphertext string `gorm:"type:text;not null" json:"-"`
	UserID     uint   `gorm:"not null;index:idx_points_pool,priority:2;index" json:"user_id"`
	LedgerID   uint   `gorm:"index;not null" json:"-"`
}

func (Card) TableName() string { return "points_cards" }

const (
	Registration = "registration"
	Backfill     = "backfill"
	Redeem       = "redeem"
)

type Entry struct {
	ID         uint              `gorm:"primaryKey" json:"id"`
	UserID     uint              `gorm:"not null;uniqueIndex:idx_points_event,priority:1" json:"user_id"`
	EventKey   string            `gorm:"not null;size:120;uniqueIndex:idx_points_event,priority:2" json:"-"`
	CampaignID uint              `gorm:"index;not null" json:"campaign_id"`
	Version    uint              `json:"-"`
	Name       map[string]string `gorm:"serializer:json;type:text" json:"name"`
	Kind       string            `gorm:"size:24;not null" json:"kind"`
	SourceKind string            `gorm:"size:24" json:"source_kind,omitempty"`
	SourceID   uint              `json:"source_id,omitempty"`
	Quantity   int               `json:"quantity"`
	Amount     int64             `gorm:"not null" json:"amount"`
	Balance    int64             `gorm:"not null" json:"balance"`
	AdminID    uint              `json:"admin_id,omitempty"`
	CreatedAt  time.Time         `json:"created_at"`
}

func (Entry) TableName() string { return "points_ledger" }

func Models() []any {
	return []any{&Settings{}, &Account{}, &Campaign{}, &Batch{}, &Card{}, &Entry{}, &Revision{}, &Allocation{}}
}
