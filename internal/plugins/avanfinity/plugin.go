package avanfinity

import (
	wiring "github.com/dujiao-next/internal/bootstrap/avanfinity"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	transport "github.com/dujiao-next/internal/modules/avanfinity/transport/http"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	"github.com/dujiao-next/internal/plugin/directfulfillment"
	"github.com/dujiao-next/internal/queue"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func init() { directfulfillment.Register(Plugin{}) }

type Plugin struct{}

func (Plugin) Name() string            { return constants.FulfillmentTypeAvanfinity }
func (Plugin) FulfillmentType() string { return constants.FulfillmentTypeAvanfinity }
func (Plugin) Init(db *gorm.DB, cfg *config.Config, _ ordercontract.Store, queueClient *queue.Client) (any, error) {
	var key string
	if cfg != nil {
		key = cfg.App.SecretKey
	}
	return wiring.NewModule(db, key, queueClient.AvanfinityWorkerReady), nil
}
func (Plugin) AutoMigrateModels() []any   { return gormstore.Models() }
func (Plugin) PostMigrate(*gorm.DB) error { return nil }
func (Plugin) RegisterAdminRoutes(authorized gin.IRoutes, instance any) {
	switch v := instance.(type) {
	case *wiring.Module:
		if v != nil {
			transport.RegisterAdminRoutes(authorized, v.Service)
			transport.RegisterDirectAdminRoutes(authorized, wiring.NewDirectAdminHandler(v))
		}
	case *app.Service:
		transport.RegisterAdminRoutes(authorized, v)
	}
}
func (Plugin) RBACRules() []directfulfillment.RBACRule {
	rules := []directfulfillment.RBACRule{
		{Role: "integration", Object: "/admin/avanfinity/config", Action: "PUT"},
		{Role: "integration", Object: "/admin/avanfinity/live/config", Action: "PUT"},
		{Role: "integration", Object: "/admin/avanfinity/live/credentials", Action: "PUT"},
		{Role: "integration", Object: "/admin/avanfinity/live/webhook", Action: "PUT"},
		{Role: "integration", Object: "/admin/avanfinity/live/webhook/events", Action: "GET"},
		{Role: "integration", Object: "/admin/avanfinity/live/webhook/retry", Action: "POST"},
		{Role: "integration", Object: "/admin/avanfinity/direct/config", Action: "GET"},
		{Role: "integration", Object: "/admin/avanfinity/direct/config", Action: "PUT"},
		{Role: "integration", Object: "/admin/avanfinity/direct/config/test", Action: "POST"},
		{Role: "integration", Object: "/admin/avanfinity/direct/catalog", Action: "GET"},
		{Role: "integration", Object: "/admin/avanfinity/direct/catalog/sync", Action: "POST"},
		{Role: "operations", Object: "/admin/avanfinity/direct/catalog", Action: "GET"},
		{Role: "operations", Object: "/admin/avanfinity/direct/catalog/sync", Action: "POST"},
	}
	for _, path := range []string{"config", "plans", "products", "quotes", "balance", "orders", "orders/:id"} {
		rules = append(rules, directfulfillment.RBACRule{Role: "integration", Object: "/admin/avanfinity/live/" + path, Action: "GET"})
	}
	for _, role := range []string{"integration", "operations"} {
		rules = append(rules, directfulfillment.RBACRule{Role: role, Object: "/admin/avanfinity/catalog", Action: "GET"})
		rules = append(rules, directfulfillment.RBACRule{Role: role, Object: "/admin/avanfinity/simulation/orders/:key", Action: "GET"})
		for _, path := range []string{"catalog/sync", "products/preview", "products/save", "simulation/orders", "simulation/advance"} {
			rules = append(rules, directfulfillment.RBACRule{Role: role, Object: "/admin/avanfinity/" + path, Action: "POST"})
		}
	}
	return rules
}
