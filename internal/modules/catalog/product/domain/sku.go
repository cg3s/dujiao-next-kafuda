package productdomain

import (
	"strings"
	"time"

	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
)

const (
	// DefaultSKUCode 历史单规格商品迁移时使用的默认 SKU 编码
	DefaultSKUCode = "DEFAULT"
)

// ProductSKU 商品 SKU 表（v1：价格+库存维度）
type ProductSKU struct {
	DirectMarkupPercent   *decimal.Decimal `gorm:"type:decimal(10,2)" json:"direct_markup_percent,omitempty"`
	DirectCatalogRevision uint64           `gorm:"not null;default:0" json:"direct_catalog_revision,omitempty"`
	ID                    uint             `gorm:"primarykey" json:"id"`                                                                       // 主键
	ProductID             uint             `gorm:"not null;index;uniqueIndex:idx_product_sku_code" json:"product_id"`                          // 商品ID
	SKUCode               string           `gorm:"column:sku_code;type:varchar(64);not null;uniqueIndex:idx_product_sku_code" json:"sku_code"` // SKU编码（同商品内唯一）
	SpecValuesJSON        jsonmap.JSON     `gorm:"type:json" json:"spec_values"`                                                               // 规格值（如颜色/版本）
	PriceAmount           money.Amount     `gorm:"type:decimal(20,2);not null;default:0" json:"price_amount"`                                  // SKU价格
	CostPriceAmount       money.Amount     `gorm:"type:decimal(20,2);not null;default:0" json:"cost_price_amount"`                             // 成本价
	DirectCostConfigured  bool             `gorm:"not null;default:false" json:"direct_cost_configured,omitempty"`                             // 直充成本已从目录同步或由管理员确认
	DirectPaymentEstimate money.Amount     `gorm:"type:decimal(20,2);not null;default:0" json:"-"`                                             // 直充定价中的预估付款手续费，订单核算另计实际渠道费
	ManualStockTotal      int              `gorm:"not null;default:0" json:"manual_stock_total"`                                               // 手动剩余库存（-1 表示无限库存，>=0 表示当前可售数量）
	ManualStockLocked     int              `gorm:"not null;default:0" json:"manual_stock_locked"`                                              // 手动库存占用量（待支付）
	ManualStockSold       int              `gorm:"not null;default:0" json:"manual_stock_sold"`                                                // 手动库存已售量（支付成功后累加）
	AutoStockAvailable    int64            `gorm:"-" json:"auto_stock_available"`                                                              // 自动发货库存可用量（仅结构，不写入数据库）
	AutoStockTotal        int64            `gorm:"-" json:"auto_stock_total"`                                                                  // 自动发货库存总量（仅结构，不写入数据库）
	AutoStockLocked       int64            `gorm:"-" json:"auto_stock_locked"`                                                                 // 自动发货库存占用量（仅结构，不写入数据库）
	AutoStockSold         int64            `gorm:"-" json:"auto_stock_sold"`                                                                   // 自动发货库存已售量（仅结构，不写入数据库）
	UpstreamStock         int              `gorm:"-" json:"upstream_stock"`                                                                    // 上游库存（-1=无限, 0=售罄, >0=有货；仅结构，不写入数据库）
	AffiliateRatePercent  *money.Amount    `gorm:"type:decimal(6,2)" json:"affiliate_rate_percent,omitempty"`                                  // 推广返利比例（%）：NULL 继承商品/全站，0 表示不参与
	IsActive              bool             `gorm:"default:true;index" json:"is_active"`                                                        // 是否启用
	SortOrder             int              `gorm:"default:0;index" json:"sort_order"`                                                          // 排序权重
	CreatedAt             time.Time        `gorm:"index" json:"created_at"`                                                                    // 创建时间
	UpdatedAt             time.Time        `gorm:"index" json:"updated_at"`                                                                    // 更新时间
	DeletedAt             *time.Time       `gorm:"index" json:"-"`                                                                             // 软删除时间

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"` // 关联商品
}

// TableName 指定表名
func (ProductSKU) TableName() string {
	return "product_skus"
}

func (sku ProductSKU) DirectPriceValid() bool {
	return sku.DirectCostConfigured && sku.PriceAmount.Decimal.Round(2).IsPositive() && !sku.CostPriceAmount.IsNegative()
}

func (sku ProductSKU) DirectSelection() (plan, country string, valid bool) {
	plan, _ = sku.SpecValuesJSON["plan"].(string)
	country, _ = sku.SpecValuesJSON["country"].(string)
	plan = strings.TrimSpace(plan)
	country = strings.TrimSpace(country)
	return plan, country, plan != "" && country != "" && strings.TrimSpace(sku.SKUCode) != ""
}

// DirectPublicSpecValues returns the buyer-safe spec_values for a direct SKU:
// plan, country, and optional localized spec display names.
func (sku ProductSKU) DirectPublicSpecValues() jsonmap.JSON {
	plan, country, valid := sku.DirectSelection()
	if !valid {
		return nil
	}
	out := jsonmap.JSON{"plan": plan, "country": country}
	for _, lang := range []string{"zh-CN", "zh-TW", "en-US"} {
		if text, ok := sku.SpecValuesJSON[lang].(string); ok {
			if trimmed := strings.TrimSpace(text); trimmed != "" {
				out[lang] = trimmed
			}
		}
	}
	return out
}

// QuefaProductCode resolves the bound Quefa product_code from spec_values or fallback sku_code.
func (sku ProductSKU) QuefaProductCode() string {
	if sku.SpecValuesJSON != nil {
		if raw, ok := sku.SpecValuesJSON["product_code"].(string); ok {
			if code := strings.TrimSpace(raw); code != "" {
				return code
			}
		}
	}
	return strings.TrimSpace(sku.SKUCode)
}

// QuefaPriceValid reports whether a Quefa SKU has a positive sale price and non-negative cost.
func (sku ProductSKU) QuefaPriceValid() bool {
	return sku.PriceAmount.Decimal.Round(2).IsPositive() && !sku.CostPriceAmount.IsNegative() && sku.QuefaProductCode() != ""
}
