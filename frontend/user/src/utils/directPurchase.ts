import type { CartItem } from '../stores/cart'
import { amountToCents } from './money.ts'

export const GPT_DIRECT = 'gpt_direct'
export const HOSTED_RECHARGE = 'hosted_recharge'
export const UNKNOWN_DIRECT_SKU_REGION = '__unknown__'

export interface DirectSkuRegionOption {
  value: string
  label: string
}

export type DirectSkuSpecGroup = 'subscriptions' | 'credits'

export interface DirectSkuSpecOption {
  value: string
  label: string
  group?: DirectSkuSpecGroup
}

export interface HostedSkuChoice {
  id: number
  label: string
  price: string
  available: boolean
  selected: boolean
  lowest?: boolean
}

// Older checkout drafts and storefront APIs used a provider-prefixed value.
export const isDirectFulfillmentType = (type: unknown): boolean =>
  typeof type === 'string' && (type === GPT_DIRECT || type.endsWith(`_${GPT_DIRECT}`))

export const isHostedRechargeType = (type: unknown): boolean =>
  typeof type === 'string' && (type === HOSTED_RECHARGE || type === 'quefa_hosted')

export const isSingleItemDirectType = (type: unknown): boolean =>
  isDirectFulfillmentType(type) || isHostedRechargeType(type)

export const getDirectSkuRegion = (sku?: {
  spec_values?: Record<string, unknown> | null
} | null): string => {
  const raw = typeof sku?.spec_values?.country === 'string' ? sku.spec_values.country.trim().toUpperCase() : ''
  return raw || UNKNOWN_DIRECT_SKU_REGION
}

type HostedRechargeSkuLike = {
  id?: unknown
  sku_code?: unknown
  price_amount?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
  sort_order?: number | string | null
  spec_values?: Record<string, unknown> | null
}

const getHostedProductCode = (sku?: HostedRechargeSkuLike | null): string => {
  const fromSpec = typeof sku?.spec_values?.product_code === 'string' ? sku.spec_values.product_code.trim() : ''
  if (fromSpec) return fromSpec.toLowerCase()
  return typeof sku?.sku_code === 'string' ? sku.sku_code.trim().toLowerCase() : ''
}

const hostedCodeWithoutPrefix = (code: string) =>
  code.replace(/^(?:chatgpt|gpt)[_-]+/, '').replace(/-/g, '_')

// Quefa appends the compact marker after the actual tier (e.g. pro_20x_pro20x).
const hostedChannel2Suffix = /^(plus|go|pro(?:_?\d+x)?)_pro20x(?=_|$)/

export const isHostedChannel2Sku = (sku?: HostedRechargeSkuLike | null): boolean => {
  const code = getHostedProductCode(sku)
  if (hostedChannel2Suffix.test(hostedCodeWithoutPrefix(code))) return true
  const mode = typeof sku?.spec_values?.fulfillment_mode === 'string' ? sku.spec_values.fulfillment_mode.trim().toLowerCase() : ''
  const region = getDirectSkuRegion(sku)
  return mode === 'direct' && region === 'PH' && !code.includes('codex')
}

const UNKNOWN_HOSTED_PLAN = '__unknown__'

export const getHostedRechargeSkuPlan = (sku: HostedRechargeSkuLike): string => {
  const storedPlan = typeof sku.spec_values?.plan === 'string'
    ? sku.spec_values.plan.trim().toLowerCase().replace(/[\s_-]+/g, '_')
    : ''
  const country = getDirectSkuRegion(sku).toLowerCase()
  const regionTokens = ['ph', 'philippines', 'eg', 'egypt', 'us', country]
  const plan = storedPlan || hostedCodeWithoutPrefix(getHostedProductCode(sku))
    .split('_')
    .filter(part => part && !regionTokens.includes(part) && !/^(cdk|auto|recharge|direct|hosted|(?:channel|ch)\d+)$/.test(part))
    .join('_')
  return plan.replace(hostedChannel2Suffix, '$1').replace(/^pro_?(\d+x)(?=_|$)/, 'pro_$1') || UNKNOWN_HOSTED_PLAN
}

export interface HostedRechargeSkuPlanOptions {
  getPriceCents?: (sku: HostedRechargeSkuLike) => number | null
  manualSort?: boolean
}

const normalizeSkuSortOrder = (value: unknown): number => {
  const parsed = Number(value ?? 0)
  return Number.isFinite(parsed) ? parsed : 0
}

