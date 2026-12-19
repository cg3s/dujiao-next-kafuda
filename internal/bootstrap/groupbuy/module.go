package groupbuy

import (
	"encoding/json"
	"github.com/dujiao-next/internal/authz"
	product "github.com/dujiao-next/internal/modules/catalog/product/domain"
	app "github.com/dujiao-next/internal/modules/groupbuy/application"
	d "github.com/dujiao-next/internal/modules/groupbuy/domain"
	"github.com/dujiao-next/internal/modules/groupbuy/infrastructure/gormstore"
	grouphttp "github.com/dujiao-next/internal/modules/groupbuy/transport/http"
	quefa "github.com/dujiao-next/internal/modules/quefa/domain"
	wallet "github.com/dujiao-next/internal/modules/wallet/application"
	wc "github.com/dujiao-next/internal/modules/wallet/contract"
	wg "github.com/dujiao-next/internal/modules/wallet/infrastructure/gormstore"
	"github.com/dujiao-next/internal/shared/money"
	"github.com/shopspring/decimal"
	"gorm.io/gorm"
	"time"
)

type Module struct {
	Store   *gormstore.Store
	Handler *grouphttp.Handler
}

func New(db *gorm.DB, secret string, svc *wallet.Service, roles *authz.Service) *Module {
	store := &gormstore.Store{DB: db, Secret: secret, Catalog: catalog}
	store.Credit = func(tx *gorm.DB, m d.Member) error {
		if svc == nil || m.Reward <= 0 {
			return d.ErrReview
		}
		_, _, err := svc.CreditInTransaction(wg.UseTransaction(tx), wc.CreditInput{UserID: m.UserID, OrderID: &m.OrderID, Amount: money.FromDecimal(decimal.New(m.Reward, -2)), Currency: "CNY", Type: "group_buy_reward", Reference: m.WalletRef, Remark: "group_buy_reward"})
		return err
	}
	h := &grouphttp.Handler{Service: app.Service{Store: store}, Bind: store.BindRegistration}
	if roles != nil {
		h.Authorize = roles.EnforceAdmin
	}
	return &Module{Store: store, Handler: h}
}
func catalog(db *gorm.DB, id uint) (int64, string, error) {
	var cfg quefa.Setting
	var cache quefa.Catalog
	var sku product.ProductSKU
	if db.Where("profile=?", quefa.DefaultProfile).Take(&cfg).Error != nil || !cfg.SalesEnabled || db.Where("profile=?", cfg.Profile).Take(&cache).Error != nil || cache.SyncedAt == nil || time.Since(*cache.SyncedAt) > time.Duration(cfg.CatalogTTLSeconds)*time.Second || db.First(&sku, id).Error != nil {
		return 0, "", d.ErrUnavailable
	}
	var rows []quefa.CatalogProduct
	if e := json.Unmarshal([]byte(cache.ParsedJSON), &rows); e != nil {
		return 0, "", e
	}
	for _, p := range rows {
		if p.ProductCode == sku.QuefaProductCode() && p.Currency == "CNY" && p.SupportsMode(cfg.CollectionMode, quefa.DeliveryModeAutoRecharge) {
			return p.EffectiveSupplyFloor().Shift(2).IntPart(), cfg.CollectionMode, nil
		}
	}
	return 0, "", d.ErrUnavailable
}
