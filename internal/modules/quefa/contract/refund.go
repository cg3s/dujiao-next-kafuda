package contract

import "context"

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
