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
	ErrOrderStatusInvalid   = errors.New("sms verify order status invalid")
	ErrInvalidConfig        = errors.New("sms verify invalid config")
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
}

// GatewayFactory constructs a ProviderGateway for the given runtime credentials.
type GatewayFactory func(provider, baseURL, apiKey string) (ProviderGateway, error)

// WalletPort provides idempotent balance debit & refund operations.
type WalletPort interface {
	Debit(userID uint, amount money.Amount, currency, reference, remark string) error
	Refund(userID uint, amount money.Amount, currency, reference, remark string) error
}

// PollQueue enqueues delayed status polling tasks for active SMS orders.
type PollQueue interface {
	EnqueuePollOrder(orderID uint, delay time.Duration) error
}

// CatalogCountryOffer represents a priced country option for a service.
type CatalogCountryOffer struct {
	CountryCode string `json:"country_code"`
	CountryName string `json:"country_name"`
	CostAmount  string `json:"cost_amount,omitempty"`
	SaleAmount  string `json:"sale_amount"`
	Currency    string `json:"currency"`
	Stock       int    `json:"stock"`
}

// CatalogServiceItem aggregates a service and its available countries.
type CatalogServiceItem struct {
	ServiceCode string                `json:"service_code"`
	ServiceName string                `json:"service_name"`
	MinPrice    string                `json:"min_price"`
	Currency    string                `json:"currency"`
	TotalStock  int                   `json:"total_stock"`
	Countries   []CatalogCountryOffer `json:"countries,omitempty"`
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
	SaveCatalogCache(cache *domain.CatalogCache) error
	CreateOrder(order *domain.ActivationOrder) error
	GetOrderByID(id uint) (*domain.ActivationOrder, error)
	GetOrderByOrderNo(orderNo string) (*domain.ActivationOrder, error)
	GetOrderByOrderNoAndUser(orderNo string, userID uint) (*domain.ActivationOrder, error)
	TransitionOrderStatus(id uint, allowedFrom []string, updates map[string]interface{}) (bool, error)
	ListOrders(filter OrderListFilter) ([]domain.ActivationOrder, int64, error)
	ListWaitingOrders(limit int) ([]domain.ActivationOrder, error)
}
