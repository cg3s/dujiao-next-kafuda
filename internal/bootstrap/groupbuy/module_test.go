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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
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
	pricedOrder(t, db, id, user, at, 128, 110)
}
func pricedOrder(t *testing.T, db *gorm.DB, id, user uint, at time.Time, price, cost int64) {
	t.Helper()
	no := fmt.Sprintf("TEST%d", id)
	root := o.Order{ID: id, OrderNo: no, UserID: user, PaidAt: &at, Status: "completed", Currency: "CNY", TotalAmount: yuan(price), OnlinePaidAmount: yuan(price)}
	require.NoError(t, db.Create(&root).Error)
	root.ID++
	root.ParentID = &id
	root.OrderNo += "-1"
	require.NoError(t, db.Create(&root).Error)
	require.NoError(t, db.Create(&o.OrderItem{TitleJSON: map[string]any{"en-US": "Test"}, OrderID: id + 1, ProductID: 7, SKUID: 8, Quantity: 1, TotalPrice: yuan(price), CostPrice: yuan(cost), FulfillmentType: constants.FulfillmentTypeKafudaGPT}).Error)
	require.NoError(t, db.Create(&pay.Payment{OrderID: id, ChannelID: 9, Status: "success", Amount: yuan(price), Currency: "CNY", PaidAt: &at}).Error)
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
	rules := d.Rules{Name: "Example", ProductID: 7, SKUs: []uint{8}, Mode: "merchant", Timezone: "Asia/Shanghai", OpenHours: 24, InviteHours: 24, ConfirmHours: 24, Monthly: 1, Terms: d.Text{"zh-CN": "A", "zh-TW": "B", "en-US": "C"}, Leader: "5", Member: "5", Profit: "8"}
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

func existingBuyerGroup(t *testing.T, unpaid, paid bool) (*Module, *gorm.DB, app.Command) {
	t.Helper()
	m, db, now := ready(t)
	require.NoError(t, db.Create(&d.Controls{ID: 1, Enabled: true, Payout: true, Public: true}).Error)
	rules := d.Rules{
		Name: "Example", ProductID: 7, Slug: "test", SKUs: []uint{8}, Mode: "merchant", Timezone: "Asia/Shanghai",
		OpenHours: 24, InviteHours: 24, ConfirmHours: 1, Monthly: 1, Leader: "5", Member: "5", Profit: "8", Public: true,
		Terms: d.Text{"zh-CN": "A", "zh-TW": "B", "en-US": "C"}, ExistingUnpaid: unpaid, ExistingPaid: paid,
	}
	a := d.Campaign{ID: 1, Version: 4, RuleVersion: 1, Rules: rules, Status: "active", Budget: 10000,
		StartsAt: now.Add(-4 * time.Hour), EndsAt: now.Add(72 * time.Hour)}
	require.NoError(t, db.Create(&a).Error)
	order(t, db, 11, 1, now.Add(-time.Hour))
	out, err := m.Store.Run(app.Command{Op: "create", User: 1, Now: now, Key: "open", Digest: app.Hash("open"),
		Form: app.Form{OrderNo: "TEST11", CampaignID: a.ID, RuleVersion: a.RuleVersion}})
	require.NoError(t, err)
	group := out.Body.(gs.M)
	offer := group["offer"].(gs.M)
	require.Equal(t, unpaid, offer["allow_existing_unpaid"])
	require.Equal(t, paid, offer["allow_existing_paid"])
	require.NoError(t, db.Create(&u.User{ID: 2, Status: "active", Email: "existing@example.invalid", CreatedAt: now.Add(-24 * time.Hour)}).Error)
	return m, db, app.Command{Op: "accept", ID: group["id"].(string), User: 2, Now: now, Key: "join", Digest: app.Hash("join"),
		Form: app.Form{Token: group["share_token"].(string)}}
}

func TestExistingBuyerInvitationSource(t *testing.T) {
	m, db, join := existingBuyerGroup(t, true, false)
	accept := func(key, token, cookie string, public bool) (app.Result, error) {
		t.Helper()
		raw, err := json.Marshal(gs.M{"id": join.ID, "token": token, "public": public})
		require.NoError(t, err)
		return m.Handler.Service.Execute(app.Command{Op: "accept", User: join.User, Key: key, Cookie: cookie}, raw, true)
	}
	// A private team is never accessible with just its ID, even if both
	// the campaign and the global controls permit public listings.
	for _, token := range []string{"", join.Form.Token + "x"} {
		_, err := accept("private", token, "", false)
		require.ErrorIs(t, err, d.ErrUnavailable)
	}
	selection, err := m.Store.Run(app.Command{Op: "resolve", Now: join.Now, Form: app.Form{Token: join.Form.Token, Select: true}})
	require.NoError(t, err)
	_, err = accept("private", "", selection.Cookie, true)
	require.ErrorIs(t, err, d.ErrUnavailable)
	expired := join
	expired.Form.Token, expired.Cookie, expired.Now = "", selection.Cookie, join.Now.Add(31*time.Minute)
	_, err = m.Store.Run(expired)
	require.ErrorIs(t, err, d.ErrUnavailable)

	// An explicit public selection must not claim a previously selected
	// private invitation and attribute a commission to its leader.
	visibility := app.Command{Op: "visibility", ID: join.ID, User: 1, Now: join.Now, Form: app.Form{Visible: true}}
	_, err = m.Store.Run(visibility)
	require.NoError(t, err)
	accepted, err := accept("public", "", selection.Cookie, true)
	require.NoError(t, err)
	var public d.Intent
	require.NoError(t, db.First(&public, "id=?", accepted.Body.(gs.M)["intent"]).Error)
	require.True(t, public.Public)
	require.True(t, public.ExistingUser)
	require.Zero(t, public.ProfileID)

	// A different member can resume the original invitation after logging
	// in, but a consumed cookie cannot be bound to another account.
	visibility.Form.Visible = false
	_, err = m.Store.Run(visibility)
	require.NoError(t, err)
	require.NoError(t, db.Create(&u.User{ID: 3, Status: "active", Email: "member@example.invalid", CreatedAt: join.Now.Add(-time.Hour)}).Error)
	join.User = 3
	resumed, err := accept("login", "", selection.Cookie, false)
	require.NoError(t, err)
	var private d.Intent
	require.NoError(t, db.First(&private, "digest=?", app.Hash(selection.Cookie)).Error)
	require.Equal(t, private.ID, resumed.Body.(gs.M)["intent"])
	require.False(t, private.Public)
	require.True(t, private.ExistingUser)
	require.Equal(t, join.User, private.UserID)
	require.NoError(t, db.Create(&u.User{ID: 4, Status: "active", Email: "other@example.invalid"}).Error)
	join.User = 4
	_, err = accept("replay", "", selection.Cookie, false)
	require.ErrorIs(t, err, d.ErrUnavailable)
}

func TestExistingBuyerEligibilityByCampaign(t *testing.T) {
	for _, tc := range []struct {
		name         string
		unpaid, paid bool
	}{
		{"invited_only", false, false},
		{"unpaid_only", true, false},
		{"paid_only", false, true},
		{"both", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, db, join := existingBuyerGroup(t, tc.unpaid, tc.paid)
			// An unpublished draft must neither grant nor revoke access to this invitation.
			var a d.Campaign
			require.NoError(t, db.First(&a).Error)
			a.Rules.ExistingUnpaid, a.Rules.ExistingPaid = !tc.unpaid, !tc.paid
			_, err := m.Store.Run(app.Command{Op: "edit", Admin: 11, ID: "1", Now: join.Now, Key: "edit", Digest: app.Hash("edit"),
				Form: app.Form{Rules: a.Rules, Version: a.Version, StartsAt: a.StartsAt, EndsAt: a.EndsAt, Budget: "100", Reason: "change eligibility"}})
			require.NoError(t, err)
			require.NoError(t, db.Create(&u.User{ID: 3, Status: "active", Email: "paid@example.invalid", CreatedAt: join.Now.Add(-24 * time.Hour)}).Error)
			order(t, db, 31, 3, join.Now.Add(-time.Hour))

			invitation, err := m.Store.Run(app.Command{Op: "resolve", Now: join.Now, Form: app.Form{Token: join.Form.Token, Select: true}})
			require.NoError(t, err)
			require.Error(t, m.Store.BindRegistration(invitation.Cookie, 2))
			require.NoError(t, db.Create(&u.User{ID: 4, Status: "active", Email: "new@example.invalid", CreatedAt: join.Now}).Error)
			require.NoError(t, m.Store.BindRegistration(invitation.Cookie, 4))
			for uid, allowed := range map[uint]bool{2: tc.unpaid, 3: tc.paid, 4: true} {
				cmd := join
				cmd.User = uid
				if uid == 4 {
					cmd.Form.Token = "" // A registered invitee resumes with their bound account.
				}
				out, err := m.Store.Run(cmd)
				if !allowed {
					reason := d.ErrExistingUnpaid
					if uid == 3 {
						reason = d.ErrExistingPaid
					}
					require.ErrorIs(t, err, reason, "user %d", uid)
					continue
				}
				require.NoError(t, err, "user %d", uid)
				var intent d.Intent
				require.NoError(t, db.First(&intent, "id=?", out.Body.(gs.M)["intent"]).Error)
				require.Equal(t, uid, intent.UserID)
				require.Equal(t, uid != 4, intent.ExistingUser)
			}
		})
	}
}

