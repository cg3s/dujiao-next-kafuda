package contract

import (
	"context"
	"encoding/json"
	"time"

	quefadomain "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/dujiao-next/internal/shared/money"
)

// CheckoutInput carries immutable Quefa snapshot fields persisted inside the order creation transaction.
type CheckoutInput struct {
	GroupBuy           bool
	OrderID            uint
	ParentOrderID      uint
	ProductID          uint
	SKUID              uint
	ProductCode        string
	CollectionMode     string
	DeliveryMode       string
	CostFloorAmount    money.Amount
	SettlementCurrency string
	MerchantOrderNo    string
	CreatedAt          time.Time
}

// CheckoutRepository is passed into order creation transactions to atomically persist quefa_orders.
type CheckoutRepository interface {
	CreateCheckout(input CheckoutInput) error
}

// FreezePlatformDispatch writes the exact immutable Quefa create request under the
// same parent-order lock as the payment attempt and wallet reservation.
func FreezePlatformDispatch(tx Transaction, parentID uint, amount money.Amount, now time.Time) error {
	r, err := tx.GetOrderByParentOrderIDForUpdate(parentID)
	if err != nil {
		return err
	}
	if r == nil || !r.GroupBuy || r.CollectionMode != quefadomain.CollectionModePlatformCollect ||
		r.FirstDispatchAt != nil || r.CreateDispatched || r.UpstreamOrderID != nil ||
		r.Stage != quefadomain.StageWaitingPayment || !amount.IsPositive() || amount.LessThan(r.CostFloorAmount.Decimal) {
		return quefadomain.ErrInvalidOrderSnapshot
	}
	raw, err := json.Marshal(CreateOrderRequest{
		MerchantOrderNo: r.MerchantOrderNo, ProductCode: r.ProductCode, Quantity: 1,
		SaleAmount: amount.StringFixed(2), CollectionMode: r.CollectionMode, DeliveryMode: r.DeliveryMode,
	})
	if err != nil {
		return err
	}
	r.FirstDispatchAt, r.SaleAmount, r.UpdatedAt = &now, amount, now
	r.IdempotencyKey, r.CreateRequestSnapshot = "quefa-order-"+r.MerchantOrderNo, string(raw)
	return tx.SaveOrder(r)
}

// CanReusePayment checks the original upstream order and the payment code independently.
func CanReusePayment(r *quefadomain.Order, amount money.Amount, now time.Time) bool {
	return r != nil && r.CreateDispatched && r.Stage == quefadomain.StageWaitingPayment &&
		r.UpstreamOrderID != nil && *r.UpstreamOrderID != "" && r.SaleAmount.Equal(amount.Decimal) &&
		r.UpstreamExpiresAt != nil && r.UpstreamExpiresAt.After(now) && r.PaymentEvidenceIssue == "" &&
		(r.PayExpiresAt == nil || r.PayExpiresAt.After(now))
}

// SettingStore persists encrypted Quefa global configuration.
type SettingStore interface {
	GetSetting(ctx context.Context, profile string) (*quefadomain.Setting, error)
	SaveSetting(ctx context.Context, setting *quefadomain.Setting) error
}

// Transaction exposes transactional Quefa store methods bound to an active DB transaction.
type Transaction interface {
	GetCatalog(profile string) (*quefadomain.Catalog, error)
	GetCatalogForUpdate(profile string) (*quefadomain.Catalog, error)
	SaveCatalog(catalog *quefadomain.Catalog) error

	GetOrderByOrderID(orderID uint) (*quefadomain.Order, error)
	GetOrderByOrderIDForUpdate(orderID uint) (*quefadomain.Order, error)
	GetOrderByParentOrderID(parentOrderID uint) (*quefadomain.Order, error)
	GetOrderByParentOrderIDForUpdate(parentOrderID uint) (*quefadomain.Order, error)
	GetOrderByUpstreamIDForUpdate(upstreamOrderID string) (*quefadomain.Order, error)
	GetOrderByMerchantNoForUpdate(merchantOrderNo string) (*quefadomain.Order, error)
	CreateOrder(order *quefadomain.Order) error
	SaveOrder(order *quefadomain.Order) error

	InsertWebhookEventIfAbsent(event *quefadomain.WebhookEvent) (inserted bool, err error)
	UpdateWebhookEventStatus(eventID, status, summary string, processedAt *time.Time) error
}

// Store is the top-level persistence contract for the Quefa module.
type Store interface {
	SettingStore
	CheckoutRepository
	WithinTransaction(ctx context.Context, fn func(Transaction) error) error

	GetCatalog(ctx context.Context, profile string) (*quefadomain.Catalog, error)
	GetOrderByOrderID(ctx context.Context, orderID uint) (*quefadomain.Order, error)
	GetOrderByParentOrderID(ctx context.Context, parentOrderID uint) (*quefadomain.Order, error)
	GetOrderByUpstreamID(ctx context.Context, upstreamOrderID string) (*quefadomain.Order, error)
	GetOrderByMerchantNo(ctx context.Context, merchantOrderNo string) (*quefadomain.Order, error)
	ListDuePollOrderIDs(ctx context.Context, now time.Time, limit int) ([]uint, error)
	ListUnappliedPlatformRefunds(ctx context.Context, limit int) ([]uint, error)
	ListPendingCompletionEmails(ctx context.Context, now time.Time, limit int) ([]uint, error)
	ClaimCompletionEmail(ctx context.Context, orderID uint, now, retryAt time.Time) (bool, error)
	ClearCompletionEmail(ctx context.Context, orderID uint) error
}

// CanRefundShopOrder reports whether a Quefa order is eligible for shop-side refund.
func CanRefundShopOrder(qOrder *quefadomain.Order) bool {
	if qOrder == nil {
		return false
	}
	if qOrder.RefundHold || qOrder.Stage == quefadomain.StageSucceeded || qOrder.Stage == quefadomain.StageRecharging {
		return false
	}
	if qOrder.CollectionMode == quefadomain.CollectionModePlatformCollect {
		return false
	}
	return true
}

// MarkOrderRefunded transitions a Quefa order into terminal StageRefunded inside an active transaction.
func MarkOrderRefunded(qOrder *quefadomain.Order, now time.Time) bool {
	if qOrder == nil || qOrder.Stage == quefadomain.StageRefunded {
		return false
	}
	qOrder.Stage = quefadomain.StageRefunded
	qOrder.RetryAllowed = false
	qOrder.PollStopped = true
	qOrder.NextPollAt = nil
	qOrder.UpdatedAt = now
	return true
}
