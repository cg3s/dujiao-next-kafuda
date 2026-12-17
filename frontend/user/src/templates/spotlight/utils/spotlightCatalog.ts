import { computed } from 'vue'
import { categoryAPI, productAPI } from '../../../api'
import { useProductEntries } from '../../../composables/useProduct'
import { useAppStore } from '../../../stores/app'
import { createSpotlightCatalog } from './spotlightCatalogCache'
import { orderSpotlightProducts } from './spotlightShowcase'

export const {
  spotlightCatalogState,
  ensureSpotlightCatalogLoaded,
  resolveSpotlightSeedProduct,
  loadSpotlightProductDetail,
  prefetchSpotlightProductDetail,
  scheduleSpotlightPrefetch,
  resetSpotlightCatalogCache,
} = createSpotlightCatalog(productAPI, categoryAPI)

export function useSpotlightProducts() {
  const app = useAppStore()
  const entries = useProductEntries(() => spotlightCatalogState.products)
  return computed(() => orderSpotlightProducts(entries.value, app.config?.spotlight_config?.pinned_product_slugs))
}
