export function parseCents(value: string | number) {
  const match = /^(\d{1,18})(?:\.(\d{1,2}))?$/.exec(String(value).trim())
  return match ? BigInt(match[1] + (match[2] ?? '').padEnd(2, '0')) : null
}

export function formatCents(value: bigint) {
  const digits = String(value).padStart(3, '0')
  return digits.slice(0, -2) + '.' + digits.slice(-2)
}
