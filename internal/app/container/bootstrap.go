package container

import (
	"context"
	"errors"

	avanfinitywiring "github.com/dujiao-next/internal/bootstrap/avanfinity"
	kafudawiring "github.com/dujiao-next/internal/bootstrap/kafudagpt"
	quefawiring "github.com/dujiao-next/internal/bootstrap/quefa"
	"github.com/dujiao-next/internal/cache"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	"github.com/dujiao-next/internal/logger"
	alipayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/alipay"
	bepusdtadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/bepusdt"
	dujiaopayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/dujiaopay"
	epayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/epay"
	epusdtadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/epusdt"
	okpayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/okpay"
	paypaladapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/paypal"
	quefapayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/quefa"
	stripeadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/stripe"
	tokenpayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/tokenpay"
	wechatpayadapter "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/adapters/wechatpay"
	paymentprovider "github.com/dujiao-next/internal/modules/payment/infrastructure/gateway/provider"
	"github.com/dujiao-next/internal/platform/database/gormdb"
	"github.com/dujiao-next/internal/plugin/directfulfillment"
	_ "github.com/dujiao-next/internal/plugins/avanfinity"
	_ "github.com/dujiao-next/internal/plugins/kafudagpt"
	_ "github.com/dujiao-next/internal/plugins/orbitcard"
	_ "github.com/dujiao-next/internal/plugins/quefa"
	"github.com/dujiao-next/internal/queue"
	"github.com/shopspring/decimal"
)

// NewContainer 初始化应用依赖容器。
func NewContainer(cfg *config.Config) (*Container, error) {
	if cfg == nil {
		return nil, errors.New("container config is nil")
	}
	if err := cache.InitRedis(&cfg.Redis); err != nil {
		logger.Warnw("provider_init_redis_failed", "error", err)
	}

	var queueClient *queue.Client
	if cfg.Queue.Enabled {
		qc, err := queue.NewClient(&cfg.Queue)
		if err != nil {
			logger.Errorw("provider_init_queue_client_failed", "error", err)
		} else {
			queueClient = qc
		}
	}

	c := &Container{
		Config:                  cfg,
		QueueClient:             queueClient,
		DirectPlugins:           make(map[string]any),
		PaymentProviderRegistry: newPaymentProviderRegistry(),
	}
	if err := c.initRepositories(); err != nil {
		return nil, err
	}
	for _, plugin := range directfulfillment.All() {
		instance, err := plugin.Init(gormdb.DB, cfg, c.OrderStore, c.QueueClient)
		if err != nil {
			return nil, err
		}
		c.DirectPlugins[plugin.FulfillmentType()] = instance
		if mod, ok := instance.(*kafudawiring.Module); ok {
			c.KafudaGPT = mod
		}
		if mod, ok := instance.(*avanfinitywiring.Module); ok {
			c.Avanfinity = mod
		}
		if mod, ok := instance.(*quefawiring.Module); ok {
			c.Quefa = mod
		}
	}
	if c.Quefa != nil && c.Quefa.Orders != nil {
		quefaOrders := c.Quefa.Orders
		c.PaymentProviderRegistry.Register(constants.PaymentProviderQuefa, "", quefapayadapter.NewAdapter(
			func(ctx context.Context, parentOrderID uint, onlineAmount decimal.Decimal, returnURL string) (string, string, string, error) {
				out, err := quefaOrders.CreatePlatformCollectPayment(ctx, parentOrderID, onlineAmount, returnURL)
				if err != nil {
					return "", "", "", err
				}
				return out.UpstreamOrderID, out.PayURL, out.QRCode, nil
			},
		))
	}
	c.initServices()
	return c, nil
}

// newPaymentProviderRegistry 注册应用支持的全部支付适配器。
// PaymentService 构造时依赖完整注册表，因此该步骤必须先于 Service 装配。
func newPaymentProviderRegistry() *paymentprovider.Registry {
	registry := paymentprovider.NewRegistry()
	registry.Register(constants.PaymentProviderOfficial, constants.PaymentChannelTypeStripe, stripeadapter.NewStripeAdapter())
	registry.Register(constants.PaymentProviderOfficial, constants.PaymentChannelTypePaypal, paypaladapter.NewPaypalAdapter())
	registry.Register(constants.PaymentProviderOfficial, constants.PaymentChannelTypeWechat, wechatpayadapter.NewWechatpayAdapter())
	registry.Register(constants.PaymentProviderOfficial, constants.PaymentChannelTypeAlipay, alipayadapter.NewAlipayAdapter())
	registry.Register(constants.PaymentProviderEpay, "", epayadapter.NewEpayAdapter())
	registry.Register(constants.PaymentProviderEpusdt, "", epusdtadapter.NewEpusdtAdapter())
	registry.Register(constants.PaymentProviderBepusdt, "", bepusdtadapter.NewBepusdtAdapter())
	registry.Register(constants.PaymentProviderDujiaoPay, "", dujiaopayadapter.NewDujiaoPayAdapter())
	registry.Register(constants.PaymentProviderTokenpay, "", tokenpayadapter.NewTokenpayAdapter())
	registry.Register(constants.PaymentProviderOkpay, "", okpayadapter.NewOkpayAdapter())
	return registry
}
