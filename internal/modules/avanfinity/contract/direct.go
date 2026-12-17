package contract

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

var (
	ErrSessionInvalid       = errors.New("avanfinity check session invalid")
	ErrQuoteUnavailable     = errors.New("avanfinity quote unavailable")
	ErrQuotePolicy          = errors.New("avanfinity quote policy rejected")
	ErrQuoteExpired         = errors.New("avanfinity quote expired")
	ErrQuoteRegionLocked    = errors.New("avanfinity quote region locked")
	ErrBalanceInsufficient  = errors.New("avanfinity merchant balance insufficient")
	ErrCostLimitExceeded    = errors.New("avanfinity cost limit exceeded")
	ErrCatalogReadFailed    = errors.New("avanfinity catalog read failed")
	ErrCatalogWriteFailed   = errors.New("avanfinity catalog write failed")
	ErrCatalogFXUnavailable = errors.New("avanfinity catalog fx unavailable")
)

// DirectAPIError classifies upstream Avanfinity HTTP responses without leaking raw bodies.
type DirectAPIError struct {
	HTTPStatus int
	Code       string
	RetryAfter time.Duration
}

func (e *DirectAPIError) Error() string {
	if e == nil {
		return "avanfinity api error"
	}
	if e.Code != "" {
		return fmt.Sprintf("avanfinity api error (%d: %s)", e.HTTPStatus, e.Code)
	}
	return fmt.Sprintf("avanfinity api error (%d)", e.HTTPStatus)
}

// SKUOption mirrors kafudagpt's SKUOption JSON contract so ProductEditModal and
// product write services share the exact same admin management flow.
type SKUOption struct {
	SKUCode             string               `json:"sku_code"`
	Plan                string               `json:"plan"`
	Country             string               `json:"country"`
	Label               string               `json:"label"`
	Currency            string               `json:"currency,omitempty"`
	EstimatedLocalMinor *int64               `json:"estimated_local_minor,omitempty"`
	EstimatedCostCNY    *float64             `json:"estimated_cost_cny,omitempty"`
	CostBreakdown       *money.CostBreakdown `json:"cost_breakdown,omitempty"`
	LocalExponent       *int                 `json:"local_exponent,omitempty"`
	Available           bool                 `json:"available"`
	CatalogRevision     uint64               `json:"catalog_revision"`
	AutomaticPricing    bool                 `json:"-"`
}

func OptionKey(plan, country string) string {
	return d.DirectOptionKey(plan, country)
}

func SKUCode(plan, country string) string {
	return "AV-" + normalizeCodePart(plan) + "-" + normalizeCodePart(country)
}

