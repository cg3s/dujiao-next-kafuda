package ticketsources

import (
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	affiliate "github.com/dujiao-next/internal/modules/affiliate/infrastructure/gormstore"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	sms "github.com/dujiao-next/internal/modules/smsverify/infrastructure/gormstore"
	"github.com/dujiao-next/internal/modules/ticket/contract"
	wallet "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"gorm.io/gorm"
)

type Reader struct {
	DB     *gorm.DB
	Orders ordercontract.Store
}

// List runs only after authentication. A typed reference is never a
// credential. The same owner filter is used for picking, creating and viewing.
func (d Reader) List(q contract.SourceQuery) (contract.SourcePage, error) {
	empty := contract.SourcePage{Items: []contract.Source{}}
	if q.UserID == 0 || d.DB == nil {
		return empty, nil
	}
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize < 1 || q.PageSize > 50 {
		q.PageSize = 20
	}
	if q.ID != 0 || q.Reference != "" {
		q.Page, q.PageSize = 1, 1
	}
	switch q.Type {
	case "grant", "profile", "commission", "withdraw":
		if q.Reference != "" {
			id, err := strconv.ParseUint(q.Reference, 10, 63)
			if err != nil || id == 0 || number(uint(id)) != q.Reference || (q.ID != 0 && q.ID != uint(id)) {
				return empty, nil
			}
			q.ID = uint(id)
		}
	}
	switch q.Type {
	case "recharge":
		return d.recharges(q)
	case "sms_order":
		return d.smsOrders(q)
	case "draw":
		return d.draws(q)
	case "grant":
		return d.grants(q)
	case "lottery_order":
		return d.lotteryOrders(q)
	case "profile", "commission", "withdraw":
		return d.affiliateRecords(q)
	}
	return empty, nil
}

func number(v uint) string { return strconv.FormatUint(uint64(v), 10) }

func amount(v money.Amount, currency string) string {
	return strings.TrimSpace(v.String() + " " + currency)
}

func field(r *contract.Source, key, value string) {
	if value != "" {
		r.Fields = append(r.Fields, contract.SourceField{Key: key, Value: value})
	}
}
func timestamp(r *contract.Source, key string, at *time.Time) {
	if at != nil && !at.IsZero() {
		field(r, key, at.UTC().Format(time.RFC3339))
	}
}
func source(q contract.SourceQuery, id uint, ref, title, status string, created time.Time) contract.Source {
	if ref == "" {
		ref = number(id)
	}
	r := contract.Source{ID: id, Type: q.Type, Reference: ref, Title: title}
	field(&r, "status", status)
	timestamp(&r, "created_at", &created)
	return r
}

// A cashout channel can be free-form. Exclude anything other than known
// payment method names, even on older records containing personal details.
func publicChannel(raw string) string {
	ch := strings.ToLower(strings.TrimSpace(raw))
	switch ch {
	case constants.PaymentChannelTypeWechat, constants.PaymentChannelTypeWxpay, constants.PaymentChannelTypeAlipay,
		constants.PaymentChannelTypePaypal, constants.PaymentChannelTypeStripe, constants.PaymentChannelTypeQqpay,
		constants.PaymentChannelTypeUsdt, constants.PaymentChannelTypeUsdtTrc20, constants.PaymentChannelTypeUsdcTrc20,
		constants.PaymentChannelTypeTrx, constants.PaymentChannelTypeBalance,
		"微信", "微信支付", "支付寶", "支付宝", "银行卡", "銀行卡", "bank", "bank_card", "usdc":
		return ch
	}
	return ""
}

func (d Reader) recharges(q contract.SourceQuery) (contract.SourcePage, error) {
	store := wallet.New(d.DB)
	rows, total, err := store.SupportRecharges(q.UserID, q.ID, q.Reference, q.Page, q.PageSize)
	out := contract.SourcePage{Total: total, Items: []contract.Source{}}
	if err != nil || len(rows) == 0 {
		return out, err
	}
	refs := make([]string, 0, len(rows))
	ids := make([]uint, 0, len(rows))
	owners := map[string]uint{}
	for _, row := range rows {
		// Credits use reference only; refund transactions use recharge_order_id.
		ref := "recharge:" + number(row.ID) + ":success"
		refs = append(refs, ref)
		ids = append(ids, row.ID)
		owners[ref] = row.ID
	}
	txns, err := store.SupportTransactions(q.UserID, ids, refs)
	if err != nil {
		return out, err
	}
	credits := map[uint]money.Amount{}
	counts := map[uint]int{}
	for _, txn := range txns {
		id := owners[txn.Reference]
		if txn.RechargeOrderID != nil {
			if id != 0 && id != *txn.RechargeOrderID {
				continue
			}
			id = *txn.RechargeOrderID
		}
		if id == 0 {
			continue
		}
		counts[id]++
		if txn.Type == constants.WalletTxnTypeRecharge && txn.Direction == constants.WalletTxnDirectionIn {
			credits[id] = money.FromDecimal(credits[id].Decimal.Add(txn.Amount.Decimal))
		}
	}
	for _, row := range rows {
		r := source(q, row.ID, row.RechargeNo, "", row.Status, row.CreatedAt)
		field(&r, "amount", amount(row.Amount, row.Currency))
		field(&r, "payable_amount", amount(row.PayableAmount, row.Currency))
		field(&r, "fee_amount", amount(row.FeeAmount, row.Currency))
		field(&r, "refunded_amount", amount(row.RefundedAmount, row.Currency))
		field(&r, "credited_amount", amount(credits[row.ID], row.Currency))
		field(&r, "transaction_count", strconv.Itoa(counts[row.ID]))
		field(&r, "channel", publicChannel(row.ChannelType))
		timestamp(&r, "paid_at", row.PaidAt)
		out.Items = append(out.Items, r)
	}
	return out, nil
}

