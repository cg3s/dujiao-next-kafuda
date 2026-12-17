package avanfinity

import (
	"context"
	"sync"
	"time"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/client"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/mock"
	transport "github.com/dujiao-next/internal/modules/avanfinity/transport/http"
	"github.com/dujiao-next/internal/modules/kafudagpt/infrastructure/kafuda"
	"gorm.io/gorm"
)

// Module assembles both the legacy simulator/read-only service and the
// production Avanfinity direct-recharge module.
type Module struct {
	mu                   sync.RWMutex
	Service              *app.Service
	Store                c.DirectStore
	Config               *app.DirectConfigService
	Catalog              *app.DirectCatalogService
	Commerce             *app.DirectCommerceService
	Records              *app.DirectRecordService
	Gateway              c.DirectGateway
	FXRates              c.FXRateProvider
	workerReady          func(context.Context) bool
	gatewayConfigInvalid bool
}

func New(db *gorm.DB) *app.Service {
	return NewWithSettings(db, "")
}

func NewWithSettings(db *gorm.DB, appKey string) *app.Service {
	store := gormstore.New(db)
	svc := app.NewSimulator(store, c.Fixtures{
		Catalog: mock.Catalog, ValidScenario: mock.ValidScenario, Lookup: mock.Lookup, Reconcile: mock.Reconcile,
	}, time.Now)
	svc.Live = app.NewReadOnly(store, appKey, client.New)
	return svc
}

func NewModule(db *gorm.DB, appKey string, workerReady func(context.Context) bool) *Module {
	store := gormstore.New(db)
	svc := NewWithSettings(db, appKey)
	configSvc := app.NewDirectConfigService(context.Background(), app.DirectConfigServiceOptions{
		Store:          store,
		Profile:        d.DefaultDirectProfile,
		AppSecretKey:   appKey,
		GatewayFactory: client.NewDirect,
	})
	initial := configSvc.Snapshot()
	fxRates := kafuda.NewFXClient("", nil)
	pricedStore := &pricedDirectStore{DirectStore: store, db: db}
	catalog := app.NewDirectCatalogService(pricedStore, initial.Gateway, d.DefaultDirectProfile, initial.Config.CatalogTTL()).WithPricingFX(fxRates)
	catalog.ApplyRuntime(initial.Gateway, initial.Config.ProductCode, initial.Config.CatalogTTL())
	commerce := app.NewDirectCommerceService(app.DirectCommerceOptions{
		Catalog:      catalog,
		SalesEnabled: initial.Config.SalesEnabled && initial.Gateway != nil && !initial.LoadError,
		ProductCode:  initial.Config.ProductCode,
		MaxCostCents: initial.Config.MaxCostCents,
		WorkerReady:  workerReady,
	})
	mod := &Module{
		Service:              svc,
		Store:                store,
		Config:               configSvc,
		Catalog:              catalog,
		Commerce:             commerce,
		Records:              app.NewDirectRecordService(store),
		Gateway:              initial.Gateway,
		FXRates:              fxRates,
		workerReady:          workerReady,
		gatewayConfigInvalid: initial.GatewayConfigInvalid,
	}
	configSvc.SetOnApply(mod.applySnapshot)
	return mod
}

func (m *Module) applySnapshot(snap app.DirectConfigSnapshot) {
	if m == nil {
		return
	}
	m.mu.Lock()
	m.Gateway = snap.Gateway
	m.gatewayConfigInvalid = snap.GatewayConfigInvalid
	catalog := m.Catalog
	commerce := m.Commerce
	m.mu.Unlock()
	if catalog != nil {
		catalog.ApplyRuntime(snap.Gateway, snap.Config.ProductCode, snap.Config.CatalogTTL())
	}
	if commerce != nil {
		commerce.UpdatePolicy(
			snap.Config.SalesEnabled && snap.Gateway != nil && !snap.LoadError,
			snap.Config.ProductCode,
			snap.Config.MaxCostCents,
		)
	}
}

func (m *Module) RefreshConfig(ctx context.Context) {
	if m == nil || m.Config == nil {
		return
	}
	m.Config.RefreshIfStale(ctx)
}

func (m *Module) GatewayRef() c.DirectGateway {
	if m == nil {
		return nil
	}
	m.mu.RLock()
	gw := m.Gateway
	m.mu.RUnlock()
	return gw
}

func (m *Module) CurrentGateway(ctx context.Context) c.DirectGateway {
	m.RefreshConfig(ctx)
	return m.GatewayRef()
}

func (m *Module) GatewayStatus() (configured bool, invalid bool) {
	if m == nil {
		return false, false
	}
	m.mu.RLock()
	configured = m.Gateway != nil
	invalid = m.gatewayConfigInvalid
	m.mu.RUnlock()
	return configured, invalid
}

func (m *Module) WorkerReady(ctx context.Context) bool {
	if m == nil || m.workerReady == nil {
		return false
	}
	return m.workerReady(ctx)
}

func (m *Module) PollInterval(fallback time.Duration) time.Duration {
	if m != nil && m.Config != nil {
		if snap := m.Config.Snapshot(); snap.Source == app.DirectConfigSourceDatabase {
			return snap.Config.PollInterval()
		}
	}
	if fallback <= 0 {
		return 10 * time.Second
	}
	return fallback
}

func (m *Module) PollReviewAfter(fallback time.Duration) time.Duration {
	if m != nil && m.Config != nil {
		if snap := m.Config.Snapshot(); snap.Source == app.DirectConfigSourceDatabase {
			return snap.Config.PollReviewAfter()
		}
	}
	if fallback <= 0 {
		return app.DefaultDirectPollReviewAfter
	}
	return fallback
}

func (m *Module) CatalogRefreshSchedule() (time.Duration, bool) {
	if m != nil && m.Config != nil {
		snap := m.Config.Snapshot()
		return snap.Config.CatalogRefreshInterval(), snap.Config.CatalogFixedRefresh()
	}
	return time.Hour, false
}

func NewDirectAdminHandler(m *Module) *transport.DirectAdminHandler {
	if m == nil {
		return &transport.DirectAdminHandler{}
	}
	h := &transport.DirectAdminHandler{
		Catalog: m.Catalog,
		Config:  m.Config,
		IsConfigured: func() bool {
			ok, _ := m.GatewayStatus()
			return ok
		},
		IsGatewayConfigInvalid: func() bool {
			_, bad := m.GatewayStatus()
			return bad
		},
		WorkerReady: m.WorkerReady,
	}
	if m.Commerce != nil {
		h.SalesBlockReason = m.Commerce.CatalogSalesBlockReason
	}
	return h
}
