package gormstore

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	lotterycontract "github.com/dujiao-next/internal/modules/lottery/contract"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	"github.com/dujiao-next/internal/persistence/gormutil"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Store struct {
	db *gorm.DB
}

func New(db *gorm.DB) *Store {
	return &Store{db: db}
}

func (s *Store) WithTx(tx *gorm.DB) *Store {
	if tx == nil {
		return s
	}
	return &Store{db: tx}
}

func (s *Store) Transaction(fn func(tx *gorm.DB) error) error {
	return s.db.Transaction(fn)
}

func (s *Store) GetCampaignByID(id uint) (*lotterydomain.Campaign, error) {
	var row lotterydomain.Campaign
	err := s.db.Where("id = ? AND deleted_at IS NULL", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	prizes, err := s.ListPrizesByCampaign(row.ID)
	if err != nil {
		return nil, err
	}
	row.Prizes = prizes
	return &row, nil
}

func (s *Store) GetCampaignBySlug(slug string) (*lotterydomain.Campaign, error) {
	var row lotterydomain.Campaign
	err := s.db.Where("slug = ? AND deleted_at IS NULL", strings.TrimSpace(slug)).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) ListCampaigns(filter lotterycontract.CampaignListFilter) ([]lotterydomain.Campaign, int64, error) {
	query := s.db.Model(&lotterydomain.Campaign{}).Where("deleted_at IS NULL")
	if st := strings.TrimSpace(filter.Status); st != "" {
		query = query.Where("status = ?", st)
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		query = query.Where("slug LIKE ? OR CAST(title_json AS TEXT) LIKE ?", like, like)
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
	if pageSize < 1 {
		pageSize = 20
	}
	var rows []lotterydomain.Campaign
	if err := query.Order("sort_order DESC, id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Store) activeCampaigns(now time.Time, entryOnly bool) ([]lotterydomain.Campaign, error) {
	query := s.db.Model(&lotterydomain.Campaign{}).
		Where("deleted_at IS NULL AND status = ?", lotterydomain.CampaignStatusActive).
		Order("sort_order DESC, id DESC")
	sqlite := gormutil.DialectName(s.db) == "sqlite"
	if !sqlite {
		query = query.Where("(starts_at IS NULL OR starts_at <= ?)", now).
			Where("(ends_at IS NULL OR ends_at >= ?)", now)
	}
	if entryOnly {
		query = query.Select("id", "status", "starts_at", "ends_at", "show_entry", "chance_expire_days")
		if !sqlite {
			query = query.Limit(1)
		}
	}
	var rows []lotterydomain.Campaign
	if err := query.Find(&rows).Error; err != nil {
		return nil, err
	}
	if sqlite {
		// SQLite compares offset-bearing timestamps as text. Compare instants
		// before selecting the highest priority campaign, just as Draw does.
		rows = slices.DeleteFunc(rows, func(c lotterydomain.Campaign) bool { return !c.IsRunning(now) })
	}
	return rows, nil
}

func (s *Store) GetActiveEntryCampaign(now time.Time) (*lotterydomain.Campaign, error) {
	rows, err := s.activeCampaigns(now, true)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (s *Store) ListActiveCampaigns(now time.Time) ([]lotterydomain.Campaign, error) {
	rows, err := s.activeCampaigns(now, false)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		prizes, pErr := s.ListPrizesByCampaign(rows[i].ID)
		if pErr != nil {
			return nil, pErr
		}
		rows[i].Prizes = prizes
	}
	return rows, nil
}

func (s *Store) CreateCampaignWithPrizes(campaign *lotterydomain.Campaign, prizes []lotterydomain.Prize) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		showEntry := campaign.ShowEntry
		if err := tx.Create(campaign).Error; err != nil {
			return err
		}
		// GORM replaces false with the column's true default on insert. Restore
		// the explicitly hidden entry before the campaign can become visible.
		if !showEntry {
			if err := tx.Model(campaign).UpdateColumn("show_entry", false).Error; err != nil {
				return err
			}
		}
		for i := range prizes {
			prizes[i].CampaignID = campaign.ID
			if err := tx.Create(&prizes[i]).Error; err != nil {
				return err
			}
		}
		campaign.Prizes = prizes
		return nil
	})
}

