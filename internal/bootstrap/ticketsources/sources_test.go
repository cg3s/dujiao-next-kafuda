package ticketsources

import (
	"crypto/rand"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	affiliate "github.com/dujiao-next/internal/modules/affiliate/domain"
	coupon "github.com/dujiao-next/internal/modules/coupon/domain"
	fulfillment "github.com/dujiao-next/internal/modules/fulfillment/domain"
	lottery "github.com/dujiao-next/internal/modules/lottery/domain"
	order "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	sms "github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	wallet "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/logger"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sourceDB(t *testing.T, driver string) *gorm.DB {
	t.Helper()
	var dialect gorm.Dialector = sqlite.Open(":memory:")
	var schema string
	if driver == "postgres" {
		dsn := os.Getenv("TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("TEST_POSTGRES_DSN not set")
		}
		config, err := pgx.ParseConfig(dsn)
		if err != nil {
			t.Fatal("invalid test PostgreSQL DSN")
		}
		admin := stdlib.OpenDB(*config)
		t.Cleanup(func() { _ = admin.Close() })
		var suffix [12]byte
		_, err = rand.Read(suffix[:])
		must(t, err)
		schema = fmt.Sprintf("ticket_sources_%x", suffix)
		name := pgx.Identifier{schema}.Sanitize()
		_, err = admin.ExecContext(t.Context(), "CREATE SCHEMA "+name)
		must(t, err)
		t.Cleanup(func() {
			if _, err := admin.Exec("DROP SCHEMA " + name + " CASCADE"); err != nil {
				t.Error(err)
			}
		})
		config = config.Copy()
		config.RuntimeParams["search_path"] = schema
		conn := stdlib.OpenDB(*config)
		t.Cleanup(func() { _ = conn.Close() })
		dialect = postgres.New(postgres.Config{Conn: conn})
	}
	db, err := gorm.Open(dialect, &gorm.Config{IgnoreRelationshipsWhenMigrating: true, DisableForeignKeyConstraintWhenMigrating: true, Logger: logger.Default.LogMode(logger.Silent)})
	must(t, err)
	if schema == "" {
		conn, err := db.DB()
		must(t, err)
		conn.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = conn.Close() })
	} else {
		var current string
		must(t, db.Raw("SELECT current_schema()").Scan(&current).Error)
		if current != schema {
			t.Fatal("test schema not active")
		}
	}
	must(t, db.AutoMigrate(&order.Order{}, &order.OrderItem{}, &fulfillment.Fulfillment{}, &wallet.RechargeOrder{}, &wallet.Transaction{},
		&sms.ActivationOrder{}, &affiliate.Profile{}, &affiliate.Click{}, &affiliate.Commission{}, &affiliate.WithdrawRequest{}, &lottery.Grant{}, &lottery.Record{}, &coupon.Coupon{}))
	return db
}

