import { amountToCents, centsToAmount } from './money.ts'
import { isDirectSkuAvailable, isSingleItemDirectType } from './directPurchase.ts'

const normalizeSkuId = (value: unknown) => {
  const id = Math.trunc(Number(value || 0))
  return Number.isFinite(id) && id > 0 ? id : 0
}

/**
 * 用户专属价（SKU 级优先于商品级，且必须低于该 SKU 的基础价）。
 * 两种模式：discount_rate 在 (0,100) 时按基础价打折，否则取 price_amount 一口价。
 * 返回分为单位的整数；未命中返回 null。
 */
export const resolveUserPriceCents = (
  product: any,
  skuId: any,
  userPrices?: any[],
): number | null => {
  if (!Array.isArray(userPrices) || userPrices.length === 0) return null
  const productId = Number(product?.id || 0)
  if (productId <= 0) return null
  const normalizedSkuId = normalizeSkuId(skuId)
  const rows = userPrices.filter((p: any) => Number(p?.product_id || 0) === productId)
  const row = (normalizedSkuId > 0
    ? rows.find((p: any) => Number(p?.sku_id || 0) === normalizedSkuId)
    : undefined)
    ?? rows.find((p: any) => Number(p?.sku_id || 0) === 0)
  if (!row) return null
  const skus = Array.isArray(product?.skus) ? product.skus : []
  const sku = skus.find((s: any) => Number(s?.id || 0) === normalizedSkuId)
  const skuBase = amountToCents(sku?.price_amount ?? product?.price_amount)
  if (skuBase === null || skuBase <= 0) return null

  // 折扣模式：与后端 UserPriceRule.Price 同口径，四舍五入到分。
  const rate = Number(row?.discount_rate || 0)
  if (Number.isFinite(rate) && rate > 0 && rate < 100) {
    const discounted = Math.round((skuBase * rate) / 100)
    return discounted > 0 && discounted < skuBase ? discounted : null
  }

  const priceCents = amountToCents(row?.price_amount)
  if (priceCents === null || priceCents <= 0) return null
  return priceCents < skuBase ? priceCents : null
}

/**
 * 会员等级价（SKU 级覆盖价优先于等级折扣率），必须低于 base 才生效。
 * 返回分为单位的整数；未命中返回 null。
 */
export const resolveMemberLevelPriceCents = (
  product: any,
  skuId: any,
  baseCents: number,
  memberLevelId: any,
  discountRate?: any,
): number | null => {
  const levelId = Number(memberLevelId || 0)
  if (!Number.isFinite(levelId) || levelId <= 0) return null
  const prices = Array.isArray(product?.member_prices) ? product.member_prices : []
  const normalizedSkuId = normalizeSkuId(skuId)
  const skuPrice = prices.find((p: any) => Number(p?.member_level_id || 0) === levelId && Number(p?.sku_id || 0) === normalizedSkuId)
  const productPrice = prices.find((p: any) => Number(p?.member_level_id || 0) === levelId && Number(p?.sku_id || 0) === 0)
  const overrideCents = amountToCents(skuPrice?.price_amount ?? productPrice?.price_amount)
  if (overrideCents !== null && overrideCents > 0) {
    return overrideCents < baseCents ? overrideCents : null
  }
  const rate = Number(discountRate || 0)
  if (!Number.isFinite(rate) || rate <= 0 || rate >= 100) return null
  const memberCents = Math.round((baseCents * rate) / 100)
  return memberCents < baseCents ? memberCents : null
}

export interface EnterprisePricingRule {
  product_id: number
  sku_id: number
  price_amount?: string | number
  discount_rate?: string | number
}

export interface EnterprisePricingContext {
  enterpriseId: number
  discountRate: number
  priceStackMode: 'best_of' | 'stack_after_promo'
  exclusivePrices?: EnterprisePricingRule[]
}

const resolveSkuBaseCents = (product: any, skuId: number, fallbackCents: number): number => {
  const skus = Array.isArray(product?.skus) ? product.skus : []
  const sku = skuId > 0 ? skus.find((s: any) => Number(s?.id || 0) === skuId) : null
  const raw = amountToCents(sku?.price_amount ?? product?.price_amount)
  return raw !== null && raw > 0 ? raw : fallbackCents
}

/**
 * 企业会员专享价（SKU 覆盖 > 商品覆盖 > 企业全局折扣率），口径与后端 PricingBook.Resolve 完全一致。
 */
