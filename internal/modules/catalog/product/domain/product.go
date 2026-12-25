package productdomain

import (
	"strings"
	"time"

	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"
)

// SelfCheckConfig 控制直充商品详情页的「选规格自检」开关与弹窗交互方式。
type SelfCheckConfig struct {
	Enabled       bool   `json:"enabled"`
	Position      string `json:"position"`       // bottom | center | right | left
	TriggerMode   string `json:"trigger_mode"`   // manual | auto_once
	EntryPosition string `json:"entry_position"` // plan_header | bottom_actions
}

func DefaultSelfCheckConfig() SelfCheckConfig {
	return SelfCheckConfig{
		Enabled:       true,
		Position:      "bottom",
		TriggerMode:   "manual",
		EntryPosition: "plan_header",
	}
}

func NormalizeSelfCheckConfig(in *SelfCheckConfig) *SelfCheckConfig {
	if in == nil {
		return nil
	}
	out := DefaultSelfCheckConfig()
	out.Enabled = in.Enabled
	switch strings.ToLower(strings.TrimSpace(in.Position)) {
	case "bottom", "center", "right", "left":
		out.Position = strings.ToLower(strings.TrimSpace(in.Position))
	}
	switch strings.ToLower(strings.TrimSpace(in.TriggerMode)) {
	case "manual", "auto_once":
		out.TriggerMode = strings.ToLower(strings.TrimSpace(in.TriggerMode))
	}
	switch strings.ToLower(strings.TrimSpace(in.EntryPosition)) {
	case "plan_header", "bottom_actions":
		out.EntryPosition = strings.ToLower(strings.TrimSpace(in.EntryPosition))
	}
	return &out
}

// NormalizeDetailsDisplayMode 规范化商品说明与教程展示方式；空值表示跟随站点默认。
func NormalizeDetailsDisplayMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "right", "left", "bottom", "center", "expand", "inline":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

