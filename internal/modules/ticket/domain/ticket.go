package domain

import "time"

const (
	StatusPending         = "pending"
	StatusProcessing      = "processing"
	StatusWaitingCustomer = "waiting_customer"
	StatusResolved        = "resolved"
	StatusClosed          = "closed"

	RoleStaff  = "staff"
	RoleUser   = "user"
	RoleSystem = "system"
)

// Existing tickets belong to the order channel. Other channels are member-only.
// Version guards staff writes while
// PublicVersion deliberately excludes private staff activity.
type Ticket struct {
	ID              uint       `gorm:"primaryKey" json:"id"`
	Site            string     `gorm:"size:64;not null;index:idx_st_user;index:idx_st_queue;index:idx_st_order" json:"-"`
	TicketNo        string     `gorm:"size:64;uniqueIndex;not null" json:"ticket_no"`
	RelatedTicketNo string     `gorm:"size:64" json:"related_ticket_no,omitempty"`
	Business        string     `gorm:"size:16;not null;default:order;index:idx_st_business" json:"business"`
	ReferenceNo     string     `gorm:"size:128;not null;default:'';index:idx_st_business" json:"reference_no"`
	OrderID         uint       `gorm:"not null;index:idx_st_order" json:"order_id"`
	OrderNo         string     `gorm:"size:128;not null;index" json:"order_no"`
	UserID          uint       `gorm:"not null;index:idx_st_user" json:"user_id"`
	TargetType      string     `gorm:"size:16;not null" json:"target_type"`
	TargetID        uint       `gorm:"not null" json:"target_id"`
	Category        string     `gorm:"size:32;not null" json:"category"`
	Product         string     `gorm:"type:text" json:"product"`
	Status          string     `gorm:"size:32;not null;index:idx_st_queue;index:idx_st_due" json:"status"`
	Priority        string     `gorm:"size:16;not null" json:"priority"`
	AssigneeID      uint       `gorm:"not null;index:idx_st_queue" json:"assignee_id"`
	Version         uint       `gorm:"not null" json:"version"`
	PublicVersion   uint       `gorm:"not null" json:"public_version"`
	LastSeq         uint       `gorm:"not null" json:"last_seq"`
	LastStaffSeq    uint       `gorm:"not null" json:"last_staff_seq"`
	LastUserSeq     uint       `gorm:"not null" json:"last_user_seq"`
	LastMessageAt   time.Time  `gorm:"not null;index:idx_st_user" json:"last_message_at"`
	WaitingSince    *time.Time `gorm:"index:idx_st_queue" json:"waiting_since"`
	FirstResponseAt *time.Time `json:"first_response_at"`
	ResolvedAt      *time.Time `json:"resolved_at"`
	CloseDueAt      *time.Time `gorm:"index:idx_st_due" json:"close_due_at"`
	ClosedAt        *time.Time `json:"closed_at"`
	CloseReason     string     `gorm:"type:text" json:"close_reason"`
	CreatedAt       time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	ReadSeq         uint       `gorm:"->;-:migration" json:"read_seq"`
}

func (Ticket) TableName() string { return "support_tickets" }

// Active is the unique reservation held until the ticket closes.
type Active struct {
	TicketID   uint   `gorm:"primaryKey;autoIncrement:false"`
	Site       string `gorm:"size:64;not null;uniqueIndex:uidx_st_active"`
	OrderID    uint   `gorm:"not null;uniqueIndex:uidx_st_active"`
	TargetType string `gorm:"size:16;not null;uniqueIndex:uidx_st_active"`
	TargetID   uint   `gorm:"not null;uniqueIndex:uidx_st_active"`
	Category   string `gorm:"size:32;not null;uniqueIndex:uidx_st_active"`
}

func (Active) TableName() string { return "support_ticket_active" }

type Message struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TicketID  uint      `gorm:"not null;uniqueIndex:uidx_st_message" json:"ticket_id"`
	Seq       uint      `gorm:"not null;uniqueIndex:uidx_st_message" json:"seq"`
	Role      string    `gorm:"size:16;not null" json:"role"`
	ActorID   uint      `gorm:"not null" json:"actor_id"`
	Body      string    `gorm:"type:text;not null" json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

func (Message) TableName() string { return "support_ticket_messages" }

type Note struct {
	Attachments []AttachmentInfo `gorm:"-" json:"attachments,omitempty"`
	ID          uint             `gorm:"primaryKey" json:"id"`
	TicketID    uint             `gorm:"not null;index" json:"ticket_id"`
	ActorID     uint             `gorm:"not null" json:"actor_id"`
	Body        string           `gorm:"type:text;not null" json:"body"`
	CreatedAt   time.Time        `json:"created_at"`
}

func (Note) TableName() string { return "support_ticket_notes" }

type Event struct {
	ID        uint      `gorm:"primaryKey" json:"id"`
	TicketID  uint      `gorm:"not null;index" json:"ticket_id"`
	Role      string    `gorm:"size:16;not null" json:"role"`
	ActorID   uint      `gorm:"not null" json:"actor_id"`
	Action    string    `gorm:"size:32;not null" json:"action"`
	From      string    `gorm:"column:from_value;size:64" json:"from"`
	To        string    `gorm:"column:to_value;size:64" json:"to"`
	Reason    string    `gorm:"type:text" json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

func (Event) TableName() string { return "support_ticket_events" }

type Read struct {
	TicketID uint   `gorm:"primaryKey;autoIncrement:false"`
	Role     string `gorm:"size:16;primaryKey"`
	ActorID  uint   `gorm:"primaryKey;autoIncrement:false"`
	Seq      uint   `gorm:"not null"`
}

func (Read) TableName() string { return "support_ticket_reads" }

// Key is a digest scoped to site, actor (parent order for guests), operation
// and client request key. Do not persist any request content.
type Request struct {
	Key       string    `gorm:"primaryKey;size:128"`
	Hash      string    `gorm:"size:128;not null"`
	TicketID  uint      `gorm:"not null"`
	CreatedAt time.Time `gorm:"index"`
}

func (Request) TableName() string { return "support_ticket_requests" }

// Outbox references a ticket rather than copying an address or conversation.
type Outbox struct {
	ID            uint       `gorm:"primaryKey"`
	TicketID      uint       `gorm:"not null;uniqueIndex:uidx_st_delivery"`
	Seq           uint       `gorm:"not null;uniqueIndex:uidx_st_delivery"`
	Channel       string     `gorm:"size:32;not null;uniqueIndex:uidx_st_delivery"`
	IncludeReply  bool       `gorm:"not null;default:false"`
	Status        string     `gorm:"size:32;not null"`
	Attempts      int        `gorm:"not null"`
	LeaseVersion  uint       `gorm:"not null"`
	NextAttemptAt *time.Time `gorm:"index"`
	SentAt        *time.Time
	CreatedAt     time.Time
}

func (Outbox) TableName() string { return "support_ticket_outbox" }
