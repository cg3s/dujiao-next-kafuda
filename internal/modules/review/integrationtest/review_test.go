package integrationtest

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	wiring "github.com/dujiao-next/internal/bootstrap/review"
	"github.com/dujiao-next/internal/constants"
	category "github.com/dujiao-next/internal/modules/catalog/category/domain"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	products "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	fulfillment "github.com/dujiao-next/internal/modules/fulfillment/domain"
	lottery "github.com/dujiao-next/internal/modules/lottery/domain"
	order "github.com/dujiao-next/internal/modules/order/domain"
	orders "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	app "github.com/dujiao-next/internal/modules/review/application"
	"github.com/dujiao-next/internal/modules/review/contract"
	"github.com/dujiao-next/internal/modules/review/domain"
	transport "github.com/dujiao-next/internal/modules/review/transport/http"
	settings "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const secret = "test-review-credential-secret-for-local-fixtures"

type fixture struct {
	db            *gorm.DB
	svc           *app.Service
	member, guest contract.Actor
	router        *gin.Engine
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) fixture {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	must(t, err)
	sqlDB, err := db.DB()
	must(t, err)
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	must(t, db.AutoMigrate(&settings.SettingRecord{}, &category.Category{}, &product.Product{}, &product.ProductSKU{}, &order.Order{}, &order.OrderItem{}, &fulfillment.Fulfillment{}, &lottery.Campaign{}, &lottery.Grant{}, &domain.Review{}))
	title := jsonmap.JSON{"zh-CN": "测试商品"}
	must(t, db.Create(&category.Category{ID: 1, Slug: "test", NameJSON: title, IsActive: true}).Error)
	for i := uint(1); i <= 2; i++ {
		must(t, db.Create(&product.Product{ID: i, CategoryID: 1, Slug: fmt.Sprintf("p%d", i), TitleJSON: title, IsActive: true}).Error)
	}
	must(t, db.Create(&lottery.Campaign{Slug: "active", TitleJSON: title, Status: lottery.CampaignStatusActive, ShowEntry: true}).Error)
	handler := wiring.New(db, settings.New(db), products.NewProductStore(db), secret).Handler
	f := fixture{db: db, svc: handler.Service, member: contract.Actor{UserID: 21, OrderNo: "DJ-MEMBER"}, guest: contract.Actor{OrderNo: "DJ-GUEST", Email: "guest@example.test", Password: "guest-review-password"}}
	for _, a := range []contract.Actor{f.member, f.guest} {
		at := time.Now().UTC().Add(-48 * time.Hour)
		o := order.Order{OrderNo: a.OrderNo, UserID: a.UserID, GuestEmail: a.Email, GuestPassword: a.Password, Status: constants.OrderStatusCompleted, PaidAt: &at, TotalAmount: money.FromDecimal(decimal.NewFromInt(100))}
		must(t, orders.New(db, secret).Create(&o, nil))
		for n, id := range []uint{1, 1, 2} {
			child := order.Order{ParentID: &o.ID, UserID: a.UserID, OrderNo: fmt.Sprintf("%s-%d", a.OrderNo, n), Status: constants.OrderStatusDelivered}
			must(t, orders.New(db, secret).Create(&child, []order.OrderItem{{ProductID: id, TitleJSON: title, SKUSnapshotJSON: jsonmap.JSON{"spec_values": jsonmap.JSON{"plan": "plus", "country": "PH", "cost": "hidden-cost"}}, Quantity: 2}}))
		}
	}
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("user_id", f.member.UserID); c.Set("admin_id", uint(7)); c.Next() })
	transport.RegisterPublicRoutes(r.Group("/public"), handler)
	transport.RegisterAdminRoutes(r.Group("/admin"), handler)
	transport.RegisterBuyerRoutes(r, r, r.Group("/guest"), r.Group("/guest"), handler)
	f.router = r
	return f
}