func publishBuyerAudience(t *testing.T, m *Module, db *gorm.DB, unpaid, paid bool) {
	t.Helper()
	var a d.Campaign
	require.NoError(t, db.First(&a).Error)
	input := app.Form{CampaignID: a.ID, Version: a.Version, Rules: a.Rules, StartsAt: a.StartsAt, EndsAt: a.EndsAt,
		Budget: d.Yuan(a.Budget), Reason: "change eligibility", Approve: true, Status: "active"}
	input.ExistingUnpaid, input.ExistingPaid, input.Member = unpaid, paid, "6"
	for _, op := range []string{"edit", "submit", "decide", "status"} {
		admin := uint(11)
		if op == "decide" {
			admin = 12
		}
		raw, err := json.Marshal(input)
		require.NoError(t, err)
		cmd := app.Command{Op: op, ID: "1", Admin: admin, Key: fmt.Sprintf("%s-v%d", op, input.Version)}
		_, err = m.Handler.Service.Execute(cmd, raw, true)
		require.NoError(t, err, op)
		input.Version++
	}
}

func TestPublishedAudienceCanRestrictExistingGroup(t *testing.T) {
	m, db, join := existingBuyerGroup(t, true, true)
	publishBuyerAudience(t, m, db, false, false)
	_, err := m.Store.Run(join)
	require.ErrorIs(t, err, d.ErrExistingUnpaid)
	order(t, db, 21, 2, join.Now.Add(-time.Hour))
	_, err = m.Store.Run(join)
	require.ErrorIs(t, err, d.ErrExistingPaid)
}

func TestExistingBuyerCheckoutAndSettlement(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		paid, before, after, revised bool
	}{
		{name: "first_purchase"},
		{name: "repeat_purchase", paid: true},
		{name: "first_purchase_after_republication", revised: true},
		{name: "repeat_purchase_after_republication", paid: true, revised: true},
		{name: "paid_after_quote", before: true},
		{name: "earlier_payment_reported_after_reservation", after: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Even when both audiences are allowed, a first purchase must remain first at settlement.
			m, db, join := existingBuyerGroup(t, !tc.revised && !tc.paid, !tc.revised && (tc.paid || tc.after))
			if tc.paid {
				order(t, db, 21, 2, join.Now.Add(-time.Hour))
			}
			if tc.revised {
				publishBuyerAudience(t, m, db, true, true)
				join.Form.RuleVersion = 1
				view, err := m.Store.Run(app.Command{Op: "resolve", Now: join.Now, Form: app.Form{Token: join.Form.Token}})
				require.NoError(t, err)
				offer := view.Body.(gs.M)["offer"].(gs.M)
				require.Equal(t, true, offer["allow_existing_unpaid"])
				require.Equal(t, true, offer["allow_existing_paid"])
				require.Equal(t, 1, offer["rule_version"])
				require.Equal(t, "5", offer["member_reward"])
			}
			out, err := m.Store.Run(join)
			require.NoError(t, err)
			if tc.revised {
				// Tightening the audience after acceptance must not block this checkout.
				publishBuyerAudience(t, m, db, false, false)
			}
			pricing := cp.Pricing{
				Selection: cp.Selection{Intent: out.Body.(gs.M)["intent"].(string), ChannelID: 9},
				UserID:    2, ProductID: 7, SKUID: 8, Mode: "agent_collect", Currency: "CNY",
				Total: yuan(128), Goods: yuan(128), Cost: yuan(110), FulfillmentType: constants.FulfillmentTypeKafudaGPT,
			}
			quote, err := m.Store.Preview(pricing)
			require.NoError(t, err)
			require.True(t, quote.Eligible)
			pricing.Confirmed, pricing.QuoteID, pricing.IdempotencyKey = true, quote.QuoteID, "purchase"
			if tc.before {
				order(t, db, 21, 2, join.Now.Add(-time.Minute))
				_, err = m.Store.Preview(pricing)
				require.ErrorIs(t, err, cp.ErrRequote)
			}
			order(t, db, 13, 2, join.Now)
			require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("paid_at", nil).Error)
			err = db.Transaction(func(tx *gorm.DB) error { return m.Store.Reserve(tx, pricing, 13, 14) })
			if tc.before {
				require.ErrorIs(t, err, cp.ErrRequote)
				return
			}
			require.NoError(t, err)
			var member d.Member
			require.NoError(t, db.First(&member, "order_id=13").Error)
			require.Equal(t, tc.paid, member.RepeatBuyer)
			require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, 13, 2, join.Now) }))
			require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("paid_at", join.Now).Error)
			if tc.after {
				order(t, db, 21, 2, join.Now.Add(-time.Minute))
			}
			require.NoError(t, m.Store.Tick(join.Now.Add(25*time.Hour)))
			var group d.Group
			require.NoError(t, db.First(&group).Error)
			if tc.revised {
				require.Equal(t, 1, group.RuleVersion)
				require.Equal(t, "5", group.Rules.Member)
				require.False(t, group.Rules.ExistingUnpaid)
				require.False(t, group.Rules.ExistingPaid)
			}
			var credits []w.Transaction
			require.NoError(t, db.Order("user_id").Find(&credits).Error)
			if tc.after {
				require.Equal(t, "void", group.Status)
				require.Empty(t, credits)
				return
			}
			require.Equal(t, "rewarded", group.Status, group.Reason)
			require.Len(t, credits, 2)
			require.Equal(t, uint(2), credits[1].UserID)
			require.Equal(t, yuan(5).String(), credits[1].Amount.String())
		})
	}
}

