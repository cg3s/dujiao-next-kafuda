export type LocalizedStringMap = Record<string, string>

export interface AuroraTrustBadgeConfig {
  icon?: string
  label?: LocalizedStringMap
}

export interface AuroraPricingMatrixTabConfig {
  key: string
  label?: LocalizedStringMap
  category_slug?: string
  regions?: string[]
  collapsible_credit_group?: boolean
}

export interface AuroraBentoSpotlightTier {
  label?: LocalizedStringMap
  price?: string
}

export interface AuroraBentoSpotlightConfig {
  enabled?: boolean
  badge?: LocalizedStringMap
  title?: LocalizedStringMap
  subtitle?: LocalizedStringMap
  href?: string
  external?: boolean
  tiers?: AuroraBentoSpotlightTier[]
  tags?: LocalizedStringMap[]
}

export interface AuroraWelcomeModalConfig {
  enabled?: boolean
  version?: string
  title?: LocalizedStringMap
  content_markdown?: LocalizedStringMap
  cta_label?: LocalizedStringMap
  cta_href?: string
}

export interface AuroraFloatingSupportConfig {
  enabled?: boolean
  label?: LocalizedStringMap
  qr_image_url?: string
  account_label?: LocalizedStringMap
  account_value?: string
  action_label?: LocalizedStringMap
  action_url?: string
}

export interface AuroraEdgePromoTabConfig {
  enabled?: boolean
  label?: LocalizedStringMap
  href?: string
}

export interface AuroraFooterCtaConfig {
  enabled?: boolean
  title?: LocalizedStringMap
  subtitle?: LocalizedStringMap
  primary_label?: LocalizedStringMap
  primary_href?: string
  secondary_label?: LocalizedStringMap
  secondary_href?: string
}

export interface AuroraProductTutorialLinkConfig {
  category_slug?: string
  product_slug?: string
  tutorial_slug?: string
  banner_title?: LocalizedStringMap
  banner_subtitle?: LocalizedStringMap
  duration?: string
}

export interface AuroraConfig {
  hero?: {
    badge?: LocalizedStringMap
    title?: LocalizedStringMap
    highlight?: LocalizedStringMap
    subtitle?: LocalizedStringMap
    trust_badges?: AuroraTrustBadgeConfig[]
    hot_category_slugs?: string[]
  }
  pricing_matrix?: {
    enabled?: boolean
    title?: LocalizedStringMap
    tabs?: AuroraPricingMatrixTabConfig[]
  }
  bento_spotlight?: AuroraBentoSpotlightConfig
  welcome_modal?: AuroraWelcomeModalConfig
  floating_support?: AuroraFloatingSupportConfig
  edge_promo_tab?: AuroraEdgePromoTabConfig
  footer_cta?: AuroraFooterCtaConfig
  product_tutorial_links?: AuroraProductTutorialLinkConfig[]
}

export function resolveAuroraLocalized(
  field: LocalizedStringMap | string | undefined | null,
  locale: string,
  fallback = '',
): string {
  if (!field) return fallback
  if (typeof field === 'string') return field.trim() || fallback
  const direct = field[locale]?.trim()
  if (direct) return direct
  const zhCN = field['zh-CN']?.trim()
  if (zhCN) return zhCN
  const enUS = field['en-US']?.trim()
  if (enUS) return enUS
  for (const val of Object.values(field)) {
    if (typeof val === 'string' && val.trim()) return val.trim()
  }
  return fallback
}

export function readAuroraConfig(siteConfig: Record<string, any> | null | undefined): AuroraConfig {
  const raw = siteConfig?.aurora_config
  if (!raw || typeof raw !== 'object') return {}
  return raw as AuroraConfig
}

export function isSafeAuroraHref(href?: string): boolean {
  const value = String(href || '').trim()
  if (!value) return false
  if (value.startsWith('/')) return !value.startsWith('//')
  return /^https?:\/\//i.test(value)
}
