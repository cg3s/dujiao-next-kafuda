package application

import (
	"context"
	"fmt"
	"net/mail"
	"strconv"
	"strings"
	"time"

	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"

	"github.com/dujiao-next/internal/constants"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	"github.com/dujiao-next/internal/modules/catalog/product/manualform"
	couponapp "github.com/dujiao-next/internal/modules/coupon/application"
	couponcontract "github.com/dujiao-next/internal/modules/coupon/contract"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	memberlevelapp "github.com/dujiao-next/internal/modules/memberlevel/application"
	promotionapp "github.com/dujiao-next/internal/modules/promotion/application"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"

	"github.com/shopspring/decimal"
)

func (s *OrderService) buildOrderResult(input orderCreateParams) (*orderBuildResult, error) {
	if len(input.Items) == 0 {
		return nil, ErrInvalidOrderItem
	}
	if input.IsGuest && !input.SkipGuestCredentialCheck {
		if input.GuestEmail == "" {
			return nil, ErrGuestEmailRequired
		}
		if err := validateGuestPassword(input.GuestPassword); err != nil {
			return nil, err
		}
	}
	resellerOrder := isResellerOrderContext(input.Tenant)
	if resellerOrder && strings.TrimSpace(input.CouponCode) != "" {
		return nil, ErrResellerCouponNotAllowed
	}

	mergedItems, err := mergeCreateOrderItems(input.Items)
	if err != nil {
		return nil, err
	}
	if len(mergedItems) == 0 {
		return nil, ErrInvalidOrderItem
	}

	var plans []childOrderPlan
	var orderItems []orderdomain.OrderItem
	originalAmount := decimal.Zero
	memberDiscountAmount := decimal.Zero
	enterpriseDiscountAmount := decimal.Zero
	promotionDiscountAmount := decimal.Zero
	wholesaleDiscountAmount := decimal.Zero
	currency := resolveSiteCurrency(s.settingService)
	now := time.Now()
	var promotionIDValue uint
	var promotionSeen bool
	promotionSame := true
	var noPromotionSeen bool
	productQuantityTotals := make(map[uint]int, len(mergedItems))
	for _, item := range mergedItems {
		if item.ProductID == 0 || item.Quantity <= 0 {
			continue
		}
		productQuantityTotals[item.ProductID] += item.Quantity
	}

	// 解析用户会员等级
	var userMemberLevelID uint
	var memberLevelIDSnapshot *uint
	if !resellerOrder && input.UserID > 0 && s.userRepo != nil {
		user, _ := s.userRepo.GetByID(input.UserID)
		if user != nil && user.MemberLevelID > 0 {
			userMemberLevelID = user.MemberLevelID
			lid := user.MemberLevelID
			memberLevelIDSnapshot = &lid
		}
	}

	var promotionService *promotionapp.Service
	if !resellerOrder {
		promotionService = promotionapp.NewService(s.promotionRepo)
	}

	// 循环前一次性读出用户专属价快照，避免每个 SKU 各查一次库（N+1）。
	var userPriceBook memberlevelapp.UserPriceBook
	if !resellerOrder && input.UserID > 0 && s.memberLevelService != nil {
		var err error
		userPriceBook, err = s.memberLevelService.LoadUserPriceBook(input.UserID)
		if err != nil {
			return nil, err
		}
	}

	// 循环前一次性读出用户企业专享价快照（在开启写事务前完成，避免 SQLite MaxOpenConns=1 死锁）。
	var enterpriseBook *enterprisecontract.PricingBook
	var enterpriseIDSnapshot *uint
	if !resellerOrder && input.UserID > 0 && s.enterprisePricing != nil {
		var err error
		enterpriseBook, err = s.enterprisePricing.LoadUserEnterpriseBook(input.UserID)
		if err != nil {
			return nil, err
		}
		if enterpriseBook.Active() {
			eid := enterpriseBook.EnterpriseID
			enterpriseIDSnapshot = &eid
		}
	}

	manualFormData := input.ManualFormData
	if manualFormData == nil {
		manualFormData = map[string]jsonmap.JSON{}
	}
	for _, item := range mergedItems {
		if item.ProductID == 0 || item.Quantity <= 0 {
			return nil, ErrInvalidOrderItem
		}
		product, err := s.productRepo.GetByID(strconv.FormatUint(uint64(item.ProductID), 10))
		if err != nil {
			return nil, err
		}
		// A configured OrbitCard catalog does not authorize subscription delivery.
		if product == nil || !product.IsActive || strings.TrimSpace(product.FulfillmentType) == constants.FulfillmentTypeOrbitCard {
			return nil, ErrProductNotAvailable
		}
		direct := strings.TrimSpace(product.FulfillmentType) == constants.FulfillmentTypeKafudaGPT
		avanfinityDirect := strings.TrimSpace(product.FulfillmentType) == constants.FulfillmentTypeAvanfinity
		quefaHosted := strings.TrimSpace(product.FulfillmentType) == constants.FulfillmentTypeQuefaHosted
		if (direct || avanfinityDirect || quefaHosted) && (!input.StorefrontRequest || (!input.IsGuest && input.UserID == 0) ||
			!input.Tenant.IsMain || input.Tenant.ResellerID != nil || input.Tenant.Unavailable ||
			len(input.Items) != 1 || item.Quantity != 1) {
			return nil, ErrProductPurchaseNotAllowed
		}
		if (direct || avanfinityDirect || quefaHosted) && item.SKUID == 0 {
			return nil, ErrProductSKURequired
		}
		if err := productdomain.ValidatePurchaseQuantity(product, item.Quantity); err != nil {
			return nil, err
		}
		purchaseType := strings.TrimSpace(product.PurchaseType)
		if purchaseType == "" {
			purchaseType = constants.ProductPurchaseMember
		}
		if input.IsGuest && purchaseType == constants.ProductPurchaseMember {
			return nil, ErrProductPurchaseNotAllowed
		}
		sku, err := resolveProductOrderSKU(s.productSKURepo, product, item.SKUID)
		if err != nil {
			return nil, err
		}
		var directTerms *kafudacontract.PurchaseTerms
		if direct {
			directTerms, err = s.resolveDirectPurchaseTerms(product, sku)
			if err != nil {
				return nil, err
			}
		}
		var avanfinityTerms *avanfinitycontract.PurchaseTerms
		if avanfinityDirect {
			avanfinityTerms, err = s.resolveAvanfinityPurchaseTerms(product, sku)
			if err != nil {
				return nil, err
			}
		}
		var quefaTerms *quefacontract.PurchaseTerms
		if quefaHosted {
			quefaTerms, err = s.resolveQuefaPurchaseTerms(product, sku, currency)
			if err != nil {
				return nil, err
			}
		}

		productCurrency := currency
		basePrice := sku.PriceAmount.Decimal.Round(2)

		// 0. 用户专属一口价：先查出来，但先不生效。要和下面的活动价、批发价、
		// 会员等级价算出的最终单价比较，只有确实更低时才采纳 —— 否则设了专属价的
		// 用户会比走普通优惠的用户付得更多。
		var userUnitPrice decimal.Decimal
		userPriceHit := false
		if userPriceBook != nil {
			userUnitPrice, userPriceHit = userPriceBook.Resolve(product.ID, sku.ID, basePrice)
		}

		// 1. 计算活动价
		priceCarrier := *product
		priceCarrier.PriceAmount = sku.PriceAmount
		var promotion *promotiondomain.Promotion
		promoUnitPriceAmount := basePrice
		if promotionService != nil {
			var promoUnitPrice money.Amount
			promotion, promoUnitPrice, err = promotionService.ApplyPromotion(&priceCarrier, item.Quantity)
			if err != nil {
				return nil, err
			}
			promoUnitPriceAmount = promoUnitPrice.Decimal.Round(2)
		}

		// 2. 活动价与批发价取更优单价，避免两个商品级阶梯价叠加造成不可预期折扣。
		unitPriceAmount := promoUnitPriceAmount
		promotionDiscount := decimal.Zero
		if promotion != nil && basePrice.GreaterThan(promoUnitPriceAmount) {
			promotionDiscount = basePrice.Sub(promoUnitPriceAmount).
				Mul(decimal.NewFromInt(int64(item.Quantity))).
				Round(2)
		}

		wholesaleMatchQuantity := productQuantityTotals[item.ProductID]
		if wholesaleMatchQuantity <= 0 {
			wholesaleMatchQuantity = item.Quantity
		}
		var wholesaleUnitPrice decimal.Decimal
		wholesaleDiscount := decimal.Zero
		wholesaleMatched := false
		if !resellerOrder {
			wholesaleUnitPrice, wholesaleDiscount, wholesaleMatched = productdomain.ResolveWholesaleUnitPriceForSKU(product, basePrice, sku.ID, sku.SKUCode, wholesaleMatchQuantity, item.Quantity)
		}
		if wholesaleMatched && wholesaleUnitPrice.LessThan(unitPriceAmount) {
			unitPriceAmount = wholesaleUnitPrice
			promotion = nil
			promotionDiscount = decimal.Zero
		} else {
			wholesaleDiscount = decimal.Zero
		}

		// 3. 在已命中的商品级优惠单价基础上应用会员价。
		itemMemberDiscount := decimal.Zero
		if !resellerOrder && userMemberLevelID > 0 && s.memberLevelService != nil {
			memberUnitPrice, _ := s.memberLevelService.ResolveMemberPrice(userMemberLevelID, product.ID, sku.ID, unitPriceAmount)
			if memberUnitPrice.LessThan(unitPriceAmount) {
				itemMemberDiscount = unitPriceAmount.Sub(memberUnitPrice).
					Mul(decimal.NewFromInt(int64(item.Quantity))).
					Round(2)
				unitPriceAmount = memberUnitPrice
			}
		}

		// 3.5. 企业会员专属定价：支持 best_of（取优不叠加）与 stack_after_promo（在商品级优惠后折上折）。
		itemEnterpriseDiscount := decimal.Zero
		if enterpriseBook.Active() {
			entUnitPrice, entHit, replacedPrior := enterpriseBook.Resolve(product.ID, sku.ID, basePrice, unitPriceAmount)
			if entHit && entUnitPrice.LessThan(unitPriceAmount) {
				if replacedPrior {
					promotion = nil
					promotionDiscount = decimal.Zero
					wholesaleDiscount = decimal.Zero
					itemMemberDiscount = decimal.Zero
					itemEnterpriseDiscount = basePrice.Sub(entUnitPrice).
						Mul(decimal.NewFromInt(int64(item.Quantity))).
						Round(2)
				} else {
					itemEnterpriseDiscount = unitPriceAmount.Sub(entUnitPrice).
						Mul(decimal.NewFromInt(int64(item.Quantity))).
						Round(2)
				}
				unitPriceAmount = entUnitPrice
			}
		}

		// 4. 用户专属一口价：只有比上面算出的最终单价更低时才生效。
		// 一口价不与活动价、批发价、会员等级价、企业价叠加，命中后把本行的商品级优惠清零，
		// 差额统一记入会员优惠，保持 原价 - 优惠 = 实付 的账目口径。
		if userPriceHit && userUnitPrice.LessThan(unitPriceAmount) {
			unitPriceAmount = userUnitPrice
			promotion = nil
			promotionDiscount = decimal.Zero
			wholesaleDiscount = decimal.Zero
			itemEnterpriseDiscount = decimal.Zero
			itemMemberDiscount = basePrice.Sub(userUnitPrice).
				Mul(decimal.NewFromInt(int64(item.Quantity))).
				Round(2)
		}

		promotionDiscountAmount = promotionDiscountAmount.Add(promotionDiscount).Round(2)
		wholesaleDiscountAmount = wholesaleDiscountAmount.Add(wholesaleDiscount).Round(2)
		memberDiscountAmount = memberDiscountAmount.Add(itemMemberDiscount).Round(2)
		enterpriseDiscountAmount = enterpriseDiscountAmount.Add(itemEnterpriseDiscount).Round(2)

		// 5. 兼容活动规则命中但未形成实际优惠的情况
		if promotion != nil && promotionDiscount.IsZero() && !basePrice.GreaterThan(promoUnitPriceAmount) {
			promotion = nil
		}

		if unitPriceAmount.LessThanOrEqual(decimal.Zero) || productCurrency == "" {
			return nil, ErrProductPriceInvalid
		}

		baseTotal := basePrice.Mul(decimal.NewFromInt(int64(item.Quantity))).Round(2)
		total := unitPriceAmount.Mul(decimal.NewFromInt(int64(item.Quantity))).Round(2)
		originalAmount = originalAmount.Add(baseTotal).Round(2)
		fulfillmentType := strings.TrimSpace(product.FulfillmentType)
		if fulfillmentType == "" {
			fulfillmentType = constants.FulfillmentTypeManual
		}
		if fulfillmentType != constants.FulfillmentTypeManual && fulfillmentType != constants.FulfillmentTypeAuto && fulfillmentType != constants.FulfillmentTypeUpstream && !direct && !avanfinityDirect && !quefaHosted {
			return nil, ErrFulfillmentInvalid
		}
		if fulfillmentType == constants.FulfillmentTypeManual &&
			productdomain.ShouldEnforceManualSKUStock(product, sku) &&
			productdomain.ManualSKUAvailable(sku) < item.Quantity {
			return nil, ErrManualStockInsufficient
		}
		if fulfillmentType == constants.FulfillmentTypeUpstream && s.productMappingService != nil {
			if err := s.productMappingService.EnsureUpstreamStockForOrder(sku.ID, item.Quantity); err != nil {
				return nil, err
			}
			// 库存检查可能触发实时同步并更新交付表单，重新读取以免用旧 schema 校验。
			refreshed, err := s.productRepo.GetByID(strconv.FormatUint(uint64(product.ID), 10))
			if err != nil {
				return nil, err
			}
			if refreshed != nil {
				product.ManualFormSchemaJSON = refreshed.ManualFormSchemaJSON
			}
		}

		manualSchemaSnapshot := jsonmap.JSON{}
		manualSubmission := jsonmap.JSON{}
		if !input.SkipManualFormCheck && (fulfillmentType == constants.FulfillmentTypeManual ||
			(fulfillmentType == constants.FulfillmentTypeUpstream && len(product.ManualFormSchemaJSON) > 0)) {
			submission := resolveManualFormSubmission(manualFormData, product.ID, sku.ID)
			normalizedSchema, normalizedSubmission, err := manualform.ValidateAndNormalize(product.ManualFormSchemaJSON, submission)
			if err != nil {
				return nil, err
			}
			manualSchemaSnapshot = normalizedSchema
			manualSubmission = normalizedSubmission
		}

		var promotionID *uint
		if promotion != nil {
			pid := promotion.ID
			promotionID = &pid
			if !promotionSeen {
				promotionSeen = true
				promotionIDValue = pid
			} else if promotionIDValue != pid {
				promotionSame = false
			}
		} else {
			noPromotionSeen = true
		}

		orderItem := orderdomain.OrderItem{
			ProductID: product.ID,
			SKUID:     sku.ID,
			TitleJSON: product.TitleJSON,
			SKUSnapshotJSON: jsonmap.JSON{
				"sku_id":      sku.ID,
				"sku_code":    sku.SKUCode,
				"spec_values": sku.SpecValuesJSON,
				"image":       firstProductImage(product.Images),
			},
			Tags:                         product.Tags,
			OriginalUnitPrice:            money.FromDecimal(basePrice),
			UnitPrice:                    money.FromDecimal(unitPriceAmount),
			CostPrice:                    sku.CostPriceAmount, // 成本价快照
			Quantity:                     item.Quantity,
			OriginalTotalPrice:           money.FromDecimal(baseTotal),
			TotalPrice:                   money.FromDecimal(total),
			MemberDiscount:               money.FromDecimal(itemMemberDiscount),
			EnterpriseDiscount:           money.FromDecimal(itemEnterpriseDiscount),
			CouponDiscount:               money.FromDecimal(decimal.Zero),
			PromotionDiscount:            money.FromDecimal(promotionDiscount),
			WholesaleDiscount:            money.FromDecimal(wholesaleDiscount),
			PromotionID:                  promotionID,
			FulfillmentType:              fulfillmentType,
			ManualFormSchemaSnapshotJSON: manualSchemaSnapshot,
			ManualFormSubmissionJSON:     manualSubmission,
			InstructionsJSON:             product.InstructionsJSON,
			CreatedAt:                    now,
			UpdatedAt:                    now,
		}
		if direct || avanfinityDirect {
			// Only plan, country, and localized display names belong in buyer-facing SKU metadata.
			orderItem.SKUSnapshotJSON["spec_values"] = sku.DirectPublicSpecValues()
		} else if quefaHosted && sku.SpecValuesJSON != nil {
			sanitized := jsonmap.JSON{}
			for k, v := range sku.SpecValuesJSON {
				if strings.EqualFold(k, "product_code") {
					continue
				}
				sanitized[k] = v
			}
			orderItem.SKUSnapshotJSON["spec_values"] = sanitized
		}
		orderItems = append(orderItems, orderItem)
		plans = append(plans, childOrderPlan{
			DirectTerms:        directTerms,
			AvanfinityTerms:    avanfinityTerms,
			QuefaTerms:         quefaTerms,
			Product:            product,
			SKU:                sku,
			Item:               orderItem,
			TotalAmount:        total,
			MemberDiscount:     itemMemberDiscount,
			EnterpriseDiscount: itemEnterpriseDiscount,
			PromotionDiscount:  promotionDiscount,
			WholesaleDiscount:  wholesaleDiscount,
			Currency:           productCurrency,
		})
	}
	if currency == "" {
		return nil, ErrInvalidOrderAmount
	}

	var orderPromotionID *uint
	if promotionSeen && promotionSame && !noPromotionSeen {
		orderPromotionID = &promotionIDValue
	}

	discountAmount := decimal.Zero
	var appliedCoupon *coupondomain.Coupon
	couponCode := strings.TrimSpace(input.CouponCode)
	if !resellerOrder && couponCode != "" {
		couponService := couponapp.NewService(s.couponRepo, s.couponUsageRepo)
		couponItems := make([]couponcontract.EligibilityItem, 0, len(orderItems))
		for _, item := range orderItems {
			couponItems = append(couponItems, couponcontract.EligibilityItem{
				ProductID:         item.ProductID,
				SKUID:             item.SKUID,
				Quantity:          item.Quantity,
				TotalPrice:        item.TotalPrice,
				WholesaleDiscount: item.WholesaleDiscount,
			})
		}
		discount, coupon, err := couponService.ApplyCoupon(
			money.FromDecimal(originalAmount),
			couponCode,
			input.UserID,
			couponItems,
			input.IsGuest,
			userMemberLevelID,
		)
		if err != nil {
			return nil, err
		}
		discountAmount = discount.Decimal.Round(2)
		appliedCoupon = coupon
	}

	if appliedCoupon != nil && discountAmount.GreaterThan(decimal.Zero) {
		if err := applyCouponDiscountToItems(plans, appliedCoupon, discountAmount); err != nil {
			return nil, err
		}
		discountAmount = decimal.Zero
		for i := range plans {
			discountAmount = discountAmount.Add(plans[i].CouponDiscount).Round(2)
		}
	}

	totalAmount := decimal.Zero
	for i := range plans {
		plan := &plans[i]
		plan.Item.MemberDiscount = money.FromDecimal(plan.MemberDiscount)
		plan.Item.EnterpriseDiscount = money.FromDecimal(plan.EnterpriseDiscount)
		plan.Item.CouponDiscount = money.FromDecimal(plan.CouponDiscount)
		plan.Item.PromotionDiscount = money.FromDecimal(plan.PromotionDiscount)
		plan.Item.WholesaleDiscount = money.FromDecimal(plan.WholesaleDiscount)
		plan.Item.TotalPrice = money.FromDecimal(plan.TotalAmount)
		planTotal := plan.TotalAmount.Sub(plan.CouponDiscount).Round(2)
		if planTotal.LessThan(decimal.Zero) {
			planTotal = decimal.Zero
		}
		if plan.QuefaTerms != nil && planTotal.LessThan(plan.QuefaTerms.CostFloor.Round(2)) {
			return nil, ErrQuefaBelowCostFloor
		}
		totalAmount = totalAmount.Add(planTotal).Round(2)
	}
	if totalAmount.LessThanOrEqual(decimal.Zero) {
		return nil, ErrInvalidOrderAmount
	}

	return &orderBuildResult{
		Plans:                    plans,
		OrderItems:               orderItems,
		OriginalAmount:           originalAmount,
		MemberDiscountAmount:     memberDiscountAmount,
		EnterpriseDiscountAmount: enterpriseDiscountAmount,
		PromotionDiscountAmount:  promotionDiscountAmount,
		WholesaleDiscountAmount:  wholesaleDiscountAmount,
		DiscountAmount:           discountAmount,
		TotalAmount:              totalAmount,
		Currency:                 currency,
		OrderPromotionID:         orderPromotionID,
		MemberLevelID:            memberLevelIDSnapshot,
		EnterpriseID:             enterpriseIDSnapshot,
		AppliedCoupon:            appliedCoupon,
	}, nil
}

