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

test('checkout invoice details and order invoice downloads', { timeout: 20_000 }, async (t) => {
  const browserGlobals = ['window', 'document', 'navigator', 'localStorage', 'sessionStorage'] as const
  const originalGlobals = browserGlobals.map((name) => Object.getOwnPropertyDescriptor(globalThis, name))
  t.after(() => {
    browserGlobals.forEach((name, index) => {
      const descriptor = originalGlobals[index]
      if (descriptor) Object.defineProperty(globalThis, name, descriptor)
      else Reflect.deleteProperty(globalThis, name)
    })
  })
  const storage = memoryStorage()
  const browserDocument = Object.assign(new EventTarget(), { visibilityState: 'visible' })
  const browserWindow = Object.assign(new EventTarget(), {
    setTimeout, clearTimeout, performance, location: { origin: 'https://shop.test' },
  })
  for (const [name, value] of Object.entries({
    window: browserWindow,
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
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => vite.close())

  const { useCheckout } = await vite.ssrLoadModule('/src/composables/useCheckout.ts')
  const { default: i18n } = await vite.ssrLoadModule('/src/i18n/index.ts')

  const issued = {
    order_no: 'ORDER-1', status: 'completed', invoice_requested: true, invoice_status: 'issued',
    invoice_info: { has_file: true, file_name: '电子发票.pdf' },
  }
  await t.test('the order header offers one download only for issued invoices with a file', async () => {
    const { default: Overview } = await vite.ssrLoadModule('/src/components/OrderDetailOverview.vue')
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

  const mountCheckout = async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [{ name: 'checkout', path: '/checkout', component: {} }],
    })
    await router.push('/checkout')
    let checkout!: ReturnType<typeof CheckoutFactory>
    const pinia = createPinia()
    const app = renderer.createApp({
      setup() {
        checkout = useCheckout()
        return () => h('div')
      },
    })
    app.use(pinia).use(router).use(i18n).use(createHead()).mount({})
    await nextTick()
    return { checkout, app }
  }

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
})

test('all three storefront locale files define invoice sync and download labels', () => {
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const raw = readFileSync(new URL(`../src/i18n/locales/${locale}.json`, import.meta.url), 'utf8')
    const data = JSON.parse(raw)
    assert.ok(data.invoice?.downloadFile, `${locale}: missing invoice.downloadFile`)
    assert.ok(data.invoice?.downloading, `${locale}: missing invoice.downloading`)
    assert.ok(data.invoice?.fileMissing, `${locale}: missing invoice.fileMissing`)
    assert.ok(data.invoice?.downloadFailed, `${locale}: missing invoice.downloadFailed`)
    assert.ok(data.invoice?.fields?.syncAccountEmail, `${locale}: missing invoice.fields.syncAccountEmail`)
    assert.ok(data.invoice?.fields?.syncGuestEmail, `${locale}: missing invoice.fields.syncGuestEmail`)
    assert.ok(data.invoice?.fields?.syncGuestEmailPlaceholder, `${locale}: missing invoice.fields.syncGuestEmailPlaceholder`)
    assert.ok(data.invoice?.fields?.searchingTitles, `${locale}: missing invoice.fields.searchingTitles`)
    assert.ok(data.invoice?.fields?.sourceHistory, `${locale}: missing invoice.fields.sourceHistory`)
    assert.ok(data.invoice?.fields?.sourceExternal, `${locale}: missing invoice.fields.sourceExternal`)
  }
})
