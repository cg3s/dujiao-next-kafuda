package application

import (
	"crypto/rand"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	lotterycontract "github.com/dujiao-next/internal/modules/lottery/contract"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

const (
	couponCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	defaultCurrency    = "CNY"
)

var slugPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,62}$`)

type Service struct {
	store    lotterycontract.Store
	uow      lotterycontract.DrawTransactionRunner
	settings lotterycontract.SettingPort
	users    lotterycontract.UserLookupPort
}

func NewService(
	store lotterycontract.Store,
	uow lotterycontract.DrawTransactionRunner,
	settings lotterycontract.SettingPort,
	users lotterycontract.UserLookupPort,
) *Service {
	return &Service{
		store:    store,
		uow:      uow,
		settings: settings,
		users:    users,
	}
}

type PrizeInput struct {
	ID                uint            `json:"id"`
	SlotIndex         int             `json:"slot_index"`
	Name              jsonmap.JSON    `json:"name"`
	Subtitle          jsonmap.JSON    `json:"subtitle"`
	IconURL           string          `json:"icon_url"`
	PrizeType         string          `json:"prize_type"`
	RewardAmount      decimal.Decimal `json:"reward_amount"`
	CouponType        string          `json:"coupon_type"`
	CouponMinAmount   decimal.Decimal `json:"coupon_min_amount"`
	CouponMaxDiscount decimal.Decimal `json:"coupon_max_discount"`
	CouponValidDays   int             `json:"coupon_valid_days"`
	Weight            int             `json:"weight"`
	TotalStock        int             `json:"total_stock"`
	PerUserLimit      int             `json:"per_user_limit"`
	IsBroadcast       bool            `json:"is_broadcast"`
	IsHighlight       bool            `json:"is_highlight"`
}

type CampaignInput struct {
	Slug               string          `json:"slug"`
	Title              jsonmap.JSON    `json:"title"`
	Subtitle           jsonmap.JSON    `json:"subtitle"`
	Rules              jsonmap.JSON    `json:"rules"`
	BannerURL          string          `json:"banner_url"`
	Status             string          `json:"status"`
	StartsAt           *time.Time      `json:"starts_at"`
	EndsAt             *time.Time      `json:"ends_at"`
	MinOrderAmount     decimal.Decimal `json:"min_order_amount"`
	ChancesPerOrder    int             `json:"chances_per_order"`
	OrderStepAmount    decimal.Decimal `json:"order_step_amount"`
	MaxChancesPerOrder int             `json:"max_chances_per_order"`
	DailyDrawLimit     int             `json:"daily_draw_limit"`
	TotalDrawLimit     int             `json:"total_draw_limit"`
	ChanceExpireDays   int             `json:"chance_expire_days"`
	GuaranteeAfter     int             `json:"guarantee_after"`
	ShowEntry          *bool           `json:"show_entry"`
	SortOrder          int             `json:"sort_order"`
	Prizes             []PrizeInput    `json:"prizes"`
}

type AdminCampaignItem struct {
	lotterydomain.Campaign
	Stats lotterycontract.CampaignStats `json:"stats"`
}

type PublicPrizeView struct {
	ID              uint         `json:"id"`
	SlotIndex       int          `json:"slot_index"`
	Name            jsonmap.JSON `json:"name"`
	Subtitle        jsonmap.JSON `json:"subtitle"`
	IconURL         string       `json:"icon_url"`
	PrizeType       string       `json:"prize_type"`
	RewardAmount    money.Amount `json:"reward_amount"`
	CouponType      string       `json:"coupon_type,omitempty"`
	CouponMinAmount money.Amount `json:"coupon_min_amount,omitempty"`
	CouponValidDays int          `json:"coupon_valid_days,omitempty"`
	IsHighlight     bool         `json:"is_highlight"`
	InStock         bool         `json:"in_stock"`
}

type WinnerTickerItem struct {
	RecordNo       string       `json:"record_no"`
	MaskedUser     string       `json:"masked_user"`
	PrizeID        uint         `json:"prize_id"`
	PrizeName      jsonmap.JSON `json:"prize_name"`
	PrizeType      string       `json:"prize_type"`
	RewardAmount   money.Amount `json:"reward_amount"`
	RewardCurrency string       `json:"reward_currency"`
	CouponType     string       `json:"coupon_type,omitempty"`
	IsHighlight    bool         `json:"is_highlight"`
	CreatedAt      time.Time    `json:"created_at"`
}

type PublicCampaignView struct {
	ID                 uint                                `json:"id"`
	Slug               string                              `json:"slug"`
	Title              jsonmap.JSON                        `json:"title"`
	Subtitle           jsonmap.JSON                        `json:"subtitle"`
	Rules              jsonmap.JSON                        `json:"rules"`
	BannerURL          string                              `json:"banner_url"`
	Status             string                              `json:"status"`
	StartsAt           *time.Time                          `json:"starts_at"`
	EndsAt             *time.Time                          `json:"ends_at"`
	MinOrderAmount     money.Amount                        `json:"min_order_amount"`
	ChancesPerOrder    int                                 `json:"chances_per_order"`
	OrderStepAmount    money.Amount                        `json:"order_step_amount"`
	MaxChancesPerOrder int                                 `json:"max_chances_per_order"`
	DailyDrawLimit     int                                 `json:"daily_draw_limit"`
	TotalDrawLimit     int                                 `json:"total_draw_limit"`
	GuaranteeAfter     int                                 `json:"guarantee_after"`
	ShowEntry          bool                                `json:"show_entry"`
	Currency           string                              `json:"currency"`
	Prizes             []PublicPrizeView                   `json:"prizes"`
	RecentWinners      []WinnerTickerItem                  `json:"recent_winners"`
	WinnerSummary      lotterycontract.PublicWinnerSummary `json:"winner_summary"`
}

type UserCampaignView struct {
	PublicCampaignView
	RemainingChances int                    `json:"remaining_chances"`
	TodayDraws       int64                  `json:"today_draws"`
	TotalDraws       int64                  `json:"total_draws"`
	MyRecentRecords  []lotterydomain.Record `json:"my_recent_records"`
}

// EntryView only includes what the storefront needs to render a lottery link.
type EntryView struct {
	CampaignID       uint       `json:"campaign_id"`
	ShowEntry        bool       `json:"show_entry"`
	EndsAt           *time.Time `json:"ends_at,omitempty"`
	RemainingChances int        `json:"remaining_chances"`
	OrderChances     int        `json:"order_chances"`
}

type DrawInput struct {
	CampaignID     uint
	UserID         uint
	IdempotencyKey string
	ClientIP       string
}

type DrawResult struct {
	Record           *lotterydomain.Record `json:"record"`
	SlotIndex        int                   `json:"slot_index"`
	RemainingChances int                   `json:"remaining_chances"`
	TodayDraws       int64                 `json:"today_draws"`
	TotalDraws       int64                 `json:"total_draws"`
}

type AdminRecordItem struct {
	lotterydomain.Record
	UserEmail string `json:"user_email,omitempty"`
}

type ManualGrantInput struct {
	CampaignID uint
	UserID     uint
	UserEmail  string
	Chances    int
	Remark     string
	AdminID    uint
}

func (s *Service) defaultCurrency() string {
	if s.settings != nil {
		if cur, err := s.settings.GetDefaultCurrency(); err == nil && strings.TrimSpace(cur) != "" {
			return strings.ToUpper(strings.TrimSpace(cur))
		}
	}
	return defaultCurrency
}

func hasAnyLocalizedText(m jsonmap.JSON) bool {
	for _, v := range m {
		if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
			return true
		}
	}
	return false
}

func validateCampaignAndPrizes(in CampaignInput, now time.Time) (*lotterydomain.Campaign, []lotterydomain.Prize, error) {
	slug := strings.ToLower(strings.TrimSpace(in.Slug))
	if !slugPattern.MatchString(slug) || !hasAnyLocalizedText(in.Title) {
		return nil, nil, lotterycontract.ErrCampaignInvalid
	}
	status := strings.TrimSpace(in.Status)
	if status == "" {
		status = lotterydomain.CampaignStatusDraft
	}
	switch status {
	case lotterydomain.CampaignStatusDraft, lotterydomain.CampaignStatusActive, lotterydomain.CampaignStatusPaused, lotterydomain.CampaignStatusEnded:
	default:
		return nil, nil, lotterycontract.ErrCampaignInvalid
	}
	if in.StartsAt != nil && in.EndsAt != nil && in.EndsAt.Before(*in.StartsAt) {
		return nil, nil, lotterycontract.ErrCampaignInvalid
	}
	if in.MinOrderAmount.IsNegative() || in.OrderStepAmount.IsNegative() || in.ChancesPerOrder < 0 || in.MaxChancesPerOrder < 0 || in.DailyDrawLimit < 0 || in.TotalDrawLimit < 0 || in.ChanceExpireDays < 0 || in.GuaranteeAfter < 0 {
		return nil, nil, lotterycontract.ErrCampaignInvalid
	}
	if len(in.Prizes) != lotterydomain.GridSlotCount {
		return nil, nil, lotterycontract.ErrPrizeInvalid
	}

	showEntry := true
	if in.ShowEntry != nil {
		showEntry = *in.ShowEntry
	}
	maxPerOrder := in.MaxChancesPerOrder
	if maxPerOrder == 0 && in.ChancesPerOrder > 0 {
		maxPerOrder = in.ChancesPerOrder
	}
	campaign := &lotterydomain.Campaign{
		Slug:               slug,
		TitleJSON:          in.Title,
		SubtitleJSON:       in.Subtitle,
		RulesJSON:          in.Rules,
		BannerURL:          strings.TrimSpace(in.BannerURL),
		Status:             status,
		StartsAt:           in.StartsAt,
		EndsAt:             in.EndsAt,
		MinOrderAmount:     money.FromDecimal(in.MinOrderAmount),
		ChancesPerOrder:    in.ChancesPerOrder,
		OrderStepAmount:    money.FromDecimal(in.OrderStepAmount),
		MaxChancesPerOrder: maxPerOrder,
		DailyDrawLimit:     in.DailyDrawLimit,
		TotalDrawLimit:     in.TotalDrawLimit,
		ChanceExpireDays:   in.ChanceExpireDays,
		GuaranteeAfter:     in.GuaranteeAfter,
		ShowEntry:          showEntry,
		SortOrder:          in.SortOrder,
		CreatedAt:          now,
		UpdatedAt:          now,
	}

	seenSlot := make(map[int]bool, lotterydomain.GridSlotCount)
	prizes := make([]lotterydomain.Prize, 0, lotterydomain.GridSlotCount)
	totalWeight := 0
	for _, p := range in.Prizes {
		if p.SlotIndex < 0 || p.SlotIndex >= lotterydomain.GridSlotCount || seenSlot[p.SlotIndex] {
			return nil, nil, lotterycontract.ErrPrizeInvalid
		}
		seenSlot[p.SlotIndex] = true
		if !hasAnyLocalizedText(p.Name) || p.Weight < 0 || p.PerUserLimit < 0 {
			return nil, nil, lotterycontract.ErrPrizeInvalid
		}
		pt := strings.TrimSpace(p.PrizeType)
		couponType := strings.TrimSpace(p.CouponType)
		validDays := p.CouponValidDays
		stock := p.TotalStock
		rewardAmt := p.RewardAmount
		minAmt := p.CouponMinAmount
		maxDisc := p.CouponMaxDiscount
		isBroadcast := p.IsBroadcast

		switch pt {
		case lotterydomain.PrizeTypeWalletBalance:
			if rewardAmt.LessThanOrEqual(decimal.Zero) {
				return nil, nil, lotterycontract.ErrPrizeInvalid
			}
			couponType = ""
			validDays = 0
		case lotterydomain.PrizeTypeCoupon:
			if couponType == "" {
				couponType = constants.CouponTypeFixed
			}
			if couponType != constants.CouponTypeFixed && couponType != constants.CouponTypePercent {
				return nil, nil, lotterycontract.ErrPrizeInvalid
			}
			if rewardAmt.LessThanOrEqual(decimal.Zero) || (couponType == constants.CouponTypePercent && rewardAmt.GreaterThan(decimal.NewFromInt(100))) {
				return nil, nil, lotterycontract.ErrPrizeInvalid
			}
			if minAmt.IsNegative() || maxDisc.IsNegative() {
				return nil, nil, lotterycontract.ErrPrizeInvalid
			}
			if validDays <= 0 {
				validDays = 30
			}
		case lotterydomain.PrizeTypeCDK:
			couponType = ""
			validDays = 0
			rewardAmt = decimal.Zero
		case lotterydomain.PrizeTypeThanks:
			couponType = ""
			validDays = 0
			rewardAmt = decimal.Zero
			stock = -1
			isBroadcast = false
		default:
			return nil, nil, lotterycontract.ErrPrizeInvalid
		}
		if stock < -1 {
			return nil, nil, lotterycontract.ErrPrizeInvalid
		}
		totalWeight += p.Weight
		prizes = append(prizes, lotterydomain.Prize{
			ID:                p.ID,
			SlotIndex:         p.SlotIndex,
			NameJSON:          p.Name,
			SubtitleJSON:      p.Subtitle,
			IconURL:           strings.TrimSpace(p.IconURL),
			PrizeType:         pt,
			RewardAmount:      money.FromDecimal(rewardAmt),
			CouponType:        couponType,
			CouponMinAmount:   money.FromDecimal(minAmt),
			CouponMaxDiscount: money.FromDecimal(maxDisc),
			CouponValidDays:   validDays,
			Weight:            p.Weight,
			TotalStock:        stock,
			PerUserLimit:      p.PerUserLimit,
			IsBroadcast:       isBroadcast,
			IsHighlight:       p.IsHighlight,
			CreatedAt:         now,
			UpdatedAt:         now,
		})
	}
	if totalWeight <= 0 {
		return nil, nil, lotterycontract.ErrPrizeInvalid
	}
	sort.Slice(prizes, func(i, j int) bool { return prizes[i].SlotIndex < prizes[j].SlotIndex })
	return campaign, prizes, nil
}

func (s *Service) ListCampaignsAdmin(filter lotterycontract.CampaignListFilter) ([]AdminCampaignItem, int64, error) {
	rows, total, err := s.store.ListCampaigns(filter)
	if err != nil {
		return nil, 0, err
	}
	ids := make([]uint, 0, len(rows))
	for _, r := range rows {
		ids = append(ids, r.ID)
	}
	statsMap, err := s.store.GetCampaignStats(ids)
	if err != nil {
		return nil, 0, err
	}
	out := make([]AdminCampaignItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, AdminCampaignItem{
			Campaign: r,
			Stats:    statsMap[r.ID],
		})
	}
	return out, total, nil
}

func (s *Service) GetCampaignAdmin(id uint) (*lotterydomain.Campaign, error) {
	c, err := s.store.GetCampaignByID(id)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, lotterycontract.ErrCampaignNotFound
	}
	s.populatePrizeCodeCounts(c.Prizes)
	return c, nil
}

func (s *Service) CreateCampaign(in CampaignInput) (*lotterydomain.Campaign, error) {
	now := time.Now().UTC()
	campaign, prizes, err := validateCampaignAndPrizes(in, now)
	if err != nil {
		return nil, err
	}
	existing, err := s.store.GetCampaignBySlug(campaign.Slug)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, lotterycontract.ErrCampaignSlugExists
	}
	if err := s.store.CreateCampaignWithPrizes(campaign, prizes); err != nil {
		return nil, err
	}
	return campaign, nil
}

func (s *Service) UpdateCampaign(id uint, in CampaignInput) (*lotterydomain.Campaign, error) {
	current, err := s.store.GetCampaignByID(id)
	if err != nil {
		return nil, err
	}
	if current == nil {
		return nil, lotterycontract.ErrCampaignNotFound
	}
	now := time.Now().UTC()
	campaign, prizes, err := validateCampaignAndPrizes(in, now)
	if err != nil {
		return nil, err
	}
	if campaign.Slug != current.Slug {
		dup, err := s.store.GetCampaignBySlug(campaign.Slug)
		if err != nil {
			return nil, err
		}
		if dup != nil && dup.ID != id {
			return nil, lotterycontract.ErrCampaignSlugExists
		}
	}
	campaign.ID = id
	campaign.CreatedAt = current.CreatedAt
	if err := s.store.UpdateCampaignWithPrizes(campaign, prizes); err != nil {
		return nil, err
	}
	s.populatePrizeCodeCounts(campaign.Prizes)
	return campaign, nil
}

func (s *Service) DeleteCampaign(id uint) error {
	current, err := s.store.GetCampaignByID(id)
	if err != nil {
		return err
	}
	if current == nil {
		return lotterycontract.ErrCampaignNotFound
	}
	return s.store.SoftDeleteCampaign(id, time.Now().UTC())
}

func (s *Service) ImportPrizeCodes(campaignID, prizeID uint, rawCodes []string) (int, int, error) {
	prize, err := s.store.GetPrizeByID(prizeID)
	if err != nil {
		return 0, 0, err
	}
	if prize == nil || prize.CampaignID != campaignID {
		return 0, 0, lotterycontract.ErrPrizeNotFound
	}
	if prize.PrizeType != lotterydomain.PrizeTypeCDK {
		return 0, 0, lotterycontract.ErrPrizeInvalid
	}
	clean := make([]string, 0, len(rawCodes))
	seen := make(map[string]bool, len(rawCodes))
	batchDupes := 0
	for _, raw := range rawCodes {
		c := strings.TrimSpace(raw)
		if c == "" || len(c) > 255 {
			continue
		}
		if seen[c] {
			batchDupes++
			continue
		}
		seen[c] = true
		clean = append(clean, c)
	}
	if len(clean) == 0 {
		return 0, 0, lotterycontract.ErrCodeInvalid
	}
	imported, dbSkipped, err := s.store.ImportPrizeCodes(campaignID, prizeID, clean, time.Now().UTC())
	return imported, dbSkipped + batchDupes, err
}

func (s *Service) ListPrizeCodes(campaignID, prizeID uint, status string, page, pageSize int) ([]lotterydomain.PrizeCode, int64, error) {
	prize, err := s.store.GetPrizeByID(prizeID)
	if err != nil {
		return nil, 0, err
	}
	if prize == nil || prize.CampaignID != campaignID {
		return nil, 0, lotterycontract.ErrPrizeNotFound
	}
	return s.store.ListPrizeCodes(lotterycontract.CodeListFilter{
		PrizeID:  prizeID,
		Status:   status,
		Page:     page,
		PageSize: pageSize,
	})
}

func (s *Service) DeletePrizeCode(campaignID, prizeID, codeID uint) error {
	return s.store.DeleteUnclaimedPrizeCode(campaignID, prizeID, codeID)
}

func (s *Service) GrantChancesManual(in ManualGrantInput) (*lotterydomain.Grant, error) {
	if in.CampaignID == 0 || in.Chances <= 0 || in.Chances > 1000 {
		return nil, lotterycontract.ErrGrantInvalid
	}
	campaign, err := s.store.GetCampaignByID(in.CampaignID)
	if err != nil {
		return nil, err
	}
	if campaign == nil {
		return nil, lotterycontract.ErrCampaignNotFound
	}
	userID := in.UserID
	if userID == 0 && strings.TrimSpace(in.UserEmail) != "" && s.users != nil {
		resolved, uErr := s.users.GetUserIDByEmail(strings.TrimSpace(in.UserEmail))
		if uErr != nil || resolved == 0 {
			return nil, lotterycontract.ErrGrantInvalid
		}
		userID = resolved
	}
	if userID == 0 {
		return nil, lotterycontract.ErrGrantInvalid
	}
	now := time.Now().UTC()
	var expiresAt *time.Time
	if campaign.ChanceExpireDays > 0 {
		exp := now.AddDate(0, 0, campaign.ChanceExpireDays)
		expiresAt = &exp
	}
	grant := &lotterydomain.Grant{
		CampaignID:   campaign.ID,
		UserID:       userID,
		Source:       lotterydomain.GrantSourceAdmin,
		SourceRef:    fmt.Sprintf("admin:%d:%s", in.AdminID, randomToken(10)),
		TotalChances: in.Chances,
		Remark:       strings.TrimSpace(in.Remark),
		ExpiresAt:    expiresAt,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if _, err := s.store.CreateGrantIdempotent(grant); err != nil {
		return nil, err
	}
	return grant, nil
}

// OnOrderPaid awards draw chances for all currently running campaigns whose threshold the paid order meets.
func (s *Service) OnOrderPaid(orderID, userID uint, totalAmount decimal.Decimal, orderNo string) error {
	if orderID == 0 || userID == 0 || !totalAmount.IsPositive() {
		return nil
	}
	now := time.Now().UTC()
	campaigns, err := s.store.ListActiveCampaigns(now)
	if err != nil {
		return err
	}
	sourceRef := fmt.Sprintf("order:%d", orderID)
	for _, c := range campaigns {
		if c.ChancesPerOrder <= 0 {
			continue
		}
		if totalAmount.LessThan(c.MinOrderAmount.Decimal) {
			continue
		}
		chances := c.ChancesPerOrder
		if c.OrderStepAmount.Decimal.IsPositive() {
			steps := int(totalAmount.Div(c.OrderStepAmount.Decimal).Floor().IntPart())
			if steps < 1 {
				continue
			}
			chances = steps * c.ChancesPerOrder
		}
		if c.MaxChancesPerOrder > 0 && chances > c.MaxChancesPerOrder {
			chances = c.MaxChancesPerOrder
		}
		if chances <= 0 {
			continue
		}
		var expiresAt *time.Time
		if c.ChanceExpireDays > 0 {
			exp := now.AddDate(0, 0, c.ChanceExpireDays)
			expiresAt = &exp
		}
		grant := &lotterydomain.Grant{
			CampaignID:   c.ID,
			UserID:       userID,
			Source:       lotterydomain.GrantSourceOrder,
			SourceRef:    sourceRef,
			TotalChances: chances,
			Remark:       strings.TrimSpace(orderNo),
			ExpiresAt:    expiresAt,
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		if _, err := s.store.CreateGrantIdempotent(grant); err != nil {
			return err
		}
	}
	return nil
}

// OnOrderRefunded revokes any unused draw chances previously granted by a refunded order.
func (s *Service) OnOrderRefunded(orderID uint) error {
	if orderID == 0 {
		return nil
	}
	_, err := s.store.RevokeUnusedOrderGrants(fmt.Sprintf("order:%d", orderID), time.Now().UTC())
	return err
}

func (s *Service) GetEntry(userID uint, orderNo string) (*EntryView, error) {
	now := time.Now().UTC()
	campaign, err := s.store.GetActiveEntryCampaign(now)
	// A hidden top campaign must not expose a different campaign from /lottery.
	if err != nil || campaign == nil || !campaign.ShowEntry {
		return nil, err
	}
	entry := &EntryView{CampaignID: campaign.ID, ShowEntry: true, EndsAt: campaign.EndsAt}
	if userID != 0 {
		entry.RemainingChances, entry.OrderChances, err = s.store.CountEntryChances(campaign.ID, userID, strings.TrimSpace(orderNo), now)
		if err != nil {
			return nil, err
		}
	}
	return entry, nil
}

func (s *Service) GetActivePublicCampaign() (*PublicCampaignView, error) {
	now := time.Now().UTC()
	campaigns, err := s.store.ListActiveCampaigns(now)
	if err != nil {
		return nil, err
	}
	if len(campaigns) == 0 {
		return nil, nil
	}
	return s.buildPublicView(&campaigns[0])
}

func (s *Service) GetUserCampaign(campaignID, userID uint) (*UserCampaignView, error) {
	var campaign *lotterydomain.Campaign
	var err error
	now := time.Now().UTC()
	if campaignID > 0 {
		campaign, err = s.store.GetCampaignByID(campaignID)
	} else {
		list, lErr := s.store.ListActiveCampaigns(now)
		if lErr != nil {
			return nil, lErr
		}
		if len(list) > 0 {
			campaign = &list[0]
		}
	}
	if err != nil {
		return nil, err
	}
	if campaign == nil {
		return nil, lotterycontract.ErrCampaignNotFound
	}
	pub, err := s.buildPublicView(campaign)
	if err != nil {
		return nil, err
	}
	remaining, err := s.store.CountRemainingChances(campaign.ID, userID, now)
	if err != nil {
		return nil, err
	}
	todayStart := startOfDayUTC(now)
	todayDraws, err := s.store.CountUserDraws(campaign.ID, userID, &todayStart)
	if err != nil {
		return nil, err
	}
	totalDraws, err := s.store.CountUserDraws(campaign.ID, userID, nil)
	if err != nil {
		return nil, err
	}
	myRecords, _, err := s.store.ListRecords(lotterycontract.RecordListFilter{
		CampaignID: campaign.ID,
		UserID:     userID,
		Page:       1,
		PageSize:   10,
	})
	if err != nil {
		return nil, err
	}
	return &UserCampaignView{
		PublicCampaignView: *pub,
		RemainingChances:   remaining,
		TodayDraws:         todayDraws,
		TotalDraws:         totalDraws,
		MyRecentRecords:    myRecords,
	}, nil
}

func (s *Service) Draw(in DrawInput) (*DrawResult, error) {
	if in.CampaignID == 0 || in.UserID == 0 {
		return nil, lotterycontract.ErrCampaignInvalid
	}
	// Read site currency outside any database transaction to stay SQLite deadlock-safe.
	currency := s.defaultCurrency()
	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if len(idemKey) > 120 {
		idemKey = idemKey[:120]
	}

	now := time.Now().UTC()
	todayStart := startOfDayUTC(now)
	var result *DrawResult

	err := s.uow.WithinDrawTransaction(func(tx lotterycontract.DrawTransaction) error {
		if idemKey != "" {
			if existing, err := tx.GetRecordByIdempotencyKey(in.UserID, idemKey); err != nil {
				return err
			} else if existing != nil && existing.CampaignID == in.CampaignID {
				remaining, _ := tx.CountRemainingChances(in.CampaignID, in.UserID, now)
				todayDraws, _ := tx.CountUserDraws(in.CampaignID, in.UserID, &todayStart)
				totalDraws, _ := tx.CountUserDraws(in.CampaignID, in.UserID, nil)
				result = &DrawResult{
					Record:           existing,
					SlotIndex:        existing.SlotIndex,
					RemainingChances: remaining,
					TodayDraws:       todayDraws,
					TotalDraws:       totalDraws,
				}
				return nil
			}
		}

		campaign, err := tx.GetCampaignByID(in.CampaignID)
		if err != nil {
			return err
		}
		if campaign == nil {
			return lotterycontract.ErrCampaignNotFound
		}
		if !campaign.IsRunning(now) {
			return lotterycontract.ErrCampaignInactive
		}

		todayDraws, err := tx.CountUserDraws(campaign.ID, in.UserID, &todayStart)
		if err != nil {
			return err
		}
		if campaign.DailyDrawLimit > 0 && int(todayDraws) >= campaign.DailyDrawLimit {
			return lotterycontract.ErrDailyLimitReached
		}

		totalDraws, err := tx.CountUserDraws(campaign.ID, in.UserID, nil)
		if err != nil {
			return err
		}
		if campaign.TotalDrawLimit > 0 && int(totalDraws) >= campaign.TotalDrawLimit {
			return lotterycontract.ErrTotalLimitReached
		}

		prizes, err := tx.ListPrizesByCampaign(campaign.ID)
		if err != nil {
			return err
		}
		if len(prizes) == 0 {
			return lotterycontract.ErrPrizeInvalid
		}

		cdkIDs := make([]uint, 0)
		for _, p := range prizes {
			if p.PrizeType == lotterydomain.PrizeTypeCDK {
				cdkIDs = append(cdkIDs, p.ID)
			}
		}
		codeCounts, err := tx.CountAvailableCodesByPrizes(cdkIDs)
		if err != nil {
			return err
		}
		userWins, err := tx.CountUserPrizeWins(campaign.ID, in.UserID)
		if err != nil {
			return err
		}

		forceWin := false
		if campaign.GuaranteeAfter > 0 {
			consecutiveThanks, err := tx.CountRecentConsecutiveThanks(campaign.ID, in.UserID, campaign.GuaranteeAfter-1)
			if err != nil {
				return err
			}
			if consecutiveThanks >= campaign.GuaranteeAfter-1 {
				forceWin = true
			}
		}

		eligible := make([]lotterydomain.Prize, 0, len(prizes))
		nonThanks := make([]lotterydomain.Prize, 0, len(prizes))
		var fallbackThanks *lotterydomain.Prize
		for i := range prizes {
			p := prizes[i]
			if p.PrizeType == lotterydomain.PrizeTypeThanks && fallbackThanks == nil {
				cp := p
				fallbackThanks = &cp
			}
			if !isPrizeEligible(p, codeCounts[p.ID], userWins[p.ID]) {
				continue
			}
			if p.Weight > 0 {
				eligible = append(eligible, p)
				if p.PrizeType != lotterydomain.PrizeTypeThanks {
					nonThanks = append(nonThanks, p)
				}
			}
		}

		var chosen *lotterydomain.Prize
		if forceWin && len(nonThanks) > 0 {
			chosen = pickWeightedPrize(nonThanks)
		} else if len(eligible) > 0 {
			chosen = pickWeightedPrize(eligible)
		} else if fallbackThanks != nil {
			chosen = fallbackThanks
		}
		if chosen == nil {
			return lotterycontract.ErrDrawFailed
		}

		// Consume one chance atomically before reserving stock & issuing reward.
		grantID, err := tx.ConsumeOneChance(campaign.ID, in.UserID, now)
		if err != nil {
			return err
		}

		// Reserve prize stock (and CDK code if applicable); fall back to thanks if raced out.
		var claimedCode *lotterydomain.PrizeCode
		if chosen.PrizeType != lotterydomain.PrizeTypeThanks {
			ok, err := tx.IncrementPrizeIssued(chosen.ID)
			if err != nil {
				return err
			}
			if !ok {
				if fallbackThanks == nil {
					return lotterycontract.ErrDrawFailed
				}
				chosen = fallbackThanks
			} else if chosen.PrizeType == lotterydomain.PrizeTypeCDK {
				code, err := tx.ClaimPrizeCode(chosen.ID, in.UserID, now)
				if err != nil {
					return err
				}
				if code == nil {
					if fallbackThanks == nil {
						return lotterycontract.ErrDrawFailed
					}
					chosen = fallbackThanks
				} else {
					claimedCode = code
				}
			}
		} else {
			_, _ = tx.IncrementPrizeIssued(chosen.ID)
		}

		var idemPtr *string
		if idemKey != "" {
			k := idemKey
			idemPtr = &k
		}
		recordNo := fmt.Sprintf("LTR%s%s", now.Format("20060102150405"), randomToken(6))
		record := &lotterydomain.Record{
			RecordNo:       recordNo,
			IdempotencyKey: idemPtr,
			CampaignID:     campaign.ID,
			UserID:         in.UserID,
			GrantID:        grantID,
			PrizeID:        chosen.ID,
			SlotIndex:      chosen.SlotIndex,
			PrizeNameJSON:  chosen.NameJSON,
			PrizeType:      chosen.PrizeType,
			RewardAmount:   chosen.RewardAmount,
			RewardCurrency: currency,
			Status:         lotterydomain.RecordStatusIssued,
			IsBroadcast:    chosen.IsBroadcast && chosen.PrizeType != lotterydomain.PrizeTypeThanks,
			ClientIP:       strings.TrimSpace(in.ClientIP),
			CreatedAt:      now,
		}
		if err := tx.CreateRecord(record); err != nil {
			return err
		}

		// Issue actual reward atomically in the same transaction.
		switch chosen.PrizeType {
		case lotterydomain.PrizeTypeWalletBalance:
			txnID, err := tx.CreditWallet(lotterycontract.WalletRewardInput{
				UserID:    in.UserID,
				Amount:    chosen.RewardAmount,
				Currency:  currency,
				Reference: "lottery:" + record.RecordNo,
				Remark:    fmt.Sprintf("Lottery reward (%s)", campaign.Slug),
			})
			if err != nil {
				return err
			}
			if txnID > 0 {
				record.WalletTxnID = &txnID
			}
			if err := tx.UpdateRecordReward(record); err != nil {
				return err
			}
		case lotterydomain.PrizeTypeCoupon:
			couponCode := "LOT-" + randomToken(10)
			validDays := chosen.CouponValidDays
			if validDays <= 0 {
				validDays = 30
			}
			endsAt := now.AddDate(0, 0, validDays)
			couponID, err := tx.CreatePersonalCoupon(lotterycontract.CouponRewardInput{
				UserID:      in.UserID,
				Code:        couponCode,
				CouponType:  chosen.CouponType,
				Value:       chosen.RewardAmount,
				MinAmount:   chosen.CouponMinAmount,
				MaxDiscount: chosen.CouponMaxDiscount,
				StartsAt:    now,
				EndsAt:      &endsAt,
			})
			if err != nil {
				return err
			}
			record.RewardCode = couponCode
			if couponID > 0 {
				record.CouponID = &couponID
			}
			if err := tx.UpdateRecordReward(record); err != nil {
				return err
			}
		case lotterydomain.PrizeTypeCDK:
			if claimedCode == nil {
				return lotterycontract.ErrDrawFailed
			}
			if err := tx.AttachPrizeCodeRecord(claimedCode.ID, record.ID); err != nil {
				return err
			}
			record.RewardCode = claimedCode.Code
			record.PrizeCodeID = &claimedCode.ID
			if err := tx.UpdateRecordReward(record); err != nil {
				return err
			}
		}

		remaining, err := tx.CountRemainingChances(campaign.ID, in.UserID, now)
		if err != nil {
			return err
		}
		result = &DrawResult{
			Record:           record,
			SlotIndex:        record.SlotIndex,
			RemainingChances: remaining,
			TodayDraws:       todayDraws + 1,
			TotalDraws:       totalDraws + 1,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) ListUserRecords(userID, campaignID uint, page, pageSize int) ([]lotterydomain.Record, int64, error) {
	return s.store.ListRecords(lotterycontract.RecordListFilter{
		CampaignID: campaignID,
		UserID:     userID,
		Page:       page,
		PageSize:   pageSize,
	})
}

func (s *Service) ListUserGrants(userID, campaignID uint, page, pageSize int) ([]lotterydomain.Grant, int64, error) {
	return s.store.ListGrantsByUser(userID, campaignID, page, pageSize)
}

func (s *Service) ListRecordsAdmin(filter lotterycontract.RecordListFilter) ([]AdminRecordItem, int64, error) {
	rows, total, err := s.store.ListRecords(filter)
	if err != nil {
		return nil, 0, err
	}
	emails := s.lookupEmails(rows)
	out := make([]AdminRecordItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, AdminRecordItem{
			Record:    r,
			UserEmail: emails[r.UserID],
		})
	}
	return out, total, nil
}

func (s *Service) ListPublicWinners(campaignID uint, prizeType string, highlightOnly bool, page, pageSize int) ([]WinnerTickerItem, int64, error) {
	var campaign *lotterydomain.Campaign
	var err error
	if campaignID > 0 {
		campaign, err = s.store.GetCampaignByID(campaignID)
		if err != nil {
			return nil, 0, err
		}
		if campaign == nil || campaign.Status == lotterydomain.CampaignStatusDraft {
			return nil, 0, lotterycontract.ErrCampaignNotFound
		}
	} else {
		list, lErr := s.store.ListActiveCampaigns(time.Now().UTC())
		if lErr != nil {
			return nil, 0, lErr
		}
		if len(list) == 0 {
			return []WinnerTickerItem{}, 0, nil
		}
		campaign = &list[0]
	}

	normalizedType := strings.TrimSpace(prizeType)
	if normalizedType != "" &&
		normalizedType != lotterydomain.PrizeTypeWalletBalance &&
		normalizedType != lotterydomain.PrizeTypeCoupon &&
		normalizedType != lotterydomain.PrizeTypeCDK {
		return []WinnerTickerItem{}, 0, nil
	}

	prizeByID := make(map[uint]lotterydomain.Prize, len(campaign.Prizes))
	highlightPrizeIDs := make([]uint, 0)
	for _, p := range campaign.Prizes {
		prizeByID[p.ID] = p
		if p.IsHighlight {
			highlightPrizeIDs = append(highlightPrizeIDs, p.ID)
		}
	}

	var filterPrizeIDs []uint
	if highlightOnly {
		if len(highlightPrizeIDs) == 0 {
			return []WinnerTickerItem{}, 0, nil
		}
		filterPrizeIDs = highlightPrizeIDs
	}

	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 50 {
		pageSize = 50
	}

	rows, total, err := s.store.ListBroadcastRecords(lotterycontract.PublicWinnerListFilter{
		CampaignID: campaign.ID,
		PrizeType:  normalizedType,
		PrizeIDs:   filterPrizeIDs,
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		return nil, 0, err
	}
	return s.toWinnerTickerItems(rows, prizeByID), total, nil
}

func (s *Service) toWinnerTickerItems(rows []lotterydomain.Record, prizeByID map[uint]lotterydomain.Prize) []WinnerTickerItem {
	emails := s.lookupEmails(rows)
	winners := make([]WinnerTickerItem, 0, len(rows))
	for _, r := range rows {
		prize := prizeByID[r.PrizeID]
		winners = append(winners, WinnerTickerItem{
			RecordNo:       r.RecordNo,
			MaskedUser:     MaskEmail(emails[r.UserID], r.UserID),
			PrizeID:        r.PrizeID,
			PrizeName:      r.PrizeNameJSON,
			PrizeType:      r.PrizeType,
			RewardAmount:   r.RewardAmount,
			RewardCurrency: r.RewardCurrency,
			CouponType:     prize.CouponType,
			IsHighlight:    prize.IsHighlight,
			CreatedAt:      r.CreatedAt,
		})
	}
	return winners
}

func (s *Service) buildPublicView(campaign *lotterydomain.Campaign) (*PublicCampaignView, error) {
	s.populatePrizeCodeCounts(campaign.Prizes)
	prizes := make([]PublicPrizeView, 0, len(campaign.Prizes))
	prizeByID := make(map[uint]lotterydomain.Prize, len(campaign.Prizes))
	highlightPrizeIDs := make([]uint, 0)
	for _, p := range campaign.Prizes {
		prizeByID[p.ID] = p
		if p.IsHighlight {
			highlightPrizeIDs = append(highlightPrizeIDs, p.ID)
		}
		inStock := isPrizeInStock(p, p.AvailableCodeCount)
		prizes = append(prizes, PublicPrizeView{
			ID:              p.ID,
			SlotIndex:       p.SlotIndex,
			Name:            p.NameJSON,
			Subtitle:        p.SubtitleJSON,
			IconURL:         p.IconURL,
			PrizeType:       p.PrizeType,
			RewardAmount:    p.RewardAmount,
			CouponType:      p.CouponType,
			CouponMinAmount: p.CouponMinAmount,
			CouponValidDays: p.CouponValidDays,
			IsHighlight:     p.IsHighlight,
			InStock:         inStock,
		})
	}
	broadcasts, err := s.store.ListRecentBroadcastRecords(campaign.ID, 20)
	if err != nil {
		return nil, err
	}
	summary, err := s.store.GetBroadcastSummary(campaign.ID, highlightPrizeIDs)
	if err != nil {
		return nil, err
	}
	winners := s.toWinnerTickerItems(broadcasts, prizeByID)
	return &PublicCampaignView{
		ID:                 campaign.ID,
		Slug:               campaign.Slug,
		Title:              campaign.TitleJSON,
		Subtitle:           campaign.SubtitleJSON,
		Rules:              campaign.RulesJSON,
		BannerURL:          campaign.BannerURL,
		Status:             campaign.Status,
		StartsAt:           campaign.StartsAt,
		EndsAt:             campaign.EndsAt,
		MinOrderAmount:     campaign.MinOrderAmount,
		ChancesPerOrder:    campaign.ChancesPerOrder,
		OrderStepAmount:    campaign.OrderStepAmount,
		MaxChancesPerOrder: campaign.MaxChancesPerOrder,
		DailyDrawLimit:     campaign.DailyDrawLimit,
		TotalDrawLimit:     campaign.TotalDrawLimit,
		GuaranteeAfter:     campaign.GuaranteeAfter,
		ShowEntry:          campaign.ShowEntry,
		Currency:           s.defaultCurrency(),
		Prizes:             prizes,
		RecentWinners:      winners,
		WinnerSummary:      summary,
	}, nil
}

func (s *Service) populatePrizeCodeCounts(prizes []lotterydomain.Prize) {
	cdkIDs := make([]uint, 0)
	for _, p := range prizes {
		if p.PrizeType == lotterydomain.PrizeTypeCDK {
			cdkIDs = append(cdkIDs, p.ID)
		}
	}
	if len(cdkIDs) == 0 {
		return
	}
	counts, err := s.store.CountAvailableCodesByPrizes(cdkIDs)
	if err != nil {
		return
	}
	for i := range prizes {
		if prizes[i].PrizeType == lotterydomain.PrizeTypeCDK {
			prizes[i].AvailableCodeCount = counts[prizes[i].ID]
		}
	}
}

func (s *Service) lookupEmails(records []lotterydomain.Record) map[uint]string {
	if s.users == nil || len(records) == 0 {
		return map[uint]string{}
	}
	ids := make([]uint, 0, len(records))
	seen := make(map[uint]bool, len(records))
	for _, r := range records {
		if r.UserID > 0 && !seen[r.UserID] {
			seen[r.UserID] = true
			ids = append(ids, r.UserID)
		}
	}
	res, err := s.users.GetEmailsByIDs(ids)
	if err != nil || res == nil {
		return map[uint]string{}
	}
	return res
}

func isPrizeInStock(p lotterydomain.Prize, availableCodes int64) bool {
	if p.PrizeType == lotterydomain.PrizeTypeThanks {
		return true
	}
	if p.TotalStock >= 0 && p.IssuedCount >= p.TotalStock {
		return false
	}
	if p.PrizeType == lotterydomain.PrizeTypeCDK && availableCodes <= 0 {
		return false
	}
	return true
}

func isPrizeEligible(p lotterydomain.Prize, availableCodes, userWinCount int64) bool {
	if !isPrizeInStock(p, availableCodes) {
		return false
	}
	if p.PerUserLimit > 0 && int(userWinCount) >= p.PerUserLimit {
		return false
	}
	return true
}

func pickWeightedPrize(candidates []lotterydomain.Prize) *lotterydomain.Prize {
	total := int64(0)
	for _, p := range candidates {
		if p.Weight > 0 {
			total += int64(p.Weight)
		}
	}
	if total <= 0 {
		return nil
	}
	n, err := rand.Int(rand.Reader, big.NewInt(total))
	if err != nil {
		cp := candidates[0]
		return &cp
	}
	target := n.Int64()
	acc := int64(0)
	for i := range candidates {
		if candidates[i].Weight <= 0 {
			continue
		}
		acc += int64(candidates[i].Weight)
		if target < acc {
			cp := candidates[i]
			return &cp
		}
	}
	cp := candidates[len(candidates)-1]
	return &cp
}

func randomToken(length int) string {
	var sb strings.Builder
	sb.Grow(length)
	max := big.NewInt(int64(len(couponCodeAlphabet)))
	for i := 0; i < length; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			sb.WriteByte(couponCodeAlphabet[i%len(couponCodeAlphabet)])
			continue
		}
		sb.WriteByte(couponCodeAlphabet[n.Int64()])
	}
	return sb.String()
}

func startOfDayUTC(now time.Time) time.Time {
	u := now.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 0, 0, 0, 0, time.UTC)
}

// MaskEmail masks a winner's email for public ticker display (e.g. a***@gmail.com).
func MaskEmail(email string, userID uint) string {
	email = strings.TrimSpace(email)
	if email == "" {
		return fmt.Sprintf("User#%d", userID)
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 {
		if len(email) <= 2 {
			return email[:1] + "***"
		}
		return email[:2] + "***"
	}
	local := email[:at]
	domain := email[at:]
	if len(local) <= 2 {
		return local[:1] + "***" + domain
	}
	return local[:2] + "***" + domain
}
