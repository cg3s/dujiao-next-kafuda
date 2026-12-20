package gormstore

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	avanfinity "github.com/dujiao-next/internal/modules/avanfinity/contract"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	kafuda "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	orbitcard "github.com/dujiao-next/internal/modules/orbitcard/contract"
	quefa "github.com/dujiao-next/internal/modules/quefa/contract"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"

	"github.com/dujiao-next/internal/persistence/gormutil"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ProductStore 是 Catalog Product 端口的 GORM 实现。
type ProductStore struct {
	db *gorm.DB
}

var _ productcontract.Repository = (*ProductStore)(nil)

func NewProductStore(db *gorm.DB) *ProductStore {
	return &ProductStore{db: db}
}

// BindTx 将 Store 绑定到调用方事务，并仅暴露 Product 端口。
func (r *ProductStore) BindTx(tx *gorm.DB) productcontract.Repository {
	if tx == nil {
		return r
	}
	return NewProductStore(tx)
}

func (r *ProductStore) Transaction(fn func(tx *gorm.DB) error) error {
	if fn == nil {
		return nil
	}
	return r.db.Transaction(fn)
}

// CatalogTx shares the product write transaction with the OrbitCard pricing
// reader. Reject unbound stores so no snapshot can be read outside this write.
func (r *ProductStore) CatalogTx() any {
	if _, ok := r.db.Statement.ConnPool.(gorm.TxCommitter); !ok {
		return nil
	}
	return r.db
}

