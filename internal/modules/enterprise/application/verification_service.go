package application

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/crypto"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/mailbrand"
	"github.com/dujiao-next/internal/shared/money"
)

// VerificationService handles privacy-isolated corporate email OTP verification and lifecycle.
type VerificationService struct {
	store         enterprisecontract.Store
	settings      enterprisecontract.SettingPort
	verifyCodes   enterprisecontract.VerifyCodePort
	emailSender   enterprisecontract.EmailSender
	brandResolver enterprisecontract.EmailBrandResolver
	userLocale    enterprisecontract.UserLocaleLookup
	prices        *PriceService
	couponGrants  *CouponGrantService
	encryptKey    []byte
}

// NewVerificationService creates a new VerificationService.
func NewVerificationService(
	store enterprisecontract.Store,
	settings enterprisecontract.SettingPort,
	verifyCodes enterprisecontract.VerifyCodePort,
	emailSender enterprisecontract.EmailSender,
	brandResolver enterprisecontract.EmailBrandResolver,
	userLocale enterprisecontract.UserLocaleLookup,
	prices *PriceService,
	couponGrants *CouponGrantService,
	encryptKey []byte,
) *VerificationService {
	return &VerificationService{
		store:         store,
		settings:      settings,
		verifyCodes:   verifyCodes,
		emailSender:   emailSender,
		brandResolver: brandResolver,
		userLocale:    userLocale,
		prices:        prices,
		couponGrants:  couponGrants,
		encryptKey:    encryptKey,
	}
}

// SendCodeResult returns non-sensitive OTP send metadata (never leaks enterprise catalog before OTP verification).
type SendCodeResult struct {
	WorkEmailMasked string `json:"work_email_masked"`
	ExpireSeconds   int    `json:"expire_seconds"`
	CooldownSeconds int    `json:"cooldown_seconds"`
}

// MyEnterpriseProfile is the authenticated user's own verified enterprise summary.
type MyEnterpriseProfile struct {
	ID                   uint         `json:"id"`
	Slug                 string       `json:"slug"`
	Name                 jsonmap.JSON `json:"name"`
	BadgeText            jsonmap.JSON `json:"badge_text"`
	LogoURL              string       `json:"logo_url"`
	Description          jsonmap.JSON `json:"description"`
	DiscountRate         money.Amount `json:"discount_rate"`
	PriceStackMode       string       `json:"price_stack_mode"`
	ReverifyIntervalDays int          `json:"reverify_interval_days"`
	UnbindCooldownDays   int          `json:"unbind_cooldown_days"`
}

// MyEnterpriseStatus describes strictly the authenticated user's own verification state and active benefits.
// It NEVER exposes any other user's information, member lists, or peer data.
type MyEnterpriseStatus struct {
	FeatureEnabled      bool                 `json:"feature_enabled"`
	ShowStorefrontGuide bool                 `json:"show_storefront_guide"`
	Status              string               `json:"status"` // unverified / verified / expired / unbound / revoked
	Verified            bool                 `json:"verified"`
	WorkEmailMasked     string               `json:"work_email_masked,omitempty"`
	MatchedDomain       string               `json:"matched_domain,omitempty"`
	VerifiedAt          *time.Time           `json:"verified_at,omitempty"`
	ExpiresAt           *time.Time           `json:"expires_at,omitempty"`
	LastUnboundAt       *time.Time           `json:"last_unbound_at,omitempty"`
	CooldownUntil       *time.Time           `json:"cooldown_until,omitempty"`
	RevokeReason        string               `json:"revoke_reason,omitempty"`
	Enterprise          *MyEnterpriseProfile `json:"enterprise,omitempty"`
	ExclusivePrices     []EnrichedPriceView  `json:"exclusive_prices"`
	MonthlyCouponRules  []MonthlyRulePreview `json:"monthly_coupon_rules"`
}

// MonthlyRulePreview exposes a verified user's own enterprise monthly coupon entitlement summary.
type MonthlyRulePreview struct {
	ID              uint         `json:"id"`
	Name            jsonmap.JSON `json:"name"`
	Type            string       `json:"type"`
	Value           money.Amount `json:"value"`
	MinAmount       money.Amount `json:"min_amount"`
	MaxDiscount     money.Amount `json:"max_discount"`
	ScopeType       string       `json:"scope_type"`
	MonthlyQuantity int          `json:"monthly_quantity"`
	GrantDay        int          `json:"grant_day"`
	ValidityMode    string       `json:"validity_mode"`
	ValidityDays    int          `json:"validity_days"`
}

