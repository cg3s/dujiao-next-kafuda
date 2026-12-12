import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  SPOTLIGHT_MAX_PILL_ITEMS,
  buildSpotlightMonogram,
  buildSpotlightProductRoute,
  buildSpotlightSkuSlides,
  buildSpotlightSwitcherItems,
  classifySpotlightOrderBucket,
  extractSpotlightSubtitle,
  formatSpotlightCardPrice,
  parseSpotlightSpecDisplay,
  resolveSpotlightProductAccent,
  resolveSpotlightRouteSlug,
  resolveSpotlightSkuCardTheme,
  selectDefaultSpotlightProduct,
} from '../src/templates/spotlight/utils/spotlightShowcase.ts'

test('spotlight switcher keeps up to maxItems and reserves last slot when overflowing', () => {
  assert.deepEqual(buildSpotlightSwitcherItems([]), { items: [], hasMore: false, hiddenCount: 0 })

  const five = ['a', 'b', 'c', 'd', 'e']
  const exact = buildSpotlightSwitcherItems(five, SPOTLIGHT_MAX_PILL_ITEMS)
  assert.deepEqual(exact.items, five)
  assert.equal(exact.hasMore, false)
  assert.equal(exact.hiddenCount, 0)

  const seven = ['a', 'b', 'c', 'd', 'e', 'f', 'g']
  const overflow = buildSpotlightSwitcherItems(seven, SPOTLIGHT_MAX_PILL_ITEMS)
  assert.deepEqual(overflow.items, ['a', 'b', 'c', 'd'])
  assert.equal(overflow.hasMore, true)
  assert.equal(overflow.hiddenCount, 3)
})

test('selectDefaultSpotlightProduct prefers query slug, then first in-stock item, then first item', () => {
  const products = [
    { slug: 'sold-out', stock_status: 'out_of_stock' },
    { slug: 'flagship', stock_status: 'in_stock' },
    { slug: 'secondary', stock_status: 'in_stock' },
  ]
  assert.equal(selectDefaultSpotlightProduct(products, 'secondary')?.slug, 'secondary')
  assert.equal(selectDefaultSpotlightProduct(products, 'missing')?.slug, 'flagship')
  assert.equal(selectDefaultSpotlightProduct(products)?.slug, 'flagship')

  const allOut = [
    { slug: 'first-out', stock_status: 'out_of_stock' },
    { slug: 'second-out', stock_status: 'out_of_stock' },
  ]
  assert.equal(selectDefaultSpotlightProduct(allOut)?.slug, 'first-out')
  assert.equal(selectDefaultSpotlightProduct([]), null)
})

