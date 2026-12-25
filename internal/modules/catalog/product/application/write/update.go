package productwrite

import (
	"strings"

	"github.com/dujiao-next/internal/constants"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/modules/catalog/product/manualform"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	quefa "github.com/dujiao-next/internal/modules/quefa/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

// Update 更新商品
func (s *WriteService) Update(id string, input CreateProductInput) (*productdomain.Product, error) {
	priceAmount := input.PriceAmount.Round(2)
	if priceAmount.IsNegative() {
		return nil, productcontract.ErrProductPriceInvalid
	}
	product, err := s.products.GetByID(id)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, productcontract.ErrNotFound
	}
	effectiveRoutePath := product.RoutePath
	if input.RoutePathSet || strings.TrimSpace(input.RoutePath) != "" {
		normalizedRoutePath, ok := productdomain.NormalizeRoutePath(input.RoutePath)
		if !ok {
			return nil, productcontract.ErrProductRoutePathInvalid
		}
		effectiveRoutePath = normalizedRoutePath
	}
	if len(input.SKUs) == 0 && priceAmount.LessThanOrEqual(decimal.Zero) && !constants.IsDirectRechargeFulfillment(strings.TrimSpace(input.FulfillmentType)) && effectiveRoutePath == "" {
		return nil, productcontract.ErrProductPriceInvalid
	}
	product.RoutePath = effectiveRoutePath
	originalFulfillmentType := product.FulfillmentType
	if err := productdomain.ValidateCategoryAssignment(s.categories, input.CategoryID, product.CategoryID, productcontract.ErrProductCategoryInvalid); err != nil {
		return nil, err
	}

	count, err := s.products.CountBySlug(input.Slug, &id)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, productcontract.ErrSlugExists
	}

	product.CategoryID = input.CategoryID
	product.Slug = input.Slug
	product.SeoMetaJSON = jsonmap.JSON(input.SeoMetaJSON)
	product.TitleJSON = jsonmap.JSON(input.TitleJSON)
	product.DescriptionJSON = jsonmap.JSON(input.DescriptionJSON)
	product.ContentJSON = jsonmap.JSON(input.ContentJSON)
	product.InstructionsJSON = jsonmap.JSON(input.InstructionsJSON)
	// 对接商品的交付表单由上游同步维护，后台编辑不得清空。
	if !product.IsMapped {
		product.ManualFormSchemaJSON = jsonmap.JSON{}
	}
	product.PriceAmount = money.FromDecimal(priceAmount)
	product.SortOrder = input.SortOrder
	product.Images = jsonslice.Strings(input.Images)
	product.Tags = jsonslice.Strings(input.Tags)
	paymentChannelIDs, err := s.filterAvailablePaymentChannelIDs(input.PaymentChannelIDs, false)
	if err != nil {
		return nil, err
	}
	product.PaymentChannelIDs = productdomain.EncodePaymentChannelIDs(paymentChannelIDs)
	reissueChannels, err := s.filterAvailablePaymentChannelIDs(input.InvoiceReissuePaymentChannelIDs, true)
	if err != nil {
		return nil, err
	}
	if input.IsActive != nil {
		product.IsActive = *input.IsActive
	}
	// 商品写入多数字段是全量替换语义，但返利比例例外：未携带字段时保留原值，
	// 只有显式携带（含显式 null）才覆盖。旧后台页面与只改价格的脚本不会发送该字段，
	// 若按“缺省即继承”处理，会把「不参与返利」的商品悄悄改成发佣金。
	if input.AffiliateRatePercentSet {
		if err := validateProductAffiliateRate(input.AffiliateRatePercent); err != nil {
			return nil, err
		}
		product.AffiliateRatePercent = input.AffiliateRatePercent
	}
	rawPurchaseType := strings.TrimSpace(input.PurchaseType)
	if rawPurchaseType == "" {
		rawPurchaseType = product.PurchaseType
	}
	purchaseType := productdomain.NormalizePurchaseType(rawPurchaseType)
	if purchaseType == "" {
		return nil, productcontract.ErrProductPurchaseInvalid
	}
	product.PurchaseType = purchaseType
	if input.MaxPurchaseQuantity != nil {
		product.MaxPurchaseQuantity = productdomain.NormalizePurchaseQuantityLimit(*input.MaxPurchaseQuantity)
	}
	if input.MinPurchaseQuantity != nil {
		product.MinPurchaseQuantity = productdomain.NormalizePurchaseQuantityLimit(*input.MinPurchaseQuantity)
	}
	if product.MinPurchaseQuantity > 0 && product.MaxPurchaseQuantity > 0 && product.MinPurchaseQuantity > product.MaxPurchaseQuantity {
		return nil, productcontract.ErrProductPurchaseLimitInvalid
	}
	stockDisplayMode := productdomain.NormalizeStockDisplayMode(input.StockDisplayMode)
	if stockDisplayMode == "" {
		return nil, productcontract.ErrProductStockDisplayInvalid
	}
	product.StockDisplayMode = stockDisplayMode
	rawFulfillmentType := strings.TrimSpace(input.FulfillmentType)
	if rawFulfillmentType == "" {
		rawFulfillmentType = product.FulfillmentType
	}
	fulfillmentType := productdomain.NormalizeFulfillmentType(rawFulfillmentType)
	if fulfillmentType == "" {
		return nil, productcontract.ErrFulfillmentInvalid
	}
	directTypeChange := fulfillmentType != originalFulfillmentType && (constants.IsDirectRechargeFulfillment(fulfillmentType) || constants.IsDirectRechargeFulfillment(originalFulfillmentType))
	if directTypeChange && (product.IsMapped || s.orders == nil || s.skus == nil || s.cardSecrets == nil) {
		return nil, productcontract.ErrFulfillmentInvalid
	}
	// 对接商品的真实交付类型必须保持 upstream，后台返回的 auto/manual 仅用于展示。
	if product.IsMapped {
		fulfillmentType = constants.FulfillmentTypeUpstream
	}
	product.FulfillmentType = fulfillmentType
	if fulfillmentType == constants.FulfillmentTypeManual {
		normalizedSchemaJSON, err := manualform.NormalizeSchema(jsonmap.JSON(input.ManualFormSchemaJSON))
		if err != nil {
			return nil, err
		}
		product.ManualFormSchemaJSON = normalizedSchemaJSON
	}

	manualStockTotal := product.ManualStockTotal
	if input.ManualStockTotal != nil {
		manualStockTotal = *input.ManualStockTotal
	}
	if manualStockTotal < constants.ManualStockUnlimited {
		return nil, productcontract.ErrManualStockInvalid
	}

	isDirect := fulfillmentType == constants.FulfillmentTypeKafudaGPT
	isAvanfinity := fulfillmentType == constants.FulfillmentTypeAvanfinity
	isOrbitCard := fulfillmentType == constants.FulfillmentTypeOrbitCard
	isPlanDirect := isDirect || isAvanfinity || isOrbitCard
	switchOrbitCard := directTypeChange && (isOrbitCard || originalFulfillmentType == constants.FulfillmentTypeOrbitCard)
	isQuefa := fulfillmentType == constants.FulfillmentTypeQuefaHosted
	var directOptions []kafudacontract.SKUOption
	var catalogForUpdate directCatalogForUpdate
	var avanfinityForUpdate avanfinityCatalogForUpdate
	var catalogReadErr error
	if isDirect {
		if !input.KafudaPricing.Valid() {
			return nil, productcontract.ErrProductPriceInvalid
		}
		catalogForUpdate, _ = s.directCatalog.(directCatalogForUpdate)
		if catalogForUpdate == nil {
			directOptions, catalogReadErr = s.directSKUOptions()
			if catalogReadErr != nil && !directTypeChange {
				return nil, catalogReadErr
			}
		}
		product.MinPurchaseQuantity, product.MaxPurchaseQuantity = 1, 1
		product.StockDisplayMode = constants.ProductStockDisplayHidden
	}
	if isAvanfinity {
		if !input.AvanfinityPricing.Valid() {
			return nil, productcontract.ErrProductPriceInvalid
		}
		avanfinityForUpdate, _ = s.avanfinityCatalog.(avanfinityCatalogForUpdate)
		if avanfinityForUpdate == nil {
			avOpts, err := s.avanfinitySKUOptions()
			catalogReadErr = err
			if err == nil {
				directOptions = avanfinityToDirectOptions(avOpts)
			}
			if catalogReadErr != nil && !directTypeChange {
				return nil, catalogReadErr
			}
		}
		product.MinPurchaseQuantity, product.MaxPurchaseQuantity = 1, 1
		product.StockDisplayMode = constants.ProductStockDisplayHidden
	}
	if isOrbitCard {
		if input.IsActive != nil && *input.IsActive {
			return nil, productcontract.ErrOrbitCardSalesLocked
		}
		if !input.OrbitCardPricing.Valid() {
			return nil, productcontract.ErrProductPriceInvalid
		}
		product.IsActive = false
	}
	if isQuefa || isOrbitCard {
		product.MinPurchaseQuantity, product.MaxPurchaseQuantity = 1, 1
		product.StockDisplayMode = constants.ProductStockDisplayHidden
		manualStockTotal = 0
	}
	var normalizedSKUs []normalizedProductSKU
	var collectedQuefaPrices map[string]quefa.CatalogPrice
	normalizeSKUs := func(skuRepo SKURepository, productRepo ProductRepository) error {
		if skuRepo == nil {
			return productcontract.ErrProductSKUInvalid
		}
		existingSKUs, err := skuRepo.ListByProduct(product.ID, false)
		if err != nil {
			return err
		}
		// Identical plan/country pairs can refer to entirely different
		// supplier quotes. Do not inherit bindings across an OrbitCard switch.
		if switchOrbitCard {
			existingSKUs = nil
		}
		existingSKUMap := make(map[uint]productdomain.ProductSKU, len(existingSKUs))
		for _, sku := range existingSKUs {
			existingSKUMap[sku.ID] = sku
		}
		skuInputs := input.SKUs
		if isDirect {
			skuInputs, err = prepareDirectSKUs(skuInputs, existingSKUMap, directOptions)
			if err != nil {
				return err
			}
			priceKafudaInputs(product.KafudaPricing, skuInputs, directOptions)
		} else if isAvanfinity {
			skuInputs, err = prepareDirectSKUs(skuInputs, existingSKUMap, directOptions)
			if err != nil {
				return err
			}
			priceKafudaInputs(product.AvanfinityPricing, skuInputs, directOptions)
		} else if isOrbitCard {
			skuInputs, err = s.prepareOrbitCardSKUs(productRepo, product.OrbitCardPricing, skuInputs, existingSKUMap)
			if err != nil {
				return err
			}
		} else if isQuefa {
			skuInputs = append([]ProductSKUInput(nil), skuInputs...)
			if err := priceQuefaInputs(product.QuefaPricing, skuInputs, existingSKUs, collectedQuefaPrices); err != nil {
				return err
			}
		}
		normalizedSKUs, priceAmount, manualStockTotal, err = s.normalizeProductSKUInputs(skuInputs, fulfillmentType, existingSKUMap)
		if switchOrbitCard {
			for i := range normalizedSKUs {
				normalizedSKUs[i].DirectMarkupPercentSet = true
			}
		}
		return err
	}
	if !isPlanDirect && !isQuefa && len(input.SKUs) > 0 {
		if err := normalizeSKUs(s.skus, s.products); err != nil {
			return nil, err
		}
	}

	// 单规格且未提交库存时不改 SKU 库存，避免旧表单值覆盖下单预占后的实时库存
	var singleSKUStock *int
	if input.ManualStockTotal != nil || fulfillmentType != constants.FulfillmentTypeManual {
		singleSKUStock = &manualStockTotal
	}

	write := func(repositories TransactionRepositories) error {
		productRepo := repositories.Products
		skuRepo := repositories.SKUs
		cardSecretRepo := repositories.CardSecrets
		if isQuefa {
			var err error
			collectedQuefaPrices, err = quefaPrices(repositories.QuefaCatalog)
			if err != nil {
				return err
			}
		}
		if err := productRepo.LockByIDs([]uint{product.ID}); err != nil {
			return err
		}
		current, err := productRepo.GetByID(id)
		if err != nil {
			return err
		}
		if current == nil || current.FulfillmentType != originalFulfillmentType {
			return productcontract.ErrFulfillmentInvalid
		}
		product.DeliveryUIModule, err = deliveryUISelection(fulfillmentType, current.DeliveryUIModule, input.DeliveryUIModule)
		if err != nil {
			return err
		}
		product.InvoiceEnabled = current.InvoiceEnabled
		if input.InvoiceEnabled != nil {
			product.InvoiceEnabled = input.InvoiceEnabled
		}
		product.InvoiceReissueEnabled = current.InvoiceReissueEnabled
		if input.InvoiceReissueEnabled != nil {
			product.InvoiceReissueEnabled = *input.InvoiceReissueEnabled
		}
		product.InvoiceReissueEnabled = product.AllowsInvoice() && product.InvoiceReissueEnabled
		product.InvoiceReissuePaymentChannelIDs = current.InvoiceReissuePaymentChannelIDs
		if input.InvoiceReissuePaymentChannelIDs != nil {
			product.InvoiceReissuePaymentChannelIDs = productdomain.EncodePaymentChannelIDs(reissueChannels)
		}
		product.ChatGPTBilling = current.ChatGPTBilling
		if input.ChatGPTBilling != nil {
			product.ChatGPTBilling = input.ChatGPTBilling
		}
		product.SelfCheckConfig = current.SelfCheckConfig
		if input.SelfCheckConfig != nil {
			product.SelfCheckConfig = productdomain.NormalizeSelfCheckConfig(input.SelfCheckConfig)
		}
		product.DetailsDisplayMode = current.DetailsDisplayMode
		if input.DetailsDisplayMode != nil {
			product.DetailsDisplayMode = productdomain.NormalizeDetailsDisplayMode(*input.DetailsDisplayMode)
		}
		product.PlanGroupTabStyle = current.PlanGroupTabStyle
		if input.PlanGroupTabStyle != nil {
			product.PlanGroupTabStyle = productdomain.NormalizePlanGroupTabStyle(*input.PlanGroupTabStyle)
		}
		product.ShowcaseSplitRatio = current.ShowcaseSplitRatio
		if input.ShowcaseSplitRatio != nil {
			product.ShowcaseSplitRatio = productdomain.NormalizeShowcaseSplitRatio(*input.ShowcaseSplitRatio)
		}
		product.StageFooterConfig = current.StageFooterConfig
		if input.StageFooterConfig != nil {
			product.StageFooterConfig = productdomain.NormalizeStageFooterConfig(input.StageFooterConfig)
		}
		product.MobileCardTransition = current.MobileCardTransition
		if input.MobileCardTransition != nil {
			product.MobileCardTransition = productdomain.NormalizeMobileCardTransition(*input.MobileCardTransition)
		}
		product.KafudaPricing = nil
		if isDirect {
			product.KafudaPricing = input.KafudaPricing
			if product.KafudaPricing == nil {
				product.KafudaPricing = current.KafudaPricing
			}
		}
		product.AvanfinityPricing = nil
		if isAvanfinity {
			product.AvanfinityPricing = input.AvanfinityPricing
			if product.AvanfinityPricing == nil {
				product.AvanfinityPricing = current.AvanfinityPricing
			}
		}
		product.OrbitCardPricing = nil
		if isOrbitCard {
			product.OrbitCardPricing = input.OrbitCardPricing
			if product.OrbitCardPricing == nil {
				product.OrbitCardPricing = current.OrbitCardPricing
			}
		}
		product.DirectSKUManualSort = false
		if isPlanDirect || isQuefa {
			product.DirectSKUManualSort = current.DirectSKUManualSort
			if input.DirectSKUManualSort != nil {
				product.DirectSKUManualSort = *input.DirectSKUManualSort
			}
		}
		product.QuefaPricing = nil
		if isQuefa {
			product.QuefaPricing = input.QuefaPricing
			if product.QuefaPricing == nil {
				product.QuefaPricing = current.QuefaPricing
			}
			if err := normalizeSKUs(skuRepo, productRepo); err != nil {
				return err
			}
		}
		if directTypeChange {
			// An export can remove the last card while the edit waits for this lock.
			// Decide from the committed inventory and order history under the lock.
			if err := validateDirectTypeChange(current, repositories); err != nil {
				return err
			}
		}
		if isOrbitCard {
			if err := normalizeSKUs(skuRepo, productRepo); err != nil {
				return err
			}
		}
		if isDirect {
			if catalogReadErr != nil {
				return catalogReadErr
			}
			// Match checkout's product-to-catalog lock order and merge
			// against the rows visible after taking the product lock.
			if catalogForUpdate != nil {
				directOptions, err = catalogForUpdate.SKUOptionsForUpdate(repositories.Catalog)
				if err != nil {
					return productcontract.ErrProductSKUInvalid
				}
			}
			if err := normalizeSKUs(skuRepo, productRepo); err != nil {
				return err
			}
			if input.IsActive == nil {
				product.IsActive = current.IsActive
			}
			if !priceAmount.IsPositive() {
				product.IsActive = false
			}
		}
		if isAvanfinity {
			if catalogReadErr != nil {
				return catalogReadErr
			}
			if avanfinityForUpdate != nil && repositories.AvanfinityCatalog != nil {
				avOpts, err := avanfinityForUpdate.SKUOptionsForUpdate(repositories.AvanfinityCatalog)
				if err != nil {
					return productcontract.ErrProductSKUInvalid
				}
				directOptions = avanfinityToDirectOptions(avOpts)
			}
			if err := normalizeSKUs(skuRepo, productRepo); err != nil {
				return err
			}
			if input.IsActive == nil {
				product.IsActive = current.IsActive
			}
			if !priceAmount.IsPositive() {
				product.IsActive = false
			}
		}
		product.PriceAmount = money.FromDecimal(priceAmount)
		if len(normalizedSKUs) > 0 {
			product.CostPriceAmount = money.FromDecimal(minActiveCostPrice(normalizedSKUs, fulfillmentType))
		} else {
			product.CostPriceAmount = money.FromDecimal(input.CostPriceAmount.Round(2))
		}
		product.ManualStockTotal = manualStockTotal
		// Legacy orders without a SKU still update stock on the product row.
		product.ManualStockLocked = current.ManualStockLocked
		product.ManualStockSold = current.ManualStockSold
		if input.ManualStockTotal == nil && len(normalizedSKUs) == 0 {
			manualStockTotal = current.ManualStockTotal
			product.ManualStockTotal = manualStockTotal
		}
		if len(normalizedSKUs) > 0 {
			if err := s.applyProductSKUsWithStockGuard(skuRepo, cardSecretRepo, product.ID, fulfillmentType, normalizedSKUs); err != nil {
				return err
			}
		} else if err := s.syncSingleProductSKU(skuRepo, cardSecretRepo, product.ID, priceAmount, product.CostPriceAmount.Decimal, singleSKUStock); err != nil {
			return err
		}
		// SKU 落库之后才处理批发价：此时的规格集合才是最终形态。
		var skus []productdomain.ProductSKU
		if skuRepo != nil {
			var err error
			skus, err = skuRepo.ListByProduct(product.ID, false)
			if err != nil {
				return err
			}
		}
		if len(normalizedSKUs) > 0 && fulfillmentType == constants.FulfillmentTypeManual {
			product.ManualStockTotal = 0
			for _, sku := range skus {
				if !sku.IsActive {
					continue
				}
				if sku.ManualStockTotal == constants.ManualStockUnlimited {
					product.ManualStockTotal = constants.ManualStockUnlimited
					break
				}
				product.ManualStockTotal += sku.ManualStockTotal
			}
		}
		// 仅当请求显式携带批发价字段时才覆盖，省略字段（nil）保留原有配置，
		// 避免不关心批发价的局部更新静默清空已配阶梯。
		if input.WholesalePrices != nil {
			wholesalePrices, err := productdomain.NormalizeWholesalePricesForSKUs(*input.WholesalePrices, skus)
			if err != nil {
				return err
			}
			product.WholesalePrices = wholesalePrices
		} else {
			// 上面可能删掉了规格行。保留的阶梯若仍指向已删除的 SKU，会让后续任何
			// 批发价编辑都因为「引用了不存在的 SKU」而失败，这里顺手清掉悬空阶梯。
			product.WholesalePrices = productdomain.PruneWholesalePricesForSKUs(product.WholesalePrices, skus)
		}
		if product.ManualStockLocked > 0 && product.ManualStockTotal == constants.ManualStockUnlimited &&
			current.ManualStockTotal != constants.ManualStockUnlimited {
			return productcontract.ErrManualStockReserved
		}
		if err := productRepo.Update(product); err != nil {
			return err
		}
		return nil
	}
	if transactions, ok := s.orders.(OrderTransactions); ok {
		err = transactions.WithinTransaction(func(tx ordercontract.Transaction) error {
			repositories := TransactionRepositories{Products: tx.Products(), SKUs: tx.ProductSKUs(), CardSecrets: tx.CardSecrets(), Orders: tx.Orders()}
			if isQuefa {
				repositories.QuefaCatalog = tx.Quefa()
			}
			if catalogForUpdate != nil {
				repositories.Catalog = tx.KafudaGPT()
			}
			if avanfinityForUpdate != nil {
				repositories.AvanfinityCatalog = tx.Avanfinity()
			}
			return write(repositories)
		})
	} else if directTypeChange {
		return nil, productcontract.ErrFulfillmentInvalid
	} else {
		err = s.transactions.WithinTransaction(write)
	}
	if err != nil {
		return nil, err
	}
	return s.products.GetByID(id)
}
