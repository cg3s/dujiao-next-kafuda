import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { effectScope, nextTick, ref, shallowRef } from 'vue'
import { useRebateSummary } from '../src/templates/spotlight/utils/useRebateSummary.ts'
import {
  normalizeRebatePage,
  rebateAmount,
  rebateDockBatch,
  rebateDockView,
  rebateGroup,
  rebateGroupSize,
  rebateRelativeTime,
  type RebatePage,
} from '../src/utils/rebateBar.ts'

const entry = { alias: 'K7ZT', amount: '1.28', currency: 'CNY', confirmed_at: '2026-12-16T06:30:00Z' }
const page: RebatePage = {
  settings: {
    enabled: true, position: 'middle', style: 'strip', effect: 'up', interval_ms: 4500, color: 'green',
    radius: 16, show_avatar: true, show_time: true, show_more: true,
  },
  items: [entry],
  total: 1,
}

test('the public bar hides empty, disabled, or unusable responses', () => {
  assert.equal(normalizeRebatePage(null), null)
  assert.equal(normalizeRebatePage({ ...page, items: [] }), null)
  assert.equal(normalizeRebatePage({ ...page, settings: { ...page.settings, enabled: false } }), null)
  for (const bad of [{ alias: 'name@example.com' }, { currency: 'invalid' }, { amount: '-1' }, { amount: '0.00' }]) {
    assert.equal(normalizeRebatePage({ ...page, items: [{ ...entry, ...bad }] }), null)
  }
})

test('the public bar retains only anonymous fields and respects time visibility', () => {
  const extended = { ...entry, order_no: 'private', email: 'private' }
  assert.deepEqual(normalizeRebatePage({ ...page, items: [extended] }), page)
  const withoutTime = normalizeRebatePage({ ...page, settings: { ...page.settings, show_time: false } })
  assert.deepEqual(withoutTime?.items, [{ alias: 'K7ZT', amount: '1.28', currency: 'CNY' }])
})

test('the carousel uses container width and wraps without duplicating an entry on the same screen', () => {
  assert.deepEqual([360, 600, 1080].map(w => rebateGroupSize('strip', w)), [1, 1, 2])
  assert.deepEqual([360, 600, 1080].map(w => rebateGroupSize('cards', w)), [1, 2, 3])
  assert.equal(rebateGroupSize('list', 360), 3)
  const rows = ['ABCD', 'BCDE', 'CDEF'].map(alias => ({ ...entry, alias }))
  assert.deepEqual(rebateGroup(rows, 2, 2), [rows[2], rows[0]])
  assert.deepEqual(rebateGroup([entry], 0, 3), [entry])
  assert.deepEqual(rebateGroup([], 0, 3), [])
})

test('the Spotlight dock reuses 12-row server pages and never wraps or skips on a partial last page', () => {
  const items = Array.from({ length: 16 }, (_, i) => ({ ...entry, amount: String(i + 1) }))
  const first = { ...page, items: items.slice(0, 12), total: 16, page: 1 }
  const last = { ...first, items: items.slice(12), page: 2 }
  const pages = [1, 2, 3, 4, 5, 6]
  assert.deepEqual(pages.map(rebateDockBatch), [1, 1, 1, 1, 2, 2])
  assert.deepEqual(pages.flatMap(n => rebateDockView(n <= 4 ? first : last, n).items), items)
  assert.deepEqual(rebateDockView(last, 6), { page: 6, pages: 6, items: items.slice(-1) })
  assert.deepEqual(rebateDockView(first, 5), rebateDockView(first, 4))
  assert.deepEqual(rebateDockView(last, 4), rebateDockView(last, 5))
  assert.equal(rebateDockView({ ...page, page: 1 }, 1).pages, 1)
  const restricted = { ...first, settings: { ...first.settings, show_more: false } }
  assert.deepEqual(rebateDockView(restricted, 2), { page: 1, pages: 1, items: items.slice(0, 3) })
})

test('the Spotlight summary pauses, continues across identical refreshes and ignores history pages', async t => {
  t.mock.timers.enable({ apis: ['setInterval'] })
  const scope = effectScope()
  t.after(() => scope.stop())
  const second = { ...entry, alias: 'BWT5' }
  const batch = { ...page, page: 1, items: [entry, second], total: 2 }
  const feed = shallowRef<typeof batch | null>(batch)
  const paused = ref(false)
  const summary = scope.run(() => useRebateSummary(() => feed.value, () => paused.value))!
  t.mock.timers.tick(9999)
  assert.equal(summary.entry.value, entry)
  t.mock.timers.tick(1)
  assert.equal(summary.entry.value, second)
  feed.value = { ...batch, items: [...batch.items] }
  await nextTick()
  assert.equal(summary.entry.value, second)
  paused.value = true
  feed.value = { ...batch, page: 2, items: [{ ...entry, alias: 'PAST' }] }
  await nextTick()
  t.mock.timers.tick(30000)
  assert.equal(summary.entry.value, second)
  feed.value = batch
  paused.value = false
  await nextTick()
  t.mock.timers.tick(10000)
  assert.equal(summary.entry.value, entry)
  feed.value = { ...batch, items: [second] }
  await nextTick()
  assert.equal(summary.rotating.value, false)
  assert.equal(summary.entry.value, second)
  feed.value = { ...batch, settings: { ...batch.settings, effect: 'none' } }
  await nextTick()
  assert.equal(summary.rotating.value, false)
  assert.equal(summary.entry.value, entry)
  feed.value = null
  await nextTick()
  assert.equal(summary.entry.value, undefined)
})

test('time follows confirmed_at using the server clock and amount follows the original currency', () => {
  const now = Date.parse('2026-12-16T14:32:00+08:00')
  assert.equal(rebateRelativeTime(entry.confirmed_at, now, 'zh-CN'), '2分钟前')
  assert.equal(rebateRelativeTime(entry.confirmed_at, now, 'en-US'), '2 minutes ago')
  assert.ok(rebateRelativeTime(entry.confirmed_at, now, 'en-US', 'narrow').length < '2 minutes ago'.length)
  assert.equal(rebateRelativeTime(entry.confirmed_at, now - 180000, 'en-US'), 'now')
  assert.equal(rebateAmount({ ...entry, currency: 'USD' }, 'en-US'), '$1.28')
  assert.match(rebateAmount(entry, 'zh-CN'), /[¥￥]1\.28/)
})

test('all home templates provide three placements and all supported languages label the public controls', () => {
  const read = (path: string) => readFileSync(new URL('../src/' + path, import.meta.url), 'utf8')
  for (const folder of ['views', 'templates/spotlight', 'templates/atelier', 'templates/aurora', 'templates/vault']) {
    const home = read(folder + '/Home.vue')
    assert.equal(home.match(/useRebateBar\(\)/g)?.length, 1)
    for (const pos of ['above', 'middle', 'below']) assert.ok(home.includes("rebateBar?.position === '" + pos + "'"))
  }
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const messages = JSON.parse(read('i18n/locales/' + locale + '.json')).home.rebate
    for (const key of ['title', 'alias', 'earned', 'all', 'collapse', 'notice', 'pause', 'resume']) assert.ok(messages[key])
    for (const key of ['short', 'dockTitle', 'invite', 'share', 'how', 'guide', 'go', 'back', 'anonymous']) assert.ok(messages[key])
    assert.match(messages.alias, /\{alias\}/)
  }
})