test('resolveSpotlightProductAccent is deterministic and returns complete palette tokens', () => {
  const a1 = resolveSpotlightProductAccent(12, 0)
  const a2 = resolveSpotlightProductAccent(12, 3)
  assert.deepEqual(a1, a2)
  assert.match(a1.accent, /^#[0-9a-f]{6}$/i)
  assert.match(a1.accentDark, /^#[0-9a-f]{6}$/i)
  assert.ok(a1.cardGradient.includes('linear-gradient'))

  const bySlug = resolveSpotlightProductAccent('pro-membership', 1)
  assert.deepEqual(bySlug, resolveSpotlightProductAccent('pro-membership', 4))
})

test('extractSpotlightSubtitle strips bullet prefixes and truncates cleanly', () => {
  assert.equal(extractSpotlightSubtitle('\n  - 首行亮点说明\n第二行'), '首行亮点说明')
  assert.equal(extractSpotlightSubtitle('1. Instant automatic delivery'), 'Instant automatic delivery')
  assert.equal(extractSpotlightSubtitle('   '), '')

  const longLine = 'A'.repeat(120)
  const trimmed = extractSpotlightSubtitle(longLine, 20)
  assert.equal(trimmed.length, 20)
  assert.ok(trimmed.endsWith('…'))
})

test('buildSpotlightMonogram handles Latin phrases, CJK text, and empty strings', () => {
  assert.equal(buildSpotlightMonogram('Cloud Pass'), 'CP')
  assert.equal(buildSpotlightMonogram('极速会员卡'), '极')
  assert.equal(buildSpotlightMonogram(''), '•')
})

test('classifySpotlightOrderBucket maps order statuses into active, completed, and closed', () => {
  assert.equal(classifySpotlightOrderBucket('completed'), 'completed')
  assert.equal(classifySpotlightOrderBucket('delivered'), 'completed')
  assert.equal(classifySpotlightOrderBucket('canceled'), 'closed')
  assert.equal(classifySpotlightOrderBucket('expired'), 'closed')
  assert.equal(classifySpotlightOrderBucket('refunded'), 'closed')
  assert.equal(classifySpotlightOrderBucket('partially_refunded'), 'closed')
  assert.equal(classifySpotlightOrderBucket('pending_payment'), 'active')
  assert.equal(classifySpotlightOrderBucket('paid'), 'active')
  assert.equal(classifySpotlightOrderBucket('fulfilling'), 'active')
})

test('spotlight template is registered and defines complete white-labeled keys in all 3 locales', () => {
  const registry = readFileSync(new URL('../src/templates/registry.ts', import.meta.url), 'utf8')
  assert.match(registry, /'spotlight'/)
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const source = readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')
    const json = JSON.parse(source)
    assert.ok(json.spotlight?.nav?.allProducts, `${locale} missing spotlight.nav.allProducts`)
    assert.ok(json.spotlight?.stage?.prevSpec, `${locale} missing spotlight.stage.prevSpec`)
    assert.ok(json.spotlight?.stage?.nextSpec, `${locale} missing spotlight.stage.nextSpec`)
    assert.ok(json.spotlight?.card?.buyNow, `${locale} missing spotlight.card.buyNow`)
    assert.ok(json.spotlight?.orders?.lookupToggle, `${locale} missing spotlight.orders.lookupToggle`)
    assert.doesNotMatch(source, /gptibo|小怪兽/i, `${locale} must stay white-labeled`)
  }
})

test('spotlight SKU bank-card palettes give every subscription and credit spec a distinct metallic finish', () => {
  const slides = buildSpotlightSkuSlides({
    isDirectOrHosted: true,
    directSpecs: [
      { value: 'plus', label: 'Plus 1M', group: 'subscriptions' },
      { value: 'pro_5x', label: 'Pro 5x 1M', group: 'subscriptions' },
      { value: 'pro_20x', label: 'Pro 20x 1M', group: 'subscriptions' },
      { value: 'pro_50x', label: 'Pro 50x 1M', group: 'subscriptions' },
      { value: 'codex_250', label: 'Codex 250', group: 'credits' },
      { value: 'codex_500', label: 'Codex 500', group: 'credits' },
    ],
    activeSkus: [],
    productTitle: 'ChatGPT',
    productSlug: 'chatgpt-plus',
    fallbackSublabel: 'AI',
    locale: 'zh-CN',
    skuDisplayText: () => '',
    isSkuPurchasable: () => true,
  })

  assert.equal(slides.length, 6)
  assert.equal(slides[0]!.accent.id, 'obsidian-jade')
  assert.equal(slides[1]!.accent.id, 'matte-navy')
  assert.equal(slides[2]!.accent.id, 'midnight-violet')
  assert.equal(slides[3]!.accent.id, 'sovereign-gold')
  assert.equal(slides[4]!.accent.id, 'frosted-silver')
  assert.equal(slides[5]!.accent.id, 'steel-teal')

  // All 6 slides must have unique metallic background palettes
  assert.equal(new Set(slides.map((s) => s.accent.id)).size, 6)

  // Verify card centerpiece typography & period extraction
  assert.equal(slides[0]!.specTitle, 'Plus')
  assert.equal(slides[0]!.sublabel, 'Monthly')
  assert.equal(slides[0]!.period, 'month')
  assert.equal(slides[1]!.specTitle, 'Pro 5×')
  assert.equal(slides[2]!.specTitle, 'Pro 20×')
  assert.equal(slides[3]!.specTitle, 'Pro 50×')
  assert.equal(slides[4]!.period, null)
})

test('parseSpotlightSpecDisplay and formatSpotlightCardPrice format prices and cycles crisply', () => {
  const pro = parseSpotlightSpecDisplay('Pro 5x 1M', { locale: 'zh-CN' })
  assert.deepEqual(pro, { specTitle: 'Pro 5×', sublabel: 'Monthly', period: 'month' })

  assert.equal(formatSpotlightCardPrice('679.00', 'CNY', 'month', 'zh-CN'), '¥679 / 月')
  assert.equal(formatSpotlightCardPrice('117.00', 'CNY', 'month', 'en-US'), '¥117 / mo')
  assert.equal(formatSpotlightCardPrice('4.50', 'CNY', null, 'zh-CN'), '¥4.50')
  assert.equal(formatSpotlightCardPrice('20.00', 'USD', 'month', 'en-US'), '$20 / mo')

  const smsTheme = resolveSpotlightSkuCardTheme('codex-sms', 'Codex接码', 0, { productSlug: 'codex-sms' })
  assert.equal(smsTheme.id, 'cobalt-sapphire')
})

test('spotlight product route helpers unify on /products/:slug, normalize legacy query, and preserve other query keys', () => {
  // /products/:slug param takes precedence over legacy ?product= query
  assert.equal(resolveSpotlightRouteSlug('product-detail', 'chatgpt', 'codex-sms'), 'chatgpt')
  assert.equal(resolveSpotlightRouteSlug('product-detail', ['codex-sms'], undefined), 'codex-sms')
  // Legacy /?product=<slug> still resolves on home
  assert.equal(resolveSpotlightRouteSlug('home', undefined, 'chatgpt'), 'chatgpt')
  assert.equal(resolveSpotlightRouteSlug('home', undefined, undefined), '')
  // Unrelated routes with :slug (e.g. /categories/:slug) must not be treated as product slugs
  assert.equal(resolveSpotlightRouteSlug('category-products', 'value-added', undefined), '')
  assert.equal(resolveSpotlightRouteSlug('products', undefined, 'chatgpt'), '')

  // Canonical URL builder uses /products/<slug>, drops legacy `product` and stale `sku`, keeps template/aff
  assert.deepEqual(buildSpotlightProductRoute('chatgpt'), {
    path: '/products/chatgpt',
    query: {},
  })
  assert.deepEqual(
    buildSpotlightProductRoute('codex-sms', { product: 'chatgpt', sku: '12', template: 'spotlight', aff: 'ref123', extra: undefined }),
    {
      path: '/products/codex-sms',
      query: { template: 'spotlight', aff: 'ref123' },
    },
  )
  // Legacy redirect for the same product can preserve explicit ?sku=
  assert.deepEqual(
    buildSpotlightProductRoute('chatgpt', { product: 'chatgpt', sku: '12', aff: 'ref123' }, { preserveSku: true }),
    {
      path: '/products/chatgpt',
      query: { sku: '12', aff: 'ref123' },
    },
  )
  assert.deepEqual(buildSpotlightProductRoute('chat gpt'), {
    path: '/products/chat%20gpt',
    query: {},
  })
  assert.deepEqual(buildSpotlightProductRoute('  ', { aff: 'ref123' }), {
    path: '/',
    query: { aff: 'ref123' },
  })

  // Ensure router maps /products/:slug to spotlight Home and redirects singular /product/:slug
  const routerSource = readFileSync(new URL('../src/router/index.ts', import.meta.url), 'utf8')
  assert.match(routerSource, /path:\s*'\/product\/:slug'[\s\S]*?redirect:/)
  assert.match(routerSource, /path:\s*'\/products\/:slug'[\s\S]*?name:\s*'product-detail'[\s\S]*?getActiveTemplate\(\)\s*===\s*'spotlight'/)
})
