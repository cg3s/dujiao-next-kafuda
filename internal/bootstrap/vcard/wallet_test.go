package vcardwiring

import (
	"errors"
	c "github.com/dujiao-next/internal/modules/vcard/contract"
	d "github.com/dujiao-next/internal/modules/vcard/domain"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
	walletstore "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

type bridge struct{ wallet *walletapp.Service }
type bound struct{ tx walletcontract.Transaction }

// This is already inside the vcard unit of work. Never start a second global
// wallet transaction or perform an out-of-transaction settings lookup here.
func (b bound) WithinTransaction(fn func(walletcontract.Transaction) error) error { return fn(b.tx) }
func WalletForTransaction(tx *gorm.DB) c.Wallet {
	return bridge{walletapp.NewService(walletapp.Options{Transactions: bound{walletstore.UseTransaction(tx)}})}
}
func (b bridge) Change(uid uint, fen int64, ref, kind string) error {
	amount := money.FromDecimal(decimal.NewFromInt(fen).Abs().Shift(-2))
	if fen > 0 {
		return b.wallet.CreditByReference(uid, amount, "CNY", "vcard_"+kind, ref, "VCARD "+ref)
	}
	err := b.wallet.DebitByReference(uid, amount, "CNY", "vcard_"+kind, ref, "VCARD "+ref)
	if errors.Is(err, walletcontract.ErrInsufficientBalance) {
		return d.ErrBalance
	}
	return err
}
