package groupbuy

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/dujiao-next/internal/constants"
	af "github.com/dujiao-next/internal/modules/affiliate/domain"
	p "github.com/dujiao-next/internal/modules/catalog/product/domain"
	f "github.com/dujiao-next/internal/modules/fulfillment/domain"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	cp "github.com/dujiao-next/internal/modules/groupbuy/contract"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	gs "github.com/dujiao-next/internal/modules/groupbuy/infrastructure/gormstore"
	u "github.com/dujiao-next/internal/modules/identity/user/domain"
	o "github.com/dujiao-next/internal/modules/order/domain"
	pay "github.com/dujiao-next/internal/modules/payment/domain"
	q "github.com/dujiao-next/internal/modules/quefa/domain"
	settings "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	wa "github.com/dujiao-next/internal/modules/wallet/application"
	w "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func yuan(n int64) money.Amount { return money.FromDecimal(decimal.NewFromInt(n)) }
func ready(t *testing.T) (*Module, *gorm.DB, time.Time) {
	t.Helper()
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, e)
	conn, e := db.DB()
	require.NoError(t, e)
	conn.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = conn.Close() })
	return fixture(t, db)
}
func fixture(t *testing.T, db *gorm.DB) (*Module, *gorm.DB, time.Time) {
	t.Helper()
	require.NoError(t, db.AutoMigrate(append(d.Models(), &u.User{}, &o.Order{}, &o.OrderItem{}, &o.OrderRefundRecord{}, &o.SelfRefund{}, &af.Commission{}, &af.Profile{}, &af.Click{}, &p.Product{}, &p.ProductSKU{}, &pay.Payment{}, &pay.PaymentChannel{}, &w.Account{}, &w.Transaction{}, &f.Fulfillment{}, &q.Order{}, &settings.SettingRecord{})...))
	now := time.Now().UTC().Truncate(time.Millisecond)
	store := New(db, "local-tests", wa.NewService(wa.Options{}), nil)
	require.NoError(t, db.Create(&p.Product{TitleJSON: map[string]any{"en-US": "Test"}, ID: 7, IsActive: true, Slug: "test", FulfillmentType: constants.FulfillmentTypeKafudaGPT}).Error)
	require.NoError(t, db.Create(&p.ProductSKU{ID: 8, ProductID: 7, PriceAmount: yuan(128), CostPriceAmount: yuan(110), DirectCostConfigured: true, IsActive: true}).Error)
	require.NoError(t, db.Create(&pay.PaymentChannel{ID: 9, IsActive: true, ProviderType: "official"}).Error)
	require.NoError(t, db.Create(&u.User{ID: 1, Status: "active", Email: "a@example.invalid", CreatedAt: now.Add(-24 * time.Hour)}).Error)
	return store, db, now
}

