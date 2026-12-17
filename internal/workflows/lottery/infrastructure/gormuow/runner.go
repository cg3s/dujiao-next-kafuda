package gormuow

import (
	"github.com/dujiao-next/internal/constants"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	lotterycontract "github.com/dujiao-next/internal/modules/lottery/contract"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	lotterygormstore "github.com/dujiao-next/internal/modules/lottery/infrastructure/gormstore"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
	walletgormstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"gorm.io/gorm"
)

// Runner binds lottery persistence, wallet credits, and personal coupon creation to one GORM transaction.
type Runner struct {
	lottery *lotterygormstore.Store
	wallet  *walletapp.Service
	coupons *coupongormstore.Store
}

func New(lottery *lotterygormstore.Store, wallet *walletapp.Service, coupons *coupongormstore.Store) *Runner {
	return &Runner{
		lottery: lottery,
		wallet:  wallet,
		coupons: coupons,
	}
}

func (r *Runner) WithinDrawTransaction(fn func(tx lotterycontract.DrawTransaction) error) error {
	if r == nil || r.lottery == nil {
		return lotterycontract.ErrDrawFailed
	}
	return r.lottery.Transaction(func(tx *gorm.DB) error {
		return fn(&drawTx{
			Store:   r.lottery.WithTx(tx),
			db:      tx,
			wallet:  r.wallet,
			coupons: r.coupons,
		})
	})
}

type drawTx struct {
	*lotterygormstore.Store
	db      *gorm.DB
	wallet  *walletapp.Service
	coupons *coupongormstore.Store
}

func (t *drawTx) CreditWallet(input lotterycontract.WalletRewardInput) (uint, error) {
	if t.wallet == nil {
		return 0, lotterycontract.ErrDrawFailed
	}
	_, txn, err := t.wallet.CreditInTransaction(walletgormstore.UseTransaction(t.db), walletcontract.CreditInput{
		UserID:    input.UserID,
		Amount:    input.Amount,
		Currency:  input.Currency,
		Type:      constants.WalletTxnTypeLotteryReward,
		Reference: input.Reference,
		Remark:    input.Remark,
	})
	if err != nil {
		return 0, err
	}
	if txn == nil {
		return 0, nil
	}
	return txn.ID, nil
}

func (t *drawTx) CreatePersonalCoupon(input lotterycontract.CouponRewardInput) (uint, error) {
	if t.coupons == nil {
		return 0, lotterycontract.ErrDrawFailed
	}
	startsAt := input.StartsAt
	coupon := &coupondomain.Coupon{
		Code:         input.Code,
		Type:         input.CouponType,
		Value:        input.Value,
		MinAmount:    input.MinAmount,
		MaxDiscount:  input.MaxDiscount,
		UsageLimit:   1,
		PerUserLimit: 1,
		ScopeType:    constants.ScopeTypeAll,
		OwnerUserID:  input.UserID,
		SourceType:   constants.CouponSourceLotteryReward,
		StartsAt:     &startsAt,
		EndsAt:       input.EndsAt,
		IsActive:     true,
		CreatedAt:    startsAt,
		UpdatedAt:    startsAt,
	}
	if err := t.coupons.WithTx(t.db).Create(coupon); err != nil {
		return 0, err
	}
	return coupon.ID, nil
}

var _ lotterycontract.DrawTransactionRunner = (*Runner)(nil)
var _ lotterycontract.DrawTransaction = (*drawTx)(nil)

// Ensure unused import lint never triggers.
var _ lotterydomain.Campaign
