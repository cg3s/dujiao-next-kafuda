import { amountToCents, centsToAmount } from '../../../utils/money.ts'
import { isDirectCreditPlanOption, type DirectSkuSpecOption } from '../../../utils/directPurchase.ts'

export const SPOTLIGHT_MAX_PILL_ITEMS = 5

export interface SpotlightAccentTheme {
  id: string
  accent: string
  accentDark: string
  accentSoft: string
  accentSoftDark: string
  halo: string
  cardGradient: string
  cardSheen: string
  cardRim: string
  cardInk: string
  cardMuted: string
  cardPriceInk?: string
  cardBadgeBg: string
  /** Primary top-left card surface hex used to guard colored logo contrast */
  cardSurfaceHex: string
  isLightCard?: boolean
}

const METALLIC_PALETTES: SpotlightAccentTheme[] = [
  {
    // Plus — Obsidian Emerald Jade (墨玉绿)
    id: 'obsidian-jade',
    accent: '#10966b',
    accentDark: '#34d399',
    accentSoft: 'rgba(16, 150, 107, 0.1)',
    accentSoftDark: 'rgba(52, 211, 153, 0.16)',
    halo: 'radial-gradient(circle, rgba(24, 96, 68, 0.34) 0%, rgba(24, 96, 68, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #2b4036 0%, #182620 52%, #0d1612 100%)',
    cardSheen: 'radial-gradient(120% 90% at 14% 8%, rgba(255, 255, 255, 0.16) 0%, rgba(255, 255, 255, 0) 58%)',
    cardRim: 'rgba(255, 255, 255, 0.2)',
    cardInk: '#f5faf7',
    cardMuted: 'rgba(245, 250, 247, 0.66)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.12)',
    cardSurfaceHex: '#2b4036',
  },
  {
    // Pro 5x — Matte Navy Slate (雾面藏蓝 #50688A -> #18233A)
    id: 'matte-navy',
    accent: '#3b69b8',
    accentDark: '#7aa5f2',
    accentSoft: 'rgba(59, 105, 184, 0.1)',
    accentSoftDark: 'rgba(122, 165, 242, 0.16)',
    halo: 'radial-gradient(circle, rgba(72, 108, 162, 0.38) 0%, rgba(72, 108, 162, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #50688a 0%, #2d405c 52%, #18233a 100%)',
    cardSheen: 'radial-gradient(120% 90% at 12% 6%, rgba(255, 255, 255, 0.22) 0%, rgba(255, 255, 255, 0) 56%)',
    cardRim: 'rgba(255, 255, 255, 0.24)',
    cardInk: '#f8fafc',
    cardMuted: 'rgba(248, 250, 252, 0.7)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.13)',
    cardSurfaceHex: '#50688a',
  },
  {
    // Pro 20x / Pro 10x — Midnight Violet Titanium (午夜紫钛)
    id: 'midnight-violet',
    accent: '#635fc8',
    accentDark: '#9a96f5',
    accentSoft: 'rgba(99, 95, 200, 0.1)',
    accentSoftDark: 'rgba(154, 150, 245, 0.16)',
    halo: 'radial-gradient(circle, rgba(99, 95, 200, 0.35) 0%, rgba(99, 95, 200, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #4f4b7d 0%, #2f2c52 52%, #18162c 100%)',
    cardSheen: 'radial-gradient(120% 90% at 14% 8%, rgba(255, 255, 255, 0.18) 0%, rgba(255, 255, 255, 0) 58%)',
    cardRim: 'rgba(220, 218, 255, 0.24)',
    cardInk: '#f8f8fc',
    cardMuted: 'rgba(248, 248, 252, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.13)',
    cardSurfaceHex: '#4f4b7d',
  },
  {
    // Pro 50x / Pro 25x / Ultra — Sovereign Obsidian Gold (尊享黑金)
    id: 'sovereign-gold',
    accent: '#b58938',
    accentDark: '#e2be74',
    accentSoft: 'rgba(181, 137, 56, 0.11)',
    accentSoftDark: 'rgba(226, 190, 116, 0.17)',
    halo: 'radial-gradient(circle, rgba(181, 137, 56, 0.3) 0%, rgba(181, 137, 56, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #3e3525 0%, #221d16 50%, #100f0d 100%)',
    cardSheen: 'radial-gradient(120% 90% at 16% 6%, rgba(242, 214, 156, 0.22) 0%, rgba(242, 214, 156, 0) 58%)',
    cardRim: 'rgba(239, 215, 167, 0.3)',
    cardInk: '#faf5ea',
    cardMuted: 'rgba(242, 224, 190, 0.68)',
    cardPriceInk: '#f0d6a0',
    cardBadgeBg: 'rgba(239, 215, 167, 0.14)',
    cardSurfaceHex: '#3e3525',
  },
  {
    // Brushed Silver Platinum (雾银铂金)
    id: 'frosted-silver',
    accent: '#386de8',
    accentDark: '#6c9bff',
    accentSoft: 'rgba(56, 109, 232, 0.09)',
    accentSoftDark: 'rgba(108, 155, 255, 0.16)',
    halo: 'radial-gradient(circle, rgba(148, 163, 184, 0.42) 0%, rgba(148, 163, 184, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #eef2f8 0%, #dae3ef 54%, #c6d2e3 100%)',
    cardSheen: 'radial-gradient(120% 90% at 14% 8%, rgba(255, 255, 255, 0.72) 0%, rgba(255, 255, 255, 0) 58%)',
    cardRim: 'rgba(255, 255, 255, 0.85)',
    cardInk: '#172233',
    cardMuted: 'rgba(23, 34, 51, 0.62)',
    cardBadgeBg: 'rgba(23, 34, 51, 0.08)',
    cardSurfaceHex: '#eef2f8',
    isLightCard: true,
  },
  {
    // Deep Steel Teal (深海青钛)
    id: 'steel-teal',
    accent: '#187c86',
    accentDark: '#4dd0de',
    accentSoft: 'rgba(24, 124, 134, 0.1)',
    accentSoftDark: 'rgba(77, 208, 222, 0.16)',
    halo: 'radial-gradient(circle, rgba(34, 128, 138, 0.34) 0%, rgba(34, 128, 138, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #2d5d66 0%, #1c3f47 52%, #0f252b 100%)',
    cardSheen: 'radial-gradient(120% 90% at 14% 8%, rgba(255, 255, 255, 0.18) 0%, rgba(255, 255, 255, 0) 58%)',
    cardRim: 'rgba(205, 245, 250, 0.22)',
    cardInk: '#f4fbfc',
    cardMuted: 'rgba(244, 251, 252, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.12)',
    cardSurfaceHex: '#2d5d66',
  },
  {
    // Cobalt Sapphire (深钴宝石蓝 — ideal for SMS / Value-Added Services & Credits)
    id: 'cobalt-sapphire',
    accent: '#2f63d8',
    accentDark: '#6ca0ff',
    accentSoft: 'rgba(47, 99, 216, 0.1)',
    accentSoftDark: 'rgba(108, 160, 255, 0.16)',
    halo: 'radial-gradient(circle, rgba(54, 102, 238, 0.36) 0%, rgba(54, 102, 238, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #3c69c8 0%, #244589 52%, #142752 100%)',
    cardSheen: 'radial-gradient(120% 90% at 14% 8%, rgba(255, 255, 255, 0.24) 0%, rgba(255, 255, 255, 0) 56%)',
    cardRim: 'rgba(215, 230, 255, 0.28)',
    cardInk: '#f8fbff',
    cardMuted: 'rgba(240, 246, 255, 0.72)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.14)',
    cardSurfaceHex: '#3c69c8',
  },
  {
    // Bronze Titanium (古铜钛灰)
    id: 'bronze-titanium',
    accent: '#9a6845',
    accentDark: '#d6a47e',
    accentSoft: 'rgba(154, 104, 69, 0.1)',
    accentSoftDark: 'rgba(214, 164, 126, 0.16)',
    halo: 'radial-gradient(circle, rgba(154, 104, 69, 0.32) 0%, rgba(154, 104, 69, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #635042 0%, #3d3129 52%, #1f1915 100%)',
    cardSheen: 'radial-gradient(120% 90% at 14% 8%, rgba(255, 235, 218, 0.18) 0%, rgba(255, 235, 218, 0) 58%)',
    cardRim: 'rgba(244, 218, 198, 0.24)',
    cardInk: '#faf6f2',
    cardMuted: 'rgba(250, 242, 235, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.12)',
    cardSurfaceHex: '#635042',
  },
  {
    // Crimson Plum (暗绛莓紫)
    id: 'crimson-plum',
    accent: '#a2416a',
    accentDark: '#e27ca8',
    accentSoft: 'rgba(162, 65, 106, 0.1)',
    accentSoftDark: 'rgba(226, 124, 168, 0.16)',
    halo: 'radial-gradient(circle, rgba(162, 65, 106, 0.32) 0%, rgba(162, 65, 106, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #64374d 0%, #3f2130 52%, #1f1018 100%)',
    cardSheen: 'radial-gradient(120% 90% at 14% 8%, rgba(255, 224, 238, 0.18) 0%, rgba(255, 224, 238, 0) 58%)',
    cardRim: 'rgba(255, 215, 234, 0.24)',
    cardInk: '#fcf6f9',
    cardMuted: 'rgba(252, 238, 245, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.12)',
    cardSurfaceHex: '#64374d',
  },
  {
    // Graphite Carbon (石墨碳黑)
    id: 'graphite-carbon',
    accent: '#386de8',
    accentDark: '#6c9bff',
    accentSoft: 'rgba(56, 109, 232, 0.09)',
    accentSoftDark: 'rgba(108, 155, 255, 0.16)',
    halo: 'radial-gradient(circle, rgba(84, 96, 118, 0.32) 0%, rgba(84, 96, 118, 0) 70%)',
    cardGradient: 'linear-gradient(135deg, #323844 0%, #1f232c 52%, #111318 100%)',
    cardSheen: 'radial-gradient(120% 90% at 14% 8%, rgba(255, 255, 255, 0.16) 0%, rgba(255, 255, 255, 0) 58%)',
    cardRim: 'rgba(255, 255, 255, 0.2)',
    cardInk: '#f8fafc',
    cardMuted: 'rgba(248, 250, 252, 0.68)',
    cardBadgeBg: 'rgba(255, 255, 255, 0.12)',
    cardSurfaceHex: '#323844',
  },
]