func TestPreviewUnsavedQuefaRewards(t *testing.T) {
	m, db, _ := ready(t)
	require.NoError(t, db.Model(&p.Product{}).Where("id=7").Update("fulfillment_type", constants.FulfillmentTypeQuefaHosted).Error)
	require.NoError(t, db.Model(&p.ProductSKU{}).Where("id=8").Update("price_amount", yuan(661)).Error)
	require.NoError(t, db.Model(&pay.PaymentChannel{}).Where("id=9").Update("provider_type", constants.PaymentProviderQuefa).Error)
	m.Store.Catalog = func(_ *gorm.DB, sku uint) (int64, string, error) {
		require.Equal(t, uint(8), sku)
		return 60900, d.Platform, nil
	}
	// No draft, dates or translated copy are needed to try reward amounts.
	rules := app.PreviewRules{Budget: "140", Rules: d.Rules{
		Mode: d.Platform, ProductID: 7, SKUs: []uint{8}, Profit: "20", Leader: "40", Member: "12",
		Tiers: []d.Tier{
			{Size: 2, Leader: "40", Member: "12"},
			{Size: 3, Leader: "40", Member: "20"},
			{Size: 5, Leader: "60", Member: "20"},
		},
	}}
	preview := func() gs.M {
		raw, err := json.Marshal(app.Form{Preview: &rules})
		require.NoError(t, err)
		res, err := m.Handler.Service.Execute(app.Command{Admin: 11, Op: "preview", ID: "0"}, raw, true)
		require.NoError(t, err)
		body := res.Body.(gs.M)
		require.Equal(t, "140.00", body["reserve_per_group"])
		require.Equal(t, int64(1), body["max_groups"])
		return body["items"].([]gs.M)[0]
	}
	item := preview()
	require.Equal(t, "609.00", item["cost"])
	require.Equal(t, true, item["eligible"])
	outcomes := item["outcomes"].([]gs.M)
	require.Len(t, outcomes, 4)
	for i, expected := range [][3]string{
		{"52.00", "52.00", "26.00"}, {"80.00", "76.00", "25.33"},
		{"100.00", "108.00", "27.00"}, {"140.00", "120.00", "24.00"},
	} {
		require.Equal(t, i+2, outcomes[i]["size"])
		require.Equal(t, expected[0], outcomes[i]["total_reward"])
		require.Equal(t, expected[1], outcomes[i]["profit"])
		require.Equal(t, expected[2], outcomes[i]["average_profit"])
		require.Equal(t, "0.00", outcomes[i]["shortfall"])
	}
	rules.Tiers[1].Leader = "56.01"
	item = preview()
	require.Equal(t, false, item["eligible"])
	require.Equal(t, "MARGIN_LOW", item["reason"])
	trio := item["outcomes"].([]gs.M)[1]
	require.Equal(t, "20.00", trio["average_profit"])
	require.Equal(t, "0.01", trio["shortfall"], "rounded averages must not hide a profit shortfall")
	var count int64
	require.NoError(t, db.Model(&d.Campaign{}).Count(&count).Error)
	require.Zero(t, count)
}

func TestPreviewCannotOverrideSavedCampaignAtApproval(t *testing.T) {
	m, db, now := ready(t)
	saved := d.Campaign{
		ID: 1, Status: "draft", Version: 3, Budget: 2000, Reserved: 1000,
		Rules: d.Rules{ProductID: 7, SKUs: []uint{8}, Mode: "merchant", Leader: "5", Member: "5", Profit: "13.01"},
	}
	require.NoError(t, db.Create(&saved).Error)
	draft := app.PreviewRules{Rules: saved.Rules, Budget: "20"}
	draft.Profit = "13"
	cmd := app.Command{Op: "preview", Admin: 11, ID: "1", Now: now, Form: app.Form{
		CampaignID: 1, Preview: &draft, Version: 2, Reason: "submit",
	}}
	_, err := m.Store.Run(cmd)
	require.ErrorIs(t, err, d.ErrConflict)
	cmd.Form.Version++
	out, err := m.Store.Run(cmd)
	require.NoError(t, err)
	require.Equal(t, int64(1), out.Body.(gs.M)["max_groups"])
	require.Equal(t, true, out.Body.(gs.M)["items"].([]gs.M)[0]["eligible"])
	cmd.Op = "submit"
	_, err = m.Store.Run(cmd)
	require.ErrorIs(t, err, d.ErrEligibility)
	var current d.Campaign
	require.NoError(t, db.First(&current).Error)
	require.Equal(t, "draft", current.Status)
	require.Equal(t, "13.01", current.Rules.Profit)
}

