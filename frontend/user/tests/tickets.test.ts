import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { isExtraMenuLink } from '../src/templates/spotlight/utils/spotlightMenu.ts'
import { allowedCategories, ticketCategories, ticketEnabled, ticketReplyDraft, ticketRequestKey, ticketTargets, ticketTextError, wholeOrder } from '../src/utils/ticket.ts'

test('tickets default to hidden, with existing conversations still accessible during a pause', () => {
  for (const mode of [undefined, null, 'off', 'open', 'paused', 'bogus']) {
    assert.equal(ticketEnabled(mode, true), false)
    assert.equal(ticketEnabled(mode, false), mode === 'open' || mode === 'paused')
  }
  assert.equal(isExtraMenuLink('/me/tickets/'), false)
})

test('ticket scopes come from the verified order targets and hide the single item selector', () => {
  const order = { ...wholeOrder, product: '', order_no: 'A', direct: true }
  const first = { ...order, target_type: 'item' as const, target_id: 11 }
  const second = { ...first, target_id: 12, direct: false }
  const child = { ...order, target_type: 'child' as const, target_id: 2 }
  assert.deepEqual(wholeOrder, { target_type: 'order', target_id: 0 })
  assert.deepEqual(ticketTargets([order, child, first]), [])
  assert.deepEqual(ticketTargets([order, child, first, second]), [first, second])
  assert.deepEqual(ticketTargets([order, child, first, { ...child, target_id: 3 }, second]).map(row => row.target_id), [2, 11, 3, 12])
  assert.deepEqual(allowedCategories(['payment', 'direct'], second), ['payment'])
  assert.deepEqual(allowedCategories(['payment', 'direct'], first), ['payment', 'direct'])
})

test('message checks use trimmed Unicode length and reject accidental secrets while allowing order numbers', () => {
  assert.equal(ticketTextError('  四字说明  ', true), 'length')
  assert.equal(ticketTextError('👍'.repeat(2000), true), '')
  assert.equal(ticketTextError('👍'.repeat(2001), false), 'replyLength')
  assert.equal(ticketTextError('  ', false), 'replyLength')
  assert.equal(ticketTextError('好', false), '')
  assert.equal(ticketTextError('请帮我核对订单DJ12345678901234567890', true), '')
  for (const message of ['{"accessToken":"dummy"}', '密码是abc', '验证码123456', 'OTP: 123456', '1234-5678-9012-3456', 'Bearer sample']) {
    assert.equal(ticketTextError(message, false), 'sensitive')
  }
})

test('retries reuse the last action key, edits and new forms receive separate keys', () => {
  const key = ticketRequestKey()
  const payload = { version: 1, body: 'message' }
  const id = key(payload)
  assert.match(id, /^[a-f0-9]{32}$/)
  assert.equal(key({ ...payload }), id)
  assert.notEqual(key({ ...payload, body: 'new' }), id)
  assert.notEqual(ticketRequestKey()(payload), id)
})

test('an uncertain reply keeps its original version through polling, until edited or acknowledged', () => {
  const reply = ticketReplyDraft()
  const first = reply.prepare('消息', 2)
  assert.deepEqual(reply.prepare('消息', 3), first)
  assert.notEqual(reply.prepare('新消息', 3).request_id, first.request_id)
  const second = reply.prepare('消息', 4)
  reply.clear()
  assert.notEqual(reply.prepare('消息', 4).request_id, second.request_id)
})

test('all three locales cover ticket states and categories with matching structure', () => {
  const messages = ['zh-CN', 'zh-TW', 'en-US'].map(lang => JSON.parse(readFileSync(new URL(`../src/i18n/locales/${lang}.json`, import.meta.url), 'utf8')).tickets)
  const keys = (obj: Record<string, unknown>): string[] => Object.entries(obj).flatMap(([key, value]) =>
    typeof value === 'string' ? [key] : keys(value as Record<string, unknown>).map(name => key + '.' + name)).sort()
  for (const locale of messages) {
    assert.deepEqual(keys(locale), keys(messages[0]))
    for (const category of ticketCategories) assert.ok(locale.categories[category] && locale.hints[category])
    for (const state of ['pending', 'processing', 'waiting_customer', 'resolved', 'closed']) assert.ok(locale.status[state] && locale.next[state])
  }
})
