package application

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"time"

	c "github.com/dujiao-next/internal/modules/orbitcard/contract"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

type Command struct {
	Version  uint64     `json:"version"`
	Action   string     `json:"action"`
	SKU      string     `json:"sku"`
	OrderID  uint       `json:"order_id"`
	CardID   uint       `json:"card_id"`
	Buyer    string     `json:"buyer"`
	Scenario string     `json:"scenario"`
	Pricing  *d.Pricing `json:"pricing"`
}

func (s *Service) Simulation(ctx context.Context, actor uint) (*d.Workspace, error) {
	if actor == 0 {
		return nil, d.ErrForbidden
	}
	return s.store.Workspace(ctx, actor)
}

func (s *Service) Advance(ctx context.Context, actor uint, cmd Command) (*d.Workspace, error) {
	if actor == 0 {
		return nil, d.ErrForbidden
	}
	var out *d.Workspace
	err := s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		w, err := r.Workspace(actor)
		if err != nil {
			return err
		}
		if w.Version != cmd.Version {
			return d.ErrConflict
		}
		// Pending state is the durable work queue. Claim the oldest item
		// under the same lock as settlement. Never replay a submission.
		if cmd.Action == "recover" {
			if cmd != (Command{Version: w.Version, Action: "recover"}) {
				return d.ErrInvalid
			}
			cmd = nextRecovery(w)
			if cmd.OrderID == 0 {
				return d.ErrConflict
			}
		}
		// Stopping new sales must not strand existing holds.
		switch cmd.Action {
		case "query", "reconcile", "verify", "refund":
		default:
			if !cfg.Enabled || cfg.Mode != d.ModeMock {
				return d.ErrBlocked
			}
		}
		if err := s.advance(ctx, cfg, w, cmd); err != nil {
			return err
		}
		w.Version++
		if err := r.SaveWorkspace(w); err != nil {
			return err
		}
		out = w
		ref := ""
		if cmd.Action == "checkout" {
			ref = w.Orders[0].ChildNo
		} else if cmd.OrderID != 0 {
			ref = strconv.FormatUint(uint64(cmd.OrderID), 10)
		} else if cmd.Action == "price" || cmd.Action == "add" || cmd.Action == "remove" {
			ref = cmd.SKU
		}
		return s.audit(r, actor, "simulation."+cmd.Action, ref, w.Version)
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func nextRecovery(w *d.Workspace) Command {
	for i := len(w.Orders) - 1; i >= 0; i-- {
		o := w.Orders[i]
		switch {
		case o.Stage == "processing":
			return Command{Action: "query", OrderID: o.ID}
		case o.Stage == "uncertain", o.Stage == "completed" && o.Delivered && o.FeeStatus == d.FeeChargePending:
			return Command{Action: "reconcile", OrderID: o.ID}
		}
	}
	return Command{}
}

func (s *Service) advance(ctx context.Context, cfg *d.Settings, w *d.Workspace, cmd Command) error {
	now := s.now()
	if cmd.Action == "sync" {
		if s.mock.Catalog == nil {
			return d.ErrBlocked
		}
		// This is a pure local fixture. No live reader is reachable in this transaction.
		quotes, err := s.mock.Catalog(ctx)
		if err != nil {
			return err
		}
		return syncDemo(w, quotes, now)
	}
	if cmd.Action == "remove" {
		i := slices.Index(w.Cart, cmd.SKU)
		if i < 0 {
			return d.ErrInvalid
		}
		w.Cart = slices.Delete(w.Cart, i, i+1)
		return nil
	}
	if cmd.Action == "add" || cmd.Action == "price" || cmd.Action == "checkout" {
		idx := slices.IndexFunc(w.SKUs, func(sku d.SKU) bool { return sku.Code == cmd.SKU })
		if idx < 0 {
			return d.ErrInvalid
		}
		sku := w.SKUs[idx]
		if cmd.Action == "price" {
			if cmd.Pricing == nil {
				return d.ErrInvalid
			}
			next, err := d.SimPrice(sku.Code, sku.SimQuote, *cmd.Pricing)
			if err != nil {
				return err
			}
			w.SKUs[idx] = next
			return nil
		}
		if !sku.Available || w.SyncedAt == nil || !now.Before(w.SyncedAt.Add(time.Hour)) {
			return d.ErrBlocked
		}
		slot := slices.Index(w.Cart, sku.Code)
		if cmd.Action == "add" {
			if slot >= 0 {
				return d.ErrConflict
			}
			w.Cart = append(w.Cart, sku.Code)
			return nil
		}
		if slot < 0 || cmd.Buyer != "member" && cmd.Buyer != "guest" {
			return d.ErrInvalid
		}
		switch cmd.Scenario {
		case "success", "failed", "timeout", "late_success", "captcha", "captcha_rotate", "fee_pending":
		default:
			return d.ErrInvalid
		}
		cfg.NextOrder++
		id := cfg.NextOrder
		no := fmt.Sprintf("OCSIM-%08d", id)
		order := d.SimOrder{ID: id, OrderNo: no, ChildNo: no + "-1", Buyer: cmd.Buyer, Scenario: cmd.Scenario, SKU: sku, Stage: "pending_payment", FeeStatus: d.FeeNone, CreatedAt: now}
		w.Orders = append([]d.SimOrder{order}, w.Orders...)
		w.Cart = slices.Delete(w.Cart, slot, slot+1)
		return nil
	}
	i := slices.IndexFunc(w.Orders, func(o d.SimOrder) bool { return o.ID == cmd.OrderID })
	if i < 0 {
		return d.ErrInvalid
	}
	o := &w.Orders[i]
	switch cmd.Action {
	case "pay":
		if o.Stage != "pending_payment" {
			return d.ErrConflict
		}
		current := slices.IndexFunc(w.SKUs, func(row d.SKU) bool { return row == o.SKU })
		if current < 0 || w.SyncedAt == nil || !now.Before(w.SyncedAt.Add(time.Hour)) {
			return d.ErrConflict
		}
		o.Stage = "awaiting_authorization"
	case "authorize":
		if o.Stage != "awaiting_authorization" {
			return d.ErrConflict
		}
		if err := s.admitMock(ctx, cfg, o, cmd.CardID); err != nil {
			return err
		}
		o.CardID = cmd.CardID
		o.Stage = "processing"
		if err := reserveServiceFee(&cfg.Book, o); err != nil {
			return err
		}
	case "verify":
		if o.Stage != "awaiting_captcha" {
			return d.ErrConflict
		}
		o.VerificationRound++
		o.Stage = "processing"
	case "query", "reconcile":
		feeOnly := o.Delivered && o.Stage == "completed" && o.FeeStatus == d.FeeChargePending
		if cmd.Action == "query" && o.Stage != "processing" || cmd.Action == "reconcile" && o.Stage != "uncertain" && !feeOnly {
			return d.ErrConflict
		}
		if s.mock.Result == nil {
			return d.ErrBlocked
		}
		evidence, err := s.mock.Result(*o)
		if err != nil {
			return err
		}
		if evidence.ClientOrderNo != o.ChildNo || evidence.TaskNo != fmt.Sprintf("DEMO-SUB-%d", o.ID) || evidence.PlanType != o.SKU.PlanType ||
			evidence.Region != o.SKU.Region || evidence.ServiceCode != o.SKU.ServiceCode || evidence.SeatConfiguration != o.SKU.SeatConfiguration {
			return d.ErrEvidenceMismatch
		}
		if evidence.Outcome == d.Succeeded {
			if err := validateSpend(cfg.Book, *o, evidence); err != nil {
				return err
			}
		}
		if feeOnly {
			if evidence.Outcome != d.Succeeded || evidence.QuerySource != "upstream" || evidence.FeeStatus != d.FeeSettled {
				return d.ErrEvidenceMismatch
			}
			return applyServiceFee(&cfg.Book, o, evidence)
		}
		if err := applyServiceFee(&cfg.Book, o, evidence); err != nil {
			return err
		}
		o.SubscriptionCancelled = evidence.SubscriptionCancelled
		switch evidence.Outcome {
		case d.Pending:
			if evidence.Stage == "awaiting_captcha" {
				o.Stage = "awaiting_captcha"
			}
		case d.Succeeded, d.Failed:
			if evidence.QuerySource != "upstream" {
				return d.ErrEvidenceMismatch
			}
			success := evidence.Outcome == d.Succeeded
			if err := SettleCard(&cfg.Book, o.CardID, o.ID, success, now); err != nil {
				return err
			}
			if success {
				o.Stage = "completed"
				o.Delivered = true
				o.CompletedAt = &now
			} else {
				o.Stage = "failed"
			}
		default:
			o.Stage = "uncertain"
		}
	case "refund":
		if o.Stage != "failed" && o.Stage != "awaiting_authorization" {
			return d.ErrConflict
		}
		if o.Delivered || o.FeeStatus != d.FeeNone && o.FeeStatus != d.FeeReleased {
			return d.ErrBlocked
		}
		o.Stage = "refunded"
	default:
		return d.ErrInvalid
	}
	return nil
}

// Constraints are deliberately limited to the synthetic catalog. No user
// credentials, card numbers or budget can be supplied by the browser.
func (s *Service) admitMock(ctx context.Context, cfg *d.Settings, o *d.SimOrder, cardID uint) error {
	if !cfg.Enabled || cfg.Mode != d.ModeMock || !o.SKU.Available || o.Delivered || o.CardID != 0 {
		return d.ErrBlocked
	}
	if s.mock.Catalog == nil || !s.now().Before(o.CreatedAt.Add(time.Hour)) {
		return d.ErrBlocked
	}
	// Revalidate the immutable scope and maximum debit against our local
	// allowlist. A quoted SKU never grants authority for another region.
	allowed, err := s.mock.Catalog(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(allowed, o.SKU.SimQuote) {
		return d.ErrBlocked
	}
	if o.SKU.ServiceCode == "grok" && o.SKU.Region != "US" {
		return d.ErrBlocked
	}
	if seats := o.SKU.SeatConfiguration; seats != "" {
		if _, ok := d.SeatCount(seats); !ok {
			return d.ErrBlocked
		}
	}
	held := 0
	for _, card := range cfg.Book.Cards {
		if card.OrderID != 0 {
			held++
		}
	}
	if held >= 5 {
		return d.ErrBusy
	}
	return ReserveCard(&cfg.Book, cardID, o.ID, o.SKU.AmountUSD)
}

func validateSpend(b d.CardBook, o d.SimOrder, e d.Subscription) error {
	limit, ok := simCents(o.SKU.AmountUSD)
	if !ok || e.Payment == nil || e.Payment.Currency != "USD" || e.ServiceFee == nil ||
		e.ServiceFee.String() != o.SKU.ServiceFeeUSDT {
		return d.ErrEvidenceMismatch
	}
	actual, ok := simCents(e.Payment.Amount.String())
	if !ok || actual != limit {
		return d.ErrEvidenceMismatch
	}
	if !o.Delivered {
		card := simCard(&b, o.CardID)
		if card == nil || card.OrderID != o.ID || card.Held != o.SKU.AmountUSD {
			return d.ErrEvidenceMismatch
		}
	}
	return nil
}

func syncDemo(w *d.Workspace, quotes []d.SimQuote, now time.Time) error {
	old := map[string]d.SKU{}
	for _, sku := range w.SKUs {
		old[sku.Code] = sku
	}
	seen := map[string]bool{}
	next := make([]d.SKU, 0, len(quotes))
	for _, q := range quotes {
		code := "OCSIM:" + q.ServiceCode + ":" + q.PlanType + ":" + q.Region + ":" + q.SeatConfiguration
		if seen[code] {
			return d.ErrConflict
		}
		seen[code] = true
		p := d.Pricing{ServiceFeeUSDT: q.ServiceFeeUSDT, OpenFeeUSD: "1.00", FundingBPS: 100, PaymentBPS: 60, Shares: 3, MarkupPercent: "10"}
		if existing, ok := old[code]; ok {
			p = existing.Pricing
		}
		sku, err := d.SimPrice(code, q, p)
		if err != nil {
			return err
		}
		next = append(next, sku)
	}
	w.SKUs, w.SyncedAt = next, &now
	return nil
}

func (s *Service) Cards(ctx context.Context) (d.CardBook, error) {
	cfg, err := s.store.Settings(ctx)
	return cfg.Book.Public(), err
}

func (s *Service) ChangeCard(ctx context.Context, actor uint, cmd d.CardCommand) (d.CardBook, error) {
	var out d.CardBook
	err := s.store.Change(ctx, func(r c.Records, cfg *d.Settings) error {
		if cmd.Action != "reject" && cmd.Action != "verify" && (!cfg.Enabled || cfg.Mode != d.ModeMock) {
			return d.ErrBlocked
		}
		if err := CardAction(&cfg.Book, actor, cmd, s.now()); err != nil {
			return err
		}
		if cmd.ID == 0 {
			key := simHash([]byte(cmd.Key))
			for _, op := range cfg.Book.Operations {
				if op.KeyHash == key {
					cmd.ID = op.ID
					break
				}
			}
		}
		out = cfg.Book.Public()
		return s.audit(r, actor, "card."+cmd.Action, strconv.FormatUint(uint64(cmd.ID), 10), cfg.Version)
	})
	if err != nil {
		return d.CardBook{}, err
	}
	return out, err
}
