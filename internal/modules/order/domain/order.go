package domain

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/money"
)

// PurchaseUserID preserves the original buyer identity for spending and
// refund accounting. UserID is the current owner and governs order access.
func (o Order) PurchaseUserID() uint {
	if o.GuestClaimedAt != nil {
		return 0
	}
	return o.UserID
}

// CanClaimGuestOrder 仅允许已支付且不在退款处理中的主单变更归属。
func (o Order) CanClaimGuestOrder() bool {
	if o.UserID != 0 || o.GuestClaimedAt != nil || o.ParentID != nil || o.PaidAt == nil {
		return false
	}
	switch o.Status {
	case constants.OrderStatusPaid, constants.OrderStatusFulfilling, constants.OrderStatusPartiallyDelivered,
		constants.OrderStatusDelivered, constants.OrderStatusCompleted, constants.OrderStatusPartiallyRefunded, constants.OrderStatusRefunded:
		return true
	}
	return false
}

// HasDirectRecharge checks the immutable line items on an order or its children.
func (o Order) HasDirectRecharge() bool {
	return o.HasKafudaDirect() || o.HasAvanfinityDirect() || o.HasOrbitCardDirect()
}

// HasOrbitCardDirect relies on the order snapshot even if the product has changed.
func (o Order) HasOrbitCardDirect() bool {
	for _, item := range o.Items {
		if strings.TrimSpace(item.FulfillmentType) == constants.FulfillmentTypeOrbitCard {
			return true
		}
	}
	for _, child := range o.Children {
		if child.HasOrbitCardDirect() {
			return true
		}
	}
	return false
}

// HasKafudaDirect checks whether an order or any child item uses Kafuda direct recharge.
func (o Order) HasKafudaDirect() bool {
	for _, item := range o.Items {
		if item.FulfillmentType == constants.FulfillmentTypeKafudaGPT {
			return true
		}
	}
	for _, child := range o.Children {
		if child.HasKafudaDirect() {
			return true
		}
	}
	return false
}

// HasAvanfinityDirect checks whether an order or any child item uses Avanfinity direct recharge.
func (o Order) HasAvanfinityDirect() bool {
	for _, item := range o.Items {
		if item.FulfillmentType == constants.FulfillmentTypeAvanfinity {
			return true
		}
	}
	for _, child := range o.Children {
		if child.HasAvanfinityDirect() {
			return true
		}
	}
	return false
}

// HasQuefaHosted checks whether an order or any child item uses Quefa hosted recharge.
func (o Order) HasQuefaHosted() bool {
	for _, item := range o.Items {
		if item.FulfillmentType == constants.FulfillmentTypeQuefaHosted {
			return true
		}
	}
	for _, child := range o.Children {
		if child.HasQuefaHosted() {
			return true
		}
	}
	return false
}

