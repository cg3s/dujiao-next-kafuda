export const MAX_INVOICE_SURCHARGE_RATE_PERCENT = 99.99

const RATE_BASIS_SCALE = 10000n

export function clampInvoiceRatePercent(raw: unknown, fallback = 10): number {
  const n = Number(raw)
  if (!Number.isFinite(n) || n < 0) return fallback
  const rounded = Math.round(n * 100) / 100
  return Math.min(MAX_INVOICE_SURCHARGE_RATE_PERCENT, rounded)
}

/**
 * Mirrors backend CalculateInvoiceFee:
 *   orderTotal = ceil(net / (1 - rate / 100), 2dp)
 *   invoiceFee = orderTotal - net
 * Uses BigInt rational arithmetic on integer cents so exact divisions never over-round.
 */
export function calculateInvoiceFee(netAmount: number, ratePercent: number): {
  goods: number
  invoiceFee: number
  orderTotal: number
} {
  const safeNet = Number.isFinite(netAmount) && netAmount > 0 ? netAmount : 0
  const netCents = BigInt(Math.round(safeNet * 100))
  if (netCents <= 0n) {
    return { goods: 0, invoiceFee: 0, orderTotal: 0 }
  }

  const safeRate = clampInvoiceRatePercent(ratePercent, 0)
  const rateBps = BigInt(Math.round(safeRate * 100))
  if (rateBps <= 0n) {
    const goods = Number(netCents) / 100
    return { goods, invoiceFee: 0, orderTotal: goods }
  }

  const denom = RATE_BASIS_SCALE - rateBps
  const numerator = netCents * RATE_BASIS_SCALE
  const totalCents = (numerator + denom - 1n) / denom
  const feeCents = totalCents > netCents ? totalCents - netCents : 0n

  return {
    goods: Number(netCents) / 100,
    invoiceFee: Number(feeCents) / 100,
    orderTotal: Number(totalCents) / 100,
  }
}
