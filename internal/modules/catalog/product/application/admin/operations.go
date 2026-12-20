package productadmin

import (
	"strconv"

	"github.com/dujiao-next/internal/constants"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
)

// Delete 删除商品，并在确认无库存和成交记录后级联清理关联数据。
func (s *AdminService) Delete(id string) error {
	product, err := s.products.GetByID(id)
	if err != nil {
		return err
	}
	if product == nil {
		return productcontract.ErrNotFound
	}

	// 预检仅用于尽早返回；事务内还要使用绑定仓储重新检查。
	available, err := s.cardSecrets.CountAvailable(product.ID, 0)
	if err != nil {
		return err
	}
	if available > 0 {
		return productcontract.ErrProductHasStock
	}
	reserved, err := s.cardSecrets.CountReserved(product.ID, 0)
	if err != nil {
		return err
	}
	if reserved > 0 {
		return productcontract.ErrProductHasStock
	}

	orderCount, err := s.orders.CountOrderItemsByProduct(product.ID)
	if err != nil {
		return err
	}
	if orderCount > 0 {
		return productcontract.ErrProductHasOrderRecord
	}

	return s.transactions.WithinTransaction(func(repositories DeleteRepositories) error {
		if err := repositories.Products.LockByIDs([]uint{product.ID}); err != nil {
			return err
		}
		current, err := repositories.Products.GetByID(id)
		if err != nil {
			return err
		}
		if current == nil {
			return productcontract.ErrNotFound
		}
		available, err := repositories.CardSecrets.CountAvailable(product.ID, 0)
		if err != nil {
			return err
		}
		reserved, err := repositories.CardSecrets.CountReserved(product.ID, 0)
		if err != nil {
			return err
		}
		if available > 0 || reserved > 0 {
			return productcontract.ErrProductHasStock
		}
		if repositories.Orders == nil {
			return productcontract.ErrProductHasOrderRecord
		}
		count, err := repositories.Orders.CountOrderItemsByProduct(product.ID)
		if err != nil {
			return err
		}
		if count > 0 {
			return productcontract.ErrProductHasOrderRecord
		}
		if err := repositories.CardSecrets.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.CardSecretBatches.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.SKUs.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.MemberLevelPrices.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.UserPrices.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.Carts.DeleteByProduct(product.ID); err != nil {
			return err
		}
		if err := repositories.ProductMappings.DeleteByLocalProduct(product.ID); err != nil {
			return err
		}
		return repositories.Products.Delete(id)
	})
}

// QuickUpdate 快速更新商品部分字段（如 is_active、sort_order）。
func (s *AdminService) QuickUpdate(id string, fields map[string]interface{}) (*productdomain.Product, error) {
	product, err := s.products.GetByID(id)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, productcontract.ErrNotFound
	}
	if isActivatingProduct(fields) {
		if product.FulfillmentType == constants.FulfillmentTypeOrbitCard {
			return nil, productcontract.ErrOrbitCardSalesLocked
		}
		categoryID := product.CategoryID
		if rawCategoryID, ok := fields["category_id"]; ok {
			parsedCategoryID, parseErr := categoryIDFromValue(rawCategoryID, productcontract.ErrProductCategoryInvalid)
			if parseErr != nil {
				return nil, parseErr
			}
			categoryID = parsedCategoryID
		}
		if err := validateActivationCategory(s.categories, categoryID, productcontract.ErrProductCategoryInvalid); err != nil {
			return nil, err
		}
	}
	if err := s.products.QuickUpdate(id, fields); err != nil {
		return nil, err
	}
	return s.products.GetByID(id)
}

// UpdateWholesalePrices 更新商品批发价阶梯，不修改商品其他字段。
func (s *AdminService) UpdateWholesalePrices(id string, inputs []productdomain.WholesalePriceInput) (*productdomain.Product, error) {
	product, err := s.products.GetAdminByID(id)
	if err != nil {
		return nil, err
	}
	if product == nil {
		return nil, productcontract.ErrNotFound
	}

	wholesalePrices, err := productdomain.NormalizeWholesalePricesForSKUs(inputs, product.SKUs)
	if err != nil {
		return nil, err
	}
	if err := s.products.QuickUpdate(id, map[string]interface{}{"wholesale_prices": wholesalePrices}); err != nil {
		return nil, err
	}
	return s.products.GetAdminByID(id)
}

func isActivatingProduct(fields map[string]interface{}) bool {
	raw, ok := fields["is_active"]
	if !ok {
		return false
	}
	value, ok := raw.(bool)
	return ok && value
}

func categoryIDFromValue(value interface{}, invalidError error) (uint, error) {
	switch typed := value.(type) {
	case uint:
		return typed, nil
	case uint64:
		return uint(typed), nil
	case uint32:
		return uint(typed), nil
	case int:
		if typed < 0 {
			return 0, invalidError
		}
		return uint(typed), nil
	case int64:
		if typed < 0 {
			return 0, invalidError
		}
		return uint(typed), nil
	case int32:
		if typed < 0 {
			return 0, invalidError
		}
		return uint(typed), nil
	case float64:
		if typed < 0 || typed != float64(uint(typed)) {
			return 0, invalidError
		}
		return uint(typed), nil
	default:
		return 0, invalidError
	}
}

func validateActivationCategory(categoryRepo CategoryRepository, categoryID uint, invalidError error) error {
	if categoryID == 0 || categoryRepo == nil {
		return invalidError
	}

	categoryIDText := strconv.FormatUint(uint64(categoryID), 10)
	category, err := categoryRepo.GetByID(categoryIDText)
	if err != nil {
		return err
	}
	if category == nil || !category.IsActive {
		return invalidError
	}

	childCount, err := categoryRepo.CountChildren(categoryIDText)
	if err != nil {
		return err
	}
	if childCount > 0 {
		return invalidError
	}
	return nil
}
