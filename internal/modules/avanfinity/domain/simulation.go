package domain

import (
	"time"
)

// The simulator owns every row it can mutate. No foreign keys to live
// products, customers, orders, payment providers, or wallets are allowed.
type Config struct {
	ID        uint       `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Enabled   bool       `json:"enabled"`
	Version   uint64     `json:"version"`
	BudgetUSD string     `json:"budget_usd"`
	HeldUSD   string     `json:"held_usd"`
	SpentUSD  string     `json:"spent_usd"`
	Catalog   string     `json:"catalog"`
	SyncedAt  *time.Time `json:"synced_at"`
	UpdatedBy uint       `json:"-"`
}

func (Config) TableName() string { return "avanfinity_sim_settings" }

func DefaultConfig() Config {
	return Config{ID: 1, BudgetUSD: "1000.0000", HeldUSD: "0.0000", SpentUSD: "0.0000"}
}

func (c Config) Fresh(now time.Time) bool {
	return c.SyncedAt != nil && now.Before(c.SyncedAt.Add(time.Hour))
}

type Selection struct {
	Code   string  `json:"code"`
	Active bool    `json:"active"`
	Markup *string `json:"direct_markup_percent"`
}

type SKU struct {
	Selection
	Quote     Quote `json:"quote"`
	Price     Price `json:"price"`
	Available bool  `json:"available"`
}

type Product struct {
	ID        uint      `json:"id"`
	Title     string    `json:"title"`
	Pricing   Pricing   `gorm:"serializer:json" json:"pricing"`
	SKUs      []SKU     `gorm:"serializer:json" json:"skus"`
	Version   uint64    `json:"version"`
	UpdatedBy uint      `json:"-"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (Product) TableName() string { return "avanfinity_sim_products" }

type Order struct {
	ID             uint       `json:"id"`
	CreatedBy      uint       `gorm:"uniqueIndex:av_sim_request" json:"-"`
	CheckoutKey    string     `gorm:"size:36;uniqueIndex:av_sim_request" json:"checkout_key"`
	OrderNo        string     `gorm:"size:48;uniqueIndex" json:"order_no"`
	ChildNo        string     `json:"child_no"`
	ProductID      uint       `json:"product_id"`
	ProductVersion uint64     `json:"product_version"`
	Title          string     `json:"title"`
	SKU            SKU        `gorm:"serializer:json" json:"sku"`
	Scenario       string     `json:"scenario"`
	Buyer          string     `json:"buyer"`
	Stage          string     `json:"stage"`
	Reason         string     `json:"reason"`
	Version        uint64     `json:"version"`
	RequestID      *string    `gorm:"size:36;uniqueIndex" json:"client_request_id,omitempty"`
	Evidence       *Evidence  `gorm:"serializer:json" json:"evidence,omitempty"`
	Held           bool       `json:"held"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
	CompletedAt    *time.Time `json:"completed_at,omitempty"`
}

func (Order) TableName() string { return "avanfinity_sim_orders" }