func seed(t *testing.T, db *gorm.DB) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	start := now.Add(-time.Minute)
	reseller, recharge, couponID := uint(45), uint(11), uint(70)
	one := money.FromDecimal(decimal.NewFromInt(1))
	hundred := money.FromDecimal(decimal.NewFromInt(100))
	for _, row := range []any{
		&order.Order{ID: 1, OrderNo: "O1", UserID: 8, Currency: "CNY", Status: "paid", TotalAmount: hundred},
		&order.Order{ID: 2, OrderNo: "O2", UserID: 8, Currency: "CNY", Status: "paid"},
		&order.Order{ID: 3, OrderNo: "private-reseller", UserID: 8, Currency: "CNY", ResellerID: &reseller},
		&order.Order{ID: 4, OrderNo: "private-third-party", UserID: 9, Currency: "CNY"},
		&wallet.RechargeOrder{ID: recharge, RechargeNo: "R1", UserID: 8, PaymentID: 1, Amount: hundred, ChannelType: "private-channel", Remark: "private-remark", Status: "paid"},
		&wallet.RechargeOrder{ID: 12, RechargeNo: "private-deleted", UserID: 8, PaymentID: 2, DeletedAt: &now},
		&wallet.Transaction{UserID: 8, Reference: "recharge:11:success", Type: constants.WalletTxnTypeRecharge, Direction: constants.WalletTxnDirectionIn, Amount: hundred},
		&wallet.Transaction{UserID: 8, Reference: "refund", RechargeOrderID: &recharge, Direction: constants.WalletTxnDirectionOut, Amount: one},
		&wallet.Transaction{UserID: 9, Reference: "private-mismatch", RechargeOrderID: &recharge, Type: constants.WalletTxnTypeRecharge, Direction: constants.WalletTxnDirectionIn, Amount: one},
		&sms.ActivationOrder{ID: 21, OrderNo: "S1", UserID: 8, CountryName: "France", ServiceName: "Test", PhoneNumber: "+00 000 1234567", SMSCode: "private-code", CouponCode: "private-coupon", UpstreamActivationID: "private-provider", CreatedAt: start, ReceivedAt: &now, ExpiresAt: now.Add(time.Hour), Status: "received"},
		&affiliate.Profile{ID: 31, UserID: 8, AffiliateCode: "private-invite", Status: "active"},
		&affiliate.Click{AffiliateProfileID: 31, VisitorKey: "private-visitor"},
		&affiliate.Commission{ID: 32, AffiliateProfileID: 31, OrderID: 4, CommissionAmount: one, BaseAmount: hundred, RatePercent: one, Status: "available"},
		&affiliate.Commission{ID: 33, AffiliateProfileID: 31, OrderID: 3, Status: "available"},
		&affiliate.WithdrawRequest{ID: 34, AffiliateProfileID: 31, Channel: "private-details", Account: "private-payee", Amount: one, Status: "pending"},
		&lottery.Grant{ID: 41, CampaignID: 1, UserID: 8, Source: lottery.GrantSourceOrder, SourceRef: "order:1", Remark: "private-misleading", TotalChances: 6, UsedChances: 2, RevokedChances: 1},
		&lottery.Grant{ID: 42, CampaignID: 1, UserID: 8, Source: lottery.GrantSourceOrder, SourceRef: "order:3", TotalChances: 1},
		&lottery.Grant{ID: 43, CampaignID: 1, UserID: 8, Source: lottery.GrantSourceOrder, SourceRef: "order:4", TotalChances: 1},
		&lottery.Grant{ID: 44, CampaignID: 1, UserID: 8, Source: lottery.GrantSourceAdmin, SourceRef: "private-operator", TotalChances: 2, ExpiresAt: &start},
		&lottery.Record{ID: 51, RecordNo: "D1", CampaignID: 1, UserID: 8, GrantID: 41, PrizeNameJSON: jsonmap.JSON{constants.LocaleZhCN: "Reward"}, PrizeType: lottery.PrizeTypeCoupon, CouponID: &couponID, RewardCode: "private-reward"},
		&lottery.Record{ID: 52, RecordNo: "D2", CampaignID: 1, UserID: 8, GrantID: 41, PrizeType: lottery.PrizeTypeWalletBalance, RewardAmount: one, RewardCurrency: "CNY", PrizeNameJSON: jsonmap.JSON{}},
		&lottery.Record{ID: 53, RecordNo: "private-draw", CampaignID: 1, UserID: 8, GrantID: 42, PrizeType: lottery.PrizeTypeCDK, PrizeNameJSON: jsonmap.JSON{}},
		&wallet.Transaction{UserID: 8, Reference: "lottery:D2", Type: constants.WalletTxnTypeLotteryReward, Direction: constants.WalletTxnDirectionIn, Amount: one},
		&coupon.Coupon{ID: couponID, Code: "private-award", OwnerUserID: 8, SourceType: constants.CouponSourceLotteryReward, IsActive: true, UsageLimit: 1, UsedCount: 1},
	} {
		must(t, db.Omit(clause.Associations).Create(row).Error)
	}
}

