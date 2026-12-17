import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { createMemoryHistory, createRouter } from 'vue-router'
import { DEFAULT_SMS_PATH, normalizeSmsPath } from '../../shared/smsRoute.ts'
import { isSmsRoutePath, registerSmsRoute, resolveSmsLink } from '../src/utils/smsRoute.ts'

test('SMS path accepts internal addresses and protects storefront, API and asset routes', () => {
  for (const raw of [undefined, null, '', '   ', '/SMS/']) assert.equal(normalizeSmsPath(raw), '/sms')
  assert.equal(normalizeSmsPath(' /tools/SMS_2/ '), '/tools/SMS_2')
  assert.equal(normalizeSmsPath('/codex-sms'), '/codex-sms')
  assert.equal(normalizeSmsPath('/sms/verify'), '/sms/verify')
  assert.equal(normalizeSmsPath('/api-tools'), '/api-tools')
  for (const raw of [
    '/', '//example.com', 'https://example.com', 'text', '/a//b', '/end//', '/x?y', '/a#b',
    '/a\\b', '/a b', '/x/../y', '/x%2fy', '/:id', '/x/*', '/index.html', '/' + 's'.repeat(255),
    '/API/v1', '/uploads', '/health/test', '/assets', '/admin', '/products/demo', '/auth/google/callback',
  ]) assert.equal(normalizeSmsPath(raw), null, raw)
  const routerSource = readFileSync(new URL('../src/router/index.ts', import.meta.url), 'utf8')
  for (const [, root] of routerSource.matchAll(/path:\s*'\/([\w-]+)/g)) {
    assert.equal(normalizeSmsPath('/' + root), null, 'unprotected route /' + root)
  }
})

test('SMS link mapping preserves deep links and leaves unrelated destinations alone', () => {
  assert.equal(resolveSmsLink('/SMS/?service=abc&aff=test#list', '/tools/code'), '/tools/code?service=abc&aff=test#list')
  for (const path of ['/sms-other', '/sms/other', '/products/sms', 'https://example.com/sms', '/vcards']) {
    assert.equal(resolveSmsLink(path, '/tools/code'), path)
    assert.equal(isSmsRoutePath(path, '/tools/code'), false)
  }
  assert.equal(isSmsRoutePath('/tools/CODE/#selection', '/tools/code'), true)
  assert.equal(isSmsRoutePath('/sms?service=abc', '/tools/code'), true)
})

function storefront(initial: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', name: 'home', component: {} },
      { path: '/future/:id', name: 'future', component: {} },
      { path: '/:pathMatch(.*)*', name: 'not-found', component: {} },
    ],
  })
  const sync = registerSmsRoute(router, {})
  let configured = initial
  router.beforeEach(to => sync(to, normalizeSmsPath(configured) ?? DEFAULT_SMS_PATH))
  return { router, setPath: (path: string) => { configured = path } }
}

test('direct entry and old SMS links reach the same named route on first navigation', async () => {
  for (const entry of ['/tools/code', '/sms', '/SMS/', '/Tools/Code/']) {
    const { router } = storefront('/tools/code')
    await router.push(entry + '?service=abc&aff=A1B2#offers')
    assert.equal(router.currentRoute.value.name, 'sms-verify')
    assert.equal(router.currentRoute.value.fullPath, '/tools/code?service=abc&aff=A1B2#offers')
    assert.equal(router.resolve({ name: 'sms-verify' }).path, '/tools/code')
  }
})

test('path changes replace the old matcher and never take over unrelated pages', async () => {
  const { router, setPath } = storefront('/first')
  await router.push('/')
  setPath('/next')
  await router.push('/first')
  assert.equal(router.currentRoute.value.path, '/next')
  assert.equal(router.resolve('/first').name, 'not-found')
  await router.push('/other')
  assert.equal(router.currentRoute.value.name, 'not-found')
  setPath('/future/123')
  await router.push('/future/123')
  assert.equal(router.currentRoute.value.name, 'future')
  assert.equal(router.resolve({ name: 'sms-verify' }).path, '/sms')
  setPath('')
  await router.push('/sms')
  assert.equal(router.currentRoute.value.name, 'sms-verify')
  assert.equal(router.resolve('/next').name, 'not-found')
})
