package integrationtest

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	lotterywiring "github.com/dujiao-next/internal/bootstrap/lottery"
	"github.com/dujiao-next/internal/constants"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	usergormstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	lotteryapp "github.com/dujiao-next/internal/modules/lottery/application"
	lotterycontract "github.com/dujiao-next/internal/modules/lottery/contract"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	lotterystore "github.com/dujiao-next/internal/modules/lottery/infrastructure/gormstore"
	lotteryhttp "github.com/dujiao-next/internal/modules/lottery/transport/http"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	walletgormstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupLotteryTest(t *testing.T) (*gorm.DB, *lotteryapp.Service, *walletapp.Service, *userdomain.User) {
	t.Helper()
	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", t.Name())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatalf("db handle: %v", err)
	}
	// Mirror production SQLite single-writer constraint to catch any transaction self-deadlock.
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })

	if err := db.AutoMigrate(
		&userdomain.User{},
		&walletdomain.Account{},
		&walletdomain.Transaction{},
		&coupondomain.Coupon{},
		&lotterydomain.Campaign{},
		&lotterydomain.Prize{},
		&lotterydomain.Grant{},
		&lotterydomain.PrizeCode{},
		&lotterydomain.Record{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}

	userStore := usergormstore.New(db)
	walletRepo := walletgormstore.New(db)
	walletSvc := walletapp.NewService(walletapp.Options{
		Repository:   walletRepo,
		Transactions: walletRepo,
	})
	couponStore := coupongormstore.New(db)

	mod := lotterywiring.New(lotterywiring.Dependencies{
		DB:            db,
		WalletService: walletSvc,
		CouponStore:   couponStore,
		UserStore:     userStore,
	})

	user := &userdomain.User{
		Email:        "alice@example.com",
		PasswordHash: "hashed",
		DisplayName:  "Alice",
		Status:       "active",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	return db, mod.Service, walletSvc, user
}

func baseEightPrizes(weights [8]int) []lotteryapp.PrizeInput {
	return []lotteryapp.PrizeInput{
		{SlotIndex: 0, Name: jsonmap.JSON{"zh-CN": "10元余额"}, PrizeType: lotterydomain.PrizeTypeWalletBalance, RewardAmount: decimal.NewFromInt(10), Weight: weights[0], TotalStock: 5, PerUserLimit: 5, IsBroadcast: true, IsHighlight: true},
		{SlotIndex: 1, Name: jsonmap.JSON{"zh-CN": "5元专属券"}, PrizeType: lotterydomain.PrizeTypeCoupon, RewardAmount: decimal.NewFromInt(5), CouponType: constants.CouponTypeFixed, CouponValidDays: 15, Weight: weights[1], TotalStock: 5, PerUserLimit: 5, IsBroadcast: true},
		{SlotIndex: 2, Name: jsonmap.JSON{"zh-CN": "CDK兑换码"}, PrizeType: lotterydomain.PrizeTypeCDK, Weight: weights[2], TotalStock: 5, PerUserLimit: 5, IsBroadcast: true},
		{SlotIndex: 3, Name: jsonmap.JSON{"zh-CN": "谢谢参与"}, PrizeType: lotterydomain.PrizeTypeThanks, Weight: weights[3], TotalStock: -1},
		{SlotIndex: 4, Name: jsonmap.JSON{"zh-CN": "谢谢参与2"}, PrizeType: lotterydomain.PrizeTypeThanks, Weight: weights[4], TotalStock: -1},
		{SlotIndex: 5, Name: jsonmap.JSON{"zh-CN": "谢谢参与3"}, PrizeType: lotterydomain.PrizeTypeThanks, Weight: weights[5], TotalStock: -1},
		{SlotIndex: 6, Name: jsonmap.JSON{"zh-CN": "谢谢参与4"}, PrizeType: lotterydomain.PrizeTypeThanks, Weight: weights[6], TotalStock: -1},
		{SlotIndex: 7, Name: jsonmap.JSON{"zh-CN": "谢谢参与5"}, PrizeType: lotterydomain.PrizeTypeThanks, Weight: weights[7], TotalStock: -1},
	}
}

func TestLotteryEntryRoutes(t *testing.T) {
	db, svc, _, user := setupLotteryTest(t)
	router := gin.New()
	handler := lotteryhttp.NewHandler(svc)
	lotteryhttp.RegisterPublicRoutes(router.Group("/public"), handler)
	var signedIn uint
	lotteryhttp.RegisterUserRoutes(router.Group("", func(c *gin.Context) {
		if signedIn != 0 {
			c.Set("user_id", signedIn)
		}
	}), handler)
	request := func(path string, code int) string {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		require.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		var body struct {
			Code int             `json:"status_code"`
			Data json.RawMessage `json:"data"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
		require.Equal(t, code, body.Code)
		return string(body.Data)
	}
	require.Equal(t, "null", request("/public/lottery/entry", response.CodeOK))
	request("/lottery/entry", response.CodeUnauthorized)
	signedIn = user.ID
	require.Equal(t, "null", request("/lottery/entry", response.CodeOK))
	request("/lottery/entry?order_no="+strings.Repeat("x", 129), response.CodeBadRequest)

	end := time.Now().UTC().Truncate(time.Second).Add(time.Hour)
	campaign, err := svc.CreateCampaign(lotteryapp.CampaignInput{
		Slug: "entry", Title: jsonmap.JSON{"en-US": "Entry"}, Status: lotterydomain.CampaignStatusActive,
		ChancesPerOrder: 3, EndsAt: &end, Prizes: baseEightPrizes([8]int{0, 0, 0, 1}),
	})
	require.NoError(t, err)
	require.NoError(t, svc.OnOrderPaid(101, user.ID, decimal.NewFromInt(50), "ORD-101"))
	require.NoError(t, svc.OnOrderPaid(102, user.ID, decimal.NewFromInt(50), "ORD-102"))
	require.NoError(t, svc.OnOrderRefunded(102))
	require.NoError(t, svc.OnOrderPaid(103, user.ID+1, decimal.NewFromInt(50), "ORD-103"))
	_, err = svc.Draw(lotteryapp.DrawInput{CampaignID: campaign.ID, UserID: user.ID, IdempotencyKey: "entry-draw"})
	require.NoError(t, err)
	expired := end.Add(-2 * time.Hour)
	require.NoError(t, db.Create(&lotterydomain.Grant{
		CampaignID: campaign.ID, UserID: user.ID, Source: lotterydomain.GrantSourceOrder,
		SourceRef: "order:104", Remark: "ORD-104", TotalChances: 5, ExpiresAt: &expired,
	}).Error)
	// A matching manual remark and a full page of newer grants must not affect the order count.
	for i := range 21 {
		require.NoError(t, db.Create(&lotterydomain.Grant{
			CampaignID: campaign.ID, UserID: user.ID, Source: lotterydomain.GrantSourceAdmin,
			SourceRef: fmt.Sprintf("admin:%d", i), Remark: "ORD-101", TotalChances: 1,
		}).Error)
	}
	want := func(total, order int) string {
		return fmt.Sprintf(`{"campaign_id":%d,"show_entry":true,"ends_at":%q,"remaining_chances":%d,"order_chances":%d}`,
			campaign.ID, end.Format(time.RFC3339), total, order)
	}
	require.JSONEq(t, want(0, 0), request("/public/lottery/entry?order_no=ORD-101", response.CodeOK))
	require.JSONEq(t, want(23, 2), request("/lottery/entry?order_no=%20ORD-101%20", response.CodeOK))
	for _, no := range []string{"", "ORD-101-1", "ORD-102", "ORD-103", "ORD-104"} {
		require.JSONEq(t, want(23, 0), request("/lottery/entry?order_no="+no, response.CodeOK))
	}
}

func TestLotteryEntryFollowsActiveCampaignPriorityAndVisibility(t *testing.T) {
	_, svc, _, user := setupLotteryTest(t)
	in := lotteryapp.CampaignInput{
		Slug: "visible", Title: jsonmap.JSON{"en-US": "Entry"}, Status: lotterydomain.CampaignStatusActive,
		ChancesPerOrder: 1, Prizes: baseEightPrizes([8]int{0, 0, 0, 1}),
	}
	first, err := svc.CreateCampaign(in)
	require.NoError(t, err)
	require.NoError(t, svc.OnOrderPaid(201, user.ID, decimal.NewFromInt(50), "ORD-201"))
	in.Slug, in.SortOrder, in.ShowEntry = "hidden", 2, new(false)
	hidden, err := svc.CreateCampaign(in)
	require.NoError(t, err)
	require.False(t, hidden.ShowEntry)
	active, err := svc.GetActivePublicCampaign()
	require.NoError(t, err)
	require.Equal(t, hidden.ID, active.ID)
	require.False(t, active.ShowEntry)
	for _, uid := range []uint{0, user.ID} {
		entry, err := svc.GetEntry(uid, "ORD-201")
		require.NoError(t, err)
		require.Nil(t, entry)
	}
	in.ShowEntry = new(true)
	_, err = svc.UpdateCampaign(hidden.ID, in)
	require.NoError(t, err)
	entry, err := svc.GetEntry(user.ID, "ORD-201")
	require.NoError(t, err)
	require.Equal(t, &lotteryapp.EntryView{CampaignID: hidden.ID, ShowEntry: true}, entry)
	in.StartsAt = new(time.Now().UTC().Add(time.Hour))
	_, err = svc.UpdateCampaign(hidden.ID, in)
	require.NoError(t, err)
	entry, err = svc.GetEntry(user.ID, "ORD-201")
	require.NoError(t, err)
	require.Equal(t, &lotteryapp.EntryView{CampaignID: first.ID, ShowEntry: true, RemainingChances: 1, OrderChances: 1}, entry)
}

func TestReviewGrantOrderEntryAndRefund(t *testing.T) {
	db, svc, _, user := setupLotteryTest(t)
	store := lotterystore.New(db)
	now := time.Now().UTC().Truncate(time.Second)
	campaign, err := svc.CreateCampaign(lotteryapp.CampaignInput{
		Slug: "review", Title: jsonmap.JSON{"en-US": "Review"}, Status: lotterydomain.CampaignStatusActive,
		ChancesPerOrder: 1, ChanceExpireDays: 2, Prizes: baseEightPrizes([8]int{0, 0, 0, 1}),
	})
	require.NoError(t, err)
	for _, args := range []struct {
		orderID, userID uint
		no              string
		chances         int
	}{
		{0, user.ID, "ORD-9", 1}, {9, 0, "ORD-9", 1}, {9, user.ID, " ", 1},
		{9, user.ID, "ORD-9", 0}, {9, user.ID, "ORD-9", 11},
	} {
		granted, err := store.GrantReview(args.orderID, args.userID, args.no, args.chances, now)
		require.ErrorIs(t, err, lotterycontract.ErrGrantInvalid)
		require.False(t, granted)
	}
	cancel := fmt.Errorf("rollback review")
	err = db.Transaction(func(tx *gorm.DB) error {
		ok, err := store.WithTx(tx).GrantReview(9, user.ID, "ORD-9", 3, now)
		require.NoError(t, err)
		require.True(t, ok)
		return cancel
	})
	require.ErrorIs(t, err, cancel)
	granted, err := store.GrantReview(9, user.ID, " ORD-9 ", 3, now)
	require.NoError(t, err)
	require.True(t, granted)
	granted, err = store.GrantReview(9, user.ID, "ORD-9", 10, now)
	require.NoError(t, err)
	require.False(t, granted)
	var g lotterydomain.Grant
	require.NoError(t, db.Where("source = ? AND source_ref = ?", "review", "order:9").Take(&g).Error)
	require.Equal(t, "ORD-9", g.Remark)
	require.Equal(t, 3, g.TotalChances)
	require.NotNil(t, g.ExpiresAt)
	require.True(t, g.ExpiresAt.Equal(now.AddDate(0, 0, 2)))
	balance, err := store.CountRemainingChances(campaign.ID, user.ID, *g.ExpiresAt)
	require.NoError(t, err)
	require.Zero(t, balance)

	_, err = svc.Draw(lotteryapp.DrawInput{CampaignID: campaign.ID, UserID: user.ID, IdempotencyKey: "review-draw"})
	require.NoError(t, err)
	require.NoError(t, svc.OnOrderPaid(9, user.ID, decimal.NewFromInt(50), "ORD-9"))
	_, err = svc.GrantChancesManual(lotteryapp.ManualGrantInput{CampaignID: campaign.ID, UserID: user.ID, Chances: 1, Remark: "ORD-9"})
	require.NoError(t, err)
	orderGrants, err := store.SupportOrderGrants(user.ID, []string{"order:9"})
	require.NoError(t, err)
	require.Len(t, orderGrants, 2)
	entry, err := svc.GetEntry(user.ID, "ORD-9")
	require.NoError(t, err)
	require.Equal(t, 4, entry.RemainingChances)
	require.Equal(t, 3, entry.OrderChances)
	require.NoError(t, svc.OnOrderRefunded(9))
	require.NoError(t, svc.OnOrderRefunded(9))
	require.NoError(t, db.First(&g, g.ID).Error)
	require.Equal(t, 1, g.UsedChances)
	require.Equal(t, 2, g.RevokedChances)
	entry, err = svc.GetEntry(user.ID, "ORD-9")
	require.NoError(t, err)
	require.Equal(t, 1, entry.RemainingChances)
	require.Zero(t, entry.OrderChances)
}

func TestReviewGrantUsesVisibleCurrentCampaign(t *testing.T) {
	db, svc, _, user := setupLotteryTest(t)
	store := lotterystore.New(db)
	now := time.Date(2026, 10, 10, 12, 0, 0, 0, time.FixedZone("UTC+8", 8*60*60))
	check := func(id uint, want bool) {
		t.Helper()
		ok, err := store.ReviewCampaignAvailable(now)
		require.NoError(t, err)
		require.Equal(t, want, ok)
		granted, err := store.GrantReview(id, user.ID, fmt.Sprintf("ORD-%d", id), 1, now.UTC())
		require.NoError(t, err)
		require.Equal(t, want, granted)
	}
	check(1, false)
	in := lotteryapp.CampaignInput{
		Slug: "first", Title: jsonmap.JSON{"en-US": "Entry"}, Status: lotterydomain.CampaignStatusActive,
		StartsAt: new(now.Add(-time.Hour)), EndsAt: new(now.Add(time.Hour)),
		Prizes: baseEightPrizes([8]int{0, 0, 0, 1}),
	}
	first, err := svc.CreateCampaign(in)
	require.NoError(t, err)
	check(2, true)
	in.Slug, in.SortOrder, in.ShowEntry = "hidden", 2, new(false)
	top, err := svc.CreateCampaign(in)
	require.NoError(t, err)
	check(3, false)
	in.ShowEntry, in.StartsAt, in.EndsAt = new(true), nil, new(now.Add(-time.Hour))
	_, err = svc.UpdateCampaign(top.ID, in)
	require.NoError(t, err)
	check(4, true)
	var grants []lotterydomain.Grant
	require.NoError(t, db.Find(&grants).Error)
	require.Len(t, grants, 2)
	for _, grant := range grants {
		require.Equal(t, first.ID, grant.CampaignID)
	}
}

func TestLotteryOrderGrantRefundAndAllRewardTypes(t *testing.T) {
	db, svc, walletSvc, user := setupLotteryTest(t)

	// 1. Validation rejects non-8-slot campaigns.
	if _, err := svc.CreateCampaign(lotteryapp.CampaignInput{
		Slug:   "invalid-slots",
		Title:  jsonmap.JSON{"zh-CN": "Invalid"},
		Status: lotterydomain.CampaignStatusActive,
		Prizes: baseEightPrizes([8]int{10, 0, 0, 0, 0, 0, 0, 0})[:4],
	}); err != lotterycontract.ErrPrizeInvalid {
		t.Fatalf("expected ErrPrizeInvalid for 4 slots, got %v", err)
	}

	// 2. Create campaign targeting slot 0 (wallet_balance = 10 CNY) exclusively first.
	campaign, err := svc.CreateCampaign(lotteryapp.CampaignInput{
		Slug:               "spring-lucky",
		Title:              jsonmap.JSON{"zh-CN": "春季九宫格抽奖"},
		Status:             lotterydomain.CampaignStatusActive,
		MinOrderAmount:     decimal.NewFromInt(20),
		ChancesPerOrder:    1,
		OrderStepAmount:    decimal.NewFromInt(50),
		MaxChancesPerOrder: 3,
		ChanceExpireDays:   30,
		Prizes:             baseEightPrizes([8]int{100, 0, 0, 0, 0, 0, 0, 0}),
	})
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}

	// Below minimum order amount -> 0 chances.
	if err := svc.OnOrderPaid(1001, user.ID, decimal.NewFromInt(15), "ORD-1001"); err != nil {
		t.Fatalf("OnOrderPaid below min: %v", err)
	}
	userView, err := svc.GetUserCampaign(campaign.ID, user.ID)
	if err != nil || userView.RemainingChances != 0 {
		t.Fatalf("expected 0 chances for below-min order, got %+v err=%v", userView, err)
	}

	// Order 120 CNY with step 50 -> floor(120/50) = 2 chances; duplicate call is idempotent.
	if err := svc.OnOrderPaid(1002, user.ID, decimal.NewFromInt(120), "ORD-1002"); err != nil {
		t.Fatalf("OnOrderPaid: %v", err)
	}
	if err := svc.OnOrderPaid(1002, user.ID, decimal.NewFromInt(120), "ORD-1002"); err != nil {
		t.Fatalf("OnOrderPaid duplicate: %v", err)
	}
	userView, err = svc.GetUserCampaign(campaign.ID, user.ID)
	if err != nil || userView.RemainingChances != 2 {
		t.Fatalf("expected 2 chances (idempotent), got %d err=%v", userView.RemainingChances, err)
	}

	// 3. Draw #1 with idempotency key -> wins 10 CNY wallet balance.
	draw1, err := svc.Draw(lotteryapp.DrawInput{
		CampaignID:     campaign.ID,
		UserID:         user.ID,
		IdempotencyKey: "spin-req-1",
		ClientIP:       "127.0.0.1",
	})
	if err != nil {
		t.Fatalf("draw 1 failed: %v", err)
	}
	if draw1.SlotIndex != 0 || draw1.Record.PrizeType != lotterydomain.PrizeTypeWalletBalance || draw1.RemainingChances != 1 {
		t.Fatalf("unexpected draw 1 result: %+v", draw1)
	}
	// Replay same idempotency key -> exact same record, remaining stays 1, wallet not double-credited.
	draw1Replay, err := svc.Draw(lotteryapp.DrawInput{
		CampaignID:     campaign.ID,
		UserID:         user.ID,
		IdempotencyKey: "spin-req-1",
		ClientIP:       "127.0.0.1",
	})
	if err != nil || draw1Replay.Record.ID != draw1.Record.ID || draw1Replay.RemainingChances != 1 {
		t.Fatalf("idempotency replay mismatch: %+v err=%v", draw1Replay, err)
	}
	acct, err := walletSvc.GetAccount(user.ID)
	if err != nil || !acct.Balance.Decimal.Equal(decimal.NewFromInt(10)) {
		t.Fatalf("expected wallet balance 10, got %+v err=%v", acct, err)
	}

	// 4. Refund order 1002 -> revokes the remaining 1 unused chance!
	if err := svc.OnOrderRefunded(1002); err != nil {
		t.Fatalf("OnOrderRefunded: %v", err)
	}
	if _, err := svc.Draw(lotteryapp.DrawInput{CampaignID: campaign.ID, UserID: user.ID}); err != lotterycontract.ErrNoChances {
		t.Fatalf("expected ErrNoChances after refund revocation, got %v", err)
	}

	// 5. Switch weights to slot 1 (personal coupon), manually grant 2 chances, draw -> creates personal coupon.
	updated, err := svc.UpdateCampaign(campaign.ID, lotteryapp.CampaignInput{
		Slug:            "spring-lucky",
		Title:           jsonmap.JSON{"zh-CN": "春季九宫格抽奖"},
		Status:          lotterydomain.CampaignStatusActive,
		ChancesPerOrder: 1,
		Prizes:          baseEightPrizes([8]int{0, 100, 0, 0, 0, 0, 0, 0}),
	})
	if err != nil {
		t.Fatalf("update campaign for coupon: %v", err)
	}
	if _, err := svc.GrantChancesManual(lotteryapp.ManualGrantInput{
		CampaignID: campaign.ID,
		UserEmail:  user.Email,
		Chances:    2,
		Remark:     "qa grant",
		AdminID:    1,
	}); err != nil {
		t.Fatalf("manual grant: %v", err)
	}
	draw2, err := svc.Draw(lotteryapp.DrawInput{CampaignID: campaign.ID, UserID: user.ID, IdempotencyKey: "spin-req-2"})
	if err != nil {
		t.Fatalf("draw 2 (coupon) failed: %v", err)
	}
	if draw2.SlotIndex != 1 || draw2.Record.RewardCode == "" || draw2.Record.CouponID == nil {
		t.Fatalf("expected personal coupon reward, got %+v", draw2.Record)
	}
	var cpn coupondomain.Coupon
	if err := db.First(&cpn, *draw2.Record.CouponID).Error; err != nil {
		t.Fatalf("load created coupon: %v", err)
	}
	if cpn.OwnerUserID != user.ID || cpn.SourceType != constants.CouponSourceLotteryReward || cpn.Code != draw2.Record.RewardCode {
		t.Fatalf("unexpected personal coupon fields: %+v", cpn)
	}

	// 6. Switch weights to slot 2 (CDK), import codes (with duplicate), draw -> claims CDK atomically.
	var cdkPrizeID uint
	for _, p := range updated.Prizes {
		if p.SlotIndex == 2 {
			cdkPrizeID = p.ID
		}
	}
	imported, skipped, err := svc.ImportPrizeCodes(campaign.ID, cdkPrizeID, []string{"CDK-AAA-111", "CDK-AAA-111", "CDK-BBB-222"})
	if err != nil || imported != 2 || skipped != 1 {
		t.Fatalf("unexpected cdk import: imported=%d skipped=%d err=%v", imported, skipped, err)
	}
	if _, err := svc.UpdateCampaign(campaign.ID, lotteryapp.CampaignInput{
		Slug:            "spring-lucky",
		Title:           jsonmap.JSON{"zh-CN": "春季九宫格抽奖"},
		Status:          lotterydomain.CampaignStatusActive,
		ChancesPerOrder: 1,
		Prizes:          baseEightPrizes([8]int{0, 0, 100, 0, 0, 0, 0, 0}),
	}); err != nil {
		t.Fatalf("update campaign for cdk: %v", err)
	}
	draw3, err := svc.Draw(lotteryapp.DrawInput{CampaignID: campaign.ID, UserID: user.ID, IdempotencyKey: "spin-req-3"})
	if err != nil {
		t.Fatalf("draw 3 (cdk) failed: %v", err)
	}
	if draw3.SlotIndex != 2 || draw3.Record.RewardCode != "CDK-AAA-111" || draw3.Record.PrizeCodeID == nil {
		t.Fatalf("expected CDK-AAA-111 claimed, got %+v", draw3.Record)
	}
	// Claimed code cannot be deleted.
	if err := svc.DeletePrizeCode(campaign.ID, cdkPrizeID, *draw3.Record.PrizeCodeID); err != lotterycontract.ErrCodeClaimed {
		t.Fatalf("expected ErrCodeClaimed on deleting claimed code, got %v", err)
	}

	// 7. Public view masks winner email and returns summary + highlight metadata.
	pub, err := svc.GetActivePublicCampaign()
	if err != nil || pub == nil || len(pub.RecentWinners) == 0 {
		t.Fatalf("expected public campaign with winners, got %+v err=%v", pub, err)
	}
	if pub.RecentWinners[0].MaskedUser != "al***@example.com" {
		t.Fatalf("expected masked winner email al***@example.com, got %q", pub.RecentWinners[0].MaskedUser)
	}
	if pub.WinnerSummary.TotalCount != 3 || pub.WinnerSummary.HighlightCount != 1 {
		t.Fatalf("expected total=3 highlight=1 in winner summary, got %+v", pub.WinnerSummary)
	}
	if pub.WinnerSummary.ByPrizeType[lotterydomain.PrizeTypeWalletBalance] != 1 ||
		pub.WinnerSummary.ByPrizeType[lotterydomain.PrizeTypeCoupon] != 1 ||
		pub.WinnerSummary.ByPrizeType[lotterydomain.PrizeTypeCDK] != 1 {
		t.Fatalf("unexpected prize type breakdown: %+v", pub.WinnerSummary.ByPrizeType)
	}

	// 8. Public paginated winners list supports pagination, highlight filter, and prize_type filter.
	page1, total, err := svc.ListPublicWinners(campaign.ID, "", false, 1, 2)
	if err != nil || total != 3 || len(page1) != 2 {
		t.Fatalf("expected page1 len=2 total=3, got len=%d total=%d err=%v", len(page1), total, err)
	}
	page2, total2, err := svc.ListPublicWinners(campaign.ID, "", false, 2, 2)
	if err != nil || total2 != 3 || len(page2) != 1 {
		t.Fatalf("expected page2 len=1 total=3, got len=%d total=%d err=%v", len(page2), total2, err)
	}
	if !page2[0].IsHighlight {
		t.Fatalf("expected earliest wallet_balance win to carry IsHighlight=true, got %+v", page2[0])
	}
	highlights, hiTotal, err := svc.ListPublicWinners(campaign.ID, "", true, 1, 10)
	if err != nil || hiTotal != 1 || len(highlights) != 1 || highlights[0].PrizeType != lotterydomain.PrizeTypeWalletBalance {
		t.Fatalf("expected 1 highlight wallet win, got total=%d items=%+v err=%v", hiTotal, highlights, err)
	}
	coupons, couponTotal, err := svc.ListPublicWinners(campaign.ID, lotterydomain.PrizeTypeCoupon, false, 1, 10)
	if err != nil || couponTotal != 1 || len(coupons) != 1 || coupons[0].CouponType != constants.CouponTypeFixed {
		t.Fatalf("expected 1 fixed coupon win, got total=%d items=%+v err=%v", couponTotal, coupons, err)
	}
	thanksList, thanksTotal, err := svc.ListPublicWinners(campaign.ID, lotterydomain.PrizeTypeThanks, false, 1, 10)
	if err != nil || thanksTotal != 0 || len(thanksList) != 0 {
		t.Fatalf("expected thanks filter to return empty public list, got total=%d len=%d err=%v", thanksTotal, len(thanksList), err)
	}
}

func TestLotteryGuaranteeAndDailyLimit(t *testing.T) {
	_, svc, _, user := setupLotteryTest(t)

	// Weight 1 on wallet_balance, weight 100000 on thanks, GuaranteeAfter = 2 -> after 1 thanks draw, draw #2 MUST win!
	prizes := baseEightPrizes([8]int{1, 0, 0, 0, 0, 0, 0, 0})
	// Force draw #1 to thanks by setting wallet weight 0 first, then update to GuaranteeAfter=2 & wallet weight 1.
	prizes[0].Weight = 0
	prizes[3].Weight = 100
	campaign, err := svc.CreateCampaign(lotteryapp.CampaignInput{
		Slug:           "pity-test",
		Title:          jsonmap.JSON{"zh-CN": "保底测试"},
		Status:         lotterydomain.CampaignStatusActive,
		DailyDrawLimit: 2,
		GuaranteeAfter: 2,
		Prizes:         prizes,
	})
	if err != nil {
		t.Fatalf("create campaign: %v", err)
	}
	if _, err := svc.GrantChancesManual(lotteryapp.ManualGrantInput{
		CampaignID: campaign.ID,
		UserID:     user.ID,
		Chances:    5,
		AdminID:    1,
	}); err != nil {
		t.Fatalf("grant chances: %v", err)
	}

	first, err := svc.Draw(lotteryapp.DrawInput{CampaignID: campaign.ID, UserID: user.ID})
	if err != nil || first.Record.PrizeType != lotterydomain.PrizeTypeThanks {
		t.Fatalf("expected first draw to be thanks, got %+v err=%v", first, err)
	}

	// Enable wallet_balance with tiny weight=1 vs thanks weight=100000; GuaranteeAfter=2 guarantees non-thanks!
	prizes[0].Weight = 1
	prizes[3].Weight = 100000
	if _, err := svc.UpdateCampaign(campaign.ID, lotteryapp.CampaignInput{
		Slug:           "pity-test",
		Title:          jsonmap.JSON{"zh-CN": "保底测试"},
		Status:         lotterydomain.CampaignStatusActive,
		DailyDrawLimit: 2,
		GuaranteeAfter: 2,
		Prizes:         prizes,
	}); err != nil {
		t.Fatalf("update campaign: %v", err)
	}

	second, err := svc.Draw(lotteryapp.DrawInput{CampaignID: campaign.ID, UserID: user.ID})
	if err != nil || second.Record.PrizeType != lotterydomain.PrizeTypeWalletBalance {
		t.Fatalf("expected guaranteed win on 2nd draw, got %+v err=%v", second, err)
	}

	// 3rd draw same day hits DailyDrawLimit = 2.
	if _, err := svc.Draw(lotteryapp.DrawInput{CampaignID: campaign.ID, UserID: user.ID}); err != lotterycontract.ErrDailyLimitReached {
		t.Fatalf("expected ErrDailyLimitReached on 3rd draw, got %v", err)
	}
}
