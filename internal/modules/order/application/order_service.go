package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	affiliatedomain "github.com/dujiao-next/internal/modules/affiliate/domain"
	avanfinitycontract "github.com/dujiao-next/internal/modules/avanfinity/contract"
	productcontract "github.com/dujiao-next/internal/modules/catalog/product/contract"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	couponcontract "github.com/dujiao-next/internal/modules/coupon/contract"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	groupbuy "github.com/dujiao-next/internal/modules/groupbuy/contract"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	memberlevelapp "github.com/dujiao-next/internal/modules/memberlevel/application"
	ordercontract "github.com/dujiao-next/internal/modules/order/contract"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderriskcontract "github.com/dujiao-next/internal/modules/orderrisk/contract"
	promotioncontract "github.com/dujiao-next/internal/modules/promotion/contract"
	quefacontract "github.com/dujiao-next/internal/modules/quefa/contract"
	resellercontract "github.com/dujiao-next/internal/modules/reseller/contract"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"

	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	"github.com/dujiao-next/internal/shared/jsonmap"
	"github.com/dujiao-next/internal/shared/jsonslice"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/dujiao-next/internal/shared/serial"

	"github.com/shopspring/decimal"
)

// OrderService 订单服务
type OrderService struct {
	groupBuy                groupbuy.Checkout
	directCatalog           kafudacontract.CommercePolicy
	avanfinityCatalog       avanfinitycontract.CommercePolicy
	quefaCatalog            quefacontract.CommercePolicy
	orderStore              ordercontract.Store
	guestClaimCodes         GuestClaimCodes
	userRepo                usercontract.Store
	productRepo             productcontract.Repository
	productSKURepo          productcontract.SKURepository
	couponRepo              couponcontract.Repository
	couponUsageRepo         couponcontract.UsageRepository
	promotionRepo           promotioncontract.Repository
	queueClient             ordercontract.Queue
	settingService          *settingsapp.Service
	defaultEmailConfig      config.EmailConfig
	walletService           *walletapp.Service
	affiliateSvc            AffiliateOrderLifecycle
	memberLevelService      OrderMemberLevelService
	enterprisePricing       enterprisecontract.PricingResolver
	resellerPricingResolver *ResellerPricingResolver
	resellerAccounting      resellerAccountingTransactions
	riskControlSvc          orderriskcontract.Controller
	productMappingService   upstreamStockEnsurer
	quefaCancelGuard        func(parentOrderID uint) bool
	quefaLazyExpireHook     func(parentOrderID uint) bool
	expireMinutes           int
}

func (s *OrderService) SetGroupBuy(checkout groupbuy.Checkout) { s.groupBuy = checkout }

// SetQuefaCancelHooks injects upstream verification for Quefa cancel/expire and non-blocking lazy-expire.
func (s *OrderService) SetQuefaCancelHooks(canClose func(parentOrderID uint) bool, deferLazyExpire func(parentOrderID uint) bool) {
	if s == nil {
		return
	}
	s.quefaCancelGuard = canClose
	s.quefaLazyExpireHook = deferLazyExpire
}

type OrderMemberLevelService interface {
	ResolveMemberPrice(levelID, productID, skuID uint, basePrice decimal.Decimal) (decimal.Decimal, decimal.Decimal)
	LoadUserPriceBook(userID uint) (memberlevelapp.UserPriceBook, error)
	OnOrderPaid(userID uint, amount decimal.Decimal) error
}

// AffiliateOrderLifecycle 是订单域调用推广返利用例的最小端口。
type AffiliateOrderLifecycle interface {
	ResolveOrderAffiliateSnapshot(userID uint, rawCode, rawVisitorKey string) (*uint, string, error)
	HandleOrderPaid(orderID uint) error
	HandleOrderCanceled(orderID uint, reason string) error
}

// resellerAccountingTransactions 是订单事务内调用分销账务用例的最小端口。
type resellerAccountingTransactions interface {
	PostOrderProfitForOrder(store resellercontract.AccountingLedgerStore, order *orderdomain.Order) error
	HandleRefundDeduct(
		store resellercontract.AccountingLedgerStore,
		order *orderdomain.Order,
		refundRecord *orderdomain.OrderRefundRecord,
		refundedBefore decimal.Decimal,
	) error
}

// upstreamStockEnsurer 是下单校验依赖的最小 Catalog Mapping 用例端口。
type upstreamStockEnsurer interface {
	EnsureUpstreamStockForOrder(localSKUID uint, quantity int) error
}

// OrderServiceOptions 订单服务构造参数
type OrderServiceOptions struct {
	DirectCatalog           kafudacontract.CommercePolicy
	AvanfinityCatalog       avanfinitycontract.CommercePolicy
	QuefaCatalog            quefacontract.CommercePolicy
	OrderStore              ordercontract.Store
	GuestClaimCodes         GuestClaimCodes
	UserStore               usercontract.Store
	ProductStore            productcontract.Repository
	ProductSKUStore         productcontract.SKURepository
	CouponStore             couponcontract.Repository
	CouponUsageStore        couponcontract.UsageRepository
	PromotionRepo           promotioncontract.Repository
	Queue                   ordercontract.Queue
	SettingService          *settingsapp.Service
	DefaultEmailConfig      config.EmailConfig
	WalletService           *walletapp.Service
	AffiliateService        AffiliateOrderLifecycle
	MemberLevelService      OrderMemberLevelService
	EnterprisePricing       enterprisecontract.PricingResolver
	ResellerPricingResolver *ResellerPricingResolver
	ResellerAccounting      resellerAccountingTransactions
	RiskControlService      orderriskcontract.Controller
	ProductMappingService   upstreamStockEnsurer
	ExpireMinutes           int
}

// SetProductMappingService 注入商品映射服务（用于下单前上游库存兜底校验）。
// 由 provider 在 ProductMappingService 构造之后调用，避免构造顺序耦合。
func (s *OrderService) SetProductMappingService(svc upstreamStockEnsurer) {
	if s == nil {
		return
	}
	s.productMappingService = svc
}

// SetEnterprisePricing 注入企业会员专属定价解析器。
func (s *OrderService) SetEnterprisePricing(resolver enterprisecontract.PricingResolver) {
	if s == nil {
		return
	}
	s.enterprisePricing = resolver
}

