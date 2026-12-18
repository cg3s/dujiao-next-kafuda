package domain

import "time"

const (
	AlertCenter uint8 = 1 << iota
	AlertStaff
)

// OperatorAlert stays separate from buyer mail, even on a rolling downgrade.
// Seq is the message sequence for created/reply or the last public staff
// sequence for overdue. More buyer messages do not restart the same wait.
type OperatorAlert struct {
	Routes        uint8      `gorm:"not null;default:0"` // Zero is a legacy notification-center alert.
	ID            uint       `gorm:"primaryKey"`
	TicketID      uint       `gorm:"not null;uniqueIndex:uidx_ticket_alert"`
	Kind          string     `gorm:"size:16;not null;uniqueIndex:uidx_ticket_alert"`
	Seq           uint       `gorm:"not null;uniqueIndex:uidx_ticket_alert"`
	Attempts      int        `gorm:"not null"`
	LeaseVersion  uint       `gorm:"not null"`
	Delivered     string     `gorm:"type:text"` // opaque recipient fingerprints only
	NextAttemptAt *time.Time `gorm:"index"`
	FinishedAt    *time.Time
	CreatedAt     time.Time
}

func (OperatorAlert) TableName() string { return "support_ticket_alerts" }
