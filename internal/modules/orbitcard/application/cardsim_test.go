package application

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

func cardStep(t *testing.T, book *d.CardBook, actor uint, cmd d.CardCommand, want error) {
	t.Helper()
	before, err := json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}
	if got := CardAction(book, actor, cmd, time.Unix(1700000000, 0)); got != want {
		t.Fatalf("action=%q, actor=%d: got %v, want %v", cmd.Action, actor, got, want)
	}
	after, err := json.Marshal(book)
	if err != nil {
		t.Fatal(err)
	}
	if want != nil && !bytes.Equal(before, after) {
		t.Fatal("rejected command modified the ledger")
	}
	if cmd.Key != "" && bytes.Contains(after, []byte(cmd.Key)) {
		t.Fatal("stored a raw idempotency key")
	}
	// Every step crosses the same JSON serialization boundary as a restart.
	var restored d.CardBook
	if err := json.Unmarshal(after, &restored); err != nil {
		t.Fatal(err)
	}
	*book = restored
}

func TestCardApprovalAndRecoveryKeepExactlyOneHold(t *testing.T) {
	for _, tc := range []struct{ scenario, state string }{{"timeout", "pending_confirm"}, {"processing", "processing"}} {
		t.Run(tc.scenario, func(t *testing.T) {
			b := d.NewCardBook()
			cmd := d.CardCommand{Action: "recharge", CardID: 1, Amount: "20.01", Scenario: tc.scenario, Key: "demo-recharge-001"}
			verify := d.CardCommand{Action: "verify", ID: 1}
			approve := d.CardCommand{Action: "approve", ID: 1}
			cardStep(t, &b, 1, cmd, nil)
			cardStep(t, &b, 1, cmd, nil)
			cardStep(t, &b, 2, cmd, d.ErrConflict)
			changed := cmd
			changed.Amount = "20.02"
			cardStep(t, &b, 1, changed, d.ErrConflict)
			cardStep(t, &b, 1, approve, d.ErrForbidden)
			cardStep(t, &b, 2, verify, d.ErrConflict)
			cardStep(t, &b, 2, d.CardCommand{Action: "approve", ID: 1, Amount: "100"}, d.ErrInvalid)
			cardStep(t, &b, 2, approve, nil)
			cardStep(t, &b, 2, approve, nil)
			cardStep(t, &b, 2, d.CardCommand{Action: "reject", ID: 1}, d.ErrConflict)
			cardStep(t, &b, 1, d.CardCommand{Action: "delete", CardID: 1, Key: "demo-delete-001"}, d.ErrConflict)
			if err := ReserveCard(&b, 1, 3, "4"); err != d.ErrConflict {
				t.Fatalf("overlapped unresolved funding: %v", err)
			}
			if len(b.Operations) != 1 || b.Operations[0].Status != tc.state || b.Reserved != "20.01" || b.Balance != "1000.00" || b.Cards[0].OperationID != 1 || len(b.Flows) != 0 {
				t.Fatalf("pending state: %+v", b)
			}
			cardStep(t, &b, 3, verify, nil)
			cardStep(t, &b, 3, verify, nil)
			cardStep(t, &b, 1, cmd, nil)
			cardStep(t, &b, 2, approve, nil)
			op := b.Operations[0]
			if op.Status != "success" || op.Approver != 2 || op.Verifier != 3 || b.Reserved != "0.00" || b.Balance != "979.99" || b.Cards[0].Balance != "120.01" || b.Cards[0].OperationID != 0 || len(b.Flows) != 1 || b.Flows[0].Amount != "20.01" {
				t.Fatalf("recovered state: %+v", b)
			}
		})
	}
}