func maskedPhone(raw string) string {
	digits := strings.Map(func(c rune) rune {
		if c >= '0' && c <= '9' {
			return c
		}
		return -1
	}, raw)
	if len(digits) < 7 {
		return ""
	}
	return "****" + digits[len(digits)-4:]
}

func (d Reader) smsOrders(q contract.SourceQuery) (contract.SourcePage, error) {
	rows, total, err := sms.New(d.DB).SupportOrders(q.UserID, q.ID, q.Reference, q.Page, q.PageSize)
	out := contract.SourcePage{Total: total, Items: []contract.Source{}}
	if err != nil {
		return out, err
	}
	now := time.Now().UTC()
	for _, row := range rows {
		country := row.CountryName
		if country == "" {
			country = row.CountryCode
		}
		name := row.ServiceName
		if country != "" && name != "" {
			name += " · "
		}
		r := source(q, row.ID, row.OrderNo, name+country, row.Status, row.CreatedAt)
		field(&r, "country", country)
		field(&r, "service", row.ServiceName)
		field(&r, "phone_masked", maskedPhone(row.PhoneNumber))
		field(&r, "amount", amount(row.SaleAmount, row.Currency))
		timestamp(&r, "expires_at", &row.ExpiresAt)
		timestamp(&r, "received_at", row.ReceivedAt)
		timestamp(&r, "refunded_at", row.RefundedAt)
		end := now
		if row.Status == "cancelled" && !row.UpdatedAt.IsZero() {
			end = row.UpdatedAt
		}
		for _, limit := range []*time.Time{row.ReceivedAt, row.RefundedAt, &row.ExpiresAt} {
			if limit != nil && !limit.IsZero() && limit.Before(end) {
				end = *limit
			}
		}
		if !row.CreatedAt.IsZero() {
			field(&r, "wait_seconds", strconv.FormatInt(max(0, int64(end.Sub(row.CreatedAt)/time.Second)), 10))
		}
		out.Items = append(out.Items, r)
	}
	return out, nil
}

func (d Reader) affiliateRecords(q contract.SourceQuery) (contract.SourcePage, error) {
	out := contract.SourcePage{Items: []contract.Source{}}
	store := affiliate.New(d.DB)
	switch q.Type {
	case "profile":
		row, clicks, orders, err := store.SupportProfile(q.UserID, q.ID)
		if err != nil || row.ID == 0 {
			return out, err
		}
		out.Total = 1
		if q.Page > 1 {
			return out, nil
		}
		r := source(q, row.ID, "", "", row.Status, row.CreatedAt)
		field(&r, "click_count", strconv.FormatInt(clicks, 10))
		field(&r, "valid_order_count", strconv.FormatInt(orders, 10))
		out.Items = append(out.Items, r)
	case "commission":
		rows, total, err := store.SupportCommissions(q.UserID, q.ID, q.Page, q.PageSize, q.IncludeFinance)
		if err != nil {
			return out, err
		}
		out.Total = total
		for _, row := range rows {
			r := source(q, row.ID, "", "", row.Status, row.CreatedAt)
			field(&r, "amount", amount(row.CommissionAmount, row.Currency))
			timestamp(&r, "confirm_at", row.ConfirmAt)
			timestamp(&r, "available_at", row.AvailableAt)
			if q.IncludeFinance {
				field(&r, "base_amount", amount(row.BaseAmount, row.Currency))
				field(&r, "rate_percent", row.RatePercent.String()+"%")
			}
			out.Items = append(out.Items, r)
		}
	case "withdraw":
		rows, total, err := store.SupportWithdrawals(q.UserID, q.ID, q.Page, q.PageSize)
		if err != nil {
			return out, err
		}
		out.Total = total
		for _, row := range rows {
			r := source(q, row.ID, "", "", row.Status, row.CreatedAt)
			field(&r, "amount", row.Amount.String())
			field(&r, "channel", publicChannel(row.Channel))
			timestamp(&r, "processed_at", row.ProcessedAt)
			out.Items = append(out.Items, r)
		}
	}
	return out, nil
}