// List 商品列表
func (r *ProductStore) List(filter productcontract.ListFilter) ([]productdomain.Product, int64, error) {
	var products []productdomain.Product

	query := r.db.Model(&productdomain.Product{}).Where("products.deleted_at IS NULL")
	if filter.WithCategory {
		query = query.Preload("Category", "deleted_at IS NULL")
	}
	if filter.OnlyActive {
		query = query.Where("products.is_active = ?", true)
		query = query.Where("(products.fulfillment_type <> ? OR products.fulfillment_type IS NULL)", constants.FulfillmentTypeOrbitCard)
		query = query.Where("EXISTS (SELECT 1 FROM categories c WHERE c.id = products.category_id AND c.is_active = ? AND c.deleted_at IS NULL)", true)
		query = query.Preload("SKUs", func(db *gorm.DB) *gorm.DB {
			return db.Where("deleted_at IS NULL AND is_active = ?", true).Order("sort_order DESC, id ASC")
		})
	} else {
		query = query.Preload("SKUs", func(db *gorm.DB) *gorm.DB {
			return db.Where("deleted_at IS NULL").Order("sort_order DESC, id ASC")
		})
	}
	if len(filter.CategoryIDs) > 0 {
		query = query.Where("category_id IN ?", filter.CategoryIDs)
	} else if filter.CategoryID != "" {
		query = query.Where("category_id = ?", filter.CategoryID)
	}
	// 三态上架筛选：OnlyActive 已强制 is_active = true，此时不再叠加
	if filter.IsActive != nil && !filter.OnlyActive {
		query = query.Where("products.is_active = ?", *filter.IsActive)
	}
	if len(filter.ExcludeProductIDs) > 0 {
		query = query.Where("products.id NOT IN ?", filter.ExcludeProductIDs)
	}
	if fulfillmentType := strings.TrimSpace(filter.FulfillmentType); fulfillmentType != "" {
		query = query.Where("fulfillment_type = ?", fulfillmentType)
	}
	if filter.ExcludeFulfillmentType != "" {
		query = query.Where("products.fulfillment_type <> ?", filter.ExcludeFulfillmentType)
	}
	if len(filter.ExcludeFulfillmentTypes) > 0 {
		query = query.Where("(products.fulfillment_type NOT IN ? OR products.fulfillment_type IS NULL)", filter.ExcludeFulfillmentTypes)
	}
	if search := strings.TrimSpace(filter.Search); search != "" {
		like := "%" + search + "%"
		condition, argCount := gormutil.BuildLocalizedLikeCondition(r.db, []string{"slug"}, []string{"title_json", "description_json"})
		searchQuery := r.db.Where(condition, gormutil.RepeatLikeArgs(like, argCount)...)

		skuCondition, skuArgCount := gormutil.BuildLocalizedLikeCondition(r.db, []string{"ps.sku_code"}, nil)
		searchQuery = searchQuery.Or(
			"EXISTS (SELECT 1 FROM product_skus ps WHERE ps.product_id = products.id AND ps.deleted_at IS NULL AND ("+skuCondition+"))",
			gormutil.RepeatLikeArgs(like, skuArgCount)...,
		)

		if numericID, err := strconv.ParseUint(search, 10, 64); err == nil && numericID > 0 {
			searchQuery = searchQuery.Or("id = ?", uint(numericID))
		}
		query = query.Where(searchQuery)
	}

	if filter.UpdatedAfter != nil {
		// 库存变化落在 SKU（人工库存预占/售出）与卡密行上，不会改动商品行本身；
		// 下游增量同步依赖此过滤，需一并纳入，否则库存变化要等每日全量同步才可见。
		// 游标可能来自下游的本地时区（如 +08:00），而本库时间戳按 UTC 写入；
		// SQLite 按文本比较，不归一会把同一时刻的变化判成"更旧"而整批漏掉。
		after := filter.UpdatedAfter.UTC()
		query = query.Where("(products.updated_at > ? OR "+
			"EXISTS (SELECT 1 FROM product_skus ps WHERE ps.product_id = products.id AND ps.updated_at > ?) OR "+
			"EXISTS (SELECT 1 FROM card_secrets cs WHERE cs.product_id = products.id AND cs.updated_at > ?))",
			after, after, after)
	}

	stockStatus := strings.ToLower(strings.TrimSpace(filter.StockStatus))
	query = applyStockStatusFilter(query, stockStatus, filter.LowStockThreshold)
	if filter.HasWholesalePrices != nil {
		expr := gormutil.JSONArrayLengthExpr(r.db, "wholesale_prices")
		if *filter.HasWholesalePrices {
			query = query.Where(expr + " > 0")
		} else {
			query = query.Where(expr + " = 0")
		}
	}

	var total int64
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	query = gormutil.ApplyPagination(query, filter.Page, filter.PageSize)

	if err := query.Order("sort_order DESC, created_at DESC").Find(&products).Error; err != nil {
		return nil, 0, err
	}

	return products, total, nil
}