func (s *Store) UpdateCampaignWithPrizes(campaign *lotterydomain.Campaign, prizes []lotterydomain.Prize) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&lotterydomain.Campaign{}).Where("id = ? AND deleted_at IS NULL", campaign.ID).Updates(map[string]any{
			"slug":                  campaign.Slug,
			"title_json":            campaign.TitleJSON,
			"subtitle_json":         campaign.SubtitleJSON,
			"rules_json":            campaign.RulesJSON,
			"banner_url":            campaign.BannerURL,
			"status":                campaign.Status,
			"starts_at":             campaign.StartsAt,
			"ends_at":               campaign.EndsAt,
			"min_order_amount":      campaign.MinOrderAmount,
			"chances_per_order":     campaign.ChancesPerOrder,
			"order_step_amount":     campaign.OrderStepAmount,
			"max_chances_per_order": campaign.MaxChancesPerOrder,
			"daily_draw_limit":      campaign.DailyDrawLimit,
			"total_draw_limit":      campaign.TotalDrawLimit,
			"chance_expire_days":    campaign.ChanceExpireDays,
			"guarantee_after":       campaign.GuaranteeAfter,
			"show_entry":            campaign.ShowEntry,
			"sort_order":            campaign.SortOrder,
			"updated_at":            campaign.UpdatedAt,
		}).Error; err != nil {
			return err
		}

		var existing []lotterydomain.Prize
		if err := tx.Where("campaign_id = ?", campaign.ID).Order("slot_index ASC, id ASC").Find(&existing).Error; err != nil {
			return err
		}
		byID := make(map[uint]lotterydomain.Prize, len(existing))
		bySlot := make(map[int]lotterydomain.Prize, len(existing))
		for _, p := range existing {
			byID[p.ID] = p
			bySlot[p.SlotIndex] = p
		}

		saved := make([]lotterydomain.Prize, 0, len(prizes))
		keptIDs := make(map[uint]bool, len(prizes))
		for i := range prizes {
			p := prizes[i]
			p.CampaignID = campaign.ID
			var matched lotterydomain.Prize
			var hasMatch bool
			if p.ID > 0 {
				if old, ok := byID[p.ID]; ok {
					matched, hasMatch = old, true
				}
			} else if old, ok := bySlot[p.SlotIndex]; ok {
				matched, hasMatch = old, true
			}
			if hasMatch {
				p.ID = matched.ID
				p.IssuedCount = matched.IssuedCount
				p.CreatedAt = matched.CreatedAt
				if err := tx.Model(&lotterydomain.Prize{}).Where("id = ?", p.ID).Updates(map[string]any{
					"slot_index":          p.SlotIndex,
					"name_json":           p.NameJSON,
					"subtitle_json":       p.SubtitleJSON,
					"icon_url":            p.IconURL,
					"prize_type":          p.PrizeType,
					"reward_amount":       p.RewardAmount,
					"coupon_type":         p.CouponType,
					"coupon_min_amount":   p.CouponMinAmount,
					"coupon_max_discount": p.CouponMaxDiscount,
					"coupon_valid_days":   p.CouponValidDays,
					"weight":              p.Weight,
					"total_stock":         p.TotalStock,
					"per_user_limit":      p.PerUserLimit,
					"is_broadcast":        p.IsBroadcast,
					"is_highlight":        p.IsHighlight,
					"updated_at":          p.UpdatedAt,
				}).Error; err != nil {
					return err
				}
				keptIDs[p.ID] = true
				saved = append(saved, p)
			} else {
				p.ID = 0
				p.IssuedCount = 0
				if err := tx.Create(&p).Error; err != nil {
					return err
				}
				keptIDs[p.ID] = true
				saved = append(saved, p)
			}
		}
		for _, old := range existing {
			if !keptIDs[old.ID] {
				if err := tx.Where("id = ?", old.ID).Delete(&lotterydomain.Prize{}).Error; err != nil {
					return err
				}
			}
		}
		campaign.Prizes = saved
		return nil
	})
}

func (s *Store) SoftDeleteCampaign(id uint, now time.Time) error {
	return s.db.Model(&lotterydomain.Campaign{}).
		Where("id = ? AND deleted_at IS NULL", id).
		Updates(map[string]any{"deleted_at": now, "status": lotterydomain.CampaignStatusEnded, "updated_at": now}).Error
}

