package application

import (
	"context"
	"crypto/sha256"
	"fmt"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"slices"
	"time"
)

const demoRate = 72300
const demoBuyback = 71800

type demoChannel struct{}

func NewSimulation(store c.Store, now func() time.Time) *Service {
	return &Service{Store: store, Now: now, simulation: true, Gateway: demoChannel{}, Rates: demoChannel{}, Currency: func() (string, error) { return "CNY", nil }}
}
func demoProducts() []d.Product {
	fee := int64(150)
	return []d.Product{{Code: "DEMO_USD", Network: "USD", Cost: 50, Min: 2000, Max: 50000, TopupMin: 500, FeeBPS: &fee}}
}
func (demoChannel) Account(context.Context) (c.Merchant, error) {
	return c.Merchant{ID: 1, Status: "active", Available: 384260}, nil
}
func (demoChannel) Products(context.Context) ([]d.Product, error) { return demoProducts(), nil }
func (demoChannel) RatesToCNY(context.Context) (map[string]float64, time.Time, error) {
	return map[string]float64{"USD": float64(demoRate) / 10000}, time.Now(), nil
}
func (demoChannel) Open(_ context.Context, in c.OpenRequest, ref string) (c.RemoteCard, error) {
	digest := sha256.Sum256([]byte(ref))
	return c.RemoteCard{ID: "demo_" + ref, Product: in.Code, Available: &in.Amount, Status: "ACTIVE", Last4: fmt.Sprintf("%04d", (int(digest[0])*256+int(digest[1]))%10000)}, nil
}
func (demoChannel) Lookup(context.Context, string) (c.RemoteCard, error) {
	return c.RemoteCard{}, d.ErrClosed
}
func (demoChannel) SetFrozen(context.Context, string, bool, string) error { return d.ErrClosed }

type Simulation struct {
	Version         uint64 `json:"version"`
	SettingsVersion uint64 `json:"settings_version"`
	Action          string `json:"action"`
	Amount          int64  `json:"amount"`
	Expected        int64  `json:"expected"`
	Result          string `json:"result"`
	Service         string `json:"service"`
}