func TestCardBatchReservationsAndFailures(t *testing.T) {
	b := d.NewCardBook()
	first := d.CardCommand{Action: "create", Amount: "25.00", Quantity: 20, Scenario: "processing", Key: "demo-batch-01"}
	second := d.CardCommand{Action: "create", Amount: "500", Scenario: "failed", Key: "demo-single-02"}
	third := d.CardCommand{Action: "create", Amount: "10.00", Key: "demo-single-03"}
	cardStep(t, &b, 1, first, nil)
	cardStep(t, &b, 2, d.CardCommand{Action: "approve", ID: 1}, nil)
	cardStep(t, &b, 1, second, nil)
	cardStep(t, &b, 1, third, d.ErrBlocked)
	if b.Reserved != "1000.00" || len(b.Cards) != 1 {
		t.Fatalf("reserved too early: %+v", b)
	}
	cardStep(t, &b, 2, d.CardCommand{Action: "approve", ID: 2}, nil)
	cardStep(t, &b, 1, third, nil)
	cardStep(t, &b, 1, d.CardCommand{Action: "reject", ID: 3}, d.ErrForbidden)
	cardStep(t, &b, 2, d.CardCommand{Action: "reject", ID: 3}, nil)
	cardStep(t, &b, 2, d.CardCommand{Action: "reject", ID: 3}, nil)
	cardStep(t, &b, 2, d.CardCommand{Action: "approve", ID: 3}, d.ErrConflict)
	if b.Operations[1].Status != "failed" || b.Operations[2].Status != "rejected" || b.Reserved != "500.00" || len(b.Flows) != 0 {
		t.Fatalf("unreleased funds: %+v", b)
	}
	cardStep(t, &b, 2, d.CardCommand{Action: "verify", ID: 1}, nil)
	cardStep(t, &b, 1, first, nil)
	if b.Balance != "500.00" || b.Reserved != "0.00" || len(b.Cards) != 21 || len(b.Flows) != 20 || len(b.Operations[0].CardIDs) != 20 {
		t.Fatalf("wrong batch: %+v", b)
	}
	for i, id := range b.Operations[0].CardIDs {
		if id != uint(i+2) || b.Flows[i].CardID != id || b.Flows[i].OperationID != 1 || b.Cards[id-1].Balance != "25.00" {
			t.Fatalf("wrong result at batch index %d", i)
		}
	}
}

func TestCardLifecycleAndRetainedBalance(t *testing.T) {
	b := d.NewCardBook()
	apply := func(cmd d.CardCommand) {
		t.Helper()
		cardStep(t, &b, 1, cmd, nil)
		cardStep(t, &b, 2, d.CardCommand{Action: "approve", ID: uint(len(b.Operations))}, nil)
	}
	cardStep(t, &b, 1, d.CardCommand{Action: "refund", CardID: 1, Amount: "99.01", Key: "demo-too-much"}, d.ErrBlocked)
	apply(d.CardCommand{Action: "refund", CardID: 1, Amount: "99.00", Key: "demo-refund"})
	if b.Cards[0].Balance != "1.00" || b.Balance != "1099.00" {
		t.Fatalf("invalid refund: %+v", b)
	}
	apply(d.CardCommand{Action: "freeze", CardID: 1, Key: "demo-freeze"})
	if b.Cards[0].Status != "CANCELLED" || ReserveCard(&b, 1, 1, "0.50") != d.ErrBlocked {
		t.Fatal("frozen card available")
	}
	del := d.CardCommand{Action: "delete", CardID: 1, Key: "demo-delete"}
	cardStep(t, &b, 1, del, d.ErrBlocked)
	apply(d.CardCommand{Action: "unfreeze", CardID: 1, Key: "demo-unfreeze"})
	apply(del)
	cardStep(t, &b, 1, del, nil)
	if b.Cards[0].Status != "DELETED" || b.Cards[0].Balance != "0.00" || b.Balance != "1100.00" || len(b.Flows) != 2 || b.Flows[1].Amount != "1.00" {
		t.Fatalf("incorrect closing funds: %+v", b)
	}
	cardStep(t, &b, 1, d.CardCommand{Action: "recharge", CardID: 1, Amount: "1.00", Key: "demo-recharge"}, d.ErrBlocked)
}

