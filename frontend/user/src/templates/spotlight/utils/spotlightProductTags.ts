export type SpotlightTagStyle =
  | 'restriction'
  | 'benefit'
  | 'neutral'
  | 'feature_solid'
  | 'feature_ring'
  | 'feature_outline'
  | 'pill_soft'
  | 'pill_solid'

export type SpotlightTagIcon =
  | 'zap'
  | 'timer'
  | 'shield_check'
  | 'tag'
  | 'check_circle'
  | 'sparkles'
  | 'flame'
  | 'crown'
  | 'headphones'
  | 'lock'
  | 'none'

export interface SpotlightProductTag {
  name: string
  label: string
  style: SpotlightTagStyle
  description: string
  icon?: SpotlightTagIcon
  iconColor?: string
  textColor?: string
}

interface TagRule {
  tag: string
  product_slug?: string
  style: SpotlightTagStyle | string
  icon?: SpotlightTagIcon | string
  icon_color?: string
  text_color?: string
  description?: Record<string, string>
}

const VALID_STYLES = new Set<SpotlightTagStyle>([
  'restriction',
  'benefit',
  'neutral',
  'feature_solid',
  'feature_ring',
  'feature_outline',
  'pill_soft',
  'pill_solid',
])

const VALID_ICONS = new Set<SpotlightTagIcon>([
  'zap',
  'timer',
  'shield_check',
  'tag',
  'check_circle',
  'sparkles',
  'flame',
  'crown',
  'headphones',
  'lock',
  'none',
])

const HEX_COLOR_PATTERN = /^#[0-9a-fA-F]{6}$/

function parseStyle(raw: unknown): SpotlightTagStyle | null {
  const value = typeof raw === 'string' ? raw.trim() : ''
  return VALID_STYLES.has(value as SpotlightTagStyle) ? (value as SpotlightTagStyle) : null
}

function parseIcon(raw: unknown): SpotlightTagIcon | undefined {
  const value = typeof raw === 'string' ? raw.trim() : ''
  return VALID_ICONS.has(value as SpotlightTagIcon) ? (value as SpotlightTagIcon) : undefined
}

function parseHexColor(raw: unknown): string | undefined {
  const value = typeof raw === 'string' ? raw.trim() : ''
  return HEX_COLOR_PATTERN.test(value) ? value.toLowerCase() : undefined
}

export function isSpotlightFeatureTagStyle(style: SpotlightTagStyle): boolean {
  return style === 'feature_solid' || style === 'feature_ring' || style === 'feature_outline'
}

export function resolveSpotlightTags(
  rawTags: unknown,
  slug: string,
  rules: TagRule[] | undefined,
  getLocalizedText: (field?: Record<string, string>) => string,
  labels: { newOnly: string; instant: string },
  description: string,
): SpotlightProductTag[] {
  if (!Array.isArray(rawTags)) return []
  const names = new Set(rawTags.flatMap((tag) => typeof tag === 'string' && tag.trim() ? [tag.trim()] : []))
  const styles = Array.isArray(rules) ? rules : []
  // The first line is already shown as the subtitle / footer summary. Reuse only
  // a matching restriction line from this product, never a policy from another product.
  const notes = description.split(/\r?\n/).map((line) => line.trim()).filter(Boolean).slice(1)
  return Array.from(names, (name) => {
    const rule = styles.find((item) => item?.tag === name && item.product_slug === slug)
      ?? styles.find((item) => item?.tag === name && !item.product_slug)
    const newOnly = name === '限新购' || name === labels.newOnly
    const instant = name === '秒级开通' || name === labels.instant
    const label = newOnly ? labels.newOnly : instant ? labels.instant : name
    const style = parseStyle(rule?.style) ?? (newOnly ? 'restriction' : instant ? 'benefit' : 'neutral')
    const note = newOnly && !rule
      ? notes.find((line) => line.startsWith(label) || line.startsWith(name))
      : ''
    const resolved: SpotlightProductTag = {
      name,
      label,
      style,
      description: getLocalizedText(rule?.description) || note || '',
    }
    const icon = parseIcon(rule?.icon)
    const iconColor = parseHexColor(rule?.icon_color)
    const textColor = parseHexColor(rule?.text_color)
    if (icon) resolved.icon = icon
    if (iconColor) resolved.iconColor = iconColor
    if (textColor) resolved.textColor = textColor
    return resolved
  })
}