func normalizeCodePart(value string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToUpper(strings.TrimSpace(value)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// CatalogCostsCNY collects valid positive CNY costs from catalog options keyed by OptionKey.
func CatalogCostsCNY(options []SKUOption) map[string]decimal.Decimal {
	costs := make(map[string]decimal.Decimal, len(options))
	for _, option := range options {
		if !option.Available || option.EstimatedCostCNY == nil {
			continue
		}
		raw := *option.EstimatedCostCNY
		if raw <= 0 || math.IsNaN(raw) || math.IsInf(raw, 0) {
			continue
		}
		cost := decimal.NewFromFloat(raw).Round(2)
		if !cost.IsPositive() {
			continue
		}
		costs[OptionKey(option.Plan, option.Country)] = cost
	}
	return costs
}

// PurchaseTerms carries validated checkout terms for an Avanfinity order item.
type PurchaseTerms struct {
	Plan           string
	Country        string
	Currency       string
	Product        string // "gpt" or "gpt_credits"
	ProductCode    string
	PaymentProfile string
	MaxCostCents   int64
}

// CommercePolicy is consumed by product write, public catalog, and order validation.
type CommercePolicy interface {
	SKUOptions(context.Context) ([]SKUOption, error)
	PurchaseTerms(ctx context.Context, plan, country string, reviewedRevision uint64) (*PurchaseTerms, error)
	PurchasableSKURevisions(context.Context) (map[string]uint64, error)
	SyncCatalog(context.Context) (bool, error)
}

type CatalogForUpdate interface {
	GetCatalogForUpdate(profile string) (*d.DirectCatalog, error)
}

type CheckoutSnapshot struct {
	CatalogRevision uint64
	ProductID       uint
	SKUID           uint
	Plan            string
	Product         string
	Country         string
	Currency        string
	ProductCode     string
	PaymentProfile  string
	SellCurrency    string
	CostPrice       money.Amount
	SellPrice       money.Amount
	MaxCostCents    int64
}

type CheckoutInput struct {
	OrderID   uint
	Snapshot  CheckoutSnapshot
	CreatedAt time.Time
}

type CheckoutRepository interface {
	CatalogForUpdate
	CreateCheckout(CheckoutInput) error
}

// DirectTransaction exposes Avanfinity direct recharge operations inside an order transaction.
type DirectTransaction interface {
	GetRechargeForUpdate(orderID uint) (*d.DirectRecharge, error)
	SaveRecharge(*d.DirectRecharge) error
	CreateAttempt(*d.DirectAttempt) error
	GetAttemptForUpdate(attemptID uint) (*d.DirectAttempt, error)
	SaveAttempt(*d.DirectAttempt) error
}

// CanManageUnsubmittedOrderInTx reports whether a paid Avanfinity order has never
// initiated an upstream submission attempt and can still be cancelled/refunded/updated manually.
func CanManageUnsubmittedOrderInTx(tx DirectTransaction, orderID uint) (*d.DirectRecharge, bool, error) {
	if tx == nil || orderID == 0 {
		return nil, false, nil
	}
	record, err := tx.GetRechargeForUpdate(orderID)
	if err != nil {
		return nil, false, err
	}
	if record == nil || record.OrderID != orderID || record.CompletedAt != nil {
		return record, false, nil
	}
	if record.Stage != d.DirectStageWaiting {
		return record, false, nil
	}
	if record.CurrentAttemptID == nil {
		return record, true, nil
	}
	attempt, err := tx.GetAttemptForUpdate(*record.CurrentAttemptID)
	if err != nil {
		return record, false, err
	}
	if attempt == nil || attempt.OrderID != orderID {
		return record, false, nil
	}
	if attempt.ActiveOrderID != nil || attempt.UpstreamOrderID != nil {
		return record, false, nil
	}
	return record, attempt.Status == d.DirectAttemptRejected, nil
}

// MarkUnsubmittedOrderCompleted marks an unsubmitted Avanfinity recharge completed
// when an admin manually transitions the shop order to completed.
func MarkUnsubmittedOrderCompleted(record *d.DirectRecharge, now time.Time) bool {
	if record == nil || record.CompletedAt != nil || record.Stage != d.DirectStageWaiting {
		return false
	}
	record.Stage = d.DirectStageCompleted
	record.ReasonCode = ""
	record.CompletedAt = &now
	record.UpdatedAt = now
	return true
}

// FXRateProvider supplies foreign-currency-to-CNY conversion rates.
type FXRateProvider interface {
	RatesToCNY(ctx context.Context) (rates map[string]float64, updatedAt time.Time, err error)
}

// DirectSettingStore persists encrypted production Avanfinity settings.
type DirectSettingStore interface {
	GetDirectSetting(ctx context.Context, profile string) (*d.DirectSetting, error)
	SaveDirectSetting(ctx context.Context, setting *d.DirectSetting) error
}

// DirectStore persists catalog snapshots, recharges, and attempts for production Avanfinity.
type DirectStore interface {
	DirectSettingStore
	GetCatalog(ctx context.Context, profile string) (*d.DirectCatalog, error)
	GetCatalogForUpdate(profile string) (*d.DirectCatalog, error)
	SaveCatalog(ctx context.Context, catalog *d.DirectCatalog) error
	CreateCheckout(CheckoutInput) error
	GetRecharge(ctx context.Context, orderID uint) (*d.DirectRecharge, error)
	GetAttempt(ctx context.Context, attemptID uint) (*d.DirectAttempt, error)
	GetAttemptByUpstreamID(ctx context.Context, upstreamOrderID string) (*d.DirectAttempt, error)
	DueKnownOrderPolls(ctx context.Context, now time.Time, limit int) ([]d.DirectAttempt, error)
	PendingCompletionEmails(ctx context.Context, now time.Time, limit int) ([]uint, error)
	ClearCompletionEmailPending(ctx context.Context, orderID uint) error
	DelayCompletionEmail(ctx context.Context, orderID uint, retryAt time.Time) error
	WithinDirectTx(ctx context.Context, fn func(DirectTransaction) error) error
	ListExpiredChecks(ctx context.Context, now time.Time, limit int) ([]d.DirectAttempt, error)
	ListExpiredSubmissions(ctx context.Context, now time.Time, limit int) ([]d.DirectAttempt, error)
}

// LivePlansData enriches d.Plans with plan labels for production catalog sync.
type LivePlanItem struct {
	Key        string
	Label      string
	Currency   string
	Enabled    bool
	ServiceFee string
	Expected   *int64
	Min        *int64
	Max        *int64
}

type LivePlansData struct {
	Version int64
	Plans   []LivePlanItem
	Regions []d.Region
}

type LiveCardProduct struct {
	Code                 string
	Name                 string
	OpenFee              string
	OpenQuoteVersion     string
	Rate                 string
	Min                  string
	Max                  string
	CanOpen              bool
	OpenAIBlocked        bool
	OpenAIDisabled       bool
	GoogleChatGPTBlocked bool
	Restricted           bool
}

type PreflightRequest struct {
	Session         string
	PaymentCountry  string
	PaymentCurrency string
}

type PreflightQuote struct {
	AmountMajor       string
	AmountMinor       int64
	Currency          string
	MinorUnitExponent int
}

type PreflightResult struct {
	Email              string
	CurrentPlan        string
	PreflightToken     string
	PreflightExpiresAt time.Time
	PaymentCountry     string
	PaymentCurrency    string
	Quotes             map[string]PreflightQuote
	QuoteEstimatesUSD  map[string]string
	QuoteErrors        map[string]string
	QuoteError         string
	FundingBufferUSD   string
	UpgradeCurrencies  map[string]string
	HasLoginChallenge  bool
}

type AutoCardInput struct {
	ProductCode                string
	InitAmount                 string
	ExpectedOpenFee            string
	ExpectedInitialRechargeFee string
	OpenQuoteVersion           string
	QuoteCountry               string
	QuoteCurrency              string
	QuotedAmountUSD            string
	ReuseExisting              bool
	OneCardPerAccount          bool
}

type CreateOrderRequest struct {
	IdempotencyKey             string
	Plan                       string
	Session                    string
	PreflightToken             string
	ClientRequestID            string
	PricingVersion             int64
	ExpectedCustomerServiceFee string
	AutoCard                   AutoCardInput
}

type DirectOrderSnapshot struct {
	ID                 string
	ClientRequestID    string
	Plan               string
	Status             string
	Revision           int64
	OperationStatus    string
	PaymentStatus      string
	TargetConfirmed    bool
	ProcessingActive   bool
	ProcessingStatus   string
	WillRenew          *bool
	NeedsRenewalCancel *bool
	ChargedUSDCents    *int64
	UpdatedAt          time.Time
}

// DirectGateway executes production Avanfinity API calls (read + preflight + create order).
type DirectGateway interface {
	Plans(ctx context.Context) (LivePlansData, error)
	Products(ctx context.Context) ([]LiveCardProduct, error)
	Quotes(ctx context.Context) ([]d.Reference, error)
	Balance(ctx context.Context) (d.Balance, error)
	Preflight(ctx context.Context, req PreflightRequest) (*PreflightResult, error)
	CreateOrder(ctx context.Context, req CreateOrderRequest) (*DirectOrderSnapshot, error)
	GetOrder(ctx context.Context, upstreamOrderID string) (*DirectOrderSnapshot, error)
}

type DirectGatewayFactory func(baseURL, appID, appSecret string) (DirectGateway, error)
