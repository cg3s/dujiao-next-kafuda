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
  const host: { tidioChatApi?: Partial<typeof api> } = {}
  const widget = { style: { display: '', visibility: '' }, hidden: false, checkVisibility: () => false }
  const doc = Object.assign(new EventTarget(), {
    body: {},
    getElementById: (id: string) => id === 'tidio-chat-iframe' ? widget : null,
  })
  let observer: (() => void) | undefined
  class Observer {
    constructor(callback: () => void) { observer = callback }
    observe(element: unknown, options: unknown) {
      assert.equal(element, doc.body)
      assert.deepEqual(options, { childList: true })
    }
    disconnect() { observer = undefined }
  }
  const drawer = ref(false)
  const scope = effectScope()
  Object.assign(globalThis, { window: host, document: doc, MutationObserver: Observer })
  t.after(() => {
    scope.stop()
    Reflect.deleteProperty(globalThis, 'window')
    Reflect.deleteProperty(globalThis, 'document')
    Reflect.deleteProperty(globalThis, 'MutationObserver')
  })
  const chat = scope.run(() => useSpotlightChat(drawer))!
  const ready = () => doc.dispatchEvent(new Event('tidioChat-ready'))
  return { ...chat, drawer, scope, calls, api, host, widget, ready, observer: () => observer }
}

test('opening or dismissing the menu never changes the site widget, and chat starts after the menu closes', async t => {
  const { drawer, scope, api, calls, host, ready, chatAvailable, openChat, observer } = setup(t)
  host.tidioChatApi = api
  drawer.value = true
  ready()
  assert.equal(chatAvailable.value, true)
  drawer.value = false
  ready()
  assert.equal(observer(), undefined)
  assert.equal(chatAvailable.value, false)
  drawer.value = true
  const pending = openChat()
  assert.equal(drawer.value, false)
  assert.equal(chatAvailable.value, false)
  assert.deepEqual(calls, [])
  await pending
  assert.deepEqual(calls, ['open'])
  drawer.value = true
  scope.stop()
  ready()
  assert.equal(observer(), undefined)
  assert.equal(chatAvailable.value, false)
  assert.deepEqual(calls, ['open'])
})

test('late widgets with just open(), null status or unusable hide() remain accessible behind the CSS mask', async t => {
  const { drawer, host, api, calls, chatAvailable, ready, openChat, observer } = setup(t)
  drawer.value = true
  assert.equal(chatAvailable.value, false)
  host.tidioChatApi = { hide: api.hide }
  ready()
  assert.equal(chatAvailable.value, false)
  host.tidioChatApi = { open: api.open }
  observer()?.()
  assert.equal(chatAvailable.value, true)
  host.tidioChatApi = api
  api.getStatus = () => null
  api.hide = () => { throw new Error('unavailable') }
  ready()
  assert.equal(chatAvailable.value, true)
  await openChat()
  assert.deepEqual(calls, ['open'])
})

test('explicitly hidden or removed widgets are never forced visible or opened', async t => {
  const { drawer, host, api, widget, calls, chatAvailable, openChat } = setup(t)
  host.tidioChatApi = api
  widget.style.display = 'none'
  drawer.value = true
  assert.equal(chatAvailable.value, false)
  drawer.value = false
  assert.equal(widget.style.display, 'none')
  widget.style.display = ''
  drawer.value = true
  delete host.tidioChatApi
  await openChat()
  assert.equal(drawer.value, true)
  assert.equal(chatAvailable.value, false)
  assert.deepEqual(calls, [])
})

test('a failed SDK is not offered again until it recovers or is replaced', async t => {
  const { drawer, host, api, chatAvailable, ready, openChat } = setup(t)
  host.tidioChatApi = { open: async () => { throw new Error('not ready') } }
  drawer.value = true
  await openChat()
  drawer.value = true
  assert.equal(chatAvailable.value, false)
  host.tidioChatApi.open = api.open
  ready()
  assert.equal(chatAvailable.value, true)
})