func applyStockStatusFilter(query *gorm.DB, status string, lowStockThreshold int) *gorm.DB {
	if query == nil || status == "" {
		return query
	}
	if lowStockThreshold < 0 {
		lowStockThreshold = 0
	}

	// manual 库存子查询
	const manualActiveSKUExists = "EXISTS (SELECT 1 FROM product_skus ps WHERE ps.product_id = products.id AND ps.is_active = true AND ps.deleted_at IS NULL)"
	const manualUnlimitedSKUExists = "EXISTS (SELECT 1 FROM product_skus ps WHERE ps.product_id = products.id AND ps.is_active = true AND ps.deleted_at IS NULL AND ps.manual_stock_total = -1)"
	const manualSKURemaining = "COALESCE((SELECT SUM(CASE WHEN ps.manual_stock_total > 0 THEN ps.manual_stock_total ELSE 0 END) FROM product_skus ps WHERE ps.product_id = products.id AND ps.is_active = true AND ps.deleted_at IS NULL), 0)"

	// auto 库存子查询（可用卡密数）
	const autoStockCount = "COALESCE((SELECT COUNT(*) FROM card_secrets cs WHERE cs.product_id = products.id AND cs.status = 'available' AND cs.deleted_at IS NULL), 0)"

	// upstream 库存子查询（通过 product_mappings + sku_mappings）
	const upstreamUnlimitedExists = "EXISTS (SELECT 1 FROM product_mappings pm JOIN sku_mappings sm ON sm.product_mapping_id = pm.id AND sm.deleted_at IS NULL WHERE pm.local_product_id = products.id AND pm.deleted_at IS NULL AND sm.upstream_stock = -1)"
	const upstreamStockSum = "COALESCE((SELECT SUM(CASE WHEN sm.upstream_stock > 0 THEN sm.upstream_stock ELSE 0 END) FROM product_mappings pm JOIN sku_mappings sm ON sm.product_mapping_id = pm.id AND sm.deleted_at IS NULL WHERE pm.local_product_id = products.id AND pm.deleted_at IS NULL), 0)"

	switch status {
	case "low":
		// manual: 非无限且剩余 <= 0 | auto: 可用卡密位于 [0, 低库存阈值] | upstream: 非无限且库存和 = 0
		condition := fmt.Sprintf("("+
			"(fulfillment_type = 'manual' AND (((%s) AND NOT (%s) AND (%s) <= 0) OR (NOT (%s) AND manual_stock_total = 0)))"+
			" OR (fulfillment_type = 'auto' AND (%s) >= 0 AND (%s) <= ?)"+
			" OR (fulfillment_type = 'upstream' AND NOT (%s) AND (%s) = 0)"+
			")",
			manualActiveSKUExists, manualUnlimitedSKUExists, manualSKURemaining, manualActiveSKUExists,
			autoStockCount, autoStockCount,
			upstreamUnlimitedExists, upstreamStockSum,
		)
		return query.Where(condition, lowStockThreshold)
	case "normal":
		// manual: 非无限且剩余 > 0 | auto: 可用卡密 > 低库存阈值 | upstream: 非无限且库存和 > 0
		condition := fmt.Sprintf("("+
			"(fulfillment_type = 'manual' AND (((%s) AND NOT (%s) AND (%s) > 0) OR (NOT (%s) AND manual_stock_total > 0)))"+
			" OR (fulfillment_type = 'auto' AND (%s) > ?)"+
			" OR (fulfillment_type = 'upstream' AND NOT (%s) AND (%s) > 0)"+
			")",
			manualActiveSKUExists, manualUnlimitedSKUExists, manualSKURemaining, manualActiveSKUExists,
			autoStockCount,
			upstreamUnlimitedExists, upstreamStockSum,
		)
		return query.Where(condition, lowStockThreshold)
	case "unlimited":
		// manual: 有无限 SKU | upstream: 有无限库存的映射
		condition := fmt.Sprintf("("+
			"(fulfillment_type = 'manual' AND ((%s) OR (NOT (%s) AND manual_stock_total = -1)))"+
			" OR (fulfillment_type = 'upstream' AND (%s))"+
			")",
			manualUnlimitedSKUExists, manualActiveSKUExists,
			upstreamUnlimitedExists,
		)
		return query.Where(condition)
	default:
		return query
	}
}

// GetBySlug 根据 slug 获取商品
func (r *ProductStore) GetBySlug(slug string, onlyActive bool) (*productdomain.Product, error) {
	query := r.db.Preload("Category", "deleted_at IS NULL").Where("products.deleted_at IS NULL AND products.slug = ?", slug)
	if onlyActive {
		query = query.Where("products.is_active = ?", true)
		query = query.Where("(products.fulfillment_type <> ? OR products.fulfillment_type IS NULL)", constants.FulfillmentTypeOrbitCard)
		query = query.Where("EXISTS (SELECT 1 FROM categories c WHERE c.id = products.category_id AND c.is_active = ? AND c.deleted_at IS NULL)", true)
		query = query.Preload("SKUs", func(db *gorm.DB) *gorm.DB {
			return db.Where("deleted_at IS NULL AND is_active = ?", true).Order("sort_order DESC, id ASC")
		})
	} else {
		query = query.Preload("SKUs", func(db *gorm.DB) *gorm.DB {
			return db.Where("deleted_at IS NULL").Order("sort_order DESC, id ASC")
		})
	}

	var product productdomain.Product
	if err := query.First(&product).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &product, nil
}

