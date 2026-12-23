package enterprisewiring

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"gorm.io/gorm"

	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/crypto"
	productdomain "github.com/dujiao-next/internal/modules/catalog/product/domain"
	productgormstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	coupondomain "github.com/dujiao-next/internal/modules/coupon/domain"
	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	enterpriseapp "github.com/dujiao-next/internal/modules/enterprise/application"
	enterprisecontract "github.com/dujiao-next/internal/modules/enterprise/contract"
	enterprisedomain "github.com/dujiao-next/internal/modules/enterprise/domain"
	enterprisegormstore "github.com/dujiao-next/internal/modules/enterprise/infrastructure/gormstore"
	enterprisehttp "github.com/dujiao-next/internal/modules/enterprise/transport/http"
	emailverificationcontract "github.com/dujiao-next/internal/modules/identity/emailverification/contract"
	emailverificationdomain "github.com/dujiao-next/internal/modules/identity/emailverification/domain"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	lotterydomain "github.com/dujiao-next/internal/modules/lottery/domain"
	notificationsmtp "github.com/dujiao-next/internal/modules/notification/infrastructure/smtp"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	"github.com/dujiao-next/internal/shared/mailbrand"
)

// Module bundles all runtime services and HTTP handlers for the enterprise module.
type Module struct {
	Store         enterprisecontract.Store
	Enterprises   *enterpriseapp.EnterpriseService
	Prices        *enterpriseapp.PriceService
	Coupons       *enterpriseapp.CouponGrantService
	Verifications *enterpriseapp.VerificationService
	AdminHandler  *enterprisehttp.AdminHandler
	UserHandler   *enterprisehttp.UserHandler
}

// Dependencies holds the cross-module collaborators required to assemble the enterprise module.
type Dependencies struct {
	DB                 *gorm.DB
	SecretKey          string
	SettingService     *settingsapp.Service
	VerifyCodeStore    emailverificationcontract.Store
	EmailSender        *notificationsmtp.Service
	EmailBrandResolver mailbrand.Resolver
	UserStore          usercontract.Store
	CouponStore        *coupongormstore.Store
	ProductStore       *productgormstore.ProductStore
	ProductSKUStore    *productgormstore.SKUStore
}

// New assembles the enterprise module and all its cross-module adapters.
func New(deps Dependencies) *Module {
	store := enterprisegormstore.New(deps.DB)
	settingPort := settingAdapter{svc: deps.SettingService}
	couponPort := couponAdapter{db: deps.DB, store: deps.CouponStore}
	productPort := productAdapter{db: deps.DB, products: deps.ProductStore, skus: deps.ProductSKUStore}
	verifyCodePort := verifyCodeAdapter{db: deps.DB, store: deps.VerifyCodeStore}
	userLocalePort := userLocaleAdapter{store: deps.UserStore}
	brandPort := emailBrandAdapter{resolver: deps.EmailBrandResolver}

	var emailPort enterprisecontract.EmailSender
	if deps.EmailSender != nil {
		emailPort = deps.EmailSender
	}

	var encryptKey []byte
	if deps.SecretKey != "" {
		encryptKey = crypto.DeriveKey("enterprise-work-email:" + deps.SecretKey)
	}

	enterpriseSvc := enterpriseapp.NewEnterpriseService(store, settingPort, couponPort)
	priceSvc := enterpriseapp.NewPriceService(store, productPort, settingPort)
	couponSvc := enterpriseapp.NewCouponGrantService(store, couponPort, settingPort)
	verifySvc := enterpriseapp.NewVerificationService(
		store,
		settingPort,
		verifyCodePort,
		emailPort,
		brandPort,
		userLocalePort,
		priceSvc,
		couponSvc,
		encryptKey,
	)

	adminHandler := enterprisehttp.NewAdminHandler(enterpriseSvc, priceSvc, couponSvc, verifySvc)
	userHandler := enterprisehttp.NewUserHandler(verifySvc, couponSvc)

	return &Module{
		Store:         store,
		Enterprises:   enterpriseSvc,
		Prices:        priceSvc,
		Coupons:       couponSvc,
		Verifications: verifySvc,
		AdminHandler:  adminHandler,
		UserHandler:   userHandler,
	}
}

