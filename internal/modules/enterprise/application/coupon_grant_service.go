package application

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/dujiao-next/internal/constants"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

const couponCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// CouponGrantService manages enterprise monthly coupon rules and idempotent personal coupon issuance.
type CouponGrantService struct {
	store    enterprisecontract.Store
	coupons  enterprisecontract.CouponPort
	settings enterprisecontract.SettingPort
}

// NewCouponGrantService creates a new CouponGrantService.
func NewCouponGrantService(
	store enterprisecontract.Store,
	coupons enterprisecontract.CouponPort,
	settings enterprisecontract.SettingPort,
) *CouponGrantService {
	return &CouponGrantService{
		store:    store,
		coupons:  coupons,
		settings: settings,
	}
}

// CouponRuleInput captures create/update fields for an EnterpriseCouponRule.
type CouponRuleInput struct {
	NameJSON               jsonmap.JSON
	Type                   string
	Value                  decimal.Decimal
	MinAmount              decimal.Decimal
	MaxDiscount            decimal.Decimal
	DisabledWholesalePrice bool
	PerItemDiscount        bool
	ScopeType              string
	ScopeRefIDs            []uint
	ScopeSKUIDs            []uint
	MonthlyQuantity        int
	GrantDay               int
	ValidityMode           string
	ValidityDays           int
	GrantOnFirstVerify     *bool
	IsActive               *bool
}

// GrantBatchSummary summarizes a monthly grant or admin backfill run.
type GrantBatchSummary struct {
	GrantMonth   string `json:"grant_month"`
	GrantedCount int    `json:"granted_count"`
	SkippedCount int    `json:"skipped_count"`
	ErrorCount   int    `json:"error_count"`
}

// GrantLogView enriches a coupon grant audit record with display names (zero cross-user PII).
type GrantLogView struct {
	enterprisedomain.EnterpriseCouponGrant
	EnterpriseName jsonmap.JSON `json:"enterprise_name,omitempty"`
	RuleName       jsonmap.JSON `json:"rule_name,omitempty"`
}

func validateCouponRuleInput(in CouponRuleInput) (*enterprisedomain.EnterpriseCouponRule, error) {
	if len(in.NameJSON) == 0 {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}
	hasName := false
	for _, v := range in.NameJSON {
		if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
			hasName = true
			break
		}
	}
	if !hasName {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}

	couponType := strings.TrimSpace(in.Type)
	if couponType != constants.CouponTypeFixed && couponType != constants.CouponTypePercent {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}
	if in.Value.LessThanOrEqual(decimal.Zero) {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}
	if couponType == constants.CouponTypePercent && in.Value.GreaterThan(decimal.NewFromInt(100)) {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}
	if in.MinAmount.IsNegative() || in.MaxDiscount.IsNegative() {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}

	scopeType := strings.TrimSpace(in.ScopeType)
	if scopeType == "" {
		scopeType = constants.ScopeTypeAll
	}
	if scopeType != constants.ScopeTypeAll && scopeType != constants.ScopeTypeProduct {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}
	scopeRefJSON := ""
	scopeSKUJSON := ""
	if scopeType == constants.ScopeTypeProduct {
		cleanRef := deduplicatePositiveUints(in.ScopeRefIDs)
		if len(cleanRef) == 0 {
			return nil, enterprisecontract.ErrCouponRuleInvalid
		}
		rawRef, err := json.Marshal(cleanRef)
		if err != nil {
			return nil, enterprisecontract.ErrCouponRuleInvalid
		}
		scopeRefJSON = string(rawRef)
		if cleanSKU := deduplicatePositiveUints(in.ScopeSKUIDs); len(cleanSKU) > 0 {
			rawSKU, err := json.Marshal(cleanSKU)
			if err != nil {
				return nil, enterprisecontract.ErrCouponRuleInvalid
			}
			scopeSKUJSON = string(rawSKU)
		}
	}

	qty := in.MonthlyQuantity
	if qty == 0 {
		qty = 1
	}
	if qty < 1 || qty > 20 {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}

	grantDay := in.GrantDay
	if grantDay == 0 {
		grantDay = 1
	}
	if grantDay < 1 || grantDay > 28 {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}

	validityMode := strings.TrimSpace(in.ValidityMode)
	if validityMode == "" {
		validityMode = enterprisedomain.CouponValidityModeMonthEnd
	}
	if validityMode != enterprisedomain.CouponValidityModeMonthEnd && validityMode != enterprisedomain.CouponValidityModeFixedDays {
		return nil, enterprisecontract.ErrCouponRuleInvalid
	}
	validityDays := in.ValidityDays
	if validityMode == enterprisedomain.CouponValidityModeFixedDays {
		if validityDays <= 0 {
			validityDays = 30
		}
		if validityDays > 365 {
			return nil, enterprisecontract.ErrCouponRuleInvalid
		}
	} else {
		validityDays = 0
	}

	grantOnFirst := true
	if in.GrantOnFirstVerify != nil {
		grantOnFirst = *in.GrantOnFirstVerify
	}
	isActive := true
	if in.IsActive != nil {
		isActive = *in.IsActive
	}

	return &enterprisedomain.EnterpriseCouponRule{
		NameJSON:               in.NameJSON,
		Type:                   couponType,
		Value:                  money.FromDecimal(in.Value.Round(2)),
		MinAmount:              money.FromDecimal(in.MinAmount.Round(2)),
		MaxDiscount:            money.FromDecimal(in.MaxDiscount.Round(2)),
		DisabledWholesalePrice: in.DisabledWholesalePrice,
		PerItemDiscount:        in.PerItemDiscount,
		ScopeType:              scopeType,
		ScopeRefIDs:            scopeRefJSON,
		ScopeSKUIDs:            scopeSKUJSON,
		MonthlyQuantity:        qty,
		GrantDay:               grantDay,
		ValidityMode:           validityMode,
		ValidityDays:           validityDays,
		GrantOnFirstVerify:     grantOnFirst,
		IsActive:               isActive,
	}, nil
}

