import test from 'node:test'
import assert from 'node:assert/strict'
import { createServer } from 'vite'
import type { memberViewClient as Client } from '../src/api/adminUserView.ts'

test('admin member view is read-only, scoped to one account and independent of the shopper session', async t => {
  const storage = new Map([['user_token', 'shopper'], ['user_profile', 'unchanged']])
  const originals = ['window', 'localStorage', 'fetch'].map(key =>
    [key, Object.getOwnPropertyDescriptor(globalThis, key)] as const)
  t.after(() => {
    for (const [key, descriptor] of originals) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else Reflect.deleteProperty(globalThis, key)
    }
  })
  Object.defineProperty(globalThis, 'localStorage', {
    configurable: true,
    value: {
      getItem: (key: string) => storage.get(key) ?? null,
      removeItem: (key: string) => storage.delete(key),
    },
  })
  Object.defineProperty(globalThis, 'window', {
    configurable: true,
    value: { setTimeout, clearTimeout, performance },
  })
  const server = await createServer({
    configFile: false,
    envFile: false,
    appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => server.close())
  const { memberViewClient } = await server.ssrLoadModule('/src/api/adminUserView.ts') as { memberViewClient: typeof Client }
  assert.equal(memberViewClient('17'), null)
  storage.set('admin_token', 'staff')
  for (const invalid of ['0', '011', '-1', '17?user_id=18', '9007199254740992']) {
    assert.equal(memberViewClient(invalid), null)
  }

  const client = memberViewClient('17')!
  const paths: string[] = []
  let status = 0
  let row: Record<string, unknown> = { id: 17, user_id: 17, admin_note: 'not for display', email: 'member@example.test' }
  let changeSession = false
  globalThis.fetch = async (resource, opts) => {
    const url = new URL(String(resource), 'https://example.test')
    paths.push(url.pathname)
    assert.equal(opts?.method, 'GET')
    assert.equal(opts?.cache, 'no-store')
    assert.equal(opts?.redirect, 'error')
    assert.equal(new Headers(opts?.headers).get('Authorization'), 'Bearer staff')
    assert.ok(!url.href.includes('staff') && !url.href.includes('shopper'))
    if (!url.pathname.includes('/users/17/')) assert.equal(url.searchParams.get('user_id'), '17')
    if (changeSession) storage.set('admin_token', 'replacement')
    return Response.json({ status_code: status, data: [row], pagination: { page: 1, total: 11, total_page: 2 } })
  }

  const profile = await client.profile()
  assert.equal(profile.id, 17)
  assert.ok(!('admin_note' in profile))
  for (const key of ['orders', 'payments', 'wallet', 'logins', 'coupons'] as const) {
    const data = await client.records(key)
    assert.equal(data.section, key)
    assert.equal(data.pages, 2)
  }
  assert.deepEqual(paths.map(p => p.replace('/api/v1/admin/', '')), [
    'users', 'orders', 'payments', 'users/17/wallet/transactions', 'user-login-logs', 'users/17/coupon-usages',
  ])
  row = { id: 18, user_id: 18 }
  await assert.rejects(client.profile(), { status: 404 })
  for (const key of ['orders', 'wallet', 'logins'] as const) {
    await assert.rejects(client.records(key), { status: 403 })
  }
  row = { id: 123, recharge_user_id: 18 }
  await assert.rejects(client.records('payments'), { status: 403 })

  status = 401
  await assert.rejects(client.profile(), { status: 401 })
  assert.equal(storage.get('user_token'), 'shopper')
  assert.equal(storage.get('user_profile'), 'unchanged')
  status = 0
  changeSession = true
  await assert.rejects(client.profile(), { status: 401 })
  const count = paths.length
  await assert.rejects(client.records('wallet'), { status: 401 })
  assert.equal(paths.length, count)
})
