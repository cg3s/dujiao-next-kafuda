import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { createServer } from 'vite'
import type { EarningKind, PointsCampaign, PointsSummary } from '../src/api/points.ts'
import { registrationRedirect } from '../src/utils/authEndpoints.ts'
import { bonusMethods, campaignOffer, earningRules, pointsName, pointsPeriod, pointsRequestId, pointsVisible, redemptionLimit, registrationBonus } from '../src/utils/points.ts'

const offer: PointsCampaign = {
  id: 1, name: { 'zh-CN': '充值卡', 'en-US': 'Card' },
  starts_at: '2026-12-03T16:00:00Z', ends_at: '2026-12-10T16:00:00Z',
  enabled: true, status: 'active', cost: 100, version: 3,
  total_stock: 50, remaining_stock: 40, per_user_limit: 5, claimed: 2,
}

test('account limits accumulate within the campaign and reset for another campaign', () => {
  assert.equal(redemptionLimit(offer, 800), 3)
  assert.equal(redemptionLimit({ ...offer, remaining_stock: 60, total_stock: 70 }, 800), 3)
  assert.equal(redemptionLimit({ ...offer, per_user_limit: 1 }, 800), 0)
  assert.equal(redemptionLimit({ ...offer, id: 2, claimed: 0 }, 800), 5)
  assert.equal(redemptionLimit({ ...offer, per_user_limit: 8 }, 800), 6)
  assert.equal(redemptionLimit({ ...offer, remaining_stock: 1 }, 800), 1)
  assert.equal(redemptionLimit(offer, 299), 2)
  assert.equal(redemptionLimit(offer, 99), 0)
  assert.equal(redemptionLimit({ ...offer, per_user_limit: 500, remaining_stock: 500, total_stock: 600 }, 50000), 100)
  for (const status of ['upcoming', 'ended', 'sold_out', 'paused'] as const) {
    assert.equal(redemptionLimit({ ...offer, status }, 800), 0)
  }
  assert.equal(redemptionLimit({ ...offer, enabled: false }, 800), 0)
  assert.equal(redemptionLimit({ ...offer, cost: 0 }, 800), 0)
})

test('each campaign card keeps its own stock, limit and redemption target as the balance changes', () => {
  const campaigns: PointsCampaign[] = [
    { ...offer, claimed: 0 },
    { ...offer, id: 4, version: 17, cost: 60, remaining_stock: 5 },
    { ...offer, id: 5, status: 'upcoming', claimed: 0, total_stock: 0, remaining_stock: 0 },
    { ...offer, id: 6, status: 'sold_out', claimed: 0, remaining_stock: 0 },
    { ...offer, id: 7, claimed: 5 },
  ]
  const cards = (balance: number) => campaigns.map(c => campaignOffer(c, { balance, verified: true }, false))
  const initial = cards(101)
  assert.deepEqual(initial.map(c => [c.action, c.canAct, c.stock]), [
    ['redeem', true, 80], ['again', true, 10], ['upcoming', false, 0], ['sold_out', false, 0], ['viewAll', true, 80],
  ])
  assert.equal(initial[1]?.campaign.id, 4)
  assert.equal(initial[1]?.campaign.version, 17)
  assert.deepEqual(cards(41).slice(0, 2).map(c => c.action), ['insufficient', 'viewAll'])
  assert.equal(campaignOffer(offer, {}, true).action, 'login')
  assert.equal(campaignOffer(offer, { balance: 101, verified: false }, false).action, 'verifyAction')
})

test('read-only member view preserves campaign state but only permits opening redemption history', () => {
  const view = (claimed: number, verified = true) => campaignOffer({ ...offer, claimed }, { balance: 800, verified }, false, true)
  assert.deepEqual([view(0), view(2), view(0, false), view(5)].map(c => [c.action, c.canAct]), [
    ['redeem', false], ['again', false], ['verifyAction', false], ['viewAll', true],
  ])
})

