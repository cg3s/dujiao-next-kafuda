import assert from 'node:assert/strict'
import test from 'node:test'
import { filterGuestOrders } from '../src/templates/aurora/utils/guestOrderFilter.ts'
import { checkoutOffersRoute, itemProductRoute, itemSelection } from '../src/templates/aurora/utils/purchaseItem.ts'
import type { CartItem } from '../src/stores/cart.ts'

const direct: CartItem = {
  productId: 1, skuId: 28, slug: 'subscription', title: {}, quantity: 1, priceAmount: '118.75',
  fulfillmentType: 'hosted_recharge',
  skuSpecValues: { plan: 'plus_1m', country: 'PH', 'zh-CN': 'Plus · 菲律宾 · 渠道二' },
}

test('Aurora cart and checkout share the selected plan, region and period for direct items', () => {
  for (const [locale, region, month] of [
    ['zh-CN', '菲律宾', '1个月'], ['zh-TW', '菲律賓', '1個月'], ['en-US', 'Philippines', '1 month'],
  ] as const) {
    const label = (item: CartItem) => itemSelection(item, locale, () => month, () => 'regular')
    assert.equal(label(direct), `Plus · ${region} · ${month}`)
    assert.equal(label({ ...direct, skuSpecValues: { plan: 'codex_500', country: 'PH' } }), `Codex 500 · ${region}`)
    assert.equal(label({ ...direct, fulfillmentType: 'auto' }), 'regular')
  }
})

test('Aurora product return links carry only the selection, never payment data or prices', () => {
  const item = { ...direct, quantity: 8, businessQuote: true, paymentChannelIds: [23] }
  assert.deepEqual(itemProductRoute(item), {
    name: 'product-detail',
    params: { slug: direct.slug },
    query: { sku: '28', qty: '8', quote: 'business' },
  })
  assert.deepEqual(itemProductRoute(direct).query, { sku: '28', qty: undefined, quote: undefined })
  assert.deepEqual(checkoutOffersRoute([item]), {
    path: '/promotions', query: { product: direct.slug, sku: '28', qty: '8', quote: 'business' },
  })
  assert.deepEqual(checkoutOffersRoute([item, direct]).query, {})
})

test('Aurora guest order tabs count the current page and combine with case-insensitive order search', () => {
  const rows = [
    { order_no: 'A1', status: 'expired' }, { order_no: 'A2', status: 'pending_payment' },
    { order_no: 'B1', status: 'completed' }, { order_no: 'B2', status: 'delivered' },
    { order_no: 'C1', status: 'refunded' }, { order_no: 'C2', status: 'fulfilling' },
  ]
  assert.deepEqual(filterGuestOrders(rows, 'completed', ' b2 '), {
    counts: { all: 6, active: 2, completed: 2, closed: 2 },
    rows: [rows[3]],
  })
  assert.deepEqual(filterGuestOrders(rows, 'closed', '').rows, [rows[0], rows[4]])
  assert.deepEqual(filterGuestOrders(rows, 'active', 'a').rows, [rows[1]])
  assert.deepEqual(filterGuestOrders(rows, 'all', '').rows, rows)
})
