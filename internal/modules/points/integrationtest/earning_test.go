package integrationtest

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	affiliate "github.com/dujiao-next/internal/modules/affiliate/domain"
	order "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/modules/points/application"
	"github.com/dujiao-next/internal/modules/points/contract"
	"github.com/dujiao-next/internal/modules/points/domain"
	"github.com/dujiao-next/internal/modules/points/infrastructure/gormstore"
	wallet "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func cny(fen int64) money.Amount { return money.FromDecimal(decimal.New(fen, -2)) }

func payment(t *testing.T, db *gorm.DB, id uint, at time.Time, online, walletPaid int64) order.Order {
	t.Helper()
	o := order.Order{ID: id, UserID: 101, OrderNo: fmt.Sprint("test-", id), PaidAt: &at, Status: constants.OrderStatusPaid, Currency: "CNY", OnlinePaidAmount: cny(online), WalletPaidAmount: cny(walletPaid), TotalAmount: cny(online + walletPaid)}
	require.NoError(t, db.Create(&o).Error)
	return o
}

func TestEarnMigrationRulesAndCutover(t *testing.T) {
	db := newRewardsDB(t)
	user := rewardUser(101)
	require.NoError(t, db.Create(&user).Error)
	payment(t, db, 1, time.Now().Add(-time.Hour), 50000, 0)
	require.NoError(t, gormstore.Migrate(db))
	svc := application.New(&gormstore.Store{DB: db}, "demo-secret")
	before, err := svc.Settings()
	require.NoError(t, err)
	require.True(t, before.RegistrationEnabled)
	require.EqualValues(t, 100, before.RegistrationPoints)
	require.Equal(t, domain.DefaultRules(), before.EarningRules)
	payment(t, db, 2, time.Now(), 2999, 9000)
	require.NoError(t, gormstore.Migrate(db))
	// A late reconciliation must use the rate at payment, without granting
	// anything for a sale before this release or calling a second order first.
	before.EarningRules[domain.Order] = domain.EarningRule{Enabled: true, Points: 5, Unit: 1}
	changed, err := svc.SaveSettings(7, before)
	require.NoError(t, err)
	payment(t, db, 3, time.Now(), 199, 0)
	view, err := svc.Overview(101)
	require.NoError(t, err)
	require.EqualValues(t, 7, view.Balance)
	changed.EarningRules = nil
	changed, err = svc.SaveSettings(7, changed)
	require.NoError(t, err)
	require.EqualValues(t, 5, changed.EarningRules[domain.Order].Points)
	changed.EarningRules["bogus"] = domain.EarningRule{Enabled: true, Points: 1, Unit: 1}
	_, err = svc.SaveSettings(7, changed)
	require.ErrorIs(t, err, contract.ErrInvalid)
	delete(changed.EarningRules, "bogus")
	changed.EarningRules[domain.Order] = domain.EarningRule{Points: 2, Unit: 0}
	_, err = svc.SaveSettings(7, changed)
	require.ErrorIs(t, err, contract.ErrInvalid)
	changed.EarningRules[domain.Order] = domain.EarningRule{Enabled: false, Points: 1, Unit: 1}
	changed, err = svc.SaveSettings(7, changed)
	require.NoError(t, err)
	payment(t, db, 4, time.Now(), 5900, 0)
	view, err = svc.Overview(101)
	require.NoError(t, err)
	require.NotContains(t, view.EarningRules, domain.Order)
	require.EqualValues(t, 7, view.Balance)
}

