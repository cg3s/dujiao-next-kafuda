import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'
import { fileURLToPath } from 'node:url'
import { createHead } from '@unhead/vue/server'
import { createPinia } from 'pinia'
import { createServer } from 'vite'
import { createRenderer, createSSRApp, h, nextTick, reactive, ssrContextKey, type Component } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createMemoryHistory, createRouter } from 'vue-router'
import { soloProductRoute } from '../src/utils/groupBuyLink.ts'
import type { useCheckout as CheckoutFactory } from '../src/composables/useCheckout.ts'
import type { useCart as CartFactory } from '../src/composables/useCart.ts'
import type { useOrderDetail as OrderDetailFactory } from '../src/composables/useOrderDetail.ts'
import type { usePayment as PaymentFactory } from '../src/composables/usePayment.ts'
import type { useProductDetail as ProductDetailFactory } from '../src/composables/useProductDetail.ts'
import type { useGroupOfferHint as GroupHintFactory } from '../src/composables/useGroupOfferHint.ts'
import type { useBuyNowStore as BuyNowStoreFactory } from '../src/stores/buyNow.ts'
import type { useCartStore as CartStoreFactory } from '../src/stores/cart.ts'

function memoryStorage() {
  const values = new Map<string, string>()
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
    removeItem: (key: string) => values.delete(key),
  }
}

const renderer = createRenderer({
  createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
  insert() {}, remove() {}, patchProp() {}, setText() {}, setElementText() {},
  parentNode: () => null, nextSibling: () => null,
})

