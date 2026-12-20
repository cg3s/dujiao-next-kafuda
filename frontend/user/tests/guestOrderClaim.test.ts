import assert from 'node:assert/strict'
import test from 'node:test'
import { createServer } from 'vite'
import { registrationRedirect, resolveAuthFailureLoginPath } from '../src/utils/authEndpoints.ts'
import { canClaimGuestOrder, guestOrderClaimMode, validGuestClaimCode, validGuestOrderNo } from '../src/utils/guestOrderClaim.ts'

test('guest claims require a verified account and a code for different checkout emails', () => {
  const account = { email: ' Member@example.test ', email_verified_at: '2026-01-01' }
  for (const status of ['paid', 'fulfilling', 'partially_delivered', 'delivered', 'completed', 'partially_refunded', 'refunded']) {
    assert.ok(canClaimGuestOrder(status, '2026-01-01'))
    assert.equal(canClaimGuestOrder(status, null), false)
  }
  for (const status of [undefined, 'pending_payment', 'expired', 'canceled', 'refund_pending', 'new_status']) {
    assert.equal(canClaimGuestOrder(status, '2026-01-01'), false)
  }
  assert.equal(guestOrderClaimMode(account, 'member@EXAMPLE.test'), 'same')
  assert.equal(guestOrderClaimMode(account, 'other@example.test'), 'code')
  assert.equal(guestOrderClaimMode(null, 'member@example.test'), 'unverified')
  assert.equal(guestOrderClaimMode({ email: account.email }, 'member@example.test'), 'unverified')
  assert.equal(guestOrderClaimMode({ ...account, email: '' }, 'member@example.test'), 'unverified')
  for (const code of ['1234', '012345', '1234567890']) assert.ok(validGuestClaimCode(code))
  for (const code of ['', '123', '1ab23', '12345678901']) assert.equal(validGuestClaimCode(code), false)
})

test('authentication keeps only a safe guest detail path or the original group buy destination', () => {
  const redirect = '/guest/orders/DJ123-456_789'
  assert.deepEqual(registrationRedirect(redirect), { redirect })
  assert.deepEqual(registrationRedirect('/promotions/team'), { redirect: '/promotions/team' })
  assert.equal(resolveAuthFailureLoginPath(redirect, '?email=secret&order_password=secret'),
    '/auth/login?redirect=%2Fguest%2Forders%2FDJ123-456_789')
  for (const path of [redirect + '?order_password=secret', redirect + '#fragment', [redirect], '//bad.test',
    '/guest/orders/..', '/guest/orders/%2F%2Fevil', '/guest/orders/DJ/other', '/guest/orders/', '/promotions/team#invite']) {
    assert.deepEqual(registrationRedirect(path), {})
  }
  for (const value of ['.', '..', 'a/b', 'a b', '/path', 'DJ?x=1', 'X'.repeat(65)]) assert.equal(validGuestOrderNo(value), false)
})

test('guest binding uses the confirmed member token and keeps guest credentials in the request body only', async t => {
  const globals = ['window', 'localStorage', 'fetch'].map(key => [key, Object.getOwnPropertyDescriptor(globalThis, key)] as const)
  t.after(() => {
    for (const [key, descriptor] of globals) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else Reflect.deleteProperty(globalThis, key)
    }
  })
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { setTimeout, clearTimeout, performance } })
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: { getItem: () => 'different-session' } })
  const server = await createServer({
    configFile: false, envFile: false, appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => server.close())
  const { userOrderAPI } = await server.ssrLoadModule('/src/api/order.ts') as typeof import('../src/api/order.ts')
  const request = { email: 'member@example.test', order_password: 'private-lookup-password' }
  const calls: unknown[] = []
  globalThis.fetch = async (url, init) => {
    calls.push([url, JSON.parse(String(init?.body))])
    assert.equal(init?.method, 'POST')
    assert.equal(init?.cache, 'no-store')
    assert.equal(init?.redirect, 'error')
    assert.equal(new Headers(init?.headers).get('Authorization'), 'Bearer confirmed-session')
    return Response.json({ status_code: 0, data: { order_no: 'DJ123' } })
  }
  const result = await userOrderAPI.claimGuest('DJ123', { ...request, ...{ ignored: true } }, 'confirmed-session')
  assert.equal(result.data.data.order_no, 'DJ123')
  const other = { ...request, email: 'different@example.test' }
  await userOrderAPI.sendGuestClaimCode('DJ123', other, 'confirmed-session')
  await userOrderAPI.claimGuest('DJ123', other, 'confirmed-session', '012345')
  assert.deepEqual(calls, [
    ['/api/v1/orders/DJ123/claim-guest', request],
    ['/api/v1/orders/DJ123/claim-guest/code', other],
    ['/api/v1/orders/DJ123/claim-guest', { ...other, code: '012345' }],
  ])
})
