package integrationtest

import (
	"encoding/json"
	"errors"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	wiring "github.com/dujiao-next/internal/bootstrap/avanfinity"
	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	transport "github.com/dujiao-next/internal/modules/avanfinity/transport/http"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func setup(t *testing.T) (*app.Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	check(t, err)
	sql, err := db.DB()
	check(t, err)
	sql.SetMaxOpenConns(1)
	t.Cleanup(func() { sql.Close() })
	check(t, db.AutoMigrate(gormstore.Models()...))
	return wiring.New(db), db
}

func state(t *testing.T, s *app.Service) app.State {
	t.Helper()
	st, err := s.State(t.Context(), 1)
	check(t, err)
	if st.LiveWrites || st.Sales || st.Mode != "mock" || st.Type != "avanfinity" {
		t.Fatal(st)
	}
	return st
}

func configure(t *testing.T, s *app.Service, enabled bool, limit string) {
	t.Helper()
	cfg := state(t, s).Config
	check(t, s.Configure(t.Context(), 1, app.SettingsInput{Version: cfg.Version, Enabled: &enabled, Budget: limit}))
}

func refresh(t *testing.T, s *app.Service, catalog string) {
	t.Helper()
	check(t, s.Sync(t.Context(), 1, app.SyncInput{Version: state(t, s).Config.Version, Catalog: catalog}))
}

func setupProduct(t *testing.T, s *app.Service) *d.Product {
	configure(t, s, true, "1000")
	refresh(t, s, "normal")
	st := state(t, s)
	zero := "0"
	in := app.ProductInput{Title: "Demo", Pricing: d.Pricing{Percent: "10", MaxMarkup: "15"}, ConfigVersion: st.Config.Version,
		SKUs: []d.Selection{{Code: "AV-plus-JP-JPY", Active: true, Markup: &zero}, {Code: "AV-go-US-USD"}}}
	preview, err := s.SaveProduct(t.Context(), 1, in, true)
	check(t, err)
	if len(state(t, s).Products) != 0 || preview.SKUs[1].Active {
		t.Fatal("preview committed or new SKU activated")
	}
	p, err := s.SaveProduct(t.Context(), 1, in, false)
	check(t, err)
	if p.ID == 0 || preview.SKUs[0].Price != p.SKUs[0].Price {
		t.Fatal(p)
	}
	return p
}

func checkout(p *d.Product, scenario string) app.Checkout {
	return app.Checkout{ProductID: p.ID, Version: p.Version, Code: p.SKUs[0].Code, Scenario: scenario, Buyer: "member", Key: uuid.NewString()}
}

func step(t *testing.T, s *app.Service, o *d.Order, action string) *d.Order {
	t.Helper()
	result, err := s.Advance(t.Context(), 1, app.Command{Key: o.CheckoutKey, Version: o.Version, Action: action})
	check(t, err)
	return result
}

func TestIsolationAndQuoteRevisions(t *testing.T) {
	s, db := setup(t)
	if state(t, s).Config.Enabled || s.Sync(t.Context(), 1, app.SyncInput{Catalog: "normal"}) != d.ErrClosed {
		t.Fatal("default must be off")
	}
	p := setupProduct(t, s)
	in := checkout(p, "success")
	o, err := s.Create(t.Context(), 1, in)
	check(t, err)
	paid := step(t, s, o, "pay")
	refresh(t, s, "rise")
	current := state(t, s).Products[0]
	if current.SKUs[0].Price.SaleCNY == p.SKUs[0].Price.SaleCNY || *current.SKUs[0].Markup != "0" || current.SKUs[1].Active {
		t.Fatal(current)
	}
	in.Key = uuid.NewString()
	if _, err := s.Create(t.Context(), 1, in); err != d.ErrChanged {
		t.Fatal("stale preview", err)
	}
	if _, err := s.Advance(t.Context(), 1, app.Command{Key: o.CheckoutKey, Version: paid.Version, Action: "confirm"}); err != d.ErrChanged {
		t.Fatal("stale quote", err)
	}
	if step(t, s, paid, "refund").SKU.Price != p.SKUs[0].Price {
		t.Fatal("order snapshot changed")
	}
	refresh(t, s, "withdraw")
	q := state(t, s).Products[0].SKUs[0]
	if q.Available || q.Active || q.Price != current.SKUs[0].Price {
		t.Fatal(q)
	}
	refresh(t, s, "normal")
	if state(t, s).Products[0].SKUs[0].Active {
		t.Fatal("withdrawn SKU reactivated automatically")
	}
	check(t, db.Model(&d.Config{}).Where("id = ?", 1).Update("synced_at", time.Now().Add(-2*time.Hour)).Error)
	if _, err := s.Create(t.Context(), 1, checkout(&current, "success")); err != d.ErrClosed {
		t.Fatal("stale catalog", err)
	}
	for _, name := range []string{"products", "orders", "wallet_accounts", "kafuda_gpt_recharges", "quefa_orders"} {
		if db.Migrator().HasTable(name) {
			t.Fatal("unexpected live table", name)
		}
	}
}

func TestDuplicateClicksAndLostResponse(t *testing.T) {
	s, db := setup(t)
	in := checkout(setupProduct(t, s), "timeout")
	in.Buyer = "guest"
	o, err := s.Create(t.Context(), 1, in)
	check(t, err)
	other, err := s.Create(t.Context(), 1, in)
	check(t, err)
	if other.ID != o.ID {
		t.Fatal("non-idempotent checkout")
	}
	in.Scenario = "success"
	if _, err = s.Create(t.Context(), 1, in); err != d.ErrChanged {
		t.Fatal(err)
	}
	o = step(t, s, o, "pay")
	cmd := app.Command{Key: o.CheckoutKey, Version: o.Version, Action: "confirm"}
	if _, e := s.Advance(t.Context(), 2, cmd); e != d.ErrInvalid {
		t.Fatal("cross-operator access", e)
	}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	for range 8 {
		wg.Go(func() { _, e := s.Advance(t.Context(), 1, cmd); results <- e })
	}
	wg.Wait()
	close(results)
	accepted := 0
	for e := range results {
		if e == nil {
			accepted++
		} else if !errors.Is(e, d.ErrChanged) {
			t.Fatal(e)
		}
	}
	if accepted != 1 {
		t.Fatal(accepted)
	}
	s = wiring.New(db)
	st := state(t, s)
	pending := st.Orders[0]
	if len(st.Orders) != 1 || !pending.Held || pending.RequestID == nil || pending.Evidence != nil || pending.Stage != d.Review || st.Config.HeldUSD != pending.SKU.Price.DebitUSD {
		t.Fatal(st)
	}
	configure(t, s, false, "1000")
	done := step(t, s, &pending, "query")
	if done.Stage != d.Completed || done.CompletedAt == nil || done.Evidence.RequestID != *pending.RequestID || done.Held {
		t.Fatal(done)
	}
	for _, action := range []string{"refund", "query", "confirm", "pay"} {
		if _, e := s.Advance(t.Context(), 1, app.Command{Key: done.CheckoutKey, Version: done.Version, Action: action}); e != d.ErrChanged {
			t.Fatal(action, e)
		}
	}
	cfg := state(t, s).Config
	if cfg.SpentUSD != o.SKU.Price.DebitUSD || cfg.HeldUSD != "0.0000" {
		t.Fatal(cfg)
	}
}

func TestSimulationScenariosAndBudget(t *testing.T) {
	s, _ := setup(t)
	p := setupProduct(t, s)
	for _, scenario := range []string{"challenge", "no_quote", "decline", "partial", "unconfirmed", "success"} {
		o, e := s.Create(t.Context(), 1, checkout(p, scenario))
		check(t, e)
		o = step(t, s, o, "pay")
		if scenario == "success" {
			configure(t, s, true, "1")
			if _, err := s.Advance(t.Context(), 1, app.Command{Key: o.CheckoutKey, Version: o.Version, Action: "confirm"}); err != d.ErrBudget {
				t.Fatal(err)
			}
			configure(t, s, true, "100")
		}
		o = step(t, s, o, "confirm")
		if o.Stage == d.Processing {
			o = step(t, s, o, "query")
		}
		switch scenario {
		case "partial", "unconfirmed":
			if o.Stage != d.Review || !o.Held {
				t.Fatal(o)
			}
			if _, err := s.Advance(t.Context(), 1, app.Command{Key: o.CheckoutKey, Version: o.Version, Action: "refund"}); err != d.ErrChanged {
				t.Fatal(err)
			}
			if step(t, s, o, "reconcile").Stage != d.Completed {
				t.Fatal("unresolved")
			}
		case "success":
			if o.Stage != d.Completed {
				t.Fatal(o)
			}
		default:
			if o.Stage != d.Declined || o.Held || step(t, s, o, "refund").Stage != d.Refunded {
				t.Fatal(o)
			}
		}
	}
}

func TestPreviewIsActorScopedAndRedacted(t *testing.T) {
	s, _ := setup(t)
	o, err := s.Create(t.Context(), 1, checkout(setupProduct(t, s), "success"))
	check(t, err)
	o = step(t, s, step(t, s, o, "pay"), "confirm")
	router := gin.New()
	var actor uint
	router.Use(func(c *gin.Context) {
		if actor > 0 {
			c.Set("admin_id", actor)
		}
	})
	transport.RegisterAdminRoutes(router.Group("/admin"), s)
	for _, actor = range []uint{0, 2, 1} {
		r := httptest.NewRequest("GET", "/admin/avanfinity/simulation/orders/"+o.CheckoutKey, nil)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		body := w.Body.String()
		if strings.Contains(body, o.OrderNo) != (actor == 1) {
			t.Fatal("incorrect order visibility", body)
		}
		for _, value := range []string{"cost_cny", "debit_usd", "evidence", *o.RequestID, "checkout_key"} {
			if strings.Contains(body, value) {
				t.Fatal("private field", value)
			}
		}
	}
}

func TestNoLiveModeOrSensitiveFields(t *testing.T) {
	s, _ := setup(t)
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("admin_id", uint(1)) })
	transport.RegisterAdminRoutes(router.Group("/admin"), s)
	for _, body := range []string{`{"enabled":true,"version":0,"budget_usd":"100","mode":"live"}`, `{"enabled":true,"budget_usd":"100","live_writes_enabled":true}`, `{"enabled":true,"budget_usd":"100","credential":"fixture"}`, `{"enabled":true,"budget_usd":"100"} {}`} {
		r := httptest.NewRequest("PUT", "/admin/avanfinity/config", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		var result struct {
			Code int `json:"status_code"`
		}
		check(t, json.Unmarshal(w.Body.Bytes(), &result))
		if result.Code == 0 || state(t, s).Config.Enabled || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal(w.Body.String())
		}
	}
}
