package domain

import (
	"time"

	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

const (
	CampaignStatusDraft  = "draft"
	CampaignStatusActive = "active"
	CampaignStatusPaused = "paused"
	CampaignStatusEnded  = "ended"

	PrizeTypeWalletBalance = "wallet_balance"
	PrizeTypeCoupon        = "coupon"
	PrizeTypeCDK           = "cdk"
	PrizeTypeThanks        = "thanks"

	GrantSourceOrder  = "order"
	GrantSourceReview = "review"
	GrantSourceAdmin  = "admin"

	CodeStatusAvailable = "available"
	CodeStatusClaimed   = "claimed"

	RecordStatusIssued = "issued"

	GridSlotCount = 8
)

// Campaign defines a 9-grid lucky draw campaign (8 prize cells around the center button).
type Campaign struct {
	ID                 uint         `gorm:"primarykey" json:"id"`
	Slug               string       `gorm:"uniqueIndex;type:varchar(64);not null" json:"slug"`
	TitleJSON          jsonmap.JSON `gorm:"type:json;not null" json:"title"`
	SubtitleJSON       jsonmap.JSON `gorm:"type:json" json:"subtitle"`
	RulesJSON          jsonmap.JSON `gorm:"type:json" json:"rules"`
	BannerURL          string       `gorm:"type:varchar(512);not null;default:''" json:"banner_url"`
	Status             string       `gorm:"index;type:varchar(32);not null;default:'draft'" json:"status"`
	StartsAt           *time.Time   `gorm:"index" json:"starts_at"`
	EndsAt             *time.Time   `gorm:"index" json:"ends_at"`
	MinOrderAmount     money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"min_order_amount"`
	ChancesPerOrder    int          `gorm:"not null;default:1" json:"chances_per_order"`
	OrderStepAmount    money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"order_step_amount"`
	MaxChancesPerOrder int          `gorm:"not null;default:10" json:"max_chances_per_order"`
	DailyDrawLimit     int          `gorm:"not null;default:0" json:"daily_draw_limit"`
	TotalDrawLimit     int          `gorm:"not null;default:0" json:"total_draw_limit"`
	ChanceExpireDays   int          `gorm:"not null;default:30" json:"chance_expire_days"`
	GuaranteeAfter     int          `gorm:"not null;default:0" json:"guarantee_after"`
	ShowEntry          bool         `gorm:"not null;default:true" json:"show_entry"`
	SortOrder          int          `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt          time.Time    `gorm:"index" json:"created_at"`
	UpdatedAt          time.Time    `gorm:"index" json:"updated_at"`
	DeletedAt          *time.Time   `gorm:"index" json:"-"`

	Prizes []Prize `gorm:"foreignKey:CampaignID" json:"prizes,omitempty"`
}

func (Campaign) TableName() string { return "lottery_campaigns" }

// IsRunning reports whether the campaign is active and within its schedule window at now.
func (c *Campaign) IsRunning(now time.Time) bool {
	if c == nil || c.DeletedAt != nil || c.Status != CampaignStatusActive {
		return false
	}
	if c.StartsAt != nil && now.Before(*c.StartsAt) {
		return false
	}
	if c.EndsAt != nil && now.After(*c.EndsAt) {
		return false
	}
	return true
}

// Prize configures one slot (0..7) on the 9-grid board.
type Prize struct {
	ID                uint         `gorm:"primarykey" json:"id"`
	CampaignID        uint         `gorm:"index;not null" json:"campaign_id"`
	SlotIndex         int          `gorm:"not null;default:0" json:"slot_index"`
	NameJSON          jsonmap.JSON `gorm:"type:json;not null" json:"name"`
	SubtitleJSON      jsonmap.JSON `gorm:"type:json" json:"subtitle"`
	IconURL           string       `gorm:"type:varchar(512);not null;default:''" json:"icon_url"`
	PrizeType         string       `gorm:"type:varchar(32);not null" json:"prize_type"`
	RewardAmount      money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"reward_amount"`
	CouponType        string       `gorm:"type:varchar(16);not null;default:'fixed'" json:"coupon_type"`
	CouponMinAmount   money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"coupon_min_amount"`
	CouponMaxDiscount money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"coupon_max_discount"`
	CouponValidDays   int          `gorm:"not null;default:30" json:"coupon_valid_days"`
	Weight            int          `gorm:"not null;default:0" json:"weight"`
	TotalStock        int          `gorm:"not null;default:-1" json:"total_stock"`
	IssuedCount       int          `gorm:"not null;default:0" json:"issued_count"`
	PerUserLimit      int          `gorm:"not null;default:0" json:"per_user_limit"`
	IsBroadcast       bool         `gorm:"not null;default:true" json:"is_broadcast"`
	IsHighlight       bool         `gorm:"not null;default:false" json:"is_highlight"`
	CreatedAt         time.Time    `json:"created_at"`
	UpdatedAt         time.Time    `json:"updated_at"`

	AvailableCodeCount int64 `gorm:"-" json:"available_code_count,omitempty"`
}

func (Prize) TableName() string { return "lottery_prizes" }

// Grant records draw chances awarded to a user (idempotently keyed by campaign+source+source_ref).
type Grant struct {
	ID             uint       `gorm:"primarykey" json:"id"`
	CampaignID     uint       `gorm:"uniqueIndex:idx_lottery_grant_idem,priority:1;index:idx_lottery_grant_user,priority:1;not null" json:"campaign_id"`
	UserID         uint       `gorm:"index:idx_lottery_grant_user,priority:2;not null" json:"user_id"`
	Source         string     `gorm:"uniqueIndex:idx_lottery_grant_idem,priority:2;type:varchar(32);not null" json:"source"`
	SourceRef      string     `gorm:"uniqueIndex:idx_lottery_grant_idem,priority:3;type:varchar(128);not null" json:"source_ref"`
	TotalChances   int        `gorm:"not null" json:"total_chances"`
	UsedChances    int        `gorm:"not null;default:0" json:"used_chances"`
	RevokedChances int        `gorm:"not null;default:0" json:"revoked_chances"`
	Remark         string     `gorm:"type:varchar(255);not null;default:''" json:"remark"`
	ExpiresAt      *time.Time `gorm:"index" json:"expires_at"`
	CreatedAt      time.Time  `gorm:"index" json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

func (Grant) TableName() string { return "lottery_grants" }

// Remaining returns usable chances left on this grant.
func (g Grant) Remaining() int {
	rem := g.TotalChances - g.UsedChances - g.RevokedChances
	if rem < 0 {
		return 0
	}
	return rem
}

// PrizeCode stores independent CDK codes for cdk-type lottery prizes.
type PrizeCode struct {
	ID              uint       `gorm:"primarykey" json:"id"`
	CampaignID      uint       `gorm:"index;not null" json:"campaign_id"`
	PrizeID         uint       `gorm:"index:idx_lottery_code_claim,priority:1;uniqueIndex:idx_lottery_prize_code,priority:1;not null" json:"prize_id"`
	Code            string     `gorm:"uniqueIndex:idx_lottery_prize_code,priority:2;type:varchar(255);not null" json:"code"`
	Status          string     `gorm:"index:idx_lottery_code_claim,priority:2;type:varchar(24);not null;default:'available'" json:"status"`
	ClaimedByUserID *uint      `gorm:"index" json:"claimed_by_user_id,omitempty"`
	RecordID        *uint      `gorm:"index" json:"record_id,omitempty"`
	ClaimedAt       *time.Time `json:"claimed_at,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

func (PrizeCode) TableName() string { return "lottery_prize_codes" }

// Record is an immutable audit record of one lottery draw and its issued reward.
type Record struct {
	ID             uint         `gorm:"primarykey" json:"id"`
	RecordNo       string       `gorm:"uniqueIndex;type:varchar(64);not null" json:"record_no"`
	IdempotencyKey *string      `gorm:"uniqueIndex:idx_lottery_rec_idem;type:varchar(128)" json:"-"`
	CampaignID     uint         `gorm:"index:idx_lottery_rec_user,priority:1;not null" json:"campaign_id"`
	UserID         uint         `gorm:"index:idx_lottery_rec_user,priority:2;not null" json:"user_id"`
	GrantID        uint         `gorm:"index;not null" json:"grant_id"`
	PrizeID        uint         `gorm:"index;not null" json:"prize_id"`
	SlotIndex      int          `gorm:"not null" json:"slot_index"`
	PrizeNameJSON  jsonmap.JSON `gorm:"type:json;not null" json:"prize_name"`
	PrizeType      string       `gorm:"type:varchar(32);not null" json:"prize_type"`
	RewardAmount   money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"reward_amount"`
	RewardCurrency string       `gorm:"type:varchar(16);not null;default:''" json:"reward_currency"`
	RewardCode     string       `gorm:"type:varchar(255);not null;default:''" json:"reward_code"`
	WalletTxnID    *uint        `json:"wallet_txn_id,omitempty"`
	CouponID       *uint        `json:"coupon_id,omitempty"`
	PrizeCodeID    *uint        `json:"prize_code_id,omitempty"`
	Status         string       `gorm:"index;type:varchar(32);not null;default:'issued'" json:"status"`
	IsBroadcast    bool         `gorm:"not null;default:false" json:"is_broadcast"`
	ClientIP       string       `gorm:"type:varchar(64);not null;default:''" json:"client_ip,omitempty"`
	CreatedAt      time.Time    `gorm:"index" json:"created_at"`
}

func (Record) TableName() string { return "lottery_records" }