// AdminVerificationView is the privacy-safe admin audit row (masked email only, no plaintext corporate email).
type AdminVerificationView struct {
	enterprisedomain.UserEnterpriseVerification
	EnterpriseName jsonmap.JSON `json:"enterprise_name,omitempty"`
}

// AdminUserEnterpriseSummary is the compact privacy-safe badge attached to admin user list rows.
type AdminUserEnterpriseSummary struct {
	EnterpriseID    uint         `json:"enterprise_id"`
	EnterpriseSlug  string       `json:"enterprise_slug"`
	EnterpriseName  jsonmap.JSON `json:"enterprise_name,omitempty"`
	BadgeText       jsonmap.JSON `json:"badge_text,omitempty"`
	LogoURL         string       `json:"logo_url,omitempty"`
	Status          string       `json:"status"` // verified / expired / unbound / revoked
	WorkEmailMasked string       `json:"work_email_masked,omitempty"`
	MatchedDomain   string       `json:"matched_domain,omitempty"`
	VerifiedAt      *time.Time   `json:"verified_at,omitempty"`
	ExpiresAt       *time.Time   `json:"expires_at,omitempty"`
}

func (s *VerificationService) loadSettings() enterprisedomain.Settings {
	defaults := enterprisedomain.DefaultSettings()
	if s.settings == nil {
		return defaults
	}
	loaded, err := s.settings.GetEnterpriseSettings()
	if err != nil {
		return defaults
	}
	return normalizeSettings(loaded)
}

