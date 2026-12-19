package gormstore

import (
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"testing"
)

func TestRolloutAndUniqueObservations(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	sql, err := db.DB()
	require.NoError(t, err)
	defer sql.Close()
	sql.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(d.Models()...))
	s := &Store{DB: db, Secret: "example-key"}
	pct := 50
	a := d.Campaign{ID: 1, RuleVersion: 1, Rules: d.Rules{Rollout: &pct}}
	included := 0
	for uid := uint(1); uid <= 1000; uid++ {
		choice := s.cohort(a, uid)
		require.Equal(t, choice, s.cohort(a, uid))
		if choice {
			included++
		}
	}
	require.InDelta(t, 500, included, 80)
	a.Rules.Pilot = []uint{1, 2}
	require.True(t, s.cohort(a, 2))
	require.False(t, s.cohort(a, 3))
	require.NotContains(t, offer(a), "pilot_user_ids")
	require.NoError(t, db.Exec("CREATE TABLE orders(id INTEGER PRIMARY KEY,order_no TEXT,user_id INTEGER)").Error)
	require.NoError(t, db.Exec("INSERT INTO orders VALUES(42,'demo',1)").Error)
	require.NoError(t, recordObservation(db, 1, 1, 42, "eligible"))
	g := d.Group{ID: "demo-group", LeaderID: 1, CampaignID: 1}
	require.NoError(t, db.Create(&g).Error)
	require.NoError(t, db.Create(&d.Member{GroupID: g.ID, OrderID: 42, OrderNo: "demo", UserID: 1, Role: "leader"}).Error)
	svc := app.Service{Store: s}
	c := app.Command{User: 1, Op: "observation", Key: "expose"}
	for _, key := range []string{"expose", "expose", "refresh"} {
		c.Key = key
		_, e := svc.Execute(c, []byte(`{"action":"exposed","order_no":"demo","campaign_id":1}`), true)
		require.NoError(t, e)
	}
	_, e := svc.Execute(c, []byte(`{"action":"copy","group_id":"demo-group"}`), true)
	require.ErrorIs(t, e, d.ErrConflict)
	c.Key = "copy"
	_, e = svc.Execute(c, []byte(`{"action":"copy","group_id":"demo-group"}`), true)
	require.NoError(t, e)
	c.User = 7
	_, e = svc.Execute(c, []byte(`{"action":"copy","group_id":"demo-group"}`), true)
	require.ErrorIs(t, e, d.ErrEligibility)
	var n int64
	require.NoError(t, db.Model(&d.Observation{}).Count(&n).Error)
	require.Equal(t, int64(3), n)
}