// Order 订单表
type Order struct {
	InvoiceReissueEnabled           bool         `gorm:"not null;default:false" json:"invoice_reissue_enabled"`
	InvoiceReissuePaymentChannelIDs string       `gorm:"type:text" json:"invoice_reissue_payment_channel_ids,omitempty"`
	InvoiceReissueNo                string       `gorm:"size:48;not null;default:''" json:"invoice_reissue_no,omitempty"`
	InvoiceReissueFeeAmount         money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"invoice_reissue_fee_amount"`
	InvoiceReissueFeeRatePercent    money.Amount `gorm:"type:decimal(10,2);not null;default:0" json:"invoice_reissue_fee_rate_percent"`

	GuestClaimedAt           *time.Time   `json:"-"` // 认领时间，原游客订单不追溯会员权益
	GroupBuy                 bool         `gorm:"not null;default:false" json:"-"`
	ChatGPTBilling           bool         `gorm:"-" json:"-"`                                                                       // 仅在买家查单时读取当前商品设置。
	ID                       uint         `gorm:"primarykey" json:"id"`                                                             // 主键
	OrderNo                  string       `gorm:"uniqueIndex;not null" json:"order_no"`                                             // 订单编号
	ParentID                 *uint        `gorm:"index;index:idx_orders_risk_pending,priority:4" json:"parent_id,omitempty"`        // 父订单ID
	UserID                   uint         `gorm:"index;not null;index:idx_orders_risk_pending,priority:2" json:"user_id,omitempty"` // 用户ID（游客订单为 0）
	GuestEmail               string       `gorm:"index" json:"guest_email,omitempty"`                                               // 游客邮箱
	GuestPassword            string       `gorm:"type:varchar(200)" json:"-"`                                                       // 游客订单密码
	GuestLocale              string       `gorm:"type:varchar(20)" json:"guest_locale,omitempty"`                                   // 游客语言
	Status                   string       `gorm:"index;not null;index:idx_orders_risk_pending,priority:3" json:"status"`            // 订单状态
	Currency                 string       `gorm:"not null" json:"currency"`                                                         // 币种
	OriginalAmount           money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"original_amount"`                     // 原始金额
	DiscountAmount           money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"discount_amount"`                     // 优惠金额
	MemberDiscountAmount     money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"member_discount_amount"`              // 会员优惠金额
	EnterpriseDiscountAmount money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"enterprise_discount_amount"`          // 企业专享优惠金额
	PromotionDiscountAmount  money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"promotion_discount_amount"`           // 活动价优惠金额
	WholesaleDiscountAmount  money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"wholesale_discount_amount"`           // 批发价优惠金额
	InvoiceRequested         bool         `gorm:"not null;default:false" json:"invoice_requested"`                                  // 是否申请开票
	InvoiceFeeRatePercent    money.Amount `gorm:"type:decimal(10,2);not null;default:0" json:"invoice_fee_rate_percent"`            // 下单开票税率(%)
	InvoiceFeeAmount         money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"invoice_fee_amount"`                  // 下单开票溢价和税费合计
	InvoiceInfoJSON          jsonmap.JSON `gorm:"type:text" json:"invoice_info,omitempty"`                                          // 开票资料及费用明细快照
	InvoiceStatus            string       `gorm:"type:varchar(24);not null;default:''" json:"invoice_status,omitempty"`             // 开票状态(pending/issued/voided)
	TotalAmount              money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"total_amount"`                        // 实付金额
	WalletPaidAmount         money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"wallet_paid_amount"`                  // 钱包支付金额
	OnlinePaidAmount         money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"online_paid_amount"`                  // 在线支付金额
	RefundedAmount           money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"refunded_amount"`                     // 已退款金额（退回钱包）
	MemberLevelID            *uint        `gorm:"index" json:"member_level_id,omitempty"`                                           // 下单时等级快照
	EnterpriseID             *uint        `gorm:"index" json:"enterprise_id,omitempty"`                                             // 下单时企业身份快照
	CouponID                 *uint        `gorm:"index" json:"coupon_id,omitempty"`                                                 // 优惠券ID
	PromotionID              *uint        `gorm:"index" json:"promotion_id,omitempty"`                                              // 活动价ID（单品订单）
	AffiliateProfileID       *uint        `gorm:"index" json:"affiliate_profile_id,omitempty"`                                      // 推广返利关联用户ID快照
	AffiliateCode            string       `gorm:"type:varchar(32);index" json:"affiliate_code,omitempty"`                           // 推广返利联盟ID快照
	ResellerID               *uint        `gorm:"index" json:"reseller_id,omitempty"`                                               // 分销商ID，主站订单为 NULL
	ResellerDomain           string       `gorm:"type:varchar(255);index" json:"reseller_domain,omitempty"`                         // 下单分销域名快照
	ResellerProfitAmount     money.Amount `gorm:"type:decimal(20,2);not null;default:0" json:"reseller_profit_amount"`              // 分销差价快照
	ClientIP                 string       `gorm:"type:varchar(64)" json:"client_ip,omitempty"`                                      // 下单客户端IP
	SourceDomain             string       `gorm:"type:varchar(253);index" json:"-"`                                                 // 站外来源域名，仅供后台统计
	RiskIP                   string       `gorm:"type:varchar(80);index;index:idx_orders_risk_pending,priority:1" json:"-"`         // 规范化风控IP（IPv6按/64）
	ExpiresAt                *time.Time   `gorm:"index" json:"expires_at"`                                                          // 过期时间
	PaidAt                   *time.Time   `gorm:"index" json:"paid_at"`                                                             // 支付时间
	CanceledAt               *time.Time   `gorm:"index" json:"canceled_at"`                                                         // 取消时间
	CreatedAt                time.Time    `gorm:"index" json:"created_at"`                                                          // 创建时间
	UpdatedAt                time.Time    `gorm:"index" json:"updated_at"`                                                          // 更新时间
	DeletedAt                *time.Time   `gorm:"index;index:idx_orders_risk_pending,priority:5" json:"-"`                          // 软删除时间

	Items []OrderItem `gorm:"foreignKey:OrderID" json:"items,omitempty"` // 订单项
	// 关联
	Fulfillment *fulfillmentdomain.Fulfillment `gorm:"foreignKey:OrderID" json:"fulfillment,omitempty"` // 交付记录
	Children    []Order                        `gorm:"foreignKey:ParentID" json:"children,omitempty"`   // 子订单
}

