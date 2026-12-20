package refund

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	d "github.com/dujiao-next/internal/modules/order/domain"
	pay "github.com/dujiao-next/internal/modules/payment/contract"
	q "github.com/dujiao-next/internal/modules/quefa/contract"
	settings "github.com/dujiao-next/internal/modules/settings/contract"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

var ErrSelfRefund = errors.New("refund unavailable")

type SelfService struct {
	*Service
	Payments pay.Store
	Gateway  pay.RefundGateway
	Upstream q.RefundGateway
	Notify   func(orderID, recordID uint)
}

type BuyerInput struct {
	Method string `json:"method"`
	Reason string `json:"reason"`
	Note   string `json:"note"`
}
type BuyerView struct {
	Methods   []string     `json:"methods"`
	Amount    money.Amount `json:"amount"`
	Wallet    money.Amount `json:"wallet"`
	Online    money.Amount `json:"online"`
	Currency  string       `json:"currency"`
	Status    string       `json:"status,omitempty"`
	Number    string       `json:"number,omitempty"`
	Method    string       `json:"method,omitempty"`
	UpdatedAt *time.Time   `json:"updated_at,omitempty"`
	Review    bool         `json:"review"`
}

func buyerView(row *d.SelfRefund) BuyerView {
	return BuyerView{Number: row.Number, Status: row.Status, Amount: row.Amount, Wallet: row.Wallet, Online: row.Online, Currency: row.Currency, Method: row.Method, UpdatedAt: &row.UpdatedAt}
}

func (s *SelfService) Policy() (d.RefundPolicy, error) { return s.orderStore.RefundPolicy() }
func (s *SelfService) SavePolicy(p d.RefundPolicy) error {
	if p.Hours < 1 || p.Hours > 87600 || p.Daily < 1 || p.Daily > 1000 || p.Limit < 1 || p.Limit > 10000000 || len(p.Products) > 5000 || len(p.Channels) > 500 {
		return ErrSelfRefund
	}
	for id, mode := range p.Products {
		if id == 0 || mode != "off" && mode != "review" && mode != "allow" {
			return ErrSelfRefund
		}
	}
	return s.orderStore.SaveRefundPolicy(p)
}
func (s *SelfService) List(status string, page, size int) ([]d.SelfRefund, int64, error) {
	return s.orderStore.ListSelfRefunds(status, nil, page, size)
}

type claim struct {
	order, child                  *d.Order
	row                           *d.SelfRefund
	source                        pay.RefundPayment
	review, platform, procurement bool
}

func lockPair(tx pay.Transaction, id uint) (*claim, error) {
	o, err := tx.Orders().GetByIDForUpdateWithChildren(id)
	if err != nil {
		return nil, err
	}
	if o == nil || o.ParentID != nil || o.ResellerID != nil || len(o.Children) != 1 || o.PaidAt == nil || !o.TotalAmount.IsPositive() || !o.RefundedAmount.IsZero() || o.InvoiceStatus == constants.OrderInvoiceStatusIssued || (o.PurchaseUserID() == 0 && strings.TrimSpace(o.GuestEmail) == "") {
		return nil, ErrSelfRefund
	}
	child, err := tx.Orders().GetByIDForUpdateWithChildren(o.Children[0].ID)
	if err != nil {
		return nil, err
	}
	if child == nil || child.ParentID == nil || *child.ParentID != id || child.ResellerID != nil || child.UserID != o.UserID || child.PaidAt == nil || child.Status != o.Status || len(child.Items) != 1 || len(child.Children) != 0 || !child.RefundedAmount.IsZero() || child.InvoiceStatus == constants.OrderInvoiceStatusIssued {
		return nil, ErrSelfRefund
	}
	records, err := tx.Orders().ListRefundRecordsByOrderIDs([]uint{o.ID, child.ID})
	if err != nil {
		return nil, err
	}
	if len(records) > 0 {
		return nil, ErrSelfRefund
	}
	for _, id := range []uint{o.ID, child.ID} {
		if _, found, err := tx.Fulfillments().FindByOrderIDForUpdate(id); err != nil {
			return nil, err
		} else if found {
			return nil, ErrSelfRefund
		}
	}
	return &claim{order: o, child: child}, nil
}

