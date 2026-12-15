package gormstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Store implements enterprisecontract.Store with GORM (compatible with SQLite and PostgreSQL).
type Store struct {
	db *gorm.DB
}

// New creates a new GORM-backed enterprise store.
func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

var _ enterprisecontract.Store = (*Store)(nil)

// AutoMigrateModels returns all GORM entities owned by the enterprise module.
func AutoMigrateModels() []any {
	return []any{
		&enterprisedomain.Enterprise{},
		&enterprisedomain.EnterpriseDomain{},
		&enterprisedomain.EnterpriseProductPrice{},
		&enterprisedomain.EnterpriseCouponRule{},
		&enterprisedomain.UserEnterpriseVerification{},
		&enterprisedomain.EnterpriseCouponGrant{},
		&enterprisedomain.EnterpriseDomainRequest{},
	}
}

// --- Enterprises ---

func (s *Store) CreateEnterprise(e *enterprisedomain.Enterprise) error {
	return s.db.Create(e).Error
}

func (s *Store) UpdateEnterprise(e *enterprisedomain.Enterprise) error {
	return s.db.Save(e).Error
}

func (s *Store) DeleteEnterprise(id uint) error {
	now := time.Now()
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&enterprisedomain.EnterpriseDomain{}).
			Where("enterprise_id = ? AND deleted_at IS NULL", id).
			Updates(map[string]any{"is_active": false, "deleted_at": &now, "updated_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&enterprisedomain.EnterpriseProductPrice{}).
			Where("enterprise_id = ? AND deleted_at IS NULL", id).
			Updates(map[string]any{"is_active": false, "deleted_at": &now, "updated_at": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&enterprisedomain.EnterpriseCouponRule{}).
			Where("enterprise_id = ? AND deleted_at IS NULL", id).
			Updates(map[string]any{"is_active": false, "deleted_at": &now, "updated_at": now}).Error; err != nil {
			return err
		}
		var ent enterprisedomain.Enterprise
		if err := tx.Where("id = ? AND deleted_at IS NULL", id).First(&ent).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return enterprisecontract.ErrEnterpriseNotFound
			}
			return err
		}
		archivedSlug := fmt.Sprintf("%s_del_%d_%d", ent.Slug, id, now.Unix())
		if len(archivedSlug) > 64 {
			archivedSlug = archivedSlug[len(archivedSlug)-64:]
		}
		return tx.Model(&enterprisedomain.Enterprise{}).
			Where("id = ? AND deleted_at IS NULL", id).
			Updates(map[string]any{"slug": archivedSlug, "is_active": false, "deleted_at": &now, "updated_at": now}).Error
	})
}

