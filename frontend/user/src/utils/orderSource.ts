import { PAYMENT_RETURN_MARKERS, readPaymentQueryFlag } from './paymentResumePolicy.ts'

const storageKey = 'dj_order_source_domain'
let sourceDomain = ''

const siteName = (host: string) => host.toLowerCase().replace(/\.$/, '').replace(/^www\./, '')

// Accept a host only. URL normalizes IDNs to ASCII and numeric IPv4 variants to dotted decimal.
function externalDomain(raw: string | null, site: string): string {
  if (!raw || /[\s\\/:@%?#\p{Cc}]/u.test(raw)) return ''
  try {
    const host = new URL('https://' + raw).hostname.replace(/\.$/, '')
    if (host.length > 253 || siteName(host) === siteName(site)) return ''
    if (/(^|\.)(localhost|local|internal|lan|home\.arpa)$/.test(host)) return ''
    const labels = host.split('.')
    const suffix = labels[labels.length - 1] || ''
    if (labels.length < 2 || suffix.length < 2 || !/[a-z]/.test(suffix)) return ''
    return labels.every(label => /^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label)) ? host : ''
  } catch {
    return ''
  }
}

function referringHost(referrer: string): string {
  if (!/^https?:\/\/[^/\\?#]/i.test(referrer)) return ''
  try {
    const url = new URL(referrer)
    return url.username || url.password ? '' : url.hostname
  } catch {
    return ''
  }
}

// Capture the first external source in this tab before SPA redirects. Never persist the URL.
export function captureOrderSource() {
  if (sourceDomain || typeof window === 'undefined' || typeof document === 'undefined') return
  const { hostname, pathname, search } = window.location
  try {
    sourceDomain = externalDomain(window.sessionStorage.getItem(storageKey), hostname)
  } catch {
    // Storage may be unavailable in private browsing.
  }
  if (sourceDomain) return

  const query = new URLSearchParams(search)
  if (/^\/(?:pay|orders|guest\/orders|recharge-orders|auth\/(?:google|telegram)\/callback)(?:\/|$)/i.test(pathname)
      || PAYMENT_RETURN_MARKERS.some(marker => readPaymentQueryFlag(query, marker))) return

  sourceDomain = externalDomain(referringHost(document.referrer), hostname)
    || externalDomain(query.get('utm_source'), hostname)
  if (!sourceDomain) return
  try {
    window.sessionStorage.setItem(storageKey, sourceDomain)
  } catch {
    // Keep attribution in memory for this page without blocking checkout.
  }
}

export function clearOrderSource() {
  sourceDomain = ''
  if (typeof window === 'undefined') return
  try {
    window.sessionStorage.removeItem(storageKey)
  } catch {
    // Storage may be unavailable in private browsing.
  }
}

export function withOrderSource(data: Record<string, unknown>) {
  const { source_domain: _, ...order } = data
  return sourceDomain ? { ...order, source_domain: sourceDomain } : order
}
