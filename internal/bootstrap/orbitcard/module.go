package orbitcard

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/dujiao-next/internal/logger"
	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/client"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"gorm.io/gorm"
)

func New(db *gorm.DB, appKey string) *app.Service {
	s := app.NewManaged(gormstore.New(db), appKey, clients)
	// Upgrade only. Once the page has been saved or the previous deployment
	// imported, the database is authoritative, including an explicit clear.
	if os.Getenv("ORBITCARD_ALLOW_READS") == "1" {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := s.ImportLegacy(ctx, os.Getenv("ORBITCARD_API_KEY"), os.Getenv("ORBITCARD_API_SECRET"),
			os.Getenv("ORBITCARD_ALLOW_VERIFICATION") == "1",
			strings.Split(os.Getenv("ORBITCARD_CARD_ACTIONS"), ","), strings.TrimSpace(os.Getenv("ORBITCARD_MAX_AMOUNT")))
		if err != nil {
			logger.Warnw("orbitcard_legacy_import_failed")
		}
	}
	return s
}

func clients(key, secret string, cards bool) (app.Live, error) {
	reader, err := client.NewReader(key, secret)
	if err != nil {
		return app.Live{}, err
	}
	live := app.Live{
		Reader:       reader,
		Scope:        fmt.Sprintf("merchant-%x", sha256.Sum256([]byte(key))),
		AllowDetails: true, // Configured separately from reads and checked again per verification.
	}
	if cards {
		live.Operator, err = client.NewOperator(key, secret)
	}
	return live, err
}
