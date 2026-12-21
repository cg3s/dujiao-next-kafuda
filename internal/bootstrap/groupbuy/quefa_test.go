package groupbuy

import (
	"fmt"
	"testing"
	"time"

	"github.com/dujiao-next/internal/constants"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	cp "github.com/dujiao-next/internal/modules/groupbuy/contract"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	o "github.com/dujiao-next/internal/modules/order/domain"
	pay "github.com/dujiao-next/internal/modules/payment/domain"
	q "github.com/dujiao-next/internal/modules/quefa/domain"
	w "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// Use the same invitation and registration flow as the merchant tests, then
// switch the fixtures to platform collection before quoting the invited order.
func quefaInvitation(t *testing.T) (*Module, *gorm.DB, time.Time, cp.Pricing) {
	t.Helper()
	m, db, now := ready(t)
	intent := invite(t, m, db, now)
	var group d.Group
	var campaign d.Campaign
	require.NoError(t, db.First(&group).Error)
	require.NoError(t, db.First(&campaign).Error)
	group.Rules.Mode = d.Platform
	group.ExpiresAt = now.Add(4 * time.Minute)
	campaign.Rules = group.Rules
	require.NoError(t, db.Save(&group).Error)
	require.NoError(t, db.Save(&campaign).Error)
	require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("quefa", true).Error)
	require.NoError(t, db.Model(&product.Product{}).Where("id=7").Update("fulfillment_type", constants.FulfillmentTypeQuefaHosted).Error)
	require.NoError(t, db.Model(&pay.PaymentChannel{}).Where("id=9").Update("provider_type", constants.PaymentProviderQuefa).Error)
	require.NoError(t, db.Create(&w.Account{UserID: 2, Balance: yuan(10)}).Error)
	return m, db, now, cp.Pricing{
		Selection: cp.Selection{Intent: intent, ChannelID: 9, UseBalance: true},
		UserID:    2, ProductID: 7, SKUID: 8, Currency: "CNY", Mode: d.Platform,
		FulfillmentType: constants.FulfillmentTypeQuefaHosted,
		Total:           yuan(128), Goods: yuan(128), Cost: yuan(100), Floor: yuan(110),
	}
}

func TestQuefaQuoteFreezesAcceptedSplit(t *testing.T) {
	t.Run("group_average", func(t *testing.T) { checkQuefaSplit(t, false, "10.00", "118.00") })
	t.Run("existing_invitation", func(t *testing.T) { checkQuefaSplit(t, true, "5.00", "123.00") })
}

func TestQuefaWalletKeepsHigherTiersReachable(t *testing.T) {
	m, db, _, p := quefaInvitation(t)
	var g d.Group
	require.NoError(t, db.First(&g).Error)
	// Five orders earn ¥90 before rewards. After ¥46 in rewards and
	// ¥40 in minimum profit, no more than ¥4 can fund wallet payments.
	g.Size, g.Reserved = 5, 4600
	g.Rules.Tiers = []d.Tier{
		{Size: 2, Leader: "5", Member: "5"},
		{Size: 5, Leader: "26", Member: "5"},
	}
	require.NoError(t, db.Save(&g).Error)
	quote, err := m.Store.Preview(p)
	require.NoError(t, err)
	require.True(t, quote.Eligible)
	require.Equal(t, "4.00", quote.Team.Wallet.String())
	require.Equal(t, "124.00", quote.Team.Online.String())
}

