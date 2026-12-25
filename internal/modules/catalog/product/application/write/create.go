package productwrite

import (
	"strconv"

	"github.com/dujiao-next/internal/constants"
	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/modules/catalog/product/manualform"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

// Create 创建商品
func (s *WriteService) Create(input CreateProductInput) (*productdomain.Product, error) {
	if err := productdomain.ValidateCategoryAssignment(s.categories, input.CategoryID, 0, productcontract.ErrProductCategoryInvalid); err != nil {
		return nil, err
	}

	count, err := s.products.CountBySlug(input.Slug, nil)
	if err != nil {
		return nil, err
	}
	if count > 0 {
		return nil, productcontract.ErrSlugExists
	}

	isActive := true
	if input.IsActive != nil {
		isActive = *input.IsActive
	}
	if err := validateProductAffiliateRate(input.AffiliateRatePercent); err != nil {
		return nil, err
	}
	// 请求未携带比例字段时默认不参与返利（存 0），避免 API 脚本或仍发送旧字段的客户端创建出悄悄跟随全站比例的商品；显式 null 仍表示跟随全站。
	if !input.AffiliateRatePercentSet {
		zeroRate := money.FromDecimal(decimal.Zero)
		input.AffiliateRatePercent = &zeroRate
	}
	purchaseType := productdomain.NormalizePurchaseType(input.PurchaseType)
	if purchaseType == "" {
		return nil, productcontract.ErrProductPurchaseInvalid
	}
	fulfillmentType := productdomain.NormalizeFulfillmentType(input.FulfillmentType)
	if fulfillmentType == "" {
		return nil, productcontract.ErrFulfillmentInvalid
	}
	deliveryUI, err := deliveryUISelection(fulfillmentType, "", input.DeliveryUIModule)
	if err != nil {
		return nil, err
	}
	routePath, routePathOK := productdomain.NormalizeRoutePath(input.RoutePath)
	if !routePathOK {
		return nil, productcontract.ErrProductRoutePathInvalid
	}
	isDirect := fulfillmentType == constants.FulfillmentTypeKafudaGPT
	isAvanfinity := fulfillmentType == constants.FulfillmentTypeAvanfinity
	isOrbitCard := fulfillmentType == constants.FulfillmentTypeOrbitCard
	isPlanDirect := isDirect || isAvanfinity || isOrbitCard
	if isOrbitCard {
		if input.IsActive != nil && *input.IsActive {
			return nil, productcontract.ErrOrbitCardSalesLocked
		}
		if !input.OrbitCardPricing.Valid() {
			return nil, productcontract.ErrProductPriceInvalid
		}
		isActive = false
	}
	isQuefa := fulfillmentType == constants.FulfillmentTypeQuefaHosted
	requestedSKUs := input.SKUs
	catalogForUpdate, _ := s.directCatalog.(directCatalogForUpdate)
	avanfinityForUpdate, _ := s.avanfinityCatalog.(avanfinityCatalogForUpdate)
	if isDirect {
		if !input.KafudaPricing.Valid() {
			return nil, productcontract.ErrProductPriceInvalid
		}
		options, err := s.directSKUOptions()
		if err != nil {
			return nil, err
		}
		input.SKUs, err = prepareDirectSKUs(input.SKUs, nil, options)
		if err != nil {
			return nil, err
		}
		priceKafudaInputs(input.KafudaPricing, input.SKUs, options)
	}
	if isAvanfinity {
		if !input.AvanfinityPricing.Valid() {
			return nil, productcontract.ErrProductPriceInvalid
		}
		options, err := s.avanfinitySKUOptions()
		if err != nil {
			return nil, err
		}
		input.SKUs, err = prepareDirectSKUs(input.SKUs, nil, avanfinityToDirectOptions(options))
		if err != nil {
			return nil, err
		}
		priceKafudaInputs(input.AvanfinityPricing, input.SKUs, avanfinityToDirectOptions(options))
	}

	priceAmount := input.PriceAmount.Round(2)
	if priceAmount.IsNegative() || (len(input.SKUs) == 0 && priceAmount.LessThanOrEqual(decimal.Zero) && !isQuefa && !isOrbitCard && routePath == "") {
		return nil, productcontract.ErrProductPriceInvalid
	}
	if isQuefa && len(input.SKUs) == 0 {
		return nil, productcontract.ErrProductSKUInvalid
	}

	manualStockTotal := 0
	if input.ManualStockTotal != nil {
		manualStockTotal = *input.ManualStockTotal
	}
	if manualStockTotal < constants.ManualStockUnlimited {
		return nil, productcontract.ErrManualStockInvalid
	}
	maxPurchaseQuantity := 0
	if input.MaxPurchaseQuantity != nil {
		maxPurchaseQuantity = productdomain.NormalizePurchaseQuantityLimit(*input.MaxPurchaseQuantity)
	}
	minPurchaseQuantity := 0
	if input.MinPurchaseQuantity != nil {
		minPurchaseQuantity = productdomain.NormalizePurchaseQuantityLimit(*input.MinPurchaseQuantity)
	}
	if minPurchaseQuantity > 0 && maxPurchaseQuantity > 0 && minPurchaseQuantity > maxPurchaseQuantity {
		return nil, productcontract.ErrProductPurchaseLimitInvalid
	}
	stockDisplayMode := productdomain.NormalizeStockDisplayMode(input.StockDisplayMode)
	if stockDisplayMode == "" {
		return nil, productcontract.ErrProductStockDisplayInvalid
	}

	costPriceAmount := input.CostPriceAmount.Round(2)
	var wholesaleInputs []productdomain.WholesalePriceInput
	if input.WholesalePrices != nil {
		wholesaleInputs = *input.WholesalePrices
	}

	var normalizedSKUs []normalizedProductSKU
	if len(input.SKUs) > 0 && !isQuefa && !isOrbitCard {
		if s.skus == nil {
			return nil, productcontract.ErrProductSKUInvalid
		}
		var normalizeErr error
		normalizedSKUs, priceAmount, manualStockTotal, normalizeErr = s.normalizeProductSKUInputs(input.SKUs, fulfillmentType, nil)
		if normalizeErr != nil {
			return nil, normalizeErr
		}
		costPriceAmount = minActiveCostPrice(normalizedSKUs, fulfillmentType)
	}
	if isPlanDirect || isQuefa {
		minPurchaseQuantity, maxPurchaseQuantity = 1, 1
		stockDisplayMode = constants.ProductStockDisplayHidden
		manualStockTotal = 0
	}
	paymentChannelIDs, err := s.filterAvailablePaymentChannelIDs(input.PaymentChannelIDs, false)
	if err != nil {
		return nil, err
	}
	reissueChannels, err := s.filterAvailablePaymentChannelIDs(input.InvoiceReissuePaymentChannelIDs, true)
	if err != nil {
		return nil, err
	}

	detailsDisplayMode := ""
	if input.DetailsDisplayMode != nil {
		detailsDisplayMode = productdomain.NormalizeDetailsDisplayMode(*input.DetailsDisplayMode)
	}
	planGroupTabStyle := ""
	if input.PlanGroupTabStyle != nil {
		planGroupTabStyle = productdomain.NormalizePlanGroupTabStyle(*input.PlanGroupTabStyle)
	}
	showcaseSplitRatio := 0
	if input.ShowcaseSplitRatio != nil {
		showcaseSplitRatio = productdomain.NormalizeShowcaseSplitRatio(*input.ShowcaseSplitRatio)
	}
	mobileCardTransition := ""
	if input.MobileCardTransition != nil {
		mobileCardTransition = productdomain.NormalizeMobileCardTransition(*input.MobileCardTransition)
	}
	product := productdomain.Product{
		CategoryID:           input.CategoryID,
		Slug:                 input.Slug,
		SeoMetaJSON:          jsonmap.JSON(input.SeoMetaJSON),
		TitleJSON:            jsonmap.JSON(input.TitleJSON),
		DescriptionJSON:      jsonmap.JSON(input.DescriptionJSON),
		ContentJSON:          jsonmap.JSON(input.ContentJSON),
		InstructionsJSON:     jsonmap.JSON(input.InstructionsJSON),
		ManualFormSchemaJSON: jsonmap.JSON{},
		PriceAmount:          money.FromDecimal(priceAmount),
		CostPriceAmount:      money.FromDecimal(costPriceAmount),
		WholesalePrices:      productdomain.WholesalePriceTiers{},
		Images:               jsonslice.Strings(input.Images),
		Tags:                 jsonslice.Strings(input.Tags),
		PurchaseType:         purchaseType,
		MinPurchaseQuantity:  minPurchaseQuantity,
		MaxPurchaseQuantity:  maxPurchaseQuantity,
		StockDisplayMode:     stockDisplayMode,
		FulfillmentType:      fulfillmentType,
		DeliveryUIModule:     deliveryUI,
		RoutePath:            routePath,
		ManualStockTotal:     manualStockTotal,
		ManualStockLocked:    0,
		ManualStockSold:      0,
		PaymentChannelIDs:    productdomain.EncodePaymentChannelIDs(paymentChannelIDs),
		InvoiceEnabled:       input.InvoiceEnabled,
		ChatGPTBilling:       input.ChatGPTBilling,
		SelfCheckConfig:      productdomain.NormalizeSelfCheckConfig(input.SelfCheckConfig),
		DetailsDisplayMode:   detailsDisplayMode,
		PlanGroupTabStyle:    planGroupTabStyle,
		ShowcaseSplitRatio:   showcaseSplitRatio,
		StageFooterConfig:    productdomain.NormalizeStageFooterConfig(input.StageFooterConfig),
		MobileCardTransition: mobileCardTransition,
		AffiliateRatePercent: input.AffiliateRatePercent,
		IsActive:             isActive && (!isPlanDirect || priceAmount.IsPositive()),
		SortOrder:            input.SortOrder,
	}
	product.InvoiceReissueEnabled = product.AllowsInvoice() && input.InvoiceReissueEnabled != nil && *input.InvoiceReissueEnabled
	product.InvoiceReissuePaymentChannelIDs = productdomain.EncodePaymentChannelIDs(reissueChannels)
	if isDirect {
		product.KafudaPricing = input.KafudaPricing
	}
	if isAvanfinity {
		product.AvanfinityPricing = input.AvanfinityPricing
	}
	if (isPlanDirect || isQuefa) && input.DirectSKUManualSort != nil {
		product.DirectSKUManualSort = *input.DirectSKUManualSort
	}
	if fulfillmentType == constants.FulfillmentTypeManual {
		normalizedSchemaJSON, err := manualform.NormalizeSchema(jsonmap.JSON(input.ManualFormSchemaJSON))
		if err != nil {
			return nil, err
		}
		product.ManualFormSchemaJSON = normalizedSchemaJSON
	}

	if err := s.transactions.WithinTransaction(func(repositories TransactionRepositories) error {
		productRepo := repositories.Products
		skuRepo := repositories.SKUs
		cardSecretRepo := repositories.CardSecrets
		if isOrbitCard {
			if skuRepo == nil {
				return productcontract.ErrProductSKUInvalid
			}
			product.OrbitCardPricing = input.OrbitCardPricing
			skuInputs, err := s.prepareOrbitCardSKUs(productRepo, product.OrbitCardPricing, requestedSKUs, nil)
			if err != nil {
				return err
			}
			normalizedSKUs, priceAmount, _, err = s.normalizeProductSKUInputs(skuInputs, fulfillmentType, nil)
			if err != nil {
				return err
			}
			product.PriceAmount = money.FromDecimal(priceAmount)
			product.CostPriceAmount = money.FromDecimal(minActiveCostPrice(normalizedSKUs, fulfillmentType))
		}
		if isQuefa {
			product.QuefaPricing = input.QuefaPricing
			prices, err := quefaPrices(repositories.QuefaCatalog)
			if err != nil {
				return err
			}
			if err := priceQuefaInputs(product.QuefaPricing, input.SKUs, nil, prices); err != nil {
				return err
			}
			normalizedSKUs, priceAmount, _, err = s.normalizeProductSKUInputs(input.SKUs, fulfillmentType, nil)
			if err != nil {
				return err
			}
			product.PriceAmount = money.FromDecimal(priceAmount)
			product.CostPriceAmount = money.FromDecimal(minActiveCostPrice(normalizedSKUs, fulfillmentType))
		}
		if isDirect && catalogForUpdate != nil {
			// Merge the administrator's original selections against the catalog locked for this write.
			options, err := catalogForUpdate.SKUOptionsForUpdate(repositories.Catalog)
			if err != nil {
				return productcontract.ErrProductSKUInvalid
			}
			skuInputs, err := prepareDirectSKUs(requestedSKUs, nil, options)
			if err != nil {
				return err
			}
			priceKafudaInputs(product.KafudaPricing, skuInputs, options)
			normalizedSKUs, priceAmount, manualStockTotal, err = s.normalizeProductSKUInputs(skuInputs, fulfillmentType, nil)
			if err != nil {
				return err
			}
			product.PriceAmount = money.FromDecimal(priceAmount)
			product.CostPriceAmount = money.FromDecimal(minActiveCostPrice(normalizedSKUs, fulfillmentType))
			product.ManualStockTotal = manualStockTotal
			product.IsActive = isActive && priceAmount.IsPositive()
		}
		if isAvanfinity && avanfinityForUpdate != nil && repositories.AvanfinityCatalog != nil {
			var avOptions []avanfinitycontract.SKUOption
			avOptions, err := avanfinityForUpdate.SKUOptionsForUpdate(repositories.AvanfinityCatalog)
			if err != nil {
				return productcontract.ErrProductSKUInvalid
			}
			directOpts := avanfinityToDirectOptions(avOptions)
			skuInputs, err := prepareDirectSKUs(requestedSKUs, nil, directOpts)
			if err != nil {
				return err
			}
			priceKafudaInputs(product.AvanfinityPricing, skuInputs, directOpts)
			normalizedSKUs, priceAmount, manualStockTotal, err = s.normalizeProductSKUInputs(skuInputs, fulfillmentType, nil)
			if err != nil {
				return err
			}
			product.PriceAmount = money.FromDecimal(priceAmount)
			product.CostPriceAmount = money.FromDecimal(minActiveCostPrice(normalizedSKUs, fulfillmentType))
			product.ManualStockTotal = manualStockTotal
			product.IsActive = isActive && priceAmount.IsPositive()
		}
		if err := productRepo.Create(&product); err != nil {
			return err
		}
		if len(normalizedSKUs) > 0 {
			if err := s.applyProductSKUsWithStockGuard(skuRepo, cardSecretRepo, product.ID, fulfillmentType, normalizedSKUs); err != nil {
				return err
			}
		} else if err := s.syncSingleProductSKU(skuRepo, cardSecretRepo, product.ID, priceAmount, costPriceAmount, &manualStockTotal); err != nil {
			return err
		}
		if input.WholesalePrices != nil {
			var skus []productdomain.ProductSKU
			if skuRepo != nil {
				var err error
				skus, err = skuRepo.ListByProduct(product.ID, false)
				if err != nil {
					return err
				}
			}
			wholesalePrices, err := productdomain.NormalizeWholesalePricesForSKUs(wholesaleInputs, skus)
			if err != nil {
				return err
			}
			product.WholesalePrices = wholesalePrices
			if err := productRepo.QuickUpdate(strconv.FormatUint(uint64(product.ID), 10), map[string]interface{}{"wholesale_prices": wholesalePrices}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return nil, err
	}
	return s.products.GetByID(strconv.FormatUint(uint64(product.ID), 10))
}
