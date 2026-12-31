import assert from 'node:assert/strict'
import test from 'node:test'
import { calculateInvoiceFee, clampInvoicePremiumRate, clampInvoiceRatePercent, createBusinessLinePricer, invoiceChargeLines } from '../src/utils/invoiceFee.ts'

test('calculateInvoiceFee uses gross-up formula ceil(net / (1 - rate), 2dp) - net', () => {
  const cases = [
    { net: 125, rate: 6, goods: '125.00', fee: '7.98', total: '132.98' },
    { net: 94, rate: 6, goods: '94.00', fee: '6.00', total: '100.00' },
    { net: 158, rate: 10, goods: '158.00', fee: '17.56', total: '175.56' },
    { net: 200, rate: 13, goods: '200.00', fee: '29.89', total: '229.89' },
    { net: 662, rate: 6, goods: '662.00', fee: '42.26', total: '704.26' },
    { net: 125, rate: 0, goods: '125.00', fee: '0.00', total: '125.00' },
    { net: 0, rate: 6, goods: '0.00', fee: '0.00', total: '0.00' },
    { net: 1, rate: 100, goods: '1.00', fee: '9999.00', total: '10000.00' },
  ]

  for (const tc of cases) {
    const res = calculateInvoiceFee(tc.net, tc.rate)
    assert.equal(res.goods.toFixed(2), tc.goods, `goods mismatch for ${tc.net} @ ${tc.rate}%`)
    assert.equal(res.invoiceFee.toFixed(2), tc.fee, `fee mismatch for ${tc.net} @ ${tc.rate}%`)
    assert.equal(res.orderTotal.toFixed(2), tc.total, `total mismatch for ${tc.net} @ ${tc.rate}%`)
  }
})

test('clampInvoiceRatePercent clamps values safely below 100%', () => {
  assert.equal(clampInvoiceRatePercent(150, 10), 99.99)
  assert.equal(clampInvoiceRatePercent(100, 10), 99.99)
  assert.equal(clampInvoiceRatePercent(-5, 10), 10)
  assert.equal(clampInvoiceRatePercent(6.126, 10), 6.13)
})

test('invoice estimates round the business premium to cents before applying the selected tax rate', () => {
  assert.deepEqual(calculateInvoiceFee(100, 6, 10), {
    goods: 100, premium: 10, tax: 7.03, invoiceFee: 17.03, orderTotal: 117.03,
  })
  assert.deepEqual(calculateInvoiceFee(100, 13, 10), {
    goods: 100, premium: 10, tax: 16.44, invoiceFee: 26.44, orderTotal: 126.44,
  })
  assert.deepEqual(calculateInvoiceFee(10.05, 0, 10), {
    goods: 10.05, premium: 1.01, tax: 0, invoiceFee: 1.01, orderTotal: 11.06,
  })
  assert.deepEqual(calculateInvoiceFee(47, 6, 100), {
    goods: 47, premium: 47, tax: 6, invoiceFee: 53, orderTotal: 100,
  })
  assert.equal(clampInvoicePremiumRate(101), 100)
  assert.equal(clampInvoicePremiumRate('6.125'), 6.13)
  for (const input of [-1, NaN, Infinity, undefined]) assert.equal(clampInvoicePremiumRate(input), 0)
})

test('invoice premium is capped per discounted order before applying either tax rate', () => {
  assert.deepEqual(calculateInvoiceFee(100, 6, 10, 5), {
    goods: 100, premium: 5, tax: 6.71, invoiceFee: 11.71, orderTotal: 111.71,
  })
  assert.deepEqual(calculateInvoiceFee(100, 13, 10, 5), {
    goods: 100, premium: 5, tax: 15.69, invoiceFee: 20.69, orderTotal: 120.69,
  })
  assert.equal(calculateInvoiceFee(10.05, 0, 10, 1).premium, 1)
  assert.equal(calculateInvoiceFee(10.05, 0, 10, 1.01).premium, 1.01)
  assert.equal(calculateInvoiceFee(10.05, 0, 10, 1.02).premium, 1.01)
  assert.equal(calculateInvoiceFee(100, 0, 0, 5).premium, 0)
  for (const limit of [undefined, 0, -1, NaN]) {
    assert.deepEqual(calculateInvoiceFee(100, 6, 10, limit), calculateInvoiceFee(100, 6, 10))
  }
  const quote = createBusinessLinePricer(5, 7.01)
  assert.deepEqual([10000, 10000, 10000].map(quote), [10500, 10201, 10000])
})

test('invoice rows show the business subtotal and tax for regular and reissued invoices', () => {
  const split = { premium_rate_percent: '10.00', premium_amount: '10.00', tax_amount: '7.03' }
  const rows = [
    { label: 'quote.businessSubtotal', amount: '110.00' },
    { label: 'invoice.taxLabel', amount: '7.03', rate: 6 },
  ]
  assert.deepEqual(invoiceChargeLines('17.03', '6.00', split, { total: '117.03' }), rows)
  assert.deepEqual(invoiceChargeLines('17.03', '6.00', split, { net: '100.00' }), rows)
  const legacy = [{ label: 'invoice.surchargeLabel', amount: '6.39', rate: 6 }]
  assert.deepEqual(invoiceChargeLines('6.39', '6.00', undefined, { total: '106.39' }), legacy)
  assert.deepEqual(invoiceChargeLines('6.39', '6.00', split, { total: '106.39' }), legacy)
  assert.deepEqual(invoiceChargeLines('6.39', 6, { premium_amount: '0', tax_amount: '6.39' }, { total: '106.39' }), [
    { label: 'quote.businessSubtotal', amount: '100.00' },
    { label: 'invoice.taxLabel', amount: '6.39', rate: 6 },
  ])
  assert.deepEqual(invoiceChargeLines('10.00', 0, { premium_amount: '10.00', tax_amount: '0' }, { net: '100' }), [
    { label: 'quote.businessSubtotal', amount: '110.00' },
    { label: 'invoice.taxLabel', amount: '0.00', rate: 0 },
  ])
})