func order(t *testing.T, db *gorm.DB, id, user uint, at time.Time) {
	t.Helper()
	no := fmt.Sprintf("TEST%d", id)
	root := o.Order{ID: id, OrderNo: no, UserID: user, PaidAt: &at, Status: "completed", Currency: "CNY", TotalAmount: yuan(128), OnlinePaidAmount: yuan(128)}
	require.NoError(t, db.Create(&root).Error)
	root.ID++
	root.ParentID = &id
	root.OrderNo += "-1"
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Create(&o.OrderItem{TitleJSON: map[string]any{"en-US": "Test"}, OrderID: id + 1, ProductID: 7, SKUID: 8, Quantity: 1, TotalPrice: yuan(128), CostPrice: yuan(110), FulfillmentType: constants.FulfillmentTypeKafudaGPT}).Error)
	require.NoError(t, db.Create(&pay.Payment{OrderID: id, ChannelID: 9, Status: "success", Amount: yuan(128), Currency: "CNY", PaidAt: &at}).Error)
	require.NoError(t, db.Create(&f.Fulfillment{OrderID: id + 1, Status: "delivered", DeliveredAt: &at}).Error)
}
func invite(t *testing.T, m *Module, db *gorm.DB, now time.Time) string {
	t.Helper()
	call := func(c app.Command) gs.M {
		c.Now = now
		c.Limit = 10
		if c.Key != "" {
			c.Digest = app.Hash(c.Key)
		}
		r, e := m.Store.Run(c)
		require.NoError(t, e)
		return r.Body.(gs.M)
	}
	order(t, db, 11, 1, now.Add(-time.Hour))
	rules := d.Rules{Name: "Example", ProductID: 7, SKUs: []uint{8}, Mode: "merchant", Timezone: "Asia/Shanghai", OpenHours: 24, InviteHours: 24, ConfirmHours: 24, Monthly: 1, Terms: d.Text{"zh-CN": "A", "zh-TW": "B", "en-US": "C"}, Leader: "5", Member: "5", Fee: "0", Profit: "8"}
	input := app.Form{Rules: rules, StartsAt: now.Add(-4 * time.Hour), EndsAt: now.Add(72 * time.Hour), Budget: "100", Reason: "test", CampaignID: 1}
	call(app.Command{Admin: 11, Key: "save", Op: "save", Form: input})
	input.Version = 1
	call(app.Command{Admin: 11, Key: "submit", Op: "submit", Form: input})
	input.Version = 2
	input.Approve = true
	_, e := m.Store.Run(app.Command{Now: now, Admin: 11, Op: "decide", ID: "1", Form: input})
	require.ErrorIs(t, e, d.ErrConflict)
	call(app.Command{Admin: 12, Key: "approve", Op: "decide", ID: "1", Form: input})
	input.Version = 3
	input.Status = "active"
	call(app.Command{Admin: 11, Key: "publish", Op: "status", ID: "1", Form: input})
	eligibility := app.Command{Op: "eligibility", User: 1, Query: map[string]string{"order_no": "TEST11"}}
	require.Equal(t, false, call(eligibility)["eligible"])
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("enabled", true).Error)
	require.Equal(t, false, call(eligibility)["eligible"])
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("payout", true).Error)
	viewEligibility := eligibility
	viewEligibility.ReadOnly = true
	require.Equal(t, true, call(viewEligibility)["eligible"])
	var observations int64
	require.NoError(t, db.Model(&d.Observation{}).Count(&observations).Error)
	require.Zero(t, observations, "a member view must not affect conversion metrics")
	require.Equal(t, true, call(eligibility)["eligible"])
	create := app.Command{Op: "create", User: 1, Key: "create", Form: app.Form{OrderNo: "TEST11", CampaignID: 1, RuleVersion: 1}}
	g := call(create)
	preview := call(app.Command{Op: "mine.get", ID: g["id"].(string), User: 1, ReadOnly: true})
	require.NotContains(t, preview, "share_token")
	require.Equal(t, g["id"], preview["id"])
	require.Equal(t, g["id"], call(create)["id"])
	var a d.Campaign
	require.NoError(t, db.First(&a).Error)
	require.Equal(t, int64(1000), a.Reserved)
	resolve := app.Command{Op: "resolve", Now: now, Form: app.Form{Token: g["share_token"].(string), Select: true}}
	out, e := m.Store.Run(resolve)
	require.NoError(t, e)
	require.NotContains(t, out.Body, "order_no")
	require.NotContains(t, out.Body, "share_token")
	require.ErrorIs(t, m.Store.BindRegistration(out.Cookie, 1), d.ErrEligibility)
	require.NoError(t, db.Create(&u.User{ID: 2, Email: "b@example.invalid", Status: "active", CreatedAt: now.Add(time.Millisecond)}).Error)
	require.NoError(t, m.Store.BindRegistration(out.Cookie, 2))
	return call(app.Command{Op: "accept", Key: "accept", ID: g["id"].(string), User: 2})["intent"].(string)
}
func reserve(t *testing.T, m *Module, db *gorm.DB, now time.Time) {
	intent := invite(t, m, db, now)
	p := cp.Pricing{Selection: cp.Selection{Intent: intent, ChannelID: 9}, ProductID: 7, SKUID: 8, UserID: 2, Total: yuan(128), Goods: yuan(128), Cost: yuan(110), Currency: "CNY", Mode: "agent_collect", FulfillmentType: constants.FulfillmentTypeKafudaGPT}
	quote, e := m.Store.Preview(p)
	require.NoError(t, e)
	require.True(t, quote.Eligible)
	p.Confirmed = true
	p.IdempotencyKey = "create"
	p.Fingerprint = "test"
	p.QuoteID = quote.QuoteID
	bad := p
	bad.Total = yuan(129)
	require.Error(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Reserve(tx, bad, 13, 14) }))
	order(t, db, 13, 2, now)
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("paid_at", nil).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Reserve(tx, p, 13, 14) }))
	id, e := m.Store.FindCreated(2, p.Selection)
	require.NoError(t, e)
	require.Equal(t, uint(13), id)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, 13, 2, now) }))
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("paid_at", now).Error)
}

