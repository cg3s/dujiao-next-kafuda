import assert from 'node:assert/strict'
import test from 'node:test'
import { setTimeout as delay } from 'node:timers/promises'
import { createRenderer, nextTick, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { queryChoice, queryFlag, queryNumber, queryPage, usePageQuery, usePageState } from '../src/composables/usePageQuery.ts'
import { installPageProgress, pageOffset } from '../src/router/pageProgress.ts'

test('view state restores before loading, merges independent updates and respects browser history', async t => {
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { name: 'list', path: '/list/:category', component: {} },
    { path: '/other', component: {} },
  ] })
  await router.push('/list/a?page=3&mode=compact&open=1&aff=keep#items')
  const renderer = createRenderer({
    createElement: () => ({}), createText: () => ({}), createComment: () => ({}),
    insert() {}, remove() {}, patchProp() {}, setText() {}, setElementText() {},
    parentNode: () => null, nextSibling: () => null,
  })
  const page = ref(1)
  const mode = ref('grid')
  const open = ref(false)
  const amount = ref(20)
  let loads = 0
  let patch!: ReturnType<typeof usePageQuery>
  const app = renderer.createApp({ setup() {
    patch = usePageQuery()
    usePageState({
      page: queryPage(page), mode: queryChoice(mode, ['grid', 'compact']),
      open: queryFlag(open), amount: queryNumber(amount, 0, 100, 2),
    }, { onRestore: () => { loads++ } })
    return () => null
  } }).use(router)
  app.mount({})
  t.after(() => app.unmount())
  const done = () => new Promise<void>(resolve => {
    const off = router.afterEach(() => { off(); resolve() })
  })
  assert.deepEqual([page.value, mode.value, open.value], [3, 'compact', true])
  let navigation = done()
  page.value = 4
  open.value = false
  patch({ y: '270' }, true)
  await navigation
  assert.deepEqual(router.currentRoute.value.query, { mode: 'compact', page: '4', y: '270', aff: 'keep' })
  assert.equal(router.currentRoute.value.hash, '#items')
  assert.equal(loads, 0)
  navigation = done()
  router.back()
  await navigation
  await nextTick()
  assert.deepEqual([page.value, open.value, loads], [3, true, 1])
  navigation = done()
  router.forward()
  await navigation
  await nextTick()
  assert.deepEqual([page.value, open.value, loads], [4, false, 2])
  await router.push('/list/b?page=-1&amount=4.456&mode=bogus&open=0&open=1')
  await nextTick()
  assert.deepEqual([page.value, mode.value, amount.value, open.value], [1, 'grid', 20, false])
  navigation = done()
  amount.value = 10.75
  await navigation
  assert.equal(router.currentRoute.value.query.amount, '10.75')
  const started = Promise.withResolvers<void>()
  const resume = Promise.withResolvers<void>()
  router.beforeResolve(async to => {
    if (to.query.page === '5') {
      started.resolve()
      await resume.promise
    }
  })
  const before = loads
  page.value = 5
  await started.promise
  page.value = 6
  await nextTick()
  navigation = done()
  resume.resolve()
  await navigation
  await done()
  assert.deepEqual([page.value, router.currentRoute.value.query.page, loads], [6, '6', before])
  patch({ y: '500' })
  await router.push('/other')
  await delay(10)
  assert.equal(router.currentRoute.value.fullPath, '/other')
})

test('scroll progress is debounced and scoped to the current browsing page', async t => {
  const browser = Object.assign(new EventTarget(), { setTimeout, clearTimeout, scrollY: 50 })
  Object.defineProperty(globalThis, 'window', { value: browser, configurable: true })
  t.after(() => { Reflect.deleteProperty(globalThis, 'window') })
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { name: 'notice', path: '/notice', component: {} },
    { name: 'payment', path: '/pay', component: {} },
    { name: 'user-login', path: '/auth/login', component: {} },
  ] })
  installPageProgress(router)
  await router.push('/notice?page=4#list')
  browser.dispatchEvent(new Event('wheel'))
  browser.dispatchEvent(new Event('scroll'))
  browser.scrollY = 365
  browser.dispatchEvent(new Event('scroll'))
  await new Promise<void>(resolve => {
    const off = router.afterEach(() => { off(); resolve() })
  })
  assert.equal(router.currentRoute.value.fullPath, '/notice?page=4&y=365#list')
  assert.equal(pageOffset(router.currentRoute.value), 365)
  browser.dispatchEvent(new Event('scroll'))
  await router.push('/pay')
  await delay(350)
  assert.equal(router.currentRoute.value.fullPath, '/pay')
  for (const path of ['/notice?y=-1', '/notice?y=123456789', '/notice?y=1&y=2', '/pay?y=20', '/auth/login?y=20']) {
    assert.equal(pageOffset(router.resolve(path)), undefined)
  }
})
