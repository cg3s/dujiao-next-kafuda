package integrationtest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	smsverifywiring "github.com/dujiao-next/internal/bootstrap/smsverify"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/i18n"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	usergormstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	smsapp "github.com/dujiao-next/internal/modules/smsverify/application"
	smscontract "github.com/dujiao-next/internal/modules/smsverify/contract"
	smsdomain "github.com/dujiao-next/internal/modules/smsverify/domain"
	smsstore "github.com/dujiao-next/internal/modules/smsverify/infrastructure/gormstore"
	smsprovider "github.com/dujiao-next/internal/modules/smsverify/infrastructure/provider"
	smshttp "github.com/dujiao-next/internal/modules/smsverify/transport/http"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	walletstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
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

func TestSmsVerifyStorefrontPathMigration(t *testing.T) {
	db := setupSmsTestDB(t)
	if err := db.Migrator().DropColumn(&smsdomain.Setting{}, "StorefrontPath"); err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("INSERT INTO sms_verify_settings (profile, enabled, provider) VALUES (?, ?, ?)",
		smsdomain.DefaultProfile, true, smsdomain.ProviderMock).Error; err != nil {
		t.Fatal(err)
	}
	store := smsstore.New(db)
	for _, want := range []string{"/sms", "/codex-sms"} {
		if err := db.AutoMigrate(&smsdomain.Setting{}); err != nil {
			t.Fatal(err)
		}
		rec, err := store.GetSetting(smsdomain.DefaultProfile)
		if err != nil || rec == nil || !rec.Enabled || rec.Provider != smsdomain.ProviderMock || rec.StorefrontPath != want {
			t.Fatalf("expected enabled mock with path %q after migration: %v", want, err)
		}
		if want == "/sms" {
			rec.StorefrontPath = "/codex-sms"
			if err := store.SaveSetting(rec); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestSmsVerifyStorefrontPath(t *testing.T) {
	db := setupSmsTestDB(t)
	module := smsverifywiring.New(smsverifywiring.Dependencies{
		DB: db, AppSecretKey: "test-only", AdminPath: "/back-office",
	})
	r := gin.New()
	smshttp.RegisterAdminRoutes(r.Group("/api/v1/admin"), module.Handler)
	type result struct {
		Code int                    `json:"status_code"`
		Msg  string                 `json:"msg"`
		Data smsapp.AdminConfigView `json:"data"`
	}
	request := func(method, body, locale string) result {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/admin/sms-verify/config", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Lang", locale)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		var resp result
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		return resp
	}
	check := func(body, wantPath string, wantEnabled bool) {
		t.Helper()
		if body != "" {
			resp := request(http.MethodPut, body, "zh-CN")
			if resp.Code != 0 || resp.Data.StorefrontPath != wantPath {
				t.Fatalf("save path %q: code=%d msg=%q path=%q", wantPath, resp.Code, resp.Msg, resp.Data.StorefrontPath)
			}
		}
		resp := request(http.MethodGet, "", "zh-CN")
		if resp.Code != 0 || resp.Data.StorefrontPath != wantPath {
			t.Fatalf("get config: code=%d path=%q, want %q", resp.Code, resp.Data.StorefrontPath, wantPath)
		}
		if enabled, path := module.Config.StorefrontConfig(); enabled != wantEnabled || path != wantPath {
			t.Fatalf("public config: (%v, %q), want (%v, %q)", enabled, path, wantEnabled, wantPath)
		}
	}

	check("", "/sms", false)
	check(`{"provider":"mock","enabled":true,"storefront_path":"/codex-sms/"}`, "/codex-sms", true)
	for _, lang := range []string{"zh-CN", "zh-TW", "en-US"} {
		resp := request(http.MethodPut, `{"enabled":false,"storefront_path":"/back-office"}`, lang)
		const key = "error.sms_verify_storefront_path_invalid"
		if resp.Code != http.StatusBadRequest || resp.Msg == key || resp.Msg != i18n.T(lang, key) {
			t.Fatalf("expected translated conflict error in %s, got code=%d msg=%q", lang, resp.Code, resp.Msg)
		}
	}
	check("", "/codex-sms", true)                                     // 拒绝冲突时，原路径和开关均不变。
	check(`{"provider":"mock","enabled":false}`, "/codex-sms", false) // 旧客户端省略路径。
	check(`{"provider":"mock","enabled":true,"storefront_path":""}`, "/sms", true)
	check(`{"provider":"smsman","enabled":true,"storefront_path":"/custom"}`, "/custom", false) // 未配置 API Key。
	if err := db.Model(&smsdomain.Setting{}).Where("profile = ?", smsdomain.DefaultProfile).
		Update("storefront_path", "//example.invalid").Error; err != nil {
		t.Fatal(err)
	}
	check("", "/sms", false)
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
	if _, err := orderSvc.CreateOrder(context.Background(), userID, "dr", "187", ""); !errors.Is(err, smscontract.ErrAcquireFailed) {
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
	ord, err := orderSvc.CreateOrder(context.Background(), userID, "dr", "187", "")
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
	ord2, err := orderSvc.CreateOrder(context.Background(), userID, "dr", "187", "")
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
	ord, err := orderSvc.CreateOrder(context.Background(), buyerID, "2754", "1", "")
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

func TestSmsVerifyCouponPreviewConsumeAndRollback(t *testing.T) {
	dsn := fmt.Sprintf("file:smsverify_coupon_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	// Enforce SQLite MaxOpenConns=1 to catch any nested-connection deadlock bugs!
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	sqlDB.SetMaxOpenConns(1)

	if err := db.AutoMigrate(
		&smsdomain.Setting{},
		&smsdomain.CatalogCache{},
		&smsdomain.ActivationOrder{},
		&walletdomain.Account{},
		&walletdomain.Transaction{},
		&coupondomain.Coupon{},
		&coupondomain.CouponUsage{},
		&userdomain.User{},
		&productdomain.Product{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	gw := &stubGateway{}
	store := smsstore.New(db)
	walletRepo := walletstore.New(db)
	walletSvc := walletapp.NewService(walletapp.Options{Repository: walletRepo, Transactions: walletRepo})
	couponStore := coupongormstore.New(db)
	usageStore := coupongormstore.NewUsageStore(db)
	userStore := usergormstore.New(db)

	configSvc := smsapp.NewConfigService(store, "test-secret-key-32bytes", func(_ smscontract.GatewayOptions) (smscontract.ProviderGateway, error) {
		return gw, nil
	})
	catalogSvc := smsapp.NewCatalogService(store, configSvc)
	orderSvc := smsapp.NewOrderService(store, configSvc, catalogSvc, walletBridge{svc: walletSvc}, nil)
	orderSvc.SetCouponPort(smsverifywiring.NewCouponAdapter(db, couponStore, usageStore, userStore))

	customPath := "/codex-sms" // 改访问路径后，优惠券仍按商品的固定 /sms 绑定识别。
	if _, err := configSvc.UpdateConfig(smsapp.UpdateConfigInput{
		Enabled:          true,
		StorefrontPath:   &customPath,
		Provider:         smsdomain.ProviderSMSActivate,
		APIKey:           "test-key",
		UpstreamCurrency: "CNY",
		ExchangeRate:     "1.00",
		Currency:         "CNY",
		MarkupPercent:    "50",
		MinPrice:         "1.00",
		CancelMinSeconds: 120,
		ExpireSeconds:    900,
	}); err != nil {
		t.Fatalf("update config: %v", err)
	}
	if _, err := catalogSvc.SyncCatalog(context.Background()); err != nil {
		t.Fatalf("sync catalog: %v", err)
	}
	// dr / 187 catalog sale price = 2.00 * 1.50 = 3.00 CNY.

	userA := &userdomain.User{Email: "a@example.com", PasswordHash: "x", Status: constants.UserStatusActive}
	userB := &userdomain.User{Email: "b@example.com", PasswordHash: "x", Status: constants.UserStatusActive}
	if err := db.Create(userA).Error; err != nil {
		t.Fatalf("create userA: %v", err)
	}
	if err := db.Create(userB).Error; err != nil {
		t.Fatalf("create userB: %v", err)
	}

	smsProd := &productdomain.Product{CategoryID: 1, Slug: "global-sms", TitleJSON: jsonmap.JSON{"zh-CN": "全球短信接码"}, RoutePath: "/sms", IsActive: true}
	otherProd := &productdomain.Product{CategoryID: 1, Slug: "chatgpt-plus", TitleJSON: jsonmap.JSON{"zh-CN": "ChatGPT"}, RoutePath: "", IsActive: true}
	if err := db.Create(smsProd).Error; err != nil {
		t.Fatalf("create sms product: %v", err)
	}
	if err := db.Create(otherProd).Error; err != nil {
		t.Fatalf("create other product: %v", err)
	}

	// Coupons:
	// 1. ALL1: site-wide 1.00 off, usage_limit=1, per_user_limit=1
	allCoupon := &coupondomain.Coupon{
		Code:         "ALL1",
		Type:         constants.CouponTypeFixed,
		Value:        money.FromDecimal(decimal.RequireFromString("1.00")),
		UsageLimit:   1,
		PerUserLimit: 1,
		ScopeType:    constants.ScopeTypeAll,
		IsActive:     true,
	}
	// 2. FREE5: site-wide 5.00 off (covers full 3.00 order -> pay 0.00!)
	freeCoupon := &coupondomain.Coupon{
		Code:         "FREE5",
		Type:         constants.CouponTypeFixed,
		Value:        money.FromDecimal(decimal.RequireFromString("5.00")),
		UsageLimit:   1,
		PerUserLimit: 1,
		ScopeType:    constants.ScopeTypeAll,
		IsActive:     true,
	}
	// 3. SMSPROD20: product-scoped 20% off targeting /sms catalog product
	smsProdCoupon := &coupondomain.Coupon{
		Code:        "SMSPROD20",
		Type:        constants.CouponTypePercent,
		Value:       money.FromDecimal(decimal.RequireFromString("20.00")),
		ScopeType:   constants.ScopeTypeProduct,
		ScopeRefIDs: fmt.Sprintf("[%d]", smsProd.ID),
		IsActive:    true,
	}
	// 4. OTHERONLY: product-scoped targeting non-/sms product -> must reject on /sms
	otherProdCoupon := &coupondomain.Coupon{
		Code:        "OTHERONLY",
		Type:        constants.CouponTypeFixed,
		Value:       money.FromDecimal(decimal.RequireFromString("1.00")),
		ScopeType:   constants.ScopeTypeProduct,
		ScopeRefIDs: fmt.Sprintf("[%d]", otherProd.ID),
		IsActive:    true,
	}
	// 5. OWNERA: personal coupon owned exclusively by userA
	ownerCoupon := &coupondomain.Coupon{
		Code:        "OWNERA",
		Type:        constants.CouponTypeFixed,
		Value:       money.FromDecimal(decimal.RequireFromString("1.50")),
		ScopeType:   constants.ScopeTypeAll,
		OwnerUserID: userA.ID,
		IsActive:    true,
	}
	for _, c := range []*coupondomain.Coupon{allCoupon, freeCoupon, smsProdCoupon, otherProdCoupon, ownerCoupon} {
		if err := couponStore.Create(c); err != nil {
			t.Fatalf("create coupon %s: %v", c.Code, err)
		}
	}

	// 1. Preview checks (site-wide, /sms product-scoped, wrong product-scoped, personal owner mismatch).
	preview, err := orderSvc.PreviewOrder(userA.ID, "dr", "187", "ALL1")
	if err != nil {
		t.Fatalf("preview ALL1: %v", err)
	}
	if preview.OriginalAmount != "3.00" || preview.CouponDiscount != "1.00" || preview.PayAmount != "2.00" || preview.CouponCode != "ALL1" {
		t.Fatalf("unexpected ALL1 preview: %+v", preview)
	}

	smsProdPreview, err := orderSvc.PreviewOrder(userA.ID, "dr", "187", "SMSPROD20")
	if err != nil {
		t.Fatalf("preview SMSPROD20: %v", err)
	}
	if smsProdPreview.CouponDiscount != "0.60" || smsProdPreview.PayAmount != "2.40" {
		t.Fatalf("unexpected SMSPROD20 preview: %+v", smsProdPreview)
	}

	if _, err := orderSvc.PreviewOrder(userA.ID, "dr", "187", "OTHERONLY"); !errors.Is(err, smscontract.ErrCouponScopeInvalid) {
		t.Fatalf("expected ErrCouponScopeInvalid for OTHERONLY, got %v", err)
	}
	if _, err := orderSvc.PreviewOrder(userB.ID, "dr", "187", "OWNERA"); !errors.Is(err, smscontract.ErrCouponOwnerMismatch) {
		t.Fatalf("expected ErrCouponOwnerMismatch for userB on OWNERA, got %v", err)
	}

	// 2. Insufficient wallet balance -> coupon MUST be released immediately (used_count back to 0).
	if err := walletSvc.CreditByReference(userA.ID, money.FromDecimal(decimal.RequireFromString("1.00")), "CNY", constants.WalletTxnTypeRecharge, "seed-a-low", "seed"); err != nil {
		t.Fatalf("seed userA low balance: %v", err)
	}
	if _, err := orderSvc.CreateOrder(context.Background(), userA.ID, "dr", "187", "ALL1"); !errors.Is(err, smscontract.ErrInsufficientBalance) {
		t.Fatalf("expected ErrInsufficientBalance, got %v", err)
	}
	reloadedAll, _ := couponStore.GetByID(allCoupon.ID)
	if reloadedAll.UsedCount != 0 {
		t.Fatalf("expected ALL1 used_count=0 after failed wallet debit, got %d", reloadedAll.UsedCount)
	}

	// 3. Top up wallet to 10.00 -> upstream acquire failure MUST refund wallet AND release coupon!
	if err := walletSvc.CreditByReference(userA.ID, money.FromDecimal(decimal.RequireFromString("9.00")), "CNY", constants.WalletTxnTypeRecharge, "seed-a-topup", "seed"); err != nil {
		t.Fatalf("topup userA: %v", err)
	}
	gw.acquireErr = errors.New("NO_NUMBERS")
	if _, err := orderSvc.CreateOrder(context.Background(), userA.ID, "dr", "187", "ALL1"); !errors.Is(err, smscontract.ErrAcquireFailed) {
		t.Fatalf("expected ErrAcquireFailed, got %v", err)
	}
	accA, _ := walletSvc.GetAccount(userA.ID)
	if !accA.Balance.Decimal.Equal(decimal.RequireFromString("10.00")) {
		t.Fatalf("expected wallet restored to 10.00 after acquire failure, got %s", accA.Balance.String())
	}
	reloadedAll, _ = couponStore.GetByID(allCoupon.ID)
	if reloadedAll.UsedCount != 0 {
		t.Fatalf("expected ALL1 used_count=0 after acquire failure, got %d", reloadedAll.UsedCount)
	}

	// 4. Successful partial-discount purchase -> deducts only 2.00 (balance=8.00), enforces usage_limit=1,
	//    and cancelling after 2m refunds 2.00 AND releases ALL1 back to used_count=0!
	gw.acquireErr = nil
	baseTime := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	orderSvc.SetNowFunc(func() time.Time { return baseTime })

	ord, err := orderSvc.CreateOrder(context.Background(), userA.ID, "dr", "187", "ALL1")
	if err != nil {
		t.Fatalf("create discounted order: %v", err)
	}
	if ord.OriginalAmount.Decimal.StringFixed(2) != "3.00" || ord.CouponDiscount.Decimal.StringFixed(2) != "1.00" || ord.SaleAmount.Decimal.StringFixed(2) != "2.00" || ord.CouponCode != "ALL1" {
		t.Fatalf("unexpected discounted order amounts: %+v", ord)
	}
	accA, _ = walletSvc.GetAccount(userA.ID)
	if !accA.Balance.Decimal.Equal(decimal.RequireFromString("8.00")) {
		t.Fatalf("expected balance 8.00 after 2.00 net debit, got %s", accA.Balance.String())
	}
	// Coupon usage_limit=1 blocks immediate reuse.
	if _, err := orderSvc.CreateOrder(context.Background(), userA.ID, "dr", "187", "ALL1"); !errors.Is(err, smscontract.ErrCouponUsageLimit) {
		t.Fatalf("expected ErrCouponUsageLimit on second use, got %v", err)
	}

	// Cancel after 2m -> refunds 2.00 -> balance=10.00, ALL1 used_count=0!
	orderSvc.SetNowFunc(func() time.Time { return baseTime.Add(125 * time.Second) })
	cancelled, err := orderSvc.CancelOrder(context.Background(), userA.ID, ord.OrderNo)
	if err != nil || cancelled.Status != smsdomain.OrderStatusRefunded {
		t.Fatalf("cancel discounted order: %+v err=%v", cancelled, err)
	}
	accA, _ = walletSvc.GetAccount(userA.ID)
	if !accA.Balance.Decimal.Equal(decimal.RequireFromString("10.00")) {
		t.Fatalf("expected balance 10.00 after refund, got %s", accA.Balance.String())
	}
	reloadedAll, _ = couponStore.GetByID(allCoupon.ID)
	if reloadedAll.UsedCount != 0 {
		t.Fatalf("expected ALL1 used_count=0 after cancel refund, got %d", reloadedAll.UsedCount)
	}

	// 5. Full-coverage (100% discount -> 0.00 payable) with 0.00 wallet balance on userB!
	orderSvc.SetNowFunc(func() time.Time { return baseTime })
	freeOrd, err := orderSvc.CreateOrder(context.Background(), userB.ID, "dr", "187", "FREE5")
	if err != nil {
		t.Fatalf("create 0.00 full-coupon order: %v", err)
	}
	if freeOrd.OriginalAmount.Decimal.StringFixed(2) != "3.00" || freeOrd.CouponDiscount.Decimal.StringFixed(2) != "3.00" || freeOrd.SaleAmount.Decimal.StringFixed(2) != "0.00" {
		t.Fatalf("unexpected 0.00 order amounts: %+v", freeOrd)
	}
	reloadedFree, _ := couponStore.GetByID(freeCoupon.ID)
	if reloadedFree.UsedCount != 1 {
		t.Fatalf("expected FREE5 used_count=1, got %d", reloadedFree.UsedCount)
	}

	// Cancel 0.00 order after 2m -> releases FREE5 without failing on zero-amount wallet refund!
	orderSvc.SetNowFunc(func() time.Time { return baseTime.Add(130 * time.Second) })
	freeCancelled, err := orderSvc.CancelOrder(context.Background(), userB.ID, freeOrd.OrderNo)
	if err != nil || freeCancelled.Status != smsdomain.OrderStatusRefunded {
		t.Fatalf("cancel 0.00 order: %+v err=%v", freeCancelled, err)
	}
	reloadedFree, _ = couponStore.GetByID(freeCoupon.ID)
	if reloadedFree.UsedCount != 0 {
		t.Fatalf("expected FREE5 used_count=0 after cancel, got %d", reloadedFree.UsedCount)
	}
}

type countingStore struct {
	smscontract.Store
	cacheReads    int
	metadataReads int
}

func (c *countingStore) GetCatalogCache(profile string) (*smsdomain.CatalogCache, error) {
	c.cacheReads++
	return c.Store.GetCatalogCache(profile)
}

func (c *countingStore) GetCatalogCacheMetadata(profile string) (*smsdomain.CatalogCacheMetadata, error) {
	c.metadataReads++
	return c.Store.GetCatalogCacheMetadata(profile)
}

func TestCatalogMemoryCacheAndScheduledAutoRefresh(t *testing.T) {
	db := setupSmsTestDB(t)
	baseStore := smsstore.New(db)
	store := &countingStore{Store: baseStore}
	configSvc := smsapp.NewConfigService(store, "test-secret-key-32bytes", smsprovider.NewGateway)
	catalogSvc := smsapp.NewCatalogService(store, configSvc)

	// 1. Default refresh interval is 300s; setting -1 disables scheduled refresh; clamping works.
	cfg, err := configSvc.GetAdminConfig()
	if err != nil || cfg.CatalogRefreshIntervalSeconds != 300 {
		t.Fatalf("expected default catalog_refresh_interval_seconds=300, got %+v err=%v", cfg, err)
	}

	disabledInterval := -1
	cfg, err = configSvc.UpdateConfig(smsapp.UpdateConfigInput{
		Enabled:                       true,
		Provider:                      smsdomain.ProviderMock,
		CatalogRefreshIntervalSeconds: &disabledInterval,
	})
	if err != nil || cfg.CatalogRefreshIntervalSeconds != -1 {
		t.Fatalf("expected disabled interval -1, got %+v err=%v", cfg, err)
	}
	refreshed, err := catalogSvc.RefreshCatalogIfDue(context.Background())
	if err != nil || refreshed {
		t.Fatalf("expected RefreshCatalogIfDue skipped when interval=-1, got refreshed=%v err=%v", refreshed, err)
	}

	// 2. Enable 60s refresh interval -> first tick refreshes because catalog has never synced.
	refreshSec := 60
	cfg, err = configSvc.UpdateConfig(smsapp.UpdateConfigInput{
		Enabled:                       true,
		Provider:                      smsdomain.ProviderMock,
		CatalogRefreshIntervalSeconds: &refreshSec,
	})
	if err != nil || cfg.CatalogRefreshIntervalSeconds != 60 {
		t.Fatalf("expected interval 60, got %+v err=%v", cfg, err)
	}
	refreshed, err = catalogSvc.RefreshCatalogIfDue(context.Background())
	if err != nil || !refreshed {
		t.Fatalf("expected first RefreshCatalogIfDue to sync, got refreshed=%v err=%v", refreshed, err)
	}

	// Second tick immediately after -> skipped because SyncedAt is fresh (< 60s).
	fullReadsBeforeTick, metadataBeforeTick := store.cacheReads, store.metadataReads
	refreshed, err = catalogSvc.RefreshCatalogIfDue(context.Background())
	if err != nil || refreshed {
		t.Fatalf("expected second RefreshCatalogIfDue to skip fresh catalog, got refreshed=%v err=%v", refreshed, err)
	}
	if store.cacheReads != fullReadsBeforeTick || store.metadataReads != metadataBeforeTick+1 {
		t.Fatalf("scheduled freshness check loaded catalog JSON: full=%d metadata=%d", store.cacheReads-fullReadsBeforeTick, store.metadataReads-metadataBeforeTick)
	}

	// 3. Public service & country queries hit in-memory cache with zero additional DB reads.
	readsBefore := store.cacheReads
	services, syncedAt, err := catalogSvc.ListPublicServicesWithMeta()
	if err != nil || len(services) == 0 || syncedAt == nil {
		t.Fatalf("expected cached services with syncedAt, got len=%d syncedAt=%v err=%v", len(services), syncedAt, err)
	}
	countries, cSyncedAt, err := catalogSvc.ListServiceCountriesWithMeta(services[0].ServiceCode)
	if err != nil || len(countries) == 0 || cSyncedAt == nil {
		t.Fatalf("expected cached countries, got len=%d err=%v", len(countries), err)
	}
	if store.cacheReads != readsBefore {
		t.Fatalf("expected 0 DB reads when served from in-memory cache, got %d", store.cacheReads-readsBefore)
	}

	// 4. InvalidateCache forces next read to reload from DB.
	catalogSvc.InvalidateCache()
	_, _, err = catalogSvc.ListPublicServicesWithMeta()
	if err != nil {
		t.Fatalf("reload after invalidate: %v", err)
	}
	if store.cacheReads != readsBefore+1 {
		t.Fatalf("expected 1 DB read after InvalidateCache, got %d", store.cacheReads-readsBefore)
	}

	// 5. Backdate SyncedAt past 60s -> RefreshCatalogIfDue refreshes again.
	staleAt := time.Now().Add(-2 * time.Minute)
	if err := db.Model(&smsdomain.CatalogCache{}).
		Where("profile = ?", smsdomain.DefaultProfile).
		Update("synced_at", &staleAt).Error; err != nil {
		t.Fatalf("backdate synced_at: %v", err)
	}
	refreshed, err = catalogSvc.RefreshCatalogIfDue(context.Background())
	if err != nil || !refreshed {
		t.Fatalf("expected stale catalog to refresh, got refreshed=%v err=%v", refreshed, err)
	}
}