// NewOrderService 创建订单服务
func NewOrderService(opts OrderServiceOptions) *OrderService {
	return &OrderService{
		directCatalog:           opts.DirectCatalog,
		avanfinityCatalog:       opts.AvanfinityCatalog,
		quefaCatalog:            opts.QuefaCatalog,
		orderStore:              opts.OrderStore,
		guestClaimCodes:         opts.GuestClaimCodes,
		userRepo:                opts.UserStore,
		productRepo:             opts.ProductStore,
		productSKURepo:          opts.ProductSKUStore,
		couponRepo:              opts.CouponStore,
		couponUsageRepo:         opts.CouponUsageStore,
		promotionRepo:           opts.PromotionRepo,
		queueClient:             opts.Queue,
		settingService:          opts.SettingService,
		defaultEmailConfig:      opts.DefaultEmailConfig,
		walletService:           opts.WalletService,
		affiliateSvc:            opts.AffiliateService,
		memberLevelService:      opts.MemberLevelService,
		enterprisePricing:       opts.EnterprisePricing,
		resellerPricingResolver: opts.ResellerPricingResolver,
		resellerAccounting:      opts.ResellerAccounting,
		riskControlSvc:          opts.RiskControlService,
		productMappingService:   opts.ProductMappingService,
		expireMinutes:           opts.ExpireMinutes,
	}
}

// CreateOrderInput 创建订单输入
type CreateOrderInput struct {
	GroupBuy groupbuy.Selection
	// StorefrontRequest is set by main-site adapters, never request JSON.
	StorefrontRequest   bool `json:"-"`
	UserID              uint
	Tenant              resellercontract.TenantContext
	Items               []CreateOrderItem
	CouponCode          string
	AffiliateCode       string
	AffiliateVisitorKey string
	ClientIP            string
	SourceDomain        string
	ManualFormData      map[string]jsonmap.JSON
	InvoiceRequested    bool
	InvoiceInfo         jsonmap.JSON
	SkipRiskControl     bool // 完全跳过风控（下游订单）
	SkipIPRiskControl   bool // 跳过 IP 维度风控（渠道/Bot 订单）
}

// CreateGuestOrderInput 游客创建订单输入
type CreateGuestOrderInput struct {
	// StorefrontRequest is set by main-site adapters, never request JSON.
	StorefrontRequest   bool `json:"-"`
	Email               string
	OrderPassword       string
	Locale              string
	Tenant              resellercontract.TenantContext
	Items               []CreateOrderItem
	CouponCode          string
	AffiliateCode       string
	AffiliateVisitorKey string
	ClientIP            string
	SourceDomain        string
	ManualFormData      map[string]jsonmap.JSON
	InvoiceRequested    bool
	InvoiceInfo         jsonmap.JSON
}

// CreateOrderItem 创建订单项输入
type CreateOrderItem struct {
	ProductID       uint
	SKUID           uint
	Quantity        int
	FulfillmentType string
}

// childOrderPlan 子订单计划数据
type childOrderPlan struct {
	DirectTerms        *kafudacontract.PurchaseTerms
	AvanfinityTerms    *avanfinitycontract.PurchaseTerms
	QuefaTerms         *quefacontract.PurchaseTerms
	Product            *productdomain.Product
	SKU                *productdomain.ProductSKU
	Item               orderdomain.OrderItem
	TotalAmount        decimal.Decimal
	MemberDiscount     decimal.Decimal
	EnterpriseDiscount decimal.Decimal
	PromotionDiscount  decimal.Decimal
	WholesaleDiscount  decimal.Decimal
	CouponDiscount     decimal.Decimal
	Currency           string
}

var allowedTransitions = map[string]map[string]bool{
	constants.OrderStatusPendingPayment: {
		constants.OrderStatusPaid:     true,
		constants.OrderStatusCanceled: true,
	},
	constants.OrderStatusPaid: {
		constants.OrderStatusFulfilling:         true,
		constants.OrderStatusPartiallyDelivered: true,
		constants.OrderStatusDelivered:          true,
		constants.OrderStatusPartiallyRefunded:  true,
		constants.OrderStatusRefunded:           true,
	},
	constants.OrderStatusFulfilling: {
		constants.OrderStatusPartiallyDelivered: true,
		constants.OrderStatusDelivered:          true,
		constants.OrderStatusPartiallyRefunded:  true,
		constants.OrderStatusRefunded:           true,
	},
	constants.OrderStatusPartiallyDelivered: {
		constants.OrderStatusDelivered:         true,
		constants.OrderStatusCompleted:         true,
		constants.OrderStatusPartiallyRefunded: true,
		constants.OrderStatusRefunded:          true,
	},
	constants.OrderStatusDelivered: {
		constants.OrderStatusCompleted:         true,
		constants.OrderStatusPartiallyRefunded: true,
		constants.OrderStatusRefunded:          true,
	},
	constants.OrderStatusCompleted: {
		constants.OrderStatusPartiallyRefunded: true,
		constants.OrderStatusRefunded:          true,
	},
	constants.OrderStatusPartiallyRefunded: {
		constants.OrderStatusRefunded: true,
	},
}

// CreateOrder 创建订单
func (s *OrderService) CreateOrder(input CreateOrderInput) (*orderdomain.Order, error) {
	if input.UserID == 0 {
		return nil, ErrInvalidOrderItem
	}
	return s.createOrder(orderCreateParams{
		GroupBuy:            input.GroupBuy,
		StorefrontRequest:   input.StorefrontRequest,
		UserID:              input.UserID,
		Tenant:              input.Tenant,
		Items:               input.Items,
		CouponCode:          input.CouponCode,
		AffiliateCode:       input.AffiliateCode,
		AffiliateVisitorKey: input.AffiliateVisitorKey,
		ClientIP:            input.ClientIP,
		SourceDomain:        input.SourceDomain,
		ManualFormData:      input.ManualFormData,
		InvoiceRequested:    input.InvoiceRequested,
		InvoiceInfo:         input.InvoiceInfo,
		SkipRiskControl:     input.SkipRiskControl,
		SkipIPRiskControl:   input.SkipIPRiskControl,
	})
}

// CreateGuestOrder 游客创建订单
func (s *OrderService) CreateGuestOrder(input CreateGuestOrderInput) (*orderdomain.Order, error) {
	email, err := normalizeGuestEmail(input.Email)
	if err != nil {
		return nil, err
	}
	password := strings.TrimSpace(input.OrderPassword)
	if err := validateGuestPassword(password); err != nil {
		return nil, err
	}
	locale := strings.TrimSpace(input.Locale)
	return s.createOrder(orderCreateParams{
		StorefrontRequest:   input.StorefrontRequest,
		UserID:              0,
		GuestEmail:          email,
		GuestPassword:       password,
		GuestLocale:         locale,
		Tenant:              input.Tenant,
		Items:               input.Items,
		CouponCode:          input.CouponCode,
		AffiliateCode:       input.AffiliateCode,
		AffiliateVisitorKey: input.AffiliateVisitorKey,
		ClientIP:            input.ClientIP,
		SourceDomain:        input.SourceDomain,
		IsGuest:             true,
		ManualFormData:      input.ManualFormData,
		InvoiceRequested:    input.InvoiceRequested,
		InvoiceInfo:         input.InvoiceInfo,
	})
}

