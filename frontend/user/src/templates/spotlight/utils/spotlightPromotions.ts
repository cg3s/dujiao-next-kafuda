import type { RouteLocationRaw } from 'vue-router'
import { isDirectSkuAvailable, isSingleItemDirectType } from '../../../utils/directPurchase.ts'
import { amountToCents, calculateFeeCents, centsToAmount } from '../../../utils/money.ts'
import { buildSpotlightProductRoute } from './spotlightShowcase.ts'

interface OfferSku {
  id: number
  sku_code?: string
  spec_values?: Record<string, unknown>
  price_amount: string
  promotion_price_amount?: string
  is_active: boolean
  is_sold_out?: boolean
  stock_status?: string
}

export interface SpotlightOfferSelection {
  product: OfferProduct
  sku: OfferSku
  quantity: number
  original: number
  missing: number
  promotional: number
}

export interface OfferProduct {
  id?: number
  slug: string
  title?: Record<string, string>
  images?: string[]
  is_sold_out?: boolean
  stock_status?: string
  fulfillment_type?: string
  skus?: OfferSku[]
  max_purchase_quantity?: number
  min_purchase_quantity?: number
  promotion_rules?: PromotionRule[]
}

interface PromotionRule {
  id: number
  name: string
  type: 'fixed' | 'percent' | 'special_price'
  value: string
  min_amount: string
  ends_at?: string
}

export interface SpotlightOffer {
  rule: PromotionRule
  products: OfferProduct[]
  endsAt: number | null
  minimum: number
  value: number
}

export interface SpotlightPromotion {
  name: string
  hint: string
  endsAt: number | null
  count: number
  to: RouteLocationRaw
}

// One promotion can cover several products. Only public, active rules are advertised.
export function getSpotlightOffers(products: OfferProduct[], now: number): SpotlightOffer[] {
  const byID = new Map<number, SpotlightOffer>()
  for (const product of products) {
    if (!product?.slug || !Array.isArray(product.promotion_rules)) continue
    for (const rule of product.promotion_rules) {
      if (!Number.isSafeInteger(rule?.id) || rule.id <= 0 || !['fixed', 'percent', 'special_price'].includes(rule.type)) continue
      const endsAt = rule.ends_at ? Date.parse(rule.ends_at) : null
      if (endsAt !== null && (!Number.isFinite(endsAt) || endsAt < now)) continue
      const minimum = amountToCents(rule.min_amount ?? 0)
      const value = amountToCents(rule.value)
      if (minimum === null || minimum < 0 || value === null || value <= 0 || (rule.type === 'percent' && value > 10000)) continue
      const offer = byID.get(rule.id)
      if (!offer) {
        byID.set(rule.id, { rule, products: [product], endsAt, minimum, value })
      } else if (!offer.products.some(p => p.slug === product.slug)) {
        offer.products.push(product)
      }
    }
  }
  return [...byID.values()].sort((a, b) => (a.endsAt ?? Infinity) - (b.endsAt ?? Infinity) || a.minimum - b.minimum)
}

// Rank the hints by the selected line's original subtotal. Checkout still prices the order.
export function featuredOffer(offers: SpotlightOffer[], price: unknown, quantity: number, product = offers[0]?.products[0]) {
  const unit = amountToCents(price)
  const subtotal = unit !== null && Number.isSafeInteger(quantity) && quantity > 0 ? unit * quantity : 0
  return offers.reduce<SpotlightOffer | undefined>((best, offer) => {
    if (!best) return offer
    if (best.minimum > subtotal) return offer.minimum < best.minimum ? offer : best
    // Checkout scans the product's rule list in reverse; the display order is by deadline.
    if (offer.minimum === best.minimum && product?.promotion_rules) {
      const rules = product.promotion_rules
      return rules.findIndex(r => r?.id === offer.rule.id) > rules.findIndex(r => r?.id === best.rule.id) ? offer : best
    }
    return offer.minimum <= subtotal && offer.minimum > best.minimum ? offer : best
  }, undefined)
}