func (s *Store) GetCampaignStats(campaignIDs []uint) (map[uint]lotterycontract.CampaignStats, error) {
	result := make(map[uint]lotterycontract.CampaignStats, len(campaignIDs))
	if len(campaignIDs) == 0 {
		return result, nil
	}
	type drawRow struct {
		CampaignID uint
		TotalDraws int64
		Winners    int64
	}
	var drawRows []drawRow
	if err := s.db.Model(&lotterydomain.Record{}).
		Select("campaign_id, COUNT(*) AS total_draws, SUM(CASE WHEN prize_type <> ? THEN 1 ELSE 0 END) AS winners", lotterydomain.PrizeTypeThanks).
		Where("campaign_id IN ?", campaignIDs).
		Group("campaign_id").
		Scan(&drawRows).Error; err != nil {
		return nil, err
	}
	for _, r := range drawRows {
		st := result[r.CampaignID]
		st.TotalDraws = r.TotalDraws
		st.TotalWinners = r.Winners
		result[r.CampaignID] = st
	}
	type grantRow struct {
		CampaignID  uint
		TotalGrants int64
	}
	var grantRows []grantRow
	if err := s.db.Model(&lotterydomain.Grant{}).
		Select("campaign_id, COALESCE(SUM(total_chances - revoked_chances), 0) AS total_grants").
		Where("campaign_id IN ?", campaignIDs).
		Group("campaign_id").
		Scan(&grantRows).Error; err != nil {
		return nil, err
	}
	for _, r := range grantRows {
		st := result[r.CampaignID]
		st.TotalGrants = r.TotalGrants
		result[r.CampaignID] = st
	}
	return result, nil
}

func (s *Store) GetPrizeByID(id uint) (*lotterydomain.Prize, error) {
	var row lotterydomain.Prize
	err := s.db.Where("id = ?", id).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) ListPrizesByCampaign(campaignID uint) ([]lotterydomain.Prize, error) {
	var rows []lotterydomain.Prize
	if err := s.db.Where("campaign_id = ?", campaignID).Order("slot_index ASC, id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	return rows, nil
}

func (s *Store) CountAvailableCodesByPrizes(prizeIDs []uint) (map[uint]int64, error) {
	out := make(map[uint]int64, len(prizeIDs))
	if len(prizeIDs) == 0 {
		return out, nil
	}
	type row struct {
		PrizeID uint
		Cnt     int64
	}
	var rows []row
	if err := s.db.Model(&lotterydomain.PrizeCode{}).
		Select("prize_id, COUNT(*) AS cnt").
		Where("prize_id IN ? AND status = ?", prizeIDs, lotterydomain.CodeStatusAvailable).
		Group("prize_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.PrizeID] = r.Cnt
	}
	return out, nil
}

func (s *Store) ImportPrizeCodes(campaignID, prizeID uint, codes []string, now time.Time) (int, int, error) {
	imported := 0
	skipped := 0
	err := s.db.Transaction(func(tx *gorm.DB) error {
		for _, raw := range codes {
			code := strings.TrimSpace(raw)
			if code == "" {
				continue
			}
			item := lotterydomain.PrizeCode{
				CampaignID: campaignID,
				PrizeID:    prizeID,
				Code:       code,
				Status:     lotterydomain.CodeStatusAvailable,
				CreatedAt:  now,
				UpdatedAt:  now,
			}
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&item)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected > 0 {
				imported++
			} else {
				skipped++
			}
		}
		return nil
	})
	return imported, skipped, err
}

func (s *Store) ListPrizeCodes(filter lotterycontract.CodeListFilter) ([]lotterydomain.PrizeCode, int64, error) {
	query := s.db.Model(&lotterydomain.PrizeCode{}).Where("prize_id = ?", filter.PrizeID)
	if st := strings.TrimSpace(filter.Status); st != "" {
		query = query.Where("status = ?", st)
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
	if pageSize < 1 {
		pageSize = 20
	}
	var rows []lotterydomain.PrizeCode
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Store) DeleteUnclaimedPrizeCode(campaignID, prizeID, codeID uint) error {
	var row lotterydomain.PrizeCode
	err := s.db.Where("id = ? AND campaign_id = ? AND prize_id = ?", codeID, campaignID, prizeID).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return lotterycontract.ErrPrizeNotFound
	}
	if err != nil {
		return err
	}
	if row.Status != lotterydomain.CodeStatusAvailable {
		return lotterycontract.ErrCodeClaimed
	}
	return s.db.Where("id = ? AND status = ?", codeID, lotterydomain.CodeStatusAvailable).Delete(&lotterydomain.PrizeCode{}).Error
}

