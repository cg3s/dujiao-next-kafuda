package contract

import (
	"time"

	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	"github.com/dujiao-next/internal/shared/money"
)

type CampaignListFilter struct {
	Status   string
	Keyword  string
	Page     int
	PageSize int
}

type RecordListFilter struct {
	CampaignID uint
	UserID     uint
	PrizeType  string
	Keyword    string
	Page       int
	PageSize   int
}

type PublicWinnerListFilter struct {
	CampaignID uint
	PrizeType  string
	PrizeIDs   []uint
	Page       int
	PageSize   int
}

type PublicWinnerSummary struct {
	TotalCount     int64            `json:"total_count"`
	HighlightCount int64            `json:"highlight_count"`
	ByPrizeType    map[string]int64 `json:"by_prize_type"`
}

type CodeListFilter struct {
	PrizeID  uint
	Status   string
	Page     int
	PageSize int
}

type CampaignStats struct {
	TotalDraws   int64 `json:"total_draws"`
	TotalWinners int64 `json:"total_winners"`
	TotalGrants  int64 `json:"total_grants"`
}

// Store owns non-transactional reads and admin management writes for lottery aggregates.
type Store interface {
	GetCampaignByID(id uint) (*lotterydomain.Campaign, error)
	GetCampaignBySlug(slug string) (*lotterydomain.Campaign, error)
	ListCampaigns(filter CampaignListFilter) ([]lotterydomain.Campaign, int64, error)
	ListActiveCampaigns(now time.Time) ([]lotterydomain.Campaign, error)
	GetActiveEntryCampaign(now time.Time) (*lotterydomain.Campaign, error)
	CreateCampaignWithPrizes(campaign *lotterydomain.Campaign, prizes []lotterydomain.Prize) error
	UpdateCampaignWithPrizes(campaign *lotterydomain.Campaign, prizes []lotterydomain.Prize) error
	SoftDeleteCampaign(id uint, now time.Time) error
	GetCampaignStats(campaignIDs []uint) (map[uint]CampaignStats, error)

	GetPrizeByID(id uint) (*lotterydomain.Prize, error)
	ListPrizesByCampaign(campaignID uint) ([]lotterydomain.Prize, error)
	CountAvailableCodesByPrizes(prizeIDs []uint) (map[uint]int64, error)

	ImportPrizeCodes(campaignID, prizeID uint, codes []string, now time.Time) (int, int, error)
	ListPrizeCodes(filter CodeListFilter) ([]lotterydomain.PrizeCode, int64, error)
	DeleteUnclaimedPrizeCode(campaignID, prizeID, codeID uint) error

	CreateGrantIdempotent(grant *lotterydomain.Grant) (bool, error)
	RevokeUnusedOrderGrants(sourceRef string, now time.Time) (int64, error)
	ListGrantsByUser(userID, campaignID uint, page, pageSize int) ([]lotterydomain.Grant, int64, error)
	CountRemainingChances(campaignID, userID uint, now time.Time) (int, error)
	CountEntryChances(campaignID, userID uint, orderNo string, now time.Time) (remaining, forOrder int, err error)
	CountUserDraws(campaignID, userID uint, since *time.Time) (int64, error)

	ListRecords(filter RecordListFilter) ([]lotterydomain.Record, int64, error)
	ListRecentBroadcastRecords(campaignID uint, limit int) ([]lotterydomain.Record, error)
	ListBroadcastRecords(filter PublicWinnerListFilter) ([]lotterydomain.Record, int64, error)
	GetBroadcastSummary(campaignID uint, highlightPrizeIDs []uint) (PublicWinnerSummary, error)
}

// WalletRewardInput describes an atomic wallet credit performed inside a draw transaction.
type WalletRewardInput struct {
	UserID    uint
	Amount    money.Amount
	Currency  string
	Reference string
	Remark    string
}

// CouponRewardInput describes a personal single-use coupon created inside a draw transaction.
type CouponRewardInput struct {
	UserID      uint
	Code        string
	CouponType  string
	Value       money.Amount
	MinAmount   money.Amount
	MaxDiscount money.Amount
	StartsAt    time.Time
	EndsAt      *time.Time
}

// DrawTransaction binds lottery persistence and cross-module reward writers to one database tx.
type DrawTransaction interface {
	GetRecordByIdempotencyKey(userID uint, key string) (*lotterydomain.Record, error)
	GetCampaignByID(id uint) (*lotterydomain.Campaign, error)
	ListPrizesByCampaign(campaignID uint) ([]lotterydomain.Prize, error)
	CountAvailableCodesByPrizes(prizeIDs []uint) (map[uint]int64, error)
	CountUserDraws(campaignID, userID uint, since *time.Time) (int64, error)
	CountUserPrizeWins(campaignID, userID uint) (map[uint]int64, error)
	CountRecentConsecutiveThanks(campaignID, userID uint, limit int) (int, error)
	ConsumeOneChance(campaignID, userID uint, now time.Time) (uint, error)
	CountRemainingChances(campaignID, userID uint, now time.Time) (int, error)
	IncrementPrizeIssued(prizeID uint) (bool, error)
	ClaimPrizeCode(prizeID, userID uint, now time.Time) (*lotterydomain.PrizeCode, error)
	AttachPrizeCodeRecord(codeID, recordID uint) error
	CreateRecord(record *lotterydomain.Record) error
	UpdateRecordReward(record *lotterydomain.Record) error

	CreditWallet(input WalletRewardInput) (uint, error)
	CreatePersonalCoupon(input CouponRewardInput) (uint, error)
}

// DrawTransactionRunner executes a full lottery draw atomically inside one DB transaction.
type DrawTransactionRunner interface {
	WithinDrawTransaction(fn func(tx DrawTransaction) error) error
}

// SettingPort reads default site currency BEFORE opening a write transaction.
type SettingPort interface {
	GetDefaultCurrency() (string, error)
}

// UserLookupPort resolves user emails for masked winner ticker and admin record inspection.
type UserLookupPort interface {
	GetUserIDByEmail(email string) (uint, error)
	GetEmailsByIDs(ids []uint) (map[uint]string, error)
}
