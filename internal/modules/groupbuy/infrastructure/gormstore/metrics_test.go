package gormstore

import (
	"testing"
	"time"

	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/stretchr/testify/require"
)

// Build the read projections, leaving the optional Quefa plugin uninstalled.
func metricFixture(t *testing.T) (*Store, time.Time) {
	t.Helper()
	start := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	s := noticeStore(t, start)
	db := s.DB
	for _, ddl := range []string{
		"CREATE TABLE orders (id INTEGER PRIMARY KEY, user_id INTEGER, parent_id INTEGER, reseller_id INTEGER, affiliate_profile_id INTEGER, status TEXT, currency TEXT DEFAULT 'CNY', paid_at DATETIME, deleted_at DATETIME, total_amount NUMERIC DEFAULT 128, invoice_fee_amount NUMERIC DEFAULT 0, online_paid_amount NUMERIC DEFAULT 128, refunded_amount NUMERIC DEFAULT 0)",
		"CREATE TABLE order_items (order_id INTEGER, cost_price NUMERIC, quantity INTEGER, deleted_at DATETIME)",
		"CREATE TABLE affiliate_profiles (id INTEGER PRIMARY KEY, user_id INTEGER)",
		"CREATE TABLE affiliate_commissions (order_id INTEGER, commission_amount NUMERIC, status TEXT)",
		"CREATE TABLE wallet_transactions (reference TEXT, user_id INTEGER, order_id INTEGER, type TEXT, direction TEXT, currency TEXT, amount NUMERIC, deleted_at DATETIME)",
		"CREATE TABLE payments (order_id INTEGER, fee_policy TEXT, fee_amount NUMERIC, status TEXT, exception_code TEXT DEFAULT '', deleted_at DATETIME)",
	} {
		require.NoError(t, db.Exec(ddl).Error)
	}
	require.NoError(t, db.Create(&d.Campaign{ID: 1, StartsAt: start, EndsAt: start.Add(5 * 24 * time.Hour)}).Error)
	require.NoError(t, db.Create(&d.Group{ID: "campaign", CampaignID: 1, LeaderID: 10, Status: "confirming", Count: 3}).Error)
	for uid, actions := range map[uint][]string{10: {"eligible", "exposed", "copy", "poster"}, 11: {"eligible"}, 20: {"control"}, 21: {"control"}} {
		for _, action := range actions {
			require.NoError(t, db.Create(&d.Observation{CampaignID: 1, UserID: uid, Action: action, CreatedAt: start}).Error)
		}
	}
	for i, uid := range []uint{100, 100, 150, 0} {
		id := []string{"a", "b", "c", "d"}[i]
		require.NoError(t, db.Create(&d.Intent{ID: id, Digest: id, GroupID: "campaign", UserID: uid}).Error)
	}
	at := start.Add(time.Hour)
	for _, m := range []d.Member{
		{OrderID: 98, Role: "leader", UserID: 10, WalletRef: "r1", Reward: 500},
		{OrderID: 1000, Role: "member", UserID: 100, WalletRef: "r2", Reward: 500, DeliveredAt: &at},
		{OrderID: 1500, Role: "member", UserID: 150, WalletRef: "wrong", Reward: 500},
	} {
		m.GroupID = "campaign"
		require.NoError(t, db.Create(&m).Error)
	}
	require.NoError(t, db.Exec("INSERT INTO wallet_transactions(reference,user_id,order_id,type,direction,currency,amount) VALUES ('r1',10,98,'group_buy_reward','in','CNY',5),('r2',100,1000,'group_buy_reward','in','CNY',5),('wrong',150,1500,'group_buy_reward','in','CNY',4.99)").Error)
	require.NoError(t, db.Exec("INSERT INTO affiliate_profiles(id,user_id) VALUES (1,10),(2,11),(3,20)").Error)
	for _, r := range []struct {
		id, uid, profile, days int
		status                 string
	}{
		{1000, 100, 1, 0, "completed"}, {1001, 100, 1, 1, "completed"}, {1002, 100, 1, 2, "completed"},
		{1100, 110, 2, 0, "completed"}, {1101, 110, 2, 8, "completed"},
		{1200, 120, 3, 0, "delivered"},
		{1300, 130, 0, -1, "refunded"}, {1301, 130, 1, 1, "completed"},
		{1400, 140, 3, 7, "completed"}, {1500, 150, 1, 0, "refunded"},
		{1600, 10, 1, 0, "completed"}, {1700, 170, 1, 0, "paid"},
	} {
		require.NoError(t, db.Exec("INSERT INTO orders(id,user_id,affiliate_profile_id,paid_at,status) VALUES(?,?,?,?,?)", r.id, r.uid, r.profile, at.Add(time.Duration(r.days)*24*time.Hour), r.status).Error)
	}
	require.NoError(t, db.Exec("UPDATE orders SET deleted_at=? WHERE id=1300", at).Error)
	require.NoError(t, db.Exec("INSERT INTO orders(id,user_id,parent_id,status) VALUES (1010,100,1000,'completed')").Error)
	require.NoError(t, db.Exec("INSERT INTO order_items(order_id,cost_price,quantity) VALUES (1010,110,1),(1100,110,1),(1200,110,1)").Error)
	require.NoError(t, db.Exec("INSERT INTO payments(order_id,fee_policy,fee_amount,status) VALUES (1000,'merchant_absorbed',1.28,'success'),(1100,'merchant_absorbed',1.28,'success'),(1200,'merchant_absorbed',1.28,'success')").Error)
	require.NoError(t, db.Exec("INSERT INTO affiliate_commissions(order_id,commission_amount,status) VALUES (1100,1.28,'available'),(1200,1.28,'available'),(1000,9.99,'rejected')").Error)
	return s, start
}

