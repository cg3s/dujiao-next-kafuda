import {
  formatDirectSkuRegionLabel,
  getDirectSkuRegion,
  getHostedRechargeSkuPlan,
  isDirectCreditSku,
  isDirectCreditPlanOption,
  type DirectSkuSpecOption,
  isDirectSkuAvailable,
  isHostedRechargeType,
  isSingleItemDirectType,
  UNKNOWN_DIRECT_SKU_REGION,
} from '../../../utils/directPurchase.ts'
import { buildSkuDisplayText } from '../../../utils/sku.ts'
import type { AuroraPricingMatrixTabConfig } from './auroraConfig.ts'
import { resolveAuroraLocalized } from './auroraConfig.ts'

export interface AuroraMatrixCell {
  product: any
  sku: any
  skuId: number
  price: number
  isLowest: boolean
  available: boolean
}

export interface AuroraMatrixRow {
  key: string
  label: string
  isCredit: boolean
  minPrice: number
  cells: Record<string, AuroraMatrixCell | null>
}

export interface AuroraMatrixTab {
  key: string
  label: string
  regions: Array<{ code: string; label: string }>
  subscriptionRows: AuroraMatrixRow[]
  creditRows: AuroraMatrixRow[]
  collapsibleCredits: boolean
}

export interface AuroraBentoCategoryCard {
  id: number
  slug: string
  name: string
  icon: string
  productCount: number
  minPrice: number | null
  tags: string[]
}

export interface AuroraInlineSkuPreview {
  sku: any
  skuId: number
  label: string
  price: number
  available: boolean
}

function toFinitePrice(value: unknown): number | null {
  const num = Number(value)
  if (!Number.isFinite(num) || num <= 0) return null
  return num
}

export function isProductSkuAvailable(product: any, sku: any): boolean {
  if (!sku || sku.is_active === false) return false
  if (isSingleItemDirectType(product?.fulfillment_type)) {
    return isDirectSkuAvailable(sku)
  }
  if (sku.is_sold_out || sku.stock_status === 'out_of_stock') return false
  return true
}

export function getActiveProductSkus(product: any): any[] {
  const rows = Array.isArray(product?.skus) ? product.skus : []
  return rows.filter((sku: any) => Boolean(sku && sku.is_active !== false))
}

export function getProductStartingPrice(product: any): number | null {
  const skus = getActiveProductSkus(product)
  let best: number | null = null
  for (const sku of skus) {
    if (!isProductSkuAvailable(product, sku)) continue
    const price = toFinitePrice(sku.price_amount)
    if (price !== null && (best === null || price < best)) {
      best = price
    }
  }
  if (best !== null) return best
  for (const sku of skus) {
    const price = toFinitePrice(sku.price_amount)
    if (price !== null && (best === null || price < best)) {
      best = price
    }
  }
  return best ?? toFinitePrice(product?.price_amount)
}

export function getInlineSkuPreviews(
  product: any,
  locale: string,
  fallbackLabel: string,
  maxItems = 4,
): { items: AuroraInlineSkuPreview[]; remaining: number; isMultiSku: boolean } {
  const skus = getActiveProductSkus(product)
  const nonDefault = skus.filter((sku: any) => String(sku.sku_code || '').trim().toUpperCase() !== 'DEFAULT')
  if (nonDefault.length <= 1) {
    return { items: [], remaining: 0, isMultiSku: false }
  }
  const sorted = [...nonDefault].sort((a, b) => {
    const availA = isProductSkuAvailable(product, a) ? 0 : 1
    const availB = isProductSkuAvailable(product, b) ? 0 : 1
    if (availA !== availB) return availA - availB
    const pa = toFinitePrice(a.price_amount) ?? Number.POSITIVE_INFINITY
    const pb = toFinitePrice(b.price_amount) ?? Number.POSITIVE_INFINITY
    return pa - pb
  })
  const mapped: AuroraInlineSkuPreview[] = sorted.map((sku) => ({
    sku,
    skuId: Number(sku.id || 0),
    label: buildSkuDisplayText({
      skuCode: sku.sku_code,
      specValues: sku.spec_values,
      fallback: fallbackLabel,
      locale,
    }),
    price: toFinitePrice(sku.price_amount) ?? 0,
    available: isProductSkuAvailable(product, sku),
  }))
  return {
    items: mapped.slice(0, maxItems),
    remaining: Math.max(0, mapped.length - maxItems),
    isMultiSku: true,
  }
}

