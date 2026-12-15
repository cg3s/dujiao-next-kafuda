package domain

import (
	"errors"
	"time"
)

var (
	ErrLiveOff     = errors.New("avanfinity reads disabled")
	ErrLiveKey     = errors.New("avanfinity merchant credentials unavailable")
	ErrLiveChanged = errors.New("avanfinity connection changed")
	ErrUpstream    = errors.New("invalid avanfinity response")
	ErrPermission  = errors.New("avanfinity authentication or permission denied")
	ErrThrottle    = errors.New("avanfinity rate limit")
	ErrNotFound    = errors.New("avanfinity record unavailable")
)

// LiveConfig is independent of the simulator. No sales or upstream payment
// flags are persisted while the supplier requires full account credentials.
type LiveConfig struct {
	ID               uint `gorm:"primaryKey;autoIncrement:false"`
	Version          uint64
	Enabled          bool
	Encrypted        string `json:"-"`
	WebhookEnabled   bool   `gorm:"not null;default:false"`
	WebhookEncrypted string `json:"-"`
	UpdatedBy        uint
	UpdatedAt        time.Time
}

func (LiveConfig) TableName() string { return "avanfinity_live_settings" }

// Read models whitelist the merchant data displayed by the admin console.
// All decimal amounts stay strings. Minor units are never treated as USD.
type Plan struct {
	Key        string `json:"key"`
	Currency   string `json:"currency"`
	Enabled    *bool  `json:"enabled"`
	ServiceFee string `json:"customerServiceFee"`
	Expected   *int64 `json:"expectedAmountMinor"`
	Min        *int64 `json:"minAmountMinor"`
	Max        *int64 `json:"maxAmountMinor"`
}

type Region struct {
	Country  string `json:"country"`
	Currency string `json:"currency"`
}

type Plans struct {
	Version int64    `json:"version"`
	Plans   []Plan   `json:"plans"`
	Regions []Region `json:"checkoutCountries"`
}

type CardProduct struct {
	Code       string `json:"productCode"`
	OpenFee    string `json:"openFee"`
	Rate       string `json:"rechargeRate"`
	Min        string `json:"minAmount"`
	Max        string `json:"maxAmount"`
	CanOpen    *bool  `json:"canOpen"`
	Blocked    *bool  `json:"openAiBlocked"`
	Disabled   *bool  `json:"openaiDisabled"`
	Restricted *bool  `json:"googleChatgptBlocked"`
}

type Reference struct {
	Plan       string `json:"plan"`
	Country    string `json:"country"`
	Currency   string `json:"currency"`
	Amount     string `json:"amountMajor"`
	USD        string `json:"amountUsd"`
	ObservedAt string `json:"observedAt"`
	FXDate     string `json:"fxDate"`
}

type Balance struct {
	Available string `json:"balance"`
	Total     string `json:"totalBalance"`
	Locked    string `json:"riskLockedBalance"`
	Reserved  string `json:"retryReservedBalance"`
}

// Never include email, client-supplied identifiers, payment links, card
// details, raw events or login challenges. This snapshot cannot settle orders.
type SupplierOrder struct {
	ID        string `json:"id"`
	Plan      string `json:"plan"`
	Status    string `json:"status"`
	Revision  *int64 `json:"revision"`
	Operation string `json:"operationStatus"`
	Payment   struct {
		Status          string `json:"status"`
		TargetConfirmed *bool  `json:"targetConfirmed"`
	} `json:"payment"`
	Processing struct {
		Active *bool  `json:"active"`
		Status string `json:"status"`
	} `json:"processing"`
	Updated string `json:"updatedAt"`
}

type OrderPage struct {
	Total *int64          `json:"total"`
	List  []SupplierOrder `json:"list"`
}
