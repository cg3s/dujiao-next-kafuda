package shopbotdata

import (
	"fmt"
	"testing"
	"time"

	smswiring "github.com/dujiao-next/internal/bootstrap/smsverify"
	"github.com/dujiao-next/internal/constants"
	affiliateapp "github.com/dujiao-next/internal/modules/affiliate/application"
	avanfinity "github.com/dujiao-next/internal/modules/avanfinity/contract"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	fulfillment "github.com/dujiao-next/internal/modules/fulfillment/domain"
	identity "github.com/dujiao-next/internal/modules/identity/externalidentity/domain"
	identitystore "github.com/dujiao-next/internal/modules/identity/externalidentity/infrastructure/gormstore"
	user "github.com/dujiao-next/internal/modules/identity/user/domain"
	userstore "github.com/dujiao-next/internal/modules/identity/user/infrastructure/gormstore"
	kafuda "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	order "github.com/dujiao-next/internal/modules/order/domain"
	orderstore "github.com/dujiao-next/internal/modules/order/infrastructure/gormstore"
	settingstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	integration "github.com/dujiao-next/internal/modules/settings/schema/integration"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	smsapp "github.com/dujiao-next/internal/modules/smsverify/application"
	sms "github.com/dujiao-next/internal/modules/smsverify/domain"
	smsstore "github.com/dujiao-next/internal/modules/smsverify/infrastructure/gormstore"
	ticketapp "github.com/dujiao-next/internal/modules/ticket/application"
	ticket "github.com/dujiao-next/internal/modules/ticket/domain"
	ticketstore "github.com/dujiao-next/internal/modules/ticket/infrastructure/gormstore"
	wallet "github.com/dujiao-next/internal/modules/wallet/domain"
	walletstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func database(t *testing.T, models ...any) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	require.NoError(t, db.AutoMigrate(models...))
	return db
}

func price(value string) money.Amount { return money.FromDecimal(decimal.RequireFromString(value)) }

type settings struct{ enabled bool }

func (s settings) GetSiteCurrency(string) (string, error) { return "USD", nil }
func (s settings) GetAffiliateSetting() (integration.AffiliateSetting, error) {
	return integration.AffiliateSetting{Enabled: s.enabled}, nil
}
func (s settings) GetWalletOnlyPayment() bool { return false }

func TestExactTelegramBindingAndReadOnlyBalance(t *testing.T) {
	db := database(t, &identity.Identity{}, &user.User{}, &wallet.Account{})
	s := New(Dependencies{Identities: identitystore.New(db), Users: userstore.New(db), Wallet: walletstore.New(db), Settings: settings{}})
	now := time.Now()
	require.NoError(t, db.Create(&[]user.User{
		{ID: 1, Email: "one@example.test"},
		{ID: 2, Email: "two@example.test", Status: "disabled"},
		{ID: 3, Email: "three@example.test", DeletedAt: &now},
	}).Error)
	require.NoError(t, db.Create(&[]identity.Identity{
		{UserID: 1, Provider: "telegram", ProviderUserID: "4294967299", Username: "99"},
		{UserID: 2, Provider: "telegram", ProviderUserID: "23"},
		{UserID: 3, Provider: "telegram", ProviderUserID: "24"},
		{UserID: 1, Provider: "other", ProviderUserID: "25"},
	}).Error)
	for _, id := range []int64{-1, 0, 23, 24, 25, 99, 3} {
		got, err := s.User(id)
		require.NoError(t, err)
		require.Zero(t, got)
	}
	got, err := s.User(4294967299)
	require.NoError(t, err)
	require.EqualValues(t, 1, got)
	before, err := s.Balance(got)
	require.NoError(t, err)
	require.Equal(t, "0.00 USD", before)
	var n int64
	require.NoError(t, db.Model(&wallet.Account{}).Count(&n).Error)
	require.Zero(t, n)
	require.NoError(t, db.Create(&wallet.Account{UserID: 1, Balance: price("11.50")}).Error)
	after, err := s.Balance(got)
	require.NoError(t, err)
	require.Equal(t, "11.50 USD", after)
	require.NoError(t, db.Delete(&identity.Identity{}, "provider = ?", "telegram").Error)
	got, err = s.User(4294967299)
	require.NoError(t, err)
	require.Zero(t, got)
}

