import { GOOGLE_REDIRECT_API_PATHS } from './googleRedirect.ts'
import { buildMemberPaymentResumePath, readPaymentQueryFlag } from './paymentResumePolicy.ts'
import { teamRedirect } from './groupBuyLink.ts'
import { guestOrderReturnPath, validGuestOrderNo } from './guestOrderClaim.ts'

export function registrationRedirect(value: unknown) {
  if (value === '/me/points') return { redirect: value }
  const redirect = guestOrderReturnPath(value)
  return redirect ? { redirect } : teamRedirect(value)
}

const PUBLIC_AUTH_ENDPOINTS = new Set([
  '/auth/login',
  '/auth/login/verify-2fa',
  '/auth/register',
  '/auth/send-verify-code',
  '/auth/telegram/login',
  '/auth/telegram/miniapp/login',
  '/auth/telegram/oidc/start',
  '/auth/telegram/oidc/callback',
  '/auth/google/login',
  GOOGLE_REDIRECT_API_PATHS.loginIntent,
  GOOGLE_REDIRECT_API_PATHS.loginExchange,
  '/auth/forgot-password',
])

export const isPublicAuthEndpoint = (url: unknown): boolean => {
  const [path = ''] = String(url || '').split(/[?#]/, 1)
  return PUBLIC_AUTH_ENDPOINTS.has(path)
}

export const shouldClearExpiredUserAuth = (path: string, requestToken: string | null | undefined, storedToken: string | null): boolean =>
  requestToken !== undefined && requestToken === storedToken && !isPublicAuthEndpoint(path)

export const resolveAuthFailureLoginPath = (pathname: string, search: string): string | null => {
  if (/^\/auth\/login\/?$/i.test(pathname)) return null
  const invoicePrefix = '/cart/invoice/'
  if (pathname.startsWith(invoicePrefix) && validGuestOrderNo(pathname.slice(invoicePrefix.length)) &&
    !readPaymentQueryFlag(new URLSearchParams(search), 'guest')) {
    return `/auth/login?${new URLSearchParams({ redirect: pathname })}`
  }
  const resume = /^\/pay\/?$/i.test(pathname) ? buildMemberPaymentResumePath(search) : guestOrderReturnPath(pathname)
  return resume ? `/auth/login?${new URLSearchParams({ redirect: resume })}` : '/auth/login'
}