export function offerProductRoute(slug: string, query: Record<string, unknown>) {
  const preserveSku = query.product === slug && positiveId(query.sku) !== null
  const route = buildSpotlightProductRoute(slug, query, { preserveSku })
  if (preserveSku && positiveId(query.qty)) route.query.qty = query.qty
  return route
}

function positiveId(value: unknown) {
  return typeof value === 'string' && /^[1-9]\d*$/.test(value) && Number.isSafeInteger(Number(value)) ? Number(value) : null
}

// Checkout does not expose the applied rule ID. Carry only the selection, never the form or prices.
export function checkoutOfferRoute(
  items: readonly { slug: string; skuId?: number; quantity: number }[],
  source: Record<string, unknown> = {},
) {
  const item = items.length === 1 ? items[0] : undefined
  const { query } = buildSpotlightProductRoute('', source)
  if (item?.slug && item.skuId) {
    query.product = item.slug
    query.sku = String(item.skuId)
    if (item.quantity > 1) query.qty = String(item.quantity)
  }
  return { path: '/promotions', query: { ...query, from: 'checkout' } }
}

// The public SKU price is for one item. For larger quantities, apply the
// qualifying tier to each unit and round before multiplying, as checkout does.
export function offerUnitPrice(offer: SpotlightOffer | undefined, sku: Pick<OfferSku, 'price_amount' | 'promotion_price_amount'>, quantity: number) {
  const unit = amountToCents(sku.price_amount)
  if (unit === null || unit <= 0 || !Number.isSafeInteger(quantity) || quantity < 1 || !Number.isSafeInteger(unit * quantity)) return null
  if (offer && offer.minimum > unit * quantity) return null
  let price = amountToCents(sku.promotion_price_amount)
  if (quantity > 1 && offer) {
    if (offer.rule.type === 'fixed') price = unit - offer.value
    else if (offer.rule.type === 'special_price') price = offer.value
    else price = calculateFeeCents(unit, 10000 - offer.value)
  }
  return price !== null && price > 0 && price < unit ? centsToAmount(price) : null
}

// Resolve the exact SKU against the live catalog. Stale IDs must not silently fall back to a lower-priced plan.
export function resolveOfferDetail(offers: SpotlightOffer[], query: Record<string, unknown>): {
  offer: SpotlightOffer
  selection: SpotlightOfferSelection | null
} | null {
  const id = positiveId(query.offer)
  const candidates = query.product === undefined ? offers : offers.filter(o => o.products.some(p => p.slug === query.product))
  const product = candidates[0]?.products.find(p => p.slug === query.product)
  const skuId = positiveId(query.sku)
  const sku = product?.skus?.find(row => row.id === skuId && row.is_active)
  const direct = isSingleItemDirectType(product?.fulfillment_type)
  const quantity = query.qty === undefined ? 1 : positiveId(query.qty)
  const unit = amountToCents(sku?.price_amount)
  const valid = product && sku && !product.is_sold_out && product.stock_status !== 'out_of_stock'
    && !sku.is_sold_out && sku.stock_status !== 'out_of_stock' && quantity && quantity >= (product.min_purchase_quantity || 1)
    && (!product.max_purchase_quantity || quantity <= product.max_purchase_quantity)
    && (!direct || (quantity === 1 && isDirectSkuAvailable(sku)))
    && unit !== null && unit > 0 && Number.isSafeInteger(unit * quantity)
  const matched = valid ? featuredOffer(candidates, sku.price_amount, quantity, product) : null
  const offer = query.offer === undefined && query.from === 'checkout' ? matched : candidates.find(o => o.rule.id === id)
  if (!offer) return null
  if (!valid) return { offer, selection: null }
  const original = unit * quantity
  const missing = Math.max(0, offer.minimum - original)
  const promotional = matched === offer ? amountToCents(offerUnitPrice(offer, sku, quantity)) ?? unit : unit
  return { offer, selection: { product, sku, quantity, original, missing, promotional } }
}
