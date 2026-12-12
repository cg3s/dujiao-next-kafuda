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

export interface AuroraThemeConfig {
  preset?: 'indigo' | 'emerald' | 'ocean' | 'amber' | 'rose' | 'slate' | 'custom' | string
  primary?: string
  secondary?: string
}

export interface AuroraConfig {
  theme?: AuroraThemeConfig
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
    footer_note?: LocalizedStringMap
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

export interface AuroraThemePreset {
  key: 'indigo' | 'emerald' | 'ocean' | 'amber' | 'rose' | 'slate'
  primary: string
  secondary: string
}

export const AURORA_THEME_PRESETS: readonly AuroraThemePreset[] = [
  { key: 'indigo', primary: '#4f46e5', secondary: '#7c3aed' },
  { key: 'emerald', primary: '#10a37f', secondary: '#059669' },
  { key: 'ocean', primary: '#0284c7', secondary: '#2563eb' },
  { key: 'amber', primary: '#ea580c', secondary: '#d97706' },
  { key: 'rose', primary: '#e11d48', secondary: '#db2777' },
  { key: 'slate', primary: '#18181b', secondary: '#3f3f46' },
]

const HEX_COLOR_RE = /^#[0-9a-f]{6}$/i

export function isValidAuroraHexColor(raw?: string): boolean {
  return HEX_COLOR_RE.test(String(raw || '').trim())
}

function parseHexRgb(hex: string): [number, number, number] {
  const clean = hex.slice(1)
  return [
    parseInt(clean.slice(0, 2), 16),
    parseInt(clean.slice(2, 4), 16),
    parseInt(clean.slice(4, 6), 16),
  ]
}

function rgbToHex(r: number, g: number, b: number): string {
  const clamp = (n: number) => Math.max(0, Math.min(255, Math.round(n)))
  return `#${[clamp(r), clamp(g), clamp(b)].map((v) => v.toString(16).padStart(2, '0')).join('')}`
}

function mixHex(hexA: string, hexB: string, ratioB: number): string {
  const [r1, g1, b1] = parseHexRgb(hexA)
  const [r2, g2, b2] = parseHexRgb(hexB)
  const t = Math.max(0, Math.min(1, ratioB))
  return rgbToHex(r1 + (r2 - r1) * t, g1 + (g2 - g1) * t, b1 + (b2 - b1) * t)
}

function hexToRgba(hex: string, alpha: number): string {
  const [r, g, b] = parseHexRgb(hex)
  return `rgba(${r}, ${g}, ${b}, ${alpha})`
}

function relativeLuminance(hex: string): number {
  const [r, g, b] = parseHexRgb(hex).map((v) => {
    const c = v / 255
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
  })
  return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!
}

export function buildAuroraThemeVars(
  themeCfg: AuroraThemeConfig | undefined | null,
  isDark = false,
): Record<string, string> {
  if (!themeCfg || typeof themeCfg !== 'object') return {}
  const presetKey = String(themeCfg.preset || '').trim().toLowerCase()
  const preset = AURORA_THEME_PRESETS.find((item) => item.key === presetKey)
  const rawPrimary = String(themeCfg.primary || '').trim().toLowerCase()
  const rawSecondary = String(themeCfg.secondary || '').trim().toLowerCase()

  const basePrimary = isValidAuroraHexColor(rawPrimary) ? rawPrimary : (preset?.primary || '')
  if (!basePrimary) return {}
  const baseSecondary = isValidAuroraHexColor(rawSecondary)
    ? rawSecondary
    : (preset?.secondary || mixHex(basePrimary, '#0f172a', 0.16))

  // In dark mode, lift low-luminance colors so text-primary & icons remain readable on #0b1020
  const darkReadablePrimary = relativeLuminance(basePrimary) < 0.28
    ? mixHex(basePrimary, '#ffffff', 0.38)
    : basePrimary
  const darkReadableSecondary = relativeLuminance(baseSecondary) < 0.28
    ? mixHex(baseSecondary, '#ffffff', 0.34)
    : baseSecondary

  const brand = isDark ? darkReadablePrimary : basePrimary
  const brand2 = isDark ? darkReadableSecondary : baseSecondary
  const hover = isDark ? mixHex(brand, '#ffffff', 0.14) : mixHex(brand, '#000000', 0.14)
  const textOnAccent = relativeLuminance(brand) > 0.48 ? '#0b1020' : '#ffffff'

  return {
    '--au-brand': brand,
    '--au-brand-2': brand2,
    '--au-brand-hover': hover,
    '--au-brand-soft': hexToRgba(brand, isDark ? 0.16 : 0.1),
    '--au-brand-glow': hexToRgba(brand, isDark ? 0.22 : 0.16),
    '--au-line-accent': hexToRgba(brand, isDark ? 0.44 : 0.35),
    '--au-grid-line': hexToRgba(brand, isDark ? 0.085 : 0.065),
    '--au-btn-from': basePrimary,
    '--au-btn-to': baseSecondary,
    '--au-brand-shadow': hexToRgba(basePrimary, 0.58),
    '--ui-accent': brand,
    '--ui-accent-hover': hover,
    '--ui-accent-soft': hexToRgba(brand, isDark ? 0.16 : 0.1),
    '--ui-info': brand,
    '--ui-info-soft': hexToRgba(brand, isDark ? 0.16 : 0.1),
    '--ui-focus-ring': hexToRgba(brand, 0.26),
    '--ui-text-on-accent': textOnAccent,
  }
}