func TestTieredCampaignUsesGroupProfitAndSettlesOnce(t *testing.T) {
	// Each order contributes ¥52 before rewards. A ¥60 leader reward is
	// affordable at five seats, but would fail a per-order leader check.
	const price, cost = 661, 609
	for _, tc := range []struct {
		name     string
		joined   uint
		refund   bool
		fourTier bool
		rewards  []int64
		spent    int64
	}{
		{"pair_at_expiry", 2, false, false, []int64{40, 12}, 5200},
		{"full", 5, false, false, []int64{60, 20, 20, 20, 20}, 14000},
		{"refund_drops_to_three_person_tier", 5, true, false, []int64{40, 20, 20, 20}, 10000},
		{"four_at_expiry", 4, false, true, []int64{53, 19, 19, 19}, 11000},
		{"refund_drops_to_four_person_tier", 5, true, true, []int64{53, 19, 19, 19}, 11000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, db, now := ready(t)
			require.NoError(t, db.Model(&p.ProductSKU{}).Where("id = ?", 8).Updates(map[string]any{
				"price_amount": yuan(price), "cost_price_amount": yuan(cost),
			}).Error)
			call := func(c app.Command, body any) app.Result {
				t.Helper()
				raw, err := json.Marshal(body)
				require.NoError(t, err)
				c.Key = c.Op
				out, err := m.Handler.Service.Execute(c, raw, true)
				require.NoError(t, err, c.Op)
				return out
			}
			call(app.Command{Op: "controls.update", Admin: 11}, gs.M{
				"enabled": true, "tiers_enabled": true, "payout_enabled": true, "reason": "enable tiers",
			})
			rules := d.Rules{
				Name: "Tiered", ProductID: 7, SKUs: []uint{8}, Mode: "merchant", Timezone: "Asia/Shanghai",
				OpenHours: 24, InviteHours: 24, ConfirmHours: 1, Monthly: 1,
				Terms: d.Text{"zh-CN": "A", "zh-TW": "B", "en-US": "C"}, Leader: "40", Member: "12", Profit: "20",
				Tiers: []d.Tier{
					{Size: 2, Leader: "40", Member: "12"},
					{Size: 3, Leader: "40", Member: "20"},
				},
			}
			if tc.fourTier {
				rules.Tiers = append(rules.Tiers, d.Tier{Size: 4, Leader: "53", Member: "19"})
			}
			rules.Tiers = append(rules.Tiers, d.Tier{Size: 5, Leader: "60", Member: "20"})
			call(app.Command{Op: "save", Admin: 11}, app.Form{
				Rules: rules, StartsAt: now.Add(-4 * time.Hour), EndsAt: now.Add(72 * time.Hour), Budget: "140", Reason: "tiered",
			})
			preview := call(app.Command{Op: "preview", ID: "1", Admin: 11}, app.Form{Version: 1}).Body.(gs.M)
			require.Equal(t, "140.00", preview["reserve_per_group"])
			require.Equal(t, true, preview["items"].([]gs.M)[0]["eligible"])
			call(app.Command{Op: "submit", Admin: 11}, app.Form{Version: 1, CampaignID: 1, Reason: "submit"})
			call(app.Command{Op: "decide", ID: "1", Admin: 12}, app.Form{Version: 2, Approve: true, Reason: "approve"})
			call(app.Command{Op: "status", ID: "1", Admin: 11}, app.Form{Version: 3, Status: "active", Reason: "publish"})

			pricedOrder(t, db, 11, 1, now.Add(-time.Hour), price, cost)
			group := call(app.Command{Op: "create", User: 1}, app.Form{OrderNo: "TEST11", CampaignID: 1, RuleVersion: 1}).Body.(gs.M)
			var campaign d.Campaign
			require.NoError(t, db.First(&campaign).Error)
			require.Equal(t, int64(14000), campaign.Reserved)
			for uid := uint(2); uid <= tc.joined; uid++ {
				invite := call(app.Command{Op: "resolve"}, gs.M{"token": group["share_token"], "select": true})
				require.NoError(t, db.Create(&u.User{ID: uid, Email: fmt.Sprintf("member%d@example.invalid", uid), Status: "active"}).Error)
				require.NoError(t, m.Store.BindRegistration(invite.Cookie, uid))
				accepted := call(app.Command{Op: "accept", User: uid}, gs.M{"id": group["id"]}).Body.(gs.M)
				pricing := cp.Pricing{
					Selection: cp.Selection{Intent: accepted["intent"].(string), ChannelID: 9},
					ProductID: 7, SKUID: 8, UserID: uid, Currency: "CNY", Mode: "agent_collect",
					Total: yuan(price), Goods: yuan(price), Cost: yuan(cost), FulfillmentType: constants.FulfillmentTypeKafudaGPT,
				}
				quote, err := m.Store.Preview(pricing)
				require.NoError(t, err)
				require.True(t, quote.Eligible)
				pricing.Confirmed, pricing.QuoteID, pricing.IdempotencyKey = true, quote.QuoteID, pricing.Intent
				id, paid := uid*10, time.Now().UTC()
				pricedOrder(t, db, id, uid, paid, price, cost)
				require.NoError(t, db.Model(&o.Order{}).Where("id = ?", id).Update("paid_at", nil).Error)
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Reserve(tx, pricing, id, id+1) }))
				require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, id, uid, paid) }))
				require.NoError(t, db.Model(&o.Order{}).Where("id = ?", id).Update("paid_at", paid).Error)
			}
			require.NoError(t, m.Store.Tick(now.Add(2*time.Hour)))
			var count int64
			require.NoError(t, db.Model(&w.Transaction{}).Count(&count).Error)
			require.Zero(t, count, "wait for the invitation window to close before selecting a reward tier")
			if tc.refund {
				require.NoError(t, db.Model(&o.Order{}).Where("id = ?", tc.joined*10).Update("status", "refunded").Error)
			}
			require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
			require.NoError(t, m.Store.Tick(now.Add(50*time.Hour)))
			require.NoError(t, db.First(&campaign).Error)
			require.Zero(t, campaign.Reserved)
			require.Equal(t, tc.spent, campaign.Spent)
			var credits []w.Transaction
			require.NoError(t, db.Order("user_id").Find(&credits).Error)
			require.Len(t, credits, len(tc.rewards))
			for i, reward := range tc.rewards {
				require.Equal(t, uint(i+1), credits[i].UserID)
				require.Equal(t, "group_buy_reward", credits[i].Type)
				require.Equal(t, yuan(reward).String(), credits[i].Amount.String())
			}
		})
	}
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

func orderReactivations(t *testing.T, m *Module, now time.Time) []gs.M {
	t.Helper()
	out, err := m.Store.Run(app.Command{Admin: 20, Op: "reactivations", Now: now, Query: map[string]string{"order_ids": "11,12,13,999"}})
	require.NoError(t, err)
	return out.Body.(gs.M)["items"].([]gs.M)
}

