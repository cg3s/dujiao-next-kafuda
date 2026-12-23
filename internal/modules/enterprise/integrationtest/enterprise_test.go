package integrationtest

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"

	enterprisewiring "github.com/dujiao-next/internal/bootstrap/enterprise"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/crypto"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	couponapp "github.com/dujiao-next/internal/modules/coupon/application"
	couponcontract "github.com/dujiao-next/internal/modules/coupon/contract"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	enterpriseapp "github.com/dujiao-next/internal/modules/enterprise/application"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	enterprisegormstore "github.com/dujiao-next/internal/modules/enterprise/infrastructure/gormstore"
	emailverificationdomain "github.com/dujiao-next/internal/modules/identity/emailverification/domain"
	emailverificationstore "github.com/dujiao-next/internal/modules/identity/emailverification/infrastructure/gormstore"
	externalidentitydomain "github.com/dujiao-next/internal/modules/identity/externalidentity/domain"
	externalidentitystore "github.com/dujiao-next/internal/modules/identity/externalidentity/infrastructure/gormstore"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	userauthapp "github.com/dujiao-next/internal/modules/identity/userauth/application"
	userauthgormstore "github.com/dujiao-next/internal/modules/identity/userauth/infrastructure/gormstore"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/mailbrand"
	"github.com/dujiao-next/internal/shared/money"
)

type captureEmailSender struct {
	lastTo      string
	lastCode    string
	lastPurpose string
	lastLocale  string
	sentCount   int
}

func (s *captureEmailSender) SendVerifyCode(toEmail, code, purpose, locale string, _ mailbrand.Brand) error {
	s.lastTo = toEmail
	s.lastCode = code
	s.lastPurpose = purpose
	s.lastLocale = locale
	s.sentCount++
	return nil
}

type noopBrandResolver struct{}

func (noopBrandResolver) ResolveEmailBrand(_ context.Context) (mailbrand.Brand, error) {
	return mailbrand.Brand{SiteName: "TestShop", SiteURL: "https://shop.test"}, nil
}

type testEnv struct {
	db          *gorm.DB
	mod         *enterprisewiring.Module
	verifySvc   *enterpriseapp.VerificationService
	couponSvc   *couponapp.Service
	couponStore *coupongormstore.Store
	userStore   *userstore.Store
	vCodeStore  *emailverificationstore.Store
	settingSvc  *settingsapp.Service
	emailSender *captureEmailSender
	product     *productdomain.Product
	sku         *productdomain.ProductSKU
	userA       *userdomain.User
	userB       *userdomain.User
}

