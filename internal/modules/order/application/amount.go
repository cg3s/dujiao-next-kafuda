package application

import (
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/shopspring/decimal"
)

func normalizeOrderAmount(amount decimal.Decimal) decimal.Decimal {
	normalized := amount.Round(2)
	if normalized.LessThan(decimal.Zero) {
		return decimal.Zero
	}
	return normalized
}

var (
	maxInvoiceSurchargeRatePercent = decimal.RequireFromString("99.99")
	invoiceRateBasisScale          = decimal.NewFromInt(10000)
)

// CalculateInvoiceFee computes the tax-inclusive invoice surcharge:
// total = ceil(net / (1 - rate/100), 2dp), fee = total - net.
// Exact rational integer-cent division avoids floating-point or decimal truncation errors.
func CalculateInvoiceFee(netGoodsAmount, ratePercent decimal.Decimal) decimal.Decimal {
	net := normalizeOrderAmount(netGoodsAmount)
	if !net.IsPositive() {
		return decimal.Zero
	}
	rate := ratePercent.Round(2)
	if !rate.IsPositive() {
		return decimal.Zero
	}
	if rate.GreaterThan(maxInvoiceSurchargeRatePercent) {
		rate = maxInvoiceSurchargeRatePercent
	}
	netCents := net.Shift(2).Round(0)
	rateBps := rate.Shift(2).Round(0)
	denom := invoiceRateBasisScale.Sub(rateBps)
	if !denom.IsPositive() {
		return decimal.Zero
	}
	numerator := netCents.Mul(invoiceRateBasisScale)
	quot, rem := numerator.QuoRem(denom, 0)
	if rem.IsPositive() {
		quot = quot.Add(decimal.NewFromInt(1))
	}
	totalWithInvoice := quot.Shift(-2)
	return normalizeOrderAmount(totalWithInvoice.Sub(net))
}

type InvoiceTerms struct {
	Allowed            bool // 整单商品是否均支持开票，独立于站点开关和起开金额
	Requested          bool
	RatePercent        decimal.Decimal // 票种税率
	PremiumRatePercent decimal.Decimal
	PremiumAmount      decimal.Decimal
	TaxAmount          decimal.Decimal
	FeeAmount          decimal.Decimal // 溢价与税费合计，支付和返利扣除均使用此金额
	InfoJSON           jsonmap.JSON
	Status             string
}

// Round and cap the premium once on the discounted order, then gross up that price for tax.
func invoiceCharges(net, premiumRate, premiumMax, taxRate decimal.Decimal) (premium, tax decimal.Decimal) {
	net = normalizeOrderAmount(net)
	premium = net.Mul(premiumRate).Shift(-2).Round(2)
	if premiumMax.IsPositive() && premium.GreaterThan(premiumMax) {
		premium = premiumMax
	}
	tax = CalculateInvoiceFee(net.Add(premium), taxRate)
	return premium, tax
}

func trimInvoiceRuneLimit(raw interface{}, maxRunes int) string {
	text, ok := raw.(string)
	if !ok {
		return ""
	}
	trimmed := strings.TrimSpace(text)
	if maxRunes <= 0 || utf8.RuneCountInString(trimmed) <= maxRunes {
		return trimmed
	}
	return string([]rune(trimmed)[:maxRunes])
}

func normalizeInvoiceType(raw interface{}) (string, bool) {
	if raw == nil {
		return constants.OrderInvoiceTypeNormal, true
	}
	text, ok := raw.(string)
	if !ok {
		return "", false
	}
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "", constants.OrderInvoiceTypeNormal:
		return constants.OrderInvoiceTypeNormal, true
	case constants.OrderInvoiceTypeSpecial:
		return constants.OrderInvoiceTypeSpecial, true
	default:
		return "", false
	}
}

