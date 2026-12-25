import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import {
  COOKIE_CONSENT_STORAGE_KEY,
  buildConsentPreferences,
  isBootConsentGranted,
  isConsentGranted,
  purgeRevokedConsentStorage,
  readCookieConsent,
  resolveCookieConsentConfig,
  writeCookieConsent,
} from '../src/utils/cookieConsent.ts'

function mockBrowser(t: TestContext) {
  const originalWindow = Object.getOwnPropertyDescriptor(globalThis, 'window')
  const local = new Map<string, string>()
  const session = new Map<string, string>()
  const gtagCalls: unknown[][] = []

  const makeStorage = (map: Map<string, string>) => ({
    get length() { return map.size },
    key: (idx: number) => Array.from(map.keys())[idx] ?? null,
    getItem: (k: string) => map.get(k) ?? null,
    setItem: (k: string, v: string) => { map.set(k, String(v)) },
    removeItem: (k: string) => { map.delete(k) },
    clear: () => { map.clear() },
  })

  Object.defineProperty(globalThis, 'window', {
    configurable: true,
    value: {
      localStorage: makeStorage(local),
      sessionStorage: makeStorage(session),
      gtag: (...args: unknown[]) => { gtagCalls.push(args) },
    },
  })

  t.after(() => {
    if (originalWindow) Object.defineProperty(globalThis, 'window', originalWindow)
    else Reflect.deleteProperty(globalThis, 'window')
  })

  return { local, session, gtagCalls }
}

test('resolveCookieConsentConfig normalizes defaults and invalid values safely', () => {
  assert.deepEqual(resolveCookieConsentConfig(undefined), {
    enabled: true,
    version: 1,
    default_scripts: 'analytics',
    title: {},
    description: {},
  })

  assert.deepEqual(resolveCookieConsentConfig({
    enabled: false,
    version: 3,
    default_scripts: 'MARKETING',
    title: { 'zh-CN': '隐私授权', 'en-US': 'Privacy Consent' },
    description: { 'zh-CN': '说明' },
  }), {
    enabled: false,
    version: 3,
    default_scripts: 'marketing',
    title: { 'zh-CN': '隐私授权', 'en-US': 'Privacy Consent' },
    description: { 'zh-CN': '说明' },
  })

  assert.equal(resolveCookieConsentConfig({ version: 0, default_scripts: 'unknown' }).version, 1)
  assert.equal(resolveCookieConsentConfig({ version: 0, default_scripts: 'unknown' }).default_scripts, 'analytics')
})

test('prior consent blocks non-essential categories until granted and invalidates on version bump', t => {
  const { gtagCalls } = mockBrowser(t)
  const v1 = resolveCookieConsentConfig({ enabled: true, version: 1, default_scripts: 'analytics' })

  assert.equal(isConsentGranted('necessary', v1), true)
  assert.equal(isConsentGranted('functional', v1), false)
  assert.equal(isConsentGranted('analytics', v1), false)
  assert.equal(isConsentGranted('marketing', v1), false)
  assert.equal(isBootConsentGranted('analytics'), false)

  const prefs = buildConsentPreferences(1, { functional: true, analytics: true, marketing: false })
  writeCookieConsent(prefs)

  assert.equal(isConsentGranted('functional', v1), true)
  assert.equal(isConsentGranted('analytics', v1), true)
  assert.equal(isConsentGranted('marketing', v1), false)
  assert.equal(isBootConsentGranted('analytics'), true)
  assert.equal(gtagCalls.length, 1)
  assert.deepEqual(gtagCalls[0], ['consent', 'update', {
    analytics_storage: 'granted',
    ad_storage: 'denied',
    ad_user_data: 'denied',
    ad_personalization: 'denied',
    functionality_storage: 'granted',
    personalization_storage: 'granted',
    security_storage: 'granted',
  }])

  // Bumping policy version requires fresh consent.
  const v2 = resolveCookieConsentConfig({ enabled: true, version: 2 })
  assert.equal(readCookieConsent(v2), null)
  assert.equal(isConsentGranted('analytics', v2), false)

  // Disabling consent banner grants all categories without prompting.
  const disabled = resolveCookieConsentConfig({ enabled: false, version: 2 })
  assert.equal(isConsentGranted('analytics', disabled), true)
  assert.equal(isConsentGranted('marketing', disabled), true)
})

test('revoking categories purges non-essential local and session storage keys while preserving essential session keys', t => {
  const { local, session } = mockBrowser(t)
  local.set('user_token', 'keep-token')
  local.set('cart_items', '[{"id":1}]')
  local.set('dujiao_recent_invoice_titles', '[{"title":"Co"}]')
  local.set('dj_self_check_seen:chatgpt', '1')
  local.set('dj_affiliate_attribution', '{"code":"ABCD"}')
  local.set('dj_affiliate_visitor_key', 'vk-1')
  local.set(COOKIE_CONSENT_STORAGE_KEY, '{}')
  session.set('dj_order_source_domain', 'google.com')

  let clearedOrderSource = false
  let clearedAffiliate = false
  purgeRevokedConsentStorage(
    { functional: false, analytics: false, marketing: false },
    {
      clearOrderSource: () => { clearedOrderSource = true },
      clearAffiliate: () => { clearedAffiliate = true },
    },
  )

  assert.equal(clearedOrderSource, true)
  assert.equal(clearedAffiliate, true)
  assert.equal(local.get('user_token'), 'keep-token')
  assert.equal(local.get('cart_items'), '[{"id":1}]')
  assert.equal(local.has('dujiao_recent_invoice_titles'), false)
  assert.equal(local.has('dj_self_check_seen:chatgpt'), false)
  assert.equal(local.has('dj_affiliate_attribution'), false)
  assert.equal(local.has('dj_affiliate_visitor_key'), false)
  assert.equal(session.has('dj_order_source_domain'), false)
})