const PALETTE_BY_ID = new Map(METALLIC_PALETTES.map((p) => [p.id, p]))

const CREDIT_PALETTE_ORDER = [
  'frosted-silver',
  'steel-teal',
  'cobalt-sapphire',
  'bronze-titanium',
  'crimson-plum',
  'midnight-violet',
  'sovereign-gold',
  'graphite-carbon',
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
  return METALLIC_PALETTES[hash % METALLIC_PALETTES.length]!
}

function pickUniquePalette(preferredId: string | null, index: number, usedIds?: Set<string>): SpotlightAccentTheme {
  if (preferredId) {
    const preferred = PALETTE_BY_ID.get(preferredId)
    if (preferred && (!usedIds || !usedIds.has(preferred.id))) {
      usedIds?.add(preferred.id)
      return preferred
    }
  }
  const count = METALLIC_PALETTES.length
  const start = Math.abs(Math.floor(index)) % count
  if (usedIds && usedIds.size < count) {
    for (let offset = 0; offset < count; offset++) {
      const candidate = METALLIC_PALETTES[(start + offset) % count]!
      if (!usedIds.has(candidate.id)) {
        usedIds.add(candidate.id)
        return candidate
      }
    }
  }
  const fallback = METALLIC_PALETTES[start]!
  usedIds?.add(fallback.id)
  return fallback
}

