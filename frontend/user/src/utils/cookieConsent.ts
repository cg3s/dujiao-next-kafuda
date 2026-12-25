export type CookieConsentCategory = 'necessary' | 'functional' | 'analytics' | 'marketing'
export type CookieConsentScriptCategory = 'necessary' | 'analytics' | 'marketing'

export interface CookieConsentConfig {
  enabled: boolean
  version: number
  default_scripts: CookieConsentScriptCategory
  title: Record<string, string>
  description: Record<string, string>
}

export interface CookieConsentPreferences {
  version: number
  updated_at: string
  necessary: true
  functional: boolean
  analytics: boolean
  marketing: boolean
}

export interface CookieConsentChoices {
  functional: boolean
  analytics: boolean
  marketing: boolean
}

export const COOKIE_CONSENT_STORAGE_KEY = 'dj_cookie_consent'

const FUNCTIONAL_STORAGE_KEYS = [
  'dujiao_recent_invoice_titles',
]
const FUNCTIONAL_STORAGE_PREFIXES = [
  'dj_self_check_seen:',
]
const ANALYTICS_SESSION_KEYS = ['dj_order_source_domain']
const MARKETING_LOCAL_KEYS = ['dj_affiliate_attribution', 'dj_affiliate_visitor_key']

function normalizeLocalizedRecord(raw: unknown): Record<string, string> {
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return {}
  const out: Record<string, string> = {}
  for (const [k, v] of Object.entries(raw as Record<string, unknown>)) {
    const text = typeof v === 'string' ? v.trim() : ''
    if (text) out[k] = text
  }
  return out
}

export function resolveCookieConsentConfig(raw: unknown): CookieConsentConfig {
  const m = raw && typeof raw === 'object' ? (raw as Record<string, unknown>) : {}
  const enabled = typeof m.enabled === 'boolean' ? m.enabled : true
  const rawVersion = Number(m.version)
  const version = Number.isInteger(rawVersion) && rawVersion >= 1 && rawVersion <= 999 ? rawVersion : 1
  const rawScripts = String(m.default_scripts || '').trim().toLowerCase()
  const default_scripts: CookieConsentScriptCategory =
    rawScripts === 'necessary' || rawScripts === 'marketing' || rawScripts === 'analytics'
      ? rawScripts
      : 'analytics'
  return {
    enabled,
    version,
    default_scripts,
    title: normalizeLocalizedRecord(m.title),
    description: normalizeLocalizedRecord(m.description),
  }
}

function getStorage(kind: 'localStorage' | 'sessionStorage'): Storage | null {
  if (typeof window === 'undefined') return null
  try {
    return window[kind] ?? null
  } catch {
    return null
  }
}

export function readStoredCookieConsentRaw(): CookieConsentPreferences | null {
  const storage = getStorage('localStorage')
  if (!storage) return null
  let raw: string | null = null
  try {
    raw = storage.getItem(COOKIE_CONSENT_STORAGE_KEY)
  } catch {
    return null
  }
  if (!raw) return null
  try {
    const parsed = JSON.parse(raw) as Partial<CookieConsentPreferences>
    if (
      !parsed ||
      typeof parsed !== 'object' ||
      typeof parsed.version !== 'number' ||
      !Number.isInteger(parsed.version) ||
      parsed.version < 1 ||
      typeof parsed.functional !== 'boolean' ||
      typeof parsed.analytics !== 'boolean' ||
      typeof parsed.marketing !== 'boolean'
    ) {
      return null
    }
    return {
      version: parsed.version,
      updated_at: typeof parsed.updated_at === 'string' ? parsed.updated_at : '',
      necessary: true,
      functional: parsed.functional,
      analytics: parsed.analytics,
      marketing: parsed.marketing,
    }
  } catch {
    return null
  }
}

export function readCookieConsent(config: CookieConsentConfig): CookieConsentPreferences | null {
  const stored = readStoredCookieConsentRaw()
  if (!stored || stored.version !== config.version) return null
  return stored
}

export function isConsentGranted(category: CookieConsentCategory, config: CookieConsentConfig): boolean {
  if (category === 'necessary') return true
  if (!config.enabled) return true
  const stored = readCookieConsent(config)
  if (!stored) return false
  return stored[category] === true
}

export function isBootConsentGranted(category: Exclude<CookieConsentCategory, 'necessary'>): boolean {
  const stored = readStoredCookieConsentRaw()
  return Boolean(stored && stored[category] === true)
}

export function buildConsentPreferences(version: number, choices: CookieConsentChoices): CookieConsentPreferences {
  return {
    version,
    updated_at: new Date().toISOString(),
    necessary: true,
    functional: Boolean(choices.functional),
    analytics: Boolean(choices.analytics),
    marketing: Boolean(choices.marketing),
  }
}

export function syncGoogleConsentMode(prefs: CookieConsentPreferences | null): void {
  if (typeof window === 'undefined') return
  const gtag = (window as unknown as { gtag?: (...args: unknown[]) => void }).gtag
  if (typeof gtag !== 'function') return
  const analytics = prefs?.analytics ? 'granted' : 'denied'
  const marketing = prefs?.marketing ? 'granted' : 'denied'
  const functional = prefs?.functional ? 'granted' : 'denied'
  try {
    gtag('consent', 'update', {
      analytics_storage: analytics,
      ad_storage: marketing,
      ad_user_data: marketing,
      ad_personalization: marketing,
      functionality_storage: functional,
      personalization_storage: functional,
      security_storage: 'granted',
    })
  } catch {
    // Ignore third-party gtag errors.
  }
}

export function writeCookieConsent(prefs: CookieConsentPreferences): void {
  const storage = getStorage('localStorage')
  if (storage) {
    try {
      storage.setItem(COOKIE_CONSENT_STORAGE_KEY, JSON.stringify(prefs))
    } catch {
      // Storage may be unavailable in private browsing.
    }
  }
  syncGoogleConsentMode(prefs)
}

export function purgeRevokedConsentStorage(
  prefs: CookieConsentChoices,
  hooks?: { clearOrderSource?: () => void; clearAffiliate?: () => void },
): void {
  const local = getStorage('localStorage')
  const session = getStorage('sessionStorage')

  if (!prefs.functional && local) {
    for (const key of FUNCTIONAL_STORAGE_KEYS) {
      try { local.removeItem(key) } catch { /* ignore */ }
    }
    try {
      const len = typeof local.length === 'number' ? local.length : 0
      const prefixedKeys: string[] = []
      for (let i = 0; i < len; i++) {
        const k = typeof local.key === 'function' ? local.key(i) : null
        if (k && FUNCTIONAL_STORAGE_PREFIXES.some((prefix) => k.startsWith(prefix))) {
          prefixedKeys.push(k)
        }
      }
      for (const k of prefixedKeys) {
        local.removeItem(k)
      }
    } catch { /* ignore */ }
  }

  if (!prefs.analytics) {
    hooks?.clearOrderSource?.()
    if (session) {
      for (const key of ANALYTICS_SESSION_KEYS) {
        try { session.removeItem(key) } catch { /* ignore */ }
      }
    }
  }

  if (!prefs.marketing) {
    hooks?.clearAffiliate?.()
    if (local) {
      for (const key of MARKETING_LOCAL_KEYS) {
        try { local.removeItem(key) } catch { /* ignore */ }
      }
    }
  }
}
