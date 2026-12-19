// Package orbitcard provides administrative tools only. There is no
// storefront fulfillment handler, payment callback or background writer.
package orbitcard

import (
	wiring "github.com/dujiao-next/internal/bootstrap/orbitcard"
	"github.com/dujiao-next/internal/config"
	app "github.com/dujiao-next/internal/modules/orbitcard/application"
	"github.com/dujiao-next/internal/modules/orbitcard/infrastructure/gormstore"
	transport "github.com/dujiao-next/internal/modules/orbitcard/transport/http"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	"github.com/dujiao-next/internal/plugin/directfulfillment"
	"github.com/dujiao-next/internal/queue"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func init() { directfulfillment.Register(Plugin{}) }

type Plugin struct{}

func (Plugin) Name() string              { return "orbitcard" }
func (p Plugin) FulfillmentType() string { return p.Name() }
func (Plugin) Init(db *gorm.DB, _ *config.Config, _ ordercontract.Store, _ *queue.Client) (any, error) {
	return wiring.New(db), nil
}
func (Plugin) AutoMigrateModels() []any   { return gormstore.ProductionModels() }
func (Plugin) PostMigrate(*gorm.DB) error { return nil }
func (Plugin) RegisterAdminRoutes(group gin.IRoutes, instance any) {
	service, _ := instance.(*app.Service)
	transport.RegisterAdminRoutes(group, service)
}
func (Plugin) RBACRules() []directfulfillment.RBACRule {
	var rules []directfulfillment.RBACRule
	for _, route := range transport.Routes() {
		for _, role := range route.Roles {
			rules = append(rules, directfulfillment.RBACRule{Role: role, Object: "/admin" + route.Path, Action: route.Method})
		}
	}
	return rules
}
