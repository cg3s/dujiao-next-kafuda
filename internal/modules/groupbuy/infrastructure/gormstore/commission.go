package gormstore

import (
	"encoding/json"
	"github.com/dujiao-next/internal/constants"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"strings"
	"time"
)

type profile struct {
	ID, UserID    uint
	AffiliateCode string
}
type affiliateConfig struct {
	Enabled bool            `json:"enabled"`
	Rate    decimal.Decimal `json:"commission_rate"`
	Days    int             `json:"confirm_days"`
}

func config(db *gorm.DB) (affiliateConfig, error) {
	var cfg affiliateConfig
	var row struct{ Value string }
	if e := db.Table("settings").Select("value_json AS value").Where("key=?", constants.SettingKeyAffiliateConfig).Limit(1).Find(&row).Error; e != nil {
		return cfg, e
	}
	if row.Value != "" {
		if e := json.Unmarshal([]byte(row.Value), &cfg); e != nil {
			return cfg, e
		}
	}
	return cfg, nil
}
func attribution(db *gorm.DB, c app.Command, g d.Group, in *d.Intent) (string, error) {
	cfg, e := config(db)
	if e != nil || !cfg.Enabled {
		return "", e
	}
	profiles := func() *gorm.DB {
		return db.Table("affiliate_profiles").Select("id,user_id,affiliate_code").Where("status=? AND deleted_at IS NULL", constants.AffiliateProfileStatusActive)
	}
	var prior profile
	if c.Form.Visitor != "" {
		last := db.Table("affiliate_clicks").Select("affiliate_profile_id").Where("visitor_key=? AND created_at>=?", c.Form.Visitor, c.Now.Add(-30*24*time.Hour)).Order("created_at DESC,id DESC").Limit(1)
		if err := profiles().Where("id IN (?)", last).Limit(1).Find(&prior).Error; err != nil {
			return "", err
		}
	}
	if prior.ID == 0 && c.Form.Affiliate != "" {
		if err := profiles().Where("affiliate_code=?", strings.TrimSpace(c.Form.Affiliate)).Limit(1).Find(&prior).Error; err != nil {
			return "", err
		}
	}
	if prior.ID != 0 && (prior.UserID != g.LeaderID || in.Public) {
		return "", d.ErrSource
	}
	if in.Public {
		return "", nil
	}
	var p profile
	if err := profiles().Where("user_id=?", g.LeaderID).Limit(1).Find(&p).Error; err != nil {
		return "", err
	}
	if in.AcceptedAt != nil && in.ProfileID != p.ID {
		return "", d.ErrSource
	}
	if p.ID > 0 && c.Form.Visitor != "" && len(c.Form.Visitor) <= 128 && in.AcceptedAt == nil && prior.ID == 0 {
		if err := db.Table("affiliate_clicks").Create(map[string]any{"affiliate_profile_id": p.ID, "visitor_key": c.Form.Visitor, "landing_path": "/promotions/team", "created_at": c.Now}).Error; err != nil {
			return "", err
		}
	}
	in.ProfileID = p.ID
	return p.AffiliateCode, nil
}

func commissionTerms(db *gorm.DB, sku uint, goods int64) (int64, int64, int, error) {
	cfg, e := config(db)
	if e != nil || !cfg.Enabled {
		return 0, 0, 0, e
	}
	var v struct{ SKU, Product *decimal.Decimal }
	if e := db.Table("product_skus s").Select("s.affiliate_rate_percent AS sku,p.affiliate_rate_percent AS product").Joins("JOIN products p ON p.id=s.product_id").Where("s.id=?", sku).Take(&v).Error; e != nil {
		return 0, 0, 0, e
	}
	rate := cfg.Rate
	if v.Product != nil {
		rate = *v.Product
	}
	if v.SKU != nil {
		rate = *v.SKU
	}
	if rate.IsNegative() || rate.GreaterThan(decimal.NewFromInt(100)) || cfg.Days < 0 || cfg.Days > 3650 {
		return 0, 0, 0, d.ErrReview
	}
	return fen(rate), fen(decimal.New(goods, -2).Mul(rate.Round(2)).Shift(-2)), cfg.Days, nil
}

// Checked before every ordinary paid-order commission attempt. A released
// member is also handled here: its original rate is frozen, never recomputed.
func (s *Store) BlocksCommission(order uint) (bool, error) {
	var count int64
	e := s.DB.Model(&d.Member{}).Where("role=? AND (order_id=? OR child_id=?)", "member", order, order).Count(&count).Error
	return count > 0, e
}
func releaseCommission(tx *gorm.DB, m *d.Member, v evidence, now time.Time) error {
	if v.PaidAt == nil || v.refund || m.ProfileID == 0 || m.CommissionAmount <= 0 {
		m.Commission = "void"
		return nil
	}
	if v.hold || v.commission > 0 || v.AffiliateProfileID == nil || *v.AffiliateProfileID != m.ProfileID {
		m.Commission = "review"
		return nil
	}
	var n int64
	if e := tx.Table("affiliate_profiles").Where("id=? AND status=? AND deleted_at IS NULL", m.ProfileID, constants.AffiliateProfileStatusActive).Count(&n).Error; e != nil {
		return e
	}
	if n != 1 {
		m.Commission = "review"
		return nil
	}
	at := v.PaidAt.AddDate(0, 0, m.ConfirmDays)
	row := map[string]any{"affiliate_profile_id": m.ProfileID, "order_id": m.OrderID, "commission_type": constants.AffiliateCommissionTypeOrder, "base_amount": d.Yuan(m.Base), "rate_percent": d.Yuan(m.Rate), "commission_amount": d.Yuan(m.CommissionAmount), "status": constants.AffiliateCommissionStatusPendingConfirm, "confirm_at": at, "created_at": now, "updated_at": now}
	if !at.After(now) {
		row["status"] = constants.AffiliateCommissionStatusAvailable
		row["available_at"] = at
	}
	if e := tx.Table("affiliate_commissions").Create(row).Error; e != nil {
		return e
	}
	m.Commission = "released"
	return nil
}