type orderCreateParams struct {
	GroupBuy                 groupbuy.Selection
	StorefrontRequest        bool
	UserID                   uint
	GuestEmail               string
	GuestPassword            string
	GuestLocale              string
	Tenant                   resellercontract.TenantContext
	Items                    []CreateOrderItem
	CouponCode               string
	AffiliateCode            string
	AffiliateVisitorKey      string
	ClientIP                 string
	SourceDomain             string
	RiskIP                   string
	RiskPaymentExpireMinutes int
	RiskCheckResult          orderriskcontract.CheckResult
	IsGuest                  bool
	ManualFormData           map[string]jsonmap.JSON
	InvoiceRequested         bool
	InvoiceInfo              jsonmap.JSON
	SkipManualFormCheck      bool
	SkipGuestCredentialCheck bool
	SkipRiskControl          bool
	SkipIPRiskControl        bool
}

// OrderPreview 订单金额预览
type OrderPreview struct {
	GroupBuy                  *groupbuy.Quote    `json:"group_buy,omitempty"`
	Currency                  string             `json:"currency"`
	OriginalAmount            money.Amount       `json:"original_amount"`
	MemberDiscountAmount      money.Amount       `json:"member_discount_amount"`
	EnterpriseDiscountAmount  money.Amount       `json:"enterprise_discount_amount"`
	DiscountAmount            money.Amount       `json:"discount_amount"`
	PromotionDiscountAmount   money.Amount       `json:"promotion_discount_amount"`
	WholesaleDiscountAmount   money.Amount       `json:"wholesale_discount_amount"`
	InvoiceAllowed            bool               `json:"invoice_allowed"`
	ChatGPTBilling            bool               `json:"chatgpt_billing_enabled"`
	InvoiceRequested          bool               `json:"invoice_requested"`
	InvoiceFeeRatePercent     money.Amount       `json:"invoice_fee_rate_percent"`
	InvoicePremiumRatePercent money.Amount       `json:"invoice_premium_rate_percent"`
	InvoicePremiumAmount      money.Amount       `json:"invoice_premium_amount"`
	InvoiceTaxAmount          money.Amount       `json:"invoice_tax_amount"`
	InvoiceFeeAmount          money.Amount       `json:"invoice_fee_amount"`
	TotalAmount               money.Amount       `json:"total_amount"`
	Items                     []OrderPreviewItem `json:"items"`
}

// OrderPreviewItem 订单项金额预览
type OrderPreviewItem struct {
	ProductID          uint              `json:"product_id"`
	SKUID              uint              `json:"sku_id"`
	TitleJSON          jsonmap.JSON      `json:"title"`
	SKUSnapshotJSON    jsonmap.JSON      `json:"sku_snapshot"`
	Tags               jsonslice.Strings `json:"tags"`
	OriginalUnitPrice  money.Amount      `json:"original_unit_price"`
	UnitPrice          money.Amount      `json:"unit_price"`
	Quantity           int               `json:"quantity"`
	OriginalTotalPrice money.Amount      `json:"original_total_price"`
	TotalPrice         money.Amount      `json:"total_price"`
	MemberDiscount     money.Amount      `json:"member_discount_amount"`
	EnterpriseDiscount money.Amount      `json:"enterprise_discount_amount"`
	CouponDiscount     money.Amount      `json:"coupon_discount_amount"`
	PromotionDiscount  money.Amount      `json:"promotion_discount_amount"`
	WholesaleDiscount  money.Amount      `json:"wholesale_discount_amount"`
	FulfillmentType    string            `json:"fulfillment_type"`
}

type orderBuildResult struct {
	Plans                    []childOrderPlan
	OrderItems               []orderdomain.OrderItem
	OriginalAmount           decimal.Decimal
	MemberDiscountAmount     decimal.Decimal
	EnterpriseDiscountAmount decimal.Decimal
	PromotionDiscountAmount  decimal.Decimal
	WholesaleDiscountAmount  decimal.Decimal
	DiscountAmount           decimal.Decimal
	TotalAmount              decimal.Decimal
	Currency                 string
	OrderPromotionID         *uint
	MemberLevelID            *uint
	EnterpriseID             *uint
	AppliedCoupon            *coupondomain.Coupon
}

// PreviewOrder 用户订单金额预览
func (s *OrderService) PreviewOrder(input CreateOrderInput) (*OrderPreview, error) {
	if input.UserID == 0 {
		return nil, ErrInvalidOrderItem
	}
	params := orderCreateParams{
		GroupBuy:            input.GroupBuy,
		StorefrontRequest:   input.StorefrontRequest,
		UserID:              input.UserID,
		Tenant:              input.Tenant,
		Items:               input.Items,
		CouponCode:          input.CouponCode,
		AffiliateCode:       input.AffiliateCode,
		AffiliateVisitorKey: input.AffiliateVisitorKey,
		ClientIP:            input.ClientIP,
		ManualFormData:      input.ManualFormData,
		InvoiceRequested:    input.InvoiceRequested,
		InvoiceInfo:         input.InvoiceInfo,
		SkipManualFormCheck: true,
	}
	if params.GroupBuy.Requested() && (!s.validGroupBuy(params) || params.GroupBuy.QuoteID != "" || params.GroupBuy.Confirmed) {
		return nil, groupbuy.ErrRequote
	}
	if err := s.checkOrderRisk(&params, false); err != nil {
		return nil, err
	}
	return s.previewOrder(params)
}

// PreviewGuestOrder 游客订单金额预览
func (s *OrderService) PreviewGuestOrder(input CreateGuestOrderInput) (*OrderPreview, error) {
	params := orderCreateParams{
		StorefrontRequest:        input.StorefrontRequest,
		GuestEmail:               input.Email,
		GuestPassword:            input.OrderPassword,
		GuestLocale:              input.Locale,
		Tenant:                   input.Tenant,
		Items:                    input.Items,
		CouponCode:               input.CouponCode,
		AffiliateCode:            input.AffiliateCode,
		AffiliateVisitorKey:      input.AffiliateVisitorKey,
		ClientIP:                 input.ClientIP,
		IsGuest:                  true,
		ManualFormData:           input.ManualFormData,
		InvoiceRequested:         input.InvoiceRequested,
		InvoiceInfo:              input.InvoiceInfo,
		SkipManualFormCheck:      true,
		SkipGuestCredentialCheck: true,
	}
	if err := s.checkOrderRisk(&params, false); err != nil {
		return nil, err
	}
	return s.previewOrder(params)
}