export const buildHostedRechargeSkuPlans = (
  skus: readonly HostedRechargeSkuLike[],
  unknownLabel: string,
  options?: HostedRechargeSkuPlanOptions,
): DirectSkuSpecOption[] => {
  const resolvePrice = options?.getPriceCents ?? ((sku: HostedRechargeSkuLike) => amountToCents(sku.price_amount))
  const manualSort = Boolean(options?.manualSort)
  const entries = new Map<string, {
    value: string
    label: string
    group: DirectSkuSpecGroup
    index: number
    hasAvailable: boolean
    minAvailablePrice: number
    minAnyPrice: number
    maxSortOrder: number
  }>()
  let nextIndex = 0
  for (const sku of skus) {
    const plan = getHostedRechargeSkuPlan(sku)
    const available = isDirectSkuAvailable(sku)
    const cents = resolvePrice(sku)
    const price = cents !== null && cents >= 0 ? cents : Number.POSITIVE_INFINITY
    const sortOrder = normalizeSkuSortOrder(sku.sort_order)
    const group: DirectSkuSpecGroup = isDirectCreditSku(sku, plan) ? 'credits' : 'subscriptions'
    const existing = entries.get(plan)
    if (existing) {
      if (group === 'credits') existing.group = 'credits'
      if (available) {
        existing.hasAvailable = true
        if (price < existing.minAvailablePrice) existing.minAvailablePrice = price
      }
      if (price < existing.minAnyPrice) existing.minAnyPrice = price
      if (sortOrder > existing.maxSortOrder) existing.maxSortOrder = sortOrder
    } else {
      const label = plan === UNKNOWN_HOSTED_PLAN
        ? unknownLabel
        : plan.replace(/[_-]+/g, ' ')
          .replace(/([a-z])(\d+x\b)/gi, '$1 $2')
          .replace(/\b(\d+[my]|[a-z])/gi, token => token.toUpperCase())
      entries.set(plan, {
        value: plan,
        label,
        group,
        index: nextIndex++,
        hasAvailable: available,
        minAvailablePrice: available ? price : Number.POSITIVE_INFINITY,
        minAnyPrice: price,
        maxSortOrder: sortOrder,
      })
    }
  }
  return Array.from(entries.values())
    .sort((a, b) => {
      if (manualSort) {
        const orderDiff = b.maxSortOrder - a.maxSortOrder
        if (orderDiff) return orderDiff
      }
      const groupDiff = (a.group === 'credits' ? 1 : 0) - (b.group === 'credits' ? 1 : 0)
      if (groupDiff !== 0) return groupDiff
      const availDiff = (a.hasAvailable ? 0 : 1) - (b.hasAvailable ? 0 : 1)
      if (availDiff !== 0) return availDiff
      const priceA = a.hasAvailable ? a.minAvailablePrice : a.minAnyPrice
      const priceB = b.hasAvailable ? b.minAvailablePrice : b.minAnyPrice
      if (priceA !== priceB) return priceA - priceB
      return a.index - b.index
    })
    .map(({ value, label }) => ({ value, label }))
}

export const formatDirectSkuRegionLabel = (
  region: string,
  locale: string,
  unknownLabel: string,
): string => {
  if (!region || region === UNKNOWN_DIRECT_SKU_REGION) return unknownLabel
  if (!/^[A-Z]{2}$/.test(region)) return region
  try {
    return new Intl.DisplayNames([locale], { type: 'region' }).of(region) || region
  } catch {
    return region
  }
}

export const buildDirectSkuRegions = (
  skus: readonly { spec_values?: Record<string, unknown> | null }[],
  locale: string,
  unknownLabel: string,
): DirectSkuRegionOption[] => {
  const regions = new Set(skus.map((sku) => getDirectSkuRegion(sku)))
  return Array.from(regions, (region) => ({
    value: region,
    label: formatDirectSkuRegionLabel(region, locale, unknownLabel),
  }))
}

export const filterDirectSkusByRegion = <T extends { spec_values?: Record<string, unknown> | null }>(
  skus: readonly T[],
  region: string,
): T[] => skus.filter((sku) => getDirectSkuRegion(sku) === region)

const directCreditTokenPattern = /(?:^|[_\-\s])(?:codex|credits?)(?:[_\-\s]|\d|$)/i
const directCreditLabelPattern = /(?:^|[_\-\s])(?:codex|credits?)(?:[_\-\s]|\d|$)|点数|點數/i

