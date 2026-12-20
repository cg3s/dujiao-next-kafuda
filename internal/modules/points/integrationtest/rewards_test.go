package integrationtest

import (
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	affiliate "github.com/dujiao-next/internal/modules/affiliate/domain"
	auditlogdomain "github.com/dujiao-next/internal/modules/auditlog/domain"
	enterprise "github.com/dujiao-next/internal/modules/enterprise/domain"
	groupbuy "github.com/dujiao-next/internal/modules/groupbuy/domain"
	emailverificationdomain "github.com/dujiao-next/internal/modules/identity/emailverification/domain"
	externalidentitydomain "github.com/dujiao-next/internal/modules/identity/externalidentity/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	lottery "github.com/dujiao-next/internal/modules/lottery/domain"
	order "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/modules/points/application"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"github.com/dujiao-next/internal/modules/points/infrastructure/gormstore"
	review "github.com/dujiao-next/internal/modules/review/domain"
	wallet "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/telegramidentity"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func openRewardsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	require.NoError(t, db.AutoMigrate(&userdomain.User{}, &emailverificationdomain.Code{}, &externalidentitydomain.Identity{}, &auditlogdomain.UserLoginLog{}))
	require.NoError(t, db.AutoMigrate(&order.Order{}, &wallet.RechargeOrder{}, &wallet.Transaction{}, &affiliate.Profile{}, &affiliate.Commission{}, &review.Review{}, &enterprise.UserEnterpriseVerification{}, &groupbuy.Group{}, &groupbuy.Member{}, &lottery.Record{}, &lottery.Grant{}))
	return db
}

func newRewardsDB(t *testing.T) *gorm.DB {
	t.Helper()
	db := openRewardsDB(t)
	require.NoError(t, db.AutoMigrate(domain.Models()...))
	require.NoError(t, db.Create(&domain.Settings{
		ID: 1, Enabled: true, RegistrationEnabled: true, RegistrationPoints: 100, Version: 1, LegacyMaxUserID: 20,
	}).Error)
	return db
}

func TestPointsBackfillMigrationFreezesLegacyPopulation(t *testing.T) {
	db := openRewardsDB(t)
	old := rewardUser(20)
	require.NoError(t, db.Create(&old).Error)
	require.NoError(t, gormstore.Migrate(db))
	newer := rewardUser(21)
	require.NoError(t, db.Create(&newer).Error)
	require.NoError(t, gormstore.Migrate(db))
	var cfg domain.Settings
	require.NoError(t, db.First(&cfg, 1).Error)
	require.Equal(t, old.ID, cfg.LegacyMaxUserID)
	require.False(t, cfg.Enabled)
	require.False(t, cfg.RegistrationEnabled)
}