func (s *Store) GetEnterpriseByID(id uint) (*enterprisedomain.Enterprise, error) {
	var item enterprisedomain.Enterprise
	err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Store) ListEnterprisesByIDs(ids []uint) (map[uint]enterprisedomain.Enterprise, error) {
	out := make(map[uint]enterprisedomain.Enterprise, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	var items []enterprisedomain.Enterprise
	if err := s.db.Where("id IN ? AND deleted_at IS NULL", ids).Find(&items).Error; err != nil {
		return nil, err
	}
	for _, item := range items {
		out[item.ID] = item
	}
	return out, nil
}

func (s *Store) GetEnterpriseBySlug(slug string) (*enterprisedomain.Enterprise, error) {
	var item enterprisedomain.Enterprise
	err := s.db.Where("slug = ? AND deleted_at IS NULL", strings.ToLower(strings.TrimSpace(slug))).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &item, nil
}

func (s *Store) ListEnterprises(filter enterprisecontract.EnterpriseListFilter) ([]enterprisedomain.Enterprise, int64, error) {
	query := s.db.Model(&enterprisedomain.Enterprise{}).Where("deleted_at IS NULL")
	if filter.IsActive != nil {
		query = query.Where("is_active = ?", *filter.IsActive)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		like := "%" + strings.ToLower(search) + "%"
		subQuery := s.db.Model(&enterprisedomain.EnterpriseDomain{}).
			Select("enterprise_id").
			Where("deleted_at IS NULL AND LOWER(domain) LIKE ?", like)
		query = query.Where("LOWER(slug) LIKE ? OR LOWER(CAST(name_json AS TEXT)) LIKE ? OR id IN (?)", like, like, subQuery)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	var items []enterprisedomain.Enterprise
	if err := query.Order("sort_order DESC, id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (s *Store) GetEnterpriseStats(enterpriseIDs []uint, grantMonth string) (map[uint]enterprisecontract.EnterpriseStats, error) {
	result := make(map[uint]enterprisecontract.EnterpriseStats, len(enterpriseIDs))
	if len(enterpriseIDs) == 0 {
		return result, nil
	}
	for _, id := range enterpriseIDs {
		result[id] = enterprisecontract.EnterpriseStats{EnterpriseID: id}
	}

	type countRow struct {
		EnterpriseID uint
		Cnt          int64
	}

	var domainCounts []countRow
	if err := s.db.Model(&enterprisedomain.EnterpriseDomain{}).
		Select("enterprise_id, COUNT(*) AS cnt").
		Where("enterprise_id IN ? AND deleted_at IS NULL", enterpriseIDs).
		Group("enterprise_id").
		Scan(&domainCounts).Error; err != nil {
		return nil, err
	}
	for _, r := range domainCounts {
		st := result[r.EnterpriseID]
		st.DomainCount = r.Cnt
		result[r.EnterpriseID] = st
	}

	var memberCounts []countRow
	if err := s.db.Model(&enterprisedomain.UserEnterpriseVerification{}).
		Select("enterprise_id, COUNT(*) AS cnt").
		Where("enterprise_id IN ? AND status = ?", enterpriseIDs, enterprisedomain.VerificationStatusVerified).
		Group("enterprise_id").
		Scan(&memberCounts).Error; err != nil {
		return nil, err
	}
	for _, r := range memberCounts {
		st := result[r.EnterpriseID]
		st.VerifiedMemberCount = r.Cnt
		result[r.EnterpriseID] = st
	}

	var priceCounts []countRow
	if err := s.db.Model(&enterprisedomain.EnterpriseProductPrice{}).
		Select("enterprise_id, COUNT(*) AS cnt").
		Where("enterprise_id IN ? AND deleted_at IS NULL AND is_active = ?", enterpriseIDs, true).
		Group("enterprise_id").
		Scan(&priceCounts).Error; err != nil {
		return nil, err
	}
	for _, r := range priceCounts {
		st := result[r.EnterpriseID]
		st.PriceRuleCount = r.Cnt
		result[r.EnterpriseID] = st
	}

	var ruleCounts []countRow
	if err := s.db.Model(&enterprisedomain.EnterpriseCouponRule{}).
		Select("enterprise_id, COUNT(*) AS cnt").
		Where("enterprise_id IN ? AND deleted_at IS NULL AND is_active = ?", enterpriseIDs, true).
		Group("enterprise_id").
		Scan(&ruleCounts).Error; err != nil {
		return nil, err
	}
	for _, r := range ruleCounts {
		st := result[r.EnterpriseID]
		st.CouponRuleCount = r.Cnt
		result[r.EnterpriseID] = st
	}

	if grantMonth != "" {
		var grantCounts []countRow
		if err := s.db.Model(&enterprisedomain.EnterpriseCouponGrant{}).
			Select("enterprise_id, COUNT(*) AS cnt").
			Where("enterprise_id IN ? AND grant_month = ?", enterpriseIDs, grantMonth).
			Group("enterprise_id").
			Scan(&grantCounts).Error; err != nil {
			return nil, err
		}
		for _, r := range grantCounts {
			st := result[r.EnterpriseID]
			st.CurrentMonthGrants = r.Cnt
			result[r.EnterpriseID] = st
		}
	}

	return result, nil
}

func (s *Store) GetOverviewStats(grantMonth string) (enterprisecontract.OverviewStats, error) {
	var stats enterprisecontract.OverviewStats
	if err := s.db.Model(&enterprisedomain.Enterprise{}).
		Where("deleted_at IS NULL AND is_active = ?", true).
		Count(&stats.ActiveEnterpriseCount).Error; err != nil {
		return stats, err
	}
	if err := s.db.Model(&enterprisedomain.EnterpriseDomain{}).
		Where("deleted_at IS NULL AND is_active = ?", true).
		Count(&stats.ActiveDomainCount).Error; err != nil {
		return stats, err
	}
	if grantMonth != "" {
		if err := s.db.Model(&enterprisedomain.EnterpriseCouponGrant{}).
			Where("grant_month = ?", grantMonth).
			Count(&stats.CurrentMonthGrants).Error; err != nil {
			return stats, err
		}
	}
	if err := s.db.Model(&enterprisedomain.EnterpriseDomainRequest{}).
		Count(&stats.PendingDomainRequests).Error; err != nil {
		return stats, err
	}
	return stats, nil
}

// --- Domains ---

func (s *Store) ListDomainsByEnterprise(enterpriseID uint) ([]enterprisedomain.EnterpriseDomain, error) {
	var items []enterprisedomain.EnterpriseDomain
	err := s.db.Where("enterprise_id = ? AND deleted_at IS NULL", enterpriseID).
		Order("id ASC").
		Find(&items).Error
	return items, err
}

func (s *Store) ListDomainsByEnterpriseIDs(enterpriseIDs []uint) (map[uint][]enterprisedomain.EnterpriseDomain, error) {
	out := make(map[uint][]enterprisedomain.EnterpriseDomain, len(enterpriseIDs))
	if len(enterpriseIDs) == 0 {
		return out, nil
	}
	var items []enterprisedomain.EnterpriseDomain
	if err := s.db.Where("enterprise_id IN ? AND deleted_at IS NULL", enterpriseIDs).
		Order("id ASC").
		Find(&items).Error; err != nil {
		return nil, err
	}
	for _, item := range items {
		out[item.EnterpriseID] = append(out[item.EnterpriseID], item)
	}
	return out, nil
}

func (s *Store) GetDomainByID(id uint) (*enterprisedomain.EnterpriseDomain, error) {
	var item enterprisedomain.EnterpriseDomain
	err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &item, err
}

func (s *Store) GetDomainByName(domain string) (*enterprisedomain.EnterpriseDomain, error) {
	var item enterprisedomain.EnterpriseDomain
	err := s.db.Where("domain = ? AND deleted_at IS NULL", enterprisedomain.NormalizeDomain(domain)).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &item, err
}

func (s *Store) CreateDomain(d *enterprisedomain.EnterpriseDomain) error {
	// Clean any previously soft-deleted row for the same domain so uniqueIndex does not collide on re-add.
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Unscoped().
			Where("domain = ? AND deleted_at IS NOT NULL", d.Domain).
			Delete(&enterprisedomain.EnterpriseDomain{}).Error; err != nil {
			return err
		}
		return tx.Create(d).Error
	})
}

func (s *Store) UpdateDomain(d *enterprisedomain.EnterpriseDomain) error {
	return s.db.Save(d).Error
}

func (s *Store) DeleteDomain(id uint) error {
	now := time.Now()
	return s.db.Model(&enterprisedomain.EnterpriseDomain{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]any{"is_active": false, "deleted_at": &now, "updated_at": now}).Error
}

func (s *Store) FindMatchingActiveDomain(emailDomain string) (*enterprisedomain.EnterpriseDomain, *enterprisedomain.Enterprise, error) {
	candidates := enterprisedomain.DomainCandidateSuffixes(emailDomain)
	if len(candidates) == 0 {
		return nil, nil, nil
	}
	var domains []enterprisedomain.EnterpriseDomain
	if err := s.db.Where("domain IN ? AND is_active = ? AND deleted_at IS NULL", candidates, true).
		Find(&domains).Error; err != nil {
		return nil, nil, err
	}
	if len(domains) == 0 {
		return nil, nil, nil
	}
	byDomain := make(map[string]enterprisedomain.EnterpriseDomain, len(domains))
	for _, d := range domains {
		byDomain[enterprisedomain.NormalizeDomain(d.Domain)] = d
	}
	// Prefer most specific match first (exact domain before parent subdomain rules).
	for _, cand := range candidates {
		rule, ok := byDomain[cand]
		if !ok || !rule.MatchesDomain(emailDomain) {
			continue
		}
		ent, err := s.GetEnterpriseByID(rule.EnterpriseID)
		if err != nil {
			return nil, nil, err
		}
		if ent != nil && ent.IsActive {
			return &rule, ent, nil
		}
	}
	return nil, nil, nil
}

// --- Anonymous Unlisted Domain Requests ---

func (s *Store) IncrementDomainRequest(domain string, now time.Time) error {
	norm := enterprisedomain.NormalizeDomain(domain)
	if norm == "" {
		return nil
	}
	rec := enterprisedomain.EnterpriseDomainRequest{
		Domain:          norm,
		RequestCount:    1,
		LastRequestedAt: now,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	return s.db.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "domain"}},
		DoUpdates: clause.Assignments(map[string]any{
			"request_count":     gorm.Expr("request_count + 1"),
			"last_requested_at": now,
			"updated_at":        now,
		}),
	}).Create(&rec).Error
}

