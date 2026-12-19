package orbitcard

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"

	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	"github.com/dujiao-next/internal/modules/orbitcard/contract"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/client"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	"gorm.io/gorm"
)

func New(db *gorm.DB) *app.Service {
	return app.New(gormstore.New(db), contract.Simulation{}, liveReader())
}

// Missing credentials disable only this capability. Neither initialization
// nor changing a setting probes the merchant account.
func liveReader() app.Live {
	if os.Getenv("ORBITCARD_ALLOW_READS") != "1" {
		return app.Live{}
	}
	key := os.Getenv("ORBITCARD_API_KEY")
	secret := os.Getenv("ORBITCARD_API_SECRET")
	reader, err := client.NewReader(key, secret)
	if err != nil {
		return app.Live{}
	}
	live := app.Live{
		Reader:       reader,
		Scope:        fmt.Sprintf("merchant-%x", sha256.Sum256([]byte(key))),
		AllowDetails: os.Getenv("ORBITCARD_ALLOW_VERIFICATION") == "1",
	}
	if grants := strings.TrimSpace(os.Getenv("ORBITCARD_CARD_ACTIONS")); grants != "" {
		if op, err := client.NewOperator(key, secret); err == nil {
			live.Operator = op
			live.AllowedActions = strings.Split(grants, ",")
			live.MaxAmount = strings.TrimSpace(os.Getenv("ORBITCARD_MAX_AMOUNT"))
		}
	}
	return live
}
