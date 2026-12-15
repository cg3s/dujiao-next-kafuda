package contract

import (
	"context"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
)

// Fixtures is deliberately limited to synthetic data and pure local lookups.
// There is no upstream write method or place to pass payment credentials.
type Fixtures struct {
	Catalog       func(string) ([]d.Quote, error)
	ValidScenario func(string) bool
	Lookup        func(request, plan, scenario string, final bool) d.Evidence
	Reconcile     func(request, plan, scenario string) d.Evidence
}

type Records interface {
	Products() ([]d.Product, error)
	Product(id uint) (*d.Product, error)
	SaveProduct(*d.Product) error
	RecentOrders(actor uint) ([]d.Order, error)
	FindOrder(actor uint, key string) (*d.Order, error)
	SaveOrder(*d.Order) error
}

type Store interface {
	Read(context.Context, func(Records, d.Config) error) error
	Write(context.Context, func(Records, *d.Config) error) error
}
