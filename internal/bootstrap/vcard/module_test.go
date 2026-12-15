package vcardwiring

import (
	"context"
	"errors"
	"fmt"
	app "github.com/dujiao-next/internal/modules/vcard/application"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	store "github.com/dujiao-next/internal/modules/vcard/infrastructure/gormstore"
	wallet "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/glebarez/sqlite"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type provider struct {
	calls  atomic.Int32
	result string
	debt   int64
}

func (p *provider) Account(context.Context) (c.Merchant, error) {
	return c.Merchant{ID: 7, Status: "active", Available: 100000, Debt: p.debt}, nil
}
func (p *provider) Products(context.Context) ([]d.Product, error) {
	return []d.Product{{Code: "plan", Min: 2000, Max: 50000, TopupMin: 1000, Cost: 50, Restricted: []string{"cash"}}}, nil
}
func (p *provider) Open(ctx context.Context, in c.OpenRequest, key string) (c.RemoteCard, error) {
	p.calls.Add(1)
	if p.result == "failed" {
		return c.RemoteCard{}, c.ErrRejected
	}
	if p.result == "unknown" {
		return c.RemoteCard{}, d.ErrProvider
	}
	if p.result == "pending" {
		return c.RemoteCard{ID: "card_1", Product: in.Code, Status: "PENDING"}, nil
	}
	return p.Lookup(ctx, "card_1")
}
func (p *provider) Lookup(ctx context.Context, id string) (c.RemoteCard, error) {
	amount := int64(2000)
	return c.RemoteCard{ID: id, Product: "plan", Status: "ACTIVE", Available: &amount, Last4: "1111"}, nil
}
func (p *provider) SetFrozen(context.Context, string, bool, string) error { return nil }
func (p *provider) RatesToCNY(context.Context) (map[string]float64, time.Time, error) {
	return map[string]float64{"USD": 7.23}, time.Now(), nil
}
func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func setup(t *testing.T) (*app.Service, *provider, *gorm.DB) {
	db, err := gorm.Open(sqlite.Open(fmt.Sprintf("file:vc%d?mode=memory&cache=shared", time.Now().UnixNano())), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	must(t, err)
	sql, err := db.DB()
	must(t, err)
	sql.SetMaxOpenConns(1)
	t.Cleanup(func() { sql.Close() })
	must(t, db.AutoMigrate(&wallet.Account{}, &wallet.Transaction{}))
	must(t, db.AutoMigrate(store.Models()...))
	must(t, db.AutoMigrate(store.Models()...))
	must(t, db.Create(&wallet.Account{UserID: 1, Balance: money.FromDecimal(decimal.NewFromInt(500))}).Error)
	p := &provider{}
	s := &app.Service{Store: store.New(db, WalletForTransaction), Gateway: p, Rates: p, Now: time.Now, Currency: func() (string, error) { return "CNY", nil }}
	return s, p, db
}
func balance(t *testing.T, db *gorm.DB, want int64, count int64) {
	t.Helper()
	var a wallet.Account
	must(t, db.Where("user_id = ?", 1).Take(&a).Error)
	var n int64
	must(t, db.Model(&wallet.Transaction{}).Count(&n).Error)
	if !a.Balance.Decimal.Equal(decimal.NewFromInt(want)) || n != count {
		t.Fatalf("balance %s rows %d", a.Balance.Decimal, n)
	}
}
func turnOn(t *testing.T, s *app.Service) {
	must(t, s.Configure(8, d.Settings{Enabled: true, Members: "1, 2,1"}))
	_, err := s.Sync(t.Context(), 8)
	must(t, err)
}
func parallelOnce(t *testing.T, fn func() error) {
	var win atomic.Int32
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := fn(); err == nil {
				win.Add(1)
			} else if !errors.Is(err, d.ErrConflict) {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if win.Load() != 1 {
		t.Fatalf("unexpected successes %d", win.Load())
	}
}

var apply = app.Decision{SettingsVersion: 2, Purpose: "ai", Agreement: d.Agreement}

func TestClosedAndPilot(t *testing.T) {
	s, p, db := setup(t)
	if v, e := s.Visible(1); v || e != nil {
		t.Fatal(v, e)
	}
	if s.Apply(t.Context(), 1, apply) == nil {
		t.Fatal("applied when off")
	}
	turnOn(t, s)
	if v, e := s.Visible(3); v || e != nil {
		t.Fatal("outside pilot", e)
	}
	if err := s.Apply(t.Context(), 2, apply); !errors.Is(err, d.ErrBalance) {
		t.Fatal(err)
	}
	a, e := s.Store.Account(2)
	must(t, e)
	if a.Version != 0 {
		t.Fatal("failed debit persisted application")
	}
	p.debt = 1
	if err := s.Apply(t.Context(), 1, apply); !errors.Is(err, d.ErrProvider) {
		t.Fatal(err)
	}
	p.debt = 0
	s.Currency = func() (string, error) { return "USD", nil }
	if s.Apply(t.Context(), 1, apply) == nil {
		t.Fatal("wrong currency")
	}
	balance(t, db, 500, 0)
}
func TestConcurrentApplyAndRefundAfterShutdown(t *testing.T) {
	s, _, db := setup(t)
	turnOn(t, s)
	parallelOnce(t, func() error { return s.Apply(t.Context(), 1, apply) })
	balance(t, db, 400, 1)
	must(t, s.Configure(8, d.Settings{Version: 2}))
	if err := s.Configure(8, d.Settings{Version: 2, Enabled: true, Public: true}); !errors.Is(err, d.ErrConflict) {
		t.Fatal("stale settings")
	}
	if v, _ := s.Visible(1); !v {
		t.Fatal("lost deposited funds")
	}
	if s.Decide(1, 8, "approve", app.Decision{Version: 1}) == nil {
		t.Fatal("approved while closed")
	}
	parallelOnce(t, func() error { return s.Decide(1, 8, "reject", app.Decision{Version: 1, Reason: "risk"}) })
	balance(t, db, 500, 2)
	if s.Decide(1, 0, "withdraw", app.Decision{Version: 1}) == nil {
		t.Fatal("duplicate release")
	}
	if v, _ := s.Visible(1); v {
		t.Fatal("visibility after full release")
	}
}
func TestAuditFailureRollsBackWallet(t *testing.T) {
	s, _, db := setup(t)
	turnOn(t, s)
	must(t, db.Create(&d.Event{Reference: "vc:account:1:1"}).Error)
	if s.Apply(t.Context(), 1, apply) == nil {
		t.Fatal("audit conflict ignored")
	}
	balance(t, db, 500, 0)
	a, err := s.Store.Account(1)
	must(t, err)
	if a.Version != 0 {
		t.Fatal("application survived rollback")
	}
}
func TestExitRelease(t *testing.T) {
	s, _, db := setup(t)
	turnOn(t, s)
	must(t, s.Apply(t.Context(), 1, apply))
	must(t, s.Decide(1, 8, "approve", app.Decision{Version: 1}))
	must(t, s.Decide(1, 0, "exit", app.Decision{Version: 2}))
	parallelOnce(t, func() error { return s.Decide(1, 9, "release", app.Decision{Version: 3}) })
	balance(t, db, 500, 2)
}
func TestIssuance(t *testing.T) {
	for _, mode := range []string{"pending", "active", "failed", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			s, p, db := setup(t)
			turnOn(t, s)
			p.result = mode
			must(t, s.Apply(t.Context(), 1, apply))
			must(t, s.Decide(1, 8, "approve", app.Decision{Version: 1}))
			in := app.OpenInput{First: "Demo", Last: "User", Code: "plan", Version: 2, AccountVersion: 2, Amount: 2000, Expected: 15499}
			if _, err := s.Open(t.Context(), 1, in); err == nil {
				t.Fatal("accepted stale price")
			}
			in.Expected = 15500
			parallelOnce(t, func() error { _, err := s.Open(t.Context(), 1, in); return err })
			if p.calls.Load() != 1 {
				t.Fatal("duplicate external call")
			}
			state, err := s.State(1)
			must(t, err)
			if len(state.Cards) != 1 || len(state.Operations) != 1 {
				t.Fatal("missing operation")
			}
			if mode == "failed" {
				balance(t, db, 400, 3)
				return
			}
			balance(t, db, 245, 2)
			if s.Decide(1, 0, "exit", app.Decision{Version: 3}) == nil {
				t.Fatal("released with live card")
			}
			if s.Refresh(t.Context(), 2, state.Cards[0].ID, false) == nil {
				t.Fatal("cross-account refresh")
			}
			if mode == "unknown" {
				if state.Operations[0].Status != "pending" {
					t.Fatal("unknown outcome not held")
				}
				return
			}
			event := d.Hook{ID: "hook", Kind: "card.opened", CardID: "card_1"}
			must(t, s.Notify(t.Context(), event))
			must(t, s.Notify(t.Context(), event))
			state, err = s.State(1)
			must(t, err)
			if state.Cards[0].Status != "active" || state.Operations[0].Status != "complete" {
				t.Fatal("failed to reconcile")
			}
			balance(t, db, 245, 2)
		})
	}
}
