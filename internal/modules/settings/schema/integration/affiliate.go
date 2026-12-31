package settingsintegration

import (
	"errors"
	"fmt"
	"math"
	"strings"

	settingsvalue "github.com/dujiao-next/internal/modules/settings/schema/value"
	"github.com/dujiao-next/internal/shared/jsonmap"
)

const (
	affiliateCommissionRateMin       = 0
	affiliateCommissionRateMax       = 100
	affiliateConfirmDaysMin          = 0
	affiliateConfirmDaysMax          = 3650
	affiliateMinWithdrawAmountMin    = 0
	affiliateMinWalletTransferAmount = 0.01
	affiliateMaxWalletBonusPercent   = 100
	affiliateWithdrawChannelsMaxSize = 20
	affiliateWithdrawChannelMaxRune  = 50
)

var ErrAffiliateConfigInvalid = errors.New("affiliate config invalid")

// AffiliateSetting 是推广返利设置的 typed representation。
type AffiliateSetting struct {
	Enabled                    bool     `json:"enabled"`
	CommissionRate             float64  `json:"commission_rate"`
	ConfirmDays                int      `json:"confirm_days"`
	MinWithdrawAmount          float64  `json:"min_withdraw_amount"`
	WithdrawChannels           []string `json:"withdraw_channels"`
	WalletTransferEnabled      bool     `json:"wallet_transfer_enabled"`
	MinWalletTransferAmount    float64  `json:"min_wallet_transfer_amount"`
	WalletTransferBonusPercent float64  `json:"wallet_transfer_bonus_percent"`
}

// DefaultAffiliateSetting 返回稳定的推广返利默认设置。
func DefaultAffiliateSetting() AffiliateSetting {
	return NormalizeAffiliateSetting(AffiliateSetting{
		WithdrawChannels:        []string{},
		WalletTransferEnabled:   true,
		MinWalletTransferAmount: affiliateMinWalletTransferAmount,
	})
}

// NormalizeAffiliateSetting 归一化数值范围和提现渠道。
func NormalizeAffiliateSetting(setting AffiliateSetting) AffiliateSetting {
	setting.CommissionRate = roundAffiliateDecimal(setting.CommissionRate)
	if setting.CommissionRate < affiliateCommissionRateMin {
		setting.CommissionRate = affiliateCommissionRateMin
	}
	if setting.CommissionRate > affiliateCommissionRateMax {
		setting.CommissionRate = affiliateCommissionRateMax
	}
	if setting.ConfirmDays < affiliateConfirmDaysMin {
		setting.ConfirmDays = affiliateConfirmDaysMin
	}
	if setting.ConfirmDays > affiliateConfirmDaysMax {
		setting.ConfirmDays = affiliateConfirmDaysMax
	}
	setting.MinWithdrawAmount = roundAffiliateDecimal(setting.MinWithdrawAmount)
	if setting.MinWithdrawAmount < affiliateMinWithdrawAmountMin {
		setting.MinWithdrawAmount = affiliateMinWithdrawAmountMin
	}
	setting.WithdrawChannels = normalizeAffiliateWithdrawChannels(setting.WithdrawChannels)
	if !validWalletTransferAmount(setting.MinWalletTransferAmount) {
		setting.MinWalletTransferAmount = affiliateMinWalletTransferAmount
	}
	// 持久化配置损坏时不发放额外奖励。
	if !validWalletBonusPercent(setting.WalletTransferBonusPercent) {
		setting.WalletTransferBonusPercent = 0
	}
	return setting
}

func validWalletTransferAmount(amount float64) bool {
	return amount >= affiliateMinWalletTransferAmount && !math.IsInf(amount, 0) && roundAffiliateDecimal(amount) == amount
}

func validWalletBonusPercent(percent float64) bool {
	return percent >= 0 && percent <= affiliateMaxWalletBonusPercent && roundAffiliateDecimal(percent) == percent
}