// payment checks the actual captured payment, including a customer-paid
// surcharge. A second capture, exception or currency mismatch requires support.
func (c *claim) payment(tx pay.Transaction) error {
	o := c.order
	if o.WalletPaidAmount.IsNegative() || o.OnlinePaidAmount.IsNegative() || o.Currency == "" || !o.TotalAmount.Equal(o.WalletPaidAmount.Add(o.OnlinePaidAmount.Decimal)) || o.PurchaseUserID() == 0 && !o.WalletPaidAmount.IsZero() {
		return ErrSelfRefund
	}
	rows, err := tx.Payments().ListByOrderID(o.ID)
	if err != nil {
		return err
	}
	found := false
	for _, p := range rows {
		if p.ExceptionCode != "" {
			return ErrSelfRefund
		}
		if p.Status != constants.PaymentStatusSuccess {
			continue
		}
		if found || p.PaidAt == nil || p.FeeAmount.IsNegative() || p.SupersededAt != nil || p.Currency != o.Currency || !p.Amount.IsPositive() {
			return ErrSelfRefund
		}
		found = true
		expected := o.OnlinePaidAmount.Decimal
		if expected.IsZero() {
			if p.ProviderType != constants.PaymentProviderWallet {
				return ErrSelfRefund
			}
			expected = o.WalletPaidAmount.Decimal
		} else {
			if p.ProviderType == constants.PaymentProviderWallet || p.ChannelID == 0 {
				return ErrSelfRefund
			}
			if p.FeePolicy == constants.PaymentFeePolicyCustomerSurcharge || p.FeePolicy == constants.PaymentFeePolicyLegacyCustomerSurcharge {
				expected = expected.Add(p.FeeAmount.Decimal)
			}
		}
		if !p.Amount.Equal(expected) {
			return ErrSelfRefund
		}
		c.source = pay.RefundPayment{Provider: p.ProviderType, Channel: p.ChannelType, Trade: p.ProviderRef, OrderNo: p.GatewayOrderNo, Amount: p.Amount.Decimal.StringFixed(2), Currency: p.Currency}
		if c.row.ID == 0 {
			c.row.PaymentID = p.ID
			c.row.ChannelID = p.ChannelID
			c.row.Provider = p.ProviderType
			c.row.Trade = p.ProviderRef
			c.row.GatewayOrder = p.GatewayOrderNo
			if !o.OnlinePaidAmount.IsZero() {
				c.row.Online = p.Amount
			}
			c.row.Amount = money.FromDecimal(c.row.Wallet.Add(c.row.Online.Decimal))
		} else if c.row.PaymentID != p.ID || c.row.ChannelID != p.ChannelID || c.row.Provider != p.ProviderType || c.row.Trade != p.ProviderRef || c.row.GatewayOrder != p.GatewayOrderNo || c.row.Currency != p.Currency || !c.row.Wallet.Equal(o.WalletPaidAmount.Decimal) || !c.row.Online.IsZero() && !p.Amount.Equal(c.row.Online.Decimal) {
			return ErrSelfRefund
		}
	}
	if !found {
		return ErrSelfRefund
	}
	return nil
}

