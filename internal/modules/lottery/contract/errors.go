package contract

import "errors"

var (
	ErrCampaignNotFound   = errors.New("lottery campaign not found")
	ErrCampaignInactive   = errors.New("lottery campaign inactive")
	ErrCampaignInvalid    = errors.New("lottery campaign invalid")
	ErrCampaignSlugExists = errors.New("lottery campaign slug exists")
	ErrNoChances          = errors.New("no lottery chances available")
	ErrDailyLimitReached  = errors.New("lottery daily draw limit reached")
	ErrTotalLimitReached  = errors.New("lottery total draw limit reached")
	ErrPrizeNotFound      = errors.New("lottery prize not found")
	ErrPrizeInvalid       = errors.New("lottery prize invalid")
	ErrCodeInvalid        = errors.New("lottery code invalid")
	ErrCodeClaimed        = errors.New("lottery code already claimed")
	ErrDrawFailed         = errors.New("lottery draw failed")
	ErrGrantInvalid       = errors.New("lottery grant invalid")
	ErrRecordNotFound     = errors.New("lottery record not found")
)