func (s *Store) CreateGrantIdempotent(grant *lotterydomain.Grant) (bool, error) {
	res := s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "campaign_id"}, {Name: "source"}, {Name: "source_ref"}},
		DoNothing: true,
	}).Create(grant)
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (s *Store) ReviewCampaignAvailable(now time.Time) (bool, error) {
	campaign, err := s.GetActiveEntryCampaign(now)
	return campaign != nil && campaign.ShowEntry, err
}

// GrantReview uses the caller's transaction. The review module enforces the
// once-per-parent-order rule across campaigns; the grant key guards retries.
func (s *Store) GrantReview(orderID, userID uint, orderNo string, chances int, now time.Time) (bool, error) {
	orderNo = strings.TrimSpace(orderNo)
	if orderID == 0 || userID == 0 || orderNo == "" || chances < 1 || chances > 10 {
		return false, lotterycontract.ErrGrantInvalid
	}
	now = now.UTC()
	campaign, err := s.GetActiveEntryCampaign(now)
	if err != nil || campaign == nil || !campaign.ShowEntry {
		return false, err
	}
	var expires *time.Time
	if campaign.ChanceExpireDays > 0 {
		expires = new(now.AddDate(0, 0, campaign.ChanceExpireDays))
	}
	return s.CreateGrantIdempotent(&lotterydomain.Grant{
		CampaignID: campaign.ID, UserID: userID, Source: lotterydomain.GrantSourceReview,
		SourceRef: fmt.Sprintf("order:%d", orderID), Remark: orderNo, TotalChances: chances,
		ExpiresAt: expires, CreatedAt: now, UpdatedAt: now,
	})
}

func orderGrantSources() []string {
	return []string{lotterydomain.GrantSourceOrder, lotterydomain.GrantSourceReview}
}

func (s *Store) RevokeUnusedOrderGrants(sourceRef string, now time.Time) (int64, error) {
	var totalRevoked int64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var grants []lotterydomain.Grant
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("source IN ? AND source_ref = ?", orderGrantSources(), sourceRef).
			Find(&grants).Error; err != nil {
			return err
		}
		for _, g := range grants {
			rem := g.Remaining()
			if rem <= 0 {
				continue
			}
			if err := tx.Model(&lotterydomain.Grant{}).Where("id = ?", g.ID).Updates(map[string]any{
				"revoked_chances": g.RevokedChances + rem,
				"updated_at":      now,
			}).Error; err != nil {
				return err
			}
			totalRevoked += int64(rem)
		}
		return nil
	})
	return totalRevoked, err
}

func (s *Store) ListGrantsByUser(userID, campaignID uint, page, pageSize int) ([]lotterydomain.Grant, int64, error) {
	query := s.db.Model(&lotterydomain.Grant{}).Where("user_id = ?", userID)
	if campaignID > 0 {
		query = query.Where("campaign_id = ?", campaignID)
	}
	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	var rows []lotterydomain.Grant
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Store) CountRemainingChances(campaignID, userID uint, now time.Time) (int, error) {
	total, _, err := s.CountEntryChances(campaignID, userID, "", now)
	return total, err
}

// Count both balances in one query so a concurrent draw cannot make the order
// balance exceed the user's total. Order grants store the paid order number in remark.
func (s *Store) CountEntryChances(campaignID, userID uint, orderNo string, now time.Time) (int, int, error) {
	const remaining = "total_chances - used_chances - revoked_chances"
	fields := "COALESCE(SUM(" + remaining + "), 0) AS total"
	var args []any
	if orderNo != "" {
		fields += ", COALESCE(SUM(CASE WHEN source IN ? AND remark = ? THEN " + remaining + " ELSE 0 END), 0) AS for_order"
		args = []any{orderGrantSources(), orderNo}
	}
	var counts struct{ Total, ForOrder int }
	err := s.db.Model(&lotterydomain.Grant{}).Select(fields, args...).
		Where("campaign_id = ? AND user_id = ?", campaignID, userID).
		Where("("+remaining+") > 0").
		Where("(expires_at IS NULL OR expires_at > ?)", now.UTC()).
		Scan(&counts).Error
	return counts.Total, counts.ForOrder, err
}

