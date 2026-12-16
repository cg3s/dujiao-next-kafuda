package gormstore

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	affiliatecontract "github.com/dujiao-next/internal/modules/affiliate/contract"
	affiliatedomain "github.com/dujiao-next/internal/modules/affiliate/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

func openTestStore(t *testing.T) (*Store, *gorm.DB) {
	t.Helper()
	dsn := fmt.Sprintf("file:affiliate_store_%d?mode=memory&cache=shared", time.Now().UnixNano())
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&userdomain.User{},
		&orderdomain.Order{},
		&affiliatedomain.Profile{},
		&affiliatedomain.Click{},
		&affiliatedomain.Commission{},
		&affiliatedomain.WithdrawRequest{},
	); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	return New(db), db
}

func createTestProfile(t *testing.T, store *Store, userID uint, code string) *affiliatedomain.Profile {
	t.Helper()
	profile := &affiliatedomain.Profile{
		UserID: userID, AffiliateCode: code, Status: constants.AffiliateProfileStatusActive,
		CreatedAt: time.Now(), UpdatedAt: time.Now(),
	}
	if err := store.CreateProfile(profile); err != nil {
		t.Fatalf("create profile: %v", err)
	}
	return profile
}

func TestStoreExcludesSoftDeletedAffiliateRows(t *testing.T) {
	store, db := openTestStore(t)
	user := &userdomain.User{Email: "affiliate-store@example.com", PasswordHash: "x", DisplayName: "affiliate", Status: constants.UserStatusActive}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	profile := createTestProfile(t, store, user.ID, "AFFSTORE")
	commission := &affiliatedomain.Commission{
		AffiliateProfileID: profile.ID,
		OrderID:            10,
		CommissionType:     constants.AffiliateCommissionTypeOrder,
		CommissionAmount:   money.FromDecimal(decimal.NewFromInt(12)),
		Status:             constants.AffiliateCommissionStatusAvailable,
	}
	if err := store.CreateCommission(commission); err != nil {
		t.Fatalf("create commission: %v", err)
	}
	request := &affiliatedomain.WithdrawRequest{
		AffiliateProfileID: profile.ID,
		Amount:             money.FromDecimal(decimal.NewFromInt(5)),
		Channel:            "usdt",
		Account:            "T-address",
		Status:             constants.AffiliateWithdrawStatusPendingReview,
	}
	if err := store.CreateWithdraw(request); err != nil {
		t.Fatalf("create withdraw: %v", err)
	}

	deletedAt := time.Now()
	for _, target := range []struct {
		model interface{}
		id    uint
	}{
		{model: &affiliatedomain.Profile{}, id: profile.ID},
		{model: &affiliatedomain.Commission{}, id: commission.ID},
		{model: &affiliatedomain.WithdrawRequest{}, id: request.ID},
	} {
		if err := db.Model(target.model).Where("id = ?", target.id).Update("deleted_at", deletedAt).Error; err != nil {
			t.Fatalf("mark deleted: %v", err)
		}
	}

	if row, err := store.GetProfileByID(profile.ID); err != nil || row != nil {
		t.Fatalf("deleted profile leaked through GetProfileByID: row=%+v err=%v", row, err)
	}
	profiles, total, err := store.ListProfiles(affiliatecontract.ProfileListFilter{Page: 1, PageSize: 20})
	if err != nil || total != 0 || len(profiles) != 0 {
		t.Fatalf("deleted profile leaked through ListProfiles: total=%d rows=%d err=%v", total, len(profiles), err)
	}
	if row, err := store.GetCommissionByOrderAndProfile(commission.OrderID, profile.ID, commission.CommissionType); err != nil || row != nil {
		t.Fatalf("deleted commission leaked: row=%+v err=%v", row, err)
	}
	commissions, total, err := store.ListCommissions(affiliatecontract.CommissionListFilter{Page: 1, PageSize: 20})
	if err != nil || total != 0 || len(commissions) != 0 {
		t.Fatalf("deleted commission leaked through list: total=%d rows=%d err=%v", total, len(commissions), err)
	}
	if row, err := store.GetWithdrawByID(request.ID); err != nil || row != nil {
		t.Fatalf("deleted withdraw leaked: row=%+v err=%v", row, err)
	}
}