// GetByID 根据 ID 获取商品
func (r *ProductStore) GetByID(id string) (*productdomain.Product, error) {
	pk, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return nil, nil
	}
	var product productdomain.Product
	if err := r.db.Preload("Category", "deleted_at IS NULL").
		Preload("SKUs", func(db *gorm.DB) *gorm.DB {
			return db.Where("deleted_at IS NULL AND is_active = ?", true).Order("sort_order DESC, id ASC")
		}).
		Where("products.deleted_at IS NULL").
		First(&product, pk).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &product, nil
}

// GetAdminByID 根据 ID 获取后台商品详情，包含全部 SKU
func (r *ProductStore) GetAdminByID(id string) (*productdomain.Product, error) {
	pk, err := strconv.ParseUint(id, 10, 64)
	if err != nil {
		return nil, nil
	}
	var product productdomain.Product
	if err := r.db.Preload("Category", "deleted_at IS NULL").
		Preload("SKUs", func(db *gorm.DB) *gorm.DB {
			return db.Where("deleted_at IS NULL").Order("sort_order DESC, id ASC")
		}).
		Where("products.deleted_at IS NULL").
		First(&product, pk).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &product, nil
}

// ListByIDs 批量获取商品
func (r *ProductStore) ListByIDs(ids []uint) ([]productdomain.Product, error) {
	if len(ids) == 0 {
		return []productdomain.Product{}, nil
	}
	var products []productdomain.Product
	if err := r.db.Where("deleted_at IS NULL AND id IN ?", ids).Find(&products).Error; err != nil {
		return nil, err
	}
	return products, nil
}

// LockByIDs must be called on a transaction-bound store. Stable ordering keeps
// multi-product checkout locks consistent with product configuration writes.
func (r *ProductStore) LockByIDs(ids []uint) error {
	if len(ids) == 0 {
		return nil
	}
	var rows []productdomain.Product
	return r.db.Select("id").Where("deleted_at IS NULL AND id IN ?", ids).
		Order("id ASC").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&rows).Error
}

// Create 创建商品
func (r *ProductStore) Create(product *productdomain.Product) error {
	return r.db.Create(product).Error
}

// Update 更新商品自身字段。
//
// 不级联保存关联：调用方拿到的 product 往往带着读取时预加载的 Category/SKUs 快照，
// 而 SKU 删除是硬删除，级联 upsert 会把已删除的规格按原 ID 重新插回（issue #344）。
// SKU 一律由 SKURepository 独占管理。
func (r *ProductStore) Update(product *productdomain.Product) error {
	return r.db.Omit(clause.Associations).Save(product).Error
}

// QuickUpdate 快速更新商品指定字段
func (r *ProductStore) QuickUpdate(id string, fields map[string]interface{}) error {
	query := r.db.Model(&productdomain.Product{}).Where("id = ? AND deleted_at IS NULL", id)
	var directUpdateErr error
	if value, ok := fields["stock_display_mode"]; ok && value != constants.ProductStockDisplayHidden {
		directUpdateErr = productcontract.ErrProductStockDisplayInvalid
	}
	if directUpdateErr != nil {
		// A product can switch to Direct/Quefa after the caller's preflight read.
		query = query.Where("(fulfillment_type NOT IN ? OR fulfillment_type IS NULL)", []string{constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeAvanfinity, constants.FulfillmentTypeQuefaHosted, constants.FulfillmentTypeOrbitCard})
	} else if fields["is_active"] == true {
		// Repeat the activation guard at write time for concurrent type changes.
		query = query.Where("(fulfillment_type <> ? OR fulfillment_type IS NULL)", constants.FulfillmentTypeOrbitCard)
		directUpdateErr = productcontract.ErrOrbitCardSalesLocked
	}
	result := query.Updates(fields)
	if result.Error != nil || result.RowsAffected > 0 || directUpdateErr == nil {
		return result.Error
	}
	var count int64
	if err := r.db.Model(&productdomain.Product{}).Where("id = ? AND deleted_at IS NULL", id).Count(&count).Error; err != nil {
		return err
	}
	if count == 0 {
		return productcontract.ErrNotFound
	}
	return directUpdateErr
}

