import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { effectScope, nextTick, ref } from 'vue'
import { useSpotlightCountdown, useSpotlightOffers } from '../src/templates/spotlight/utils/useSpotlightOffers.ts'
import { featuredOffer, getSpotlightOffers, offerProductRoute } from '../src/templates/spotlight/utils/spotlightPromotions.ts'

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
