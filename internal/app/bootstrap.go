package app

import (
	"errors"
	orderrefund "github.com/dujiao-next/internal/modules/order/application/refund"

	"github.com/dujiao-next/internal/app/container"
	"github.com/dujiao-next/internal/app/httpserver"
	"github.com/dujiao-next/internal/app/jobs"
	jobconsumer "github.com/dujiao-next/internal/app/jobs/consumer"
	avanfinitywiring "github.com/dujiao-next/internal/bootstrap/avanfinity"
	orbitcardwiring "github.com/dujiao-next/internal/bootstrap/orbitcard"
	pointswiring "github.com/dujiao-next/internal/bootstrap/points"
	ticketwiring "github.com/dujiao-next/internal/bootstrap/ticket"
	"github.com/dujiao-next/internal/config"
	"github.com/dujiao-next/internal/constants"
	shopbot "github.com/dujiao-next/internal/modules/shopbot/application"
)

// BuildRunner 构建服务运行器
func BuildRunner(cfg *config.Config, mode string) (*Runner, error) {
	if cfg == nil {
		return nil, errors.New("config is nil")
	}

	dependencies, err := container.NewContainer(cfg)
	if err != nil {
		return nil, err
	}

	var services []Service

	// 初始化 HTTP 服务
	if mode == ModeAll || mode == ModeAPI {
		engine := httpserver.SetupRouter(cfg, dependencies)
		addr := cfg.Server.Host + ":" + cfg.Server.Port
		httpService := NewHTTPService(addr, engine)
		services = append(services, httpService, orderrefund.NewWorker(dependencies.SelfRefunds))
		if dependencies.Points != nil {
			services = append(services, pointswiring.NewWorker(dependencies.Points))
		}
		if dependencies.ShopBot != nil {
			services = append(services, shopbot.NewWorker(dependencies.ShopBot))
		}
		if !cfg.Queue.Enabled && dependencies.Tickets != nil {
			services = append(services, ticketwiring.NewWorker(dependencies.Tickets))
		}
		if worker := avanfinitywiring.NewWebhookWorker(dependencies.DirectPlugins[constants.FulfillmentTypeAvanfinity]); worker != nil {
			services = append(services, worker)
		}
		if worker := orbitcardwiring.NewCatalogWorker(dependencies.DirectPlugins["orbitcard"]); worker != nil {
			services = append(services, worker)
		}
	}

	// 初始化 Worker 服务
	if mode == ModeAll || mode == ModeWorker {
		consumer := jobconsumer.New(dependencies)
		workerService, err := jobs.NewService(&cfg.Queue, consumer)
		if err != nil {
			return nil, err
		}
		services = append(services, workerService)
	}

	// 如果没有服务被启动（例如模式错误或配置导致都没起），应该报错或至少打日志
	if len(services) == 0 {
		return nil, errors.New("no services initialized (check mode and config)")
	}

	return NewRunner(services...), nil
}

// Run 应用启动入口
func Run(opts Options) error {
	opts = normalizeOptions(opts)
	if opts.Config == nil {
		return errors.New("config is nil")
	}

	runner, err := BuildRunner(opts.Config, opts.Mode)
	if err != nil {
		return err
	}

	addr := opts.Config.Server.Host + ":" + opts.Config.Server.Port
	opts.Logger.Infow("app_start", "addr", addr, "mode", opts.Mode)
	return RunWithOptions(runner, opts)
}
