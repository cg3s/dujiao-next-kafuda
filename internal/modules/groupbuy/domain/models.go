package domain

import "time"

// Monetary counters are integer fen. Rules are copied into each group and never
// overwritten when an operator pauses or replaces the campaign.
type Text map[string]string
type Tier struct {
	Size   int    `json:"size"`
	Leader string `json:"leader_reward"`
	Member string `json:"member_reward"`
}
type Rules struct {
	Rollout        *int   `json:"rollout_percent"`
	Pilot          []uint `json:"pilot_user_ids"`
	Name           string `json:"name"`
	Names          Text   `json:"names"`
	Terms          Text   `json:"terms"`
	Poster         Text   `json:"poster"`
	Timezone       string `json:"timezone"`
	Mode           string `json:"mode"`
	ProductID      uint   `json:"product_id"`
	Slug           string `json:"product_slug"`
	SKUs           []uint `json:"sku_ids"`
	Profit         string `json:"profit_floor"`
	Fee            string `json:"fee_reserve,omitempty"` // Required in old snapshots, including "0". Never written for new groups.
	Leader         string `json:"leader_reward"`
	Member         string `json:"member_reward"`
	OpenHours      int    `json:"open_hours"`
	InviteHours    int    `json:"invite_hours"`
	ConfirmHours   int    `json:"confirm_hours"`
	Monthly        int    `json:"monthly_limit"`
	Public         bool   `json:"allow_public"`
	Discounts      bool   `json:"allow_discounts"`
	ExistingUnpaid bool   `json:"allow_existing_unpaid"`
	ExistingPaid   bool   `json:"allow_existing_paid"`
	Tiers          []Tier `json:"tiers"`
}
type Controls struct {
	ID              uint      `gorm:"primaryKey" json:"-"`
	Version         int       `json:"version"`
	Enabled         bool      `json:"enabled"`
	MineMenuEnabled *bool     `gorm:"default:true" json:"mine_menu_enabled"`
	Quefa           bool      `json:"quefa_enabled"`
	Payout          bool      `json:"payout_enabled"`
	Frozen          bool      `json:"frozen"`
	Notify          bool      `json:"notify_enabled"`
	Public          bool      `json:"public_enabled"`
	Tiers           bool      `json:"tiers_enabled"`
	UpdatedAt       time.Time `json:"updated_at"`
}

func (Controls) TableName() string { return "gb_controls" }

type Campaign struct {
	ID                          uint `gorm:"primaryKey"`
	Version                     int
	RuleVersion                 int
	Author, Applicant, Approver uint
	Status                      string `gorm:"index"`
	StartsAt, EndsAt            time.Time
	Budget, Reserved, Spent     int64
	Rules                       Rules `gorm:"serializer:json;type:text"`
	CreatedAt, UpdatedAt        time.Time
}

func (Campaign) TableName() string { return "gb_campaigns" }

type Group struct {
	ID                   string `gorm:"primaryKey;size:32"`
	CampaignID           uint   `gorm:"index"`
	RuleVersion          int
	CampaignEndsAt       time.Time
	Version              int
	LeaderID             uint `gorm:"index"`
	Month                string
	Status               string `gorm:"index"`
	Reason               string
	CaseBy               uint
	Public               bool
	Rules                Rules `gorm:"serializer:json;type:text"`
	Reserved, Spent      int64
	Size, Count          int
	ExpiresAt            time.Time `gorm:"index"`
	ConfirmAt            *time.Time
	NextCheck            time.Time `gorm:"index"`
	CreatedAt, UpdatedAt time.Time
}

func (Group) TableName() string { return "gb_groups" }

// MemberAudience is frozen at acceptance. A nil snapshot on a legacy
// acceptance means it was checked against the group's original rules.
type MemberAudience struct {
	ExistingUnpaid bool `json:"allow_existing_unpaid"`
	ExistingPaid   bool `json:"allow_existing_paid"`
}

func (r Rules) Audience() MemberAudience {
	return MemberAudience{ExistingUnpaid: r.ExistingUnpaid, ExistingPaid: r.ExistingPaid}
}

type Intent struct {
	ID                   string `gorm:"primaryKey;size:48"`
	GroupID              string `gorm:"index"`
	Digest               string `gorm:"size:64;uniqueIndex"`
	UserID               uint   `gorm:"index"`
	ProfileID            uint
	Public               bool
	ExistingUser         bool `gorm:"not null;default:false"` // Accepted without registering through this invitation.
	AcceptedAt           *time.Time
	AcceptedAudience     *MemberAudience `gorm:"serializer:json;type:text"`
	OrderID              uint
	CreatedAt, ExpiresAt time.Time
}

func (Intent) TableName() string { return "gb_intents" }

type Member struct {
	ID                                     uint
	GroupID                                string `gorm:"index"`
	UserID                                 uint   `gorm:"index"`
	OrderID                                uint   `gorm:"uniqueIndex"`
	ChildID                                uint   `gorm:"index"`
	Role, Status, OrderNo                  string
	Commission                             string
	Reward, Amount, Margin, Online, Wallet int64
	WalletRef                              string
	PaymentID, ChannelID                   uint
	UseBalance                             bool
	RequestKey, Fingerprint                string
	ProfileID                              uint
	Base, Rate, CommissionAmount, Fee      int64
	ConfirmDays                            int
	CustomerFeeEnabled                     bool
	RepeatBuyer                            bool `gorm:"not null;default:false"` // Paid history verified when reserving the seat.
	DispatchedAt, DeliveredAt              *time.Time
	CreatedAt, UpdatedAt                   time.Time
}

func (Member) TableName() string { return "gb_members" }

type Event struct {
	ID         uint      `json:"id"`
	GroupID    string    `json:"group_id" gorm:"index"`
	CampaignID uint      `json:"campaign_id"`
	AdminID    uint      `json:"admin_id"`
	Action     string    `json:"action"`
	Reason     string    `json:"reason"`
	CreatedAt  time.Time `json:"created_at"`
}

func (Event) TableName() string { return "gb_events" }

type Preference struct {
	UserID    uint      `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Telegram  bool      `json:"telegram"`
	Reminder  bool      `json:"reminder"`
	UpdatedAt time.Time `json:"-"`
}

func (Preference) TableName() string { return "gb_preferences" }

type Request struct {
	ID               string `gorm:"primaryKey;size:64"`
	Digest, Resource string
	CreatedAt        time.Time
}

func (Request) TableName() string { return "gb_requests" }

type Notice struct {
	ID        uint
	UserID    uint   `gorm:"index;uniqueIndex:idx_gb_notice_stage"`
	GroupID   string `gorm:"uniqueIndex:idx_gb_notice_stage"`
	Kind      string `gorm:"uniqueIndex:idx_gb_notice_stage"`
	EventID   uint
	Attempts  int
	NextAt    *time.Time `gorm:"index"`
	CreatedAt time.Time
}

func (Notice) TableName() string { return "gb_notices" }

// Observation is a unique first occurrence, not a log of page views or shares.
type Observation struct {
	ID         uint
	CampaignID uint   `gorm:"uniqueIndex:idx_gb_observation"`
	UserID     uint   `gorm:"uniqueIndex:idx_gb_observation"`
	Action     string `gorm:"size:20;uniqueIndex:idx_gb_observation"`
	OrderID    uint
	CreatedAt  time.Time
}

func (Observation) TableName() string { return "gb_observations" }
func Models() []any {
	return []any{&Controls{}, &Campaign{}, &Group{}, &Intent{}, &Member{}, &Event{}, &Preference{}, &Request{}, &Notice{}, &Observation{}}
}
