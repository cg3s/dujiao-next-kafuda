package contract

import (
	"context"
	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
	"time"
)

// Simulation contains local functions only. No real reader or arbitrary
// request parameters may be used by these state transitions.
type Simulation struct {
	Reader  Reader
	Catalog func(context.Context) ([]d.SimQuote, error)
	Result  func(d.SimOrder) (d.Subscription, error)
}

type ReadError interface {
	error
	Category() string
	RetryDelay() time.Duration
}