// --- Adapters ---

type settingAdapter struct {
	svc *settingsapp.Service
}

func (a settingAdapter) GetEnterpriseSettings() (enterprisedomain.Settings, error) {
	defaults := enterprisedomain.DefaultSettings()
	if a.svc == nil {
		return defaults, nil
	}
	raw, err := a.svc.GetByKey(enterprisedomain.SettingKeyEnterpriseAuth)
	if err != nil || len(raw) == 0 {
		return defaults, err
	}
	bytes, err := json.Marshal(raw)
	if err != nil {
		return defaults, err
	}
	out := defaults
	if err := json.Unmarshal(bytes, &out); err != nil {
		return defaults, err
	}
	return out, nil
}

func (a settingAdapter) SaveEnterpriseSettings(s enterprisedomain.Settings) error {
	if a.svc == nil {
		return nil
	}
	bytes, err := json.Marshal(s)
	if err != nil {
		return err
	}
	var payload map[string]interface{}
	if err := json.Unmarshal(bytes, &payload); err != nil {
		return err
	}
	_, err = a.svc.Update(enterprisedomain.SettingKeyEnterpriseAuth, payload)
	return err
}

type verifyCodeAdapter struct {
	db    *gorm.DB
	store emailverificationcontract.Store
}

func (a verifyCodeAdapter) Create(rec *enterprisecontract.VerifyCodeRecord) error {
	if a.store == nil {
		return nil
	}
	model := &emailverificationdomain.Code{
		Email:        rec.Email,
		UserID:       rec.UserID,
		Purpose:      rec.Purpose,
		Code:         rec.Code,
		ExpiresAt:    rec.ExpiresAt,
		VerifiedAt:   rec.VerifiedAt,
		AttemptCount: rec.AttemptCount,
		SentAt:       rec.SentAt,
	}
	if err := a.store.Create(model); err != nil {
		return err
	}
	rec.ID = model.ID
	return nil
}

func (a verifyCodeAdapter) GetLatest(email, purpose string) (*enterprisecontract.VerifyCodeRecord, error) {
	if a.store == nil {
		return nil, nil
	}
	model, err := a.store.GetLatest(email, purpose)
	if err != nil || model == nil {
		return nil, err
	}
	return &enterprisecontract.VerifyCodeRecord{
		ID:           model.ID,
		Email:        model.Email,
		UserID:       model.UserID,
		Purpose:      model.Purpose,
		Code:         model.Code,
		ExpiresAt:    model.ExpiresAt,
		VerifiedAt:   model.VerifiedAt,
		AttemptCount: model.AttemptCount,
		SentAt:       model.SentAt,
	}, nil
}

func (a verifyCodeAdapter) CountRecentByUser(userID uint, purpose string, since time.Time) (int64, error) {
	if a.db == nil || userID == 0 {
		return 0, nil
	}
	var count int64
	err := a.db.Model(&emailverificationdomain.Code{}).
		Where("user_id = ? AND purpose = ? AND deleted_at IS NULL AND sent_at >= ?", userID, purpose, since).
		Count(&count).Error
	return count, err
}

func (a verifyCodeAdapter) ReserveAttempt(id uint, maxAttempts int) (bool, error) {
	if a.store == nil {
		return false, nil
	}
	return a.store.ReserveAttempt(id, maxAttempts)
}

func (a verifyCodeAdapter) MarkVerified(id uint, verifiedAt time.Time) (bool, error) {
	if a.store == nil {
		return false, nil
	}
	return a.store.MarkVerified(id, verifiedAt)
}

func (a verifyCodeAdapter) Delete(id uint) error {
	if a.store == nil {
		return nil
	}
	return a.store.Delete(id)
}

type emailBrandAdapter struct {
	resolver mailbrand.Resolver
}

func (a emailBrandAdapter) ResolveEmailBrand(ctx context.Context) (mailbrand.Brand, error) {
	if a.resolver == nil {
		return mailbrand.Brand{}, nil
	}
	return a.resolver.ResolveEmailBrand(ctx, mailbrand.Scope{})
}