func expire(card *d.Card, now int64) {
	if card.LockedUntil > 0 && card.LockedUntil <= now {
		if card.Status == "active" {
			card.Status = "frozen"
		}
		card.LockedUntil = 0
	}
}
func (s *Service) Simulate(uid, id uint, in Simulation) error {
	if !s.simulation || uid == 0 || id == 0 {
		return d.ErrClosed
	}
	now := s.Now().Unix()
	return s.Store.Within(func(tx c.Tx) error {
		cfg, err := tx.Settings()
		if err != nil {
			return err
		}
		if cfg.Version != in.SettingsVersion {
			return d.ErrConflict
		}
		a, err := tx.Account(uid)
		if err != nil {
			return err
		}
		if a.Status != d.Approved {
			return d.ErrClosed
		}
		cards, err := tx.Cards(uid)
		if err != nil {
			return err
		}
		for _, card := range cards {
			if card.ID != id {
				continue
			}
			if card.Version != in.Version || card.Status == "opening" || card.Status == "closed" || card.Status == "failed" {
				return d.ErrConflict
			}
			expire(&card, now)
			if err := simulate(tx, cfg, &a, &card, in, now); err != nil {
				return err
			}
			return tx.SaveCard(&card)
		}
		return d.ErrClosed
	})
}
func simulate(tx c.Tx, cfg d.Settings, a *d.Account, card *d.Card, in Simulation, now int64) error {
	action := in.Action
	if card.Pending != "" {
		if action != "settle" && action != "reverse" {
			return d.ErrConflict
		}
		op, err := tx.Operation(card.Pending)
		if err != nil {
			return err
		}
		if op.CardID != card.ID || op.UserID != a.UserID || op.Status != "pending" {
			return d.ErrConflict
		}
		return finish(tx, a, card, op, action == "settle", now)
	}
	if card.Blocked && action != "appeal" {
		return d.ErrClosed
	}
	if !allowed(cfg, a.UserID) && !slices.Contains([]string{"freeze", "refund", "close", "appeal", "unbind"}, action) {
		return d.ErrClosed
	}
	ref, err := refID()
	if err != nil {
		return err
	}
	switch action {
	case "freeze":
		if card.Status != "active" {
			return d.ErrConflict
		}
		card.LockedUntil = 0
		card.Status = "frozen"
	case "unlock":
		if card.Status != "frozen" {
			return d.ErrConflict
		}
		card.Status = "active"
		card.LockedUntil = now + 900
	case "bind":
		if card.Status != "active" || card.Service != "" || !slices.Contains([]string{"ChatGPT", "Cursor", "Claude", "Grok", "OpenAI API", "Midjourney", "AWS"}, in.Service) {
			return d.ErrInvalid
		}
		card.Service = in.Service
	case "unbind":
		if card.Service == "" {
			return d.ErrConflict
		}
		card.Service = ""
	case "spend", "decline":
		if card.Status != "active" || card.Service == "" {
			return d.ErrConflict
		}
		if action == "spend" {
			if in.Amount <= 0 || in.Amount > card.Balance {
				return d.ErrBalance
			}
			card.Balance -= in.Amount
			card.LastSpend = now
			card.Declines = 0
			if err := tx.AddOperation(&d.Operation{Ref: ref, UserID: a.UserID, CardID: card.ID, Kind: action, Amount: in.Amount, Status: "complete"}); err != nil {
				return err
			}
		} else {
			if now-card.LastDecline > 600 {
				card.Declines = 0
			}
			card.LastDecline = now
			card.Declines++
			if card.Declines >= 2 {
				card.Status = "risk_frozen"
				card.Blocked = true
				card.LockedUntil = 0
			}
		}
	case "appeal":
		if !card.Blocked || card.Appeal {
			return d.ErrConflict
		}
		card.Appeal = true
	case "recharge", "refund", "close":
		if action == "recharge" {
			if cfg.Paused || a.Deposit != d.DepositFen {
				return d.ErrClosed
			}
			items, err := tx.Products()
			if err != nil {
				return err
			}
			p, ok := findProduct(items, card.Product)
			if !ok || p.FeeBPS == nil || *p.FeeBPS > cfg.TopupBPS || in.Amount < p.TopupMin || in.Amount > p.Max-card.Balance {
				return d.ErrInvalid
			}
		} else {
			if card.LastSpend > 0 && now < card.LastSpend+72*3600 {
				return d.ErrConflict
			}
			if action == "refund" && in.Amount > card.Balance-100 {
				return d.ErrInvalid
			}
			if action == "close" && (in.Amount != card.Balance || card.Service != "") {
				return d.ErrConflict
			}
		}
		rate := cfg.Rate
		if action != "recharge" {
			rate = min(rate, demoBuyback)
		}
		price, err := d.Price(action, in.Amount, rate, card.Basis, cfg.TopupBPS, cfg.TransferBPS)
		if action == "close" && in.Amount == 0 {
			price, err = 0, nil
		}
		if err != nil || price != in.Expected || !slices.Contains([]string{"success", "pending", "failure"}, in.Result) {
			return d.ErrInvalid
		}
		op := d.Operation{Ref: ref, CardID: card.ID, UserID: a.UserID, Amount: in.Amount, Rate: rate, Fen: price, Kind: action, Status: "pending"}
		if err = tx.AddOperation(&op); err != nil {
			return err
		}
		if action == "recharge" {
			if err = tx.Wallet().Change(a.UserID, -price, ref, action); err != nil {
				return err
			}
			if err = tx.Log(&d.Event{UserID: a.UserID, Reference: ref, Action: action, Amount: -price}); err != nil {
				return err
			}
		}
		card.Pending = ref
		if in.Result == "pending" {
			return nil
		}
		return finish(tx, a, card, op, in.Result == "success", now)
	default:
		return d.ErrInvalid
	}
	return tx.Log(&d.Event{UserID: a.UserID, Reference: ref, Action: action})
}
func finish(tx c.Tx, a *d.Account, card *d.Card, op d.Operation, success bool, now int64) error {
	card.Pending = ""
	op.Status = "failed"
	action := op.Kind + "_failed"
	var credit int64
	if success {
		op.Status = "complete"
		action = op.Kind + "_complete"
		if op.Kind == "recharge" {
			card.Basis = (card.Basis*card.Balance + op.Rate*op.Amount) / (card.Balance + op.Amount)
			card.Balance += op.Amount
		} else {
			card.Balance -= op.Amount
			credit = op.Fen
			if op.Kind == "close" {
				card.Status = "closed"
				card.LockedUntil = 0
				a.ReleaseAfter = now + 7*86400
				if err := tx.SaveAccount(a); err != nil {
					return err
				}
			}
		}
	} else if op.Kind == "recharge" {
		credit = op.Fen
	}
	if err := tx.SaveOperation(&op); err != nil {
		return err
	}
	ref := op.Ref + ":result"
	if credit != 0 {
		if err := tx.Wallet().Change(a.UserID, credit, ref, action); err != nil {
			return err
		}
	}
	return tx.Log(&d.Event{UserID: a.UserID, Action: action, Reference: ref, Amount: credit})
}
func (s *Service) Review(admin, uid, id uint, version uint64) error {
	if !s.simulation || admin == 0 || uid == 0 || id == 0 {
		return d.ErrClosed
	}
	return s.Store.Within(func(tx c.Tx) error {
		if _, err := tx.Settings(); err != nil {
			return err
		}
		cards, err := tx.Cards(uid)
		if err != nil {
			return err
		}
		for _, card := range cards {
			if card.ID != id {
				continue
			}
			if card.Version != version || !card.Appeal || !card.Blocked {
				return d.ErrConflict
			}
			card.Blocked = false
			card.Appeal = false
			card.Status = "frozen"
			card.Declines = 0
			if err = tx.SaveCard(&card); err != nil {
				return err
			}
			ref, err := refID()
			if err != nil {
				return err
			}
			return tx.Log(&d.Event{UserID: uid, AdminID: admin, Reference: ref, Action: "review"})
		}
		return d.ErrClosed
	})
}