func TestCampaignRevisionRequiresNewApproval(t *testing.T) {
	for _, status := range []string{"active", "paused"} {
		t.Run(status, func(t *testing.T) {
			m, db, now := ready(t)
			if status == "paused" {
				reserve(t, m, db, now)
				require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
			} else {
				invite(t, m, db, now)
			}
			var a d.Campaign
			require.NoError(t, db.First(&a).Error)
			require.Equal(t, int64(1000), a.Reserved+a.Spent)
			input := app.Form{
				CampaignID: a.ID, Version: a.Version, Rules: a.Rules, StartsAt: a.StartsAt,
				EndsAt: a.EndsAt, Budget: "21.00", Reason: "update rewards",
			}
			call := func(admin uint, op string, want error) gs.M {
				t.Helper()
				raw, err := json.Marshal(input)
				require.NoError(t, err)
				cmd := app.Command{Op: op, Admin: admin, ID: "1", Key: fmt.Sprintf("%s-v%d", op, input.Version)}
				out, err := m.Handler.Service.Execute(cmd, raw, true)
				require.ErrorIs(t, err, want, op)
				if want != nil {
					return nil
				}
				return out.Body.(gs.M)
			}
			if status == "paused" {
				input.Status = "paused"
				call(11, "status", nil)
				input.Version++
			}
			input.Name, input.Member, input.Status = "Revised", "6", "active"
			input.Reason = " "
			call(13, "edit", d.ErrInvalid)
			input.Reason, input.Budget = "update rewards", "20.99"
			call(13, "edit", d.ErrInvalid)
			input.Budget = "21.00"
			draft := call(13, "edit", nil)
			require.Equal(t, a.ID, draft["id"])
			require.Equal(t, "draft", draft["status"])
			require.Zero(t, draft["applicant_id"])
			require.Zero(t, draft["approver_id"])
			require.Equal(t, d.Yuan(a.Reserved), draft["reserved"])
			require.Equal(t, d.Yuan(a.Spent), draft["spent"])
			require.Equal(t, input.Version+1, draft["rule_version"])
			call(14, "edit", d.ErrConflict) // stale editor
			input.Version++
			call(13, "status", d.ErrConflict)
			require.Equal(t, int64(1), call(13, "preview", nil)["max_groups"])
			require.Equal(t, "pending", call(14, "submit", nil)["status"])
			input.Version++
			call(13, "edit", d.ErrConflict)
			input.Approve = true
			call(13, "decide", d.ErrConflict) // editor
			call(14, "decide", d.ErrConflict) // applicant
			require.Equal(t, "approved", call(12, "decide", nil)["status"])
			input.Version++
			call(13, "edit", d.ErrConflict)
			published := call(13, "status", nil)
			require.Equal(t, "active", published["status"])
			require.Equal(t, "Revised", published["name"])
			require.Equal(t, draft["rule_version"], published["rule_version"])
			input.Version++
			input.Status = "ended"
			call(13, "status", nil)
			input.Version++
			call(13, "edit", d.ErrConflict)
		})
	}
}

