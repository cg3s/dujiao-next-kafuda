import { amountToCents, centsToAmount, rateToBasisPoints } from './money.ts'

export const MAX_INVOICE_SURCHARGE_RATE_PERCENT = 99.99

const RATE_BASIS_SCALE = 10000n

export function clampInvoiceRatePercent(raw: unknown, fallback = 10): number {
  const n = Number(raw)
  if (!Number.isFinite(n) || n < 0) return fallback
  const rounded = Math.round(n * 100) / 100
  return Math.min(MAX_INVOICE_SURCHARGE_RATE_PERCENT, rounded)
}

export function clampInvoicePremiumRate(raw: unknown): number {
  return Math.min(10000, Math.max(0, rateToBasisPoints(raw) ?? 0)) / 100
}

// Round and cap the premium once per order, then gross up the resulting price for tax.
export function calculateInvoiceFee(netAmount: number, ratePercent: number, premiumRatePercent = 0, premiumMaxAmount = 0) {
  const netCents = BigInt(Math.max(0, amountToCents(netAmount) ?? 0))
  const premiumBps = BigInt(rateToBasisPoints(clampInvoicePremiumRate(premiumRatePercent)) ?? 0)
  const rounded = (netCents * premiumBps + RATE_BASIS_SCALE / 2n) / RATE_BASIS_SCALE
  const maxCents = BigInt(amountToCents(premiumMaxAmount) ?? 0)
  const premiumCents = maxCents > 0n && rounded > maxCents ? maxCents : rounded
  const pricedCents = netCents + premiumCents
  const rateBps = BigInt(rateToBasisPoints(clampInvoiceRatePercent(ratePercent, 0)) ?? 0)
  const denom = RATE_BASIS_SCALE - rateBps
  const numerator = pricedCents * RATE_BASIS_SCALE
  const totalCents = (numerator + denom - 1n) / denom

  return {
    goods: Number(netCents) / 100,
    premium: Number(premiumCents) / 100,
    tax: Number(totalCents - pricedCents) / 100,
    invoiceFee: Number(totalCents - netCents) / 100,
    orderTotal: Number(totalCents) / 100,
  }
}

// Round one running total per checkout so displayed line prices add up to the
// business subtotal even when individual items would round in different directions.
export function createBusinessLinePricer(rate: number, premiumMaxAmount = 0) {
  let net = 0
  let quoted = 0
  return (lineCents: number) => {
    net += lineCents
    const before = quoted
    quoted = amountToCents(calculateInvoiceFee(net / 100, 0, rate, premiumMaxAmount).orderTotal) ?? net
    return quoted - before
  }
}

export interface InvoiceBreakdown {
  premium_rate_percent?: string
  premium_amount?: string
  tax_amount?: string
}

// Use the server snapshot. Original orders include tax in total_amount, while
// reissues keep the original payment intact and charge the difference separately.
export function invoiceChargeLines(
  fee: string | undefined, rate: string | number | undefined, split: InvoiceBreakdown | undefined,
  price: { total: string | undefined } | { net: string | undefined },
): Array<{ label: string; amount: string | undefined; rate?: number }> {
  const premium = amountToCents(split?.premium_amount)
  const tax = amountToCents(split?.tax_amount)
  const base = amountToCents('total' in price ? price.total : price.net)
  const taxRate = Number(rate || 0)
  if (premium === null || tax === null || premium < 0 || tax < 0 || premium + tax !== amountToCents(fee)) {
    // Legacy receipts may only have one combined charge.
    return [{ label: 'invoice.surchargeLabel', rate: taxRate, amount: fee }]
  }
  const taxLine = { label: 'invoice.taxLabel', rate: taxRate, amount: centsToAmount(tax) }
  if (base === null || base < 0 || ('total' in price && base < premium + tax)) return [taxLine]
  const subtotal = 'total' in price ? base - tax : base + premium
  return [
    { label: 'quote.businessSubtotal', amount: centsToAmount(subtotal) },
    taxLine,
  ]
}
