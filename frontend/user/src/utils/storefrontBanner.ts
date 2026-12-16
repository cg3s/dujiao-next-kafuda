export type BannerDisplayStyle = 'slim' | 'pill' | 'hero' | 'glass'
export type BannerStickyMode = 'none' | 'top-docked' | 'bottom-floating'

export interface StorefrontBannerItem {
  id?: number | string
  name?: string
  position?: string
  display_style?: string | null
  is_sticky?: boolean
  title?: Record<string, string> | string | null
  subtitle?: Record<string, string> | string | null
  image?: string | null
  mobile_image?: string | null
  link_type?: string | null
  link_value?: string | null
  open_in_new_tab?: boolean
  sort_order?: number
}

export interface ResolvedBannerCopy {
  title: string
  subtitle: string
  hasCopy: boolean
}

export interface ResolvedBannerLink {
  kind: 'none' | 'internal' | 'external'
  href: string
  openInNewTab: boolean
}

const UNSAFE_PROTOCOL_RE = /^\s*(javascript|data|vbscript):/i
const EXTERNAL_HTTP_RE = /^https?:\/\//i

export const resolveBannerStyle = (
  banner: StorefrontBannerItem | null | undefined,
  fallback: BannerDisplayStyle = 'slim',
): BannerDisplayStyle => {
  const raw = String(banner?.display_style || '').trim().toLowerCase()
  if (raw === 'slim' || raw === 'pill' || raw === 'hero' || raw === 'glass') {
    return raw
  }
  return fallback
}

export const resolveBannerStickyMode = (params: {
  position: string
  banner: StorefrontBannerItem | null | undefined
  scrolledPast: boolean
  dismissed: boolean
}): BannerStickyMode => {
  if (!params.banner || !params.banner.is_sticky || params.dismissed) {
    return 'none'
  }
  if (params.position === 'home_bottom') {
    return 'bottom-floating'
  }
  if (params.position === 'home_hero' && params.scrolledPast) {
    return 'top-docked'
  }
  return 'none'
}

export const resolveBannerImagePath = (
  banner: StorefrontBannerItem | null | undefined,
  isMobile: boolean,
): string => {
  if (!banner) return ''
  const mobile = String(banner.mobile_image || '').trim()
  const desktop = String(banner.image || '').trim()
  if (isMobile && mobile) return mobile
  return desktop || mobile
}

export const resolveBannerCopy = (
  banner: StorefrontBannerItem | null | undefined,
  getLocalizedText: (value: any) => string,
): ResolvedBannerCopy => {
  if (!banner) return { title: '', subtitle: '', hasCopy: false }
  const title = String(getLocalizedText(banner.title) || '').trim()
  const subtitle = String(getLocalizedText(banner.subtitle) || '').trim()
  return {
    title,
    subtitle,
    hasCopy: title.length > 0 || subtitle.length > 0,
  }
}

export const resolveBannerLink = (
  banner: StorefrontBannerItem | null | undefined,
): ResolvedBannerLink => {
  if (!banner) return { kind: 'none', href: '', openInNewTab: false }
  const linkType = String(banner.link_type || 'none').trim().toLowerCase()
  const rawValue = String(banner.link_value || '').trim()
  if (linkType === 'none' || !rawValue || UNSAFE_PROTOCOL_RE.test(rawValue)) {
    return { kind: 'none', href: '', openInNewTab: false }
  }
  const openInNewTab = Boolean(banner.open_in_new_tab)
  if (linkType === 'external' || EXTERNAL_HTTP_RE.test(rawValue)) {
    if (!EXTERNAL_HTTP_RE.test(rawValue)) {
      return { kind: 'none', href: '', openInNewTab: false }
    }
    return { kind: 'external', href: rawValue, openInNewTab }
  }
  if (rawValue.startsWith('//')) {
    return { kind: 'none', href: '', openInNewTab: false }
  }
  const normalizedInternal = rawValue.startsWith('/') ? rawValue : `/${rawValue}`
  return { kind: 'internal', href: normalizedInternal, openInNewTab }
}

export const normalizeBannerList = (raw: unknown): StorefrontBannerItem[] => {
  if (!Array.isArray(raw)) return []
  return raw.filter((item): item is StorefrontBannerItem => {
    if (!item || typeof item !== 'object') return false
    const b = item as StorefrontBannerItem
    const hasImg = Boolean(String(b.image || '').trim() || String(b.mobile_image || '').trim())
    const hasTitle = Boolean(b.title && (typeof b.title === 'string' ? b.title.trim() : Object.values(b.title).some((v) => String(v || '').trim())))
    const hasSubtitle = Boolean(b.subtitle && (typeof b.subtitle === 'string' ? b.subtitle.trim() : Object.values(b.subtitle).some((v) => String(v || '').trim())))
    return hasImg || hasTitle || hasSubtitle
  })
}

export const stepBannerIndex = (current: number, delta: number, total: number): number => {
  if (total <= 0) return 0
  return ((current + delta) % total + total) % total
}
