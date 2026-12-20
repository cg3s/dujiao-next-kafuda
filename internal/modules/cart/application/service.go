package application

import (
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/modules/cart/contract"
	"github.com/dujiao-next/internal/modules/cart/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	promotionapp "github.com/dujiao-next/internal/modules/promotion/application"
	promotioncontract "github.com/dujiao-next/internal/modules/promotion/contract"
)

// Service 购物车服务。
type Service struct {
	cartRepo       contract.Repository
	productRepo    contract.ProductReader
	productSKURepo contract.SKUReader
	promotionRepo  promotioncontract.Repository
	currencyReader contract.CurrencyReader
}

// NewService 创建购物车服务。
func NewService(cartRepo contract.Repository, productRepo contract.ProductReader, productSKURepo contract.SKUReader, promotionRepo promotioncontract.Repository, currencyReader contract.CurrencyReader) *Service {
	return &Service{
		cartRepo:       cartRepo,
		productRepo:    productRepo,
		productSKURepo: productSKURepo,
		promotionRepo:  promotionRepo,
		currencyReader: currencyReader,
	}
}

// ListByUser 获取用户购物车
func (s *Service) ListByUser(userID uint) ([]ItemDetail, error) {
	return s.listByUser(userID, true)
}

// ListByUserReadOnly 按相同规则过滤和计价，保留用户购物车中的失效项。
func (s *Service) ListByUserReadOnly(userID uint) ([]ItemDetail, error) {
	return s.listByUser(userID, false)
}

func (s *Service) listByUser(userID uint, cleanup bool) ([]ItemDetail, error) {
	if userID == 0 {
		return nil, contract.ErrInvalidItem
	}
	items, err := s.cartRepo.ListByUser(userID)
	if err != nil {
		return nil, err
	}
	currency := s.siteCurrency()
	details := make([]ItemDetail, 0, len(items))
	promotionService := promotionapp.NewService(s.promotionRepo)
	removeInvalid := func(item contract.StoredItem) error {
		if !cleanup {
			return nil
		}
		return s.cartRepo.DeleteByUserProductSKU(userID, item.ProductID, item.SKUID)
	}
	for _, item := range items {
		product := item.Product
		if product == nil || product.ID == 0 {
			p, err := s.productRepo.GetByID(strconv.FormatUint(uint64(item.ProductID), 10))
			if err != nil {
				return nil, err
			}
			product = p
		}
		if product == nil || !product.IsActive || strings.TrimSpace(product.FulfillmentType) == constants.FulfillmentTypeOrbitCard {
			_ = removeInvalid(item)
			continue
		}
		fulfillmentType := strings.TrimSpace(product.FulfillmentType)
		if fulfillmentType == "" {
			fulfillmentType = constants.FulfillmentTypeManual
		}
		direct := constants.IsDirectRechargeFulfillment(fulfillmentType)
		// Never carry a selection across a change of recharge provider or delivery type.
		if (direct || constants.IsDirectRechargeFulfillment(item.FulfillmentType)) &&
			(item.FulfillmentType != fulfillmentType || item.SKUID == 0 || item.Quantity != 1 ||
				product.IsMapped || productdomain.ValidatePurchaseQuantity(product, 1) != nil) {
			if err := removeInvalid(item); err != nil {
				return nil, err
			}
			continue
		}

		sku := item.SKU
		if sku == nil || sku.ID == 0 {
			resolvedSKU, resolveErr := resolveProductSKU(s.productSKURepo, product, item.SKUID)
			if resolveErr != nil {
				_ = removeInvalid(item)
				continue
			}
			sku = resolvedSKU
		}

		if sku == nil || !sku.IsActive || (direct && (sku.ID != item.SKUID || sku.ProductID != product.ID || !validRechargeSKU(fulfillmentType, sku))) {
			_ = removeInvalid(item)
			continue
		}
		if fulfillmentType == constants.FulfillmentTypeManual &&
			productdomain.ShouldEnforceManualSKUStock(product, sku) &&
			productdomain.ManualSKUAvailable(sku) <= 0 {
			_ = removeInvalid(item)
			continue
		}

		priceCarrier := *product
		priceCarrier.PriceAmount = sku.PriceAmount
		unitPrice := sku.PriceAmount
		if promotionService != nil {
			_, discounted, err := promotionService.ApplyPromotion(&priceCarrier, item.Quantity)
			if err != nil {
				return nil, err
			}
			unitPrice = discounted
		}

		details = append(details, ItemDetail{
			ProductID:       item.ProductID,
			SKUID:           sku.ID,
			Quantity:        item.Quantity,
			FulfillmentType: fulfillmentType,
			UnitPrice:       unitPrice,
			OriginalPrice:   sku.PriceAmount,
			Currency:        currency,
			Product:         product,
			SKU:             sku,
		})
	}
	return details, nil
}