func rewardUser(id uint) userdomain.User {
	created := time.Date(2026, 1, 1, 12, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	return userdomain.User{
		ID: id, Email: fmt.Sprintf("member%d@example.test", id), Status: constants.UserStatusActive,
		CreatedAt: created, EmailVerifiedAt: &created,
	}
}

func addSocialIdentity(t *testing.T, db *gorm.DB, userID uint, provider string) externalidentitydomain.Identity {
	t.Helper()
	now := time.Now().UTC()
	identity := externalidentitydomain.Identity{
		UserID: userID, Provider: provider, ProviderUserID: fmt.Sprint(userID), AuthAt: &now,
	}
	require.NoError(t, db.Create(&identity).Error)
	return identity
}

func TestSocialSignupRedemptionAndEmailBindingShareOneReward(t *testing.T) {
	db, s, campaign := setupPoints(t)
	_, err := s.Import(8, campaign.ID, []string{"demo-one", "demo-two"})
	require.NoError(t, err)
	for i, provider := range []string{constants.UserOAuthProviderTelegram, constants.UserOAuthProviderGoogle} {
		u := rewardUser(uint(200 + i))
		if provider == constants.UserOAuthProviderTelegram {
			u.Email = telegramidentity.BuildPlaceholderEmail(fmt.Sprint(u.ID))
			u.EmailVerifiedAt = nil
		}
		require.NoError(t, db.Create(&u).Error)
		if u.EmailVerifiedAt == nil {
			require.ErrorIs(t, s.RewardVerifiedUser(u.ID), contract.ErrEmail)
		}
		addSocialIdentity(t, db, u.ID, provider)
		require.NoError(t, s.RewardVerifiedUser(u.ID))
		before, err := s.Overview(u.ID)
		require.NoError(t, err)
		require.True(t, before.Verified)
		require.True(t, before.RegistrationAwarded)
		require.EqualValues(t, 500, before.Balance)
		_, err = s.Redeem(u.ID, campaign.ID, purchase(1, "social-buyer", campaign.Version))
		require.NoError(t, err)
		if u.EmailVerifiedAt == nil {
			var saved userdomain.User
			require.NoError(t, db.First(&saved, u.ID).Error)
			require.Nil(t, saved.EmailVerifiedAt)
			require.NoError(t, db.Model(&u).Updates(map[string]any{
				"email": "new@example.test", "email_verified_at": time.Now(),
			}).Error)
		}
		require.NoError(t, s.RewardVerifiedUser(u.ID))
		after, err := s.Overview(u.ID)
		require.NoError(t, err)
		require.EqualValues(t, 400, after.Balance)
	}
}

func TestSocialBackfillUsesFrozenIdentityCutoffAndSignInProof(t *testing.T) {
	// Existing installation: the email cutoff predates the OAuth fix.
	db := newRewardsDB(t)
	s := application.New(&gormstore.Store{DB: db}, "test-key")
	for id := uint(21); id <= 30; id++ {
		if id == 30 {
			require.NoError(t, gormstore.Migrate(db))
		}
		u := rewardUser(id)
		provider := constants.UserOAuthProviderTelegram
		if id == 22 {
			provider = constants.UserOAuthProviderGoogle
		} else {
			u.Email = telegramidentity.BuildPlaceholderEmail(fmt.Sprint(id))
			u.EmailVerifiedAt = nil
		}
		if id == 23 {
			invite := uint(3)
			u.InviteCodeID = &invite
		}
		if id == 29 {
			u.Status = constants.UserStatusDisabled
		}
		require.NoError(t, db.Create(&u).Error)
		identity := addSocialIdentity(t, db, u.ID, provider)
		log := auditlogdomain.UserLoginLog{UserID: id, Email: u.Email, LoginSource: provider, Status: constants.LoginLogStatusSuccess}
		switch id {
		case 23:
			log.LoginSource = constants.LoginLogSourceWeb // invite completion
		case 24:
			continue // only channel provisioning, no sign-in
		case 25:
			log.Status = constants.LoginLogStatusFailed
		case 26:
			require.NoError(t, db.Model(&identity).Update("auth_at", nil).Error)
		case 27:
			require.NoError(t, db.Model(&identity).Update("provider", "unsupported").Error)
		case 28:
			log.LoginSource = constants.LoginLogSourceGoogle // wrong provider
		}
		require.NoError(t, db.Create(&log).Error)
	}
	require.NoError(t, gormstore.Migrate(db))
	cfg, err := s.Settings()
	require.NoError(t, err)
	require.EqualValues(t, 20, cfg.LegacyMaxUserID)
	require.NotNil(t, cfg.LegacyMaxIdentityID)
	require.EqualValues(t, 9, *cfg.LegacyMaxIdentityID)
	p, err := s.PreviewBackfill(7)
	require.NoError(t, err)
	require.Equal(t, 3, p.Count)
	require.EqualValues(t, 300, p.Total)
	_, err = s.Backfill(7, p.Token)
	require.NoError(t, err)
	var ids []uint
	require.NoError(t, db.Model(&domain.Entry{}).Order("user_id").Pluck("user_id", &ids).Error)
	require.Equal(t, []uint{21, 22, 23}, ids)
	require.NoError(t, s.RewardVerifiedUser(21))
	view, err := s.Overview(21)
	require.NoError(t, err)
	require.True(t, view.Verified)
	require.EqualValues(t, 100, view.Balance)
	p, err = s.PreviewBackfill(7)
	require.NoError(t, err)
	require.Zero(t, p.Count)
}

func TestTelegramSignupWhileDisabledNeedsExplicitBackfill(t *testing.T) {
	db := openRewardsDB(t)
	require.NoError(t, gormstore.Migrate(db))
	s := application.New(&gormstore.Store{DB: db}, "test-key")
	u := rewardUser(1)
	u.Email, u.EmailVerifiedAt = telegramidentity.BuildPlaceholderEmail("1"), nil
	require.NoError(t, db.Create(&u).Error)
	addSocialIdentity(t, db, 1, constants.UserOAuthProviderTelegram)
	require.NoError(t, s.RewardVerifiedUser(1))
	cfg, err := s.Settings()
	require.NoError(t, err)
	cfg.Enabled, cfg.RegistrationEnabled = true, true
	_, err = s.SaveSettings(7, cfg)
	require.NoError(t, err)
	require.NoError(t, s.RewardVerifiedUser(1))
	view, err := s.Overview(1)
	require.NoError(t, err)
	require.Zero(t, view.Balance)
	p, err := s.PreviewBackfill(7)
	require.NoError(t, err)
	require.Equal(t, 1, p.Count)
	_, err = s.Backfill(7, p.Token)
	require.NoError(t, err)
}

func TestPointsRewardVerifiedUserConcurrent(t *testing.T) {
	db := newRewardsDB(t)
	svc := application.New(&gormstore.Store{DB: db}, "test-key")
	u := rewardUser(21)
	require.NoError(t, db.Create(&u).Error)

	const n = 16
	start := make(chan struct{})
	results := make(chan error, n)
	for range n {
		go func() {
			<-start
			results <- svc.RewardVerifiedUser(u.ID)
		}()
	}
	close(start)
	for range n {
		require.NoError(t, <-results)
	}

	var a domain.Account
	require.NoError(t, db.Where("user_id = ?", u.ID).Take(&a).Error)
	require.NotNil(t, a.VerifiedAt)
	require.True(t, a.Awarded)
	require.EqualValues(t, 100, a.Balance)
	var entries []domain.Entry
	require.NoError(t, db.Find(&entries).Error)
	require.Len(t, entries, 1)
	require.Equal(t, u.ID, entries[0].UserID)
	require.Equal(t, domain.Registration, entries[0].Kind)
	require.EqualValues(t, 100, entries[0].Amount)
	require.Equal(t, a.Balance, entries[0].Balance)
	preview, err := svc.PreviewBackfill(7)
	require.NoError(t, err)
	require.Zero(t, preview.Count)
}

func TestPointsBackfillLegacyVerification(t *testing.T) {
	db := newRewardsDB(t)
	svc := application.New(&gormstore.Store{DB: db}, "test-key")
	for _, id := range []uint{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 20, 21} {
		u := rewardUser(id)
		// SQLite may store an offset for the user and UTC for the OTP.
		verified := u.CreatedAt.UTC().Add(-time.Second)
		code := emailverificationdomain.Code{
			Email: u.Email, Purpose: constants.VerifyPurposeRegister, Code: "123456",
			SentAt: verified.Add(-2 * time.Minute), VerifiedAt: &verified, ExpiresAt: verified.Add(5 * time.Minute),
		}
		switch id {
		case 1: // 正常注册，两个验证码记录也只能领一次。
			duplicate := code
			require.NoError(t, db.Create(&duplicate).Error)
		case 2: // 免验证注册也会写入 email_verified_at。
			require.NoError(t, db.Create(&u).Error)
			continue
		case 3:
			code.VerifiedAt = nil
		case 4:
			code.Purpose = constants.VerifyPurposeReset
		case 5:
			code.DeletedAt = &verified
		case 6:
			code.ExpiresAt = verified.Add(-time.Second)
		case 7:
			code.SentAt = verified.Add(time.Second)
		case 8:
			verified = u.CreatedAt.Add(-61 * time.Second)
		case 9:
			verified = u.CreatedAt.Add(time.Second)
		case 10:
			u.Status = constants.UserStatusDisabled
		case 11:
			u.DeletedAt = &verified
		case 12:
			u.EmailVerifiedAt = nil
		case 13:
			u.Email = telegramidentity.BuildPlaceholderEmail("13")
			code.Email = u.Email
		case 14:
			changed := u.CreatedAt.Add(time.Hour)
			u.EmailVerifiedAt = &changed
		case 20: // 迁移时的最后一个老会员，验证码恰好提前一分钟核销。
			verified = u.CreatedAt.UTC().Add(-time.Minute)
		case 21: // 迁移后仅有验证码记录，不具备主站奖励资格。
		}
		require.NoError(t, db.Create(&u).Error)
		require.NoError(t, db.Create(&code).Error)
	}

	preview, err := svc.PreviewBackfill(7)
	require.NoError(t, err)
	require.EqualValues(t, 2, preview.Count)
	require.EqualValues(t, 100, preview.Points)
	require.EqualValues(t, 200, preview.Total)
	require.False(t, preview.More)
	require.NotEmpty(t, preview.Token)
	_, err = svc.Backfill(8, preview.Token)
	require.ErrorIs(t, err, contract.ErrConflict)
	_, err = svc.Backfill(7, preview.Token+"x")
	require.ErrorIs(t, err, contract.ErrConflict)

	applied, err := svc.Backfill(7, preview.Token)
	require.NoError(t, err)
	require.Equal(t, preview.Count, applied.Count)
	require.Equal(t, preview.Total, applied.Total)
	_, err = svc.Backfill(7, preview.Token)
	require.ErrorIs(t, err, contract.ErrConflict)
	require.NoError(t, svc.RewardVerifiedUser(1))
	next, err := svc.PreviewBackfill(7)
	require.NoError(t, err)
	require.Zero(t, next.Count)

	var entries []domain.Entry
	require.NoError(t, db.Order("user_id").Find(&entries).Error)
	require.Len(t, entries, 2)
	for i, id := range []uint{1, 20} {
		e := entries[i]
		require.Equal(t, id, e.UserID)
		require.Equal(t, domain.Backfill, e.Kind)
		require.EqualValues(t, 7, e.AdminID)
		require.EqualValues(t, 100, e.Amount)
		require.EqualValues(t, 100, e.Balance)
		var a domain.Account
		require.NoError(t, db.Where("user_id = ?", id).Take(&a).Error)
		require.True(t, a.Awarded)
		require.Equal(t, e.Balance, a.Balance)
	}
}

func TestPointsBackfillAfterSettingsChange(t *testing.T) {
	for _, flag := range []string{"enabled", "registration_enabled"} {
		t.Run(flag, func(t *testing.T) {
			db := newRewardsDB(t)
			svc := application.New(&gormstore.Store{DB: db}, "test-key")
			u := rewardUser(21)
			require.NoError(t, db.Create(&u).Error)
			cfg, err := svc.Settings()
			require.NoError(t, err)
			cfg.Enabled = flag != "enabled"
			cfg.RegistrationEnabled = flag != "registration_enabled"
			cfg, err = svc.SaveSettings(7, cfg)
			require.NoError(t, err)
			require.NoError(t, svc.RewardVerifiedUser(u.ID))
			var a domain.Account
			require.NoError(t, db.Where("user_id = ?", u.ID).Take(&a).Error)
			require.NotNil(t, a.VerifiedAt)
			require.False(t, a.Awarded)
			require.Zero(t, a.Balance)
			p, err := svc.PreviewBackfill(7)
			if !cfg.Enabled {
				require.ErrorIs(t, err, contract.ErrDisabled)
			} else {
				require.NoError(t, err)
				require.EqualValues(t, 1, p.Count)
			}

			cfg.Enabled, cfg.RegistrationEnabled = true, true
			cfg, err = svc.SaveSettings(7, cfg)
			require.NoError(t, err)
			// An old registration notification cannot trigger a retroactive award.
			require.NoError(t, svc.RewardVerifiedUser(u.ID))
			old, err := svc.PreviewBackfill(7)
			require.NoError(t, err)
			require.EqualValues(t, 1, old.Count)
			require.EqualValues(t, 100, old.Total)
			cfg.RegistrationPoints = 25
			_, err = svc.SaveSettings(7, cfg)
			require.NoError(t, err)
			_, err = svc.Backfill(7, old.Token)
			require.ErrorIs(t, err, contract.ErrConflict)
			var count int64
			require.NoError(t, db.Model(&domain.Entry{}).Count(&count).Error)
			require.Zero(t, count)

			current, err := svc.PreviewBackfill(7)
			require.NoError(t, err)
			require.EqualValues(t, 25, current.Total)
			_, err = svc.Backfill(7, current.Token)
			require.NoError(t, err)
			require.NoError(t, db.Where("user_id = ?", u.ID).Take(&a).Error)
			require.True(t, a.Awarded)
			require.EqualValues(t, 25, a.Balance)
		})
	}
}

func TestPointsBackfillRejectsChangedRecipientsWithSameCount(t *testing.T) {
	db := newRewardsDB(t)
	svc := application.New(&gormstore.Store{DB: db}, "test-key")
	users := []userdomain.User{rewardUser(21), rewardUser(22)}
	users[1].Status = constants.UserStatusDisabled
	require.NoError(t, db.Create(&users).Error)
	for _, u := range users {
		require.NoError(t, db.Create(&domain.Account{UserID: u.ID, VerifiedAt: u.EmailVerifiedAt}).Error)
	}
	preview, err := svc.PreviewBackfill(7)
	require.NoError(t, err)
	require.EqualValues(t, 1, preview.Count)
	require.NoError(t, db.Model(&users[0]).Update("status", constants.UserStatusDisabled).Error)
	require.NoError(t, db.Model(&users[1]).Update("status", constants.UserStatusActive).Error)
	_, err = svc.Backfill(7, preview.Token)
	require.ErrorIs(t, err, contract.ErrConflict)
	var count int64
	require.NoError(t, db.Model(&domain.Entry{}).Count(&count).Error)
	require.Zero(t, count)
}
