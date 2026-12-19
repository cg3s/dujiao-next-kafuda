import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import { isExtraMenuLink } from '../src/templates/spotlight/utils/spotlightMenu.ts'
import {
  allowedCategories, orderTicketLabels, ticketCategories, ticketEnabled, ticketImageDimensionsValid, ticketImageError, ticketImageLimit,
  availableBusinesses, serviceCategories, sourceFields, ticketBusinesses, ticketSources, visibleSourceFields,
  ticketMessagePayload, ticketReplyDraft, ticketRequestKey, ticketSchedule, ticketTargets, ticketTextError, wholeOrder,
} from '../src/utils/ticket.ts'

test('tickets default to hidden, with existing conversations still accessible during a pause', () => {
  for (const mode of [undefined, null, 'off', 'open', 'paused', 'bogus']) {
    assert.equal(ticketEnabled(mode, true), false)
    assert.equal(ticketEnabled(mode, false), mode === 'open' || mode === 'paused')
  }
  assert.equal(isExtraMenuLink('/me/tickets/'), false)
})

test('order support distinguishes pre-purchase inquiries from after-sales help', () => {
  const inquiry = { action: 'tickets.orderInquiry', progress: 'tickets.inquiryProgress' }
  const afterSales = { action: 'tickets.create', progress: 'tickets.orderProgress' }
  for (const status of ['pending_payment', 'expired', 'canceled', 'unknown']) {
    assert.deepEqual(orderTicketLabels({ status, paid_at: null }), inquiry, status)
  }
  for (const status of ['paid', 'fulfilling', 'partially_delivered', 'delivered', 'completed', 'refund_pending', 'partially_refunded', 'refunded']) {
    assert.deepEqual(orderTicketLabels({ status }), afterSales, status)
  }
  assert.deepEqual(orderTicketLabels({ status: 'canceled', paid_at: '2026-01-02T03:04:05Z' }), afterSales)
})

test('member service intake requires an enabled business and complete matching references', () => {
  assert.deepEqual(availableBusinesses(), [])
  assert.deepEqual(availableBusinesses({ order: true, wallet: false, consult: true }), ['order', 'consult'])
  assert.ok(serviceCategories({ business: 'consult' }).includes('account'))
  assert.deepEqual(serviceCategories({ business: 'consult', reference_no: '1' }), [])
  assert.deepEqual(serviceCategories({ business: 'wallet' }), [])
  assert.deepEqual(serviceCategories({ business: 'sms' }), [])
  assert.deepEqual(serviceCategories({ business: 'sms', reference_type: 'sms_order' }), [])
  assert.deepEqual(serviceCategories({ business: 'sms', reference_type: 'sms_order', reference_no: 'invalid input' }), [])
  assert.deepEqual(serviceCategories({ business: 'wallet', reference_type: 'sms_order', reference_no: '1' }), [])
  assert.ok(serviceCategories({ business: 'wallet', reference_type: 'recharge', reference_no: 'R1' }).includes('recharge_duplicate'))
  assert.ok(serviceCategories({ business: 'sms', reference_type: 'sms_order', reference_no: 'S1' }).includes('sms_refund'))
})

test('claims for missing referrals or chances work without records, while reward and payout issues require one', () => {
  assert.deepEqual(serviceCategories({ business: 'lottery' }), ['chances_missing', 'chances_wrong', 'other'])
  assert.deepEqual(serviceCategories({ business: 'affiliate' }), ['invite_missing', 'commission_missing', 'other'])
  for (const reference_type of ticketSources.affiliate) {
    const issues = serviceCategories({ business: 'affiliate', reference_type, reference_no: '1' })
    assert.equal(issues.includes('commission_amount'), reference_type === 'commission')
    assert.equal(issues.includes('withdraw_issue'), reference_type === 'withdraw')
  }
  for (const reference_type of ticketSources.lottery) {
    const issues = serviceCategories({ business: 'lottery', reference_type, reference_no: '1' })
    assert.equal(issues.includes('coupon_issue'), reference_type === 'draw')
    assert.equal(issues.includes('prize_missing'), reference_type === 'draw')
  }
})

