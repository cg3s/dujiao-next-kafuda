package application

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
)

type Service struct {
	Live     *ReadOnly
	store    c.Store
	fixtures c.Fixtures
	now      func() time.Time
}

func NewSimulator(store c.Store, fixtures c.Fixtures, now func() time.Time) *Service {
	return &Service{store: store, fixtures: fixtures, now: now}
}

type State struct {
	Mode       string      `json:"mode"`
	LiveWrites bool        `json:"live_writes_enabled"`
	Sales      bool        `json:"sales_enabled"`
	Type       string      `json:"fulfillment_type"`
	Config     d.Config    `json:"config"`
	Fresh      bool        `json:"fresh"`
	Options    []d.Quote   `json:"options"`
	Products   []d.Product `json:"products"`
	Orders     []d.Order   `json:"orders"`
}

func (s *Service) State(ctx context.Context, actor uint) (State, error) {
	state := State{Mode: "mock", Type: constants.FulfillmentTypeAvanfinity, Options: []d.Quote{}}
	if actor == 0 {
		return State{}, d.ErrInvalid
	}
	err := s.store.Read(ctx, func(repo c.Records, cfg d.Config) error {
		state.Config = cfg
		state.Fresh = cfg.Fresh(s.now())
		var err error
		if cfg.Catalog != "" {
			state.Options, err = s.fixtures.Catalog(cfg.Catalog)
			if err != nil {
				return err
			}
		}
		state.Products, err = repo.Products()
		if err != nil {
			return err
		}
		state.Orders, err = repo.RecentOrders(actor)
		return err
	})
	return state, err
}

type SettingsInput struct {
	Enabled *bool  `json:"enabled"`
	Version uint64 `json:"version"`
	Budget  string `json:"budget_usd"`
}

func (s *Service) Configure(ctx context.Context, actor uint, in SettingsInput) error {
	budget, err := d.Parse(in.Budget, 4)
	if actor == 0 || err != nil || !budget.IsPositive() || in.Enabled == nil {
		return d.ErrInvalid
	}
	return s.store.Write(ctx, func(_ c.Records, cfg *d.Config) error {
		if cfg.Version != in.Version {
			return d.ErrChanged
		}
		cfg.Enabled = *in.Enabled
		cfg.BudgetUSD = budget.StringFixed(4)
		cfg.UpdatedBy = actor
		cfg.Version++
		return nil
	})
}

type SyncInput struct {
	Version uint64 `json:"version"`
	Catalog string `json:"catalog"`
}

// Reprice inside the same transaction as the catalog change. Relisting does
// not restore operator approval for a withdrawn SKU.
func (s *Service) Sync(ctx context.Context, actor uint, in SyncInput) error {
	if actor == 0 {
		return d.ErrInvalid
	}
	rows, err := s.fixtures.Catalog(in.Catalog)
	if err != nil || len(rows) == 0 {
		return d.ErrInvalid
	}
	quotes := map[string]d.Quote{}
	for _, q := range rows {
		if _, ok := quotes[q.Code()]; ok {
			return d.ErrInvalid
		}
		quotes[q.Code()] = q
	}
	return s.store.Write(ctx, func(repo c.Records, cfg *d.Config) error {
		if !cfg.Enabled {
			return d.ErrClosed
		}
		if cfg.Version != in.Version {
			return d.ErrChanged
		}
		products, err := repo.Products()
		if err != nil {
			return err
		}
		for i := range products {
			p := &products[i]
			rule, err := p.Pricing.Rule()
			if err != nil {
				return err
			}
			for j := range p.SKUs {
				sku := &p.SKUs[j]
				q, ok := quotes[sku.Code]
				price, err := q.Estimate(rule, sku.Markup)
				if !ok || err != nil {
					sku.Active = false
					sku.Available = false
					continue
				}
				sku.Quote = q
				sku.Price = price
				sku.Available = true
			}
			p.Version++
			if err := repo.SaveProduct(p); err != nil {
				return err
			}
		}
		now := s.now().UTC()
		cfg.SyncedAt = &now
		cfg.Catalog = in.Catalog
		cfg.UpdatedBy = actor
		cfg.Version++
		return nil
	})
}

type ProductInput struct {
	ID            uint          `json:"id"`
	Version       uint64        `json:"version"`
	ConfigVersion uint64        `json:"config_version"`
	Title         string        `json:"title"`
	Pricing       d.Pricing     `json:"pricing"`
	SKUs          []d.Selection `json:"skus"`
}

func (s *Service) SaveProduct(ctx context.Context, actor uint, in ProductInput, preview bool) (*d.Product, error) {
	title := strings.TrimSpace(in.Title)
	rule, err := in.Pricing.Rule()
	if err != nil || actor == 0 || title == "" || utf8.RuneCountInString(title) > 90 || len(in.SKUs) == 0 || len(in.SKUs) > 64 {
		return nil, d.ErrInvalid
	}
	var result *d.Product
	prepare := func(repo c.Records, cfg d.Config) error {
		if !cfg.Enabled || !cfg.Fresh(s.now()) {
			return d.ErrClosed
		}
		if cfg.Version != in.ConfigVersion {
			return d.ErrChanged
		}
		p := &d.Product{}
		if in.ID != 0 {
			current, e := repo.Product(in.ID)
			if e != nil {
				return e
			}
			p = current
		}
		if p.Version != in.Version {
			return d.ErrChanged
		}
		rows, e := s.fixtures.Catalog(cfg.Catalog)
		if e != nil {
			return e
		}
		options := map[string]d.Quote{}
		for _, q := range rows {
			options[q.Code()] = q
		}
		previous := map[string]d.SKU{}
		for _, sku := range p.SKUs {
			previous[sku.Code] = sku
		}
		p.SKUs = nil
		used := map[string]bool{}
		for _, sel := range in.SKUs {
			if used[sel.Code] {
				return d.ErrInvalid
			}
			used[sel.Code] = true
			q, ok := options[sel.Code]
			if !ok {
				old, exists := previous[sel.Code]
				if !exists || old.Available || sel.Active {
					return d.ErrInvalid
				}
				p.SKUs = append(p.SKUs, old)
				continue
			}
			price, e := q.Estimate(rule, sel.Markup)
			if e != nil {
				return e
			}
			p.SKUs = append(p.SKUs, d.SKU{Selection: sel, Quote: q, Price: price, Available: true})
		}
		p.Title = title
		p.Pricing = in.Pricing
		p.UpdatedBy = actor
		result = p
		return nil
	}
	if preview {
		err = s.store.Read(ctx, prepare)
	} else {
		err = s.store.Write(ctx, func(repo c.Records, cfg *d.Config) error {
			if e := prepare(repo, *cfg); e != nil {
				return e
			}
			result.Version++
			return repo.SaveProduct(result)
		})
	}
	if err != nil {
		return nil, err
	}
	return result, nil
}
