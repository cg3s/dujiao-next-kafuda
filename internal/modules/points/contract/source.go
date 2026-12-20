package contract

import (
	"github.com/dujiao-next/internal/shared/money"
	"time"
)

// Source is an authoritative business event. IDs are stable within a source
// kind, including when a payment is partially refunded or a reward is revoked.
type Source struct {
	ID     uint
	UserID uint
	At     time.Time
	Valid  bool
	Amount money.Amount
	First  bool
}