export const isDirectCreditSku = (
  sku?: { sku_code?: unknown; spec_values?: Record<string, unknown> | null } | null,
  label?: string,
): boolean => {
  const plan = typeof sku?.spec_values?.plan === 'string' ? sku.spec_values.plan.trim() : ''
  if (plan) return directCreditTokenPattern.test(plan)
  const code = typeof sku?.sku_code === 'string' ? sku.sku_code.trim() : ''
  if (code && directCreditTokenPattern.test(code)) return true
  return Boolean(label && directCreditLabelPattern.test(label.trim()))
}

export const formatDirectCreditPlanLabel = (label: string): string => {
  const trimmed = label.trim()
  const stripped = trimmed
    .replace(/^codex(?:\s*(?:点数|點數|credits?))?(?:\s+|$)/i, '')
    .replace(/^credits?[_\-\s]*(?=\d)/i, '')
    .trim()
  return stripped || trimmed
}

export const buildDirectSkuSpecs = <T extends {
  id?: unknown
  sku_code?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
  price_amount?: unknown
  sort_order?: number | string | null
  spec_values?: Record<string, unknown> | null
}>(
  skus: readonly T[],
  getSpecName: (sku: T) => string,
  getPriceCents?: (sku: T) => number | null,
  manualSort = false,
): DirectSkuSpecOption[] => {
  const resolvePrice = getPriceCents ?? ((sku: T) => amountToCents(sku.price_amount))
  const entries = new Map<string, {
    value: string
    label: string
    group: DirectSkuSpecGroup
    index: number
    hasAvailable: boolean
    minAvailablePrice: number
    minAnyPrice: number
    maxSortOrder: number
  }>()

  let nextIndex = 0
  for (const sku of skus) {
    const label = getSpecName(sku).trim()
    if (!label) continue
    const available = isDirectSkuAvailable(sku)
    const cents = resolvePrice(sku)
    const price = cents !== null && cents >= 0 ? cents : Number.POSITIVE_INFINITY
    const sortOrder = normalizeSkuSortOrder(sku.sort_order)
    const group: DirectSkuSpecGroup = isDirectCreditSku(sku, label) ? 'credits' : 'subscriptions'
    const existing = entries.get(label)
    if (existing) {
      if (group === 'credits') existing.group = 'credits'
      if (available) {
        existing.hasAvailable = true
        if (price < existing.minAvailablePrice) existing.minAvailablePrice = price
      }
      if (price < existing.minAnyPrice) existing.minAnyPrice = price
      if (sortOrder > existing.maxSortOrder) existing.maxSortOrder = sortOrder
    } else {
      entries.set(label, {
        value: label,
        label,
        group,
        index: nextIndex++,
        hasAvailable: available,
        minAvailablePrice: available ? price : Number.POSITIVE_INFINITY,
        minAnyPrice: price,
        maxSortOrder: sortOrder,
      })
    }
  }

  return Array.from(entries.values())
    .sort((a, b) => {
      if (manualSort) {
        const orderDiff = b.maxSortOrder - a.maxSortOrder
        if (orderDiff) return orderDiff
      }
      const groupDiff = (a.group === 'credits' ? 1 : 0) - (b.group === 'credits' ? 1 : 0)
      if (groupDiff !== 0) return groupDiff
      const availDiff = (a.hasAvailable ? 0 : 1) - (b.hasAvailable ? 0 : 1)
      if (availDiff !== 0) return availDiff
      const priceA = a.hasAvailable ? a.minAvailablePrice : a.minAnyPrice
      const priceB = b.hasAvailable ? b.minAvailablePrice : b.minAnyPrice
      if (priceA !== priceB) return priceA - priceB
      return a.index - b.index
    })
    .map(({ value, label, group }) => ({ value, label, group }))
}

export const filterDirectSkusBySpec = <T>(
  skus: readonly T[],
  specName: string,
  getSpecName: (sku: T) => string,
): T[] => {
  const target = specName.trim()
  return skus.filter((sku) => getSpecName(sku).trim() === target)
}

export const sortDirectSkusByPrice = <T extends {
  id?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
  price_amount?: unknown
  sort_order?: number | string | null
}>(
  skus: readonly T[],
  getPriceCents?: (sku: T) => number | null,
  manualSort = false,
): T[] => {
  const resolvePrice = getPriceCents ?? ((sku: T) => amountToCents(sku.price_amount))
  return skus
    .map((sku, index) => {
      const cents = resolvePrice(sku)
      return {
        sku,
        index,
        available: isDirectSkuAvailable(sku) ? 0 : 1,
        sortOrder: normalizeSkuSortOrder(sku.sort_order),
        price: cents !== null && cents >= 0 ? cents : Number.POSITIVE_INFINITY,
      }
    })
    .sort((a, b) => {
      if (a.available !== b.available) return a.available - b.available
      if (manualSort && b.sortOrder !== a.sortOrder) return b.sortOrder - a.sortOrder
      if (a.price !== b.price) return a.price - b.price
      return a.index - b.index
    })
    .map((entry) => entry.sku)
}

