package lotterywiring

import (
	"strings"

	coupongormstore "github.com/dujiao-next/internal/modules/coupon/infrastructure/gormstore"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	lotteryapp "github.com/dujiao-next/internal/modules/lottery/application"
	lotterycontract "github.com/dujiao-next/internal/modules/lottery/contract"
	lotterygormstore "github.com/dujiao-next/internal/modules/lottery/infrastructure/gormstore"
	lotteryhttp "github.com/dujiao-next/internal/modules/lottery/transport/http"
	settingsapp "github.com/dujiao-next/internal/modules/settings/application"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	lotteryuow "github.com/dujiao-next/internal/workflows/lottery/infrastructure/gormuow"
	"gorm.io/gorm"
)

type Module struct {
	Store   *lotterygormstore.Store
	Service *lotteryapp.Service
	Handler *lotteryhttp.Handler
}

type Dependencies struct {
	DB             *gorm.DB
	WalletService  *walletapp.Service
	CouponStore    *coupongormstore.Store
	SettingService *settingsapp.Service
	UserStore      usercontract.Store
}

type settingAdapter struct {
	settings *settingsapp.Service
}

func (a settingAdapter) GetDefaultCurrency() (string, error) {
	if a.settings == nil {
		return "CNY", nil
	}
	return a.settings.GetSiteCurrency("CNY")
}

type userAdapter struct {
	users usercontract.Store
}

func (a userAdapter) GetUserIDByEmail(email string) (uint, error) {
	if a.users == nil {
		return 0, nil
	}
	u, err := a.users.GetByEmail(strings.TrimSpace(email))
	if err != nil || u == nil {
		return 0, err
	}
	return u.ID, nil
}

func (a userAdapter) GetEmailsByIDs(ids []uint) (map[uint]string, error) {
	out := make(map[uint]string, len(ids))
	if a.users == nil || len(ids) == 0 {
		return out, nil
	}
	list, err := a.users.ListByIDs(ids)
	if err != nil {
		return out, err
	}
	for _, u := range list {
		out[u.ID] = u.Email
	}
	return out, nil
}

func New(deps Dependencies) *Module {
	store := lotterygormstore.New(deps.DB)
	uow := lotteryuow.New(store, deps.WalletService, deps.CouponStore)
	var settingsPort lotterycontract.SettingPort = settingAdapter{settings: deps.SettingService}
	var userPort lotterycontract.UserLookupPort = userAdapter{users: deps.UserStore}
	svc := lotteryapp.NewService(store, uow, settingsPort, userPort)
	handler := lotteryhttp.NewHandler(svc)
	return &Module{
		Store:   store,
		Service: svc,
		Handler: handler,
	}
}
