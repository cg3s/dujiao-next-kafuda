import assert from 'node:assert/strict'
import test, { type TestContext } from 'node:test'

let serial = 0
function browser(t: TestContext) {
  const original = ['window', 'document'].map(key => [key, Object.getOwnPropertyDescriptor(globalThis, key)] as const)
  t.after(() => {
    for (const [key, descriptor] of original) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else Reflect.deleteProperty(globalThis, key)
    }
  })
  const storage = new Map<string, string>()
  const tab = {
    sessionStorage: {
      getItem: (key: string) => storage.get(key) ?? null,
      setItem: (key: string, value: string) => { storage.set(key, value) },
    },
    location: new URL('https://shop.example.com/'),
  }
  Object.assign(globalThis, { window: tab })
  async function visit(referrer = '', path = '/') {
    tab.location = new URL(path, 'https://shop.example.com')
    Object.assign(globalThis, { document: { referrer } })
    const source = await import(`../src/utils/orderSource.ts?visit=${serial++}`)
    source.captureOrderSource()
    return source.withOrderSource({})
  }
  return { visit, storage, tab }
}

test('only the first normalized external host survives refreshes, login, and payment returns in a tab', async t => {
  const { visit, storage } = browser(t)
  const source = { source_domain: 'www.search.example.org' }
  assert.deepEqual(await visit('https://WWW.Search.Example.org.:8443/private?token=private#id', '/?utm_source=other.org'), source)
  assert.deepEqual([...storage.values()], [source.source_domain])
  assert.deepEqual(await visit('https://shop.example.com/cart', '/checkout'), source)
  assert.deepEqual(await visit('https://login.example.org', '/auth/telegram/callback'), source)
  assert.deepEqual(await visit('https://cashier.example.org', '/pay'), source)
  assert.deepEqual(await visit('https://later.example.org'), source)
  storage.clear()
  assert.deepEqual(await visit(), {})
})

test('no source for direct, local, unsafe or callback visits', async t => {
  const { visit, storage } = browser(t)
  for (const ref of ['', 'https://shop.example.com:8888/cart', 'https://www.shop.example.com.', 'ftp://not.example.org',
    'https://name:password@example.org', 'https://127.1', 'http://0x7f000001', 'http://[::1]', 'http://localhost',
    'https://x.local', 'https://x.home.arpa', 'https://x.internal', 'https://a..com', 'https://-bad.net']) {
    assert.deepEqual(await visit(ref), {}, ref)
  }
  for (const path of ['/pay?guest=1', '/orders/DJ1', '/guest/orders/DJ2', '/recharge-orders/WR1',
    '/auth/google/callback', '/auth/telegram/callback', '/?stripe_return=1']) {
    assert.deepEqual(await visit('https://cashier.example.org', path), {}, path)
  }
  assert.equal(storage.size, 0)
})

test('only a bare domain can be used as a utm_source fallback', async t => {
  const { visit, storage } = browser(t)
  const from = (utm: string) => visit('', '/products/chatgpt?utm_source=' + encodeURIComponent(utm))
  for (const value of ['chatgpt', 'https://chatgpt.com', 'chatgpt.com/private', 'site.org:8888', 'me@example.org',
    'shop.example.com', 'site.org?token=private', '127.0.0.1', 'site.01', 'a'.repeat(64) + '.com']) {
    assert.deepEqual(await from(value), {}, value)
  }
  assert.deepEqual(await from('ChatGPT.com'), { source_domain: 'chatgpt.com' })
  storage.set('dj_order_source_domain', 'https://unsafe.example.org/private')
  assert.deepEqual(await visit(), {})
  assert.deepEqual(await from('例子.中国'), { source_domain: 'xn--fsqu00a.xn--fiqs8s' })
})

test('blocked session storage leaves the current page functional', async t => {
  const { visit, tab } = browser(t)
  Object.defineProperty(tab, 'sessionStorage', { get() { throw new Error('disabled') } })
  assert.deepEqual(await visit('https://chatgpt.com/chat/secret'), { source_domain: 'chatgpt.com' })
})
