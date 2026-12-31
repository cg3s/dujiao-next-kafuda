import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createHead } from '@unhead/vue/server'
import { createPinia } from 'pinia'
import { createServer } from 'vite'
import { createRenderer, createSSRApp, h, nextTick, ref } from 'vue'
import { renderToString } from 'vue/server-renderer'
import { createMemoryHistory, createRouter } from 'vue-router'
import type { useCheckout as CheckoutFactory } from '../src/composables/useCheckout.ts'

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

test('checkout invoice details and order invoice downloads', { timeout: 90_000 }, async (t) => {
  const browserGlobals = ['window', 'document', 'navigator', 'localStorage', 'sessionStorage', 'Path2D'] as const
  const originalGlobals = browserGlobals.map((name) => Object.getOwnPropertyDescriptor(globalThis, name))
  t.after(() => {
    browserGlobals.forEach((name, index) => {
      const descriptor = originalGlobals[index]
      if (descriptor) Object.defineProperty(globalThis, name, descriptor)
      else Reflect.deleteProperty(globalThis, name)
    })
  })
  const storage = memoryStorage()
  const browserDocument = Object.assign(new EventTarget(), {
    visibilityState: 'visible', documentElement: { classList: { add() {}, remove() {}, toggle() {} } },
  })
  const browserWindow = Object.assign(new EventTarget(), {
    matchMedia: () => Object.assign(new EventTarget(), { matches: false }),
    setTimeout, clearTimeout, performance, location: { origin: 'https://shop.test' },
  })
  for (const [name, value] of Object.entries({
    window: browserWindow,
    Path2D: class {},
    document: browserDocument,
    navigator: { onLine: true },
    localStorage: storage,
    sessionStorage: memoryStorage(),
  })) {
    Object.defineProperty(globalThis, name, { configurable: true, writable: true, value })
  }

  const vite = await createServer({
    root: fileURLToPath(new URL('..', import.meta.url)),
    envFile: false,
    appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => vite.close())

  const { useCheckout } = await vite.ssrLoadModule('/src/composables/useCheckout.ts')
  const { default: i18n } = await vite.ssrLoadModule('/src/i18n/index.ts')

  const { useOrderRechargePanel } = await vite.ssrLoadModule('/src/composables/useOrderRechargePanel.ts')
  await t.test('checkout shows the billing instructions without an order link', async () => {
    const { default: BillingEntry } = await vite.ssrLoadModule('/src/components/ChatGPTBillingEntry.vue')
    const html = await renderToString(createSSRApp(BillingEntry, { mode: 'checkout' }).use(i18n))
    assert.match(html, /如何下载官方账单报销凭证/)
    assert.match(html, /设置 → 账单 → 查看全部/)
    assert.doesNotMatch(html, /<details|settings\/billing/)
  })

  const rechargeOrder = (fulfillment_type: string) => ref({
    order_no: 'ORDER-1', status: 'paid', children: [{ items: [{ fulfillment_type }] }],
  })
  await t.test('the shared panel preserves recharge steps, read-only access, renewal status and billing visibility', async () => {
    const { memberViewState } = await vite.ssrLoadModule('/src/utils/memberView.ts')
    for (const direct of [true, false]) {
      const order = rechargeOrder(direct ? 'gpt_direct' : 'hosted_recharge')
      const state = useOrderRechargePanel(order, { adminAssist: ref(false) })
      const status = direct ? state.directStatus : state.hostedRechargeStatus
      const unavailable = direct ? state.directStatusUnavailable : state.hostedRechargeUnavailable
      const render = (stage: string, chatgptBilling = false) => {
        status.value = { stage, updated_at: '2026-01-01T00:00:00Z', renewal_cancelled: false,
          can_submit_redemption: stage === 'waiting_submit' || stage === 'resubmit_required' }
        return renderToString(createSSRApp(state.deliveryPanel.value, {
          ...state.rechargePanel.value, tier: 'Plus', formatDate: String, chatgptBilling,
        }).use(createPinia()).use(i18n))
      }
      const waiting = direct ? 'waiting_session' : 'waiting_submit'
      const form = await render(waiting)
      assert.match(form, /自动直充进度/)
      assert.match(form, /填写并确认账号/)
      assert.match(form, /<textarea/)
      assert.match(form, /type="checkbox"/)
      assert.match(form, /完整 Session JSON/)
      unavailable.value = true
      assert.doesNotMatch(await render(waiting), /<textarea/)
      unavailable.value = false
      memberViewState.value = 'active'
      try {
        assert.doesNotMatch(await render(waiting), /<textarea/)
      } finally {
        memberViewState.value = 'off'
      }
      if (direct) {
        for (const [stage, label] of [['checking', '检查中'], ['submitting', '提交中'], ['processing', '充值处理中']]) {
          const progress = await render(stage)
          assert.ok(progress.includes(label))
          assert.equal(state.rechargePanel.value.status.stage, 'recharging')
          assert.doesNotMatch(progress, /<textarea/)
        }
      } else {
        assert.match(await render('resubmit_required'), /确认并重新提交/)
      }
      assert.doesNotMatch(await render('manual_review'), /<textarea/)
      const success = direct ? 'completed' : 'succeeded'
      const html = await render(success, true)
      assert.match(html, /success-banner/)
      if (direct) assert.match(html, /自动续费未取消/)
      assert.match(html, /如何下载官方账单报销凭证/)
      assert.match(html, /设置 → 账单 → 查看全部/)
      assert.match(html, /查看官方账单/)
      assert.doesNotMatch(html, /找不到账单？/)
      assert.doesNotMatch(html, /发票/)
      assert.match(html, /href="https:\/\/chatgpt\.com\/settings\/billing"[^>]*target="_blank"[^>]*rel="noopener noreferrer"/)
      assert.doesNotMatch(await render(success, false), /settings\/billing/)
      assert.doesNotMatch(await render('refunded', true), /settings\/billing/)
      for (const stateName of ['pending_payment', 'refund_pending', 'refunded']) {
        order.value.status = stateName
        assert.equal(state.rechargePanel.value, null)
      }
    }
  })

  await t.test('the delivery preview renders only sample stages and disables interaction', async () => {
    const { default: Preview } = await vite.ssrLoadModule('/src/components/recharge/DeliveryPreview.vue')
    const render = (mode: string, stage: string, module = 'gpt_standard') => renderToString(createSSRApp(Preview, {
      params: new URLSearchParams({ mode, stage, delivery_ui_preview: module }),
    }).use(i18n))
    for (const mode of ['hosted', 'direct']) {
      const form = await render(mode, 'waiting_submit')
      assert.match(form, /<fieldset[^>]*inert[^>]*disabled/)
      assert.match(form, /完整 Session JSON/)
      assert.doesNotMatch(await render(mode, 'recharging'), /<textarea/)
      assert.match(await render(mode, 'succeeded', '../unknown'), /success-banner/)
    }
  })

  await t.test('panel submissions stay on user/guest APIs while admin preview is read-only', async (scenario) => {
    const { userOrderAPI, guestOrderAPI, adminAssistOrderAPI } = await vite.ssrLoadModule('/src/api/index.ts')
    const guestAuth = ref({ email: 'buyer@example.com', order_password: 'example' })
    const session = '{"example":true}'
    for (const api of [userOrderAPI, guestOrderAPI, adminAssistOrderAPI]) {
      const isAdmin = api === adminAssistOrderAPI
      const access = api === guestOrderAPI ? { guestAuth } : { adminAssist: ref(isAdmin) }
      for (const direct of [true, false]) {
        const method = direct ? 'authorizeDirect' : 'submitHostedRecharge'
        const request = scenario.mock.method(api, method, async () => {})
        const state = useOrderRechargePanel(rechargeOrder(direct ? 'gpt_direct' : 'hosted_recharge'), access)
        const panel = state.rechargePanel.value
        assert.equal(panel.mode, direct ? 'direct' : 'hosted')
        assert.equal(panel.readOnly, isAdmin)
        await panel.submit(session)
        if (isAdmin) {
          assert.equal(request.mock.callCount(), 0)
        } else {
          const payload = direct ? session : { credential_mode: 'session', session, customer_confirmed_email: true }
          assert.deepEqual(request.mock.calls[0].arguments, ['ORDER-1', payload, ...(api === guestOrderAPI ? [guestAuth.value] : [])])
        }
        panel.onRefresh()
        assert.equal(state.directStatusRefresh.value, direct ? 1 : 0)
        assert.equal(state.hostedRechargeRefresh.value, direct ? 0 : 1)
      }
    }
  })

  const { default: Overview } = await vite.ssrLoadModule('/src/components/OrderDetailOverview.vue')
  await t.test('a successful hosted upgrade shows one adjustment in the receipt, separate from payment and refunds', async () => {
    const { parseHostedRechargeStatus } = await vite.ssrLoadModule('/src/utils/hostedRechargeStatus.ts')
    const order = ref({
      order_no: 'ORDER-1', status: 'completed', total_amount: '658.35', currency: 'USD', refunded_amount: '3.00',
      children: [{ items: [{ fulfillment_type: 'hosted_recharge', quantity: 1 }] }],
    })
    const state = useOrderRechargePanel(order, { adminAssist: ref(false) })
    const status = (stage: string, amount: string) => parseHostedRechargeStatus({
      stage, updated_at: '2026-12-24T08:05:00Z', price_adjustment_amount: amount, price_adjustment_currency: 'cny',
    })
    const render = () => renderToString(createSSRApp({
      render: () => h(Overview, {
        order: order.value, downloading: false, invoiceDownloading: false, priceAdjustment: state.priceAdjustment.value,
      }, {
        progress: () => h(state.deliveryPanel.value, {
          ...state.rechargePanel.value, tier: 'Pro', formatDate: String, chatgptBilling: false,
        }),
      }),
    }).use(createPinia()).use(i18n).use(createHead()))

    for (const [stage, amount] of [['manual_review', '91.00'], ['succeeded', '0.00'], ['succeeded', '-1.00']] as const) {
      state.hostedRechargeStatus.value = status(stage, amount)
      assert.equal(state.priceAdjustment.value, null)
    }
    assert.doesNotMatch(await render(), /hosted-price-adjustment|升级退差额/)
    state.hostedRechargeStatus.value = status('succeeded', '91.00')
    const html = await render()
    const header = html.split('</section>')[0]!
    const text = header.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')
    assert.match(header, /data-testid="hosted-price-adjustment"/)
    assert.match(text, /实付金额 658\.35 USD/)
    assert.match(text, /升级退差额.*已同步.*91\.00 CNY/)
    assert.match(text, /已退款金额 3\.00 USD/)
    assert.equal(html.replace(/<[^>]*>/g, ' ').match(/91\.00/g)?.length, 1)
    order.value.status = 'refund_pending'
    assert.equal(state.priceAdjustment.value, null)
    order.value.status = 'completed'
    order.value.children[0]!.items[0]!.fulfillment_type = 'gpt_direct'
    assert.equal(state.priceAdjustment.value, null)
  })

  const issued = {
    order_no: 'ORDER-1', status: 'completed', invoice_requested: true, invoice_status: 'issued',
    invoice_info: { has_file: true, file_name: '电子发票.pdf' },
  }
  await t.test('invoice estimates show the pre-tax business price and tax without internal pricing details', async () => {
    const { useAppStore } = await vite.ssrLoadModule('/src/stores/app.ts')
    for (const path of ['views', 'templates/aurora', 'templates/spotlight']) {
      const { default: Calculator } = await vite.ssrLoadModule('/src/' + path + '/Invoice.vue')
      for (const cap of [0, 5]) {
        const html = await renderToString(createSSRApp({
          setup() {
            useAppStore().config = {
              invoice_config: { enabled: true, premium_rate_percent: 10, premium_max_amount: cap, surcharge_rate_percent: 6 },
            }
            return () => h(Calculator)
          },
        }).use(createPinia()).use(i18n).use(createHead()))
        const text = html.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')
        assert.match(text, /商业用途（未含税）/, path)
        assert.match(text, cap ? /105\.00 CNY \+6\.71 CNY 111\.71 CNY/ : /110\.00 CNY \+7\.03 CNY 117\.03 CNY/, path)
        assert.doesNotMatch(text, /溢价|10%|\b(5|10)\.00 CNY/, path)
      }
    }
  })
  await t.test('reissue quotes and receipts show stored business prices and retain the actual extra payment', async () => {
    const { default: Cost } = await vite.ssrLoadModule('/src/components/checkout/InvoiceCost.vue')
    const { default: Panel } = await vite.ssrLoadModule('/src/components/OrderInvoicePanel.vue')
    const split = { premium_rate_percent: '10.00', premium_amount: '10.00', tax_amount: '7.03' }
    const quote = { ...split, fee_rate_percent: '6.00', fee_amount: '17.03', net_amount: '100.00', currency: 'CNY' }
    const order = { ...issued, currency: 'CNY', total_amount: '117.03', invoice_info: split, invoice_fee_amount: '17.03', invoice_fee_rate_percent: '6' }
    const reissued = { ...order, total_amount: '100.00', invoice_fee_amount: '0', invoice_fee_rate_percent: '0', invoice_reissue_no: 'IR-1',
      invoice_reissue_fee_amount: '17.03', invoice_reissue_fee_rate_percent: '6' }
    for (const [app, reissue] of [[createSSRApp(Cost, { quote }), true], [createSSRApp(Panel, { order }), false], [createSSRApp(Panel, { order: reissued }), true]] as const) {
      const text = (await renderToString(app.use(createPinia()).use(i18n).use(createHead()))).replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ')
      assert.match(text, /商业用途（未含税） 110\.00 CNY/)
      assert.doesNotMatch(text, /溢价|10%|\b10\.00 CNY/)
      assert.match(text, /开票税费 \(6%\) 7\.03 CNY/)
      assert.equal(text.match(/\b17\.03 CNY/g)?.length ?? 0, reissue ? 1 : 0)
    }
  })
  await t.test('the order header offers one download only for issued invoices with a file', async () => {
    const render = (order: object, adminAssist = false, invoiceDownloading = false) =>
      renderToString(createSSRApp(Overview, { order, adminAssist, downloading: false, invoiceDownloading })
        .use(createPinia()).use(i18n).use(createHead()))
    const html = await render(issued)
    assert.equal(html.match(/下载电子发票/g)?.length, 1)
    assert.match(html.split('</section>')[0]!, /下载电子发票/)
    assert.match(await render(issued, false, true), /disabled[^>]*>.*下载中/s)
    for (const invoice_status of ['pending', 'voided']) {
      assert.doesNotMatch(await render({ ...issued, invoice_status }), /下载电子发票/)
    }
    assert.doesNotMatch(await render({ ...issued, invoice_requested: false }), /下载电子发票/)
    const missing = await render({ ...issued, invoice_info: {} })
    assert.match(missing, /发票文件暂未上传/)
    assert.doesNotMatch(missing, /下载电子发票/)
    assert.doesNotMatch(await render(issued, true), /下载电子发票/)
    assert.match(await render({ ...issued, invoice_info: { has_file: true, admin_order_id: 7 } }, true), /下载电子发票/)
  })

  await t.test('downloads through the viewer’s own authorization and rejects error responses', async (scenario) => {
    const { useOrderInvoiceDownload } = await vite.ssrLoadModule('/src/composables/useOrderInvoiceDownload.ts')
    const { toast } = await vite.ssrLoadModule('/src/composables/useToast.ts')
    const errors = scenario.mock.method(toast, 'error', () => {})
    const files: string[] = []
    Object.assign(browserDocument, { createElement: () => ({ download: '', click() { files.push(this.download) } }) })
    const requests: { path: string; auth: string | null }[] = []
    let fail = false
    scenario.mock.method(globalThis, 'fetch', async (url: string, init: RequestInit) => {
      requests.push({ path: String(url), auth: new Headers(init.headers).get('Authorization') })
      return fail ? Response.json({ status_code: 404 }) : new Response('%PDF-test', { headers: { 'Content-Type': 'application/pdf' } })
    })
    storage.setItem('user_token', 'test-user')
    storage.setItem('admin_token', 'test-admin')
    const adminAssist = ref(false)
    const order = ref({ ...issued, invoice_info: { ...issued.invoice_info, admin_order_id: 7 } })
    const guestAuth = ref({ email: 'guest@example.test', order_password: 'test-password' })
    let active = true
    let member!: ReturnType<typeof useOrderInvoiceDownload>
    let guest!: ReturnType<typeof useOrderInvoiceDownload>
    const app = renderer.createApp({ setup() {
      member = useOrderInvoiceDownload(order, { isCurrent: () => active, adminAssist })
      guest = useOrderInvoiceDownload(order, { isCurrent: () => active, guestAuth })
      return () => h('div')
    } })
    app.use(i18n).mount({})
    try {
      await Promise.all([member.handleDownloadInvoice(), member.handleDownloadInvoice()])
      await guest.handleDownloadInvoice()
      adminAssist.value = true
      await member.handleDownloadInvoice()
      assert.deepEqual(files, Array(3).fill('电子发票.pdf'))
      assert.deepEqual(requests[0], { path: '/api/v1/orders/ORDER-1/invoice-file', auth: 'Bearer test-user' })
      assert.equal(requests[1]?.path, '/api/v1/guest/orders/ORDER-1/invoice-file')
      assert.match(requests[1]?.auth ?? '', /^Guest /)
      assert.deepEqual(requests[2], { path: '/api/v1/admin/orders/7/invoice-file', auth: 'Bearer test-admin' })
      fail = true
      await guest.handleDownloadInvoice()
      assert.equal(errors.mock.callCount(), 1)
      assert.equal(guest.invoiceDownloading.value, false)
      fail = false
      const pending = member.handleDownloadInvoice()
      active = false
      await pending
      assert.equal(files.length, 3)
    } finally {
      app.unmount()
      storage.removeItem('user_token')
      storage.removeItem('admin_token')
      Reflect.deleteProperty(browserDocument, 'createElement')
    }
  })

  const channel = { id: 12, provider_type: 'epay', channel_type: 'alipay' }
  const mountCheckout = async (mode?: 'cart' | 'buynow' | 'direct') => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { name: 'checkout', path: '/checkout', component: {} },
        { name: 'payment', path: '/pay', component: {} },
      ],
    })
    await router.push(mode === 'buynow' ? '/checkout?mode=buynow' : mode === 'direct' ? '/checkout?direct=1:7' : '/checkout')
    let checkout!: ReturnType<typeof CheckoutFactory>
    const pinia = createPinia()
    const { useAppStore } = await vite.ssrLoadModule('/src/stores/app.ts')
    const app = renderer.createApp({
      setup() {
        if (mode) useAppStore().config = { invoice_config: { enabled: true }, payment_channels: [channel] }
        checkout = useCheckout()
        return () => h('div')
      },
    })
    app.use(pinia).use(router).use(i18n).use(createHead()).mount({})
    await nextTick()
    return { checkout, app, pinia }
  }

  const item = { productId: 1, skuId: 7, slug: 'demo', title: 'Demo', priceAmount: '100.00', quantity: 1, purchaseType: 'guest' }

  await t.test('invoice checkout isolates credentials, channel quotes and drafts from product purchases', async scenario => {
    const { useInvoiceReissue } = await vite.ssrLoadModule('/src/composables/useInvoiceReissue.ts')
    const { useInvoiceForm } = await vite.ssrLoadModule('/src/composables/useInvoiceForm.ts')
    const { useCartStore } = await vite.ssrLoadModule('/src/stores/cart.ts')
    const { saveGuestOrderAuth, clearGuestOrderAuth } = await vite.ssrLoadModule('/src/utils/guestOrderAuth.ts')
    const requests: Array<{ path: string; auth: string | null; body: Record<string, unknown> }> = []
    scenario.mock.method(globalThis, 'fetch', async (path: string, init: RequestInit) => {
      const body = JSON.parse(String(init.body))
      requests.push({ path, auth: new Headers(init.headers).get('Authorization'), body })
      const status = path.endsWith('/preview') ? 'ready' : path.endsWith('/status') ? 'submitted' : 'pending_payment'
      return Response.json({ status_code: 0, data: {
        order_no: 'DJ-123', request_no: 'IR-1', status, available: true, net_amount: '100.00',
        currency: 'CNY', fee_amount: '6.00', invoice_type: 'normal', fee_rate_percent: '6',
        channels: [{ id: 12, name: 'Example', fee_amount: '0.10', payable_amount: '6.10' }],
      } })
    })
    storage.setItem('user_token', 'invoice-member')
    storage.setItem('user_profile', JSON.stringify({ email: 'member@example.com' }))
    saveGuestOrderAuth({ email: 'guest@example.com', order_password: 'guest-secret' })
    const pinia = createPinia()
    const router = createRouter({ history: createMemoryHistory(), routes: [{ name: 'cart', path: '/cart', component: {} }] })
    await router.push('/cart')
    let member, guest, guestForm
    const app = renderer.createApp({
      setup() {
        member = useInvoiceReissue('DJ-123', false)
        guest = useInvoiceReissue('DJ-123', true)
        guestForm = useInvoiceForm(guest.guestEmail, true)
        return () => h('div')
      },
    })
    app.use(pinia).use(router).use(i18n).use(createHead()).mount({})
    scenario.after(() => {
      app.unmount()
      clearGuestOrderAuth()
      for (const key of ['cart_items', 'user_profile', 'user_token']) storage.removeItem(key)
    })
    assert.equal(guestForm.invoiceEmail.value, 'guest@example.com')
    const products = useCartStore(pinia)
    products.addItem(item)
    const info = { invoice_type: 'normal', title: 'Invoice Co', tax_no: 'ACC123', remark: '', email: 'finance@example.com' }
    guest.cart.add({ orderNo: 'DJ-123', product: 'Demo', guest: true, fee: '6.00', currency: 'CNY', syncEmail: false, info })
    assert.equal(guest.draft.value.info.title, info.title)
    assert.equal(member.draft.value, undefined)
    assert.doesNotMatch(storage.getItem('cart_items') || '', /ACC123|finance@|guest-secret/)
    await member.preview('normal')
    assert.equal(requests[0]?.auth, 'Bearer invoice-member')
    await guest.preview('normal')
    await guest.submit(info, '6.00', 12, '6.10')
    assert.equal(guest.cart.drafts.length, 0)
    assert.equal(guest.quote.value.status, 'pending_payment')
    await guest.refresh('IR-1')
    assert.equal(guest.quote.value.status, 'submitted')
    for (const { path, auth, body } of requests.slice(1)) {
      assert.match(auth || '', /^Guest /)
      assert.ok(path.startsWith('/api/v1/guest/orders/DJ-123/invoice-reissue'))
      assert.doesNotMatch(JSON.stringify({ path, body }), /guest-secret|guest@example.com/)
    }
    assert.deepEqual(requests[2]?.body, {
      invoice_info: info, expected_fee_amount: '6.00', expected_payable_amount: '6.10', channel_id: 12,
    })
    assert.deepEqual(requests[3]?.body, { request_no: 'IR-1' })
    assert.equal(products.items.length, 1)
    guest.cart.add({ orderNo: 'DJ-456', product: 'Demo', guest: true, fee: '6.00', currency: 'CNY', syncEmail: false, info })
    saveGuestOrderAuth({ email: 'guest@example.com', order_password: 'another-secret' })
    guest.cart.checkGuest()
    assert.equal(guest.cart.drafts.length, 0, 'a different guest must not see an earlier draft')
    clearGuestOrderAuth()
    assert.equal(guest.isCurrent(), false)
    await guest.preview('normal')
    storage.setItem('user_token', 'a-different-member')
    await member.preview('normal')
    assert.equal(requests.length, 4, 'an old checkout must not access another session')
  })

  await t.test('personal purchases show only the usage options and price', async () => {
    const { default: ProductQuote } = await vite.ssrLoadModule('/src/components/ProductQuote.vue')
    const html = await renderToString(createSSRApp(ProductQuote, {
      modelValue: false, base: 125, rate: 10, currency: 'CNY',
    }).use(createPinia()).use(i18n).use(createHead()))
    assert.equal(html.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim(), '个人用途 商业用途 个人用途 125.00 CNY')
  })

  await t.test('checkout hides invoice guidance for personal use and keeps the reissue checkbox', async () => {
    const { useAppStore } = await vite.ssrLoadModule('/src/stores/app.ts')
    const { default: InvoiceForm } = await vite.ssrLoadModule('/src/components/checkout/InvoiceForm.vue')
    const { useInvoiceForm } = await vite.ssrLoadModule('/src/composables/useInvoiceForm.ts')
    const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/invoice', component: {} }] })
    const render = (business: boolean, reissue = false) => renderToString(createSSRApp({
      setup() {
        useAppStore().config = {
          invoice_config: { enabled: true, premium_rate_percent: 10, surcharge_rate_percent: 6, special_surcharge_rate_percent: 13 },
        }
        const form = useInvoiceForm(ref(''), true)
        form.invoiceRequested.value = business
        return () => h(InvoiceForm, { form, rate: 6, reissue })
      },
    }).use(createPinia()).use(i18n).use(router).use(createHead()))
    const personal = await render(false)
    assert.equal(personal.replace(/<[^>]*>/g, ' ').replace(/\s+/g, ' ').trim(), '个人用途 商业用途')
    assert.doesNotMatch(personal, /href="\/invoice"/)
    const business = await render(true)
    assert.match(business, /税率 6%/)
    assert.ok(business.includes(i18n.global.t('invoice.viewPolicyAndCalc')))
    assert.match(business, /开票需1-3个工作日，如遇节假日顺延，税费按所选票种计算，电子发票将发送至收票邮箱。/)
    assert.doesNotMatch(business, /溢价|10%/)
    assert.ok(business.includes(i18n.global.t('invoice.fields.taxNo')))
    const reissue = await render(false, true)
    assert.doesNotMatch(reissue, /个人用途|商业用途/)
    assert.ok(reissue.includes(i18n.global.t('invoice.reissue.toggle')))
    assert.ok(reissue.includes(i18n.global.t('invoice.viewPolicyAndCalc')))
    assert.ok(reissue.includes(i18n.global.t('invoice.reissue.hint')))
  })

  await t.test('business buy-now uses the original SKU and sends invoice details once to preview and payment', async scenario => {
    storage.removeItem('user_token')
    storage.removeItem('user_profile')
    const { useBuyNowStore } = await vite.ssrLoadModule('/src/stores/buyNow.ts')
    const requests: Array<{ path: string; body: Record<string, any> }> = []
    scenario.mock.method(globalThis, 'fetch', async (path: string, opts: RequestInit) => {
      const body = JSON.parse(String(opts.body))
      requests.push({ path, body })
      if (requests.length === 1) return Response.json({ status_code: 0, data: {
        invoice_allowed: true, invoice_requested: false, total_amount: '100.00',
      } })
      return Response.json({ status_code: 0, data: path.endsWith('/preview') ? {
        invoice_allowed: true, invoice_requested: true, invoice_premium_rate_percent: '10.00',
        invoice_premium_amount: '10.00', invoice_tax_amount: '7.03', invoice_fee_rate_percent: '6.00',
        invoice_fee_amount: '17.03', total_amount: '117.03',
      } : { order_no: 'ORDER-1' } })
    })
    const { checkout, app, pinia } = await mountCheckout('buynow')
    scenario.after(() => app.unmount())
    const buyNow = useBuyNowStore(pinia)
    buyNow.setItem({ ...item, businessQuote: true })
    assert.equal(checkout.invoiceRequested.value, true)
    assert.equal(checkout.previewTotal.value, null, 'wait for a tax-inclusive quote instead of showing the personal subtotal')
    assert.equal(checkout.canSubmit.value, false)
    checkout.guestEmail.value = 'buyer@example.test'
    checkout.guestPassword.value = 'demo-password'
    checkout.invoiceTitle.value = 'Example'
    checkout.invoiceTaxNo.value = '91110105MA0012345X'
    checkout.handleSelectChannel(channel)
    await nextTick()
    await checkout.handleSubmit()
    assert.deepEqual(requests.map(r => r.path), ['/api/v1/guest/orders/preview'], 'a personal preview cannot confirm a business order')
    assert.equal(checkout.previewTotal.value, null)
    assert.equal(checkout.checkoutAlert.value?.level, 'error')
    await checkout.handleSubmit()
    assert.deepEqual(requests.map(r => r.path), ['/api/v1/guest/orders/preview', '/api/v1/guest/orders/preview', '/api/v1/guest/orders/create-and-pay'])
    for (const { body } of requests) {
      assert.deepEqual(body.items, [{ product_id: 1, sku_id: 7, quantity: 1 }])
      assert.equal(body.invoice_requested, true)
      assert.equal(body.invoice_info.invoice_type, 'normal')
      assert.equal(body.invoice_info.email, 'buyer@example.test')
      assert.equal('invoice_fee_amount' in body, false)
    }
    assert.equal(buyNow.item, null)
    assert.equal(checkout.invoiceRequested.value, false)
  })

  await t.test('cart business preferences survive reload and only apply to matching checkout selections', async scenario => {
    const { useCartStore } = await vite.ssrLoadModule('/src/stores/cart.ts')
    const cart = useCartStore(createPinia())
    const business = { ...item, slug: '', businessQuote: true }
    cart.addItem({ ...business, fulfillmentType: 'gpt_direct' })
    cart.addItem({ ...business, productId: 2, businessQuote: false })
    const direct = await mountCheckout('direct')
    scenario.after(() => { direct.app.unmount(); storage.removeItem('cart_items') })
    const restored = useCartStore(direct.pinia)
    assert.equal(direct.checkout.invoiceRequested.value, true)
    assert.equal(direct.checkout.cartItems.value[0]?.priceAmount, '100.00')
    direct.checkout.invoiceRequested.value = false
    restored.patchItem(1, 7, { priceAmount: '99.00' })
    restored.addItem({ ...business, productId: 3 })
    assert.equal(direct.checkout.invoiceRequested.value, false, 'unrelated cart refresh keeps the explicit personal choice')
    const regular = await mountCheckout('cart')
    scenario.after(() => regular.app.unmount())
    const merged = useCartStore(regular.pinia)
    assert.equal(regular.checkout.invoiceRequested.value, false, 'never automatically add a premium to a mixed order')
    merged.removeItem(2, 7)
    assert.equal(regular.checkout.invoiceRequested.value, true)
    merged.addItem({ ...business, productId: 3, businessQuote: false })
    assert.equal(regular.checkout.invoiceRequested.value, false)
    merged.addItem({ ...business, productId: 3 })
    assert.equal(regular.checkout.invoiceRequested.value, true)
    merged.patchItem(3, 7, { invoiceEnabled: false })
    assert.equal(regular.checkout.invoiceRequested.value, false)
    assert.equal(regular.checkout.invoiceEnabled.value, false)
  })

  await t.test('mixed cart clears the invoice choice and never sends invoice data with preview or payment', async (scenario) => {
    const { useCartStore } = await vite.ssrLoadModule('/src/stores/cart.ts')
    const { refreshCartStockSnapshots } = await vite.ssrLoadModule('/src/utils/cartStock.ts')
    const requests: Array<{ path: string; body: Record<string, unknown> }> = []
    scenario.mock.method(globalThis, 'fetch', async (path: string, opts: RequestInit) => {
      if (path.includes('/public/products/')) {
        return Response.json({ status_code: 0, data: { invoice_enabled: !path.endsWith('/blocked') } })
      }
      requests.push({ path, body: JSON.parse(String(opts.body)) })
      return Response.json({ status_code: 0, data: path.endsWith('/preview')
        ? { invoice_allowed: false, total_amount: '200.00' } : { order_no: 'ORDER-1' } })
    })
    const { checkout, app, pinia } = await mountCheckout('cart')
    scenario.after(() => { app.unmount(); storage.removeItem('cart_items') })
    const cart = useCartStore(pinia)
    assert.equal(checkout.invoiceEnabled.value, false)
    cart.addItem(item)
    assert.equal(checkout.invoiceEnabled.value, true, 'legacy item defaults to enabled')
    checkout.invoiceRequested.value = true
    checkout.invoiceTitle.value = 'Example'
    cart.addItem({ ...item, productId: 2, slug: 'blocked' })
    await refreshCartStockSnapshots(cart)
    assert.equal(checkout.invoiceEnabled.value, false)
    assert.equal(checkout.showInvoiceSplitHint.value, true)
    assert.equal(checkout.invoiceRequested.value, false)
    cart.addItem({ ...item, invoiceEnabled: false })
    assert.equal(checkout.showInvoiceSplitHint.value, false, 'no split suggested when all products are blocked')
    cart.addItem({ ...item, invoiceEnabled: true })
    assert.equal(checkout.showInvoiceSplitHint.value, true, 'merging a SKU updates its invoice eligibility')
    checkout.guestEmail.value = 'buyer@example.test'
    checkout.guestPassword.value = 'demo-password'
    checkout.handleSelectChannel(channel)
    await checkout.handleSubmit()
    assert.deepEqual(requests.map(r => r.path), ['/api/v1/guest/orders/preview', '/api/v1/guest/orders/create-and-pay'])
    for (const { body } of requests) {
      assert.equal('invoice_requested' in body, false)
      assert.equal('invoice_info' in body, false)
    }
  })

  await t.test('buy-now preview overrides stale product flags until the selection changes, with the site switch taking priority', async (scenario) => {
    const { useBuyNowStore } = await vite.ssrLoadModule('/src/stores/buyNow.ts')
    const { useAppStore } = await vite.ssrLoadModule('/src/stores/app.ts')
    const previews: Array<Record<string, unknown>> = []
    scenario.mock.method(globalThis, 'fetch', async (path: string, opts: RequestInit) => {
      assert.equal(path, '/api/v1/guest/orders/preview')
      const body = JSON.parse(String(opts.body))
      previews.push(body)
      const fee = body.invoice_requested ? '5.00' : '0.00'
      return Response.json({ status_code: 0, data: {
        invoice_allowed: body.items[0].product_id === 1, invoice_requested: !!body.invoice_requested,
        invoice_premium_rate_percent: '10.00', invoice_premium_amount: '2.00', invoice_tax_amount: '3.00', invoice_fee_rate_percent: '2.85',
        invoice_fee_amount: fee, total_amount: body.invoice_requested ? '105.00' : '100.00',
      } })
    })
    const { checkout, app, pinia } = await mountCheckout('buynow')
    scenario.after(() => app.unmount())
    const buyNow = useBuyNowStore(pinia)
    const waitForPreview = async (count: number) => {
      for (let n = 0; n < 100 && (previews.length < count || checkout.previewLoading.value); n++) {
        await new Promise(resolve => setTimeout(resolve, 10))
      }
      assert.equal(previews.length, count)
    }
    buyNow.setItem({ ...item, invoiceEnabled: false })
    assert.equal(checkout.invoiceEnabled.value, false)
    await waitForPreview(1)
    assert.equal(checkout.invoiceEnabled.value, true)
    Object.assign(useAppStore(pinia).config.invoice_config, { premium_rate_percent: 5, premium_max_amount: 1.5 })
    checkout.invoiceRequested.value = true
    assert.deepEqual(checkout.checkoutItemPriceParts(item), { integer: '101', decimal: '.50' })
    checkout.invoiceTitle.value = 'Example'
    await waitForPreview(2)
    assert.equal(previews[1]?.invoice_requested, true)
    assert.equal(checkout.previewInvoiceFee.value, '5.00')
    assert.equal(checkout.invoicePremiumRatePercent.value, 10)
    assert.deepEqual(checkout.previewInvoiceCharges.value.map(row => row.amount), ['102.00', '3.00'])
    assert.deepEqual(checkout.checkoutItemPriceParts(item), { integer: '102', decimal: '.00' })
    assert.equal(checkout.previewTotal.value, '105.00')
    useAppStore(pinia).config.invoice_config.enabled = false
    assert.equal(checkout.invoiceEnabled.value, false)
    assert.equal(checkout.invoiceRequested.value, false)
    assert.equal(checkout.previewInvoiceFee.value, '0')
    assert.deepEqual(checkout.previewInvoiceCharges.value, [])
    assert.equal(checkout.previewTotal.value, '100.00')
    useAppStore(pinia).config.invoice_config.enabled = true
    buyNow.setItem({ ...item, productId: 2, invoiceEnabled: true })
    await waitForPreview(3)
    assert.equal(checkout.invoiceEnabled.value, false)
    assert.equal(checkout.showInvoiceSplitHint.value, false)
    buyNow.setItem(item)
    assert.equal(checkout.invoiceEnabled.value, true)
    assert.equal(checkout.invoiceRequested.value, false)
  })

  await t.test('guest mode syncs guestEmail live and supports manual override', async () => {
    storage.removeItem('user_token')
    storage.removeItem('user_profile')
    const { checkout, app } = await mountCheckout()
    try {
      assert.equal(checkout.canSyncInvoiceEmail.value, true)
      assert.equal(checkout.invoiceSyncEmail.value, true)
      assert.equal(checkout.invoiceEmail.value, '')

      checkout.guestEmail.value = 'guest@example.com'
      await nextTick()
      assert.equal(checkout.invoiceEmail.value, 'guest@example.com')

      // Manual override stops syncing when unchecked.
      checkout.invoiceSyncEmail.value = false
      await nextTick()
      checkout.invoiceEmail.value = 'finance@company.com'
      checkout.guestEmail.value = 'guest2@example.com'
      await nextTick()
      assert.equal(checkout.invoiceEmail.value, 'finance@company.com')

      // Re-enabling sync snaps back to current guest email.
      checkout.invoiceSyncEmail.value = true
      await nextTick()
      assert.equal(checkout.invoiceEmail.value, 'guest2@example.com')
    } finally {
      app.unmount()
    }
  })

  await t.test('authenticated member syncs account email by default', async () => {
    storage.setItem('user_token', 'tok-member')
    storage.setItem('user_profile', JSON.stringify({ id: 1, email: 'alice@example.com' }))
    const { checkout, app } = await mountCheckout()
    try {
      assert.equal(checkout.canSyncInvoiceEmail.value, true)
      assert.equal(checkout.invoiceSyncEmail.value, true)
      assert.equal(checkout.invoiceEmail.value, 'alice@example.com')

      checkout.invoiceSyncEmail.value = false
      await nextTick()
      checkout.invoiceEmail.value = 'billing@corp.example'
      await nextTick()
      assert.equal(checkout.invoiceEmail.value, 'billing@corp.example')
    } finally {
      app.unmount()
    }
  })

  await t.test('telegram placeholder account email disables sync for manual entry', async () => {
    storage.setItem('user_token', 'tok-tg')
    storage.setItem('user_profile', JSON.stringify({ id: 2, email: 'telegram_123456@login.local' }))
    const { checkout, app } = await mountCheckout()
    try {
      assert.equal(checkout.canSyncInvoiceEmail.value, false)
      assert.equal(checkout.invoiceSyncEmail.value, false)
      assert.equal(checkout.invoiceEmail.value, '')
    } finally {
      app.unmount()
    }
  })

  await t.test('invoice title autocomplete fetches suggestions with tax_no and auto-fills both fields', async (scenario) => {
    storage.removeItem('user_token')
    storage.removeItem('user_profile')
    storage.setItem('dujiao_recent_invoice_titles', JSON.stringify([
      { title: '本地历史科技公司', tax_no: '91110105MA0000001A' },
    ]))
    scenario.mock.method(globalThis, 'fetch', async (url: string) => {
      if (String(url).includes('/guest/orders/invoice-titles')) {
        return Response.json({
          status_code: 0,
          data: [
            { title: '深圳市腾讯计算机系统有限公司', tax_no: '91440300708461136T', source: 'external' },
          ],
        })
      }
      return Response.json({ status_code: 0, data: {} })
    })
    const { checkout, app } = await mountCheckout()
    try {
      checkout.invoiceTitle.value = '腾讯'
      checkout.handleInvoiceTitleFocus()
      await new Promise((r) => setTimeout(r, 30))
      await nextTick()

      assert.equal(checkout.invoiceTitleDropdownOpen.value, true)
      assert.equal(checkout.invoiceTitleSuggestions.value.length, 1)
      assert.equal(checkout.invoiceTitleSuggestions.value[0]?.tax_no, '91440300708461136T')

      checkout.selectInvoiceTitleSuggestion(checkout.invoiceTitleSuggestions.value[0]!)
      assert.equal(checkout.invoiceTitle.value, '深圳市腾讯计算机系统有限公司')
      assert.equal(checkout.invoiceTaxNo.value, '91440300708461136T')
      assert.equal(checkout.invoiceTitleDropdownOpen.value, false)
    } finally {
      app.unmount()
    }
  })

  await t.test('supports switching between normal and special invoice types with separate rates and requires tax_no for both', async (scenario) => {
    const { useAppStore } = await vite.ssrLoadModule('/src/stores/app.ts')
    const { useCartStore } = await vite.ssrLoadModule('/src/stores/cart.ts')
    storage.setItem('user_token', 'tok_special_test')
    storage.setItem('user_profile', JSON.stringify({ id: 2, email: 'buyer@corp.test' }))
    scenario.mock.method(globalThis, 'fetch', async () => Response.json({ status_code: 0, data: {} }))
    const { checkout, app, pinia } = await mountCheckout('cart')
    try {
      const appStore = useAppStore(pinia)
      const cart = useCartStore(pinia)
      cart.addItem(item)
      appStore.config = {
        ...appStore.config,
        invoice_config: {
          enabled: true,
          premium_rate_percent: 10,
          surcharge_rate_percent: 6,
          special_surcharge_rate_percent: 13,
          min_amount: 0,
        },
      }
      await nextTick()

      checkout.invoiceRequested.value = true
      checkout.invoiceTitle.value = '专票测试企业'
      checkout.invoiceTaxNo.value = ''
      await nextTick()

      assert.equal(checkout.invoiceType.value, 'normal')
      assert.equal(checkout.invoiceNormalRatePercent.value, 6)
      assert.equal(checkout.invoicePremiumRatePercent.value, 10)
      assert.equal(checkout.invoiceSpecialRatePercent.value, 13)
      assert.equal(checkout.invoiceRatePercent.value, 6)
      assert.equal(checkout.canSubmit.value, false)
      assert.equal(checkout.checkoutAlert.value?.message, i18n.global.t('invoice.errors.infoInvalid'))

      // Switching to special updates rate to 13% and continues blocking submission while tax_no is empty.
      checkout.invoiceType.value = 'special'
      await nextTick()
      assert.equal(checkout.invoiceRatePercent.value, 13)
      assert.equal(checkout.canSubmit.value, false)
      assert.equal(checkout.checkoutAlert.value?.message, i18n.global.t('invoice.errors.infoInvalid'))

      // Filling tax_no clears the invoice validation block.
      checkout.invoiceTaxNo.value = '91110105MA0012345X'
      await nextTick()
      assert.notEqual(checkout.checkoutAlert.value?.message, i18n.global.t('invoice.errors.infoInvalid'))
    } finally {
      app.unmount()
      storage.removeItem('cart_items')
    }
  })
})