function resolveSkuPlanInfo(product: any, sku: any, locale: string, fallback: string): { key: string; label: string; isCredit: boolean } {
  const fulfillment = String(product?.fulfillment_type || '')
  if (isHostedRechargeType(fulfillment)) {
    const planKey = getHostedRechargeSkuPlan(sku)
    if (planKey && planKey !== '__unknown__') {
      const isCredit = planKey.startsWith('codex_') || isDirectCreditSku(sku, planKey)
      const label = planKey
        .replace(/^plus_/, 'Plus ')
        .replace(/^pro_/, 'Pro ')
        .replace(/^go_/, 'Go ')
        .replace(/^codex_/, 'Codex ')
        .replace(/_/g, ' ')
        .toUpperCase()
        .replace(/^PLUS /, 'Plus ')
        .replace(/^PRO /, 'Pro ')
        .replace(/^GO /, 'Go ')
        .replace(/^CODEX /, 'Codex ')
      return { key: planKey, label, isCredit }
    }
  }
  if (isSingleItemDirectType(fulfillment)) {
    const spec = typeof sku?.spec_values?.plan === 'string' ? sku.spec_values.plan.trim() : ''
    if (spec && spec !== '__unknown__') {
      const isCredit = isDirectCreditSku(sku)
      const label = spec.replace(/_/g, ' ').replace(/\b\w/g, (c: string) => c.toUpperCase())
      return { key: spec.toLowerCase(), label, isCredit }
    }
  }
  const label = buildSkuDisplayText({
    skuCode: sku.sku_code,
    specValues: sku.spec_values,
    fallback: resolveAuroraLocalized(product?.title, locale, fallback),
    locale,
  })
  return {
    key: label.toLowerCase(),
    label,
    isCredit: isDirectCreditSku(sku),
  }
}

function resolveSkuRegionCode(product: any, sku: any, locale: string): { code: string; label: string } {
  const region = getDirectSkuRegion(sku)
  if (region !== UNKNOWN_DIRECT_SKU_REGION) {
    return {
      code: region,
      label: formatDirectSkuRegionLabel(region, locale, region),
    }
  }
  const prodTitle = resolveAuroraLocalized(product?.title, locale, product?.slug || 'DEFAULT')
  return {
    code: String(product?.slug || product?.id || 'DEFAULT').toUpperCase(),
    label: prodTitle.length > 10 ? `${prodTitle.slice(0, 10)}…` : prodTitle,
  }
}

export interface AuroraMatrixSelection {
  plans: DirectSkuSpecOption[]
  planKey: (sku: any) => string
  priceCents: (sku: any) => number | null
  selectedId: number
}

// Use the purchase model's plan keys and prices. A localized name is not a hosted plan ID.
export function buildSelectionMatrix(
  product: any, locale: string, selection: AuroraMatrixSelection, preferredRegions?: string[],
) {
  return buildMatrixTabFromProducts('selection', '', [product], locale, preferredRegions, false, '', selection)
}

