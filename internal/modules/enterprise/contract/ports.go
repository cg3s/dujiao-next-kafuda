package contract

import (
	"context"
	"time"

	"github.com/shopspring/decimal"

	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/mailbrand"
	"github.com/dujiao-next/internal/shared/money"
)

// EnterpriseListFilter filters admin enterprise listing.
type EnterpriseListFilter struct {
	Page     int
	PageSize int
	Search   string
	IsActive *bool
}

// VerificationListFilter filters admin privacy-safe verification records.
type VerificationListFilter struct {
	Page         int
	PageSize     int
	EnterpriseID uint
	UserID       uint
	Status       string
}

// GrantListFilter filters admin coupon grant logs.
type GrantListFilter struct {
	Page         int
	PageSize     int
	EnterpriseID uint
	RuleID       uint
	UserID       uint
	GrantMonth   string
}

// EnterpriseStats holds aggregate-only metrics for an enterprise (zero cross-user PII).
type EnterpriseStats struct {
	EnterpriseID         uint  `json:"enterprise_id"`
	DomainCount          int64 `json:"domain_count"`
	VerifiedMemberCount  int64 `json:"verified_member_count"`
	PriceRuleCount       int64 `json:"price_rule_count"`
	CouponRuleCount      int64 `json:"coupon_rule_count"`
	CurrentMonthGrants   int64 `json:"current_month_grants"`
	CurrentMonthRedeemed int64 `json:"current_month_redeemed"`
}

// OverviewStats holds top-level admin KPIs.
type OverviewStats struct {
	ActiveEnterpriseCount int64 `json:"active_enterprise_count"`
	ActiveDomainCount     int64 `json:"active_domain_count"`
	CurrentMonthGrants    int64 `json:"current_month_grants"`
	PendingDomainRequests int64 `json:"pending_domain_requests"`
}

// PriceRule represents an active fixed price or percentage discount for an enterprise product/SKU.
type PriceRule struct {
	ProductID uint
	SKUID     uint
	Fixed     decimal.Decimal
	Rate      decimal.Decimal
	StartsAt  *time.Time
	EndsAt    *time.Time
}

// IsFixed returns true when the rule uses an explicit fixed price rather than a percentage discount.
func (r PriceRule) IsFixed() bool {
	return r.Fixed.GreaterThan(decimal.Zero)
}

// Price resolves the enterprise unit price against the provided base price.
func (r PriceRule) Price(base decimal.Decimal) (decimal.Decimal, bool) {
	if base.LessThanOrEqual(decimal.Zero) {
		return base, false
	}
	if r.IsFixed() {
		fixed := r.Fixed.Round(2)
		if fixed.GreaterThan(decimal.Zero) && fixed.LessThan(base) {
			return fixed, true
		}
		return base, false
	}
	if r.Rate.GreaterThan(decimal.Zero) && r.Rate.LessThan(decimal.NewFromInt(100)) {
		discounted := base.Mul(r.Rate).Div(decimal.NewFromInt(100)).Round(2)
		if discounted.GreaterThan(decimal.Zero) && discounted.LessThan(base) {
			return discounted, true
		}
	}
	return base, false
}

// PricingBook is an immutable snapshot of a verified user's enterprise pricing context,
// preloaded BEFORE opening any order write transaction (SQLite MaxOpenConns=1 safe).
type PricingBook struct {
	EnterpriseID   uint
	EnterpriseName jsonmap.JSON
	BadgeText      jsonmap.JSON
	DiscountRate   decimal.Decimal
	PriceStackMode string
	Rules          map[uint]map[uint]PriceRule // productID -> skuID (0=all SKUs) -> rule
}

// Active reports whether the user has an active verified enterprise context.
func (b *PricingBook) Active() bool {
	return b != nil && b.EnterpriseID > 0
}

