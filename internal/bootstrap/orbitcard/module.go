package orbitcard

import (
	"crypto/sha256"
	"fmt"
	"os"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	"github.com/dujiao-next/internal/modules/orbitcard/contract"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/client"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/mock"
	"gorm.io/gorm"
)

func New(db *gorm.DB) *app.Service {
	sim := contract.Simulation{Reader: mock.Reader{}, Catalog: mock.Catalog, Result: mock.Result}
	return app.New(gormstore.New(db), sim, liveReader())
}

// Missing credentials disable only this capability. Neither initialization
// nor changing a setting probes the merchant account.
func liveReader() app.Live {
	if os.Getenv("ORBITCARD_ALLOW_READS") != "1" {
		return app.Live{}
	}
	key := os.Getenv("ORBITCARD_API_KEY")
	reader, err := client.NewReader(key, os.Getenv("ORBITCARD_API_SECRET"))
	if err != nil {
		return app.Live{}
	}
	return app.Live{
		Reader:       reader,
		Scope:        fmt.Sprintf("merchant-%x", sha256.Sum256([]byte(key))),
		AllowDetails: os.Getenv("ORBITCARD_ALLOW_VERIFICATION") == "1",
	}
}
