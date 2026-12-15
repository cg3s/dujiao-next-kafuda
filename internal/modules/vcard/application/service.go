package application

import (
	"context"
	"fmt"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
)

type Service struct {
	simulation bool
	Store      c.Store
	Gateway    c.Provider
	Rates      c.Rates
	Currency   func() (string, error)
	Now        func() time.Time
}
type State struct {
	Simulation  bool          `json:"simulation"`
	Wallet      int64         `json:"wallet"`
	TopupBPS    int64         `json:"topup_bps"`
	TransferBPS int64         `json:"transfer_bps"`
	Enabled     bool          `json:"enabled"`
	Visible     bool          `json:"visible"`
	Paused      bool          `json:"paused"`
	Version     uint64        `json:"version"`
	Account     d.Account     `json:"account"`
	Cards       []d.Card      `json:"cards"`
	Operations  []d.Operation `json:"operations"`
	Events      []d.Event     `json:"events"`
	Products    []Offer       `json:"products"`
	Agreement   string        `json:"agreement"`
	Deposit     int64         `json:"deposit"`
	OpenFee     int64         `json:"open_fee"`
	Rate        int64         `json:"rate"`
}
type Offer struct {
	Code       string   `json:"code"`
	Network    string   `json:"network"`
	Min        int64    `json:"min"`
	Max        int64    `json:"max"`
	Restricted []string `json:"restricted"`
}