// Resolve calculates the enterprise unit price for a given product/SKU against both the raw SKU basePrice
// and the current unitPrice after promotion/wholesale/member discounts.
// Returns (resolvedUnitPrice, hit, replacedPriorDiscounts).
//   - When replacedPriorDiscounts is true (best_of mode), the enterprise price replaces prior product-level discounts
//     (promotion/wholesale/member), and the enterprise discount equals (basePrice - resolvedUnitPrice) * qty.
//   - When replacedPriorDiscounts is false (stack_after_promo mode), the enterprise discount stacks on top of
//     currentUnitPrice, and the enterprise discount equals (currentUnitPrice - resolvedUnitPrice) * qty.
func (b *PricingBook) Resolve(productID, skuID uint, basePrice, currentUnitPrice decimal.Decimal) (decimal.Decimal, bool, bool) {
	if !b.Active() || basePrice.LessThanOrEqual(decimal.Zero) || currentUnitPrice.LessThanOrEqual(decimal.Zero) {
		return currentUnitPrice, false, false
	}
	basePrice = basePrice.Round(2)
	currentUnitPrice = currentUnitPrice.Round(2)

	// Determine effective rule: SKU override > Product override > Global enterprise discount rate.
	var rule PriceRule
	hasRule := false
	if skuMap, ok := b.Rules[productID]; ok {
		if skuID > 0 {
			if r, ok := skuMap[skuID]; ok {
				rule, hasRule = r, true
			}
		}
		if !hasRule {
			if r, ok := skuMap[0]; ok {
				rule, hasRule = r, true
			}
		}
	}
	if !hasRule && b.DiscountRate.GreaterThan(decimal.Zero) && b.DiscountRate.LessThan(decimal.NewFromInt(100)) {
		rule = PriceRule{Rate: b.DiscountRate}
		hasRule = true
	}
	if !hasRule {
		return currentUnitPrice, false, false
	}

	// Fixed enterprise special price always competes directly against currentUnitPrice without stacking.
	if rule.IsFixed() {
		candidate, ok := rule.Price(basePrice)
		if ok && candidate.LessThan(currentUnitPrice) {
			return candidate, true, true
		}
		return currentUnitPrice, false, false
	}

	// Percentage rule respects enterprise price_stack_mode.
	if b.PriceStackMode == enterprisedomain.PriceStackModeStackAfterPromo {
		candidate, ok := rule.Price(currentUnitPrice)
		if ok && candidate.LessThan(currentUnitPrice) {
			return candidate, true, false
		}
		return currentUnitPrice, false, false
	}

	// Default best_of: compute enterprise price against basePrice and adopt only if strictly cheaper than currentUnitPrice.
	candidate, ok := rule.Price(basePrice)
	if ok && candidate.LessThan(currentUnitPrice) {
		return candidate, true, true
	}
	return currentUnitPrice, false, false
}

// PricingResolver is the cross-module read-only contract consumed by order pricing.
type PricingResolver interface {
	LoadUserEnterpriseBook(userID uint) (*PricingBook, error)
}

// VerifyCodeRecord is a module-neutral DTO for email OTP verification codes.
type VerifyCodeRecord struct {
	ID           uint
	Email        string
	UserID       *uint
	Purpose      string
	Code         string
	ExpiresAt    time.Time
	VerifiedAt   *time.Time
	AttemptCount int
	SentAt       time.Time
}

// VerifyCodePort abstracts email_verify_codes persistence.
type VerifyCodePort interface {
	Create(rec *VerifyCodeRecord) error
	GetLatest(email, purpose string) (*VerifyCodeRecord, error)
	CountRecentByUser(userID uint, purpose string, since time.Time) (int64, error)
	ReserveAttempt(id uint, maxAttempts int) (bool, error)
	MarkVerified(id uint, verifiedAt time.Time) (bool, error)
	Delete(id uint) error
}

// EmailSender sends corporate verification OTP emails.
type EmailSender interface {
	SendVerifyCode(toEmail, code, purpose, locale string, brand mailbrand.Brand) error
}

// EmailBrandResolver resolves site mail brand from request context.
type EmailBrandResolver interface {
	ResolveEmailBrand(ctx context.Context) (mailbrand.Brand, error)
}

