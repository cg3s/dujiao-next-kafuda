import { amountToCents, calculateFeeCents, centsToAmount } from '../../../utils/money.ts'
import { buildSpotlightProductRoute } from './spotlightShowcase.ts'

interface OfferSku {
  price_amount: string
  promotion_price_amount?: string
}

export interface OfferProduct {
  id?: number
  slug: string
  title?: Record<string, string>
  images?: string[]
  is_sold_out?: boolean
  stock_status?: string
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
export function featuredOffer(offers: SpotlightOffer[], price: unknown, quantity: number) {
  const product = offers[0]?.products[0]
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

// The public SKU price is for one item. For larger quantities, apply the
// qualifying tier to each unit and round before multiplying, as checkout does.
export function offerUnitPrice(offer: SpotlightOffer | undefined, sku: OfferSku, quantity: number) {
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
