import assert from 'node:assert/strict'
import test from 'node:test'
import { plazaLink, plazaPath } from '../src/utils/groupBuyLink.ts'

test('public links only share the storefront origin and the selected campaign', t => {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'window')
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'window', previous)
    else Reflect.deleteProperty(globalThis, 'window')
  })
  const location = new URL('https://shop.test:8443/group-buy?campaign=4&aff=abc&user_id=1#private-invitation')
  Object.defineProperty(globalThis, 'window', { configurable: true, value: { location } })
  assert.equal(plazaPath, '/group-buy')
  assert.equal(plazaLink(), 'https://shop.test:8443/group-buy')
  assert.equal(plazaLink(18), 'https://shop.test:8443/group-buy?campaign=18')
  assert.equal(plazaLink(0xffffffff), 'https://shop.test:8443/group-buy?campaign=4294967295')
  for (const invalid of [0, -1, 2.5, NaN, Infinity, 0x100000000, '18&token=private']) {
    assert.equal(plazaLink(invalid as number), '')
  }
})
