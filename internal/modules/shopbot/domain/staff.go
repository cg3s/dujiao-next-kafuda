package domain

import "time"

// StaffLink stores a digest only. Opening the Telegram link nominates a
// private chat, but does not grant access until the same admin confirms it.
type StaffLink struct {
	ID            uint `gorm:"primaryKey"`
	AdminID       uint `gorm:"uniqueIndex;not null"`
	AdminVersion  uint64
	BotID         int64
	ConfigVersion uint
	Digest        string `gorm:"size:64;uniqueIndex;not null" json:"-"`
	ChatID        int64
	Username      string `gorm:"size:64"`
	Locale        string `gorm:"size:8"`
	ExpiresAt     time.Time
}

func (StaffLink) TableName() string { return "shopbot_staff_links" }

type StaffPreferences struct {
	Created bool `json:"created"`
	Reply   bool `json:"reply"`
	Overdue bool `json:"overdue"`
}
type StaffBinding struct {
	ID               uint   `gorm:"primaryKey" json:"id"`
	AdminID          uint   `gorm:"uniqueIndex;not null" json:"admin_id"`
	AdminName        string `gorm:"size:128" json:"admin_name"`
	AdminVersion     uint64 `json:"-"`
	BotID            int64  `gorm:"uniqueIndex:uidx_shopbot_staff_chat" json:"-"`
	ChatID           int64  `gorm:"uniqueIndex:uidx_shopbot_staff_chat" json:"telegram_id,string"`
	Username         string `gorm:"size:64" json:"telegram_username"`
	Locale           string `gorm:"size:8" json:"-"`
	Nonce            string `gorm:"size:64" json:"-"`
	StaffPreferences `gorm:"embedded"`
	CreatedAt        time.Time `json:"created_at"`
}

func (StaffBinding) TableName() string { return "shopbot_staff_bindings" }

// A forced reply belongs to a single outbound Telegram message. There is no
// mutable "current ticket" for a chat and no saved message body.
type StaffPrompt struct {
	BindingID     uint  `gorm:"primaryKey;autoIncrement:false"`
	MessageID     int64 `gorm:"primaryKey;autoIncrement:false"`
	ConfigVersion uint
	TicketID      uint
	Version       uint
	Action        string    `gorm:"size:24"`
	ExpiresAt     time.Time `gorm:"index"`
}

func (StaffPrompt) TableName() string { return "shopbot_staff_prompts" }

type StaffLog struct {
	ID            uint      `gorm:"primaryKey" json:"id"`
	AdminID       uint      `json:"admin_id"`
	AdminName     string    `gorm:"size:128" json:"admin_name"`
	Action        string    `gorm:"size:32" json:"action"`
	TicketNo      string    `gorm:"size:64" json:"ticket_no"`
	TargetAdminID uint      `json:"target_admin_id,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

func (StaffLog) TableName() string { return "shopbot_staff_logs" }
