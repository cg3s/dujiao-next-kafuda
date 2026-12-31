import { computed, shallowRef } from 'vue'
import { categoryAPI, productAPI } from '../../../api'
import { useProductEntries } from '../../../composables/useProduct'
import { useAppStore } from '../../../stores/app'
import { createSpotlightCatalog } from '../../spotlight/utils/spotlightCatalogCache'
import { orderSpotlightProducts } from '../../spotlight/utils/spotlightShowcase'
import { readAuroraConfig } from './auroraConfig'

// Share the request, pagination and invalidation logic, never the other storefront's cache.
const catalog = createSpotlightCatalog(productAPI, categoryAPI)
export const {
  spotlightCatalogState: auroraCatalogState,
  ensureSpotlightCatalogLoaded: ensureAuroraCatalogLoaded,
  resolveSpotlightSeedProduct: resolveAuroraSeedProduct,
  loadSpotlightProductDetail: loadAuroraProductDetail,
  prefetchSpotlightProductDetail: prefetchAuroraProductDetail,
  scheduleSpotlightPrefetch: scheduleAuroraPrefetch,
} = catalog

export const lastAuroraSelection = shallowRef<Record<string, string | undefined>>({})

export function resetAuroraCatalogCache() {
  lastAuroraSelection.value = {}
  catalog.resetSpotlightCatalogCache()
}

export function useAuroraProducts() {
  const app = useAppStore()
  const entries = useProductEntries(() => auroraCatalogState.products)
  return computed(() => orderSpotlightProducts(entries.value, readAuroraConfig(app.config).pinned_product_slugs))
}
