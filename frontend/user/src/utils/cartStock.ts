import { productAPI } from '../api'
import { ApiRequestError } from '../api/client'
import type { CartItem } from '../stores/cart'
import { isDirectSkuAvailable, isSingleItemDirectType } from './directPurchase'
import { resolveCartPricingSnapshot } from './cartPricingSnapshot'
import { normalizeAutoStock } from './publicStock'
import { normalizeSkuId } from './sku'
import { getFirstImageUrl } from './image'

interface CartStoreLike {
  items: CartItem[]
  patchItem: (productId: number, skuId: number | undefined, patch: Partial<CartItem>) => void
}

const normalizeStockNumber = (value: unknown) => {
  const numberValue = Number(value)
  if (!Number.isFinite(numberValue)) return 0
  return Math.max(Math.floor(numberValue), 0)
}

const normalizeManualStockTotal = (value: unknown) => {
  const numberValue = Number(value)
  if (!Number.isFinite(numberValue)) return 0
  const integerValue = Math.floor(numberValue)
  if (integerValue === -1) return -1
  return Math.max(integerValue, 0)
}

const normalizeSkuCode = (value: unknown) => String(value || '').trim().toUpperCase()

const normalizeOptionalLimitNumber = (value: unknown) => {
  const numberValue = Number(value)
  if (!Number.isFinite(numberValue)) return undefined
  const integerValue = Math.floor(numberValue)
  if (integerValue <= 0) return undefined
  return integerValue
}

// cartItemPurchaseLimit 返回购物车项的单次最大购买上限（无限制时返回 null）。
export const cartItemPurchaseLimit = (item: Pick<CartItem, 'maxPurchaseQuantity'>) =>
  normalizeOptionalLimitNumber(item.maxPurchaseQuantity) ?? null

// cartItemPurchaseMin 返回购物车项的单次最小购买下限（默认 1）。
export const cartItemPurchaseMin = (item: Pick<CartItem, 'minPurchaseQuantity'>) => {
  const minimum = normalizeOptionalLimitNumber(item.minPurchaseQuantity)
  return minimum && minimum > 0 ? minimum : 1
}

const resolveActiveSkus = (product: any) => {
  const rows = Array.isArray(product?.skus) ? product.skus : []
  return rows.filter((sku: any) => Boolean(sku?.is_active))
}

const resolveMatchedSku = (item: CartItem, activeSkus: any[], requireExactId: boolean) => {
  const skuId = normalizeSkuId(item.skuId)
  if (skuId > 0) {
    const matchedById = activeSkus.find((sku: any) => normalizeSkuId(sku?.id) === skuId)
    if (matchedById) return matchedById
  }

  if (requireExactId) return null
  const skuCode = normalizeSkuCode(item.skuCode)
  if (skuCode) {
    const matchedByCode = activeSkus.find((sku: any) => normalizeSkuCode(sku?.sku_code) === skuCode)
    if (matchedByCode) return matchedByCode
  }

  if (activeSkus.length === 1) {
    return activeSkus[0]
  }

  return null
}

const shouldEnforceSkuStock = (product: any, sku: any) => {
  if (!product || !sku) return false
  if (sku?.stock_quantity_hidden === true || product?.stock_quantity_hidden === true) return false
  const type = String(product?.fulfillment_type || '').trim()
  if (type === 'auto') return true
  if (type === 'upstream') return true
  if (type !== 'manual') return false
  const total = normalizeManualStockTotal(sku?.manual_stock_total)
  if (total === -1) return false
  return true
}

// Both the product page and a reopened checkout link use server product data.
export function productCartItem(product: any, sku: any, quantity: number, businessQuote: boolean) {
  const direct = isSingleItemDirectType(product.fulfillment_type)
  return {
    productId: product.id,
    skuId: normalizeSkuId(sku?.id),
    skuCode: String(sku?.sku_code || ''),
    skuSpecValues: (sku?.spec_values && typeof sku.spec_values === 'object') ? sku.spec_values : undefined,
    skuManualStockTotal: normalizeManualStockTotal(sku?.manual_stock_total),
    skuManualStockLocked: normalizeStockNumber(sku?.manual_stock_locked),
    skuManualStockSold: normalizeStockNumber(sku?.manual_stock_sold),
    skuAutoStockAvailable: normalizeAutoStock(sku?.auto_stock_available),
    skuUpstreamStock: normalizeManualStockTotal(sku?.upstream_stock),
    skuStockStatus: String(sku?.stock_status || ''),
    skuStockDisplayMode: String(sku?.stock_display_mode || product?.stock_display_mode || ''),
    skuStockDisplay: String(sku?.stock_display || ''),
    skuStockRangeMin: normalizeStockNumber(sku?.stock_range_min) || undefined,
    skuStockRangeMax: normalizeStockNumber(sku?.stock_range_max) || undefined,
    skuStockQuantityHidden: Boolean(sku?.stock_quantity_hidden || product?.stock_quantity_hidden),
    skuStockEnforced: shouldEnforceSkuStock(product, sku),
    slug: product.slug,
    title: product.title,
    priceAmount: String(sku?.price_amount || product.price_amount || '0.00'),
    wholesalePrices: Array.isArray(product.wholesale_prices) ? product.wholesale_prices : undefined,
    image: getFirstImageUrl(product.images),
    minPurchaseQuantity: direct ? 1 : (normalizeOptionalLimitNumber(product.min_purchase_quantity) ?? undefined),
    maxPurchaseQuantity: direct ? 1 : (normalizeOptionalLimitNumber(product.max_purchase_quantity) ?? undefined),
    purchaseType: product.purchase_type,
    fulfillmentType: product.fulfillment_type,
    invoiceEnabled: product.invoice_enabled !== false,
    businessQuote,
    chatgptBillingEnabled: product.chatgpt_billing_enabled !== false,
    manualFormSchema: direct ? undefined : (product.manual_form_schema || {}),
    paymentChannelIds: Array.isArray(product.payment_channel_ids) && product.payment_channel_ids.length > 0 ? product.payment_channel_ids : undefined,
    quantity: direct ? 1 : quantity,
  }
}

