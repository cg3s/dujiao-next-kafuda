package integrationtest

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	affiliateapp "github.com/dujiao-next/internal/modules/affiliate/application"
	affiliatecontract "github.com/dujiao-next/internal/modules/affiliate/contract"
	affiliatedomain "github.com/dujiao-next/internal/modules/affiliate/domain"
	affiliategormstore "github.com/dujiao-next/internal/modules/affiliate/infrastructure/gormstore"
	affiliatehttp "github.com/dujiao-next/internal/modules/affiliate/transport/http"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	settingsintegration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	walletstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type transferFixture struct {
	db       *gorm.DB
	svc      *affiliateapp.Service
	settings *settingsapp.Service
	profile  affiliatedomain.Profile
}

func newTransferFixture(t *testing.T) transferFixture {
	t.Helper()
	_, db, _ := setupAffiliateServiceTest(t)
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { sqlDB.Close() })
	if err := db.AutoMigrate(&affiliatedomain.Commission{}, &affiliatedomain.WithdrawRequest{},
		&walletdomain.Account{}, &walletdomain.Transaction{}, &settingsstore.SettingRecord{}); err != nil {
		t.Fatal(err)
	}
	settings := settingsapp.NewService(settingsstore.New(db))
	cfg := settingsintegration.DefaultAffiliateSetting()
	cfg.Enabled, cfg.MinWithdrawAmount, cfg.WalletTransferBonusPercent = true, 10, 5
	if _, err := settings.UpdateAffiliateSetting(cfg); err != nil {
		t.Fatal(err)
	}
	user := createAffiliateTestUser(t, db, "transfer@example.com")
	profile := createAffiliateTestProfile(t, db, user.ID, "TRNSFR01", constants.AffiliateProfileStatusActive)
	store := affiliategormstore.New(db).WithWalletTransaction(walletstore.UseTransaction)
	svc := affiliateapp.NewService(store, nil, nil, nil, nil, settings)
	wallets := walletstore.New(db)
	svc.WalletService = walletapp.NewService(walletapp.Options{Repository: wallets, Transactions: wallets})
	return transferFixture{db: db, svc: svc, settings: settings, profile: profile}
}

func (f transferFixture) seed(t *testing.T, orderID uint, amount, status string) {
	t.Helper()
	row := affiliatedomain.Commission{
		AffiliateProfileID: f.profile.ID, OrderID: orderID, Status: status,
		CommissionAmount: money.FromDecimal(decimal.RequireFromString(amount)),
	}
	if err := f.db.Create(&row).Error; err != nil {
		t.Fatal(err)
	}
}

func (f transferFixture) assertTotals(t *testing.T, available, settled, balance string, count int) {
	t.Helper()
	dash, err := f.svc.GetUserDashboard(f.profile.UserID)
	if err != nil || dash.AvailableCommission.String() != available || dash.WithdrawnCommission.String() != settled {
		t.Fatalf("dashboard: %+v, %v", dash, err)
	}
	var txns []walletdomain.Transaction
	if err := f.db.Find(&txns).Error; err != nil || len(txns) != count {
		t.Fatalf("transactions: %+v, %v", txns, err)
	}
	var accounts []walletdomain.Account
	if err := f.db.Find(&accounts).Error; err != nil {
		t.Fatal(err)
	}
	if count == 0 {
		if len(accounts) != 0 {
			t.Fatalf("wallet was created: %+v", accounts)
		}
		return
	}
	if len(accounts) != 1 || accounts[0].UserID != f.profile.UserID || accounts[0].Balance.String() != balance {
		t.Fatalf("accounts: %+v", accounts)
	}
	for _, txn := range txns {
		if txn.UserID != f.profile.UserID || txn.Type != constants.WalletTxnTypeAffiliateTransfer || txn.Currency != "CNY" ||
			txn.Direction != constants.WalletTxnDirectionIn || !txn.BalanceBefore.Decimal.Add(txn.Amount.Decimal).Equal(txn.BalanceAfter.Decimal) {
			t.Fatalf("invalid wallet transaction: %+v", txn)
		}
	}
}

