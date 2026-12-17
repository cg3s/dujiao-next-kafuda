import test from 'node:test'
import assert from 'node:assert/strict'
import { createSmsCatalogCache, type StorageLike } from '../src/utils/smsCatalogCache.ts'

function createMemoryStorage(): StorageLike {
  const map = new Map<string, string>()
  return {
    getItem: (key) => map.get(key) ?? null,
    setItem: (key, value) => {
      map.set(key, value)
    },
    removeItem: (key) => {
      map.delete(key)
    },
  }
}

test('smsCatalogCache serves fresh hits without extra requests and marks soft-stale entries', async () => {
  let now = 1_000_000
  const storage = createMemoryStorage()
  const cache = createSmsCatalogCache({
    softTtlMs: 60_000,
    hardTtlMs: 300_000,
    now: () => now,
    storage,
  })

  let serviceCalls = 0
  const loader = async () => {
    serviceCalls++
    return {
      currency: 'CNY',
      synced_at: '2026-12-17T07:00:00Z',
      items: [
        {
          service_code: 'dr',
          service_name: 'OpenAI',
          featured_key: 'openai',
          min_price: '5.00',
          currency: 'CNY',
          total_stock: 42,
        },
      ],
    }
  }

  const first = await cache.fetchServices(loader)
  assert.equal(first.items.length, 1)
  assert.equal(serviceCalls, 1)

  // Within soft TTL -> returns cached snapshot without invoking loader.
  now += 30_000
  const second = await cache.fetchServices(loader)
  assert.equal(second.items[0]?.total_stock, 42)
  assert.equal(serviceCalls, 1)
  assert.equal(cache.readServices()?.isStale, false)

  // Past soft TTL but within hard TTL -> readServices reports stale; fetchServices refreshes.
  now += 40_000
  const staleLookup = cache.readServices()
  assert.ok(staleLookup)
  assert.equal(staleLookup.isStale, true)

  await cache.fetchServices(loader)
  assert.equal(serviceCalls, 2)

  // Past hard TTL -> readServices returns null.
  now += 301_000
  assert.equal(cache.readServices(), null)
})

test('smsCatalogCache hydrates countries from sessionStorage and deduplicates concurrent requests', async () => {
  const now = 2_000_000
  const storage = createMemoryStorage()
  const cacheA = createSmsCatalogCache({ now: () => now, storage })

  let countryCalls = 0
  let resolveFetch!: () => void
  const gate = new Promise<void>((r) => {
    resolveFetch = r
  })
  const loader = async (code: string) => {
    countryCalls++
    await gate
    return {
      synced_at: '2026-12-17T07:05:00Z',
      items: [
        {
          country_code: '187',
          country_name: 'United States',
          sale_amount: code === 'dr' ? '6.50' : '4.00',
          currency: 'CNY',
          stock: 15,
        },
      ],
    }
  }

  const p1 = cacheA.fetchCountries('DR', loader)
  const p2 = cacheA.fetchCountries('dr', loader)
  resolveFetch()
  const [r1, r2] = await Promise.all([p1, p2])
  assert.equal(countryCalls, 1)
  assert.equal(r1.items[0]?.sale_amount, '6.50')
  assert.equal(r2.items[0]?.sale_amount, '6.50')

  // Fresh instance hydrates immediately from shared sessionStorage without network call.
  const cacheB = createSmsCatalogCache({ now: () => now + 10_000, storage })
  const hydrated = cacheB.readCountries('dr')
  assert.ok(hydrated)
  assert.equal(hydrated.isStale, false)
  assert.equal(hydrated.data.items[0]?.country_name, 'United States')

  // Force refresh bypasses fresh cache.
  const forced = await cacheB.fetchCountries(
    'dr',
    async () => ({
      synced_at: '2026-12-17T07:06:00Z',
      items: [
        {
          country_code: '187',
          country_name: 'United States',
          sale_amount: '7.00',
          currency: 'CNY',
          stock: 9,
        },
      ],
    }),
    { force: true },
  )
  assert.equal(forced.items[0]?.sale_amount, '7.00')
  assert.equal(cacheB.readCountries('dr')?.data.items[0]?.stock, 9)

  cacheB.clear()
  assert.equal(cacheB.readCountries('dr'), null)
})