func (s *OrderService) previewOrder(input orderCreateParams) (*OrderPreview, error) {
	result, err := s.buildOrderResult(input)
	if err != nil {
		return nil, err
	}
	if s.resellerPricingResolver != nil {
		if _, err := s.resellerPricingResolver.ApplyToOrderBuildResult(input.Tenant, input.UserID, result); err != nil {
			return nil, err
		}
	} else if isResellerOrderContext(input.Tenant) {
		return nil, ErrResellerProductNotListed
	}
	invoice, err := s.resolveOrderInvoice(input.InvoiceRequested, input.InvoiceInfo, result, false)
	if err != nil {
		return nil, err
	}
	finalTotal := normalizeOrderAmount(result.TotalAmount.Add(invoice.FeeAmount))
	var quote *groupbuy.Quote
	if input.GroupBuy.Requested() {
		var affiliateID *uint
		if s.affiliateSvc != nil {
			affiliateID, _, err = s.affiliateSvc.ResolveOrderAffiliateSnapshot(input.UserID, affiliatedomain.NormalizeCode(input.AffiliateCode), strings.TrimSpace(input.AffiliateVisitorKey))
			if err != nil {
				return nil, err
			}
		}
		pricing, err := s.groupBuyPricing(input, result, finalTotal, affiliateID)
		if err != nil {
			return nil, err
		}
		quote, err = s.groupBuy.Preview(pricing)
		if err != nil || quote == nil {
			return nil, groupbuy.ErrRequote
		}
	}
	items := make([]OrderPreviewItem, 0, len(result.Plans))
	for _, plan := range result.Plans {
		item := plan.Item
		items = append(items, OrderPreviewItem{
			ProductID:          item.ProductID,
			SKUID:              item.SKUID,
			TitleJSON:          item.TitleJSON,
			SKUSnapshotJSON:    item.SKUSnapshotJSON,
			Tags:               item.Tags,
			OriginalUnitPrice:  item.OriginalUnitPrice,
			UnitPrice:          item.UnitPrice,
			Quantity:           item.Quantity,
			OriginalTotalPrice: item.OriginalTotalPrice,
			TotalPrice:         item.TotalPrice,
			MemberDiscount:     item.MemberDiscount,
			EnterpriseDiscount: item.EnterpriseDiscount,
			CouponDiscount:     item.CouponDiscount,
			PromotionDiscount:  item.PromotionDiscount,
			WholesaleDiscount:  item.WholesaleDiscount,
			FulfillmentType:    item.FulfillmentType,
		})
	}
	chatGPTBilling := len(result.Plans) == 1 &&
		constants.IsDirectRechargeFulfillment(result.Plans[0].Item.FulfillmentType) &&
		result.Plans[0].Product != nil &&
		result.Plans[0].Product.AllowsChatGPTBilling()
	return &OrderPreview{
		GroupBuy:                  quote,
		Currency:                  result.Currency,
		OriginalAmount:            money.FromDecimal(result.OriginalAmount),
		MemberDiscountAmount:      money.FromDecimal(result.MemberDiscountAmount),
		EnterpriseDiscountAmount:  money.FromDecimal(result.EnterpriseDiscountAmount),
		DiscountAmount:            money.FromDecimal(result.DiscountAmount),
		PromotionDiscountAmount:   money.FromDecimal(result.PromotionDiscountAmount),
		WholesaleDiscountAmount:   money.FromDecimal(result.WholesaleDiscountAmount),
		InvoiceAllowed:            invoice.Allowed,
		ChatGPTBilling:            chatGPTBilling,
		InvoiceRequested:          invoice.Requested,
		InvoiceFeeRatePercent:     money.FromDecimal(invoice.RatePercent),
		InvoicePremiumRatePercent: money.FromDecimal(invoice.PremiumRatePercent),
		InvoicePremiumAmount:      money.FromDecimal(invoice.PremiumAmount),
		InvoiceTaxAmount:          money.FromDecimal(invoice.TaxAmount),
		InvoiceFeeAmount:          money.FromDecimal(invoice.FeeAmount),
		TotalAmount:               money.FromDecimal(finalTotal),
		Items:                     items,
	}, nil
}

func (s *OrderService) validGroupBuy(in orderCreateParams) bool {
	return s.groupBuy != nil && in.StorefrontRequest && in.UserID > 0 && !in.IsGuest &&
		in.Tenant.IsMain && in.Tenant.ResellerID == nil && !in.Tenant.Unavailable &&
		!in.SkipRiskControl && !in.SkipIPRiskControl && len(in.Items) == 1 && in.Items[0].Quantity == 1 &&
		strings.TrimSpace(in.GroupBuy.Intent) != "" && len(in.GroupBuy.Intent) <= 128
}