func transferInput(amount string) affiliateapp.WalletTransferInput {
	return affiliateapp.WalletTransferInput{Amount: decimal.RequireFromString(amount), RequestID: "request-0123456789", BonusPercent: decimal.NewFromInt(5)}
}

func TestWalletTransferHTTP(t *testing.T) {
	f := newTransferFixture(t)
	f.seed(t, 1, "40", constants.AffiliateCommissionStatusAvailable)
	f.seed(t, 2, "85", constants.AffiliateCommissionStatusAvailable)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", f.profile.UserID) })
	affiliatehttp.RegisterUserRoutes(router.Group(""), affiliatehttp.NewHandler(f.svc))
	affiliatehttp.RegisterAdminFinanceRoutes(router.Group("/admin"), affiliatehttp.NewAdminHandler(f.svc))
	call := func(path, body string, success bool) string {
		t.Helper()
		method := http.MethodGet
		if body != "" {
			method = http.MethodPost
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
		var envelope struct {
			Code int `json:"status_code"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &envelope); err != nil || (envelope.Code == 0) != success || strings.Contains(w.Body.String(), "request-0123456789") {
			t.Fatalf("%s: %d %s", path, w.Code, w.Body.String())
		}
		return w.Body.String()
	}
	dashboard := call("/affiliate/dashboard", "", true)
	for _, field := range []string{`"wallet_transfer_enabled":true`, `"min_wallet_transfer_amount":0.01`, `"wallet_transfer_bonus_percent":5`} {
		if !strings.Contains(dashboard, field) {
			t.Fatalf("dashboard: %s", dashboard)
		}
	}
	const path = "/affiliate/wallet-transfers"
	const body = `{"amount":"100.00","request_id":"request-0123456789","bonus_percent":"5.00","user_id":999,"bonus_amount":"999.00"}`
	for _, amount := range []string{"1e9999999", "0.001", "-1", "0", "126"} {
		call(path, strings.Replace(body, "100.00", amount, 1), false)
	}
	call(path, strings.Replace(body, "5.00", "20.00", 1), false)
	call(path, strings.Replace(body, "request-0123456789", "bad", 1), false)
	f.assertTotals(t, "125.00", "0.00", "0.00", 0)
	receipt := call(path, body, true)
	for _, result := range []string{receipt, call("/affiliate/withdraws", "", true), call("/admin/affiliates/withdraws", "", true)} {
		for _, field := range []string{`"wallet_transfer":true`, `"amount":"100.00"`, `"bonus_percent":"5.00"`, `"bonus_amount":"5.00"`, `"credited_amount":"105.00"`, `"status":"paid"`} {
			if !strings.Contains(result, field) {
				t.Fatalf("missing %s in %s", field, result)
			}
		}
	}
	cfg, err := f.settings.GetAffiliateSetting()
	if err != nil {
		t.Fatal(err)
	}
	cfg.WalletTransferBonusPercent = 8
	if _, err := f.settings.UpdateAffiliateSetting(cfg); err != nil {
		t.Fatal(err)
	}
	if replay := call(path, body, true); replay != receipt {
		t.Fatalf("replay changed: %s -> %s", receipt, replay)
	}
	call(path, strings.Replace(body, "100.00", "10.00", 1), false)
	call(path, strings.Replace(body, "5.00", "8.00", 1), false)
	f.assertTotals(t, "25.00", "100.00", "105.00", 1)
	if _, err := f.svc.ReviewWithdraw(1, 1, constants.AffiliateWithdrawActionPay, ""); !errors.Is(err, affiliateapp.ErrWithdrawStatusInvalid) {
		t.Fatalf("must reject manual processing: %v", err)
	}
}

func TestWalletTransferFrozenCommissionAndRounding(t *testing.T) {
	f := newTransferFixture(t)
	userID := f.profile.UserID
	f.seed(t, 1, "20.39", constants.AffiliateCommissionStatusAvailable)
	f.seed(t, 2, "99", constants.AffiliateCommissionStatusPendingConfirm)
	f.seed(t, 3, "99", constants.AffiliateCommissionStatusRejected)
	withdraw := affiliateapp.WithdrawApplyInput{Amount: decimal.NewFromInt(10), Channel: "wallet_transfer", Account: "self"}
	if _, err := f.svc.ApplyWithdraw(userID, withdraw); !errors.Is(err, affiliateapp.ErrWithdrawChannelInvalid) {
		t.Fatal(err)
	}
	withdraw.Channel = "alipay"
	pending, err := f.svc.ApplyWithdraw(userID, withdraw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.TransferToWallet(userID, transferInput("10.40")); !errors.Is(err, affiliateapp.ErrWithdrawInsufficient) {
		t.Fatal(err)
	}
	input := transferInput("10.39")
	row, err := f.svc.TransferToWallet(userID, input)
	if err != nil || row.BonusAmount.String() != "0.51" {
		t.Fatalf("receipt: %+v, %v", row, err)
	}
	if _, err := f.svc.ApplyWithdraw(userID, withdraw); !errors.Is(err, affiliateapp.ErrWithdrawInsufficient) {
		t.Fatal(err)
	}
	if _, err := f.svc.ReviewWithdraw(1, pending.ID, constants.AffiliateWithdrawActionReject, "test"); err != nil {
		t.Fatal(err)
	}
	f.assertTotals(t, "10.00", "10.39", "10.90", 1)
	input = transferInput("0.01")
	input.RequestID = "request-1234567890"
	if _, err := f.svc.TransferToWallet(userID, input); err != nil {
		t.Fatal(err)
	}
	f.assertTotals(t, "9.99", "10.40", "10.91", 2)
}

func TestWalletTransferGuardsAndRollback(t *testing.T) {
	f := newTransferFixture(t)
	f.seed(t, 1, "20", constants.AffiliateCommissionStatusAvailable)
	cfg, err := f.settings.GetAffiliateSetting()
	if err != nil {
		t.Fatal(err)
	}
	input := transferInput("10")
	denied := func(want error) {
		t.Helper()
		if _, err := f.settings.UpdateAffiliateSetting(cfg); err != nil {
			t.Fatal(err)
		}
		if _, err := f.svc.TransferToWallet(f.profile.UserID, input); !errors.Is(err, want) {
			t.Fatalf("want %v got %v", want, err)
		}
	}
	cfg.Enabled = false
	denied(affiliateapp.ErrDisabled)
	cfg.Enabled, cfg.WalletTransferEnabled = true, false
	denied(affiliateapp.ErrDisabled)
	cfg.WalletTransferEnabled, cfg.MinWalletTransferAmount = true, 11
	denied(affiliateapp.ErrWithdrawAmountInvalid)
	cfg.MinWalletTransferAmount, cfg.WalletTransferBonusPercent = 1, 0
	denied(affiliateapp.ErrTransferRateChanged)
	input.BonusPercent = decimal.Zero
	store := affiliategormstore.New(f.db)
	if err := store.UpdateProfileStatus(f.profile.ID, constants.AffiliateProfileStatusDisabled, time.Now()); err != nil {
		t.Fatal(err)
	}
	denied(affiliateapp.ErrNotOpened)
	if err := store.UpdateProfileStatus(f.profile.ID, constants.AffiliateProfileStatusActive, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("CREATE TRIGGER fail_credit BEFORE INSERT ON wallet_transactions BEGIN SELECT RAISE(ABORT, 'test failure'); END").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.TransferToWallet(f.profile.UserID, input); err == nil {
		t.Fatal("expected credit error")
	}
	f.assertTotals(t, "20.00", "0.00", "0.00", 0)
	var count int64
	if err := f.db.Model(&affiliatedomain.WithdrawRequest{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("receipt after rollback: %d, %v", count, err)
	}
	if err := f.db.Model(&affiliatedomain.Commission{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("split after rollback: %d, %v", count, err)
	}
	if err := f.db.Exec("DROP TRIGGER fail_credit").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.TransferToWallet(f.profile.UserID, input); err != nil {
		t.Fatal(err)
	}
	f.assertTotals(t, "10.00", "10.00", "10.00", 1)
}

func TestWalletTransferConcurrentRetries(t *testing.T) {
	f := newTransferFixture(t)
	f.seed(t, 1, "50", constants.AffiliateCommissionStatusAvailable)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			row, err := f.svc.TransferToWallet(f.profile.UserID, transferInput("10"))
			if err != nil || row.ID != 1 {
				t.Errorf("concurrent transfer: %+v %v", row, err)
			}
		})
	}
	wg.Wait()
	f.assertTotals(t, "40.00", "10.00", "10.50", 1)
}

func TestWalletTransferLeavesUnsettledCommissionOnOriginalRow(t *testing.T) {
	f := newTransferFixture(t)
	f.seed(t, 1, "20", constants.AffiliateCommissionStatusAvailable)
	if err := f.db.Model(&affiliatedomain.Commission{}).Where("order_id = 1").Update("base_amount", 100).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.TransferToWallet(f.profile.UserID, transferInput("8")); err != nil {
		t.Fatal(err)
	}
	store := affiliategormstore.New(f.db)
	original, err := store.GetCommissionByOrderAndProfile(1, f.profile.ID, constants.AffiliateCommissionTypeOrder)
	if err != nil || original == nil || original.WithdrawRequestID != nil || original.CommissionAmount.String() != "12.00" || original.BaseAmount.String() != "60.00" {
		t.Fatalf("remainder: %+v, %v", original, err)
	}
	order := &orderdomain.Order{ID: 1, TotalAmount: money.FromDecimal(decimal.NewFromInt(100))}
	if err := store.WithinTransaction(func(tx affiliatecontract.Store) error {
		return f.svc.HandleOrderRefunded(tx, order, decimal.NewFromInt(50), decimal.Zero, "")
	}); err != nil {
		t.Fatal(err)
	}
	f.assertTotals(t, "6.00", "8.00", "8.40", 1)
	if err := f.svc.HandleOrderCanceled(1, "refunded"); err != nil {
		t.Fatal(err)
	}
	f.assertTotals(t, "0.00", "8.00", "8.40", 1)
}

func TestWalletTransferRacesExternalWithdraw(t *testing.T) {
	f := newTransferFixture(t)
	f.seed(t, 1, "10", constants.AffiliateCommissionStatusAvailable)
	results := make(chan error, 2)
	go func() {
		_, err := f.svc.TransferToWallet(f.profile.UserID, transferInput("10"))
		results <- err
	}()
	go func() {
		_, err := f.svc.ApplyWithdraw(f.profile.UserID, affiliateapp.WithdrawApplyInput{Amount: decimal.NewFromInt(10), Channel: "alipay", Account: "self"})
		results <- err
	}()
	first, second := <-results, <-results
	if first == nil {
		first, second = second, first
	}
	if !errors.Is(first, affiliateapp.ErrWithdrawInsufficient) || second != nil {
		t.Fatalf("expected exactly one settlement, got %v and %v", first, second)
	}
	rows, total, err := f.svc.ListUserWithdraws(f.profile.UserID, 1, 10, "")
	if err != nil || total != 1 || len(rows) != 1 {
		t.Fatalf("settlements: %+v, %v", rows, err)
	}
	if rows[0].WalletTransferKey != nil {
		f.assertTotals(t, "0.00", "10.00", "10.50", 1)
	} else {
		f.assertTotals(t, "0.00", "0.00", "0.00", 0)
	}
}