/**
 * Resolves a distinct brushed-metallic bank-card theme for a specific SKU/plan.
 * Matches well-known tier semantics first (Plus -> jade, Pro 5x -> matte navy,
 * Pro 20x -> midnight violet, Pro 50x -> obsidian gold, SMS -> cobalt sapphire,
 * Credits -> dedicated metallic rotation) and guarantees uniqueness across
 * siblings when `usedIds` is supplied.
 */
export function resolveSpotlightSkuCardTheme(
  specKey: string | number | undefined,
  specLabel: string | undefined,
  index: number,
  options?: {
    group?: string
    productSlug?: string
    creditIndex?: number
    usedIds?: Set<string>
  },
): SpotlightAccentTheme {
  const token = `${String(specKey ?? '').replace(/_/g, ' ')} ${String(specLabel ?? '')}`.toLowerCase()
  const slug = String(options?.productSlug ?? '').toLowerCase()
  const isSms = /\bsms\b|接码|接碼|验证码|驗證碼/.test(`${token} ${slug}`)
  const isCredit =
    !isSms &&
    (options?.group === 'credits' ||
      /\b(?:codex|credit|credits|token|tokens|points?)\b/.test(token) ||
      /点数|點數|积分|積分/.test(token))

  let preferredId: string | null = null

  if (isSms) {
    preferredId = 'cobalt-sapphire'
  } else if (isCredit) {
    const creditPos = Math.abs(Math.floor(options?.creditIndex ?? index))
    preferredId = CREDIT_PALETTE_ORDER[creditPos % CREDIT_PALETTE_ORDER.length] ?? 'frosted-silver'
  } else if (/\bpro[\s_-]*(?:50|25)\s*[x×]\b|\b(?:ultra|max)\b/.test(token)) {
    preferredId = 'sovereign-gold'
  } else if (/\bpro[\s_-]*(?:20|10)\s*[x×]\b/.test(token)) {
    preferredId = 'midnight-violet'
  } else if (/\bpro[\s_-]*5\s*[x×]\b|\bpro\b/.test(token)) {
    preferredId = 'matte-navy'
  } else if (/\bplus\b/.test(token)) {
    preferredId = 'obsidian-jade'
  } else if (/\b(?:go|starter|basic|mini)\b/.test(token)) {
    preferredId = 'steel-teal'
  } else if (/\b(?:team|business|enterprise)\b/.test(token)) {
    preferredId = 'bronze-titanium'
  }

  return pickUniquePalette(preferredId, index, options?.usedIds)
}

