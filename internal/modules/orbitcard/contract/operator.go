package contract

import (
	"context"

	d "github.com/dujiao-next/internal/modules/orbitcard/domain"
)

// Operator is deliberately separate from Reader. Only an approved card
// operation can reach this interface.
type Operator interface {
	Execute(context.Context, d.CardIntent) (d.CardResult, error)
}