func TestReactivateSoloGroupUsesPublishedRulesOnce(t *testing.T) {
	m, db, join := existingBuyerGroup(t, true, false)
	_, err := m.Store.Run(app.Command{Op: "visibility", User: 1, ID: join.ID, Now: join.Now, Form: app.Form{Visible: true}})
	require.NoError(t, err)
	accepted, err := m.Store.Run(join)
	require.NoError(t, err)
	intent := accepted.Body.(gs.M)["intent"].(string)
	p := cp.Pricing{Selection: cp.Selection{Intent: intent, ChannelID: 9}, ProductID: 7, SKUID: 8, UserID: 2, Total: yuan(128), Goods: yuan(128), Cost: yuan(110), Currency: "CNY", Mode: "agent_collect", FulfillmentType: constants.FulfillmentTypeKafudaGPT}
	before, err := m.Store.Preview(p)
	require.NoError(t, err)
	var a d.Campaign
	require.NoError(t, db.First(&a).Error)
	f := app.Form{Version: a.Version, CampaignID: a.ID, Rules: a.Rules, StartsAt: a.StartsAt, EndsAt: a.EndsAt, Budget: "23", Reason: "change rewards", Approve: true, Status: "active"}
	f.Name, f.Leader, f.Member, f.InviteHours, f.ExistingPaid = "Updated", "7", "6", 48, true
	for _, op := range []string{"edit", "submit", "decide", "status"} {
		require.Empty(t, orderReactivations(t, m, join.Now), "current, draft and unapproved rules cannot be used")
		admin := uint(11)
		if op == "decide" {
			admin = 12
		}
		_, err := m.Store.Run(app.Command{Op: op, Admin: admin, ID: "1", Now: join.Now, Key: op, Digest: app.Hash(op), Form: f})
		require.NoError(t, err)
		f.Version++
	}
	rows := orderReactivations(t, m, join.Now)
	require.Len(t, rows, 1)
	row := rows[0]
	require.Equal(t, uint(11), row["order_id"])
	require.Equal(t, join.ID, row["group_id"])
	require.Equal(t, "10.00", row["previous_reserved"])
	require.Equal(t, "13.00", row["reserve_per_group"])
	require.Equal(t, "7.00", row["leader_reward"])
	require.Equal(t, true, row["allow_existing_paid"])
	require.Equal(t, true, row["public"])
	require.Equal(t, 1, row["previous_rule_version"])
	require.Equal(t, 5, row["rule_version"])
	payload := gs.M{"order_no": "TEST11", "group_id": join.ID, "campaign_id": 1, "version": row["version"], "rule_version": row["rule_version"], "reason": "customer request", "leader_reward": "999"}
	raw, err := json.Marshal(payload)
	require.NoError(t, err)
	cmd := app.Command{Op: "reactivate", Admin: 20, Key: "restart-once"}
	// Other groups could have consumed the remaining budget after preview.
	require.NoError(t, db.Model(&a).Update("budget", 1299).Error)
	_, err = m.Handler.Service.Execute(cmd, raw, true)
	require.ErrorIs(t, err, d.ErrReactivationBudget)
	require.Len(t, orderReactivations(t, m, join.Now), 1)
	_, err = m.Store.Preview(p)
	require.NoError(t, err)
	require.NoError(t, db.Model(&a).Update("budget", 1300).Error)
	out, err := m.Handler.Service.Execute(cmd, raw, true)
	require.NoError(t, err)
	replayed, err := m.Handler.Service.Execute(cmd, raw, true)
	require.NoError(t, err)
	require.Equal(t, out.Body, replayed.Body)
	cmd.Key = "different-request"
	_, err = m.Handler.Service.Execute(cmd, raw, true)
	require.ErrorIs(t, err, d.ErrConflict)
	require.Empty(t, orderReactivations(t, m, join.Now))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, join.ID, g.ID)
	require.True(t, g.Public)
	require.Equal(t, 5, g.RuleVersion)
	require.Equal(t, int64(1300), g.Reserved)
	require.WithinDuration(t, time.Now().Add(48*time.Hour), g.ExpiresAt, 5*time.Second)
	require.NoError(t, db.First(&a).Error)
	require.Equal(t, g.Reserved, a.Reserved)
	require.Zero(t, a.Spent)
	var leader d.Member
	require.NoError(t, db.First(&leader).Error)
	require.Equal(t, int64(700), leader.Reward)
	var events []d.Event
	require.NoError(t, db.Where("action=?", "reactivate").Find(&events).Error)
	require.Len(t, events, 1)
	require.Equal(t, cmd.Admin, events[0].AdminID)
	require.Contains(t, events[0].Reason, "customer request")
	view, err := m.Store.Run(app.Command{Op: "resolve", Now: join.Now, Form: app.Form{Token: join.Form.Token}})
	require.NoError(t, err)
	require.Equal(t, "Updated", view.Body.(gs.M)["offer"].(gs.M)["name"])
	_, err = m.Store.Preview(p)
	require.ErrorIs(t, err, cp.ErrRequote)
	accept := func(version int) error {
		input, err := json.Marshal(gs.M{"id": join.ID, "token": join.Form.Token, "rule_version": version})
		require.NoError(t, err)
		_, err = m.Handler.Service.Execute(app.Command{Op: "accept", User: 2, Key: "reconfirm"}, input, true)
		return err
	}
	require.ErrorIs(t, accept(1), d.ErrConflict)
	require.NoError(t, accept(5))
	after, err := m.Store.Preview(p)
	require.NoError(t, err)
	require.Equal(t, 5, after.RuleVersion)
	p.Confirmed, p.QuoteID, p.IdempotencyKey = true, before.QuoteID, "order"
	order(t, db, 13, 2, join.Now)
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("paid_at", nil).Error)
	require.ErrorIs(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Reserve(tx, p, 13, 14) }), cp.ErrRequote)
	p.QuoteID = after.QuoteID
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Reserve(tx, p, 13, 14) }))
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, 13, 2, join.Now) }))
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("paid_at", join.Now).Error)
	require.NoError(t, m.Store.Tick(join.Now.Add(2*time.Hour)))
	require.NoError(t, db.First(&a).Error)
	require.Zero(t, a.Reserved)
	require.Equal(t, int64(1300), a.Spent)
}

