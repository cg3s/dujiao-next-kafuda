import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { effectScope, nextTick, ref } from 'vue'
import { useSpotlightCountdown, useSpotlightOffers } from '../src/templates/spotlight/utils/useSpotlightOffers.ts'
import { checkoutOfferRoute, featuredOffer, getSpotlightOffers, offerProductRoute, offerUnitPrice, resolveOfferDetail } from '../src/templates/spotlight/utils/spotlightPromotions.ts'

const now = Date.parse('2026-08-22T12:00:00+08:00')
const fixed = { id: 1, name: 'Summer', type: 'fixed' as const, value: '12.50', min_amount: '99.90' }
const percent = { ...fixed, id: 2, type: 'percent' as const, value: '8.5', min_amount: '0', ends_at: '2026-08-23T04:00:00Z' }
const special = { ...fixed, id: 3, type: 'special_price' as const, value: '180', min_amount: '200', ends_at: '2026-08-22T13:00:00+08:00' }

test('Spotlight shows each active offer once with participating products, ordered by end time', () => {
  const offers = getSpotlightOffers([
    { slug: 'a', promotion_rules: [fixed, percent, special] },
    { slug: 'b', promotion_rules: [percent, percent] },
    { slug: 'other' },
  ], now)
  assert.deepEqual(offers.map(o => o.rule.id), [3, 2, 1])
  assert.deepEqual(offers[1]?.products.map(p => p.slug), ['a', 'b'])
  assert.equal(offers[2]?.endsAt, null)
  assert.equal(offers[2]?.value, 1250)
  assert.equal(offers[1]?.value, 850)
})

test('no placeholders, invalid or expired campaigns appear, including after an open page crosses the deadline', () => {
  const rules = [
    { ...fixed, ends_at: 'invalid' },
    { ...fixed, min_amount: 'invalid' },
    { ...fixed, value: '0' },
    { ...percent, ends_at: '2026-08-22T03:59:59Z' }, special,
  ]
  const products = [{ slug: 'test', promotion_rules: rules }]
  assert.deepEqual(getSpotlightOffers([], now), [])
  assert.equal(getSpotlightOffers(products, now).length, 1)
  assert.equal(getSpotlightOffers(products, now + 3600000).length, 1)
  assert.deepEqual(getSpotlightOffers(products, now + 3600001), [])
})

test('the purchase hint follows the highest qualifying threshold for that SKU and quantity', () => {
  const offers = getSpotlightOffers([{ slug: 'p', promotion_rules: [fixed, special, percent] }], now)
  assert.equal(featuredOffer(offers, '49.95', 1)?.rule.id, 2)
  assert.equal(featuredOffer(offers, '49.95', 2)?.rule.id, 1)
  assert.equal(featuredOffer(offers, '200.00', 1)?.rule.id, 3)
  assert.equal(featuredOffer(offers.filter(o => o.minimum > 0), '0.01', 1)?.rule.id, 1)
  assert.equal(featuredOffer([], '128.00', 1), undefined)
})

test('equal thresholds follow the last active rule from the product, independent of the display deadline', () => {
  const rules = [percent, { ...fixed, min_amount: '0' }]
  const offers = getSpotlightOffers([{ slug: 'p', promotion_rules: rules }], now)
  assert.equal(featuredOffer(offers, '100', 1)?.rule.id, fixed.id)
})

test('the featured countdown switches at 24 hours and one hour and follows changes of offer', async t => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now })
  const scope = effectScope()
  t.after(() => scope.stop())
  const end = ref<number | null>(now + 86_400_500)
  const countdown = scope.run(() => useSpotlightCountdown(() => end.value))!
  assert.deepEqual(countdown.value, { days: 1, hours: 0 })
  t.mock.timers.tick(500)
  assert.deepEqual(countdown.value?.digits, ['24', '00', '00'])
  t.mock.timers.tick(1000)
  assert.deepEqual(countdown.value?.digits, ['23', '59', '59'])

  end.value = Date.now() + 3_600_250
  await nextTick()
  assert.equal(countdown.value?.lastHour, false)
  t.mock.timers.tick(250)
  assert.deepEqual(countdown.value, { digits: ['01', '00', '00'], lastHour: true })
  t.mock.timers.tick(3_599_800)
  assert.deepEqual(countdown.value?.digits, ['00', '00', '01'])
  t.mock.timers.tick(200)
  assert.equal(countdown.value, null)

  end.value = Date.now() + 5000
  await nextTick()
  end.value = null
  await nextTick()
  t.mock.timers.tick(1000)
  assert.equal(countdown.value, null)
})

test('the displayed offers expire at the same instant across offsets and stop updating after navigation', async t => {
  t.mock.timers.enable({ apis: ['setTimeout', 'Date'], now })
  const scope = effectScope()
  t.after(() => scope.stop())
  const products = ref([{ slug: 'a', promotion_rules: [special, fixed, percent] }])
  let refreshed = 0
  const active = scope.run(() => useSpotlightOffers(() => products.value, () => refreshed++))!
  t.mock.timers.tick(3600000)
  assert.equal(active.value.length, 3)
  t.mock.timers.tick(1)
  await nextTick()
  assert.deepEqual(active.value.map(o => o.rule.id), [2, 1])
  assert.equal(refreshed, 1)
  products.value = []
  await nextTick()
  t.mock.timers.tick(86400000)
  assert.equal(refreshed, 1)
  assert.deepEqual(active.value, [])
})

