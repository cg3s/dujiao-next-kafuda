package points

import (
	"github.com/dujiao-next/internal/modules/points/application"
	"github.com/dujiao-next/internal/modules/points/infrastructure/gormstore"
	pointshttp "github.com/dujiao-next/internal/modules/points/transport/http"
	"gorm.io/gorm"
)

type Module struct {
	Handler *pointshttp.Handler
	Service *application.Service
}

func New(db *gorm.DB, secret string) *Module {
	svc := application.New(&gormstore.Store{DB: db}, secret)
	return &Module{Handler: &pointshttp.Handler{Service: svc}, Service: svc}
}
