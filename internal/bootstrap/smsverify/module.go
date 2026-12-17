package smsverifywiring

import (
	"errors"
	"strings"
	"time"

	"github.com/dujiao-next/internal/constants"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	couponapp "github.com/dujiao-next/internal/modules/coupon/application"
	couponcontract "github.com/dujiao-next/internal/modules/coupon/contract"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	smsapp "github.com/dujiao-next/internal/modules/smsverify/application"
	smscontract "github.com/dujiao-next/internal/modules/smsverify/contract"
	smsstore "github.com/dujiao-next/internal/modules/smsverify/infrastructure/gormstore"
	smsprovider "github.com/dujiao-next/internal/modules/smsverify/infrastructure/provider"
	smshttp "github.com/dujiao-next/internal/modules/smsverify/transport/http"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	"github.com/dujiao-next/internal/queue"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
)

const smsVerifyRoutePath = "/sms"

// Module bundles all runtime services and HTTP handlers for the smsverify module.
type Module struct {
	Store   smscontract.Store
	Config  *smsapp.ConfigService
	Catalog *smsapp.CatalogService
	Orders  *smsapp.OrderService
	Handler *smshttp.Handler
}

// Dependencies holds the cross-module collaborators required to assemble smsverify.
type Dependencies struct {
	DB               *gorm.DB
	AppSecretKey     string
	AdminPath        string
	WalletService    *walletapp.Service
	QueueClient      *queue.Client
	CouponStore      *coupongormstore.Store
	CouponUsageStore *coupongormstore.UsageStore
	UserStore        usercontract.Store
}

type walletAdapter struct {
	wallet *walletapp.Service
}

func (a walletAdapter) Debit(userID uint, amount money.Amount, currency, reference, remark string) error {
	return a.wallet.DebitByReference(userID, amount, currency, constants.WalletTxnTypeSmsVerifyPay, reference, remark)
}

func (a walletAdapter) Refund(userID uint, amount money.Amount, currency, reference, remark string) error {
	return a.wallet.CreditByReference(userID, amount, currency, constants.WalletTxnTypeSmsVerifyRefund, reference, remark)
}

type queueAdapter struct {
	client *queue.Client
}

func (q queueAdapter) EnqueuePollOrder(orderID uint, delay time.Duration) error {
	if q.client == nil {
		return nil
	}
	return q.client.EnqueueSmsVerifyPollOrder(orderID, delay)
}

// New assembles the smsverify module independently of the global container.
func New(deps Dependencies) *Module {
	store := smsstore.New(deps.DB)
	configSvc := smsapp.NewConfigService(store, deps.AppSecretKey, smsprovider.NewGateway)
	configSvc.SetAdminPath(deps.AdminPath)
	catalogSvc := smsapp.NewCatalogService(store, configSvc)
	var walletPort smscontract.WalletPort
	if deps.WalletService != nil {
		walletPort = walletAdapter{wallet: deps.WalletService}
	}
	orderSvc := smsapp.NewOrderService(store, configSvc, catalogSvc, walletPort, queueAdapter{client: deps.QueueClient})
	if deps.CouponStore != nil && deps.CouponUsageStore != nil {
		orderSvc.SetCouponPort(NewCouponAdapter(deps.DB, deps.CouponStore, deps.CouponUsageStore, deps.UserStore))
	}
	handler := smshttp.NewHandler(configSvc, catalogSvc, orderSvc)
	return &Module{
		Store:   store,
		Config:  configSvc,
		Catalog: catalogSvc,
		Orders:  orderSvc,
		Handler: handler,
	}
}

// NewCouponAdapter constructs a SQLite/Postgres-safe CouponPort backed by the coupon module stores.
func NewCouponAdapter(
	db *gorm.DB,
	coupons *coupongormstore.Store,
	usages *coupongormstore.UsageStore,
	users usercontract.Store,
) smscontract.CouponPort {
	return couponAdapter{
		db:      db,
		coupons: coupons,
		usages:  usages,
		users:   users,
	}
}

type couponAdapter struct {
	db      *gorm.DB
	coupons *coupongormstore.Store
	usages  *coupongormstore.UsageStore
	users   usercontract.Store
}

func smsCouponUsageReference(orderNo string) string {
	return "sms_verify:" + strings.TrimSpace(orderNo)
}

func (a couponAdapter) readMemberLevelID(userID uint) uint {
	if a.users == nil || userID == 0 {
		return 0
	}
	u, err := a.users.GetByID(userID)
	if err != nil || u == nil {
		return 0
	}
	return u.MemberLevelID
}

