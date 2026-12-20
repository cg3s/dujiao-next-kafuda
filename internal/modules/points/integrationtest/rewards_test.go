package integrationtest

import (
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	emailverificationdomain "github.com/dujiao-next/internal/modules/identity/emailverification/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	"github.com/dujiao-next/internal/modules/points/application"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"github.com/dujiao-next/internal/modules/points/infrastructure/gormstore"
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
	require.NoError(t, db.AutoMigrate(&userdomain.User{}, &emailverificationdomain.Code{}))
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
