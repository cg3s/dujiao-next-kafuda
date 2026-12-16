import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  filterBannersByScope,
  isReferralBanner,
  isStorefrontGlobalBannerRoute,
  normalizeBannerList,
  resolveBannerAutoPlayMs,
  resolveBannerCopy,
  resolveBannerImagePath,
  resolveBannerLink,
  resolveBannerScope,
  resolveBannerStickyMode,
  resolveBannerStyle,
  stepBannerIndex,
} from '../src/utils/storefrontBanner.ts'

const __dirname = dirname(fileURLToPath(import.meta.url))

test('resolveBannerImagePath selects mobile_image on mobile and image on desktop with clean fallbacks', () => {
  const both = { image: '/uploads/desk.jpg', mobile_image: '/uploads/mob.jpg' }
  assert.equal(resolveBannerImagePath(both, false), '/uploads/desk.jpg')
  assert.equal(resolveBannerImagePath(both, true), '/uploads/mob.jpg')

  const desktopOnly = { image: '/uploads/desk.jpg', mobile_image: '' }
  assert.equal(resolveBannerImagePath(desktopOnly, true), '/uploads/desk.jpg')

  const mobileOnly = { image: '', mobile_image: '/uploads/mob.jpg' }
  assert.equal(resolveBannerImagePath(mobileOnly, false), '/uploads/mob.jpg')
  assert.equal(resolveBannerImagePath(null, false), '')
})

test('resolveBannerCopy detects rich copy vs pure poster banners without injecting fallback strings', () => {
  const getZh = (v: any) => (typeof v === 'string' ? v : v?.['zh-CN'] || '')

  const rich = resolveBannerCopy(
    { title: { 'zh-CN': '企业认证享 95 折' }, subtitle: { 'zh-CN': '每月赠券' } },
    getZh,
  )
  assert.deepEqual(rich, { title: '企业认证享 95 折', subtitle: '每月赠券', hasCopy: true })

  const purePoster = resolveBannerCopy(
    { image: '/uploads/poster.png', title: { 'zh-CN': '   ' }, subtitle: { 'zh-CN': '' } },
    getZh,
  )
  assert.deepEqual(purePoster, { title: '', subtitle: '', hasCopy: false })
})

test('resolveBannerLink validates internal/external targets and rejects unsafe protocols', () => {
  assert.deepEqual(resolveBannerLink({ link_type: 'none', link_value: '/sms' }), {
    kind: 'none',
    href: '',
    openInNewTab: false,
  })
  assert.deepEqual(resolveBannerLink({ link_type: 'internal', link_value: 'sms', open_in_new_tab: false }), {
    kind: 'internal',
    href: '/sms',
    openInNewTab: false,
  })
  assert.deepEqual(
    resolveBannerLink({ link_type: 'external', link_value: 'https://pay4gpt.com/sms', open_in_new_tab: true }),
    {
      kind: 'external',
      href: 'https://pay4gpt.com/sms',
      openInNewTab: true,
    },
  )
  assert.equal(resolveBannerLink({ link_type: 'external', link_value: 'javascript:alert(1)' }).kind, 'none')
  assert.equal(resolveBannerLink({ link_type: 'internal', link_value: '//evil.example/phish' }).kind, 'none')
  assert.equal(resolveBannerLink({ link_type: 'external', link_value: 'ftp://example.com' }).kind, 'none')
})

test('normalizeBannerList and stepBannerIndex sanitize payloads and wrap cleanly', () => {
  const cleaned = normalizeBannerList([
    null,
    {},
    { id: 1, image: '/uploads/a.png' },
    { id: 2, title: { 'zh-CN': '公告条' } },
    { id: 3, image: '   ', title: { 'zh-CN': '' } },
  ])
  assert.deepEqual(cleaned.map((b) => b.id), [1, 2])

  assert.equal(stepBannerIndex(0, -1, 3), 2)
  assert.equal(stepBannerIndex(2, 1, 3), 0)
  assert.equal(stepBannerIndex(0, 1, 0), 0)
})

test('the dock matches only the internal referral center, independent of the banner language or ID', () => {
  const internal = { link_type: 'internal', title: { 'zh-CN': '邀请返利' } }
  for (const link_value of ['/me/affiliate', 'me/affiliate/', '/me/affiliate?from=home', '/me/affiliate/#guide']) {
    assert.equal(isReferralBanner({ ...internal, link_value }), true)
  }
  for (const link_value of ['/me/affiliates', '/me/affiliate/settings', '/auth/register?redirect=/me/affiliate',
    '/promotions', 'https://example.org/me/affiliate', '//example.org/me/affiliate', 'javascript:void(0)', '']) {
    assert.equal(isReferralBanner({ ...internal, link_value }), false)
  }
  assert.equal(isReferralBanner({ link_type: 'none', link_value: '/me/affiliate' }), false)
})

