import test from 'node:test'
import assert from 'node:assert/strict'
import {
  getProductRoutePath,
  isProductEntryVisible,
  isProductRoutePathActive,
  isProductSmsRoute,
  normalizeProductRoutePath,
  resolveProductEntries,
  resolveProductNavigationTarget,
} from '../src/utils/productRoute.ts'

test('normalizeProductRoutePath accepts internal paths and rejects unsafe URLs', () => {
  assert.equal(normalizeProductRoutePath('/sms'), '/sms')
  assert.equal(normalizeProductRoutePath(' /sms/ '), '/sms')
  assert.equal(normalizeProductRoutePath('/vcards'), '/vcards')
  assert.equal(normalizeProductRoutePath('/sms?service=openai'), '/sms?service=openai')

  assert.equal(normalizeProductRoutePath(''), '')
  assert.equal(normalizeProductRoutePath('/'), '')
  assert.equal(normalizeProductRoutePath('//evil.example/sms'), '')
  assert.equal(normalizeProductRoutePath('https://evil.example/sms'), '')
  assert.equal(normalizeProductRoutePath('javascript:alert(1)'), '')
  assert.equal(normalizeProductRoutePath('/api/v1/public/config'), '')
  assert.equal(normalizeProductRoutePath('/sms/../admin'), '')
})

test('isProductEntryVisible hides /sms products when sms_verify_enabled is false', () => {
  const smsProduct = { slug: 'codex-sms', route_path: '/sms' }
  const vcardProduct = { slug: 'vcard', route_path: '/vcards' }
  const normalProduct = { slug: 'chatgpt-plus', route_path: '' }

  assert.equal(isProductSmsRoute(smsProduct), true)
  assert.equal(isProductEntryVisible(smsProduct, false), false)
  assert.equal(isProductEntryVisible(smsProduct, true), true)
  assert.equal(isProductEntryVisible(vcardProduct, false), true)
  assert.equal(isProductEntryVisible(normalProduct, false), true)
})

test('resolveProductNavigationTarget and active matcher route bound products directly', () => {
  assert.equal(getProductRoutePath({ slug: 'codex-sms', route_path: '/sms' }), '/sms')
  assert.equal(resolveProductNavigationTarget({ slug: 'codex-sms', route_path: '/sms' }), '/sms')
  assert.equal(resolveProductNavigationTarget({ slug: 'chatgpt-plus' }), '/products/chatgpt-plus')
  assert.equal(isProductRoutePathActive('/sms', '/sms'), true)
  assert.equal(isProductRoutePathActive('/sms?service=openai', '/sms'), true)
  assert.equal(isProductRoutePathActive('/sms', '/products/chatgpt-plus'), false)
})

test('catalog entries follow the configured SMS path without mutating cached product bindings', () => {
  const sms = { slug: 'numbers', route_path: '/sms/?service=demo#offers' }
  const regular = { slug: 'regular' }
  const cards = { slug: 'cards', route_path: '/vcards' }
  const raw = [sms, regular, cards]
  const path = '/tools/numbers'
  const entries = resolveProductEntries(raw, true, path)
  assert.equal(entries[1], regular)
  assert.equal(entries[2], cards)
  assert.equal(sms.route_path, '/sms/?service=demo#offers')
  const target = resolveProductNavigationTarget(entries[0])
  assert.equal(target, '/tools/numbers?service=demo#offers')
  assert.equal(isProductRoutePathActive(target, '/tools/numbers/'), true)
  assert.equal(isProductSmsRoute(entries[0], path), true)
  assert.equal(resolveProductNavigationTarget(resolveProductEntries(raw, true, '/new')[0]), '/new?service=demo#offers')
  assert.deepEqual(resolveProductEntries(raw, false, path), [regular, cards])
})

test('disabled SMS entry filtering also covers direct custom links while leaving other routes intact', () => {
  const keep = { route_path: '/tools/numbers-extra' }
  const entries = [{ route_path: '/sms' }, { route_path: '/sms/legacy' }, { route_path: '/Tools/Numbers/?q=1' }, keep]
  assert.deepEqual(resolveProductEntries(entries, false, '/tools/numbers'), [keep])
})