func TestStoreDoesNotPreloadSoftDeletedCommissionOrder(t *testing.T) {
	store, db := openTestStore(t)
	user := &userdomain.User{Email: "affiliate-deleted-order@example.com", PasswordHash: "x", Status: constants.UserStatusActive}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	profile := createTestProfile(t, store, user.ID, "AFFDELETEDORDER")
	order := &orderdomain.Order{
		OrderNo:  "AFF-DELETED-ORDER",
		Status:   constants.OrderStatusPaid,
		Currency: "USD",
	}
	if err := db.Create(order).Error; err != nil {
		t.Fatalf("create order: %v", err)
	}
	commission := &affiliatedomain.Commission{
		AffiliateProfileID: profile.ID,
		OrderID:            order.ID,
		CommissionType:     constants.AffiliateCommissionTypeOrder,
		CommissionAmount:   money.FromDecimal(decimal.NewFromInt(12)),
		Status:             constants.AffiliateCommissionStatusAvailable,
	}
	if err := store.CreateCommission(commission); err != nil {
		t.Fatalf("create commission: %v", err)
	}
	deletedAt := time.Now()
	if err := db.Model(order).Update("deleted_at", &deletedAt).Error; err != nil {
		t.Fatalf("soft delete order: %v", err)
	}

	rows, total, err := store.ListCommissions(affiliatecontract.CommissionListFilter{
		Page:     1,
		PageSize: 20,
		OrderID:  order.ID,
	})
	if err != nil {
		t.Fatalf("list commissions: %v", err)
	}
	if total != 1 || len(rows) != 1 {
		t.Fatalf("expected commission to remain visible, total=%d rows=%d", total, len(rows))
	}
	if rows[0].Order.ID != 0 {
		t.Fatalf("soft-deleted order leaked through preload: %+v", rows[0].Order)
	}
}