func TestEarnOrderRechargeAndCommissionReversals(t *testing.T) {
	db, svc, campaign := setupPoints(t)
	payment(t, db, 1, time.Now(), 0, 30000)
	at := time.Now().UTC()
	o := payment(t, db, 2, at, 2599, 14000)
	r := wallet.RechargeOrder{UserID: 101, PaymentID: 900, RechargeNo: "recharge-01", Status: constants.WalletRechargeStatusSuccess, PaidAt: &at, Amount: cny(10500), PayableAmount: cny(12000), Currency: "CNY"}
	require.NoError(t, db.Create(&r).Error)
	p := affiliate.Profile{UserID: 102, Status: constants.AffiliateProfileStatusActive, AffiliateCode: "TEST"}
	require.NoError(t, db.Create(&p).Error)
	ref := affiliate.Commission{OrderID: o.ID, AffiliateProfileID: p.ID, Status: constants.AffiliateCommissionStatusPendingConfirm, CommissionAmount: cny(1299)}
	require.NoError(t, db.Create(&ref).Error)
	require.NoError(t, svc.Reconcile(0, map[string]uint{}))
	view, err := svc.Overview(101)
	require.NoError(t, err)
	require.EqualValues(t, 532, view.Balance) // 500 + (2+10) + (10+10)
	invited, err := svc.Overview(102)
	require.NoError(t, err)
	require.EqualValues(t, 500, invited.Balance)
	require.NoError(t, db.Model(&ref).Updates(map[string]any{"status": constants.AffiliateCommissionStatusAvailable, "available_at": time.Now()}).Error)
	invited, err = svc.Overview(102)
	require.NoError(t, err)
	require.EqualValues(t, 512, invited.Balance)
	require.NoError(t, db.Model(&ref).Update("commission_amount", cny(875)).Error)
	require.NoError(t, db.Model(&o).Updates(map[string]any{"refunded_amount": cny(1600), "status": constants.OrderStatusPartiallyRefunded}).Error)
	require.NoError(t, db.Model(&r).Updates(map[string]any{"refunded_amount": cny(700), "status": constants.WalletRechargeStatusPartiallyRefunded}).Error)
	require.NoError(t, svc.Reconcile(0, map[string]uint{}))
	view, err = svc.Overview(101)
	require.NoError(t, err)
	require.EqualValues(t, 529, view.Balance)
	invited, err = svc.Overview(102)
	require.NoError(t, err)
	require.EqualValues(t, 508, invited.Balance)
	campaign.Cost = 529
	offer, err := svc.SaveCampaign(7, campaign.ID, campaign)
	require.NoError(t, err)
	_, err = svc.Import(7, offer.ID, []string{"sample-123"})
	require.NoError(t, err)
	_, err = svc.Redeem(101, offer.ID, purchase(1, "claim-after-pay", offer.Version))
	require.NoError(t, err)
	require.NoError(t, db.Model(&o).Updates(map[string]any{"status": constants.OrderStatusRefunded, "refunded_amount": o.TotalAmount}).Error)
	require.NoError(t, db.Model(&r).Update("status", constants.WalletRechargeStatusRefunded).Error)
	view, err = svc.Overview(101)
	require.NoError(t, err)
	require.Zero(t, view.Balance)
	require.EqualValues(t, 29, view.Debt)
	invited, err = svc.Overview(102)
	require.NoError(t, err)
	require.EqualValues(t, 500, invited.Balance)
	payment(t, db, 3, time.Now(), 31500, 0)
	view, err = svc.Overview(101)
	require.NoError(t, err)
	require.EqualValues(t, 2, view.Balance)
	require.Zero(t, view.Debt)
}

func TestEarnConcurrencyAndDailyCheckin(t *testing.T) {
	db, s, _ := setupPoints(t)
	payment(t, db, 1, time.Now(), 19800, 0)
	var wg sync.WaitGroup
	results := make(chan int64, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := s.Reconcile(101, nil); err != nil {
				t.Errorf("reconcile: %v", err)
			}
			out, err := s.Checkin(101)
			if err != nil {
				t.Errorf("checkin: %v", err)
			}
			results <- out.Awarded
		}()
	}
	wg.Wait()
	close(results)
	var total int64
	for n := range results {
		total += n
	}
	require.EqualValues(t, 1, total)
	view, err := s.Overview(101)
	require.NoError(t, err)
	require.True(t, view.CheckedIn)
	require.EqualValues(t, 530, view.Balance)
	_, count, err := s.Ledger(contract.Filter{UserID: 101, Page: 1, Size: 50})
	require.NoError(t, err)
	require.EqualValues(t, 4, count)
	cfg, err := s.Settings()
	require.NoError(t, err)
	cfg.Enabled = false
	_, err = s.SaveSettings(7, cfg)
	require.NoError(t, err)
	_, err = s.Checkin(102)
	require.ErrorIs(t, err, contract.ErrDisabled)
	payment(t, db, 2, time.Now(), 12500, 0)
	view, err = s.Overview(101)
	require.NoError(t, err)
	require.EqualValues(t, 530, view.Balance)
	require.Empty(t, view.EarningRules)
}