func TestCampaignRevisionPreservesInviteAndQuote(t *testing.T) {
	m, db, now := ready(t)
	intent := invite(t, m, db, now)
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	p := cp.Pricing{Selection: cp.Selection{Intent: intent, ChannelID: 9}, ProductID: 7, SKUID: 8, UserID: 2, Total: yuan(128), Goods: yuan(128), Cost: yuan(110), Currency: "CNY", Mode: "agent_collect", FulfillmentType: constants.FulfillmentTypeKafudaGPT}
	quote, err := m.Store.Preview(p)
	require.NoError(t, err)
	var a d.Campaign
	require.NoError(t, db.First(&a).Error)
	revision := app.Form{Version: a.Version, Rules: a.Rules, StartsAt: a.StartsAt, EndsAt: a.EndsAt.Add(time.Hour), Budget: "100", Reason: "change offer"}
	revision.Name, revision.Member = "Unapproved", "9"
	_, err = m.Store.Run(app.Command{Op: "edit", ID: "1", Admin: 13, Now: now, Form: revision, Key: "edit", Digest: app.Hash("edit")})
	require.NoError(t, err)
	offers, err := m.Store.Run(app.Command{Op: "offers", Now: now})
	require.NoError(t, err)
	require.Empty(t, offers.Body.(gs.M)["items"])
	for _, c := range []app.Command{
		{Op: "mine.get", ID: g.ID, User: 1},
		{Op: "accept", ID: g.ID, User: 2, Key: "reaccept", Digest: app.Hash("reaccept")},
	} {
		c.Now = now
		out, err := m.Store.Run(c)
		require.NoError(t, err)
		offer := out.Body.(gs.M)["offer"].(gs.M)
		require.Equal(t, a.Rules.Name, offer["name"])
		require.Equal(t, a.Rules.Member, offer["member_reward"])
		require.Equal(t, a.RuleVersion, offer["rule_version"])
		require.Equal(t, a.EndsAt, offer["ends_at"])
	}
	// The signed quote issued before the edit still belongs to this group.
	p.Confirmed, p.QuoteID, p.IdempotencyKey = true, quote.QuoteID, "join"
	order(t, db, 13, 2, now)
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("paid_at", nil).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Reserve(tx, p, 13, 14) }))
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, 13, 2, now) }))
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("paid_at", now).Error)
	require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
	require.NoError(t, db.First(&a).Error)
	require.Equal(t, "draft", a.Status)
	require.Zero(t, a.Reserved)
	require.Equal(t, int64(1000), a.Spent, "pay the original rewards while the revision is still a draft")
}

func TestClaimedGuestOrderUsesOriginalGroupBuyWindow(t *testing.T) {
	m, db, now := ready(t)
	invite(t, m, db, now)
	require.NoError(t, db.Create(&u.User{ID: 3, Status: "active", Email: "new@example.invalid", CreatedAt: now}).Error)
	orderedAt := now.Add(-time.Hour)
	order(t, db, 21, 0, orderedAt)
	require.NoError(t, db.Model(&o.Order{}).Where("id IN ?", []uint{21, 22}).UpdateColumns(map[string]any{
		"user_id": 3, "guest_claimed_at": now, "guest_email": "guest@example.invalid",
	}).Error)
	eligibility := app.Command{Now: now, Op: "eligibility", User: 3, Query: map[string]string{"order_no": "TEST21"}}
	out, err := m.Store.Run(eligibility)
	require.NoError(t, err)
	require.Equal(t, true, out.Body.(gs.M)["eligible"])
	require.Equal(t, orderedAt.Add(24*time.Hour), out.Body.(gs.M)["expires_at"])
	eligibility.Now = orderedAt.Add(24 * time.Hour)
	out, err = m.Store.Run(eligibility)
	require.NoError(t, err)
	require.Equal(t, false, out.Body.(gs.M)["eligible"])
}

