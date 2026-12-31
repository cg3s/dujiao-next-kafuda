package application

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	affiliatecontract "github.com/dujiao-next/internal/modules/affiliate/contract"
	affiliatedomain "github.com/dujiao-next/internal/modules/affiliate/domain"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

// ApplyWithdraw 用户提交提现申请
func (s *Service) ApplyWithdraw(userID uint, input WithdrawApplyInput) (*affiliatedomain.WithdrawRequest, error) {
	if userID == 0 || s.repo == nil {
		return nil, ErrNotOpened
	}
	setting, err := s.settings.GetAffiliateSetting()
	if err != nil {
		return nil, err
	}
	if !setting.Enabled {
		return nil, ErrDisabled
	}

	amount := input.Amount.Round(2)
	if amount.LessThanOrEqual(decimal.Zero) {
		return nil, ErrWithdrawAmountInvalid
	}
	minAmount := decimal.NewFromFloat(setting.MinWithdrawAmount).Round(2)
	if amount.LessThan(minAmount) {
		return nil, ErrWithdrawAmountInvalid
	}
	channel := strings.TrimSpace(input.Channel)
	account := strings.TrimSpace(input.Account)
	if channel == "" || account == "" || strings.EqualFold(channel, walletTransferChannel) {
		return nil, ErrWithdrawChannelInvalid
	}
	if len(setting.WithdrawChannels) > 0 && !containsWithdrawChannel(setting.WithdrawChannels, channel) {
		return nil, ErrWithdrawChannelInvalid
	}
	if err := s.ConfirmDueCommissions(time.Now()); err != nil {
		return nil, err
	}

	var createdID uint
	err = s.repo.WithinTransaction(func(repoTx affiliatecontract.Store) error {
		profile, err := repoTx.GetProfileByUserIDForUpdate(userID)
		if err != nil {
			return err
		}
		if profile == nil {
			return ErrNotOpened
		}
		if strings.TrimSpace(profile.Status) != constants.AffiliateProfileStatusActive {
			return ErrNotOpened
		}

		now := time.Now()
		selectedIDs, err := reserveCommissions(repoTx, profile.ID, amount, now)
		if err != nil {
			return err
		}

		req := &affiliatedomain.WithdrawRequest{
			AffiliateProfileID: profile.ID,
			Amount:             money.FromDecimal(amount),
			Channel:            channel,
			Account:            account,
			Status:             constants.AffiliateWithdrawStatusPendingReview,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
		if err := repoTx.CreateWithdraw(req); err != nil {
			return err
		}
		if err := repoTx.BatchUpdateCommissions(selectedIDs, map[string]interface{}{
			"withdraw_request_id": req.ID,
			"updated_at":          now,
		}); err != nil {
			return err
		}
		createdID = req.ID
		return nil
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetWithdrawByID(createdID)
}

const walletTransferChannel = "wallet_transfer"

var transferRequestID = regexp.MustCompile(`^[a-zA-Z0-9_-]{16,64}$`)

// TransferToWallet 结算本人可用佣金。转入和提现使用相同的锁顺序和可用额度。
func (s *Service) TransferToWallet(userID uint, input WalletTransferInput) (*affiliatedomain.WithdrawRequest, error) {
	if userID == 0 || s.repo == nil || s.settings == nil || s.WalletService == nil {
		return nil, ErrNotOpened
	}
	if !transferRequestID.MatchString(input.RequestID) {
		return nil, ErrTransferRequestInvalid
	}
	if !input.Amount.IsPositive() || !input.Amount.Equal(input.Amount.Truncate(2)) {
		return nil, ErrWithdrawAmountInvalid
	}
	setting, err := s.settings.GetAffiliateSetting()
	if err != nil {
		return nil, err
	}
	currency, err := s.settings.GetSiteCurrency(constants.SiteCurrencyDefault)
	if err != nil {
		return nil, err
	}
	key := fmt.Sprintf("%d:%s", userID, input.RequestID)
	var receipt *affiliatedomain.WithdrawRequest
	err = s.repo.WithinTransaction(func(tx affiliatecontract.Store) error {
		profile, err := tx.GetProfileByUserIDForUpdate(userID)
		if err != nil {
			return err
		}
		if profile == nil || profile.Status != constants.AffiliateProfileStatusActive {
			return ErrNotOpened
		}
		// 重试返回原回执，后续配置变化不影响已成功的转入。
		previous, err := tx.GetWalletTransfer(key)
		if err != nil {
			return err
		}
		if previous != nil {
			if previous.AffiliateProfileID != profile.ID || !previous.Amount.Decimal.Equal(input.Amount) || !previous.BonusPercent.Decimal.Equal(input.BonusPercent) {
				return ErrTransferConflict
			}
			receipt = previous
			return nil
		}
		if !setting.Enabled || !setting.WalletTransferEnabled {
			return ErrDisabled
		}
		if input.Amount.LessThan(decimal.NewFromFloat(setting.MinWalletTransferAmount)) {
			return ErrWithdrawAmountInvalid
		}
		rate := decimal.NewFromFloat(setting.WalletTransferBonusPercent)
		if !rate.Equal(input.BonusPercent) {
			return ErrTransferRateChanged
		}
		now := time.Now()
		ids, err := reserveCommissions(tx, profile.ID, input.Amount, now)
		if err != nil {
			return err
		}
		// 不足一分的奖励舍去，避免拆成多笔放大舍入收益。
		bonus := input.Amount.Mul(rate).Shift(-2).Truncate(2)
		receipt = &affiliatedomain.WithdrawRequest{
			AffiliateProfileID: profile.ID,
			Amount:             money.FromDecimal(input.Amount),
			Channel:            walletTransferChannel,
			WalletTransferKey:  &key,
			BonusPercent:       money.FromDecimal(rate),
			BonusAmount:        money.FromDecimal(bonus),
			Status:             constants.AffiliateWithdrawStatusPaid,
			ProcessedAt:        &now,
			CreatedAt:          now, UpdatedAt: now,
		}
		if err := tx.CreateWithdraw(receipt); err != nil {
			return err
		}
		if err := tx.BatchUpdateCommissions(ids, map[string]interface{}{
			"withdraw_request_id": receipt.ID,
			"status":              constants.AffiliateCommissionStatusWithdrawn,
			"updated_at":          now,
		}); err != nil {
			return err
		}
		_, txn, err := s.WalletService.CreditInTransaction(tx.WalletTransaction(), walletcontract.CreditInput{
			UserID: userID, Amount: receipt.CreditedAmount(), Currency: currency,
			Type:      constants.WalletTxnTypeAffiliateTransfer,
			Reference: fmt.Sprintf("affiliate_transfer:%d", receipt.ID),
			Remark:    fmt.Sprintf("#%d", receipt.ID),
		})
		if err != nil {
			return err
		}
		if txn == nil || txn.UserID != userID || txn.Type != constants.WalletTxnTypeAffiliateTransfer || !txn.Amount.Decimal.Equal(receipt.CreditedAmount().Decimal) {
			return walletcontract.ErrTransactionCreateFailed
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return receipt, nil
}

// reserveCommissions 在同一事务中锁定并按需拆分未占用的佣金，由调用方绑定结算记录。
func reserveCommissions(repoTx affiliatecontract.Store, profileID uint, amount decimal.Decimal, now time.Time) ([]uint, error) {
	commissions, err := repoTx.ListAvailableCommissionsForUpdate(profileID)
	if err != nil {
		return nil, err
	}

	remaining := amount
	selectedIDs := make([]uint, 0)
	for _, commission := range commissions {
		if remaining.LessThanOrEqual(decimal.Zero) {
			break
		}
		rowAmount := commission.CommissionAmount.Decimal.Round(2)
		if rowAmount.LessThanOrEqual(decimal.Zero) {
			continue
		}
		if rowAmount.LessThanOrEqual(remaining) {
			selectedIDs = append(selectedIDs, commission.ID)
			remaining = remaining.Sub(rowAmount).Round(2)
			continue
		}

		// 剩余额度留在原行，让已在等待该行锁的退款操作仍可扣回。仅拆出本次结算部分。
		bound := commission
		bound.ID = 0
		bound.CommissionType = buildSplitCommissionType()
		bound.CommissionAmount = money.FromDecimal(remaining)
		bound.BaseAmount = money.FromDecimal(commission.BaseAmount.Decimal.Mul(remaining).DivRound(rowAmount, 2))
		bound.CreatedAt, bound.UpdatedAt = now, now
		commission.CommissionAmount = money.FromDecimal(rowAmount.Sub(remaining))
		commission.BaseAmount = money.FromDecimal(commission.BaseAmount.Decimal.Sub(bound.BaseAmount.Decimal))
		commission.UpdatedAt = now
		if err := repoTx.UpdateCommission(&commission); err != nil {
			return nil, err
		}
		if err := repoTx.CreateCommission(&bound); err != nil {
			return nil, err
		}

		selectedIDs = append(selectedIDs, bound.ID)
		remaining = decimal.Zero
		break
	}
	if remaining.GreaterThan(decimal.Zero) {
		return nil, ErrWithdrawInsufficient
	}
	return selectedIDs, nil
}

// ReviewWithdraw 管理端审核提现申请
func (s *Service) ReviewWithdraw(adminID, withdrawID uint, action, rejectReason string) (*affiliatedomain.WithdrawRequest, error) {
	if withdrawID == 0 || s.repo == nil {
		return nil, ErrNotFound
	}
	act := strings.ToLower(strings.TrimSpace(action))
	if act != constants.AffiliateWithdrawActionReject && act != constants.AffiliateWithdrawActionPay {
		return nil, ErrWithdrawStatusInvalid
	}
	rejectReason = strings.TrimSpace(rejectReason)

	err := s.repo.WithinTransaction(func(repoTx affiliatecontract.Store) error {
		req, err := repoTx.GetWithdrawByIDForUpdate(withdrawID)
		if err != nil {
			return err
		}
		if req == nil {
			return ErrNotFound
		}
		if req.Status != constants.AffiliateWithdrawStatusPendingReview {
			return ErrWithdrawStatusInvalid
		}

		commissions, err := repoTx.ListCommissionsByWithdrawIDForUpdate(withdrawID)
		if err != nil {
			return err
		}
		ids := make([]uint, 0, len(commissions))
		for _, commission := range commissions {
			ids = append(ids, commission.ID)
		}

		now := time.Now()
		req.ProcessedBy = &adminID
		req.ProcessedAt = &now
		req.UpdatedAt = now
		if act == constants.AffiliateWithdrawActionReject {
			req.Status = constants.AffiliateWithdrawStatusRejected
			req.RejectReason = rejectReason
			if err := repoTx.BatchUpdateCommissions(ids, map[string]interface{}{
				"withdraw_request_id": nil,
				"updated_at":          now,
			}); err != nil {
				return err
			}
		} else {
			req.Status = constants.AffiliateWithdrawStatusPaid
			req.RejectReason = ""
			if err := repoTx.BatchUpdateCommissions(ids, map[string]interface{}{
				"status":     constants.AffiliateCommissionStatusWithdrawn,
				"updated_at": now,
			}); err != nil {
				return err
			}
		}
		return repoTx.UpdateWithdraw(req)
	})
	if err != nil {
		return nil, err
	}
	return s.repo.GetWithdrawByID(withdrawID)
}

func containsWithdrawChannel(channels []string, channel string) bool {
	target := strings.ToLower(strings.TrimSpace(channel))
	if target == "" {
		return false
	}
	for _, item := range channels {
		if strings.ToLower(strings.TrimSpace(item)) == target {
			return true
		}
	}
	return false
}