// ValidateAffiliateSetting 保留已有字段归一化后校验的行为，转入配置按原始值校验。
func ValidateAffiliateSetting(setting AffiliateSetting) error {
	normalized := NormalizeAffiliateSetting(setting)
	if normalized.CommissionRate < affiliateCommissionRateMin || normalized.CommissionRate > affiliateCommissionRateMax {
		return fmt.Errorf("%w: 返利比例必须在 0-100 之间", ErrAffiliateConfigInvalid)
	}
	if normalized.ConfirmDays < affiliateConfirmDaysMin || normalized.ConfirmDays > affiliateConfirmDaysMax {
		return fmt.Errorf("%w: 佣金确认天数必须在 0-3650 之间", ErrAffiliateConfigInvalid)
	}
	if normalized.MinWithdrawAmount < affiliateMinWithdrawAmountMin {
		return fmt.Errorf("%w: 最低提现金额不能小于 0", ErrAffiliateConfigInvalid)
	}
	if !validWalletTransferAmount(setting.MinWalletTransferAmount) {
		return fmt.Errorf("%w: 最低转入金额不能小于 0.01 且最多保留两位小数", ErrAffiliateConfigInvalid)
	}
	if !validWalletBonusPercent(setting.WalletTransferBonusPercent) {
		return fmt.Errorf("%w: 转入奖励比例必须在 0-100 之间且最多保留两位小数", ErrAffiliateConfigInvalid)
	}
	return nil
}

// DecodeAffiliateSetting 从持久化 JSON 解码，并对缺失字段使用 fallback。
func DecodeAffiliateSetting(raw jsonmap.JSON, fallback AffiliateSetting) AffiliateSetting {
	result := fallback
	if value, exists := raw["enabled"]; exists {
		result.Enabled = settingsvalue.ParseBool(value)
	}
	if value, exists := raw["commission_rate"]; exists {
		if parsed, err := settingsvalue.ParseFloat(value); err == nil {
			result.CommissionRate = parsed
		}
	}
	if value, exists := raw["confirm_days"]; exists {
		if parsed, err := settingsvalue.ParseInt(value); err == nil {
			result.ConfirmDays = parsed
		}
	}
	if value, exists := raw["min_withdraw_amount"]; exists {
		if parsed, err := settingsvalue.ParseFloat(value); err == nil {
			result.MinWithdrawAmount = parsed
		}
	}
	if value, exists := raw["withdraw_channels"]; exists {
		result.WithdrawChannels = settingsvalue.NormalizeStringList(value)
	}
	if value, exists := raw["wallet_transfer_enabled"]; exists {
		result.WalletTransferEnabled = settingsvalue.ParseBool(value)
	}
	if value, exists := raw["min_wallet_transfer_amount"]; exists {
		if parsed, err := settingsvalue.ParseFloat(value); err == nil {
			result.MinWalletTransferAmount = parsed
		}
	}
	if value, exists := raw["wallet_transfer_bonus_percent"]; exists {
		if parsed, err := settingsvalue.ParseFloat(value); err == nil {
			result.WalletTransferBonusPercent = parsed
		}
	}
	return NormalizeAffiliateSetting(result)
}

// EncodeAffiliateSetting 把 typed setting 编码为稳定的持久化 JSON。
func EncodeAffiliateSetting(setting AffiliateSetting) jsonmap.JSON {
	normalized := NormalizeAffiliateSetting(setting)
	return jsonmap.JSON{
		"enabled":                       normalized.Enabled,
		"commission_rate":               normalized.CommissionRate,
		"confirm_days":                  normalized.ConfirmDays,
		"min_withdraw_amount":           normalized.MinWithdrawAmount,
		"withdraw_channels":             settingsvalue.CloneStringSlice(normalized.WithdrawChannels),
		"wallet_transfer_enabled":       normalized.WalletTransferEnabled,
		"min_wallet_transfer_amount":    normalized.MinWalletTransferAmount,
		"wallet_transfer_bonus_percent": normalized.WalletTransferBonusPercent,
	}
}

// NormalizeAffiliateSettingJSON 是 Registry 使用的原始 JSON 写入策略。
func NormalizeAffiliateSettingJSON(raw jsonmap.JSON) jsonmap.JSON {
	return EncodeAffiliateSetting(DecodeAffiliateSetting(raw, DefaultAffiliateSetting()))
}

func roundAffiliateDecimal(value float64) float64 {
	return math.Round(value*100) / 100
}

func normalizeAffiliateWithdrawChannels(channels []string) []string {
	if len(channels) == 0 {
		return []string{}
	}
	result := make([]string, 0, len(channels))
	seen := make(map[string]struct{}, len(channels))
	for _, raw := range channels {
		value := settingsvalue.NormalizeTextWithRuneLimit(raw, affiliateWithdrawChannelMaxRune)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, value)
		if len(result) >= affiliateWithdrawChannelsMaxSize {
			break
		}
	}
	return result
}
