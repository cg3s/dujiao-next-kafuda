package contract

import (
	"context"

	"github.com/shopspring/decimal"
)

// RefundInput uses the frozen upstream sale (or procurement) amount, never
// the shop's gross amount including a wallet allocation.
type RefundInput struct {
	OrderID, MerchantOrderNo, Mode, Amount, Number, Reason, Receipt string
}
type RefundResult struct {
	Receipt string
	State   string
}
type RefundGateway interface {
	ReconcileRefund(context.Context, RefundInput) (RefundResult, error)
}

// RefundReader is deliberately separate from the refund application gateway.
// It cannot initiate, approve or retry a refund.
type RefundReader interface {
	ReadRefund(context.Context, string, string) (*RefundEvidence, error)
}

type RefundEvidence struct {
	Receipt, Kind string
	Amount        decimal.Decimal
}
