package smsverifywiring

import (
	"time"

	"github.com/dujiao-next/internal/constants"
	smsapp "github.com/dujiao-next/internal/modules/smsverify/application"
	smscontract "github.com/dujiao-next/internal/modules/smsverify/contract"
	smsstore "github.com/dujiao-next/internal/modules/smsverify/infrastructure/gormstore"
	smsprovider "github.com/dujiao-next/internal/modules/smsverify/infrastructure/provider"
	smshttp "github.com/dujiao-next/internal/modules/smsverify/transport/http"
	walletapp "github.com/dujiao-next/internal/modules/wallet/application"
	"github.com/dujiao-next/internal/queue"
	"github.com/dujiao-next/internal/shared/money"
	"gorm.io/gorm"
)

// Module bundles all runtime services and HTTP handlers for the smsverify module.
type Module struct {
	Store   smscontract.Store
	Config  *smsapp.ConfigService
	Catalog *smsapp.CatalogService
	Orders  *smsapp.OrderService
	Handler *smshttp.Handler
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
func New(db *gorm.DB, appSecretKey string, walletSvc *walletapp.Service, queueClient *queue.Client) *Module {
	store := smsstore.New(db)
	configSvc := smsapp.NewConfigService(store, appSecretKey, smsprovider.NewGateway)
	catalogSvc := smsapp.NewCatalogService(store, configSvc)
	var walletPort smscontract.WalletPort
	if walletSvc != nil {
		walletPort = walletAdapter{wallet: walletSvc}
	}
	orderSvc := smsapp.NewOrderService(store, configSvc, catalogSvc, walletPort, queueAdapter{client: queueClient})
	handler := smshttp.NewHandler(configSvc, catalogSvc, orderSvc)
	return &Module{
		Store:   store,
		Config:  configSvc,
		Catalog: catalogSvc,
		Orders:  orderSvc,
		Handler: handler,
	}
}
