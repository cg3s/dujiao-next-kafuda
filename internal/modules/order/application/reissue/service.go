package reissue

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	product "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	app "github.com/dujiao-next/internal/modules/order/application"
	"github.com/dujiao-next/internal/modules/order/contract"
	"github.com/dujiao-next/internal/modules/order/domain"
	pay "github.com/dujiao-next/internal/modules/payment/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/shared/serial"
	"github.com/shopspring/decimal"
)

var (
	ErrReissueUnavailable = errors.New("invoice reissue unavailable")
	ErrReissueChanged     = errors.New("invoice reissue quote changed")
	ErrReissuePayment     = errors.New("invoice reissue payment unavailable")
)

type Service struct {
	store    contract.Store
	products product.Repository
	orders   *app.OrderService
	gateway  pay.InvoiceReissueGateway
}

func New(orders *app.OrderService, store contract.Store, products product.Repository, gateway pay.InvoiceReissueGateway) *Service {
	return &Service{orders: orders, store: store, products: products, gateway: gateway}
}

type InvoiceBuyer struct {
	OrderNo         string
	UserID          uint
	Email, Password string
	IP, Scheme      string
}

type ReissueSubmission struct {
	Info            jsonmap.JSON `json:"invoice_info"`
	ExpectedFee     string       `json:"expected_fee_amount"`
	ExpectedPayable string       `json:"expected_payable_amount"`
	ChannelID       uint         `json:"channel_id"`
}

type ReissueView struct {
	Available          bool                        `json:"available"`
	Status             string                      `json:"status"`
	OrderNo            string                      `json:"order_no"`
	RequestNo          string                      `json:"request_no,omitempty"`
	Currency           string                      `json:"currency"`
	InvoiceType        string                      `json:"invoice_type"`
	NetAmount          money.Amount                `json:"net_amount"`
	FeeRatePercent     money.Amount                `json:"fee_rate_percent"`
	PremiumRatePercent money.Amount                `json:"premium_rate_percent"`
	PremiumAmount      money.Amount                `json:"premium_amount"`
	TaxAmount          money.Amount                `json:"tax_amount"`
	FeeAmount          money.Amount                `json:"fee_amount"`
	Channels           []pay.InvoiceReissueChannel `json:"channels"`
	Payment            *pay.InvoiceReissuePayment  `json:"payment,omitempty"`
}

func (s *Service) authorize(b InvoiceBuyer) (*domain.Order, error) {
	var o *domain.Order
	var err error
	if b.UserID != 0 {
		o, err = s.store.GetByOrderNoAndUserScoped(b.OrderNo, b.UserID, contract.TenantScope{})
	} else if b.Email != "" && b.Password != "" {
		o, err = s.store.GetByOrderNoAndGuestScoped(b.OrderNo, strings.ToLower(strings.TrimSpace(b.Email)), b.Password, contract.TenantScope{})
	}
	if err != nil {
		return nil, app.ErrOrderFetchFailed
	}
	if o == nil || o.ParentID != nil || o.DeletedAt != nil || o.ResellerID != nil || o.UserID != b.UserID {
		return nil, app.ErrOrderNotFound
	}
	return o, nil
}

func reissuePaidStatus(status string) bool {
	switch status {
	case constants.OrderStatusPaid, constants.OrderStatusFulfilling, constants.OrderStatusPartiallyDelivered, constants.OrderStatusDelivered, constants.OrderStatusCompleted:
		return true
	}
	return false
}

func reissueEligible(o *domain.Order) bool {
	if o == nil || o.DeletedAt != nil || o.ResellerID != nil || o.ParentID != nil || o.PaidAt == nil ||
		o.InvoiceRequested || o.InvoiceStatus != "" || o.InvoiceReissueNo != "" || !o.InvoiceFeeAmount.Decimal.IsZero() ||
		!o.TotalAmount.Decimal.IsPositive() || !o.RefundedAmount.Decimal.IsZero() || !reissuePaidStatus(o.Status) {
		return false
	}
	for _, child := range o.Children {
		if !reissuePaidStatus(child.Status) || !child.RefundedAmount.Decimal.IsZero() {
			return false
		}
	}
	return true
}