func (s *Store) ConsumeOneChance(campaignID, userID uint, now time.Time) (uint, error) {
	var grant lotterydomain.Grant
	err := s.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("campaign_id = ? AND user_id = ?", campaignID, userID).
		Where("(total_chances - used_chances - revoked_chances) > 0").
		Where("(expires_at IS NULL OR expires_at > ?)", now.UTC()).
		Order("CASE WHEN expires_at IS NULL THEN 1 ELSE 0 END ASC, expires_at ASC, id ASC").
		Take(&grant).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, lotterycontract.ErrNoChances
	}
	if err != nil {
		return 0, err
	}
	res := s.db.Model(&lotterydomain.Grant{}).
		Where("id = ? AND (total_chances - used_chances - revoked_chances) > 0", grant.ID).
		Updates(map[string]any{
			"used_chances": gorm.Expr("used_chances + 1"),
			"updated_at":   now,
		})
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		return 0, lotterycontract.ErrNoChances
	}
	return grant.ID, nil
}

func (s *Store) CountUserDraws(campaignID, userID uint, since *time.Time) (int64, error) {
	query := s.db.Model(&lotterydomain.Record{}).Where("campaign_id = ? AND user_id = ?", campaignID, userID)
	if since != nil {
		query = query.Where("created_at >= ?", *since)
	}
	var count int64
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) CountUserPrizeWins(campaignID, userID uint) (map[uint]int64, error) {
	out := make(map[uint]int64)
	type row struct {
		PrizeID uint
		Cnt     int64
	}
	var rows []row
	if err := s.db.Model(&lotterydomain.Record{}).
		Select("prize_id, COUNT(*) AS cnt").
		Where("campaign_id = ? AND user_id = ?", campaignID, userID).
		Group("prize_id").
		Scan(&rows).Error; err != nil {
		return nil, err
	}
	for _, r := range rows {
		out[r.PrizeID] = r.Cnt
	}
	return out, nil
}

func (s *Store) CountRecentConsecutiveThanks(campaignID, userID uint, limit int) (int, error) {
	if limit <= 0 {
		return 0, nil
	}
	var rows []lotterydomain.Record
	if err := s.db.Select("prize_type").
		Where("campaign_id = ? AND user_id = ?", campaignID, userID).
		Order("id DESC").
		Limit(limit).
		Find(&rows).Error; err != nil {
		return 0, err
	}
	consecutive := 0
	for _, r := range rows {
		if r.PrizeType != lotterydomain.PrizeTypeThanks {
			break
		}
		consecutive++
	}
	return consecutive, nil
}

func (s *Store) IncrementPrizeIssued(prizeID uint) (bool, error) {
	res := s.db.Model(&lotterydomain.Prize{}).
		Where("id = ? AND (total_stock < 0 OR issued_count < total_stock)", prizeID).
		UpdateColumn("issued_count", gorm.Expr("issued_count + 1"))
	if res.Error != nil {
		return false, res.Error
	}
	return res.RowsAffected > 0, nil
}

func (s *Store) ClaimPrizeCode(prizeID, userID uint, now time.Time) (*lotterydomain.PrizeCode, error) {
	var code lotterydomain.PrizeCode
	err := s.db.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("prize_id = ? AND status = ?", prizeID, lotterydomain.CodeStatusAvailable).
		Order("id ASC").
		Take(&code).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	res := s.db.Model(&lotterydomain.PrizeCode{}).
		Where("id = ? AND status = ?", code.ID, lotterydomain.CodeStatusAvailable).
		Updates(map[string]any{
			"status":             lotterydomain.CodeStatusClaimed,
			"claimed_by_user_id": userID,
			"claimed_at":         now,
			"updated_at":         now,
		})
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	code.Status = lotterydomain.CodeStatusClaimed
	code.ClaimedByUserID = &userID
	code.ClaimedAt = &now
	return &code, nil
}

func (s *Store) AttachPrizeCodeRecord(codeID, recordID uint) error {
	return s.db.Model(&lotterydomain.PrizeCode{}).
		Where("id = ?", codeID).
		Update("record_id", recordID).Error
}