func (s *OrderService) resolveDirectPurchaseTerms(product *productdomain.Product, sku *productdomain.ProductSKU) (*kafudacontract.PurchaseTerms, error) {
	if product.IsMapped || s.directCatalog == nil {
		return nil, ErrProductNotAvailable
	}
	if !sku.DirectPriceValid() {
		return nil, ErrProductPriceInvalid
	}
	plan, country, valid := sku.DirectSelection()
	if !valid {
		return nil, ErrProductSKUInvalid
	}
	terms, err := s.directCatalog.PurchaseTerms(context.Background(), plan, country, sku.DirectCatalogRevision)
	if err != nil || terms == nil || terms.Plan != plan || terms.Country != country {
		return nil, ErrProductNotAvailable
	}
	return terms, nil
}

func (s *OrderService) resolveAvanfinityPurchaseTerms(product *productdomain.Product, sku *productdomain.ProductSKU) (*avanfinitycontract.PurchaseTerms, error) {
	if product.IsMapped || s.avanfinityCatalog == nil {
		return nil, ErrProductNotAvailable
	}
	if !sku.DirectPriceValid() {
		return nil, ErrProductPriceInvalid
	}
	plan, country, valid := sku.DirectSelection()
	if !valid {
		return nil, ErrProductSKUInvalid
	}
	terms, err := s.avanfinityCatalog.PurchaseTerms(context.Background(), plan, country, sku.DirectCatalogRevision)
	if err != nil || terms == nil || terms.Plan != plan || terms.Country != country {
		return nil, ErrProductNotAvailable
	}
	return terms, nil
}

