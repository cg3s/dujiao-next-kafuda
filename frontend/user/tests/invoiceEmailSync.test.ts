import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createHead } from '@unhead/vue/server'
import { createPinia } from 'pinia'
import { createServer } from 'vite'
import { createRenderer, h, nextTick } from 'vue'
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

test('checkout invoice email syncs with guest or account email and respects manual override', { timeout: 20_000 }, async (t) => {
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
    assert.ok(data.invoice?.fields?.syncAccountEmail, `${locale}: missing invoice.fields.syncAccountEmail`)
    assert.ok(data.invoice?.fields?.syncGuestEmail, `${locale}: missing invoice.fields.syncGuestEmail`)
    assert.ok(data.invoice?.fields?.syncGuestEmailPlaceholder, `${locale}: missing invoice.fields.syncGuestEmailPlaceholder`)
    assert.ok(data.invoice?.fields?.searchingTitles, `${locale}: missing invoice.fields.searchingTitles`)
    assert.ok(data.invoice?.fields?.sourceHistory, `${locale}: missing invoice.fields.sourceHistory`)
    assert.ok(data.invoice?.fields?.sourceExternal, `${locale}: missing invoice.fields.sourceExternal`)
  }
})