func (s *Store) GetRecordByIdempotencyKey(userID uint, key string) (*lotterydomain.Record, error) {
	var row lotterydomain.Record
	err := s.db.Where("user_id = ? AND idempotency_key = ?", userID, key).Take(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &row, nil
}

func (s *Store) CreateRecord(record *lotterydomain.Record) error {
	return s.db.Create(record).Error
}

func (s *Store) UpdateRecordReward(record *lotterydomain.Record) error {
	return s.db.Model(&lotterydomain.Record{}).Where("id = ?", record.ID).Updates(map[string]any{
		"reward_code":   record.RewardCode,
		"wallet_txn_id": record.WalletTxnID,
		"coupon_id":     record.CouponID,
		"prize_code_id": record.PrizeCodeID,
		"status":        record.Status,
	}).Error
}

func (s *Store) ListRecords(filter lotterycontract.RecordListFilter) ([]lotterydomain.Record, int64, error) {
	query := s.db.Model(&lotterydomain.Record{})
	if filter.CampaignID > 0 {
		query = query.Where("campaign_id = ?", filter.CampaignID)
	}
	if filter.UserID > 0 {
		query = query.Where("user_id = ?", filter.UserID)
	}
	if pt := strings.TrimSpace(filter.PrizeType); pt != "" {
		query = query.Where("prize_type = ?", pt)
	}
	if kw := strings.TrimSpace(filter.Keyword); kw != "" {
		like := "%" + kw + "%"
		query = query.Where("record_no LIKE ? OR reward_code LIKE ?", like, like)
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
	if pageSize < 1 {
		pageSize = 20
	}
	var rows []lotterydomain.Record
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Store) ListRecentBroadcastRecords(campaignID uint, limit int) ([]lotterydomain.Record, error) {
	if limit <= 0 {
		limit = 20
	}
	var rows []lotterydomain.Record
	err := s.db.Where("campaign_id = ? AND is_broadcast = ? AND prize_type <> ?", campaignID, true, lotterydomain.PrizeTypeThanks).
		Order("id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

func (s *Store) ListBroadcastRecords(filter lotterycontract.PublicWinnerListFilter) ([]lotterydomain.Record, int64, error) {
	query := s.db.Model(&lotterydomain.Record{}).
		Where("campaign_id = ? AND is_broadcast = ? AND prize_type <> ?", filter.CampaignID, true, lotterydomain.PrizeTypeThanks)
	if pt := strings.TrimSpace(filter.PrizeType); pt != "" {
		query = query.Where("prize_type = ?", pt)
	}
	if len(filter.PrizeIDs) > 0 {
		query = query.Where("prize_id IN ?", filter.PrizeIDs)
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
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}
	var rows []lotterydomain.Record
	if err := query.Order("id DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&rows).Error; err != nil {
		return nil, 0, err
	}
	return rows, total, nil
}

func (s *Store) GetBroadcastSummary(campaignID uint, highlightPrizeIDs []uint) (lotterycontract.PublicWinnerSummary, error) {
	summary := lotterycontract.PublicWinnerSummary{
		ByPrizeType: map[string]int64{},
	}
	type typeCountRow struct {
		PrizeType string
		Cnt       int64
	}
	var rows []typeCountRow
	if err := s.db.Model(&lotterydomain.Record{}).
		Select("prize_type, COUNT(*) AS cnt").
		Where("campaign_id = ? AND is_broadcast = ? AND prize_type <> ?", campaignID, true, lotterydomain.PrizeTypeThanks).
		Group("prize_type").
		Scan(&rows).Error; err != nil {
		return summary, err
	}
	for _, r := range rows {
		summary.ByPrizeType[r.PrizeType] = r.Cnt
		summary.TotalCount += r.Cnt
	}
	if len(highlightPrizeIDs) > 0 {
		var hiCount int64
		if err := s.db.Model(&lotterydomain.Record{}).
			Where("campaign_id = ? AND is_broadcast = ? AND prize_type <> ? AND prize_id IN ?", campaignID, true, lotterydomain.PrizeTypeThanks, highlightPrizeIDs).
			Count(&hiCount).Error; err != nil {
			return summary, err
		}
		summary.HighlightCount = hiCount
	}
	return summary, nil
}

var _ lotterycontract.Store = (*Store)(nil)
