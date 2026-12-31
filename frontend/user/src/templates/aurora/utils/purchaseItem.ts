import type { CartItem } from '../../../stores/cart'
import { isSingleItemDirectType } from '../../../utils/directPurchase.ts'
import { rechargeSelectionLabel } from '../../../utils/orderPresentation.ts'
import { productSelectionQuery } from '../../../utils/productRoute.ts'

// Return to the selected product, never to a URL containing prices or checkout data.
export function itemProductRoute(item: CartItem) {
  return {
    name: 'product-detail',
    params: { slug: item.slug },
    query: productSelectionQuery(item.skuId ?? 0, item.quantity, 1, !!item.businessQuote),
  }
}

export function checkoutOffersRoute(items: readonly CartItem[]) {
  const item = items.length === 1 ? items[0] : undefined
  return {
    path: '/promotions',
    query: item ? { product: item.slug, ...itemProductRoute(item).query } : {},
  }
}

export function itemSelection(
  item: CartItem,
  locale: string,
  t: (key: string) => string,
  regularLabel: (item: CartItem) => string,
) {
  if (!isSingleItemDirectType(item.fulfillmentType)) return regularLabel(item)
  return rechargeSelectionLabel({
    fulfillment_type: item.fulfillmentType || '',
    sku_snapshot: { sku_code: item.skuCode, spec_values: item.skuSpecValues },
  }, locale, t('hostedRecharge.oneMonth')) || t('productDetail.skuFallback')
}
