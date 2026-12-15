import { strict as assert } from 'node:assert'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { resolveSpotlightTags } from '../src/templates/spotlight/utils/spotlightProductTags.ts'

const labels = { newOnly: 'New purchases only', instant: 'Instant activation' }
const localize = (field?: Record<string, string>) => field?.['en-US'] || ''

test('Spotlight tags keep product order, remove duplicates and localize known labels', () => {
  const tags = resolveSpotlightTags(
    [' 限新购 ', '秒级开通', '', null, {}, '限新购', 'Custom'], 'item', undefined,
    localize, labels, 'Sales info\nNew purchases only. Contact us to renew.\nMore info',
  )
  assert.deepEqual(tags, [
    { name: '限新购', label: labels.newOnly, style: 'restriction', description: 'New purchases only. Contact us to renew.' },
    { name: '秒级开通', label: labels.instant, style: 'benefit', description: '' },
    { name: 'Custom', label: 'Custom', style: 'neutral', description: '' },
  ])
  assert.deepEqual(resolveSpotlightTags(null, 'item', [], localize, labels, ''), [])
  assert.equal(resolveSpotlightTags(['限新购'], 'other', [], localize, labels, 'Title\nOther notes')[0]?.description, '')
})

test('Spotlight tag rules prefer the matching product, support neutral overrides and never add tags', () => {
  const tags = resolveSpotlightTags(['Promo', '限新购', 'Global'], 'a', [
    { tag: 'Promo', style: 'neutral' },
    { tag: 'Promo', product_slug: 'b', style: 'restriction' },
    { tag: 'Promo', product_slug: 'a', style: 'benefit', description: { 'en-US': 'Limited offer' } },
    { tag: 'Global', style: 'benefit' },
    { tag: '限新购', style: 'neutral' },
    { tag: 'Extra', style: 'benefit' },
  ], localize, labels, 'Title\nNew purchases only. Contact us.')
  assert.deepEqual(tags.map(({ name, style, description }) => [name, style, description]), [
    ['Promo', 'benefit', 'Limited offer'], ['限新购', 'neutral', ''], ['Global', 'benefit', ''],
  ])
})

test('the three storefront locales include tag and affiliate labels and match their restriction notes', () => {
  for (const [locale, note] of [
    ['zh-CN', '限新购，续费请联系客服'],
    ['zh-TW', '僅限新購，續費請聯繫客服'],
    ['en-US', 'New purchases only. Contact support to renew.'],
  ] as const) {
    const path = new URL(`../src/i18n/locales/${locale}.json`, import.meta.url)
    const strings = JSON.parse(readFileSync(path, 'utf8')).spotlight.productHeader
    for (const key of ['newOnly', 'instant', 'commission', 'commissionShort', 'noCommission', 'copyHint', 'copied']) {
      assert.ok(strings[key]?.trim(), `${locale} missing ${key}`)
    }
    const [tag] = resolveSpotlightTags(['限新购'], 'item', [], localize, strings, `Title\n${note}`)
    assert.equal(tag?.description, note)
  }
})
