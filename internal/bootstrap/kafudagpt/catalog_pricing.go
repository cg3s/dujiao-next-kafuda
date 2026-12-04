package kafudawiring

import (
	"context"
	"errors"

	productstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	kafudaapp "github.com/dujiao-next/internal/modules/kafudagpt/application"
	kafudacontract "github.com/dujiao-next/internal/modules/kafudagpt/contract"
	kafudadomain "github.com/dujiao-next/internal/modules/kafudagpt/domain"
	kafudastore "github.com/dujiao-next/internal/modules/kafudagpt/infrastructure/gormstore"
	"gorm.io/gorm"
)

type pricedCatalogStore struct {
	kafudacontract.Store
	db *gorm.DB
}

func (s *pricedCatalogStore) SaveCatalog(ctx context.Context, catalog *kafudadomain.Catalog) error {
	var err error
	for range 3 {
		err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			refresh, err := productstore.PrepareKafudaPriceRefresh(tx)
			if err != nil {
				return err
			}
			store := kafudastore.New(tx)
			if err := store.SaveCatalog(ctx, catalog); err != nil {
				return err
			}
			current, err := store.GetCatalog(ctx, catalog.Profile)
			if err != nil {
				return err
			}
			if current == nil {
				return kafudadomain.ErrInvalidCatalog
			}
			return refresh(kafudaapp.CatalogSKUOptions(current))
		})
		if !errors.Is(err, productstore.ErrKafudaPriceProductsChanged) {
			return err
		}
	}
	return err
}
