package domain

import "time"

// Session is an audited delegation, never a member login or refresh credential.
type Session struct {
	ID            uint   `gorm:"primaryKey"`
	Digest        string `gorm:"size:64;uniqueIndex;not null" json:"-"`
	AdminID       uint   `gorm:"not null;index"`
	UserID        uint   `gorm:"not null;index"`
	AdminVersion  uint64
	UserVersion   uint64
	AdminIssuedAt time.Time
	CreatedAt     time.Time
	ExpiresAt     time.Time `gorm:"not null;index"`
	RevokedAt     *time.Time
}

func (Session) TableName() string { return "admin_storefront_sessions" }
