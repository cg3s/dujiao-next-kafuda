package contract

import (
	"context"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// RefundPayment is constructed exclusively from the paid transaction. Never
// accept an amount, receiver, provider reference or currency from the buyer.
type RefundPayment struct {
	Provider, Channel, Trade, OrderNo, Amount, Currency, Number, ExternalRef string
	Config                                                                   jsonmap.JSON
}
type RefundGateway interface {
	SupportsRefund(RefundPayment) bool
	// A nonempty receipt alone is not proof that money was returned.
	Refund(ctx context.Context, payment RefundPayment, queryOnly bool) (receipt string, confirmed bool, err error)
}
