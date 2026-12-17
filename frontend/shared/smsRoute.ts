export const DEFAULT_SMS_PATH = '/sms'

// Keep the built-in namespaces aligned with the Go validator. The actual
// admin mount is checked on the server and never sent to the storefront.
const reserved = new Set([
  'api', 'uploads', 'health', 'assets', 'admin',
  'promotions', 'products', 'product', 'categories', 'cart', 'checkout', 'pay',
  'me', 'vcards', 'lottery', 'reseller', 'orders', 'recharge-orders', 'guest', 'blog',
  'notice', 'tutorials', 'invoice', 'about', 'terms', 'privacy', 'auth',
])

export function normalizeSmsPath(raw: unknown): string | null {
  if (raw == null) return DEFAULT_SMS_PATH
  if (typeof raw !== 'string') return null
  const value = raw.trim()
  if (!value) return DEFAULT_SMS_PATH
  if (value.length > 255 || !/^(\/[a-zA-Z0-9_-]+)+\/?$/.test(value)) return null
  const path = value.replace(/\/$/, '')
  const lower = path.toLowerCase()
  if (reserved.has(lower.split('/')[1]!)) return null
  return lower === DEFAULT_SMS_PATH ? DEFAULT_SMS_PATH : path
}