func validateAvanfinityCheckout(tx ordercontract.Transaction, plan childOrderPlan, product *productdomain.Product, sku *productdomain.ProductSKU) error {
	terms := plan.AvanfinityTerms
	if terms == nil || plan.SKU == nil || product.IsMapped || !sku.DirectCostConfigured ||
		sku.SKUCode != plan.SKU.SKUCode || sku.DirectCatalogRevision != plan.SKU.DirectCatalogRevision || !sku.PriceAmount.Equal(plan.Item.OriginalUnitPrice.Decimal) ||
		!sku.CostPriceAmount.Equal(plan.Item.CostPrice.Decimal) || productdomain.ValidatePurchaseQuantity(product, 1) != nil {
		return ErrProductNotAvailable
	}
	currentPlan, currentCountry, valid := sku.DirectSelection()
	if !valid || currentPlan != terms.Plan || currentCountry != terms.Country {
		return ErrProductNotAvailable
	}
	catalog, err := tx.Avanfinity().GetCatalogForUpdate(terms.PaymentProfile)
	if err != nil {
		return err
	}
	if catalog == nil || !catalog.Available(terms.Plan, terms.Country, time.Now()) || catalog.Revision(terms.Plan, terms.Country) != sku.DirectCatalogRevision {
		return ErrProductNotAvailable
	}
	if _, ok := catalog.CardAllowed(terms.ProductCode); !ok {
		return ErrProductNotAvailable
	}
	opt, ok := catalog.FindOption(terms.Plan, terms.Country)
	if !ok || !opt.Available || opt.Product != terms.Product || opt.Currency != terms.Currency {
		return ErrProductNotAvailable
	}
	return nil
}

