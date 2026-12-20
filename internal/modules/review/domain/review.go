package domain

import (
	"time"

	"github.com/dujiao-next/internal/shared/jsonslice"
)

const (
	Rating    = "rating"
	Pending   = "pending"
	Published = "published"
	Returned  = "returned"
)

// Review is unique per parent order and product. A rating counts independently
// of moderation of its optional text and tags. Only explicit projections leave the service.
type Review struct {
	ID           uint   `gorm:"primaryKey"`
	OrderID      uint   `gorm:"not null;uniqueIndex:idx_review_order_product,priority:1"`
	ProductID    uint   `gorm:"not null;uniqueIndex:idx_review_order_product,priority:2;index:idx_review_feed,priority:1"`
	OrderNo      string `gorm:"size:128;not null;index"`
	ProductTitle string
	SKULabel     string
	PlanGroup    string            `gorm:"size:16"`
	Alias        string            `gorm:"size:8;not null"`
	Rating       int               `gorm:"not null;check:rating >= 1 AND rating <= 5"`
	Tags         jsonslice.Strings `gorm:"type:json"`
	Content      string
	Status       string `gorm:"size:16;not null;index;index:idx_review_feed,priority:2"`
	Reason       string
	Reply        string
	ModeratorID  uint
	ReplyAdminID uint
	Version      uint `gorm:"not null"`
	// NULL except on the one review that actually awarded a draw grant.
	RewardOrderID    *uint      `gorm:"uniqueIndex"`
	FirstPublishedAt *time.Time `json:"-"`
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

func (Review) TableName() string { return "product_reviews" }
