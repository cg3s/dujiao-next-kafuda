package domain

import (
	"errors"
	"time"
)

const (
	ModeMock     = "mock"
	ModeReadOnly = "read_only"
)

var (
	ErrInvalid   = errors.New("orbitcard: invalid input")
	ErrConflict  = errors.New("orbitcard: stale or conflicting operation")
	ErrBlocked   = errors.New("orbitcard: operation disabled")
	ErrForbidden = errors.New("orbitcard: access denied")
	ErrUpstream  = errors.New("orbitcard: unusable upstream response")
	ErrBusy      = errors.New("orbitcard: wait before the next check")
)

// CredentialsManaged stays true after clearing the keys, so an old deployment
// cannot reimport them. Scope binds the saved opt-in to one merchant key.
type Settings struct {
	Pricing                DirectPricing `gorm:"serializer:json;type:json" json:"-"`
	ID                     uint          `gorm:"primaryKey;autoIncrement:false"`
	Version                uint64
	Enabled                bool
	Mode                   string
	DetailReconcileEnabled bool
	CardOperationsEnabled  bool
	CredentialsManaged     bool     `gorm:"not null;default:false" json:"-"`
	EncryptedCredentials   string   `gorm:"type:text;not null;default:''" json:"-"`
	AllowedActions         []string `gorm:"serializer:json;type:json" json:"-"`
	MaxAmount              string   `gorm:"not null;default:''" json:"-"`
	CardPolicy             string   `json:"-"`
	Scope                  string   `json:"-"`
	NextOrder              uint
	NextSnapshot           uint64         `json:"-"`
	CatalogRefresh         CatalogRefresh `gorm:"serializer:json;type:json" json:"-"`
	Book                   CardBook       `gorm:"serializer:json;type:json" json:"-"`
}

func (Settings) TableName() string { return "orbitcard_settings" }

func Defaults() Settings {
	return Settings{ID: 1, Mode: ModeProduction, Version: 1}
}

// A binding is created from a merchant order list, never from arbitrary
// lookup parameters. Nothing here can complete or refund a storefront order.
type Binding struct {
	ID             uint            `gorm:"primaryKey"`
	Scope          string          `gorm:"uniqueIndex:idx_orbitcard_reference"`
	TaskNo         string          `gorm:"uniqueIndex:idx_orbitcard_reference"`
	Ref            SubscriptionRef `gorm:"serializer:json;type:json"`
	NextCheckAt    time.Time
	LastOutcome    Outcome
	LastFeeStatus  FeeStatus
	LastSource     string
	ReviewRequired bool
}

func (Binding) TableName() string { return "orbitcard_bindings" }

type Audit struct {
	ID        uint `gorm:"primaryKey"`
	Actor     uint
	Action    string
	Reference string
	Version   uint64
	CreatedAt time.Time
}

func (Audit) TableName() string { return "orbitcard_audits" }
