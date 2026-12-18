package domain

import (
	"errors"
	"strings"
	"time"
	"unicode"

	"github.com/dujiao-next/internal/shared/money"
)

const (
	DefaultDirectProfile    = "default"
	DefaultDirectAPIBaseURL = "https://www.avanfinity.com"
)

type DirectStage string

const (
	DirectStageWaiting        DirectStage = "waiting_session"
	DirectStageChecking       DirectStage = "checking"
	DirectStageSubmitting     DirectStage = "submitting"
	DirectStageProcessing     DirectStage = "processing"
	DirectStageManualReview   DirectStage = "manual_review"
	DirectStageManualDelivery DirectStage = "manual_delivery"
	DirectStageCompleted      DirectStage = "completed"
)

type DirectAttemptStatus string

const (
	DirectAttemptChecking   DirectAttemptStatus = "checking"
	DirectAttemptSubmitting DirectAttemptStatus = "submitting"
	DirectAttemptProcessing DirectAttemptStatus = "processing"
	DirectAttemptReview     DirectAttemptStatus = "manual_review"
	DirectAttemptCompleted  DirectAttemptStatus = "completed"
	DirectAttemptFailed     DirectAttemptStatus = "failed"
	DirectAttemptCancelled  DirectAttemptStatus = "cancelled"
	DirectAttemptRejected   DirectAttemptStatus = "rejected"
)

func (s DirectAttemptStatus) Active() bool {
	return s == DirectAttemptChecking || s == DirectAttemptSubmitting || s == DirectAttemptProcessing || s == DirectAttemptReview
}

const (
	DirectReasonCheckRejected         = "check_rejected"
	DirectReasonSessionInvalid        = "session_invalid"
	DirectReasonCheckInterrupted      = "check_interrupted"
	DirectReasonOutcomeUnknown        = "outcome_unknown"
	DirectReasonUpstreamReview        = "upstream_review"
	DirectReasonUpstreamFailed        = "upstream_failed"
	DirectReasonUpstreamCancelled     = "upstream_cancelled"
	DirectReasonQuoteRegionLocked     = "quote_region_locked"
	DirectReasonQuoteExpired          = "quote_expired"
	DirectReasonQuoteUnavailable      = "quote_unavailable"
	DirectReasonQuotePolicy           = "quote_policy"
	DirectReasonSubmissionInterrupted = "submission_interrupted"
	DirectReasonCostLimitExceeded     = "cost_limit_exceeded"
	DirectReasonResultApplyFailed     = "result_apply_failed"
	DirectReasonProcessingDeadline    = "processing_deadline_exceeded"
	DirectReasonMerchantBalanceShort  = "merchant_balance_insufficient"
	DirectReasonRequiresAction        = "requires_action"
	DirectReasonTargetUnconfirmed     = "target_unconfirmed"
	DirectReasonPartialPayment        = "partially_paid"
	DirectReasonLookupDeadline        = "lookup_deadline_exceeded"
	DirectReasonReconcileRequired     = "reconcile_required"
)

var (
	ErrDirectNotFound          = errors.New("avanfinity direct recharge not found")
	ErrDirectInvalidSnapshot   = errors.New("invalid avanfinity direct recharge snapshot")
	ErrDirectInvalidTransition = errors.New("invalid avanfinity direct recharge transition")
	ErrDirectConflict          = errors.New("avanfinity direct recharge changed concurrently")
	ErrDirectInvalidCatalog    = errors.New("invalid avanfinity direct catalog")
)

