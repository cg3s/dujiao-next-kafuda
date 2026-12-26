import assert from 'node:assert/strict'
import test from 'node:test'
import { createSpotlightCatalog } from '../src/templates/spotlight/utils/spotlightCatalogCache.ts'

const list = async () => ({ data: { data: [] } })

test('catalog deduplicates requests, follows pagination, and upgrades summaries on detail load', async () => {
  const pages: number[] = []
  let categoryCalls = 0
  let detailCalls = 0
  const cache = createSpotlightCatalog({
    list: async ({ page }) => {
      pages.push(page)
      return { data: { data: [{ slug: 'item-' + page }], pagination: { total_page: 2 } } }
    },
    detail: async (slug) => ({ data: { data: { slug, price: ++detailCalls } } }),
  }, { list: async () => { categoryCalls++; return list() } })
  await Promise.all([cache.ensureSpotlightCatalogLoaded(), cache.ensureSpotlightCatalogLoaded()])
  await cache.ensureSpotlightCatalogLoaded()
  assert.deepEqual(pages, [1, 2])
  assert.equal(categoryCalls, 1)
  assert.equal(cache.resolveSpotlightSeedProduct('ITEM-2').slug, 'item-2')
  const hover = cache.prefetchSpotlightProductDetail('item-2')
  const visit = cache.loadSpotlightProductDetail('ITEM-2')
  assert.equal(await hover, await visit)
  assert.equal(cache.resolveSpotlightSeedProduct('item-2').price, 1)
  await cache.prefetchSpotlightProductDetail('item-2')
  assert.equal(detailCalls, 1)
  await cache.loadSpotlightProductDetail('item-2')
  assert.equal(cache.resolveSpotlightSeedProduct('item-2').price, 2)
})

test('refreshing details clears omitted payment channels, promotions and stale SKU prices', async () => {
  const offer = {
    promotion_id: 8, promotion_name: 'Winter', promotion_type: 'fixed', promotion_price_amount: '90.00',
    promotion_rules: [{ id: 8, type: 'fixed', value: '10.00' }],
  }
  const summary = { slug: 'item', title: 'Item', payment_channel_ids: [11], ...offer, skus: [{ id: 1, promotion_price_amount: '90.00' }] }
  const fullPrice = { slug: 'item', skus: [{ id: 1, price_amount: '100.00' }] }
  let detail: object = fullPrice
  const cache = createSpotlightCatalog({
    list: async () => ({ data: { data: [summary] } }),
    detail: async () => ({ data: { data: detail } }),
  }, { list })
  await cache.ensureSpotlightCatalogLoaded()
  await cache.loadSpotlightProductDetail('item')
  assert.deepEqual(cache.spotlightCatalogState.products[0], { title: 'Item', ...fullPrice })
  detail = { slug: 'item', ...offer }
  await cache.loadSpotlightProductDetail('item')
  assert.deepEqual(cache.spotlightCatalogState.products[0], { title: 'Item', ...offer, slug: 'item' })
})

test('idle prefetch skips empty, active, duplicate and warm slugs and stops after three', async () => {
  const requests: string[] = []
  const cache = createSpotlightCatalog({
    list, detail: async (slug) => {
      requests.push(slug)
      return { data: { data: { slug } } }
    },
  }, { list })
  await cache.prefetchSpotlightProductDetail('warm')
  let idle: () => void
  Object.defineProperty(globalThis, 'window', {
    configurable: true, value: { requestIdleCallback: (callback: () => void) => { idle = callback } },
  })
  try {
    cache.scheduleSpotlightPrefetch(['', ' A ', 'a', 'warm', 'b', 'B', 'c', 'd', 'e'], 'a')
    idle!()
    assert.deepEqual(requests, ['warm', 'b', 'c', 'd'])
    cache.scheduleSpotlightPrefetch(['late'])
    cache.resetSpotlightCatalogCache()
    idle!()
    assert.equal(requests.includes('late'), false)
  } finally {
    Reflect.deleteProperty(globalThis, 'window')
  }
})

test('reset ignores stale detail and list responses, failed prefetch can retry', async () => {
  let fail = false
  const cache = createSpotlightCatalog({
    list: async () => ({ data: { data: [{ slug: 'old' }] } }),
    detail: async (slug) => {
      if (fail) throw new Error('unavailable')
      return { data: { data: { slug } } }
    },
  }, { list })
  const old = [cache.ensureSpotlightCatalogLoaded(), cache.prefetchSpotlightProductDetail('old')]
  cache.resetSpotlightCatalogCache()
  await Promise.all(old)
  assert.equal(cache.resolveSpotlightSeedProduct('old'), null)
  assert.equal(cache.spotlightCatalogState.loaded, false)
  fail = true
  assert.equal(await cache.prefetchSpotlightProductDetail('new'), null)
  fail = false
  assert.equal((await cache.loadSpotlightProductDetail('new')).slug, 'new')
})
