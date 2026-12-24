import assert from 'node:assert/strict'
import test from 'node:test'
import { calculateInvoiceFee, clampInvoiceRatePercent } from '../src/utils/invoiceFee.ts'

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