type userLocaleAdapter struct {
	store usercontract.Store
}

func (a userLocaleAdapter) GetUserLocale(userID uint) (string, bool, error) {
	if a.store == nil || userID == 0 {
		return "", false, nil
	}
	u, err := a.store.GetByID(userID)
	if err != nil || u == nil {
		return "", false, err
	}
	return u.Locale, true, nil
}

type couponAdapter struct {
	db    *gorm.DB
	store *coupongormstore.Store
}

func (a couponAdapter) MintPersonalCoupon(in enterprisecontract.MintCouponInput) (uint, error) {
	if a.store == nil {
		return 0, nil
	}
	startsAt := in.StartsAt
	endsAt := in.EndsAt
	model := &coupondomain.Coupon{
		Code:                   in.Code,
		Type:                   in.Type,
		Value:                  in.Value,
		MinAmount:              in.MinAmount,
		MaxDiscount:            in.MaxDiscount,
		UsageLimit:             1,
		UsedCount:              0,
		PerUserLimit:           1,
		DisabledWholesalePrice: in.DisabledWholesalePrice,
		PerItemDiscount:        in.PerItemDiscount,
		ScopeType:              in.ScopeType,
		ScopeRefIDs:            in.ScopeRefIDs,
		ScopeSKUIDs:            in.ScopeSKUIDs,
		OwnerUserID:            in.OwnerUserID,
		SourceType:             in.SourceType,
		SourceEnterpriseID:     in.SourceEnterpriseID,
		StartsAt:               &startsAt,
		EndsAt:                 &endsAt,
		IsActive:               true,
	}
	if err := a.store.Create(model); err != nil {
		return 0, err
	}
	return model.ID, nil
}

func (a couponAdapter) ListPersonalCoupons(userID uint, status, sourceType string, page, pageSize int) ([]enterprisecontract.UserPersonalCoupon, int64, error) {
	if a.store == nil {
		return []enterprisecontract.UserPersonalCoupon{}, 0, nil
	}
	rows, total, err := a.store.ListByOwnerUserIDWithSource(userID, status, sourceType, page, pageSize)
	if err != nil {
		return nil, 0, err
	}
	now := time.Now()
	out := make([]enterprisecontract.UserPersonalCoupon, 0, len(rows))
	var lotteryCouponIDs []uint
	for _, c := range rows {
		st := "available"
		if c.UsageLimit > 0 && c.UsedCount >= c.UsageLimit {
			st = "used"
		} else if !c.IsActive || (c.EndsAt != nil && now.After(*c.EndsAt)) {
			st = "expired"
		} else if c.StartsAt != nil && now.Before(*c.StartsAt) {
			st = "not_started"
		}
		if c.SourceType == constants.CouponSourceLotteryReward {
			lotteryCouponIDs = append(lotteryCouponIDs, c.ID)
		}
		out = append(out, enterprisecontract.UserPersonalCoupon{
			ID:                     c.ID,
			Code:                   c.Code,
			Type:                   c.Type,
			Value:                  c.Value,
			MinAmount:              c.MinAmount,
			MaxDiscount:            c.MaxDiscount,
			DisabledWholesalePrice: c.DisabledWholesalePrice,
			PerItemDiscount:        c.PerItemDiscount,
			ScopeType:              c.ScopeType,
			ScopeRefIDs:            c.ScopeRefIDs,
			ScopeSKUIDs:            c.ScopeSKUIDs,
			SourceType:             c.SourceType,
			SourceEnterpriseID:     c.SourceEnterpriseID,
			StartsAt:               c.StartsAt,
			EndsAt:                 c.EndsAt,
			UsedCount:              c.UsedCount,
			UsageLimit:             c.UsageLimit,
			IsActive:               c.IsActive,
			Status:                 st,
			CreatedAt:              c.CreatedAt,
		})
	}
	if len(lotteryCouponIDs) > 0 && a.db != nil && a.db.Migrator().HasTable(&lotterydomain.Record{}) {
		var records []lotterydomain.Record
		if err := a.db.Select("coupon_id", "record_no", "prize_name_json").
			Where("user_id = ? AND coupon_id IN ?", userID, lotteryCouponIDs).
			Find(&records).Error; err == nil && len(records) > 0 {
			byCoupon := make(map[uint]lotterydomain.Record, len(records))
			for _, rec := range records {
				if rec.CouponID != nil && *rec.CouponID > 0 {
					byCoupon[*rec.CouponID] = rec
				}
			}
			for i := range out {
				if rec, ok := byCoupon[out[i].ID]; ok {
					if len(out[i].RuleName) == 0 && len(rec.PrizeNameJSON) > 0 {
						out[i].RuleName = rec.PrizeNameJSON
					}
					if out[i].SourceRef == "" && rec.RecordNo != "" {
						out[i].SourceRef = rec.RecordNo
					}
				}
			}
		}
	}
	return out, total, nil
}

