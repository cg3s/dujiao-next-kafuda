package lotteryhttp

import (
	"errors"
	"strings"

	lotteryapp "github.com/dujiao-next/internal/modules/lottery/application"
	lotterycontract "github.com/dujiao-next/internal/modules/lottery/contract"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	"github.com/dujiao-next/internal/platform/http/ginutil"
	"github.com/dujiao-next/internal/platform/http/response"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/gin-gonic/gin"
	"github.com/shopspring/decimal"
)

type Handler struct {
	service *lotteryapp.Service
}

func NewHandler(service *lotteryapp.Service) *Handler {
	return &Handler{service: service}
}

func respondLotteryError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, lotterycontract.ErrCampaignNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.lottery_not_found", nil)
	case errors.Is(err, lotterycontract.ErrCampaignInactive):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_inactive", nil)
	case errors.Is(err, lotterycontract.ErrCampaignInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_invalid", nil)
	case errors.Is(err, lotterycontract.ErrCampaignSlugExists):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_slug_exists", nil)
	case errors.Is(err, lotterycontract.ErrNoChances):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_no_chances", nil)
	case errors.Is(err, lotterycontract.ErrDailyLimitReached):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_daily_limit_reached", nil)
	case errors.Is(err, lotterycontract.ErrTotalLimitReached):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_total_limit_reached", nil)
	case errors.Is(err, lotterycontract.ErrPrizeNotFound):
		ginutil.RespondError(c, response.CodeNotFound, "error.lottery_prize_not_found", nil)
	case errors.Is(err, lotterycontract.ErrPrizeInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_prize_invalid", nil)
	case errors.Is(err, lotterycontract.ErrCodeInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_code_invalid", nil)
	case errors.Is(err, lotterycontract.ErrCodeClaimed):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_code_claimed", nil)
	case errors.Is(err, lotterycontract.ErrGrantInvalid):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_grant_invalid", nil)
	case errors.Is(err, lotterycontract.ErrDrawFailed):
		ginutil.RespondError(c, response.CodeBadRequest, "error.lottery_draw_failed", nil)
	default:
		ginutil.RespondError(c, response.CodeInternal, "error.internal_error", err)
	}
}

func (h *Handler) PublicEntry(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	h.respondEntry(c, 0, "")
}

func (h *Handler) UserEntry(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	orderNo := strings.TrimSpace(c.Query("order_no"))
	if len(orderNo) > 128 || strings.ContainsRune(orderNo, '\x00') {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	h.respondEntry(c, userID, orderNo)
}

func (h *Handler) respondEntry(c *gin.Context, userID uint, orderNo string) {
	view, err := h.service.GetEntry(userID, orderNo)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, view)
}

// PublicGetActiveCampaign returns the currently active lottery campaign (or null if none).
func (h *Handler) PublicGetActiveCampaign(c *gin.Context) {
	view, err := h.service.GetActivePublicCampaign()
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, view)
}

// PublicListWinners returns paginated masked winning records for a public lottery campaign.
func (h *Handler) PublicListWinners(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)
	campaignID, _ := ginutil.ParseQueryUint(c.Query("campaign_id"), false)
	prizeType := strings.TrimSpace(c.Query("prize_type"))
	highlightRaw := strings.TrimSpace(c.Query("highlight_only"))
	highlightOnly := strings.EqualFold(highlightRaw, "true") || highlightRaw == "1"

	items, total, err := h.service.ListPublicWinners(campaignID, prizeType, highlightOnly, page, pageSize)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

// UserGetCampaign returns the campaign detail along with the signed-in user's chances and recent draws.
func (h *Handler) UserGetCampaign(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	var campaignID uint
	if raw := strings.TrimSpace(c.Param("id")); raw != "" && raw != "active" {
		parsed, err := ginutil.ParseParamUint(c, "id")
		if err != nil {
			ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
			return
		}
		campaignID = parsed
	}
	view, err := h.service.GetUserCampaign(campaignID, userID)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	if c.GetBool("storefront_session") {
		hideAwardCodes(view.MyRecentRecords)
	}
	response.Success(c, view)
}

// UserDraw executes one atomic lottery draw for the authenticated user.
func (h *Handler) UserDraw(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	campaignID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	res, err := h.service.Draw(lotteryapp.DrawInput{
		CampaignID:     campaignID,
		UserID:         userID,
		IdempotencyKey: c.GetHeader("Idempotency-Key"),
		ClientIP:       c.ClientIP(),
	})
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, res)
}

// UserListRecords lists the authenticated user's lottery draw history.
func (h *Handler) UserListRecords(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	page, pageSize := ginutil.ParsePagination(c)
	campaignID, _ := ginutil.ParseQueryUint(c.Query("campaign_id"), false)
	rows, total, err := h.service.ListUserRecords(userID, campaignID, page, pageSize)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	if c.GetBool("storefront_session") {
		hideAwardCodes(rows)
	}
	response.SuccessWithPage(c, rows, response.BuildPagination(page, pageSize, total))
}