// An empty intersection forbids payment. Only a nil slice means unrestricted.
func reissueChannels(repo product.Repository, o *domain.Order, lock bool) ([]uint, error) {
	if o.InvoiceReissueEnabled && strings.TrimSpace(o.InvoiceReissuePaymentChannelIDs) != "" {
		channels := o.InvoiceReissueChannels()
		if len(channels) == 0 {
			return nil, ErrReissueUnavailable
		}
		return channels, nil
	}
	var ids []uint
	add := func(items []domain.OrderItem) {
		for _, item := range items {
			if !slices.Contains(ids, item.ProductID) {
				ids = append(ids, item.ProductID)
			}
		}
	}
	add(o.Items)
	for i := range o.Children {
		add(o.Children[i].Items)
	}
	if len(ids) == 0 || slices.Contains(ids, uint(0)) {
		return nil, ErrReissueUnavailable
	}
	if lock {
		if err := repo.LockByIDs(ids); err != nil {
			return nil, err
		}
	}
	products, err := repo.ListByIDs(ids)
	if err != nil {
		return nil, err
	}
	if len(products) != len(ids) {
		return nil, ErrReissueUnavailable
	}
	var common []uint
	for i := range products {
		p := &products[i]
		var channels []uint
		if o.InvoiceReissueEnabled {
			// 订单级补开沿用商品支付方式时，绕过商品的开票/补开开关。
			channels = productdomain.DecodePaymentChannelIDs(p.PaymentChannelIDs)
		} else {
			if !p.AllowsInvoiceReissue() {
				return nil, ErrReissueUnavailable
			}
			channels = p.InvoiceReissueChannels()
			if len(channels) == 0 && p.InvoiceReissuePaymentChannelIDs != "" {
				return nil, ErrReissueUnavailable
			}
		}
		if len(channels) == 0 {
			continue
		}
		if common == nil {
			common = channels
			continue
		}
		common = slices.DeleteFunc(common, func(id uint) bool { return !slices.Contains(channels, id) })
	}
	return common, nil
}

func (s *Service) quote(o *domain.Order, b InvoiceBuyer, info jsonmap.JSON, strict bool) (ReissueView, pay.InvoiceReissueInput, jsonmap.JSON, error) {
	v := ReissueView{Status: "unavailable", OrderNo: o.OrderNo, Currency: o.Currency, NetAmount: o.TotalAmount, Channels: []pay.InvoiceReissueChannel{}}
	in := pay.InvoiceReissueInput{OrderNo: o.OrderNo, UserID: o.UserID, Currency: o.Currency, ClientIP: b.IP, RequestScheme: b.Scheme}
	if o.UserID == 0 {
		in.GuestEmail = o.GuestEmail
	}
	if !reissueEligible(o) {
		return v, in, nil, ErrReissueUnavailable
	}
	allowed, err := reissueChannels(s.products, o, false)
	if err != nil {
		return v, in, nil, err
	}
	terms, err := s.orders.ResolveInvoiceTerms(info, o.TotalAmount.Decimal, strict)
	if err != nil {
		return v, in, nil, err
	}
	v.InvoiceType, _ = terms.InfoJSON["invoice_type"].(string)
	v.FeeRatePercent = money.FromDecimal(terms.RatePercent)
	v.PremiumRatePercent = money.FromDecimal(terms.PremiumRatePercent)
	v.PremiumAmount = money.FromDecimal(terms.PremiumAmount)
	v.TaxAmount = money.FromDecimal(terms.TaxAmount)
	v.FeeAmount = money.FromDecimal(terms.FeeAmount)
	in.Amount, in.AllowedChannelIDs = v.FeeAmount, allowed
	if terms.FeeAmount.IsPositive() && (allowed == nil || len(allowed) > 0) {
		channels, err := s.gateway.ListInvoiceReissueChannels(in)
		if err != nil {
			return v, in, nil, ErrReissuePayment
		}
		v.Channels = append(v.Channels, channels...)
	}
	v.Available, v.Status = true, "ready"
	return v, in, terms.InfoJSON, nil
}

func reissueView(o *domain.Order, r *domain.InvoiceReissue) ReissueView {
	return ReissueView{Available: true, OrderNo: o.OrderNo, RequestNo: r.RequestNo, Status: r.Status, Currency: r.Currency,
		PremiumRatePercent: r.PremiumRatePercent, PremiumAmount: r.PremiumAmount, TaxAmount: money.FromDecimal(r.FeeAmount.Sub(r.PremiumAmount.Decimal)),
		InvoiceType: r.InvoiceType, NetAmount: r.NetAmount, FeeRatePercent: r.RatePercent, FeeAmount: r.FeeAmount, Channels: []pay.InvoiceReissueChannel{}}
}

