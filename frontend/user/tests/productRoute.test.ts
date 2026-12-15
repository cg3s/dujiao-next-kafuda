import test from 'node:test'
import assert from 'node:assert/strict'
import {
  getProductRoutePath,
  isProductEntryVisible,
  isProductRoutePathActive,
  isProductSmsRoute,
  normalizeProductRoutePath,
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
