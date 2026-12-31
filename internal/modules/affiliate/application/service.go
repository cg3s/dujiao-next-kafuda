package application

import (
	"crypto/rand"
	"sync"
	"time"

	affiliatecontract "github.com/dujiao-next/internal/modules/affiliate/contract"
	usercontract "github.com/dujiao-next/internal/modules/identity/user/contract"
	walletcontract "github.com/dujiao-next/internal/modules/wallet/contract"
)

const (
	affiliateCodeLength        = 8
	affiliateSplitTypePrefix   = "sp"
	affiliateAttributionWindow = 30 * 24 * time.Hour
	affiliateClickDedupeWindow = 10 * time.Minute
)

// Service 推广返利业务服务
type Service struct {
	WalletService    walletcontract.UseCase
	GroupBuyDecision func(uint) (bool, error)
	repo             affiliatecontract.Store
	userRepo         usercontract.Store
	orderRepo        affiliatecontract.OrderReader
	productRepo      affiliatecontract.ProductReader
	skuRepo          affiliatecontract.SKUReader
	settings         affiliatecontract.SettingsReader
	aliasKey         [32]byte
	rebates          struct {
		sync.Mutex
		expires time.Time
		rows    []affiliatecontract.PublicRebate
		total   int64
	}
}

// NewService 创建推广返利服务
func NewService(
	repo affiliatecontract.Store,
	userRepo usercontract.Store,
	orderRepo affiliatecontract.OrderReader,
	productRepo affiliatecontract.ProductReader,
	skuRepo affiliatecontract.SKUReader,
	settings affiliatecontract.SettingsReader,
) *Service {
	svc := &Service{
		repo:        repo,
		userRepo:    userRepo,
		orderRepo:   orderRepo,
		productRepo: productRepo,
		skuRepo:     skuRepo,
		settings:    settings,
	}
	// 代号仅用于公屏展示，不持久化用户标识，进程重启后自动轮换。
	rand.Read(svc.aliasKey[:])
	return svc
}
