package application

import d "github.com/dujiao-next/internal/modules/orbitcard/domain"

// Fee accounting uses only the original simulated supplier quote. Editing
// the store's pricing allowance cannot change the merchant's actual debit.
// All fixtures here use two decimals. Live money has no path to this ledger.
func reserveServiceFee(b *d.CardBook, o *d.SimOrder) error {
	balance, a := simCents(b.FeeBalanceUSDT)
	held, h := simCents(b.FeeReservedUSDT)
	fee, f := simCents(o.SKU.ServiceFeeUSDT)
	if !a || !h || !f || held+fee > balance || o.FeeStatus != d.FeeNone {
		return d.ErrBlocked
	}
	if fee > 0 {
		b.FeeReservedUSDT = simAmount(held + fee)
		o.FeeStatus = d.FeeFrozen
	}
	return nil
}

func applyServiceFee(b *d.CardBook, o *d.SimOrder, result d.Subscription) error {
	// Inconclusive snapshots cannot release a hold. The original order is
	// retained until an authoritative result arrives.
	if result.Outcome == d.Unknown || result.QuerySource != "upstream" {
		return nil
	}
	if o.FeeStatus == d.FeeNone && result.FeeStatus == d.FeeNone {
		return nil
	}
	if o.FeeStatus != d.FeeFrozen && o.FeeStatus != d.FeeChargePending {
		return d.ErrConflict
	}
	switch result.FeeStatus {
	case d.FeeSettled, d.FeeReleased:
		balance, a := simCents(b.FeeBalanceUSDT)
		held, h := simCents(b.FeeReservedUSDT)
		fee, f := simCents(o.SKU.ServiceFeeUSDT)
		if !a || !h || !f || held > balance || fee > held {
			return d.ErrConflict
		}
		b.FeeReservedUSDT = simAmount(held - fee)
		if result.FeeStatus == d.FeeSettled {
			b.FeeBalanceUSDT = simAmount(balance - fee)
		}
	case d.FeeFrozen, d.FeeChargePending:
	default:
		return d.ErrEvidenceMismatch
	}
	o.FeeStatus = result.FeeStatus
	return nil
}