// IsMaskedAccountEmail accepts a printable initial followed by "***@***" or a
// short masked email returned by Avanfinity preflight (e.g. a***@gmail.com).
func IsMaskedAccountEmail(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" || len(trimmed) > 120 {
		return false
	}
	if !strings.Contains(trimmed, "***") || !strings.Contains(trimmed, "@") {
		return false
	}
	for _, r := range trimmed {
		if !unicode.IsPrint(r) || unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

// MaskEmail produces a compact masked email from a potentially unmasked email string.
func MaskEmail(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if IsMaskedAccountEmail(trimmed) {
		return trimmed
	}
	runes := []rune(trimmed)
	if len(runes) == 0 || !unicode.IsPrint(runes[0]) || unicode.IsSpace(runes[0]) {
		return ""
	}
	return string(runes[0]) + "***@***"
}

// DirectSetting stores the merchant configuration for production Avanfinity
// direct recharge in its own table, independent of the simulator and read-only console.
type DirectSetting struct {
	Profile                       string    `gorm:"primaryKey;type:varchar(64)" json:"-"`
	APIBaseURL                    string    `gorm:"type:varchar(255);not null;default:''" json:"-"`
	EncryptedCredentials          string    `gorm:"type:text;not null;default:''" json:"-"`
	AppIDSuffix                   string    `gorm:"type:varchar(16);not null;default:''" json:"-"`
	ProductCode                   string    `gorm:"type:varchar(80);not null;default:''" json:"-"`
	OpenFeeShares                 int       `gorm:"not null;default:3" json:"-"`
	ServiceFeeCents               *int64    `json:"-"`
	OpenFeeCents                  *int64    `json:"-"`
	FundingFeeRateBPS             *int      `json:"-"`
	PaymentFeeRateBPS             int       `gorm:"not null;default:0" json:"-"`
	MaxCostCents                  int64     `gorm:"not null;default:0" json:"-"`
	SalesEnabled                  bool      `gorm:"not null;default:false" json:"-"`
	CatalogTTLSeconds             int       `gorm:"not null;default:3600" json:"-"`
	CatalogRefreshIntervalSeconds int       `gorm:"not null;default:0" json:"-"`
	PollIntervalSeconds           int       `gorm:"not null;default:10" json:"-"`
	PollReviewAfterSeconds        int       `gorm:"not null;default:86400" json:"-"`
	Version                       uint64    `gorm:"not null;default:1" json:"-"`
	UpdatedAt                     time.Time `json:"-"`
}

func (DirectSetting) TableName() string { return "avanfinity_direct_settings" }

// DirectCatalogOption represents one (plan, country) sellable candidate derived from
// Avanfinity plans, checkoutCountries, card product fees, and observed-quotes.
type DirectCatalogOption struct {
	Plan                string               `json:"plan"`
	Label               string               `json:"label"`
	Product             string               `json:"product"` // "gpt" or "gpt_credits"
	Country             string               `json:"country"`
	Currency            string               `json:"currency"`
	ServiceFeeUSD       string               `json:"service_fee_usd,omitempty"`
	AmountUSD           string               `json:"amount_usd,omitempty"`
	EstimatedLocalMinor *int64               `json:"estimated_local_minor,omitempty"`
	LocalExponent       *int                 `json:"local_exponent,omitempty"`
	EstimatedCostCNY    *float64             `json:"estimated_cost_cny,omitempty"`
	CostBreakdown       *money.CostBreakdown `json:"cost_breakdown,omitempty"`
	ObservedAt          string               `json:"observed_at,omitempty"`
	Available           bool                 `json:"available"`
}

// DirectCardProduct captures the merchant card product metadata from GET /products.
type DirectCardProduct struct {
	ProductCode          string `json:"product_code"`
	Name                 string `json:"name"`
	OpenFee              string `json:"open_fee"`
	OpenQuoteVersion     string `json:"open_quote_version,omitempty"`
	RechargeRate         string `json:"recharge_rate"`
	MinAmount            string `json:"min_amount"`
	MaxAmount            string `json:"max_amount"`
	CanOpen              bool   `json:"can_open"`
	OpenAIBlocked        bool   `json:"openai_blocked"`
	OpenAIDisabled       bool   `json:"openai_disabled"`
	GoogleChatGPTBlocked bool   `json:"google_chatgpt_blocked"`
	Restricted           bool   `json:"restricted"`
}

// DirectCatalog stores the cached production Avanfinity catalog snapshot.
type DirectCatalog struct {
	Profile        string                `gorm:"primaryKey;type:varchar(64)" json:"-"`
	Enabled        bool                  `gorm:"not null;default:false" json:"enabled"`
	PricingVersion int64                 `gorm:"not null;default:0" json:"pricing_version"`
	Options        []DirectCatalogOption `gorm:"serializer:json;type:json;not null" json:"options"`
	Cards          []DirectCardProduct   `gorm:"serializer:json;type:json;not null" json:"cards"`
	Revisions      map[string]uint64     `gorm:"serializer:json;type:json" json:"-"`
	SyncedAt       time.Time             `gorm:"not null" json:"synced_at"`
	ExpiresAt      time.Time             `gorm:"not null" json:"expires_at"`
	UpdatedAt      time.Time             `json:"-"`
}

func (DirectCatalog) TableName() string { return "avanfinity_direct_catalogs" }

func DirectOptionKey(plan, country string) string {
	return strings.TrimSpace(plan) + "\x00" + strings.ToUpper(strings.TrimSpace(country))
}

func (c *DirectCatalog) Revision(plan, country string) uint64 {
	if c == nil || c.Revisions == nil {
		return 0
	}
	return c.Revisions[DirectOptionKey(plan, country)]
}

func (c *DirectCatalog) Available(plan, country string, now time.Time) bool {
	if c == nil || !c.Enabled || !now.Before(c.ExpiresAt) {
		return false
	}
	key := DirectOptionKey(plan, country)
	for _, opt := range c.Options {
		if DirectOptionKey(opt.Plan, opt.Country) == key {
			return opt.Available
		}
	}
	return false
}

func (c *DirectCatalog) FindOption(plan, country string) (DirectCatalogOption, bool) {
	if c == nil {
		return DirectCatalogOption{}, false
	}
	key := DirectOptionKey(plan, country)
	for _, opt := range c.Options {
		if DirectOptionKey(opt.Plan, opt.Country) == key {
			return opt, true
		}
	}
	return DirectCatalogOption{}, false
}

func (c *DirectCatalog) CardAllowed(productCode string) (DirectCardProduct, bool) {
	if c == nil || strings.TrimSpace(productCode) == "" {
		return DirectCardProduct{}, false
	}
	for _, card := range c.Cards {
		if card.ProductCode == productCode && !card.Restricted {
			return card, true
		}
	}
	return DirectCardProduct{}, false
}

// DirectSnapshot stores immutable commercial terms captured when an Avanfinity
// shop order is created.
type DirectSnapshot struct {
	CatalogRevision uint64       `json:"catalog_revision"`
	ProductID       uint         `json:"product_id"`
	SKUID           uint         `json:"sku_id"`
	Plan            string       `json:"plan"`
	Product         string       `json:"product"` // "gpt" or "gpt_credits"
	Country         string       `json:"country"`
	Currency        string       `json:"currency"`
	ProductCode     string       `json:"product_code"`
	PaymentProfile  string       `json:"payment_profile"`
	SellCurrency    string       `json:"sell_currency"`
	CostPrice       money.Amount `json:"cost_price"`
	SellPrice       money.Amount `json:"sell_price"`
	MaxCostCents    int64        `json:"max_cost_cents"`
}

func (s DirectSnapshot) Validate() error {
	if s.ProductID == 0 || s.SKUID == 0 || s.Plan == "" ||
		(s.Product != "gpt" && s.Product != "gpt_credits") ||
		s.Country == "" || s.Currency == "" || s.ProductCode == "" ||
		s.PaymentProfile == "" || s.SellCurrency == "" ||
		s.CostPrice.IsNegative() || !s.SellPrice.IsPositive() || s.MaxCostCents <= 0 {
		return ErrDirectInvalidSnapshot
	}
	return nil
}

// DirectQuoteCosts stores the preflighted USD cost breakdown in cents for admin display.
type DirectQuoteCosts struct {
	ServiceFeeCents  int64 `json:"service_fee_cents"`
	CardOpenFeeCents int64 `json:"card_open_fee_cents"`
	CardLoadCents    int64 `json:"card_load_cents"`
	FundingFeeCents  int64 `json:"funding_fee_cents"`
	TotalCents       int64 `json:"total_cents"`
}

// DirectRecharge tracks fulfillment state for one real shop child order using Avanfinity.
type DirectRecharge struct {
	OrderID                uint           `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Snapshot               DirectSnapshot `gorm:"serializer:json;type:json;not null" json:"-"`
	Stage                  DirectStage    `gorm:"type:varchar(32);not null;index" json:"-"`
	AttemptCount           uint           `gorm:"not null;default:0" json:"-"`
	CurrentAttemptID       *uint          `json:"-"`
	Version                uint64         `gorm:"not null;default:1" json:"-"`
	ReasonCode             string         `gorm:"type:varchar(64);not null;default:''" json:"-"`
	CreatedAt              time.Time      `json:"-"`
	UpdatedAt              time.Time      `json:"-"`
	CompletedAt            *time.Time     `gorm:"index" json:"-"`
	CompletionEmailPending bool           `gorm:"not null;default:false;index" json:"-"`
	CompletionEmailRetryAt *time.Time     `json:"-"`
}

func (DirectRecharge) TableName() string { return "avanfinity_direct_recharges" }

// DirectAttempt tracks one preflight+submission attempt for a DirectRecharge.
type DirectAttempt struct {
	ID               uint                `gorm:"primaryKey" json:"-"`
	OrderID          uint                `gorm:"not null;index;uniqueIndex:idx_av_direct_attempt_seq,priority:1" json:"-"`
	ActiveOrderID    *uint               `gorm:"uniqueIndex:idx_av_direct_attempt_active" json:"-"`
	Sequence         uint                `gorm:"not null;uniqueIndex:idx_av_direct_attempt_seq,priority:2" json:"-"`
	Reference        string              `gorm:"type:varchar(80);not null;uniqueIndex" json:"-"`
	IdempotencyKey   string              `gorm:"type:varchar(128);not null;uniqueIndex" json:"-"`
	Status           DirectAttemptStatus `gorm:"type:varchar(32);not null;index" json:"-"`
	UpstreamOrderID  *string             `gorm:"type:varchar(64);uniqueIndex" json:"-"`
	UpstreamStatus   string              `gorm:"type:varchar(40);not null;default:''" json:"-"`
	OperationStatus  string              `gorm:"type:varchar(40);not null;default:''" json:"-"`
	UpstreamRev      int64               `gorm:"not null;default:0" json:"-"`
	PaymentStatus    string              `gorm:"type:varchar(40);not null;default:''" json:"-"`
	TargetConfirmed  bool                `gorm:"not null;default:false" json:"-"`
	MaskedEmail      string              `gorm:"type:varchar(128);not null;default:''" json:"-"`
	QuoteCosts       *DirectQuoteCosts   `gorm:"serializer:json;type:json" json:"-"`
	ChargedUSDCents  *int64              `json:"-"`
	RenewalCancelled *bool               `json:"-"`
	CheckLeaseUntil  *time.Time          `gorm:"index" json:"-"`
	SubmitLeaseUntil *time.Time          `gorm:"index" json:"-"`
	PollLeaseUntil   *time.Time          `gorm:"index" json:"-"`
	NextPollAt       *time.Time          `gorm:"index" json:"-"`
	CreatedAt        time.Time           `json:"-"`
	UpdatedAt        time.Time           `json:"-"`
}

func (DirectAttempt) TableName() string { return "avanfinity_direct_attempts" }

func (a *DirectAttempt) Validate() error {
	if a == nil || a.OrderID == 0 || a.Sequence == 0 || strings.TrimSpace(a.Reference) == "" {
		return ErrDirectInvalidTransition
	}
	return nil
}

// CanResolveManualAttempt reports whether an operator can mark a direct order
// manually completed, release it back to waiting_session, or refund it.
func CanResolveManualAttempt(record *DirectRecharge, attempt *DirectAttempt) bool {
	if record == nil || attempt == nil || record.CompletedAt != nil ||
		record.CurrentAttemptID == nil || *record.CurrentAttemptID != attempt.ID ||
		attempt.OrderID != record.OrderID {
		return false
	}
	if record.Stage != DirectStageManualDelivery {
		return false
	}
	if attempt.ActiveOrderID != nil || attempt.NextPollAt != nil {
		return false
	}
	return attempt.Status == DirectAttemptFailed || attempt.Status == DirectAttemptCancelled || attempt.Status == DirectAttemptRejected
}

// CanConfirmUpstreamCompletion reports whether an operator may manually confirm
// completion after verifying an order stuck in manual_review with an upstream UUID.
func CanConfirmUpstreamCompletion(record *DirectRecharge, attempt *DirectAttempt) bool {
	if record == nil || attempt == nil || record.CompletedAt != nil ||
		record.CurrentAttemptID == nil || *record.CurrentAttemptID != attempt.ID ||
		attempt.OrderID != record.OrderID {
		return false
	}
	if record.Stage != DirectStageManualReview {
		return false
	}
	return attempt.UpstreamOrderID != nil && strings.TrimSpace(*attempt.UpstreamOrderID) != ""
}
