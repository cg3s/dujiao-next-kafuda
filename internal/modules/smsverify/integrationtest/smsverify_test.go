package integrationtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	smsapp "github.com/dujiao-next/internal/modules/smsverify/application"
	smscontract "github.com/dujiao-next/internal/modules/smsverify/contract"
	smsdomain "github.com/dujiao-next/internal/modules/smsverify/domain"
	smsstore "github.com/dujiao-next/internal/modules/smsverify/infrastructure/gormstore"
	smsprovider "github.com/dujiao-next/internal/modules/smsverify/infrastructure/provider"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	walletstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type stubGateway struct {
	mu            sync.Mutex
	acquireErr    error
	cancelErr     error
	statusResult  string
	codeResult    string
	cancelCalls   int
	completeCalls int
	seq           int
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
	return g.cancelErr
}

func (g *stubGateway) CompleteActivation(context.Context, string) error {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.completeCalls++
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

func setupSmsTestDB(t *testing.T) *gorm.DB {
	t.Helper()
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
	return db
}

func TestSmsVerifyLifecycleEncryptionAndRefundSafety(t *testing.T) {
	db := setupSmsTestDB(t)

	gw := &stubGateway{}
	store := smsstore.New(db)
	walletRepo := walletstore.New(db)
	walletSvc := walletapp.NewService(walletapp.Options{Repository: walletRepo, Transactions: walletRepo})
	configSvc := smsapp.NewConfigService(store, "test-secret-key-32bytes", func(_ smscontract.GatewayOptions) (smscontract.ProviderGateway, error) {
		return gw, nil
	})
	catalogSvc := smsapp.NewCatalogService(store, configSvc)
	orderSvc := smsapp.NewOrderService(store, configSvc, catalogSvc, walletBridge{svc: walletSvc}, nil)

	// 1. Save encrypted API key -> raw DB ciphertext must not contain plaintext & admin view must mask key.
	view, err := configSvc.UpdateConfig(smsapp.UpdateConfigInput{
		Enabled:          true,
		Provider:         smsdomain.ProviderSMSActivate,
		APIKey:           "super-secret-sms-key-999",
		UpstreamCurrency: "CNY",
		ExchangeRate:     "1.00",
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
	snapshot, err := catalogSvc.SyncCatalog(context.Background())
	if err != nil {
		t.Fatalf("sync catalog: %v", err)
	}
	if len(snapshot.Items) != 2 {
		t.Fatalf("expected 2 services, got %d", len(snapshot.Items))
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

	// 4. Acquire succeeds -> deducts 3.00 (balance=7.00), cancel before 2m rejected, upstream cancel rejection blocks refund, cancel after 2m refunds once!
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

	// After 2 minutes, if upstream refuses cancel -> ErrCancelRejected and wallet MUST NOT be refunded!
	orderSvc.SetNowFunc(func() time.Time { return baseTime.Add(125 * time.Second) })
	gw.cancelErr = smscontract.ErrCancelRejected
	if _, err := orderSvc.CancelOrder(context.Background(), userID, ord.OrderNo); !errors.Is(err, smscontract.ErrCancelRejected) {
		t.Fatalf("expected ErrCancelRejected when upstream declines cancel, got %v", err)
	}
	acc, _ = walletSvc.GetAccount(userID)
	if !acc.Balance.Decimal.Equal(decimal.RequireFromString("7.00")) {
		t.Fatalf("expected balance to remain 7.00 when upstream refused cancel, got %s", acc.Balance.String())
	}

	// Once upstream confirms cancel -> refunds 3.00 -> balance returns to 10.00.
	gw.cancelErr = nil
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

	// 5. Acquire second order, receive SMS code via PollOrder, and verify upstream CompleteActivation callback fires.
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
	if gw.completeCalls != 1 {
		t.Fatalf("expected 1 CompleteActivation callback, got %d", gw.completeCalls)
	}
}

func TestSMSManV2ProviderExchangeRateAndCheckboxSelection(t *testing.T) {
	var mu sync.Mutex
	smsReady := false
	rejectRefused := false
	statusCalls := []string{}

	mockSMSMan := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("token") != "smsman-live-token" {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error_code": "bad_token", "error_msg": "Invalid token"})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/control/get-balance":
			_ = json.NewEncoder(w).Encode(map[string]any{"balance": "42.85"})
		case "/control/countries":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"1": map[string]any{"id": "1", "title": "United States"},
				"6": map[string]any{"id": "6", "title": "Indonesia"},
			})
		case "/control/applications":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"2754": map[string]any{"id": "2754", "title": "OpenAI"},
				"102":  map[string]any{"id": "102", "title": "Google,youtube,Gmail"},
				"3100": map[string]any{"id": "3100", "title": "Claude"},
				"3":    map[string]any{"id": "3", "title": "Telegram"},
			})
		case "/control/get-prices":
			if r.URL.Query().Get("currency") != "USD" {
				t.Errorf("expected currency=USD on get-prices, got %q", r.URL.Query().Get("currency"))
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"1": map[string]any{
					"2754": map[string]any{"cost": "0.50", "count": 88},
					"102":  map[string]any{"cost": "0.30", "count": 120},
					"3100": map[string]any{"cost": "0.60", "count": 45},
					"3":    map[string]any{"cost": "0.40", "count": 300},
				},
				"6": map[string]any{
					"3": map[string]any{"cost": "0.15", "count": 500},
				},
			})
		case "/control/get-number":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id":     998877,
				"country_id":     1,
				"application_id": 2754,
				"number":         "14155550199",
			})
		case "/control/get-sms":
			mu.Lock()
			ready := smsReady
			mu.Unlock()
			if !ready {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"request_id": 998877,
					"error_code": "wait_sms",
					"error_msg":  "Still waiting for SMS",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id": 998877,
				"number":     "14155550199",
				"sms_code":   "739104",
			})
		case "/control/set-status":
			st := r.URL.Query().Get("status")
			mu.Lock()
			statusCalls = append(statusCalls, st)
			refused := rejectRefused
			mu.Unlock()
			if st == "reject" && refused {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"error_code": "early_cancel",
					"error_msg":  "Cannot reject before 2 minutes",
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id": 998877,
				"success":    true,
			})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer mockSMSMan.Close()

	db := setupSmsTestDB(t)
	store := smsstore.New(db)
	walletRepo := walletstore.New(db)
	walletSvc := walletapp.NewService(walletapp.Options{Repository: walletRepo, Transactions: walletRepo})
	configSvc := smsapp.NewConfigService(store, "test-secret-key-32bytes", smsprovider.NewGateway)
	catalogSvc := smsapp.NewCatalogService(store, configSvc)
	orderSvc := smsapp.NewOrderService(store, configSvc, catalogSvc, walletBridge{svc: walletSvc}, nil)

	// Configure SMS-Man with default USD -> CNY exchange rate 7.30, 30% markup, and preset common services [openai, google, claude].
	cfgView, err := configSvc.UpdateConfig(smsapp.UpdateConfigInput{
		Enabled:          true,
		Provider:         smsdomain.ProviderSMSMan,
		APIBaseURL:       mockSMSMan.URL + "/control",
		APIKey:           "smsman-live-token",
		UpstreamCurrency: "USD",
		ExchangeRate:     "7.30",
		Currency:         "CNY",
		MarkupPercent:    "30",
		MinPrice:         "1.00",
		CancelMinSeconds: 120,
		ExpireSeconds:    900,
		ServiceAllowlist: []string{"openai", "google", "claude"},
	})
	if err != nil {
		t.Fatalf("update smsman config: %v", err)
	}
	if cfgView.Provider != smsdomain.ProviderSMSMan || cfgView.UpstreamCurrency != "USD" || cfgView.ExchangeRate != "7.3000" {
		t.Fatalf("unexpected smsman config view: %+v", cfgView)
	}

	// TestConnection returns balance + USD.
	bal, curr, err := configSvc.TestConnection(context.Background())
	if err != nil || bal != "42.85" || curr != "USD" {
		t.Fatalf("unexpected test connection: bal=%q curr=%q err=%v", bal, curr, err)
	}

	// SyncCatalog matches featured preset aliases (OpenAI/Google/Claude = 3 published services)
	// while exposing ALL 4 upstream services in AvailableServices for admin checkbox picking!
	snap, err := catalogSvc.SyncCatalog(context.Background())
	if err != nil {
		t.Fatalf("sync smsman catalog: %v", err)
	}
	if len(snap.Items) != 3 {
		t.Fatalf("expected 3 published featured services (openai/google/claude), got %d: %+v", len(snap.Items), snap.Items)
	}
	if snap.Items[0].FeaturedKey != "openai" || snap.Items[1].FeaturedKey != "google" || snap.Items[2].FeaturedKey != "claude" {
		t.Fatalf("expected featured ordering openai -> google -> claude, got %+v", snap.Items)
	}
	// Verify USD->CNY conversion: OpenAI $0.50 * 7.30 * 1.30 = 4.745 -> 4.75 CNY!
	if snap.Items[0].MinPrice != "4.75" {
		t.Fatalf("expected OpenAI sale price 4.75 CNY, got %s", snap.Items[0].MinPrice)
	}
	if len(snap.AvailableServices) != 4 {
		t.Fatalf("expected all 4 upstream services in AvailableServices, got %d", len(snap.AvailableServices))
	}

	// Admin ticks Telegram ("3") in addition to OpenAI ("2754") and recomputes from cache WITHOUT another upstream call.
	if _, err := configSvc.UpdateConfig(smsapp.UpdateConfigInput{
		Enabled:          true,
		Provider:         smsdomain.ProviderSMSMan,
		APIBaseURL:       mockSMSMan.URL + "/control",
		UpstreamCurrency: "USD",
		ExchangeRate:     "7.30",
		Currency:         "CNY",
		MarkupPercent:    "30",
		MinPrice:         "1.00",
		CancelMinSeconds: 120,
		ExpireSeconds:    900,
		ServiceAllowlist: []string{"2754", "102", "3100", "3"},
	}); err != nil {
		t.Fatalf("update allowlist: %v", err)
	}
	recomputed, err := catalogSvc.RecomputeFromCache()
	if err != nil || recomputed == nil || len(recomputed.Items) != 4 {
		t.Fatalf("expected 4 published services after checkbox selection recompute, got %+v err=%v", recomputed, err)
	}

	// End-to-end purchase -> waiting_code -> poll wait_sms -> poll sms_code -> close callback!
	const buyerID = uint(99)
	if err := walletSvc.CreditByReference(buyerID, money.FromDecimal(decimal.RequireFromString("20.00")), "CNY", constants.WalletTxnTypeRecharge, "seed-99", "seed"); err != nil {
		t.Fatalf("seed buyer wallet: %v", err)
	}
	ord, err := orderSvc.CreateOrder(context.Background(), buyerID, "2754", "1")
	if err != nil {
		t.Fatalf("create smsman order: %v", err)
	}
	if ord.UpstreamActivationID != "998877" || ord.PhoneNumber != "14155550199" || ord.SaleAmount.Decimal.StringFixed(2) != "4.75" {
		t.Fatalf("unexpected smsman order: %+v", ord)
	}

	// Poll while wait_sms -> stays waiting_code.
	stillWaiting, err := orderSvc.PollOrder(context.Background(), ord.ID)
	if err != nil || stillWaiting.Status != smsdomain.OrderStatusWaitingCode {
		t.Fatalf("expected waiting_code on wait_sms, got %+v err=%v", stillWaiting, err)
	}

	// Poll once SMS arrives -> transitions to received and notifies SMS-Man status=close!
	mu.Lock()
	smsReady = true
	mu.Unlock()
	received, err := orderSvc.PollOrder(context.Background(), ord.ID)
	if err != nil || received.Status != smsdomain.OrderStatusReceived || received.SMSCode != "739104" {
		t.Fatalf("expected received sms_code 739104, got %+v err=%v", received, err)
	}
	mu.Lock()
	calls := append([]string{}, statusCalls...)
	mu.Unlock()
	if len(calls) != 1 || calls[0] != "close" {
		t.Fatalf("expected set-status close callback on SMS receipt, got %v", calls)
	}

	// Switch markup mode to fixed amount (+2.00 CNY): $0.50 * 7.30 + 2.00 = 5.65 CNY.
	fixedCfg, err := configSvc.UpdateConfig(smsapp.UpdateConfigInput{
		Enabled:          true,
		Provider:         smsdomain.ProviderSMSMan,
		APIBaseURL:       mockSMSMan.URL + "/control",
		UpstreamCurrency: "USD",
		ExchangeRate:     "7.30",
		Currency:         "CNY",
		MarkupMode:       smsdomain.MarkupModeFixed,
		MarkupPercent:    "30",
		MarkupAmount:     "2.00",
		MinPrice:         "1.00",
		CancelMinSeconds: 120,
		ExpireSeconds:    900,
		ServiceAllowlist: []string{"2754", "102", "3100", "3"},
	})
	if err != nil {
		t.Fatalf("update fixed markup config: %v", err)
	}
	if fixedCfg.MarkupMode != smsdomain.MarkupModeFixed || fixedCfg.MarkupAmount != "2.00" {
		t.Fatalf("unexpected fixed markup view: %+v", fixedCfg)
	}
	fixedRecomputed, err := catalogSvc.RecomputeFromCache()
	if err != nil || fixedRecomputed == nil {
		t.Fatalf("recompute fixed markup: %v", err)
	}
	var openaiFixedPrice string
	for _, item := range fixedRecomputed.Items {
		if item.ServiceCode == "2754" {
			openaiFixedPrice = item.MinPrice
			break
		}
	}
	if openaiFixedPrice != "5.65" {
		t.Fatalf("expected OpenAI fixed-markup price 5.65 CNY (0.50*7.30+2.00), got %q", openaiFixedPrice)
	}
}