func (s *OrderService) resolveOrderInvoice(requested bool, rawInfo jsonmap.JSON, result *orderBuildResult, strictInfo bool) (InvoiceTerms, error) {
	// 发票和附加费按父订单计算，不能对混合订单中的部分商品单独开票。
	for i := range result.Plans {
		if !result.Plans[i].Product.AllowsInvoice() {
			if requested {
				return InvoiceTerms{}, ErrProductInvoiceDisabled
			}
			return InvoiceTerms{}, nil
		}
	}
	if !requested {
		return InvoiceTerms{Allowed: true}, nil
	}
	return s.ResolveInvoiceTerms(rawInfo, result.TotalAmount, strictInfo)
}

// Both checkout and later requests apply the same invoice policy to the
// discounted goods amount. Read settings before entering a write transaction.
func (s *OrderService) ResolveInvoiceTerms(rawInfo jsonmap.JSON, netGoodsAmount decimal.Decimal, strictInfo bool) (InvoiceTerms, error) {
	if s.settingService == nil {
		return InvoiceTerms{}, ErrInvoiceDisabled
	}
	cfg, err := s.settingService.GetInvoiceConfig()
	if err != nil || !cfg.Enabled {
		return InvoiceTerms{}, ErrInvoiceDisabled
	}
	minAmount := decimal.NewFromFloat(cfg.MinAmount).Round(2)
	if minAmount.GreaterThan(decimal.Zero) && netGoodsAmount.LessThan(minAmount) {
		return InvoiceTerms{}, ErrInvoiceMinAmountNotMet
	}

	invoiceType, ok := normalizeInvoiceType(rawInfo["invoice_type"])
	if !ok {
		return InvoiceTerms{}, ErrInvoiceInfoInvalid
	}
	title := trimInvoiceRuneLimit(rawInfo["title"], 120)
	taxNo := trimInvoiceRuneLimit(rawInfo["tax_no"], 64)
	email := trimInvoiceRuneLimit(rawInfo["email"], 160)
	remark := trimInvoiceRuneLimit(rawInfo["remark"], 300)

	if strictInfo {
		if title == "" || taxNo == "" || email == "" {
			return InvoiceTerms{}, ErrInvoiceInfoInvalid
		}
		parsed, err := mail.ParseAddress(email)
		if err != nil || parsed == nil || !strings.Contains(parsed.Address, "@") {
			return InvoiceTerms{}, ErrInvoiceInfoInvalid
		}
		email = parsed.Address
	}

	rawRate := cfg.SurchargeRatePercent
	if invoiceType == constants.OrderInvoiceTypeSpecial {
		rawRate = cfg.SpecialSurchargeRatePercent
	}
	rate := decimal.NewFromFloat(rawRate).Round(2)
	if rate.LessThan(decimal.Zero) {
		rate = decimal.Zero
	}
	if rate.GreaterThan(maxInvoiceSurchargeRatePercent) {
		rate = maxInvoiceSurchargeRatePercent
	}
	premiumRate := decimal.NewFromFloat(cfg.PremiumRatePercent).Round(2)
	premiumMax := decimal.NewFromFloat(cfg.PremiumMaxAmount).Round(2)
	premium, tax := invoiceCharges(netGoodsAmount, premiumRate, premiumMax, rate)

	info := jsonmap.JSON{
		"invoice_type": invoiceType,
		"title":        title,
		"tax_no":       taxNo,
		"email":        email,
		"remark":       remark,
	}
	// Keep zero-premium requests identical to pending requests from before the upgrade.
	if premiumRate.IsPositive() {
		info["premium_rate_percent"] = premiumRate.StringFixed(2)
		info["premium_amount"] = premium.StringFixed(2)
		info["tax_amount"] = tax.StringFixed(2)
	}
	return InvoiceTerms{
		Allowed:            true,
		Requested:          true,
		RatePercent:        rate,
		PremiumRatePercent: premiumRate,
		PremiumAmount:      premium,
		TaxAmount:          tax,
		FeeAmount:          premium.Add(tax),
		InfoJSON:           info,
		Status:             constants.OrderInvoiceStatusPending,
	}, nil
}
