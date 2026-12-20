package domain

import "time"

const (
	Order         = "order"
	Recharge      = "recharge"
	Commission    = "commission"
	FirstOrder    = "first_order"
	FirstRecharge = "first_recharge"
	Checkin       = "checkin"
	Review        = "review"
	GroupBuy      = "group_buy"
	Enterprise    = "enterprise"
	Lottery       = "lottery"
	Adjustment    = "adjustment"
)

type EarningRule struct {
	Enabled bool  `json:"enabled"`
	Points  int64 `json:"points"`
	Unit    int64 `json:"unit"`
}
type Rules map[string]EarningRule

func DefaultRules() Rules {
	return Rules{
		Order: {true, 1, 10}, Recharge: {true, 1, 10}, Commission: {true, 1, 1},
		FirstOrder: {true, 10, 1}, FirstRecharge: {true, 10, 1}, Checkin: {true, 1, 1},
		Review: {true, 5, 1}, GroupBuy: {true, 5, 1}, Enterprise: {true, 20, 1}, Lottery: {true, 1, 1},
	}
}

// Immutable revisions price events by their occurrence time, including events
// processed after a restart or after a rule was disabled.
type Revision struct {
	Version     uint      `gorm:"primaryKey;autoIncrement:false"`
	EffectiveAt time.Time `gorm:"not null"`
	Enabled     bool
	Rules       Rules `gorm:"serializer:json;type:text;not null"`
}

func (Revision) TableName() string { return "points_rule_versions" }

// One allocation for each (reward, source). Refunds change its net entitlement,
// leaving the individual credits and reversals in the immutable ledger.
type Allocation struct {
	Kind        string `gorm:"primaryKey;size:24"`
	SourceID    uint   `gorm:"primaryKey;autoIncrement:false"`
	UserID      uint   `gorm:"not null;index"`
	RuleVersion uint
	Net         int64
	Changes     uint
}

func (Allocation) TableName() string { return "points_allocations" }