func generateSixDigitOTP() (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1000000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

func (s *VerificationService) resolveCooldownUntil(v *enterprisedomain.UserEnterpriseVerification, settings enterprisedomain.Settings) *time.Time {
	if v == nil || v.Status != enterprisedomain.VerificationStatusUnbound || v.LastUnboundAt == nil {
		return nil
	}
	cooldownDays := settings.DefaultUnbindCooldownDays
	if v.EnterpriseID > 0 {
		if ent, err := s.store.GetEnterpriseByID(v.EnterpriseID); err == nil && ent != nil {
			cooldownDays = ent.UnbindCooldownDays
		}
	}
	if cooldownDays <= 0 {
		return nil
	}
	until := v.LastUnboundAt.AddDate(0, 0, cooldownDays)
	return &until
}

// SendVerifyCode validates a corporate work email, checks domain eligibility and rate limits,
// generates a 6-digit OTP, and dispatches it via SMTP outside any DB transaction.
func (s *VerificationService) SendVerifyCode(ctx context.Context, userID uint, rawWorkEmail, reqLocale string) (*SendCodeResult, error) {
	if userID == 0 {
		return nil, enterprisecontract.ErrWorkEmailInvalid
	}
	settings := s.loadSettings()
	if !settings.Enabled {
		return nil, enterprisecontract.ErrFeatureDisabled
	}

	normalizedEmail, domain, ok := enterprisedomain.NormalizeWorkEmail(rawWorkEmail)
	if !ok {
		return nil, enterprisecontract.ErrWorkEmailInvalid
	}
	if enterprisedomain.IsPublicEmailDomain(domain, settings.ExtraBlockedDomains) {
		return nil, enterprisecontract.ErrDomainPublicBlocked
	}

	now := time.Now()
	canonical := enterprisedomain.CanonicalWorkEmail(normalizedEmail)
	emailHash := enterprisedomain.HashWorkEmail(canonical)

	existing, err := s.store.GetVerificationByUserID(userID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		if existing.Status == enterprisedomain.VerificationStatusVerified {
			isExpired := existing.ExpiresAt != nil && !existing.ExpiresAt.After(now)
			// Allow seamless re-verification of the same corporate email within 14 days of expiry.
			canRenewSameEmail := existing.ExpiresAt != nil &&
				existing.ExpiresAt.Sub(now) <= 14*24*time.Hour &&
				existing.CanonicalWorkEmailHash == emailHash
			if !isExpired && !canRenewSameEmail {
				return nil, enterprisecontract.ErrAlreadyVerified
			}
		}
		if until := s.resolveCooldownUntil(existing, settings); until != nil && now.Before(*until) {
			return nil, enterprisecontract.ErrUnbindCooldownActive
		}
	}

	dom, ent, err := s.store.FindMatchingActiveDomain(domain)
	if err != nil {
		return nil, err
	}
	if dom == nil || ent == nil || !ent.IsActive {
		if settings.TrackUnlistedDomains {
			// Privacy guarantee: only record anonymous domain counter (NO user_id, NO email local-part).
			_ = s.store.IncrementDomainRequest(domain, now)
		}
		return nil, enterprisecontract.ErrDomainNotSupported
	}

	bound, err := s.store.GetActiveVerificationByEmailHash(emailHash)
	if err != nil {
		return nil, err
	}
	if bound != nil && bound.UserID != userID {
		return nil, enterprisecontract.ErrWorkEmailAlreadyBound
	}

	if s.verifyCodes == nil || s.emailSender == nil {
		return nil, enterprisecontract.ErrFeatureDisabled
	}

	latest, err := s.verifyCodes.GetLatest(normalizedEmail, constants.VerifyPurposeEnterpriseBind)
	if err != nil {
		return nil, err
	}
	if latest != nil && now.Sub(latest.SentAt) < time.Duration(settings.SendIntervalSeconds)*time.Second {
		return nil, enterprisecontract.ErrVerifyCodeTooFrequent
	}

	hourlyCount, err := s.verifyCodes.CountRecentByUser(userID, constants.VerifyPurposeEnterpriseBind, now.Add(-time.Hour))
	if err != nil {
		return nil, err
	}
	if hourlyCount >= int64(settings.HourlySendLimit) {
		return nil, enterprisecontract.ErrVerifyCodeRateLimited
	}

	code, err := generateSixDigitOTP()
	if err != nil {
		return nil, err
	}
	uid := userID
	rec := &enterprisecontract.VerifyCodeRecord{
		Email:     normalizedEmail,
		UserID:    &uid,
		Purpose:   constants.VerifyPurposeEnterpriseBind,
		Code:      code,
		ExpiresAt: now.Add(time.Duration(settings.CodeExpireMinutes) * time.Minute),
		SentAt:    now,
	}
	if err := s.verifyCodes.Create(rec); err != nil {
		return nil, err
	}

	locale := strings.TrimSpace(reqLocale)
	if locale == "" && s.userLocale != nil {
		if userLoc, exists, locErr := s.userLocale.GetUserLocale(userID); locErr == nil && exists && userLoc != "" {
			locale = userLoc
		}
	}
	if locale == "" {
		locale = constants.LocaleZhCN
	}

	var brand mailbrand.Brand
	if s.brandResolver != nil {
		if resolved, bErr := s.brandResolver.ResolveEmailBrand(ctx); bErr == nil {
			brand = resolved
		}
	}

	// Send SMTP strictly outside any DB transaction.
	if err := s.emailSender.SendVerifyCode(normalizedEmail, code, constants.VerifyPurposeEnterpriseBind, locale, brand); err != nil {
		_ = s.verifyCodes.Delete(rec.ID)
		return nil, err
	}

	return &SendCodeResult{
		WorkEmailMasked: enterprisedomain.MaskWorkEmail(normalizedEmail),
		ExpireSeconds:   settings.CodeExpireMinutes * 60,
		CooldownSeconds: settings.SendIntervalSeconds,
	}, nil
}

// ConfirmVerification verifies the 6-digit OTP and automatically approves the user's enterprise membership.
func (s *VerificationService) ConfirmVerification(_ context.Context, userID uint, rawWorkEmail, rawCode string) (*MyEnterpriseStatus, error) {
	if userID == 0 {
		return nil, enterprisecontract.ErrWorkEmailInvalid
	}
	settings := s.loadSettings()
	if !settings.Enabled {
		return nil, enterprisecontract.ErrFeatureDisabled
	}

	normalizedEmail, domain, ok := enterprisedomain.NormalizeWorkEmail(rawWorkEmail)
	if !ok {
		return nil, enterprisecontract.ErrWorkEmailInvalid
	}
	if enterprisedomain.IsPublicEmailDomain(domain, settings.ExtraBlockedDomains) {
		return nil, enterprisecontract.ErrDomainPublicBlocked
	}
	code := strings.TrimSpace(rawCode)
	if len(code) != 6 {
		return nil, enterprisecontract.ErrVerifyCodeInvalid
	}
	if s.verifyCodes == nil {
		return nil, enterprisecontract.ErrFeatureDisabled
	}

	now := time.Now()
	latest, err := s.verifyCodes.GetLatest(normalizedEmail, constants.VerifyPurposeEnterpriseBind)
	if err != nil {
		return nil, err
	}
	if latest == nil || latest.VerifiedAt != nil {
		return nil, enterprisecontract.ErrVerifyCodeInvalid
	}
	if latest.UserID == nil || *latest.UserID != userID {
		return nil, enterprisecontract.ErrVerifyCodeInvalid
	}
	if now.After(latest.ExpiresAt) {
		return nil, enterprisecontract.ErrVerifyCodeExpired
	}

	reserved, err := s.verifyCodes.ReserveAttempt(latest.ID, settings.MaxVerifyAttempts)
	if err != nil {
		return nil, err
	}
	if !reserved {
		return nil, enterprisecontract.ErrVerifyCodeAttemptsLimit
	}
	if subtle.ConstantTimeCompare([]byte(latest.Code), []byte(code)) != 1 {
		return nil, enterprisecontract.ErrVerifyCodeInvalid
	}

	canonical := enterprisedomain.CanonicalWorkEmail(normalizedEmail)
	emailHash := enterprisedomain.HashWorkEmail(canonical)

	existing, err := s.store.GetVerificationByUserID(userID)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		if existing.Status == enterprisedomain.VerificationStatusVerified {
			isExpired := existing.ExpiresAt != nil && !existing.ExpiresAt.After(now)
			canRenewSameEmail := existing.ExpiresAt != nil &&
				existing.ExpiresAt.Sub(now) <= 14*24*time.Hour &&
				existing.CanonicalWorkEmailHash == emailHash
			if !isExpired && !canRenewSameEmail {
				return nil, enterprisecontract.ErrAlreadyVerified
			}
		}
		if until := s.resolveCooldownUntil(existing, settings); until != nil && now.Before(*until) {
			return nil, enterprisecontract.ErrUnbindCooldownActive
		}
	}

	dom, ent, err := s.store.FindMatchingActiveDomain(domain)
	if err != nil {
		return nil, err
	}
	if dom == nil || ent == nil || !ent.IsActive {
		return nil, enterprisecontract.ErrDomainNotSupported
	}

	bound, err := s.store.GetActiveVerificationByEmailHash(emailHash)
	if err != nil {
		return nil, err
	}
	if bound != nil && bound.UserID != userID {
		return nil, enterprisecontract.ErrWorkEmailAlreadyBound
	}

	marked, err := s.verifyCodes.MarkVerified(latest.ID, now)
	if err != nil {
		return nil, err
	}
	if !marked {
		return nil, enterprisecontract.ErrVerifyCodeInvalid
	}

	if err := s.persistApprovedVerification(userID, normalizedEmail, emailHash, dom, ent, existing, now); err != nil {
		return nil, err
	}

	return s.GetMyStatus(userID)
}