func (a couponAdapter) readSMSProductIDs() ([]uint, error) {
	if a.db == nil || !a.db.Migrator().HasTable(&productdomain.Product{}) {
		return nil, nil
	}
	var ids []uint
	err := a.db.Model(&productdomain.Product{}).
		Where("deleted_at IS NULL AND route_path = ?", smsVerifyRoutePath).
		Pluck("id", &ids).Error
	if err != nil {
		return nil, err
	}
	return ids, nil
}

func buildSMSEligibilityItems(coupon *coupondomain.Coupon, smsProductIDs []uint, originalAmount money.Amount) []couponcontract.EligibilityItem {
	productID := uint(0)
	if coupon != nil && strings.EqualFold(strings.TrimSpace(coupon.ScopeType), constants.ScopeTypeProduct) && len(smsProductIDs) > 0 {
		if scopeIDs, err := coupondomain.DecodeScopeIDs(coupon.ScopeRefIDs); err == nil && len(scopeIDs) > 0 {
			for _, pid := range smsProductIDs {
				if _, ok := scopeIDs[pid]; ok {
					productID = pid
					break
				}
			}
		}
	}
	return []couponcontract.EligibilityItem{
		{
			ProductID:  productID,
			SKUID:      0,
			Quantity:   1,
			TotalPrice: originalAmount,
		},
	}
}

func buildCouponQuote(coupon *coupondomain.Coupon, originalAmount, discount money.Amount) *smscontract.CouponQuote {
	origDec := originalAmount.Decimal.Round(2)
	discDec := discount.Decimal.Round(2)
	if discDec.IsNegative() {
		discDec = decimal.Zero
	}
	if discDec.GreaterThan(origDec) {
		discDec = origDec
	}
	finalDec := origDec.Sub(discDec).Round(2)
	if finalDec.IsNegative() {
		finalDec = decimal.Zero
	}
	return &smscontract.CouponQuote{
		CouponID:       coupon.ID,
		CouponCode:     coupon.Code,
		DiscountAmount: money.FromDecimal(discDec),
		FinalAmount:    money.FromDecimal(finalDec),
	}
}

func (a couponAdapter) Preview(userID uint, couponCode string, originalAmount money.Amount) (*smscontract.CouponQuote, error) {
	if a.coupons == nil || a.usages == nil {
		return nil, smscontract.ErrCouponInvalid
	}
	code := strings.TrimSpace(couponCode)
	if code == "" {
		return nil, smscontract.ErrCouponInvalid
	}
	memberLevelID := a.readMemberLevelID(userID)
	found, err := a.coupons.GetByCode(code)
	if err != nil {
		return nil, err
	}
	if found == nil {
		return nil, smscontract.ErrCouponNotFound
	}
	var smsPIDs []uint
	if strings.EqualFold(strings.TrimSpace(found.ScopeType), constants.ScopeTypeProduct) {
		smsPIDs, err = a.readSMSProductIDs()
		if err != nil {
			return nil, err
		}
	}
	items := buildSMSEligibilityItems(found, smsPIDs, originalAmount)
	discount, applied, err := couponapp.NewService(a.coupons, a.usages).ApplyCoupon(
		originalAmount,
		code,
		userID,
		items,
		false,
		memberLevelID,
	)
	if err != nil {
		return nil, mapCouponError(err)
	}
	return buildCouponQuote(applied, originalAmount, discount), nil
}