func (s *OrderService) resolveQuefaPurchaseTerms(product *productdomain.Product, sku *productdomain.ProductSKU, currency string) (*quefacontract.PurchaseTerms, error) {
	if product.IsMapped || s.quefaCatalog == nil {
		return nil, ErrProductNotAvailable
	}
	if !sku.QuefaPriceValid() {
		return nil, ErrProductPriceInvalid
	}
	walletOnly := s.settingService != nil && s.settingService.GetWalletOnlyPayment()
	terms, err := s.quefaCatalog.ResolvePurchaseTerms(context.Background(), sku.QuefaProductCode(), sku.CostPriceAmount.Decimal, currency, walletOnly)
	if err != nil || terms == nil {
		return nil, ErrProductNotAvailable
	}
	return terms, nil
}

func validateQuefaCheckout(plan childOrderPlan, product *productdomain.Product, sku *productdomain.ProductSKU) error {
	terms := plan.QuefaTerms
	if terms == nil || plan.SKU == nil || product.IsMapped || !sku.QuefaPriceValid() ||
		sku.QuefaProductCode() != terms.ProductCode ||
		!sku.PriceAmount.Equal(plan.Item.OriginalUnitPrice.Decimal) ||
		!sku.CostPriceAmount.Equal(plan.Item.CostPrice.Decimal) ||
		productdomain.ValidatePurchaseQuantity(product, 1) != nil {
		return ErrProductNotAvailable
	}
	return nil
}