export const refreshCartStockSnapshots = async (cartStore: CartStoreLike) => {
  const items = Array.isArray(cartStore.items) ? cartStore.items : []
  if (items.length === 0) return

  const slugSet = new Set<string>()
  for (const item of items) {
    const slug = String(item.slug || '').trim()
    if (slug) slugSet.add(slug)
  }
  if (slugSet.size === 0) return

  const productMap = new Map<string, any>()
  const requests = Array.from(slugSet).map(async (slug) => {
    try {
      const response = await productAPI.detail(slug)
      const product = response.data?.data
      if (product) {
        productMap.set(slug, product)
      }
    } catch (error) {
      // Distinguish a delisted product from a temporary network failure.
      if (error instanceof ApiRequestError && error.status === 404) productMap.set(slug, null)
    }
  })

  await Promise.all(requests)

  for (const item of items) {
    const slug = String(item.slug || '').trim()
    if (!slug) continue
    const product = productMap.get(slug)
    if (product === undefined) continue
    const wasDirect = isSingleItemDirectType(item.fulfillmentType)
    if (!product || (wasDirect && product.id && Number(product.id) !== item.productId)) {
      if (wasDirect) cartStore.patchItem(item.productId, item.skuId, { skuStockStatus: 'out_of_stock', skuStockQuantityHidden: true })
      continue
    }

    const activeSkus = resolveActiveSkus(product)
    const fulfillmentType = String(product?.fulfillment_type || item.fulfillmentType || '')
    const direct = isSingleItemDirectType(fulfillmentType)
    const matchedSku = resolveMatchedSku(item, activeSkus, direct || wasDirect)
    const invoiceEnabled = product.invoice_enabled !== false
    const chatgptBillingEnabled = product.chatgpt_billing_enabled !== false
    if (!matchedSku) {
      cartStore.patchItem(item.productId, item.skuId, {
        invoiceEnabled,
        chatgptBillingEnabled,
        ...(direct || wasDirect
          ? { skuStockStatus: 'out_of_stock', skuStockQuantityHidden: true }
          : {}),
      })
      continue
    }

    const manualStockTotal = normalizeManualStockTotal(matchedSku?.manual_stock_total)
    const manualStockLocked = normalizeStockNumber(matchedSku?.manual_stock_locked)
    const manualStockSold = normalizeStockNumber(matchedSku?.manual_stock_sold)
    const autoStockAvailable = normalizeAutoStock(matchedSku?.auto_stock_available)
    const upstreamStock = normalizeManualStockTotal(matchedSku?.upstream_stock)
    const skuStockEnforced = shouldEnforceSkuStock(product, matchedSku)
    const stockRangeMin = normalizeStockNumber(matchedSku?.stock_range_min)
    const stockRangeMax = normalizeStockNumber(matchedSku?.stock_range_max)

    cartStore.patchItem(item.productId, item.skuId, {
      invoiceEnabled,
      chatgptBillingEnabled,
      ...resolveCartPricingSnapshot(product, matchedSku),
      skuCode: String(matchedSku?.sku_code || item.skuCode || ''),
      skuSpecValues: (matchedSku?.spec_values && typeof matchedSku.spec_values === 'object')
        ? matchedSku.spec_values
        : item.skuSpecValues,
      skuManualStockTotal: manualStockTotal,
      skuManualStockLocked: manualStockLocked,
      skuManualStockSold: manualStockSold,
      skuAutoStockAvailable: autoStockAvailable,
      skuUpstreamStock: upstreamStock,
      skuStockStatus: direct && (!isDirectSkuAvailable(matchedSku) || product.is_sold_out || product.stock_status === 'out_of_stock')
        ? 'out_of_stock' : String(matchedSku?.stock_status || ''),
      skuStockDisplayMode: String(matchedSku?.stock_display_mode || product?.stock_display_mode || ''),
      skuStockDisplay: String(matchedSku?.stock_display || ''),
      skuStockRangeMin: stockRangeMin > 0 ? stockRangeMin : undefined,
      skuStockRangeMax: stockRangeMax > 0 ? stockRangeMax : undefined,
      skuStockQuantityHidden: direct || Boolean(matchedSku?.stock_quantity_hidden || product?.stock_quantity_hidden),
      skuStockEnforced,
      skuStockSnapshotAt: new Date().toISOString(),
      minPurchaseQuantity: direct ? 1 : normalizeOptionalLimitNumber(product?.min_purchase_quantity),
      maxPurchaseQuantity: direct ? 1 : normalizeOptionalLimitNumber(product?.max_purchase_quantity),
      fulfillmentType,
      ...(direct ? {
        purchaseType: product.purchase_type || item.purchaseType,
        paymentChannelIds: Array.isArray(product.payment_channel_ids) ? product.payment_channel_ids : item.paymentChannelIds,
      } : {}),
      manualFormSchema: direct ? undefined : product?.manual_form_schema || {},
    })
  }
}