func TestOnlyCurrentMembersMainStoreOrders(t *testing.T) {
	db := database(t, &order.Order{}, &order.OrderItem{}, &fulfillment.Fulfillment{})
	s := New(Dependencies{Orders: orderstore.New(db, "test-only")})
	id := uint(1)
	now := time.Now()
	rows := []order.Order{
		{ID: 1, OrderNo: "DJ1", UserID: 2, Status: "paid", Currency: "EUR", TotalAmount: price("14.99"), ClientIP: "PRIVATE"},
		{OrderNo: "DJ2", UserID: 3}, {OrderNo: "DJ3", UserID: 2, ParentID: &id},
		{OrderNo: "DJ4", UserID: 2, ResellerID: &id}, {OrderNo: "DJ5", UserID: 2, DeletedAt: &now},
		{OrderNo: "DJ6", GuestEmail: "guest@example.test"},
	}
	require.NoError(t, db.Create(&rows).Error)
	for _, no := range []string{"DJ2", "DJ3", "DJ4", "DJ5", "DJ6", "DJ", "%"} {
		records, err := s.Orders(2, no)
		require.NoError(t, err)
		require.Empty(t, records)
	}
	expected := []contract.Record{{Number: "DJ1", Status: "paid", Amount: "14.99 EUR", Path: "/orders/DJ1"}}
	for _, no := range []string{"", "DJ1"} {
		records, err := s.Orders(2, no)
		require.NoError(t, err)
		require.Equal(t, expected, records)
	}
	_, err := s.Orders(0, "DJ6")
	require.ErrorIs(t, err, contract.ErrInvalidInput)
}

func TestTicketOwnerPolicyAndReplay(t *testing.T) {
	db := database(t, &settingstore.SettingRecord{}, &ticket.Ticket{}, &ticket.Active{}, &ticket.Message{}, &ticket.Event{}, &ticket.Request{}, &ticket.Read{}, &ticket.Attachment{})
	svc := ticketapp.New(ticketapp.Dependencies{Store: ticketstore.New(db), Settings: settingstore.New(db), Agents: func() ([]ticketapp.Agent, error) { return nil, nil }})
	s := New(Dependencies{Tickets: svc})
	cfg, err := svc.Config()
	require.NoError(t, err)
	cfg.Mode = "open"
	require.NoError(t, svc.SaveConfig(cfg))
	_, err = s.OpenConsult(2, "tg:410:001", "Please help")
	require.ErrorIs(t, err, contract.ErrUnavailable)
	cfg.Businesses.Consult = true
	cfg.Gray = true
	cfg.UserIDs = []uint{2}
	require.NoError(t, svc.SaveConfig(cfg))
	_, err = s.OpenConsult(3, "tg:410:002", "Please help")
	require.ErrorIs(t, err, contract.ErrUnavailable)
	_, err = s.OpenConsult(2, "tg:410:003", "Help")
	require.ErrorIs(t, err, contract.ErrInvalidInput)
	_, err = s.OpenConsult(2, "tg:410:004", "password: private")
	require.ErrorIs(t, err, contract.ErrSensitive)
	number, err := s.OpenConsult(2, "tg:410:005", "Private help request")
	require.NoError(t, err)
	replay, err := s.OpenConsult(2, "tg:410:005", "Private help request")
	require.NoError(t, err)
	require.Equal(t, number, replay)
	prior, err := s.OpenConsult(2, "tg:410:006", "Another request")
	require.ErrorIs(t, err, contract.ErrDuplicate)
	require.Equal(t, number, prior)

	cfg.Gray = false
	cfg.Mode = "paused"
	require.NoError(t, svc.SaveConfig(cfg))
	hidden, err := s.Tickets(3, number)
	require.NoError(t, err)
	require.Empty(t, hidden)
	require.ErrorIs(t, s.Reply(3, "tg:410:007", number, "Hello"), contract.ErrUnavailable)
	require.ErrorIs(t, s.Reply(2, "tg:410:008", number, "password: private"), contract.ErrSensitive)
	require.NoError(t, s.Reply(2, "tg:410:009", number, "Following up"))
	for _, no := range []string{"", number} {
		records, err := s.Tickets(2, no)
		require.NoError(t, err)
		require.Equal(t, []contract.Record{{Number: number, Status: "pending", Revision: 2, Path: "/me/tickets?ticket_no=" + number}}, records)
	}
	for i := 0; i < 8; i++ {
		require.NoError(t, s.Reply(2, fmt.Sprintf("tg:410:1%02d", i), number, "Extra info"))
	}
	require.ErrorIs(t, s.Reply(2, "tg:410:200", number, "Too many"), contract.ErrLimited)
	_, err = svc.Execute(ticketapp.Actor{UserID: 2}, ticketapp.Ref{No: number}, "close", ticketapp.Command{RequestID: "customer-close", Version: 10})
	require.NoError(t, err)
	require.ErrorIs(t, s.Reply(2, "tg:410:201", number, "Closed"), contract.ErrUnavailable)
	cfg.Mode = "off"
	require.NoError(t, svc.SaveConfig(cfg))
	hidden, err = s.Tickets(2, "")
	require.NoError(t, err)
	require.Empty(t, hidden)
}

type dashboard struct{ affiliateapp.Dashboard }

func (d dashboard) GetUserDashboard(id uint) (affiliateapp.Dashboard, error) {
	if id != 2 {
		return affiliateapp.Dashboard{}, nil
	}
	return d.Dashboard, nil
}