func TestMetricsDeduplicatesCohortsAndMatchesWalletReceipts(t *testing.T) {
	s, start := metricFixture(t)
	cmd := app.Command{ID: "1", Now: start.Add(40 * 24 * time.Hour)}
	result, err := s.metrics(s.DB, cmd)
	require.NoError(t, err)
	out := result.Body.(M)
	for key, n := range map[string]int{"eligible": 2, "control": 2, "opened": 1, "confirming": 1, "exposed": 1, "shared": 1, "visitors": 3, "registered": 2, "paid": 2, "delivered": 1, "refunded": 1, "rewarded": 2, "attributed": 2, "control_attributed": 1, "repeat_7d": 1, "repeat_30d": 2} {
		require.EqualValues(t, n, out[key], key)
	}
	require.Equal(t, "10.00", out["spent"])
	require.Equal(t, "50.00", out["lift_per_100"])
	require.Equal(t, "10.00", out["acquisition_cost"])
	require.Equal(t, "6.72", out["contribution"])
	require.NoError(t, s.DB.Exec("UPDATE orders SET refunded_amount=1 WHERE id=1100").Error)
	result, err = s.metrics(s.DB, cmd)
	require.NoError(t, err)
	require.Equal(t, "0.00", result.Body.(M)["lift_per_100"])
	require.Nil(t, result.Body.(M)["acquisition_cost"])
	require.NoError(t, s.DB.Where("action='control'").Delete(&d.Observation{}).Error)
	result, err = s.metrics(s.DB, cmd)
	require.NoError(t, err)
	require.Nil(t, result.Body.(M)["lift_per_100"])
	require.Nil(t, result.Body.(M)["contribution"])
}

func TestReturningVisitorsDoNotCountAsRegistrations(t *testing.T) {
	s, start := metricFixture(t)
	for _, id := range []string{"existing", "repeat"} {
		require.NoError(t, s.DB.Create(&d.Intent{ID: id, Digest: id, GroupID: "campaign", UserID: 222, ExistingUser: true}).Error)
	}
	result, err := s.metrics(s.DB, app.Command{ID: "1", Now: start.Add(40 * 24 * time.Hour)})
	require.NoError(t, err)
	require.EqualValues(t, 4, result.Body.(M)["visitors"])
	require.EqualValues(t, 2, result.Body.(M)["registered"])
}

func TestMetricsCountsVerifiedQuefaMarginOnlyOnce(t *testing.T) {
	s, start := metricFixture(t)
	require.NoError(t, s.DB.Exec("CREATE TABLE quefa_orders (parent_order_id INTEGER, collection_mode TEXT, payment_verified_at DATETIME, upstream_paid_at DATETIME, upstream_merchant_margin NUMERIC, payment_evidence_issue TEXT, stage TEXT)").Error)
	require.NoError(t, s.DB.Exec("UPDATE orders SET affiliate_profile_id=NULL,online_paid_amount=123,paid_at=? WHERE id=1000", start.Add(6*24*time.Hour)).Error)
	require.NoError(t, s.DB.Exec("DELETE FROM payments WHERE order_id=1000").Error)
	require.NoError(t, s.DB.Exec("INSERT INTO quefa_orders VALUES (1000,'platform_collect',?,?,13,'','succeeded')", start.Add(6*24*time.Hour), start.Add(time.Hour)).Error)
	cmd := app.Command{ID: "1", Now: start.Add(40 * 24 * time.Hour)}
	out, err := s.metrics(s.DB, cmd)
	require.NoError(t, err)
	require.Equal(t, "3.00", out.Body.(M)["contribution"])
	require.NoError(t, s.DB.Exec("UPDATE quefa_orders SET payment_verified_at=NULL").Error)
	out, err = s.metrics(s.DB, cmd)
	require.NoError(t, err)
	require.EqualValues(t, 1, out.Body.(M)["attributed"])
	require.Nil(t, out.Body.(M)["acquisition_cost"])
}

func TestMetricsHandlesLocalPaymentTimesAndUnknownCost(t *testing.T) {
	s, start := metricFixture(t)
	paid := start.Add(time.Hour)
	require.NoError(t, s.DB.Exec("UPDATE orders SET paid_at=? WHERE id=1100", paid.In(time.FixedZone("UTC-8", -8*3600))).Error)
	require.NoError(t, s.DB.Exec("UPDATE orders SET paid_at=? WHERE id=1200", paid.In(time.FixedZone("UTC+8", 8*3600))).Error)
	require.NoError(t, s.DB.Exec("UPDATE order_items SET cost_price=0 WHERE order_id=1100").Error)
	out, err := s.Run(app.Command{Admin: 1, Op: "metrics", ID: "1", Now: start.Add(2 * time.Hour)})
	require.NoError(t, err)
	require.EqualValues(t, 2, out.Body.(M)["attributed"])
	require.EqualValues(t, 1, out.Body.(M)["control_attributed"])
	require.EqualValues(t, 0, out.Body.(M)["repeat_7d"])
	require.Nil(t, out.Body.(M)["contribution"])
}