// NormalizePlanGroupTabStyle 规范化直充商品大类切换样式（如 ChatGPT 订阅 / Codex 点数）；空值默认 cards。
func NormalizePlanGroupTabStyle(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "cards", "segmented", "underline", "header_pill":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

const DefaultMobileCardTransition = "droplet_tension"

// NormalizeMobileCardTransition 规范化 Spotlight 移动端原始卡片压缩为顶部条时的过渡动画方案；空值默认 droplet_tension（方案 1）。
func NormalizeMobileCardTransition(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "droplet_tension", "droplet_ripple", "droplet_gooey", "standard":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

const (
	DefaultShowcaseSplitRatio = 42
	MinShowcaseSplitRatio     = 30
	MaxShowcaseSplitRatio     = 65

	DefaultStageFooterIntervalSeconds = 3
	MinStageFooterIntervalSeconds     = 1
	MaxStageFooterIntervalSeconds     = 30
)

// StageFooterConfig 控制 Spotlight 左侧舞台底部「3 步流程」与「商品标签」两栏的切换模式、延迟与动画效果。
type StageFooterConfig struct {
	Mode            string `json:"mode"`             // flip | slide | stacked
	IntervalSeconds int    `json:"interval_seconds"` // 1~30，默认 3
	FlipEffect      string `json:"flip_effect"`      // flip_up | flip_down | flip_card
	SlideEffect     string `json:"slide_effect"`     // slide_up | slide_down | slide_fade
}

func DefaultStageFooterConfig() StageFooterConfig {
	return StageFooterConfig{
		Mode:            "flip",
		IntervalSeconds: DefaultStageFooterIntervalSeconds,
		FlipEffect:      "flip_up",
		SlideEffect:     "slide_up",
	}
}

func NormalizeStageFooterConfig(in *StageFooterConfig) *StageFooterConfig {
	if in == nil {
		return nil
	}
	out := DefaultStageFooterConfig()
	switch strings.ToLower(strings.TrimSpace(in.Mode)) {
	case "flip", "slide", "stacked":
		out.Mode = strings.ToLower(strings.TrimSpace(in.Mode))
	}
	if in.IntervalSeconds > 0 {
		if in.IntervalSeconds < MinStageFooterIntervalSeconds {
			out.IntervalSeconds = MinStageFooterIntervalSeconds
		} else if in.IntervalSeconds > MaxStageFooterIntervalSeconds {
			out.IntervalSeconds = MaxStageFooterIntervalSeconds
		} else {
			out.IntervalSeconds = in.IntervalSeconds
		}
	}
	switch strings.ToLower(strings.TrimSpace(in.FlipEffect)) {
	case "flip_up", "flip_down", "flip_card":
		out.FlipEffect = strings.ToLower(strings.TrimSpace(in.FlipEffect))
	}
	switch strings.ToLower(strings.TrimSpace(in.SlideEffect)) {
	case "slide_up", "slide_down", "slide_fade":
		out.SlideEffect = strings.ToLower(strings.TrimSpace(in.SlideEffect))
	}
	return &out
}

// NormalizeShowcaseSplitRatio 规范化 Spotlight 首页左侧舞台占比（30~65）；0 表示沿用默认（42）。
func NormalizeShowcaseSplitRatio(raw int) int {
	if raw == 0 {
		return 0
	}
	if raw < MinShowcaseSplitRatio {
		return MinShowcaseSplitRatio
	}
	if raw > MaxShowcaseSplitRatio {
		return MaxShowcaseSplitRatio
	}
	return raw
}

// Product 商品表
type Product struct {
	QuefaPricing         *DirectPricing      `gorm:"serializer:json;type:json" json:"quefa_pricing,omitempty"`
	KafudaPricing        *DirectPricing      `gorm:"serializer:json;type:json" json:"kafuda_pricing,omitempty"`
	AvanfinityPricing    *DirectPricing      `gorm:"serializer:json;type:json" json:"avanfinity_pricing,omitempty"`
	OrbitCardPricing     *DirectPricing      `gorm:"serializer:json;type:json" json:"orbitcard_pricing,omitempty"`
	DirectSKUManualSort  bool                `gorm:"not null;default:false" json:"direct_sku_manual_sort,omitempty"`
	ID                   uint                `gorm:"primarykey" json:"id"`                                                // 主键
	CategoryID           uint                `gorm:"not null;index" json:"category_id"`                                   // 分类ID
	Slug                 string              `gorm:"uniqueIndex;not null" json:"slug"`                                    // 唯一标识
	SeoMetaJSON          jsonmap.JSON        `gorm:"type:json" json:"seo_meta"`                                           // SEO 元数据
	TitleJSON            jsonmap.JSON        `gorm:"type:json;not null" json:"title"`                                     // 多语言标题
	DescriptionJSON      jsonmap.JSON        `gorm:"type:json" json:"description"`                                        // 多语言描述
	ContentJSON          jsonmap.JSON        `gorm:"type:json" json:"content"`                                            // 多语言详情（Markdown）
	InstructionsJSON     jsonmap.JSON        `gorm:"type:json" json:"instructions"`                                       // 多语言交付后使用说明（仅订单详情可见）
	PriceAmount          money.Amount        `gorm:"type:decimal(20,2);not null;default:0" json:"price_amount"`           // 价格金额
	CostPriceAmount      money.Amount        `gorm:"type:decimal(20,2);not null;default:0" json:"cost_price_amount"`      // 成本价（取最低活跃SKU成本价）
	WholesalePrices      WholesalePriceTiers `gorm:"type:json" json:"wholesale_prices"`                                   // 批发价阶梯
	Images               jsonslice.Strings   `gorm:"type:json" json:"images"`                                             // 图片数组
	Tags                 jsonslice.Strings   `gorm:"type:json" json:"tags"`                                               // 标签数组
	PurchaseType         string              `gorm:"type:varchar(20);not null;default:'member'" json:"purchase_type"`     // 购买身份（guest/member）
	MinPurchaseQuantity  int                 `gorm:"not null;default:0" json:"min_purchase_quantity"`                     // 单次最小购买数量（0 表示不限制）
	MaxPurchaseQuantity  int                 `gorm:"not null;default:0" json:"max_purchase_quantity"`                     // 单次最大购买数量（0 表示不限制）
	StockDisplayMode     string              `gorm:"type:varchar(20);not null;default:'exact'" json:"stock_display_mode"` // 公开库存展示模式（exact/status/range/hidden）
	FulfillmentType      string              `gorm:"type:varchar(20);not null;default:'manual'" json:"fulfillment_type"`  // 交付类型（auto/manual）
	RoutePath            string              `gorm:"type:varchar(255);not null;default:''" json:"route_path"`             // 站内功能直达路径（如 /sms、/vcards；空表示普通商品）
	ManualFormSchemaJSON jsonmap.JSON        `gorm:"type:json" json:"manual_form_schema"`                                 // 人工交付表单 schema
	ManualStockTotal     int                 `gorm:"not null;default:0" json:"manual_stock_total"`                        // 手动剩余库存（-1 表示无限库存，>=0 表示当前可售数量）
	ManualStockLocked    int                 `gorm:"not null;default:0" json:"manual_stock_locked"`                       // 手动库存占用量（待支付）
	ManualStockSold      int                 `gorm:"not null;default:0" json:"manual_stock_sold"`                         // 手动库存已售量（支付成功后累加）
	PaymentChannelIDs    string              `gorm:"type:text" json:"payment_channel_ids"`                                // 允许的支付渠道ID（jsonmap.JSON数组字符串，空表示不限制）
	InvoiceEnabled       *bool               `gorm:"not null;default:true" json:"invoice_enabled"`                        // 指针区分创建时未指定和显式关闭
	AffiliateRatePercent *money.Amount       `gorm:"type:decimal(6,2)" json:"affiliate_rate_percent,omitempty"`           // 推广返利比例（%）：NULL 继承全站，0 表示不参与
	AutoStockAvailable   int64               `gorm:"-" json:"auto_stock_available"`                                       // 自动发货库存可用量（仅结构，不写入数据库）
	AutoStockTotal       int64               `gorm:"-" json:"auto_stock_total"`                                           // 自动发货库存总量（仅结构，不写入数据库）
	AutoStockLocked      int64               `gorm:"-" json:"auto_stock_locked"`                                          // 自动发货库存占用量（仅结构，不写入数据库）
	AutoStockSold        int64               `gorm:"-" json:"auto_stock_sold"`                                            // 自动发货库存已售量（仅结构，不写入数据库）
	IsMapped             bool                `gorm:"not null;default:false;index" json:"is_mapped"`                       // 是否为对接商品
	IsActive             bool                `gorm:"default:false;index" json:"is_active"`                                // 是否上架
	SortOrder            int                 `gorm:"default:0;index" json:"sort_order"`                                   // 排序权重
	CreatedAt            time.Time           `gorm:"index" json:"created_at"`                                             // 创建时间
	UpdatedAt            time.Time           `json:"updated_at"`                                                          // 更新时间
	DeletedAt            *time.Time          `gorm:"index" json:"-"`                                                      // 软删除时间

	ChatGPTBilling       *bool              `gorm:"column:chatgpt_billing_enabled;not null;default:true" json:"chatgpt_billing_enabled"`
	SelfCheckConfig      *SelfCheckConfig   `gorm:"column:self_check_config;serializer:json;type:json" json:"self_check_config,omitempty"`
	DetailsDisplayMode   string             `gorm:"column:details_display_mode;type:varchar(20);not null;default:''" json:"details_display_mode,omitempty"`
	PlanGroupTabStyle    string             `gorm:"column:plan_group_tab_style;type:varchar(24);not null;default:''" json:"plan_group_tab_style,omitempty"`
	ShowcaseSplitRatio   int                `gorm:"column:showcase_split_ratio;not null;default:0" json:"showcase_split_ratio,omitempty"`
	StageFooterConfig    *StageFooterConfig `gorm:"column:stage_footer_config;serializer:json;type:json" json:"stage_footer_config,omitempty"`
	MobileCardTransition string             `gorm:"column:mobile_card_transition;type:varchar(24);not null;default:''" json:"mobile_card_transition,omitempty"`

	InvoiceReissueEnabled           bool   `gorm:"not null;default:false" json:"invoice_reissue_enabled"`
	InvoiceReissuePaymentChannelIDs string `gorm:"type:text" json:"invoice_reissue_payment_channel_ids"`

	DeliveryUIModule string `gorm:"column:delivery_ui_module;type:varchar(48);not null;default:''" json:"delivery_ui_module"` // 空值跟随下单时的默认交付界面

	// 关联
	Category categorydomain.Category `gorm:"foreignKey:CategoryID" json:"category,omitempty"` // 分类信息
	SKUs     []ProductSKU            `gorm:"foreignKey:ProductID" json:"skus,omitempty"`      // SKU 列表
}

// TableName 指定表名
func (Product) TableName() string {
	return "products"
}

// AllowsInvoice 只判断商品限制，未指定时沿用站点开票规则。
func (p *Product) AllowsInvoice() bool {
	return p != nil && (p.InvoiceEnabled == nil || *p.InvoiceEnabled)
}

// AllowsChatGPTBilling 返回商品是否允许展示 ChatGPT 官方账单报销凭证入口（默认开启）。
func (p *Product) AllowsChatGPTBilling() bool {
	return p != nil && (p.ChatGPTBilling == nil || *p.ChatGPTBilling)
}

// EffectiveSelfCheckConfig 返回规范化后的商品选规格自检配置（未显式配置时默认开启底部弹出）。
func (p *Product) EffectiveSelfCheckConfig() SelfCheckConfig {
	if p == nil || p.SelfCheckConfig == nil {
		return DefaultSelfCheckConfig()
	}
	return *NormalizeSelfCheckConfig(p.SelfCheckConfig)
}

// EffectiveDetailsDisplayMode 返回规范化后的商品说明展示方式，空值表示跟随站点默认。
func (p *Product) EffectiveDetailsDisplayMode() string {
	if p == nil {
		return ""
	}
	return NormalizeDetailsDisplayMode(p.DetailsDisplayMode)
}

// EffectivePlanGroupTabStyle 返回规范化后的规格大类切换样式，未设置时默认 cards。
func (p *Product) EffectivePlanGroupTabStyle() string {
	if p == nil {
		return "cards"
	}
	if style := NormalizePlanGroupTabStyle(p.PlanGroupTabStyle); style != "" {
		return style
	}
	return "cards"
}

// EffectiveShowcaseSplitRatio 返回规范化后的 Spotlight 左侧卡片舞台宽度占比（%），未设置时默认 42。
func (p *Product) EffectiveShowcaseSplitRatio() int {
	if p == nil {
		return DefaultShowcaseSplitRatio
	}
	if ratio := NormalizeShowcaseSplitRatio(p.ShowcaseSplitRatio); ratio > 0 {
		return ratio
	}
	return DefaultShowcaseSplitRatio
}

// EffectiveStageFooterConfig 返回规范化后的 Spotlight 左侧底部两栏切换配置（默认 3 秒 3D 向上翻转）。
func (p *Product) EffectiveStageFooterConfig() StageFooterConfig {
	if p == nil || p.StageFooterConfig == nil {
		return DefaultStageFooterConfig()
	}
	return *NormalizeStageFooterConfig(p.StageFooterConfig)
}

// EffectiveMobileCardTransition 返回规范化后的移动端卡片压缩过渡动画方案，未设置时默认 droplet_tension（方案 1）。
func (p *Product) EffectiveMobileCardTransition() string {
	if p == nil {
		return DefaultMobileCardTransition
	}
	if mode := NormalizeMobileCardTransition(p.MobileCardTransition); mode != "" {
		return mode
	}
	return DefaultMobileCardTransition
}

func (p *Product) AllowsInvoiceReissue() bool {
	return p.AllowsInvoice() && p.InvoiceReissueEnabled
}

// InvoiceReissueChannels 仅在未指定补开渠道时沿用商品支付方式。
func (p *Product) InvoiceReissueChannels() []uint {
	if p.InvoiceReissuePaymentChannelIDs == "" {
		return DecodePaymentChannelIDs(p.PaymentChannelIDs)
	}
	return DecodePaymentChannelIDs(p.InvoiceReissuePaymentChannelIDs)
}