export type SpotlightBillingPeriod = 'month' | 'quarter' | 'half_year' | 'year' | null

export interface SpotlightSpecDisplay {
  specTitle: string
  sublabel: string
  period: SpotlightBillingPeriod
}

/**
 * Splits a raw SKU / plan label into a punchy bank-card centerpiece title,
 * period/category sublabel, and billing period for the price suffix.
 */
export function parseSpotlightSpecDisplay(
  rawLabel: string | null | undefined,
  options?: {
    group?: string
    locale?: string
    fallbackTitle?: string
    fallbackSublabel?: string
  },
): SpotlightSpecDisplay {
  const original = String(rawLabel || '').trim()
  const locale = String(options?.locale || 'zh-CN')
  const isEn = locale.toLowerCase().startsWith('en')
  const isZhTW = locale === 'zh-TW'

  let period: SpotlightBillingPeriod = null
  let cleaned = original
  const oneMonth = original.match(/\s+(1\s*(?:[个個]月|month))$/i)

  if (oneMonth) {
    period = 'month'
    cleaned = original.slice(0, oneMonth.index).trim()
  } else if (/\b(?:12\s*m|1\s*y|yearly|annual)\b|年付|年卡|包年/i.test(cleaned)) {
    period = 'year'
    cleaned = cleaned.replace(/(?:[\s·/_-]*(?:\b(?:12\s*m|1\s*y|yearly|annual)\b|年付|年卡|包年))/gi, '').trim()
  } else if (/\b(?:6\s*m|half[\s_-]*year)\b|半年/i.test(cleaned)) {
    period = 'half_year'
    cleaned = cleaned.replace(/(?:[\s·/_-]*(?:\b(?:6\s*m|half[\s_-]*year)\b|半年))/gi, '').trim()
  } else if (/\b(?:3\s*m|quarterly)\b|季付|季卡/i.test(cleaned)) {
    period = 'quarter'
    cleaned = cleaned.replace(/(?:[\s·/_-]*(?:\b(?:3\s*m|quarterly)\b|季付|季卡))/gi, '').trim()
  } else if (/\b(?:1\s*m|monthly)\b|月付|月卡|包月|\/\s*月/i.test(cleaned)) {
    period = 'month'
    cleaned = cleaned.replace(/(?:[\s·/_-]*(?:\b(?:1\s*m|monthly)\b|月付|月卡|包月|\/\s*月))/gi, '').trim()
  }

  // Convert tier multipliers like "Pro 5x" -> "Pro 5×" for refined card typography
  cleaned = cleaned.replace(/(\d+)\s*x\b/gi, '$1×').replace(/\s+/g, ' ').trim()

  const isSms = /\bsms\b|接码|接碼|验证码|驗證碼/i.test(original)
  const isCredit =
    !isSms &&
    (options?.group === 'credits' ||
      /\b(?:codex|credit|credits|points?)\b|点数|點數/i.test(original))

  let sublabel = ''
  if (period === 'month') sublabel = oneMonth?.[1] || 'Monthly'
  else if (period === 'quarter') sublabel = isEn ? 'Quarterly' : (isZhTW ? '季度方案' : '季度方案')
  else if (period === 'half_year') sublabel = isEn ? '6 Months' : '6 Months'
  else if (period === 'year') sublabel = 'Yearly'
  else if (isCredit) sublabel = isEn ? 'Credits' : (isZhTW ? '點數兌換' : '点数兑换')
  else sublabel = String(options?.fallbackSublabel || '').trim()

  return {
    specTitle: cleaned || original || String(options?.fallbackTitle || '').trim(),
    sublabel,
    period: isCredit ? null : period,
  }
}

const CURRENCY_SYMBOLS: Record<string, string> = {
  CNY: '¥',
  RMB: '¥',
  JPY: '¥',
  USD: '$',
  EUR: '€',
  GBP: '£',
  HKD: 'HK$',
  TWD: 'NT$',
}

/**
 * Formats a concise bank-card price string like "¥679 / 月" or "$20 / mo",
 * dropping trailing ".00" on whole numbers while keeping fractional cents.
 */