function buildMatrixTabFromProducts(
  key: string,
  label: string,
  products: any[],
  locale: string,
  preferredRegions: string[] | undefined,
  collapsibleCredits: boolean,
  fallbackLabel: string,
  selection?: AuroraMatrixSelection,
): AuroraMatrixTab | null {
  if (!products.length) return null

  const regionOrder: string[] = []
  const regionLabels = new Map<string, string>()
  const rowMap = new Map<string, { label: string; isCredit: boolean; cells: Map<string, AuroraMatrixCell> }>()

  const planMap = new Map(selection?.plans.map((plan, index) => [plan.value, { plan, index }]))
  const allowedRegionSet = !selection && preferredRegions && preferredRegions.length > 0
    ? new Set(preferredRegions.map((r) => r.trim().toUpperCase()).filter(Boolean))
    : null

  for (const product of products) {
    const skus = getActiveProductSkus(product)
    for (const sku of skus) {
      const cents = selection?.priceCents(sku)
      const price = selection ? (cents == null ? null : cents / 100) : toFinitePrice(sku.price_amount)
      if (price === null || price < 0) continue
      const available = isProductSkuAvailable(product, sku) && !product.is_sold_out && product.stock_status !== 'out_of_stock'
      const option = selection ? planMap.get(selection.planKey(sku))?.plan : undefined
      if (selection && !option) continue
      const plan = option
        ? { key: option.value, label: option.label, isCredit: isDirectCreditPlanOption(option) }
        : resolveSkuPlanInfo(product, sku, locale, fallbackLabel)
      const region = resolveSkuRegionCode(product, sku, locale)
      if (allowedRegionSet && !allowedRegionSet.has(region.code)) continue

      if (!regionLabels.has(region.code)) {
        regionLabels.set(region.code, region.label)
        regionOrder.push(region.code)
      }

      let row = rowMap.get(plan.key)
      if (!row) {
        row = { label: plan.label, isCredit: plan.isCredit, cells: new Map() }
        rowMap.set(plan.key, row)
      }
      const existing = row.cells.get(region.code)
      const candidate: AuroraMatrixCell = {
        product,
        sku,
        skuId: Number(sku.id || 0),
        price,
        isLowest: false,
        available,
      }
      // A channel picked underneath the matrix must keep its own price and ID.
      if (!existing || (candidate.available && !existing.available) ||
        (candidate.available === existing.available && existing.skuId !== selection?.selectedId &&
          (candidate.skuId === selection?.selectedId || candidate.price < existing.price))) {
        row.cells.set(region.code, candidate)
      }
    }
  }

  if (rowMap.size === 0 || regionOrder.length === 0) return null

  // Preserve configured column order without hiding a selected region from a shared link.
  const preferred = (preferredRegions || []).map(r => r.trim().toUpperCase()).filter(code => regionLabels.has(code))
  const finalRegions = [...new Set(selection ? [...preferred, ...regionOrder] : (preferred.length ? preferred : regionOrder))]

  const rows: AuroraMatrixRow[] = []
  for (const [rowKey, rowData] of rowMap.entries()) {
    let minAvailPrice = Number.POSITIVE_INFINITY
    let minAnyPrice = Number.POSITIVE_INFINITY
    const cellsObj: Record<string, AuroraMatrixCell | null> = {}

    for (const code of finalRegions) {
      const cell = rowData.cells.get(code) || null
      cellsObj[code] = cell ? { ...cell, isLowest: false } : null
      if (cell) {
        if (cell.price < minAnyPrice) minAnyPrice = cell.price
        if (cell.available && cell.price < minAvailPrice) minAvailPrice = cell.price
      }
    }

    const lowestTarget = Number.isFinite(minAvailPrice) ? minAvailPrice : minAnyPrice
    let marked = false
    for (const code of finalRegions) {
      const cell = cellsObj[code]
      if (cell && !marked && cell.price === lowestTarget && cell.available) {
        cell.isLowest = true
        marked = true
      }
    }

    if (Number.isFinite(minAnyPrice)) {
      rows.push({
        key: rowKey,
        label: rowData.label,
        isCredit: rowData.isCredit,
        minPrice: lowestTarget,
        cells: cellsObj,
      })
    }
  }

  rows.sort((a, b) => selection
    ? planMap.get(a.key)!.index - planMap.get(b.key)!.index
    : a.minPrice - b.minPrice)

  return {
    key,
    label,
    regions: finalRegions.map((code) => ({ code, label: regionLabels.get(code) || code })),
    subscriptionRows: rows.filter((r) => !r.isCredit),
    creditRows: rows.filter((r) => r.isCredit),
    collapsibleCredits,
  }
}