func (s *Store) ListDomainRequests(page, pageSize int) ([]enterprisedomain.EnterpriseDomainRequest, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	var total int64
	if err := s.db.Model(&enterprisedomain.EnterpriseDomainRequest{}).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []enterprisedomain.EnterpriseDomainRequest
	err := s.db.Order("request_count DESC, last_requested_at DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error
	return items, total, err
}

func (s *Store) DeleteDomainRequest(domain string) error {
	norm := enterprisedomain.NormalizeDomain(domain)
	if norm == "" {
		return nil
	}
	return s.db.Where("domain = ?", norm).Delete(&enterprisedomain.EnterpriseDomainRequest{}).Error
}

// --- Enterprise Product Prices ---

func (s *Store) ListPricesByEnterprise(enterpriseID uint) ([]enterprisedomain.EnterpriseProductPrice, error) {
	var items []enterprisedomain.EnterpriseProductPrice
	err := s.db.Where("enterprise_id = ? AND deleted_at IS NULL", enterpriseID).
		Order("product_id ASC, sku_id ASC").
		Find(&items).Error
	return items, err
}

func (s *Store) ListActivePricesByEnterprise(enterpriseID uint, now time.Time) ([]enterprisedomain.EnterpriseProductPrice, error) {
	var items []enterprisedomain.EnterpriseProductPrice
	err := s.db.Where("enterprise_id = ? AND deleted_at IS NULL AND is_active = ?", enterpriseID, true).
		Where("(starts_at IS NULL OR starts_at <= ?) AND (ends_at IS NULL OR ends_at >= ?)", now, now).
		Order("product_id ASC, sku_id ASC").
		Find(&items).Error
	return items, err
}

func (s *Store) UpsertPrices(enterpriseID uint, prices []enterprisedomain.EnterpriseProductPrice) error {
	if len(prices) == 0 {
		return nil
	}
	now := time.Now()
	return s.db.Transaction(func(tx *gorm.DB) error {
		for i := range prices {
			item := prices[i]
			item.EnterpriseID = enterpriseID
			item.UpdatedAt = now
			item.DeletedAt = nil
			var existing enterprisedomain.EnterpriseProductPrice
			err := tx.Unscoped().
				Where("enterprise_id = ? AND product_id = ? AND sku_id = ?", enterpriseID, item.ProductID, item.SKUID).
				First(&existing).Error
			if errors.Is(err, gorm.ErrRecordNotFound) {
				item.CreatedAt = now
				if err := tx.Create(&item).Error; err != nil {
					return err
				}
				continue
			}
			if err != nil {
				return err
			}
			if err := tx.Unscoped().Model(&enterprisedomain.EnterpriseProductPrice{}).
				Where("id = ?", existing.ID).
				Updates(map[string]any{
					"price_amount":  item.PriceAmount,
					"discount_rate": item.DiscountRate,
					"starts_at":     item.StartsAt,
					"ends_at":       item.EndsAt,
					"is_active":     item.IsActive,
					"deleted_at":    nil,
					"updated_at":    now,
				}).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Store) DeletePrice(enterpriseID, id uint) error {
	now := time.Now()
	res := s.db.Model(&enterprisedomain.EnterpriseProductPrice{}).
		Where("id = ? AND enterprise_id = ? AND deleted_at IS NULL", id, enterpriseID).
		Updates(map[string]any{"is_active": false, "deleted_at": &now, "updated_at": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return enterprisecontract.ErrPriceNotFound
	}
	return nil
}

// --- Coupon Rules & Grants ---

func (s *Store) ListCouponRulesByEnterprise(enterpriseID uint) ([]enterprisedomain.EnterpriseCouponRule, error) {
	var items []enterprisedomain.EnterpriseCouponRule
	err := s.db.Where("enterprise_id = ? AND deleted_at IS NULL", enterpriseID).
		Order("id ASC").
		Find(&items).Error
	return items, err
}

func (s *Store) ListActiveCouponRulesDue(grantDay int) ([]enterprisedomain.EnterpriseCouponRule, error) {
	var items []enterprisedomain.EnterpriseCouponRule
	err := s.db.Table("enterprise_coupon_rules").
		Select("enterprise_coupon_rules.*").
		Joins("JOIN enterprises ON enterprises.id = enterprise_coupon_rules.enterprise_id").
		Where("enterprise_coupon_rules.deleted_at IS NULL AND enterprise_coupon_rules.is_active = ?", true).
		Where("enterprises.deleted_at IS NULL AND enterprises.is_active = ?", true).
		Where("enterprise_coupon_rules.grant_day <= ?", grantDay).
		Order("enterprise_coupon_rules.id ASC").
		Find(&items).Error
	return items, err
}

func (s *Store) GetCouponRuleByID(id uint) (*enterprisedomain.EnterpriseCouponRule, error) {
	var item enterprisedomain.EnterpriseCouponRule
	err := s.db.Where("id = ? AND deleted_at IS NULL", id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &item, err
}

func (s *Store) CreateCouponRule(rule *enterprisedomain.EnterpriseCouponRule) error {
	return s.db.Create(rule).Error
}

func (s *Store) UpdateCouponRule(rule *enterprisedomain.EnterpriseCouponRule) error {
	return s.db.Save(rule).Error
}

func (s *Store) DeleteCouponRule(enterpriseID, id uint) error {
	now := time.Now()
	res := s.db.Model(&enterprisedomain.EnterpriseCouponRule{}).
		Where("id = ? AND enterprise_id = ? AND deleted_at IS NULL", id, enterpriseID).
		Updates(map[string]any{"is_active": false, "deleted_at": &now, "updated_at": now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return enterprisecontract.ErrCouponRuleNotFound
	}
	return nil
}

func (s *Store) HasGrantForMonth(ruleID uint, grantMonth, canonicalEmailHash string, userID uint, seq int) (bool, error) {
	var count int64
	err := s.db.Model(&enterprisedomain.EnterpriseCouponGrant{}).
		Where("rule_id = ? AND grant_month = ? AND seq = ? AND (canonical_work_email_hash = ? OR user_id = ?)",
			ruleID, grantMonth, seq, canonicalEmailHash, userID).
		Count(&count).Error
	return count > 0, err
}

func isUniqueConstraintErr(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique constraint") ||
		strings.Contains(msg, "duplicate key") ||
		strings.Contains(msg, "unique failed")
}

func (s *Store) CreateGrant(grant *enterprisedomain.EnterpriseCouponGrant) error {
	if err := s.db.Create(grant).Error; err != nil {
		if isUniqueConstraintErr(err) {
			return enterprisecontract.ErrGrantAlreadyExists
		}
		return err
	}
	return nil
}

func (s *Store) ListGrants(filter enterprisecontract.GrantListFilter) ([]enterprisedomain.EnterpriseCouponGrant, int64, error) {
	query := s.db.Model(&enterprisedomain.EnterpriseCouponGrant{})
	if filter.EnterpriseID > 0 {
		query = query.Where("enterprise_id = ?", filter.EnterpriseID)
	}
	if filter.RuleID > 0 {
		query = query.Where("rule_id = ?", filter.RuleID)
	}
	if filter.UserID > 0 {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if strings.TrimSpace(filter.GrantMonth) != "" {
		query = query.Where("grant_month = ?", strings.TrimSpace(filter.GrantMonth))
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	var items []enterprisedomain.EnterpriseCouponGrant
	err := query.Order("id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error
	return items, total, err
}

func (s *Store) ListGrantCouponIDsByEnterpriseMonth(enterpriseID uint, grantMonth string) ([]uint, error) {
	var ids []uint
	err := s.db.Model(&enterprisedomain.EnterpriseCouponGrant{}).
		Where("enterprise_id = ? AND grant_month = ?", enterpriseID, grantMonth).
		Pluck("coupon_id", &ids).Error
	return ids, err
}

func (s *Store) LookupRuleNamesByCouponIDs(couponIDs []uint) (map[uint]jsonmap.JSON, error) {
	out := make(map[uint]jsonmap.JSON, len(couponIDs))
	if len(couponIDs) == 0 {
		return out, nil
	}
	type row struct {
		CouponID uint
		NameJSON string
	}
	var rows []row
	err := s.db.Table("enterprise_coupon_grants").
		Select("enterprise_coupon_grants.coupon_id AS coupon_id, CAST(enterprise_coupon_rules.name_json AS TEXT) AS name_json").
		Joins("JOIN enterprise_coupon_rules ON enterprise_coupon_rules.id = enterprise_coupon_grants.rule_id").
		Where("enterprise_coupon_grants.coupon_id IN ?", couponIDs).
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if strings.TrimSpace(r.NameJSON) == "" {
			continue
		}
		var parsed jsonmap.JSON
		if unmarshalErr := json.Unmarshal([]byte(r.NameJSON), &parsed); unmarshalErr == nil {
			out[r.CouponID] = parsed
		}
	}
	return out, nil
}

// --- User Verifications ---

func (s *Store) GetVerificationByUserID(userID uint) (*enterprisedomain.UserEnterpriseVerification, error) {
	var item enterprisedomain.UserEnterpriseVerification
	err := s.db.Where("user_id = ?", userID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &item, err
}

func (s *Store) ListVerificationsByUserIDs(userIDs []uint) ([]enterprisedomain.UserEnterpriseVerification, error) {
	if len(userIDs) == 0 {
		return []enterprisedomain.UserEnterpriseVerification{}, nil
	}
	var items []enterprisedomain.UserEnterpriseVerification
	if err := s.db.Where("user_id IN ?", userIDs).Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Store) GetVerificationByID(id uint) (*enterprisedomain.UserEnterpriseVerification, error) {
	var item enterprisedomain.UserEnterpriseVerification
	err := s.db.Where("id = ?", id).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &item, err
}

func (s *Store) GetActiveVerificationByEmailHash(emailHash string) (*enterprisedomain.UserEnterpriseVerification, error) {
	var item enterprisedomain.UserEnterpriseVerification
	err := s.db.Where("active_email_hash = ? AND status = ?", emailHash, enterprisedomain.VerificationStatusVerified).
		First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &item, err
}

func (s *Store) SaveVerification(v *enterprisedomain.UserEnterpriseVerification) error {
	var err error
	if v.ID == 0 {
		err = s.db.Create(v).Error
	} else {
		err = s.db.Save(v).Error
	}
	if err != nil && isUniqueConstraintErr(err) {
		return enterprisecontract.ErrWorkEmailAlreadyBound
	}
	return err
}

func (s *Store) ListVerifications(filter enterprisecontract.VerificationListFilter) ([]enterprisedomain.UserEnterpriseVerification, int64, error) {
	query := s.db.Model(&enterprisedomain.UserEnterpriseVerification{})
	if filter.EnterpriseID > 0 {
		query = query.Where("enterprise_id = ?", filter.EnterpriseID)
	}
	if filter.UserID > 0 {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if strings.TrimSpace(filter.Status) != "" {
		query = query.Where("status = ?", strings.TrimSpace(filter.Status))
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	page := filter.Page
	if page < 1 {
		page = 1
	}
	pageSize := filter.PageSize
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 20
	}
	var items []enterprisedomain.UserEnterpriseVerification
	err := query.Order("id DESC").
		Offset((page - 1) * pageSize).
		Limit(pageSize).
		Find(&items).Error
	return items, total, err
}

func (s *Store) ListVerifiedUsersByEnterprise(enterpriseID uint, afterID uint, limit int) ([]enterprisedomain.UserEnterpriseVerification, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	now := time.Now()
	var items []enterprisedomain.UserEnterpriseVerification
	err := s.db.Where("enterprise_id = ? AND status = ? AND id > ?", enterpriseID, enterprisedomain.VerificationStatusVerified, afterID).
		Where("(expires_at IS NULL OR expires_at > ?)", now).
		Order("id ASC").
		Limit(limit).
		Find(&items).Error
	return items, err
}

func (s *Store) ListExpiredVerifications(now time.Time, limit int) ([]enterprisedomain.UserEnterpriseVerification, error) {
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	var items []enterprisedomain.UserEnterpriseVerification
	err := s.db.Where("status = ? AND expires_at IS NOT NULL AND expires_at <= ?", enterprisedomain.VerificationStatusVerified, now).
		Order("expires_at ASC").
		Limit(limit).
		Find(&items).Error
	return items, err
}