func validateDirectCheckout(tx ordercontract.Transaction, plan childOrderPlan, product *productdomain.Product, sku *productdomain.ProductSKU) error {
	terms := plan.DirectTerms
	if terms == nil || plan.SKU == nil || product.IsMapped || !sku.DirectCostConfigured ||
		sku.SKUCode != plan.SKU.SKUCode || sku.DirectCatalogRevision != plan.SKU.DirectCatalogRevision || !sku.PriceAmount.Equal(plan.Item.OriginalUnitPrice.Decimal) ||
		!sku.CostPriceAmount.Equal(plan.Item.CostPrice.Decimal) || productdomain.ValidatePurchaseQuantity(product, 1) != nil {
		return ErrProductNotAvailable
	}
	currentPlan, currentCountry, valid := sku.DirectSelection()
	if !valid || currentPlan != terms.Plan || currentCountry != terms.Country {
		return ErrProductNotAvailable
	}
	catalog, err := tx.KafudaGPT().GetCatalogForUpdate(terms.PaymentProfile)
	if err != nil {
		return err
	}
	if catalog == nil || !catalog.Available(terms.Plan, terms.Country, time.Now()) || catalog.Revision(terms.Plan, terms.Country) != sku.DirectCatalogRevision {
		return ErrProductNotAvailable
	}
	cardAllowed := false
	for _, card := range catalog.Cards {
		if card.ProductCode == terms.ProductCode && !card.Restricted {
			cardAllowed = true
		}
	}
	if !cardAllowed {
		return ErrProductNotAvailable
	}
	for _, option := range catalog.Options {
		if option.Plan == terms.Plan && option.Country == terms.Country && option.Product == terms.Product {
			return nil
		}
	}
	return ErrProductNotAvailable
}