func (c *claim) fulfillment(tx pay.Transaction, hold bool) error {
	r := c.row
	switch c.child.Items[0].FulfillmentType {
	case constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeAvanfinity:
		return validateDirectRefund(tx, c.order, 0)
	case constants.FulfillmentTypeQuefaHosted:
		rec, err := tx.Quefa().GetOrderByOrderIDForUpdate(c.child.ID)
		if err != nil {
			return err
		}
		if rec == nil || rec.ParentOrderID != c.order.ID || rec.RefundHold || rec.Paused || rec.RecoveryAction == "refund" || rec.CompletedAt != nil || rec.SettlementCurrency != r.Currency || rec.ExceptionCode == "order_partially_refunded" || rec.RefundRef != "" || rec.ProcurementRefundRef != "" {
			return ErrSelfRefund
		}
		r.Collection = rec.CollectionMode
		c.platform = r.Collection == "platform_collect"
		c.procurement = r.Collection == "agent_collect"
		if !c.platform && !c.procurement || c.platform != (r.Provider == constants.PaymentProviderQuefa) {
			return ErrSelfRefund
		}
		if rec.UpstreamOrderID != nil {
			r.UpstreamID = *rec.UpstreamOrderID
		}
		r.MerchantOrder = rec.MerchantOrderNo
		if r.UpstreamID == "" {
			if c.platform || rec.CreateDispatched || rec.IdempotencyKey != "" || rec.Stage != "waiting_procurement" && rec.Stage != "procurement_blocked" {
				return ErrSelfRefund
			}
		} else {
			switch {
			case rec.Stage == "waiting_submit":
			case rec.Stage == "resubmit_required" && rec.RetryAllowed && rec.NextAction == "resubmit":
			case rec.Stage == "manual_review" && (rec.ExceptionCode == "upstream_failed" || rec.ExceptionCode == "redemption_failed"):
				c.review = true
			default:
				return ErrSelfRefund
			}
			if !rec.SaleAmount.IsPositive() || rec.SettlementCurrency != "CNY" || r.MerchantOrder == "" {
				return ErrSelfRefund
			}
			if c.platform && (r.UpstreamID != r.Trade || !rec.SaleAmount.Equal(r.Online.Decimal)) {
				return ErrSelfRefund
			}
			if c.procurement && !rec.SaleAmount.Equal(rec.CostFloorAmount.Decimal) {
				return ErrSelfRefund
			}
			r.UpstreamAmount = rec.SaleAmount
		}
		if hold {
			rec.RefundHold = true
			return tx.Quefa().SaveOrder(rec)
		}
	case constants.FulfillmentTypeManual:
		c.review = true
	case constants.FulfillmentTypeAuto:
		secrets, err := tx.CardSecrets().ListByOrderAndStatus(c.child.ID, "reserved")
		if err != nil {
			return err
		}
		if len(secrets) == 0 || len(secrets) != c.child.Items[0].Quantity {
			return ErrSelfRefund
		}
	default:
		return ErrSelfRefund
	}
	return nil
}

