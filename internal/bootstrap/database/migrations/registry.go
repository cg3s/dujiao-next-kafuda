package migrations

import (
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/platform/database/gormdb"
	"gorm.io/gorm"

	affiliatedomain "github.com/dujiao-next/internal/modules/affiliate/domain"
	apicredentialdomain "github.com/dujiao-next/internal/modules/apicredential/domain"
	auditlogdomain "github.com/dujiao-next/internal/modules/auditlog/domain"
	cardsecretdomain "github.com/dujiao-next/internal/modules/cardsecret/domain"
	cartdomain "github.com/dujiao-next/internal/modules/cart/domain"
	categorydomain "github.com/dujiao-next/internal/modules/catalog/category/domain"
	mappingdomain "github.com/dujiao-next/internal/modules/catalog/mapping/domain"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	channelclientdomain "github.com/dujiao-next/internal/modules/channelclient/domain"
	contentdomain "github.com/dujiao-next/internal/modules/content/domain"
	contentstore "github.com/dujiao-next/internal/modules/content/infrastructure/gormstore"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	downstreamcallbackdomain "github.com/dujiao-next/internal/modules/downstreamcallback/domain"
	enterprisegormstore "github.com/dujiao-next/internal/modules/enterprise/infrastructure/gormstore"
	fulfillmentdomain "github.com/dujiao-next/internal/modules/fulfillment/domain"
	giftcarddomain "github.com/dujiao-next/internal/modules/giftcard/domain"
	groupbuydomain "github.com/dujiao-next/internal/modules/groupbuy/domain"
	admindomain "github.com/dujiao-next/internal/modules/identity/admin/domain"
	adminapitokendomain "github.com/dujiao-next/internal/modules/identity/adminapitoken/domain"
	emailverificationdomain "github.com/dujiao-next/internal/modules/identity/emailverification/domain"
	externalidentitydomain "github.com/dujiao-next/internal/modules/identity/externalidentity/domain"
	invitecodedomain "github.com/dujiao-next/internal/modules/identity/invitecode/domain"
	memberviewdomain "github.com/dujiao-next/internal/modules/identity/memberview/domain"
	userdomain "github.com/dujiao-next/internal/modules/identity/user/domain"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	memberleveldomain "github.com/dujiao-next/internal/modules/memberlevel/domain"
	notificationdomain "github.com/dujiao-next/internal/modules/notification/domain"
	orderdomain "github.com/dujiao-next/internal/modules/order/domain"
	orderriskcontract "github.com/dujiao-next/internal/modules/orderrisk/contract"
	orderriskdomain "github.com/dujiao-next/internal/modules/orderrisk/domain"
	paymentdomain "github.com/dujiao-next/internal/modules/payment/domain"
	pointsstore "github.com/dujiao-next/internal/modules/points/infrastructure/gormstore"
	procurementdomain "github.com/dujiao-next/internal/modules/procurement/domain"
	promotiondomain "github.com/dujiao-next/internal/modules/promotion/domain"
	reconciliationdomain "github.com/dujiao-next/internal/modules/reconciliation/domain"
	resellerstore "github.com/dujiao-next/internal/modules/reseller/infrastructure/gormstore"
	reviewdomain "github.com/dujiao-next/internal/modules/review/domain"
	settingsstore "github.com/dujiao-next/internal/modules/settings/infrastructure/gormstore"
	shopbotdomain "github.com/dujiao-next/internal/modules/shopbot/domain"
	siteconnectiondomain "github.com/dujiao-next/internal/modules/siteconnection/domain"
	smsverifydomain "github.com/dujiao-next/internal/modules/smsverify/domain"
	broadcastdomain "github.com/dujiao-next/internal/modules/telegram/broadcast/domain"
	ticketdomain "github.com/dujiao-next/internal/modules/ticket/domain"
	vcardstore "github.com/dujiao-next/internal/modules/vcard/infrastructure/gormstore"
	walletdomain "github.com/dujiao-next/internal/modules/wallet/domain"
	"github.com/dujiao-next/internal/plugin/directfulfillment"
	_ "github.com/dujiao-next/internal/plugins/avanfinity"
	_ "github.com/dujiao-next/internal/plugins/kafudagpt"
	_ "github.com/dujiao-next/internal/plugins/orbitcard"
)

