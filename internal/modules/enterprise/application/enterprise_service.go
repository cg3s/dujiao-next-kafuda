package application

import (
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

var enterpriseSlugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// EnterpriseService handles enterprise profiles, email domains, global settings, and aggregate metrics.
type EnterpriseService struct {
	store    enterprisecontract.Store
	settings enterprisecontract.SettingPort
	coupons  enterprisecontract.CouponPort
}

// NewEnterpriseService creates a new EnterpriseService.
func NewEnterpriseService(
	store enterprisecontract.Store,
	settings enterprisecontract.SettingPort,
	coupons enterprisecontract.CouponPort,
) *EnterpriseService {
	return &EnterpriseService{
		store:    store,
		settings: settings,
		coupons:  coupons,
	}
}

// EnterpriseInput captures create/update fields for an enterprise profile.
type EnterpriseInput struct {
	Slug                 string
	NameJSON             jsonmap.JSON
	BadgeTextJSON        jsonmap.JSON
	LogoURL              string
	DescriptionJSON      jsonmap.JSON
	DiscountRate         decimal.Decimal
	PriceStackMode       string
	AutoApprove          *bool
	ReverifyIntervalDays int
	UnbindCooldownDays   *int
	SortOrder            int
	IsActive             *bool
}

// EnterpriseListItem combines an Enterprise with its domains and aggregate counts.
type EnterpriseListItem struct {
	enterprisedomain.Enterprise
	Domains []enterprisedomain.EnterpriseDomain `json:"domains"`
	Stats   enterprisecontract.EnterpriseStats  `json:"stats"`
}

// DomainInput describes a single domain addition or update.
type DomainInput struct {
	Domain    string
	MatchMode string
	IsActive  *bool
	Note      string
}

// BatchDomainFailure reports a rejected line during batch domain import.
type BatchDomainFailure struct {
	Raw    string `json:"raw"`
	Domain string `json:"domain"`
	Reason string `json:"reason"`
}

// BatchDomainImportResult summarizes batch domain import outcomes.
type BatchDomainImportResult struct {
	Created []enterprisedomain.EnterpriseDomain `json:"created"`
	Failed  []BatchDomainFailure                `json:"failed"`
}

// SettingsView returns saved settings along with read-only built-in public email domains.
type SettingsView struct {
	enterprisedomain.Settings
	BuiltinBlockedDomains []string `json:"builtin_blocked_domains"`
}

func (s *EnterpriseService) loadSettings() enterprisedomain.Settings {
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

func normalizeSettings(in enterprisedomain.Settings) enterprisedomain.Settings {
	out := in
	if out.DefaultUnbindCooldownDays < 0 {
		out.DefaultUnbindCooldownDays = 0
	}
	if out.DefaultUnbindCooldownDays > 365 {
		out.DefaultUnbindCooldownDays = 365
	}
	if out.SendIntervalSeconds < 10 {
		out.SendIntervalSeconds = 60
	}
	if out.SendIntervalSeconds > 600 {
		out.SendIntervalSeconds = 600
	}
	if out.HourlySendLimit <= 0 {
		out.HourlySendLimit = 5
	}
	if out.HourlySendLimit > 50 {
		out.HourlySendLimit = 50
	}
	if out.CodeExpireMinutes <= 0 {
		out.CodeExpireMinutes = 10
	}
	if out.CodeExpireMinutes > 60 {
		out.CodeExpireMinutes = 60
	}
	if out.MaxVerifyAttempts <= 0 {
		out.MaxVerifyAttempts = 5
	}
	if out.MaxVerifyAttempts > 20 {
		out.MaxVerifyAttempts = 20
	}
	seen := make(map[string]struct{}, len(out.ExtraBlockedDomains))
	cleaned := make([]string, 0, len(out.ExtraBlockedDomains))
	for _, raw := range out.ExtraBlockedDomains {
		norm := enterprisedomain.NormalizeDomain(raw)
		if !enterprisedomain.IsValidDomain(norm) {
			continue
		}
		if _, exists := seen[norm]; exists {
			continue
		}
		seen[norm] = struct{}{}
		cleaned = append(cleaned, norm)
	}
	sort.Strings(cleaned)
	out.ExtraBlockedDomains = cleaned
	return out
}

func currentGrantMonth(now time.Time) string {
	return now.Format("2006-01")
}

// GetSettings returns global enterprise auth settings and built-in public email blacklist.
func (s *EnterpriseService) GetSettings() SettingsView {
	return SettingsView{
		Settings:              s.loadSettings(),
		BuiltinBlockedDomains: enterprisedomain.BuiltinPublicEmailDomains(),
	}
}

// UpdateSettings validates and persists global enterprise auth settings.
func (s *EnterpriseService) UpdateSettings(in enterprisedomain.Settings) (SettingsView, error) {
	normalized := normalizeSettings(in)
	if s.settings != nil {
		if err := s.settings.SaveEnterpriseSettings(normalized); err != nil {
			return SettingsView{}, err
		}
	}
	return SettingsView{
		Settings:              normalized,
		BuiltinBlockedDomains: enterprisedomain.BuiltinPublicEmailDomains(),
	}, nil
}

// GetOverviewStats returns top-level admin KPI metrics.
func (s *EnterpriseService) GetOverviewStats() (enterprisecontract.OverviewStats, error) {
	return s.store.GetOverviewStats(currentGrantMonth(time.Now()))
}

// ListEnterprises returns paginated enterprises enriched with domains and aggregate-only metrics.
func (s *EnterpriseService) ListEnterprises(filter enterprisecontract.EnterpriseListFilter) ([]EnterpriseListItem, int64, error) {
	items, total, err := s.store.ListEnterprises(filter)
	if err != nil {
		return nil, 0, err
	}
	if len(items) == 0 {
		return []EnterpriseListItem{}, total, nil
	}
	ids := make([]uint, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	domainMap, err := s.store.ListDomainsByEnterpriseIDs(ids)
	if err != nil {
		return nil, 0, err
	}
	grantMonth := currentGrantMonth(time.Now())
	statsMap, err := s.store.GetEnterpriseStats(ids, grantMonth)
	if err != nil {
		return nil, 0, err
	}
	result := make([]EnterpriseListItem, 0, len(items))
	for _, item := range items {
		domains := domainMap[item.ID]
		if domains == nil {
			domains = []enterprisedomain.EnterpriseDomain{}
		}
		st := statsMap[item.ID]
		st.EnterpriseID = item.ID
		result = append(result, EnterpriseListItem{
			Enterprise: item,
			Domains:    domains,
			Stats:      st,
		})
	}
	return result, total, nil
}

// GetEnterpriseDetail fetches a single enterprise with its domains and aggregate stats.
func (s *EnterpriseService) GetEnterpriseDetail(id uint) (*EnterpriseListItem, error) {
	ent, err := s.store.GetEnterpriseByID(id)
	if err != nil {
		return nil, err
	}
	if ent == nil {
		return nil, enterprisecontract.ErrEnterpriseNotFound
	}
	domains, err := s.store.ListDomainsByEnterprise(id)
	if err != nil {
		return nil, err
	}
	if domains == nil {
		domains = []enterprisedomain.EnterpriseDomain{}
	}
	grantMonth := currentGrantMonth(time.Now())
	statsMap, err := s.store.GetEnterpriseStats([]uint{id}, grantMonth)
	if err != nil {
		return nil, err
	}
	st := statsMap[id]
	st.EnterpriseID = id
	if s.coupons != nil && st.CurrentMonthGrants > 0 {
		if couponIDs, err := s.store.ListGrantCouponIDsByEnterpriseMonth(id, grantMonth); err == nil && len(couponIDs) > 0 {
			if redeemed, err := s.coupons.CountRedeemedByCouponIDs(couponIDs); err == nil {
				st.CurrentMonthRedeemed = redeemed
			}
		}
	}
	return &EnterpriseListItem{
		Enterprise: *ent,
		Domains:    domains,
		Stats:      st,
	}, nil
}

func validateEnterpriseInput(in EnterpriseInput, isCreate bool) (string, decimal.Decimal, string, error) {
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if !enterpriseSlugPattern.MatchString(slug) {
		return "", decimal.Zero, "", enterprisecontract.ErrEnterpriseInvalid
	}
	if len(in.NameJSON) == 0 {
		return "", decimal.Zero, "", enterprisecontract.ErrEnterpriseInvalid
	}
	hasName := false
	for _, v := range in.NameJSON {
		if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
			hasName = true
			break
		}
	}
	if !hasName {
		return "", decimal.Zero, "", enterprisecontract.ErrEnterpriseInvalid
	}
	rate := in.DiscountRate
	if rate.IsZero() && isCreate {
		rate = decimal.NewFromInt(100)
	}
	if rate.LessThan(decimal.NewFromInt(1)) || rate.GreaterThan(decimal.NewFromInt(100)) {
		return "", decimal.Zero, "", enterprisecontract.ErrEnterpriseInvalid
	}
	stackMode := strings.TrimSpace(in.PriceStackMode)
	if stackMode == "" {
		stackMode = enterprisedomain.PriceStackModeBestOf
	}
	if stackMode != enterprisedomain.PriceStackModeBestOf && stackMode != enterprisedomain.PriceStackModeStackAfterPromo {
		return "", decimal.Zero, "", enterprisecontract.ErrEnterpriseInvalid
	}
	if in.ReverifyIntervalDays < 0 || in.ReverifyIntervalDays > 3650 {
		return "", decimal.Zero, "", enterprisecontract.ErrEnterpriseInvalid
	}
	if in.UnbindCooldownDays != nil && (*in.UnbindCooldownDays < 0 || *in.UnbindCooldownDays > 365) {
		return "", decimal.Zero, "", enterprisecontract.ErrEnterpriseInvalid
	}
	return slug, rate.Round(2), stackMode, nil
}

// CreateEnterprise creates a new enterprise profile.
func (s *EnterpriseService) CreateEnterprise(in EnterpriseInput) (*enterprisedomain.Enterprise, error) {
	slug, rate, stackMode, err := validateEnterpriseInput(in, true)
	if err != nil {
		return nil, err
	}
	existing, err := s.store.GetEnterpriseBySlug(slug)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, enterprisecontract.ErrEnterpriseSlugExists
	}

	settings := s.loadSettings()
	cooldown := settings.DefaultUnbindCooldownDays
	if in.UnbindCooldownDays != nil {
		cooldown = *in.UnbindCooldownDays
	}
	autoApprove := true
	if in.AutoApprove != nil {
		autoApprove = *in.AutoApprove
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}

	ent := &enterprisedomain.Enterprise{
		Slug:                 slug,
		NameJSON:             in.NameJSON,
		BadgeTextJSON:        in.BadgeTextJSON,
		LogoURL:              strings.TrimSpace(in.LogoURL),
		DescriptionJSON:      in.DescriptionJSON,
		DiscountRate:         money.FromDecimal(rate),
		PriceStackMode:       stackMode,
		AutoApprove:          autoApprove,
		ReverifyIntervalDays: in.ReverifyIntervalDays,
		UnbindCooldownDays:   cooldown,
		SortOrder:            in.SortOrder,
		IsActive:             isActive,
	}
	if err := s.store.CreateEnterprise(ent); err != nil {
		return nil, err
	}
	return ent, nil
}

// UpdateEnterprise updates an existing enterprise profile.
func (s *EnterpriseService) UpdateEnterprise(id uint, in EnterpriseInput) (*enterprisedomain.Enterprise, error) {
	ent, err := s.store.GetEnterpriseByID(id)
	if err != nil {
		return nil, err
	}
	if ent == nil {
		return nil, enterprisecontract.ErrEnterpriseNotFound
	}
	slug, rate, stackMode, err := validateEnterpriseInput(in, false)
	if err != nil {
		return nil, err
	}
	if slug != ent.Slug {
		existing, err := s.store.GetEnterpriseBySlug(slug)
		if err != nil {
			return nil, err
		}
		if existing != nil && existing.ID != ent.ID {
			return nil, enterprisecontract.ErrEnterpriseSlugExists
		}
	}

	ent.Slug = slug
	ent.NameJSON = in.NameJSON
	ent.BadgeTextJSON = in.BadgeTextJSON
	ent.LogoURL = strings.TrimSpace(in.LogoURL)
	ent.DescriptionJSON = in.DescriptionJSON
	ent.DiscountRate = money.FromDecimal(rate)
	ent.PriceStackMode = stackMode
	ent.ReverifyIntervalDays = in.ReverifyIntervalDays
	ent.SortOrder = in.SortOrder
	if in.AutoApprove != nil {
		ent.AutoApprove = *in.AutoApprove
	}
	if in.UnbindCooldownDays != nil {
		ent.UnbindCooldownDays = *in.UnbindCooldownDays
	}
	if in.IsActive != nil {
		ent.IsActive = *in.IsActive
	}

	if err := s.store.UpdateEnterprise(ent); err != nil {
		return nil, err
	}
	return ent, nil
}

// DeleteEnterprise soft-deletes an enterprise and its active domain/price/coupon rules.
func (s *EnterpriseService) DeleteEnterprise(id uint) error {
	return s.store.DeleteEnterprise(id)
}

// --- Domains ---

func normalizeMatchMode(raw string) (string, error) {
	mode := strings.TrimSpace(raw)
	if mode == "" {
		return enterprisedomain.DomainMatchModeExact, nil
	}
	if mode != enterprisedomain.DomainMatchModeExact && mode != enterprisedomain.DomainMatchModeIncludeSubdomains {
		return "", enterprisecontract.ErrDomainInvalid
	}
	return mode, nil
}

// ListDomains lists all domains configured for an enterprise.
func (s *EnterpriseService) ListDomains(enterpriseID uint) ([]enterprisedomain.EnterpriseDomain, error) {
	ent, err := s.store.GetEnterpriseByID(enterpriseID)
	if err != nil {
		return nil, err
	}
	if ent == nil {
		return nil, enterprisecontract.ErrEnterpriseNotFound
	}
	domains, err := s.store.ListDomainsByEnterprise(enterpriseID)
	if err != nil {
		return nil, err
	}
	if domains == nil {
		return []enterprisedomain.EnterpriseDomain{}, nil
	}
	return domains, nil
}

// AddDomain validates and adds a single corporate email domain to an enterprise.
func (s *EnterpriseService) AddDomain(enterpriseID uint, in DomainInput) (*enterprisedomain.EnterpriseDomain, error) {
	ent, err := s.store.GetEnterpriseByID(enterpriseID)
	if err != nil {
		return nil, err
	}
	if ent == nil {
		return nil, enterprisecontract.ErrEnterpriseNotFound
	}
	settings := s.loadSettings()
	return s.addDomainWithSettings(enterpriseID, in, settings)
}

func (s *EnterpriseService) addDomainWithSettings(enterpriseID uint, in DomainInput, settings enterprisedomain.Settings) (*enterprisedomain.EnterpriseDomain, error) {
	norm := enterprisedomain.NormalizeDomain(in.Domain)
	if !enterprisedomain.IsValidDomain(norm) {
		return nil, enterprisecontract.ErrDomainInvalid
	}
	if enterprisedomain.IsPublicEmailDomain(norm, settings.ExtraBlockedDomains) {
		return nil, enterprisecontract.ErrDomainPublicBlocked
	}
	matchMode, err := normalizeMatchMode(in.MatchMode)
	if err != nil {
		return nil, err
	}
	existing, err := s.store.GetDomainByName(norm)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, enterprisecontract.ErrDomainAlreadyBound
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}
	d := &enterprisedomain.EnterpriseDomain{
		EnterpriseID: enterpriseID,
		Domain:       norm,
		MatchMode:    matchMode,
		IsActive:     isActive,
		Note:         strings.TrimSpace(in.Note),
	}
	if err := s.store.CreateDomain(d); err != nil {
		return nil, err
	}
	_ = s.store.DeleteDomainRequest(norm)
	return d, nil
}