func TestRewardAtomicReplayAndReview(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	later := now.Add(25 * time.Hour)
	tick := func(at time.Time) { t.Helper(); require.NoError(t, m.Store.Tick(at)) }
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("payout", false).Error)
	tick(later)
	var group d.Group
	check := func(status string, rows int64, spent, reserved int64) {
		t.Helper()
		require.NoError(t, db.First(&group).Error)
		require.Equal(t, status, group.Status, group.Reason)
		var n int64
		require.NoError(t, db.Model(&w.Transaction{}).Count(&n).Error)
		require.Equal(t, rows, n)
		var a d.Campaign
		require.NoError(t, db.First(&a).Error)
		require.Equal(t, spent, a.Spent)
		require.Equal(t, reserved, a.Reserved)
	}
	check("confirming", 0, 0, 1000)
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("payout", true).Error)
	credit := m.Store.Credit
	m.Store.Credit = func(tx *gorm.DB, member d.Member) error {
		if member.UserID == 2 {
			return errors.New("fail second credit")
		}
		return credit(tx, member)
	}
	require.Error(t, m.Store.Tick(later.Add(2*time.Minute)))
	check("confirming", 0, 0, 1000)
	m.Store.Credit = credit
	tick(later.Add(10 * time.Minute))
	check("rewarded", 2, 1000, 0)
	tick(later.Add(30 * time.Hour))
	check("rewarded", 2, 1000, 0)
	held, e := m.Store.BlocksCommission(14)
	require.NoError(t, e)
	require.True(t, held)
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("status", "refunded").Error)
	tick(later.Add(60 * time.Hour))
	check("review", 2, 1000, 0)
}

// Keep all test DDL and balances in one uncommitted, schema-local transaction.
func TestPostgresGroupBuy(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	db, e := gorm.Open(postgres.Open(dsn), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, e)
	sql, e := db.DB()
	require.NoError(t, e)
	defer sql.Close()
	tx := db.Begin()
	require.NoError(t, tx.Error)
	defer tx.Rollback()
	schema := fmt.Sprintf("gb_test_%d", time.Now().UnixNano())
	require.NoError(t, tx.Exec("CREATE SCHEMA "+schema).Error)
	require.NoError(t, tx.Exec("SET LOCAL search_path TO "+schema).Error)
	var current string
	require.NoError(t, tx.Raw("SELECT current_schema()").Scan(&current).Error)
	require.Equal(t, schema, current)
	m, store, now := fixture(t, tx)
	reserve(t, m, store, now)
	require.NoError(t, m.Store.Tick(now.Add(26*time.Hour)))
	require.NoError(t, m.Store.Tick(now.Add(53*time.Hour)))
	var n int64
	require.NoError(t, store.Model(&w.Transaction{}).Count(&n).Error)
	require.Equal(t, int64(2), n)
	var a d.Campaign
	require.NoError(t, store.First(&a).Error)
	require.Zero(t, a.Reserved)
	require.Equal(t, int64(1000), a.Spent)
}