// Delete 删除商品
func (r *ProductStore) Delete(id string) error {
	return r.db.Model(&productdomain.Product{}).Where("id = ? AND deleted_at IS NULL", id).Update("deleted_at", time.Now()).Error
}

// CountBySlug 统计 slug 数量（含软删除记录：products.slug 唯一索引同样约束已删除商品）
func (r *ProductStore) CountBySlug(slug string, excludeID *string) (int64, error) {
	var count int64
	query := r.db.Model(&productdomain.Product{}).Where("slug = ?", slug)
	if excludeID != nil {
		query = query.Where("id != ?", *excludeID)
	}
	if err := query.Count(&count).Error; err != nil {
		return 0, err
	}
	return count, nil
}

// ReserveManualStock 预占手动库存
func (r *ProductStore) ReserveManualStock(productID uint, quantity int) (int64, error) {
	return gormutil.ReserveManualStock(r.db, &productdomain.Product{}, productID, quantity)
}

// ReleaseManualStock 释放手动库存占用
func (r *ProductStore) ReleaseManualStock(productID uint, quantity int) (int64, error) {
	return gormutil.ReleaseManualStock(r.db, &productdomain.Product{}, productID, quantity)
}

// ConsumeManualStock 消耗手动库存（支付成功后占用转已售）
func (r *ProductStore) ConsumeManualStock(productID uint, quantity int) (int64, error) {
	return gormutil.ConsumeManualStock(r.db, &productdomain.Product{}, productID, quantity)
}

type directPriceUpdate struct {
	catalogRevision uint64
	sale, cost      decimal.Decimal
	paymentEstimate money.Amount
}

// RefreshQuefaPrices runs in the same transaction as the catalog snapshot.
func RefreshQuefaPrices(tx *gorm.DB, prices map[string]quefa.CatalogPrice) error {
	products, err := lockDirectProducts(tx, constants.FulfillmentTypeQuefaHosted)
	if err != nil {
		return err
	}
	return refreshDirectPrices(tx, products, func(product productdomain.Product, sku productdomain.ProductSKU) (directPriceUpdate, bool) {
		quote, ok := prices[strings.ToLower(sku.QuefaProductCode())]
		if !ok || !quote.Supply.IsPositive() {
			return directPriceUpdate{}, false
		}
		sale := product.QuefaPricing.Price(quote.Supply, quote.Minimum, sku.DirectMarkupPercent)
		return directPriceUpdate{sale: sale, cost: quote.Supply}, true
	})
}

var ErrKafudaPriceProductsChanged = errors.New("kafuda products changed while locking catalog")