test('each campaign uses its own uploaded image and a refreshed campaign can replace or clear it', () => {
  const first = { ...offer, image_url: '/uploads/points/2026/12/one.png' }
  const second = { ...offer, id: 2, image_url: '/uploads/points/会员卡.2.webp' }
  const image = (item: PointsCampaign) => campaignOffer(item, { verified: true, balance: 800 }, false).image
  assert.deepEqual([first, second, offer].map(image), [first.image_url, second.image_url, ''])
  assert.equal(campaignOffer(second, {}, true).image, second.image_url)
  for (const image_url of ['/uploads/updated.jpg', '/uploads/other.JPEG', '/uploads/new-card.gif']) {
    assert.equal(image({ ...first, image_url }), image_url)
    assert.equal(image(second), second.image_url)
  }
  for (const image_url of ['', 'https://example.test/one.png', '//other.test/a.jpg', 'uploads/a.jpg',
    '/uploads/../card.png', '/uploads/%2e%2e/card.png', '/uploads/a.png?v=1', '/uploads/a.png#x', '/uploads/a.svg']) {
    assert.equal(image({ ...first, image_url }), '')
  }
})

test('hidden campaigns preserve member history but never advertise an ineligible signup bonus', () => {
  const settings = { enabled: true, registration_enabled: true, registration_points: 120, campaigns: [] }
  assert.equal(pointsVisible(), false)
  assert.equal(pointsVisible({ ...settings, enabled: false }), false)
  assert.equal(pointsVisible({ ...settings, enabled: false, has_history: true }), true)
  assert.equal(pointsVisible(settings), true)
  const email = bonusMethods({ email_verification_enabled: true })
  assert.deepEqual(email, ['email'])
  assert.equal(registrationBonus(settings, email), 120)
  assert.equal(registrationBonus(settings, bonusMethods({ registration_enabled: false })), 0)
  assert.equal(registrationBonus(settings, bonusMethods({ email_verification_enabled: false })), 0)
  assert.equal(registrationBonus({ ...settings, registration_enabled: false }, email), 0)
  assert.equal(registrationBonus({ ...settings, enabled: false }, email), 0)
  assert.deepEqual(registrationRedirect('/me/points'), { redirect: '/me/points' })
  assert.deepEqual(registrationRedirect('/me/points?token=test'), {})
})

test('Google and Telegram signups earn the same one-time bonus independently of email OTP', () => {
  const settings = { enabled: true, registration_enabled: true, registration_points: 100, campaigns: [] }
  const google_auth = { enabled: true, client_id: 'google-client' }
  const telegram_auth = { enabled: true, bot_username: 'test_bot', mode: 'oidc' }
  const config = { email_verification_enabled: false, google_auth, telegram_auth }
  assert.deepEqual(bonusMethods(config), ['google', 'telegram'])
  assert.deepEqual(bonusMethods(config, false), ['telegram'])
  assert.deepEqual(bonusMethods({ ...config, email_verification_enabled: true }), ['email', 'google', 'telegram'])
  assert.deepEqual(bonusMethods({ ...config, registration_enabled: false }), [])
  assert.deepEqual(bonusMethods({ ...config, google_auth: { enabled: true }, telegram_auth: { enabled: true } }), [])
  assert.deepEqual(bonusMethods({ ...config, google_auth: undefined, telegram_auth: { ...telegram_auth, mode: 'widget' } }), ['telegram'])
  for (const methods of [bonusMethods(config), bonusMethods(config, false), bonusMethods({ ...config, telegram_auth: undefined })]) {
    assert.equal(registrationBonus(settings, methods), 100)
    assert.equal(registrationBonus({ ...settings, registration_enabled: false }, methods), 0)
  }
})

