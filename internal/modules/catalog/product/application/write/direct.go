package productwrite

import (
	"context"
	"fmt"
	"sort"
	"strings"

	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	orbitcard "github.com/dujiao-next/internal/modules/orbitcard/contract"
	quefa "github.com/dujiao-next/internal/modules/quefa/contract"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

func deliveryUISelection(fulfillment, current string, requested *string) (string, error) {
	if requested == nil {
		// Preserve settings from older editors unless the new fulfillment is incompatible.
		if productdomain.SupportsDeliveryUI(fulfillment, current) {
			return current, nil
		}
		return "", nil
	}
	if *requested != "" && !productdomain.SupportsDeliveryUI(fulfillment, *requested) {
		return "", productcontract.ErrFulfillmentInvalid
	}
	return *requested, nil
}

func validateDirectTypeChange(product *productdomain.Product, repositories TransactionRepositories) error {
	if product.IsMapped {
		return fmt.Errorf("%w: mapped product cannot change fulfillment type", productcontract.ErrFulfillmentInvalid)
	}
	if product.ManualStockTotal != 0 || product.ManualStockLocked != 0 || product.ManualStockSold != 0 {
		return fmt.Errorf("%w: product manual stock must be 0 (total=%d locked=%d sold=%d)", productcontract.ErrFulfillmentInvalid, product.ManualStockTotal, product.ManualStockLocked, product.ManualStockSold)
	}
	if repositories.Orders == nil || repositories.SKUs == nil || repositories.CardSecrets == nil {
		return fmt.Errorf("%w: required repositories unavailable", productcontract.ErrFulfillmentInvalid)
	}
	count, err := repositories.Orders.CountOrderItemsByProduct(product.ID)
	if err != nil {
		return err
	}
	if count != 0 {
		return fmt.Errorf("%w: product has %d historical order items", productcontract.ErrFulfillmentInvalid, count)
	}
	skus, err := repositories.SKUs.ListByProduct(product.ID, false)
	if err != nil {
		return err
	}
	for _, sku := range skus {
		if sku.ManualStockTotal != 0 || sku.ManualStockLocked != 0 || sku.ManualStockSold != 0 {
			return fmt.Errorf("%w: sku %d manual stock must be 0 (total=%d locked=%d sold=%d)", productcontract.ErrFulfillmentInvalid, sku.ID, sku.ManualStockTotal, sku.ManualStockLocked, sku.ManualStockSold)
		}
	}
	// Card secrets remain associated with their original product even if a
	// previous edit changed its fulfillment type. Inspect every source type.
	total, available, used, err := repositories.CardSecrets.CountByProduct(product.ID, 0)
	if err != nil {
		return err
	}
	if total != 0 || available != 0 || used != 0 {
		return productcontract.ErrProductSKUHasCardSecretStock
	}
	return nil
}

type directCatalogForUpdate interface {
	SKUOptionsForUpdate(kafudacontract.CatalogForUpdate) ([]kafudacontract.SKUOption, error)
}

type avanfinityCatalogForUpdate interface {
	SKUOptionsForUpdate(avanfinitycontract.CatalogForUpdate) ([]avanfinitycontract.SKUOption, error)
}

// directSKUOptions is the pre-transaction reader for creation and policies
// without a transaction-bound catalog.
func (s *WriteService) directSKUOptions() ([]kafudacontract.SKUOption, error) {
	if s.directCatalog == nil {
		return nil, productcontract.ErrProductSKUInvalid
	}
	options, err := s.directCatalog.SKUOptions(context.Background())
	if err != nil {
		return nil, productcontract.ErrProductSKUInvalid
	}
	return options, nil
}

func (s *WriteService) avanfinitySKUOptions() ([]avanfinitycontract.SKUOption, error) {
	if s.avanfinityCatalog == nil {
		return nil, productcontract.ErrProductSKUInvalid
	}
	options, err := s.avanfinityCatalog.SKUOptions(context.Background())
	if err != nil {
		return nil, productcontract.ErrProductSKUInvalid
	}
	return options, nil
}

func avanfinityToDirectOptions(options []avanfinitycontract.SKUOption) []kafudacontract.SKUOption {
	result := make([]kafudacontract.SKUOption, 0, len(options))
	for _, opt := range options {
		result = append(result, kafudacontract.SKUOption{
			SKUCode:             opt.SKUCode,
			Plan:                opt.Plan,
			Country:             opt.Country,
			Label:               opt.Label,
			Currency:            opt.Currency,
			EstimatedLocalMinor: opt.EstimatedLocalMinor,
			EstimatedCostCNY:    opt.EstimatedCostCNY,
			CostBreakdown:       opt.CostBreakdown,
			LocalExponent:       opt.LocalExponent,
			Available:           opt.Available,
			CatalogRevision:     opt.CatalogRevision,
			AutomaticPricing:    opt.AutomaticPricing,
		})
	}
	return result
}

// OrbitCard drafts use the same plan/country binding and SKU markup rules.
// Never accept a price or a fallback cost from the form. A region without a
// supplier quote keeps its own last values, or starts as a disabled placeholder.
func (s *WriteService) prepareOrbitCardSKUs(repo ProductRepository, rule *productdomain.DirectPricing, inputs []ProductSKUInput, existing map[uint]productdomain.ProductSKU) ([]ProductSKUInput, error) {
	bound, ok := repo.(interface{ CatalogTx() any })
	if !ok || s.orbitCardCatalog == nil {
		return nil, productcontract.ErrProductSKUInvalid
	}
	tx := bound.CatalogTx()
	if tx == nil {
		return nil, productcontract.ErrProductSKUInvalid
	}
	options, err := s.orbitCardCatalog.SKUOptionsForUpdate(tx)
	if err != nil {
		return nil, productcontract.ErrProductSKUInvalid
	}
	costs := orbitcard.CatalogCostsCNY(options)
	choices := make([]kafudacontract.SKUOption, 0, len(options))
	quotes := make([]kafudacontract.SKUOption, 0, len(costs))
	for _, opt := range options {
		_, quoted := costs[orbitcard.OptionKey(opt.Plan, opt.Country)]
		option := kafudacontract.SKUOption{
			SKUCode: opt.SKUCode, Plan: opt.Plan, Country: opt.Country, Label: opt.Label,
			EstimatedCostCNY: opt.EstimatedCostCNY, CostBreakdown: opt.CostBreakdown,
			Available: quoted, CatalogRevision: opt.CatalogRevision, AutomaticPricing: true,
		}
		choices = append(choices, option)
		if quoted {
			quotes = append(quotes, option)
		}
	}
	requested := append([]ProductSKUInput(nil), inputs...)
	for i := range requested {
		requested[i].CostPriceProvided = false
	}
	rows, err := prepareDirectSKUs(requested, existing, choices)
	if err != nil {
		return nil, err
	}
	// Legacy direct rows may match by SKU code. A code alone may never
	// transfer a historical OrbitCard quote between plans or regions.
	for _, row := range rows {
		if old, found := existing[row.ID]; found {
			oldKey, valid := directOptionKeyFromSpec(old.SpecValuesJSON)
			key, _ := directOptionKeyFromSpec(row.SpecValuesJSON)
			if !valid || oldKey != key {
				return nil, productcontract.ErrProductSKUInvalid
			}
		}
	}
	priceKafudaInputs(rule, rows, quotes)
	return rows, nil
}

var directSpecLocales = []string{"zh-CN", "zh-TW", "en-US"}

func directOptionKeyFromSpec(spec map[string]interface{}) (string, bool) {
	if spec == nil {
		return "", false
	}
	plan, _ := spec["plan"].(string)
	country, _ := spec["country"].(string)
	plan = strings.TrimSpace(plan)
	country = strings.TrimSpace(country)
	if plan == "" || country == "" {
		return "", false
	}
	return kafudacontract.OptionKey(plan, country), true
}

func buildDirectSpecValues(plan, country, defaultLabel string, oldSpec, inputSpec map[string]interface{}, hasOld bool) map[string]interface{} {
	spec := map[string]interface{}{"plan": plan, "country": country}
	source := oldSpec
	if inputSpec != nil {
		source = inputSpec
	}
	hasLocale := false
	for _, lang := range directSpecLocales {
		if text, ok := source[lang].(string); ok {
			if trimmed := strings.TrimSpace(text); trimmed != "" {
				spec[lang] = trimmed
				hasLocale = true
			}
		}
	}
	if !hasLocale && !hasOld && inputSpec == nil {
		if label := strings.TrimSpace(defaultLabel); label != "" {
			for _, lang := range directSpecLocales {
				spec[lang] = label
			}
		}
	}
	return spec
}

func prepareDirectSKUs(inputs []ProductSKUInput, existing map[uint]productdomain.ProductSKU, options []kafudacontract.SKUOption) ([]ProductSKUInput, error) {
	oldByKey := make(map[string]productdomain.ProductSKU, len(existing))
	oldByCode := make(map[string]productdomain.ProductSKU, len(existing))
	for _, sku := range existing {
		if plan, country, valid := sku.DirectSelection(); valid {
			oldByKey[kafudacontract.OptionKey(plan, country)] = sku
		}
		if code := strings.TrimSpace(sku.SKUCode); code != "" {
			oldByCode[code] = sku
		}
	}
	optionByDefaultCode := make(map[string]kafudacontract.SKUOption, len(options))
	for _, option := range options {
		if code := strings.TrimSpace(option.SKUCode); code != "" {
			optionByDefaultCode[code] = option
		}
	}
	provided := make(map[string]ProductSKUInput, len(inputs))
	for _, input := range inputs {
		trimmedCode := strings.TrimSpace(input.SKUCode)
		specKey, hasSpecKey := directOptionKeyFromSpec(input.SpecValuesJSON)
		var key string
		if input.ID != 0 {
			old, ok := existing[input.ID]
			if !ok {
				return nil, productcontract.ErrProductSKUInvalid
			}
			oldPlan, oldCountry, oldValid := old.DirectSelection()
			if !oldValid {
				return nil, productcontract.ErrProductSKUInvalid
			}
			oldKey := kafudacontract.OptionKey(oldPlan, oldCountry)
			if hasSpecKey && specKey != oldKey {
				return nil, productcontract.ErrProductSKUInvalid
			}
			key = oldKey
		} else if hasSpecKey {
			key = specKey
		} else if opt, ok := optionByDefaultCode[trimmedCode]; ok {
			key = kafudacontract.OptionKey(opt.Plan, opt.Country)
		} else if old, ok := oldByCode[trimmedCode]; ok {
			if oldPlan, oldCountry, oldValid := old.DirectSelection(); oldValid {
				key = kafudacontract.OptionKey(oldPlan, oldCountry)
			}
		}
		if key == "" {
			return nil, productcontract.ErrProductSKUInvalid
		}
		if _, duplicate := provided[key]; duplicate {
			return nil, productcontract.ErrProductSKUInvalid
		}
		provided[key] = input
	}
	result := make([]ProductSKUInput, 0, len(options)+len(existing))
	seen := make(map[string]bool)
	for _, option := range options {
		key := kafudacontract.OptionKey(option.Plan, option.Country)
		seen[key] = true
		active := false
		defaultCode := strings.TrimSpace(option.SKUCode)
		if defaultCode == "" {
			defaultCode = kafudacontract.SKUCode(option.Plan, option.Country)
		}
		item := ProductSKUInput{SKUCode: defaultCode, PriceAmount: decimal.Zero, CostPriceAmount: decimal.Zero, IsActive: &active}
		old, hasOld := oldByKey[key]
		if !hasOld {
			if legacyOld, ok := oldByCode[defaultCode]; ok {
				old, hasOld = legacyOld, true
			}
		}
		if hasOld {
			active = old.IsActive && old.DirectCatalogRevision == option.CatalogRevision
			item.ID, item.SKUCode, item.PriceAmount, item.CostPriceAmount = old.ID, old.SKUCode, old.PriceAmount.Decimal, old.CostPriceAmount.Decimal
			item.CostPriceProvided, item.SortOrder = old.DirectCostConfigured, old.SortOrder
			item.directPaymentEstimate = old.DirectPaymentEstimate
			item.DirectMarkupPercent = old.DirectMarkupPercent
		}
		var inputSpec map[string]interface{}
		if input, ok := provided[key]; ok {
			if item.ID != 0 && input.ID != 0 && item.ID != input.ID {
				return nil, productcontract.ErrProductSKUInvalid
			}
			if trimmedCode := strings.TrimSpace(input.SKUCode); trimmedCode != "" {
				item.SKUCode = trimmedCode
			}
			if input.DirectMarkupPercentSet {
				item.DirectMarkupPercent, item.DirectMarkupPercentSet = input.DirectMarkupPercent, true
			}
			if !option.AutomaticPricing && option.EstimatedCostCNY == nil && !input.KeepPriceAmount {
				item.PriceAmount = input.PriceAmount
			}
			if !input.KeepSortOrder {
				item.SortOrder = input.SortOrder
			}
			if input.CostPriceProvided {
				// A changed manual fallback cost does not include the old catalog fee.
				if !input.CostPriceAmount.Round(2).Equal(item.CostPriceAmount) {
					item.directPaymentEstimate = money.Amount{}
				}
				item.CostPriceAmount, item.CostPriceProvided = input.CostPriceAmount, true
			}
			if input.IsActive != nil {
				active = *input.IsActive
			}
			item.AffiliateRatePercent, item.AffiliateRatePercentSet = input.AffiliateRatePercent, input.AffiliateRatePercentSet
			inputSpec = input.SpecValuesJSON
		}
		if !option.Available {
			active = false
		}
		if input, supplied := provided[key]; active && supplied {
			if (option.CatalogRevision > 0 && input.DirectCatalogRevision == nil) ||
				(input.DirectCatalogRevision != nil && *input.DirectCatalogRevision != option.CatalogRevision) {
				return nil, productcontract.ErrProductSKUInvalid
			}
		}
		revision := option.CatalogRevision
		item.DirectCatalogRevision = &revision
		if active && !item.CostPriceProvided && option.EstimatedCostCNY == nil {
			return nil, productcontract.ErrProductPriceInvalid
		}
		var oldSpec map[string]interface{}
		if hasOld && old.SpecValuesJSON != nil {
			oldSpec = map[string]interface{}(old.SpecValuesJSON)
		}
		item.SpecValuesJSON = buildDirectSpecValues(option.Plan, option.Country, option.Label, oldSpec, inputSpec, hasOld)
		result = append(result, item)
	}
	// Disappeared entries stay attached to their historical IDs and prices.
	for key, old := range oldByKey {
		if seen[key] {
			continue
		}
		active := false
		revision := old.DirectCatalogRevision
		code := old.SKUCode
		spec := map[string]interface{}(old.SpecValuesJSON)
		sortOrder := old.SortOrder
		if input, ok := provided[key]; ok {
			if trimmedCode := strings.TrimSpace(input.SKUCode); trimmedCode != "" {
				code = trimmedCode
			}
			if plan, country, valid := old.DirectSelection(); valid && input.SpecValuesJSON != nil {
				spec = buildDirectSpecValues(plan, country, "", map[string]interface{}(old.SpecValuesJSON), input.SpecValuesJSON, true)
			}
			if !input.KeepSortOrder {
				sortOrder = input.SortOrder
			}
		}
		input := provided[key]
		result = append(result, ProductSKUInput{
			DirectMarkupPercent: input.DirectMarkupPercent, DirectMarkupPercentSet: input.DirectMarkupPercentSet,
			AffiliateRatePercent: input.AffiliateRatePercent, AffiliateRatePercentSet: input.AffiliateRatePercentSet,
			ID: old.ID, SKUCode: code, SpecValuesJSON: spec, PriceAmount: old.PriceAmount.Decimal,
			CostPriceAmount: old.CostPriceAmount.Decimal, CostPriceProvided: old.DirectCostConfigured,
			directPaymentEstimate: old.DirectPaymentEstimate, DirectCatalogRevision: &revision,
			IsActive: &active, SortOrder: sortOrder,
		})
		seen[key] = true
	}
	for key := range provided {
		if !seen[key] {
			return nil, productcontract.ErrProductSKUInvalid
		}
	}
	if len(result) == 0 {
		return nil, productcontract.ErrProductSKUInvalid
	}
	sort.SliceStable(result, func(i, j int) bool { return result[i].SKUCode < result[j].SKUCode })
	return result, nil
}

func priceKafudaInputs(rule *productdomain.DirectPricing, inputs []ProductSKUInput, options []kafudacontract.SKUOption) {
	costs := kafudacontract.CatalogCostsCNY(options)
	optionsByKey := make(map[string]kafudacontract.SKUOption, len(options))
	for _, option := range options {
		optionsByKey[kafudacontract.OptionKey(option.Plan, option.Country)] = option
	}
	for i := range inputs {
		input := &inputs[i]
		key, _ := directOptionKeyFromSpec(input.SpecValuesJSON)
		if cost, ok := costs[key]; ok {
			// The catalog locked for this write takes precedence over stale form values.
			input.CostPriceAmount, input.CostPriceProvided = cost, true
			input.directPaymentEstimate = optionsByKey[key].CostBreakdown.PaymentEstimate(cost)
			input.PriceAmount = rule.Price(cost, decimal.Zero, input.DirectMarkupPercent)
		} else if opt, ok := optionsByKey[key]; ok && opt.Available && opt.AutomaticPricing && input.CostPriceProvided && input.CostPriceAmount.IsPositive() {
			input.PriceAmount = rule.Price(input.CostPriceAmount, decimal.Zero, input.DirectMarkupPercent)
		}
	}
}

// Read the Quefa snapshot before locking the product, matching catalog sync.
func quefaPrices(catalog quefa.PricingCatalog) (map[string]quefa.CatalogPrice, error) {
	if catalog == nil {
		return nil, productcontract.ErrProductSKUInvalid
	}
	snapshot, err := catalog.GetCatalogForUpdate("default")
	if err != nil {
		return nil, err
	}
	if snapshot == nil || snapshot.SyncedAt == nil {
		return nil, nil
	}
	return quefa.FixedCNYPrices(snapshot)
}

func priceQuefaInputs(rule *productdomain.DirectPricing, inputs []ProductSKUInput, existing []productdomain.ProductSKU, prices map[string]quefa.CatalogPrice) error {
	if !rule.Valid() {
		return productcontract.ErrProductPriceInvalid
	}
	byID := make(map[uint]productdomain.ProductSKU, len(existing))
	byCode := make(map[string]productdomain.ProductSKU, len(existing))
	for _, sku := range existing {
		byID[sku.ID] = sku
		byCode[strings.ToLower(sku.SKUCode)] = sku
	}
	for i := range inputs {
		input := &inputs[i]
		sku := productdomain.ProductSKU{SKUCode: input.SKUCode, SpecValuesJSON: input.SpecValuesJSON}
		key := strings.ToLower(sku.QuefaProductCode())
		old := byID[input.ID]
		if input.ID == 0 {
			old = byCode[strings.ToLower(strings.TrimSpace(input.SKUCode))]
		}
		if !input.DirectMarkupPercentSet {
			input.DirectMarkupPercent = old.DirectMarkupPercent
		}
		// A form opened before the last sync may still carry an outdated cost.
		if quote, ok := prices[key]; ok && quote.Supply.IsPositive() {
			input.CostPriceAmount = quote.Supply
			input.PriceAmount = rule.Price(quote.Supply, quote.Minimum, input.DirectMarkupPercent)
		} else if old.ID != 0 && strings.EqualFold(old.QuefaProductCode(), key) {
			input.CostPriceAmount = old.CostPriceAmount.Decimal
			input.PriceAmount = old.PriceAmount.Decimal
		} else {
			input.CostPriceAmount = decimal.Zero
			input.PriceAmount = decimal.Zero
		}
	}
	return nil
}
