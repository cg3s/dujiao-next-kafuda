package contract

import (
	"context"
	"time"

	"github.com/dujiao-next/internal/shared/money"
)

// InvoiceReissueGateway handles stand-alone online collections for paid orders.
// Callers must authorize the original order and load the request on the server.
type InvoiceReissueGateway interface {
	ListInvoiceReissueChannels(input InvoiceReissueInput) ([]InvoiceReissueChannel, error)
	CreateInvoiceReissuePayment(ctx context.Context, input InvoiceReissueInput) (*InvoiceReissuePayment, error)
	GetInvoiceReissuePayment(ctx context.Context, requestNo string, paymentID uint, capture bool) (*InvoiceReissuePayment, error)
}

type InvoiceReissueInput struct {
	UserID                uint
	MemberLevelID         *uint
	RequestNo             string
	OrderNo               string
	GuestEmail            string
	ChannelID             uint
	Amount                money.Amount
	ExpectedPayableAmount money.Amount
	Currency              string
	AllowedChannelIDs     []uint // nil means unrestricted; non-nil empty means no shared channel.
	ClientIP              string
	RequestScheme         string
	ExpiresAt             time.Time
}

type InvoiceReissueChannel struct {
	ID              uint         `json:"id"`
	Name            string       `json:"name"`
	Icon            string       `json:"icon,omitempty"`
	ProviderType    string       `json:"provider_type"`
	ChannelType     string       `json:"channel_type"`
	InteractionMode string       `json:"interaction_mode"`
	FeeAmount       money.Amount `json:"fee_amount"`
	PayableAmount   money.Amount `json:"payable_amount"`
}

type InvoiceReissuePayment struct {
	PaymentID       uint         `json:"payment_id"`
	ChannelID       uint         `json:"channel_id"`
	ProviderType    string       `json:"provider_type"`
	ChannelType     string       `json:"channel_type"`
	InteractionMode string       `json:"interaction_mode"`
	Amount          money.Amount `json:"amount"`
	Currency        string       `json:"currency"`
	Status          string       `json:"status"`
	PayURL          string       `json:"pay_url,omitempty"`
	QRCode          string       `json:"qr_code,omitempty"`
	ExpiresAt       *time.Time   `json:"expires_at,omitempty"`
	ReviewRequired  bool         `json:"review_required"`
}
