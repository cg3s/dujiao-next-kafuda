package domain

import (
	"time"

	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

const (
	// PriceStackModeBestOf takes the lower of the standard price path and the enterprise price (no stacking).
	PriceStackModeBestOf = "best_of"
	// PriceStackModeStackAfterPromo applies the enterprise discount rate after promotion/wholesale/member price.
	PriceStackModeStackAfterPromo = "stack_after_promo"

	// DomainMatchModeExact matches only exact @domain emails.
	DomainMatchModeExact = "exact"
	// DomainMatchModeIncludeSubdomains matches @domain and @*.domain emails.
	DomainMatchModeIncludeSubdomains = "include_subdomains"

	// VerificationStatusVerified indicates active auto-approved enterprise membership.
	VerificationStatusVerified = "verified"
	// VerificationStatusExpired indicates periodic re-verification expired.
	VerificationStatusExpired = "expired"
	// VerificationStatusUnbound indicates the user unbound voluntarily.
	VerificationStatusUnbound = "unbound"
	// VerificationStatusRevoked indicates admin revoked the verification.
	VerificationStatusRevoked = "revoked"

	// CouponValidityModeMonthEnd expires granted coupons at the end of the grant calendar month.
	CouponValidityModeMonthEnd = "month_end"
	// CouponValidityModeFixedDays expires granted coupons N days after issuance.
	CouponValidityModeFixedDays = "fixed_days"

	// SettingKeyEnterpriseAuth stores global enterprise auth settings in the settings table.
	SettingKeyEnterpriseAuth = "enterprise_auth"

	// CouponSourceEnterpriseMonthly tags personal coupons minted by enterprise monthly rules.
	CouponSourceEnterpriseMonthly = "enterprise_monthly"
)

// Enterprise represents an organization profile with domain rules and member benefits.
type Enterprise struct {
	ID                   uint         `gorm:"primarykey" json:"id"`
	Slug                 string       `gorm:"type:varchar(64);uniqueIndex;not null" json:"slug"`
	NameJSON             jsonmap.JSON `gorm:"type:json;not null" json:"name"`
	BadgeTextJSON        jsonmap.JSON `gorm:"type:json" json:"badge_text"`
	LogoURL              string       `gorm:"type:varchar(512);not null;default:''" json:"logo_url"`
	DescriptionJSON      jsonmap.JSON `gorm:"type:json" json:"description"`
	DiscountRate         money.Amount `gorm:"type:decimal(6,2);not null;default:100" json:"discount_rate"`
	PriceStackMode       string       `gorm:"type:varchar(32);not null;default:'best_of'" json:"price_stack_mode"`
	AutoApprove          bool         `gorm:"not null;default:true" json:"auto_approve"`
	ReverifyIntervalDays int          `gorm:"not null;default:0" json:"reverify_interval_days"`
	UnbindCooldownDays   int          `gorm:"not null;default:30" json:"unbind_cooldown_days"`
	SortOrder            int          `gorm:"not null;default:0" json:"sort_order"`
	IsActive             bool         `gorm:"not null;default:true;index" json:"is_active"`
	CreatedAt            time.Time    `gorm:"index" json:"created_at"`
	UpdatedAt            time.Time    `gorm:"index" json:"updated_at"`
	DeletedAt            *time.Time   `gorm:"index" json:"-"`
}

func (Enterprise) TableName() string { return "enterprises" }

// EnterpriseDomain maps a corporate email domain to an Enterprise.
type EnterpriseDomain struct {
	ID           uint       `gorm:"primarykey" json:"id"`
	EnterpriseID uint       `gorm:"index;not null" json:"enterprise_id"`
	Domain       string     `gorm:"type:varchar(255);uniqueIndex;not null" json:"domain"`
	MatchMode    string     `gorm:"type:varchar(32);not null;default:'exact'" json:"match_mode"`
	IsActive     bool       `gorm:"not null;default:true;index" json:"is_active"`
	Note         string     `gorm:"type:varchar(255);not null;default:''" json:"note"`
	CreatedAt    time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt    time.Time  `gorm:"index" json:"updated_at"`
	DeletedAt    *time.Time `gorm:"index" json:"-"`
}

func (EnterpriseDomain) TableName() string { return "enterprise_domains" }

// EnterpriseProductPrice defines a product- or SKU-level exclusive enterprise price or discount rate.
// Fixed PriceAmount and percentage DiscountRate are mutually exclusive.
type EnterpriseProductPrice struct {
	ID           uint         `gorm:"primarykey" json:"id"`
	EnterpriseID uint         `gorm:"uniqueIndex:idx_ent_prod_sku;index;not null" json:"enterprise_id"`
	ProductID    uint         `gorm:"uniqueIndex:idx_ent_prod_sku;index;not null" json:"product_id"`
	SKUID        uint         `gorm:"column:sku_id;uniqueIndex:idx_ent_prod_sku;not null;default:0" json:"sku_id"`
	PriceAmount  money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"price_amount"`
	DiscountRate money.Amount `gorm:"type:decimal(6,2);not null;default:0" json:"discount_rate"`
	StartsAt     *time.Time   `gorm:"index" json:"starts_at,omitempty"`
	EndsAt       *time.Time   `gorm:"index" json:"ends_at,omitempty"`
	IsActive     bool         `gorm:"not null;default:true;index" json:"is_active"`
	CreatedAt    time.Time    `gorm:"index" json:"created_at"`
	UpdatedAt    time.Time    `gorm:"index" json:"updated_at"`
	DeletedAt    *time.Time   `gorm:"index" json:"-"`
}

func (EnterpriseProductPrice) TableName() string { return "enterprise_product_prices" }

// EnterpriseCouponRule defines a recurring monthly personal-coupon template for an enterprise.
type EnterpriseCouponRule struct {
	ID                     uint         `gorm:"primarykey" json:"id"`
	EnterpriseID           uint         `gorm:"index;not null" json:"enterprise_id"`
	NameJSON               jsonmap.JSON `gorm:"type:json;not null" json:"name"`
	Type                   string       `gorm:"type:varchar(24);not null" json:"type"`
	Value                  money.Amount `gorm:"type:decimal(20,2);not null" json:"value"`
	MinAmount              money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"min_amount"`
	MaxDiscount            money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"max_discount"`
	DisabledWholesalePrice bool         `gorm:"not null;default:false" json:"disabled_wholesale_price"`
	PerItemDiscount        bool         `gorm:"not null;default:false" json:"per_item_discount"`
	ScopeType              string       `gorm:"type:varchar(24);not null;default:'all'" json:"scope_type"`
	ScopeRefIDs            string       `gorm:"type:text" json:"scope_ref_ids"`
	ScopeSKUIDs            string       `gorm:"column:scope_sku_ids;type:text" json:"scope_sku_ids"`
	MonthlyQuantity        int          `gorm:"not null;default:1" json:"monthly_quantity"`
	GrantDay               int          `gorm:"not null;default:1" json:"grant_day"`
	ValidityMode           string       `gorm:"type:varchar(24);not null;default:'month_end'" json:"validity_mode"`
	ValidityDays           int          `gorm:"not null;default:30" json:"validity_days"`
	GrantOnFirstVerify     bool         `gorm:"not null;default:true" json:"grant_on_first_verify"`
	IsActive               bool         `gorm:"not null;default:true;index" json:"is_active"`
	CreatedAt              time.Time    `gorm:"index" json:"created_at"`
	UpdatedAt              time.Time    `gorm:"index" json:"updated_at"`
	DeletedAt              *time.Time   `gorm:"index" json:"-"`
}

func (EnterpriseCouponRule) TableName() string { return "enterprise_coupon_rules" }

// UserEnterpriseVerification stores a single user's isolated corporate-email verification.
// ActiveEmailHash is non-nil only while Status == verified, providing portable unique enforcement
// across both SQLite and PostgreSQL without blocking re-binding after unbind/revoke.
type UserEnterpriseVerification struct {
	ID                     uint       `gorm:"primarykey" json:"id"`
	UserID                 uint       `gorm:"uniqueIndex;not null" json:"user_id"`
	EnterpriseID           uint       `gorm:"index;not null" json:"enterprise_id"`
	DomainID               uint       `gorm:"index;not null;default:0" json:"domain_id"`
	MatchedDomain          string     `gorm:"type:varchar(255);not null;default:''" json:"matched_domain"`
	WorkEmailMasked        string     `gorm:"type:varchar(255);not null;default:''" json:"work_email_masked"`
	WorkEmailEncrypted     string     `gorm:"type:text;not null;default:''" json:"-"`
	CanonicalWorkEmailHash string     `gorm:"type:varchar(64);index;not null" json:"-"`
	ActiveEmailHash        *string    `gorm:"type:varchar(64);uniqueIndex" json:"-"`
	Status                 string     `gorm:"type:varchar(24);not null;index" json:"status"`
	VerifiedAt             *time.Time `gorm:"index" json:"verified_at,omitempty"`
	ExpiresAt              *time.Time `gorm:"index" json:"expires_at,omitempty"`
	LastUnboundAt          *time.Time `gorm:"index" json:"last_unbound_at,omitempty"`
	RemindedAt             *time.Time `json:"reminded_at,omitempty"`
	RevokeReason           string     `gorm:"type:varchar(255);not null;default:''" json:"revoke_reason,omitempty"`
	CreatedAt              time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt              time.Time  `gorm:"index" json:"updated_at"`
}

func (UserEnterpriseVerification) TableName() string { return "user_enterprise_verifications" }

// EnterpriseCouponGrant records idempotent monthly personal coupon issuance.
// Dual unique indexes guarantee neither the same corporate email nor the same user
// can claim duplicate monthly coupons for a rule by unbinding/rebinding accounts.
type EnterpriseCouponGrant struct {
	ID                     uint      `gorm:"primarykey" json:"id"`
	RuleID                 uint      `gorm:"uniqueIndex:idx_ent_grant_email;uniqueIndex:idx_ent_grant_user;index;not null" json:"rule_id"`
	EnterpriseID           uint      `gorm:"index;not null" json:"enterprise_id"`
	UserID                 uint      `gorm:"uniqueIndex:idx_ent_grant_user;index;not null" json:"user_id"`
	CanonicalWorkEmailHash string    `gorm:"type:varchar(64);uniqueIndex:idx_ent_grant_email;not null" json:"-"`
	GrantMonth             string    `gorm:"type:varchar(7);uniqueIndex:idx_ent_grant_email;uniqueIndex:idx_ent_grant_user;index;not null" json:"grant_month"`
	Seq                    int       `gorm:"uniqueIndex:idx_ent_grant_email;uniqueIndex:idx_ent_grant_user;not null;default:1" json:"seq"`
	CouponID               uint      `gorm:"index;not null" json:"coupon_id"`
	CouponCode             string    `gorm:"type:varchar(64);not null;default:''" json:"coupon_code"`
	GrantedAt              time.Time `gorm:"index" json:"granted_at"`
}

func (EnterpriseCouponGrant) TableName() string { return "enterprise_coupon_grants" }

// EnterpriseDomainRequest stores privacy-safe anonymous demand counts for unlisted corporate domains.
// It intentionally stores NO user ID and NO email local-part.
type EnterpriseDomainRequest struct {
	ID              uint      `gorm:"primarykey" json:"id"`
	Domain          string    `gorm:"type:varchar(255);uniqueIndex;not null" json:"domain"`
	RequestCount    int64     `gorm:"not null;default:1" json:"request_count"`
	LastRequestedAt time.Time `gorm:"index" json:"last_requested_at"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (EnterpriseDomainRequest) TableName() string { return "enterprise_domain_requests" }

// Settings defines global enterprise-verification security and behavior settings.
type Settings struct {
	Enabled                   bool     `json:"enabled"`
	AutoVerifyOnRegister      bool     `json:"auto_verify_on_register"`
	DefaultUnbindCooldownDays int      `json:"default_unbind_cooldown_days"`
	SendIntervalSeconds       int      `json:"send_interval_seconds"`
	HourlySendLimit           int      `json:"hourly_send_limit"`
	CodeExpireMinutes         int      `json:"code_expire_minutes"`
	MaxVerifyAttempts         int      `json:"max_verify_attempts"`
	TrackUnlistedDomains      bool     `json:"track_unlisted_domains"`
	ShowStorefrontGuide       bool     `json:"show_storefront_guide"`
	ExtraBlockedDomains       []string `json:"extra_blocked_domains"`
}

// DefaultSettings returns safe production defaults.
func DefaultSettings() Settings {
	return Settings{
		Enabled:                   true,
		AutoVerifyOnRegister:      true,
		DefaultUnbindCooldownDays: 30,
		SendIntervalSeconds:       60,
		HourlySendLimit:           5,
		CodeExpireMinutes:         10,
		MaxVerifyAttempts:         5,
		TrackUnlistedDomains:      true,
		ShowStorefrontGuide:       true,
		ExtraBlockedDomains:       []string{},
	}
}