test('only active, valid earning rules appear, with current server values and complete translations', () => {
  const kinds: EarningKind[] = [
    'order', 'recharge', 'commission', 'checkin', 'first_order', 'first_recharge', 'review', 'group_buy', 'enterprise', 'lottery',
  ]
  const rule = { enabled: true, points: 37, unit: 5 }
  const summary: PointsSummary = {
    campaigns: [], enabled: true, registration_enabled: false, registration_points: 100,
    earning_rules: Object.fromEntries(kinds.map(kind => [kind, rule])),
  }
  assert.deepEqual(earningRules(summary).map(item => item.kind), kinds)
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const { points } = JSON.parse(readFileSync(new URL('../src/i18n/locales/' + locale + '.json', import.meta.url), 'utf8'))
    for (const kind of ['registration', ...kinds]) {
      assert.ok(points.sources[kind] && points.conditions[kind])
      assert.equal(points.conditions[kind].includes('{n}'), ['order', 'recharge', 'commission'].includes(kind))
    }
  }
  assert.deepEqual(earningRules({ ...summary, enabled: false }), [])
  assert.deepEqual(earningRules({ ...summary, earning_rules: undefined }), [])
  summary.earning_rules = {
    review: { ...rule, enabled: false }, recharge: { ...rule, unit: 0 }, order: rule,
    commission: { ...rule, points: -1 }, checkin: rule, enterprise: { ...rule, points: 1.5 },
  }
  assert.deepEqual(earningRules(summary), [
    { kind: 'order', points: 37, unit: 5 }, { kind: 'checkin', points: 37, unit: undefined },
  ])
})

test('campaign dates use UTC+8 with exclusive end and names fall back to a configured language', () => {
  assert.equal(pointsPeriod(offer, 'en-US'), '12/04/2026 – 12/10/2026')
  assert.equal(pointsPeriod({ ...offer, ends_at: '2026-12-04T16:00:00Z' }, 'en-US'), '12/04/2026')
  assert.equal(pointsName(offer.name, 'zh-TW'), '充值卡')
  assert.equal(pointsName(offer.name, 'en-US'), 'Card')
})

test('only the signed-in owner session can request codes, separately from history and redemption', async t => {
  const original = ['window', 'localStorage', 'fetch'].map(key => [key, Object.getOwnPropertyDescriptor(globalThis, key)] as const)
  t.after(() => {
    for (const [key, descriptor] of original) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else Reflect.deleteProperty(globalThis, key)
    }
  })
  const token = 'example-session'
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { setTimeout, clearTimeout, performance } })
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: { getItem: () => token } })
  const server = await createServer({
    configFile: false, envFile: false, appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => server.close())
  const { pointsAPI } = await server.ssrLoadModule('/src/api/points.ts') as typeof import('../src/api/points.ts')
  const { memberViewState } = await server.ssrLoadModule('/src/utils/memberView.ts')
  const calls: unknown[] = []
  globalThis.fetch = async (url, init) => {
    calls.push([url, init?.method, init?.body ? JSON.parse(String(init.body)) : null])
    assert.equal(init?.cache, 'no-store')
    assert.equal(init?.redirect, 'error')
    assert.equal(new Headers(init?.headers).get('Authorization'), String(url).includes('/public/') ? null : 'Bearer ' + token)
    return Response.json({ status_code: 0, data: { ok: true } })
  }
  await pointsAPI.summary('')
  await pointsAPI.summary(token)
  await pointsAPI.checkin(token)
  await pointsAPI.cards(token, 2, 10)
  await pointsAPI.ledger(token, 1, 10)
  const request = { request_id: pointsRequestId(), quantity: 2, version: 3 }
  assert.notEqual(request.request_id, pointsRequestId())
  await pointsAPI.redeem(token, offer.id, request)
  await pointsAPI.redeem(token, offer.id, request)
  await pointsAPI.reveal(token, 7)
  assert.throws(() => pointsAPI.reveal('changed-session', 7))
  assert.throws(() => pointsAPI.checkin('changed-session'))
  assert.throws(() => pointsAPI.checkin(''))
  memberViewState.value = 'active'
  assert.throws(() => pointsAPI.checkin(token))
  assert.throws(() => pointsAPI.reveal(token, 7))
  assert.throws(() => pointsAPI.redeem(token, offer.id, request))
  assert.deepEqual(calls, [
    ['/api/v1/public/points', 'GET', null],
    ['/api/v1/points', 'GET', null],
    ['/api/v1/points/checkin', 'POST', {}],
    ['/api/v1/points/redemptions?page=2&page_size=10', 'GET', null],
    ['/api/v1/points/ledger?page=1&page_size=10', 'GET', null],
    ['/api/v1/points/campaigns/1/redeem', 'POST', request],
    ['/api/v1/points/campaigns/1/redeem', 'POST', request],
    ['/api/v1/points/redemptions/7/reveal', 'POST', {}],
  ])
})
