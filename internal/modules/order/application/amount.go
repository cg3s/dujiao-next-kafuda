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

type InvoiceTerms struct {
	Allowed     bool // 整单商品是否均支持开票，独立于站点开关和起开金额
	Requested   bool
	RatePercent decimal.Decimal
	FeeAmount   decimal.Decimal
	InfoJSON    jsonmap.JSON
	Status      string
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
		if title == "" || email == "" {
			return InvoiceTerms{}, ErrInvoiceInfoInvalid
		}
		if invoiceType == constants.OrderInvoiceTypeSpecial && taxNo == "" {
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
	if rate.GreaterThan(decimal.NewFromInt(100)) {
		rate = decimal.NewFromInt(100)
	}
	fee := normalizeOrderAmount(netGoodsAmount.Mul(rate).Div(decimal.NewFromInt(100)))

	info := jsonmap.JSON{
		"invoice_type": invoiceType,
		"title":        title,
		"tax_no":       taxNo,
		"email":        email,
		"remark":       remark,
	}
	return InvoiceTerms{
		Allowed:     true,
		Requested:   true,
		RatePercent: rate,
		FeeAmount:   fee,
		InfoJSON:    info,
		Status:      constants.OrderInvoiceStatusPending,
	}, nil
}