func (s *VerificationService) persistApprovedVerification(
	userID uint,
	normalizedEmail string,
	emailHash string,
	dom *enterprisedomain.EnterpriseDomain,
	ent *enterprisedomain.Enterprise,
	existing *enterprisedomain.UserEnterpriseVerification,
	now time.Time,
) error {
	encryptedEmail := ""
	if len(s.encryptKey) > 0 {
		enc, encErr := crypto.Encrypt(s.encryptKey, normalizedEmail)
		if encErr != nil {
			return encErr
		}
		encryptedEmail = enc
	}

	var expiresAt *time.Time
	if ent.ReverifyIntervalDays > 0 {
		exp := now.AddDate(0, 0, ent.ReverifyIntervalDays)
		expiresAt = &exp
	}

	activeHash := emailHash
	record := existing
	if record == nil {
		record = &enterprisedomain.UserEnterpriseVerification{UserID: userID}
	}
	record.EnterpriseID = ent.ID
	record.DomainID = dom.ID
	record.MatchedDomain = dom.Domain
	record.WorkEmailMasked = enterprisedomain.MaskWorkEmail(normalizedEmail)
	record.WorkEmailEncrypted = encryptedEmail
	record.CanonicalWorkEmailHash = emailHash
	record.ActiveEmailHash = &activeHash
	record.Status = enterprisedomain.VerificationStatusVerified
	record.VerifiedAt = &now
	record.ExpiresAt = expiresAt
	record.RemindedAt = nil
	record.RevokeReason = ""

	if err := s.store.SaveVerification(record); err != nil {
		return err
	}

	// Best-effort idempotent grant of eligible monthly coupons on first verification.
	if s.couponGrants != nil {
		_, _ = s.couponGrants.GrantForUserCurrentMonth(record, ent, now)
	}
	return nil
}