func TestAffiliateRequiresEnabledActiveProfile(t *testing.T) {
	profile := dashboard{affiliateapp.Dashboard{Opened: true, Status: "active", AffiliateCode: "abc&next=test", PendingCommission: price("5"), AvailableCommission: price("1.50")}}
	s := New(Dependencies{Settings: settings{true}, Affiliate: profile})
	got, err := s.Affiliate(2)
	require.NoError(t, err)
	require.Equal(t, &contract.Affiliate{Available: "1.50 USD", Pending: "5.00 USD", LinkPath: "/?aff=abc%26next%3Dtest"}, got)
	got, err = s.Affiliate(3)
	require.NoError(t, err)
	require.Nil(t, got)
	got, err = New(Dependencies{Settings: settings{}, Affiliate: profile}).Affiliate(2)
	require.NoError(t, err)
	require.Nil(t, got)
	profile.Status = "disabled"
	got, err = New(Dependencies{Settings: settings{true}, Affiliate: profile}).Affiliate(2)
	require.NoError(t, err)
	require.Nil(t, got)
}

type catalog []product.Product

func (c catalog) ListPublic(_, _ string, page, size int) ([]product.Product, int64, error) {
	if page != 1 || size != 5 {
		return nil, 0, fmt.Errorf("bad page")
	}
	return c, 6, nil
}
func (c catalog) ApplyAutoStockCounts([]product.Product) error { return nil }

func TestCatalogHonorsSiteRoutesAndPublicFields(t *testing.T) {
	db := database(t, &sms.Setting{})
	smsConfig := smsapp.NewConfigService(smsstore.New(db), "test-only", nil)
	require.NoError(t, db.Create(&sms.Setting{Profile: sms.DefaultProfile, Enabled: true, Provider: sms.ProviderMock, StorefrontPath: "/messages"}).Error)
	products := catalog{
		{IsActive: true, Slug: "sample", TitleJSON: jsonmap.JSON{"zh-CN": "示例", "en-US": "Sample"}, ContentJSON: jsonmap.JSON{"en-US": "PRIVATE"}, SKUs: []product.ProductSKU{
			{IsActive: true, PriceAmount: price("1.25"), ManualStockTotal: 0},
			{IsActive: true, PriceAmount: price("1.75"), ManualStockTotal: 2},
			{IsActive: true, PriceAmount: price("1.50"), ManualStockTotal: -1},
		}},
		{IsActive: true, Slug: "sms-product", RoutePath: "/sms?view=foo", PriceAmount: price("1")},
		{IsActive: true, Slug: "test", RoutePath: "//example.test"},
		{IsActive: false, Slug: "unlisted"},
		{IsActive: true, Slug: "orbitcard-draft", FulfillmentType: constants.FulfillmentTypeOrbitCard},
	}
	deps := Dependencies{Settings: settings{}, Products: products, SMS: &smswiring.Module{Config: smsConfig}}
	items, more, err := New(deps).Products("en-US", 1)
	require.NoError(t, err)
	require.True(t, more)
	require.Equal(t, []contract.Product{
		{Title: "Sample", Price: "1.50 USD", Path: "/products/sample"},
		{Title: "sms-product", Price: "1.00 USD", Path: "/messages?view=foo"},
	}, items)
	deps.SMS = nil
	items, _, err = New(deps).Products("zh-TW", 1)
	require.NoError(t, err)
	require.Len(t, items, 1)
	require.Equal(t, "示例", items[0].Title)
}

func TestDirectPricingRequiresCurrentSupplierSnapshot(t *testing.T) {
	sku := product.ProductSKU{SKUCode: "sku", IsActive: true, PriceAmount: price("100"), CostPriceAmount: price("90"), DirectCatalogRevision: 11, DirectCostConfigured: true, SpecValuesJSON: jsonmap.JSON{"plan": "plus", "country": "ph"}}
	p := &product.Product{FulfillmentType: constants.FulfillmentTypeKafudaGPT, SKUs: []product.ProductSKU{sku}}
	policy := pricePolicy{currency: "CNY", kafuda: map[string]uint64{kafuda.SKUCode("plus", "ph"): 11}}
	require.Equal(t, "100.00 CNY", policy.startingPrice(p))
	p.SKUs[0].DirectCatalogRevision = 12
	require.Empty(t, policy.startingPrice(p))
	p.FulfillmentType = constants.FulfillmentTypeAvanfinity
	require.Empty(t, policy.startingPrice(p))
	policy.avanfinity = map[string]uint64{avanfinity.SKUCode("plus", "ph"): 12}
	require.Equal(t, "100.00 CNY", policy.startingPrice(p))
	p.FulfillmentType = constants.FulfillmentTypeOrbitCard
	require.Empty(t, policy.startingPrice(p))
	p.FulfillmentType = constants.FulfillmentTypeQuefaHosted
	require.Empty(t, policy.startingPrice(p))
	policy.quefa = func(row product.ProductSKU) bool { return row.QuefaProductCode() == "sku" }
	require.Equal(t, "100.00 CNY", policy.startingPrice(p))
}
