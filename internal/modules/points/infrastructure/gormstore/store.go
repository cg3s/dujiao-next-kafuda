package gormstore

import (
	"errors"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"github.com/dujiao-next/internal/telegramidentity"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Freeze the legacy population once. After migration only a verified main-site
// registration or first email binding can make a member eligible.
func Migrate(db *gorm.DB) error {
	if err := db.AutoMigrate(domain.Models()...); err != nil {
		return err
	}
	var count int64
	if err := db.Model(&domain.Settings{}).Where("id=1").Count(&count).Error; err != nil || count > 0 {
		return err
	}
	cfg := domain.Settings{ID: 1, RegistrationPoints: 100}
	if err := db.Table("users").Select("COALESCE(MAX(id),0)").Scan(&cfg.LegacyMaxUserID).Error; err != nil {
		return err
	}
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(&cfg).Error
}

type Store struct {
	DB   *gorm.DB
	inTx bool
}

func (s *Store) Transaction(fn func(contract.Store) error) error {
	return s.DB.Transaction(func(tx *gorm.DB) error { return fn(&Store{DB: tx, inTx: true}) })
}

func (s *Store) locked(strength string) *gorm.DB {
	if s.inTx {
		return s.DB.Clauses(clause.Locking{Strength: strength})
	}
	return s.DB
}

func checkUpdate(res *gorm.DB, n int) error {
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected != int64(n) {
		return contract.ErrConflict
	}
	return nil
}

func missing(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return contract.ErrMissing
	}
	return err
}

func (s *Store) Settings() (domain.Settings, error) {
	var cfg domain.Settings
	result := s.locked("SHARE").Where("id = ?", 1).Limit(1).Find(&cfg)
	if result.Error == nil && result.RowsAffected == 0 {
		cfg.RegistrationPoints = 100
	}
	return cfg, result.Error
}

func (s *Store) SaveSettings(v *domain.Settings) error {
	v.ID = 1
	v.Version++
	// The migration seeds the singleton with version zero.
	return checkUpdate(s.DB.Model(&domain.Settings{}).Where("id = 1 AND version = ?", v.Version-1).
		Select("enabled", "registration_enabled", "registration_points", "admin_id", "version", "updated_at").Updates(v), 1)
}

func (s *Store) Campaigns(admin bool) ([]domain.Campaign, error) {
	rows := []domain.Campaign{}
	q := s.DB.Order("id DESC")
	if !admin {
		q = q.Where("enabled = ?", true)
	}
	err := q.Find(&rows).Error
	return rows, err
}

func (s *Store) Campaign(id uint) (domain.Campaign, error) {
	var row domain.Campaign
	err := s.locked("UPDATE").Where("id = ?", id).Take(&row).Error
	return row, missing(err)
}

func (s *Store) SaveCampaign(c *domain.Campaign) error {
	c.Version++
	if c.ID == 0 {
		return s.DB.Create(c).Error
	}
	return checkUpdate(s.DB.Model(&domain.Campaign{}).Where("id = ? AND version = ?", c.ID, c.Version-1).
		Select("name", "enabled", "starts_at", "ends_at", "cost", "per_user_limit", "version", "updated_at", "admin_id").Updates(c), 1)
}

func (s *Store) Stock(cid, uid uint) ([]contract.Stock, error) {
	var rows []contract.Stock
	q := s.DB.Model(&domain.Card{}).Select(`campaign_id, COUNT(*) AS total,
 SUM(CASE WHEN user_id <> 0 THEN 1 ELSE 0 END) AS issued,
 SUM(CASE WHEN user_id <> 0 AND user_id = ? THEN 1 ELSE 0 END) AS claimed`, uid)
	if cid != 0 {
		q = q.Where("campaign_id = ?", cid)
	}
	err := q.Group("campaign_id").Scan(&rows).Error
	return rows, err
}

