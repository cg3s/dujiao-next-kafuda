package avanfinity

import (
	"time"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/mock"
	"gorm.io/gorm"
)

// There is no live adapter, merchant secret, order store, wallet or queue.
func New(db *gorm.DB) *app.Service {
	return app.NewSimulator(gormstore.New(db), c.Fixtures{
		Catalog: mock.Catalog, ValidScenario: mock.ValidScenario, Lookup: mock.Lookup, Reconcile: mock.Reconcile,
	}, time.Now)
}
