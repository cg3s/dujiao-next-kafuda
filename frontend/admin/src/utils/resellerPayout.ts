// Use the same integer cents for the transfer preview and the submitted fee.
function parseCents(value: string | number) {
  const match = /^(\d{1,18})(?:\.(\d{1,2}))?$/.exec(String(value).trim())
  return match ? BigInt(match[1] + (match[2] ?? '').padEnd(2, '0')) : null
}

function formatCents(value: bigint) {
  const digits = String(value).padStart(3, '0')
  return digits.slice(0, -2) + '.' + digits.slice(-2)
}

export function resellerPayout(amount: string | number, fee: string | number) {
  const gross = parseCents(amount)
  const cost = parseCents(String(fee).trim() || '0')
  if (gross === null || cost === null || cost >= gross) return null
  return { fee: formatCents(cost), actual: formatCents(gross - cost) }
}