func (s *OrderService) createdGroupBuy(in orderCreateParams) (*orderdomain.Order, error) {
	id, err := s.groupBuy.FindCreated(in.UserID, in.GroupBuy)
	if err != nil {
		return nil, groupbuy.ErrRequote
	}
	if id == 0 {
		return nil, nil
	}
	order, err := s.orderStore.GetByIDAndUser(id, in.UserID)
	if err != nil || order == nil || !order.GroupBuy || order.ParentID != nil || order.ResellerID != nil {
		return nil, groupbuy.ErrRequote
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

func (s *OrderService) groupBuyPricing(input orderCreateParams, result *orderBuildResult, total decimal.Decimal, affiliateID *uint) (groupbuy.Pricing, error) {
	var p groupbuy.Pricing
	if len(result.Plans) != 1 || !total.IsPositive() {
		return p, groupbuy.ErrRequote
	}
	plan := result.Plans[0]
	item := plan.Item
	if plan.Product == nil {
		return p, groupbuy.ErrRequote
	}
	if allowed := productdomain.DecodePaymentChannelIDs(plan.Product.PaymentChannelIDs); input.GroupBuy.ChannelID != 0 && len(allowed) > 0 && !slices.Contains(allowed, input.GroupBuy.ChannelID) {
		return p, groupbuy.ErrRequote
	}
	p = groupbuy.Pricing{
		Selection: input.GroupBuy, UserID: input.UserID, ProductID: item.ProductID, SKUID: item.SKUID,
		Mode: "agent_collect", Currency: result.Currency, FulfillmentType: item.FulfillmentType,
		Goods: money.FromDecimal(item.TotalPrice.Sub(item.CouponDiscount.Decimal)), Total: money.FromDecimal(total),
		Cost: item.CostPrice, AffiliateProfileID: affiliateID, MemberLevelID: result.MemberLevelID,
		HasDiscount: result.AppliedCoupon != nil || result.MemberDiscountAmount.IsPositive() ||
			result.EnterpriseDiscountAmount.IsPositive() || result.PromotionDiscountAmount.IsPositive() || result.WholesaleDiscountAmount.IsPositive(),
	}
	if s.settingService != nil {
		p.CustomerFeeEnabled = s.settingService.GetPaymentFeeConfig().CustomerFeeEnabled
	}
	switch item.FulfillmentType {
	case constants.FulfillmentTypeQuefaHosted:
		if plan.QuefaTerms == nil {
			return p, groupbuy.ErrRequote
		}
		p.Mode = plan.QuefaTerms.CollectionMode
		p.Floor = money.FromDecimal(plan.QuefaTerms.CostFloor)
	case constants.FulfillmentTypeKafudaGPT, constants.FulfillmentTypeAvanfinity:
		if plan.SKU == nil || plan.SKU.DirectPaymentEstimate.IsNegative() {
			return p, groupbuy.ErrRequote
		}
		// Match the net cost written on the order item, excluding the estimated channel fee.
		p.Cost = money.FromDecimal(item.CostPrice.Sub(plan.SKU.DirectPaymentEstimate.Decimal))
	default:
		return p, groupbuy.ErrRequote
	}
	if item.Quantity != 1 || p.Cost.IsNegative() || !p.Goods.IsPositive() {
		return p, groupbuy.ErrRequote
	}
	return p, nil
}

func (s *OrderService) createOrder(input orderCreateParams) (*orderdomain.Order, error) {
	if input.GroupBuy.Requested() {
		sel := &input.GroupBuy
		if !s.validGroupBuy(input) || !sel.Confirmed || strings.TrimSpace(sel.QuoteID) == "" || len(sel.QuoteID) > 128 ||
			sel.IdempotencyKey == "" || len(sel.IdempotencyKey) > 128 {
			return nil, groupbuy.ErrRequote
		}
		// Exclude transient request context (IP, server risk state) and never store the raw body.
		raw, err := json.Marshal([]any{*sel, input.Items, input.CouponCode, input.AffiliateCode, input.AffiliateVisitorKey,
			input.ManualFormData, input.InvoiceRequested, input.InvoiceInfo})
		if err != nil {
			return nil, groupbuy.ErrRequote
		}
		hash := sha256.Sum256(raw)
		sel.Fingerprint = hex.EncodeToString(hash[:])
		if order, err := s.createdGroupBuy(input); err != nil || order != nil {
			return order, err
		}
	}
	if s.queueClient == nil || !s.queueClient.Enabled() {
		return nil, ErrQueueUnavailable
	}

	if err := s.checkOrderRisk(&input, true); err != nil {
		return nil, err
	}

	result, err := s.buildOrderResult(input)
	if err != nil {
		return nil, err
	}
	var pricingCtx *resellercontract.OrderPricingContext
	if s.resellerPricingResolver != nil {
		pricingCtx, err = s.resellerPricingResolver.ApplyToOrderBuildResult(input.Tenant, input.UserID, result)
		if err != nil {
			return nil, err
		}
	} else if isResellerOrderContext(input.Tenant) {
		return nil, ErrResellerProductNotListed
	}

	// 开票附加费在事务外读取配置并在商品折后净额基础上计算（不影响优惠券门槛、返利基数与直充成本底线）。
	invoice, err := s.resolveOrderInvoice(input.InvoiceRequested, input.InvoiceInfo, result, true)
	if err != nil {
		return nil, err
	}
	if invoice.Requested && invoice.FeeAmount.GreaterThan(decimal.Zero) {
		result.TotalAmount = normalizeOrderAmount(result.TotalAmount.Add(invoice.FeeAmount))
	}

	// 仅允许钱包余额支付时，在创建订单（锁库存）前预校验余额是否充足
	if s.settingService != nil && s.settingService.GetWalletOnlyPayment() {
		if input.UserID == 0 {
			// 游客无钱包，wallet-only 模式下不允许下单
			return nil, walletcontract.ErrOnlyPaymentRequired
		}
		if s.walletService == nil {
			return nil, walletcontract.ErrOnlyPaymentRequired
		}
		account, accErr := s.walletService.GetAccount(input.UserID)
		if accErr != nil {
			return nil, walletcontract.ErrOnlyPaymentRequired
		}
		if account.Balance.Decimal.LessThan(result.TotalAmount) {
			return nil, walletcontract.ErrInsufficientBalance
		}
	}

	affiliateCode := affiliatedomain.NormalizeCode(input.AffiliateCode)
	affiliateVisitorKey := strings.TrimSpace(input.AffiliateVisitorKey)
	var affiliateProfileID *uint
	if pricingCtx != nil {
		affiliateCode = ""
		affiliateVisitorKey = ""
	} else if s.affiliateSvc != nil {
		resolvedID, resolvedCode, resolveErr := s.affiliateSvc.ResolveOrderAffiliateSnapshot(input.UserID, affiliateCode, affiliateVisitorKey)
		if resolveErr != nil {
			return nil, resolveErr
		}
		affiliateProfileID = resolvedID
		affiliateCode = resolvedCode
	}

	if len(input.Items) == 0 {
		return nil, ErrInvalidOrderItem
	}
	var pricing groupbuy.Pricing
	if input.GroupBuy.Requested() {
		pricing, err = s.groupBuyPricing(input, result, result.TotalAmount, affiliateProfileID)
		if err != nil {
			return nil, err
		}
	}
	if s.productSKURepo == nil {
		return nil, ErrProductSKUInvalid
	}
	if input.IsGuest && input.GuestEmail == "" {
		return nil, ErrGuestEmailRequired
	}
	if input.IsGuest {
		if err := validateGuestPassword(input.GuestPassword); err != nil {
			return nil, err
		}
	}

	expireMinutes := s.PaymentExpireMinutes()
	if input.RiskPaymentExpireMinutes > 0 {
		expireMinutes = input.RiskPaymentExpireMinutes
	}
	now := time.Now()
	expiresAt := now.Add(time.Duration(expireMinutes) * time.Minute)
	order := &orderdomain.Order{
		GroupBuy:                 input.GroupBuy.Requested(),
		OrderNo:                  generateOrderNo(),
		UserID:                   input.UserID,
		GuestEmail:               input.GuestEmail,
		GuestPassword:            input.GuestPassword,
		GuestLocale:              input.GuestLocale,
		Status:                   constants.OrderStatusPendingPayment,
		Currency:                 result.Currency,
		OriginalAmount:           money.FromDecimal(result.OriginalAmount),
		MemberDiscountAmount:     money.FromDecimal(result.MemberDiscountAmount),
		EnterpriseDiscountAmount: money.FromDecimal(result.EnterpriseDiscountAmount),
		DiscountAmount:           money.FromDecimal(result.DiscountAmount),
		PromotionDiscountAmount:  money.FromDecimal(result.PromotionDiscountAmount),
		WholesaleDiscountAmount:  money.FromDecimal(result.WholesaleDiscountAmount),
		InvoiceRequested:         invoice.Requested,
		InvoiceFeeRatePercent:    money.FromDecimal(invoice.RatePercent),
		InvoiceFeeAmount:         money.FromDecimal(invoice.FeeAmount),
		InvoiceInfoJSON:          invoice.InfoJSON,
		InvoiceStatus:            invoice.Status,
		TotalAmount:              money.FromDecimal(result.TotalAmount),
		WalletPaidAmount:         money.FromDecimal(decimal.Zero),
		OnlinePaidAmount:         money.FromDecimal(result.TotalAmount),
		RefundedAmount:           money.FromDecimal(decimal.Zero),
		MemberLevelID:            result.MemberLevelID,
		EnterpriseID:             result.EnterpriseID,
		CouponID:                 nil,
		PromotionID:              result.OrderPromotionID,
		AffiliateProfileID:       affiliateProfileID,
		AffiliateCode:            affiliateCode,
		ExpiresAt:                &expiresAt,
		ClientIP:                 strings.TrimSpace(input.ClientIP),
		SourceDomain:             input.SourceDomain,
		RiskIP:                   input.RiskIP,
		CreatedAt:                now,
		UpdatedAt:                now,
	}
	if pricingCtx != nil {
		resellerID := pricingCtx.ResellerID
		order.ResellerID = &resellerID
		order.ResellerDomain = pricingCtx.Domain
		order.ResellerProfitAmount = money.FromDecimal(pricingCtx.EffectiveProfit)
	}

	if result.AppliedCoupon != nil {
		order.CouponID = &result.AppliedCoupon.ID
	}

	var groupBuyChildID uint
	err = s.orderStore.WithinTransaction(func(tx ordercontract.Transaction) error {
		orderStore := tx.Orders()
		productSKURepo := tx.ProductSKUs()
		productRepo := tx.Products()
		productIDs := make([]uint, 0, len(result.Plans))
		for _, plan := range result.Plans {
			productIDs = append(productIDs, plan.Item.ProductID)
		}
		if err := productRepo.LockByIDs(productIDs); err != nil {
			return err
		}
		for idx, plan := range result.Plans {
			product, err := productRepo.GetByID(strconv.FormatUint(uint64(plan.Item.ProductID), 10))
			if err != nil {
				return err
			}
			if product == nil || !product.IsActive || productdomain.NormalizeFulfillmentType(product.FulfillmentType) != plan.Item.FulfillmentType {
				return ErrProductNotAvailable
			}
			// Freeze the selected UI from the locked product, outside the SKU's provider metadata.
			if module := productdomain.ResolveDeliveryUI(plan.Item.FulfillmentType, product.DeliveryUIModule); module != "" {
				result.Plans[idx].Item.SKUSnapshotJSON["delivery_ui_module"] = module
			}
			if order.GroupBuy && pricing.ChannelID != 0 {
				if allowed := productdomain.DecodePaymentChannelIDs(product.PaymentChannelIDs); len(allowed) > 0 && !slices.Contains(allowed, pricing.ChannelID) {
					return groupbuy.ErrRequote
				}
			}
			if invoice.Requested && !product.AllowsInvoice() {
				return ErrProductInvoiceDisabled
			}
			if plan.Item.SKUID > 0 {
				sku, err := productSKURepo.GetByID(plan.Item.SKUID)
				if err != nil {
					return err
				}
				if sku == nil || !sku.IsActive || sku.ProductID != plan.Item.ProductID {
					return ErrProductNotAvailable
				}
				if plan.Item.FulfillmentType == constants.FulfillmentTypeKafudaGPT {
					if err := validateDirectCheckout(tx, plan, product, sku); err != nil {
						return err
					}
				}
				if plan.Item.FulfillmentType == constants.FulfillmentTypeAvanfinity {
					if err := validateAvanfinityCheckout(tx, plan, product, sku); err != nil {
						return err
					}
				}
				// Validate against the gross SKU cost above. The ledger accounts
				// for the real merchant channel fee separately after payment.
				if plan.Item.FulfillmentType == constants.FulfillmentTypeKafudaGPT || plan.Item.FulfillmentType == constants.FulfillmentTypeAvanfinity {
					if sku.DirectPaymentEstimate.IsNegative() || sku.DirectPaymentEstimate.GreaterThan(sku.CostPriceAmount.Decimal) {
						return ErrProductPriceInvalid
					}
					result.Plans[idx].Item.CostPrice = money.FromDecimal(sku.CostPriceAmount.Sub(sku.DirectPaymentEstimate.Decimal))
				}
				if plan.Item.FulfillmentType == constants.FulfillmentTypeQuefaHosted {
					if err := validateQuefaCheckout(plan, product, sku); err != nil {
						return err
					}
				}
			}
		}
		if s.riskControlSvc != nil && !input.SkipRiskControl {
			if err := s.riskControlSvc.CheckPendingOrderAllowed(buildRiskCheckInput(input, false), input.RiskCheckResult, orderStore); err != nil {
				return err
			}
		}
		if err := orderStore.Create(order, nil); err != nil {
			return err
		}

		for idx := range result.Plans {
			plan := result.Plans[idx]
			childProfit := decimal.Zero
			if pricingCtx != nil && idx < len(pricingCtx.Items) && pricingCtx.ProfitEligible {
				childProfit = pricingCtx.Items[idx].ProfitAmount
			}
			childOrder := &orderdomain.Order{
				OrderNo:                  buildChildOrderNo(order.OrderNo, idx+1),
				ParentID:                 &order.ID,
				UserID:                   order.UserID,
				GuestEmail:               order.GuestEmail,
				GuestPassword:            input.GuestPassword,
				GuestLocale:              order.GuestLocale,
				Status:                   constants.OrderStatusPendingPayment,
				Currency:                 plan.Currency,
				OriginalAmount:           money.FromDecimal(plan.TotalAmount),
				MemberDiscountAmount:     money.FromDecimal(plan.MemberDiscount),
				EnterpriseDiscountAmount: money.FromDecimal(plan.EnterpriseDiscount),
				DiscountAmount:           money.FromDecimal(plan.CouponDiscount),
				PromotionDiscountAmount:  money.FromDecimal(plan.PromotionDiscount),
				WholesaleDiscountAmount:  money.FromDecimal(plan.WholesaleDiscount),
				TotalAmount:              money.FromDecimal(normalizeOrderAmount(plan.TotalAmount.Sub(plan.CouponDiscount))),
				WalletPaidAmount:         money.FromDecimal(decimal.Zero),
				OnlinePaidAmount:         money.FromDecimal(normalizeOrderAmount(plan.TotalAmount.Sub(plan.CouponDiscount))),
				RefundedAmount:           money.FromDecimal(decimal.Zero),
				EnterpriseID:             result.EnterpriseID,
				CouponID:                 nil,
				PromotionID:              plan.Item.PromotionID,
				AffiliateProfileID:       affiliateProfileID,
				AffiliateCode:            affiliateCode,
				ExpiresAt:                &expiresAt,
				ClientIP:                 order.ClientIP,
				SourceDomain:             order.SourceDomain,
				RiskIP:                   order.RiskIP,
				CreatedAt:                now,
				UpdatedAt:                now,
			}
			if pricingCtx != nil {
				resellerID := pricingCtx.ResellerID
				childOrder.ResellerID = &resellerID
				childOrder.ResellerDomain = pricingCtx.Domain
				childOrder.ResellerProfitAmount = money.FromDecimal(childProfit)
			}
			if result.AppliedCoupon != nil && plan.CouponDiscount.GreaterThan(decimal.Zero) {
				childOrder.CouponID = &result.AppliedCoupon.ID
			}
			items := []orderdomain.OrderItem{plan.Item}
			if err := orderStore.Create(childOrder, items); err != nil {
				return err
			}
			if order.GroupBuy {
				groupBuyChildID = childOrder.ID
			}
			if len(items) > 0 {
				result.Plans[idx].Item = items[0]
				plan.Item = items[0]
				if pricingCtx != nil {
					pricingCtx.BindCreatedOrderItem(idx, childOrder.ID, items[0].ID)
				}
			}
			if plan.Item.FulfillmentType == constants.FulfillmentTypeKafudaGPT {
				terms := plan.DirectTerms
				recharge := kafudacontract.CheckoutInput{OrderID: childOrder.ID, CreatedAt: now,
					Snapshot: kafudacontract.CheckoutSnapshot{ProductID: plan.Item.ProductID, SKUID: plan.Item.SKUID, Plan: terms.Plan, Country: terms.Country, Product: terms.Product,
						PayMode: terms.PayMode, ProductCode: terms.ProductCode, PaymentProfile: terms.PaymentProfile, MaxCostCents: terms.MaxCostCents, AllowedKinds: append([]string(nil), terms.AllowedKinds...),
						CatalogRevision: plan.SKU.DirectCatalogRevision, Currency: plan.Currency, CostPrice: plan.Item.CostPrice, SellPrice: childOrder.TotalAmount}}
				if err := tx.KafudaGPT().CreateCheckout(recharge); err != nil {
					return err
				}
			}
			if plan.Item.FulfillmentType == constants.FulfillmentTypeAvanfinity && plan.AvanfinityTerms != nil {
				terms := plan.AvanfinityTerms
				recharge := avanfinitycontract.CheckoutInput{
					OrderID:   childOrder.ID,
					CreatedAt: now,
					Snapshot: avanfinitycontract.CheckoutSnapshot{
						CatalogRevision: plan.SKU.DirectCatalogRevision,
						ProductID:       plan.Item.ProductID,
						SKUID:           plan.Item.SKUID,
						Plan:            terms.Plan,
						Product:         terms.Product,
						Country:         terms.Country,
						Currency:        terms.Currency,
						ProductCode:     terms.ProductCode,
						PaymentProfile:  terms.PaymentProfile,
						SellCurrency:    plan.Currency,
						CostPrice:       plan.Item.CostPrice,
						SellPrice:       childOrder.TotalAmount,
						MaxCostCents:    terms.MaxCostCents,
					},
				}
				if err := tx.Avanfinity().CreateCheckout(recharge); err != nil {
					return err
				}
			}
			if plan.Item.FulfillmentType == constants.FulfillmentTypeQuefaHosted && plan.QuefaTerms != nil {
				terms := plan.QuefaTerms
				qInput := quefacontract.CheckoutInput{
					GroupBuy:           order.GroupBuy,
					OrderID:            childOrder.ID,
					ParentOrderID:      order.ID,
					ProductID:          plan.Item.ProductID,
					SKUID:              plan.Item.SKUID,
					ProductCode:        terms.ProductCode,
					CollectionMode:     terms.CollectionMode,
					DeliveryMode:       terms.DeliveryMode,
					CostFloorAmount:    money.FromDecimal(terms.CostFloor),
					SettlementCurrency: terms.SettlementCurrency,
					MerchantOrderNo:    childOrder.OrderNo,
					CreatedAt:          now,
				}
				if err := tx.Quefa().CreateCheckout(qInput); err != nil {
					return err
				}
			}

			if strings.TrimSpace(plan.Item.FulfillmentType) == constants.FulfillmentTypeAuto {
				secretRepo := tx.CardSecrets()
				rows, err := secretRepo.ListAvailableByProductForUpdate(plan.Item.ProductID, plan.Item.SKUID, plan.Item.Quantity)
				if err != nil {
					return err
				}
				if len(rows) < plan.Item.Quantity {
					return ErrCardSecretInsufficient
				}
				ids := make([]uint, 0, len(rows))
				for _, row := range rows {
					ids = append(ids, row.ID)
				}
				affected, err := secretRepo.Reserve(ids, childOrder.ID, now)
				if err != nil {
					return err
				}
				if int(affected) != len(ids) {
					return ErrCardSecretInsufficient
				}
			}
			if strings.TrimSpace(plan.Item.FulfillmentType) == constants.FulfillmentTypeManual &&
				plan.SKU != nil &&
				productdomain.ShouldEnforceManualSKUStock(plan.Product, plan.SKU) {
				affected, err := productSKURepo.ReserveManualStock(plan.Item.SKUID, plan.Item.Quantity)
				if err != nil {
					return err
				}
				if affected == 0 {
					return ErrManualStockInsufficient
				}
			}
		}

		if result.AppliedCoupon != nil {
			couponRepo := tx.Coupons()
			usageRepo := tx.CouponUsages()
			lockedCoupon, err := couponRepo.GetByIDForUpdate(result.AppliedCoupon.ID)
			if err != nil {
				return err
			}
			if lockedCoupon == nil {
				return couponcontract.ErrNotFound
			}
			if lockedCoupon.UsageLimit > 0 && lockedCoupon.UsedCount >= lockedCoupon.UsageLimit {
				return couponcontract.ErrUsageLimit
			}
			if lockedCoupon.PerUserLimit > 0 && input.UserID != 0 {
				count, err := usageRepo.CountByUser(lockedCoupon.ID, input.UserID)
				if err != nil {
					return err
				}
				if int(count) >= lockedCoupon.PerUserLimit {
					return couponcontract.ErrPerUserLimit
				}
			}
			usage := &coupondomain.CouponUsage{
				CouponID:       result.AppliedCoupon.ID,
				UserID:         input.UserID,
				OrderID:        order.ID,
				DiscountAmount: money.FromDecimal(result.DiscountAmount),
				CreatedAt:      now,
			}
			if err := usageRepo.Create(usage); err != nil {
				return err
			}
			if err := couponRepo.IncrementUsedCount(result.AppliedCoupon.ID, 1); err != nil {
				return err
			}
		}
		if pricingCtx != nil {
			resellerRepo := tx.ResellerOrders()
			if err := resellerRepo.CreateOrderSnapshot(pricingCtx.BuildSnapshot(order.ID, now)); err != nil {
				return err
			}
		}
		if order.GroupBuy {
			if groupBuyChildID == 0 || !pricing.Cost.Equal(result.Plans[0].Item.CostPrice.Decimal) ||
				s.groupBuy.Reserve(tx.GroupBuyTx(), pricing, order.ID, groupBuyChildID) != nil {
				return groupbuy.ErrRequote
			}
		}
		return nil
	})
	if err != nil {
		if order.GroupBuy {
			// A competing request may have committed while we waited for the product lock.
			if existing, replayErr := s.createdGroupBuy(input); existing != nil || replayErr != nil {
				return existing, replayErr
			}
			if errors.Is(err, groupbuy.ErrRequote) {
				return nil, err
			}
		}
		for _, couponErr := range []error{
			couponcontract.ErrNotFound,
			couponcontract.ErrUsageLimit,
			couponcontract.ErrPerUserLimit,
		} {
			if errors.Is(err, couponErr) {
				return nil, err
			}
		}
		for _, riskErr := range []error{
			orderriskcontract.ErrClientIPUnavailable,
			orderriskcontract.ErrTooManyPendingOrders,
			orderriskcontract.ErrProductQuantityLimit,
			orderriskcontract.ErrPendingProductQuantityLimit,
			orderriskcontract.ErrOrderRateLimited,
		} {
			if errors.Is(err, riskErr) {
				return nil, err
			}
		}
		if errors.Is(err, ErrProductNotAvailable) {
			return nil, ErrProductNotAvailable
		}
		if errors.Is(err, ErrProductInvoiceDisabled) {
			return nil, ErrProductInvoiceDisabled
		}
		if errors.Is(err, ErrCardSecretInsufficient) {
			return nil, ErrCardSecretInsufficient
		}
		if errors.Is(err, ErrManualStockInsufficient) {
			return nil, ErrManualStockInsufficient
		}
		return nil, ErrOrderCreateFailed
	}

	if s.queueClient != nil {
		if err := s.queueClient.EnqueueTimeoutCancel(order.ID, time.Duration(expireMinutes)*time.Minute); err != nil {
			logger.Errorw("order_enqueue_timeout_cancel_failed",
				"order_id", order.ID,
				"order_no", order.OrderNo,
				"error", err,
			)
			full, fetchErr := s.orderStore.GetByID(order.ID)
			if fetchErr != nil {
				logger.Errorw("order_fetch_for_timeout_rollback_failed",
					"order_id", order.ID,
					"order_no", order.OrderNo,
					"error", fetchErr,
				)
			} else if full != nil {
				if cancelErr := s.cancelOrderWithChildren(full, true); cancelErr != nil {
					logger.Errorw("order_timeout_rollback_cancel_failed",
						"order_id", order.ID,
						"order_no", order.OrderNo,
						"error", cancelErr,
					)
				}
			}
			return nil, ErrQueueUnavailable
		}
	}

	full, err := s.orderStore.GetByID(order.ID)
	if err == nil && full != nil {
		FillOrderItemsFromChildren(full)
		return full, nil
	}
	FillOrderItemsFromChildren(order)
	return order, nil
}

func (s *OrderService) checkOrderRisk(input *orderCreateParams, consumeRateLimit bool) error {
	if input == nil {
		return nil
	}
	input.ClientIP = strings.TrimSpace(input.ClientIP)
	input.RiskIP = orderriskcontract.NormalizeRiskIP(input.ClientIP)
	input.RiskPaymentExpireMinutes = 0
	input.RiskCheckResult = orderriskcontract.CheckResult{}
	if s.riskControlSvc == nil || input.SkipRiskControl {
		return nil
	}
	result, err := s.riskControlSvc.CheckOrderAllowed(buildRiskCheckInput(*input, consumeRateLimit))
	if err != nil {
		return err
	}
	input.RiskIP = result.RiskIP
	input.RiskPaymentExpireMinutes = result.PaymentExpireMinutes
	input.RiskCheckResult = result
	return nil
}

func buildRiskCheckInput(input orderCreateParams, consumeRateLimit bool) orderriskcontract.CheckInput {
	items := make([]orderriskcontract.OrderItem, 0, len(input.Items))
	for _, item := range input.Items {
		items = append(items, orderriskcontract.OrderItem{ProductID: item.ProductID, Quantity: item.Quantity})
	}
	return orderriskcontract.CheckInput{
		UserID:           input.UserID,
		ClientIP:         input.ClientIP,
		RiskIP:           input.RiskIP,
		IsGuest:          input.IsGuest,
		SkipIPCheck:      input.SkipIPRiskControl,
		ConsumeRateLimit: consumeRateLimit,
		Items:            items,
	}
}

func generateOrderNo() string {
	return serial.Generate("DJ")
}

// guestPasswordMinLength 游客订单密码最小长度
const guestPasswordMinLength = 6

func validateGuestPassword(password string) error {
	password = strings.TrimSpace(password)
	if password == "" {
		return ErrGuestPasswordRequired
	}
	if len([]rune(password)) < guestPasswordMinLength {
		return ErrGuestPasswordTooShort
	}
	return nil
}
