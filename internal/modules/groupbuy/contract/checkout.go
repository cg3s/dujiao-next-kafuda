package contract

import (
	"errors"
	"time"

	"github.com/dujiao-next/internal/shared/money"
)

var (
	ErrRequote   = errors.New("group buy quote changed")
	ErrVerifying = errors.New("group buy payment verifying")
)

// Selection is bound to the authenticated main-site checkout.
type Selection struct {
	Intent         string `json:"group_buy_intent"`
	QuoteID        string `json:"group_buy_quote_id"`
	Confirmed      bool   `json:"group_buy_confirmed"`
	ChannelID      uint   `json:"channel_id"`
	UseBalance     bool   `json:"use_balance"`
	IdempotencyKey string `json:"-"`
	Fingerprint    string `json:"-"`
}

func (s Selection) Requested() bool { return s.Intent != "" || s.QuoteID != "" || s.Confirmed }

type Pricing struct {
	Selection
	UserID, ProductID, SKUID        uint
	Currency, Mode, FulfillmentType string
	Total, Goods, Cost, Floor       money.Amount
	AffiliateProfileID              *uint
	MemberLevelID                   *uint
	CustomerFeeEnabled              bool
	HasDiscount                     bool
}

type Breakdown struct {
	Wallet money.Amount `json:"wallet"`
	Online money.Amount `json:"online"`
	Reward money.Amount `json:"reward"`
}

type Quote struct {
	Eligible    bool         `json:"eligible"`
	Reason      string       `json:"reason,omitempty"`
	QuoteID     string       `json:"quote_id"`
	RuleVersion int          `json:"rule_version"`
	Mode        string       `json:"mode"`
	Currency    string       `json:"currency"`
	Total       money.Amount `json:"total"`
	Ordinary    Breakdown    `json:"ordinary"`
	Team        Breakdown    `json:"team"`
	ExpiresAt   time.Time    `json:"expires_at"`
}

type Frozen struct {
	Fee                money.Amount `json:"-"`
	CustomerFeeEnabled bool         `json:"-"`
	ChannelID          uint         `json:"channel_id"`
	UseBalance         bool         `json:"use_balance"`
	Wallet             money.Amount `json:"wallet"`
	Online             money.Amount `json:"online"`
	Mode               string       `json:"mode"`
	PaymentID          uint         `json:"-"`
	Verifying          bool         `json:"verifying"`
}

// Checkout runs Reserve, Frozen (tx != nil), and Dispatch in the caller's existing transaction.
type Checkout interface {
	Preview(Pricing) (*Quote, error)
	FindCreated(userID uint, selection Selection) (uint, error)
	Reserve(tx any, pricing Pricing, orderID, childID uint) error
	Frozen(tx any, orderID uint) (*Frozen, error)
	Dispatch(tx any, orderID, paymentID uint, at time.Time) error
}

// OrderRoleDirectory resolves group-buy membership roles ("leader" or "member") by parent order ID.
type OrderRoleDirectory interface {
	OrderRoles(orderIDs []uint) (map[uint]string, error)
}