func (s *Store) Import(batch *domain.Batch, cards []domain.Card) error {
	if err := s.DB.Create(batch).Error; err != nil {
		return err
	}
	for i := range cards {
		cards[i].BatchID = batch.ID
	}
	// Stay below the SQLite bind limit. The keyed digest is unique across
	// batches and campaigns, including previously issued codes.
	result := s.DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "digest"}}, DoNothing: true}).CreateInBatches(&cards, 100)
	if result.Error != nil {
		return result.Error
	}
	batch.Imported = int(result.RowsAffected)
	batch.Duplicates += len(cards) - batch.Imported
	return s.DB.Model(batch).Select("imported", "duplicates").Updates(batch).Error
}

type member struct {
	ID              uint
	Email           string
	EmailVerifiedAt *time.Time
	CreatedAt       time.Time
}

func (u member) valid() bool {
	return u.EmailVerifiedAt != nil && strings.TrimSpace(u.Email) != "" && !telegramidentity.IsPlaceholderEmail(u.Email)
}

func (s *Store) Account(uid uint) (domain.Account, bool, error) {
	var u member
	var a domain.Account
	// A user row exists even before the first credit. Lock it first so two
	// first-time grants cannot create different balances for a new account.
	err := s.locked("UPDATE").Table("users").Select("id,email,email_verified_at").
		Where("id = ? AND status = ? AND deleted_at IS NULL", uid, constants.UserStatusActive).Take(&u).Error
	if err != nil {
		return a, false, missing(err)
	}
	err = s.DB.Where("user_id = ?", uid).Limit(1).Find(&a).Error
	a.UserID = uid
	return a, u.valid(), err
}

// Candidates only includes registrations with proof of mailbox ownership.
// Legacy accounts created without OTP also have email_verified_at. Compare
// actual instants in Go, independent of SQLite timestamp offsets.
func (s *Store) Candidates(limit int) ([]uint, error) {
	var after uint
	ids := make([]uint, 0, limit)
	for len(ids) < limit {
		type candidate struct {
			ID              uint
			Email           string
			EmailVerifiedAt *time.Time
			CreatedAt       time.Time
			Proof           *time.Time
		}
		var rows []candidate
		err := s.DB.Table("users AS u").Select("u.id,u.email,u.email_verified_at,u.created_at,a.verified_at AS proof").
			Joins("LEFT JOIN points_accounts AS a ON a.user_id=u.id").
			Where("u.id > ? AND u.status=? AND u.deleted_at IS NULL AND u.email_verified_at IS NOT NULL AND (a.user_id IS NULL OR a.awarded = ?)", after, constants.UserStatusActive, false).
			Where("a.verified_at IS NOT NULL OR u.id <= (SELECT legacy_max_user_id FROM points_settings WHERE id=1)").Order("u.id ASC").Limit(500).Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		emails := make([]string, 0, len(rows))
		for _, r := range rows {
			if r.Proof == nil && r.EmailVerifiedAt != nil && r.EmailVerifiedAt.Equal(r.CreatedAt) {
				emails = append(emails, r.Email)
			}
		}
		type verification struct {
			Email                         string
			SentAt, VerifiedAt, ExpiresAt time.Time
		}
		var codes []verification
		if len(emails) > 0 {
			err = s.DB.Table("email_verify_codes").Select("email,sent_at,verified_at,expires_at").
				Where("email IN ? AND purpose = ? AND deleted_at IS NULL AND verified_at IS NOT NULL", emails, constants.VerifyPurposeRegister).Find(&codes).Error
			if err != nil {
				return nil, err
			}
		}
		verified := make(map[string][]time.Time)
		for _, v := range codes {
			if !v.SentAt.IsZero() && !v.VerifiedAt.Before(v.SentAt) && !v.VerifiedAt.After(v.ExpiresAt) {
				verified[v.Email] = append(verified[v.Email], v.VerifiedAt)
			}
		}
		for _, r := range rows {
			after = r.ID
			if strings.TrimSpace(r.Email) == "" || telegramidentity.IsPlaceholderEmail(r.Email) {
				continue
			}
			ok := r.Proof != nil
			if !ok && r.EmailVerifiedAt != nil && r.EmailVerifiedAt.Equal(r.CreatedAt) {
				for _, at := range verified[r.Email] {
					if d := r.CreatedAt.Sub(at); d >= 0 && d <= time.Minute {
						ok = true
						break
					}
				}
			}
			if ok {
				ids = append(ids, r.ID)
			}
			if len(ids) == limit {
				break
			}
		}
		if len(rows) < 500 {
			break
		}
	}
	return ids, nil
}

