package integrationtest

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	smsapp "github.com/dujiao-next/internal/modules/smsverify/application"
	smscontract "github.com/dujiao-next/internal/modules/smsverify/contract"
	smsdomain "github.com/dujiao-next/internal/modules/smsverify/domain"
	smsstore "github.com/dujiao-next/internal/modules/smsverify/infrastructure/gormstore"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	walletstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type stubGateway struct {
	mu           sync.Mutex
	acquireErr   error
	statusResult string
	codeResult   string
	cancelCalls  int
	seq          int
}

func (g *stubGateway) TestConnection(context.Context) (string, error) { return "100.00", nil }

func (g *stubGateway) FetchCatalog(context.Context) ([]smscontract.ProviderCatalogEntry, error) {
	return []smscontract.ProviderCatalogEntry{
		{ServiceCode: "dr", ServiceName: "OpenAI / ChatGPT", CountryCode: "187", CountryName: "United States", Cost: decimal.RequireFromString("2.00"), Stock: 50},
		{ServiceCode: "tg", ServiceName: "Telegram", CountryCode: "6", CountryName: "Indonesia", Cost: decimal.RequireFromString("0.50"), Stock: 30},
	}, nil
}

func (g *stubGateway) AcquireNumber(context.Context, string, string) (string, string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.acquireErr != nil {
		return "", "", g.acquireErr
	}
	g.seq++
	return fmt.Sprintf("act-%d", g.seq), fmt.Sprintf("+155500000%d", g.seq), nil
}

func (g *stubGateway) CheckStatus(context.Context, string) (string, string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.statusResult == "" {
		return smscontract.ProviderStatusWaiting, "", nil
	}
	return g.statusResult, g.codeResult, nil
}

func (g *stubGateway) CancelActivation(context.Context, string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.cancelCalls++
	return nil
}

type walletBridge struct {
	svc *walletapp.Service
}

func (w walletBridge) Debit(userID uint, amount money.Amount, currency, reference, remark string) error {
	return w.svc.DebitByReference(userID, amount, currency, constants.WalletTxnTypeSmsVerifyPay, reference, remark)
}

func (w walletBridge) Refund(userID uint, amount money.Amount, currency, reference, remark string) error {
	return w.svc.CreditByReference(userID, amount, currency, constants.WalletTxnTypeSmsVerifyRefund, reference, remark)
}

