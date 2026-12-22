import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import path from 'node:path'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { lotteryPromotion } from '../src/utils/lotteryPromotion.ts'
import type { LotteryPublicCampaign } from '../src/api/lottery.ts'

const currentDir = path.dirname(fileURLToPath(import.meta.url))
const readLocale = (name: string) =>
  JSON.parse(readFileSync(path.join(currentDir, `../src/i18n/locales/${name}.json`), 'utf8'))

const collectKeys = (obj: Record<string, unknown>, prefix = ''): string[] => {
  const keys: string[] = []
  for (const [k, v] of Object.entries(obj)) {
    const next = prefix ? `${prefix}.${k}` : k
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      keys.push(...collectKeys(v as Record<string, unknown>, next))
    } else {
      keys.push(next)
    }
  }
  return keys.sort()
}

test('storefront lottery i18n keys match across zh-CN, zh-TW, and en-US', () => {
  const zh = collectKeys(readLocale('zh-CN').lottery as Record<string, unknown>)
  const tw = collectKeys(readLocale('zh-TW').lottery as Record<string, unknown>)
  const en = collectKeys(readLocale('en-US').lottery as Record<string, unknown>)
  assert.ok(zh.length > 30)
  assert.deepEqual(tw, zh)
  assert.deepEqual(en, zh)
})

test('draw posters share only the public campaign and preserve clockwise prize positions', () => {
  const campaign = {
    title: { en: 'Weekend draw' }, subtitle: { en: 'Shop and enter' },
    recent_winners: [{ masked_user: 'PRIVATE' }], my_recent_records: [{ reward_code: 'PRIVATE' }],
    remaining_chances: 888, today_draws: 22, total_draws: 120,
    prizes: Array.from({ length: 8 }, (_, slot_index) => ({
      slot_index, prize_type: 'coupon', is_highlight: true, in_stock: slot_index !== 2,
      name: { en: 'Coupon ' + slot_index }, icon_url: 'https://cdn.test/PRIVATE',
    })).reverse(),
  } as unknown as LotteryPublicCampaign
  const data = lotteryPromotion(campaign, 'https://shop.test:8443/lottery?token=PRIVATE&aff=ref#PRIVATE',
    '  Example  ', map => map?.en ?? '', key => key)
  assert.equal(data.url, 'https://shop.test:8443/lottery')
  assert.equal(data.brand, 'Example')
  assert.equal(data.title, 'Weekend draw')
  assert.equal(data.subtitle, 'Shop and enter')
  assert.deepEqual(data.cells.map(cell => cell?.label), [
    'Coupon 0', 'Coupon 1', 'Coupon 2', 'Coupon 7', undefined, 'Coupon 3', 'Coupon 6', 'Coupon 5', 'Coupon 4',
  ])
  assert.equal(data.cells[4], null)
  assert.equal(data.cells[2]?.badge, 'lottery.soldOut')
  assert.equal(data.cells[0]?.badge, 'lottery.grandBadge')
  assert.doesNotMatch(JSON.stringify(data), /PRIVATE|remaining_chances|today_draws|total_draws/)
})

test('draw posters use the store host and localized labels when copy is missing', () => {
  const campaign = { prizes: [{ slot_index: 7, prize_type: 'cdk', in_stock: true }] } as LotteryPublicCampaign
  const data = lotteryPromotion(campaign, 'https://shop.test', ' ', () => '', key => key)
  assert.equal(data.brand, 'shop.test')
  assert.equal(data.title, 'lottery.navLabel')
  assert.equal(data.cells[3]?.label, 'lottery.prizeTypes.cdk')
  assert.equal(data.cells[0], undefined)
})
