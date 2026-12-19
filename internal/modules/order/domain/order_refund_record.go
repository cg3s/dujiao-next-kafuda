package domain

import (
	"time"

	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

// OrderRefundRecord 退款记录
type OrderRefundRecord struct {
	ID                       uint         `gorm:"primarykey" json:"id"`
	UserID                   uint         `gorm:"index;not null;default:0" json:"user_id"`
	GuestEmail               string       `gorm:"index;type:varchar(255)" json:"guest_email,omitempty"`
	OrderID                  uint         `gorm:"index;not null" json:"order_id"`
	Type                     string       `gorm:"index;type:varchar(32);not null" json:"type"`
	Amount                   money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"amount"`
	PaymentFeeRefunded       bool         `gorm:"not null;default:false" json:"payment_fee_refunded"`
	PaymentFeeRefundedAmount money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"payment_fee_refunded_amount"`
	Currency                 string       `gorm:"type:varchar(16);not null;default:''" json:"currency"`
	Remark                   string       `gorm:"type:text" json:"remark,omitempty"`
	CreatedAt                time.Time    `gorm:"index" json:"created_at"`
	UpdatedAt                time.Time    `gorm:"index" json:"updated_at"`
	DeletedAt                *time.Time   `gorm:"index" json:"-"`
}

// TableName 指定表名
func (OrderRefundRecord) TableName() string {
	return "order_refund_records"
}

// CalculatePaymentFeeRefundAmount 按退款比例分摊原支付手续费，并处理累计退款的舍入尾差。
func CalculatePaymentFeeRefundAmount(
	paymentAmount, paymentFee, refundedPrincipalBefore, refundedFeeBefore, refundAmount decimal.Decimal,
) decimal.Decimal {
	return money.CalculatePaymentFeeRefundAmount(paymentAmount, paymentFee, refundedPrincipalBefore, refundedFeeBefore, refundAmount)
}

const (
	RefundReview    = "review"
	RefundUpstream  = "upstream"
	RefundManual    = "manual"
	RefundReady     = "ready"
	RefundChecking  = "checking"
	RefundException = "exception"
	RefundSucceeded = "refunded"
	RefundRejected  = "rejected"
	RefundOriginal  = "original"
	RefundBalance   = "wallet"
)

// SelfRefund is a single immutable full-order claim. The public API exposes
// only a projection, never the payment reference or internal review details.
type SelfRefund struct {
	ID               uint         `gorm:"primaryKey" json:"id"`
	OrderID          uint         `gorm:"uniqueIndex;not null" json:"order_id"`
	OrderNo          string       `gorm:"index" json:"order_no"`
	ChildID          uint         `json:"-"`
	Number           string       `gorm:"uniqueIndex;size:48" json:"number"`
	Owner            string       `gorm:"index;size:64" json:"-"`
	Status           string       `gorm:"index;size:24" json:"status"`
	PreviousStatus   string       `json:"-"`
	Method           string       `json:"method"`
	Reason           string       `json:"reason"`
	Note             string       `json:"note"`
	Amount           money.Amount `gorm:"type:decimal(20,2)" json:"amount"`
	Wallet           money.Amount `gorm:"type:decimal(20,2)" json:"wallet"`
	Online           money.Amount `gorm:"type:decimal(20,2)" json:"online"`
	Currency         string       `json:"currency"`
	PaymentID        uint         `json:"payment_id"`
	ChannelID        uint         `json:"channel_id"`
	Provider         string       `json:"provider"`
	Trade            string       `json:"trade"`
	GatewayOrder     string       `json:"gateway_order"`
	Collection       string       `json:"collection"`
	MerchantOrder    string       `json:"-"`
	UpstreamAmount   money.Amount `gorm:"type:decimal(20,2)" json:"upstream_amount"`
	UpstreamDone     bool         `json:"upstream_done"`
	UpstreamRef      string       `json:"upstream_ref"`
	UpstreamID       string       `json:"upstream_id"`
	RetailDispatched bool         `json:"retail_dispatched"`
	ReceiptKey       *string      `gorm:"uniqueIndex;size:64" json:"-"`
	ExternalRef      string       `json:"external_ref"`
	AdminID          uint         `json:"admin_id"`
	ReviewNote       string       `json:"review_note"`
	Attempts         int          `json:"attempts"`
	NextCheck        *time.Time   `gorm:"index" json:"next_check"`
	CreatedAt        time.Time    `json:"created_at"`
	UpdatedAt        time.Time    `json:"updated_at"`
}

func (SelfRefund) TableName() string { return "order_self_refunds" }

type RefundPolicy struct {
	ID       uint            `gorm:"primaryKey" json:"-"`
	Enabled  bool            `json:"enabled"`
	Guest    bool            `json:"guest"`
	Member   bool            `json:"member"`
	Wallet   bool            `json:"wallet"`
	Original bool            `json:"original"`
	Hours    int             `json:"hours"`
	Limit    int             `json:"limit"`
	Daily    int             `json:"daily"`
	Channels []uint          `gorm:"serializer:json;type:text" json:"channels"`
	Products map[uint]string `gorm:"serializer:json;type:text" json:"products"`
}

func (RefundPolicy) TableName() string { return "order_refund_policies" }