test('storefront purchase flows use the correct product selection and browser session', { timeout: 90_000 }, async (t) => {
  const browserGlobals = ['window', 'document', 'navigator', 'localStorage', 'sessionStorage'] as const
  const originalGlobals = browserGlobals.map((name) => Object.getOwnPropertyDescriptor(globalThis, name))
  t.after(() => {
    browserGlobals.forEach((name, index) => {
      const descriptor = originalGlobals[index]
      if (descriptor) Object.defineProperty(globalThis, name, descriptor)
      else Reflect.deleteProperty(globalThis, name)
    })
  })
  const browserDocument = Object.assign(new EventTarget(), {
    visibilityState: 'visible', documentElement: { classList: { toggle() {} } }, body: { style: { overflow: '' } },
  })
  const browserWindow = Object.assign(new EventTarget(), { setTimeout, clearTimeout, performance })
  const browserNavigator = { onLine: true }
  for (const [name, value] of Object.entries({ window: browserWindow, document: browserDocument, navigator: browserNavigator, localStorage: memoryStorage(), sessionStorage: memoryStorage() })) {
    Object.defineProperty(globalThis, name, { configurable: true, writable: true, value })
  }

  // Load the same composable and API client as both storefronts, without opening a server port.
  const vite = await createServer({
    root: fileURLToPath(new URL('..', import.meta.url)),
    envFile: false,
    appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => vite.close())
  const { useCheckout } = await vite.ssrLoadModule('/src/composables/useCheckout.ts')
  const { useOrderDetail } = await vite.ssrLoadModule('/src/composables/useOrderDetail.ts')
  const { useAppStore } = await vite.ssrLoadModule('/src/stores/app.ts')
  const { useBuyNowStore } = await vite.ssrLoadModule('/src/stores/buyNow.ts')
  const { useCartStore, cartIdentity, cartCheckoutItems } = await vite.ssrLoadModule('/src/stores/cart.ts')
  const { default: i18n } = await vite.ssrLoadModule('/src/i18n/index.ts')

  await t.test('a fresh checkout link uses current catalogue data and cannot submit or substitute a SKU', async scenario => {
    const { installBuyNowLinks, buyNowLocation } = await vite.ssrLoadModule('/src/utils/buyNowLink.ts')
    const { productAPI } = await vite.ssrLoadModule('/src/api/product.ts')
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/products', component: {} },
      { name: 'product-detail', path: '/products/:slug', component: {} },
      { name: 'checkout', path: '/checkout', component: {} },
    ] })
    const store = useBuyNowStore(createPinia())
    const product = {
      id: 42, slug: 'link', title: { 'zh-CN': 'Link' }, fulfillment_type: 'auto', max_purchase_quantity: 3,
      skus: [{ id: 21, is_active: true, price_amount: '125.00', auto_stock_available: 10 }],
    }
    const detail = scenario.mock.method(productAPI, 'detail', async () => ({ data: { data: product } }))
    installBuyNowLinks(router)
    const link = buyNowLocation({ slug: 'link', skuId: 21, quantity: 2, businessQuote: true, priceAmount: '1.00' })
    assert.deepEqual(link.query, { mode: 'buynow', product: 'link', sku: '21', qty: '2', quote: 'business' })
    await router.push({ ...link, query: { ...link.query, price: '0', discount: '100' } })
    assert.equal(router.currentRoute.value.name, 'checkout')
    assert.deepEqual([store.item?.skuId, store.item?.quantity, store.item?.priceAmount, store.item?.businessQuote], [21, 2, '125.00', true])
    await router.replace({ query: { ...link.query, invoice: 'special', y: '315' } })
    assert.equal(detail.mock.callCount(), 1)
    await router.push({ ...link, query: { ...link.query, sku: '22' } })
    assert.equal(router.currentRoute.value.name, 'product-detail')
    await router.push({ ...link, query: { ...link.query, qty: '4' } })
    assert.equal(router.currentRoute.value.name, 'product-detail')
    await router.push({ ...link, query: { ...link.query, product: '../private' } })
    assert.equal(router.currentRoute.value.path, '/products')
    assert.equal(detail.mock.callCount(), 3)
    assert.equal(store.item?.quantity, 2)
    assert.equal(store.group, null)
  })

  await t.test('product templates and quick buy quote discounted goods before tax and round the premium once per subtotal', async (scenario) => {
    scenario.mock.method(globalThis, 'fetch', async () => Response.json({ status_code: 0, data: { enabled: false } }))
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/', component: {} }, { path: '/products', component: {} },
      { name: 'product-detail', path: '/products/:slug', component: {} },
      { name: 'checkout', path: '/checkout', component: {} },
    ] })
    await router.push('/products/quote')
    const product = {
      id: 11, slug: 'quote', title: { 'zh-CN': 'Fixture' }, price_amount: '125.00',
      stock_status: 'in_stock', purchase_type: 'guest', fulfillment_type: 'auto',
      skus: [{ id: 21, is_active: true, price_amount: '125.00', promotion_price_amount: '100.05', auto_stock_available: 10 }],
    }
    const templates = ['views/ProductDetail', 'templates/atelier/ProductDetail', 'templates/aurora/ProductDetail',
      'templates/vault/ProductDetail', 'components/ProductQuickBuy']
    for (const { file, cap } of templates.flatMap(file => [{ file, cap: 0 }, { file, cap: 12.34 }])) {
      const { default: Page } = await vite.ssrLoadModule('/src/' + file + '.vue')
      const quick = file.endsWith('QuickBuy')
      const pinia = createPinia()
      let state: ReturnType<typeof Page.setup>
      const app = createSSRApp({ ...Page, setup(props: unknown, context: unknown) {
        useAppStore().config = { invoice_config: { enabled: true, premium_rate_percent: '10', premium_max_amount: cap } }
        state = Page.setup(props, context)
        if (!quick) {
          state.backToListTo = '/products'
          state.product.value = product
          state.loading.value = false
          state.selectedSkuId.value = product.skus[0]!.id
        }
        state.quantity.value = 2
        assert.equal(state.businessQuote.value, false, file)
        state.businessQuote.value = true
        return state
      } }, quick ? { product, visible: true } : {}).use(pinia).use(router).use(i18n).use(createHead())
      app.directive('adaptive-icon', {})
      const context: { teleports?: Record<string, string> } = {}
      const html = await renderToString(app, context)
      const content = quick ? context.teleports?.body : html
      assert.ok(content?.includes(cap ? '212.44 CNY' : '220.11 CNY'), file)
      assert.ok(content?.includes(i18n.global.t('quote.businessSubtotal')), file)
      assert.doesNotMatch(content ?? '', /溢价|10%|\b20\.01 CNY/, file)
      assert.ok(content?.includes(i18n.global.t(quick ? 'quickBuy.buyNow' : 'productDetail.buyNow')), file)
      if (quick && cap) {
        const cart = useCartStore(pinia)
        scenario.after(() => cart.removeItem(product.id, product.skus[0]!.id))
        state.handleAddToCart()
        assert.equal(cart.items[0].businessQuote, true)
        assert.equal(cart.items[0].priceAmount, '125.00')
        assert.equal(cart.items[0].quantity, 2)
        state.handleBuyNow()
        const item = useBuyNowStore(pinia).item
        assert.equal(item.businessQuote, true)
        assert.equal(item.priceAmount, '125.00')
        assert.equal(item.quantity, 2)
      }
    }
  })

  await t.test('Aurora matrix and offers follow the same selected SKU and ignore expired promotions', async scenario => {
    const { default: Page } = await vite.ssrLoadModule('/src/templates/aurora/ProductDetail.vue')
    // The group offer clock has no unmount hook during SSR.
    scenario.mock.timers.enable({ apis: ['setInterval', 'setTimeout'] })
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { name: 'home', path: '/', component: {} }, { path: '/products', component: {} },
      { path: '/promotions', component: {} }, { name: 'product-detail', path: '/products/:slug', component: {} },
    ] })
    await router.push('/?product=monthly&sku=32')
    for (const expired of [false, true]) {
      const item = {
        id: 20, slug: 'monthly', title: { 'zh-CN': 'Monthly' }, fulfillment_type: 'hosted_recharge',
        stock_status: 'in_stock', price_amount: '125.00', purchase_type: 'guest',
        promotion_rules: [{ id: 9, type: 'percent', name: 'Example offer', value: '5', min_amount: '50',
          ends_at: expired ? '2000-01-01T00:00:00Z' : undefined }],
        skus: ['PH', 'CL'].map((country, i) => ({
          id: 31 + i, sku_code: 'chatgpt_plus_' + country + '_direct_1m', spec_values: { country },
          stock_status: 'in_stock', is_active: true, price_amount: i ? '138.00' : '125.00',
          promotion_price_amount: i ? '131.10' : '118.75',
        })),
      }
      const app = createSSRApp({ ...Page, setup(props: unknown, context: unknown) {
        useAppStore().config = { currency: 'CNY', spotlight_config: { default_product_slug: 'another' } }
        const state = Page.setup(props, context)
        state.product.value = item
        state.loading.value = false
        state.selectSkuById(32)
        assert.equal(Number(state.detailPrice.value.final), expired ? 138 : 131.1)
        return state
      } }, { homeSlug: item.slug }).use(createPinia()).use(router).use(i18n).use(createHead())
      app.directive('adaptive-icon', {})
      const html = await renderToString(app)
      assert.match(html, /class="au-prices /)
      if (expired) {
        assert.doesNotMatch(html, /Example offer|131\.10|118\.75/)
        assert.match(html, /138\.00/)
      } else {
        assert.match(html, /\/promotions\?product=monthly&amp;sku=32/)
        assert.match(html, /Example offer/)
        assert.match(html, /131\.10/)
      }
    }
  })

  await t.test('Spotlight stage renders fulfillment steps above trust tags', async () => {
    const { default: SpotlightStage } = await vite.ssrLoadModule('/src/templates/spotlight/components/SpotlightStage.vue')
    const { resolveSpotlightProductAccent } = await vite.ssrLoadModule('/src/templates/spotlight/utils/spotlightShowcase.ts')
    const props = {
      stageKey: 'fixture', productTitle: 'Example', specTitle: 'Plus', priceLabel: '¥100',
      accent: resolveSpotlightProductAccent('fixture'), totalSlides: 1, showFulfillmentSteps: true,
      tags: [{ name: 'fixture', label: 'Fixture trust tag', style: 'feature_solid' }],
    }
    const html = await renderToString(createSSRApp(SpotlightStage, props).use(i18n))
    const firstStep = html.indexOf(i18n.global.t('spotlight.stage.stepPay'))
    const lastStep = html.indexOf(i18n.global.t('spotlight.stage.stepActivate'))
    const tag = html.indexOf('Fixture trust tag')
    assert.ok(firstStep >= 0 && lastStep > firstStep && tag > lastStep)
  })

  await t.test('Spotlight starts mobile direct purchases with the selected plan, region and real billing period', async (scenario) => {
    Object.assign(browserWindow, { matchMedia: () => ({ matches: true }) })
    scenario.after(() => { Reflect.deleteProperty(browserWindow, 'matchMedia') })
    const { default: Stage } = await vite.ssrLoadModule('/src/templates/spotlight/components/SpotlightStage.vue')
    const { default: BuyBar } = await vite.ssrLoadModule('/src/templates/spotlight/components/SpotlightMobileBuyBar.vue')
    const { resolveSpotlightProductAccent } = await vite.ssrLoadModule('/src/templates/spotlight/utils/spotlightShowcase.ts')
    const props = {
      stageKey: 'monthly', productTitle: 'ChatGPT', specTitle: 'Pro 100', priceLabel: '¥300',
      period: 'month', regionLabel: '菲律宾', showFulfillmentSteps: true,
      accent: resolveSpotlightProductAccent('fixture'), totalSlides: 1,
    }
    const renderStage = (overrides = {}) => renderToString(createSSRApp(Stage, { ...props, ...overrides }).use(i18n))
    const monthly = await renderStage()
    assert.match(monthly, /is-mobile-compressed/)
    assert.match(monthly, /ChatGPT Pro 100 · 原号直充 · 1个月 · 菲律宾/)
    const yearly = await renderStage({ period: 'year' })
    assert.match(yearly, /原号直充 · 1年/)
    const pack = await renderStage({ specTitle: '250', period: null, regionLabel: '', credit: true })
    assert.match(pack, /Codex 点数/)
    assert.doesNotMatch(pack, /1个月|原号直充/)
    assert.doesNotMatch(await renderStage({ showFulfillmentSteps: false }), /is-mobile-compressed/)
    const summary = 'Pro 100 · 菲律宾 · 1个月'
    const bar = await renderToString(createSSRApp(BuyBar, {
      visible: true, productTitle: props.productTitle, direct: true, specLabel: summary,
      priceDisplay: '¥95', originalDisplay: props.priceLabel, priceLabel: i18n.global.t('products.promotionTag'),
      requiresLogin: false, canPurchase: true,
    }).use(i18n))
    assert.ok(bar.includes(summary) && bar.includes(props.priceLabel) && bar.includes('¥95'))
    assert.ok(bar.includes(i18n.global.t('products.promotionTag')))
    assert.ok(bar.includes(i18n.global.t('payment.payableAmountLabel')))
    assert.doesNotMatch(bar, /ChatGPT · Pro/)
    assert.ok(bar.includes(i18n.global.t('productDetail.addToCart')))
    assert.ok(bar.includes(i18n.global.t('spotlight.card.buyNow')))
    const businessBar = await renderToString(createSSRApp(BuyBar, {
      visible: true, productTitle: props.productTitle, direct: true, specLabel: summary,
      businessQuote: true, priceDisplay: '¥104.50', requiresLogin: false, canPurchase: true,
    }).use(i18n))
    assert.ok(businessBar.includes(i18n.global.t('quote.beforeTax')))
    assert.ok(businessBar.includes(i18n.global.t('spotlight.card.buyNow')))
  })

  await t.test('Spotlight promotion cards keep the rule and countdown and link directly to the offers list', async () => {
    const { default: Card } = await vite.ssrLoadModule('/src/templates/spotlight/components/SpotlightPromotionCard.vue')
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/promotions', component: {} }] })
    const render = (endsAt: number | null) => renderToString(createSSRApp(Card, { promotion: {
      name: 'Summer', hint: '5% off', count: 1, endsAt,
    } }).use(router).use(i18n))
    const end = Date.now() + 3 * 86_400_000
    const active = await render(end)
    assert.match(active, /Summer[\s\S]*5% off/)
    assert.ok(active.includes(new Date(end).toISOString()))
    assert.match(active, /role="timer"/)
    assert.ok(active.includes('href="/promotions"'))
    assert.doesNotMatch(await render(null), /<time\b|role="timer"/)
  })

  await t.test('Spotlight renders the offer list and shopping links even for old detail URLs', async (scenario) => {
    const { default: Promotions } = await vite.ssrLoadModule('/src/templates/spotlight/Promotions.vue')
    const { spotlightCatalogState: catalog } = await vite.ssrLoadModule('/src/templates/spotlight/utils/spotlightCatalog.ts')
    // SSR never unmounts the team offer widget to stop its clock.
    scenario.mock.timers.enable({ apis: ['setInterval', 'setTimeout'] })
    const { loaded, products } = catalog
    Object.assign(browserWindow, { location: { origin: 'https://shop.test' } })
    scenario.after(() => {
      Object.assign(catalog, { loaded, products })
      Reflect.deleteProperty(browserWindow, 'location')
    })
    catalog.loaded = true
    catalog.products = [{
      slug: 'bundle', promotion_rules: [
        { id: 1, name: 'Summer', type: 'percent', min_amount: '5', value: '5' },
        { id: 2, name: 'Winter', type: 'fixed', min_amount: '50', value: '10' },
      ],
    }]
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/promotions', component: Promotions }, { path: '/products/:slug?', component: {} },
    ] })
    for (const url of ['/promotions', '/promotions?offer=1&product=bundle', '/promotions?from=checkout&product=bundle&sku=4']) {
      await router.push(url)
      const html = await renderToString(createSSRApp(Promotions).use(createPinia()).use(router).use(i18n).use(createHead()))
      assert.ok(html.includes('Summer') && html.includes('Winter'))
      assert.ok(html.includes('href="/products/bundle'))
      assert.doesNotMatch(html, /href="[^"]*offer=|offer-detail/)
    }
  })

  await t.test('checkout keeps session guidance and refund rules in separate collapsed disclosures', async () => {
    const { default: Notices } = await vite.ssrLoadModule('/src/templates/spotlight/components/SpotlightRechargeNotices.vue')
    const render = (props: Record<string, unknown>) => renderToString(createSSRApp(Notices, props).use(i18n))
    const hosted = await render({ hosted: true, policy: 'split' })
    const sections = [...hosted.matchAll(/<details\b[^>]*>\s*<summary\b[^>]*>([\s\S]*?)<\/summary>([\s\S]*?)<\/details>/g)]
    assert.equal(sections.length, 2)
    assert.ok(sections[0]![1]!.includes(i18n.global.t('spotlight.card.sessionNotice')))
    assert.ok(sections[0]![2]!.includes(i18n.global.t('spotlight.card.sessionPrivacy')))
    assert.ok(sections[1]![1]!.includes(i18n.global.t('refundGuidance.title')))
    assert.doesNotMatch(hosted, /<details[^>]*\bopen\b|dialog|quefa/i)
    for (const key of ['online.detail', 'balance.detail']) {
      assert.ok(sections[1]![2]!.includes(i18n.global.t('refundGuidance.' + key)))
    }
    const direct = await render({ hosted: false, policy: 'shop' })
    assert.ok(direct.includes(i18n.global.t('spotlight.card.authorizationNotice')))
    assert.ok(direct.includes(i18n.global.t('refundGuidance.shop.detail')))
    assert.ok(!direct.includes(i18n.global.t('refundGuidance.online.detail')))
    const sessionOnly = await render({ hosted: true })
    assert.equal(sessionOnly.match(/<details\b/g)?.length, 1)
    assert.ok(!sessionOnly.includes(i18n.global.t('refundGuidance.title')))
    assert.doesNotMatch(await render({ hosted: false }), /<details\b/)
  })

  await t.test('Spotlight keeps the configured self-check placement even with multiple regions', async (scenario) => {
    Object.assign(browserDocument, { body: { style: {} } })
    scenario.after(() => { Reflect.deleteProperty(browserDocument, 'body') })
    const { default: Picker } = await vite.ssrLoadModule('/src/components/HostedRechargeSkuPicker.vue')
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/', component: {} }] })
    await router.push('/')
    const render = (selfCheck: Record<string, unknown>) => renderToString(createSSRApp(Picker, {
      compactStorefront: true, plans: [{ value: 'plus_1m', label: 'Plus', available: true }],
      activePlan: 'plus_1m', channels: [], selfCheck,
      regions: ['PH', 'CL'].map((region, index) => ({
        id: index + 1, region, label: region, price: '125.00', available: true, selected: !index,
      })),
    }).use(createPinia()).use(router).use(i18n).use(createHead()))
    const header = await render({ enabled: true, entry_position: 'plan_header' })
    const bottom = await render({ enabled: true, entry_position: 'bottom_actions' })
    const disabled = await render({ enabled: false, entry_position: 'bottom_actions' })
    for (const key of ['trigger', 'triggerHint', 'triggerAction']) {
      const text = i18n.global.t('hostedRecharge.selfCheck.' + key)
      assert.equal(header.includes(text), key === 'trigger')
      assert.equal(bottom.includes(text), key !== 'trigger')
      assert.ok(!disabled.includes(text))
    }
  })

  await t.test('product links restore SKU, quantity, use and image after loading and on browser history changes', async (scenario) => {
    const { useProductDetail } = await vite.ssrLoadModule('/src/composables/useProductDetail.ts')
    const product = {
      id: 30, slug: 'share', stock_status: 'in_stock', purchase_type: 'guest', fulfillment_type: 'manual',
      images: ['/uploads/one.png', '/uploads/two.png'], min_purchase_quantity: 2, max_purchase_quantity: 7,
      skus: [11, 22].map(id => ({ id, price_amount: '15.00', is_active: true, manual_stock_total: 10, stock_status: 'in_stock' })),
    }
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { name: 'product-detail', path: '/products/:slug', component: {} }, { path: '/checkout', component: {} },
    ] })
    await router.push('/products/share?aff=ref&sku=22&qty=5&quote=business&image=2&panel=details#notes')
    let detail!: ReturnType<typeof ProductDetailFactory>
    const app = renderer.createApp({ setup() {
      useAppStore().config = { invoice_config: { enabled: true } }
      detail = useProductDetail({
        fetchDetail: async () => product, manageSeo: false, manageAffiliate: false,
      })
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    await delay(10)
    const selection = () => [detail.selectedSkuId.value, detail.quantity.value, detail.businessQuote.value,
      detail.images.value.indexOf(detail.currentImage.value) + 1]
    assert.deepEqual(selection(), [22, 5, true, 2])
    await router.push('/products/share?aff=ref#notes')
    await nextTick()
    assert.deepEqual(selection(), [11, 2, false, 1])
    router.back()
    for (let i = 0; i < 20 && !router.currentRoute.value.query.sku; i++) await delay(5)
    assert.deepEqual(selection(), [22, 5, true, 2])
    detail.selectSkuById(11)
    detail.quantity.value = 3
    detail.businessQuote.value = false
    detail.currentImage.value = detail.images.value[0]!
    for (let i = 0; i < 20 && router.currentRoute.value.query.qty !== '3'; i++) await delay(5)
    assert.deepEqual(router.currentRoute.value.query, { aff: 'ref', panel: 'details', sku: '11', qty: '3' })
    assert.equal(router.currentRoute.value.hash, '#notes')
    await router.push('/products/share?sku=999&qty=200&image=3&quote=invalid')
    assert.deepEqual(selection(), [11, 2, false, 1])
    detail.quantity.value = 4
    await router.push('/checkout?mode=buynow')
    await delay(10)
    assert.equal(router.currentRoute.value.fullPath, '/checkout?mode=buynow')
  })

  await t.test('quick buy restores only visible catalogue items without buying or adding to cart', async (scenario) => {
    const { default: QuickBuy } = await vite.ssrLoadModule('/src/components/ProductQuickBuy.vue')
    const { useQuickBuy } = await vite.ssrLoadModule('/src/composables/useQuickBuy.ts')
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/products', component: {} }] })
    await router.push('/products?page=3&quick=desk&sku=2&qty=4&quote=business#offers')
    const product = {
      id: 32, slug: 'desk', stock_status: 'in_stock', purchase_type: 'guest', fulfillment_type: 'manual',
      skus: [1, 2].map(id => ({ id, price_amount: '20.00', is_active: true, manual_stock_total: 6 })),
    }
    const products = reactive({ value: [] as (typeof product)[] })
    let drawer!: ReturnType<typeof useQuickBuy>
    let state!: ReturnType<typeof QuickBuy.setup>
    const pinia = createPinia()
    const app = renderer.createApp({ setup() {
      useAppStore().config = { invoice_config: { enabled: true } }
      drawer = useQuickBuy(products)
      const props = reactive({ product, visible: drawer.quickBuyVisible })
      state = QuickBuy.setup(props, { emit() {}, expose() {} })
      return () => h('div')
    } })
    app.provide(ssrContextKey, {}).use(pinia).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    assert.equal(drawer.quickBuyVisible.value, false)
    products.value.push(product)
    await nextTick()
    assert.equal(drawer.quickBuyProduct.value?.slug, 'desk')
    assert.equal(drawer.quickBuyVisible.value, true)
    assert.deepEqual([state.selectedSkuId.value, state.quantity.value, state.businessQuote.value], [2, 4, true])
    state.selectedSkuId.value = 1
    state.quantity.value = 3
    state.businessQuote.value = false
    for (let i = 0; i < 20 && router.currentRoute.value.query.qty !== '3'; i++) await delay(5)
    assert.deepEqual(router.currentRoute.value.query, { page: '3', quick: 'desk', sku: '1', qty: '3' })
    drawer.quickBuyVisible.value = false
    for (let i = 0; i < 20 && drawer.quickBuyVisible.value; i++) await delay(5)
    assert.equal(router.currentRoute.value.fullPath, '/products?page=3#offers')
    drawer.openQuickBuy(product, 2)
    for (let i = 0; i < 20 && !drawer.quickBuyVisible.value; i++) await delay(5)
    assert.deepEqual([state.selectedSkuId.value, state.quantity.value, state.businessQuote.value], [2, 1, false])
    await router.push('/products?quick=absent&sku=1&qty=3')
    assert.equal(drawer.quickBuyVisible.value, false)
    assert.equal(useCartStore(pinia).items.length, 0)
    assert.ok(!useBuyNowStore(pinia).item)
  })

  await t.test('Spotlight orders regions by list price and keeps promotion prices for the purchase total', async (scenario) => {
    const { useProductDetail } = await vite.ssrLoadModule('/src/composables/useProductDetail.ts')
    const product = {
      id: 1, slug: 'regional-prices', stock_status: 'in_stock', purchase_type: 'guest',
      fulfillment_type: 'hosted_recharge', price_amount: '125.00',
      skus: ['PH', 'CL'].map((country, index) => ({
        id: index + 1, sku_code: 'chatgpt_plus_' + country + '_direct_1m', spec_values: { country },
        price_amount: index ? '138.00' : '125.00', promotion_price_amount: index ? '99.00' : '118.75',
        is_active: true, stock_status: 'in_stock',
      })),
    }
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { name: 'home', path: '/', component: {} }, { path: '/checkout', component: {} },
    ] })
    await router.push('/')
    let detail!: ReturnType<typeof ProductDetailFactory>
    const app = renderer.createApp({ setup() {
      detail = useProductDetail({
        slug: product.slug, fetchDetail: async () => product, useOriginalChoicePrices: true, syncRoute: true,
        manageSeo: false, manageAffiliate: false,
      })
      return () => h('div')
    } })
    const pinia = createPinia()
    app.use(pinia).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    await nextTick()
    assert.deepEqual(detail.hostedRegionOptions.value.map(({ id, price }) => [id, price]), [
      [1, '125.00 CNY'], [2, '138.00 CNY'],
    ])
    assert.equal(detail.selectedSkuId.value, 1)
    assert.equal(detail.selectedSkuPromotionFinalPrice.value, '118.75')
    detail.selectedSkuId.value = 2
    assert.equal(detail.selectedSkuPromotionFinalPrice.value, '99.00')
    assert.equal(detail.hostedRegionOptions.value.find(region => region.selected)?.price, '138.00 CNY')

    assert.equal(detail.quoteEnabled.value, false)
    const store = useAppStore(pinia)
    store.config = { invoice_config: { enabled: true, premium_rate_percent: '10', surcharge_rate_percent: '6' } }
    await nextTick()
    assert.equal(detail.quoteEnabled.value, true)
    assert.equal(detail.businessQuote.value, false)
    detail.businessQuote.value = true
    assert.equal(detail.quotePrice(detail.quoteBaseTotal.value), 108.90)
    assert.deepEqual(detail.hostedRegionOptions.value.map(({ id, price }) => [id, price]), [
      [1, '137.50 CNY'], [2, '151.80 CNY'],
    ])
    assert.equal(detail.selectedSkuId.value, 2)
    detail.selectedSkuId.value = 1
    assert.equal(detail.businessQuote.value, true)
    assert.equal(detail.quoteBaseTotal.value, 118.75)
    assert.equal(detail.quotePrice(detail.quoteBaseTotal.value), 130.63)
    assert.equal(detail.mobileBarSkuPromotionPriceDisplay.value, '130.63 CNY')
    store.config.invoice_config.premium_max_amount = 5
    assert.equal(detail.quotePrice(detail.quoteBaseTotal.value), 123.75)
    assert.equal(detail.mobileBarSkuPromotionPriceDisplay.value, '123.75 CNY')
    assert.deepEqual(detail.hostedRegionOptions.value.map(region => region.price), ['130.00 CNY', '143.00 CNY'])
    for (let i = 0; i < 20 && !router.currentRoute.value.query.quote; i++) await delay(5)
    assert.deepEqual(router.currentRoute.value.query, { product: 'regional-prices', sku: '1', quote: 'business' })
    detail.buyNow()
    const item = useBuyNowStore(pinia).item
    assert.equal(item.priceAmount, '125.00')
    assert.equal(item.businessQuote, true)
    assert.equal(item.quantity, 1)
    store.config.invoice_config.premium_rate_percent = 0
    assert.equal(detail.quotePrice(detail.quoteBaseTotal.value), 118.75)
    detail.product.value = { ...product }
    assert.equal(detail.businessQuote.value, true)
    detail.product.value.invoice_enabled = false
    assert.equal(detail.quoteEnabled.value, false)
    assert.equal(detail.businessQuote.value, false)
    detail.product.value.invoice_enabled = true
    assert.equal(detail.businessQuote.value, false)
    detail.businessQuote.value = true
    detail.product.value = { ...product, id: 99 }
    assert.equal(detail.businessQuote.value, false)
  })

  await t.test('team rules explain each existing-account policy and preserve custom campaign terms', async () => {
    const { default: GroupRules } = await vite.ssrLoadModule('/src/components/groupBuy/GroupRules.vue')
    const policies = [
      [{}, 'publicNote'],
      [{ allow_existing_unpaid: false, allow_existing_paid: false }, 'publicNote'],
      [{ allow_existing_unpaid: true }, 'unpaidNote'],
      [{ allow_existing_paid: true }, 'paidNote'],
      [{ allow_existing_unpaid: true, allow_existing_paid: true }, 'allNote'],
    ] as const
    for (const [policy, expected] of policies) {
      const offer = { ...policy, confirm_hours: 24, leader_reward: '20', member_reward: '10', terms: { 'zh-CN': 'fixture terms' } }
      const html = await renderToString(createSSRApp(GroupRules, { offer }).use(createPinia()).use(i18n).use(createHead()))
      for (const [, key] of policies) assert.equal(html.includes(i18n.global.t('groupBuy.' + key)), key === expected)
      assert.ok(html.includes('fixture terms'))
    }
  })

  await t.test('each public team shows the eligibility and rewards for its own revision', async scenario => {
    const { default: PlazaTeams } = await vite.ssrLoadModule('/src/components/groupBuy/PlazaTeams.vue')
    scenario.mock.timers.enable({ apis: ['setInterval'] })
    const group = { count: 1, size: 2, expires_at: new Date(Date.now() + 3600000).toISOString() }
    const teams = [
      { ...group, id: 'old', previous_rules: true, offer: { rule_version: 1, member_reward: '11' } },
      { ...group, id: 'new', offer: { rule_version: 2, member_reward: '22', allow_existing_paid: true } },
    ]
    const props = { teams, detail: true, busy: false, loading: false, error: '', more: false }
    const html = await renderToString(createSSRApp(PlazaTeams, props).use(createPinia()).use(i18n).use(createHead()))
    const [old, current] = html.match(/<article\b[^>]*>[\s\S]*?<\/article>/g) ?? []
    assert.ok(old?.includes(i18n.global.t('groupBuy.previousRules')))
    assert.ok(old?.includes(i18n.global.t('groupBuy.publicNote')))
    assert.ok(old?.includes(i18n.global.t('groupBuy.maxMember', { amount: '11' })))
    assert.ok(!current?.includes(i18n.global.t('groupBuy.previousRules')))
    assert.ok(current?.includes(i18n.global.t('groupBuy.paidNote')))
    assert.ok(current?.includes(i18n.global.t('groupBuy.maxMember', { amount: '22' })))
  })

  await t.test('team acceptance sends the reviewed rules on public, private and login return requests', async scenario => {
    const { groupBuyAPI } = await vite.ssrLoadModule('/src/api/groupBuy.ts')
    const calls: Array<{ url: string; body: Record<string, unknown> }> = []
    scenario.mock.method(globalThis, 'fetch', async (input: string, opts: RequestInit) => {
      calls.push({ url: input, body: JSON.parse(String(opts.body)) })
      return Response.json({ status_code: 0, data: { intent: 'fixture' } })
    })
    await groupBuyAPI.accept('team', { token: 'team.signature' }, 4)
    await groupBuyAPI.accept('team', { id: 'team' }, 7)
    await groupBuyAPI.accept('team', {}, 9)
    assert.deepEqual(calls.map(({ body }) => [body.id, body.public, body.token, body.rule_version]), [
      ['team', false, 'team.signature', 4],
      ['team', true, undefined, 7],
      ['team', false, undefined, 9],
    ])
    for (const call of calls) assert.ok(call.url.endsWith('/group-buys/accept'))
  })

  await t.test('a team deal on another region is discoverable without granting it to the selected SKU', async scenario => {
    const { useGroupOfferHint } = await vite.ssrLoadModule('/src/composables/useGroupOfferHint.ts')
    const { groupBuyAPI } = await vite.ssrLoadModule('/src/api/groupBuy.ts')
    const props = reactive({ productId: 8, skuId: 301, checkout: false })
    const deal = { product_id: 8, campaign_id: 12, sku_ids: [302] }
    const other = { product_id: 9, campaign_id: 13, sku_ids: [301] }
    const expired = { ...deal, campaign_id: 14, sku_ids: [301], ends_at: new Date(0).toISOString() }
    const requests: [number, number | undefined][] = []
    scenario.mock.method(groupBuyAPI, 'offers', async (product: number, sku?: number) => {
      requests.push([product, sku])
      return { enabled: true, public_enabled: true, items: [deal, other, expired] }
    })
    const seat = { id: 'open', public: true, status: 'open', count: 1, size: 2,
      expires_at: new Date(Date.now() + 3600000).toISOString(),
      offer: { ...deal, campaign_id: 15, allow_public: true, sku_ids: [301] } }
    const lookup = scenario.mock.method(groupBuyAPI, 'find', async () => ({ items: [seat] }))
    let hint!: ReturnType<typeof GroupHintFactory>
    const app = renderer.createApp({ setup() {
      hint = useGroupOfferHint(props)
      return () => h('div')
    } })
    scenario.mock.timers.enable({ apis: ['setTimeout'] })
    const tick = async () => {
      await nextTick()
      scenario.mock.timers.tick(200)
      await Promise.resolve()
      await nextTick()
    }
    app.use(createPinia()).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    await tick()
    assert.deepEqual(hint.offers.value, [deal])
    assert.deepEqual(hint.matchingOffers.value, [])
    assert.equal(hint.offer.value, undefined)
    await tick()
    assert.equal(hint.joinOnly.value?.campaign_id, 15)
    assert.equal(hint.publicGroups.value.length, 1)
    assert.equal(hint.publicTotal.value, 1)
    assert.deepEqual(lookup.mock.calls[0].arguments[0], { product_id: 8, sku_id: 301, page: 1, page_size: 20 })
    props.skuId = 302
    await tick()
    assert.deepEqual(hint.matchingOffers.value, [deal])
    assert.deepEqual(hint.offer.value, deal)
    assert.equal(hint.joinOnly.value, undefined)
    assert.deepEqual(hint.publicGroups.value, [])
    assert.equal(hint.publicTotal.value, 0)
    assert.deepEqual(requests, [[8, undefined]])

    props.skuId = 303
    await tick()
    assert.equal(hint.joinOnly.value, undefined)
    props.checkout = true
    await tick()
    await tick()
    assert.deepEqual(requests.at(-1), [8, 303])
    assert.equal(hint.offer.value, undefined)
    assert.equal(lookup.mock.callCount(), 3)
    useAppStore().config = { tenant: { mode: 'reseller' } }
    await tick()
    assert.deepEqual(hint.offers.value, [])
    assert.equal(requests.length, 2)
  })

  await t.test('hosted direct recharge defaults to the first spec and the first available region', async (scenario) => {
    Object.assign(browserWindow, { location: { origin: 'https://shop.test' } })
    const { useProductDetail } = await vite.ssrLoadModule('/src/composables/useProductDetail.ts')
    const sku = (id: number, plan: string, country: string, price_amount: string) => ({
      id,
      sku_code: `chatgpt_${plan}_${country}_direct_1m`,
      spec_values: { country },
      price_amount,
      is_active: true,
      stock_status: 'in_stock',
    })
    const skus = [
      sku(1, 'plus', 'PH', '120.00'),
      sku(2, 'plus', 'EG', '100.00'),
      sku(9, 'plus_pro20x', 'PH', '125.00'),
      sku(3, 'pro', 'PH', '300.00'),
      sku(4, 'pro', 'EG', '250.00'),
      { ...sku(5, 'go', 'PH', '50.00'), stock_status: 'out_of_stock' },
      sku(6, 'go', 'JP', '80.00'),
      sku(7, 'go', 'US', '85.00'),
      { ...sku(8, 'team', 'EG', '500.00'), stock_status: 'out_of_stock' },
    ]
    let product = {
      id: 1, slug: 'direct-fixture', skus, stock_status: 'in_stock', purchase_type: 'guest',
      fulfillment_type: 'hosted_recharge', price_amount: '100.00',
    }
    scenario.mock.method(globalThis, 'fetch', async (url: string) => {
      assert.equal(url, `/api/v1/public/products/${product.slug}`)
      return Response.json({ status_code: 0, data: product })
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { name: 'product-detail', path: '/products/:slug', component: {} },
    ] })
    await router.push('/products/direct-fixture')
    let detail!: ReturnType<typeof ProductDetailFactory>
    const app = renderer.createApp({ setup() {
      detail = useProductDetail()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let attempt = 0; detail.loading.value && attempt < 100; attempt++) await delay(10)
    assert.deepEqual(detail.directSkuSpecs.value.map(({ label }) => label), ['Go 1M', 'Plus 1个月', 'Pro 1M', 'Team 1M'])
    assert.equal(detail.activeSkuSpec.value, 'go_1m')
    assert.equal(detail.selectedSkuId.value, 6)
    assert.equal(detail.mobileBarSkuPriceDisplay.value, '80.00 CNY')
    assert.equal(detail.canPurchase.value, true)

    detail.selectSkuSpec('plus_1m')
    assert.deepEqual(detail.visibleSkus.value.map((row: { id: number }) => row.id), [2, 1, 9])
    assert.deepEqual(detail.hostedRegionOptions.value.map(({ id, selected }) => [id, selected]), [[2, true], [1, false]])
    assert.deepEqual(detail.hostedChannelOptions.value, [])
    assert.equal(detail.isLowestPriceSku(skus[1]), true)
    assert.equal(detail.isLowestPriceSku(skus[0]), false)
    assert.equal(detail.selectedSkuId.value, 2)
    assert.equal(detail.mobileBarSkuPriceDisplay.value, '100.00 CNY')
    assert.equal(detail.canPurchase.value, true)
    detail.selectedSkuId.value = 1
    assert.deepEqual(detail.hostedChannelOptions.value.map(({ id, selected, price }) => [id, selected, price]), [
      [1, true, '120.00 CNY'],
      [9, false, '125.00 CNY'],
    ])
    detail.selectedSkuId.value = 9
    assert.equal(detail.hostedRegionOptions.value.find(option => option.selected)?.price, '125.00 CNY')
    detail.selectSkuSpec('plus_1m')
    assert.equal(detail.selectedSkuId.value, 9)
    assert.equal(detail.mobileBarSkuPriceDisplay.value, '125.00 CNY')
    const cart: ReturnType<typeof CartStoreFactory> = useCartStore()
    scenario.after(() => localStorage.removeItem('cart_items'))
    detail.addToCart()
    detail.addToCart()
    assert.ok(detail.purchaseWarning.value)
    assert.deepEqual(cart.items.map(item => [item.fulfillmentType, item.skuId, item.quantity]), [['hosted_recharge', 9, 1]])

    detail.selectSkuSpec('pro_1m')
    assert.deepEqual(detail.visibleSkus.value.map((row: { id: number }) => row.id), [4, 3])
    assert.equal(detail.selectedSkuId.value, 4)
    assert.equal(detail.mobileBarSkuPriceDisplay.value, '250.00 CNY')
    detail.addToCart()
    assert.deepEqual(cart.items.map(cartIdentity), ['1:9', '1:4'])
    assert.deepEqual(detail.hostedChannelOptions.value, [])
    assert.equal(detail.canPurchase.value, true)

    detail.selectSkuSpec('team_1m')
    assert.equal(detail.selectedSkuId.value, 0)
    assert.equal(detail.canPurchase.value, false)
    for (let i = 0; i < 20 && !router.currentRoute.value.query.plan; i++) await delay(5)
    assert.deepEqual(router.currentRoute.value.query, { plan: 'team_1m' })
    detail.addToCart()
    assert.equal(cart.items.length, 2)

    // Leaving a public team for a solo purchase must restore both the plan and its selected region.
    await router.push(soloProductRoute(product.slug, 9))
    assert.equal(detail.activeSkuSpec.value, 'plus_1m')
    assert.equal(detail.selectedSkuId.value, 9)
    assert.equal(detail.mobileBarSkuPriceDisplay.value, '125.00 CNY')
    await router.push(soloProductRoute(product.slug, 999))
    assert.equal(detail.selectedSkuId.value, 9)

    product = { ...product, id: 2, slug: 'single-region', skus: [skus.find(row => row.id === 3)!] }
    await router.push('/products/single-region')
    await detail.loadProduct()
    assert.deepEqual(detail.directSkuSpecs.value.map(({ label }) => label), ['Pro 1M'])
    assert.equal(detail.activeSkuSpec.value, 'pro_1m')
    assert.equal(detail.selectedSkuId.value, 3)
    assert.equal(detail.mobileBarSkuPriceDisplay.value, '300.00 CNY')
    assert.equal(detail.canPurchase.value, true)

    product = { ...product, id: 3, slug: 'first-spec-sold-out', skus: [skus.find(row => row.id === 8)!, skus[0]!] }
    await router.push('/products/first-spec-sold-out')
    await detail.loadProduct()
    assert.deepEqual(detail.directSkuSpecs.value.map(({ label }) => label), ['Plus 1个月', 'Team 1M'])
    assert.equal(detail.activeSkuSpec.value, 'plus_1m')
    assert.equal(detail.selectedSkuId.value, 1)
    assert.equal(detail.canPurchase.value, true)

    const manualSkus = [
      { ...sku(1, 'plus', 'PH', '120.00'), sort_order: 10 },
      { ...sku(3, 'pro', 'PH', '300.00'), sort_order: 50, spec_values: { country: 'PH', 'plan_label_zh-CN': '专业版' } },
      { ...sku(6, 'go', 'JP', '80.00'), sort_order: 20 },
    ]
    product = { ...product, id: 4, slug: 'manual-sort-hosted', direct_sku_manual_sort: true, skus: manualSkus } as any
    await router.push('/products/manual-sort-hosted')
    await detail.loadProduct()
    assert.deepEqual(detail.directSkuSpecs.value.map(({ label }) => label), ['专业版', 'Go 1M', 'Plus 1个月'])
    assert.equal(detail.activeSkuSpec.value, 'pro_1m')
    assert.equal(detail.selectedSkuId.value, 3)
  })

  await t.test('gpt_direct separates subscriptions from credits, sorts specs and regions by price, and selects the cheapest subscription first', async (scenario) => {
    Object.assign(browserWindow, { location: { origin: 'https://shop.test' } })
    const { useProductDetail } = await vite.ssrLoadModule('/src/composables/useProductDetail.ts')
    const directSku = (id: number, sku_code: string, plan: string, country: string, label: string, price_amount: string, stock_status = 'in_stock') => ({
      id,
      sku_code,
      spec_values: { plan, country, 'zh-CN': label, 'zh-TW': label, 'en-US': label },
      price_amount,
      is_active: true,
      stock_status,
    })
    // Mirrors alphabetical SKUCode order returned by backend for kafuda_gpt_direct.
    const skus = [
      directSku(1, 'GPT-CREDIT1000-PH', 'credit1000', 'PH', 'Codex 点数 1000', '255.00'),
      directSku(2, 'GPT-CREDIT250-PH', 'credit250', 'PH', 'Codex 点数 250', '64.00'),
      directSku(3, 'GPT-CREDIT500-PH', 'credit500', 'PH', 'Codex 点数 500', '128.00'),
      directSku(4, 'GPT-GO-US', 'go', 'US', 'Go', '58.00'),
      directSku(5, 'GPT-GO-EG', 'go', 'EG', 'Go', '26.00'),
      directSku(6, 'GPT-PLUS-US', 'plus', 'US', 'Plus', '145.00'),
      directSku(7, 'GPT-PLUS-NG', 'plus', 'NG', 'Plus', '40.00', 'out_of_stock'),
      directSku(8, 'GPT-PLUS-PH', 'plus', 'PH', 'Plus', '110.00'),
      directSku(9, 'GPT-PLUS-HALF-PH', 'plus_half', 'PH', 'Plus 半价', '55.00'),
      directSku(10, 'GPT-PRO-20X-PH', 'pro_20x', 'PH', 'Pro 20x', '1010.00'),
      directSku(11, 'GPT-PRO-5X-CL', 'pro_5x', 'CL', 'Pro 5x', '630.00'),
    ]
    const product = {
      id: 10, slug: 'kafuda-gpt-fixture', skus, stock_status: 'in_stock', purchase_type: 'guest',
      fulfillment_type: 'gpt_direct', price_amount: '26.00',
    }
    scenario.mock.method(globalThis, 'fetch', async (url: string) => {
      assert.equal(url, `/api/v1/public/products/${product.slug}`)
      return Response.json({ status_code: 0, data: product })
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { name: 'product-detail', path: '/products/:slug', component: {} },
    ] })
    await router.push('/products/kafuda-gpt-fixture')
    let detail!: ReturnType<typeof ProductDetailFactory>
    const app = renderer.createApp({ setup() {
      detail = useProductDetail()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let attempt = 0; detail.loading.value && attempt < 100; attempt++) await delay(10)

    assert.deepEqual(
      detail.directSkuSpecs.value.map(({ value, group }) => [value, group]),
      [
        ['Go', 'subscriptions'],
        ['Plus 半价', 'subscriptions'],
        ['Plus', 'subscriptions'],
        ['Pro 5x', 'subscriptions'],
        ['Pro 20x', 'subscriptions'],
        ['Codex 点数 250', 'credits'],
        ['Codex 点数 500', 'credits'],
        ['Codex 点数 1000', 'credits'],
      ],
    )
    assert.equal(detail.activeSkuSpec.value, 'Go')
    assert.equal(detail.selectedSkuId.value, 5)
    assert.deepEqual(
      detail.hostedRegionOptions.value.map(({ id, selected, lowest, available, price }) => [id, selected, lowest, available, price]),
      [
        [5, true, true, true, '26.00 CNY'],
        [4, false, false, true, '58.00 CNY'],
      ],
    )
    assert.deepEqual(detail.hostedChannelOptions.value, [])
    assert.equal(detail.canPurchase.value, true)

    detail.selectSkuSpec('Plus')
    assert.equal(detail.selectedSkuId.value, 8)
    assert.deepEqual(
      detail.hostedRegionOptions.value.map(({ id, selected, lowest, available }) => [id, selected, lowest, available]),
      [
        [8, true, true, true],
        [6, false, false, true],
        [7, false, false, false],
      ],
    )
    assert.deepEqual(detail.hostedChannelOptions.value, [])

    detail.selectSkuSpec('Codex 点数 250')
    assert.equal(detail.selectedSkuId.value, 2)
    assert.equal(detail.mobileBarSkuPriceDisplay.value, '64.00 CNY')
    assert.equal(detail.canPurchase.value, true)
    const cart: ReturnType<typeof CartStoreFactory> = useCartStore()
    scenario.after(() => localStorage.removeItem('cart_items'))
    detail.addToCart()
    assert.deepEqual(cart.items.map(item => [item.fulfillmentType, item.skuId, item.quantity]), [['gpt_direct', 2, 1]])
    detail.selectSkuSpec('Plus')
    detail.selectedSkuId.value = 7
    detail.addToCart()
    assert.deepEqual(cart.items.map(cartIdentity), ['10:2'])
  })

  await t.test('direct authorization rejects redirects and hides reflected HTTP errors', async (scenario) => {
    const { userOrderAPI } = await vite.ssrLoadModule('/src/api/order.ts')
    const { ApiRequestError } = await vite.ssrLoadModule('/src/api/client.ts')
    const sessionToken = 'synthetic-session-not-for-logs'
    const session = JSON.stringify({ sessionToken }, null, 2)
    const reported: unknown[][] = []
    scenario.mock.method(console, 'error', (...args: unknown[]) => reported.push(args))
    const localWrites = scenario.mock.method(localStorage, 'setItem')
    const sessionWrites = scenario.mock.method(sessionStorage, 'setItem')
    const request = scenario.mock.method(globalThis, 'fetch', async (url: string, options: RequestInit) => {
      assert.equal(url, '/api/v1/orders/paid-fixture/direct-authorize')
      assert.equal(options.method, 'POST')
      assert.equal(options.redirect, 'error')
      assert.equal(options.cache, 'no-store')
      assert.deepEqual(JSON.parse(String(options.body)), { session })
      return Response.json({ status_code: 502, msg: session }, { status: 502 })
    })

    await assert.rejects(userOrderAPI.authorizeDirect('paid-fixture', session), (error: unknown) => {
      assert.ok(error instanceof ApiRequestError)
      assert.equal(error.status, 502)
      assert.ok(!error.message.includes(sessionToken))
      return true
    })
    assert.equal(request.mock.callCount(), 1)
    assert.ok(!JSON.stringify(reported).includes(sessionToken))
    assert.equal(localWrites.mock.callCount(), 0)
    assert.equal(sessionWrites.mock.callCount(), 0)
  })

  await t.test('cart summary follows the checkout scope and skips unavailable direct products', async (scenario) => {
    const { useCart } = await vite.ssrLoadModule('/src/composables/useCart.ts')
    const { refreshCartStockSnapshots } = await vite.ssrLoadModule('/src/utils/cartStock.ts')
    const { productAPI } = await vite.ssrLoadModule('/src/api/index.ts')
    scenario.mock.method(productAPI, 'detail', async (slug: string) => ({
      data: { data: {
        fulfillment_type: slug === 'direct' ? 'gpt_direct' : 'hosted_recharge',
        skus: [{ id: 7, is_active: true, is_sold_out: slug === 'direct', stock_status: 'in_stock' }],
      } },
    }))
    let cart!: ReturnType<typeof CartStoreFactory>
    let view!: ReturnType<typeof CartFactory>
    const app = renderer.createApp({ setup() {
      cart = useCartStore()
      view = useCart()
      return () => h('div')
    } })
    app.use(createPinia()).use(i18n).use(createHead()).mount({})
    scenario.after(() => { app.unmount(); localStorage.removeItem('cart_items') })
    const item = { productId: 1, skuId: 7, slug: 'direct', title: {}, priceAmount: '21.00', quantity: 1, fulfillmentType: 'gpt_direct' }
    cart.addItem(item, 3)
    assert.deepEqual(view.checkoutTo.value, { path: '/checkout', query: { direct: '1:7' } })
    assert.equal(view.summaryCount.value, 1)
    const hosted = { ...item, productId: 3, slug: 'hosted', fulfillmentType: 'hosted_recharge',
      skuCode: 'chatgpt_plus_eg_direct_1m', skuSpecValues: { country: 'EG' } }
    cart.addItem(hosted)
    assert.equal(view.splitCheckout.value, true)
    assert.equal(view.checkoutTo.value, null)
    assert.match(view.itemSkuDisplay(hosted), /Plus/)
    assert.equal(view.directCheckoutTo(hosted).query.direct, '3:7')
    await refreshCartStockSnapshots(cart)
    assert.equal(view.itemMaxQuantity(cart.items[0]!), 0)
    assert.equal(view.itemMaxQuantity(cart.items[1]!), 1)
    cart.updateQuantity(3, 5, 7)
    assert.equal(cart.items[1]?.quantity, 1)
    cart.addItem({ ...item, productId: 2, slug: 'regular', fulfillmentType: 'manual' }, 3)
    assert.equal(view.checkoutTo.value, '/checkout')
    assert.equal(view.totalItems.value, 5)
    assert.equal(view.summaryCount.value, 3)
    assert.equal(view.totalAmount.value, '63.00')
    cart.removeItem(2, 7)
    cart.removeItem(3, 7)
    assert.equal(view.checkoutTo.value, null)
  })

  await t.test('cart uses pre-tax business prices without changing the stored SKU or rounding each regular line separately', async (scenario) => {
    const { useCart } = await vite.ssrLoadModule('/src/composables/useCart.ts')
    const pinia = createPinia()
    let cart!: ReturnType<typeof CartStoreFactory>
    let view!: ReturnType<typeof CartFactory>
    const app = renderer.createApp({ setup() {
      useAppStore().config = { invoice_config: { enabled: true, premium_rate_percent: 10 } }
      cart = useCartStore()
      view = useCart()
      return () => h('div')
    } })
    app.use(pinia).use(i18n).use(createHead()).mount({})
    scenario.after(() => { app.unmount(); localStorage.removeItem('cart_items') })
    const item = { productId: 1, skuId: 7, slug: '', title: {}, priceAmount: '100.05', quantity: 1, fulfillmentType: 'manual', businessQuote: true }
    cart.addItem(item)
    cart.addItem({ ...item, productId: 2 })
    assert.equal(view.totalLabel.value, i18n.global.t('quote.businessSubtotal'))
    assert.equal(view.totalAmount.value, '220.11')
    assert.deepEqual(cart.items.map(view.itemSubtotal), ['110.06 CNY', '110.05 CNY'])
    assert.equal(cart.items[0]!.priceAmount, '100.05')
    const invoice = useAppStore(pinia).config.invoice_config
    invoice.premium_max_amount = 15
    assert.equal(view.totalAmount.value, '215.10')
    assert.deepEqual(cart.items.map(view.itemSubtotal), ['110.06 CNY', '105.04 CNY'])
    cart.addItem({ ...item, productId: 3, businessQuote: false })
    assert.equal(view.totalAmount.value, '300.15')
    assert.equal(view.cartSubtitle.value, i18n.global.t('cart.mixedQuoteHint'))
    cart.addItem({ ...item, productId: 4, fulfillmentType: 'gpt_direct' })
    assert.equal(view.itemSubtotal(cart.items.find(row => row.productId === 4)!), '110.06 CNY')
    invoice.premium_max_amount = 3
    assert.equal(view.itemSubtotal(cart.items.find(row => row.productId === 4)!), '103.05 CNY')
    assert.equal(view.totalAmount.value, '300.15')
  })

  const mountCheckout = async (scenario: TestContext, {
    guest = false, direct = !guest, online = guest, initialPreviewFailure, coupon = '', fillGuestCredentials = guest, previewData,
    cartRoute, missingSku = false, group = false,
  }: {
    guest?: boolean
    direct?: boolean
    online?: boolean
    initialPreviewFailure?: 'network' | 'temporary' | 'validation'
    coupon?: string
    fillGuestCredentials?: boolean
    previewData?: Record<string, unknown>
    cartRoute?: string
    missingSku?: boolean
    group?: boolean
  } = {}) => {
    Object.assign(globalThis, { localStorage: memoryStorage(), sessionStorage: memoryStorage() })
    let reloads = 0
    Object.assign(browserWindow, { localStorage, sessionStorage, location: { reload: () => { reloads++ } } })
    if (!guest) localStorage.setItem('user_token', 'initial-buyer-test-token')
    if (group) localStorage.setItem('user_profile', JSON.stringify({ id: 42 }))
    const submitted = Promise.withResolvers<string | undefined>()
    const result = Promise.withResolvers<Response>()
    const response = (data: unknown) => Response.json({ status_code: 0, data })
    const requests: string[] = []
    const orderRequests: string[] = []
    const postedOrders: Array<{ body: Record<string, unknown>; key: string | null }> = []
    const submittedItems: unknown[] = []
    const previewRequests: unknown[] = []
    const orderPath = guest ? '/api/v1/guest/orders' : '/api/v1/orders'
    const channel = { id: 12, provider_type: 'epay', channel_type: 'alipay' }
    let unavailablePath = ''
    scenario.mock.method(globalThis, 'fetch', async (input: string, opts: RequestInit) => {
      const path = new URL(input, 'http://shop.test').pathname
      requests.push(path)
      if (path === unavailablePath) return Response.json({ status_code: 500, msg: 'Test service unavailable' }, { status: 503 })
      if (path.startsWith('/api/v1/public/products/')) {
        const slug = path.split('/').at(-1)!
        const id = Number(slug)
        return response({
          id, slug, purchase_type: guest ? 'guest' : 'member',
          fulfillment_type: id === 2 ? 'manual' : id === 3 ? 'hosted_recharge' : 'gpt_direct',
          skus: (missingSku ? [8] : [7, 8]).map(id => ({
            id, is_active: true, stock_status: 'in_stock', manual_stock_total: -1, price_amount: '100.00',
          })),
        })
      }
      if (path === `${orderPath}/preview`) {
        previewRequests.push(JSON.parse(String(opts.body)))
        if (previewRequests.length === 1) {
          if (initialPreviewFailure === 'network') throw new TypeError('Test connection interrupted')
          if (initialPreviewFailure === 'temporary') return Response.json({ status_code: 500, msg: 'Test service unavailable' }, { status: 502 })
          if (initialPreviewFailure === 'validation') return Response.json({ status_code: 400, msg: 'Retired SKU is unavailable' })
        }
        return response(previewData ?? { total_amount: '100.00', currency: 'CNY' })
      }
      if (path === '/api/v1/wallet') return response({ balance: '300.00' })
      if (path === '/api/v1/order/payment-channels') return response([channel])
      if (path === `${orderPath}/create-and-pay`) {
        orderRequests.push(path)
        postedOrders.push({ body: JSON.parse(String(opts.body)), key: new Headers(opts.headers).get('Idempotency-Key') })
        submittedItems.push(JSON.parse(String(opts.body)).items)
        submitted.resolve(new Headers(opts.headers).get('Authorization') ?? undefined)
        return result.promise
      }
      assert.fail(`Unexpected checkout request: ${path}`)
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { name: 'cart', path: '/cart', component: {} },
      { name: 'checkout', path: '/checkout', component: {} },
      { name: 'payment', path: '/pay', component: {} },
    ] })
    await router.push(cartRoute ?? (group ? '/checkout?mode=buynow&team=1' : '/checkout?mode=buynow'))
    let checkout!: ReturnType<typeof CheckoutFactory>
    let buyNow!: ReturnType<typeof BuyNowStoreFactory>
    let cart!: ReturnType<typeof CartStoreFactory>
    const app = renderer.createApp({ setup() {
      useAppStore().config = { wallet_only_payment: !online, site_currency: 'CNY', payment_channels: [channel] }
      buyNow = useBuyNowStore()
      buyNow.setItem({ productId: 1, skuId: 7, slug: 'demo', title: { 'zh-CN': 'Test product' }, priceAmount: '100.00', quantity: 1, fulfillmentType: direct ? 'gpt_direct' : 'manual', purchaseType: guest ? 'guest' : 'member' })
      if (group) buyNow.group = { intent: 'test-intent', userId: 42, productId: 1, skuId: 7 }
      cart = useCartStore()
      if (cartRoute) {
        cart.addItem({ ...buyNow.item!, slug: '1', fulfillmentType: 'gpt_direct' })
        cart.addItem({ ...buyNow.item!, slug: '1', fulfillmentType: 'gpt_direct', skuId: 8 })
        cart.addItem({ ...buyNow.item!, slug: '2', productId: 2, fulfillmentType: 'manual' }, 2)
        cart.addItem({ ...buyNow.item!, slug: '3', productId: 3, fulfillmentType: 'hosted_recharge' })
      }
      checkout = useCheckout()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    if (coupon) checkout.couponCode.value = coupon
    if (guest && fillGuestCredentials) {
      checkout.guestEmail.value = 'buyer@example.test'
      checkout.guestPassword.value = 'test-order-password'
    }
    if (missingSku || checkout.cartItems.value.length === 0) {
      await delay(350)
      assert.equal(checkout.canSubmit.value, false)
    } else if (initialPreviewFailure) {
      for (let attempt = 0; checkout.checkoutAlert.value?.level !== 'error' && attempt < 500; attempt++) await delay(10)
      assert.equal(checkout.checkoutAlert.value?.level, 'error')
    } else if (!guest || fillGuestCredentials) {
      if (online) {
        for (let attempt = 0; checkout.paymentChannels.value.length === 0 && attempt < 500; attempt++) await delay(10)
        assert.equal(checkout.paymentChannels.value.length, 1)
        checkout.handleSelectChannel(channel)
      }
      if (group) {
        for (let attempt = 0; !checkout.groupQuote.value && attempt < 500; attempt++) await delay(10)
        assert.equal(checkout.canSubmit.value, false)
      } else {
        for (let attempt = 0; !checkout.canSubmit.value && attempt < 500; attempt++) await delay(10)
        assert.equal(checkout.canSubmit.value, true)
      }
    }
    return {
      checkout, buyNow, cart, router, channel, submitted: submitted.promise, submittedItems, requests, orderRequests, previewRequests, postedOrders,
      failRequestsTo: (path: string) => { unavailablePath = path },
      acceptOrder: () => result.resolve(response({ order_no: 'ORDER-1' })),
      replaceBuyer: () => {
        localStorage.setItem('user_token', 'next-buyer-test-token')
        browserWindow.dispatchEvent(Object.assign(new Event('storage'), { key: 'user_token', storageArea: localStorage }))
      },
      reloads: () => reloads,
    }
  }

  const groupPreview = () => ({
    total_amount: '100.00', currency: 'CNY', group_buy: {
      eligible: true, mode: 'merchant', quote_id: 'reviewed-quote', rule_version: 1, currency: 'CNY', total: '100.00',
      ordinary: { wallet: '0.00', online: '100.00' }, team: { wallet: '0.00', online: '100.00', reward: '5.00' },
      expires_at: new Date(Date.now() + 120000).toISOString(),
    },
  })
  await t.test('Aurora and Spotlight reviews only advertise points on eligible orders', async scenario => {
    const { default: OrderReviews } = await vite.ssrLoadModule('/src/components/review/OrderReviews.vue')
    const { pointsAPI } = await vite.ssrLoadModule('/src/api/points.ts')
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/me/points', component: {} }, { path: '/orders/:orderNo', component: {} },
    ] })
    await router.push('/orders/DJ123')
    const assistData = {
      enabled: true, reward_enabled: true, reward_available: true, reward_chances: 3,
      items: [{ product_id: 1, title: { 'zh-CN': 'Plus' }, can_review: true }],
    }
    let enabled = true
    scenario.mock.method(pointsAPI, 'summary', async () => ({
      enabled, balance: 104, earning_rules: { review: { enabled: true, points: 20 } },
    }))
    for (const template of ['aurora', 'spotlight']) {
      for (const [earn, guest] of [[true, false], [true, true], [false, false]]) {
        enabled = earn
        const html = await renderToString(createSSRApp({
          ...OrderReviews,
          async setup(props: unknown, context: unknown) {
            useAppStore().config = { storefront_template: template }
            const state = OrderReviews.setup(props, context)
            await nextTick()
            return state
          },
        }, {
          order: { order_no: 'DJ123', status: 'completed' }, adminAssist: true, assistData,
          guestAuth: guest ? { email: 'guest@example.test', order_password: 'test' } : undefined,
        }).use(createPinia()).use(router).use(i18n).use(createHead()))
        assert.ok(html.includes(i18n.global.t('reviews.question')), template)
        assert.doesNotMatch(html, /抽奖|抽獎|\bAI\b|\bdraws?\b|lottery|aiWeight/i, template)
        assert.equal(html.includes(i18n.global.t('reviews.pointsPill', { points: 20 })), earn && !guest, template)
        assert.equal(html.includes(i18n.global.t('reviews.rulesToggle')), earn && !guest, template)
        assert.equal(html.includes('/me/points'), earn && !guest, template)
      }
    }
  })

  await t.test('guest order auto-link notices follow the server flag without disabling manual claims', async scenario => {
    const { templateView } = await vite.ssrLoadModule('/src/templates/registry.ts')
    const { default: GuestOrderClaim } = await vite.ssrLoadModule('/src/components/GuestOrderClaim.vue')
    const { default: EmailChangeForm } = await vite.ssrLoadModule('/src/components/security/EmailChangeForm.vue')
    const router = createRouter({ history: createMemoryHistory(), routes: [
      '/', '/privacy', '/terms', '/auth/register', '/auth/login', '/guest/orders',
    ].map(path => ({ path, component: {} })) })
    await router.push('/auth/register')
    const storage = localStorage
    Object.assign(globalThis, { localStorage: memoryStorage() })
    scenario.after(() => { Object.assign(globalThis, { localStorage: storage }) })
    const render = async (page: Component, config: object, props = {}) => renderToString(createSSRApp({
      setup() {
        useAppStore().config = config
        return () => h(page, props)
      },
    }).use(createPinia()).use(router).use(i18n).use(createHead()))
    const notice = i18n.global.t('guestClaim.autoLinkNotice')
    const registration = templateView('auth/Register', () => vite.ssrLoadModule('/src/views/auth/Register.vue'))
    for (const template of ['aurora', 'spotlight', 'atelier', 'vault']) {
      localStorage.setItem('dj-storefront-template', template)
      const { default: Register } = await registration()
      for (const enabled of [undefined, false, true]) {
        const config = { auto_claim_guest_orders_enabled: enabled, email_verification_enabled: true }
        const html = await render(Register, config)
        assert.equal(html.includes(notice), enabled === true, template)
        assert.ok(html.includes(i18n.global.t('auth.register.codeLabel')), template)
      }
      assert.ok(!(await render(Register, { auto_claim_guest_orders_enabled: true, email_verification_enabled: false })).includes(notice))
    }

    const detail = {
      order: { order_no: 'DJ123', status: 'paid', paid_at: '2026-01-01' },
      guestAuth: { email: 'member@example.test', order_password: 'example-password' },
    }
    const binding = {
      requiresOldEmailCode: false, currentEmailDisplay: '', newEmail: '', oldCode: '', newCode: '',
      sendingCode: false, oldCodeCooldown: 0, newCodeCooldown: 0, changingEmail: false,
    }
    for (const enabled of [undefined, false, true]) {
      const config = { auto_claim_guest_orders_enabled: enabled }
      const guest = await render(GuestOrderClaim, config, detail)
      assert.ok(guest.includes(i18n.global.t(enabled ? 'guestClaim.registerHint' : 'guestClaim.signInHint')))
      assert.ok(guest.includes('/auth/register?redirect='))
      const noSignup = { ...config, registration_enabled: false, email_verification_enabled: false }
      assert.ok((await render(GuestOrderClaim, noSignup, detail)).includes(i18n.global.t('guestClaim.signInHint')))
      assert.equal((await render(EmailChangeForm, noSignup, binding)).includes(notice), enabled === true)
      assert.ok(!(await render(EmailChangeForm, config, { ...binding, requiresOldEmailCode: true })).includes(notice))
      localStorage.setItem('user_token', 'claim-member')
      assert.ok((await render(GuestOrderClaim, config, detail)).includes(i18n.global.t('guestClaim.link')))
      localStorage.removeItem('user_token')
    }
  })

  await t.test('only member product orders show the guest order guide as one dialog trigger', async scenario => {
    const { default: OrdersPanel } = await vite.ssrLoadModule('/src/views/personal/OrdersPanel.vue')
    const { default: GuestOrderClaim } = await vite.ssrLoadModule('/src/components/GuestOrderClaim.vue')
    const { memberViewState } = await vite.ssrLoadModule('/src/utils/memberView.ts')
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/me/orders', component: {} }, { path: '/products', component: {} },
    ] })
    await router.push('/me/orders')
    Object.assign(globalThis, { localStorage: memoryStorage() })
    localStorage.setItem('user_token', 'claim-member')
    const pinia = createPinia()
    const render = (component: Component, props = {}) =>
      renderToString(createSSRApp(component, props).use(pinia).use(router).use(i18n).use(createHead()))
    const title = i18n.global.t('guestClaim.guideTitle')
    const panel = await render(OrdersPanel)
    const buttons = panel.match(/<button\b[^>]*>[\s\S]*?<\/button>/g) ?? []
    const guide = buttons.filter(button => button.includes(title))
    assert.equal(guide.length, 1)
    assert.match(guide[0]!, /aria-haspopup="dialog"/)
    assert.ok(guide[0]!.includes(i18n.global.t('guestClaim.guideAction')))
    assert.ok(panel.indexOf(i18n.global.t('orders.tabs.recharge')) < panel.indexOf(title))
    assert.ok(panel.indexOf(title) < panel.indexOf(i18n.global.t('orders.stats.totalMatched')))

    // Select the other tab before the first render without dispatching a wallet request.
    const recharge = await render({ ...OrdersPanel, setup(props: unknown, context: unknown) {
      const state = OrdersPanel.setup(props, context)
      state.activeTab.value = 'recharge'
      return state
    } })
    assert.ok(!recharge.includes(title))
    const detail = await render(GuestOrderClaim, {
      order: { order_no: 'DJ123', status: 'paid', paid_at: '2026-01-01' },
      guestAuth: { email: 'member@example.test', order_password: 'example-password' },
    })
    assert.ok(!detail.includes(title))
    assert.ok(detail.includes(i18n.global.t('guestClaim.link')))
    scenario.after(() => { memberViewState.value = 'off' })
    memberViewState.value = 'active'
    assert.ok((await render(OrdersPanel)).includes(title))
  })

  await t.test('order inquiries and after-sales open dialogs while only the details buttons link to orders', async scenario => {
    const { default: OrdersPanel } = await vite.ssrLoadModule('/src/views/personal/OrdersPanel.vue')
    const { memberViewState } = await vite.ssrLoadModule('/src/utils/memberView.ts')
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/me/orders', component: {} }, { path: '/products', component: {} }, { path: '/orders/:orderNo', component: {} },
    ] })
    await router.push('/me/orders')
    Object.assign(globalThis, { localStorage: memoryStorage() })
    localStorage.setItem('user_token', 'ticket-member')
    const pinia = createPinia()
    const render = () => renderToString(createSSRApp({ ...OrdersPanel, setup(props: unknown, context: unknown) {
      useAppStore().config = { tickets: { mode: 'open', member_enabled: true } }
      const state = OrdersPanel.setup(props, context)
      state.orderLoading.value = false
      state.orders.value = [{ order_no: 'DJ100', status: 'canceled' }, { order_no: 'DJ200', status: 'paid' }]
      return state
    } }).use(pinia).use(router).use(i18n).use(createHead()))
    const html = await render()
    const buttons = html.match(/<button\b[^>]*>[\s\S]*?<\/button>/g) ?? []
    for (const key of ['tickets.orderInquiry', 'tickets.create']) {
      const button = buttons.find(item => item.includes(i18n.global.t(key)))
      assert.match(button ?? '', /aria-haspopup="dialog"/)
    }
    assert.doesNotMatch(html, /open_ticket/)
    assert.deepEqual(html.match(/href="\/orders\/[^"]+"/g), ['href="/orders/DJ100"', 'href="/orders/DJ200"'])
    scenario.after(() => { memberViewState.value = 'off' })
    memberViewState.value = 'active'
    const readOnly = await render()
    assert.ok(readOnly.includes(i18n.global.t('tickets.orderInquiry')))
    assert.ok(readOnly.includes(i18n.global.t('tickets.create')))
  })

  await t.test('guest binding verifies the original mailbox, clears stale codes and rejects account changes', async scenario => {
    const { useGuestOrderClaim } = await vite.ssrLoadModule('/src/composables/useGuestOrderClaim.ts') as typeof import('../src/composables/useGuestOrderClaim.ts')
    const { useUserAuthStore } = await vite.ssrLoadModule('/src/stores/userAuth.ts')
    Object.assign(globalThis, { localStorage: memoryStorage() })
    localStorage.setItem('user_token', 'claim-member')
    const requests: unknown[] = []
    scenario.mock.method(globalThis, 'fetch', async (path: string, init: RequestInit) => {
      requests.push([path, JSON.parse(String(init.body))])
      const data = path.endsWith('/code') ? { retry_after: 72 } : { order_no: 'DJ123' }
      return Response.json({ status_code: 0, data })
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/me/orders', component: {} }, { name: 'order-detail', path: '/orders/:order_no', component: {} },
    ] })
    await router.push('/me/orders')
    let claim!: ReturnType<typeof useGuestOrderClaim>
    const app = renderer.createApp({ setup() {
      useUserAuthStore().user = { email: 'member@example.test', email_verified_at: '2026-01-01' }
      claim = useGuestOrderClaim({})
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    claim.setOpen(true)
    claim.manualOrderNo.value = 'DJ123'
    claim.manualPassword.value = 'example-password'
    assert.equal(claim.canSubmit.value, true)
    claim.manualEmail.value = 'original@example.test'
    assert.equal(claim.canSubmit.value, false)
    await claim.request('claim')
    assert.deepEqual(requests, [])
    await Promise.all([claim.request('code'), claim.request('code')])
    assert.equal(claim.cooldown.value, 72)
    assert.equal(claim.canSend.value, false)
    claim.code.value = '012345'
    claim.manualOrderNo.value = 'DJ1234'
    assert.equal(claim.code.value, '')
    claim.manualOrderNo.value = 'DJ123'
    claim.code.value = '012345'
    localStorage.setItem('user_token', 'different-session')
    await claim.request('claim')
    assert.equal(requests.length, 1)
    localStorage.setItem('user_token', 'claim-member')
    await Promise.all([claim.request('claim'), claim.request('claim')])
    const guest = { email: 'original@example.test', order_password: 'example-password' }
    assert.deepEqual(requests, [
      ['/api/v1/orders/DJ123/claim-guest/code', guest],
      ['/api/v1/orders/DJ123/claim-guest', { ...guest, code: '012345' }],
    ])
    assert.equal(router.currentRoute.value.fullPath, '/orders/DJ123')
    assert.equal(claim.manualPassword.value, '')
    assert.equal(claim.code.value, '')
  })

  await t.test('registration return verifies member ownership before replacing a guest detail link', async scenario => {
    const { useGuestOrderDetail } = await vite.ssrLoadModule('/src/composables/useGuestOrderDetail.ts')
    const { saveGuestOrderAuth, loadGuestOrderAuth, clearGuestOrderAuth } = await vite.ssrLoadModule('/src/utils/guestOrderAuth.ts')
    const { useUserAuthStore } = await vite.ssrLoadModule('/src/stores/userAuth.ts')
    Object.assign(globalThis, { localStorage: memoryStorage() })
    localStorage.setItem('user_token', 'claim-member')
    saveGuestOrderAuth({ email: 'member@example.test', order_password: 'example-password' })
    scenario.after(clearGuestOrderAuth)
    const calls: string[] = []
    scenario.mock.method(globalThis, 'fetch', async (path: string, init: RequestInit) => {
      calls.push(path)
      if (path.includes('/guest/')) return Response.json({ status_code: 404, msg: 'expired guest lookup' })
      assert.equal(new Headers(init.headers).get('Authorization'), 'Bearer claim-member')
      return Response.json({ status_code: 0, data: { order_no: 'DJ123' } })
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { path: '/guest/orders/:order_no', component: {} }, { name: 'order-detail', path: '/orders/:order_no', component: {} },
    ] })
    await router.push('/guest/orders/DJ123')
    const app = renderer.createApp({ setup() {
      useUserAuthStore().user = { email: 'member@example.test', email_verified_at: '2026-01-01' }
      useGuestOrderDetail()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let n = 0; n < 100 && router.currentRoute.value.name !== 'order-detail'; n++) await delay(10)
    assert.equal(router.currentRoute.value.fullPath, '/orders/DJ123')
    assert.deepEqual(calls, ['/api/v1/guest/orders/DJ123', '/api/v1/orders/DJ123'])
    assert.equal(loadGuestOrderAuth().order_password, '')
  })

  await t.test('team metrics pin the current member, deduplicate actions and never redirect on failure', async scenario => {
    const { useGroupEvents } = await vite.ssrLoadModule('/src/composables/useGroupEvents.ts')
    const { useUserAuthStore } = await vite.ssrLoadModule('/src/stores/userAuth.ts')
    Object.assign(globalThis, { localStorage: memoryStorage() })
    localStorage.setItem('user_token', 'fixture-session')
    const events: Array<{ path: string; payload: Record<string, unknown>; headers: Headers }> = []
    scenario.mock.method(globalThis, 'fetch', async (input: string, opts: RequestInit) => {
      const path = new URL(input, 'http://shop.test').pathname
      events.push({ path, payload: JSON.parse(String(opts.body)), headers: new Headers(opts.headers) })
      return Response.json({ status_code: 401, msg: 'test-only' })
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'order-detail', path: '/orders/:id', component: {} }] })
    await router.push('/orders/example')
    let record!: (event: Record<string, unknown>) => void
    const pinia = createPinia()
    const app = renderer.createApp({ setup() {
      useAppStore().config = { site_currency: 'CNY' }
      record = useGroupEvents()
      return () => h('div')
    } })
    app.use(pinia).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    const exposure = { order_no: 'example', campaign_id: 1, action: 'exposed' }
    record(exposure)
    record(exposure)
    record({ group_id: 'demo', action: 'copy' })
    record({ group_id: 'demo', action: 'poster' })
    await delay(10)
    assert.deepEqual(events.map(event => event.payload), [exposure, { group_id: 'demo', action: 'copy' }, { group_id: 'demo', action: 'poster' }])
    for (const event of events) {
      assert.equal(event.path, '/api/v1/group-buys/events')
      assert.equal(event.headers.get('Authorization'), 'Bearer fixture-session')
      assert.match(event.headers.get('Idempotency-Key')!, /^[a-f0-9]{32}$/)
    }
    assert.equal(localStorage.getItem('user_token'), 'fixture-session')
    await router.replace('/orders/example?admin_assist=1')
    record(exposure)
    await router.replace('/orders/example')
    localStorage.setItem('user_token', 'other-session')
    record(exposure)
    useUserAuthStore(pinia).token = ''
    record(exposure)
    await delay(10)
    assert.equal(events.length, 3)
  })

  await t.test('group checkout sends only a confirmed quote and keeps channel selection bound to it', async scenario => {
    const page = await mountCheckout(scenario, { online: true, group: true, previewData: groupPreview() })
    const { checkout } = page
    assert.equal(Object.hasOwn(page.previewRequests[0] as object, 'group_buy_intent'), false)
    assert.equal((page.previewRequests.at(-1) as any).channel_id, 12)
    await checkout.handleSubmit()
    assert.equal(page.postedOrders.length, 0)
    checkout.chooseGroup('team')
    assert.equal(checkout.canSubmit.value, true)
    checkout.couponCode.value = 'changed'
    assert.equal(checkout.canSubmit.value, false)
    assert.equal(checkout.groupQuote.value, null)
    for (let attempt = 0; !checkout.groupQuote.value && attempt < 500; attempt++) await delay(10)
    assert.equal(checkout.groupConfirmed.value, false)
    checkout.chooseGroup('team')
    const before = page.previewRequests.length
    const request = checkout.handleSubmit()
    await page.submitted
    assert.equal(page.previewRequests.length, before)
    const { body, key } = page.postedOrders[0]!
    assert.match(key!, /^[a-f0-9]{32}$/)
    assert.equal(body.group_buy_intent, 'test-intent')
    assert.equal(body.group_buy_quote_id, 'reviewed-quote')
    assert.equal(body.group_buy_confirmed, true)
    assert.equal(body.channel_id, 12)
    page.acceptOrder()
    await request
    assert.equal(page.buyNow.group, null)
  })

  await t.test('changing payment invalidates a team quote and opting out previews without team fields', async scenario => {
    const page = await mountCheckout(scenario, { online: true, group: true, previewData: groupPreview() })
    const { checkout } = page
    checkout.chooseGroup('team')
    checkout.useBalance.value = true
    assert.equal(checkout.canSubmit.value, false)
    assert.equal(checkout.groupConfirmed.value, false)
    checkout.chooseGroup('ordinary')
    await delay(400)
    assert.equal(checkout.groupIntent.value, '')
    assert.equal(Object.hasOwn(page.previewRequests.at(-1) as object, 'group_buy_intent'), false)
  })

  await t.test('checkout refund guidance updates on payment method switches and eligibility changes', async scenario => {
    const { checkout, channel } = await mountCheckout(scenario, { cartRoute: '/checkout?direct=3:7', guest: true })
    assert.equal(checkout.refundPolicy.value, 'shop')
    const partner = { ...channel, id: 11, provider_type: 'quefa' }
    const config = useAppStore().config
    config.payment_channels = [partner, channel]
    checkout.handleSelectChannel(partner)
    assert.equal(checkout.refundPolicy.value, 'online')
    checkout.handleSelectChannel(channel)
    assert.equal(checkout.refundPolicy.value, 'shop')
    checkout.handleSelectChannel(partner)
    config.payment_channels = [channel]
    await nextTick()
    assert.equal(checkout.refundPolicy.value, 'choose')
    config.payment_channels = []
    assert.equal(checkout.refundPolicy.value, undefined)
  })

  for (const [cartRoute, productId, expectedType, count, remaining] of [
    ['/checkout?direct=1:7', 1, 'gpt_direct', 1, ['1:8', '2:7', '3:7']],
    ['/checkout?direct=3:7', 3, 'hosted_recharge', 1, ['1:7', '1:8', '2:7']],
    ['/checkout', 2, 'manual', 2, ['1:7', '1:8', '3:7']],
  ] as const) {
    await t.test(`mixed cart submits only ${expectedType} and preserves unrelated selections`, async (scenario) => {
      const guest = expectedType === 'hosted_recharge'
      const page = await mountCheckout(scenario, { cartRoute, guest })
      assert.equal(page.checkout.checkoutLoginTo.value.query.redirect, cartRoute)
      assert.equal(page.checkout.totalItems.value, count)
      assert.deepEqual(page.requests.filter(path => path.includes('/public/products/')), [`/api/v1/public/products/${productId}`])
      const submit = page.checkout.handleSubmit()
      await page.submitted
      page.acceptOrder()
      await submit
      assert.deepEqual(page.submittedItems, [[{ product_id: productId, sku_id: 7, fulfillment_type: expectedType, quantity: count }]])
      assert.deepEqual(page.cart.items.map(cartIdentity), remaining)
      assert.deepEqual(JSON.parse(localStorage.getItem('cart_items')!).map(cartIdentity), remaining)
      assert.equal(page.buyNow.item?.skuId, 7)
    })
  }

  await t.test('an invalid direct cart selection cannot fall back to other cart items', async (scenario) => {
    const page = await mountCheckout(scenario, { cartRoute: '/checkout?direct=1:99' })
    assert.equal(page.router.currentRoute.value.path, '/cart')
    for (const key of ['', null, '1:99', ['1:7', '1:8'], '2:7']) {
      assert.deepEqual(cartCheckoutItems(page.cart.items, key), [])
    }
    assert.deepEqual(page.previewRequests, [])
    assert.equal(page.cart.items.length, 4)
  })

  await t.test('a removed direct SKU cannot be replaced by the only other active SKU', async (scenario) => {
    const page = await mountCheckout(scenario, { cartRoute: '/checkout?direct=1:7', missingSku: true })
    assert.equal(page.checkout.cartItems.value[0]?.skuId, 7)
    assert.equal(page.checkout.cartItems.value[0]?.skuStockStatus, 'out_of_stock')
    assert.deepEqual(page.previewRequests, [])
    assert.equal(page.cart.items.length, 4)
  })

  await t.test('signed-out member checkout never sends guest previews, even with saved form values', async (scenario) => {
    const { checkout, buyNow, requests, previewRequests, orderRequests, channel } = await mountCheckout(scenario, { guest: true })
    buyNow.setItem({ ...buyNow.item!, fulfillmentType: 'hosted_recharge' })
    checkout.guestEmail.value = ''
    checkout.guestPassword.value = ''
    checkout.selectedChannelId.value = null
    checkout.checkoutMode.value = 'member'
    await delay(350)
    assert.deepEqual(requests, [])
    assert.equal(checkout.canSubmit.value, false)
    assert.deepEqual(checkout.checkoutAlert.value, { level: 'warning', message: i18n.global.t('checkout.errors.loginOrGuest') })
    assert.equal(checkout.previewStatusText.value, '')
    assert.deepEqual(checkout.checkoutLoginTo.value, { path: '/auth/login', query: { redirect: '/checkout?mode=buynow' } })
    checkout.handleSelectChannel(channel)
    await checkout.handleSubmit()
    assert.equal(orderRequests.length, 0)

    checkout.checkoutMode.value = 'guest'
    assert.equal(checkout.checkoutAlert.value?.message, i18n.global.t('checkout.errors.missingGuest'))
    checkout.guestEmail.value = 'buyer@example.test'
    checkout.guestPassword.value = 'short'
    for (let attempt = 0; !previewRequests.length && attempt < 100; attempt++) await delay(10)
    assert.equal(checkout.checkoutAlert.value?.message, i18n.global.t('checkout.errors.guestPasswordTooShort'))
    assert.equal(checkout.canSubmit.value, false)
    assert.deepEqual(requests, ['/api/v1/guest/orders/preview'])
    checkout.guestPassword.value = 'test-order-password'
    checkout.checkoutMode.value = 'member'
    checkout.couponCode.value = 'SAMPLE'
    await delay(350)
    assert.equal(requests.length, 1)
    assert.equal(checkout.previewStatusText.value, '')
    checkout.checkoutMode.value = 'guest'
    for (let attempt = 0; previewRequests.length < 2 && attempt < 100; attempt++) await delay(10)
    assert.deepEqual(requests, ['/api/v1/guest/orders/preview', '/api/v1/guest/orders/preview'])
    assert.equal(checkout.canSubmit.value, true)
    assert.equal(checkout.checkoutAlert.value, null)
  })

  await t.test('guest checkout displays promotion prices before filling email and password', async (scenario) => {
    const promoPreview = {
      currency: 'CNY',
      original_amount: '100.00',
      promotion_discount_amount: '20.00',
      discount_amount: '0.00',
      wholesale_discount_amount: '0.00',
      member_discount_amount: '0.00',
      total_amount: '80.00',
      items: [
        {
          product_id: 1,
          sku_id: 7,
          original_unit_price: '100.00',
          unit_price: '80.00',
          quantity: 1,
          original_total_price: '100.00',
          total_price: '80.00',
          promotion_discount_amount: '20.00',
          coupon_discount_amount: '0.00',
        },
      ],
    }
    const { checkout, buyNow, requests, previewRequests, channel } = await mountCheckout(scenario, {
      guest: true,
      fillGuestCredentials: false,
      previewData: promoPreview,
    })
    for (let attempt = 0; !previewRequests.length && attempt < 100; attempt++) await delay(10)
    assert.deepEqual(requests, ['/api/v1/guest/orders/preview'])
    assert.equal(checkout.previewOriginal.value, '100.00')
    assert.equal(checkout.previewPromotion.value, '20.00')
    assert.equal(checkout.previewTotal.value, '80.00')
    assert.equal(checkout.checkoutItemHasPriceDiscount(buyNow.item!), true)
    assert.deepEqual(checkout.checkoutItemPriceParts(buyNow.item!), { integer: '80', decimal: '.00' })
    assert.deepEqual(checkout.checkoutItemOriginalPriceParts(buyNow.item!), { integer: '100', decimal: '.00' })
    assert.equal(checkout.canSubmit.value, false)
    assert.deepEqual(checkout.checkoutAlert.value, { level: 'warning', message: i18n.global.t('checkout.errors.missingGuest') })

    // Filling guest credentials enables submission without firing redundant preview requests.
    checkout.guestEmail.value = 'buyer@example.test'
    checkout.guestPassword.value = 'test-order-password'
    checkout.handleSelectChannel(channel)
    await delay(350)
    assert.equal(previewRequests.length, 1)
    assert.equal(checkout.previewTotal.value, '80.00')
    assert.equal(checkout.canSubmit.value, true)
    assert.equal(checkout.checkoutAlert.value, null)
  })

  await t.test('switching to member checkout clears stale guest errors and ignores a late preview', async (scenario) => {
    const { checkout, requests, channel, failRequestsTo } = await mountCheckout(scenario, {
      guest: true, direct: true, initialPreviewFailure: 'temporary',
    })
    assert.equal(checkout.canRetryDirectPreview.value, true)
    checkout.checkoutMode.value = 'member'
    assert.equal(checkout.checkoutAlert.value?.level, 'warning')
    assert.equal(checkout.canRetryDirectPreview.value, false)
    checkout.checkoutMode.value = 'guest'
    checkout.handleSelectChannel(channel)
    failRequestsTo('/api/v1/guest/orders/preview')
    const pending = checkout.handleSubmit()
    assert.equal(checkout.previewLoading.value, true)
    checkout.checkoutMode.value = 'member'
    assert.equal(checkout.previewLoading.value, false)
    await pending
    await delay(350)
    assert.deepEqual(requests, ['/api/v1/guest/orders/preview', '/api/v1/guest/orders/preview'])
    assert.equal(checkout.checkoutAlert.value?.message, i18n.global.t('checkout.errors.loginOrGuest'))
    assert.equal(checkout.canRetryDirectPreview.value, false)
  })

  for (const failure of ['network', 'temporary'] as const) {
    await t.test(`Direct online checkout recovers after an initial ${failure} preview failure`, async (scenario) => {
      const page = await mountCheckout(scenario, { online: true, initialPreviewFailure: failure, coupon: 'DIRECT-COUPON' })
      assert.equal(page.checkout.canSubmit.value, false)
      assert.equal(page.checkout.canRetryDirectPreview.value, true)
      assert.equal(page.checkout.paymentChannels.value.length, 0)
      const retry = page.checkout.retryDirectPreview()
      assert.equal(page.checkout.retryDirectPreview(), undefined)
      assert.equal(await retry, true)
      assert.equal(page.checkout.canRetryDirectPreview.value, false)
      assert.equal(page.checkout.couponCode.value, 'DIRECT-COUPON')
      assert.equal(page.buyNow.item?.skuId, 7)
      assert.equal(page.reloads(), 0)
      assert.equal(page.orderRequests.length, 0)
      assert.equal(page.previewRequests.length, 2)
      assert.deepEqual(page.previewRequests[1], page.previewRequests[0])

      for (let attempt = 0; page.checkout.paymentChannels.value.length === 0 && attempt < 100; attempt++) await delay(10)
      assert.equal(page.checkout.paymentChannels.value.length, 1)
      assert.equal(page.requests.filter((path) => path === '/api/v1/order/payment-channels').length, 1)
      page.checkout.handleSelectChannel(page.channel)
      assert.equal(page.checkout.canSubmit.value, true)
      const submit = page.checkout.handleSubmit()
      assert.equal(await page.submitted, 'Bearer initial-buyer-test-token')
      page.acceptOrder()
      await submit
      for (let attempt = 0; page.router.currentRoute.value.path !== '/pay' && attempt < 30; attempt++) await delay(10)
      assert.equal(page.router.currentRoute.value.fullPath, '/pay?order_no=ORDER-1')
      assert.equal(page.orderRequests.length, 1)
    })
  }

  for (const { direct, failure } of [
    { direct: false, failure: 'temporary' },
    { direct: true, failure: 'validation' },
  ] as const) {
    await t.test(`${direct ? 'Direct validation failure' : 'ordinary checkout'} does not expose Direct preview retry`, async (scenario) => {
      const page = await mountCheckout(scenario, { direct, online: true, initialPreviewFailure: failure })
      assert.equal(page.checkout.canRetryDirectPreview.value, false)
      assert.equal(page.checkout.retryDirectPreview(), undefined)
      assert.equal(page.previewRequests.length, 1)
      assert.equal(page.orderRequests.length, 0)
    })
  }

  for (const direct of [true, false]) {
    await t.test(`late ${direct ? 'Direct' : 'ordinary'} settlement cannot clear selection or navigate after a sibling tab switches buyers`, async (scenario) => {
      const page = await mountCheckout(scenario, { direct })
      const submit = page.checkout.handleSubmit()
      assert.equal(await page.submitted, 'Bearer initial-buyer-test-token')
      page.replaceBuyer()
      assert.equal(page.reloads(), 1)
      assert.equal(page.checkout.walletBalance.value, '0')
      assert.equal(page.checkout.canSubmit.value, false)
      await page.checkout.handleSubmit()
      page.acceptOrder()
      await submit
      assert.equal(page.orderRequests.length, 1)
      assert.equal(page.buyNow.item?.skuId, 7)
      assert.equal(page.router.currentRoute.value.path, '/checkout')
    })
  }

  for (const [payment, unavailablePath] of [
    ['wallet', '/api/v1/wallet'],
    ['online', '/api/v1/order/payment-channels'],
  ] as const) {
    await t.test(`ordinary ${payment} checkout submits after preview without a second blocking payment check`, async (scenario) => {
      const page = await mountCheckout(scenario, { direct: false, online: payment === 'online' })
      page.failRequestsTo(unavailablePath)
      const first = page.requests.length
      const submit = page.checkout.handleSubmit()
      const authorization = await Promise.race([page.submitted, submit.then(() => undefined)])
      assert.equal(authorization, 'Bearer initial-buyer-test-token')
      assert.deepEqual(page.requests.slice(first), ['/api/v1/orders/preview', '/api/v1/orders/create-and-pay'])
      page.acceptOrder()
      await submit
      for (let attempt = 0; page.router.currentRoute.value.path !== '/pay' && attempt < 30; attempt++) await delay(10)
      assert.equal(page.router.currentRoute.value.fullPath, '/pay?order_no=ORDER-1')
    })

    await t.test(`Direct ${payment} checkout requires a successful payment recheck`, async (scenario) => {
      const page = await mountCheckout(scenario, { online: payment === 'online' })
      page.failRequestsTo(unavailablePath)
      const first = page.requests.length
      await page.checkout.handleSubmit()
      assert.deepEqual(page.requests.slice(first), ['/api/v1/orders/preview', unavailablePath])
      assert.equal(page.orderRequests.length, 0)
      assert.equal(page.buyNow.item?.skuId, 7)
      assert.equal(page.router.currentRoute.value.path, '/checkout')
    })
  }

  await t.test('a successful order still opens payment after the same buyer edits the coupon', async (scenario) => {
    const page = await mountCheckout(scenario)
    const submit = page.checkout.handleSubmit()
    assert.equal(await page.submitted, 'Bearer initial-buyer-test-token')
    page.checkout.couponCode.value = 'UPDATED'
    page.acceptOrder()
    await submit
    for (let attempt = 0; page.router.currentRoute.value.path !== '/pay' && attempt < 30; attempt++) await delay(10)
    assert.equal(page.router.currentRoute.value.fullPath, '/pay?order_no=ORDER-1')
    assert.equal(page.buyNow.item, null)
    assert.equal(page.orderRequests.length, 1)
  })

  await t.test('ordinary guest checkout retains the order lookup in the current tab and opens payment', async (scenario) => {
    const page = await mountCheckout(scenario, { guest: true })
    const submit = page.checkout.handleSubmit()
    assert.equal(await page.submitted, undefined)
    page.acceptOrder()
    await submit
    for (let attempt = 0; page.router.currentRoute.value.path !== '/pay' && attempt < 30; attempt++) await delay(10)
    assert.equal(page.router.currentRoute.value.fullPath, '/pay?guest=1&order_no=ORDER-1')
    assert.deepEqual(JSON.parse(sessionStorage.getItem('guest_order_auth') || 'null'), { email: 'buyer@example.test', order_password: 'test-order-password' })
    assert.equal(page.orderRequests.length, 1)
  })

  await t.test('hosted payment keeps its online channel when wallet funds exceed the order total', async scenario => {
    const { usePayment } = await vite.ssrLoadModule('/src/composables/usePayment.ts')
    Object.assign(globalThis, { localStorage: memoryStorage(), sessionStorage: memoryStorage() })
    Object.assign(browserWindow, { localStorage, sessionStorage, setInterval, clearInterval, location: { origin: 'https://shop.test' } })
    localStorage.setItem('user_token', 'test-member')
    const requested: string[] = []
    scenario.mock.method(globalThis, 'fetch', async (input: string, options: RequestInit) => {
      const path = new URL(input, 'https://shop.test').pathname
      const ok = (data: unknown) => Response.json({ status_code: 0, data })
      if (path === '/api/v1/orders/HOSTED') return ok({
        order_no: 'HOSTED', status: 'pending_payment', total_amount: '118.75', currency: 'CNY',
        children: [{ items: [{ fulfillment_type: 'hosted_recharge' }] }],
        allowed_payment_channel_ids: [11],
      })
      if (path === '/api/v1/payments/latest') return ok(null)
      if (path === '/api/v1/wallet') return ok({ balance: '200.00' })
      if (path === '/api/v1/order/payment-channels') {
        requested.push(JSON.parse(String(options.body)).amount)
        return ok([{ id: 11, provider_type: 'quefa', channel_type: 'alipay' }])
      }
      assert.fail('Unexpected request ' + path)
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'payment', path: '/pay', component: {} }] })
    await router.push('/pay?order_no=HOSTED')
    let payment!: ReturnType<typeof PaymentFactory>
    const app = renderer.createApp({ setup() {
      useAppStore().config = { site_currency: 'CNY', payment_channels: [] }
      payment = usePayment()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let i = 0; !payment.channels.value.length && i < 200; i++) await delay(10)
    assert.equal(payment.refundPolicy.value, 'choose')
    payment.selectedChannelId.value = 11
    assert.equal(payment.refundPolicy.value, 'online')
    const initial = requested.length
    payment.useBalance.value = true
    for (let i = 0; requested.length === initial && i < 200; i++) await delay(10)
    assert.deepEqual(requested.slice(initial), ['118.75'])
    assert.equal(payment.channels.value.length, 1)
    assert.equal(payment.refundPolicy.value, 'split')
    Object.assign(payment.order.value, { wallet_paid_amount: '18.75', online_paid_amount: '100.00' })
    assert.equal(payment.payableAmountDisplay.value, '118.75 CNY')
    // LatestPaymentResp omits the split. A converted payable amount must not
    // change the currency of the two order portions.
    payment.paymentResult.value = { provider_type: 'quefa', payable_amount: '10.50', currency: 'GBP' }
    assert.equal(payment.refundPolicy.value, 'split')
    const { default: Breakdown } = await vite.ssrLoadModule('/src/components/payment/PaymentAmountBreakdown.vue')
    const html = await renderToString(createSSRApp(Breakdown, {
      order: payment.order.value, paymentResult: payment.paymentResult.value,
      customerFeeApplied: false, customerFeeAmountDisplay: '', payableAmountDisplay: payment.payableAmountDisplay.value,
      walletPaidDisplay: payment.paymentWalletPaidDisplay.value, onlinePayDisplay: payment.paymentOnlinePayDisplay.value,
      showCountdown: false, countdownText: '', pollingActive: false, formatMoney: payment.formatMoney,
      formatDiscountMoney: payment.formatDiscountMoney, hasDiscountAmount: payment.hasDiscountAmount,
    }).use(i18n))
    for (const amount of ['18.75 CNY', '100.00 CNY', '10.50 GBP']) assert.ok(html.includes(amount))
    payment.paymentResult.value = { provider_type: 'quefa', wallet_paid_amount: '0.00', online_pay_amount: '118.75' }
    assert.equal(payment.refundPolicy.value, 'online')
    assert.equal(payment.paymentWalletPaidDisplay.value, '0.00 CNY')
    assert.equal(payment.paymentOnlinePayDisplay.value, '118.75 CNY')
  })

  for (const buyer of ['member', 'guest', 'team'] as const) {
    const guest = buyer === 'guest'
    await t.test(`pending collection blocks another payment for a ${buyer}`, async scenario => {
      const { usePayment } = await vite.ssrLoadModule('/src/composables/usePayment.ts')
      const { saveGuestOrderAuth } = await vite.ssrLoadModule('/src/utils/guestOrderAuth.ts')
      Object.assign(globalThis, { localStorage: memoryStorage(), sessionStorage: memoryStorage() })
      Object.assign(browserWindow, { localStorage, sessionStorage, setInterval, clearInterval, location: { origin: 'https://shop.test' } })
      if (guest) saveGuestOrderAuth({ email: 'review@example.test', order_password: 'test-order-password' })
      else localStorage.setItem('user_token', 'test-collector')
      const base = guest ? '/api/v1/guest' : '/api/v1'
      const paths: string[] = []
      scenario.mock.method(globalThis, 'fetch', async (input: string) => {
        const path = new URL(input, 'https://shop.test').pathname
        paths.push(path)
        const ok = (data: unknown) => Response.json({ status_code: 0, data })
        if (path === base + '/orders/REVIEW') {
          return ok({
            order_no: 'REVIEW', status: 'pending_payment', total_amount: '12.00', currency: 'CNY',
            payment_review_pending: buyer === 'member',
            group_buy: buyer === 'team' ? { verifying: true, wallet: '2.00', online: '10.00', use_balance: true, channel_id: 12 } : undefined,
          })
        }
        if (path === base + '/payments/latest') return ok({ order_no: 'REVIEW', payment_review_pending: true })
        return ok([])
      })
      const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'payment', path: '/pay', component: {} }] })
      await router.push('/pay?order_no=REVIEW' + (guest ? '&guest=1' : ''))
      let payment!: ReturnType<typeof PaymentFactory>
      const app = renderer.createApp({ setup() {
        useAppStore().config = { site_currency: 'CNY', payment_channels: [] }
        payment = usePayment()
        return () => h('div')
      } })
      app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
      scenario.after(() => app.unmount())
      for (let i = 0; payment.loading.value && i < 100; i++) await delay(10)
      assert.equal(payment.reviewPending.value, true)
      assert.equal(payment.paymentSucceeded.value, false)
      assert.equal(payment.canSubmitPayment.value, false)
      assert.equal(payment.paymentResult.value, null)
      assert.equal(payment.cachedPayment.value, null)
      assert.equal(paths.includes(base + '/payments/latest'), guest)
      payment.selectedChannelId.value = 12
      await payment.handlePayment()
      assert.ok(!paths.includes(base + '/payments'))
    })
  }

  const mountOrderDetail = async (scenario: TestContext, direct: boolean, paymentSuccessOrder?: string, overrides = {}) => {
    Object.assign(globalThis, { localStorage: memoryStorage(), sessionStorage: memoryStorage() })
    localStorage.setItem('user_token', 'initial-buyer-test-token')
    browserDocument.visibilityState = 'visible'
    browserNavigator.onLine = true
    const response = (data: unknown) => Response.json({ status_code: 0, data })
    const order = {
      order_no: 'ORDER-1', status: 'pending_payment',
      children: [{ items: [{ fulfillment_type: direct ? 'gpt_direct' : 'manual' }] }],
      ...overrides,
    }
    const originalPath = '/api/v1/orders/ORDER-1'
    const requests: string[] = []
    const refreshed = Promise.withResolvers<Response>()
    let canceled = false
    scenario.mock.method(globalThis, 'fetch', async (input: string, opts: RequestInit) => {
      const path = new URL(input, 'http://shop.test').pathname
      assert.equal(new Headers(opts.headers).get('Authorization'), 'Bearer initial-buyer-test-token')
      requests.push(path)
      if (path === `${originalPath}/cancel`) {
        canceled = true
        return response(null)
      }
      if (path === originalPath) {
        if (canceled) return response({ ...order, status: 'canceled' })
        return requests.length === 1 ? response(order) : refreshed.promise
      }
      if (path === `${originalPath}/direct-status`) return response({ stage: 'waiting_session', updated_at: '2026-11-18T08:00:00Z' })
      if (path === `${originalPath}/hosted-recharge/status`) return response({ stage: 'waiting_submit', updated_at: '2026-11-18T08:00:00Z' })
      if (path === '/api/v1/orders/ORDER-2') return response({ ...order, order_no: 'ORDER-2', status: 'canceled' })
      assert.fail(`Unexpected order detail request: ${path}`)
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'orderDetail', path: '/orders/:order_no', component: {} }] })
    await router.push({ path: '/orders/ORDER-1', state: { paymentSuccessOrder } })
    let detail!: ReturnType<typeof OrderDetailFactory>
    const app = renderer.createApp({ setup() {
      detail = useOrderDetail()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let attempt = 0; !detail.order.value && attempt < 100; attempt++) await delay(10)
    assert.equal(detail.order.value?.status, 'pending_payment')
    assert.equal(detail.directOrderNo.value, '')
    assert.deepEqual(requests, [originalPath])
    const setVisibility = (value: string) => {
      browserDocument.visibilityState = value
      browserDocument.dispatchEvent(new Event('visibilitychange'))
    }
    const setOnline = (value: boolean) => {
      browserNavigator.onLine = value
      browserWindow.dispatchEvent(new Event(value ? 'online' : 'offline'))
    }
    return { detail, requests, router, originalPath, setVisibility, setOnline, receivePayment: () => refreshed.resolve(response({ ...order, status: 'paid' })) }
  }

  await t.test('system refund remarks show the destination and omit internal identifiers', async scenario => {
    const { detail } = await mountOrderDetail(scenario, false)
    const remark = 'Quefa refund confirmed (example-ref)'
    assert.equal(detail.refundReasonText(remark), i18n.global.t('selfRefund.original'))
    assert.equal(detail.refundReasonText(remark + ' (wallet portion)'), i18n.global.t('selfRefund.wallet'))
    assert.equal(detail.refundReasonText('Manual refund'), 'Manual refund')
    const { default: WalletList } = await vite.ssrLoadModule('/src/components/wallet/WalletTransactionList.vue')
    const html = await renderToString(createSSRApp(WalletList, {
      loading: false, currentPage: 1, totalPages: 1,
      transactions: [{
        id: 1, created_at: '2026-01-01', type: 'order_refund', direction: 'in',
        amount: '18.75', currency: 'CNY', balance_after: '50.00', remark,
      }],
    }).use(i18n))
    assert.ok(html.includes(i18n.global.t('selfRefund.wallet')))
    assert.doesNotMatch(html, /quefa|example-ref/i)
  })

  await t.test('route rebate feeds discard late responses, reset pagination and skip unconfigured pages', async (scenario) => {
    const { useRebateBar } = await vite.ssrLoadModule('/src/composables/useRebateBar.ts')
    const { affiliateAPI } = await vite.ssrLoadModule('/src/api/index.ts')
    const calls: unknown[][] = []
    const pending = Promise.withResolvers<unknown>()
    const response = (style: string) => ({ data: { data: {
      settings: { enabled: true, style, show_more: true },
      items: [{ alias: 'K7ZT', currency: 'CNY', amount: '1.28' }], total: 22,
    } } })
    scenario.mock.method(affiliateAPI, 'rebateBar', async (page, size, name) => {
      calls.push([page, size, name])
      return page === 2 ? pending.promise : response(name === 'products' ? 'list' : 'strip')
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [
      { name: 'products', path: '/products', component: {} },
      { name: 'order-detail', path: '/orders/:order_no', component: {} },
      { name: 'cart', path: '/cart', component: {} },
    ] })
    await router.push('/products')
    let feed!: ReturnType<typeof import('../src/composables/useRebateBar.ts').useRebateBar>
    const app = renderer.createApp({ setup() {
      useAppStore().config = { rebate_bar_routes: ['products', 'order-detail'] }
      feed = useRebateBar({ shell: true })
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    await delay(0)
    assert.equal(feed.value?.settings.style, 'list')
    feed.value!.toggle()
    feed.value!.changePage(2)
    await delay(0)
    await router.push('/orders/PRIVATE?source=private')
    await delay(0)
    pending.resolve(response('list'))
    await delay(0)
    assert.equal(feed.value?.settings.style, 'strip')
    assert.equal(feed.value?.expanded, false)
    assert.equal(feed.value?.page, 1)
    await router.push('/cart')
    await delay(0)
    assert.equal(feed.value, null)
    assert.deepEqual(calls, [[1, 12, 'products'], [2, 12, 'products'], [1, 12, 'order-detail']])
  })

  for (const redirectedOrder of ['ORDER-1', 'ORDER-2']) {
    await t.test(`payment success requires a matching paid order after the redirect for ${redirectedOrder}`, async (scenario) => {
      const page = await mountOrderDetail(scenario, true, redirectedOrder)
      assert.equal(page.detail.paymentSucceeded.value, false)
      if (redirectedOrder === 'ORDER-1') assert.equal(page.router.options.history.state.paymentSuccessOrder, null)
      browserWindow.dispatchEvent(new Event('pageshow'))
      page.receivePayment()
      for (let attempt = 0; !page.detail.directStatus.value && attempt < 100; attempt++) await delay(10)
      assert.equal(page.detail.order.value?.status, 'paid')
      assert.equal(page.detail.paymentSucceeded.value, redirectedOrder === 'ORDER-1')
    })
  }

  await t.test('an open pending Direct order starts progress only after an authoritative paid refresh', async (scenario) => {
    const page = await mountOrderDetail(scenario, true)
    page.setVisibility('hidden')
    page.setOnline(false)
    page.setOnline(true)
    assert.deepEqual(page.requests, [page.originalPath])

    page.setVisibility('visible')
    browserWindow.dispatchEvent(new Event('pageshow'))
    assert.deepEqual(page.requests, [page.originalPath, page.originalPath])
    assert.equal(page.detail.directStatus.value, null)
    page.receivePayment()
    for (let attempt = 0; !page.detail.directStatus.value && attempt < 100; attempt++) await delay(10)
    assert.equal(page.detail.order.value?.status, 'paid')
    assert.equal(page.detail.paymentSucceeded.value, false)
    assert.equal(page.detail.directStatus.value?.stage, 'waiting_session')
    assert.deepEqual(page.requests, [page.originalPath, page.originalPath, `${page.originalPath}/direct-status`])
  })

  await t.test('ordinary pending order detail does not use Direct payment refresh', async (scenario) => {
    const page = await mountOrderDetail(scenario, false)
    assert.equal(page.detail.standardPaymentActions.value, true)
    assert.equal(page.detail.paymentWindow.value, null)
    page.setVisibility('hidden')
    page.setOnline(false)
    page.setVisibility('visible')
    page.setOnline(true)
    browserWindow.dispatchEvent(new Event('pageshow'))
    assert.deepEqual(page.requests, [page.originalPath])
    assert.equal(page.detail.order.value?.status, 'pending_payment')
    assert.equal(page.detail.directStatus.value, null)
  })

  await t.test('only dispatched payments hide cancel and check expiry against server time', async scenario => {
    const { useConfirmDialog } = await vite.ssrLoadModule('/src/composables/useConfirmDialog.ts')
    const page = await mountOrderDetail(scenario, false, undefined, {
      payment_awaiting_closure: true,
      payment_deadline: new Date(Date.now() + 60_000).toISOString(),
      expires_at: new Date(Date.now() + 900_000).toISOString(),
      children: [{ items: [{ fulfillment_type: 'hosted_recharge' }] }],
    })
    assert.equal(page.detail.standardPaymentActions.value, false)
    assert.match(page.detail.paymentWindow.value!.countdown, /^(01:00|00:5\d)$/)
    void page.detail.cancelOrder()
    assert.equal(useConfirmDialog().visible.value, false)
    page.setVisibility('hidden')
    useAppStore().serverTimeOffset = 70_000
    page.setOnline(false)
    page.setVisibility('visible')
    assert.equal(page.detail.paymentWindow.value?.expired, true)
    assert.equal(page.detail.paymentWindow.value?.offline, true)
    assert.deepEqual(page.requests, [page.originalPath])
    page.setOnline(true)
    browserWindow.dispatchEvent(new Event('pageshow'))
    assert.deepEqual(page.requests, [page.originalPath, page.originalPath])
    assert.equal(page.detail.order.value.status, 'pending_payment')
    page.receivePayment()
    for (let i = 0; page.detail.paymentWindow.value && i < 100; i++) await delay(10)
    assert.equal(page.detail.order.value.status, 'paid')
    assert.equal(page.detail.paymentWindow.value, null)
    assert.equal(page.detail.standardPaymentActions.value, false)
    assert.ok(!page.requests.some(path => path.endsWith('/cancel')))
  })

  await t.test('expired hosted guest payments refresh without losing guest verification or inventing a cancellation', async scenario => {
    const { useGuestOrderDetail } = await vite.ssrLoadModule('/src/composables/useGuestOrderDetail.ts')
    const { saveGuestOrderAuth, clearGuestOrderAuth } = await vite.ssrLoadModule('/src/utils/guestOrderAuth.ts')
    Object.assign(globalThis, { localStorage: memoryStorage(), sessionStorage: memoryStorage() })
    saveGuestOrderAuth({ email: 'guest@example.test', order_password: 'example-password' })
    scenario.after(clearGuestOrderAuth)
    const paths: string[] = []
    const detailPath = '/api/v1/guest/orders/GUEST-1'
    const order = { order_no: 'GUEST-1', status: 'pending_payment', payment_awaiting_closure: true, expires_at: new Date(Date.now() - 5000).toISOString() }
    scenario.mock.method(globalThis, 'fetch', async (path: string, init: RequestInit) => {
      paths.push(path)
      assert.match(new Headers(init.headers).get('Authorization')!, /^Guest /)
      if (paths.length === 2) return Response.json({ status_code: 503, msg: 'temporary' })
      return Response.json({ status_code: 0, data: paths.length === 1 ? order : { ...order, status: 'canceled' } })
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/guest/orders/:order_no', component: {} }] })
    await router.push('/guest/orders/GUEST-1')
    let detail!: ReturnType<typeof import('../src/composables/useGuestOrderDetail.ts').useGuestOrderDetail>
    const app = renderer.createApp({ setup() {
      detail = useGuestOrderDetail()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let i = 0; paths.length < 2 && i < 100; i++) await delay(10)
    assert.deepEqual(paths, [detailPath, detailPath])
    assert.equal(detail.viewState.value, 'detail')
    assert.equal(detail.order.value.status, 'pending_payment')
    assert.equal(detail.paymentWindow.value?.expired, true)
    useAppStore().serverTimeOffset = 20_000
    browserWindow.dispatchEvent(new Event('pageshow'))
    for (let i = 0; detail.paymentWindow.value && i < 100; i++) await delay(10)
    assert.equal(detail.order.value.status, 'canceled')
    assert.equal(detail.paymentWindow.value, null)
    assert.equal(detail.standardPaymentActions.value, false)
    assert.deepEqual(paths, [detailPath, detailPath, detailPath])
  })

  await t.test('canceling a Direct order supersedes a pending payment refresh', async (scenario) => {
    const page = await mountOrderDetail(scenario, true)
    const { useConfirmDialog } = await vite.ssrLoadModule('/src/composables/useConfirmDialog.ts')
    browserWindow.dispatchEvent(new Event('pageshow'))
    assert.deepEqual(page.requests, [page.originalPath, page.originalPath])
    const canceled = page.detail.cancelOrder()
    useConfirmDialog().handleConfirm()
    try {
      for (let attempt = 0; page.detail.order.value?.status !== 'canceled' && attempt < 100; attempt++) await delay(10)
      assert.equal(page.detail.order.value?.status, 'canceled')
    } finally {
      page.receivePayment()
      await canceled
    }
    await delay(10)
    assert.equal(page.detail.order.value?.status, 'canceled')
    assert.deepEqual(page.requests, [page.originalPath, page.originalPath, `${page.originalPath}/cancel`, page.originalPath])
  })

  await t.test('a pending Direct payment refresh cannot update a different open order', async (scenario) => {
    const page = await mountOrderDetail(scenario, true)
    browserWindow.dispatchEvent(new Event('pageshow'))
    assert.deepEqual(page.requests, [page.originalPath, page.originalPath])
    await page.router.push('/orders/ORDER-2')
    for (let attempt = 0; page.detail.order.value?.order_no !== 'ORDER-2' && attempt < 100; attempt++) await delay(10)
    page.receivePayment()
    await delay(10)
    assert.equal(page.detail.order.value?.order_no, 'ORDER-2')
    assert.equal(page.detail.order.value?.status, 'canceled')
    assert.equal(page.detail.directStatus.value, null)
    assert.deepEqual(page.requests, [page.originalPath, page.originalPath, '/api/v1/orders/ORDER-2'])
  })

  await t.test('admin can open a customer order delivery page directly without user login and operate direct/hosted recharge', async (scenario) => {
    Object.assign(globalThis, { localStorage: memoryStorage(), sessionStorage: memoryStorage() })
    localStorage.setItem('admin_token', 'admin-assist-test-token')
    browserDocument.visibilityState = 'visible'
    browserNavigator.onLine = true
    const response = (data: unknown) => Response.json({ status_code: 0, data })
    const order = {
      order_no: 'DJ-ASSIST-1', status: 'paid',
      children: [{ items: [{ fulfillment_type: 'gpt_direct' }] }],
    }
    const calls: Array<{ path: string; auth: string | null }> = []
    scenario.mock.method(globalThis, 'fetch', async (input: string, opts: RequestInit) => {
      const path = new URL(input, 'http://shop.test').pathname
      const auth = new Headers(opts.headers).get('Authorization')
      calls.push({ path, auth })
      if (path === '/api/v1/admin/order-delivery/DJ-ASSIST-1') return response(order)
      if (path === '/api/v1/admin/order-delivery/DJ-ASSIST-1/direct-status') {
        return response({ stage: 'waiting_session', updated_at: '2026-12-02T02:00:00Z' })
      }
      assert.fail(`Unexpected admin assist request: ${path}`)
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'order-detail', path: '/orders/:order_no', component: {} }] })
    await router.push('/orders/DJ-ASSIST-1?admin_assist=1')
    let detail!: ReturnType<typeof OrderDetailFactory>
    const app = renderer.createApp({ setup() {
      detail = useOrderDetail()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let attempt = 0; !detail.directStatus.value && attempt < 100; attempt++) await delay(10)
    assert.equal(detail.adminAssist.value, true)
    assert.equal(detail.order.value?.order_no, 'DJ-ASSIST-1')
    assert.equal(detail.directStatus.value?.stage, 'waiting_session')
    assert.deepEqual(calls, [
      { path: '/api/v1/admin/order-delivery/DJ-ASSIST-1', auth: 'Bearer admin-assist-test-token' },
      { path: '/api/v1/admin/order-delivery/DJ-ASSIST-1/direct-status', auth: 'Bearer admin-assist-test-token' },
    ])
  })

  await t.test('logged-in admin also signed in as another storefront user falls back to admin delivery endpoint on 404 without clearing user token', async (scenario) => {
    Object.assign(globalThis, { localStorage: memoryStorage(), sessionStorage: memoryStorage() })
    localStorage.setItem('user_token', 'other-buyer-token')
    localStorage.setItem('admin_token', 'admin-fallback-token')
    browserDocument.visibilityState = 'visible'
    browserNavigator.onLine = true
    const response = (data: unknown) => Response.json({ status_code: 0, data })
    const order = {
      order_no: 'DJ-OTHER-9', status: 'completed',
      children: [{ items: [{ fulfillment_type: 'hosted_recharge' }] }],
    }
    const calls: Array<{ path: string; auth: string | null }> = []
    scenario.mock.method(globalThis, 'fetch', async (input: string, opts: RequestInit) => {
      const path = new URL(input, 'http://shop.test').pathname
      const auth = new Headers(opts.headers).get('Authorization')
      calls.push({ path, auth })
      if (path === '/api/v1/orders/DJ-OTHER-9') return Response.json({ status_code: 404, msg: 'not found' })
      if (path === '/api/v1/admin/order-delivery/DJ-OTHER-9') return response(order)
      if (path === '/api/v1/admin/order-delivery/DJ-OTHER-9/hosted-recharge/status') {
        return response({ stage: 'waiting_submit', can_submit_redemption: true, updated_at: '2026-12-02T02:00:00Z' })
      }
      assert.fail(`Unexpected fallback request: ${path}`)
    })
    const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'order-detail', path: '/orders/:order_no', component: {} }] })
    await router.push('/orders/DJ-OTHER-9')
    let detail!: ReturnType<typeof OrderDetailFactory>
    const app = renderer.createApp({ setup() {
      detail = useOrderDetail()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let attempt = 0; !detail.hostedRechargeStatus.value && attempt < 100; attempt++) await delay(10)
    assert.equal(detail.adminAssist.value, true)
    assert.equal(detail.order.value?.order_no, 'DJ-OTHER-9')
    assert.equal(detail.hostedRechargeStatus.value?.stage, 'waiting_submit')
    assert.equal(localStorage.getItem('user_token'), 'other-buyer-token')
    assert.deepEqual(calls, [
      { path: '/api/v1/orders/DJ-OTHER-9', auth: 'Bearer other-buyer-token' },
      { path: '/api/v1/admin/order-delivery/DJ-OTHER-9', auth: 'Bearer admin-fallback-token' },
      { path: '/api/v1/admin/order-delivery/DJ-OTHER-9/hosted-recharge/status', auth: 'Bearer admin-fallback-token' },
    ])
  })

  await t.test('the landing domain is sent only on member and guest order creation', async scenario => {
    const { userOrderAPI, guestOrderAPI, paymentAPI } = await vite.ssrLoadModule('/src/api/order.ts')
    const { captureOrderSource } = await vite.ssrLoadModule('/src/utils/orderSource.ts')
    Object.assign(browserWindow, { location: new URL('https://shop.example.com/'), sessionStorage: memoryStorage() })
    Object.assign(browserDocument, { referrer: 'https://chatgpt.com/private?token=secret' })
    const calls: Array<[string, unknown]> = []
    scenario.mock.method(globalThis, 'fetch', async (url: string, opts: RequestInit) => {
      calls.push([url, JSON.parse(String(opts.body))])
      return Response.json({ status_code: 0, data: {} })
    })
    const payload = Object.freeze({ items: [] })
    await userOrderAPI.create(payload)
    captureOrderSource()
    await userOrderAPI.create(payload)
    await userOrderAPI.createAndPay(payload, 'test')
    await guestOrderAPI.create(payload)
    await guestOrderAPI.createAndPay(payload)
    await guestOrderAPI.preview(payload)
    await userOrderAPI.preview(payload)
    await paymentAPI.create(payload)
    const sourced = { ...payload, source_domain: 'chatgpt.com' }
    assert.deepEqual(calls, [
      ['/api/v1/orders', payload], ['/api/v1/orders', sourced], ['/api/v1/orders/create-and-pay', sourced],
      ['/api/v1/guest/orders', sourced], ['/api/v1/guest/orders/create-and-pay', sourced],
      ['/api/v1/guest/orders/preview', payload], ['/api/v1/orders/preview', payload], ['/api/v1/payments', payload],
    ])
  })

  await t.test('member view loads the real order and group eligibility without admin fallback, exposure metrics or shopper writes', async scenario => {
    const { initMemberView, endMemberView, currentUserToken } = await vite.ssrLoadModule('/src/utils/memberView.ts')
    const { hasAdminAssistToken } = await vite.ssrLoadModule('/src/api/order.ts')
    const { groupBuyAPI } = await vite.ssrLoadModule('/src/api/groupBuy.ts')
    Object.assign(globalThis, { localStorage: memoryStorage(), sessionStorage: memoryStorage() })
    Object.assign(browserWindow, { location: new URL('https://shop.test/me/member-view/17'), history: { state: {} } })
    localStorage.setItem('user_token', 'ordinary-shopper')
    localStorage.setItem('admin_token', 'staff')
    const requests: string[] = []
    const response = (data: unknown) => Response.json({ status_code: 0, data })
    scenario.mock.method(globalThis, 'fetch', async (input: string, opts: RequestInit) => {
      const url = new URL(input, 'https://shop.test')
      const path = url.pathname.slice('/api/v1'.length)
      const auth = new Headers(opts.headers).get('Authorization')
      requests.push([opts.method, path, auth].join(' '))
      if (path === '/admin/users/17/storefront-session') return response({ user_id: 17, token: 'mv1_fixture', expires_in: 300 })
      if (path === '/me') return response({ id: 17 })
      if (path === '/orders/OWN') return response({ order_no: 'OWN', status: 'completed', items: [] })
      if (path === '/group-buys/eligibility' && url.searchParams.get('order_no') === 'OWN') return response({ eligible: true })
      if (path === '/storefront-session') return response(null)
      return Response.json({ status_code: 403 }, { status: 403 })
    })
    await initMemberView('/api/v1')
    assert.equal(currentUserToken(), 'mv1_fixture')
    assert.equal(hasAdminAssistToken(), false)
    const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'order-detail', path: '/orders/:order_no', component: {} }] })
    await router.push('/orders/OWN?admin_assist=1')
    let detail!: ReturnType<typeof OrderDetailFactory>
    const app = renderer.createApp({ setup() {
      detail = useOrderDetail()
      return () => h('div')
    } })
    app.use(createPinia()).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => app.unmount())
    for (let i = 0; !detail.order.value && i < 100; i++) await delay(10)
    assert.equal(detail.adminAssist.value, false)
    assert.equal(detail.order.value?.order_no, 'OWN')
    assert.equal((await groupBuyAPI.eligibility('OWN')).eligible, true)
    for (const token of ['mv1_fixture', 'ordinary-shopper']) {
      await groupBuyAPI.event({ order_no: 'OWN', campaign_id: 1, action: 'exposed' }, token)
    }
    await router.push('/orders/OTHER')
    for (let i = 0; (detail.loading.value || detail.order.value) && i < 100; i++) await delay(10)
    assert.equal(detail.order.value, null)
    assert.equal(detail.adminAssist.value, false)
    endMemberView()
    assert.equal(currentUserToken(), null)
    assert.equal(hasAdminAssistToken(), false)
    assert.equal(localStorage.getItem('user_token'), 'ordinary-shopper')
    assert.equal(localStorage.getItem('admin_token'), 'staff')
    assert.deepEqual(requests, [
      'POST /admin/users/17/storefront-session Bearer staff',
      'GET /me Bearer mv1_fixture',
      'GET /orders/OWN Bearer mv1_fixture',
      'GET /group-buys/eligibility Bearer mv1_fixture',
      'GET /orders/OTHER Bearer mv1_fixture',
      'DELETE /storefront-session Bearer mv1_fixture',
    ])
  })
})
