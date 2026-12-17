package avanfinity

import (
	"context"
	"errors"

	app "github.com/dujiao-next/internal/modules/avanfinity/application"
	c "github.com/dujiao-next/internal/modules/avanfinity/contract"
	d "github.com/dujiao-next/internal/modules/avanfinity/domain"
	"github.com/dujiao-next/internal/modules/avanfinity/infrastructure/gormstore"
	productstore "github.com/dujiao-next/internal/modules/catalog/product/store/gormstore"
	"gorm.io/gorm"
)

type pricedDirectStore struct {
	c.DirectStore
	db *gorm.DB
}

func (s *pricedDirectStore) SaveCatalog(ctx context.Context, catalog *d.DirectCatalog) error {
	var err error
	for range 3 {
		err = s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
			refresh, err := productstore.PrepareAvanfinityPriceRefresh(tx)
			if err != nil {
				return err
			}
			store := gormstore.New(tx)
			if err := store.SaveCatalog(ctx, catalog); err != nil {
				return err
			}
			current, err := store.GetCatalog(ctx, catalog.Profile)
			if err != nil {
				return err
			}
			if current == nil {
				return d.ErrDirectInvalidCatalog
			}
			return refresh(app.CatalogSKUOptions(current))
		})
		if !errors.Is(err, productstore.ErrAvanfinityPriceProductsChanged) {
			return err
		}
	}
	return err
}
