import { describe, expect, it } from 'vitest'
import { estimateCatalogPaymentFee } from './catalogPaymentFee'

describe('estimated catalog payment fee', () => {
  it('applies basis points to the original cost without grossing up the sale price', () => {
    expect(estimateCatalogPaymentFee(100, 200)).toEqual({ feeCNY: '2.00', totalCNY: '102.00' })
    expect(estimateCatalogPaymentFee(147.01, 60)).toEqual({ feeCNY: '0.88', totalCNY: '147.89' })
    expect(estimateCatalogPaymentFee(147.01, 0)).toEqual({ feeCNY: '0.00', totalCNY: '147.01' })
    expect(estimateCatalogPaymentFee(147.01, 10_000)).toEqual({ feeCNY: '147.01', totalCNY: '294.02' })
  })

  it('rounds half a cent up before adding the fee to the quote', () => {
    expect(estimateCatalogPaymentFee(49.99, 1)).toEqual({ feeCNY: '0.00', totalCNY: '49.99' })
    expect(estimateCatalogPaymentFee(50, 1)).toEqual({ feeCNY: '0.01', totalCNY: '50.01' })
    expect(estimateCatalogPaymentFee(1.15, 1000)).toEqual({ feeCNY: '0.12', totalCNY: '1.27' })
  })

  it('never invents an amount for a missing quote or invalid rate', () => {
    for (const cost of [undefined, null, -1, NaN, Infinity]) {
      expect(estimateCatalogPaymentFee(cost, 60)).toBeNull()
    }
    for (const rate of [-1, 0.5, 10_001, NaN]) {
      expect(estimateCatalogPaymentFee(100, rate)).toBeNull()
    }
  })
})
