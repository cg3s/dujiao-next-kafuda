import { categoryAPI, productAPI } from '../../../api'
import { createSpotlightCatalog } from './spotlightCatalogCache'

export const {
  spotlightCatalogState,
  ensureSpotlightCatalogLoaded,
  resolveSpotlightSeedProduct,
  loadSpotlightProductDetail,
  prefetchSpotlightProductDetail,
  scheduleSpotlightPrefetch,
  resetSpotlightCatalogCache,
} = createSpotlightCatalog(productAPI, categoryAPI)