func (a couponAdapter) CountRedeemedByCouponIDs(couponIDs []uint) (int64, error) {
	if a.store == nil {
		return 0, nil
	}
	return a.store.CountRedeemedByIDs(couponIDs)
}

type productAdapter struct {
	db       *gorm.DB
	products *productgormstore.ProductStore
	skus     *productgormstore.SKUStore
}

func (a productAdapter) Exists(productID uint) (bool, error) {
	if a.products == nil || productID == 0 {
		return false, nil
	}
	p, err := a.products.GetByID(strconv.FormatUint(uint64(productID), 10))
	if err != nil {
		return false, err
	}
	return p != nil, nil
}

func (a productAdapter) LookupSummaries(pairs [][2]uint) (map[[2]uint]enterprisecontract.ProductSummary, error) {
	out := make(map[[2]uint]enterprisecontract.ProductSummary, len(pairs))
	if a.db == nil || len(pairs) == 0 {
		return out, nil
	}
	productIDSet := make(map[uint]struct{}, len(pairs))
	skuIDSet := make(map[uint]struct{}, len(pairs))
	for _, pair := range pairs {
		if pair[0] > 0 {
			productIDSet[pair[0]] = struct{}{}
		}
		if pair[1] > 0 {
			skuIDSet[pair[1]] = struct{}{}
		}
	}
	productIDs := make([]uint, 0, len(productIDSet))
	for id := range productIDSet {
		productIDs = append(productIDs, id)
	}
	skuIDs := make([]uint, 0, len(skuIDSet))
	for id := range skuIDSet {
		skuIDs = append(skuIDs, id)
	}

	productsByID := make(map[uint]productdomain.Product, len(productIDs))
	if len(productIDs) > 0 {
		var prods []productdomain.Product
		if err := a.db.Where("id IN ? AND deleted_at IS NULL", productIDs).Find(&prods).Error; err != nil {
			return nil, err
		}
		for _, p := range prods {
			productsByID[p.ID] = p
		}
	}

	skusByID := make(map[uint]productdomain.ProductSKU, len(skuIDs))
	if len(skuIDs) > 0 {
		var skus []productdomain.ProductSKU
		if err := a.db.Where("id IN ? AND deleted_at IS NULL", skuIDs).Find(&skus).Error; err != nil {
			return nil, err
		}
		for _, sk := range skus {
			skusByID[sk.ID] = sk
		}
	}

	for _, pair := range pairs {
		pid, sid := pair[0], pair[1]
		p, hasP := productsByID[pid]
		if !hasP {
			continue
		}
		summary := enterprisecontract.ProductSummary{
			ProductID:   p.ID,
			Slug:        p.Slug,
			TitleJSON:   p.TitleJSON,
			PriceAmount: p.PriceAmount,
			IsActive:    p.IsActive,
			SKUID:       sid,
		}
		if sid > 0 {
			if sk, hasSKU := skusByID[sid]; hasSKU {
				summary.SKUCode = sk.SKUCode
				summary.SKUSpecJSON = sk.SpecValuesJSON
				summary.SKUPrice = sk.PriceAmount
			}
		}
		out[pair] = summary
	}
	return out, nil
}
