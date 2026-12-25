import type { CartItem } from '../stores/cart'
import { amountToCents } from './money.ts'
import {
  formatHostedPlanLabel,
  getDirectSkuRegion,
  getHostedRechargeSkuPlan,
  hostedPlanLabelKey,
  UNKNOWN_DIRECT_SKU_REGION,
  UNKNOWN_HOSTED_PLAN,
  type HostedRechargeSkuLike,
} from '../../../shared/hostedPlans.ts'

export {
  formatDirectCreditPlanLabel,
  getDirectSkuRegion,
  getHostedRechargeSkuPlan,
  isHostedChannel2Sku,
  UNKNOWN_DIRECT_SKU_REGION,
} from '../../../shared/hostedPlans.ts'

export const GPT_DIRECT = 'gpt_direct'
export const HOSTED_RECHARGE = 'hosted_recharge'

export interface DirectSkuRegionOption {
  value: string
  label: string
}

export type DirectSkuSpecGroup = 'subscriptions' | 'credits'

export interface DirectSkuSpecOption {
  value: string
  label: string
  /** Original label for billing period and card styling when the merchant overrides the name. */
  defaultLabel?: string
  group?: DirectSkuSpecGroup
}

export interface HostedSkuChoice {
  id: number
  label: string
  price: string
  available: boolean
  selected: boolean
  lowest?: boolean
  region?: string
}

// Older checkout drafts and storefront APIs used a provider-prefixed value.
export const isDirectFulfillmentType = (type: unknown): boolean =>
  typeof type === 'string' && (type === GPT_DIRECT || type.endsWith(`_${GPT_DIRECT}`))

export const isHostedRechargeType = (type: unknown): boolean =>
  typeof type === 'string' && (type === HOSTED_RECHARGE || type === 'quefa_hosted')

export const isSingleItemDirectType = (type: unknown): boolean =>
  isDirectFulfillmentType(type) || isHostedRechargeType(type)

export interface HostedRechargeSkuPlanOptions {
  getPriceCents?: (sku: HostedRechargeSkuLike) => number | null
  manualSort?: boolean
  locale?: string
  oneMonth?: string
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
  const labelKey = hostedPlanLabelKey(options?.locale || 'zh-CN')
  const entries = new Map<string, {
    value: string
    customLabel: string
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
    const storedLabel = sku.spec_values?.[labelKey]
    const customLabel = typeof storedLabel === 'string' ? storedLabel.trim() : ''
    const existing = entries.get(plan)
    if (existing) {
      existing.customLabel ||= customLabel
      if (group === 'credits') existing.group = 'credits'
      if (available) {
        existing.hasAvailable = true
        if (price < existing.minAvailablePrice) existing.minAvailablePrice = price
      }
      if (price < existing.minAnyPrice) existing.minAnyPrice = price
      if (sortOrder > existing.maxSortOrder) existing.maxSortOrder = sortOrder
    } else {
      entries.set(plan, {
        value: plan,
        customLabel,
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
    .map(({ value, customLabel, group }) => {
      const label = value === UNKNOWN_HOSTED_PLAN ? unknownLabel : formatHostedPlanLabel(value, options?.oneMonth)
      return customLabel ? { value, label: customLabel, defaultLabel: label, group } : { value, label, group }
    })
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
  const productCode = typeof sku?.spec_values?.product_code === 'string' ? sku.spec_values.product_code.trim() : ''
  if (productCode && directCreditTokenPattern.test(productCode)) return true
  const code = typeof sku?.sku_code === 'string' ? sku.sku_code.trim() : ''
  if (code && directCreditTokenPattern.test(code)) return true
  return Boolean(label && directCreditLabelPattern.test(label.trim()))
}

export const isDirectCreditPlanOption = (plan: DirectSkuSpecOption): boolean =>
  plan.group === 'credits' || (!plan.group && directCreditTokenPattern.test(plan.value))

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
  singleItemSelection: boolean,
  authenticated: boolean,
  reseller: boolean,
) => {
  const direct = items.find((item) => isSingleItemDirectType(item.fulfillmentType))
  if (!direct) return ''
  if (!singleItemSelection || reseller || items.length !== 1 || !isPositiveSkuId(direct.skuId) || direct.quantity !== 1) {
    return 'directPurchase.checkoutRestricted'
  }
  if (authenticated || direct.purchaseType === 'guest') {
    return ''
  }
  return 'directPurchase.loginRequired'
}
