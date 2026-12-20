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
	return db.Transaction(func(tx *gorm.DB) error {
		if err := seedSettings(tx); err != nil {
			return err
		}
		var cfg domain.Settings
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&cfg, 1).Error; err != nil {
			return err
		}
		if cfg.EarningRules != nil {
			return nil
		}
		cfg.EarningRules = domain.DefaultRules()
		if err := tx.Model(&cfg).Select("earning_rules").Updates(&cfg).Error; err != nil {
			return err
		}
		return saveRevision(tx, &cfg)
	})
}

func seedSettings(db *gorm.DB) error {
	var cfg domain.Settings
	result := db.Where("id = 1").Limit(1).Find(&cfg)
	if result.Error != nil || cfg.LegacyMaxIdentityID != nil {
		return result.Error
	}
	// OAuth signups started recording proof later than email signups. Freeze
	// their own cutoff once, including identities created between releases.
	var maxIdentityID uint
	if err := db.Table("user_oauth_identities").Select("COALESCE(MAX(id),0)").Scan(&maxIdentityID).Error; err != nil {
		return err
	}
	if result.RowsAffected != 0 {
		return db.Model(&domain.Settings{}).Where("id = 1 AND legacy_max_identity_id IS NULL").
			UpdateColumn("legacy_max_identity_id", maxIdentityID).Error
	}
	cfg = domain.Settings{ID: 1, RegistrationPoints: 100, LegacyMaxIdentityID: &maxIdentityID}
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
	return s.DB.Transaction(func(tx *gorm.DB) error {
		if err := checkUpdate(tx.Model(&domain.Settings{}).Where("id = 1 AND version = ?", v.Version-1).
			Select("enabled", "registration_enabled", "registration_points", "earning_rules", "admin_id", "version", "updated_at").Updates(v), 1); err != nil {
			return err
		}
		return saveRevision(tx, v)
	})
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
		Select("name", "image_url", "enabled", "starts_at", "ends_at", "cost", "per_user_limit", "version", "updated_at", "admin_id").Updates(c), 1)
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
	Social          bool
}

func (u member) valid() bool {
	return u.Social || u.EmailVerifiedAt != nil && strings.TrimSpace(u.Email) != "" && !telegramidentity.IsPlaceholderEmail(u.Email)
}

// The binding is written by the server after provider verification. A Telegram
// placeholder or an email that looks like a Google address is never enough.
func (s *Store) socialIdentity() *gorm.DB {
	return s.DB.Table("user_oauth_identities AS oi").Select("1").
		Where("oi.user_id = u.id AND oi.provider IN ? AND TRIM(oi.provider_user_id) <> '' AND oi.auth_at IS NOT NULL",
			[]string{constants.UserOAuthProviderGoogle, constants.UserOAuthProviderTelegram})
}

func (s *Store) Account(uid uint) (domain.Account, bool, error) {
	var u member
	var a domain.Account
	// A user row exists even before the first credit. Lock it first so two
	// first-time grants cannot create different balances for a new account.
	err := s.locked("UPDATE").Table("users AS u").
		Select("u.id,u.email,u.email_verified_at,EXISTS (?) AS social", s.socialIdentity()).
		Where("u.id = ? AND u.status = ? AND u.deleted_at IS NULL", uid, constants.UserStatusActive).Take(&u).Error
	if err != nil {
		return a, false, missing(err)
	}
	err = s.DB.Where("user_id = ?", uid).Limit(1).Find(&a).Error
	a.UserID = uid
	return a, u.valid(), err
}

// For older social registrations require a successful sign-in too: a
// channel-provisioned Telegram identity alone is not a storefront login.
// Invite completion was logged as web, independently of the provider.
func (s *Store) socialBackfillProof() *gorm.DB {
	return s.socialIdentity().
		Where(`a.verified_at IS NOT NULL OR (
			oi.id <= (SELECT legacy_max_identity_id FROM points_settings WHERE id = 1)
			AND EXISTS (SELECT 1 FROM user_login_logs AS l
			WHERE l.user_id = oi.user_id AND l.status = ? AND COALESCE(l.fail_reason, '') = ''
			AND (l.login_source = oi.provider OR (u.invite_code_id IS NOT NULL AND l.login_source = ?))))`,
			constants.LoginLogStatusSuccess, constants.LoginLogSourceWeb)
}

// Email signups without OTP also have email_verified_at. Compare actual
// instants in Go, independent of SQLite timestamp offsets.
func (s *Store) Candidates(limit int) ([]uint, error) {
	var after uint
	ids := make([]uint, 0, limit)
	for len(ids) < limit {
		type candidate struct {
			Member      member `gorm:"embedded"`
			Proof       *time.Time
			LegacyEmail bool
		}
		var rows []candidate
		err := s.DB.Table("users AS u").
			Select(`u.id,u.email,u.email_verified_at,u.created_at,a.verified_at AS proof,
				u.id <= (SELECT legacy_max_user_id FROM points_settings WHERE id=1) AS legacy_email,
				EXISTS (?) AS social`, s.socialBackfillProof()).
			Joins("LEFT JOIN points_accounts AS a ON a.user_id=u.id").
			Where("u.id > ? AND u.status=? AND u.deleted_at IS NULL AND (a.user_id IS NULL OR a.awarded = ?)", after, constants.UserStatusActive, false).
			Order("u.id ASC").Limit(500).Scan(&rows).Error
		if err != nil {
			return nil, err
		}
		emails := make([]string, 0, len(rows))
		for _, r := range rows {
			u := r.Member
			if r.LegacyEmail && !u.Social && r.Proof == nil && u.EmailVerifiedAt != nil && u.EmailVerifiedAt.Equal(u.CreatedAt) {
				emails = append(emails, u.Email)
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
			u := r.Member
			after = u.ID
			if !u.valid() {
				continue
			}
			ok := r.Proof != nil || u.Social
			if !ok && r.LegacyEmail && u.EmailVerifiedAt != nil && u.EmailVerifiedAt.Equal(u.CreatedAt) {
				for _, at := range verified[u.Email] {
					if d := u.CreatedAt.Sub(at); d >= 0 && d <= time.Minute {
						ok = true
						break
					}
				}
			}
			if ok {
				ids = append(ids, u.ID)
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
		DoUpdates: clause.AssignmentColumns([]string{"balance", "debt", "has_activity", "awarded", "verified_at", "updated_at"})}).Create(a).Error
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
