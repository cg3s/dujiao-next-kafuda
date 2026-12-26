package contract

import (
	"context"
	"errors"
	"time"

	"github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

var (
	ErrDisabled             = errors.New("sms verify disabled")
	ErrProviderUnconfigured = errors.New("sms verify provider unconfigured")
	ErrServiceUnavailable   = errors.New("sms verify service unavailable")
	ErrInsufficientBalance  = errors.New("sms verify insufficient wallet balance")
	ErrAcquireFailed        = errors.New("sms verify acquire number failed")
	ErrOrderNotFound        = errors.New("sms verify order not found")
	ErrCancelTooEarly       = errors.New("sms verify cancel too early")
	ErrCancelRejected       = errors.New("sms verify cancel rejected by upstream")
	ErrOrderStatusInvalid   = errors.New("sms verify order status invalid")
	ErrInvalidConfig        = errors.New("sms verify invalid config")
	ErrInvalidRoutePath     = errors.New("sms verify invalid storefront path")

	ErrCouponInvalid               = errors.New("sms verify coupon invalid")
	ErrCouponNotFound              = errors.New("sms verify coupon not found")
	ErrCouponInactive              = errors.New("sms verify coupon inactive")
	ErrCouponNotStarted            = errors.New("sms verify coupon not started")
	ErrCouponExpired               = errors.New("sms verify coupon expired")
	ErrCouponUsageLimit            = errors.New("sms verify coupon usage limit")
	ErrCouponPerUserLimit          = errors.New("sms verify coupon per user limit")
	ErrCouponMinAmount             = errors.New("sms verify coupon min amount")
	ErrCouponScopeInvalid          = errors.New("sms verify coupon scope invalid")
	ErrCouponPaymentRoleNotAllowed = errors.New("sms verify coupon payment role not allowed")
	ErrCouponPaymentRoleGuestOnly  = errors.New("sms verify coupon payment role guest only")
	ErrCouponPaymentRoleMemberOnly = errors.New("sms verify coupon payment role member only")
	ErrCouponMemberLevelNotAllowed = errors.New("sms verify coupon member level not allowed")
	ErrCouponOwnerMismatch         = errors.New("sms verify coupon owner mismatch")
)

const (
	ProviderStatusWaiting   = "waiting"
	ProviderStatusReceived  = "received"
	ProviderStatusCancelled = "cancelled"
)

// ProviderCatalogEntry represents one raw (service, country) price/stock entry from upstream.
type ProviderCatalogEntry struct {
	ServiceCode string
	ServiceName string
	CountryCode string
	CountryName string
	Cost        decimal.Decimal
	Stock       int
}

// ProviderGateway abstracts upstream SMS verification providers.
type ProviderGateway interface {
	TestConnection(ctx context.Context) (balance string, err error)
	FetchCatalog(ctx context.Context) ([]ProviderCatalogEntry, error)
	AcquireNumber(ctx context.Context, serviceCode, countryCode string) (activationID, phoneNumber string, err error)
	CheckStatus(ctx context.Context, activationID string) (status string, smsCode string, err error)
	CancelActivation(ctx context.Context, activationID string) error
	CompleteActivation(ctx context.Context, activationID string) error
}

// GatewayOptions carries runtime credentials and upstream currency settings for building a gateway.
type GatewayOptions struct {
	Provider         string
	BaseURL          string
	APIKey           string
	UpstreamCurrency string
}

// GatewayFactory constructs a ProviderGateway for the given runtime options.
type GatewayFactory func(opts GatewayOptions) (ProviderGateway, error)

// WalletPort provides idempotent balance debit & refund operations.
type WalletPort interface {
	Debit(userID uint, amount money.Amount, currency, reference, remark string) error
	Refund(userID uint, amount money.Amount, currency, reference, remark string) error
}

// PollQueue enqueues delayed status polling tasks for active SMS orders.
type PollQueue interface {
	EnqueuePollOrder(orderID uint, delay time.Duration) error
}

// CouponQuote describes a validated coupon discount for an SMS activation order.
type CouponQuote struct {
	CouponID       uint
	CouponCode     string
	DiscountAmount money.Amount
	FinalAmount    money.Amount
}

// CouponPort validates, atomically consumes, and idempotently releases coupons for SMS orders.
type CouponPort interface {
	Preview(userID uint, couponCode string, originalAmount money.Amount) (*CouponQuote, error)
	Consume(userID uint, couponCode string, orderNo string, originalAmount money.Amount) (*CouponQuote, error)
	Release(orderNo string) error
}

// OrderPreview describes server-calculated pricing for an SMS offer with optional coupon.
type OrderPreview struct {
	ServiceCode    string `json:"service_code"`
	ServiceName    string `json:"service_name"`
	CountryCode    string `json:"country_code"`
	CountryName    string `json:"country_name"`
	OriginalAmount string `json:"original_amount"`
	CouponCode     string `json:"coupon_code,omitempty"`
	CouponDiscount string `json:"coupon_discount"`
	PayAmount      string `json:"pay_amount"`
	Currency       string `json:"currency"`
}

// CatalogCountryOffer represents a priced country option for a service.
type CatalogCountryOffer struct {
	CountryCode      string `json:"country_code"`
	CountryName      string `json:"country_name"`
	CostAmount       string `json:"cost_amount,omitempty"`
	UpstreamCurrency string `json:"upstream_currency,omitempty"`
	SaleAmount       string `json:"sale_amount"`
	Currency         string `json:"currency"`
	Stock            int    `json:"stock"`
}

// CatalogServiceItem aggregates a service and its available countries.
type CatalogServiceItem struct {
	ServiceCode string                `json:"service_code"`
	ServiceName string                `json:"service_name"`
	FeaturedKey string                `json:"featured_key,omitempty"`
	MinPrice    string                `json:"min_price"`
	Currency    string                `json:"currency"`
	TotalStock  int                   `json:"total_stock"`
	Countries   []CatalogCountryOffer `json:"countries,omitempty"`
}

// AdminAvailableService summarizes an upstream service for admin checkbox selection.
type AdminAvailableService struct {
	ServiceCode      string `json:"service_code"`
	ServiceName      string `json:"service_name"`
	FeaturedKey      string `json:"featured_key,omitempty"`
	MinCost          string `json:"min_cost"`
	UpstreamCurrency string `json:"upstream_currency"`
	MinSale          string `json:"min_sale"`
	Currency         string `json:"currency"`
	TotalStock       int    `json:"total_stock"`
	CountryCount     int    `json:"country_count"`
	Selected         bool   `json:"selected"`
}

// AdminAvailableCountry summarizes an upstream country for admin allowlist selection.
type AdminAvailableCountry struct {
	CountryCode string `json:"country_code"`
	CountryName string `json:"country_name"`
	TotalStock  int    `json:"total_stock"`
}

// OrderListFilter filters admin or user SMS activation orders.
type OrderListFilter struct {
	Page        int
	PageSize    int
	UserID      uint
	OrderNo     string
	ServiceCode string
	Status      string
}

// Store defines persistence operations for the smsverify module.
type Store interface {
	GetSetting(profile string) (*domain.Setting, error)
	SaveSetting(setting *domain.Setting) error
	GetCatalogCache(profile string) (*domain.CatalogCache, error)
	GetCatalogCacheMetadata(profile string) (*domain.CatalogCacheMetadata, error)
	SaveCatalogCache(cache *domain.CatalogCache) error
	CreateOrder(order *domain.ActivationOrder) error
	GetOrderByID(id uint) (*domain.ActivationOrder, error)
	GetOrderByOrderNo(orderNo string) (*domain.ActivationOrder, error)
	GetOrderByOrderNoAndUser(orderNo string, userID uint) (*domain.ActivationOrder, error)
	TransitionOrderStatus(id uint, allowedFrom []string, updates map[string]interface{}) (bool, error)
	ListOrders(filter OrderListFilter) ([]domain.ActivationOrder, int64, error)
	ListWaitingOrders(limit int) ([]domain.ActivationOrder, error)
}
