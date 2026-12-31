<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ArrowRight, Minus, Plus, Trash2 } from 'lucide-vue-next'
import InvoiceCartItems from '@/components/checkout/InvoiceCartItems.vue'
import CheckoutSteps from '@/components/checkout/CheckoutSteps.vue'
import SmartImage from '@/components/SmartImage.vue'
import EmptyState from '@/components/EmptyState.vue'
import { useCart } from '@/composables/useCart'
import { useInvoiceCart } from '@/stores/invoiceCart'
import { itemProductRoute, itemSelection } from './utils/purchaseItem'

const { t, locale } = useI18n()
const invoiceCart = useInvoiceCart()
const {
  cartItems, totalItems, viewing, cartSubtitle, summaryCount, summaryTitle, totalLabel, totalAmount, totalCurrency,
  cartItemKey, cartItemImage, getLocalizedText, itemSkuDisplay, getFulfillmentTypeLabel, formatPrice, itemSubtotal,
  itemStockHint, quantityWarning, isBusinessQuoteItem, isDirectCartItem, splitCheckout, directCheckoutTo, checkoutTo,
  itemPurchaseMin, itemMaxQuantity, removeWithUndo, updateQty, handleQtyChange,
} = useCart()
</script>

<template>
  <div class="au-purchase-page pb-16 [overflow-wrap:anywhere]">
    <header class="au-page-hero">
      <div class="au-grid-bg" aria-hidden="true" />
      <div class="au-container relative flex flex-wrap items-center justify-between gap-4 py-7">
        <div>
          <h1 class="text-2xl font-extrabold tracking-tight">
            {{ t('cart.title') }}
            <span v-if="totalItems" class="ml-1 rounded-full bg-primary/10 px-2 py-1 text-sm text-primary">{{ totalItems }}</span>
          </h1>
          <p class="mt-1 text-xs leading-relaxed text-muted-foreground">{{ cartSubtitle }}</p>
        </div>
        <CheckoutSteps v-if="!viewing" plain current-step="cart" class="w-full sm:w-[26rem]" />
      </div>
    </header>

    <div class="au-container mt-6">
      <InvoiceCartItems />
      <EmptyState v-if="!cartItems.length && !invoiceCart.drafts.length" icon="cart"
        :title="t('cart.empty')" :action-label="t('cart.emptyAction')" action-to="/products" />
      <div v-else-if="cartItems.length" class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <section class="au-card min-w-0 divide-y divide-border">
          <article v-for="item in cartItems" :key="cartItemKey(item)" class="grid grid-cols-[auto_minmax(0,1fr)_auto] gap-3 p-4 sm:p-5">
            <RouterLink :to="itemProductRoute(item)" tabindex="-1" aria-hidden="true"
              class="size-12 overflow-hidden rounded-xl border bg-secondary sm:row-span-2 sm:size-20">
              <SmartImage :src="cartItemImage(item)" alt="" img-class="h-full w-full object-cover" />
            </RouterLink>
            <div class="min-w-0">
              <RouterLink :to="itemProductRoute(item)" class="line-clamp-2 text-sm font-bold hover:text-primary">
                {{ getLocalizedText(item.title) }}
              </RouterLink>
              <p class="mt-1 text-xs leading-relaxed">{{ itemSelection(item, locale, t, itemSkuDisplay) }}</p>
              <div class="mt-1 flex flex-wrap gap-x-2 gap-y-1 text-xs text-muted-foreground">
                <span v-if="isBusinessQuoteItem(item)" class="text-primary">{{ t('quote.businessSubtotal') }}</span>
                <span>{{ getFulfillmentTypeLabel(item.fulfillmentType) }}</span>
                <span>{{ item.purchaseType === 'guest' ? t('productPurchase.guest') : t('productPurchase.member') }}</span>
                <span v-if="itemStockHint(item)">{{ itemStockHint(item) }}</span>
              </div>
            </div>
            <button v-if="!viewing" type="button" class="-mr-2 -mt-2 grid size-11 place-items-center rounded-xl text-muted-foreground hover:bg-destructive/10 hover:text-destructive"
              :aria-label="t('cart.remove')" @click="removeWithUndo(item)">
              <Trash2 class="size-4" aria-hidden="true" />
            </button>
            <div class="col-span-full flex flex-wrap items-center justify-between gap-2 sm:col-start-2">
              <RouterLink v-if="splitCheckout && isDirectCartItem(item) && itemMaxQuantity(item) > 0"
                :to="directCheckoutTo(item)" class="au-btn-gradient inline-flex min-h-11 items-center gap-2 rounded-xl px-4 text-xs font-semibold">
                {{ t('cart.separateCheckout') }} <ArrowRight class="size-4" aria-hidden="true" />
              </RouterLink>
              <div v-else-if="!viewing && !isDirectCartItem(item) && itemMaxQuantity(item) > itemPurchaseMin(item)"
                class="inline-flex items-center rounded-xl border bg-secondary/50">
                <button type="button" :disabled="item.quantity <= itemPurchaseMin(item)" :aria-label="t('spotlight.card.decreaseQty')"
                  class="grid size-11 place-items-center disabled:opacity-40" @click="updateQty(item, item.quantity - 1)">
                  <Minus class="size-4" aria-hidden="true" />
                </button>
                <input type="number" inputmode="numeric" class="h-11 w-14 bg-transparent text-center font-semibold tabular-nums"
                  :aria-label="t('checkout.quantityLabel')" :value="item.quantity" :min="itemPurchaseMin(item)"
                  :max="itemMaxQuantity(item)" @change="handleQtyChange(item, $event)" />
                <button type="button" :disabled="item.quantity >= itemMaxQuantity(item)" :aria-label="t('spotlight.card.increaseQty')"
                  class="grid size-11 place-items-center disabled:opacity-40" @click="updateQty(item, item.quantity + 1)">
                  <Plus class="size-4" aria-hidden="true" />
                </button>
              </div>
              <span v-else class="text-sm text-muted-foreground">× {{ item.quantity }}</span>
              <div class="ml-auto text-right tabular-nums">
                <p v-if="item.quantity > 1 && !isBusinessQuoteItem(item)" class="text-xs text-muted-foreground">
                  {{ formatPrice(item.priceAmount, totalCurrency) }} × {{ item.quantity }}
                </p>
                <strong>{{ itemSubtotal(item) }}</strong>
              </div>
            </div>
            <p v-if="quantityWarning(item)" class="col-span-full text-xs text-warning" role="status">{{ quantityWarning(item) }}</p>
          </article>
        </section>
        <aside class="au-card min-w-0 space-y-4 p-4 sm:p-5 lg:sticky lg:top-24">
          <h2 class="text-sm font-bold">{{ summaryTitle }}</h2>
          <div class="flex justify-between text-sm text-muted-foreground">{{ t('cart.itemsCount') }} <span>{{ summaryCount }}</span></div>
          <div class="flex flex-wrap items-baseline justify-between gap-1 border-t pt-4 text-sm">
            {{ totalLabel }}
            <strong class="text-xl text-primary tabular-nums">{{ formatPrice(totalAmount, totalCurrency) }}</strong>
          </div>
          <RouterLink v-if="checkoutTo" :to="checkoutTo" class="au-btn-gradient flex min-h-12 items-center justify-center gap-2 rounded-xl text-sm font-bold">
            {{ t('cart.checkout') }} <ArrowRight class="size-4" aria-hidden="true" />
          </RouterLink>
          <RouterLink to="/products" class="flex min-h-11 items-center justify-center rounded-xl border text-sm hover:bg-secondary">
            {{ t('cart.emptyAction') }}
          </RouterLink>
          <p class="text-xs leading-relaxed text-muted-foreground">{{ t('cart.disclaimer') }}</p>
        </aside>
      </div>
    </div>
  </div>
</template>