func TestAlreadyPaidAndRefundedStillConsumesFirstPurchase(t *testing.T) {
	m, db, now := ready(t)
	intent := invite(t, m, db, now)
	at := now.Add(-time.Hour)
	require.NoError(t, db.Create(&o.Order{ID: 21, OrderNo: "old", UserID: 2, TotalAmount: yuan(1), PaidAt: &at, Status: "refunded", DeletedAt: &now}).Error)
	p := cp.Pricing{Selection: cp.Selection{Intent: intent, ChannelID: 9}, UserID: 2, ProductID: 7, SKUID: 8, Mode: "agent_collect", Currency: "CNY", Total: yuan(128), Goods: yuan(128), Cost: yuan(110), FulfillmentType: constants.FulfillmentTypeKafudaGPT}
	_, e := m.Store.Preview(p)
	require.ErrorIs(t, e, cp.ErrRequote)
	require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "expired", g.Status)
	var a d.Campaign
	require.NoError(t, db.First(&a).Error)
	require.Zero(t, a.Reserved)
	require.Zero(t, a.Spent)
}
func TestRefundAndSingleWalletEntryBlockRewards(t *testing.T) {
	for _, kind := range []string{"one_entry", "pending", "refunded", "earlier", "missing_child", "frozen"} {
		t.Run(kind, func(t *testing.T) {
			m, db, now := ready(t)
			reserve(t, m, db, now)
			var group d.Group
			require.NoError(t, db.First(&group).Error)
			require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Updates(map[string]any{"payout": true, "frozen": kind == "frozen"}).Error)
			expect := "review"
			var n int64
			switch kind {
			case "pending":
				require.NoError(t, db.Create(&o.SelfRefund{OrderID: 14, Status: "pending"}).Error)
			case "one_entry":
				n = 1
				require.NoError(t, db.Create(&w.Transaction{Reference: group.Ref(1), UserID: 77, Amount: yuan(9), Currency: "CNY"}).Error)
			case "refunded":
				expect = "void"
				require.NoError(t, db.Model(&o.Order{}).Where("id=14").Update("refunded_amount", 1).Error)
			case "earlier":
				expect = "void"
				at := now.Add(-time.Minute)
				require.NoError(t, db.Create(&o.Order{ID: 33, OrderNo: "another", UserID: 2, Status: "paid", PaidAt: &at, TotalAmount: yuan(1)}).Error)
			case "missing_child":
				require.NoError(t, db.Model(&o.Order{}).Where("id=14").Update("deleted_at", now).Error)
			case "frozen":
				expect = "confirming"
			}
			require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
			require.NoError(t, db.First(&group).Error)
			require.Equal(t, expect, group.Status, group.Reason)
			var got int64
			require.NoError(t, db.Model(&w.Transaction{}).Count(&got).Error)
			require.Equal(t, n, got)
			var a d.Campaign
			require.NoError(t, db.First(&a).Error)
			require.Zero(t, a.Spent)
			if expect == "void" {
				require.Zero(t, a.Reserved)
			} else {
				require.Equal(t, int64(1000), a.Reserved)
			}
		})
	}
}
func TestOneHundredBuyersOnlyOneSlot(t *testing.T) {
	m, db, now := ready(t)
	invite(t, m, db, now)
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	var requests []cp.Pricing
	for i := uint(10); i < 110; i++ {
		key := fmt.Sprintf("demo-%d", i)
		require.NoError(t, db.Create(&u.User{ID: i, Email: key + "@example.invalid", Status: "active"}).Error)
		require.NoError(t, db.Create(&d.Intent{ID: key, GroupID: g.ID, UserID: i, Digest: app.Hash(key), ExpiresAt: g.ExpiresAt, AcceptedAt: &now}).Error)
		p := cp.Pricing{Selection: cp.Selection{Intent: key, ChannelID: 9}, UserID: i, ProductID: 7, SKUID: 8, Mode: "agent_collect", Currency: "CNY", Total: yuan(128), Goods: yuan(128), Cost: yuan(110), FulfillmentType: constants.FulfillmentTypeKafudaGPT}
		q, e := m.Store.Preview(p)
		require.NoError(t, e)
		p.QuoteID, p.Confirmed, p.IdempotencyKey = q.QuoteID, true, key
		requests = append(requests, p)
	}
	var wg sync.WaitGroup
	var success atomic.Int32
	for _, p := range requests {
		wg.Add(1)
		go func() {
			defer wg.Done()
			e := db.Transaction(func(tx *gorm.DB) error {
				id := p.UserID * 10
				order := o.Order{ID: id, OrderNo: p.Intent, UserID: p.UserID, TotalAmount: yuan(128), Status: "pending_payment"}
				if err := tx.Create(&order).Error; err != nil {
					return err
				}
				return m.Store.Reserve(tx, p, id, id+1)
			})
			if e == nil {
				success.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), success.Load())
	var n int64
	require.NoError(t, db.Model(&o.Order{}).Where("user_id>=10").Count(&n).Error)
	require.Equal(t, int64(1), n)
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, 2, g.Count)
}

