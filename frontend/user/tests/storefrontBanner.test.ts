import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { dirname, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import {
  normalizeBannerList,
  resolveBannerCopy,
  resolveBannerImagePath,
  resolveBannerLink,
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

test('all 5 storefront templates mount dynamic top/bottom StorefrontBanner slots cleanly', () => {
  const spotlightHome = readFileSync(resolve(__dirname, '../src/templates/spotlight/Home.vue'), 'utf8')
  const auroraHome = readFileSync(resolve(__dirname, '../src/templates/aurora/Home.vue'), 'utf8')
  const defaultHome = readFileSync(resolve(__dirname, '../src/views/Home.vue'), 'utf8')
  const atelierHome = readFileSync(resolve(__dirname, '../src/templates/atelier/Home.vue'), 'utf8')
  const vaultHome = readFileSync(resolve(__dirname, '../src/templates/vault/Home.vue'), 'utf8')

  const topIdx = spotlightHome.indexOf('<StorefrontBanner v-if="isHomeRoute" position="home_hero"')
  const buyCardIdx = spotlightHome.indexOf('<SpotlightBuyCard')
  const bottomIdx = spotlightHome.indexOf('<StorefrontBanner v-if="isHomeRoute" position="home_bottom"')
  assert.ok(topIdx > 0 && buyCardIdx > topIdx && bottomIdx > buyCardIdx, 'Spotlight Home should mount top and bottom slots around purchase stage')

  assert.ok(auroraHome.includes('<StorefrontBanner position="home_hero"'))
  assert.ok(auroraHome.includes('<StorefrontBanner position="home_bottom"'))
  assert.ok(defaultHome.includes('<StorefrontBanner position="home_bottom"'))
  assert.ok(atelierHome.includes('<StorefrontBanner position="home_bottom"'))
  assert.ok(vaultHome.includes('<StorefrontBanner position="home_bottom"'))
})