export function buildAuroraPricingMatrixTabs(
  products: any[],
  categories: any[],
  locale: string,
  configuredTabs: AuroraPricingMatrixTabConfig[] | undefined,
  fallbackAllLabel: string,
): AuroraMatrixTab[] {
  const result: AuroraMatrixTab[] = []
  const catBySlug = new Map<string, any>()
  for (const cat of categories || []) {
    if (cat?.slug) catBySlug.set(String(cat.slug).toLowerCase(), cat)
  }

  if (Array.isArray(configuredTabs) && configuredTabs.length > 0) {
    for (const tabCfg of configuredTabs) {
      const slug = String(tabCfg.category_slug || '').trim().toLowerCase()
      const cat = slug ? catBySlug.get(slug) : null
      const matched = slug
        ? products.filter((p) => {
            const pCatSlug = String(p?.category?.slug || '').toLowerCase()
            const pCatId = Number(p?.category_id || p?.category?.id || 0)
            return pCatSlug === slug || (cat && pCatId === Number(cat.id))
          })
        : products
      const tabLabel = resolveAuroraLocalized(tabCfg.label, locale, cat ? resolveAuroraLocalized(cat.name, locale, tabCfg.key) : tabCfg.key)
      const built = buildMatrixTabFromProducts(
        tabCfg.key,
        tabLabel,
        matched,
        locale,
        tabCfg.regions,
        tabCfg.collapsible_credit_group !== false,
        fallbackAllLabel,
      )
      if (built) result.push(built)
    }
    if (result.length > 0) return result
  }

  // Automatic fallback: group by top categories that have products with priced SKUs.
  const directProducts = products.filter((p) => isSingleItemDirectType(p?.fulfillment_type))
  if (directProducts.length > 0) {
    const builtDirect = buildMatrixTabFromProducts(
      'direct-plans',
      fallbackAllLabel,
      directProducts,
      locale,
      undefined,
      true,
      fallbackAllLabel,
    )
    if (builtDirect) result.push(builtDirect)
  }

  for (const cat of (categories || []).slice(0, 4)) {
    const catId = Number(cat?.id || 0)
    const catSlug = String(cat?.slug || '')
    const matched = products.filter((p) => Number(p?.category_id || p?.category?.id || 0) === catId)
    if (!matched.length) continue
    // Avoid duplicating if the only tab already contains exact same product set.
    if (result.length === 1 && result[0]!.key === 'direct-plans' && matched.length === directProducts.length && matched.every((p) => isSingleItemDirectType(p?.fulfillment_type))) {
      result[0]!.label = resolveAuroraLocalized(cat.name, locale, result[0]!.label)
      continue
    }
    const built = buildMatrixTabFromProducts(
      catSlug || `cat-${catId}`,
      resolveAuroraLocalized(cat.name, locale, catSlug || `Category ${catId}`),
      matched,
      locale,
      undefined,
      true,
      fallbackAllLabel,
    )
    if (built) result.push(built)
    if (result.length >= 3) break
  }

  if (result.length === 0 && products.length > 0) {
    const builtAll = buildMatrixTabFromProducts('all', fallbackAllLabel, products.slice(0, 8), locale, undefined, true, fallbackAllLabel)
    if (builtAll) result.push(builtAll)
  }

  return result
}

export function buildAuroraBentoCategories(
  products: any[],
  categories: any[],
  locale: string,
): AuroraBentoCategoryCard[] {
  const byCatId = new Map<number, any[]>()
  for (const product of products || []) {
    const catId = Number(product?.category_id || product?.category?.id || 0)
    if (catId <= 0) continue
    const list = byCatId.get(catId) || []
    list.push(product)
    byCatId.set(catId, list)
  }

  const cards: AuroraBentoCategoryCard[] = []
  for (const cat of categories || []) {
    const id = Number(cat?.id || 0)
    if (id <= 0) continue
    const list = byCatId.get(id) || []
    if (list.length === 0) continue

    let minPrice: number | null = null
    const tagSet = new Set<string>()
    for (const p of list) {
      const price = getProductStartingPrice(p)
      if (price !== null && (minPrice === null || price < minPrice)) {
        minPrice = price
      }
      if (Array.isArray(p?.tags)) {
        for (const tag of p.tags) {
          const text = String(tag || '').trim()
          if (text && tagSet.size < 3) tagSet.add(text)
        }
      }
    }

    cards.push({
      id,
      slug: String(cat.slug || ''),
      name: resolveAuroraLocalized(cat.name, locale, cat.slug || ''),
      icon: String(cat.icon || ''),
      productCount: list.length,
      minPrice,
      tags: [...tagSet],
    })
  }
  return cards
}