export const resolveDirectSkuIdForSpec = <T extends {
  id?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
  price_amount?: unknown
  sort_order?: number | string | null
}>(
  skus: readonly T[],
  specName: string,
  options: {
    getSpecName: (sku: T) => string
    getPriceCents?: (sku: T) => number | null
    normalizeId: (id: unknown) => number
    manualSort?: boolean
  },
): number => {
  const inSpec = filterDirectSkusBySpec(skus, specName, options.getSpecName)
  if (inSpec.length === 0) return 0
  const sorted = sortDirectSkusByPrice(inSpec, options.getPriceCents, Boolean(options.manualSort))
  return options.normalizeId(sorted[0]?.id)
}

const isPositiveSkuId = (id: unknown): id is number =>
  typeof id === 'number' && Number.isSafeInteger(id) && id > 0

export const isDirectSkuAvailable = (sku?: {
  id?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
} | null) => Boolean(sku?.is_active && isPositiveSkuId(sku.id) && !sku.is_sold_out && sku.stock_status === 'in_stock')

export const resolveDirectSkuIdForRegion = <T extends {
  id?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
  spec_values?: Record<string, unknown> | null
}>(
  skus: readonly T[],
  region: string,
  normalizeId: (id: unknown) => number,
): number => {
  const inRegion = filterDirectSkusByRegion(skus, region)
  if (inRegion.length === 0) return 0
  const firstAvailable = inRegion.find((sku) => isDirectSkuAvailable(sku))
  return normalizeId((firstAvailable ?? inRegion[0])?.id)
}

export const findLowestPriceDirectSkuIds = <T extends {
  id?: unknown
  is_active?: boolean
  is_sold_out?: boolean
  stock_status?: string
  price_amount?: unknown
  spec_values?: Record<string, unknown> | null
}>(
  skus: readonly T[],
  options: {
    getSpecName: (sku: T) => string
    getPriceCents?: (sku: T) => number | null
    normalizeId: (id: unknown) => number
  },
): Set<number> => {
  const groups = new Map<string, Array<{ id: number; region: string; priceCents: number }>>()
  const resolvePrice = options.getPriceCents ?? ((sku: T) => amountToCents(sku.price_amount))
  for (const sku of skus) {
    if (!isDirectSkuAvailable(sku)) continue
    const id = options.normalizeId(sku.id)
    if (id <= 0) continue
    const specName = options.getSpecName(sku).trim()
    if (!specName) continue
    const priceCents = resolvePrice(sku)
    if (priceCents === null || priceCents < 0) continue
    const region = getDirectSkuRegion(sku)
    const bucket = groups.get(specName)
    if (bucket) {
      bucket.push({ id, region, priceCents })
    } else {
      groups.set(specName, [{ id, region, priceCents }])
    }
  }

  const lowestIds = new Set<number>()
  for (const entries of groups.values()) {
    const regions = new Set(entries.map((entry) => entry.region))
    if (regions.size < 2) continue
    let minPrice = Number.POSITIVE_INFINITY
    let maxPrice = Number.NEGATIVE_INFINITY
    for (const entry of entries) {
      if (entry.priceCents < minPrice) minPrice = entry.priceCents
      if (entry.priceCents > maxPrice) maxPrice = entry.priceCents
    }
    if (minPrice >= maxPrice) continue
    for (const entry of entries) {
      if (entry.priceCents === minPrice) {
        lowestIds.add(entry.id)
      }
    }
  }
  return lowestIds
}

export const directCheckoutRestriction = (
  items: readonly Pick<CartItem, 'fulfillmentType' | 'skuId' | 'quantity' | 'purchaseType'>[],
  buyNow: boolean,
  authenticated: boolean,
  reseller: boolean,
) => {
  const direct = items.find((item) => isSingleItemDirectType(item.fulfillmentType))
  if (!direct) return ''
  if (!buyNow || reseller || items.length !== 1 || !isPositiveSkuId(direct.skuId) || direct.quantity !== 1) {
    return 'directPurchase.checkoutRestricted'
  }
  if (authenticated || direct.purchaseType === 'guest') {
    return ''
  }
  return 'directPurchase.loginRequired'
}
