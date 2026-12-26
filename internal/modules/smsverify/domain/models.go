package domain

import (
	"time"

	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

const (
	DefaultProfile = "default"

	ProviderSMSMan      = "smsman"
	ProviderSMSActivate = "smsactivate"
	ProviderMock        = "mock"

	MarkupModePercent = "percent"
	MarkupModeFixed   = "fixed"

	DefaultCatalogRefreshIntervalSeconds = 300
	MinCatalogRefreshIntervalSeconds     = 30
	MaxCatalogRefreshIntervalSeconds     = 86400

	OrderStatusAcquiring   = "acquiring"
	OrderStatusWaitingCode = "waiting_code"
	OrderStatusReceived    = "received"
	OrderStatusCancelled   = "cancelled"
	OrderStatusExpired     = "expired"
	OrderStatusRefunded    = "refunded"
)

// Setting stores encrypted SMS verification provider settings and pricing policy.
type Setting struct {
	Profile                       string       `gorm:"primaryKey;type:varchar(32)" json:"profile"`
	Enabled                       bool         `gorm:"not null;default:false" json:"enabled"`
	StorefrontPath                string       `gorm:"type:varchar(255);not null;default:'/sms'" json:"storefront_path"`
	Provider                      string       `gorm:"type:varchar(40);not null;default:'smsactivate'" json:"provider"`
	APIBaseURL                    string       `gorm:"type:varchar(500);not null;default:''" json:"api_base_url"`
	APIKeyEncrypted               string       `gorm:"type:text;not null;default:''" json:"-"`
	UpstreamCurrency              string       `gorm:"type:varchar(16);not null;default:'USD'" json:"upstream_currency"`
	ExchangeRate                  money.Amount `gorm:"type:decimal(14,6);not null;default:7.300000" json:"exchange_rate"`
	Currency                      string       `gorm:"type:varchar(16);not null;default:'CNY'" json:"currency"`
	MarkupMode                    string       `gorm:"type:varchar(16);not null;default:'percent'" json:"markup_mode"`
	MarkupPercent                 money.Amount `gorm:"type:decimal(10,2);not null;default:30" json:"markup_percent"`
	MarkupAmount                  money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"markup_amount"`
	MinPrice                      money.Amount `gorm:"type:decimal(20,2);not null;default:1.00" json:"min_price"`
	CancelMinSeconds              int          `gorm:"not null;default:120" json:"cancel_min_seconds"`
	ExpireSeconds                 int          `gorm:"not null;default:900" json:"expire_seconds"`
	CatalogRefreshIntervalSeconds int          `gorm:"not null;default:300" json:"catalog_refresh_interval_seconds"`
	ServiceAllowlistJSON          jsonmap.JSON `gorm:"type:text" json:"service_allowlist,omitempty"`
	CountryAllowlistJSON          jsonmap.JSON `gorm:"type:text" json:"country_allowlist,omitempty"`
	UpdatedAt                     time.Time    `json:"updated_at"`
}

// TableName specifies table name.
func (Setting) TableName() string {
	return "sms_verify_settings"
}

// CatalogCache caches synced and priced SMS verification catalog offers.
type CatalogCache struct {
	Profile      string       `gorm:"primaryKey;type:varchar(32)" json:"profile"`
	ServicesJSON jsonmap.JSON `gorm:"type:text" json:"services"`
	SyncedAt     *time.Time   `json:"synced_at,omitempty"`
	UpdatedAt    time.Time    `json:"updated_at"`
}

// TableName specifies table name.
func (CatalogCache) TableName() string {
	return "sms_verify_catalog_cache"
}

// CatalogCacheMetadata identifies a persisted snapshot without loading its JSON.
// UpdatedAt also changes when local pricing is recomputed without an upstream sync.
type CatalogCacheMetadata struct {
	Profile   string
	SyncedAt  *time.Time
	UpdatedAt time.Time
}

// ActivationOrder tracks a single SMS verification activation lifecycle.
type ActivationOrder struct {
	ID                   uint         `gorm:"primarykey" json:"id"`
	OrderNo              string       `gorm:"uniqueIndex;type:varchar(64);not null" json:"order_no"`
	UserID               uint         `gorm:"index;not null" json:"user_id"`
	ServiceCode          string       `gorm:"type:varchar(64);not null;index" json:"service_code"`
	ServiceName          string       `gorm:"type:varchar(120);not null" json:"service_name"`
	CountryCode          string       `gorm:"type:varchar(32);not null;index" json:"country_code"`
	CountryName          string       `gorm:"type:varchar(120);not null" json:"country_name"`
	PhoneNumber          string       `gorm:"type:varchar(64);not null;default:''" json:"phone_number"`
	SMSCode              string       `gorm:"type:varchar(64);not null;default:''" json:"sms_code"`
	CostAmount           money.Amount `gorm:"type:decimal(20,4);not null;default:0" json:"cost_amount"`
	OriginalAmount       money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"original_amount"`
	CouponID             uint         `gorm:"index;not null;default:0" json:"coupon_id,omitempty"`
	CouponCode           string       `gorm:"type:varchar(64);not null;default:''" json:"coupon_code,omitempty"`
	CouponDiscount       money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"coupon_discount"`
	SaleAmount           money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"sale_amount"`
	Currency             string       `gorm:"type:varchar(16);not null;default:'CNY'" json:"currency"`
	UpstreamActivationID string       `gorm:"type:varchar(128);index;not null;default:''" json:"upstream_activation_id,omitempty"`
	Status               string       `gorm:"type:varchar(32);not null;index" json:"status"`
	CancelAfterAt        time.Time    `gorm:"index" json:"cancel_after_at"`
	ExpiresAt            time.Time    `gorm:"index" json:"expires_at"`
	ReceivedAt           *time.Time   `json:"received_at,omitempty"`
	RefundedAt           *time.Time   `json:"refunded_at,omitempty"`
	RefundRef            string       `gorm:"type:varchar(128);not null;default:''" json:"refund_ref,omitempty"`
	FailureReason        string       `gorm:"type:varchar(255);not null;default:''" json:"failure_reason,omitempty"`
	CreatedAt            time.Time    `gorm:"index" json:"created_at"`
	UpdatedAt            time.Time    `json:"updated_at"`
}

// TableName specifies table name.
func (ActivationOrder) TableName() string {
	return "sms_verify_orders"
}