func checkQuefaSplit(t *testing.T, legacy bool, wallet, online string) {
	m, db, now, p := quefaInvitation(t)
	if legacy {
		var g d.Group
		require.NoError(t, db.First(&g).Error)
		g.Rules.Fee = "0.00"
		require.NoError(t, db.Save(&g).Error)
	}
	quote, err := m.Store.Preview(p)
	require.NoError(t, err)
	require.True(t, quote.Eligible)
	require.Equal(t, "10.00", quote.Ordinary.Wallet.String())
	require.Equal(t, "118.00", quote.Ordinary.Online.String())
	require.Equal(t, wallet, quote.Team.Wallet.String())
	require.Equal(t, online, quote.Team.Online.String())
	require.Equal(t, "5.00", quote.Team.Reward.String())
	p.QuoteID, p.Confirmed, p.IdempotencyKey = quote.QuoteID, true, "quote"
	order(t, db, 13, 2, now)
	require.NoError(t, db.Model(&o.Order{}).Where("id=13").Updates(map[string]any{"paid_at": nil, "status": "pending_payment", "group_buy": true}).Error)
	require.NoError(t, db.Model(&o.OrderItem{}).Where("order_id=14").Update("fulfillment_type", constants.FulfillmentTypeQuefaHosted).Error)
	reserveQuote := func(in cp.Pricing) error {
		return db.Transaction(func(tx *gorm.DB) error { return m.Store.Reserve(tx, in, 13, 14) })
	}
	changed := p
	changed.Floor = money.FromDecimal(decimal.New(11001, -2))
	require.ErrorIs(t, reserveQuote(changed), cp.ErrRequote)
	require.NoError(t, db.Model(&pay.PaymentChannel{}).Where("id=9").Update("fixed_fee", "0.01").Error)
	require.ErrorIs(t, reserveQuote(p), cp.ErrRequote)
	require.NoError(t, db.Model(&pay.PaymentChannel{}).Where("id=9").Update("fixed_fee", "0").Error)
	require.NoError(t, reserveQuote(p))
	require.NoError(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, 13, 2, now) }))
	f, err := m.Store.Frozen(nil, 13)
	require.NoError(t, err)
	require.Equal(t, d.Platform, f.Mode)
	require.Equal(t, uint(2), f.PaymentID)
	require.Equal(t, wallet, f.Wallet.String())
	require.Equal(t, online, f.Online.String())
	require.Error(t, db.Transaction(func(tx *gorm.DB) error { return m.Store.Dispatch(tx, 13, 3, now) }))
}