func TestReactivateExpiredLeaderAfterOriginalOpeningWindow(t *testing.T) {
	m, db, join := existingBuyerGroup(t, false, false)
	now := join.Now.Add(25 * time.Hour)
	require.NoError(t, m.Store.Tick(now))
	rows := orderReactivations(t, m, now)
	require.Len(t, rows, 1)
	require.Equal(t, "0.00", rows[0]["previous_reserved"])
	c := app.Command{Admin: 20, Op: "reactivate", Key: "expired", Digest: app.Hash("expired"), Now: now,
		Form: app.Form{OrderNo: "TEST11", GroupID: join.ID, Version: rows[0]["version"].(int), CampaignID: 1, RuleVersion: 1, Reason: "retry"}}
	_, err := m.Store.Run(c)
	require.NoError(t, err)
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "open", g.Status)
	require.Equal(t, now.Add(24*time.Hour), g.ExpiresAt)
	require.False(t, g.Public)
	require.Equal(t, int64(1000), g.Reserved)
	require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
	var a d.Campaign
	require.NoError(t, db.First(&a).Error)
	require.Zero(t, a.Reserved)
	require.Zero(t, a.Spent)
}

func TestReactivateRechecksLeaderAndPreservesInvitationSource(t *testing.T) {
	m, db, join := existingBuyerGroup(t, true, false)
	_, err := m.Store.Run(app.Command{Op: "visibility", User: 1, ID: join.ID, Now: join.Now, Form: app.Form{Visible: true}})
	require.NoError(t, err)
	public := join
	public.Form = app.Form{Visible: true}
	accepted, err := m.Store.Run(public)
	require.NoError(t, err)
	var a d.Campaign
	require.NoError(t, db.First(&a).Error)
	a.RuleVersion, a.Rules.Public, a.Rules.Member = 2, false, "3"
	require.NoError(t, db.Save(&a).Error)
	rows := orderReactivations(t, m, join.Now)
	require.Len(t, rows, 1)
	require.Equal(t, false, rows[0]["public"])
	now := join.Now.Add(2 * time.Minute)
	require.NoError(t, m.Store.Tick(now))
	cmd := app.Command{Admin: 20, Op: "reactivate", Key: "reopen", Digest: app.Hash("reopen"), Now: now,
		Form: app.Form{OrderNo: "TEST11", GroupID: join.ID, Version: rows[0]["version"].(int), CampaignID: 1, RuleVersion: 2, Reason: "retry"}}
	for _, change := range []func(*app.Command){
		func(c *app.Command) { c.Admin = 0 },
		func(c *app.Command) { c.Form.Reason = " " },
		func(c *app.Command) { c.Form.OrderNo = "TEST12" },
		func(c *app.Command) { c.Form.CampaignID++ },
		func(c *app.Command) { c.Form.RuleVersion++ },
	} {
		bad := cmd
		change(&bad)
		_, err = m.Store.Run(bad)
		require.Error(t, err)
	}
	require.NoError(t, db.Model(&o.Order{}).Where("id=12").Update("status", "refunded").Error)
	_, err = m.Store.Run(cmd)
	require.ErrorIs(t, err, d.ErrEligibility)
	require.NoError(t, db.Model(&o.Order{}).Where("id=12").Update("status", "completed").Error)
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("frozen", true).Error)
	require.Empty(t, orderReactivations(t, m, now))
	_, err = m.Store.Run(cmd)
	require.ErrorIs(t, err, d.ErrEligibility)
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("frozen", false).Error)
	_, err = m.Store.Run(cmd)
	require.NoError(t, err)
	require.NoError(t, db.First(&a).Error)
	require.Equal(t, int64(800), a.Reserved)
	join.Key, join.Digest, join.Now = "retry", app.Hash("retry"), now
	for _, token := range []string{"", join.Form.Token + "x"} {
		bad := join
		bad.Form.Token = token
		_, err = m.Store.Run(bad)
		require.ErrorIs(t, err, d.ErrUnavailable)
	}
	out, err := m.Store.Run(join)
	require.NoError(t, err)
	require.Equal(t, accepted.Body.(gs.M)["intent"], out.Body.(gs.M)["intent"])
	var in d.Intent
	require.NoError(t, db.Where("id=?", out.Body.(gs.M)["intent"]).Take(&in).Error)
	require.True(t, in.Public)
	require.Zero(t, in.ProfileID)
}

func TestReactivateRejectsOccupiedOrSettlingGroup(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, db.Model(&d.Campaign{}).Where("id=1").Update("rule_version", 5).Error)
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	c := app.Command{Admin: 20, Op: "reactivate", Key: "blocked", Digest: app.Hash("blocked"), Now: now,
		Form: app.Form{OrderNo: "TEST11", GroupID: g.ID, Version: g.Version, CampaignID: 1, RuleVersion: 5, Reason: "retry"}}
	for _, state := range []string{"open", "reserved", "payment_verifying", "awaiting_delivery", "confirming", "review", "rewarded", "void"} {
		// A stale counter must never conceal an actual member.
		require.NoError(t, db.Model(&g).Updates(map[string]any{"status": state, "count": 1}).Error)
		require.Empty(t, orderReactivations(t, m, now))
		_, err := m.Store.Run(c)
		require.ErrorIs(t, err, d.ErrEligibility)
	}
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, 1, g.RuleVersion)
	require.Equal(t, int64(1000), g.Reserved)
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

func TestGroupProfitIncludesMerchantFeesAndLeaderCommission(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	// ¥36 gross − ¥10 rewards − ¥4 commission − ¥6.01 payment fee = ¥15.99.
	require.NoError(t, db.Create(&af.Commission{OrderID: 11, CommissionAmount: yuan(4), Status: constants.AffiliateCommissionStatusAvailable}).Error)
	require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=13").Updates(map[string]any{
		"fee_policy": constants.PaymentFeePolicyMerchantAbsorbed, "fee_amount": "6.01",
	}).Error)
	require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "MARGIN_LOW", g.Reason)
	require.Equal(t, "review", g.Status)
	require.Zero(t, g.Spent)
	var n int64
	require.NoError(t, db.Model(&w.Transaction{}).Count(&n).Error)
	require.Zero(t, n)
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
	oneHundredBuyersOnlyOneSlot(t, m, db, now)
}

// Use an explicitly configured test database only. Each independent
// connection uses a freshly created schema; no production tables are touched.
func TestPostgresGroupBuyConcurrentSeats(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN not set")
	}
	cfg, err := pgx.ParseConfig(dsn)
	require.NoError(t, err)
	admin := stdlib.OpenDB(*cfg)
	defer admin.Close()
	schema := fmt.Sprintf("gb_test_concurrent_%d", time.Now().UnixNano())
	_, err = admin.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	defer func() { _, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE"); require.NoError(t, err) }()
	cfg.RuntimeParams["search_path"] = schema
	conn := stdlib.OpenDB(*cfg)
	defer conn.Close()
	conn.SetMaxOpenConns(16)
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	require.NoError(t, err)
	var current string
	require.NoError(t, db.Raw("SELECT current_schema()").Scan(&current).Error)
	require.Equal(t, schema, current)
	m, db, now := fixture(t, db)
	oneHundredBuyersOnlyOneSlot(t, m, db, now)
}