func hideAwardCodes(rows []lotterydomain.Record) {
	for i := range rows {
		rows[i].RewardCode = ""
		rows[i].ClientIP = ""
	}
}

// UserListGrants lists the authenticated user's chance grants.
func (h *Handler) UserListGrants(c *gin.Context) {
	userID, ok := ginutil.GetUserID(c)
	if !ok {
		return
	}
	page, pageSize := ginutil.ParsePagination(c)
	campaignID, _ := ginutil.ParseQueryUint(c.Query("campaign_id"), false)
	rows, total, err := h.service.ListUserGrants(userID, campaignID, page, pageSize)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.SuccessWithPage(c, rows, response.BuildPagination(page, pageSize, total))
}

// --- Admin endpoints ---

type prizePayload struct {
	ID                uint         `json:"id"`
	SlotIndex         int          `json:"slot_index"`
	Name              jsonmap.JSON `json:"name"`
	Subtitle          jsonmap.JSON `json:"subtitle"`
	IconURL           string       `json:"icon_url"`
	PrizeType         string       `json:"prize_type"`
	RewardAmount      float64      `json:"reward_amount"`
	CouponType        string       `json:"coupon_type"`
	CouponMinAmount   float64      `json:"coupon_min_amount"`
	CouponMaxDiscount float64      `json:"coupon_max_discount"`
	CouponValidDays   int          `json:"coupon_valid_days"`
	Weight            int          `json:"weight"`
	TotalStock        int          `json:"total_stock"`
	PerUserLimit      int          `json:"per_user_limit"`
	IsBroadcast       bool         `json:"is_broadcast"`
	IsHighlight       bool         `json:"is_highlight"`
}

type campaignPayload struct {
	Slug               string         `json:"slug"`
	Title              jsonmap.JSON   `json:"title"`
	Subtitle           jsonmap.JSON   `json:"subtitle"`
	Rules              jsonmap.JSON   `json:"rules"`
	BannerURL          string         `json:"banner_url"`
	Status             string         `json:"status"`
	StartsAt           string         `json:"starts_at"`
	EndsAt             string         `json:"ends_at"`
	MinOrderAmount     float64        `json:"min_order_amount"`
	ChancesPerOrder    int            `json:"chances_per_order"`
	OrderStepAmount    float64        `json:"order_step_amount"`
	MaxChancesPerOrder int            `json:"max_chances_per_order"`
	DailyDrawLimit     int            `json:"daily_draw_limit"`
	TotalDrawLimit     int            `json:"total_draw_limit"`
	ChanceExpireDays   int            `json:"chance_expire_days"`
	GuaranteeAfter     int            `json:"guarantee_after"`
	ShowEntry          *bool          `json:"show_entry"`
	SortOrder          int            `json:"sort_order"`
	Prizes             []prizePayload `json:"prizes"`
}

func toCampaignInput(p campaignPayload) (lotteryapp.CampaignInput, error) {
	startsAt, err := ginutil.ParseTimeNullable(p.StartsAt)
	if err != nil {
		return lotteryapp.CampaignInput{}, lotterycontract.ErrCampaignInvalid
	}
	endsAt, err := ginutil.ParseTimeNullable(p.EndsAt)
	if err != nil {
		return lotteryapp.CampaignInput{}, lotterycontract.ErrCampaignInvalid
	}
	prizes := make([]lotteryapp.PrizeInput, 0, len(p.Prizes))
	for _, item := range p.Prizes {
		prizes = append(prizes, lotteryapp.PrizeInput{
			ID:                item.ID,
			SlotIndex:         item.SlotIndex,
			Name:              item.Name,
			Subtitle:          item.Subtitle,
			IconURL:           item.IconURL,
			PrizeType:         item.PrizeType,
			RewardAmount:      decimal.NewFromFloat(item.RewardAmount).Round(2),
			CouponType:        item.CouponType,
			CouponMinAmount:   decimal.NewFromFloat(item.CouponMinAmount).Round(2),
			CouponMaxDiscount: decimal.NewFromFloat(item.CouponMaxDiscount).Round(2),
			CouponValidDays:   item.CouponValidDays,
			Weight:            item.Weight,
			TotalStock:        item.TotalStock,
			PerUserLimit:      item.PerUserLimit,
			IsBroadcast:       item.IsBroadcast,
			IsHighlight:       item.IsHighlight,
		})
	}
	return lotteryapp.CampaignInput{
		Slug:               p.Slug,
		Title:              p.Title,
		Subtitle:           p.Subtitle,
		Rules:              p.Rules,
		BannerURL:          p.BannerURL,
		Status:             p.Status,
		StartsAt:           startsAt,
		EndsAt:             endsAt,
		MinOrderAmount:     decimal.NewFromFloat(p.MinOrderAmount).Round(2),
		ChancesPerOrder:    p.ChancesPerOrder,
		OrderStepAmount:    decimal.NewFromFloat(p.OrderStepAmount).Round(2),
		MaxChancesPerOrder: p.MaxChancesPerOrder,
		DailyDrawLimit:     p.DailyDrawLimit,
		TotalDrawLimit:     p.TotalDrawLimit,
		ChanceExpireDays:   p.ChanceExpireDays,
		GuaranteeAfter:     p.GuaranteeAfter,
		ShowEntry:          p.ShowEntry,
		SortOrder:          p.SortOrder,
		Prizes:             prizes,
	}, nil
}