func normalizeGuestEmail(raw string) (string, error) {
	normalized := strings.ToLower(strings.TrimSpace(raw))
	if normalized == "" {
		return "", ErrGuestEmailRequired
	}
	if _, err := mail.ParseAddress(normalized); err != nil {
		return "", ErrInvalidEmail
	}
	return normalized, nil
}

func (s *OrderService) PaymentExpireMinutes() int {
	return ResolvePaymentExpireMinutes(s.settingService, s.expireMinutes)
}

func resolveManualFormSubmission(manualFormData map[string]jsonmap.JSON, productID, skuID uint) jsonmap.JSON {
	if len(manualFormData) == 0 || productID == 0 {
		return jsonmap.JSON{}
	}

	itemKey := orderdomain.ItemKey(productID, skuID)
	if submission, ok := manualFormData[itemKey]; ok {
		if submission == nil {
			return jsonmap.JSON{}
		}
		return submission
	}

	legacyKey := strconv.FormatUint(uint64(productID), 10)
	if submission, ok := manualFormData[legacyKey]; ok {
		if submission == nil {
			return jsonmap.JSON{}
		}
		return submission
	}

	return jsonmap.JSON{}
}

func firstProductImage(images jsonslice.Strings) string {
	for _, raw := range images {
		image := strings.TrimSpace(raw)
		if image != "" {
			return image
		}
	}
	return ""
}