func oneHundredBuyersOnlyOneSlot(t *testing.T, m *Module, db *gorm.DB, now time.Time) {
	t.Helper()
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

func TestMerchantCanceledPaymentReleasesVerifiedSeat(t *testing.T) {
	for _, confirmed := range []bool{true, false} {
		t.Run(fmt.Sprint(confirmed), func(t *testing.T) {
			m, db, now := ready(t)
			reserve(t, m, db, now)
			require.NoError(t, db.Model(&o.Order{}).Where("id IN ?", []uint{13, 14}).Updates(map[string]any{"paid_at": nil, "status": "canceled"}).Error)
			at := now.Add(time.Minute)
			updates := map[string]any{"paid_at": nil, "status": "expired", "expired_at": at, "callback_at": nil}
			if confirmed {
				updates["callback_at"] = at
			}
			require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Updates(updates).Error)
			require.NoError(t, m.Store.Tick(now.Add(50*time.Hour)))
			var g d.Group
			require.NoError(t, db.First(&g).Error)
			if !confirmed {
				require.Equal(t, "review", g.Status)
				require.Equal(t, "PAYMENT_VERIFYING", g.Reason)
				require.Equal(t, int64(1000), g.Reserved)
				// Financial review must not falsely report that uncertain funds were voided.
				c := app.Command{Op: "case", Admin: 10, Key: "case", Digest: "a", Now: now.Add(51 * time.Hour), Form: app.Form{GroupID: g.ID, Reason: "check gateway"}}
				_, err := m.Store.Run(c)
				require.NoError(t, err)
				c.Op = "resolve.case"
				c.ID = g.ID
				c.Admin = 11
				c.Finance = true
				c.Key = "void"
				c.Digest = "b"
				c.Form.Action = "void"
				_, err = m.Store.Run(c)
				require.ErrorIs(t, err, d.ErrReview)
				require.NoError(t, db.First(&g).Error)
				require.Equal(t, uint(10), g.CaseBy)
				// A confirmed terminal callback permits the second reviewer to finish.
				require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Update("callback_at", at).Error)
				_, err = m.Store.Run(c)
				require.NoError(t, err)
				require.NoError(t, db.First(&g).Error)
				require.Equal(t, "void", g.Status)
			} else {
				require.Equal(t, "expired", g.Status)
			}
			require.Equal(t, 1, g.Count)
			require.Zero(t, g.Reserved)
			var campaign d.Campaign
			require.NoError(t, db.First(&campaign).Error)
			require.Zero(t, campaign.Reserved)
			var released d.Member
			require.NoError(t, db.Where("order_id=?", 13).Take(&released).Error)
			require.Equal(t, "released", released.Status)
		})
	}
}

func TestReleasedUnpaidBuyerCanRejoinWithoutReusingIntent(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, db.Model(&o.Order{}).Where("id IN ?", []uint{13, 14}).Updates(map[string]any{"paid_at": nil, "status": "canceled"}).Error)
	require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Updates(map[string]any{"paid_at": nil, "status": "failed", "callback_at": now.Add(time.Minute)}).Error)
	var prior d.Intent
	require.NoError(t, db.Where("user_id=?", 2).Take(&prior).Error)
	require.NoError(t, m.Store.Tick(now.Add(2*time.Minute)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "open", g.Status)
	require.Equal(t, 1, g.Count)
	view, err := m.Store.Run(app.Command{Op: "mine.get", ID: g.ID, User: 2, Now: now.Add(3 * time.Minute)})
	require.NoError(t, err)
	require.NotContains(t, view.Body, "order_no")
	out, err := m.Store.Run(app.Command{Op: "accept", ID: g.ID, User: 2, Now: now.Add(3 * time.Minute), Key: "retry", Digest: "retry"})
	require.NoError(t, err)
	intent := out.Body.(gs.M)["intent"].(string)
	require.NotEqual(t, prior.ID, intent)
	var next d.Intent
	require.NoError(t, db.Where("id=?", intent).Take(&next).Error)
	require.Zero(t, next.OrderID)
	require.Equal(t, prior.ExistingUser, next.ExistingUser)
	require.Equal(t, prior.ProfileID, next.ProfileID)
	require.NoError(t, db.Where("id=?", prior.ID).Take(&prior).Error)
	require.Equal(t, uint(13), prior.OrderID)
	p := cp.Pricing{Selection: cp.Selection{Intent: intent, ChannelID: 9}, ProductID: 7, SKUID: 8, UserID: 2, Total: yuan(128), Goods: yuan(128), Cost: yuan(110), Currency: "CNY", Mode: "agent_collect", FulfillmentType: constants.FulfillmentTypeKafudaGPT}
	quote, err := m.Store.Preview(p)
	require.NoError(t, err)
	require.True(t, quote.Eligible)
	// A delayed replay still refers to the old order; mismatched input is rejected.
	sel := cp.Selection{Intent: prior.ID, IdempotencyKey: "another-key", Fingerprint: "test"}
	id, err := m.Store.FindCreated(2, sel)
	require.NoError(t, err)
	require.Equal(t, uint(13), id)
	sel.Fingerprint = "changed"
	_, err = m.Store.FindCreated(2, sel)
	require.ErrorIs(t, err, cp.ErrRequote)
}

func TestMerchantPaymentUsesVerifiedClock(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	actual, recorded := now.Add(23*time.Hour+59*time.Minute), now.Add(24*time.Hour+time.Minute)
	delivered := recorded.Add(time.Minute)
	require.NoError(t, db.Model(&o.Order{}).Where("id IN ?", []uint{13, 14}).Update("paid_at", recorded).Error)
	require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Updates(map[string]any{"paid_at": actual, "provider_paid_at": actual}).Error)
	require.NoError(t, db.Model(&f.Fulfillment{}).Where("order_id=?", 14).Update("delivered_at", delivered).Error)
	require.NoError(t, m.Store.Tick(now.Add(26*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "confirming", g.Status)
	require.NoError(t, m.Store.Tick(now.Add(49*time.Hour)))
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "rewarded", g.Status)
	require.Equal(t, int64(1000), g.Spent)
}

