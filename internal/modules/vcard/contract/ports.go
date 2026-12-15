package contract

import (
	"context"
	"errors"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	"time"
)

var ErrRejected = errors.New("provider rejected card request")

type Merchant struct {
	ID        uint64 `json:"-"`
	Status    string `json:"status"`
	Available int64  `json:"available_cents"`
	Debt      int64  `json:"debt_cents"`
	Frozen    int64  `json:"frozen_cents"`
	Reserve   int64  `json:"reserve_cents"`
}
type RemoteCard struct {
	ID         string `json:"id"`
	Product    string `json:"product_code"`
	Last4      string `json:"last4"`
	Status     string `json:"status"`
	Available  *int64 `json:"available_cents"`
	RiskLocked bool   `json:"risk_locked"`
}
type OpenRequest struct {
	Code   string `json:"product_code"`
	First  string `json:"first_name"`
	Last   string `json:"last_name"`
	Amount int64  `json:"init_amount_cents"`
}
type Provider interface {
	Account(context.Context) (Merchant, error)
	Products(context.Context) ([]d.Product, error)
	Open(context.Context, OpenRequest, string) (RemoteCard, error)
	Lookup(context.Context, string) (RemoteCard, error)
	SetFrozen(context.Context, string, bool, string) error
}
type Rates interface {
	RatesToCNY(context.Context) (map[string]float64, time.Time, error)
}
type Wallet interface {
	Change(uint, int64, string, string) error
}
type Store interface {
	SimulatedBalance(uint) (int64, error)
	Settings() (d.Settings, error)
	Account(uint) (d.Account, error)
	Products() ([]d.Product, error)
	Accounts(string, int) ([]d.Account, error)
	Events(uint) ([]d.Event, error)
	Cards(uint) ([]d.Card, error)
	Operations(uint) ([]d.Operation, error)
	Within(func(Tx) error) error
	AddHook(d.Hook) (bool, error)
	CardByRemote(string) (d.Card, error)
	HasHook(string) (bool, error)
}
type Tx interface {
	Store
	SaveSettings(*d.Settings) error
	SaveAccount(*d.Account) error
	SaveProducts([]d.Product) error
	Log(*d.Event) error
	Wallet() Wallet
	SaveCard(*d.Card) error
	AddOperation(*d.Operation) error
	SaveOperation(*d.Operation) error
	Operation(string) (d.Operation, error)
}