func (f fixture) request(t *testing.T, method, path, body string, guest bool, success bool) string {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if guest {
		req.Header.Set("Authorization", "Guest "+base64.RawURLEncoding.EncodeToString([]byte(f.guest.Email+"\n"+f.guest.Password)))
	}
	rec := httptest.NewRecorder()
	f.router.ServeHTTP(rec, req)
	var reply struct {
		Code *int `json:"status_code"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &reply); err != nil || reply.Code == nil || (*reply.Code == 0) != success {
		t.Fatalf("%s %s: %s", method, path, rec.Body.String())
	}
	return rec.Body.String()
}

func TestModerationAndPrivacy(t *testing.T) {
	f := setup(t)
	cfg, err := f.svc.Config()
	must(t, err)
	if cfg.RewardEnabled || cfg.RewardChances != 1 || !cfg.Enabled || cfg.Moderation != "manual" {
		t.Fatal(cfg)
	}
	body := `{"product_id":1,"rating":2,"content":"waited longer","tags":["slow"]}`
	const path = "/orders/DJ-MEMBER/reviews"
	f.request(t, "POST", path, body, false, true)
	f.request(t, "POST", path, body, false, false)
	feed := func() string {
		return f.request(t, "GET", "/public/products/1/reviews?low=true&group=plus", "", false, true)
	}
	if result := feed(); !strings.Contains(result, `"average":2`) || strings.Contains(result, "waited longer") || !strings.Contains(result, `"total":0`) {
		t.Fatal(result)
	}
	if data := f.request(t, "GET", "/admin/review-stats", "", false, true); !strings.Contains(data, `"low":1`) || !strings.Contains(data, `"pending":1`) {
		t.Fatal(data)
	}
	if data := f.request(t, "GET", "/admin/reviews?low=true&product_id=1&status=pending&order_no=DJ-MEMBER", "", false, true); !strings.Contains(data, "waited longer") || !strings.Contains(data, `"total":1`) {
		t.Fatal(data)
	}
	f.request(t, "POST", "/admin/reviews/1/moderate", `{"version":1,"action":"approve","rating":5}`, false, true)
	f.request(t, "POST", "/admin/reviews/1/reply", `{"version":1,"reply":"stale"}`, false, false)
	f.request(t, "POST", "/admin/reviews/1/reply", `{"version":2,"reply":"resolved"}`, false, true)
	result := feed()
	if !strings.Contains(result, "resolved") || !strings.Contains(result, `"rating":2`) || !strings.Contains(result, `"groups":["plus"]`) {
		t.Fatal(result)
	}
	for _, private := range []string{"DJ-MEMBER", "order_id", "user_id", "version", "reason", "hidden-cost", "PH", "email"} {
		if strings.Contains(result, private) {
			t.Fatalf("public projection leaked %s: %s", private, result)
		}
	}
	f.request(t, "POST", "/admin/reviews/1/moderate", `{"version":3,"action":"return","reason":"edit please"}`, false, true)
	if result = feed(); strings.Contains(result, "resolved") || !strings.Contains(result, `"count":1`) {
		t.Fatal(result)
	}
	if result = f.request(t, "GET", path, "", false, true); !strings.Contains(result, "edit please") {
		t.Fatal(result)
	}
	f.request(t, "POST", path, `{"product_id":1,"rating":5,"version":4}`, false, true)
	if result = feed(); !strings.Contains(result, `"average":5`) || !strings.Contains(result, `"public_count":0`) {
		t.Fatal(result)
	}
	var grants int64
	must(t, f.db.Model(&lottery.Grant{}).Count(&grants).Error)
	if grants != 0 {
		t.Fatal("unexpected grant")
	}
}

func TestEligibilitySettingsAndGuest(t *testing.T) {
	f := setup(t)
	f.request(t, "PUT", "/admin/settings/reviews", `{"reward_chances":11}`, false, false)
	f.request(t, "PUT", "/admin/settings/reviews", `{"reward_enabled":true,"allow_edit":false,"moderation":"auto","max_length":40,"low_rating":2}`, false, true)
	const path = "/guest/orders/DJ-GUEST/reviews"
	f.request(t, "POST", path+"/query?email=guest@example.test&order_password=guest-review-password", "{}", false, false)
	f.request(t, "POST", path+"/query", "{}", true, true)
	f.request(t, "POST", "/guest/orders/DJ-MEMBER/reviews/query", "{}", true, false)
	bad := f.guest
	bad.Password = "wrong"
	if _, err := f.svc.Order(bad); !errors.Is(err, contract.ErrMissing) {
		t.Fatal(err)
	}
	for _, a := range []contract.Actor{{UserID: 42, OrderNo: "DJ-MEMBER"}, {UserID: 21, OrderNo: "DJ-MEMBER-0"}, {UserID: 21, OrderNo: "DJ-GUEST"}} {
		if _, err := f.svc.Order(a); !errors.Is(err, contract.ErrMissing) {
			t.Fatal(a.OrderNo, err)
		}
	}
	for _, invalid := range []app.Input{
		{ProductID: 1, Rating: 6}, {ProductID: 1, Rating: 0}, {ProductID: 42, Rating: 4},
		{ProductID: 1, Rating: 4, Tags: []string{"unknown"}}, {ProductID: 1, Rating: 4, Tags: []string{"fast", "fast"}},
		{ProductID: 1, Rating: 4, Content: "private@example.com"}, {ProductID: 1, Rating: 4, Content: "accessToken: not-a-token"}, {ProductID: 1, Rating: 4, Content: strings.Repeat("评", 41)},
	} {
		if _, err := f.svc.Submit(f.guest, invalid); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
	result := f.request(t, "POST", path, `{"product_id":1,"rating":3,"content":"clear","user_id":21}`, true, true)
	if !strings.Contains(result, `"status":"published"`) || !strings.Contains(result, `"reward_granted":false`) {
		t.Fatal(result)
	}
	f.request(t, "POST", path, `{"product_id":1,"rating":5,"version":1}`, true, false)
	if data := f.request(t, "GET", "/public/products/1/reviews?low=true", "", false, true); !strings.Contains(data, `"total":0`) {
		t.Fatal(data)
	}
	f.request(t, "PUT", "/admin/settings/reviews", `{"guest_enabled":false,"review_days":1}`, false, true)
	f.request(t, "POST", path, `{"product_id":2,"rating":4}`, true, false)
	f.request(t, "POST", "/orders/DJ-MEMBER/reviews", `{"product_id":1,"rating":5}`, false, false)
	f.request(t, "PUT", "/admin/settings/reviews", `{"enabled":false}`, false, true)
	if data := f.request(t, "GET", "/public/products/1/reviews", "", false, true); strings.Contains(data, "clear") || !strings.Contains(data, `"enabled":false`) {
		t.Fatal(data)
	}
	var grants int64
	must(t, f.db.Model(&lottery.Grant{}).Count(&grants).Error)
	if grants != 0 {
		t.Fatal("guest or ineligible order received reward")
	}
}

func TestClaimedGuestOrderReviewsDoNotEarnMemberRewards(t *testing.T) {
	for _, existing := range []bool{false, true} {
		t.Run(fmt.Sprintf("existing=%v", existing), func(t *testing.T) {
			f := setup(t)
			cfg, err := f.svc.Config()
			must(t, err)
			cfg.RewardEnabled = true
			must(t, f.svc.SaveConfig(cfg))
			in := app.Input{ProductID: 1, Rating: 4}
			if existing {
				_, err = f.svc.Submit(f.guest, in)
				must(t, err)
				in.Version = 1
			}
			owner := contract.Actor{UserID: f.member.UserID, OrderNo: f.guest.OrderNo}
			must(t, f.db.Model(&order.Order{}).Where("user_id = 0").UpdateColumns(map[string]any{
				"user_id": owner.UserID, "guest_claimed_at": time.Now().UTC(), "guest_password": "",
			}).Error)
			if _, err = f.svc.Order(f.guest); !errors.Is(err, contract.ErrMissing) {
				t.Fatal("old guest credentials still accepted", err)
			}
			view, err := f.svc.Order(owner)
			must(t, err)
			if view.RewardAvailable || len(view.Items) != 2 || (view.Items[0].Review != nil) != existing {
				t.Fatal(view)
			}
			in.Rating = 5
			view, err = f.svc.Submit(owner, in)
			must(t, err)
			var grants int64
			must(t, f.db.Model(&lottery.Grant{}).Count(&grants).Error)
			if grants != 0 || view.RewardGranted || view.RewardAvailable {
				t.Fatal(grants, view)
			}
		})
	}
}

func TestOneAwardAcrossProductsCampaignsAndConcurrentRetries(t *testing.T) {
	f := setup(t)
	cfg, err := f.svc.Config()
	must(t, err)
	cfg.RewardEnabled = true
	cfg.RewardChances = 2
	must(t, f.svc.SaveConfig(cfg))
	view, err := f.svc.Order(f.member)
	must(t, err)
	if !view.RewardAvailable || len(view.Items) != 2 {
		t.Fatal(view)
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_, e := f.svc.Submit(f.member, app.Input{ProductID: 1, Rating: 1})
			if e != nil && !errors.Is(e, contract.ErrConflict) {
				t.Error(e)
			}
		})
	}
	wg.Wait()
	must(t, f.db.Create(&lottery.Campaign{TitleJSON: jsonmap.JSON{"en-US": "other"}, Slug: "other", Status: lottery.CampaignStatusActive, SortOrder: 100, ShowEntry: true}).Error)
	_, err = f.svc.Submit(f.member, app.Input{ProductID: 1, Rating: 3, Version: 1})
	must(t, err)
	view, err = f.svc.Submit(f.member, app.Input{ProductID: 2, Rating: 5})
	must(t, err)
	var grants []lottery.Grant
	must(t, f.db.Find(&grants).Error)
	if len(grants) != 1 || grants[0].TotalChances != 2 || grants[0].UserID != 21 || grants[0].Source != "review" || !view.RewardGranted || view.RewardAvailable {
		t.Fatal(grants, view)
	}
}

func TestReviewRequiresPaidAndDeliveredProductOnOwnedMainOrder(t *testing.T) {
	f := setup(t)
	cfg, err := f.svc.Config()
	must(t, err)
	cfg.RewardEnabled = true
	must(t, f.svc.SaveConfig(cfg))
	input := app.Input{ProductID: 1, Rating: 4}
	for _, status := range []string{"pending_payment", "paid", "fulfilling", "partially_delivered", "canceled", "refunded", "partially_refunded"} {
		must(t, f.db.Model(&order.Order{}).Where("order_no = ?", f.member.OrderNo).Update("status", status).Error)
		if _, err := f.svc.Submit(f.member, input); !errors.Is(err, app.ErrDisabled) {
			t.Fatalf("%s: %v", status, err)
		}
	}
	must(t, f.db.Model(&order.Order{}).Where("order_no = ?", f.member.OrderNo).Updates(map[string]any{"status": "completed", "paid_at": nil}).Error)
	if _, err := f.svc.Submit(f.member, input); !errors.Is(err, app.ErrDisabled) {
		t.Fatal(err)
	}
	must(t, f.db.Model(&order.Order{}).Where("order_no = ?", f.member.OrderNo).Update("paid_at", time.Now()).Error)
	must(t, f.db.Model(&order.Order{}).Where("parent_id IS NOT NULL").Update("status", "fulfilling").Error)
	if _, err := f.svc.Submit(f.member, input); !errors.Is(err, app.ErrDisabled) {
		t.Fatal(err)
	}
	must(t, f.db.Model(&order.Order{}).Where("order_no = ?", f.member.OrderNo).Update("reseller_id", 3).Error)
	if _, err := f.svc.Submit(f.member, input); !errors.Is(err, contract.ErrMissing) {
		t.Fatal(err)
	}
	var n int64
	must(t, f.db.Model(&lottery.Grant{}).Count(&n).Error)
	if n != 0 {
		t.Fatal("ineligible order rewarded")
	}
}

func TestGrantRollbackAndNoBackfill(t *testing.T) {
	f := setup(t)
	cfg, err := f.svc.Config()
	must(t, err)
	cfg.RewardEnabled = true
	must(t, f.svc.SaveConfig(cfg))
	must(t, f.db.Exec("CREATE TRIGGER reject_review BEFORE INSERT ON product_reviews BEGIN SELECT RAISE(ABORT, 'test'); END").Error)
	input := app.Input{ProductID: 1, Rating: 1}
	if _, err = f.svc.Submit(f.member, input); err == nil {
		t.Fatal("expected failed review write")
	}
	var count int64
	must(t, f.db.Model(&lottery.Grant{}).Count(&count).Error)
	if count != 0 {
		t.Fatalf("grant leaked across rollback")
	}
	must(t, f.db.Exec("DROP TRIGGER reject_review").Error)
	must(t, f.db.Model(&lottery.Campaign{}).Where("id = 1").Update("status", "paused").Error)
	view, err := f.svc.Submit(f.member, input)
	must(t, err)
	if view.RewardGranted {
		t.Fatal(view)
	}
	must(t, f.db.Model(&lottery.Campaign{}).Where("id = 1").Update("status", "active").Error)
	_, err = f.svc.Submit(f.member, app.Input{ProductID: 2, Rating: 5})
	must(t, err)
	must(t, f.db.Model(&lottery.Grant{}).Count(&count).Error)
	if count != 0 {
		t.Fatal("unexpected retroactive grant")
	}
}
