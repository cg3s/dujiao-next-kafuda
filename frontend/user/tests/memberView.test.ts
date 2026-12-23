import test from 'node:test'
import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { createServer } from 'vite'
import { createPinia } from 'pinia'
import { createRenderer, h, nextTick } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'

function storage() {
  const values = new Map<string, string>()
  return {
    getItem: (key: string) => values.get(key) ?? null,
    setItem: (key: string, value: string) => values.set(key, value),
    removeItem: (key: string) => values.delete(key),
    clear: () => values.clear(),
    snapshot: () => JSON.stringify([...values].sort()),
  }
}

test('storefront sessions use only the selected member and never mutate ordinary credentials', async t => {
  const location = { origin: 'https://shop.test', pathname: '/me' }
  const local = storage()
  const tab = storage()
  const history = { state: {} }
  for (const [name, value] of Object.entries({
    window: { location, history }, localStorage: local, sessionStorage: tab,
  })) {
    const original = Object.getOwnPropertyDescriptor(globalThis, name)
    Object.defineProperty(globalThis, name, { configurable: true, value })
    t.after(() => {
      if (original) Object.defineProperty(globalThis, name, original)
      else Reflect.deleteProperty(globalThis, name)
    })
  }
  const vite = await createServer({
    root: fileURLToPath(new URL('..', import.meta.url)), envFile: false, appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => vite.close())
  const view = await vite.ssrLoadModule('/src/utils/memberView.ts')
  const { api, userApi } = await vite.ssrLoadModule('/src/api/client.ts')
  const { pointsAPI } = await vite.ssrLoadModule('/src/api/points.ts')
  const { useUserAuthStore } = await vite.ssrLoadModule('/src/stores/userAuth.ts')
  const { useCartStore } = await vite.ssrLoadModule('/src/stores/cart.ts')
  const renderer = createRenderer({
    createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
    insert() {}, remove() {}, patchProp() {}, setText() {}, setElementText() {},
    parentNode: () => null, nextSibling: () => null,
  })
  const app = renderer.createApp({ render: () => h('div') })
  const pinia = createPinia()
  app.use(pinia).use(createRouter({ history: createMemoryHistory(), routes: [] })).mount({})
  t.after(() => app.unmount())

  local.setItem('admin_token', 'test-admin')
  local.setItem('user_token', 'test-shopper')
  local.setItem('user_profile', '{"id":3}')
  local.setItem('cart_items', '[{"productId":8,"quantity":5}]')
  const ordinary = local.snapshot()
  const calls: { url: string; method?: string; auth: string | null }[] = []
  let profileID = 42
  let responseCode = 0
  t.mock.method(globalThis, 'fetch', async (url: string, options: RequestInit) => {
    const auth = new Headers(options.headers).get('authorization')
    calls.push({ url, method: options.method, auth })
    if (url === '/api/v1/admin/users/42/storefront-session') {
      return Response.json({ status_code: 0, data: { user_id: 42, token: 'mv1_test', expires_in: 300 } })
    }
    return Response.json({ status_code: responseCode, data: { id: profileID } })
  })
  const enter = async () => {
    location.pathname = '/me/member-view/42'
    await view.initMemberView('/api/v1')
    location.pathname = '/me'
  }
  await view.initMemberView('/api/v1')
  assert.equal(view.isMemberView(), false)
  assert.equal(view.currentAdminToken(), 'test-admin')
  await userApi.get('/me')
  assert.equal(calls.pop()?.auth, 'Bearer test-shopper')
  await enter()
  assert.deepEqual(calls, [
    { url: '/api/v1/admin/users/42/storefront-session', method: 'POST', auth: 'Bearer test-admin' },
    { url: '/api/v1/me', method: 'GET', auth: 'Bearer mv1_test' },
  ])
  assert.equal(view.currentAdminToken(), null)
  assert.equal(view.currentUserToken(), 'mv1_test')
  assert.match(tab.snapshot(), /mv1_test/)
  assert.doesNotMatch(tab.snapshot(), /test-admin|test-shopper/)
  const deadline = view.memberViewDeadline()
  await view.initMemberView('/api/v1')
  assert.equal(calls.length, 3)
  assert.equal(calls.at(-1)?.url, '/api/v1/me')
  assert.equal(view.memberViewDeadline(), deadline)
  const auth = useUserAuthStore(pinia)
  const cart = useCartStore(pinia)
  assert.equal(auth.user.id, 42)
  assert.equal(auth.token, 'mv1_test')
  auth.syncUserProfile({ id: 42, nickname: 'Preview' })
  auth.syncUserProfile({ id: 3 })
  assert.equal(auth.user.id, 42)
  assert.equal(auth.user.nickname, 'Preview')
  assert.equal(cart.totalItems, 0)
  await cart.loadSyncedCart(async () => [{ product_id: 12, quantity: 2, unit_price: '5', product: { slug: 'demo' } }])
  cart.removeItem(12)
  cart.addItem({ productId: 8, quantity: 1 })
  assert.equal(cart.totalItems, 2)
  assert.equal(cart.items[0].productId, 12)

  await userApi.get('/orders', { authToken: 'test-shopper' })
  await api.get('/lottery/entry', { headers: { authorization: 'Bearer test-admin' } })
  await api.get('/public/config')
  assert.deepEqual(calls.slice(-3).map(c => c.auth), ['Bearer mv1_test', 'Bearer mv1_test', null])
  await pointsAPI.summary(auth.token)
  await pointsAPI.cards(auth.token, 1, 10)
  await pointsAPI.ledger(auth.token, 2, 10)
  assert.deepEqual(calls.slice(-3), [
    '/api/v1/points', '/api/v1/points/redemptions?page=1&page_size=10', '/api/v1/points/ledger?page=2&page_size=10',
  ].map(url => ({ url, method: 'GET', auth: 'Bearer mv1_test' })))
  const count = calls.length
  assert.throws(() => pointsAPI.summary(''))
  assert.throws(() => pointsAPI.summary('test-shopper'))
  assert.throws(() => pointsAPI.cards('test-admin', 1, 10))
  assert.throws(() => pointsAPI.checkin(auth.token))
  assert.throws(() => pointsAPI.redeem(auth.token, 1, { quantity: 1, version: 3, request_id: 'test' }))
  assert.throws(() => pointsAPI.reveal(auth.token, 1))
  await assert.rejects(userApi.put('/me/profile', {}), { status: 403 })
  await assert.rejects(api.post('/auth/login', {}), { status: 403 })
  await assert.rejects(api.get('/admin/users'), { status: 403 })
  await assert.rejects(userApi.get('/orders/1/download', { blob: true }), { status: 403 })
  assert.equal(calls.length, count)
  for (const route of [
    'personal-center', 'personal-center-orders', 'order-detail', 'personal-center-group-buys', 'group-plaza', 'cart',
    'personal-center-coupons', 'personal-center-points', 'points-preview', 'personal-center-security', 'personal-center-gift-cards',
    'personal-center-api', 'personal-center-reseller', 'virtual-cards',
  ]) {
    assert.equal(view.memberViewRouteAllowed(route), true)
  }
  for (const route of ['checkout', 'user-login', 'admin-user-view', 'payment']) {
    assert.equal(view.memberViewRouteAllowed(route), false)
  }
  assert.equal(local.snapshot(), ordinary)
  auth.logout()
  await nextTick()
  assert.deepEqual(calls.at(-1), { url: '/api/v1/storefront-session', method: 'DELETE', auth: 'Bearer mv1_test' })
  assert.equal(auth.user, null)
  assert.equal(auth.token, '')
  assert.equal(cart.totalItems, 0)
  assert.doesNotMatch(tab.snapshot(), /mv1_test/)
  assert.equal(view.currentUserToken(), null)
  assert.throws(() => pointsAPI.ledger('mv1_test', 1, 10))
  assert.equal(local.snapshot(), ordinary)
  await view.initMemberView('/api/v1')
  assert.equal(view.isMemberView(), true)
  await assert.rejects(userApi.get('/me'), { status: 401 })

  await enter()
  responseCode = 403
  await assert.rejects(userApi.get('/wallet'), { status: 403 })
  assert.equal(view.currentUserToken(), 'mv1_test')
  responseCode = 401
  await assert.rejects(userApi.get('/wallet'), { status: 401 })
  assert.equal(view.currentUserToken(), null)
  assert.equal(local.snapshot(), ordinary)
  responseCode = 0
  await enter()
  local.setItem('admin_token', 'other-admin')
  await view.initMemberView('/api/v1')
  assert.equal(view.currentUserToken(), null)
  assert.equal(view.viewedMember.value, null)
  await enter()
  local.removeItem('admin_token')
  assert.equal(view.currentUserToken(), null)
  assert.equal(view.viewedMember.value, null)
  local.setItem('admin_token', 'test-admin')
  profileID = 3
  await enter()
  assert.equal(view.currentUserToken(), null)
  assert.equal(view.viewedMember.value, null)
  profileID = 42
  await enter()
  const clock = t.mock.method(Date, 'now', () => view.memberViewDeadline() + 1000)
  assert.equal(view.currentUserToken(), null)
  clock.mock.restore()
  assert.equal(view.memberViewState.value, 'expired')
  tab.clear()
  history.state = { memberView: true }
  await view.initMemberView('/api/v1')
  assert.equal(view.currentUserToken(), null)
  assert.equal(local.snapshot(), ordinary)
})
