import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '../stores/app'
import { cartCheckoutItems, cartIdentity as cartItemKey, isDirectCartItem, useCartStore, type CartItem } from '../stores/cart'
import { createBusinessLinePricer, clampInvoicePremiumRate } from '../utils/invoiceFee'
import { amountToCents, centsToAmount, parseInteger } from '../utils/money'
import {
  refreshCartStockSnapshots,
  cartItemPurchaseLimit as itemPurchaseLimit,
  cartItemPurchaseMin as itemPurchaseMin,
} from '../utils/cartStock'
import { resolveAutoStockLimit } from '../utils/publicStock'
import { getImageUrl } from '../utils/image'
import { useCartItemLabels, useLocalized } from './useProduct'
import { toast } from './useToast'
import { isMemberView } from '../utils/memberView'

/**
 * 购物车页面共享逻辑（classic + vault 双模板共用）。
 * 完整保留原 views/Cart.vue 的行为，仅抽离为 composable。
 */
export function useCart() {
  const cartStore = useCartStore()
  const appStore = useAppStore()
  const { t } = useI18n()
  const viewing = isMemberView()

  const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
  const { getFulfillmentTypeLabel, itemSkuDisplay } = useCartItemLabels()
  const totalCurrency = computed(() => siteCurrency.value || 'CNY')

  const cartItems = computed(() => cartStore.items)
  const totalItems = computed(() => cartStore.totalItems)
  const regularItems = computed(() => cartCheckoutItems(cartItems.value))
  const splitCheckout = computed(() => !viewing && cartItems.value.length > 1 && regularItems.value.length < cartItems.value.length)
  const wantsBusinessQuote = (item: CartItem) => appStore.config?.invoice_config?.enabled === true
    && item.invoiceEnabled !== false && item.businessQuote === true
  const regularBusinessQuote = computed(() => regularItems.value.length > 0 && regularItems.value.every(wantsBusinessQuote))
  const isBusinessQuoteItem = (item: CartItem) => isDirectCartItem(item) ? wantsBusinessQuote(item) : regularBusinessQuote.value
  const cartSubtitle = computed(() => {
    if (viewing) return t(cartStore.syncedCartFailed ? 'memberView.cartFailed' : 'memberView.cartHint')
    const separate = splitCheckout.value ? t('cart.separateHint') : ''
    if (!cartItems.value.some(wantsBusinessQuote)) return separate || t('cart.subtitle')
    let hint = 'cart.businessQuoteHint'
    if (regularItems.value.some(wantsBusinessQuote) && !regularBusinessQuote.value) {
      hint = regularItems.value.some(item => item.invoiceEnabled === false) ? 'invoice.splitOrderHint' : 'cart.mixedQuoteHint'
    }
    return [separate, t(hint)].filter(Boolean).join(' ')
  })
  const mixedCart = computed(() => splitCheckout.value && regularItems.value.length > 0)
  // With only direct items the summary shows the whole cart, but each row checks out separately.
  const summaryItems = computed(() => mixedCart.value ? regularItems.value : cartItems.value)
  const summaryCount = computed(() => summaryItems.value.reduce((sum, item) => sum + item.quantity, 0))
  const summaryTitle = computed(() => t(mixedCart.value ? 'cart.regularSummary' : 'cart.summaryTitle'))
  const totalLabel = computed(() => t(summaryItems.value.length && summaryItems.value.every(isBusinessQuoteItem)
    ? 'quote.businessSubtotal' : 'cart.totalLabel'))
  const directCheckoutTo = (item: CartItem) => ({ path: '/checkout', query: { direct: cartItemKey(item) } })
  const checkoutTo = computed(() => {
    if (viewing) return null
    if (regularItems.value.length) return '/checkout'
    const item = cartItems.value[0]
    return item && !splitCheckout.value && itemMaxQuantity(item) > 0 ? directCheckoutTo(item) : null
  })
  const quantityWarnings = ref<Record<string, string>>({})

  // Only the display uses quoted amounts. Keep the original SKU prices for checkout.
  const lineCents = computed(() => {
    const amounts = new Map<string, number>()
    const invoice = appStore.config?.invoice_config
    const rate = clampInvoicePremiumRate(invoice?.premium_rate_percent)
    const priceRegularLine = createBusinessLinePricer(rate, invoice?.premium_max_amount)
    for (const item of cartItems.value) {
      const amountCents = amountToCents(item.priceAmount)
      const qty = parseInteger(item.quantity)
      if (amountCents === null || qty === null) continue
      let subtotal = amountCents * qty
      if (isBusinessQuoteItem(item)) {
        const priceLine = isDirectCartItem(item) ? createBusinessLinePricer(rate, invoice?.premium_max_amount) : priceRegularLine
        subtotal = priceLine(subtotal)
      }
      amounts.set(cartItemKey(item), subtotal)
    }
    return amounts
  })
  const totalAmount = computed(() => centsToAmount(summaryItems.value.reduce(
    (sum, item) => sum + (lineCents.value.get(cartItemKey(item)) ?? 0), 0,
  )))

  const removeWithUndo = (item: CartItem) => {
    if (isMemberView()) return void toast.info(t('memberView.readOnlyAction'))
    const removedItem = { ...item }
    cartStore.removeItem(item.productId, item.skuId)
    toast.info(t('cart.removed'), {
      duration: 5000,
      action: {
        label: t('cart.undo'),
        onClick: () => {
          cartStore.addItem(removedItem, removedItem.quantity)
        },
      },
    })
  }

  const itemSubtotal = (item: CartItem) => {
    const subtotal = lineCents.value.get(cartItemKey(item))
    return formatPrice(subtotal === undefined ? '-' : centsToAmount(subtotal), totalCurrency.value)
  }

  const updateQty = (item: CartItem, qty: number) => {
    if (isMemberView()) return void toast.info(t('memberView.readOnlyAction'))
    const key = cartItemKey(item)
    quantityWarnings.value[key] = ''
    const max = itemMaxQuantity(item)
    const available = itemAvailableStock(item)
    const purchaseLimit = itemPurchaseLimit(item)
    const purchaseMin = itemPurchaseMin(item)
    if (qty < purchaseMin) {
      if (purchaseMin > 1) {
        quantityWarnings.value[key] = t('cart.minPurchaseNotMet', { count: purchaseMin })
      }
      return
    }
    if (qty > max) {
      if (max <= 0) {
        quantityWarnings.value[key] = t('cart.stockOut')
      } else if (purchaseLimit !== null && max === purchaseLimit && (available === null || purchaseLimit < available)) {
        quantityWarnings.value[key] = t('cart.maxPurchaseExceeded', { count: purchaseLimit })
      } else {
        quantityWarnings.value[key] = t('cart.stockExceeded', { count: max })
      }
      return
    }
    cartStore.updateQuantity(item.productId, qty, item.skuId)
  }

  const handleQtyChange = (item: CartItem, event: Event) => {
    const target = event.target as HTMLInputElement
    const value = parseInt(target.value, 10)
    const purchaseMin = itemPurchaseMin(item)
    if (!Number.isFinite(value) || value < purchaseMin) {
      target.value = String(item.quantity)
      return
    }
    updateQty(item, value)
    target.value = String(item.quantity)
  }

  const cartItemImage = (item: CartItem) => {
    const rawImage = String(item.image || '').trim()
    if (!rawImage) return ''
    return getImageUrl(rawImage)
  }

  const normalizeManualStockTotal = (value: unknown) => {
    const numberValue = Number(value)
    if (!Number.isFinite(numberValue)) return 0
    const integerValue = Math.floor(numberValue)
    if (integerValue === -1) return -1
    return Math.max(integerValue, 0)
  }

  const hasItemStockSnapshot = (item: CartItem) => Boolean(String(item.skuStockSnapshotAt || '').trim())

  const shouldEnforceItemStock = (item: CartItem) => {
    if (item.skuStockQuantityHidden === true) return false
    if (item.fulfillmentType === 'auto') return true
    if (item.fulfillmentType === 'upstream') return true
    if (item.fulfillmentType !== 'manual') return false
    if (!hasItemStockSnapshot(item)) return false
    const total = normalizeManualStockTotal(item.skuManualStockTotal)
    if (total === -1) return false
    if (item.skuStockEnforced === true) return true
    if (item.skuStockEnforced === false) return false
    return true
  }

  const itemAvailableStock = (item: CartItem) => {
    if (item.skuStockQuantityHidden === true) {
      return item.skuStockStatus === 'out_of_stock' ? 0 : null
    }
    if (!shouldEnforceItemStock(item)) return null
    if (item.fulfillmentType === 'upstream') {
      const upstreamStock = Number(item.skuUpstreamStock ?? 0)
      if (upstreamStock === -1) return null
      return Math.max(upstreamStock, 0)
    }
    if (item.fulfillmentType === 'auto') {
      return resolveAutoStockLimit(item.skuAutoStockAvailable)
    }
    const total = normalizeManualStockTotal(item.skuManualStockTotal)
    if (total === -1) return null
    return total
  }

  const itemMaxQuantity = (item: CartItem) => {
    const available = itemAvailableStock(item)
    const purchaseLimit = itemPurchaseLimit(item)
    if (available === null && purchaseLimit === null) return Number.MAX_SAFE_INTEGER
    if (available === null) return purchaseLimit || 0
    if (purchaseLimit === null) return Math.max(available, 0)
    return Math.max(Math.min(available, purchaseLimit), 0)
  }

  const itemStockHint = (item: CartItem) => {
    if (viewing) return ''
    const available = itemAvailableStock(item)
    const purchaseLimit = itemPurchaseLimit(item)
    const maxQuantity = itemMaxQuantity(item)
    if (available === null) return ''
    if (available <= 0) return t('cart.stockOut')
    if (purchaseLimit !== null && maxQuantity === purchaseLimit && purchaseLimit < available) {
      return t('cart.maxPurchaseExceeded', { count: purchaseLimit })
    }
    return t('cart.stockRemaining', { count: available })
  }

  const quantityWarning = (item: CartItem) => quantityWarnings.value[cartItemKey(item)] || ''

  onMounted(() => {
    if (!isMemberView()) void refreshCartStockSnapshots(cartStore)
  })

  return {
    // helpers / formatters
    getLocalizedText,
    formatPrice,
    totalCurrency,
    getFulfillmentTypeLabel,
    // state
    cartItems,
    viewing,
    cartSubtitle,
    totalItems,
    totalAmount,
    totalLabel,
    summaryTitle,
    summaryCount,
    splitCheckout,
    checkoutTo,
    directCheckoutTo,
    isDirectCartItem,
    isBusinessQuoteItem,
    // item display
    cartItemKey,
    cartItemImage,
    itemSkuDisplay,
    itemSubtotal,
    itemStockHint,
    quantityWarning,
    // purchase limits
    itemPurchaseMin,
    itemMaxQuantity,
    // actions
    removeWithUndo,
    updateQty,
    handleQtyChange,
  }
}