// MintCouponInput describes a personal single-use coupon created for an enterprise member.
type MintCouponInput struct {
	Code                   string
	OwnerUserID            uint
	SourceType             string
	SourceEnterpriseID     uint
	Type                   string
	Value                  money.Amount
	MinAmount              money.Amount
	MaxDiscount            money.Amount
	DisabledWholesalePrice bool
	PerItemDiscount        bool
	ScopeType              string
	ScopeRefIDs            string
	ScopeSKUIDs            string
	StartsAt               time.Time
	EndsAt                 time.Time
}

// UserPersonalCoupon represents a user-owned coupon returned by /api/v1/coupons/mine.
type UserPersonalCoupon struct {
	ID                     uint         `json:"id"`
	Code                   string       `json:"code"`
	Type                   string       `json:"type"`
	Value                  money.Amount `json:"value"`
	MinAmount              money.Amount `json:"min_amount"`
	MaxDiscount            money.Amount `json:"max_discount"`
	DisabledWholesalePrice bool         `json:"disabled_wholesale_price"`
	PerItemDiscount        bool         `json:"per_item_discount"`
	ScopeType              string       `json:"scope_type"`
	ScopeRefIDs            string       `json:"scope_ref_ids"`
	ScopeSKUIDs            string       `json:"scope_sku_ids"`
	SourceType             string       `json:"source_type"`
	SourceRef              string       `json:"source_ref,omitempty"`
	SourceEnterpriseID     uint         `json:"source_enterprise_id"`
	EnterpriseName         jsonmap.JSON `json:"enterprise_name,omitempty"`
	RuleName               jsonmap.JSON `json:"rule_name,omitempty"`
	StartsAt               *time.Time   `json:"starts_at,omitempty"`
	EndsAt                 *time.Time   `json:"ends_at,omitempty"`
	UsedCount              int          `json:"used_count"`
	UsageLimit             int          `json:"usage_limit"`
	IsActive               bool         `json:"is_active"`
	Status                 string       `json:"status"` // available / used / expired
	CreatedAt              time.Time    `json:"created_at"`
}

// CouponPort abstracts personal coupon creation and user coupon listing.
type CouponPort interface {
	MintPersonalCoupon(input MintCouponInput) (uint, error)
	ListPersonalCoupons(userID uint, status, sourceType string, page, pageSize int) ([]UserPersonalCoupon, int64, error)
	CountRedeemedByCouponIDs(couponIDs []uint) (int64, error)
}

// ProductSummary provides display metadata for enterprise exclusive product prices.
type ProductSummary struct {
	ProductID   uint
	Slug        string
	TitleJSON   jsonmap.JSON
	PriceAmount money.Amount
	IsActive    bool
	SKUID       uint
	SKUCode     string
	SKUSpecJSON jsonmap.JSON
	SKUPrice    money.Amount
}

// ProductLookup checks product existence and fetches display metadata.
type ProductLookup interface {
	Exists(productID uint) (bool, error)
	LookupSummaries(pairs [][2]uint) (map[[2]uint]ProductSummary, error)
}

// UserLocaleLookup fetches a user's preferred locale and existence.
type UserLocaleLookup interface {
	GetUserLocale(userID uint) (string, bool, error)
}

// SettingPort reads and writes enterprise_auth JSON settings.
type SettingPort interface {
	GetEnterpriseSettings() (enterprisedomain.Settings, error)
	SaveEnterpriseSettings(s enterprisedomain.Settings) error
}

