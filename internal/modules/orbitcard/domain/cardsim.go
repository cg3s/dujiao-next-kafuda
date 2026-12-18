package domain

import (
	"slices"
	"time"
)

// CardBook is a self-contained synthetic USD ledger. It has no mapping to
// supplier cards, credentials, site wallets, or payments. Deleted cards remain
// in the append-only list so their IDs cannot be reused.
type CardBook struct {
	Mode            string          `json:"mode"`
	Currency        string          `json:"currency"`
	Balance         string          `json:"balance"`
	Reserved        string          `json:"reserved"`
	FeeBalanceUSDT  string          `json:"fee_balance_usdt"`
	FeeReservedUSDT string          `json:"fee_reserved_usdt"`
	Cards           []SimCard       `json:"cards"`
	Operations      []CardOperation `json:"operations"`
	Flows           []CardFlow      `json:"flows"`
}

type SimCard struct {
	ID          uint   `json:"id"`
	Currency    string `json:"currency"`
	Status      string `json:"status"`
	Balance     string `json:"balance"`
	OperationID uint   `json:"operation_id"`
	OrderID     uint   `json:"order_id"`
	Held        string `json:"held"`
}

type CardCommand struct {
	Action   string `json:"action"`
	Amount   string `json:"amount,omitempty"`
	CardID   uint   `json:"card_id,omitempty"`
	Key      string `json:"key,omitempty"`
	ID       uint   `json:"id,omitempty"`
	Scenario string `json:"scenario,omitempty"`
	Quantity int    `json:"quantity,omitempty"`
}

type CardOperation struct {
	ID          uint      `json:"id"`
	Action      string    `json:"action"`
	CardID      uint      `json:"card_id"`
	Amount      string    `json:"amount"`
	Quantity    int       `json:"quantity"`
	Scenario    string    `json:"scenario"`
	Status      string    `json:"status"`
	Actor       uint      `json:"actor"`
	Approver    uint      `json:"approver"`
	Verifier    uint      `json:"verifier,omitempty"`
	CardIDs     []uint    `json:"card_ids"`
	KeyHash     string    `json:"key_hash,omitempty"`
	Fingerprint string    `json:"fingerprint,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type CardFlow struct {
	ID          uint      `json:"id"`
	Action      string    `json:"action"`
	CardID      uint      `json:"card_id"`
	OperationID uint      `json:"operation_id"`
	OrderID     uint      `json:"order_id"`
	Amount      string    `json:"amount"`
	CardBalance string    `json:"card_balance"`
	Balance     string    `json:"balance"`
	CreatedAt   time.Time `json:"created_at"`
}

func NewCardBook() CardBook {
	return CardBook{
		Mode: ModeMock, Currency: "USD", Balance: "1000.00", Reserved: "0.00",
		FeeBalanceUSDT: "50.00", FeeReservedUSDT: "0.00",
		Cards:      []SimCard{{ID: 1, Currency: "USD", Status: "ACTIVE", Balance: "100.00", Held: "0.00"}},
		Operations: []CardOperation{}, Flows: []CardFlow{},
	}
}

// Public drops persistence-only idempotency digests without mutating the
// operations in the transaction that is about to save this book.
func (book CardBook) Public() CardBook {
	book.Operations = slices.Clone(book.Operations)
	for i := range book.Operations {
		book.Operations[i].KeyHash = ""
		book.Operations[i].Fingerprint = ""
	}
	return book
}