// TryAutoVerifyByVerifiedEmail automatically approves a user's enterprise membership when they
// register or bind/change their account email via an OTP-verified corporate email address.
// Callers MUST ONLY invoke this after real email-ownership OTP verification has succeeded,
// and strictly outside any DB write transaction (SQLite MaxOpenConns=1 safety).
func (s *VerificationService) TryAutoVerifyByVerifiedEmail(userID uint, rawVerifiedEmail string) (bool, error) {
	if userID == 0 {
		return false, nil
	}
	settings := s.loadSettings()
	if !settings.Enabled || !settings.AutoVerifyOnRegister {
		return false, nil
	}

	normalizedEmail, domain, ok := enterprisedomain.NormalizeWorkEmail(rawVerifiedEmail)
	if !ok {
		return false, nil
	}
	if enterprisedomain.IsPublicEmailDomain(domain, settings.ExtraBlockedDomains) {
		return false, nil
	}

	dom, ent, err := s.store.FindMatchingActiveDomain(domain)
	if err != nil {
		return false, err
	}
	if dom == nil || ent == nil || !ent.IsActive || !ent.AutoApprove {
		return false, nil
	}

	now := time.Now()
	existing, err := s.store.GetVerificationByUserID(userID)
	if err != nil {
		return false, err
	}
	if existing != nil {
		// Never silently overwrite an active enterprise membership or bypass an admin revocation.
		if existing.Status == enterprisedomain.VerificationStatusVerified {
			if existing.ExpiresAt == nil || existing.ExpiresAt.After(now) {
				return false, nil
			}
		}
		if existing.Status == enterprisedomain.VerificationStatusRevoked {
			return false, nil
		}
		if until := s.resolveCooldownUntil(existing, settings); until != nil && now.Before(*until) {
			return false, nil
		}
	}

	canonical := enterprisedomain.CanonicalWorkEmail(normalizedEmail)
	emailHash := enterprisedomain.HashWorkEmail(canonical)

	bound, err := s.store.GetActiveVerificationByEmailHash(emailHash)
	if err != nil {
		return false, err
	}
	if bound != nil && bound.UserID != userID {
		return false, nil
	}

	if err := s.persistApprovedVerification(userID, normalizedEmail, emailHash, dom, ent, existing, now); err != nil {
		return false, err
	}
	return true, nil
}

