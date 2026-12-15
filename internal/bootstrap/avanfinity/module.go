package avanfinity

import (
	"time"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/client"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/mock"
	"gorm.io/gorm"
)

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