func (h *Handler) AdminListCampaigns(c *gin.Context) {
	page, pageSize := ginutil.ParsePagination(c)
	items, total, err := h.service.ListCampaignsAdmin(lotterycontract.CampaignListFilter{
		Status:   c.Query("status"),
		Keyword:  c.Query("keyword"),
		Page:     page,
		PageSize: pageSize,
	})
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.SuccessWithPage(c, items, response.BuildPagination(page, pageSize, total))
}

func (h *Handler) AdminGetCampaign(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	item, err := h.service.GetCampaignAdmin(id)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, item)
}

func (h *Handler) AdminCreateCampaign(c *gin.Context) {
	var req campaignPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	in, err := toCampaignInput(req)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	created, err := h.service.CreateCampaign(in)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, created)
}

func (h *Handler) AdminUpdateCampaign(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	var req campaignPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	in, err := toCampaignInput(req)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	updated, err := h.service.UpdateCampaign(id, in)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, updated)
}

func (h *Handler) AdminDeleteCampaign(c *gin.Context) {
	id, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	if err := h.service.DeleteCampaign(id); err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func (h *Handler) AdminImportPrizeCodes(c *gin.Context) {
	campaignID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	prizeID, err := ginutil.ParseParamUint(c, "prize_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	var req struct {
		Codes    []string `json:"codes"`
		RawLines string   `json:"raw_lines"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	codes := req.Codes
	if strings.TrimSpace(req.RawLines) != "" {
		for _, line := range strings.Split(strings.ReplaceAll(req.RawLines, "\r\n", "\n"), "\n") {
			if trimmed := strings.TrimSpace(line); trimmed != "" {
				codes = append(codes, trimmed)
			}
		}
	}
	imported, skipped, err := h.service.ImportPrizeCodes(campaignID, prizeID, codes)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, gin.H{"imported": imported, "skipped": skipped})
}

func (h *Handler) AdminListPrizeCodes(c *gin.Context) {
	campaignID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	prizeID, err := ginutil.ParseParamUint(c, "prize_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	page, pageSize := ginutil.ParsePagination(c)
	rows, total, err := h.service.ListPrizeCodes(campaignID, prizeID, c.Query("status"), page, pageSize)
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.SuccessWithPage(c, rows, response.BuildPagination(page, pageSize, total))
}

func (h *Handler) AdminDeletePrizeCode(c *gin.Context) {
	campaignID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	prizeID, err := ginutil.ParseParamUint(c, "prize_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	codeID, err := ginutil.ParseParamUint(c, "code_id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	if err := h.service.DeletePrizeCode(campaignID, prizeID, codeID); err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}

func (h *Handler) AdminGrantChances(c *gin.Context) {
	campaignID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	adminID, _ := ginutil.GetAdminID(c)
	var req struct {
		UserID    uint   `json:"user_id"`
		UserEmail string `json:"user_email"`
		Chances   int    `json:"chances"`
		Remark    string `json:"remark"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		ginutil.RespondBindError(c, err)
		return
	}
	grant, err := h.service.GrantChancesManual(lotteryapp.ManualGrantInput{
		CampaignID: campaignID,
		UserID:     req.UserID,
		UserEmail:  req.UserEmail,
		Chances:    req.Chances,
		Remark:     req.Remark,
		AdminID:    adminID,
	})
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.Success(c, grant)
}

func (h *Handler) AdminListRecords(c *gin.Context) {
	campaignID, err := ginutil.ParseParamUint(c, "id")
	if err != nil {
		ginutil.RespondError(c, response.CodeBadRequest, "error.bad_request", nil)
		return
	}
	page, pageSize := ginutil.ParsePagination(c)
	userID, _ := ginutil.ParseQueryUint(c.Query("user_id"), false)
	rows, total, err := h.service.ListRecordsAdmin(lotterycontract.RecordListFilter{
		CampaignID: campaignID,
		UserID:     userID,
		PrizeType:  c.Query("prize_type"),
		Keyword:    c.Query("keyword"),
		Page:       page,
		PageSize:   pageSize,
	})
	if err != nil {
		respondLotteryError(c, err)
		return
	}
	response.SuccessWithPage(c, rows, response.BuildPagination(page, pageSize, total))
}