// GetMyStatus returns strictly the authenticated user's own enterprise status, exclusive prices,
// and monthly coupon rules — NEVER exposing any peer or colleague information.
func (s *VerificationService) GetMyStatus(userID uint) (*MyEnterpriseStatus, error) {
	settings := s.loadSettings()
	status := &MyEnterpriseStatus{
		FeatureEnabled:      settings.Enabled,
		ShowStorefrontGuide: settings.ShowStorefrontGuide,
		Status:              "unverified",
		Verified:            false,
		ExclusivePrices:     []EnrichedPriceView{},
		MonthlyCouponRules:  []MonthlyRulePreview{},
	}
	if userID == 0 {
		return status, nil
	}
	v, err := s.store.GetVerificationByUserID(userID)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return status, nil
	}

	now := time.Now()
	effectiveStatus := v.Status
	if effectiveStatus == enterprisedomain.VerificationStatusVerified && v.ExpiresAt != nil && !v.ExpiresAt.After(now) {
		effectiveStatus = enterprisedomain.VerificationStatusExpired
	}

	status.Status = effectiveStatus
	status.WorkEmailMasked = v.WorkEmailMasked
	status.MatchedDomain = v.MatchedDomain
	status.VerifiedAt = v.VerifiedAt
	status.ExpiresAt = v.ExpiresAt
	status.LastUnboundAt = v.LastUnboundAt
	status.RevokeReason = v.RevokeReason
	if until := s.resolveCooldownUntil(v, settings); until != nil && now.Before(*until) {
		status.CooldownUntil = until
	}

	if !settings.Enabled || effectiveStatus != enterprisedomain.VerificationStatusVerified {
		return status, nil
	}

	ent, err := s.store.GetEnterpriseByID(v.EnterpriseID)
	if err != nil {
		return nil, err
	}
	if ent == nil || !ent.IsActive {
		return status, nil
	}

	status.Verified = true
	status.Enterprise = &MyEnterpriseProfile{
		ID:                   ent.ID,
		Slug:                 ent.Slug,
		Name:                 ent.NameJSON,
		BadgeText:            ent.BadgeTextJSON,
		LogoURL:              ent.LogoURL,
		Description:          ent.DescriptionJSON,
		DiscountRate:         ent.DiscountRate,
		PriceStackMode:       ent.PriceStackMode,
		ReverifyIntervalDays: ent.ReverifyIntervalDays,
		UnbindCooldownDays:   ent.UnbindCooldownDays,
	}

	if s.prices != nil {
		if activePrices, pErr := s.prices.ListActiveEnterprisePrices(ent.ID, now); pErr == nil && activePrices != nil {
			status.ExclusivePrices = activePrices
		}
	}
	if rules, rErr := s.store.ListCouponRulesByEnterprise(ent.ID); rErr == nil {
		for _, r := range rules {
			if !r.IsActive {
				continue
			}
			status.MonthlyCouponRules = append(status.MonthlyCouponRules, MonthlyRulePreview{
				ID:              r.ID,
				Name:            r.NameJSON,
				Type:            r.Type,
				Value:           r.Value,
				MinAmount:       r.MinAmount,
				MaxDiscount:     r.MaxDiscount,
				ScopeType:       r.ScopeType,
				MonthlyQuantity: r.MonthlyQuantity,
				GrantDay:        r.GrantDay,
				ValidityMode:    r.ValidityMode,
				ValidityDays:    r.ValidityDays,
			})
		}
	}

	return status, nil
}

// Unbind releases the user's current enterprise binding and starts the unbind cooldown window.
func (s *VerificationService) Unbind(userID uint) (*MyEnterpriseStatus, error) {
	v, err := s.store.GetVerificationByUserID(userID)
	if err != nil {
		return nil, err
	}
	if v == nil || (v.Status != enterprisedomain.VerificationStatusVerified && v.Status != enterprisedomain.VerificationStatusExpired) {
		return nil, enterprisecontract.ErrNotVerified
	}
	now := time.Now()
	v.Status = enterprisedomain.VerificationStatusUnbound
	v.ActiveEmailHash = nil
	v.LastUnboundAt = &now
	if err := s.store.SaveVerification(v); err != nil {
		return nil, err
	}
	return s.GetMyStatus(userID)
}

// AdminListVerifications returns privacy-safe verification audit rows (masked emails only).
func (s *VerificationService) AdminListVerifications(filter enterprisecontract.VerificationListFilter) ([]AdminVerificationView, int64, error) {
	items, total, err := s.store.ListVerifications(filter)
	if err != nil {
		return nil, 0, err
	}
	if len(items) == 0 {
		return []AdminVerificationView{}, total, nil
	}
	entCache := make(map[uint]jsonmap.JSON)
	views := make([]AdminVerificationView, 0, len(items))
	for _, item := range items {
		if _, ok := entCache[item.EnterpriseID]; !ok {
			if ent, err := s.store.GetEnterpriseByID(item.EnterpriseID); err == nil && ent != nil {
				entCache[item.EnterpriseID] = ent.NameJSON
			} else {
				entCache[item.EnterpriseID] = nil
			}
		}
		views = append(views, AdminVerificationView{
			UserEnterpriseVerification: item,
			EnterpriseName:             entCache[item.EnterpriseID],
		})
	}
	return views, total, nil
}

