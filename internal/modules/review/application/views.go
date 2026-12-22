package application

import (
	"time"

	"github.com/dujiao-next/internal/modules/review/contract"
	"github.com/dujiao-next/internal/modules/review/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

// Keep public fields explicit. Never serialize a persistence row on the storefront.
type PublicReview struct {
	ID        uint      `json:"id"`
	Alias     string    `json:"alias"`
	Rating    int       `json:"rating"`
	SKULabel  string    `json:"sku_label"`
	Group     string    `json:"group"`
	Tags      []string  `json:"tags"`
	Content   string    `json:"content"`
	Reply     string    `json:"reply"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type OwnReview struct {
	PublicReview
	Reason  string `json:"reason"`
	Version uint   `json:"version"`
}
type AdminReview struct {
	OwnReview
	OrderID       uint   `json:"order_id"`
	OrderNo       string `json:"order_no"`
	ProductID     uint   `json:"product_id"`
	ProductTitle  string `json:"product_title"`
	RewardGranted bool   `json:"reward_granted"`
}

func publicReview(r domain.Review) PublicReview {
	return PublicReview{ID: r.ID, Alias: r.Alias, Rating: r.Rating, SKULabel: r.SKULabel, Group: r.PlanGroup, Tags: append([]string{}, r.Tags...), Content: r.Content, Reply: r.Reply, Status: r.Status, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
}
func own(r domain.Review) *OwnReview {
	return &OwnReview{PublicReview: publicReview(r), Reason: r.Reason, Version: r.Version}
}

type Feed struct {
	contract.Summary
	Enabled   bool           `json:"enabled"`
	LowRating int            `json:"low_rating"`
	Items     []PublicReview `json:"items"`
	Total     int64          `json:"total"`
}

func (s *Service) Public(f contract.Filter, low bool) (Feed, error) {
	out := Feed{Items: []PublicReview{}, Summary: contract.Summary{Groups: []string{}}}
	if f.ProductID == 0 {
		return out, ErrInput
	}
	cfg, err := s.Config()
	if err != nil || !cfg.Enabled {
		return out, err
	}
	active, err := s.ProductActive(f.ProductID)
	if err != nil || !active {
		return out, err
	}
	out.Enabled = true
	out.LowRating = cfg.LowRating
	out.Summary, err = s.Store.Summary(f.ProductID)
	if err != nil || out.PublicCount == 0 {
		return out, err
	}
	f.Status = domain.Published
	if low {
		f.LowRating = cfg.LowRating
	}
	rows, total, err := s.Store.List(f)
	out.Total = total
	for _, r := range rows {
		out.Items = append(out.Items, publicReview(r))
	}
	return out, err
}

type OrderItem struct {
	ProductID uint         `json:"product_id"`
	Title     jsonmap.JSON `json:"title"`
	SKULabel  string       `json:"sku_label"`
	CanReview bool         `json:"can_review"`
	Review    *OwnReview   `json:"review,omitempty"`
}
type OrderView struct {
	Config
	RewardAvailable bool        `json:"reward_available"`
	RewardGranted   bool        `json:"reward_granted"`
	Items           []OrderItem `json:"items"`
}

func (s *Service) Order(a contract.Actor) (OrderView, error) {
	cfg, err := s.Config()
	out := OrderView{Config: cfg, Items: []OrderItem{}}
	if err != nil {
		return out, err
	}
	if a.UserID == 0 && !cfg.GuestEnabled {
		out.Enabled = false
	}
	if !out.Enabled {
		return out, nil
	}
	order, err := s.Store.Order(a)
	if err != nil {
		return out, err
	}
	return s.orderView(cfg, order, a.UserID == 0)
}

// OrderFor builds the read-only buyer review view for an already authorized order.
func (s *Service) OrderFor(order *contract.Order, isGuest bool) (OrderView, error) {
	cfg, err := s.Config()
	out := OrderView{Config: cfg, Items: []OrderItem{}}
	if err != nil {
		return out, err
	}
	if isGuest && !cfg.GuestEnabled {
		out.Enabled = false
	}
	if !out.Enabled || order == nil {
		return out, nil
	}
	return s.orderView(cfg, order, isGuest)
}

func (s *Service) orderView(cfg Config, order *contract.Order, _ bool) (OrderView, error) {
	out := OrderView{Config: cfg, Items: []OrderItem{}}
	rows, err := s.Store.ForOrder(order.ID)
	if err != nil {
		return out, err
	}
	previous := make(map[uint]*OwnReview, len(rows))
	for _, r := range rows {
		previous[r.ProductID] = own(r)
		if r.RewardOrderID != nil {
			out.RewardGranted = true
		}
	}
	now := time.Now().UTC()
	eligible := false
	for _, item := range order.Items {
		review := previous[item.ProductID]
		allowed := canReview(item, review != nil, cfg, now)
		if allowed {
			eligible = true
		}
		out.Items = append(out.Items, OrderItem{ProductID: item.ProductID, Title: item.Title, SKULabel: item.SKULabel, Review: review, CanReview: allowed})
	}
	if eligible && len(rows) == 0 && cfg.RewardEnabled && order.UserID != 0 {
		out.RewardAvailable, err = s.Store.Available(now)
	}
	return out, err
}

func (s *Service) Admin(f contract.Filter, low bool) ([]AdminReview, int64, error) {
	if low {
		cfg, err := s.Config()
		if err != nil {
			return nil, 0, err
		}
		f.LowRating = cfg.LowRating
	}
	rows, total, err := s.Store.List(f)
	out := make([]AdminReview, 0, len(rows))
	for _, r := range rows {
		out = append(out, AdminReview{OwnReview: *own(r), OrderID: r.OrderID, OrderNo: r.OrderNo, ProductID: r.ProductID, ProductTitle: r.ProductTitle, RewardGranted: r.RewardOrderID != nil})
	}
	return out, total, err
}
func (s *Service) Stats() (contract.Stats, error) {
	cfg, err := s.Config()
	if err != nil {
		return contract.Stats{}, err
	}
	return s.Store.Stats(cfg.LowRating)
}
