import { formatCents, parseCents } from './money'

export function resellerPayout(amount: string | number, fee: string | number) {
  const gross = parseCents(amount)
  const cost = parseCents(String(fee).trim() || '0')
  if (gross === null || cost === null || cost >= gross) return null
  return { fee: formatCents(cost), actual: formatCents(gross - cost) }
}
