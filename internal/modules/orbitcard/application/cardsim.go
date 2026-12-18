package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"time"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"github.com/shopspring/decimal"
)

// These limits belong to the synthetic USD fixture only. No gateway or
// account identifier is accepted by the simulator.
const (
	simMaxCents         int64 = 50000
	simMinOpenCents     int64 = 1000
	simMinRetainedCents int64 = 100
)

var (
	simCardKey = regexp.MustCompile(`^[A-Za-z0-9._-]{8,128}$`)
	simUSD     = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})(\.[0-9]{1,2})?$`)
)

func simCents(amount string) (int64, bool) {
	if !simUSD.MatchString(amount) {
		return 0, false
	}
	n, err := decimal.NewFromString(amount)
	return n.Shift(2).IntPart(), err == nil
}

func simAmount(cents int64) string { return decimal.New(cents, -2).StringFixed(2) }

func simCard(book *d.CardBook, id uint) *d.SimCard {
	if id == 0 || id > uint(len(book.Cards)) {
		return nil
	}
	card := &book.Cards[id-1]
	if card.ID != id || card.Currency != "USD" {
		return nil
	}
	return card
}

func simHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// CardAction requires the caller to serialize all operations on one book.
// A request reserves funds and the target card. Only the independent reviewer
// can approve it, and only the original simulated intent can be reconciled.
func CardAction(book *d.CardBook, actor uint, cmd d.CardCommand, now time.Time) error {
	if book == nil || book.Mode != d.ModeMock || book.Currency != "USD" {
		return d.ErrBlocked
	}
	if actor == 0 {
		return d.ErrForbidden
	}
	now = now.UTC()
	switch cmd.Action {
	case "approve", "reject", "verify":
		if cmd.ID == 0 || cmd.ID > uint(len(book.Operations)) || cmd != (d.CardCommand{ID: cmd.ID, Action: cmd.Action}) {
			return d.ErrInvalid
		}
		return reviewCard(book, &book.Operations[cmd.ID-1], actor, cmd, now)
	case "create", "recharge", "refund", "freeze", "unfreeze", "delete":
	default:
		return d.ErrInvalid
	}
	if !simCardKey.MatchString(cmd.Key) || cmd.ID != 0 {
		return d.ErrInvalid
	}
	key := simHash([]byte(cmd.Key))
	body, _ := json.Marshal(cmd)
	fingerprint := simHash(body)
	for _, previous := range book.Operations {
		if previous.KeyHash == key {
			if previous.Actor != actor || previous.Fingerprint != fingerprint {
				return d.ErrConflict
			}
			return nil
		}
	}
	if cmd.Scenario == "" {
		cmd.Scenario = "success"
	}
	if cmd.Action == "create" {
		if cmd.CardID != 0 || cmd.Quantity < 0 || cmd.Quantity > 20 {
			return d.ErrInvalid
		}
	} else if cmd.Quantity != 0 || cmd.CardID == 0 {
		return d.ErrInvalid
	}
	op := d.CardOperation{
		ID: uint(len(book.Operations)) + 1, Action: cmd.Action, CardID: cmd.CardID, CardIDs: []uint{},
		Amount: cmd.Amount, Quantity: max(1, cmd.Quantity), Scenario: cmd.Scenario,
		Status: "awaiting_approval", Actor: actor, KeyHash: key, Fingerprint: fingerprint,
		CreatedAt: now, UpdatedAt: now,
	}
	check, err := checkCardIntent(book, &op, false)
	if err != nil {
		return err
	}
	book.Reserved = simAmount(check.reserved + check.hold)
	if check.card != nil {
		check.card.OperationID = op.ID
	}
	book.Operations = append(book.Operations, op)
	return nil
}

// Validate before changing the ledger, both at request and when posting.
type cardIntent struct {
	card                                  *d.SimCard
	cash, reserved, balance, amount, hold int64
}

func checkCardIntent(book *d.CardBook, op *d.CardOperation, reviewing bool) (cardIntent, error) {
	var check cardIntent
	switch op.Scenario {
	case "success", "failed", "processing", "timeout":
	default:
		return check, d.ErrInvalid
	}
	if (op.Action == "create" && op.CardID != 0) || (op.Action != "create" && op.Quantity != 1) {
		return check, d.ErrInvalid
	}
	cash, cashOK := simCents(book.Balance)
	reserved, reservedOK := simCents(book.Reserved)
	if !cashOK || !reservedOK || reserved > cash {
		return check, d.ErrBlocked
	}
	check.cash, check.reserved = cash, reserved
	if op.Action != "create" {
		card := simCard(book, op.CardID)
		if card == nil {
			return check, d.ErrInvalid
		}
		var expectedOp uint
		if reviewing {
			expectedOp = op.ID
		}
		if card.OperationID != expectedOp || card.OrderID != 0 {
			return check, d.ErrConflict
		}
		balance, ok := simCents(card.Balance)
		expectedStatus := "ACTIVE"
		if op.Action == "unfreeze" {
			expectedStatus = "CANCELLED"
		}
		if !ok || card.Held != "0.00" || card.Status != expectedStatus {
			return check, d.ErrBlocked
		}
		check.card, check.balance = card, balance
	}
	switch op.Action {
	case "create", "recharge", "refund":
		amount, ok := simCents(op.Amount)
		if !ok || amount <= 0 || op.Quantity < 1 || op.Quantity > 20 || amount*int64(op.Quantity) > simMaxCents ||
			(op.Action == "create" && amount < simMinOpenCents) {
			return check, d.ErrInvalid
		}
		check.amount = amount
		if op.Action == "refund" {
			if check.balance-amount < simMinRetainedCents {
				return check, d.ErrBlocked
			}
		} else {
			check.hold = amount * int64(op.Quantity)
			if (!reviewing && check.hold > cash-reserved) || (reviewing && check.hold > reserved) {
				return check, d.ErrBlocked
			}
		}
	case "freeze", "unfreeze", "delete":
		if op.Amount != "" {
			return check, d.ErrInvalid
		}
	default:
		return check, d.ErrInvalid
	}
	return check, nil
}

func reviewCard(book *d.CardBook, op *d.CardOperation, actor uint, cmd d.CardCommand, now time.Time) error {
	if op.ID != cmd.ID {
		return d.ErrConflict
	}
	if cmd.Action == "verify" {
		switch op.Status {
		case "success", "failed":
			return nil
		case "processing", "pending_confirm":
			if op.Approver == 0 || op.Approver == op.Actor {
				return d.ErrForbidden
			}
		default:
			return d.ErrConflict
		}
	} else {
		if actor == op.Actor {
			return d.ErrForbidden
		}
		if op.Status != "awaiting_approval" {
			sameDecision := (cmd.Action == "reject") == (op.Status == "rejected")
			if op.Approver == actor && sameDecision {
				return nil
			}
			return d.ErrConflict
		}
	}
	check, err := checkCardIntent(book, op, true)
	if err != nil {
		return err
	}
	op.UpdatedAt = now
	if cmd.Action == "verify" {
		op.Verifier = actor
	} else {
		op.Approver = actor
	}
	switch {
	case cmd.Action == "reject":
		op.Status = "rejected"
	case cmd.Action == "approve" && op.Scenario == "processing":
		op.Status = "processing"
		return nil
	case cmd.Action == "approve" && op.Scenario == "timeout":
		op.Status = "pending_confirm"
		return nil
	case op.Scenario == "failed":
		op.Status = "failed"
	default:
		op.Status = "success"
		check.post(book, op, now)
	}
	book.Reserved = simAmount(check.reserved - check.hold)
	if check.card != nil {
		check.card.OperationID = 0
	}
	return nil
}

func (c cardIntent) post(book *d.CardBook, op *d.CardOperation, now time.Time) {
	switch op.Action {
	case "create":
		for range op.Quantity {
			id := uint(len(book.Cards)) + 1
			card := d.SimCard{ID: id, Currency: "USD", Status: "ACTIVE", Balance: simAmount(c.amount), Held: "0.00"}
			book.Cards = append(book.Cards, card)
			op.CardIDs = append(op.CardIDs, id)
			c.cash -= c.amount
			book.Balance = simAmount(c.cash)
			recordCardFlow(book, card, op.ID, 0, op.Action, c.amount, now)
		}
		return
	case "freeze":
		c.card.Status = "CANCELLED"
		return
	case "unfreeze":
		c.card.Status = "ACTIVE"
		return
	case "delete":
		c.amount = c.balance
		c.card.Status = "DELETED"
	}
	debit := c.amount
	if op.Action != "recharge" {
		debit = -debit
	}
	book.Balance = simAmount(c.cash - debit)
	c.card.Balance = simAmount(c.balance + debit)
	recordCardFlow(book, *c.card, op.ID, 0, op.Action, c.amount, now)
}

func recordCardFlow(book *d.CardBook, card d.SimCard, opID, orderID uint, action string, amount int64, now time.Time) {
	book.Flows = append(book.Flows, d.CardFlow{
		ID: uint(len(book.Flows)) + 1, Action: action, CardID: card.ID, OperationID: opID, OrderID: orderID,
		Amount: simAmount(amount), CardBalance: card.Balance, Balance: book.Balance, CreatedAt: now.UTC(),
	})
}

// ReserveCard holds a single simulated card for the order until its outcome
// is known. Reconciliation and operator actions use the same locked book.
func ReserveCard(book *d.CardBook, cardID, orderID uint, amount string) error {
	if book == nil || book.Mode != d.ModeMock || book.Currency != "USD" {
		return d.ErrBlocked
	}
	cents, ok := simCents(amount)
	card := simCard(book, cardID)
	if card == nil || orderID == 0 || !ok || cents <= 0 || cents > simMaxCents {
		return d.ErrInvalid
	}
	balance, ok := simCents(card.Balance)
	if !ok || balance < cents || card.Status != "ACTIVE" {
		return d.ErrBlocked
	}
	if card.OperationID != 0 || (card.OrderID == 0 && card.Held != "0.00") ||
		(card.OrderID != 0 && (card.OrderID != orderID || card.Held != simAmount(cents))) {
		return d.ErrConflict
	}
	for _, other := range book.Cards {
		if other.OrderID == orderID && other.ID != cardID {
			return d.ErrConflict
		}
	}
	for _, flow := range book.Flows {
		if flow.OrderID == orderID {
			return d.ErrConflict
		}
	}
	card.OrderID, card.Held = orderID, simAmount(cents)
	return nil
}

// SettleCard either records consumption or releases a confirmed unused hold.
// An unknown order result must leave the hold in place.
func SettleCard(book *d.CardBook, cardID, orderID uint, debit bool, now time.Time) error {
	if book == nil || book.Mode != d.ModeMock || book.Currency != "USD" {
		return d.ErrBlocked
	}
	card := simCard(book, cardID)
	if card == nil || orderID == 0 {
		return d.ErrInvalid
	}
	action := "release"
	if debit {
		action = "spend"
	}
	for _, flow := range book.Flows {
		if flow.OrderID == orderID {
			if flow.CardID == cardID && flow.Action == action {
				return nil
			}
			return d.ErrConflict
		}
	}
	if card.OrderID != orderID || card.OperationID != 0 {
		return d.ErrConflict
	}
	held, heldOK := simCents(card.Held)
	balance, balanceOK := simCents(card.Balance)
	if !heldOK || held <= 0 || held > simMaxCents || !balanceOK || held > balance {
		return d.ErrBlocked
	}
	if debit {
		card.Balance = simAmount(balance - held)
	}
	card.OrderID, card.Held = 0, "0.00"
	recordCardFlow(book, *card, 0, orderID, action, held, now)
	return nil
}