export function formatSpotlightCardPrice(
  amount: unknown,
  currency: string | null | undefined,
  period: SpotlightBillingPeriod = null,
  locale = 'zh-CN',
): string {
  if (amount === null || amount === undefined || amount === '') return ''
  const num = Number(amount)
  if (!Number.isFinite(num)) return ''

  const formattedNum = Number.isInteger(num) ? String(num) : num.toFixed(2)
  const cur = String(currency || 'CNY').trim().toUpperCase()
  const symbol = CURRENCY_SYMBOLS[cur]
  const basePrice = symbol ? `${symbol}${formattedNum}` : `${formattedNum} ${cur}`

  if (!period) return basePrice

  const isEn = locale.toLowerCase().startsWith('en')
  const suffixMap: Record<Exclude<SpotlightBillingPeriod, null>, string> = isEn
    ? { month: ' / mo', quarter: ' / qtr', half_year: ' / 6m', year: ' / yr' }
    : { month: ' / 月', quarter: ' / 季', half_year: ' / 半年', year: ' / 年' }

  return `${basePrice}${suffixMap[period]}`
}

export interface SpotlightSkuSlide {
  key: string
  specTitle: string
  sublabel: string
  period: SpotlightBillingPeriod
  dotLabel: string
  available: boolean
  accent: SpotlightAccentTheme
  skuId?: number
  planValue?: string
  group?: string
  groupLabel?: string
}

export interface BuildSpotlightSkuSlidesInput {
  isDirectOrHosted: boolean
  directSpecs: DirectSkuSpecOption[]
  activeSkus: any[]
  productTitle: string
  productSlug?: string
  fallbackSublabel?: string
  defaultSkuFallback?: string
  locale: string
  skuDisplayText: (sku: any) => string
  isSkuPurchasable: (sku: any) => boolean
  formatCreditLabel?: (label: string) => string
  groupLabels?: { subscriptions?: string; credits?: string }
}

/**
 * Builds the ordered list of bank-card SKU slides for the left showcase stage,
 * ensuring every slide gets a distinct metallic finish and mirrors the order
 * of the right-hand plan/SKU selector.
 */