func TestSupportSources(t *testing.T) {
	for _, driver := range []string{"sqlite", "postgres"} {
		t.Run(driver, func(t *testing.T) {
			db := sourceDB(t, driver)
			seed(t, db)
			d := Reader{DB: db, Orders: orderstore.New(db, "test-only")}
			query := func(q contract.SourceQuery, total int64, count int) []contract.Source {
				t.Helper()
				page, err := d.List(q)
				must(t, err)
				if page.Total != total || len(page.Items) != count {
					t.Fatalf("%+v returned %+v", q, page)
				}
				raw, err := json.Marshal(page)
				must(t, err)
				for _, s := range []string{"private", "1234567", "sms_code", "order_id", "user_id", "balance_after"} {
					if strings.Contains(string(raw), s) {
						t.Fatalf("unsafe projection %s", raw)
					}
				}
				return page.Items
			}
			for _, tc := range []struct {
				kind, ref, title string
				id               uint
				total            int64
				fields           map[string]string
			}{
				{"recharge", "R1", "", 11, 1, map[string]string{"amount": "100.00 CNY", "credited_amount": "100.00 CNY", "transaction_count": "2", "channel": ""}},
				{"sms_order", "S1", "Test · France", 21, 1, map[string]string{"phone_masked": "****4567", "wait_seconds": "60"}},
				{"profile", "31", "", 31, 1, map[string]string{"click_count": "1", "valid_order_count": "1"}},
				{"commission", "32", "", 32, 1, map[string]string{"amount": "1.00 CNY", "base_amount": "", "rate_percent": ""}},
				{"withdraw", "34", "", 34, 1, map[string]string{"amount": "1.00", "channel": ""}},
				{"grant", "41", "", 41, 2, map[string]string{"order_no": "O1", "remaining_chances": "3", "source": "order"}},
				{"grant", "44", "", 44, 2, map[string]string{"order_no": "", "remaining_chances": "0", "source": "admin", "status": "expired"}},
				{"draw", "D1", "Reward", 51, 2, map[string]string{"coupon_status": "used"}},
				{"draw", "D2", "", 52, 2, map[string]string{"credited_amount": "1.00 CNY"}},
				{"lottery_order", "O1", "", 1, 2, map[string]string{"remaining_chances": "3", "total_chances": "6"}},
				{"lottery_order", "O2", "", 2, 2, map[string]string{"remaining_chances": "0", "total_chances": "0"}},
			} {
				q := contract.SourceQuery{UserID: 8, Type: tc.kind, PageSize: 1}
				query(q, tc.total, 1)
				q.Page = 3
				query(q, tc.total, 0)
				q.Reference = tc.ref
				item := query(q, 1, 1)[0]
				if item.Type != tc.kind || item.Reference != tc.ref || item.Title != tc.title || item.ID != tc.id {
					t.Fatalf("wrong identity %+v", item)
				}
				for k, want := range tc.fields {
					if got := value(item, k); got != want {
						t.Errorf("%s/%s %s = %q, want %q", tc.kind, tc.ref, k, got, want)
					}
				}
				q.UserID = 0
				query(q, 0, 0)
				q.UserID = 9
				query(q, 0, 0)
				q.UserID = 8
				q.ID = tc.id + 1
				query(q, 0, 0)
				q.ID = tc.id
				q.Reference = ""
				if got := query(q, 1, 1)[0]; got.Reference != tc.ref {
					t.Fatal(got)
				}
				q.UserID = 9
				query(q, 0, 0)
			}
			finance := query(contract.SourceQuery{UserID: 8, Type: "commission", Reference: "32", IncludeFinance: true}, 1, 1)[0]
			if value(finance, "base_amount") != "100.00 CNY" || value(finance, "rate_percent") != "1.00%" {
				t.Fatal(finance)
			}
			for kind, ref := range map[string]string{"profile": "031", "grant": "43", "commission": "33", "withdraw": "-34", "lottery_order": "private-reseller", "draw": "private-draw", "recharge": "private-deleted"} {
				query(contract.SourceQuery{UserID: 8, Type: kind, Reference: ref}, 0, 0)
			}
		})
	}
}

func value(s contract.Source, key string) string {
	for _, f := range s.Fields {
		if f.Key == key {
			return f.Value
		}
	}
	return ""
}
