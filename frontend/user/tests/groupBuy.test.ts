import assert from 'node:assert/strict'
import test from 'node:test'
import { activeIntent, canJoin, quoteValid, showGroupEntry, timeLeft, type Group, type GroupQuote } from '../src/utils/groupBuy.ts'

test('a stopped campaign leaves a personal entry only for members with history', () => {
  assert.equal(showGroupEntry({ enabled: true, total: 0 }), true)
  assert.equal(showGroupEntry({ enabled: false, total: 0 }), false)
  assert.equal(showGroupEntry({ total: 0 }), false)
  assert.equal(showGroupEntry({ enabled: false, total: 1 }), true)
})

test('only the confirmed user and single selected SKU can carry a checkout intent', () => {
  const saved = { userId: 9, productId: 5, skuId: 2, intent: 'fixture' }
  const item = { productId: 5, skuId: 2, quantity: 1 }
  assert.equal(activeIntent(saved, 9, item), 'fixture')
  assert.equal(activeIntent(saved, 10, item), '')
  assert.equal(activeIntent(saved, 9, { ...item, quantity: 2 }), '')
  assert.equal(activeIntent(saved, 9, { ...item, skuId: 3 }), '')
  assert.equal(activeIntent(saved, 9, { ...item, productId: 1 }), '')
  assert.equal(activeIntent(null, 9, item), '')
})

test('only an open seat with more than two minutes remaining can be recommended', () => {
  const group = { count: 1, size: 2, status: 'open', expires_at: '2026-12-01T00:00:00Z' } as Group
  const end = Date.parse(group.expires_at)
  assert.equal(canJoin(group, end - 120001), true)
  assert.equal(canJoin(group, end - 120000), false)
  assert.equal(canJoin({ ...group, count: 2 }, end - 500000), false)
  assert.equal(canJoin({ ...group, status: 'payment_verifying' }, end - 500000), false)
  assert.equal(timeLeft(group.expires_at, end - 90000000), '25:00:00')
  assert.equal(timeLeft(group.expires_at, end + 1), '00:00:00')
})

test('team quote fails closed on expired, incomplete or invalid amounts', () => {
  const quote: GroupQuote = {
    eligible: true, mode: 'platform_collect', quote_id: 'fixture', currency: 'CNY', total: '128.00', rule_version: 1,
    ordinary: { wallet: '10.00', online: '118.00' }, team: { wallet: '5.00', online: '123.00', reward: '5.00' },
    expires_at: '2026-12-01T00:00:00Z',
  }
  const end = Date.parse(quote.expires_at)
  assert.equal(quoteValid(quote, end - 1), true)
  assert.equal(quoteValid(quote, end), false)
  assert.equal(quoteValid({ ...quote, eligible: false }, end - 1), false)
  assert.equal(quoteValid({ ...quote, team: { ...quote.team, online: 'NaN' } }, end - 1), false)
  assert.equal(quoteValid({ ...quote, quote_id: '' }, end - 1), false)
  assert.equal(quoteValid(null, end - 1), false)
})

test('invitation hash is removed before routing and never flows through an auth redirect', async t => {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'window')
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'window', previous)
    else Reflect.deleteProperty(globalThis, 'window')
  })
  let cleaned = ''
  Object.defineProperty(globalThis, 'window', { configurable: true, value: {
    location: { origin: 'https://shop.test', pathname: '/promotions/team', hash: '#opaque.test', search: '?language=en' },
    history: { state: {}, replaceState: (_state: object, _title: string, url: string) => { cleaned = url } },
  } })
  const { teamLink, takeInvitation, teamRedirect } = await import('../src/utils/groupBuyLink.ts')
  assert.equal(cleaned, '/promotions/team?language=en')
  assert.equal(takeInvitation(), 'opaque.test')
  assert.equal(takeInvitation(), '')
  assert.equal(teamLink('opaque.test'), 'https://shop.test/promotions/team#opaque.test')
  assert.deepEqual(teamRedirect('/promotions/team'), { redirect: '/promotions/team' })
  assert.deepEqual(teamRedirect('//evil.test'), {})
  assert.deepEqual(teamRedirect('/promotions/team#opaque.test'), {})
})