test('all three storefront locale files define invoice sync and download labels', () => {
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const raw = readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')
    const data = JSON.parse(raw)
    assert.ok(data.invoice?.downloadFile, `${locale}: missing invoice.downloadFile`)
    assert.ok(data.invoice?.splitOrderHint, `${locale}: missing invoice.splitOrderHint`)
    assert.ok(data.invoice?.downloading, `${locale}: missing invoice.downloading`)
    assert.ok(data.invoice?.fileMissing, `${locale}: missing invoice.fileMissing`)
    assert.ok(data.invoice?.downloadFailed, `${locale}: missing invoice.downloadFailed`)
    assert.ok(data.invoice?.fields?.syncAccountEmail, `${locale}: missing invoice.fields.syncAccountEmail`)
    assert.ok(data.invoice?.fields?.syncGuestEmail, `${locale}: missing invoice.fields.syncGuestEmail`)
    assert.ok(data.invoice?.fields?.syncGuestEmailPlaceholder, `${locale}: missing invoice.fields.syncGuestEmailPlaceholder`)
    assert.ok(data.invoice?.fields?.searchingTitles, `${locale}: missing invoice.fields.searchingTitles`)
    assert.ok(data.invoice?.fields?.sourceHistory, `${locale}: missing invoice.fields.sourceHistory`)
    assert.ok(data.invoice?.fields?.sourceExternal, `${locale}: missing invoice.fields.sourceExternal`)
    assert.ok(data.invoice?.fields?.type, `${locale}: missing invoice.fields.type`)
    assert.ok(data.invoice?.fields?.taxNoRequiredPlaceholder, `${locale}: missing invoice.fields.taxNoRequiredPlaceholder`)
    assert.ok(data.invoice?.types?.normal, `${locale}: missing invoice.types.normal`)
    assert.ok(data.invoice?.types?.special, `${locale}: missing invoice.types.special`)
    assert.ok(data.invoice?.errors?.taxNoRequiredForSpecial, `${locale}: missing invoice.errors.taxNoRequiredForSpecial`)
    assert.ok(data.invoice?.calculator?.typeLabel, `${locale}: missing invoice.calculator.typeLabel`)
  }
})
