package contract

import (
	"encoding/json"
	"strings"

	quefadomain "github.com/dujiao-next/internal/modules/quefa/domain"
	"github.com/shopspring/decimal"
)

type CatalogPrice struct {
	Supply, Minimum decimal.Decimal
}

type PricingCatalog interface {
	GetCatalogForUpdate(string) (*quefadomain.Catalog, error)
}

func FixedCNYPrices(snapshot *quefadomain.Catalog) (map[string]CatalogPrice, error) {
	if snapshot == nil || snapshot.SyncedAt == nil {
		return nil, ErrCatalogStale
	}
	var items []quefadomain.CatalogProduct
	if err := json.Unmarshal([]byte(snapshot.ParsedJSON), &items); err != nil {
		return nil, err
	}
	prices := make(map[string]CatalogPrice, len(items))
	for _, item := range items {
		if !strings.EqualFold(item.Currency, "CNY") || !(item.SupportsMode(quefadomain.CollectionModePlatformCollect, quefadomain.DeliveryModeAutoRecharge) || item.SupportsMode(quefadomain.CollectionModeAgentCollect, quefadomain.DeliveryModeAutoRecharge)) {
			continue
		}
		prices[strings.ToLower(item.ProductCode)] = CatalogPrice{Supply: item.SupplyPrice, Minimum: item.MinSalePrice}
	}
	return prices, nil
}