// TableName 指定表名
func (Order) TableName() string {
	return "orders"
}

// DecodeInvoiceReissueChannelIDs 将订单补开支付渠道 JSON 解码为有效 ID 列表。
func DecodeInvoiceReissueChannelIDs(raw string) []uint {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || trimmed == "[]" {
		return nil
	}
	var ids []uint
	if err := json.Unmarshal([]byte(trimmed), &ids); err != nil {
		return nil
	}
	result := make([]uint, 0, len(ids))
	for _, id := range ids {
		if id > 0 {
			result = append(result, id)
		}
	}
	if len(result) == 0 {
		return nil
	}
	return result
}

// EncodeInvoiceReissueChannelIDs 将有效补开支付渠道 ID 编码为订单持久化格式。
func EncodeInvoiceReissueChannelIDs(ids []uint) string {
	if len(ids) == 0 {
		return ""
	}
	payload, err := json.Marshal(ids)
	if err != nil {
		return ""
	}
	return string(payload)
}

// InvoiceReissueChannels 返回订单单独指定的补开支付渠道 ID 列表（未指定时返回 nil）。
func (o *Order) InvoiceReissueChannels() []uint {
	if o == nil {
		return nil
	}
	return DecodeInvoiceReissueChannelIDs(o.InvoiceReissuePaymentChannelIDs)
}

// StripCostPrice 清除订单项中的成本价信息，避免前台用户看到成本价。
func (o *Order) StripCostPrice() {
	for i := range o.Items {
		o.Items[i].CostPrice = money.Amount{}
	}
	for i := range o.Children {
		o.Children[i].StripCostPrice()
	}
}

// MaskUpstreamFulfillmentType 将订单及子订单中的 upstream 交付类型替换为 manual，
// 避免前台用户感知到上游对接的存在。
func (o *Order) MaskUpstreamFulfillmentType() {
	const upstream = "upstream"
	const manual = "manual"
	for i := range o.Items {
		if o.Items[i].FulfillmentType == upstream {
			o.Items[i].FulfillmentType = manual
		}
	}
	if o.Fulfillment != nil && o.Fulfillment.Type == upstream {
		o.Fulfillment.Type = manual
	}
	for i := range o.Children {
		o.Children[i].MaskUpstreamFulfillmentType()
	}
}

// TruncateFulfillmentPayload 截断订单及子订单中超长的交付内容，防止前端渲染崩溃。
func (o *Order) TruncateFulfillmentPayload() {
	if o.Fulfillment != nil {
		o.Fulfillment.TruncatePayload(fulfillmentdomain.PayloadMaxPreviewLines)
	}
	for i := range o.Children {
		o.Children[i].TruncateFulfillmentPayload()
	}
}

