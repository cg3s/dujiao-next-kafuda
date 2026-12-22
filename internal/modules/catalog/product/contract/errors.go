package productcontract

import "errors"

// 商品查询、后台与写入用例共享的稳定错误 identity。
var (
	ErrNotFound                     = errors.New("not found")
	ErrSlugExists                   = errors.New("slug exists")
	ErrProductCategoryInvalid       = errors.New("product category invalid")
	ErrReissueChannelInvalid        = errors.New("invalid invoice reissue payment channel")
	ErrProductPriceInvalid          = errors.New("product price invalid")
	ErrProductPurchaseInvalid       = errors.New("product purchase invalid")
	ErrProductPurchaseLimitInvalid  = errors.New("product purchase limit invalid")
	ErrProductStockDisplayInvalid   = errors.New("product stock display invalid")
	ErrProductRoutePathInvalid      = errors.New("product route path invalid")
	ErrFulfillmentInvalid           = errors.New("fulfillment invalid")
	ErrOrbitCardSalesLocked         = errors.New("orbitcard sales locked")
	ErrManualStockInvalid           = errors.New("manual stock invalid")
	ErrProductSKUInvalid            = errors.New("product sku invalid")
	ErrProductAffiliateRateInvalid  = errors.New("product affiliate rate invalid")
	ErrProductSKUHasCardSecretStock = errors.New("product sku has card secret stock")
	ErrManualStockReserved          = errors.New("product has reserved manual stock")
	ErrProductHasStock              = errors.New("product has stock")
	ErrProductHasOrderRecord        = errors.New("product has order record")
	ErrResellerProductNotListed     = errors.New("reseller product not listed")
)
