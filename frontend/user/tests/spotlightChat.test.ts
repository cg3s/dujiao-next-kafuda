import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'
import { effectScope, ref } from 'vue'
import { useSpotlightChat } from '../src/templates/spotlight/utils/useSpotlightChat.ts'

function setup(t: TestContext) {
  const calls: string[] = []
  const api = {
    getStatus: (): string | null => 'online',
    hide: () => { calls.push('hide') },
    show: () => { calls.push('show') },
    open: () => { calls.push('open') },
  }
  const host: { tidioChatApi?: typeof api } = {}
  const doc = Object.assign(new EventTarget(), {
    getElementById: (): { checkVisibility(): boolean } | null => null,
  })
  const drawer = ref(false)
  const scope = effectScope()
  Object.assign(globalThis, { window: host, document: doc })
  t.after(() => {
    scope.stop()
    Reflect.deleteProperty(globalThis, 'window')
    Reflect.deleteProperty(globalThis, 'document')
  })
  const chat = scope.run(() => useSpotlightChat(drawer))!
  return { ...chat, drawer, scope, calls, api, host, doc, ready: () => doc.dispatchEvent(new Event('tidioChat-ready')) }
}

test('the menu restores its launcher on close or unmount and opens chat only on request', t => {
  const { drawer, scope, api, calls, host, ready, chatAvailable, openChat } = setup(t)
  host.tidioChatApi = api
  drawer.value = true
  ready()
  assert.equal(chatAvailable.value, true)
  assert.deepEqual(calls, ['hide'])
  drawer.value = false
  ready()
  assert.deepEqual(calls, ['hide', 'show'])
  drawer.value = true
  openChat()
  assert.equal(drawer.value, false)
  assert.equal(chatAvailable.value, false)
  assert.deepEqual(calls, ['hide', 'show', 'hide', 'show', 'open'])
  drawer.value = true
  scope.stop()
  ready()
  assert.deepEqual(calls.slice(5), ['hide', 'show'])
})

test('a late widget becomes available while the drawer is open, including offline support', t => {
  const { drawer, host, api, calls, chatAvailable, ready } = setup(t)
  drawer.value = true
  assert.equal(chatAvailable.value, false)
  host.tidioChatApi = api
  api.getStatus = () => null
  ready()
  assert.deepEqual(calls, [])
  api.getStatus = () => 'offline'
  ready()
  assert.equal(chatAvailable.value, true)
  assert.deepEqual(calls, ['hide'])
})

test('hidden or unavailable widgets do not create a dead link or get forced visible on close', t => {
  const { drawer, host, api, doc, calls, chatAvailable } = setup(t)
  host.tidioChatApi = api
  doc.getElementById = () => ({ checkVisibility: () => false })
  drawer.value = true
  assert.equal(chatAvailable.value, false)
  drawer.value = false
  doc.getElementById = () => null
  api.hide = () => { throw new Error('failed to load') }
  drawer.value = true
  assert.equal(chatAvailable.value, false)
  drawer.value = false
  assert.deepEqual(calls, [])
})
