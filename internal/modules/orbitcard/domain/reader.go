package domain

// Read models are allowlists. Missing fees, limits and inventory are unknown,
// not zero or unlimited. A region code alone is never a price quote.
type Plans struct {
	Enabled  bool   `json:"enabled"`
	TierID   int64  `json:"tier_id"`
	TierName string `json:"tier_name"`
	Plans    []Plan `json:"plans"`
}

type Plan struct {
	Type                 string  `json:"type"`
	Name                 string  `json:"name"`
	Category             string  `json:"category"`
	ServiceCode          string  `json:"service_code"`
	ServiceFee           *Amount `json:"service_fee"`
	FeeConfigured        bool    `json:"fee_configured"`
	RequiresSeatQuantity bool    `json:"requires_seat_quantity"`
	SeatConfiguration    string  `json:"seat_configuration,omitempty"`
}

type Region struct {
	Code           string `json:"code"`
	Default        bool   `json:"default"`
	QuotedAmount   string `json:"quoted_amount,omitempty"`
	QuotedCurrency string `json:"quoted_currency,omitempty"`
}

type Balance struct {
	AvailableBalance     Amount `json:"available_balance"`
	FrozenBalance        Amount `json:"frozen_balance"`
	TotalBalance         Amount `json:"total_balance"`
	PendingDepositAmount Amount `json:"pending_deposit_amount"`
	EstimatedCardBalance Amount `json:"estimated_card_balance"`
	UpdatedAt            string `json:"updated_at"`
}

type CardProduct struct {
	ProductCode           string  `json:"product_code"`
	CardType              string  `json:"card_type"`
	Network               string  `json:"network"`
	IssuingArea           string  `json:"issuing_area"`
	OpenCardInventoryMode string  `json:"open_card_inventory_mode"`
	RemainingOpenCardNum  *int64  `json:"remaining_open_card_num"`
	MinInitialAmount      *Amount `json:"min_initial_amount"`
	MinRetainedBalance    *Amount `json:"min_retained_balance"`
	OpenCardFee           *Amount `json:"open_card_fee,omitempty"`
	RechargeFee           *Amount `json:"recharge_fee,omitempty"`
	Currency              string  `json:"currency,omitempty"`
}

type Card struct {
	CardID      int64   `json:"card_id"`
	ProductCode string  `json:"product_code"`
	Status      string  `json:"status"`
	LastFour    string  `json:"last_four"`
	Balance     *Amount `json:"balance"`
}

type Transaction struct {
	CardID                int64   `json:"card_id"`
	TransactionID         string  `json:"transaction_id"`
	TransactionType       string  `json:"transaction_type"`
	Status                string  `json:"status"`
	AuthorizationCurrency string  `json:"authorization_currency"`
	AuthorizationAmount   *Amount `json:"authorization_amount"`
	SettlementCurrency    string  `json:"settlement_currency"`
	SettlementAmount      *Amount `json:"settlement_amount"`
}

type Flow struct {
	OrderNo   string  `json:"order_no"`
	Status    string  `json:"status"`
	Amount    *Amount `json:"amount"`
	FeeAmount *Amount `json:"fee_amount"`
}

// Summary is only a list entry. It can never constitute proof of delivery.
type Summary struct {
	SubscriptionRef
	Status     string    `json:"status"`
	Stage      string    `json:"stage,omitempty"`
	FeeStatus  FeeStatus `json:"fee_status"`
	ServiceFee *Amount   `json:"service_fee"`
}