func (s *Service) Preview(ctx context.Context, b InvoiceBuyer, kind string) (ReissueView, error) {
	o, err := s.authorize(b)
	if err != nil {
		return ReissueView{}, err
	}
	return s.previewOrder(ctx, o, b, kind)
}

// PreviewForOrder returns the read-only buyer quote for an already authorized order.
func (s *Service) PreviewForOrder(ctx context.Context, o *domain.Order, ip, scheme, kind string) (ReissueView, error) {
	if o == nil {
		return ReissueView{}, app.ErrOrderNotFound
	}
	b := InvoiceBuyer{OrderNo: o.OrderNo, UserID: o.UserID, IP: ip, Scheme: scheme}
	v, err := s.previewOrder(ctx, o, b, kind)
	if err == nil {
		v.Payment = nil
	}
	return v, err
}

func (s *Service) previewOrder(ctx context.Context, o *domain.Order, b InvoiceBuyer, kind string) (ReissueView, error) {
	if o.InvoiceReissueNo != "" {
		return s.read(ctx, o, o.InvoiceReissueNo, false)
	}
	active, err := s.store.ActiveInvoiceReissue(o.ID)
	if err != nil {
		return ReissueView{}, err
	}
	if active != nil && (active.Status == domain.ReissueReview || time.Now().Before(active.ExpiresAt)) {
		return s.read(ctx, o, active.RequestNo, false)
	}
	v, _, _, err := s.quote(o, b, jsonmap.JSON{"invoice_type": kind}, false)
	if errors.Is(err, ErrReissueUnavailable) || errors.Is(err, app.ErrInvoiceDisabled) || errors.Is(err, app.ErrInvoiceMinAmountNotMet) {
		return v, nil
	}
	return v, err
}

func (s *Service) Status(ctx context.Context, b InvoiceBuyer, no string) (ReissueView, error) {
	o, err := s.authorize(b)
	if err != nil {
		return ReissueView{}, err
	}
	return s.read(ctx, o, no, true)
}

func (s *Service) read(ctx context.Context, o *domain.Order, no string, capture bool) (ReissueView, error) {
	r, err := s.store.InvoiceReissueByNo(no)
	if err != nil {
		return ReissueView{}, err
	}
	if r == nil || r.OrderID != o.ID {
		return ReissueView{}, app.ErrOrderNotFound
	}
	// A guest order can be claimed while a charge is in flight. Never expose
	// the former owner's payment link to a new account.
	if r.UserID != o.UserID && r.Status != domain.ReissueSubmitted {
		return ReissueView{}, ErrReissueUnavailable
	}
	v := reissueView(o, r)
	if r.Status != domain.ReissuePending {
		return v, nil
	}
	if r.PaymentID != 0 {
		p, err := s.gateway.GetInvoiceReissuePayment(ctx, no, r.PaymentID, capture)
		if err != nil {
			return ReissueView{}, ErrReissuePayment
		}
		if capture {
			latest, err := s.store.InvoiceReissueByNo(no)
			if err != nil || latest == nil {
				return ReissueView{}, app.ErrOrderFetchFailed
			}
			v.Status = latest.Status
		}
		if v.Status == domain.ReissuePending && reissueEligible(o) {
			v.Payment = p
		}
	}
	if v.Status == domain.ReissuePending && (!time.Now().Before(r.ExpiresAt) || !reissueEligible(o)) {
		v.Status, v.Payment = domain.ReissueExpired, nil
	}
	return v, nil
}

var reissueAmountPattern = regexp.MustCompile(`^[0-9]{1,18}([.][0-9]{1,2})?$`)

func confirmedAmount(value string, amount money.Amount) bool {
	if !reissueAmountPattern.MatchString(value) {
		return false
	}
	expected, err := decimal.NewFromString(value)
	return err == nil && amount.Decimal.Equal(expected)
}

