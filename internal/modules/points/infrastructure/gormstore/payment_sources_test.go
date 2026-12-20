package gormstore

import (
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	affiliate "github.com/dujiao-next/internal/modules/affiliate/domain"
	order "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	wallet "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func pointsFen(n int64) money.Amount {
	return money.FromDecimal(decimal.New(n, -2))
}

func TestOrderRewardOnlinePrincipalAndFirstPayment(t *testing.T) {
	s := socialStore(t, &order.Order{})
	stamp := time.Date(2026, 1, 10, 14, 30, 0, 0, time.FixedZone("UTC+8", 8*3600))
	prior := stamp.Add(-time.Hour)
	later := stamp.Add(time.Minute).UTC()
	parent := uint(12)
	for id := uint(1); id <= 10; id++ {
		row := order.Order{ID: id, UserID: 42, OrderNo: fmt.Sprintf("ORDER-%d", id), Currency: "CNY",
			TotalAmount: pointsFen(12100), WalletPaidAmount: pointsFen(4000), OnlinePaidAmount: pointsFen(8100),
			Status: constants.OrderStatusPaid, PaidAt: &prior}
		switch id {
		case 1:
			row.WalletPaidAmount, row.OnlinePaidAmount = row.TotalAmount, pointsFen(0)
		case 2:
			row.Status, row.PaidAt = constants.OrderStatusPendingPayment, nil
		case 3:
			row.GuestClaimedAt = &stamp
		case 4:
			row.ResellerID = &parent
		case 5:
			row.ParentID = &parent
		case 6:
			row.Currency = "USD"
		case 7:
			row.PaidAt = &later
		case 8, 9:
			row.PaidAt = &stamp
		case 10:
			row.UserID = 99
		}
		require.NoError(t, s.DB.Create(&row).Error)
	}
	entries, err := s.Sources(domain.Order, 42, 0, 50, time.Time{})
	require.NoError(t, err)
	require.Len(t, entries, 3)
	for i, entry := range entries {
		require.EqualValues(t, i+7, entry.ID)
		require.True(t, entry.Valid)
		require.Equal(t, entry.ID == 8, entry.First)
		require.Equal(t, "81.00", entry.Amount.String())
	}
	require.Equal(t, stamp.UTC(), entries[1].At.UTC())
	// Neither a cursor nor limiting to one row should change first-order identity.
	entries, err = s.Sources(domain.Order, 42, 8, 1, time.Time{})
	require.NoError(t, err)
	require.Len(t, entries, 1)
	require.False(t, entries[0].First)
	other, err := s.Source(domain.Order, 10)
	require.NoError(t, err)
	require.True(t, other.First)
	q := s.DB.Table("orders").Where("id = 8")
	require.NoError(t, q.Updates(map[string]any{"status": constants.OrderStatusPartiallyRefunded, "refunded_amount": pointsFen(1001)}).Error)
	first, err := s.Source(domain.Order, 8)
	require.NoError(t, err)
	require.True(t, first.Valid && first.First)
	require.Equal(t, "70.99", first.Amount.String())
	require.NoError(t, q.Updates(map[string]any{"status": constants.OrderStatusRefunded, "refunded_amount": pointsFen(12100)}).Error)
	first, err = s.Source(domain.Order, 8)
	require.NoError(t, err)
	require.False(t, first.Valid)
	next, err := s.Source(domain.Order, 9)
	require.NoError(t, err)
	require.False(t, next.First)
}

func TestRechargeRewardUsesCreditedPrincipal(t *testing.T) {
	s := socialStore(t, &wallet.RechargeOrder{})
	stamp := time.Date(2026, 3, 30, 22, 0, 0, 0, time.UTC)
	for id := uint(1); id <= 5; id++ {
		at := stamp.Add(time.Minute * time.Duration(id))
		row := wallet.RechargeOrder{ID: id, UserID: 42, PaymentID: id, RechargeNo: fmt.Sprint("TOPUP-", id), Currency: "CNY",
			Status: constants.WalletRechargeStatusSuccess, Amount: pointsFen(9900), PayableAmount: pointsFen(10000), FeeAmount: pointsFen(100), PaidAt: &at}
		switch id {
		case 1:
			row.Status = constants.WalletRechargeStatusFailed
		case 2:
			row.Status, row.PaidAt = constants.WalletRechargeStatusPending, nil
		case 3:
			row.Currency = "USD"
		}
		require.NoError(t, s.DB.Create(&row).Error)
	}
	rows, err := s.Sources(domain.Recharge, 42, 0, 10, time.Time{})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.True(t, rows[0].First && rows[0].Valid)
	require.Equal(t, "99.00", rows[0].Amount.String())
	require.False(t, rows[1].First)
	require.NoError(t, s.DB.Table("wallet_recharge_orders").Where("id=4").Updates(map[string]any{
		"refunded_amount": pointsFen(1951), "status": constants.WalletRechargeStatusPartiallyRefunded,
	}).Error)
	first, err := s.Source(domain.Recharge, 4)
	require.NoError(t, err)
	require.True(t, first.First && first.Valid)
	require.Equal(t, "79.49", first.Amount.String())
	require.NoError(t, s.DB.Table("wallet_recharge_orders").Where("id=4").Update("status", constants.WalletRechargeStatusRefunded).Error)
	first, err = s.Source(domain.Recharge, 4)
	require.NoError(t, err)
	require.False(t, first.Valid)
	next, err := s.Source(domain.Recharge, 5)
	require.NoError(t, err)
	require.False(t, next.First)
}

func TestCommissionRewardClaimsOneOrderAfterSplit(t *testing.T) {
	s := socialStore(t, &order.Order{})
	require.NoError(t, s.DB.AutoMigrate(&affiliate.Profile{}, &affiliate.Commission{}))
	profile := affiliate.Profile{UserID: 7, AffiliateCode: "PROMO", Status: constants.AffiliateProfileStatusActive}
	require.NoError(t, s.DB.Create(&profile).Error)
	at := time.Now().UTC().Add(-time.Hour)
	for id := uint(1); id <= 4; id++ {
		purchase := order.Order{ID: id, UserID: 42, OrderNo: fmt.Sprint("REF-", id), PaidAt: &at, Currency: "CNY", Status: constants.OrderStatusCompleted, TotalAmount: pointsFen(12000)}
		if id == 3 {
			purchase.UserID = profile.UserID
		}
		if id == 4 {
			purchase.ResellerID = &profile.ID
		}
		require.NoError(t, s.DB.Create(&purchase).Error)
		commission := affiliate.Commission{ID: id, OrderID: id, AffiliateProfileID: profile.ID, CommissionAmount: pointsFen(120),
			Status: constants.AffiliateCommissionStatusAvailable, AvailableAt: &at}
		if id == 1 {
			commission.Status = constants.AffiliateCommissionStatusPendingConfirm
			commission.AvailableAt = nil
		}
		require.NoError(t, s.DB.Omit("Order", "AffiliateProfile").Create(&commission).Error)
	}
	rows, err := s.Sources(domain.Commission, 0, 0, 10, time.Time{})
	require.NoError(t, err)
	require.Len(t, rows, 2)
	require.False(t, rows[0].Valid)
	require.True(t, rows[1].Valid)
	require.Equal(t, profile.UserID, rows[1].UserID)
	require.Equal(t, "1.20", rows[1].Amount.String())
	// Split an available commission into a withdrawal and its remainder. Both
	// pieces are under the threshold of one yuan and must be priced together.
	require.NoError(t, s.DB.Table("affiliate_commissions").Where("id=2").Updates(map[string]any{
		"withdraw_request_id": 10, "status": constants.AffiliateCommissionStatusWithdrawn, "commission_amount": pointsFen(65),
	}).Error)
	part := affiliate.Commission{AffiliateProfileID: profile.ID, OrderID: 2, CommissionType: "split_2",
		CommissionAmount: pointsFen(55), Status: constants.AffiliateCommissionStatusAvailable, AvailableAt: &at}
	require.NoError(t, s.DB.Create(&part).Error)
	rows, err = s.Sources(domain.Commission, profile.UserID, 1, 10, time.Time{})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.EqualValues(t, 2, rows[0].ID)
	require.Equal(t, at, rows[0].At.UTC())
	require.Equal(t, "1.20", rows[0].Amount.String())
	_, err = s.Source(domain.Commission, part.ID)
	require.ErrorIs(t, err, contract.ErrMissing)
	require.NoError(t, s.DB.Model(&part).Update("status", constants.AffiliateCommissionStatusRejected).Error)
	remaining, err := s.Source(domain.Commission, 2)
	require.NoError(t, err)
	require.Equal(t, "0.65", remaining.Amount.String())
	require.NoError(t, s.DB.Table("orders").Where("id=2").Update("status", constants.OrderStatusRefunded).Error)
	_, err = s.Source(domain.Commission, 2)
	require.ErrorIs(t, err, contract.ErrMissing)
}
