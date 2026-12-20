import { isPaidOrderStatus } from './paymentResumePolicy.ts'

export const canClaimGuestOrder = (status?: string, paidAt?: string | null) =>
  !!paidAt && (isPaidOrderStatus(status) || status === 'partially_refunded' || status === 'refunded')

export function guestOrderClaimMode(member: { email?: string; email_verified_at?: string | null } | null, guestEmail: string) {
  const email = member?.email?.trim().toLowerCase()
  if (!email || !member?.email_verified_at) return 'unverified'
  return email === guestEmail.trim().toLowerCase() ? 'same' : 'code'
}

export const validGuestClaimCode = (value: string) => /^[0-9]{4,10}$/.test(value)

export const validGuestOrderNo = (value: string) => /^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$/.test(value)

// Only carry the order number across authentication. Never forward query strings or fragments.
export function guestOrderReturnPath(value: unknown) {
  const prefix = '/guest/orders/'
  return typeof value === 'string' && value.startsWith(prefix) && validGuestOrderNo(value.slice(prefix.length)) ? value : ''
}
