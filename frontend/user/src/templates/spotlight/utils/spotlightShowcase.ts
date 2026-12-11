export const SPOTLIGHT_MAX_PILL_ITEMS = 5

export interface SpotlightAccentTheme {
  id: string
  accent: string
  accentDark: string
  accentSoft: string
  accentSoftDark: string
  halo: string
  cardGradient: string
  cardInk: string
  cardMuted: string
  cardBadgeBg: string
}

const ACCENT_PALETTES: SpotlightAccentTheme[] = [
  {
    id: 'graphite-blue',
    accent: '#386de8',
    accentDark: '#6c9bff',
    accentSoft: 'rgba(56, 109, 232, 0.09)',
    accentSoftDark: 'rgba(108, 155, 255, 0.16)',
    halo: 'radial-gradient(circle, rgba(56, 109, 232, 0.34) 0%, rgba(56, 109, 232, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #1b2028 0%, #242b36 52%, #13171d 100%)',
    cardInk: '#f8fafc',
    cardMuted: 'rgba(248, 250, 252, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.12)',
  },
  {
    id: 'indigo-dusk',
    accent: '#5b5ce6',
    accentDark: '#8b8dff',
    accentSoft: 'rgba(91, 92, 230, 0.09)',
    accentSoftDark: 'rgba(139, 141, 255, 0.16)',
    halo: 'radial-gradient(circle, rgba(91, 92, 230, 0.32) 0%, rgba(91, 92, 230, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #212442 0%, #2f3361 52%, #171930 100%)',
    cardInk: '#f8fafc',
    cardMuted: 'rgba(248, 250, 252, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.13)',
  },
  {
    id: 'frost-slate',
    accent: '#2563eb',
    accentDark: '#60a5fa',
    accentSoft: 'rgba(37, 99, 235, 0.09)',
    accentSoftDark: 'rgba(96, 165, 250, 0.16)',
    halo: 'radial-gradient(circle, rgba(148, 163, 184, 0.38) 0%, rgba(148, 163, 184, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #eef2f8 0%, #dde5f0 55%, #cfd9e7 100%)',
    cardInk: '#172030',
    cardMuted: 'rgba(23, 32, 48, 0.64)',
    cardBadgeBg: 'rgba(23, 32, 48, 0.08)',
  },
  {
    id: 'emerald-carbon',
    accent: '#0f8b67',
    accentDark: '#34d399',
    accentSoft: 'rgba(15, 139, 103, 0.09)',
    accentSoftDark: 'rgba(52, 211, 153, 0.16)',
    halo: 'radial-gradient(circle, rgba(16, 150, 107, 0.3) 0%, rgba(16, 150, 107, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #122822 0%, #193b32 54%, #0d1d19 100%)',
    cardInk: '#f3fbf8',
    cardMuted: 'rgba(243, 251, 248, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.12)',
  },
  {
    id: 'cobalt-night',
    accent: '#2b6cb0',
    accentDark: '#63b3ed',
    accentSoft: 'rgba(43, 108, 176, 0.09)',
    accentSoftDark: 'rgba(99, 179, 237, 0.16)',
    halo: 'radial-gradient(circle, rgba(43, 108, 176, 0.32) 0%, rgba(43, 108, 176, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #16263d 0%, #1f395c 52%, #101b2c 100%)',
    cardInk: '#f8fafc',
    cardMuted: 'rgba(248, 250, 252, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.12)',
  },
]

export interface SpotlightSwitcherResult<T> {
  items: T[]
  hasMore: boolean
  hiddenCount: number
}

/**
 * Slices catalog products for the top capsule switcher so the header bar stays
 * uncluttered on desktop. When total products exceed maxItems, reserves the
 * final slot for an "All Products" link.
 */