test('support context ignores private data and unknown fields', () => {
  const fields = ['status', 'phone_number', 'sms_code', 'phone_masked', 'reward_code', 'account', 'unknown', 'amount']
    .map(key => ({ key, value: 'example' }))
  assert.deepEqual(visibleSourceFields(fields).map(item => item.key), ['status', 'phone_masked', 'amount'])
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

test('ticket image limits match private attachment storage', () => {
  assert.equal(ticketImageLimit, 3)
  assert.equal(ticketImageError(new Blob([], { type: 'image/png' })), 'format')
  assert.equal(ticketImageError(new Blob(['sample'], { type: 'image/svg+xml' })), 'format')
  assert.equal(ticketImageError(new Blob(['error'], { type: 'application/json' })), 'format')
  const max = new Blob([new ArrayBuffer(5 * 1024 * 1024)], { type: 'image/jpeg' })
  assert.equal(ticketImageError(max), '')
  assert.equal(ticketImageError(new Blob([max, 'x'], { type: 'image/png' })), 'size')
  assert.equal(ticketImageDimensionsValid(3840, 2160), true)
  assert.equal(ticketImageDimensionsValid(8192, 1024), true)
  assert.equal(ticketImageDimensionsValid(8192, 1025), false)
  assert.equal(ticketImageDimensionsValid(8193, 1), false)
  assert.equal(ticketImageDimensionsValid(0, 1), false)
})

test('send existing JSON without images or a single multipart request without local filenames', () => {
  const cmd = { request_id: 'test-request', body: 'invoice issue' }
  assert.equal(ticketMessagePayload(cmd, []), cmd)
  const png = new File(['first'], 'private-name.png', { type: 'image/png' })
  const jpeg = new File(['last'], 'second-name.jpeg', { type: 'image/jpeg' })
  const data = ticketMessagePayload(cmd, [png, jpeg])
  assert.ok(data instanceof FormData)
  assert.deepEqual([...data.keys()], ['payload', 'images', 'images'])
  assert.deepEqual(JSON.parse(String(data.get('payload'))), cmd)
  assert.deepEqual(data.getAll('images').map(row => (row as File).name), ['image-1.png', 'image-2.jpg'])
})

test('a changed attachment invalidates the draft key without leaking file metadata in JSON', () => {
  const a = new File(['abc'], 'shot.png', { type: 'image/png', lastModified: 1 })
  const b = new File(['xyz'], a.name, { type: a.type, lastModified: a.lastModified })
  const key = ticketRequestKey()
  const body = 'more details'
  const first = key({ body }, [a])
  assert.equal(first, key({ body }, [a]))
  assert.notEqual(first, key({ body }, [b]))
  const reply = ticketReplyDraft()
  const before = reply.prepare(body, 1, [a, b])
  assert.deepEqual(reply.prepare(body, 2, [a, b]), before)
  assert.deepEqual(Object.keys(before).sort(), ['body', 'request_id', 'version'])
  const reordered = reply.prepare(body, 2, [b, a])
  assert.notEqual(reordered.request_id, before.request_id)
  assert.notEqual(reply.prepare(body, 2, [b]).request_id, reordered.request_id)
})

test('support hours respect server weekdays, timezone and next opening even on another calendar day', () => {
  const hours = {
    enabled: true, open: false, timezone: 'Asia/Shanghai', weekdays: [5, 2, 4, 7, 1, 3],
    start: '06:00', end: '24:00', next_open_at: '2026-12-20T22:00:00Z',
  }
  const schedule = ticketSchedule(hours, 'en-US')
  assert.equal(schedule.weekdays, 'Mon–Fri, Sun')
  assert.match(schedule.nextOpen, /Dec 21.*06:00/)
  assert.equal(ticketSchedule({ ...hours, open: true }, 'zh-CN').nextOpen, '')
  assert.equal(ticketSchedule({ ...hours, next_open_at: '' }, 'zh-TW').nextOpen, '')
})

test('all three locales cover ticket states and categories with matching structure', () => {
  const messages = ['zh-CN', 'zh-TW', 'en-US'].map(lang => JSON.parse(readFileSync(new URL(`../src/i18n/locales/${lang}.json`, import.meta.url), 'utf8')).tickets)
  const keys = (obj: Record<string, unknown>): string[] => Object.entries(obj).flatMap(([key, value]) =>
    typeof value === 'string' ? [key] : keys(value as Record<string, unknown>).map(name => key + '.' + name)).sort()
  for (const locale of messages) {
    assert.deepEqual(keys(locale), keys(messages[0]))
    for (const category of ticketCategories) assert.ok(locale.categories[category] && locale.hints[category])
    for (const key of sourceFields) assert.ok(locale.recordFields[key])
    for (const business of ticketBusinesses) {
      assert.ok(locale.businesses[business] && locale.serviceHints[business])
      if (business === 'order') continue
      for (const reference_type of [undefined, ...ticketSources[business]]) {
        if (reference_type) assert.ok(locale.sources[reference_type])
        for (const key of serviceCategories({ business, reference_type, reference_no: reference_type ? '123' : undefined })) {
          assert.ok(locale.categories[key] && locale.hints[key])
        }
      }
    }
    for (const state of ['pending', 'processing', 'waiting_customer', 'resolved', 'closed']) assert.ok(locale.status[state] && locale.next[state])
  }
})
