package contract

import (
	"context"

	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
)

type LiveStore interface {
	Connection(context.Context) (d.LiveConfig, error)
	SaveConnection(context.Context, d.LiveConfig) error
	RecordEvent(context.Context, uint64, *d.WebhookEvent) error
	ClaimEvent(context.Context, string, int64) (*d.WebhookEvent, error)
	FinishEvent(context.Context, uint64, *d.WebhookEvent, *d.SupplierOrder, int64) error
	History(context.Context, string) (d.WebhookHistory, error)
	RetryEvent(context.Context, uint64, string, string) error
}

// The real gateway deliberately exposes only merchant GET operations.
type Reader interface {
	Plans(context.Context) (d.Plans, error)
	Products(context.Context) ([]d.CardProduct, error)
	Quotes(context.Context) ([]d.Reference, error)
	Balance(context.Context) (d.Balance, error)
	Orders(context.Context, int) (d.OrderPage, error)
	Order(context.Context, string) (d.SupplierOrder, error)
}

type ReaderFactory func(appID, secret string) Reader