func TestQuefaDelayedConfirmationAndEvidence(t *testing.T) {
	for _, tc := range []struct{ name, status string }{
		{"verified", "rewarded"}, {"pure_adjustment", "rewarded"}, {"missing_verification", "review"},
		{"missing_paid_at", "review"}, {"sale_short_cent", "review"}, {"margin_short_cent", "review"},
		{"profit_at_floor", "rewarded"}, {"profit_short_cent", "review"},
		{"payment_after_order_deadline", "review"}, {"refund_unverified", "review"}, {"refund_confirmed", "void"},
		{"competing_later_order", "rewarded"}, {"competing_same_second", "review"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, db, now := ready(t)
			reserve(t, m, db, now)
			var g d.Group
			require.NoError(t, db.First(&g).Error)
			g.Rules.Mode = d.Platform
			g.ExpiresAt = now.Add(4 * time.Minute)
			require.NoError(t, db.Save(&g).Error)
			require.NoError(t, db.Model(&d.Controls{}).Where("id=1").Update("quefa", true).Error)
			require.NoError(t, db.Model(&d.Member{}).Where("order_id=13").Updates(map[string]any{"wallet": 500, "online": 12300, "use_balance": true}).Error)
			require.NoError(t, db.Model(&o.OrderItem{}).Where("order_id IN ?", []uint{12, 14}).Update("fulfillment_type", constants.FulfillmentTypeQuefaHosted).Error)
			// Invite closes at +4m. Upstream payment at +7m is valid until +14m.
			// One delayed GET at +16m observes payment and delivery simultaneously.
			paid, expires, confirmed := now.Add(7*time.Minute), now.Add(14*time.Minute), now.Add(16*time.Minute)
			require.NoError(t, db.Model(&o.Order{}).Where("id=13").Updates(map[string]any{
				"group_buy": true, "wallet_paid_amount": 5, "online_paid_amount": 123, "paid_at": confirmed, "expires_at": expires,
			}).Error)
			require.NoError(t, db.Model(&pay.Payment{}).Where("order_id=13").Updates(map[string]any{
				"amount": 123, "provider_type": constants.PaymentProviderQuefa, "paid_at": confirmed,
			}).Error)
			for _, parent := range []uint{11, 13} {
				leader := parent == 11
				dispatch, actual, deadline, verified := now, paid, expires, confirmed
				sale, supply, margin := yuan(123), yuan(110), yuan(13)
				if leader {
					verified = now.Add(-time.Hour)
					actual = verified.Add(-time.Minute)
					dispatch = actual.Add(-time.Minute)
					deadline = dispatch.Add(14 * time.Minute)
					sale, margin = yuan(128), yuan(18)
				}
				completed := verified.Add(-time.Millisecond)
				id := fmt.Sprintf("qf_%d", parent)
				evidence := q.Order{
					OrderID: parent + 1, ParentOrderID: parent, GroupBuy: !leader, Stage: q.StageSucceeded, CompletedAt: &completed,
					MerchantOrderNo: fmt.Sprintf("TEST%d-1", parent), UpstreamOrderID: &id,
					ProductID: 7, SKUID: 8, ProductCode: "plus", CollectionMode: d.Platform, DeliveryMode: q.DeliveryModeAutoRecharge,
					SettlementCurrency: "CNY", CostFloorAmount: supply, SaleAmount: sale, UpstreamSupplyAmount: &supply, UpstreamMerchantMargin: &margin,
					FirstDispatchAt: &dispatch, CreateDispatched: true, PaymentVerifiedAt: &verified, UpstreamPaidAt: &actual, UpstreamExpiresAt: &deadline,
				}
				if !leader {
					switch tc.name {
					case "missing_verification":
						evidence.PaymentVerifiedAt = nil
					case "missing_paid_at":
						evidence.UpstreamPaidAt = nil
					case "payment_after_order_deadline":
						actual = deadline.Add(time.Second)
					case "sale_short_cent":
						evidence.SaleAmount = money.FromDecimal(decimal.New(12299, -2))
					case "margin_short_cent":
						margin = money.FromDecimal(decimal.New(1299, -2))
					case "profit_at_floor":
						supply, margin = yuan(115), yuan(8)
					case "profit_short_cent":
						// Verified sale still adds up, but the group's profit is ¥15.99.
						supply = money.FromDecimal(decimal.New(11501, -2))
						margin = money.FromDecimal(decimal.New(799, -2))
					case "refund_unverified":
						evidence.PaymentEvidenceIssue = "refund_verify"
					case "refund_confirmed":
						evidence.PaymentEvidenceIssue = "ordinary_refund"
					case "pure_adjustment":
						adjustment := yuan(10)
						evidence.UpstreamRefundType = "price_adjustment"
						evidence.UpstreamRefundAmount = &adjustment
					case "competing_later_order", "competing_same_second":
						at := paid.Add(time.Minute)
						if tc.name == "competing_same_second" {
							at = paid
						}
						require.NoError(t, db.Create(&o.Order{ID: 21, OrderNo: "other", UserID: 2, TotalAmount: yuan(1), Status: "paid", PaidAt: &at}).Error)
					}
				}
				require.NoError(t, db.Create(&evidence).Error)
			}
			require.NoError(t, m.Store.Tick(confirmed.Add(25*time.Hour)))
			require.NoError(t, db.First(&g).Error)
			require.Equal(t, tc.status, g.Status, g.Reason)
			if tc.name == "profit_short_cent" {
				require.Equal(t, "MARGIN_LOW", g.Reason)
			}
			var campaign d.Campaign
			require.NoError(t, db.First(&campaign).Error)
			var rewards []w.Transaction
			require.NoError(t, db.Where("type=?", "group_buy_reward").Order("user_id").Find(&rewards).Error)
			if tc.status == "rewarded" {
				require.Len(t, rewards, 2)
				for i, reward := range rewards {
					require.Equal(t, uint(i+1), reward.UserID)
					require.Equal(t, "5.00", reward.Amount.String())
				}
				require.Equal(t, int64(1000), campaign.Spent)
				require.Zero(t, campaign.Reserved)
			} else {
				require.Empty(t, rewards)
				require.Zero(t, campaign.Spent)
				if tc.status == "review" {
					require.Equal(t, int64(1000), campaign.Reserved)
				} else {
					require.Zero(t, campaign.Reserved)
				}
			}
		})
	}
}
