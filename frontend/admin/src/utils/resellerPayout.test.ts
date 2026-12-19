import { describe, expect, it } from 'vitest'
import { resellerPayout } from './resellerPayout'

describe('reseller payout', () => {
  it('keeps the displayed and submitted amounts exact', () => {
    expect(resellerPayout('10.00', '2.68')).toEqual({ fee: '2.68', actual: '7.32' })
    expect(resellerPayout(10, '')).toEqual({ fee: '0.00', actual: '10.00' })
    expect(resellerPayout('10', '9.99')).toEqual({ fee: '9.99', actual: '0.01' })
    expect(resellerPayout('900719925474099.91', '0.01')?.actual).toBe('900719925474099.90')
  })

  it.each(['2.675', '1e-2', '-0.01', '10', '10.01', 'NaN'])('rejects an invalid fee %s', fee => {
    expect(resellerPayout('10.00', fee)).toBeNull()
  })
})
