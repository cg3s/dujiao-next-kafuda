import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { hasContactChannels, resolveWeChatContact } from '../src/utils/siteContact.ts'

test('WeChat ID and group QR code are optional, independent contact channels', () => {
  const qr = '/uploads/common/2026/12/group.png'
  for (const [id, image] of [['shop_id', ''], ['', qr], ['shop_id', qr]]) {
    const contact = { wechat: ' ' + id + ' ', wechat_group_qr: ' ' + image + ' ' }
    assert.equal(hasContactChannels(contact), true)
    assert.deepEqual(resolveWeChatContact(contact), { id, qr: image })
  }
  assert.equal(hasContactChannels(undefined), false)
  assert.equal(hasContactChannels({ wechat: ' ', wechat_group_qr: '' }), false)
  assert.equal(hasContactChannels({ telegram: 'https://t.me/shop' }), true)
  assert.equal(resolveWeChatContact({ whatsapp: 'https://wa.me/123456789' }), null)
})

test('WeChat contact hides malformed values while keeping a valid alternative', () => {
  const qr = 'https://cdn.example.test/qr?size=500&v=1'
  for (const wechat of ['shop id', 'shop\u0000id', 'w'.repeat(65)]) {
    assert.deepEqual(resolveWeChatContact({ wechat, wechat_group_qr: qr }), { id: '', qr })
  }
  for (const wechat_group_qr of [
    'javascript:alert(1)', 'data:image/png;base64,abc', '//example.test/qr.png',
    'https://user:pass@example.test/qr.png', 'https:///qr.png', '/uploads/', '/uploads/../qr.png',
    '/uploads/%2e%2e/private.png', '/uploads/..\\private.png', '/other/qr.png',
  ]) {
    assert.equal(resolveWeChatContact({ wechat_group_qr }), null)
    assert.deepEqual(resolveWeChatContact({ wechat: 'shop', wechat_group_qr }), { id: 'shop', qr: '' })
  }
})

test('every WeChat dialog message is translated for all storefront languages', () => {
  const component = readFileSync(new URL('../src/components/WeChatContact.vue', import.meta.url), 'utf8')
  const keys = [...component.matchAll(/t\('(\w+)\.(\w+)'\)/g)]
  assert.ok(keys.length > 0)
  for (const locale of ['zh-CN', 'zh-TW', 'en-US']) {
    const messages = JSON.parse(readFileSync(new URL('../src/i18n/locales/' + locale + '.json', import.meta.url), 'utf8'))
    for (const [, section, key] of keys) {
      assert.ok(messages[section]?.[key]?.trim(), [locale, section, key].join('.'))
    }
  }
})
