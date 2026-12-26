package contract

import (
	"context"
	"regexp"

	d "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/shopspring/decimal"
)

var refundReceiptPattern = regexp.MustCompile(`^rf_[A-Za-z0-9_-]{1,125}$`)

func ValidRefundReceipt(receipt string) bool {
	return refundReceiptPattern.MatchString(receipt)
}

// PendingPlatformRefund is a stop/hold signal, never authority to credit funds.
func PendingPlatformRefund(o *d.Order) bool {
	return o != nil && o.CollectionMode == d.CollectionModePlatformCollect && !o.RefundHold &&
		o.Stage == d.StageRefunding && o.UpstreamStatus == "refunded" && o.PollStopped &&
		o.UpstreamOrderID != nil && *o.UpstreamOrderID != "" && o.CompletedAt == nil &&
		o.SaleAmount.IsPositive() && o.SettlementCurrency == "CNY" &&
		(o.PriceAdjustmentAmount == nil || o.PriceAdjustmentAmount.IsZero()) &&
		(o.UpstreamRefundType == "" || o.UpstreamRefundType == "full") &&
		(o.UpstreamRefundAmount == nil || o.UpstreamRefundAmount.Equal(o.SaleAmount.Decimal))
}

// Only a full receipt already verified against the original platform sale can
// be replayed locally. Procurement and wallet refunds follow different flows.
func VerifiedPlatformRefund(o *d.Order) bool {
	return o != nil && o.CollectionMode == d.CollectionModePlatformCollect && !o.RefundHold &&
		o.Stage == d.StageRefunded && o.UpstreamStatus == "refunded" && o.CompletedAt == nil &&
		o.UpstreamOrderID != nil && *o.UpstreamOrderID != "" && o.SettlementCurrency == "CNY" &&
		ValidRefundReceipt(o.RefundRef) && o.UpstreamRefundType == "full" && o.SaleAmount.IsPositive() &&
		o.UpstreamRefundAmount != nil && o.UpstreamRefundAmount.Equal(o.SaleAmount.Decimal)
}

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