func setupEnterpriseTestEnv(t *testing.T) *testEnv {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	models := append([]any{
		&userdomain.User{},
		&externalidentitydomain.Identity{},
		&emailverificationdomain.Code{},
		&coupondomain.Coupon{},
		&coupondomain.CouponUsage{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&settingsstore.SettingRecord{},
	}, enterprisegormstore.AutoMigrateModels()...)
	if err := db.AutoMigrate(models...); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	uStore := userstore.New(db)
	userA := &userdomain.User{Email: "personal-a@gmail.com", PasswordHash: "x", Locale: "zh-CN", Status: constants.UserStatusActive}
	userB := &userdomain.User{Email: "personal-b@gmail.com", PasswordHash: "x", Locale: "en-US", Status: constants.UserStatusActive}
	if err := db.Create(userA).Error; err != nil {
		t.Fatalf("create userA: %v", err)
	}
	if err := db.Create(userB).Error; err != nil {
		t.Fatalf("create userB: %v", err)
	}

	prod := &productdomain.Product{
		Slug:            "chatgpt-plus",
		TitleJSON:       jsonmap.JSON{"zh-CN": "ChatGPT Plus", "en-US": "ChatGPT Plus"},
		PriceAmount:     money.FromDecimal(decimal.NewFromInt(100)),
		FulfillmentType: constants.FulfillmentTypeManual,
		PurchaseType:    constants.ProductPurchaseMember,
		IsActive:        true,
	}
	if err := db.Create(prod).Error; err != nil {
		t.Fatalf("create product: %v", err)
	}
	sku := &productdomain.ProductSKU{
		ProductID:   prod.ID,
		SKUCode:     "PLUS-1M",
		PriceAmount: money.FromDecimal(decimal.NewFromInt(100)),
		IsActive:    true,
	}
	if err := db.Create(sku).Error; err != nil {
		t.Fatalf("create sku: %v", err)
	}

	settingSvc := settingsapp.NewService(settingsstore.New(db))
	vCodeStore := emailverificationstore.New(db)
	cStore := coupongormstore.New(db)
	cUsageStore := coupongormstore.NewUsageStore(db)
	pStore := productgormstore.NewProductStore(db)
	skuStore := productgormstore.NewSKUStore(db)

	mod := enterprisewiring.New(enterprisewiring.Dependencies{
		DB:              db,
		SecretKey:       "test-secret-key-for-enterprise",
		SettingService:  settingSvc,
		VerifyCodeStore: vCodeStore,
		UserStore:       uStore,
		CouponStore:     cStore,
		ProductStore:    pStore,
		ProductSKUStore: skuStore,
	})

	sender := &captureEmailSender{}
	// Wire a VerificationService backed by our capturing email sender & the real store/ports.
	entStore := enterprisegormstore.New(db)
	key := crypto.DeriveKey("enterprise-work-email:test-secret-key-for-enterprise")
	verifySvc := enterpriseapp.NewVerificationService(
		entStore,
		testSettingsAdapter{svc: mod.Enterprises},
		testVerifyCodeAdapter{db: db, store: vCodeStore},
		sender,
		noopBrandResolver{},
		testUserLocaleAdapter{store: uStore},
		mod.Prices,
		mod.Coupons,
		key,
	)

	return &testEnv{
		db:          db,
		mod:         mod,
		verifySvc:   verifySvc,
		couponSvc:   couponapp.NewService(cStore, cUsageStore),
		couponStore: cStore,
		userStore:   uStore,
		vCodeStore:  vCodeStore,
		settingSvc:  settingSvc,
		emailSender: sender,
		product:     prod,
		sku:         sku,
		userA:       userA,
		userB:       userB,
	}
}

type testSettingsAdapter struct {
	svc *enterpriseapp.EnterpriseService
}

func (a testSettingsAdapter) GetEnterpriseSettings() (enterprisedomain.Settings, error) {
	return a.svc.GetSettings().Settings, nil
}
func (a testSettingsAdapter) SaveEnterpriseSettings(s enterprisedomain.Settings) error {
	_, err := a.svc.UpdateSettings(s)
	return err
}

type testVerifyCodeAdapter struct {
	db    *gorm.DB
	store *emailverificationstore.Store
}

func (a testVerifyCodeAdapter) Create(rec *enterprisecontract.VerifyCodeRecord) error {
	m := &emailverificationdomain.Code{
		Email: rec.Email, UserID: rec.UserID, Purpose: rec.Purpose, Code: rec.Code,
		ExpiresAt: rec.ExpiresAt, SentAt: rec.SentAt,
	}
	if err := a.store.Create(m); err != nil {
		return err
	}
	rec.ID = m.ID
	return nil
}
func (a testVerifyCodeAdapter) GetLatest(email, purpose string) (*enterprisecontract.VerifyCodeRecord, error) {
	m, err := a.store.GetLatest(email, purpose)
	if err != nil || m == nil {
		return nil, err
	}
	return &enterprisecontract.VerifyCodeRecord{
		ID: m.ID, Email: m.Email, UserID: m.UserID, Purpose: m.Purpose, Code: m.Code,
		ExpiresAt: m.ExpiresAt, VerifiedAt: m.VerifiedAt, AttemptCount: m.AttemptCount, SentAt: m.SentAt,
	}, nil
}
func (a testVerifyCodeAdapter) CountRecentByUser(userID uint, purpose string, since time.Time) (int64, error) {
	var cnt int64
	err := a.db.Model(&emailverificationdomain.Code{}).
		Where("user_id = ? AND purpose = ? AND deleted_at IS NULL AND sent_at >= ?", userID, purpose, since).
		Count(&cnt).Error
	return cnt, err
}
func (a testVerifyCodeAdapter) ReserveAttempt(id uint, maxAttempts int) (bool, error) {
	return a.store.ReserveAttempt(id, maxAttempts)
}
func (a testVerifyCodeAdapter) MarkVerified(id uint, verifiedAt time.Time) (bool, error) {
	return a.store.MarkVerified(id, verifiedAt)
}
func (a testVerifyCodeAdapter) Delete(id uint) error { return a.store.Delete(id) }

type testUserLocaleAdapter struct {
	store *userstore.Store
}

func (a testUserLocaleAdapter) GetUserLocale(userID uint) (string, bool, error) {
	u, err := a.store.GetByID(userID)
	if err != nil || u == nil {
		return "", false, err
	}
	return u.Locale, true, nil
}

func TestEnterpriseDomainBlacklistAndAnonymousRequestTracking(t *testing.T) {
	env := setupEnterpriseTestEnv(t)

	ent, err := env.mod.Enterprises.CreateEnterprise(enterpriseapp.EnterpriseInput{
		Slug:         "acme",
		NameJSON:     jsonmap.JSON{"zh-CN": "Acme 科技", "en-US": "Acme Corp"},
		DiscountRate: decimal.NewFromInt(90),
	})
	if err != nil {
		t.Fatalf("create enterprise: %v", err)
	}

	// Built-in public domains must be rejected.
	if _, err := env.mod.Enterprises.AddDomain(ent.ID, enterpriseapp.DomainInput{Domain: "gmail.com"}); !errors.Is(err, enterprisecontract.ErrDomainPublicBlocked) {
		t.Fatalf("expected ErrDomainPublicBlocked for gmail.com, got %v", err)
	}
	if _, err := env.mod.Enterprises.AddDomain(ent.ID, enterpriseapp.DomainInput{Domain: "sub.qq.com"}); !errors.Is(err, enterprisecontract.ErrDomainPublicBlocked) {
		t.Fatalf("expected ErrDomainPublicBlocked for sub.qq.com, got %v", err)
	}

	// Batch import handles mixed valid, public, invalid, and duplicate domains cleanly.
	batchRes, err := env.mod.Enterprises.BatchAddDomains(ent.ID, []string{"@acme.com, sub.acme.org\ngmail.com; bad_domain"}, enterprisedomain.DomainMatchModeIncludeSubdomains, "HQ")
	if err != nil {
		t.Fatalf("batch add domains: %v", err)
	}
	if len(batchRes.Created) != 2 || len(batchRes.Failed) != 2 {
		t.Fatalf("unexpected batch result: created=%d failed=%d", len(batchRes.Created), len(batchRes.Failed))
	}

	// Unlisted corporate domain increments anonymous counter without storing any user info.
	_, err = env.verifySvc.SendVerifyCode(context.Background(), env.userA.ID, "alice@unlisted-corp.io", "zh-CN")
	if !errors.Is(err, enterprisecontract.ErrDomainNotSupported) {
		t.Fatalf("expected ErrDomainNotSupported, got %v", err)
	}
	_, err = env.verifySvc.SendVerifyCode(context.Background(), env.userB.ID, "bob@unlisted-corp.io", "en-US")
	if !errors.Is(err, enterprisecontract.ErrDomainNotSupported) {
		t.Fatalf("expected ErrDomainNotSupported, got %v", err)
	}
	reqs, total, err := env.mod.Enterprises.ListDomainRequests(1, 20)
	if err != nil || total != 1 || reqs[0].Domain != "unlisted-corp.io" || reqs[0].RequestCount != 2 {
		t.Fatalf("expected 1 unlisted domain with count 2, got total=%d items=%+v err=%v", total, reqs, err)
	}
}

func TestEnterpriseOTPAutoVerifyAliasProtectionPricingAndMonthlyCouponIdempotency(t *testing.T) {
	env := setupEnterpriseTestEnv(t)

	zeroCooldown := 0
	ent, err := env.mod.Enterprises.CreateEnterprise(enterpriseapp.EnterpriseInput{
		Slug:               "bytedance",
		NameJSON:           jsonmap.JSON{"zh-CN": "字节跳动", "en-US": "ByteDance"},
		BadgeTextJSON:      jsonmap.JSON{"zh-CN": "字节专享", "en-US": "ByteDance VIP"},
		DiscountRate:       decimal.NewFromInt(90),
		PriceStackMode:     enterprisedomain.PriceStackModeBestOf,
		UnbindCooldownDays: &zeroCooldown,
	})
	if err != nil {
		t.Fatalf("create enterprise: %v", err)
	}
	if _, err := env.mod.Enterprises.AddDomain(ent.ID, enterpriseapp.DomainInput{
		Domain:    "bytedance.com",
		MatchMode: enterprisedomain.DomainMatchModeIncludeSubdomains,
	}); err != nil {
		t.Fatalf("add domain: %v", err)
	}

	// Add SKU-level fixed special price (78 CNY vs 100 CNY base).
	if err := env.mod.Prices.BatchUpsertPrices(ent.ID, []enterpriseapp.PriceUpsertInput{
		{
			ProductID:   env.product.ID,
			SKUID:       env.sku.ID,
			PriceAmount: decimal.NewFromInt(78),
		},
	}); err != nil {
		t.Fatalf("upsert enterprise price: %v", err)
	}

	// Add monthly personal coupon rule (20 CNY off, ScopeTypeAll, 1/month, grant on first verify).
	rule, err := env.mod.Coupons.CreateRule(ent.ID, enterpriseapp.CouponRuleInput{
		NameJSON:        jsonmap.JSON{"zh-CN": "企业月度立减券", "en-US": "Monthly Perk"},
		Type:            constants.CouponTypeFixed,
		Value:           decimal.NewFromInt(20),
		MinAmount:       decimal.NewFromInt(50),
		ScopeType:       constants.ScopeTypeAll,
		MonthlyQuantity: 1,
		GrantDay:        1,
		ValidityMode:    enterprisedomain.CouponValidityModeMonthEnd,
	})
	if err != nil {
		t.Fatalf("create coupon rule: %v", err)
	}

	// Step 1: User A sends OTP to subdomain work email.
	sendRes, err := env.verifySvc.SendVerifyCode(context.Background(), env.userA.ID, "alice@cn.bytedance.com", "zh-CN")
	if err != nil {
		t.Fatalf("send verify code: %v", err)
	}
	if sendRes.WorkEmailMasked != "al***e@cn.bytedance.com" || env.emailSender.lastPurpose != constants.VerifyPurposeEnterpriseBind {
		t.Fatalf("unexpected send result: %+v sender=%+v", sendRes, env.emailSender)
	}

	// Wrong OTP increments attempts and fails.
	if _, err := env.verifySvc.ConfirmVerification(context.Background(), env.userA.ID, "alice@cn.bytedance.com", "000000"); !errors.Is(err, enterprisecontract.ErrVerifyCodeInvalid) {
		t.Fatalf("expected ErrVerifyCodeInvalid, got %v", err)
	}

	// Correct OTP auto-approves User A and mints 1 monthly personal coupon immediately.
	statusA, err := env.verifySvc.ConfirmVerification(context.Background(), env.userA.ID, "alice@cn.bytedance.com", env.emailSender.lastCode)
	if err != nil {
		t.Fatalf("confirm verification: %v", err)
	}
	if !statusA.Verified || statusA.Enterprise == nil || statusA.Enterprise.ID != ent.ID {
		t.Fatalf("expected verified status for userA, got %+v", statusA)
	}
	// Privacy guard: JSON marshaling of verification record must never expose encrypted email or hashes.
	storedVerif, err := env.mod.Store.GetVerificationByUserID(env.userA.ID)
	if err != nil || storedVerif == nil || storedVerif.WorkEmailEncrypted == "" {
		t.Fatalf("expected encrypted work email persisted, got %+v err=%v", storedVerif, err)
	}
	rawJSON, err := json.Marshal(storedVerif)
	if err != nil {
		t.Fatalf("marshal verification: %v", err)
	}
	jsonStr := string(rawJSON)
	if strings.Contains(jsonStr, storedVerif.WorkEmailEncrypted) ||
		strings.Contains(jsonStr, storedVerif.CanonicalWorkEmailHash) ||
		strings.Contains(jsonStr, "alice@cn.bytedance.com") {
		t.Fatalf("privacy leak in JSON payload: %s", jsonStr)
	}
	// Verify login email was NOT modified.
	reloadedUserA, _ := userstore.New(env.db).GetByID(env.userA.ID)
	if reloadedUserA.Email != "personal-a@gmail.com" {
		t.Fatalf("login email must stay untouched, got %s", reloadedUserA.Email)
	}

	// Verify User B cannot bind same corporate email via "+alias" while User A is verified!
	if _, err := env.verifySvc.SendVerifyCode(context.Background(), env.userB.ID, "alice+alt@cn.bytedance.com", "en-US"); !errors.Is(err, enterprisecontract.ErrWorkEmailAlreadyBound) {
		t.Fatalf("expected ErrWorkEmailAlreadyBound for +alias abuse, got %v", err)
	}

	// Verify enterprise PricingBook resolution for User A (SKU fixed 78 beats promo 85, replaces prior).
	bookA, err := env.mod.Prices.LoadUserEnterpriseBook(env.userA.ID)
	if err != nil || !bookA.Active() {
		t.Fatalf("expected active enterprise pricing book, got %+v err=%v", bookA, err)
	}
	unitPrice, hit, replaced := bookA.Resolve(env.product.ID, env.sku.ID, decimal.NewFromInt(100), decimal.NewFromInt(85))
	if !hit || !replaced || !unitPrice.Equal(decimal.NewFromInt(78)) {
		t.Fatalf("expected 78 hit replaced=true, got price=%s hit=%v replaced=%v", unitPrice, hit, replaced)
	}
	// User B has no verification -> nil pricing book (zero leakage!).
	bookB, err := env.mod.Prices.LoadUserEnterpriseBook(env.userB.ID)
	if err != nil || bookB != nil {
		t.Fatalf("expected nil pricing book for unverified userB, got %+v err=%v", bookB, err)
	}

	// Verify personal coupon was granted to User A and strictly enforces ownership!
	myCouponsA, totalA, err := env.mod.Coupons.ListMyPersonalCoupons(env.userA.ID, "available", 1, 20)
	if err != nil || totalA != 1 || len(myCouponsA) != 1 {
		t.Fatalf("expected 1 personal coupon for userA, got total=%d err=%v", totalA, err)
	}
	if myCouponsA[0].RuleName["zh-CN"] != "企业月度立减券" || myCouponsA[0].EnterpriseName["zh-CN"] != "字节跳动" {
		t.Fatalf("expected enriched rule/enterprise names, got rule=%+v ent=%+v", myCouponsA[0].RuleName, myCouponsA[0].EnterpriseName)
	}
	personalCode := myCouponsA[0].Code

	// User B trying to redeem User A's personal coupon -> ErrOwnerMismatch!
	orderItems := []couponcontract.EligibilityItem{
		{ProductID: env.product.ID, SKUID: env.sku.ID, Quantity: 1, TotalPrice: money.FromDecimal(decimal.NewFromInt(78))},
	}
	if _, _, err := env.couponSvc.ApplyCoupon(money.FromDecimal(decimal.NewFromInt(78)), personalCode, env.userB.ID, orderItems, false, 0); !errors.Is(err, couponcontract.ErrOwnerMismatch) {
		t.Fatalf("expected ErrOwnerMismatch for userB, got %v", err)
	}
	// Guest trying to redeem personal coupon -> ErrOwnerMismatch!
	if _, _, err := env.couponSvc.ApplyCoupon(money.FromDecimal(decimal.NewFromInt(78)), personalCode, 0, orderItems, true, 0); !errors.Is(err, couponcontract.ErrOwnerMismatch) {
		t.Fatalf("expected ErrOwnerMismatch for guest, got %v", err)
	}
	// User A redeeming own ScopeTypeAll personal coupon -> succeeds with 20 off!
	discount, _, err := env.couponSvc.ApplyCoupon(money.FromDecimal(decimal.NewFromInt(78)), personalCode, env.userA.ID, orderItems, false, 0)
	if err != nil || !discount.Decimal.Equal(decimal.NewFromInt(20)) {
		t.Fatalf("expected 20 discount for owner userA, got discount=%s err=%v", discount.String(), err)
	}

	// Dual-unique-index anti-abuse test: User A unbinds (cooldown=0) and User B binds the SAME corporate email in the SAME month.
	// User B must NOT receive a second monthly coupon for the same corporate email in the same month!
	if _, err := env.verifySvc.Unbind(env.userA.ID); err != nil {
		t.Fatalf("unbind userA: %v", err)
	}
	// Clear sent_at throttle for fast test re-send on new email/user.
	env.db.Model(&emailverificationdomain.Code{}).Where("1 = 1").Update("sent_at", time.Now().Add(-5*time.Minute))
	if _, err := env.verifySvc.SendVerifyCode(context.Background(), env.userB.ID, "alice+second@cn.bytedance.com", "en-US"); err != nil {
		t.Fatalf("send code for userB after userA unbind: %v", err)
	}
	if _, err := env.verifySvc.ConfirmVerification(context.Background(), env.userB.ID, "alice+second@cn.bytedance.com", env.emailSender.lastCode); err != nil {
		t.Fatalf("confirm userB: %v", err)
	}
	// Even running AdminGrantCurrentMonth again must skip!
	backfill, err := env.mod.Coupons.AdminGrantCurrentMonth(ent.ID, rule.ID, time.Now())
	if err != nil {
		t.Fatalf("admin backfill: %v", err)
	}
	if backfill.GrantedCount != 0 || backfill.SkippedCount != 1 {
		t.Fatalf("expected 0 granted, 1 skipped due to canonical email hash idempotency, got %+v", backfill)
	}
	couponsB, totalB, err := env.mod.Coupons.ListMyPersonalCoupons(env.userB.ID, "", 1, 20)
	if err != nil || totalB != 0 || len(couponsB) != 0 {
		t.Fatalf("expected 0 duplicate monthly coupons for userB, got total=%d", totalB)
	}
}

func TestEnterpriseAutoVerifyOnVerifiedRegisterAndEmailChange(t *testing.T) {
	env := setupEnterpriseTestEnv(t)

	ent, err := env.mod.Enterprises.CreateEnterprise(enterpriseapp.EnterpriseInput{
		Slug:          "tencent",
		NameJSON:      jsonmap.JSON{"zh-CN": "腾讯", "en-US": "Tencent"},
		BadgeTextJSON: jsonmap.JSON{"zh-CN": "腾讯专享", "en-US": "Tencent VIP"},
		DiscountRate:  decimal.NewFromInt(90),
	})
	if err != nil {
		t.Fatalf("create enterprise: %v", err)
	}
	if _, err := env.mod.Enterprises.AddDomain(ent.ID, enterpriseapp.DomainInput{
		Domain:    "tencent.com",
		MatchMode: enterprisedomain.DomainMatchModeIncludeSubdomains,
	}); err != nil {
		t.Fatalf("add domain: %v", err)
	}
	if _, err := env.mod.Coupons.CreateRule(ent.ID, enterpriseapp.CouponRuleInput{
		NameJSON:        jsonmap.JSON{"zh-CN": "腾讯月度券"},
		Type:            constants.CouponTypeFixed,
		Value:           decimal.NewFromInt(15),
		ScopeType:       constants.ScopeTypeAll,
		MonthlyQuantity: 1,
		GrantDay:        1,
		ValidityMode:    enterprisedomain.CouponValidityModeMonthEnd,
	}); err != nil {
		t.Fatalf("create coupon rule: %v", err)
	}

	cfg := &config.Config{
		UserJWT: config.JWTConfig{SecretKey: "test-user-jwt-secret", ExpireHours: 24},
		Security: config.SecurityConfig{
			PasswordPolicy: config.PasswordPolicyConfig{MinLength: 8},
		},
	}
	authSvc := userauthapp.NewService(
		cfg,
		env.userStore,
		externalidentitystore.New(env.db),
		env.vCodeStore,
		env.settingSvc,
		env.emailSender,
		nil,
	)
	authSvc.SetAuthUnitOfWork(userauthgormstore.New(env.db))
	authSvc.SetEnterpriseAutoVerifier(env.verifySvc)

	// 1. Register with emailVerificationEnabled == false MUST NOT auto-verify enterprise identity!
	unverifiedRegUser, _, _, err := authSvc.Register("spoof@tencent.com", "StrongPass123!", "", "", true, false)
	if err != nil {
		t.Fatalf("register without email verification: %v", err)
	}
	spoofStatus, err := env.verifySvc.GetMyStatus(unverifiedRegUser.ID)
	if err != nil {
		t.Fatalf("get spoof status: %v", err)
	}
	if spoofStatus.Verified {
		t.Fatalf("SECURITY VIOLATION: user registered without email OTP must NOT be auto-verified")
	}

	// 2. Register with emailVerificationEnabled == true (real OTP) MUST auto-verify and mint first-verify coupon!
	now := time.Now()
	if err := env.vCodeStore.Create(&emailverificationdomain.Code{
		Email:     "pony@tencent.com",
		Purpose:   constants.VerifyPurposeRegister,
		Code:      "654321",
		ExpiresAt: now.Add(10 * time.Minute),
		SentAt:    now,
	}); err != nil {
		t.Fatalf("seed register otp: %v", err)
	}
	verifiedRegUser, _, _, err := authSvc.Register("pony@tencent.com", "StrongPass123!", "654321", "", true, true)
	if err != nil {
		t.Fatalf("register with email verification: %v", err)
	}
	ponyStatus, err := env.verifySvc.GetMyStatus(verifiedRegUser.ID)
	if err != nil {
		t.Fatalf("get pony status: %v", err)
	}
	if !ponyStatus.Verified || ponyStatus.Enterprise == nil || ponyStatus.Enterprise.ID != ent.ID {
		t.Fatalf("expected auto-verified enterprise status after OTP registration, got %+v", ponyStatus)
	}
	ponyCoupons, ponyTotal, err := env.mod.Coupons.ListMyPersonalCoupons(verifiedRegUser.ID, "", 1, 20)
	if err != nil || ponyTotal != 1 || len(ponyCoupons) != 1 {
		t.Fatalf("expected 1 first-verify monthly coupon granted on OTP registration, got total=%d err=%v", ponyTotal, err)
	}

	// 3. ChangeEmail to a corporate email with real OTP MUST auto-verify userA as well!
	if err := env.vCodeStore.Create(&emailverificationdomain.Code{
		Email:     env.userA.Email,
		Purpose:   constants.VerifyPurposeChangeEmailOld,
		Code:      "111222",
		ExpiresAt: now.Add(10 * time.Minute),
		SentAt:    now,
	}); err != nil {
		t.Fatalf("seed old email otp: %v", err)
	}
	if err := env.vCodeStore.Create(&emailverificationdomain.Code{
		Email:     "allen@sz.tencent.com",
		Purpose:   constants.VerifyPurposeChangeEmailNew,
		Code:      "333444",
		ExpiresAt: now.Add(10 * time.Minute),
		SentAt:    now,
	}); err != nil {
		t.Fatalf("seed new email otp: %v", err)
	}
	if _, err := authSvc.ChangeEmail(env.userA.ID, "allen@sz.tencent.com", "111222", "333444"); err != nil {
		t.Fatalf("change email: %v", err)
	}
	statusA, err := env.verifySvc.GetMyStatus(env.userA.ID)
	if err != nil || !statusA.Verified || statusA.Enterprise == nil || statusA.Enterprise.ID != ent.ID {
		t.Fatalf("expected auto-verified enterprise status after OTP email change, got %+v err=%v", statusA, err)
	}

	// 4. Disabling auto_verify_on_register prevents auto-verification on subsequent verified emails.
	settings := env.mod.Enterprises.GetSettings().Settings
	settings.AutoVerifyOnRegister = false
	if _, err := env.mod.Enterprises.UpdateSettings(settings); err != nil {
		t.Fatalf("disable auto_verify_on_register: %v", err)
	}
	if ok, err := env.verifySvc.TryAutoVerifyByVerifiedEmail(env.userB.ID, "bob@tencent.com"); err != nil || ok {
		t.Fatalf("expected auto-verify skipped when auto_verify_on_register=false, got ok=%v err=%v", ok, err)
	}

	// 5. Re-enable and check email-hash collision guard: userB cannot claim pony's already-bound email.
	settings.AutoVerifyOnRegister = true
	if _, err := env.mod.Enterprises.UpdateSettings(settings); err != nil {
		t.Fatalf("re-enable auto_verify_on_register: %v", err)
	}
	if ok, err := env.verifySvc.TryAutoVerifyByVerifiedEmail(env.userB.ID, "pony+alias@tencent.com"); err != nil || ok {
		t.Fatalf("expected duplicate email hash rejected silently, got ok=%v err=%v", ok, err)
	}

	// 6. Admin user list batch summaries + enterprise_filter / enterprise_id queries.
	past := time.Now().Add(-2 * time.Hour)
	expiredRecord := &enterprisedomain.UserEnterpriseVerification{
		UserID:                 env.userB.ID,
		EnterpriseID:           ent.ID,
		MatchedDomain:          "tencent.com",
		WorkEmailMasked:        "bo***b@tencent.com",
		CanonicalWorkEmailHash: enterprisedomain.HashWorkEmail("bob@tencent.com"),
		Status:                 enterprisedomain.VerificationStatusVerified,
		VerifiedAt:             &past,
		ExpiresAt:              &past,
	}
	if err := env.mod.Store.SaveVerification(expiredRecord); err != nil {
		t.Fatalf("save expired verification: %v", err)
	}

	summaries, err := env.verifySvc.AdminGetUserEnterpriseSummaries([]uint{verifiedRegUser.ID, env.userA.ID, env.userB.ID, unverifiedRegUser.ID})
	if err != nil {
		t.Fatalf("batch summaries: %v", err)
	}
	if summaries[verifiedRegUser.ID].Status != enterprisedomain.VerificationStatusVerified || summaries[verifiedRegUser.ID].EnterpriseSlug != "tencent" {
		t.Fatalf("unexpected verified summary: %+v", summaries[verifiedRegUser.ID])
	}
	if summaries[env.userB.ID].Status != enterprisedomain.VerificationStatusExpired {
		t.Fatalf("expected expired status computed dynamically for userB, got %+v", summaries[env.userB.ID])
	}
	if _, exists := summaries[unverifiedRegUser.ID]; exists {
		t.Fatalf("unexpected summary for unverified user: %+v", summaries[unverifiedRegUser.ID])
	}

	// Filter: verified -> verifiedRegUser + userA (2 users)
	verifiedUsers, verifiedTotal, err := env.userStore.List(usercontract.ListFilter{Page: 1, PageSize: 20, EnterpriseFilter: "verified"})
	if err != nil || verifiedTotal != 2 || len(verifiedUsers) != 2 {
		t.Fatalf("expected 2 verified users, got total=%d len=%d err=%v", verifiedTotal, len(verifiedUsers), err)
	}
	// Filter: enterprise_id -> same 2 active verified users
	byEntUsers, byEntTotal, err := env.userStore.List(usercontract.ListFilter{Page: 1, PageSize: 20, EnterpriseID: ent.ID})
	if err != nil || byEntTotal != 2 || len(byEntUsers) != 2 {
		t.Fatalf("expected 2 users for enterprise_id=%d, got total=%d len=%d err=%v", ent.ID, byEntTotal, len(byEntUsers), err)
	}
	// Filter: expired -> userB (1 user)
	expiredUsers, expiredTotal, err := env.userStore.List(usercontract.ListFilter{Page: 1, PageSize: 20, EnterpriseFilter: "expired"})
	if err != nil || expiredTotal != 1 || len(expiredUsers) != 1 || expiredUsers[0].ID != env.userB.ID {
		t.Fatalf("expected 1 expired user (userB), got total=%d users=%+v err=%v", expiredTotal, expiredUsers, err)
	}
	// Filter: unverified -> unverifiedRegUser + userB (2 users without active verified membership)
	unverifiedUsers, unverifiedTotal, err := env.userStore.List(usercontract.ListFilter{Page: 1, PageSize: 20, EnterpriseFilter: "unverified"})
	if err != nil || unverifiedTotal != 2 || len(unverifiedUsers) != 2 {
		t.Fatalf("expected 2 unverified users, got total=%d len=%d err=%v", unverifiedTotal, len(unverifiedUsers), err)
	}
}

func TestPersonalCouponsFilterBySourceAndEnrichLotteryPrize(t *testing.T) {
	env := setupEnterpriseTestEnv(t)
	if err := env.db.AutoMigrate(&lotterydomain.Record{}); err != nil {
		t.Fatalf("migrate lottery_records: %v", err)
	}

	now := time.Now()
	endsAt := now.Add(30 * 24 * time.Hour)
	entCoupon := &coupondomain.Coupon{
		Code:        "ENT-TEST-001",
		Type:        constants.CouponTypeFixed,
		Value:       money.FromDecimal(decimal.NewFromInt(15)),
		ScopeType:   constants.ScopeTypeAll,
		OwnerUserID: env.userA.ID,
		SourceType:  enterprisedomain.CouponSourceEnterpriseMonthly,
		StartsAt:    &now,
		EndsAt:      &endsAt,
		UsageLimit:  1,
		IsActive:    true,
	}
	lotteryCoupon := &coupondomain.Coupon{
		Code:        "LOT-TEST-001",
		Type:        constants.CouponTypeFixed,
		Value:       money.FromDecimal(decimal.NewFromInt(5)),
		ScopeType:   constants.ScopeTypeAll,
		OwnerUserID: env.userA.ID,
		SourceType:  constants.CouponSourceLotteryReward,
		StartsAt:    &now,
		EndsAt:      &endsAt,
		UsageLimit:  1,
		IsActive:    true,
	}
	manualCoupon := &coupondomain.Coupon{
		Code:        "MAN-TEST-001",
		Type:        constants.CouponTypeFixed,
		Value:       money.FromDecimal(decimal.NewFromInt(8)),
		ScopeType:   constants.ScopeTypeAll,
		OwnerUserID: env.userA.ID,
		SourceType:  "",
		StartsAt:    &now,
		EndsAt:      &endsAt,
		UsageLimit:  1,
		IsActive:    true,
	}
	for _, c := range []*coupondomain.Coupon{entCoupon, lotteryCoupon, manualCoupon} {
		if err := env.db.Create(c).Error; err != nil {
			t.Fatalf("create coupon %s: %v", c.Code, err)
		}
	}
	rec := &lotterydomain.Record{
		RecordNo:      "LTR20261223032854TEST",
		CampaignID:    1,
		UserID:        env.userA.ID,
		GrantID:       1,
		PrizeID:       1,
		SlotIndex:     0,
		PrizeNameJSON: jsonmap.JSON{"zh-CN": "5 元无门槛券", "en-US": "¥5 Off Coupon"},
		PrizeType:     lotterydomain.PrizeTypeCoupon,
		RewardCode:    lotteryCoupon.Code,
		CouponID:      &lotteryCoupon.ID,
		Status:        lotterydomain.RecordStatusIssued,
	}
	if err := env.db.Create(rec).Error; err != nil {
		t.Fatalf("create lottery record: %v", err)
	}

	all, allTotal, err := env.mod.Coupons.ListMyPersonalCouponsBySource(env.userA.ID, "available", "", 1, 20)
	if err != nil || allTotal != 3 || len(all) != 3 {
		t.Fatalf("expected 3 coupons total, got total=%d len=%d err=%v", allTotal, len(all), err)
	}

	entOnly, entTotal, err := env.mod.Coupons.ListMyPersonalCouponsBySource(env.userA.ID, "available", enterprisedomain.CouponSourceEnterpriseMonthly, 1, 20)
	if err != nil || entTotal != 1 || len(entOnly) != 1 || entOnly[0].Code != entCoupon.Code {
		t.Fatalf("expected only enterprise coupon, got total=%d items=%+v err=%v", entTotal, entOnly, err)
	}

	lotteryOnly, lotTotal, err := env.mod.Coupons.ListMyPersonalCouponsBySource(env.userA.ID, "available", constants.CouponSourceLotteryReward, 1, 20)
	if err != nil || lotTotal != 1 || len(lotteryOnly) != 1 {
		t.Fatalf("expected only lottery coupon, got total=%d items=%+v err=%v", lotTotal, lotteryOnly, err)
	}
	if lotteryOnly[0].RuleName["zh-CN"] != "5 元无门槛券" || lotteryOnly[0].SourceRef != rec.RecordNo {
		t.Fatalf("expected lottery prize name and record_no enriched, got rule=%+v ref=%q", lotteryOnly[0].RuleName, lotteryOnly[0].SourceRef)
	}

	otherOnly, otherTotal, err := env.mod.Coupons.ListMyPersonalCouponsBySource(env.userA.ID, "available", "other", 1, 20)
	if err != nil || otherTotal != 1 || len(otherOnly) != 1 || otherOnly[0].Code != manualCoupon.Code {
		t.Fatalf("expected only manual/other coupon, got total=%d items=%+v err=%v", otherTotal, otherOnly, err)
	}
}