test('resolveBannerStyle and resolveBannerStickyMode honor dynamic admin configuration', () => {
  assert.equal(resolveBannerStyle({ display_style: 'pill' }), 'pill')
  assert.equal(resolveBannerStyle({ display_style: 'hero' }), 'hero')
  assert.equal(resolveBannerStyle({ display_style: 'glass' }), 'glass')
  assert.equal(resolveBannerStyle({ display_style: 'slim' }), 'slim')
  assert.equal(resolveBannerStyle({ display_style: 'unknown' }, 'hero'), 'hero')
  assert.equal(resolveBannerStyle(null), 'slim')

  const stickyBanner = { is_sticky: true }
  const normalBanner = { is_sticky: false }

  assert.equal(
    resolveBannerStickyMode({ position: 'home_hero', banner: stickyBanner, scrolledPast: false, dismissed: false }),
    'none',
  )
  assert.equal(
    resolveBannerStickyMode({ position: 'home_hero', banner: stickyBanner, scrolledPast: true, dismissed: false }),
    'top-docked',
  )
  assert.equal(
    resolveBannerStickyMode({ position: 'home_hero', banner: stickyBanner, scrolledPast: true, dismissed: true }),
    'none',
  )
  assert.equal(
    resolveBannerStickyMode({ position: 'home_bottom', banner: stickyBanner, scrolledPast: false, dismissed: false }),
    'bottom-floating',
  )
  assert.equal(
    resolveBannerStickyMode({ position: 'home_bottom', banner: normalBanner, scrolledPast: true, dismissed: false }),
    'none',
  )
})

test('scope filtering, auto-play resolution, and global route rules work dynamically', () => {
  const homeOnly = { id: 1, display_scope: 'home_only', auto_play_seconds: 0 }
  const allPages = { id: 2, display_scope: 'all_pages', auto_play_seconds: 8 }
  const legacy = { id: 3 }

  assert.equal(resolveBannerScope(homeOnly), 'home_only')
  assert.equal(resolveBannerScope(allPages), 'all_pages')
  assert.equal(resolveBannerScope(legacy), 'home_only')

  assert.deepEqual(filterBannersByScope([homeOnly, allPages, legacy], 'home').map((i) => i.id), [1, 2, 3])
  assert.deepEqual(filterBannersByScope([homeOnly, allPages, legacy], 'global_only').map((i) => i.id), [2])

  assert.equal(resolveBannerAutoPlayMs(homeOnly), 0)
  assert.equal(resolveBannerAutoPlayMs(allPages), 8000)
  assert.equal(resolveBannerAutoPlayMs(legacy), 5000)
  assert.equal(resolveBannerAutoPlayMs({ auto_play_seconds: 120 }), 60000)

  assert.equal(isStorefrontGlobalBannerRoute('home', '/'), false)
  assert.equal(isStorefrontGlobalBannerRoute('checkout', '/checkout'), false)
  assert.equal(isStorefrontGlobalBannerRoute('payment', '/pay/123'), false)
  assert.equal(isStorefrontGlobalBannerRoute('login', '/auth/login'), false)
  assert.equal(isStorefrontGlobalBannerRoute('sms-verify', '/sms'), true)
  assert.equal(isStorefrontGlobalBannerRoute('products', '/products'), true)
  assert.equal(isStorefrontGlobalBannerRoute('product-detail', '/products/chatgpt-plus'), true)
})

test('all 5 storefront templates mount dynamic top/bottom StorefrontBanner slots cleanly', () => {
  const spotlightHome = readFileSync(resolve(__dirname, '../src/templates/spotlight/Home.vue'), 'utf8')
  const spotlightLayout = readFileSync(resolve(__dirname, '../src/templates/spotlight/layout/SpotlightLayout.vue'), 'utf8')
  const auroraHome = readFileSync(resolve(__dirname, '../src/templates/aurora/Home.vue'), 'utf8')
  const auroraLayout = readFileSync(resolve(__dirname, '../src/templates/aurora/layout/AuroraLayout.vue'), 'utf8')
  const defaultHome = readFileSync(resolve(__dirname, '../src/views/Home.vue'), 'utf8')
  const atelierHome = readFileSync(resolve(__dirname, '../src/templates/atelier/Home.vue'), 'utf8')
  const vaultHome = readFileSync(resolve(__dirname, '../src/templates/vault/Home.vue'), 'utf8')

  const topIdx = spotlightHome.indexOf('<StorefrontBanner v-if="isHomeRoute" position="home_hero"')
  const buyCardIdx = spotlightHome.indexOf('<SpotlightBuyCard')
  const bottomIdx = spotlightHome.indexOf('<StorefrontBanner v-if="isHomeRoute" position="home_bottom"')
  assert.ok(topIdx > 0 && buyCardIdx > topIdx && bottomIdx > buyCardIdx, 'Spotlight Home should mount top and bottom slots around purchase stage')

  assert.ok(spotlightLayout.includes('scope="global_only"'))
  assert.ok(auroraLayout.includes('scope="global_only"'))
  assert.ok(auroraHome.includes('<StorefrontBanner position="home_hero"'))
  assert.ok(auroraHome.includes('<StorefrontBanner position="home_bottom"'))
  assert.ok(defaultHome.includes('<StorefrontBanner position="home_bottom"'))
  assert.ok(atelierHome.includes('<StorefrontBanner position="home_bottom"'))
  assert.ok(vaultHome.includes('<StorefrontBanner position="home_bottom"'))
})
