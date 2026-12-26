import { reactive } from 'vue'

const PAGE_SIZE = 48
const DETAIL_TTL_MS = 60_000
const keyOf = (slug?: string | null) => String(slug || '').trim().toLowerCase()

interface CatalogResponse {
  data: { data?: any; pagination?: { total_page?: number } }
}

export function createSpotlightCatalog(
  products: {
    list: (params: { page: number; page_size: number }) => Promise<CatalogResponse>
    detail: (slug: string) => Promise<CatalogResponse>
  },
  categories: { list: () => Promise<CatalogResponse> },
) {
  const state = reactive({ loaded: false, loading: false, products: [] as any[], categories: [] as any[] })
  const details = new Map<string, { product: any; fetchedAt: number }>()
  const pending = new Map<string, Promise<any>>()
  let catalogRequest: Promise<void> | null = null
  let generation = 0

  const resolveSpotlightSeedProduct = (slug?: string | null) => {
    const key = keyOf(slug)
    if (!key) return null
    return details.get(key)?.product ?? state.products.find((p) => keyOf(p?.slug) === key) ?? null
  }

  async function fetchProducts(version: number) {
    const rows: any[] = []
    let lastPage = 1
    for (let page = 1; page <= lastPage; page++) {
      const { data } = await products.list({ page, page_size: PAGE_SIZE })
      if (version !== generation) return
      const items = Array.isArray(data.data) ? data.data : data.data?.items
      if (!Array.isArray(items) || !items.length) break
      rows.push(...items)
      if (page === 1) lastPage = data.pagination?.total_page ?? 1
    }
    state.products = rows
    state.loaded = true
  }

  function ensureSpotlightCatalogLoaded(force = false): Promise<void> {
    if (catalogRequest) return catalogRequest
    if (state.loaded && !force) return Promise.resolve()
    const version = generation
    state.loading = true
    catalogRequest = Promise.allSettled([fetchProducts(version), categories.list()])
      .then(([result, cats]) => {
        if (version !== generation) return
        if (result.status === 'rejected') console.error('Failed to load Spotlight products:', result.reason)
        if (cats.status === 'fulfilled' && Array.isArray(cats.value.data.data)) {
          state.categories = cats.value.data.data
        }
      })
      .finally(() => {
        if (version !== generation) return
        state.loading = false
        catalogRequest = null
      })
    return catalogRequest
  }

  // An active visit always refreshes stock and prices, sharing any pending hover/idle request.
  function loadSpotlightProductDetail(slug: string): Promise<any> {
    const key = keyOf(slug)
    if (!key) return Promise.resolve(null)
    const active = pending.get(key)
    if (active) return active
    const version = generation
    const request = products.detail(slug.trim())
      .then(({ data }) => {
        if (version !== generation) return null
        const product = data.data
        if (keyOf(product?.slug) !== key) {
          details.delete(key)
          return null
        }
        details.set(key, { product, fetchedAt: Date.now() })
        const index = state.products.findIndex((row) => keyOf(row.slug) === key)
        if (index >= 0) {
          const refreshed = { ...state.products[index], ...product }
          // Empty channel restrictions, inactive offers and empty SKU lists can be omitted.
          for (const field of Object.keys(refreshed)) {
            if ((field.startsWith('promotion_') || field === 'skus' || field === 'payment_channel_ids') && !(field in product)) delete refreshed[field]
          }
          state.products[index] = refreshed
        }
        return product
      })
      .catch((error) => {
        if (version === generation) details.delete(key)
        throw error
      })
      .finally(() => {
        if (version === generation) pending.delete(key)
      })
    pending.set(key, request)
    return request
  }

  const isFresh = (key: string) => {
    const entry = details.get(key)
    return !!entry && Date.now() - entry.fetchedAt < DETAIL_TTL_MS
  }

  function prefetchSpotlightProductDetail(slug: string) {
    const key = keyOf(slug)
    if (isFresh(key)) return Promise.resolve(details.get(key)?.product)
    return loadSpotlightProductDetail(slug).catch(() => null)
  }

  function scheduleSpotlightPrefetch(slugs: string[], excludeSlug?: string) {
    if (typeof window === 'undefined') return
    const version = generation
    const run = () => {
      if (version !== generation) return
      const seen = new Set(['', keyOf(excludeSlug)])
      let count = 0
      for (const slug of slugs) {
        const key = keyOf(slug)
        if (seen.has(key) || isFresh(key) || pending.has(key)) continue
        seen.add(key)
        void prefetchSpotlightProductDetail(slug)
        if (++count === 3) break
      }
    }
    if (typeof window.requestIdleCallback === 'function') window.requestIdleCallback(run, { timeout: 1500 })
    else window.setTimeout(run, 400)
  }

  function resetSpotlightCatalogCache() {
    generation++
    details.clear()
    pending.clear()
    catalogRequest = null
    Object.assign(state, { loaded: false, loading: false, products: [], categories: [] })
  }

  return {
    spotlightCatalogState: state,
    ensureSpotlightCatalogLoaded,
    resolveSpotlightSeedProduct,
    loadSpotlightProductDetail,
    prefetchSpotlightProductDetail,
    scheduleSpotlightPrefetch,
    resetSpotlightCatalogCache,
  }
}