// PrepareKafudaPriceRefresh locks product rows before the catalog, as checkout
// and product edits do. A product created while acquiring the catalog lock
// requires a retry so the new SKU is priced against this snapshot as well.
func PrepareKafudaPriceRefresh(tx *gorm.DB) (func([]kafuda.SKUOption) error, error) {
	products, err := lockDirectProducts(tx, constants.FulfillmentTypeKafudaGPT)
	if err != nil {
		return nil, err
	}
	return func(options []kafuda.SKUOption) error {
		var count int64
		if err := tx.Model(&productdomain.Product{}).Where("fulfillment_type = ? AND deleted_at IS NULL", constants.FulfillmentTypeKafudaGPT).Count(&count).Error; err != nil {
			return err
		}
		if count != int64(len(products)) {
			return ErrKafudaPriceProductsChanged
		}
		costs := kafuda.CatalogCostsCNY(options)
		breakdowns := make(map[string]*money.CostBreakdown, len(costs))
		for _, option := range options {
			breakdowns[kafuda.OptionKey(option.Plan, option.Country)] = option.CostBreakdown
		}
		return refreshDirectPrices(tx, products, func(product productdomain.Product, sku productdomain.ProductSKU) (directPriceUpdate, bool) {
			plan, country, valid := sku.DirectSelection()
			key := kafuda.OptionKey(plan, country)
			cost, ok := costs[key]
			if !valid || !ok {
				return directPriceUpdate{}, false
			}
			sale := product.KafudaPricing.Price(cost, decimal.Zero, sku.DirectMarkupPercent)
			return directPriceUpdate{sale: sale, cost: cost, paymentEstimate: breakdowns[key].PaymentEstimate(cost)}, true
		})
	}, nil
}

var ErrAvanfinityPriceProductsChanged = errors.New("avanfinity products changed while locking catalog")

// PrepareAvanfinityPriceRefresh locks Avanfinity product rows before the catalog,
// matching checkout and product edit lock order.
func PrepareAvanfinityPriceRefresh(tx *gorm.DB) (func([]avanfinity.SKUOption) error, error) {
	products, err := lockDirectProducts(tx, constants.FulfillmentTypeAvanfinity)
	if err != nil {
		return nil, err
	}
	return func(options []avanfinity.SKUOption) error {
		var count int64
		if err := tx.Model(&productdomain.Product{}).Where("fulfillment_type = ? AND deleted_at IS NULL", constants.FulfillmentTypeAvanfinity).Count(&count).Error; err != nil {
			return err
		}
		if count != int64(len(products)) {
			return ErrAvanfinityPriceProductsChanged
		}
		costs := avanfinity.CatalogCostsCNY(options)
		breakdowns := make(map[string]*money.CostBreakdown, len(costs))
		for _, option := range options {
			breakdowns[avanfinity.OptionKey(option.Plan, option.Country)] = option.CostBreakdown
		}
		return refreshDirectPrices(tx, products, func(product productdomain.Product, sku productdomain.ProductSKU) (directPriceUpdate, bool) {
			plan, country, valid := sku.DirectSelection()
			key := avanfinity.OptionKey(plan, country)
			cost, ok := costs[key]
			if !valid || !ok {
				return directPriceUpdate{}, false
			}
			sale := product.AvanfinityPricing.Price(cost, decimal.Zero, sku.DirectMarkupPercent)
			return directPriceUpdate{sale: sale, cost: cost, paymentEstimate: breakdowns[key].PaymentEstimate(cost)}, true
		})
	}, nil
}

var ErrOrbitCardPriceProductsChanged = errors.New("orbitcard products changed while locking catalog")

// PrepareOrbitCardPriceRefresh locks products before the supplier snapshot.
// Missing prices preserve the last stored cost and sale, including manual SKU markup.
func PrepareOrbitCardPriceRefresh(tx *gorm.DB) (func([]orbitcard.SKUOption) error, error) {
	products, err := lockDirectProducts(tx, constants.FulfillmentTypeOrbitCard)
	if err != nil {
		return nil, err
	}
	return func(options []orbitcard.SKUOption) error {
		var count int64
		if err := tx.Model(&productdomain.Product{}).Where("fulfillment_type = ? AND deleted_at IS NULL", constants.FulfillmentTypeOrbitCard).Count(&count).Error; err != nil {
			return err
		}
		if count != int64(len(products)) {
			return ErrOrbitCardPriceProductsChanged
		}
		costs := orbitcard.CatalogCostsCNY(options)
		selected := make(map[string]orbitcard.SKUOption, len(options))
		for _, option := range options {
			selected[orbitcard.OptionKey(option.Plan, option.Country)] = option
		}
		return refreshDirectPrices(tx, products, func(product productdomain.Product, sku productdomain.ProductSKU) (directPriceUpdate, bool) {
			plan, country, valid := sku.DirectSelection()
			key := orbitcard.OptionKey(plan, country)
			cost, ok := costs[key]
			if !valid || !ok {
				return directPriceUpdate{}, false
			}
			sale := product.OrbitCardPricing.Price(cost, decimal.Zero, sku.DirectMarkupPercent)
			option := selected[key]
			return directPriceUpdate{sale: sale, cost: cost, paymentEstimate: option.CostBreakdown.PaymentEstimate(cost), catalogRevision: option.CatalogRevision}, true
		})
	}, nil
}