func TestStoreWithinTransactionRollsBack(t *testing.T) {
	store, db := openTestStore(t)
	wantErr := errors.New("rollback")
	err := store.WithinTransaction(func(tx affiliatecontract.Store) error {
		if err := tx.CreateProfile(&affiliatedomain.Profile{
			UserID: 99, AffiliateCode: "AFFROLLBACK", Status: constants.AffiliateProfileStatusActive,
		}); err != nil {
			return err
		}
		return wantErr
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected rollback error, got %v", err)
	}
	var count int64
	if err := db.Model(&affiliatedomain.Profile{}).Where("affiliate_code = ?", "AFFROLLBACK").Count(&count).Error; err != nil {
		t.Fatalf("count profiles: %v", err)
	}
	if count != 0 {
		t.Fatalf("transaction committed %d profile rows", count)
	}
}

func TestListPublicRebatesMergesWithdrawalsBeforePagination(t *testing.T) {
	store, db := openTestStore(t)
	user := &userdomain.User{Email: "rebates@example.com", PasswordHash: "x", Status: constants.UserStatusActive}
	if err := db.Create(user).Error; err != nil {
		t.Fatal(err)
	}
	profile := createTestProfile(t, store, user.ID, "REBATES")
	orders := []orderdomain.Order{
		{OrderNo: "first", Status: constants.OrderStatusCompleted, Currency: "CNY"},
		{OrderNo: "second", Status: constants.OrderStatusPartiallyRefunded, Currency: "USD",
			TotalAmount: money.FromDecimal(decimal.NewFromInt(30)), RefundedAmount: money.FromDecimal(decimal.NewFromInt(4))},
		{OrderNo: "older", Status: constants.OrderStatusPaid, Currency: "CNY"},
	}
	if err := db.Create(&orders).Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	confirmed := now.Add(-time.Hour)
	older := now.Add(-2 * time.Hour).In(time.FixedZone("+08:00", 8*3600))
	withdraw := uint(21)
	add := func(order int, kind, status string, cents int64, available time.Time, request *uint) {
		t.Helper()
		if err := store.CreateCommission(&affiliatedomain.Commission{
			AffiliateProfileID: profile.ID, OrderID: orders[order].ID, CommissionType: kind, Status: status,
			CommissionAmount: money.FromDecimal(decimal.New(cents, -2)), AvailableAt: &available, WithdrawRequestID: request,
		}); err != nil {
			t.Fatal(err)
		}
	}
	add(0, constants.AffiliateCommissionTypeOrder, constants.AffiliateCommissionStatusWithdrawn, 10, confirmed, &withdraw)
	add(1, constants.AffiliateCommissionTypeOrder, constants.AffiliateCommissionStatusAvailable, 26, confirmed, nil)
	add(2, constants.AffiliateCommissionTypeOrder, constants.AffiliateCommissionStatusAvailable, 40, older, nil)
	// 提现拆分出的新行不能把旧订单置顶，审核冻结中的金额也不能从原返利中扣除。
	add(0, "sp123", constants.AffiliateCommissionStatusAvailable, 20, confirmed, &withdraw)
	add(0, "sp456", constants.AffiliateCommissionStatusAvailable, 30, confirmed, nil)
	add(0, "sp789", constants.AffiliateCommissionStatusRejected, 15, confirmed, nil)
	add(0, "sp999", constants.AffiliateCommissionStatusAvailable, 80, now.Add(time.Hour), nil)
	for i, test := range []struct {
		order  int
		amount string
		at     time.Time
	}{{1, "0.26", confirmed}, {0, "0.60", confirmed}, {2, "0.40", older}} {
		rows, total, err := store.ListPublicRebates(i+1, 1)
		if err != nil || total != 3 || len(rows) != 1 {
			t.Fatalf("page %d: rows=%+v total=%d err=%v", i+1, rows, total, err)
		}
		row := rows[0]
		order := orders[test.order]
		if row.OrderID != order.ID || row.AffiliateProfileID != profile.ID || row.Currency != order.Currency ||
			row.Amount.String() != test.amount || !row.ConfirmedAt.Equal(test.at) {
			t.Fatalf("page %d: got %+v, want order %s, amount %s, confirmed %s", i+1, row, order.OrderNo, test.amount, test.at)
		}
	}
	if rows, total, err := store.ListPublicRebates(4, 1); err != nil || total != 3 || len(rows) != 0 {
		t.Fatalf("unexpected extra page: rows=%+v total=%d err=%v", rows, total, err)
	}
}

func TestListPublicRebatesExcludesIneligibleRecords(t *testing.T) {
	type fixture struct {
		user       userdomain.User
		profile    affiliatedomain.Profile
		order      orderdomain.Order
		commission affiliatedomain.Commission
	}
	now := time.Now().UTC()
	past, future := now.Add(-time.Hour), now.Add(time.Hour)
	one := money.FromDecimal(decimal.NewFromInt(1))
	resellerID := uint(31)
	for _, test := range []struct {
		name string
		edit func(*fixture)
	}{
		{"deleted user", func(f *fixture) { f.user.DeletedAt = &now }},
		{"disabled user", func(f *fixture) { f.user.Status = constants.UserStatusDisabled }},
		{"disabled profile", func(f *fixture) { f.profile.Status = constants.AffiliateProfileStatusDisabled }},
		{"deleted profile", func(f *fixture) { f.profile.DeletedAt = &now }},
		{"deleted order", func(f *fixture) { f.order.DeletedAt = &now }},
		{"reseller order", func(f *fixture) { f.order.ResellerID = &resellerID }},
		{"pending payment", func(f *fixture) { f.order.Status = constants.OrderStatusPendingPayment }},
		{"canceled order", func(f *fixture) { f.order.Status = constants.OrderStatusCanceled }},
		{"refunded after withdrawal", func(f *fixture) {
			f.order.Status = constants.OrderStatusRefunded
			f.commission.Status = constants.AffiliateCommissionStatusWithdrawn
		}},
		{"fully refunded by children", func(f *fixture) { f.order.RefundedAmount = one }},
		{"soft-deleted", func(f *fixture) { f.commission.DeletedAt = &now }},
		{"pending", func(f *fixture) { f.commission.Status = constants.AffiliateCommissionStatusPendingConfirm }},
		{"rejected", func(f *fixture) { f.commission.Status = constants.AffiliateCommissionStatusRejected }},
		{"missing confirmation", func(f *fixture) { f.commission.AvailableAt = nil }},
		{"future confirmation", func(f *fixture) { f.commission.AvailableAt = &future }},
		{"zero amount", func(f *fixture) { f.commission.CommissionAmount = money.FromDecimal(decimal.Zero) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			store, db := openTestStore(t)
			f := fixture{
				user:    userdomain.User{ID: 1, Email: "rebate@example.com", PasswordHash: "x", Status: constants.UserStatusActive},
				profile: affiliatedomain.Profile{ID: 1, UserID: 1, AffiliateCode: "AFF", Status: constants.AffiliateProfileStatusActive},
				order:   orderdomain.Order{ID: 1, OrderNo: "ORD", TotalAmount: one, Status: constants.OrderStatusCompleted, Currency: "CNY"},
				commission: affiliatedomain.Commission{AffiliateProfileID: 1, OrderID: 1, CommissionType: constants.AffiliateCommissionTypeOrder,
					Status: constants.AffiliateCommissionStatusAvailable, CommissionAmount: one, AvailableAt: &past},
			}
			test.edit(&f)
			for _, row := range []any{&f.user, &f.profile, &f.order, &f.commission} {
				if err := db.Create(row).Error; err != nil {
					t.Fatal(err)
				}
			}
			if rows, total, err := store.ListPublicRebates(1, 20); err != nil || total != 0 || len(rows) != 0 {
				t.Fatalf("unexpected public rebates: rows=%+v total=%d err=%v", rows, total, err)
			}
		})
	}
}
