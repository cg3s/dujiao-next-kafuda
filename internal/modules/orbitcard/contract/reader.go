package contract

import (
	"context"

	"github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// Reader has no submission, card mutation, or credential retrieval capability.
// Verify requires separate authorization for a bound order because an upstream
// detail lookup may create a fee record.
type Reader interface {
	Plans(ctx context.Context) (domain.Plans, error)
	Regions(ctx context.Context, plan string) ([]domain.Region, error)
	Balance(ctx context.Context) (domain.Balance, error)
	Products(ctx context.Context) ([]domain.CardProduct, error)
	Cards(ctx context.Context, page int) ([]domain.Card, error)
	Card(ctx context.Context, id int64) (domain.Card, error)
	Transactions(ctx context.Context, cardID int64, page int) ([]domain.Transaction, error)
	Flows(ctx context.Context, cardID int64, kind string, page int) ([]domain.Flow, error)
	Orders(ctx context.Context, page int) ([]domain.Summary, error)
	Verify(ctx context.Context, ref domain.SubscriptionRef) (domain.Subscription, error)
}
