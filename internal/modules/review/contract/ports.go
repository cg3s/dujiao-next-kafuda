package contract

import (
	"errors"
	"time"

	"github.com/dujiao-next/internal/modules/review/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

var (
	ErrConflict = errors.New("stale review")
	ErrMissing  = errors.New("review target not found")
)

type Actor struct {
	UserID                   uint
	OrderNo, Email, Password string
}

type Order struct {
	ID, UserID uint
	No         string
	Items      []Item
}

type Item struct {
	ProductID       uint
	Title           jsonmap.JSON
	SKULabel, Group string
	DeliveredAt     time.Time
}

type Filter struct {
	ProductID              uint
	OrderNo, Status, Group string
	LowRating, Page, Size  int
}

type Summary struct {
	Count        int64    `json:"count"`
	Average      float64  `json:"average"`
	Distribution [5]int64 `json:"distribution"`
	PublicCount  int64    `json:"public_count"`
	Groups       []string `json:"groups"`
}

type Stats struct {
	Pending   int64 `json:"pending"`
	Low       int64 `json:"low"`
	LowRating int   `json:"low_rating"`
}

type Writer interface {
	ForOrder(orderID uint) ([]domain.Review, error)
	SaveReview(*domain.Review) error
	Grant(order *Order, chances int, now time.Time) (bool, error)
}

type Store interface {
	ForOrder(orderID uint) ([]domain.Review, error)
	Order(Actor) (*Order, error)
	WithinOrder(Actor, func(*Order, Writer) error) error
	Available(time.Time) (bool, error)
	Summary(productID uint) (Summary, error)
	List(Filter) ([]domain.Review, int64, error)
	Stats(lowRating int) (Stats, error)
	Find(id uint) (*domain.Review, error)
	SaveReview(*domain.Review) error
}