func allowed(cfg d.Settings, uid uint) bool {
	return uid != 0 && cfg.Enabled && (cfg.Public || slices.Contains(strings.Split(cfg.Members, ","), strconv.FormatUint(uint64(uid), 10)))
}
func (s *Service) fresh(cfg d.Settings) bool {
	age := s.Now().Unix() - cfg.SyncedAt
	return s.Gateway != nil && cfg.Merchant > 0 && cfg.Rate >= 10000 && cfg.Rate <= 200000 && (s.simulation || age >= 0 && age < 86400)
}
func (s *Service) currencyOK() bool {
	if s.Currency == nil {
		return false
	}
	currency, err := s.Currency()
	return err == nil && currency == "CNY"
}
func (s *Service) Visible(uid uint) (bool, error) {
	if uid == 0 {
		return false, d.ErrClosed
	}
	cfg, err := s.Store.Settings()
	if err != nil {
		return false, err
	}
	if allowed(cfg, uid) {
		return true, nil
	}
	if cfg.Version == 0 {
		return false, nil
	}
	a, err := s.Store.Account(uid)
	return a.Deposit > 0 || a.Status == d.Exiting, err
}
func (s *Service) Notify(ctx context.Context, event d.Hook) error {
	seen, err := s.Store.HasHook(event.ID)
	if err != nil || seen {
		return err
	}
	card, err := s.Store.CardByRemote(event.CardID)
	if err != nil {
		return err
	}
	if card.ID == 0 {
		return nil
	}
	if err = s.Refresh(ctx, card.UserID, card.ID, false); err != nil {
		return err
	}
	_, err = s.Store.AddHook(event)
	return err
}
func (s *Service) State(uid uint) (State, error) {
	var v State
	if uid == 0 {
		return v, d.ErrClosed
	}
	cfg, err := s.Store.Settings()
	if err != nil {
		return v, err
	}
	ac, err := s.Store.Account(uid)
	if err != nil {
		return v, err
	}
	v.Enabled = allowed(cfg, uid)
	v.Visible = v.Enabled || ac.Deposit > 0 || ac.Status == d.Exiting
	if !v.Visible {
		return v, nil
	}
	v.Account = ac
	v.Simulation = s.simulation
	v.TopupBPS = cfg.TopupBPS
	v.TransferBPS = cfg.TransferBPS
	if s.simulation {
		v.Wallet, err = s.Store.SimulatedBalance(uid)
		if err != nil {
			return v, err
		}
	}
	v.Version = cfg.Version
	v.Paused = cfg.Paused || !s.fresh(cfg) || !s.currencyOK()
	v.Agreement = d.Agreement
	v.Deposit = d.DepositFen
	v.OpenFee = d.OpenFeeFen
	v.Rate = cfg.Rate
	if v.Enabled && !v.Paused {
		items, err := s.Store.Products()
		if err != nil {
			return v, err
		}
		for _, p := range items {
			if saleable(p, cfg.Rate) {
				v.Products = append(v.Products, Offer{Code: p.Code, Network: p.Network, Min: p.Min, Max: p.Max, Restricted: p.Restricted})
			}
		}
		if len(v.Products) == 0 {
			v.Paused = true
		}
	}
	if v.Cards, err = s.Store.Cards(uid); err != nil {
		return v, err
	}
	if v.Operations, err = s.Store.Operations(uid); err != nil {
		return v, err
	}
	for i := range v.Cards {
		expire(&v.Cards[i], s.Now().Unix())
	}
	v.Events, err = s.Store.Events(uid)
	return v, err
}
func saleable(p d.Product, rate int64) bool {
	return p.Min > 0 && p.Max >= p.Min && p.Cost >= 0 && p.Cost*rate <= d.OpenFeeFen*10000
}
func (s *Service) Configure(admin uint, v d.Settings) error {
	if s.simulation && v.Enabled && v.TopupBPS < 150 {
		return d.ErrInvalid
	}
	if admin == 0 || v.TopupBPS < 0 || v.TopupBPS > 10000 || v.TransferBPS < 0 || v.TransferBPS >= 10000 || len(v.Members) > 4096 {
		return d.ErrInvalid
	}
	var ids []string
	for _, part := range strings.FieldsFunc(v.Members, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '，' }) {
		id, err := strconv.ParseUint(part, 10, 32)
		if err != nil || id == 0 {
			return d.ErrInvalid
		}
		key := strconv.FormatUint(id, 10)
		if !slices.Contains(ids, key) {
			ids = append(ids, key)
		}
	}
	if v.Enabled && !v.Public && len(ids) == 0 {
		return d.ErrInvalid
	}
	return s.Store.Within(func(tx c.Tx) error {
		cur, err := tx.Settings()
		if err != nil {
			return err
		}
		if v.Version != cur.Version {
			return d.ErrConflict
		}
		action := "configure"
		if cur.Enabled != v.Enabled {
			if v.Enabled {
				action = "enable"
			} else {
				action = "disable"
			}
		}
		if s.simulation && v.Enabled && cur.Merchant == 0 {
			if err := tx.SaveProducts(demoProducts()); err != nil {
				return err
			}
			cur.Rate = demoRate
			cur.Merchant = 1
			cur.SyncedAt = s.Now().Unix()
		}
		cur.Enabled = v.Enabled
		cur.Public = v.Public
		cur.Members = strings.Join(ids, ",")
		cur.Paused = v.Paused
		cur.TopupBPS = v.TopupBPS
		cur.TransferBPS = v.TransferBPS
		if err = tx.SaveSettings(&cur); err != nil {
			return err
		}
		return tx.Log(&d.Event{AdminID: admin, Reference: fmt.Sprintf("vc:settings:%d", cur.Version), Action: action})
	})
}
func (s *Service) Sync(ctx context.Context, admin uint) (c.Merchant, error) {
	if admin == 0 || s.Gateway == nil || s.Rates == nil {
		return c.Merchant{}, d.ErrClosed
	}
	before, err := s.Store.Settings()
	if err != nil {
		return c.Merchant{}, err
	}
	m, err := s.Gateway.Account(ctx)
	if err != nil || m.ID == 0 || m.Status != "active" || m.Debt != 0 || before.Merchant != 0 && before.Merchant != m.ID {
		return c.Merchant{}, d.ErrProvider
	}
	items, err := s.Gateway.Products(ctx)
	if err != nil || len(items) == 0 {
		return c.Merchant{}, d.ErrProvider
	}
	rates, stamp, err := s.Rates.RatesToCNY(ctx)
	rate := rates["USD"]
	if err != nil || math.IsNaN(rate) || rate < 1 || rate > 20 || s.Now().Sub(stamp) > 48*time.Hour || stamp.After(s.Now().Add(5*time.Minute)) {
		return c.Merchant{}, d.ErrProvider
	}
	err = s.Store.Within(func(tx c.Tx) error {
		cfg, err := tx.Settings()
		if err != nil {
			return err
		}
		if cfg.Version != before.Version {
			return d.ErrConflict
		}
		if err := tx.SaveProducts(items); err != nil {
			return err
		}
		cfg.Merchant = m.ID
		cfg.SyncedAt = s.Now().Unix()
		cfg.Rate = int64(math.Round(rate * 10000))
		if err := tx.SaveSettings(&cfg); err != nil {
			return err
		}
		return tx.Log(&d.Event{AdminID: admin, Action: "sync", Reference: fmt.Sprintf("vc:settings:%d", cfg.Version)})
	})
	return m, err
}
func (s *Service) checkMerchant(ctx context.Context, cfg d.Settings, need int64) error {
	if !s.fresh(cfg) || cfg.Paused || !s.currencyOK() {
		return d.ErrClosed
	}
	m, err := s.Gateway.Account(ctx)
	if err != nil || m.ID != cfg.Merchant || m.Status != "active" || m.Debt != 0 || m.Available < need {
		return d.ErrProvider
	}
	return nil
}