// UpsertItem 添加或更新购物车项
func (s *Service) UpsertItem(input UpsertItemInput) error {
	if input.UserID == 0 || input.ProductID == 0 || input.Quantity <= 0 {
		return contract.ErrInvalidItem
	}
	product, err := s.productRepo.GetByID(strconv.FormatUint(uint64(input.ProductID), 10))
	if err != nil {
		return err
	}
	if product == nil || !product.IsActive || strings.TrimSpace(product.FulfillmentType) == constants.FulfillmentTypeOrbitCard {
		return contract.ErrProductUnavailable
	}
	fulfillmentType := strings.TrimSpace(product.FulfillmentType)
	if fulfillmentType == "" {
		fulfillmentType = constants.FulfillmentTypeManual
	}
	direct := constants.IsDirectRechargeFulfillment(fulfillmentType)
	if direct {
		if product.IsMapped {
			return contract.ErrProductUnavailable
		}
		if input.SKUID == 0 {
			return contract.ErrSKURequired
		}
		if input.Quantity != 1 {
			return productdomain.ErrMaxPurchaseExceeded
		}
	} else if fulfillmentType != constants.FulfillmentTypeManual && fulfillmentType != constants.FulfillmentTypeAuto {
		return contract.ErrFulfillmentInvalid
	}
	if err := productdomain.ValidatePurchaseQuantity(product, input.Quantity); err != nil {
		return err
	}
	sku, err := resolveProductSKU(s.productSKURepo, product, input.SKUID)
	if err != nil {
		return err
	}

	if direct && (sku.ID != input.SKUID || !validRechargeSKU(fulfillmentType, sku)) {
		return contract.ErrSKUInvalid
	}
	if fulfillmentType == constants.FulfillmentTypeManual &&
		productdomain.ShouldEnforceManualSKUStock(product, sku) &&
		productdomain.ManualSKUAvailable(sku) < input.Quantity {
		return contract.ErrManualStockInsufficient
	}

	now := time.Now()
	item := &domain.Item{
		UserID:          input.UserID,
		ProductID:       input.ProductID,
		SKUID:           sku.ID,
		Quantity:        input.Quantity,
		FulfillmentType: fulfillmentType,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	return s.cartRepo.Upsert(item)
}

// RemoveItem 删除购物车项
func (s *Service) RemoveItem(userID, productID, skuID uint) error {
	if userID == 0 || productID == 0 {
		return contract.ErrInvalidItem
	}
	if skuID == 0 {
		return s.cartRepo.DeleteByUserAndProduct(userID, productID)
	}
	return s.cartRepo.DeleteByUserProductSKU(userID, productID, skuID)
}

// The cart holds a selection only. Checkout rechecks live availability and price.
func validRechargeSKU(kind string, sku *productdomain.ProductSKU) bool {
	if sku.DeletedAt != nil {
		return false
	}
	if kind == constants.FulfillmentTypeQuefaHosted {
		return sku.QuefaPriceValid()
	}
	_, _, valid := sku.DirectSelection()
	return valid && sku.DirectPriceValid()
}

func (s *Service) siteCurrency() string {
	if s == nil || s.currencyReader == nil {
		return constants.SiteCurrencyDefault
	}
	currency, err := s.currencyReader.GetSiteCurrency(constants.SiteCurrencyDefault)
	if err != nil || strings.TrimSpace(currency) == "" {
		return constants.SiteCurrencyDefault
	}
	return currency
}

func resolveProductSKU(repo contract.SKUReader, product *productdomain.Product, rawSKUID uint) (*productdomain.ProductSKU, error) {
	if product == nil || product.ID == 0 {
		return nil, contract.ErrProductUnavailable
	}
	if repo == nil {
		return nil, contract.ErrSKUInvalid
	}
	if rawSKUID > 0 {
		sku, err := repo.GetByID(rawSKUID)
		if err != nil {
			return nil, err
		}
		if sku == nil || sku.ProductID != product.ID || !sku.IsActive {
			return nil, contract.ErrSKUInvalid
		}
		return sku, nil
	}
	activeSKUs, err := repo.ListByProduct(product.ID, true)
	if err != nil {
		return nil, err
	}
	if len(activeSKUs) == 1 {
		return &activeSKUs[0], nil
	}
	if len(activeSKUs) == 0 {
		return nil, contract.ErrSKUInvalid
	}
	return nil, contract.ErrSKURequired
}