// BatchAddDomains imports multiple corporate email domains in one action with per-item diagnostics.
func (s *EnterpriseService) BatchAddDomains(enterpriseID uint, rawDomains []string, matchMode, note string) (*BatchDomainImportResult, error) {
	ent, err := s.store.GetEnterpriseByID(enterpriseID)
	if err != nil {
		return nil, err
	}
	if ent == nil {
		return nil, enterprisecontract.ErrEnterpriseNotFound
	}
	mode, err := normalizeMatchMode(matchMode)
	if err != nil {
		return nil, err
	}
	settings := s.loadSettings()
	result := &BatchDomainImportResult{
		Created: []enterprisedomain.EnterpriseDomain{},
		Failed:  []BatchDomainFailure{},
	}
	seen := make(map[string]struct{}, len(rawDomains))
	for _, raw := range rawDomains {
		for _, token := range splitDomainTokens(raw) {
			norm := enterprisedomain.NormalizeDomain(token)
			if norm == "" {
				continue
			}
			if _, dup := seen[norm]; dup {
				continue
			}
			seen[norm] = struct{}{}
			created, addErr := s.addDomainWithSettings(enterpriseID, DomainInput{
				Domain:    norm,
				MatchMode: mode,
				Note:      note,
			}, settings)
			if addErr != nil {
				result.Failed = append(result.Failed, BatchDomainFailure{
					Raw:    token,
					Domain: norm,
					Reason: addErr.Error(),
				})
				continue
			}
			result.Created = append(result.Created, *created)
		}
	}
	return result, nil
}