func TestPostRewardDiscrepancyCanBeClosedWithoutDebitingWallet(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Update("status", "refunded").Error)
	require.NoError(t, m.Store.Tick(now.Add(50*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "POST_REWARD_DIFFERENCE", g.Reason)
	c := app.Command{Op: "case", Admin: 10, Key: "case", Digest: "a", Now: now.Add(51 * time.Hour), Form: app.Form{GroupID: g.ID, Reason: "review loss"}}
	_, err := m.Store.Run(c)
	require.NoError(t, err)
	c.Op = "resolve.case"
	c.ID = g.ID
	c.Finance = true
	c.Key = "close"
	c.Digest = "b"
	c.Form.Action = "close_loss"
	_, err = m.Store.Run(c)
	require.ErrorIs(t, err, d.ErrConflict)
	c.Admin = 11
	_, err = m.Store.Run(c)
	require.NoError(t, err)
	_, err = m.Store.Run(c)
	require.NoError(t, err)
	require.NoError(t, m.Store.Tick(now.Add(100*time.Hour)))
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "review_closed", g.Status)
	require.Equal(t, int64(1000), g.Spent)
	require.Zero(t, g.CaseBy)
	var rows []w.Transaction
	require.NoError(t, db.Find(&rows).Error)
	require.Len(t, rows, 2)
	var campaign d.Campaign
	require.NoError(t, db.First(&campaign).Error)
	require.Equal(t, int64(1000), campaign.Spent)
}

func TestEarlierVerifiedPaymentRechecksFirstPurchaseAfterReward(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
	earlier, recorded := now.Add(-time.Hour), now.Add(time.Hour)
	require.NoError(t, db.Create(&o.Order{ID: 89, OrderNo: "delayed-previous", UserID: 2, Status: "paid", PaidAt: &recorded, TotalAmount: yuan(1)}).Error)
	require.NoError(t, db.Create(&pay.Payment{OrderID: 89, Status: "success", Amount: yuan(1), Currency: "CNY", PaidAt: &earlier, ProviderPaidAt: &earlier}).Error)
	require.NoError(t, m.Store.Tick(now.Add(50*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "review", g.Status)
	require.Equal(t, "POST_REWARD_DIFFERENCE", g.Reason)
	require.Equal(t, int64(1000), g.Spent)
}

func TestEmergencyFreezeBlocksNewDispatch(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, db.Model(&d.Member{}).Where("order_id=?", 13).Updates(map[string]any{"dispatched_at": nil, "payment_id": 0, "status": "reserved"}).Error)
	require.NoError(t, db.Model(&d.Group{}).Where("id IS NOT NULL").Update("status", "reserved").Error)
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("frozen", true).Error)
	frozen, err := m.Store.Frozen(nil, 13)
	require.NoError(t, err)
	require.True(t, frozen.Verifying)
	err = db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, 13, 2, now) })
	require.ErrorIs(t, err, cp.ErrVerifying)
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("frozen", false).Error)
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, 13, 2, now) }))
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("frozen", true).Error)
	frozen, err = m.Store.Frozen(nil, 13)
	require.NoError(t, err)
	require.Equal(t, uint(2), frozen.PaymentID)
	require.False(t, frozen.Verifying)
}

func TestOverduePaidDeliveryNeedsReview(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, db.Model(&o.Order{}).Where("id IN ?", []uint{13, 14}).Update("status", "paid").Error)
	require.NoError(t, m.Store.Tick(now.Add(26*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "awaiting_delivery", g.Status)
	require.NoError(t, m.Store.Tick(now.Add(9*24*time.Hour)))
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "review", g.Status)
	require.Equal(t, "DELIVERY_TIMEOUT", g.Reason)
	require.Equal(t, int64(1000), g.Reserved)
}

func TestLateUnknownMerchantClockWaitsForEvidence(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	actual, recorded := now.Add(23*time.Hour+59*time.Minute), now.Add(24*time.Hour+time.Minute)
	delivered := recorded.Add(time.Minute)
	require.NoError(t, db.Model(&o.Order{}).Where("id IN ?", []uint{13, 14}).Update("paid_at", recorded).Error)
	require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Updates(map[string]any{"paid_at": recorded, "provider_paid_at": nil}).Error)
	require.NoError(t, db.Model(&f.Fulfillment{}).Where("order_id=?", 14).Update("delivered_at", delivered).Error)
	require.NoError(t, m.Store.Tick(now.Add(26*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "review", g.Status)
	require.Equal(t, "PAYMENT_VERIFYING", g.Reason)
	require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Update("provider_paid_at", actual).Error)
	require.NoError(t, m.Store.Tick(now.Add(49*time.Hour)))
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "rewarded", g.Status)
	require.Equal(t, int64(1000), g.Spent)
}

func TestIndependentInvoicePaymentDoesNotDisqualifyGroup(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, db.Create(&pay.Payment{OrderID: 13, InvoiceReissueNo: "invoice-reissue", Status: "success", Amount: yuan(2), Currency: "CNY", PaidAt: &now}).Error)
	require.NoError(t, m.Store.Tick(now.Add(25*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "rewarded", g.Status)
	require.Equal(t, int64(1000), g.Spent)
}

func TestIndependentFinanceCanCloseCanceledUnpaidWithoutCallback(t *testing.T) {
	m, db, now := ready(t)
	reserve(t, m, db, now)
	require.NoError(t, db.Model(&o.Order{}).Where("id IN ?", []uint{13, 14}).Updates(map[string]any{"paid_at": nil, "status": "canceled"}).Error)
	require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Updates(map[string]any{"paid_at": nil, "status": "expired", "expired_at": now.Add(time.Minute), "callback_at": nil}).Error)
	require.NoError(t, m.Store.Tick(now.Add(50*time.Hour)))
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "PAYMENT_VERIFYING", g.Reason)
	c := app.Command{Op: "case", Admin: 10, Key: "case", Digest: "a", Now: now.Add(51 * time.Hour), Form: app.Form{GroupID: g.ID, Reason: "gateway inquiry"}}
	_, err := m.Store.Run(c)
	require.NoError(t, err)
	c.Op = "resolve.case"
	c.ID = g.ID
	c.Finance = true
	c.Key = "close"
	c.Digest = "b"
	c.Form.Action = "close_unpaid"
	c.Form.Reason = "independently verified unpaid and closed"
	_, err = m.Store.Run(c)
	require.ErrorIs(t, err, d.ErrConflict)
	c.Admin = 11
	// Even a finance approval cannot override receipt evidence.
	require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Update("status", "success").Error)
	_, err = m.Store.Run(c)
	require.ErrorIs(t, err, d.ErrReview)
	require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=?", 13).Update("status", "expired").Error)
	_, err = m.Store.Run(c)
	require.NoError(t, err)
	require.NoError(t, db.First(&g).Error)
	require.Equal(t, "void", g.Status)
	require.Zero(t, g.Reserved)
	require.Equal(t, 1, g.Count)
}