func TestCardOrderReservationAndRelease(t *testing.T) {
	b := d.NewCardBook()
	cardStep(t, &b, 1, d.CardCommand{Action: "create", Amount: "15.00", Key: "demo-card-002"}, nil)
	cardStep(t, &b, 2, d.CardCommand{Action: "approve", ID: 1}, nil)
	if ReserveCard(&b, 1, 10, "3.14") != nil || ReserveCard(&b, 1, 10, "3.14") != nil || ReserveCard(&b, 1, 10, "3.15") != d.ErrConflict ||
		ReserveCard(&b, 1, 11, "2.00") != d.ErrConflict || ReserveCard(&b, 2, 10, "3.14") != d.ErrConflict {
		t.Fatal("card and order holds must be mutually exclusive")
	}
	cardStep(t, &b, 1, d.CardCommand{Action: "freeze", CardID: 1, Key: "demo-freeze"}, d.ErrConflict)
	now := time.Unix(1700000100, 0)
	if SettleCard(&b, 1, 11, true, now) != d.ErrConflict || SettleCard(&b, 1, 10, true, now) != nil || SettleCard(&b, 1, 10, true, now) != nil ||
		SettleCard(&b, 1, 10, false, now) != d.ErrConflict || ReserveCard(&b, 2, 10, "3.14") != d.ErrConflict {
		t.Fatal("payment did not settle once")
	}
	if ReserveCard(&b, 1, 11, "96.87") != d.ErrBlocked || ReserveCard(&b, 1, 11, "96.86") != nil ||
		SettleCard(&b, 1, 11, false, now) != nil || SettleCard(&b, 1, 11, false, now) != nil || SettleCard(&b, 1, 11, true, now) != d.ErrConflict {
		t.Fatal("unused hold did not release exactly once")
	}
	if b.Cards[0].Balance != "96.86" || b.Cards[0].Held != "0.00" || b.Cards[0].OrderID != 0 || len(b.Flows) != 3 ||
		b.Flows[1].Action != "spend" || b.Flows[2].Action != "release" || b.Balance != "985.00" {
		t.Fatalf("wrong order accounting: %+v", b)
	}
}

func TestCardSimulatorRejectsInvalidCommandsAndLiveModes(t *testing.T) {
	b := d.NewCardBook()
	for _, amount := range []string{"", "-1", "0", "500.01", "0.001", "1e2", "1.0 ", "3 4"} {
		cardStep(t, &b, 1, d.CardCommand{Action: "recharge", CardID: 1, Amount: amount, Key: "demo-invalid"}, d.ErrInvalid)
	}
	for _, cmd := range []d.CardCommand{
		{Action: "create", Amount: "9.99", Key: "demo-low"},
		{Action: "create", Amount: "12", Key: "demo-large", Quantity: 21},
		{Action: "create", Amount: "300", Key: "demo-limit", Quantity: 2},
		{Action: "create", Amount: "10", Key: "demo-keys", CardID: 1},
		{Action: "refund", Amount: "10", Key: "demo-keys", CardID: 1, Quantity: 2},
		{Action: "recharge", Amount: "10", Key: "demo-keys", CardID: 1, Scenario: "untrusted"},
		{Action: "freeze", CardID: 1, Key: "free text"},
		{Action: "delete", CardID: 1, Key: "demo-close", Amount: "100"},
		{Action: "other", CardID: 1, Key: "demo-other"},
		{Action: "approve", ID: 99},
	} {
		cardStep(t, &b, 1, cmd, d.ErrInvalid)
	}
	cmd := d.CardCommand{Action: "recharge", CardID: 1, Key: "demo-live", Amount: "5.00"}
	cardStep(t, &b, 0, cmd, d.ErrForbidden)
	cardStep(t, &b, 1, cmd, nil)
	b.Cards[0].Status = "CANCELLED"
	cardStep(t, &b, 2, d.CardCommand{Action: "approve", ID: 1}, d.ErrBlocked)
	for _, mode := range []string{"", "live", "read_only"} {
		b.Mode = mode
		cardStep(t, &b, 1, cmd, d.ErrBlocked)
		if ReserveCard(&b, 1, 1, "1") != d.ErrBlocked || SettleCard(&b, 1, 1, false, time.Time{}) != d.ErrBlocked {
			t.Fatalf("unsafe mode %q", mode)
		}
	}
}
