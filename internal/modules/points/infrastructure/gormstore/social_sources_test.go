package gormstore

import (
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	enterprise "github.com/dujiao-next/internal/modules/enterprise/domain"
	groupbuy "github.com/dujiao-next/internal/modules/groupbuy/domain"
	lottery "github.com/dujiao-next/internal/modules/lottery/domain"
	order "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	review "github.com/dujiao-next/internal/modules/review/domain"
	reviewstore "github.com/dujiao-next/internal/modules/review/infrastructure/gormstore"
	wallet "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func socialStore(t *testing.T, models ...any) *Store {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	pool, err := db.DB()
	require.NoError(t, err)
	pool.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = pool.Close() })
	require.NoError(t, db.AutoMigrate(models...))
	return &Store{DB: db}
}

func socialOrder(t *testing.T, db *gorm.DB, id, uid uint) {
	t.Helper()
	now := time.Now().UTC().Add(-time.Hour)
	require.NoError(t, db.Create(&order.Order{ID: id, UserID: uid, OrderNo: fmt.Sprint("TEST-", id), Status: constants.OrderStatusCompleted, Currency: "CNY", PaidAt: &now}).Error)
}

func assertSocialSource(t *testing.T, s *Store, kind string, id uint, valid bool, at time.Time) {
	t.Helper()
	row, err := s.socialSource(kind, id)
	require.NoError(t, err)
	require.Equal(t, id, row.ID)
	require.Equal(t, valid, row.Valid)
	require.Equal(t, at.UTC(), row.At)
}

func TestSocialReviewFirstPublicationPerOrder(t *testing.T) {
	s := socialStore(t, &order.Order{}, &review.Review{})
	reviews := &reviewstore.Store{DB: s.DB}
	socialOrder(t, s.DB, 8, 1)
	pending := review.Review{OrderID: 8, ProductID: 1, Status: review.Pending, Rating: 4}
	require.NoError(t, reviews.SaveReview(&pending))
	_, err := s.socialSource(domain.Review, 8)
	require.ErrorIs(t, err, contract.ErrMissing)
	pending.Status = review.Published
	require.NoError(t, reviews.SaveReview(&pending))
	saved, err := reviews.Find(pending.ID)
	require.NoError(t, err)
	require.NotNil(t, saved.FirstPublishedAt)
	first := *saved.FirstPublishedAt
	assertSocialSource(t, s, domain.Review, 8, true, first)
	saved.Reply = "ok"
	require.NoError(t, reviews.SaveReview(saved))
	assertSocialSource(t, s, domain.Review, 8, true, first)
	second := review.Review{OrderID: 8, ProductID: 2, Status: review.Published, Rating: 5}
	require.NoError(t, reviews.SaveReview(&second))
	require.NotNil(t, second.FirstPublishedAt)
	saved.Status = review.Returned
	require.NoError(t, reviews.SaveReview(saved))
	rows, err := s.Sources(domain.Review, 1, 0, 50, time.Time{})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.True(t, rows[0].Valid)
	require.Equal(t, first.UTC(), rows[0].At)
	second.Status = review.Pending
	require.NoError(t, reviews.SaveReview(&second))
	assertSocialSource(t, s, domain.Review, 8, false, first)
	saved.Status = review.Published
	require.NoError(t, reviews.SaveReview(saved))
	assertSocialSource(t, s, domain.Review, 8, true, first)
	for _, field := range []string{"reseller_id", "parent_id", "guest_claimed_at", "refunded_amount", "deleted_at"} {
		value := any(1)
		if field == "guest_claimed_at" || field == "deleted_at" {
			value = time.Now()
		}
		err := s.DB.Transaction(func(tx *gorm.DB) error {
			require.NoError(t, tx.Table("orders").Where("id = 8").Update(field, value).Error)
			assertSocialSource(t, &Store{DB: tx}, domain.Review, 8, false, first)
			return contract.ErrInvalid
		})
		require.ErrorIs(t, err, contract.ErrInvalid)
	}
}

func TestSocialReviewLegacyTimestampAndCursor(t *testing.T) {
	s := socialStore(t, &order.Order{}, &review.Review{})
	reviews := &reviewstore.Store{DB: s.DB}
	at := time.Date(2024, 1, 1, 12, 0, 0, 0, time.FixedZone("CST", 8*3600))
	for _, id := range []uint{30, 4, 15} {
		socialOrder(t, s.DB, id, id%2+1)
		legacy := review.Review{OrderID: id, ProductID: 1, Status: review.Published, Rating: 5, CreatedAt: at, Version: 1}
		require.NoError(t, s.DB.Create(&legacy).Error)
		if id == 4 {
			legacy.Status = review.Returned
			require.NoError(t, reviews.SaveReview(&legacy))
			legacy.Status = review.Published
			require.NoError(t, reviews.SaveReview(&legacy))
			assertSocialSource(t, s, domain.Review, id, true, at)
		}
	}
	for _, tc := range []struct{ uid, after, want uint }{{0, 0, 4}, {0, 4, 15}, {1, 4, 30}, {2, 0, 15}} {
		rows, err := s.Sources(domain.Review, tc.uid, tc.after, 1, time.Time{})
		require.NoError(t, err)
		require.Len(t, rows, 1)
		require.Equal(t, tc.want, rows[0].ID)
	}
}