func splitDomainTokens(raw string) []string {
	replacer := strings.NewReplacer("\r\n", "\n", ",", "\n", ";", "\n", "\t", "\n", " ", "\n")
	lines := strings.Split(replacer.Replace(raw), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// UpdateDomain updates a domain's match mode, active status, or note.
func (s *EnterpriseService) UpdateDomain(enterpriseID, domainID uint, in DomainInput) (*enterprisedomain.EnterpriseDomain, error) {
	dom, err := s.store.GetDomainByID(domainID)
	if err != nil {
		return nil, err
	}
	if dom == nil || dom.EnterpriseID != enterpriseID {
		return nil, enterprisecontract.ErrDomainNotFound
	}
	if strings.TrimSpace(in.Domain) != "" {
		norm := enterprisedomain.NormalizeDomain(in.Domain)
		if !enterprisedomain.IsValidDomain(norm) {
			return nil, enterprisecontract.ErrDomainInvalid
		}
		settings := s.loadSettings()
		if enterprisedomain.IsPublicEmailDomain(norm, settings.ExtraBlockedDomains) {
			return nil, enterprisecontract.ErrDomainPublicBlocked
		}
		if norm != dom.Domain {
			existing, err := s.store.GetDomainByName(norm)
			if err != nil {
				return nil, err
			}
			if existing != nil && existing.ID != dom.ID {
				return nil, enterprisecontract.ErrDomainAlreadyBound
			}
			dom.Domain = norm
		}
	}
	if strings.TrimSpace(in.MatchMode) != "" {
		mode, err := normalizeMatchMode(in.MatchMode)
		if err != nil {
			return nil, err
		}
		dom.MatchMode = mode
	}
	if in.IsActive != nil {
		dom.IsActive = *in.IsActive
	}
	dom.Note = strings.TrimSpace(in.Note)
	if err := s.store.UpdateDomain(dom); err != nil {
		return nil, err
	}
	_ = s.store.DeleteDomainRequest(dom.Domain)
	return dom, nil
}

// DeleteDomain soft-deletes a domain from an enterprise.
func (s *EnterpriseService) DeleteDomain(enterpriseID, domainID uint) error {
	dom, err := s.store.GetDomainByID(domainID)
	if err != nil {
		return err
	}
	if dom == nil || dom.EnterpriseID != enterpriseID {
		return enterprisecontract.ErrDomainNotFound
	}
	return s.store.DeleteDomain(domainID)
}

// --- Unlisted Domain Requests (anonymous demand board) ---

// ListDomainRequests returns anonymous demand counts for unlisted corporate email domains.
func (s *EnterpriseService) ListDomainRequests(page, pageSize int) ([]enterprisedomain.EnterpriseDomainRequest, int64, error) {
	items, total, err := s.store.ListDomainRequests(page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	if items == nil {
		return []enterprisedomain.EnterpriseDomainRequest{}, total, nil
	}
	return items, total, nil
}

// DeleteDomainRequest dismisses an entry from the unlisted domain demand board.
func (s *EnterpriseService) DeleteDomainRequest(domain string) error {
	norm := enterprisedomain.NormalizeDomain(domain)
	if norm == "" {
		return enterprisecontract.ErrDomainInvalid
	}
	return s.store.DeleteDomainRequest(norm)
}