func TestSmsVerifyLifecycleEncryptionAndRefundSafety(t *testing.T) {
	dsn := fmt.Sprintf("file:smsverify_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&smsdomain.Setting{},
		&smsdomain.CatalogCache{},
		&smsdomain.ActivationOrder{},
		&walletdomain.Account{},
		&walletdomain.Transaction{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	gw := &stubGateway{}
	store := smsstore.New(db)
	walletRepo := walletstore.New(db)
	walletSvc := walletapp.NewService(walletapp.Options{Repository: walletRepo, Transactions: walletRepo})
	configSvc := smsapp.NewConfigService(store, "test-secret-key-32bytes", func(_, _, _ string) (smscontract.ProviderGateway, error) {
		return gw, nil
	})
	catalogSvc := smsapp.NewCatalogService(store, configSvc)
	orderSvc := smsapp.NewOrderService(store, configSvc, catalogSvc, walletBridge{svc: walletSvc}, nil)

	// 1. Save encrypted API key -> raw DB ciphertext must not contain plaintext & admin view must mask key.
	view, err := configSvc.UpdateConfig(smsapp.UpdateConfigInput{
		Enabled:          true,
		Provider:         smsdomain.ProviderSMSActivate,
		APIKey:           "super-secret-sms-key-999",
		Currency:         "CNY",
		MarkupPercent:    "50",
		MinPrice:         "1.00",
		CancelMinSeconds: 120,
		ExpireSeconds:    900,
	})
	if err != nil {
		t.Fatalf("update config: %v", err)
	}
	if !view.HasAPIKey {
		t.Fatalf("expected has_api_key=true")
	}
	rawSetting, _ := store.GetSetting(smsdomain.DefaultProfile)
	if rawSetting.APIKeyEncrypted == "" || rawSetting.APIKeyEncrypted == "super-secret-sms-key-999" {
		t.Fatalf("expected AES-256-GCM encrypted key in DB, got %q", rawSetting.APIKeyEncrypted)
	}

	// 2. Sync catalog applies 50% markup & min_price floor: 2.00*1.5=3.00, 0.50*1.5=0.75 -> clamped to 1.00.
	services, err := catalogSvc.SyncCatalog(context.Background())
	if err != nil {
		t.Fatalf("sync catalog: %v", err)
	}
	if len(services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(services))
	}
	offers, err := catalogSvc.ListServiceCountries("dr")
	if err != nil || len(offers) != 1 || offers[0].SaleAmount != "3.00" || offers[0].CostAmount != "" {
		t.Fatalf("unexpected public offers for dr: %+v err=%v", offers, err)
	}
	tgOffers, err := catalogSvc.ListServiceCountries("tg")
	if err != nil || len(tgOffers) != 1 || tgOffers[0].SaleAmount != "1.00" {
		t.Fatalf("expected min_price clamp 1.00 for tg, got %+v err=%v", tgOffers, err)
	}

	// Seed user wallet balance: 10.00 CNY.
	const userID = uint(42)
	if err := walletSvc.CreditByReference(userID, money.FromDecimal(decimal.RequireFromString("10.00")), "CNY", constants.WalletTxnTypeRecharge, "seed-42", "seed"); err != nil {
		t.Fatalf("seed wallet: %v", err)
	}

	// 3. Acquire failure must immediately refund wallet balance back to 10.00.
	gw.acquireErr = errors.New("NO_NUMBERS")
	if _, err := orderSvc.CreateOrder(context.Background(), userID, "dr", "187"); !errors.Is(err, smscontract.ErrAcquireFailed) {
		t.Fatalf("expected ErrAcquireFailed, got %v", err)
	}
	acc, _ := walletSvc.GetAccount(userID)
	if !acc.Balance.Decimal.Equal(decimal.RequireFromString("10.00")) {
		t.Fatalf("expected full rollback to 10.00 after acquire failure, got %s", acc.Balance.String())
	}

	// 4. Acquire succeeds -> deducts 3.00 (balance=7.00), cancel before 2m rejected, cancel after 2m refunds once!
	gw.acquireErr = nil
	baseTime := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	orderSvc.SetNowFunc(func() time.Time { return baseTime })
	ord, err := orderSvc.CreateOrder(context.Background(), userID, "dr", "187")
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if ord.Status != smsdomain.OrderStatusWaitingCode || ord.PhoneNumber == "" {
		t.Fatalf("unexpected created order: %+v", ord)
	}
	acc, _ = walletSvc.GetAccount(userID)
	if !acc.Balance.Decimal.Equal(decimal.RequireFromString("7.00")) {
		t.Fatalf("expected balance 7.00 after debit, got %s", acc.Balance.String())
	}

	// Before 2 minutes -> ErrCancelTooEarly.
	orderSvc.SetNowFunc(func() time.Time { return baseTime.Add(60 * time.Second) })
	if _, err := orderSvc.CancelOrder(context.Background(), userID, ord.OrderNo); !errors.Is(err, smscontract.ErrCancelTooEarly) {
		t.Fatalf("expected ErrCancelTooEarly at +60s, got %v", err)
	}

	// After 2 minutes -> Cancel succeeds & refunds 3.00 -> balance returns to 10.00.
	orderSvc.SetNowFunc(func() time.Time { return baseTime.Add(125 * time.Second) })
	cancelled, err := orderSvc.CancelOrder(context.Background(), userID, ord.OrderNo)
	if err != nil || cancelled.Status != smsdomain.OrderStatusRefunded {
		t.Fatalf("expected refunded after 2m cancel, got %+v err=%v", cancelled, err)
	}
	acc, _ = walletSvc.GetAccount(userID)
	if !acc.Balance.Decimal.Equal(decimal.RequireFromString("10.00")) {
		t.Fatalf("expected balance 10.00 after refund, got %s", acc.Balance.String())
	}

	// Repeated AdminRefundOrder on already-refunded order must NOT double-refund!
	if _, err := orderSvc.AdminRefundOrder(context.Background(), ord.ID, "repeat"); err != nil {
		t.Fatalf("idempotent admin refund: %v", err)
	}
	acc, _ = walletSvc.GetAccount(userID)
	if !acc.Balance.Decimal.Equal(decimal.RequireFromString("10.00")) {
		t.Fatalf("expected no double refund (still 10.00), got %s", acc.Balance.String())
	}

	// 5. Acquire second order and receive SMS code via PollOrder.
	orderSvc.SetNowFunc(func() time.Time { return baseTime })
	ord2, err := orderSvc.CreateOrder(context.Background(), userID, "dr", "187")
	if err != nil {
		t.Fatalf("create second order: %v", err)
	}
	gw.statusResult = smscontract.ProviderStatusReceived
	gw.codeResult = "482910"
	polled, err := orderSvc.PollOrder(context.Background(), ord2.ID)
	if err != nil || polled.Status != smsdomain.OrderStatusReceived || polled.SMSCode != "482910" {
		t.Fatalf("expected received code 482910, got %+v err=%v", polled, err)
	}
}