func (s *Service) Submit(ctx context.Context, b InvoiceBuyer, input ReissueSubmission) (ReissueView, error) {
	o, err := s.authorize(b)
	if err != nil {
		return ReissueView{}, err
	}
	v, in, info, err := s.quote(o, b, input.Info, true)
	if err != nil {
		return ReissueView{}, err
	}
	if !confirmedAmount(input.ExpectedFee, v.FeeAmount) {
		return ReissueView{}, ErrReissueChanged
	}
	free := v.FeeAmount.Decimal.IsZero()
	if free && input.ChannelID != 0 {
		return ReissueView{}, ErrReissueChanged
	}
	if !free {
		i := slices.IndexFunc(v.Channels, func(c pay.InvoiceReissueChannel) bool { return c.ID == input.ChannelID })
		if i < 0 || input.ChannelID == 0 || !confirmedAmount(input.ExpectedPayable, v.Channels[i].PayableAmount) {
			return ReissueView{}, ErrReissueChanged
		}
		in.ExpectedPayableAmount = v.Channels[i].PayableAmount
	}
	now := time.Now().UTC()
	r := &domain.InvoiceReissue{
		RequestNo: serial.Generate("IR"), OrderID: o.ID, UserID: o.UserID, Status: domain.ReissuePending, ChannelID: input.ChannelID,
		InvoiceType: v.InvoiceType, Info: info, Currency: v.Currency, NetAmount: v.NetAmount, RatePercent: v.FeeRatePercent, FeeAmount: v.FeeAmount,
		PremiumRatePercent: v.PremiumRatePercent, PremiumAmount: v.PremiumAmount,
		ExpiresAt: now.Add(time.Duration(s.orders.PaymentExpireMinutes()) * time.Minute).Truncate(time.Second), CreatedAt: now,
	}
	var existing string
	err = s.store.WithinTransaction(func(tx contract.Transaction) error {
		locked, err := tx.Orders().GetByIDForUpdateWithChildren(o.ID)
		if err != nil {
			return err
		}
		if !matchesReissue(locked, r) {
			return ErrReissueUnavailable
		}
		active, err := tx.Orders().ActiveInvoiceReissue(o.ID)
		if err != nil {
			return err
		}
		if active != nil {
			if active.Status == domain.ReissueReview || time.Now().Before(active.ExpiresAt) {
				// Only replay the same choice. Another tab must not silently pay
				// for a different title, recipient, rate or channel.
				if active.Status == domain.ReissuePending && (active.ChannelID != r.ChannelID ||
					!active.FeeAmount.Equal(r.FeeAmount.Decimal) || !active.RatePercent.Equal(r.RatePercent.Decimal) ||
					!maps.Equal(active.Info, r.Info)) {
					return ErrReissueChanged
				}
				existing = active.RequestNo
				return nil
			}
			active.Status, active.Info = domain.ReissueExpired, nil
			if err := tx.Orders().SaveInvoiceReissue(active); err != nil {
				return err
			}
		}
		if err := validateReissueProducts(tx, locked, r); err != nil {
			return err
		}
		if free {
			return submitInvoice(tx.Orders(), r, now)
		}
		return tx.Orders().SaveInvoiceReissue(r)
	})
	if err != nil {
		return ReissueView{}, err
	}
	if existing != "" {
		previous, err := s.read(ctx, o, existing, false)
		if err == nil && previous.Payment != nil && !previous.Payment.Amount.Equal(in.ExpectedPayableAmount.Decimal) {
			return ReissueView{}, ErrReissueChanged
		}
		return previous, err
	}
	v = reissueView(o, r)
	if free {
		return v, nil
	}
	in.RequestNo, in.ChannelID, in.ExpiresAt = r.RequestNo, r.ChannelID, r.ExpiresAt
	v.Payment, err = s.gateway.CreateInvoiceReissuePayment(ctx, in)
	if err != nil || v.Payment == nil {
		// A bound payment may already have reached the provider. Keep it
		// recoverable; only release an unbound reservation.
		if e := s.releaseUnbound(r); e != nil {
			return ReissueView{}, e
		}
		return ReissueView{}, ErrReissuePayment
	}
	if v.Payment.Status == constants.PaymentStatusSuccess || v.Payment.ReviewRequired {
		// A verified callback can commit before the gateway returns its response.
		return s.read(ctx, o, r.RequestNo, false)
	}
	return v, nil
}