func TestSocialGroupRequiresWalletSettlement(t *testing.T) {
	s := socialStore(t, &order.Order{}, &wallet.Transaction{}, &groupbuy.Member{}, &groupbuy.Group{})
	socialOrder(t, s.DB, 22, 5)
	g := groupbuy.Group{ID: "team", Status: "rewarded"}
	m := groupbuy.Member{GroupID: g.ID, UserID: 5, OrderID: 22, Role: "leader", Status: "rewarded", Reward: 123, WalletRef: g.Ref(5)}
	require.NoError(t, s.DB.Create(&g).Error)
	require.NoError(t, s.DB.Create(&m).Error)
	_, err := s.socialSource(domain.GroupBuy, m.ID)
	require.ErrorIs(t, err, contract.ErrMissing)
	w := wallet.Transaction{OrderID: &m.OrderID, UserID: m.UserID, Reference: m.WalletRef, Type: "group_buy_reward", Direction: "in", Amount: money.FromDecimal(decimal.New(m.Reward, -2)), Currency: "CNY"}
	require.NoError(t, s.DB.Create(&w).Error)
	assertSocialSource(t, s, domain.GroupBuy, m.ID, true, w.CreatedAt)
	g.Status = "review"
	require.NoError(t, s.DB.Save(&g).Error)
	assertSocialSource(t, s, domain.GroupBuy, m.ID, false, w.CreatedAt)
	g.Status = "rewarded"
	require.NoError(t, s.DB.Save(&g).Error)
	require.NoError(t, s.DB.Model(&w).Update("amount", 2).Error)
	assertSocialSource(t, s, domain.GroupBuy, m.ID, false, w.CreatedAt)
}

func TestSocialEnterpriseReverificationKeepsOrigin(t *testing.T) {
	s := socialStore(t, &enterprise.UserEnterpriseVerification{})
	at := time.Now().UTC().Add(-24 * time.Hour)
	v := enterprise.UserEnterpriseVerification{UserID: 1, EnterpriseID: 5, Status: enterprise.VerificationStatusVerified, VerifiedAt: &at, CreatedAt: at}
	require.NoError(t, s.DB.Create(&v).Error)
	assertSocialSource(t, s, domain.Enterprise, v.ID, true, at)
	v.ExpiresAt = &at
	require.NoError(t, s.DB.Save(&v).Error)
	assertSocialSource(t, s, domain.Enterprise, v.ID, false, at)
	reverified := time.Now().UTC()
	v.VerifiedAt = &reverified
	v.ExpiresAt = nil
	require.NoError(t, s.DB.Save(&v).Error)
	assertSocialSource(t, s, domain.Enterprise, v.ID, true, at)
	v.Status = enterprise.VerificationStatusRevoked
	require.NoError(t, s.DB.Save(&v).Error)
	assertSocialSource(t, s, domain.Enterprise, v.ID, false, at)
}

func TestSocialLotteryEachIssuedDrawAndOrderProof(t *testing.T) {
	s := socialStore(t, &order.Order{}, &lottery.Grant{}, &lottery.Record{})
	socialOrder(t, s.DB, 8, 2)
	for i, source := range []string{"order", "review", "admin", "unknown"} {
		g := lottery.Grant{CampaignID: 9, UserID: 2, Source: source, SourceRef: "order:8", TotalChances: 2}
		require.NoError(t, s.DB.Create(&g).Error)
		for n := 0; n < 2; n++ {
			record := lottery.Record{CampaignID: 9, UserID: 2, GrantID: g.ID, RecordNo: fmt.Sprintf("R-%d-%d", i, n), PrizeNameJSON: jsonmap.JSON{"en-US": "thanks"}, Status: lottery.RecordStatusIssued}
			require.NoError(t, s.DB.Create(&record).Error)
			assertSocialSource(t, s, domain.Lottery, record.ID, source != "unknown", record.CreatedAt)
		}
	}
	require.NoError(t, s.DB.Table("orders").Where("id=8").Update("status", constants.OrderStatusRefunded).Error)
	rows, err := s.Sources(domain.Lottery, 2, 0, 10, time.Time{})
	require.NoError(t, err)
	require.Len(t, rows, 8)
	for _, row := range rows {
		require.Equal(t, row.ID == 5 || row.ID == 6, row.Valid)
	}
}