export const resolveEnterprisePriceCents = (
  product: any,
  skuId: any,
  currentCents: number,
  enterpriseCtx?: EnterprisePricingContext | null,
): number | null => {
  if (!enterpriseCtx || !enterpriseCtx.enterpriseId || currentCents <= 0) return null
  const productId = Number(product?.id || 0)
  if (productId <= 0) return null
  const normalizedSkuId = normalizeSkuId(skuId)
  const skuBaseCents = resolveSkuBaseCents(product, normalizedSkuId, currentCents)
  if (skuBaseCents <= 0) return null

  const rules = Array.isArray(enterpriseCtx.exclusivePrices) ? enterpriseCtx.exclusivePrices : []
  const productRules = rules.filter((r) => Number(r?.product_id || 0) === productId)
  const rule = (normalizedSkuId > 0
    ? productRules.find((r) => Number(r?.sku_id || 0) === normalizedSkuId)
    : undefined)
    ?? productRules.find((r) => Number(r?.sku_id || 0) === 0)

  const fixedCents = rule ? amountToCents(rule.price_amount) : null
  if (fixedCents !== null && fixedCents > 0) {
    return fixedCents < currentCents && fixedCents < skuBaseCents ? fixedCents : null
  }

  const ruleRate = rule ? Number(rule.discount_rate || 0) : 0
  const effectiveRate = Number.isFinite(ruleRate) && ruleRate > 0 && ruleRate < 100
    ? ruleRate
    : Number(enterpriseCtx.discountRate || 100)
  if (!Number.isFinite(effectiveRate) || effectiveRate <= 0 || effectiveRate >= 100) return null

  const baseForPercent = enterpriseCtx.priceStackMode === 'stack_after_promo' ? currentCents : skuBaseCents
  const candidate = Math.round((baseForPercent * effectiveRate) / 100)
  return candidate > 0 && candidate < currentCents ? candidate : null
}

/**
 * 详情页/快速购买弹窗展示的最终会员价：会员等级价、企业专享价与用户专属价取最优，
 * 与后端下单口径一致（必须严格低于 base 才生效）。
 */
export const resolveMemberPriceAmount = (
  product: any,
  skuId: any,
  basePrice: any,
  memberLevelId: any,
  discountRate?: any,
  userPrices?: any[],
  enterpriseCtx?: EnterprisePricingContext | null,
): string | null => {
  const baseCents = amountToCents(basePrice)
  if (baseCents === null || baseCents <= 0) return null

  const memberCents = resolveMemberLevelPriceCents(product, skuId, baseCents, memberLevelId, discountRate)
  let currentCents = memberCents !== null && memberCents < baseCents ? memberCents : baseCents

  const enterpriseCents = resolveEnterprisePriceCents(product, skuId, currentCents, enterpriseCtx)
  if (enterpriseCents !== null && enterpriseCents < currentCents) {
    currentCents = enterpriseCents
  }

  const exclusiveCents = resolveUserPriceCents(product, skuId, userPrices)
  if (exclusiveCents !== null && exclusiveCents < currentCents) {
    currentCents = exclusiveCents
  }

  return currentCents < baseCents ? centsToAmount(currentCents) : null
}

/**
 * 商品列表卡片的展示价：取各生效 SKU 中最低的「专属价 / 企业价 / 会员价」，且必须低于
 * 当前展示价（有活动价时是活动价，否则是原价）才返回；否则返回 null 表示不展示。
 * 口径与详情页、后端下单一致。
 *
 * 注意第三参数传的是「元」：resolveMemberPriceAmount 内部会自己转分。
 * 有活动价的 SKU 以活动价为基数，因为后端的会员折扣是叠加在活动价上的。
 */
export const resolveCardDisplayPrice = (
  product: any,
  memberLevelId: any,
  discountRate: any,
  userPrices?: any[],
  enterpriseCtx?: EnterprisePricingContext | null,
): string | null => {
  const direct = isSingleItemDirectType(product?.fulfillment_type)
  const skus = (Array.isArray(product?.skus) ? product.skus : []).filter((s: any) =>
    direct ? isDirectSkuAvailable(s) : s?.is_active !== false,
  )
  if (direct && skus.length === 0) return null
  const candidates: Array<{ id: any; amount: any; promo: any }> = skus.length > 0
    ? skus.map((s: any) => ({ id: s.id, amount: s.price_amount, promo: s.promotion_price_amount }))
    : [{ id: 0, amount: product?.price_amount, promo: product?.promotion_price_amount }]

  let best: number | null = null
  for (const sku of candidates) {
    const amount = sku.amount ?? product?.price_amount
    const baseCents = amountToCents(amount)
    if (baseCents === null) continue
    // 后端的会员折扣叠加在活动价上，有活动价时要以活动价为基数，否则卡片会比实收贵。
    const promoCents = amountToCents(sku.promo)
    const effective = promoCents !== null && promoCents > 0 && promoCents < baseCents ? sku.promo : amount
    const resolved = amountToCents(
      resolveMemberPriceAmount(product, sku.id, effective, memberLevelId, discountRate, userPrices, enterpriseCtx),
    )
    if (resolved !== null && resolved < baseCents && (best === null || resolved < best)) best = resolved
  }
  if (best === null) return null

  // 有活动价时门槛是活动价：专属价/企业价/会员价没比活动价更低就不展示。
  const originalCents = amountToCents(product?.price_amount)
  const promotionCents = amountToCents(product?.promotion_price_amount)
  const currentCents = promotionCents !== null && originalCents !== null && promotionCents < originalCents
    ? promotionCents
    : originalCents
  if (currentCents !== null && best >= currentCents) return null
  return centsToAmount(best)
}