// mergeCreateOrderItems 合并重复商品的下单项
func mergeCreateOrderItems(items []CreateOrderItem) ([]CreateOrderItem, error) {
	if len(items) == 0 {
		return nil, nil
	}
	merged := make([]CreateOrderItem, 0, len(items))
	indexMap := make(map[string]int)
	for _, item := range items {
		if item.ProductID == 0 || item.Quantity <= 0 {
			return nil, ErrInvalidOrderItem
		}
		key := orderdomain.ItemKey(item.ProductID, item.SKUID)
		if idx, ok := indexMap[key]; ok {
			merged[idx].Quantity += item.Quantity
			continue
		}
		indexMap[key] = len(merged)
		merged = append(merged, CreateOrderItem{
			ProductID: item.ProductID,
			SKUID:     item.SKUID,
			Quantity:  item.Quantity,
		})
	}
	return merged, nil
}

// applyCouponDiscountToItems 分摊优惠券折扣到订单项
func applyCouponDiscountToItems(plans []childOrderPlan, coupon *coupondomain.Coupon, discountAmount decimal.Decimal) error {
	if coupon == nil || discountAmount.LessThanOrEqual(decimal.Zero) {
		return nil
	}
	scopeType := strings.ToLower(strings.TrimSpace(coupon.ScopeType))
	if scopeType != constants.ScopeTypeProduct && scopeType != constants.ScopeTypeAll {
		return couponcontract.ErrScopeInvalid
	}
	var ids map[uint]struct{}
	var skuIDs map[uint]struct{}
	if scopeType == constants.ScopeTypeProduct {
		var err error
		ids, err = coupondomain.DecodeScopeIDs(coupon.ScopeRefIDs)
		if err != nil {
			return couponcontract.ErrScopeInvalid
		}
		skuIDs, err = coupondomain.DecodeScopeIDs(coupon.ScopeSKUIDs)
		if err != nil {
			return couponcontract.ErrScopeInvalid
		}
	}
	eligibleIndexes := make([]int, 0, len(plans))
	eligibleTotal := decimal.Zero
	scopeMatched := 0
	wholesaleExcluded := 0
	for i := range plans {
		if scopeType == constants.ScopeTypeProduct {
			if _, ok := ids[plans[i].Item.ProductID]; !ok {
				continue
			}
			if len(skuIDs) > 0 {
				if _, ok := skuIDs[plans[i].Item.SKUID]; !ok {
					continue
				}
			}
		}
		scopeMatched++
		if coupon.DisabledWholesalePrice && plans[i].WholesaleDiscount.GreaterThan(decimal.Zero) {
			wholesaleExcluded++
			continue
		}
		eligibleIndexes = append(eligibleIndexes, i)
		eligibleTotal = eligibleTotal.Add(plans[i].TotalAmount)
	}
	if len(eligibleIndexes) == 0 || eligibleTotal.LessThanOrEqual(decimal.Zero) {
		if scopeMatched > 0 && wholesaleExcluded == scopeMatched {
			return couponcontract.ErrWholesaleDisabled
		}
		return couponcontract.ErrScopeInvalid
	}

	remaining := discountAmount
	for i, idx := range eligibleIndexes {
		if i == len(eligibleIndexes)-1 {
			alloc := remaining.Round(2)
			if alloc.LessThan(decimal.Zero) {
				alloc = decimal.Zero
			}
			if alloc.GreaterThan(plans[idx].TotalAmount) {
				alloc = plans[idx].TotalAmount
			}
			plans[idx].CouponDiscount = alloc
			break
		}
		ratio := plans[idx].TotalAmount.Div(eligibleTotal)
		alloc := discountAmount.Mul(ratio).Round(2)
		if alloc.GreaterThan(remaining) {
			alloc = remaining
		}
		if alloc.LessThan(decimal.Zero) {
			alloc = decimal.Zero
		}
		if alloc.GreaterThan(plans[idx].TotalAmount) {
			alloc = plans[idx].TotalAmount
		}
		plans[idx].CouponDiscount = alloc
		remaining = remaining.Sub(alloc).Round(2)
	}
	return nil
}

// buildChildOrderNo 生成子订单号
func buildChildOrderNo(parentOrderNo string, seq int) string {
	if seq <= 0 {
		return parentOrderNo
	}
	return fmt.Sprintf("%s-%02d", parentOrderNo, seq)
}

// FillOrderItemsFromChildren 从子订单聚合订单项（用于响应兼容）
func FillOrderItemsFromChildren(order *orderdomain.Order) {
	if order == nil || len(order.Items) > 0 || len(order.Children) == 0 {
		return
	}
	items := make([]orderdomain.OrderItem, 0)
	for _, child := range order.Children {
		for _, item := range child.Items {
			copied := item
			copied.OrderID = order.ID
			items = append(items, copied)
		}
	}
	order.Items = items
}

// FillOrdersItemsFromChildren 批量填充聚合订单项
func FillOrdersItemsFromChildren(orders []orderdomain.Order) {
	for i := range orders {
		FillOrderItemsFromChildren(&orders[i])
	}
}