// MaskInvoiceInfo 对开票信息中的邮箱与税号做前台展示脱敏。
func MaskInvoiceInfo(raw jsonmap.JSON) jsonmap.JSON {
	if len(raw) == 0 {
		return nil
	}
	out := make(jsonmap.JSON, len(raw))
	for _, key := range []string{"premium_rate_percent", "premium_amount", "tax_amount"} {
		if amount, ok := raw[key].(string); ok {
			out[key] = amount
		}
	}
	if invoiceType, ok := raw["invoice_type"].(string); ok {
		switch strings.ToLower(strings.TrimSpace(invoiceType)) {
		case constants.OrderInvoiceTypeNormal:
			out["invoice_type"] = constants.OrderInvoiceTypeNormal
		case constants.OrderInvoiceTypeSpecial:
			out["invoice_type"] = constants.OrderInvoiceTypeSpecial
		}
	}
	if title, ok := raw["title"].(string); ok && strings.TrimSpace(title) != "" {
		out["title"] = strings.TrimSpace(title)
	}
	if taxNo, ok := raw["tax_no"].(string); ok && strings.TrimSpace(taxNo) != "" {
		runes := []rune(strings.TrimSpace(taxNo))
		if len(runes) > 8 {
			out["tax_no"] = string(runes[:4]) + "****" + string(runes[len(runes)-4:])
		} else {
			out["tax_no"] = string(runes)
		}
	}
	if email, ok := raw["email"].(string); ok && strings.TrimSpace(email) != "" {
		trimmed := strings.TrimSpace(email)
		if at := strings.Index(trimmed, "@"); at > 1 {
			local := []rune(trimmed[:at])
			prefix := string(local[:min(2, len(local))])
			out["email"] = prefix + "***" + trimmed[at:]
		} else {
			out["email"] = trimmed
		}
	}
	if remark, ok := raw["remark"].(string); ok && strings.TrimSpace(remark) != "" {
		out["remark"] = strings.TrimSpace(remark)
	}
	if storageKey, ok := raw["file_storage_key"].(string); ok && strings.TrimSpace(storageKey) != "" {
		out["has_file"] = true
		if fileName, ok := raw["file_name"].(string); ok && strings.TrimSpace(fileName) != "" {
			out["file_name"] = strings.TrimSpace(fileName)
		}
		if uploadedAt, ok := raw["file_uploaded_at"].(string); ok && strings.TrimSpace(uploadedAt) != "" {
			out["file_uploaded_at"] = strings.TrimSpace(uploadedAt)
		}
		if sentAt, ok := raw["email_sent_at"].(string); ok && strings.TrimSpace(sentAt) != "" {
			out["email_sent_at"] = strings.TrimSpace(sentAt)
		}
	}
	return out
}

const (
	ReissuePending   = "pending_payment"
	ReissueSubmitted = "submitted"
	ReissueReview    = "review"
	ReissueFailed    = "failed"
	ReissueExpired   = "expired"
)

// InvoiceReissue is a separate collection for an existing sale. It must never
// contribute to the original order's payable amount, stock or rewards.
type InvoiceReissue struct {
	ID          uint   `gorm:"primaryKey"`
	RequestNo   string `gorm:"size:48;uniqueIndex;not null"`
	OrderID     uint   `gorm:"not null;index:idx_invoice_reissue_order"`
	UserID      uint
	Status      string       `gorm:"size:24;not null;index:idx_invoice_reissue_order"`
	InvoiceType string       `gorm:"size:16;not null"`
	Info        jsonmap.JSON `gorm:"type:text" json:"-"`
	Currency    string       `gorm:"size:16;not null"`
	NetAmount   money.Amount `gorm:"type:decimal(20,2);not null"`
	RatePercent money.Amount `gorm:"type:decimal(10,2);not null"`
	FeeAmount   money.Amount `gorm:"type:decimal(20,2);not null"`
	// 保留报价明细，结算或过期时 Info 中的个人资料会被清除。
	PremiumRatePercent money.Amount `gorm:"type:decimal(10,2);not null;default:0"`
	PremiumAmount      money.Amount `gorm:"type:decimal(20,2);not null;default:0"`
	ChannelID          uint
	PaymentID          uint
	ExpiresAt          time.Time
	PaidAt             *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
}

func (InvoiceReissue) TableName() string { return "order_invoice_reissues" }