func (s *Store) Entry(uid uint, key string) (*domain.Entry, error) {
	var e domain.Entry
	r := s.DB.Where("user_id = ? AND event_key = ?", uid, key).Limit(1).Find(&e)
	if r.Error != nil || r.RowsAffected == 0 {
		return nil, r.Error
	}
	return &e, nil
}

func (s *Store) Record(a *domain.Account, e *domain.Entry) error {
	if e != nil {
		if err := checkUpdate(s.DB.Clauses(clause.OnConflict{DoNothing: true}).Create(e), 1); err != nil {
			return err
		}
	}
	return s.DB.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"balance", "awarded", "verified_at", "updated_at"})}).Create(a).Error
}

func (s *Store) Available(cid uint, n int) ([]domain.Card, error) {
	var cards []domain.Card
	err := s.locked("UPDATE").Where("campaign_id=? AND user_id=0 AND ledger_id=0", cid).Order("id ASC").Limit(n).Find(&cards).Error
	return cards, err
}

func (s *Store) Assign(ids []uint, entry *domain.Entry) error {
	return checkUpdate(s.DB.Model(&domain.Card{}).Where("campaign_id=? AND id IN ? AND user_id=0 AND ledger_id=0", entry.CampaignID, ids).
		UpdateColumns(map[string]any{"user_id": entry.UserID, "ledger_id": entry.ID}), len(ids))
}

func (s *Store) IssuedIDs(uid, entryID uint) ([]uint, error) {
	var ids []uint
	err := s.DB.Model(&domain.Card{}).Where("user_id=? AND ledger_id=?", uid, entryID).Order("id ASC").Pluck("id", &ids).Error
	return ids, err
}

func (s *Store) OwnedCard(uid, id uint) (domain.Card, error) {
	var row domain.Card
	err := s.DB.Where("id = ? AND user_id = ? AND user_id <> 0 AND ledger_id <> 0", id, uid).Take(&row).Error
	return row, missing(err)
}

func (s *Store) page(q *gorm.DB, f contract.Filter, alias string, user bool, rows any) (int64, error) {
	var total int64
	if f.CampaignID != 0 {
		q = q.Where(alias+".campaign_id = ?", f.CampaignID)
	}
	if user && f.UserID != 0 {
		q = q.Where(alias+".user_id = ?", f.UserID)
	}
	if err := q.Session(&gorm.Session{}).Count(&total).Error; err != nil {
		return 0, err
	}
	err := q.Order(alias + ".id DESC").Offset((f.Page - 1) * f.Size).Limit(f.Size).Find(rows).Error
	return total, err
}

func (s *Store) Batches(f contract.Filter) ([]domain.Batch, int64, error) {
	rows := []domain.Batch{}
	n, err := s.page(s.DB.Model(&domain.Batch{}), f, "points_batches", false, &rows)
	return rows, n, err
}

func (s *Store) Ledger(f contract.Filter) ([]domain.Entry, int64, error) {
	rows := []domain.Entry{}
	n, err := s.page(s.DB.Model(&domain.Entry{}), f, "points_ledger", true, &rows)
	return rows, n, err
}

func (s *Store) Redemptions(f contract.Filter) ([]contract.Redemption, int64, error) {
	rows := []contract.Redemption{}
	q := s.DB.Table("points_cards AS c").Joins("JOIN points_ledger AS e ON e.id = c.ledger_id AND e.user_id=c.user_id").
		Where("c.user_id <> 0").Select("c.id,c.user_id,c.campaign_id,e.name,e.created_at,(-e.amount / e.quantity) AS cost")
	n, err := s.page(q, f, "c", true, &rows)
	return rows, n, err
}