export function buildSpotlightSwitcherItems<T>(
  products: T[],
  maxItems = SPOTLIGHT_MAX_PILL_ITEMS,
): SpotlightSwitcherResult<T> {
  const safeMax = Math.max(1, Math.floor(maxItems))
  if (!Array.isArray(products) || products.length === 0) {
    return { items: [], hasMore: false, hiddenCount: 0 }
  }
  if (products.length <= safeMax) {
    return { items: products.slice(), hasMore: false, hiddenCount: 0 }
  }
  const visibleCount = Math.max(1, safeMax - 1)
  return {
    items: products.slice(0, visibleCount),
    hasMore: true,
    hiddenCount: products.length - visibleCount,
  }
}

/**
 * Selects the default active product on the Spotlight homepage.
 * Prefers an explicitly requested slug, then the first in-stock product,
 * and finally falls back to the first item.
 */
export function selectDefaultSpotlightProduct<T extends { slug?: string; stock_status?: string }>(
  products: T[],
  preferredSlug?: string | null,
): T | null {
  if (!Array.isArray(products) || products.length === 0) return null
  const normalizedSlug = String(preferredSlug || '').trim().toLowerCase()
  if (normalizedSlug) {
    const exact = products.find((p) => String(p?.slug || '').trim().toLowerCase() === normalizedSlug)
    if (exact) return exact
  }
  const inStock = products.find((p) => String(p?.stock_status || '').toLowerCase() !== 'out_of_stock')
  return inStock || products[0] || null
}

/**
 * Computes a deterministic subtle accent palette for a product based on its
 * index or identifier so each product feels distinct without hand-coded assets.
 */
export function resolveSpotlightProductAccent(
  seed: number | string | undefined,
  fallbackIndex = 0,
): SpotlightAccentTheme {
  let hash = Math.abs(Math.floor(fallbackIndex))
  if (typeof seed === 'number' && Number.isFinite(seed) && seed > 0) {
    hash = Math.abs(Math.floor(seed))
  } else if (typeof seed === 'string' && seed.trim()) {
    hash = 0
    for (const ch of seed.trim()) {
      hash = (hash * 31 + ch.charCodeAt(0)) >>> 0
    }
  }
  return ACCENT_PALETTES[hash % ACCENT_PALETTES.length]!
}

/**
 * Extracts a concise single-line subtitle from a potentially multi-line product
 * description for the minimalist checkout card header.
 */
export function extractSpotlightSubtitle(rawDescription: string | null | undefined, maxLength = 88): string {
  const cleaned = String(rawDescription || '')
    .split(/\r?\n/)
    .map((line) => line.replace(/^[\s\-•·✓✔✅▪▫*#\d.)]+/, '').trim())
    .find((line) => line.length > 0)
  if (!cleaned) return ''
  if (cleaned.length <= maxLength) return cleaned
  return `${cleaned.slice(0, Math.max(1, maxLength - 1)).trimEnd()}…`
}

/**
 * Returns a clean 1-2 character monogram for fallback virtual cards and icons.
 */
export function buildSpotlightMonogram(title: string | null | undefined): string {
  const text = String(title || '').trim()
  if (!text) return '•'
  const words = text.split(/\s+/).filter(Boolean)
  if (words.length >= 2 && /^[A-Za-z0-9]/.test(words[0]!) && /^[A-Za-z0-9]/.test(words[1]!)) {
    return `${words[0]![0]}${words[1]![0]}`.toUpperCase()
  }
  return Array.from(text)[0]?.toUpperCase() || '•'
}

export type SpotlightOrderBucket = 'all' | 'active' | 'completed' | 'closed'

/**
 * Maps backend order statuses into the 4 clean status filter tabs displayed
 * on the minimalist Spotlight Guest Orders page.
 */
export function classifySpotlightOrderBucket(status: string | null | undefined): Exclude<SpotlightOrderBucket, 'all'> {
  const normalized = String(status || '').trim().toLowerCase()
  if (normalized === 'completed' || normalized === 'delivered') {
    return 'completed'
  }
  if (
    normalized === 'canceled' ||
    normalized === 'cancelled' ||
    normalized === 'expired' ||
    normalized === 'refunded' ||
    normalized === 'partially_refunded' ||
    normalized === 'closed'
  ) {
    return 'closed'
  }
  return 'active'
}
