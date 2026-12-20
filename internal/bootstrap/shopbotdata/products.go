package shopbotdata

import (
	"context"
	"net/url"
	"strings"

	"github.com/dujiao-next/internal/constants"
	avanfinity "github.com/dujiao-next/internal/modules/avanfinity/contract"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	kafuda "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	"github.com/dujiao-next/internal/modules/shopbot/contract"
	sms "github.com/dujiao-next/internal/modules/smsverify/domain"
	"github.com/dujiao-next/internal/shared/money"
)

func (s *data) Products(locale string, page int) ([]contract.Product, bool, error) {
	if page < 1 || page > 1000000 {
		return nil, false, contract.ErrInvalidInput
	}
	// These are links to the main storefront, including products that can
	// only be checked out on the web. Never place a channel order.
	products, total, err := s.d.Products.ListPublic("", "", page, pageSize)
	if err != nil {
		return nil, false, contract.ErrUnavailable
	}
	if err := s.d.Products.ApplyAutoStockCounts(products); err != nil {
		return nil, false, contract.ErrUnavailable
	}
	currency, err := s.d.Settings.GetSiteCurrency(constants.SiteCurrencyDefault)
	if err != nil {
		return nil, false, contract.ErrUnavailable
	}

	prices := s.pricePolicy(products, currency)
	items := make([]contract.Product, 0, len(products))
	for i := range products {
		p := &products[i]
		if p.DeletedAt != nil || !p.IsActive || p.FulfillmentType == constants.FulfillmentTypeOrbitCard {
			continue
		}
		path := s.productPath(p)
		if path == "" {
			continue
		}
		items = append(items, contract.Product{Title: title(p, locale), Path: path, Price: prices.startingPrice(p)})
	}
	return items, int64(page*pageSize) < total, nil
}

func title(p *product.Product, locale string) string {
	for _, lang := range []string{locale, constants.LocaleZhCN, constants.LocaleZhTW, constants.LocaleEnUS} {
		if name, ok := p.TitleJSON[lang].(string); ok && strings.TrimSpace(name) != "" {
			return strings.Join(strings.Fields(name), " ")
		}
	}
	return p.Slug
}

func (s *data) productPath(p *product.Product) string {
	route, ok := product.NormalizeRoutePath(p.RoutePath)
	if !ok {
		return ""
	}
	if route == "" {
		if p.Slug == "" || p.Slug == "." || p.Slug == ".." {
			return ""
		}
		return "/products/" + url.PathEscape(p.Slug)
	}
	// /sms is a stable binding, but its public route can be renamed or hidden.
	enabled, path := false, sms.DefaultStorefrontPath
	if s.d.SMS != nil && s.d.SMS.Config != nil {
		enabled, path = s.d.SMS.Config.StorefrontConfig()
	}
	base := route
	if idx := strings.IndexAny(base, "?#"); idx >= 0 {
		base = base[:idx]
	}
	if strings.EqualFold(base, sms.DefaultStorefrontPath) || strings.EqualFold(base, path) {
		if !enabled {
			return ""
		}
		return path + route[len(base):]
	}
	if strings.HasPrefix(strings.ToLower(base), sms.DefaultStorefrontPath+"/") && !enabled {
		return ""
	}
	return route
}

type pricePolicy struct {
	currency           string
	kafuda, avanfinity map[string]uint64
	quefa              func(sku product.ProductSKU) bool
}

// Only read local sales policies and catalog snapshots. A missing/stale
// snapshot must not turn a blocked SKU into an advertised starting price.
func (s *data) pricePolicy(products []product.Product, currency string) pricePolicy {
	prices := pricePolicy{currency: currency}
	ctx := context.Background()
	var needKafuda, needAvanfinity, needQuefa bool
	for _, p := range products {
		switch p.FulfillmentType {
		case constants.FulfillmentTypeKafudaGPT:
			needKafuda = true
		case constants.FulfillmentTypeAvanfinity:
			needAvanfinity = true
		case constants.FulfillmentTypeQuefaHosted:
			needQuefa = true
		}
	}
	if needKafuda && s.d.Kafuda != nil && s.d.Kafuda.Commerce != nil {
		prices.kafuda, _ = s.d.Kafuda.Commerce.PurchasableSKURevisions(ctx)
	}
	if needAvanfinity && s.d.Avanfinity != nil && s.d.Avanfinity.Commerce != nil {
		prices.avanfinity, _ = s.d.Avanfinity.Commerce.PurchasableSKURevisions(ctx)
	}
	if needQuefa && s.d.Quefa != nil && s.d.Quefa.Catalog != nil && !s.d.Settings.GetWalletOnlyPayment() {
		prices.quefa = func(sku product.ProductSKU) bool {
			return s.d.Quefa.Catalog.IsSellable(ctx, sku.QuefaProductCode(), sku.CostPriceAmount.Decimal, currency, false)
		}
	}
	return prices
}

func (policy pricePolicy) startingPrice(p *product.Product) string {
	direct := constants.IsDirectRechargeFulfillment(p.FulfillmentType)
	if direct && (p.IsMapped || product.ValidatePurchaseQuantity(p, 1) != nil) {
		return ""
	}
	if len(p.SKUs) == 0 && !direct && p.PriceAmount.IsPositive() {
		return amount(p.PriceAmount, policy.currency)
	}
	var lowest money.Amount
	for _, sku := range p.SKUs {
		if !sku.IsActive || sku.DeletedAt != nil || !sku.PriceAmount.IsPositive() {
			continue
		}
		if lowest.IsPositive() && !sku.PriceAmount.LessThan(lowest.Decimal) {
			continue
		}
		if p.RoutePath == "" || direct {
			if !policy.available(p.FulfillmentType, sku) {
				continue
			}
		}
		lowest = sku.PriceAmount
	}
	if !lowest.IsPositive() {
		return ""
	}
	return amount(lowest, policy.currency)
}

func (policy pricePolicy) available(kind string, sku product.ProductSKU) bool {
	switch kind {
	case constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeAvanfinity:
		plan, country, valid := sku.DirectSelection()
		if !valid || !sku.DirectPriceValid() {
			return false
		}
		var revision uint64
		var ok bool
		if kind == constants.FulfillmentTypeAvanfinity {
			revision, ok = policy.avanfinity[avanfinity.SKUCode(plan, country)]
		} else {
			revision, ok = policy.kafuda[kafuda.SKUCode(plan, country)]
		}
		return ok && revision == sku.DirectCatalogRevision
	case constants.FulfillmentTypeQuefaHosted:
		return sku.QuefaPriceValid() && policy.quefa != nil && policy.quefa(sku)
	case constants.FulfillmentTypeOrbitCard:
		return false
	case constants.FulfillmentTypeAuto:
		return sku.AutoStockAvailable > 0
	case constants.FulfillmentTypeManual, "":
		return sku.ManualStockTotal == constants.ManualStockUnlimited || sku.ManualStockTotal > 0
	default:
		return true
	}
}
