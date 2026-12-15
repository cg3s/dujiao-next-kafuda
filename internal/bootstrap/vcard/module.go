package vcardwiring

import (
	app "github.com/dujiao-next/internal/modules/vcard/application"
	store "github.com/dujiao-next/internal/modules/vcard/infrastructure/gormstore"
	transport "github.com/dujiao-next/internal/modules/vcard/transport/http"
	"gorm.io/gorm"
	"time"
)

type Module struct{ Handler *transport.Handler }

// This iteration only wires a local simulator. There is deliberately no
// merchant key, site wallet, webhook or runtime switch to real money.
func New(db *gorm.DB) *Module {
	svc := app.NewSimulation(store.NewSimulation(db), time.Now)
	return &Module{Handler: transport.New(svc, nil)}
}
