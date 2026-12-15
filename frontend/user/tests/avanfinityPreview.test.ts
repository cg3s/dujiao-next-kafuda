import assert from 'node:assert/strict'
import test from 'node:test'
import { createServer } from 'vite'
import type { simulationSession as Session } from '../src/api/avanfinityPreview.ts'

test('mock storefront preview only sends operator-scoped simulation commands', async t => {
  const globals = ['window','localStorage','fetch'].map(key =>
    [key, Object.getOwnPropertyDescriptor(globalThis, key)] as const)
  t.after(() => {
    for (const [key, original] of globals) {
      if (original) Object.defineProperty(globalThis, key, original)
      else Reflect.deleteProperty(globalThis, key)
    }
  })
  const storage = new Map([['user_token', 'member']])
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { setTimeout, clearTimeout, performance } })
  Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: { getItem: (k: string) => storage.get(k) } })
  const server = await createServer({
    configFile: false, envFile: false, appType: 'custom',
    optimizeDeps: { noDiscovery: true, include: [] },
    server: { middlewareMode: true, hmr: false, watch: null, ws: false },
  })
  t.after(() => server.close())
  const { simulationSession } = await server.ssrLoadModule('/src/api/avanfinityPreview.ts') as { simulationSession: typeof Session }
  const key = 'aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa'
  assert.equal(simulationSession(key), null)
  storage.set('admin_token', 'operator')
  assert.equal(simulationSession('../orders'), null)
  const session = simulationSession(key)!
  let mode = 'mock'
  const paths: string[] = []
  globalThis.fetch = async (resource, opts) => {
    paths.push(String(resource))
    assert.equal(new Headers(opts?.headers).get('Authorization'), 'Bearer operator')
    assert.equal(opts?.cache, 'no-store')
    if (opts?.method === 'POST') {
      assert.deepEqual(JSON.parse(String(opts.body)), { action: 'confirm', version: 2, checkout_key: key })
    }
    return Response.json({ status_code: 0, data: { mode, order_no: 'AVSIM-demo' } })
  }
  await session.request()
  await session.request({ action: 'confirm', version: 2 })
  assert.deepEqual(paths, [
    '/api/v1/admin/avanfinity/simulation/orders/' + key,
    '/api/v1/admin/avanfinity/simulation/advance',
  ])
  mode = 'live'
  await assert.rejects(session.request())
  storage.delete('admin_token')
  await assert.rejects(session.request())
  assert.equal(paths.length, 3)
  assert.equal(storage.get('user_token'), 'member')
})
