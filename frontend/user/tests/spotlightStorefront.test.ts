import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { buildHostedRechargeSkuPlans, formatDirectCreditPlanLabel } from '../src/utils/directPurchase.ts'
import {
  SPOTLIGHT_MAX_PILL_ITEMS,
  buildSpotlightMonogram,
  buildSpotlightProductRoute,
  buildSpotlightSkuSlides,
  buildSpotlightStagePagination,
  buildSpotlightSwitcherItems,
  classifySpotlightOrderBucket,
  extractSpotlightSubtitle,
  filterVisibleSpotlightCategories,
  formatSpotlightCardPrice,
  hasExpandableSpotlightNotes,
  normalizeSpotlightMobileCardTransition,
  normalizeSpotlightStageFooterConfig,
  orderSpotlightProducts,
  parseSpotlightPanelParam,
  matchSpotlightTutorial,
  resolveSpotlightPanel,
  spotlightLineTotal,
  spotlightStartingPrice,
  parseSpotlightSpecDisplay,
  resolveSpotlightBuyCardVisibility,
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
    assert.ok(json.spotlight.card.viewDetailsAndGuide)
    assert.equal(json.spotlight.card.hasTutorialBadge, undefined)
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

test('hosted plan titles, pagination and billing stay consistent with the picker after renaming', () => {
  const directSpecs = buildHostedRechargeSkuPlans([
    { sku_code: 'chatgpt_plus_cdk_1m' },
    { sku_code: 'chatgpt_pro_5x_cdk_1m' },
    { sku_code: 'chatgpt_pro_20x_cdk_1m', spec_values: { 'plan_label_zh-CN': '尊享版' } },
    { sku_code: 'chatgpt_pro_50x_cdk_1m', spec_values: { 'plan_label_zh-CN': '旗舰版 1个月' } },
    { sku_code: 'codex_250' },
    { sku_code: 'codex_500', spec_values: { 'plan_label_zh-CN': 'Codex 500 点' } },
    { sku_code: 'p20_credits_150_ph', spec_values: { country: 'PH', 'plan_label_zh-CN': '150' } },
  ], 'Other', { locale: 'zh-CN', oneMonth: '1个月' })
  const slides = buildSpotlightSkuSlides({
    isDirectOrHosted: true, directSpecs, activeSkus: [], productTitle: 'ChatGPT', locale: 'zh-CN',
    skuDisplayText: () => '', isSkuPurchasable: () => true, formatCreditLabel: formatDirectCreditPlanLabel,
  })
  assert.deepEqual(slides.map(s => s.planValue), directSpecs.map(p => p.value))
  assert.deepEqual(slides.map(s => s.dotLabel), [
    'Plus 1个月', 'Pro 100 1个月', '尊享版', '旗舰版 1个月', '250', 'Codex 500 点', '150',
  ])
  assert.deepEqual(slides.map(s => s.specTitle), ['Plus', 'Pro 100', '尊享版', '旗舰版', '250', 'Codex 500 点', '150'])
  assert.deepEqual(slides.slice(0, 4).map(s => s.accent.id), [
    'obsidian-jade', 'matte-navy', 'midnight-violet', 'sovereign-gold',
  ])
  assert.ok(slides.slice(0, 4).every(s => s.sublabel === '1个月' && s.period === 'month'))
  assert.ok(slides.slice(4).every(s => s.period === null && s.group === 'credits'))
  for (const duration of ['1個月', '1 month']) {
    assert.deepEqual(parseSpotlightSpecDisplay(`Pro 500 ${duration}`), {
      specTitle: 'Pro 500', sublabel: duration, period: 'month',
    })
  }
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

  // Canonical URL builder uses /products/<slug>, drops legacy `product` and stale `sku`/`panel`, keeps template/aff
  assert.deepEqual(buildSpotlightProductRoute('chatgpt'), {
    path: '/products/chatgpt',
    query: {},
  })
  assert.deepEqual(
    buildSpotlightProductRoute('codex-sms', {
      product: 'chatgpt',
      sku: '12',
      panel: 'details',
      template: 'spotlight',
      aff: 'ref123',
      extra: undefined,
    }),
    {
      path: '/products/codex-sms',
      query: { template: 'spotlight', aff: 'ref123' },
    },
  )
  // Legacy redirect for the same product can preserve explicit ?sku= and ?panel=
  assert.deepEqual(
    buildSpotlightProductRoute(
      'chatgpt',
      { product: 'chatgpt', sku: '12', panel: 'tutorial', aff: 'ref123' },
      { preserveSku: true, preservePanel: true },
    ),
    {
      path: '/products/chatgpt',
      query: { sku: '12', panel: 'tutorial', aff: 'ref123' },
    },
  )
  assert.equal(parseSpotlightPanelParam('details'), 'details')
  assert.equal(parseSpotlightPanelParam('TUTORIAL'), 'tutorial')
  assert.equal(parseSpotlightPanelParam(['guides']), 'guides')
  assert.equal(parseSpotlightPanelParam('unknown'), null)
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

test('spotlight zero-clutter visibility, pinned ordering, non-empty categories, and grouped pagination', () => {
  // Pinned ordering puts pinned slugs first while keeping remaining order intact
  const products = [
    { slug: 'alpha' },
    { slug: 'codex-sms' },
    { slug: 'chatgpt' },
    { slug: 'beta' },
  ]
  assert.deepEqual(
    orderSpotlightProducts(products, ['chatgpt', 'codex-sms']).map((p) => p.slug),
    ['chatgpt', 'codex-sms', 'alpha', 'beta'],
  )

  // Empty categories are hidden unless directly active via /categories/:slug
  const categories = [
    { id: 1, slug: 'gpt' },
    { id: 2, slug: 'empty-cat' },
    { id: 3, slug: 'value-added' },
  ]
  const counts = { 1: 1, 3: 1 }
  assert.deepEqual(
    filterVisibleSpotlightCategories(categories, counts).map((c) => c.slug),
    ['gpt', 'value-added'],
  )
  assert.deepEqual(
    filterVisibleSpotlightCategories(categories, counts, { activeSlug: 'empty-cat' }).map((c) => c.slug),
    ['gpt', 'empty-cat', 'value-added'],
  )

  // Duplicate short description matching subtitle does NOT trigger redundant detail drawer
  assert.equal(
    hasExpandableSpotlightNotes({
      sanitizedContent: '<p>下单会自动发送cdk与兑换页面</p>',
      description: '下单会自动发送cdk与兑换页面',
      subtitle: '下单会自动发送cdk与兑换页面',
    }),
    false,
  )
  assert.equal(
    hasExpandableSpotlightNotes({
      sanitizedContent: '<h3>核心优势</h3><p>支持多区直充</p>',
      description: '支持企业开票',
      subtitle: '支持企业开票',
    }),
    true,
  )

  // Single-SKU product with stock=1 hides "Default SKU" box & disabled quantity stepper
  assert.deepEqual(
    resolveSpotlightBuyCardVisibility({
      isDirect: false,
      isHostedRecharge: false,
      activeSkuCount: 1,
      quantityMin: 1,
      quantityLimit: 1,
      stockStatus: 'low_stock',
    }),
    { showStandardSkuSelector: false, showQuantityStepper: false, showStockPill: true },
  )
  // Multi-SKU normal product with stock=10 shows SKU selector and stepper, hides stock pill
  assert.deepEqual(
    resolveSpotlightBuyCardVisibility({
      isDirect: false,
      isHostedRecharge: false,
      activeSkuCount: 3,
      quantityMin: 1,
      quantityLimit: 10,
      stockStatus: 'in_stock',
    }),
    { showStandardSkuSelector: true, showQuantityStepper: true, showStockPill: false },
  )

  // Grouped stage pagination splits 4 subscriptions + 6 credits instead of rendering 10 undifferentiated dots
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
    productSlug: 'chatgpt',
    locale: 'zh-CN',
    skuDisplayText: () => '',
    isSkuPurchasable: () => true,
    groupLabels: { subscriptions: 'ChatGPT 订阅', credits: 'Codex 点数' },
  })
  const subPage = buildSpotlightStagePagination(slides, 1, 'ChatGPT')
  assert.equal(subPage.groupLabel, 'ChatGPT 订阅')
  assert.equal(subPage.positionInGroup, 2)
  assert.equal(subPage.groupSize, 4)
  assert.equal(subPage.dots.length, 4)

  const creditPage = buildSpotlightStagePagination(slides, 5, 'ChatGPT')
  assert.equal(creditPage.groupLabel, 'Codex 点数')
  assert.equal(creditPage.positionInGroup, 2)
  assert.equal(creditPage.groupSize, 2)
  assert.equal(creditPage.dots[1]!.slideIndex, 5)
})

test('Spotlight links discard transaction and search fields and keep campaign context', () => {
  assert.deepEqual(buildSpotlightProductRoute('a', {
    aff: 'partner', template: 'spotlight', utm_source: 'test', search: 'product', admin_assist: '1',
    order_no: 'abc', guest: '1', sku: '12', panel: 'details',
  }).query, { aff: 'partner', template: 'spotlight', utm_source: 'test' })
  assert.equal(hasExpandableSpotlightNotes({ sanitizedContent: '<img src="/uploads/help.png">' }), true)
  assert.equal(resolveSpotlightPanel('tutorial', ['guides']), 'guides')
  assert.equal(resolveSpotlightPanel('tutorial', []), null)
  assert.equal(resolveSpotlightPanel('guides', ['details', 'guides']), 'guides')
})

test('Spotlight tutorials prefer specific product links and fall back per product', () => {
  const links = [
    { category_slug: 'shop', tutorial_slug: 'all' },
    { product_slug: 'a', tutorial_slug: '../bad' },
    { product_slug: 'A', tutorial_slug: 'specific' },
  ]
  assert.equal(matchSpotlightTutorial('a', 'shop', links).tutorial_slug, 'specific')
  assert.equal(matchSpotlightTutorial('b', 'shop', links).tutorial_slug, 'all')
  assert.equal(matchSpotlightTutorial('b', 'other', links, [{ product_slug: 'b', tutorial_slug: 'legacy' }]).tutorial_slug, 'legacy')
  assert.equal(matchSpotlightTutorial('b', 'other', links), null)
  assert.deepEqual(orderSpotlightProducts([
    { slug: 'empty', stock_status: 'out_of_stock' }, { slug: 'ready' }, { slug: 'pin' },
  ], ['pin']).map((p) => p.slug), ['pin', 'ready', 'empty'])
})

test('Spotlight gallery excludes inactive prices and all purchase actions use cent totals', () => {
  assert.deepEqual(spotlightStartingPrice({ skus: [
    { is_active: false, price_amount: '0.10' },
    { is_active: true, price_amount: '8.99' },
    { is_active: true, price_amount: '5.75' },
  ] }), { price: '5.75', hasMultiple: true })
  assert.equal(spotlightLineTotal('8.99', 3), '26.97')
  assert.equal(spotlightLineTotal('0.10', 3), '0.30')
  assert.equal(spotlightLineTotal('invalid', 1), '-')
})

test('Spotlight places promotion before the bottom plan guide, with one fallback when the guide is absent', () => {
  const card = readFileSync(new URL('../src/templates/spotlight/components/SpotlightBuyCard.vue', import.meta.url), 'utf8')
  const picker = readFileSync(new URL('../src/components/HostedRechargeSkuPicker.vue', import.meta.url), 'utf8')
  assert.match(card, /<template #before-bottom-actions>[\s\S]*?<SpotlightPromotionCard v-if="promotion"[\s\S]*?<\/template>/)
  assert.match(card, /<SpotlightPromotionCard v-if="promotion && !hasBottomSelfCheck"/)
  const slot = picker.indexOf('<slot name="before-bottom-actions"')
  const guide = picker.indexOf("t('hostedRecharge.selfCheck.triggerHint')", slot)
  assert.ok(slot >= 0 && guide > slot)
  assert.equal((card.match(/<SpotlightPromotionCard /g) || []).length, 2)
})

test('normalizeSpotlightStageFooterConfig defaults to 3s flip_up and clamps invalid values', () => {
  assert.deepEqual(normalizeSpotlightStageFooterConfig(undefined), {
    mode: 'flip',
    intervalMs: 3000,
    flipEffect: 'flip_up',
    slideEffect: 'slide_up',
  })
  assert.deepEqual(normalizeSpotlightStageFooterConfig({
    mode: 'slide',
    interval_seconds: 5,
    flip_effect: 'flip_card',
    slide_effect: 'slide_fade',
  }), {
    mode: 'slide',
    intervalMs: 5000,
    flipEffect: 'flip_card',
    slideEffect: 'slide_fade',
  })
  assert.deepEqual(normalizeSpotlightStageFooterConfig({
    mode: 'invalid',
    interval_seconds: 99,
    flip_effect: 'unknown',
    slide_effect: 'unknown',
  }), {
    mode: 'flip',
    intervalMs: 30000,
    flipEffect: 'flip_up',
    slideEffect: 'slide_up',
  })
  assert.equal(normalizeSpotlightStageFooterConfig({ mode: 'stacked', interval_seconds: 0 }).mode, 'stacked')
})

test('mobile sticky buy bars mark .mobile-buy-bar-active and hide script chat widgets below lg breakpoint', () => {
  const spotlightBar = readFileSync(new URL('../src/templates/spotlight/components/SpotlightMobileBuyBar.vue', import.meta.url), 'utf8')
  const classicBar = readFileSync(new URL('../src/components/product/ProductMobileBar.vue', import.meta.url), 'utf8')
  const vaultBar = readFileSync(new URL('../src/templates/vault/components/VaultProductMobileBar.vue', import.meta.url), 'utf8')
  const globalCss = readFileSync(new URL('../src/style.css', import.meta.url), 'utf8')
  assert.match(spotlightBar, /mobile-buy-bar-active/)
  assert.match(classicBar, /mobile-buy-bar-active/)
  assert.match(vaultBar, /mobile-buy-bar-active/)
  assert.match(globalCss, /@media \(max-width: 1023px\)[\s\S]*body:has\(\.mobile-buy-bar-active\)[\s\S]*#tidio-chat[\s\S]*display: none !important;/)
})

test('product detail drawer hides floating chat widgets across viewports when open', () => {
  const detailDrawer = readFileSync(new URL('../src/templates/spotlight/components/SpotlightDetailDrawer.vue', import.meta.url), 'utf8')
  const globalCss = readFileSync(new URL('../src/style.css', import.meta.url), 'utf8')
  assert.match(detailDrawer, /sp-detail-panel/)
  assert.match(detailDrawer, /Tawk_API\?\.hideWidget/)
  assert.match(globalCss, /body:has\(\.sp-detail-panel\) > div\.widget-visible/)
  assert.match(globalCss, /body:has\(\.sp-detail-panel\) :is\([\s\S]*#tidio-chat[\s\S]*display: none !important;/)
})

test('normalizeSpotlightMobileCardTransition defaults to droplet_tension and supports all 3 droplet modes + standard', () => {
  assert.equal(normalizeSpotlightMobileCardTransition(undefined), 'droplet_tension')
  assert.equal(normalizeSpotlightMobileCardTransition(''), 'droplet_tension')
  assert.equal(normalizeSpotlightMobileCardTransition('droplet_tension'), 'droplet_tension')
  assert.equal(normalizeSpotlightMobileCardTransition('droplet_ripple'), 'droplet_ripple')
  assert.equal(normalizeSpotlightMobileCardTransition('droplet_gooey'), 'droplet_gooey')
  assert.equal(normalizeSpotlightMobileCardTransition('standard'), 'standard')
  assert.equal(normalizeSpotlightMobileCardTransition('invalid_mode'), 'droplet_tension')

  const stageVue = readFileSync(new URL('../src/templates/spotlight/components/SpotlightStage.vue', import.meta.url), 'utf8')
  const stageCss = readFileSync(new URL('../src/templates/spotlight/styles/spotlight.css', import.meta.url), 'utf8')
  assert.match(stageVue, /data-mobile-transition/)
  assert.match(stageVue, /sp-droplet-goo/)
  assert.match(stageVue, /sp-droplet-ripple/)
  assert.match(stageVue, /sp-droplet-sheen/)
  assert.match(stageCss, /@keyframes sp-droplet-compress/)
  assert.match(stageCss, /@keyframes sp-droplet-ripple-out-1/)
  assert.match(stageCss, /@keyframes sp-goo-pull-main/)
})