// AutoMigrate owns the application-wide schema registry and ordered data migrations.
func AutoMigrate() error {
	db := gormdb.DB
	if err := db.AutoMigrate(groupbuydomain.Models()...); err != nil {
		return err
	}
	if err := db.AutoMigrate(
		&admindomain.Admin{},
		&adminapitokendomain.Token{},
		&userdomain.User{},
		&memberviewdomain.Session{},
		&externalidentitydomain.Identity{},
		&invitecodedomain.InviteCode{},
		&affiliatedomain.Profile{},
		&affiliatedomain.Click{},
		&affiliatedomain.Commission{},
		&affiliatedomain.WithdrawRequest{},
		&walletdomain.Account{},
		&walletdomain.Transaction{},
		&walletdomain.RechargeOrder{},
		&auditlogdomain.UserLoginLog{},
		&auditlogdomain.AuthzAuditLog{},
		&notificationdomain.NotificationLog{},
		&auditlogdomain.AdminLoginLog{},
		&emailverificationdomain.Code{},
		&orderdomain.Order{},
		&orderdomain.InvoiceReissue{},
		&orderdomain.OrderItem{},
		&orderdomain.OrderRefundRecord{},
		&orderdomain.SelfRefund{},
		&orderdomain.RefundPolicy{},
		&orderriskdomain.LockKey{},
		&cartdomain.Item{},
		&paymentdomain.PaymentChannel{},
		&paymentdomain.Payment{},
		&cardsecretdomain.Secret{},
		&cardsecretdomain.Batch{},
		&giftcarddomain.GiftCard{},
		&giftcarddomain.GiftCardBatch{},
		&fulfillmentdomain.Fulfillment{},
		&coupondomain.Coupon{},
		&coupondomain.CouponUsage{},
		&promotiondomain.Promotion{},
		&categorydomain.Category{},
		&productdomain.Product{},
		&productdomain.ProductSKU{},
		&contentdomain.Post{},
		&contentdomain.PostProduct{},
		&contentdomain.PostCategory{},
		&contentdomain.PostTag{},
		&contentdomain.PostTagLink{},
		&contentdomain.Banner{},
		&settingsstore.SettingRecord{},
		&apicredentialdomain.ApiCredential{},
		&siteconnectiondomain.Connection{},
		&mappingdomain.Mapping{},
		&mappingdomain.SKUMapping{},
		&procurementdomain.Order{},
		&downstreamcallbackdomain.OrderRef{},
		&reconciliationdomain.Job{},
		&reconciliationdomain.Item{},
		&channelclientdomain.Client{},
		&broadcastdomain.Broadcast{},
		&memberleveldomain.MemberLevel{},
		&memberleveldomain.MemberLevelPrice{},
		&memberleveldomain.UserProductPrice{},
		&contentdomain.Media{},
		&smsverifydomain.Setting{},
		&smsverifydomain.CatalogCache{},
		&smsverifydomain.ActivationOrder{},
		&lotterydomain.Campaign{},
		&lotterydomain.Prize{},
		&lotterydomain.Grant{},
		&lotterydomain.PrizeCode{},
		&lotterydomain.Record{},
		&reviewdomain.Review{},
		&shopbotdomain.Config{},
		&shopbotdomain.Subscription{},
		&shopbotdomain.ChatLanguage{},
		&shopbotdomain.StaffBinding{},
		&shopbotdomain.StaffLink{},
		&shopbotdomain.StaffLog{},
		&shopbotdomain.StaffPrompt{},
		&ticketdomain.Ticket{},
		&ticketdomain.Active{},
		&ticketdomain.Message{},
		&ticketdomain.Note{},
		&ticketdomain.Event{},
		&ticketdomain.Read{},
		&ticketdomain.Request{},
		&ticketdomain.Outbox{},
		&ticketdomain.Attachment{},
		&ticketdomain.OperatorAlert{},
	); err != nil {
		return err
	}

	if err := ensureUserOAuthIdentityUserProviderUniqueIndex(); err != nil {
		return err
	}
	if err := backfillPendingOrderRiskIPs(db); err != nil {
		return err
	}
	for _, plugin := range directfulfillment.All() {
		if models := plugin.AutoMigrateModels(); len(models) > 0 {
			if err := db.AutoMigrate(models...); err != nil {
				return err
			}
		}
		if err := plugin.PostMigrate(db); err != nil {
			return err
		}
	}
	if err := pointsstore.Migrate(db); err != nil {
		return err
	}
	if err := resellerstore.Migrate(db); err != nil {
		return err
	}
	if err := db.AutoMigrate(vcardstore.Models()...); err != nil {
		return err
	}
	if err := db.AutoMigrate(enterprisegormstore.AutoMigrateModels()...); err != nil {
		return err
	}
	if err := contentstore.BackfillBlogMetadata(db); err != nil {
		return err
	}
	if err := migrateCartSKUUniqueIndex(); err != nil {
		return err
	}
	if err := ensureProductSKUMigration(); err != nil {
		return err
	}
	if err := ensureManualStockRemainingMigration(); err != nil {
		return err
	}
	if err := ensureCategoryParentMigration(); err != nil {
		return err
	}
	if err := ensurePaymentProviderBepusdtRenameMigration(); err != nil {
		return err
	}
	if err := ensurePaymentChannelBepusdtConfigMigration(); err != nil {
		return err
	}
	if err := ensurePaymentFeePolicyMigration(); err != nil {
		return err
	}
	if err := ensureOrderRefundPaymentFeeMigration(); err != nil {
		return err
	}
	if err := ensureOrderItemOriginalPriceMigration(); err != nil {
		return err
	}
	if err := ensureProductAffiliateRateMigration(); err != nil {
		return err
	}
	if err := ensureGroupBuySnapshotMigration(); err != nil {
		return err
	}
	if err := ensureCartForeignKeyConstraints(); err != nil {
		return err
	}
	if err := ensureProcurementOrderForeignKeyConstraint(); err != nil {
		return err
	}
	if db.Migrator().HasColumn(&productdomain.Product{}, "price_currency") {
		if err := db.Migrator().DropColumn(&productdomain.Product{}, "price_currency"); err != nil {
			return err
		}
	}
	return nil
}

// backfillPendingOrderRiskIPs 只迁移仍可能占用库存的在途订单，避免启动时扫描全部历史订单。
func backfillPendingOrderRiskIPs(db *gorm.DB) error {
	type orderIPRow struct {
		ID       uint
		ClientIP string
	}
	var rows []orderIPRow
	if err := db.Model(&orderdomain.Order{}).
		Select("id", "client_ip").
		Where("deleted_at IS NULL AND status = ? AND (risk_ip IS NULL OR risk_ip = '') AND client_ip <> ''", constants.OrderStatusPendingPayment).
		Find(&rows).Error; err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		for _, row := range rows {
			riskIP := orderriskcontract.NormalizeRiskIP(row.ClientIP)
			if riskIP == "" {
				continue
			}
			if err := tx.Model(&orderdomain.Order{}).
				Where("id = ? AND (risk_ip IS NULL OR risk_ip = '')", row.ID).
				UpdateColumn("risk_ip", riskIP).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