func lockDirectProducts(tx *gorm.DB, fulfillmentType string) ([]productdomain.Product, error) {
	var products []productdomain.Product
	err := tx.Where("fulfillment_type = ? AND deleted_at IS NULL", fulfillmentType).
		Order("id").Clauses(clause.Locking{Strength: "UPDATE"}).Find(&products).Error
	return products, err
}

func refreshDirectPrices(tx *gorm.DB, products []productdomain.Product, priceFor func(productdomain.Product, productdomain.ProductSKU) (directPriceUpdate, bool)) error {
	skuStore := NewSKUStore(tx)
	for _, product := range products {
		skus, err := skuStore.ListByProduct(product.ID, false)
		if err != nil {
			return err
		}
		minPrice, minCost := decimal.Zero, decimal.Zero
		refreshCost := false
		for _, sku := range skus {
			price, cost := sku.PriceAmount.Decimal, sku.CostPriceAmount.Decimal
			if next, ok := priceFor(product, sku); ok {
				changes := map[string]any{}
				if !next.sale.Equal(price) {
					price = next.sale
					changes["price_amount"] = money.FromDecimal(price)
				}
				// A confirmed OrbitCard price advances the binding even on an
				// unchanged quote. Missing quotes never advance its revision.
				if next.catalogRevision > 0 && sku.DirectCatalogRevision != next.catalogRevision {
					changes["direct_catalog_revision"] = next.catalogRevision
				}
				// The sale rounds up to yuan, so the cost can change independently.
				refreshCost = refreshCost || sku.IsActive
				if !next.cost.Equal(cost) {
					cost = next.cost
					changes["cost_price_amount"] = money.FromDecimal(cost)
				}
				if product.FulfillmentType == constants.FulfillmentTypeKafudaGPT || product.FulfillmentType == constants.FulfillmentTypeAvanfinity || product.FulfillmentType == constants.FulfillmentTypeOrbitCard {
					if !sku.DirectCostConfigured {
						changes["direct_cost_configured"] = true
					}
					if !sku.DirectPaymentEstimate.Equal(next.paymentEstimate.Decimal) {
						changes["direct_payment_estimate"] = next.paymentEstimate
					}
				}
				if len(changes) > 0 {
					if err := tx.Model(&sku).Updates(changes).Error; err != nil {
						return err
					}
				}
			}
			if !sku.IsActive {
				continue
			}
			if price.IsPositive() && (minPrice.IsZero() || price.LessThan(minPrice)) {
				minPrice = price
			}
			if cost.IsPositive() && (minCost.IsZero() || cost.LessThan(minCost)) {
				minCost = cost
			}
		}
		changes := map[string]any{}
		if !minPrice.Equal(product.PriceAmount.Decimal) {
			changes["price_amount"] = money.FromDecimal(minPrice)
		}
		if refreshCost && !minCost.Equal(product.CostPriceAmount.Decimal) {
			changes["cost_price_amount"] = money.FromDecimal(minCost)
		}
		if len(changes) > 0 {
			if err := tx.Model(&product).Updates(changes).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