export function buildSpotlightSkuSlides(input: BuildSpotlightSkuSlidesInput): SpotlightSkuSlide[] {
  const usedIds = new Set<string>()
  const productSlug = input.productSlug || ''
  const productTitle = String(input.productTitle || '').trim()
  const fallbackSublabel = String(input.fallbackSublabel || '').trim()

  if (input.isDirectOrHosted && input.directSpecs.length > 0) {
    const subscriptions: DirectSkuSpecOption[] = []
    const credits: DirectSkuSpecOption[] = []
    for (const plan of input.directSpecs) {
      const isCredit = isDirectCreditPlanOption(plan)
      if (isCredit) credits.push({ ...plan, group: 'credits' })
      else subscriptions.push({ ...plan, group: 'subscriptions' })
    }
    const ordered = [...subscriptions, ...credits]
    let creditIdx = 0
    return ordered.map((plan, index) => {
      const isCredit = plan.group === 'credits'
      const rawLabel = isCredit && !plan.defaultLabel && input.formatCreditLabel
        ? input.formatCreditLabel(plan.label)
        : plan.label
      const sourceLabel = plan.defaultLabel || rawLabel
      const parsed = parseSpotlightSpecDisplay(sourceLabel, {
        group: plan.group,
        locale: input.locale,
        fallbackTitle: productTitle,
        fallbackSublabel,
      })
      // A custom name can omit the billing period. Keep it tied to the original plan.
      if (plan.defaultLabel) {
        const suffix = ' ' + parsed.sublabel
        parsed.specTitle = parsed.period && rawLabel.endsWith(suffix)
          ? rawLabel.slice(0, -suffix.length).trim()
          : rawLabel
      }
      const accent = resolveSpotlightSkuCardTheme(plan.value, sourceLabel, index, {
        group: plan.group,
        productSlug,
        creditIndex: isCredit ? creditIdx++ : undefined,
        usedIds,
      })
      return {
        key: plan.value,
        planValue: plan.value,
        specTitle: parsed.specTitle,
        sublabel: parsed.sublabel,
        period: parsed.period,
        dotLabel: rawLabel,
        available: true,
        accent,
        group: plan.group,
        groupLabel: isCredit
          ? input.groupLabels?.credits || ''
          : input.groupLabels?.subscriptions || '',
      }
    })
  }

  if (input.activeSkus.length > 0) {
    const isSingle = input.activeSkus.length === 1
    return input.activeSkus.map((sku: any, index: number) => {
      const rawSkuText = String(input.skuDisplayText(sku) || '').trim()
      const useProductTitle =
        isSingle &&
        (!rawSkuText || (input.defaultSkuFallback && rawSkuText === input.defaultSkuFallback))
      const displaySource = useProductTitle ? productTitle : rawSkuText
      const parsed = parseSpotlightSpecDisplay(displaySource, {
        locale: input.locale,
        fallbackTitle: productTitle,
        fallbackSublabel,
      })
      const accent = resolveSpotlightSkuCardTheme(sku?.sku_code || sku?.id, rawSkuText || productTitle, index, {
        productSlug,
        usedIds,
      })
      const skuId = Number(sku?.id || 0)
      return {
        key: String(skuId || index),
        skuId,
        specTitle: parsed.specTitle,
        sublabel: parsed.sublabel,
        period: parsed.period,
        dotLabel: rawSkuText || productTitle,
        available: input.isSkuPurchasable(sku),
        accent,
      }
    })
  }

  const parsed = parseSpotlightSpecDisplay(productTitle, {
    locale: input.locale,
    fallbackTitle: productTitle,
    fallbackSublabel,
  })
  return [
    {
      key: productSlug || 'default',
      specTitle: parsed.specTitle || productTitle,
      sublabel: parsed.sublabel,
      period: parsed.period,
      dotLabel: productTitle,
      available: true,
      accent: resolveSpotlightSkuCardTheme(productSlug, productTitle, 0, { productSlug, usedIds }),
    },
  ]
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

/**
 * Extracts the target product slug for the Spotlight showcase from either the
 * standard `/products/:slug` route param or the legacy `/?product=<slug>` query.
 * Ignores `:slug` params from unrelated routes such as `/categories/:slug`.
 */
export function resolveSpotlightRouteSlug(
  routeName: unknown,
  paramsSlug: unknown,
  queryProduct: unknown,
): string {
  if (routeName === 'product-detail') {
    const rawParam = Array.isArray(paramsSlug) ? paramsSlug[0] : paramsSlug
    const normalizedParam = String(rawParam || '').trim()
    if (normalizedParam) return normalizedParam
  }
  if (routeName === 'home' || routeName === 'product-detail') {
    const rawQuery = Array.isArray(queryProduct) ? queryProduct[0] : queryProduct
    const normalizedQuery = String(rawQuery || '').trim()
    if (normalizedQuery) return normalizedQuery
  }
  return ''
}

export function matchSpotlightTutorial(
  productSlug: string, categorySlug: string | undefined, ...sources: unknown[]
) {
  const key = (value?: string) => String(value || '').trim().toLowerCase()
  for (const source of sources) {
    if (!Array.isArray(source)) continue
    const links = source.filter((link) => /^[a-z0-9][a-z0-9-]{0,79}$/i.test(key(link?.tutorial_slug)))
    const hit = links.find((link) => key(productSlug) && key(link.product_slug) === key(productSlug)) ||
      links.find((link) => key(categorySlug) && key(link.category_slug) === key(categorySlug))
    if (hit) return hit
  }
  return null
}

export function resolveSpotlightPanel(
  requested: SpotlightDetailPanelTab | null, available: SpotlightDetailPanelTab[],
) {
  return requested && available.includes(requested) ? requested : available[0] ?? null
}

export type SpotlightDetailPanelTab = 'details' | 'tutorial' | 'guides'

/**
 * Parses the `?panel=` query parameter used to deep-link directly into the
 * progressive-disclosure product detail drawer.
 */
export function parseSpotlightPanelParam(raw: unknown): SpotlightDetailPanelTab | null {
  const first = Array.isArray(raw) ? raw[0] : raw
  const normalized = String(first || '').trim().toLowerCase()
  if (normalized === 'details' || normalized === 'tutorial' || normalized === 'guides') {
    return normalized
  }
  return null
}

/**
 * Builds the canonical `/products/<slug>` navigation target while preserving
 * unrelated query parameters (e.g. `template`, `aff`), dropping the legacy
 * `product` query key, and clearing per-product `sku` / `panel` params when
 * switching across products.
 */
export function buildSpotlightProductRoute(
  slug: string,
  currentQuery?: Record<string, unknown> | null,
  options?: { preserveSku?: boolean; preservePanel?: boolean },
): { path: string; query: Record<string, any> } {
  const normalized = String(slug || '').trim()
  const preserveSku = Boolean(options?.preserveSku)
  const preservePanel = Boolean(options?.preservePanel)
  const nextQuery: Record<string, any> = {}
  if (currentQuery && typeof currentQuery === 'object') {
    for (const [key, value] of Object.entries(currentQuery)) {
      if (
        (!['template', 'aff', 'sku', 'panel'].includes(key) && !key.startsWith('utm_')) ||
        (!preserveSku && key === 'sku') ||
        (!preservePanel && key === 'panel') ||
        value === undefined
      ) {
        continue
      }
      nextQuery[key] = value
    }
  }
  return {
    path: normalized ? `/products/${encodeURIComponent(normalized)}` : '/',
    query: nextQuery,
  }
}

/**
 * Reorders products so admin-pinned slugs appear first (preserving pin order),
 * then keeps catalog order within in-stock and sold-out items.
 */
export function orderSpotlightProducts<T extends { slug?: string; stock_status?: string }>(
  products: readonly T[],
  pinnedSlugs?: readonly string[] | null,
): T[] {
  if (!Array.isArray(products) || products.length === 0) return []
  const rank = new Map<string, number>()
  const pins = Array.isArray(pinnedSlugs) ? pinnedSlugs : []
  pins.forEach((raw, idx) => {
    const key = String(raw || '').trim().toLowerCase()
    if (key && !rank.has(key)) rank.set(key, idx)
  })

  const pinned: Array<{ item: T; order: number }> = []
  const rest: T[] = []
  for (const item of products) {
    const key = String(item?.slug || '').trim().toLowerCase()
    const pos = rank.get(key)
    if (pos !== undefined) pinned.push({ item, order: pos })
    else rest.push(item)
  }
  pinned.sort((a, b) => a.order - b.order)
  rest.sort((a, b) => Number(a.stock_status === 'out_of_stock') - Number(b.stock_status === 'out_of_stock'))
  return [...pinned.map((entry) => entry.item), ...rest]
}

/**
 * Hides 0-product categories from storefront filters while keeping any
 * explicitly visited category slug visible so direct links never lose context.
 */
export function filterVisibleSpotlightCategories<T extends { id?: number | string; slug?: string }>(
  categories: readonly T[],
  countsById: Record<number, number>,
  options?: { hideEmpty?: boolean; activeSlug?: string },
): T[] {
  if (!Array.isArray(categories) || categories.length === 0) return []
  if (options?.hideEmpty === false) return categories.slice()
  const activeKey = String(options?.activeSlug || '').trim().toLowerCase()
  return categories.filter((cat) => {
    const id = Number(cat?.id || 0)
    const slug = String(cat?.slug || '').trim().toLowerCase()
    if (activeKey && slug === activeKey) return true
    return (countsById[id] || 0) > 0
  })
}

function normalizePlainText(raw: string | null | undefined): string {
  return String(raw || '')
    .replace(/<[^>]+>/g, ' ')
    .replace(/\s+/g, ' ')
    .trim()
    .toLowerCase()
}

/**
 * Determines whether the product has genuinely expandable details beyond the
 * single-line subtitle already shown on the buy card.
 */
export function hasExpandableSpotlightNotes(input: {
  sanitizedContent?: string | null
  description?: string | null
  subtitle?: string | null
}): boolean {
  const sub = normalizePlainText(input.subtitle)
  if (/<(?:img|video|audio|table|a)\b/i.test(input.sanitizedContent || '')) return true
  const contentText = normalizePlainText(input.sanitizedContent)
  if (contentText && contentText !== sub) return true
  const descText = normalizePlainText(input.description)
  if (descText && descText !== sub) return true
  return false
}

export interface SpotlightBuyCardVisibility {
  showStandardSkuSelector: boolean
  showQuantityStepper: boolean
  showStockPill: boolean
}

/**
 * Zero-clutter visibility rules for SpotlightBuyCard:
 * - Single-SKU non-direct products hide the redundant "Default SKU" radio card.
 * - Fixed-quantity (direct or max <= min) products hide the disabled stepper.
 * - Stock badges appear once at the top only when low_stock or out_of_stock.
 */
export function resolveSpotlightBuyCardVisibility(input: {
  isDirect: boolean
  isHostedRecharge: boolean
  activeSkuCount: number
  quantityMin: number
  quantityLimit: number | null
  stockStatus?: string | null
}): SpotlightBuyCardVisibility {
  const singleItemDirect = input.isDirect || input.isHostedRecharge
  const showStandardSkuSelector = !singleItemDirect && input.activeSkuCount > 1
  const canVaryQuantity = input.quantityLimit === null || input.quantityLimit > input.quantityMin
  const showQuantityStepper = !singleItemDirect && input.activeSkuCount > 0 && canVaryQuantity
  const status = String(input.stockStatus || '').trim().toLowerCase()
  const showStockPill = status === 'out_of_stock' || status === 'low_stock'
  return { showStandardSkuSelector, showQuantityStepper, showStockPill }
}

export type SpotlightStageFooterMode = 'flip' | 'slide' | 'stacked'
export type SpotlightStageFooterFlipEffect = 'flip_up' | 'flip_down' | 'flip_card'
export type SpotlightStageFooterSlideEffect = 'slide_up' | 'slide_down' | 'slide_fade'

export interface SpotlightStageFooterConfig {
  mode?: SpotlightStageFooterMode | string
  interval_seconds?: number
  flip_effect?: SpotlightStageFooterFlipEffect | string
  slide_effect?: SpotlightStageFooterSlideEffect | string
}

export interface ResolvedSpotlightStageFooterConfig {
  mode: SpotlightStageFooterMode
  intervalMs: number
  flipEffect: SpotlightStageFooterFlipEffect
  slideEffect: SpotlightStageFooterSlideEffect
}

export function normalizeSpotlightStageFooterConfig(
  raw?: SpotlightStageFooterConfig | null,
): ResolvedSpotlightStageFooterConfig {
  const rawMode = String(raw?.mode || '').trim().toLowerCase()
  const mode: SpotlightStageFooterMode =
    rawMode === 'slide' || rawMode === 'stacked' || rawMode === 'flip' ? rawMode : 'flip'

  const rawSeconds = Math.round(Number(raw?.interval_seconds))
  const intervalSeconds =
    Number.isFinite(rawSeconds) && rawSeconds > 0
      ? Math.min(30, Math.max(1, rawSeconds))
      : 3

  const rawFlip = String(raw?.flip_effect || '').trim().toLowerCase()
  const flipEffect: SpotlightStageFooterFlipEffect =
    rawFlip === 'flip_down' || rawFlip === 'flip_card' || rawFlip === 'flip_up'
      ? rawFlip
      : 'flip_up'

  const rawSlide = String(raw?.slide_effect || '').trim().toLowerCase()
  const slideEffect: SpotlightStageFooterSlideEffect =
    rawSlide === 'slide_down' || rawSlide === 'slide_fade' || rawSlide === 'slide_up'
      ? rawSlide
      : 'slide_up'

  return {
    mode,
    intervalMs: intervalSeconds * 1000,
    flipEffect,
    slideEffect,
  }
}

export type SpotlightMobileCardTransition =
  | 'droplet_tension'
  | 'droplet_ripple'
  | 'droplet_gooey'
  | 'standard'

export function normalizeSpotlightMobileCardTransition(
  raw?: string | null,
): SpotlightMobileCardTransition {
  const value = String(raw || '').trim().toLowerCase()
  if (
    value === 'droplet_tension' ||
    value === 'droplet_ripple' ||
    value === 'droplet_gooey' ||
    value === 'standard'
  ) {
    return value
  }
  return 'droplet_tension'
}

export interface SpotlightStagePagination {
  groupLabel: string
  positionInGroup: number
  groupSize: number
  dots: Array<{
    key: string
    label: string
    slideIndex: number
    active: boolean
    available: boolean
  }>
}

/**
 * Computes compact, grouped pagination for the bank-card stage so products with
 * many SKUs (e.g. 4 subscriptions + 6 credits) display crisp per-group indicators
 * instead of 10 undifferentiated dots.
 */
export function buildSpotlightStagePagination(
  slides: readonly SpotlightSkuSlide[],
  activeIndex: number,
  fallbackGroupLabel = '',
): SpotlightStagePagination {
  if (!Array.isArray(slides) || slides.length === 0) {
    return { groupLabel: fallbackGroupLabel, positionInGroup: 0, groupSize: 0, dots: [] }
  }
  const safeIdx = Math.max(0, Math.min(slides.length - 1, activeIndex))
  const activeSlide = slides[safeIdx]!
  const hasMultipleGroups = new Set(slides.map((s) => s.group || '')).size > 1
  const shouldGroup = slides.length > 5 && hasMultipleGroups

  const entries = slides
    .map((slide, slideIndex) => ({ slide, slideIndex }))
    .filter(({ slide }) => !shouldGroup || (slide.group || '') === (activeSlide.group || ''))

  const posInGroup = Math.max(1, entries.findIndex((e) => e.slideIndex === safeIdx) + 1)

  return {
    groupLabel: activeSlide.groupLabel || fallbackGroupLabel,
    positionInGroup: posInGroup,
    groupSize: entries.length,
    dots: entries.map(({ slide, slideIndex }) => ({
      key: slide.key,
      label: slide.dotLabel,
      slideIndex,
      active: slideIndex === safeIdx,
      available: slide.available,
    })),
  }
}

export function spotlightLineTotal(amount: unknown, quantity: number): string {
  const cents = amountToCents(amount)
  if (cents === null || !Number.isSafeInteger(quantity) || quantity < 1 || !Number.isSafeInteger(cents * quantity)) return '-'
  return centsToAmount(cents * quantity)
}

export function spotlightStartingPrice(product: any) {
  const rows = Array.isArray(product?.skus) ? product.skus.filter((sku: any) => sku?.is_active) : []
  const prices = rows.map((sku: any) => amountToCents(sku.price_amount))
    .filter((n: number | null): n is number => n !== null && n >= 0)
  return {
    price: prices.length ? centsToAmount(Math.min(...prices)) : product?.price_amount ?? 0,
    hasMultiple: rows.length > 1,
  }
}
