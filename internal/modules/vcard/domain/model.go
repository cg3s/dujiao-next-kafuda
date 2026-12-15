package domain

import (
	"errors"
	"github.com/shopspring/decimal"
	"time"
)

var (
	ErrClosed   = errors.New("vcard unavailable")
	ErrInvalid  = errors.New("invalid vcard request")
	ErrConflict = errors.New("vcard state changed")
	ErrProvider = errors.New("vcard provider unavailable")
	ErrBalance  = errors.New("vcard insufficient funds")
)

const Agreement = "v1"
const DepositFen int64 = 10000
const OpenFeeFen int64 = 1000
const (
	Pending   = "pending"
	Approved  = "approved"
	Rejected  = "rejected"
	Withdrawn = "withdrawn"
	Released  = "released"
	Exiting   = "exiting"
)

// A missing row is always closed. Version is also the concurrency token for quotes.
type Settings struct {
	ID          uint      `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Version     uint64    `json:"version"`
	Enabled     bool      `json:"enabled"`
	Paused      bool      `json:"paused"`
	Public      bool      `json:"public"`
	Members     string    `json:"members"`
	TopupBPS    int64     `json:"topup_bps"`
	TransferBPS int64     `json:"transfer_bps"`
	Rate        int64     `json:"rate"` // CNY per USD, scaled by 10,000.
	Merchant    uint64    `json:"-"`
	SyncedAt    int64     `json:"synced_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Settings) TableName() string { return "vcard_demo_settings" }

type Account struct {
	UserID       uint      `gorm:"primaryKey;autoIncrement:false" json:"user_id"`
	Version      uint64    `json:"version"`
	Status       string    `gorm:"size:24;index" json:"status"`
	Purpose      string    `gorm:"size:32" json:"purpose"`
	Agreement    string    `gorm:"size:16" json:"agreement"`
	Deposit      int64     `json:"deposit"`
	Quota        int       `json:"quota"`
	Reason       string    `gorm:"size:48" json:"reason"`
	ReleaseAfter int64     `json:"release_after"`
	AppliedAt    int64     `json:"applied_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (Account) TableName() string { return "vcard_demo_accounts" }

// Events are immutable. Only coded values are accepted, never supplier bodies or credentials.
type Event struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	UserID    uint      `gorm:"index" json:"user_id"`
	AdminID   uint      `json:"admin_id"`
	Action    string    `gorm:"size:48" json:"action"`
	Reference string    `gorm:"size:96;uniqueIndex" json:"reference"`
	Amount    int64     `json:"amount"`
	CreatedAt time.Time `json:"created_at"`
}

func (Event) TableName() string { return "vcard_demo_events" }

type Product struct {
	Code       string   `gorm:"primaryKey;size:64" json:"product_code"`
	Network    string   `json:"network"`
	Area       string   `json:"issuing_area"`
	Cost       int64    `json:"open_fee_cents"`
	FeeBPS     *int64   `json:"recharge_fee_bps"`
	Min        int64    `json:"min_amount_cents"`
	Max        int64    `json:"max_amount_cents"`
	TopupMin   int64    `json:"min_recharge_cents"`
	Restricted []string `gorm:"serializer:json" json:"restricted_merchants"`
}

func (Product) TableName() string { return "vcard_demo_products" }

type Hook struct {
	ID        string `gorm:"primaryKey;size:64"`
	Kind      string `gorm:"size:40"`
	CardID    string `gorm:"size:80;index"`
	CreatedAt time.Time
}

func (Hook) TableName() string { return "vcard_demo_hooks" }

type Card struct {
	Version     uint64    `json:"version"`
	Pending     string    `gorm:"size:80" json:"pending"`
	LockedUntil int64     `json:"locked_until"`
	Declines    int       `json:"declines"`
	LastDecline int64     `json:"last_decline"`
	Service     string    `gorm:"size:48" json:"service"`
	Appeal      bool      `json:"appeal"`
	ID          uint      `gorm:"primaryKey" json:"id"`
	UserID      uint      `gorm:"index" json:"user_id"`
	RemoteID    *string   `gorm:"size:80;uniqueIndex" json:"-"`
	Product     string    `json:"product"`
	Last4       string    `gorm:"size:4" json:"last4"`
	Status      string    `gorm:"size:24;index" json:"status"`
	Balance     int64     `json:"balance"`
	Basis       int64     `json:"basis"`
	LastSpend   int64     `json:"last_spend"`
	Blocked     bool      `json:"blocked"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (Card) TableName() string { return "vcard_demo_cards" }

type Operation struct {
	Ref       string    `gorm:"primaryKey;size:80" json:"ref"`
	UserID    uint      `gorm:"index" json:"user_id"`
	CardID    uint      `gorm:"index" json:"card_id"`
	Kind      string    `gorm:"size:24" json:"kind"`
	Status    string    `gorm:"size:24;index" json:"status"`
	Amount    int64     `json:"amount"`
	Fen       int64     `json:"fen"`
	Rate      int64     `json:"rate"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Operation) TableName() string { return "vcard_demo_operations" }

// Price returns whole fen. Never round FX or a fee before applying the final rounding rule.
func Price(kind string, cents, rate, basis, topupBPS, transferBPS int64) (int64, error) {
	if cents <= 0 || cents > 100000000 || rate < 10000 || rate > 200000 || topupBPS < 0 || topupBPS > 10000 || transferBPS < 0 || transferBPS >= 10000 {
		return 0, ErrInvalid
	}
	value := decimal.NewFromInt(cents)
	switch kind {
	case "open", "recharge":
		if kind == "open" {
			topupBPS = 0
		}
		yuan := value.Mul(decimal.NewFromInt(rate)).Mul(decimal.NewFromInt(10000 + topupBPS)).Shift(-10).Ceil().IntPart()
		fen := yuan * 100
		if kind == "open" {
			fen += OpenFeeFen
		}
		return fen, nil
	case "refund", "close":
		if basis < 10000 {
			return 0, ErrInvalid
		}
		fen := value.Mul(decimal.NewFromInt(min(rate, basis))).Mul(decimal.NewFromInt(10000 - transferBPS)).Shift(-8).Floor().IntPart()
		if fen <= 0 {
			return 0, ErrInvalid
		}
		return fen, nil
	}
	return 0, ErrInvalid
}
