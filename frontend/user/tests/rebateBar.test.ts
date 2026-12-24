import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { effectScope, nextTick, ref, shallowRef } from 'vue'
import { useRebateSummary } from '../src/templates/spotlight/utils/useRebateSummary.ts'
import {
  normalizeRebatePage,
  rebateAmount,
  rebateCopy,
  rebateDockBatch,
  rebateDockSize,
  rebateDockView,
  rebateGroup,
  rebateGroupSize,
  rebateInvitation,
  rebatePosition,
  rebateRelativeTime,
  rebateRoute,
  spotlightRebateMode,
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

test('each configured route has one feed owner even when product pages reuse Home', () => {
  const configured = ['products', 'category-products', 'product-detail', 'order-detail', 'sms-verify']
  for (const route of ['home', ...configured]) {
    const shell = rebateRoute(route, configured, true)
    const home = rebateRoute(route, configured, false)
    assert.deepEqual([shell, home].filter(Boolean), [route])
    assert.equal(!!home, route === 'home')
  }
  for (const name of ['cart', 'user-google-callback', 'admin-user-view', 'not-found', undefined]) {
    assert.equal(rebateRoute(name, configured, true), '')
    assert.equal(rebateRoute(name, configured, false), '')
  }
  assert.equal(rebateRoute('home', undefined, false), 'home')
  assert.equal(rebateRoute('products', undefined, true), '')
  assert.equal(rebateRoute('product-detail', configured, false, true), 'home')
  assert.equal(rebateRoute('product-detail', configured, true, true), '')
})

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

test('Spotlight prefers the saved mode and only consults the template switch for old responses', () => {
  assert.equal(spotlightRebateMode(page.settings), 'stage')
  assert.equal(spotlightRebateMode(page.settings, false), 'inline')
  for (const mode of ['stage', 'side', 'inline', 'activity'] as const) {
    const settings = { ...page.settings, spotlight: { mode } }
    assert.equal(spotlightRebateMode(settings, true), mode)
    assert.equal(spotlightRebateMode(settings, false), mode)
  }
})

test('outside the activity cards, only Spotlight summary and side modes show an invitation without records', () => {
  const empty = { ...page, items: [], total: 0 }
  const options = { spotlight: true }
  assert.equal(normalizeRebatePage(null, options), null)
  for (const mode of ['stage', 'side'] as const) {
    const settings = { ...page.settings, spotlight: { mode, invite_enabled: true } }
    const data = { ...empty, settings }
    assert.deepEqual(normalizeRebatePage(data, options), data)
    assert.equal(normalizeRebatePage(data), null)
    assert.equal(normalizeRebatePage({ ...data, settings: { ...settings, enabled: false } }, options), null)
    const noInvite = { ...settings, spotlight: { mode, invite_enabled: false } }
    assert.equal(normalizeRebatePage({ ...data, settings: noInvite }, options), null)
    assert.deepEqual(normalizeRebatePage({ ...page, settings: noInvite }, options)?.items, page.items)
  }
  const inline = { ...page.settings, spotlight: { mode: 'inline' as const, invite_enabled: true } }
  assert.equal(normalizeRebatePage({ ...empty, settings: inline }, options), null)
})

test('activity cards replace every inline position and are never rendered by non-home layouts', () => {
  for (const position of ['above', 'middle', 'below'] as const) {
    const settings = { ...page.settings, position, spotlight: { mode: 'activity' as const } }
    assert.equal(rebatePosition(settings), 'activity')
    for (const mode of ['stage', 'side', 'inline'] as const) {
      assert.equal(rebatePosition({ ...settings, spotlight: { mode } }), position)
    }
    for (const spotlight of [true, false]) {
      const data = { ...page, settings }
      const empty = { ...data, items: [], total: 0 }
      assert.deepEqual(normalizeRebatePage(data, { spotlight }), data)
      assert.deepEqual(normalizeRebatePage(empty, { spotlight }), empty)
      assert.equal(normalizeRebatePage(data, { spotlight, shell: true }), null)
      assert.equal(normalizeRebatePage(empty, { spotlight, shell: true }), null)
      const noInvite = { ...settings, spotlight: { ...settings.spotlight, invite_enabled: false } }
      assert.equal(normalizeRebatePage({ ...empty, settings: noInvite }, { spotlight }), null)
      assert.deepEqual(normalizeRebatePage({ ...data, settings: noInvite }, { spotlight })?.items, page.items)
    }
  }
})

test('rebate copy is plain text and missing fields never borrow a different language', () => {
  const settings = { ...page.settings, spotlight: { copy: {
    'zh-CN': { title: '   本站返利   ', earned: '   ' },
    'en-US': { earned: 'earned', invite: 'Invite <friends>' },
  } } }
  assert.equal(rebateCopy(settings, 'zh-CN', 'title'), '本站返利')
  assert.equal(rebateCopy(settings, 'zh-CN', 'earned'), '')
  assert.equal(rebateCopy(settings, 'zh-TW', 'title'), '')
  assert.equal(rebateCopy(settings, 'en-US', 'invite'), 'Invite <friends>')
  assert.equal(rebateCopy(page.settings, 'en-US', 'title'), '')
})

test('invitation targets are local and the image must be an uploaded bitmap', () => {
  const path = '/me/affiliate?from=home#guide'
  const image = '/uploads/邀请/2026-12/icon.2.WEBP'
  const read = (invite_path: string, invite_image: string) =>
    rebateInvitation({ ...page.settings, spotlight: { invite_path, invite_image } })
  assert.deepEqual(read(path, image), { path, image })
  for (const invalid of ['javascript:alert(1)', 'https://example.org', '//example.org', '/\\outside', '/%2Fevil',
    '/%255Coutside', '/%0a', '/%ZZ', '/some dir', '/here/%2e%2e/there', '/login?to=//evil']) {
    assert.deepEqual(read(invalid, image), { path: '/me/affiliate', image })
  }
  for (const invalid of ['//example.org/i.png', '/other/i.png', '/uploads/../i.png', '/uploads/p.svg', '/uploads/i.jpg?q=x']) {
    assert.deepEqual(read(path, invalid), { path, image: '' })
  }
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
  assert.deepEqual(pages.map(n => rebateDockBatch(n)), [1, 1, 1, 1, 2, 2])
  assert.deepEqual(pages.flatMap(n => rebateDockView(n <= 4 ? first : last, n).items), items)
  assert.deepEqual(rebateDockView(last, 6), { page: 6, pages: 6, items: items.slice(-1) })
  assert.deepEqual(rebateDockView(first, 5), rebateDockView(first, 4))
  assert.deepEqual(rebateDockView(last, 4), rebateDockView(last, 5))
  assert.equal(rebateDockView({ ...page, page: 1 }, 1).pages, 1)
  const restricted = { ...first, settings: { ...first.settings, show_more: false } }
  assert.deepEqual(rebateDockView(restricted, 2), { page: 1, pages: 1, items: items.slice(0, 3) })
})

test('each supported Spotlight row count handles switching batches and hiding pagination', () => {
  const items = Array.from({ length: 25 }, (_, i) => ({ ...entry, amount: String(i + 1) }))
  for (const page_size of [1, 2, 3, 4, 6, 12]) {
    const settings = { ...page.settings, spotlight: { page_size } }
    const pages = Math.ceil(items.length / page_size)
    const displayed = Array.from({ length: pages }, (_, i) => {
      const batch = rebateDockBatch(i + 1, settings)
      const feed = { settings, items: items.slice((batch - 1) * 12, batch * 12), page: batch, total: items.length }
      const view = rebateDockView(feed, i + 1)
      assert.equal(view.pages, pages)
      assert.equal(view.page, i + 1)
      return view.items
    })
    assert.deepEqual(displayed.flat(), items)
    const restricted = { ...page, items, page: 1, settings: { ...settings, show_more: false } }
    assert.deepEqual(rebateDockView(restricted, 2), { page: 1, pages: 1, items: items.slice(0, page_size) })
  }
  assert.equal(rebateDockSize({ ...page.settings, spotlight: { page_size: 5 } }), 3)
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

test('Spotlight rotation and speed override inline effects and update without installing duplicate timers', async t => {
  t.mock.timers.enable({ apis: ['setInterval'] })
  const scope = effectScope()
  t.after(() => scope.stop())
  const second = { ...entry, alias: 'BWT5' }
  const batch = (rotate: boolean, interval_ms: number) => ({
    ...page, page: 1, items: [entry, second], total: 2,
    settings: { ...page.settings, effect: 'none' as const, spotlight: { rotate, interval_ms } },
  })
  const feed = shallowRef(batch(true, 3500))
  const summary = scope.run(() => useRebateSummary(() => feed.value, () => false))!
  t.mock.timers.tick(3499)
  assert.equal(summary.entry.value, entry)
  t.mock.timers.tick(1)
  assert.equal(summary.entry.value, second)
  feed.value = batch(true, 30000)
  await nextTick()
  t.mock.timers.tick(29999)
  assert.equal(summary.entry.value, second)
  t.mock.timers.tick(1)
  assert.equal(summary.entry.value, entry)
  feed.value = batch(true, 1)
  await nextTick()
  t.mock.timers.tick(9999)
  assert.equal(summary.entry.value, entry)
  t.mock.timers.tick(1)
  assert.equal(summary.entry.value, second)
  feed.value = batch(false, 3000)
  await nextTick()
  t.mock.timers.tick(3000)
  assert.equal(summary.rotating.value, false)
  assert.equal(summary.entry.value, entry)
})

test('each home template shares one feed across inline slots and activity cards, with localized controls', () => {
  const read = (path: string) => readFileSync(new URL('../src/' + path, import.meta.url), 'utf8')
  for (const folder of ['views', 'templates/spotlight', 'templates/atelier', 'templates/aurora', 'templates/vault']) {
    const home = read(folder + '/Home.vue')
    assert.equal(home.match(/useRebateBar\(/g)?.length, 1)
    assert.equal(home.match(/<HomeActivityCards\b/g)?.length, 1)
    if (folder === 'templates/spotlight') {
      assert.match(home, /<HomeActivityCards v-if="isShowcaseRoute && activitiesPosition !== 'menu'"/)
      const layout = read(folder + '/layout/SpotlightLayout.vue')
      assert.equal(layout.match(/useRebateBar\(/g)?.length, 1)
      assert.match(layout, /provide\(SPOTLIGHT_REBATE_FEED_KEY, rebateFeed\)/)
      assert.match(home, /inject\(SPOTLIGHT_REBATE_FEED_KEY,/)
    } else {
      assert.match(home, /<HomeActivityCards v-if="(?:isHomeRoute|isShowcaseRoute|route\.name === 'home')"/)
    }
    assert.match(home, /:rebate-feed="[^"]+ === 'activity' \? rebate(?:Bar|Feed) : null"/)
    assert.ok(!home.includes('GroupPlazaEntry'))
    if (folder === 'templates/spotlight') {
      assert.ok(home.includes("rebateFeed && (rebateMode === 'stage' || rebateMode === 'side')"))
    }
    for (const pos of ['above', 'middle', 'below']) assert.ok(home.includes("rebateBar?.position === '" + pos + "'"))
  }
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const messages = JSON.parse(read('i18n/locales/' + locale + '.json')).home.rebate
    for (const key of ['title', 'alias', 'earned', 'all', 'collapse', 'notice', 'pause', 'resume']) assert.ok(messages[key])
    for (const key of ['short', 'dockTitle', 'invite', 'share', 'how', 'guide', 'description', 'go', 'back', 'anonymous']) assert.ok(messages[key])
    assert.match(messages.alias, /\{alias\}/)
  }
})