// AdminGetUserVerification fetches a single user's privacy-safe enterprise verification record.
func (s *VerificationService) AdminGetUserVerification(userID uint) (*AdminVerificationView, error) {
	v, err := s.store.GetVerificationByUserID(userID)
	if err != nil {
		return nil, err
	}
	if v == nil {
		return nil, nil
	}
	view := &AdminVerificationView{UserEnterpriseVerification: *v}
	if ent, err := s.store.GetEnterpriseByID(v.EnterpriseID); err == nil && ent != nil {
		view.EnterpriseName = ent.NameJSON
	}
	return view, nil
}

// AdminGetUserEnterpriseSummaries batch-loads privacy-safe enterprise badges for admin user listings.
func (s *VerificationService) AdminGetUserEnterpriseSummaries(userIDs []uint) (map[uint]AdminUserEnterpriseSummary, error) {
	out := make(map[uint]AdminUserEnterpriseSummary)
	if len(userIDs) == 0 {
		return out, nil
	}
	records, err := s.store.ListVerificationsByUserIDs(userIDs)
	if err != nil {
		return nil, err
	}
	if len(records) == 0 {
		return out, nil
	}

	entIDSet := make(map[uint]struct{}, len(records))
	for _, r := range records {
		if r.EnterpriseID > 0 {
			entIDSet[r.EnterpriseID] = struct{}{}
		}
	}
	entIDs := make([]uint, 0, len(entIDSet))
	for id := range entIDSet {
		entIDs = append(entIDs, id)
	}
	enterprises, err := s.store.ListEnterprisesByIDs(entIDs)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	for _, r := range records {
		effectiveStatus := r.Status
		if effectiveStatus == enterprisedomain.VerificationStatusVerified && r.ExpiresAt != nil && !r.ExpiresAt.After(now) {
			effectiveStatus = enterprisedomain.VerificationStatusExpired
		}
		summary := AdminUserEnterpriseSummary{
			EnterpriseID:    r.EnterpriseID,
			Status:          effectiveStatus,
			WorkEmailMasked: r.WorkEmailMasked,
			MatchedDomain:   r.MatchedDomain,
			VerifiedAt:      r.VerifiedAt,
			ExpiresAt:       r.ExpiresAt,
		}
		if ent, ok := enterprises[r.EnterpriseID]; ok {
			summary.EnterpriseSlug = ent.Slug
			summary.EnterpriseName = ent.NameJSON
			summary.BadgeText = ent.BadgeTextJSON
			summary.LogoURL = ent.LogoURL
		}
		out[r.UserID] = summary
	}
	return out, nil
}

// AdminRevokeVerification revokes a user's enterprise verification and clears ActiveEmailHash.
func (s *VerificationService) AdminRevokeVerification(id uint, reason string) error {
	v, err := s.store.GetVerificationByID(id)
	if err != nil {
		return err
	}
	if v == nil {
		return enterprisecontract.ErrVerificationNotFound
	}
	v.Status = enterprisedomain.VerificationStatusRevoked
	v.ActiveEmailHash = nil
	v.RevokeReason = strings.TrimSpace(reason)
	return s.store.SaveVerification(v)
}

// ExpireDueVerifications marks verified memberships whose ExpiresAt <= now as expired.
func (s *VerificationService) ExpireDueVerifications(now time.Time) (int, error) {
	expiredCount := 0
	for {
		due, err := s.store.ListExpiredVerifications(now, 200)
		if err != nil {
			return expiredCount, err
		}
		if len(due) == 0 {
			return expiredCount, nil
		}
		for i := range due {
			v := &due[i]
			v.Status = enterprisedomain.VerificationStatusExpired
			v.ActiveEmailHash = nil
			if err := s.store.SaveVerification(v); err != nil {
				return expiredCount, err
			}
			expiredCount++
		}
		if len(due) < 200 {
			return expiredCount, nil
		}
	}
}
