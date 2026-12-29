import type { LocationQuery, Router } from 'vue-router'
import { productAPI } from '../api/product'
import { useBuyNowStore } from '../stores/buyNow'
import type { CartItem } from '../stores/cart'
import { productCartItem } from './cartStock'
import { isDirectSkuAvailable, isSingleItemDirectType } from './directPurchase'
import { resolveSkuAvailableStock } from './publicStock'
import { getProductRoutePath, productQueryId } from './productRoute'
import { isMemberView } from './memberView'

const publicProductSlug = (value: unknown): value is string =>
  typeof value === 'string' && /^[\p{L}\p{M}\p{N}_-][\p{L}\p{M}\p{N}_.-]{0,199}$/u.test(value)

export function buyNowLocation(item: CartItem) {
  return { path: '/checkout', query: {
    mode: 'buynow', product: item.slug, sku: String(item.skuId), qty: String(item.quantity),
    quote: item.businessQuote ? 'business' : 'personal',
  } }
}

export function readPurchase(query: LocationQuery) {
  if (query.mode !== 'buynow' || query.team !== undefined || query.direct !== undefined
    || !publicProductSlug(query.product) || !productQueryId(query.sku)
    || (query.qty !== undefined && (typeof query.qty !== 'string' || !/^[1-9]\d{0,8}$/.test(query.qty)))) return
  return { slug: query.product, skuId: Number(query.sku), quantity: Number(query.qty ?? 1), business: query.quote === 'business' }
}

// URLs supply only the public item identity. Always rebuild from a current
// catalogue entry, never from link-provided prices, order details or form data.
export function restorePurchase(product: any, selection: NonNullable<ReturnType<typeof readPurchase>>) {
  if (!product?.id || product.slug !== selection.slug || getProductRoutePath(product)
    || !Array.isArray(product.skus) || product.is_sold_out || product.stock_status === 'out_of_stock') return
  const sku = product.skus.find((row: any) => row?.is_active && Number(row.id) === selection.skuId)
  if (!sku || sku.is_sold_out || sku.stock_status === 'out_of_stock') return
  const item = productCartItem(product, sku, selection.quantity, selection.business && product.invoice_enabled !== false)
  if (item.quantity !== selection.quantity || selection.quantity < (item.minPurchaseQuantity ?? 1)
    || (item.maxPurchaseQuantity && selection.quantity > item.maxPurchaseQuantity)) return
  if (isSingleItemDirectType(item.fulfillmentType)) {
    if (!isDirectSkuAvailable(sku)) return
  } else if (item.skuStockEnforced || item.skuStockQuantityHidden) {
    const available = resolveSkuAvailableStock(product, sku)
    if (available !== null && selection.quantity > available) return
  }
  return item
}

export function installBuyNowLinks(router: Router) {
  const pending = new WeakMap<object, CartItem>()
  router.beforeResolve(async to => {
    if (to.name !== 'checkout' || to.query.mode !== 'buynow' || to.query.product === undefined) return
    const selection = readPurchase(to.query)
    if (!selection || isMemberView()) return { path: '/products', replace: true }
    const store = useBuyNowStore()
    if (!store.group && store.item?.slug === selection.slug && store.item.skuId === selection.skuId
      && store.item.quantity === selection.quantity) return
    try {
      const response = await productAPI.detail(selection.slug)
      const item = restorePurchase(response.data?.data, selection)
      if (item) {
        pending.set(to, item)
        return
      }
    } catch {
      // A stale SKU or temporary failure must not select a different item.
    }
    return { name: 'product-detail', params: { slug: selection.slug }, replace: true }
  })
  router.afterEach((to, _from, failure) => {
    const item = pending.get(to)
    if (!failure && item) useBuyNowStore().setItem(item)
    pending.delete(to)
  })
}