test('return to the same plan only on the original product and discard other route state', () => {
  const query = { product: 'a', sku: '9', aff: 'abc', panel: 'details', extra: 'test' }
  assert.deepEqual(offerProductRoute('a', query), { path: '/products/a', query: { aff: 'abc', sku: '9' } })
  assert.deepEqual(offerProductRoute('b', query), { path: '/products/b', query: { aff: 'abc' } })
  assert.deepEqual(offerProductRoute('a', { ...query, sku: '-1' }).query, { aff: 'abc' })
  assert.deepEqual(offerProductRoute('a', { ...query, qty: '2' }).query, { aff: 'abc', sku: '9', qty: '2' })
  assert.deepEqual(offerProductRoute('b', { ...query, qty: '2' }).query, { aff: 'abc' })
  assert.deepEqual(offerProductRoute('a', { ...query, qty: '0' }).query, { aff: 'abc', sku: '9' })
})

test('a promotion deep link resolves the chosen live SKU without trusting URL prices or stale IDs', () => {
  const offers = getSpotlightOffers([{
    slug: 'selected', fulfillment_type: 'hosted_recharge', promotion_rules: [percent, fixed],
    skus: [
      { id: 1, price_amount: '80.00', promotion_price_amount: '73.20', is_active: true, stock_status: 'in_stock' },
      { id: 2, price_amount: '125.00', promotion_price_amount: '112.50', is_active: true, stock_status: 'in_stock' },
      { id: 3, price_amount: '80.00', is_active: false, stock_status: 'in_stock' },
    ],
  }, { slug: 'other', promotion_rules: [special] }], now)
  const query = { offer: '1', product: 'selected', sku: '2', price: '0.01' }
  const detail = resolveOfferDetail(offers, query)
  assert.equal(detail?.selection?.original, 12500)
  assert.equal(detail?.selection?.promotional, 11250)
  assert.equal(detail?.selection?.missing, 0)
  const below = resolveOfferDetail(offers, { ...query, sku: '1' })
  assert.equal(below?.selection?.missing, 1990)
  assert.equal(below?.selection?.promotional, 8000)
  assert.equal(resolveOfferDetail(offers, { ...query, offer: '3' }), null)
  assert.equal(resolveOfferDetail(offers, { ...query, offer: 'bad' }), null)
  assert.equal(resolveOfferDetail(offers, { ...query, qty: '2' })?.selection, null)
  for (const sku of ['3', '999', '-1', '1.0', '1e0', ['2']]) {
    assert.equal(resolveOfferDetail(offers, { ...query, sku })?.selection, null)
  }
  assert.equal(resolveOfferDetail(offers, { offer: '1' })?.offer.rule.id, 1)
})

test('checkout links retain only the product selection and storefront attribution', () => {
  const item = { slug: 'a', skuId: 4, quantity: 2 }
  const source = { aff: 'visitor', template: 'spotlight', mode: 'buynow', sku: '8', token: 'secret' }
  const link = checkoutOfferRoute([item], source)
  assert.deepEqual(link, {
    path: '/promotions', query: { product: 'a', sku: '4', qty: '2', from: 'checkout', aff: 'visitor', template: 'spotlight' },
  })
  assert.deepEqual(checkoutOfferRoute([item, item]), { path: '/promotions', query: { from: 'checkout' } })
  assert.deepEqual(checkoutOfferRoute([{ slug: 'p', quantity: 1 }]), { path: '/promotions', query: { from: 'checkout' } })
  const offers = getSpotlightOffers([{
    slug: 'a', promotion_rules: [fixed, special, percent],
    skus: [{ id: 4, price_amount: '50.00', is_active: true }],
  }], now)
  const detail = resolveOfferDetail(offers, link.query)
  assert.equal(detail?.offer.rule.id, 1)
  assert.equal(detail?.selection?.promotional, 3750)
  assert.equal(detail?.selection?.original, 10000)
})

test('a quantity tier replaces the one-item price only when the line reaches its threshold', () => {
  const sku = { price_amount: '60.00', promotion_price_amount: '54.90' }
  const tiers = getSpotlightOffers([{ slug: 'item', promotion_rules: [percent, fixed] }], now)
  const price = (qty: number) => offerUnitPrice(featuredOffer(tiers, sku.price_amount, qty), sku, qty)
  assert.equal(price(1), '54.90')
  assert.equal(price(2), '47.50')
  assert.equal(offerUnitPrice(tiers.find(t => t.rule.id === fixed.id), sku, 1), null)
  assert.equal(price(Number.MAX_SAFE_INTEGER), null)
})

test('quantity-based offer estimates round discounted units before multiplying', () => {
  const product = { slug: 'x', skus: [{ id: 1, price_amount: '100.10', is_active: true }] }
  const resolve = (rule: typeof fixed | typeof special | typeof percent) =>
    resolveOfferDetail(getSpotlightOffers([{ ...product, promotion_rules: [rule] }], now),
      { product: 'x', sku: '1', qty: '2', offer: String(rule.id) })?.selection
  assert.equal(resolve({ ...percent, value: '5' })?.promotional, 9510)
  assert.equal(resolve({ ...special, value: '88.88' })?.promotional, 8888)
  // Checkout rejects zero-price lines. Do not advertise them as free.
  assert.equal(resolve({ ...fixed, value: '125.00' })?.promotional, 10010)
})

test('Spotlight promotions have matching strings in all storefront languages', () => {
  const keys = ['zh-CN', 'zh-TW', 'en-US'].map(locale => {
    const json = JSON.parse(readFileSync(new URL('../src/i18n/locales/' + locale + '.json', import.meta.url), 'utf8'))
    const strings = json.spotlight.promotions
    assert.ok(strings.title && strings.fixed && strings.percent && strings.special_price && strings.empty)
    return Object.keys(strings).sort()
  })
  assert.deepEqual(keys[0], keys[1])
  assert.deepEqual(keys[0], keys[2])
})