func (a couponAdapter) Consume(userID uint, couponCode string, orderNo string, originalAmount money.Amount) (*smscontract.CouponQuote, error) {
	if a.db == nil || a.coupons == nil || a.usages == nil {
		return nil, smscontract.ErrCouponInvalid
	}
	code := strings.TrimSpace(couponCode)
	ref := smsCouponUsageReference(orderNo)
	if code == "" || strings.TrimSpace(orderNo) == "" {
		return nil, smscontract.ErrCouponInvalid
	}

	// Pre-read external tables OUTSIDE the write transaction to respect SQLite MaxOpenConns=1.
	memberLevelID := a.readMemberLevelID(userID)
	smsPIDs, err := a.readSMSProductIDs()
	if err != nil {
		return nil, err
	}

	var quote *smscontract.CouponQuote
	err = a.db.Transaction(func(tx *gorm.DB) error {
		txCoupons := a.coupons.WithTx(tx)
		txUsages := a.usages.WithTx(tx)

		found, err := txCoupons.GetByCode(code)
		if err != nil {
			return err
		}
		if found == nil {
			return couponcontract.ErrNotFound
		}

		locked, err := txCoupons.GetByIDForUpdate(found.ID)
		if err != nil {
			return err
		}
		if locked == nil {
			return couponcontract.ErrNotFound
		}

		items := buildSMSEligibilityItems(locked, smsPIDs, originalAmount)
		discount, applied, err := couponapp.NewService(txCoupons, txUsages).ApplyCoupon(
			originalAmount,
			locked.Code,
			userID,
			items,
			false,
			memberLevelID,
		)
		if err != nil {
			return err
		}

		// Re-check atomic counters on the locked row.
		if locked.UsageLimit > 0 && locked.UsedCount >= locked.UsageLimit {
			return couponcontract.ErrUsageLimit
		}
		if locked.PerUserLimit > 0 && userID != 0 {
			count, err := txUsages.CountByUser(locked.ID, userID)
			if err != nil {
				return err
			}
			if int(count) >= locked.PerUserLimit {
				return couponcontract.ErrPerUserLimit
			}
		}

		q := buildCouponQuote(applied, originalAmount, discount)
		usage := &coupondomain.CouponUsage{
			CouponID:       locked.ID,
			UserID:         userID,
			OrderID:        0,
			Reference:      ref,
			DiscountAmount: q.DiscountAmount,
			CreatedAt:      time.Now(),
		}
		if err := txUsages.Create(usage); err != nil {
			return err
		}
		if err := txCoupons.IncrementUsedCount(locked.ID, 1); err != nil {
			return err
		}
		quote = q
		return nil
	})
	if err != nil {
		return nil, mapCouponError(err)
	}
	return quote, nil
}

func (a couponAdapter) Release(orderNo string) error {
	if a.db == nil || a.coupons == nil || a.usages == nil {
		return nil
	}
	ref := smsCouponUsageReference(orderNo)
	if strings.TrimSpace(orderNo) == "" {
		return nil
	}
	return a.db.Transaction(func(tx *gorm.DB) error {
		txCoupons := a.coupons.WithTx(tx)
		txUsages := a.usages.WithTx(tx)

		usages, err := txUsages.ListByReference(ref)
		if err != nil {
			return err
		}
		if len(usages) == 0 {
			return nil
		}
		if err := txUsages.DeleteByReference(ref); err != nil {
			return err
		}
		counts := make(map[uint]int, len(usages))
		for _, usage := range usages {
			if usage.CouponID > 0 {
				counts[usage.CouponID]++
			}
		}
		for couponID, count := range counts {
			if count <= 0 {
				continue
			}
			if _, err := txCoupons.GetByIDForUpdate(couponID); err != nil {
				return err
			}
			if err := txCoupons.DecrementUsedCount(couponID, count); err != nil {
				return err
			}
		}
		return nil
	})
}

func mapCouponError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, couponcontract.ErrInvalid):
		return smscontract.ErrCouponInvalid
	case errors.Is(err, couponcontract.ErrNotFound):
		return smscontract.ErrCouponNotFound
	case errors.Is(err, couponcontract.ErrInactive):
		return smscontract.ErrCouponInactive
	case errors.Is(err, couponcontract.ErrNotStarted):
		return smscontract.ErrCouponNotStarted
	case errors.Is(err, couponcontract.ErrExpired):
		return smscontract.ErrCouponExpired
	case errors.Is(err, couponcontract.ErrUsageLimit):
		return smscontract.ErrCouponUsageLimit
	case errors.Is(err, couponcontract.ErrPerUserLimit):
		return smscontract.ErrCouponPerUserLimit
	case errors.Is(err, couponcontract.ErrMinAmount):
		return smscontract.ErrCouponMinAmount
	case errors.Is(err, couponcontract.ErrScopeInvalid):
		return smscontract.ErrCouponScopeInvalid
	case errors.Is(err, couponcontract.ErrPaymentRoleNotAllowed):
		return smscontract.ErrCouponPaymentRoleNotAllowed
	case errors.Is(err, couponcontract.ErrPaymentRoleGuestOnly):
		return smscontract.ErrCouponPaymentRoleGuestOnly
	case errors.Is(err, couponcontract.ErrPaymentRoleMemberOnly):
		return smscontract.ErrCouponPaymentRoleMemberOnly
	case errors.Is(err, couponcontract.ErrMemberLevelNotAllowed):
		return smscontract.ErrCouponMemberLevelNotAllowed
	case errors.Is(err, couponcontract.ErrOwnerMismatch):
		return smscontract.ErrCouponOwnerMismatch
	default:
		return err
	}
}
