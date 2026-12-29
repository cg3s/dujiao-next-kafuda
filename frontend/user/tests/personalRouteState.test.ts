import assert from 'node:assert/strict'
import test from 'node:test'
import { fileURLToPath } from 'node:url'
import { createHead } from '@unhead/vue/server'
import { createPinia } from 'pinia'
import { createServer } from 'vite'
import { createRenderer, nextTick, ssrContextKey } from 'vue'
import { createMemoryHistory, createRouter, type Router } from 'vue-router'

const renderer = createRenderer({
  createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
  insert() {}, remove() {}, patchProp() {}, setText() {}, setElementText() {},
  parentNode: () => null, nextSibling: () => null,
})

function navigation(router: Router) {
  return new Promise<void>(resolve => {
    const off = router.afterEach(() => { off(); resolve() })
  })
}

test('account and SMS page links restore list state without carrying credentials', { timeout: 120_000 }, async t => {
  const localStorage = { getItem: () => null, setItem() {}, removeItem() {} }
  const window = Object.assign(new EventTarget(), { setTimeout, clearTimeout, setInterval, localStorage, sessionStorage: localStorage })
  const document = Object.assign(new EventTarget(), { body: { style: {} }, documentElement: { classList: { toggle() {} } } })
  for (const [key, value] of Object.entries({ localStorage, window, document })) {
    const original = Object.getOwnPropertyDescriptor(globalThis, key)
    Object.defineProperty(globalThis, key, { configurable: true, value })
    t.after(() => {
      if (original) Object.defineProperty(globalThis, key, original)
      else Reflect.deleteProperty(globalThis, key)
    })
  }
  const vite = await createServer({
    root: fileURLToPath(new URL('..', import.meta.url)), envFile: false, appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => vite.close())
  const { default: i18n } = await vite.ssrLoadModule('/src/i18n/index.ts')
  const { useTicketList } = await vite.ssrLoadModule('/src/composables/useTicketList.ts')
  const { useGuestOrders } = await vite.ssrLoadModule('/src/composables/useGuestOrders.ts')
  const { guestOrderAPI, smsVerifyAPI } = await vite.ssrLoadModule('/src/api/index.ts')
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/me/tickets', component: {} }, { path: '/guest/orders', component: {} }, { path: '/sms', component: {} },
  ] })
  await router.push('/me/tickets?status=closed&business=wallet&page=4&extra=1#here')
  let tickets: ReturnType<typeof useTicketList>
  const member = renderer.createApp({ setup() {
    tickets = useTicketList(undefined, () => false, () => false)
    return () => null
  } }).use(createPinia()).use(router).use(createHead())
  member.mount({})
  assert.deepEqual([tickets.filter.value, tickets.business.value, tickets.page.value], ['closed', 'wallet', 4])
  const changed = navigation(router)
  tickets.page.value = 5
  await changed
  assert.equal(router.currentRoute.value.fullPath, '/me/tickets?status=closed&business=wallet&page=5&extra=1#here')
  await router.push('/me/tickets?status=active&page=5')
  await nextTick()
  assert.deepEqual([tickets.filter.value, tickets.business.value, tickets.page.value], ['active', '', 5])
  await router.push('/me/tickets?status=invalid&business=bogus&page=-1')
  await nextTick()
  assert.deepEqual([tickets.filter.value, tickets.business.value, tickets.page.value], ['all', '', 1])
  member.unmount()

  const pages: number[] = []
  t.mock.method(guestOrderAPI, 'list', async ({ page }: { page: number }) => {
    pages.push(page)
    return { data: { data: [], pagination: { page, total_page: 8 } } }
  })
  await router.push('/guest/orders?page=3')
  let guest: ReturnType<typeof useGuestOrders>
  const visitor = renderer.createApp({ setup() {
    guest = useGuestOrders()
    return () => null
  } }).use(router).use(i18n)
  visitor.mount({})
  assert.deepEqual(pages, [])
  guest.email.value = 'test@example.invalid'
  guest.orderPassword.value = 'fixture'
  await guest.handleSearch()
  assert.deepEqual(pages, [3])
  const paginated = navigation(router)
  guest.changePage(4)
  await paginated
  assert.equal(router.currentRoute.value.fullPath, '/guest/orders?page=4')
  assert.deepEqual(pages, [3, 4])
  guest.orderPassword.value = 'unsent'
  await router.push('/guest/orders?page=2')
  await nextTick()
  assert.deepEqual(pages, [3, 4])
  const cleared = navigation(router)
  guest.clearSaved()
  await cleared
  assert.equal(router.currentRoute.value.fullPath, '/guest/orders')
  visitor.unmount()

  const { default: SmsVerify } = await vite.ssrLoadModule('/src/views/SmsVerify.vue')
  const lookups: string[] = []
  t.mock.method(smsVerifyAPI, 'listServices', async () => ({
    data: { data: { items: [{ service_code: 'one' }, { service_code: 'two' }] } },
  }))
  t.mock.method(smsVerifyAPI, 'listCountries', async (service: string) => {
    lookups.push(service)
    return { data: { data: { items: [{ country_code: '1' }, { country_code: '2' }] } } }
  })
  await router.push('/sms?service=two&country=2&tab=orders')
  let sms: ReturnType<typeof SmsVerify.setup>
  const seller = renderer.createApp({ setup(props, context) {
    sms = SmsVerify.setup(props, context)
    return () => null
  } }).use(createHead()).use(createPinia()).use(i18n).use(router).provide(ssrContextKey!, { modules: new Set() })
  seller.mount({})
  t.after(() => seller.unmount())
  await new Promise(resolve => setTimeout(resolve, 0))
  assert.deepEqual(lookups, ['two'])
  assert.equal(sms.selectedCountry.value.country_code, '2')
  assert.equal(sms.mobileTab.value, 'buy')
  const switched = navigation(router)
  sms.couponInput.value = 'private'
  sms.countryCode.value = '1'
  await switched
  assert.equal(router.currentRoute.value.fullPath, '/sms?service=two&country=1&tab=orders')
  await router.push('/sms?service=unknown&country=unknown')
  await new Promise(resolve => setTimeout(resolve, 0))
  assert.deepEqual(lookups, ['two', 'one'])
  assert.equal(sms.selectedCountry.value.country_code, '1')
})