func TestPausedInvitationAndEmergencyFreeze(t *testing.T) {
	m, db, now := ready(t)
	token := invite(t, m, db, now)
	p := cp.Pricing{Selection: cp.Selection{Intent: token, ChannelID: 9}, UserID: 2, ProductID: 7, SKUID: 8, Currency: "CNY", Mode: "agent_collect", Total: yuan(128), Goods: yuan(128), Cost: yuan(110)}
	require.NoError(t, db.Model(&d.Campaign{}).Where("id=1").Update("status", "paused").Error)
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("enabled", false).Error)
	_, err := m.Store.Preview(p)
	require.NoError(t, err)
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("frozen", true).Error)
	_, err = m.Store.Preview(p)
	require.ErrorIs(t, err, cp.ErrRequote)
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	_, err = m.Store.Run(app.Command{Op: "mine.get", ID: g.ID, User: 3, Now: now})
	require.ErrorIs(t, err, d.ErrUnavailable)
	_, err = m.Store.Run(app.Command{Op: "mine.get", ID: g.ID, User: 2, Now: now})
	require.NoError(t, err)
}
func TestZeroDayCommissionReleasedOnceOnlyOnLoss(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, db.Create(&af.Profile{ID: 4, UserID: 1, AffiliateCode: "EXAMPLE", Status: "active"}).Error)
	require.NoError(t, db.Model(&d.Member{}).Where("order_id=13").Updates(map[string]any{"profile_id": 4, "rate": 100, "commission_amount": 128, "confirm_days": 0}).Error)
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("affiliate_profile_id", 4).Error)
	held, e := m.Store.BlocksCommission(13)
	require.NoError(t, e)
	require.True(t, held)
	earlier := now.Add(-time.Minute)
	require.NoError(t, db.Create(&o.Order{ID: 39, OrderNo: "other", Status: "paid", PaidAt: &earlier, UserID: 2, TotalAmount: yuan(1)}).Error)
	require.NoError(t, m.Store.Tick(now.Add(26*time.Hour)))
	require.NoError(t, m.Store.Tick(now.Add(52*time.Hour)))
	var rows []af.Commission
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, uint(4), rows[0].AffiliateProfileID)
	require.Equal(t, "1.28", rows[0].CommissionAmount.StringFixed(2))
	require.Equal(t, "available", rows[0].Status)
	var count int64
	require.NoError(t, db.Model(&w.Transaction{}).Count(&count).Error)
	require.Zero(t, count)
}
func TestMismatchRequiresIndependentReview(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, db.Model(&d.Campaign{}).Where("id=1").Update("reserved", 1200).Error)
	late := now.Add(25 * time.Hour)
	require.NoError(t, m.Store.Tick(late))
	var group d.Group
	require.NoError(t, db.First(&group).Error)
	require.Equal(t, "BUDGET_MISMATCH", group.Reason)
	var count int64
	require.NoError(t, db.Model(&w.Transaction{}).Count(&count).Error)
	require.Zero(t, count)
	c := app.Command{Op: "case", Admin: 10, Key: "case", Digest: "a", Now: late, Form: app.Form{GroupID: group.ID, Reason: "test"}}
	_, e := m.Store.Run(c)
	require.NoError(t, e)
	c.Op = "resolve.case"
	c.Form.Action = "resume"
	c.ID = group.ID
	c.Key = "resolve"
	c.Digest = "b"
	c.Finance = true
	_, e = m.Store.Run(c)
	require.ErrorIs(t, e, d.ErrConflict)
	c.Admin = 11
	_, e = m.Store.Run(c)
	require.NoError(t, e)
	require.NoError(t, db.First(&group).Error)
	require.Equal(t, "review", group.Status)
	require.NoError(t, db.Model(&w.Transaction{}).Count(&count).Error)
	require.Zero(t, count)
}
