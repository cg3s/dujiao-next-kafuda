import type { RouteLocationRaw } from 'vue-router'
import { amountToCents } from '../../../utils/money.ts'
import { buildSpotlightProductRoute } from './spotlightShowcase.ts'

export interface OfferProduct {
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
  to: RouteLocationRaw
}

// One promotion can cover several products. Only public, active rules are advertised.
export function getSpotlightOffers(products: OfferProduct[], now: number): SpotlightOffer[] {
  const byID = new Map<number, SpotlightOffer>()
  for (const product of products) {
    if (!product?.slug || !Array.isArray(product.promotion_rules)) continue
    for (const rule of product.promotion_rules) {
      if (!rule?.id || !['fixed', 'percent', 'special_price'].includes(rule.type)) continue
      const endsAt = rule.ends_at ? Date.parse(rule.ends_at) : null
      if (endsAt !== null && (!Number.isFinite(endsAt) || endsAt < now)) continue
      const minimum = amountToCents(rule.min_amount ?? 0)
      const value = amountToCents(rule.value)
      if (minimum === null || minimum < 0 || value === null || value <= 0) continue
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
  const unit = amountToCents(price)
  const subtotal = unit !== null && Number.isSafeInteger(quantity) && quantity > 0 ? unit * quantity : 0
  return offers.reduce<SpotlightOffer | undefined>((best, offer) => {
    if (!best) return offer
    if (best.minimum > subtotal) return offer.minimum < best.minimum ? offer : best
    return offer.minimum <= subtotal && offer.minimum > best.minimum ? offer : best
  }, undefined)
}

export function offerProductRoute(slug: string, query: Record<string, unknown>) {
  const preserveSku = query.product === slug && typeof query.sku === 'string' && /^[1-9]\d*$/.test(query.sku)
  return buildSpotlightProductRoute(slug, query, { preserveSku })
}
