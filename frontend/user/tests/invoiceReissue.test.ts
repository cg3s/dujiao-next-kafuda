import test from 'node:test'
import assert from 'node:assert/strict'
import { resolveAuthFailureLoginPath } from '../src/utils/authEndpoints.ts'
import { canPreviewReissue, canSubmitReissue, invoicePaymentURL, invoiceReturnRoute, validInvoiceQuote } from '../src/utils/invoiceReissue.ts'
import type { InvoiceQuote } from '../src/api/invoiceReissue.ts'

const ready: InvoiceQuote = {
  order_no: 'DJ-123', available: true, status: 'ready', invoice_type: 'normal',
  net_amount: '662.00', fee_rate_percent: '6', fee_amount: '39.72', currency: 'CNY',
  channels: [{ id: 7, name: 'Example', fee_amount: '0.40', payable_amount: '40.12' }],
}

test('invoice reissue entry is limited to paid orders without prior invoices or refunds', () => {
  const order = { order_no: ready.order_no, status: 'completed' }
  for (const status of ['paid', 'fulfilling', 'partially_delivered', 'delivered', 'completed']) {
    assert.equal(canPreviewReissue({ ...order, status }), true)
  }
  for (const status of ['pending_payment', 'cancelled', 'partially_refunded', 'refunded', 'expired']) {
    assert.equal(canPreviewReissue({ ...order, status }), false)
  }
  assert.equal(canPreviewReissue({ ...order, invoice_requested: true }), false)
  assert.equal(canPreviewReissue({ ...order, invoice_reissue_no: 'IR1' }), false)
  assert.equal(canPreviewReissue({ ...order, refunded_amount: '0.01' }), false)
  assert.equal(canPreviewReissue({ ...order, payment_review_pending: true }), false)
})

test('fees must match a quoted channel, except for free requests', () => {
  assert.equal(validInvoiceQuote(ready, 'another-order'), false)
  assert.equal(canSubmitReissue(ready, 7), true)
  for (const id of [0, 9]) assert.equal(canSubmitReissue(ready, id), false)
  for (const status of ['unavailable', 'submitted', 'pending_payment', 'failed', 'expired', 'review'] as const) {
    assert.equal(canSubmitReissue({ ...ready, status }, 7), false)
  }
  assert.equal(canSubmitReissue({ ...ready, available: false }, 7), false)
  assert.equal(canSubmitReissue({ ...ready, channels: [] }, 7), false)
  for (const fee_amount of ['-1.00', 'not-a-number', '']) {
    assert.equal(canSubmitReissue({ ...ready, fee_amount }, 0), false)
  }
  assert.equal(canSubmitReissue({ ...ready, fee_amount: '0.00', channels: [] }, 0), true)
  assert.equal(canSubmitReissue({ ...ready, fee_amount: '0.00' }, 7), false)
})

test('provider returns recover only the order identity and guest mode, never payment secrets', () => {
  assert.equal(resolveAuthFailureLoginPath('/cart/invoice/DJ-123', '?token=secret'), '/auth/login?redirect=%2Fcart%2Finvoice%2FDJ-123')
  assert.equal(resolveAuthFailureLoginPath('/cart/invoice/DJ-123', '?guest=1'), '/auth/login')
  assert.equal(resolveAuthFailureLoginPath('/cart/invoice/../admin', ''), '/auth/login')
  const query = { biz_type: 'invoice_reissue', order_no: 'DJ-123', guest: '1', token: 'secret', PayerID: 'buyer' }
  assert.deepEqual(invoiceReturnRoute(query), { name: 'invoice-reissue-cart', params: { order_no: 'DJ-123' }, query: { guest: '1' } })
  assert.deepEqual(invoiceReturnRoute({ ...query, guest: '' })?.query, {})
  assert.equal(invoiceReturnRoute({ ...query, order_no: '../admin' }), null)
  assert.equal(invoiceReturnRoute({ ...query, biz_type: 'recharge' }), null)
  assert.equal(invoiceReturnRoute({ order_no: 'DJ-123' }), null)
  for (const url of ['javascript:alert(1)', 'data:text/html,hello', '//bad.example', 'https://user:secret@bad.example']) {
    assert.equal(invoicePaymentURL(url), '')
  }
  assert.equal(invoicePaymentURL('https://checkout.example/pay?id=1'), 'https://checkout.example/pay?id=1')
})