// Buyer is called only with a tenant-scoped, authenticated order. Both the
// preview and the write re-evaluate eligibility against locked live records.
func (s *SelfService) Buyer(ctx context.Context, authenticated *d.Order, input *BuyerInput) (BuyerView, error) {
	if authenticated == nil || authenticated.ID == 0 || authenticated.ParentID != nil || authenticated.ResellerID != nil {
		return BuyerView{}, ErrSelfRefund
	}
	existing, err := s.orderStore.SelfRefund(authenticated.ID, false)
	if err != nil {
		return BuyerView{}, err
	}
	if existing != nil {
		return buyerView(existing), nil
	}
	policy, err := s.Policy()
	if err != nil {
		return BuyerView{}, err
	}
	if !policy.Enabled {
		return BuyerView{}, ErrSelfRefund
	}
	if input != nil {
		input.Note = strings.TrimSpace(input.Note)
		if !slices.Contains([]string{"wrong_product", "region", "credentials", "delay", "failed", "duplicate", "changed", "other"}, input.Reason) || input.Reason == "other" && input.Note == "" || utf8.RuneCountInString(input.Note) > 300 || strings.ContainsRune(input.Note, 0) {
			return BuyerView{}, ErrSelfRefund
		}
	}
	cfg, err := s.loadRefundConfig()
	if err != nil {
		return BuyerView{}, err
	}
	var result BuyerView
	err = s.Payments.WithinTransaction(func(tx pay.Transaction) error {
		orders := tx.Orders()
		c, err := lockPair(tx, authenticated.ID)
		if err != nil {
			return err
		}
		o := c.order
		// 认领后按当前账号鉴权，退款方式和每日限额仍按原购买身份计算。
		guest := o.PurchaseUserID() == 0
		if guest && !policy.Guest || !guest && !policy.Member {
			return ErrSelfRefund
		}
		now := time.Now().UTC()
		if o.UserID != authenticated.UserID || o.OrderNo != authenticated.OrderNo || guest && !strings.EqualFold(o.GuestEmail, authenticated.GuestEmail) || o.Status != constants.OrderStatusPaid && o.Status != constants.OrderStatusFulfilling || settings.IsOrderRefundWindowExpired(o.CreatedAt, o.PaidAt, cfg.MaxRefundDays, now) {
			return ErrSelfRefund
		}
		productMode := policy.Products[c.child.Items[0].ProductID]
		if productMode == "off" {
			return ErrSelfRefund
		}
		owner := fmt.Sprintf("member:%d", o.UserID)
		if guest {
			owner = "guest:" + strings.ToLower(strings.TrimSpace(o.GuestEmail))
		}
		owner = fmt.Sprintf("%x", sha256.Sum256([]byte(owner)))
		r := &d.SelfRefund{OrderID: o.ID, ChildID: c.child.ID, OrderNo: o.OrderNo, PreviousStatus: o.Status, Owner: owner, Currency: o.Currency, Wallet: o.WalletPaidAmount, CreatedAt: now}
		c.row = r
		if err = c.payment(tx); err != nil {
			return err
		}
		if err = c.fulfillment(tx, input != nil); err != nil {
			return err
		}
		if r.UpstreamID != "" && s.Upstream == nil {
			return ErrSelfRefund
		}
		if r.Provider == constants.PaymentProviderQuefa && !c.platform {
			return ErrSelfRefund
		}
		if input != nil {
			if err = orders.LockRiskKeys([]string{"selfrefund:" + owner}); err != nil {
				return err
			}
		}
		count, err := orders.CountSelfRefunds(owner, now.Add(-24*time.Hour))
		if err != nil {
			return err
		}
		c.review = c.review || productMode == "review" || count >= int64(policy.Daily) || now.After(o.PaidAt.Add(time.Duration(policy.Hours)*time.Hour)) || r.Amount.GreaterThan(decimal.NewFromInt(int64(policy.Limit)))
		result = buyerView(r)
		result.Review = c.review
		if !guest && policy.Wallet && !c.platform {
			result.Methods = append(result.Methods, d.RefundBalance)
		}
		if policy.Original && r.Online.IsPositive() {
			result.Methods = append(result.Methods, d.RefundOriginal)
		}
		if len(result.Methods) == 0 {
			return ErrSelfRefund
		}
		if input == nil {
			return nil
		}
		if !slices.Contains(result.Methods, input.Method) {
			return ErrSelfRefund
		}
		nonce := make([]byte, 16)
		if _, err = rand.Read(nonce); err != nil {
			return err
		}
		r.Number = "RF" + hex.EncodeToString(nonce)
		r.Method, r.Reason, r.Note = input.Method, input.Reason, input.Note
		r.Status = d.RefundReady
		if c.review {
			r.Status = d.RefundReview
		} else {
			r.NextCheck = &now
		}
		if err = orders.SaveSelfRefund(r); err != nil {
			return err
		}
		for _, id := range []uint{o.ID, c.child.ID} {
			if err = orders.UpdateStatus(id, constants.OrderStatusRefundPending, map[string]any{"updated_at": now}); err != nil {
				return err
			}
		}
		result = buyerView(r)
		return nil
	})
	if err != nil {
		if prior, e := s.orderStore.SelfRefund(authenticated.ID, false); e == nil && prior != nil {
			return buyerView(prior), nil
		}
		return BuyerView{}, err
	}
	if input != nil && result.Status == d.RefundReady {
		_ = s.Process(ctx, authenticated.ID, false)
		if latest, e := s.orderStore.SelfRefund(authenticated.ID, false); e == nil && latest != nil {
			result = buyerView(latest)
		}
	}
	return result, nil
}