// Store defines all persistence operations owned by the enterprise module.
type Store interface {
	// Enterprises
	CreateEnterprise(e *enterprisedomain.Enterprise) error
	UpdateEnterprise(e *enterprisedomain.Enterprise) error
	DeleteEnterprise(id uint) error
	GetEnterpriseByID(id uint) (*enterprisedomain.Enterprise, error)
	ListEnterprisesByIDs(ids []uint) (map[uint]enterprisedomain.Enterprise, error)
	GetEnterpriseBySlug(slug string) (*enterprisedomain.Enterprise, error)
	ListEnterprises(filter EnterpriseListFilter) ([]enterprisedomain.Enterprise, int64, error)
	GetEnterpriseStats(enterpriseIDs []uint, grantMonth string) (map[uint]EnterpriseStats, error)
	GetOverviewStats(grantMonth string) (OverviewStats, error)

	// Domains
	ListDomainsByEnterprise(enterpriseID uint) ([]enterprisedomain.EnterpriseDomain, error)
	ListDomainsByEnterpriseIDs(enterpriseIDs []uint) (map[uint][]enterprisedomain.EnterpriseDomain, error)
	GetDomainByID(id uint) (*enterprisedomain.EnterpriseDomain, error)
	GetDomainByName(domain string) (*enterprisedomain.EnterpriseDomain, error)
	CreateDomain(d *enterprisedomain.EnterpriseDomain) error
	UpdateDomain(d *enterprisedomain.EnterpriseDomain) error
	DeleteDomain(id uint) error
	FindMatchingActiveDomain(emailDomain string) (*enterprisedomain.EnterpriseDomain, *enterprisedomain.Enterprise, error)

	// Unlisted Domain Requests (anonymous aggregate only)
	IncrementDomainRequest(domain string, now time.Time) error
	ListDomainRequests(page, pageSize int) ([]enterprisedomain.EnterpriseDomainRequest, int64, error)
	DeleteDomainRequest(domain string) error

	// Enterprise Product Prices
	ListPricesByEnterprise(enterpriseID uint) ([]enterprisedomain.EnterpriseProductPrice, error)
	ListActivePricesByEnterprise(enterpriseID uint, now time.Time) ([]enterprisedomain.EnterpriseProductPrice, error)
	UpsertPrices(enterpriseID uint, prices []enterprisedomain.EnterpriseProductPrice) error
	DeletePrice(enterpriseID, id uint) error

	// Enterprise Coupon Rules & Grants
	ListCouponRulesByEnterprise(enterpriseID uint) ([]enterprisedomain.EnterpriseCouponRule, error)
	ListActiveCouponRulesDue(grantDay int) ([]enterprisedomain.EnterpriseCouponRule, error)
	GetCouponRuleByID(id uint) (*enterprisedomain.EnterpriseCouponRule, error)
	CreateCouponRule(rule *enterprisedomain.EnterpriseCouponRule) error
	UpdateCouponRule(rule *enterprisedomain.EnterpriseCouponRule) error
	DeleteCouponRule(enterpriseID, id uint) error
	HasGrantForMonth(ruleID uint, grantMonth, canonicalEmailHash string, userID uint, seq int) (bool, error)
	CreateGrant(grant *enterprisedomain.EnterpriseCouponGrant) error
	ListGrants(filter GrantListFilter) ([]enterprisedomain.EnterpriseCouponGrant, int64, error)
	ListGrantCouponIDsByEnterpriseMonth(enterpriseID uint, grantMonth string) ([]uint, error)
	LookupRuleNamesByCouponIDs(couponIDs []uint) (map[uint]jsonmap.JSON, error)

	// User Verifications
	GetVerificationByUserID(userID uint) (*enterprisedomain.UserEnterpriseVerification, error)
	ListVerificationsByUserIDs(userIDs []uint) ([]enterprisedomain.UserEnterpriseVerification, error)
	GetVerificationByID(id uint) (*enterprisedomain.UserEnterpriseVerification, error)
	GetActiveVerificationByEmailHash(emailHash string) (*enterprisedomain.UserEnterpriseVerification, error)
	SaveVerification(v *enterprisedomain.UserEnterpriseVerification) error
	ListVerifications(filter VerificationListFilter) ([]enterprisedomain.UserEnterpriseVerification, int64, error)
	ListVerifiedUsersByEnterprise(enterpriseID uint, afterID uint, limit int) ([]enterprisedomain.UserEnterpriseVerification, error)
	ListExpiredVerifications(now time.Time, limit int) ([]enterprisedomain.UserEnterpriseVerification, error)
}