func deduplicatePositiveUints(items []uint) []uint {
	seen := make(map[uint]struct{}, len(items))
	out := make([]uint, 0, len(items))
	for _, id := range items {
		if id == 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// ListRules lists all monthly coupon rules for an enterprise.
func (s *CouponGrantService) ListRules(enterpriseID uint) ([]enterprisedomain.EnterpriseCouponRule, error) {
	ent, err := s.store.GetEnterpriseByID(enterpriseID)
	if err != nil {
		return nil, err
	}
	if ent == nil {
		return nil, enterprisecontract.ErrEnterpriseNotFound
	}
	rules, err := s.store.ListCouponRulesByEnterprise(enterpriseID)
	if err != nil {
		return nil, err
	}
	if rules == nil {
		return []enterprisedomain.EnterpriseCouponRule{}, nil
	}
	return rules, nil
}

// CreateRule creates a new monthly coupon grant rule for an enterprise.
func (s *CouponGrantService) CreateRule(enterpriseID uint, in CouponRuleInput) (*enterprisedomain.EnterpriseCouponRule, error) {
	ent, err := s.store.GetEnterpriseByID(enterpriseID)
	if err != nil {
		return nil, err
	}
	if ent == nil {
		return nil, enterprisecontract.ErrEnterpriseNotFound
	}
	rule, err := validateCouponRuleInput(in)
	if err != nil {
		return nil, err
	}
	rule.EnterpriseID = enterpriseID
	if err := s.store.CreateCouponRule(rule); err != nil {
		return nil, err
	}
	return rule, nil
}

// UpdateRule updates an existing monthly coupon rule.
func (s *CouponGrantService) UpdateRule(enterpriseID, ruleID uint, in CouponRuleInput) (*enterprisedomain.EnterpriseCouponRule, error) {
	existing, err := s.store.GetCouponRuleByID(ruleID)
	if err != nil {
		return nil, err
	}
	if existing == nil || existing.EnterpriseID != enterpriseID {
		return nil, enterprisecontract.ErrCouponRuleNotFound
	}
	validated, err := validateCouponRuleInput(in)
	if err != nil {
		return nil, err
	}
	existing.NameJSON = validated.NameJSON
	existing.Type = validated.Type
	existing.Value = validated.Value
	existing.MinAmount = validated.MinAmount
	existing.MaxDiscount = validated.MaxDiscount
	existing.DisabledWholesalePrice = validated.DisabledWholesalePrice
	existing.PerItemDiscount = validated.PerItemDiscount
	existing.ScopeType = validated.ScopeType
	existing.ScopeRefIDs = validated.ScopeRefIDs
	existing.ScopeSKUIDs = validated.ScopeSKUIDs
	existing.MonthlyQuantity = validated.MonthlyQuantity
	existing.GrantDay = validated.GrantDay
	existing.ValidityMode = validated.ValidityMode
	existing.ValidityDays = validated.ValidityDays
	existing.GrantOnFirstVerify = validated.GrantOnFirstVerify
	existing.IsActive = validated.IsActive
	if err := s.store.UpdateCouponRule(existing); err != nil {
		return nil, err
	}
	return existing, nil
}

// DeleteRule soft-deletes a monthly coupon rule.
func (s *CouponGrantService) DeleteRule(enterpriseID, ruleID uint) error {
	return s.store.DeleteCouponRule(enterpriseID, ruleID)
}

func computeCouponValidityWindow(rule *enterprisedomain.EnterpriseCouponRule, now time.Time) (time.Time, time.Time) {
	startsAt := now
	if rule.ValidityMode == enterprisedomain.CouponValidityModeFixedDays && rule.ValidityDays > 0 {
		return startsAt, now.AddDate(0, 0, rule.ValidityDays)
	}
	// month_end: last second of the current calendar month.
	endOfMonth := time.Date(now.Year(), now.Month()+1, 0, 23, 59, 59, 0, now.Location())
	if !endOfMonth.After(startsAt) {
		endOfMonth = startsAt.Add(24 * time.Hour)
	}
	return startsAt, endOfMonth
}

func generatePersonalCouponCode(now time.Time) (string, error) {
	max := big.NewInt(int64(len(couponCodeAlphabet)))
	var buf strings.Builder
	buf.Grow(8)
	for i := 0; i < 8; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		buf.WriteByte(couponCodeAlphabet[n.Int64()])
	}
	return fmt.Sprintf("ENT-%s-%s", now.Format("200601"), buf.String()), nil
}

func (s *CouponGrantService) grantRuleToVerification(
	rule *enterprisedomain.EnterpriseCouponRule,
	v *enterprisedomain.UserEnterpriseVerification,
	now time.Time,
) (granted int, skipped int, err error) {
	if s.coupons == nil || rule == nil || v == nil || !rule.IsActive {
		return 0, 0, nil
	}
	if v.Status != enterprisedomain.VerificationStatusVerified {
		return 0, 0, nil
	}
	if v.ExpiresAt != nil && !v.ExpiresAt.After(now) {
		return 0, 0, nil
	}
	grantMonth := currentGrantMonth(now)
	startsAt, endsAt := computeCouponValidityWindow(rule, now)

	for seq := 1; seq <= rule.MonthlyQuantity; seq++ {
		exists, checkErr := s.store.HasGrantForMonth(rule.ID, grantMonth, v.CanonicalWorkEmailHash, v.UserID, seq)
		if checkErr != nil {
			return granted, skipped, checkErr
		}
		if exists {
			skipped++
			continue
		}

		code, genErr := generatePersonalCouponCode(now)
		if genErr != nil {
			return granted, skipped, genErr
		}
		couponID, mintErr := s.coupons.MintPersonalCoupon(enterprisecontract.MintCouponInput{
			Code:                   code,
			OwnerUserID:            v.UserID,
			SourceType:             enterprisedomain.CouponSourceEnterpriseMonthly,
			SourceEnterpriseID:     rule.EnterpriseID,
			Type:                   rule.Type,
			Value:                  rule.Value,
			MinAmount:              rule.MinAmount,
			MaxDiscount:            rule.MaxDiscount,
			DisabledWholesalePrice: rule.DisabledWholesalePrice,
			PerItemDiscount:        rule.PerItemDiscount,
			ScopeType:              rule.ScopeType,
			ScopeRefIDs:            rule.ScopeRefIDs,
			ScopeSKUIDs:            rule.ScopeSKUIDs,
			StartsAt:               startsAt,
			EndsAt:                 endsAt,
		})
		if mintErr != nil {
			return granted, skipped, mintErr
		}

		grantRec := &enterprisedomain.EnterpriseCouponGrant{
			RuleID:                 rule.ID,
			EnterpriseID:           rule.EnterpriseID,
			UserID:                 v.UserID,
			CanonicalWorkEmailHash: v.CanonicalWorkEmailHash,
			GrantMonth:             grantMonth,
			Seq:                    seq,
			CouponID:               couponID,
			CouponCode:             code,
			GrantedAt:              now,
		}
		if saveErr := s.store.CreateGrant(grantRec); saveErr != nil {
			if errors.Is(saveErr, enterprisecontract.ErrGrantAlreadyExists) {
				skipped++
				continue
			}
			return granted, skipped, saveErr
		}
		granted++
	}
	return granted, skipped, nil
}

// GrantForUserCurrentMonth grants eligible active monthly rules immediately upon verification.
func (s *CouponGrantService) GrantForUserCurrentMonth(
	v *enterprisedomain.UserEnterpriseVerification,
	ent *enterprisedomain.Enterprise,
	now time.Time,
) (GrantBatchSummary, error) {
	summary := GrantBatchSummary{GrantMonth: currentGrantMonth(now)}
	if v == nil || ent == nil || !ent.IsActive || s.coupons == nil {
		return summary, nil
	}
	rules, err := s.store.ListCouponRulesByEnterprise(ent.ID)
	if err != nil {
		return summary, err
	}
	for i := range rules {
		rule := &rules[i]
		if !rule.IsActive {
			continue
		}
		if !rule.GrantOnFirstVerify && now.Day() < rule.GrantDay {
			continue
		}
		g, sk, grantErr := s.grantRuleToVerification(rule, v, now)
		summary.GrantedCount += g
		summary.SkippedCount += sk
		if grantErr != nil {
			summary.ErrorCount++
		}
	}
	return summary, nil
}

// GrantAllDueMonthlyCoupons scans due active rules and grants monthly personal coupons idempotently.
func (s *CouponGrantService) GrantAllDueMonthlyCoupons(now time.Time) (GrantBatchSummary, error) {
	summary := GrantBatchSummary{GrantMonth: currentGrantMonth(now)}
	if s.coupons == nil {
		return summary, nil
	}
	if s.settings != nil {
		if cfg, err := s.settings.GetEnterpriseSettings(); err == nil && !cfg.Enabled {
			return summary, nil
		}
	}
	rules, err := s.store.ListActiveCouponRulesDue(now.Day())
	if err != nil {
		return summary, err
	}
	for i := range rules {
		rule := &rules[i]
		s.grantRuleAcrossEnterprise(rule, now, &summary)
	}
	return summary, nil
}

// AdminGrantCurrentMonth manually triggers an idempotent current-month backfill for an enterprise
// (a specific ruleID or all active rules when ruleID == 0).
func (s *CouponGrantService) AdminGrantCurrentMonth(enterpriseID, ruleID uint, now time.Time) (GrantBatchSummary, error) {
	summary := GrantBatchSummary{GrantMonth: currentGrantMonth(now)}
	ent, err := s.store.GetEnterpriseByID(enterpriseID)
	if err != nil {
		return summary, err
	}
	if ent == nil {
		return summary, enterprisecontract.ErrEnterpriseNotFound
	}
	var targetRules []enterprisedomain.EnterpriseCouponRule
	if ruleID > 0 {
		rule, err := s.store.GetCouponRuleByID(ruleID)
		if err != nil {
			return summary, err
		}
		if rule == nil || rule.EnterpriseID != enterpriseID {
			return summary, enterprisecontract.ErrCouponRuleNotFound
		}
		targetRules = []enterprisedomain.EnterpriseCouponRule{*rule}
	} else {
		rules, err := s.store.ListCouponRulesByEnterprise(enterpriseID)
		if err != nil {
			return summary, err
		}
		for _, r := range rules {
			if r.IsActive {
				targetRules = append(targetRules, r)
			}
		}
	}
	for i := range targetRules {
		s.grantRuleAcrossEnterprise(&targetRules[i], now, &summary)
	}
	return summary, nil
}

func (s *CouponGrantService) grantRuleAcrossEnterprise(rule *enterprisedomain.EnterpriseCouponRule, now time.Time, summary *GrantBatchSummary) {
	if !rule.IsActive {
		return
	}
	var afterID uint
	for {
		users, err := s.store.ListVerifiedUsersByEnterprise(rule.EnterpriseID, afterID, 200)
		if err != nil {
			summary.ErrorCount++
			return
		}
		if len(users) == 0 {
			return
		}
		for i := range users {
			v := &users[i]
			afterID = v.ID
			g, sk, grantErr := s.grantRuleToVerification(rule, v, now)
			summary.GrantedCount += g
			summary.SkippedCount += sk
			if grantErr != nil {
				summary.ErrorCount++
			}
		}
		if len(users) < 200 {
			return
		}
	}
}

// ListMyPersonalCoupons lists personal coupons owned strictly by userID.
func (s *CouponGrantService) ListMyPersonalCoupons(userID uint, status string, page, pageSize int) ([]enterprisecontract.UserPersonalCoupon, int64, error) {
	return s.ListMyPersonalCouponsBySource(userID, status, "", page, pageSize)
}

// ListMyPersonalCouponsBySource lists personal coupons owned strictly by userID with optional source_type filtering.
func (s *CouponGrantService) ListMyPersonalCouponsBySource(userID uint, status, sourceType string, page, pageSize int) ([]enterprisecontract.UserPersonalCoupon, int64, error) {
	if s.coupons == nil || userID == 0 {
		return []enterprisecontract.UserPersonalCoupon{}, 0, nil
	}
	items, total, err := s.coupons.ListPersonalCoupons(userID, status, sourceType, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	if len(items) == 0 {
		return []enterprisecontract.UserPersonalCoupon{}, total, nil
	}

	couponIDs := make([]uint, 0, len(items))
	entCache := make(map[uint]jsonmap.JSON)
	for _, item := range items {
		couponIDs = append(couponIDs, item.ID)
		if item.SourceEnterpriseID > 0 {
			if _, ok := entCache[item.SourceEnterpriseID]; !ok {
				if ent, err := s.store.GetEnterpriseByID(item.SourceEnterpriseID); err == nil && ent != nil {
					entCache[item.SourceEnterpriseID] = ent.NameJSON
				} else {
					entCache[item.SourceEnterpriseID] = nil
				}
			}
		}
	}
	ruleNames, _ := s.store.LookupRuleNamesByCouponIDs(couponIDs)
	for i := range items {
		if items[i].SourceEnterpriseID > 0 {
			items[i].EnterpriseName = entCache[items[i].SourceEnterpriseID]
		}
		if ruleNames != nil {
			if rn, ok := ruleNames[items[i].ID]; ok {
				items[i].RuleName = rn
			}
		}
	}
	return items, total, nil
}

// ListGrants lists admin coupon grant audit records enriched with enterprise/rule names.
func (s *CouponGrantService) ListGrants(filter enterprisecontract.GrantListFilter) ([]GrantLogView, int64, error) {
	items, total, err := s.store.ListGrants(filter)
	if err != nil {
		return nil, 0, err
	}
	if len(items) == 0 {
		return []GrantLogView{}, total, nil
	}
	entCache := make(map[uint]jsonmap.JSON)
	ruleCache := make(map[uint]jsonmap.JSON)
	views := make([]GrantLogView, 0, len(items))
	for _, item := range items {
		if _, ok := entCache[item.EnterpriseID]; !ok {
			if ent, err := s.store.GetEnterpriseByID(item.EnterpriseID); err == nil && ent != nil {
				entCache[item.EnterpriseID] = ent.NameJSON
			} else {
				entCache[item.EnterpriseID] = nil
			}
		}
		if _, ok := ruleCache[item.RuleID]; !ok {
			if rule, err := s.store.GetCouponRuleByID(item.RuleID); err == nil && rule != nil {
				ruleCache[item.RuleID] = rule.NameJSON
			} else {
				ruleCache[item.RuleID] = nil
			}
		}
		views = append(views, GrantLogView{
			EnterpriseCouponGrant: item,
			EnterpriseName:        entCache[item.EnterpriseID],
			RuleName:              ruleCache[item.RuleID],
		})
	}
	return views, total, nil
}
