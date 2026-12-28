import { amountToCents, rateToBasisPoints } from './money.ts'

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

// Estimates only. Round the premium to cents first, then gross up the resulting price.
export function calculateInvoiceFee(netAmount: number, ratePercent: number, premiumRatePercent = 0) {
  const netCents = BigInt(Math.max(0, amountToCents(netAmount) ?? 0))
  const premiumBps = BigInt(rateToBasisPoints(clampInvoicePremiumRate(premiumRatePercent)) ?? 0)
  const premiumCents = (netCents * premiumBps + RATE_BASIS_SCALE / 2n) / RATE_BASIS_SCALE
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

export interface InvoiceBreakdown {
  premium_rate_percent?: string
  premium_amount?: string
  tax_amount?: string
}

// A receipt must reflect the server's quote or stored order, never today's configuration.
export function invoiceChargeLines(total: string | undefined, rate: string | number | undefined, split?: InvoiceBreakdown) {
  const premium = amountToCents(split?.premium_amount)
  const tax = amountToCents(split?.tax_amount)
  if (premium === null || tax === null || premium + tax !== amountToCents(total)) {
    return [{ label: 'invoice.surchargeLabel', rate: Number(rate || 0), amount: total }]
  }
  const rows = []
  if (Number(split?.premium_rate_percent) > 0 || premium > 0) {
    rows.push({ label: 'invoice.premiumLabel', rate: Number(split?.premium_rate_percent || 0), amount: split?.premium_amount })
  }
  rows.push({ label: 'invoice.taxLabel', rate: Number(rate || 0), amount: split?.tax_amount })
  return rows
}
