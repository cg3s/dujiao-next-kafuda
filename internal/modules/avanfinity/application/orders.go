package application

import (
	"context"
	"time"

	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

type Checkout struct {
	ProductID uint   `json:"product_id"`
	Version   uint64 `json:"product_version"`
	Code      string `json:"code"`
	Scenario  string `json:"scenario"`
	Buyer     string `json:"buyer"`
	Key       string `json:"checkout_key"`
}

func validKey(key string) bool {
	id, err := uuid.Parse(key)
	return err == nil && id != uuid.Nil && id.String() == key
}

func (s *Service) Order(ctx context.Context, actor uint, key string) (*d.Order, error) {
	if actor == 0 || !validKey(key) {
		return nil, d.ErrInvalid
	}
	var row *d.Order
	err := s.store.Read(ctx, func(repo c.Records, _ d.Config) error {
		var err error
		row, err = repo.FindOrder(actor, key)
		if err == nil && row == nil {
			return d.ErrInvalid
		}
		return err
	})
	return row, err
}

func (s *Service) Create(ctx context.Context, actor uint, in Checkout) (*d.Order, error) {
	if actor == 0 || !validKey(in.Key) || in.ProductID == 0 || !s.fixtures.ValidScenario(in.Scenario) || (in.Buyer != "guest" && in.Buyer != "member") {
		return nil, d.ErrInvalid
	}
	var result *d.Order
	err := s.store.Write(ctx, func(repo c.Records, cfg *d.Config) error {
		prev, err := repo.FindOrder(actor, in.Key)
		if err != nil {
			return err
		}
		if prev != nil {
			if prev.ProductID != in.ProductID || prev.ProductVersion != in.Version || prev.SKU.Code != in.Code || prev.Buyer != in.Buyer || prev.Scenario != in.Scenario {
				return d.ErrChanged
			}
			result = prev
			return nil
		}
		if !cfg.Enabled || !cfg.Fresh(s.now()) {
			return d.ErrClosed
		}
		p, err := repo.Product(in.ProductID)
		if err != nil {
			return err
		}
		if p.Version != in.Version {
			return d.ErrChanged
		}
		for _, sku := range p.SKUs {
			if sku.Code != in.Code || !sku.Active || !sku.Available {
				continue
			}
			no := "AVSIM-" + uuid.NewString()
			result = &d.Order{CreatedBy: actor, CheckoutKey: in.Key, ProductID: p.ID, ProductVersion: p.Version,
				OrderNo: no, ChildNo: no + "-1", Title: p.Title, SKU: sku, Scenario: in.Scenario, Buyer: in.Buyer, Stage: d.Pending, Version: 1}
			return repo.SaveOrder(result)
		}
		return d.ErrInvalid
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

type Command struct {
	Key     string `json:"checkout_key"`
	Version uint64 `json:"version"`
	Action  string `json:"action"`
}

// Commands belong only to the authenticated operator. Replay protection uses
// the persisted version, not the browser button's disabled state.
func (s *Service) Advance(ctx context.Context, actor uint, in Command) (*d.Order, error) {
	if actor == 0 || !validKey(in.Key) {
		return nil, d.ErrInvalid
	}
	var result *d.Order
	err := s.store.Write(ctx, func(repo c.Records, cfg *d.Config) error {
		o, err := repo.FindOrder(actor, in.Key)
		if err != nil {
			return err
		}
		if o == nil {
			return d.ErrInvalid
		}
		if o.Version != in.Version {
			return d.ErrChanged
		}
		now := s.now().UTC()
		switch in.Action {
		case "pay":
			if o.Stage != d.Pending {
				return d.ErrChanged
			}
			if !cfg.Enabled || !cfg.Fresh(now) {
				return d.ErrClosed
			}
			p, err := repo.Product(o.ProductID)
			if err != nil {
				return err
			}
			if p.Version != o.ProductVersion {
				return d.ErrChanged
			}
			o.Stage = d.Paid
		case "confirm":
			if o.Stage != d.Paid || o.RequestID != nil {
				return d.ErrChanged
			}
			if !cfg.Enabled || !cfg.Fresh(now) {
				return d.ErrClosed
			}
			if err := s.authorize(cfg, o); err != nil {
				return err
			}
		case "query", "reconcile":
			if !o.Held || o.RequestID == nil || (o.Stage != d.Processing && o.Stage != d.Review) {
				return d.ErrChanged
			}
			// This is a pure fixture lookup. No network, account or payment service
			// is wired into this transaction.
			evidence := s.fixtures.Lookup(*o.RequestID, o.SKU.Quote.Plan, o.Scenario, true)
			if in.Action == "reconcile" {
				if o.Stage != d.Review || o.Evidence == nil || o.Evidence.Revision != 2 {
					return d.ErrChanged
				}
				evidence = s.fixtures.Reconcile(*o.RequestID, o.SKU.Quote.Plan, o.Scenario)
			}
			if err := apply(cfg, o, evidence, now); err != nil {
				return err
			}
		case "refund":
			if o.Held || (o.Stage != d.Paid && o.Stage != d.Declined) {
				return d.ErrChanged
			}
			o.Stage = d.Refunded
		default:
			return d.ErrInvalid
		}
		o.Version++
		result = o
		return repo.SaveOrder(o)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) authorize(cfg *d.Config, o *d.Order) error {
	if o.Scenario == "challenge" || o.Scenario == "no_quote" {
		o.Stage = d.Declined
		o.Reason = o.Scenario
		return nil
	}
	// A price change or withdrawal after mock payment cannot alter the
	// immutable checkout. Reject before allocating a charge identifier.
	rows, err := s.fixtures.Catalog(cfg.Catalog)
	if err != nil {
		return err
	}
	matched := false
	for _, q := range rows {
		if q == o.SKU.Quote {
			matched = true
			break
		}
	}
	if !matched {
		return d.ErrChanged
	}
	limit, err := d.Parse(cfg.BudgetUSD, 4)
	if err != nil {
		return err
	}
	held, err := d.Parse(cfg.HeldUSD, 4)
	if err != nil {
		return err
	}
	debit, err := d.Parse(o.SKU.Price.DebitUSD, 4)
	if err != nil || !debit.IsPositive() {
		return d.ErrInvalid
	}
	if held.Add(debit).GreaterThan(limit) {
		return d.ErrBudget
	}
	cfg.HeldUSD = held.Add(debit).StringFixed(4)
	o.Held = true
	request := uuid.NewString()
	o.RequestID = &request
	e := s.fixtures.Lookup(request, o.SKU.Quote.Plan, o.Scenario, false)
	if o.Scenario == "timeout" {
		o.Stage = d.Review
		o.Reason = "timeout"
		return nil
	}
	if e.RequestID != request || e.Plan != o.SKU.Quote.Plan || !validKey(e.ID) || e.Stage() != d.Processing {
		return d.ErrInvalid
	}
	o.Evidence = &e
	o.Stage = d.Processing
	return nil
}

func apply(cfg *d.Config, o *d.Order, e d.Evidence, now time.Time) error {
	if !validKey(e.ID) || e.RequestID != *o.RequestID || e.Plan != o.SKU.Quote.Plan || e.Revision <= 0 {
		return d.ErrInvalid
	}
	if old := o.Evidence; old != nil && (old.ID != e.ID || old.Revision >= e.Revision) {
		return d.ErrChanged
	}
	o.Stage = e.Stage()
	o.Evidence = &e
	o.Reason = ""
	if o.Stage == d.Review {
		o.Reason = o.Scenario
		return nil
	}
	if o.Stage != d.Completed && o.Stage != d.Declined {
		return nil
	}
	debit, err := d.Parse(o.SKU.Price.DebitUSD, 4)
	if err != nil {
		return err
	}
	held, err := d.Parse(cfg.HeldUSD, 4)
	if err != nil || held.LessThan(debit) {
		return d.ErrInvalid
	}
	o.Held = false
	cfg.HeldUSD = held.Sub(debit).StringFixed(4)
	if o.Stage == d.Completed {
		spent, err := decimal.NewFromString(cfg.SpentUSD)
		if err != nil {
			return d.ErrInvalid
		}
		cfg.SpentUSD = spent.Add(debit).StringFixed(4)
		o.CompletedAt = &now
	}
	return nil
}
