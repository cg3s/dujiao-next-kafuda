<template>
  <div class="pb-16 pt-6 lg:pt-8">
    <div class="sp-container">
      <!-- Header + Minimal Step Pill -->
      <div class="mb-8 flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="flex items-center gap-3 text-[28px] font-semibold tracking-[-0.03em] text-foreground sm:text-[34px]">
            <span>{{ t('cart.title') }}</span>
            <span
              v-if="totalItems"
              class="rounded-full bg-secondary px-2.5 py-0.5 font-mono text-xs font-semibold tabular-nums text-muted-foreground"
            >
              {{ totalItems }}
            </span>
          </h1>
          <p class="mt-1 text-sm text-muted-foreground">{{ cartSubtitle }}</p>
        </div>

        <CheckoutSteps v-if="!viewing" plain current-step="cart" class="sp-checkout-steps w-full sm:w-[26rem]" />
      </div>

      <InvoiceCartItems />

      <!-- Empty State -->
      <EmptyState
        v-if="cartItems.length === 0 && !invoiceCart.drafts.length"
        icon="cart"
        :title="t('cart.empty')"
        :action-label="t('cart.emptyAction')"
        action-to="/products"
      />

      <div v-else-if="cartItems.length" class="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,1fr)_400px] lg:gap-8">
        <!-- Items List -->
        <div class="sp-card divide-y divide-border/75 overflow-hidden">
          <article
            v-for="item in cartItems"
            :key="cartItemKey(item)"
            class="flex gap-4 p-5 sm:p-6"
          >
            <RouterLink
              :to="`/products/${item.slug}`"
              class="h-18 w-18 shrink-0 overflow-hidden rounded-[16px] border border-border bg-secondary/45 p-2 sm:h-20 sm:w-20"
              tabindex="-1"
              aria-hidden="true"
            >
              <SmartImage :src="cartItemImage(item)" alt="" img-class="h-full w-full object-contain" />
            </RouterLink>

            <div class="flex min-w-0 flex-1 flex-col">
              <div class="flex items-start justify-between gap-2">
                <div class="min-w-0">
                  <RouterLink
                    :to="`/products/${item.slug}`"
                    class="line-clamp-2 text-[15px] font-semibold leading-snug text-foreground transition-opacity hover:opacity-75"
                  >
                    {{ getLocalizedText(item.title) }}
                  </RouterLink>
                  <p v-if="itemSkuDisplay(item)" class="mt-0.5 truncate text-xs text-muted-foreground">
                    {{ itemSkuDisplay(item) }}
                  </p>
                  <span v-if="isBusinessQuoteItem(item)" class="mt-1 inline-block rounded-full bg-primary/10 px-2 py-0.5 text-xs font-medium text-primary">{{ t('quote.businessSubtotal') }}</span>
                  <p v-if="itemStockHint(item)" class="mt-1 text-[11px] text-muted-foreground">
                    {{ itemStockHint(item) }}
                  </p>
                </div>

                <button
                  type="button"
                  class="-mr-1 -mt-1 grid h-8 w-8 shrink-0 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-destructive/10 hover:text-destructive"
                  :aria-label="t('cart.remove')"
                  :title="t('cart.remove')"
                  v-if="!viewing"
                  @click="removeWithUndo(item)"
                >
                  <Trash2 class="h-4 w-4" />
                </button>
              </div>

              <div class="mt-auto flex flex-wrap items-end justify-between gap-3 pt-4">
                <RouterLink
                  v-if="splitCheckout && isDirectCartItem(item) && itemMaxQuantity(item) > 0"
                  :to="directCheckoutTo(item)"
                  class="sp-btn-primary inline-flex h-9 items-center gap-1 px-4 text-xs font-semibold"
                >
                  {{ t('cart.separateCheckout') }} <ArrowRight class="h-3.5 w-3.5" />
                </RouterLink>
                <div
                  v-else-if="!viewing && !isDirectCartItem(item) && itemMaxQuantity(item) > itemPurchaseMin(item)"
                  class="inline-flex items-center rounded-[12px] border border-border bg-background/60 p-0.5"
                >
                  <button
                    type="button"
                    class="grid h-8 w-8 place-items-center rounded-[9px] text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground disabled:opacity-35"
                    :disabled="item.quantity <= itemPurchaseMin(item)"
                    :aria-label="t('spotlight.card.decreaseQty')"
                    @click="updateQty(item, item.quantity - 1)"
                  >
                    <Minus class="h-3.5 w-3.5" />
                  </button>
                  <input
                    type="number"
                    :id="`sp-cart-qty-${cartItemKey(item)}`"
                    :aria-label="t('checkout.quantityLabel')"
                    :value="item.quantity"
                    :min="itemPurchaseMin(item)"
                    :max="itemMaxQuantity(item)"
                    class="h-8 w-11 border-none bg-transparent text-center font-mono text-sm font-semibold tabular-nums text-foreground outline-none"
                    @change="handleQtyChange(item, $event)"
                  />
                  <button
                    type="button"
                    class="grid h-8 w-8 place-items-center rounded-[9px] text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground disabled:opacity-35"
                    :disabled="item.quantity >= itemMaxQuantity(item)"
                    :aria-label="t('spotlight.card.increaseQty')"
                    @click="updateQty(item, item.quantity + 1)"
                  >
                    <Plus class="h-3.5 w-3.5" />
                  </button>
                </div>
                <span v-else class="font-mono text-xs text-muted-foreground">× {{ item.quantity }}</span>

                <div class="text-right font-mono tabular-nums">
                  <div v-if="item.quantity > 1 && !isBusinessQuoteItem(item)" class="text-[11px] text-muted-foreground">
                    {{ formatPrice(item.priceAmount, totalCurrency) }} × {{ item.quantity }}
                  </div>
                  <div class="text-lg font-semibold leading-tight tracking-[-0.02em] text-foreground">
                    {{ itemSubtotal(item) }}
                  </div>
                </div>
              </div>

              <p
                v-if="quantityWarning(item)"
                class="mt-3 rounded-xl bg-warning/10 px-3 py-2 text-xs font-medium text-warning"
              >
                {{ quantityWarning(item) }}
              </p>
            </div>
          </article>
        </div>

        <!-- Sticky Summary Card -->
        <aside class="sp-card p-6 sm:p-7 lg:sticky lg:top-24">
          <h2 class="border-b border-border/80 pb-3.5 text-sm font-semibold text-foreground">
            {{ summaryTitle }}
          </h2>
          <div class="mt-4 flex items-center justify-between text-xs text-muted-foreground">
            <span>{{ t('cart.itemsCount') }}</span>
            <span class="font-mono font-semibold tabular-nums text-foreground">{{ summaryCount }}</span>
          </div>
          <div class="mt-4 flex flex-wrap items-baseline justify-between gap-2 border-t border-border/80 pt-4">
            <span class="text-sm font-semibold text-foreground">{{ totalLabel }}</span>
            <span class="font-mono text-[26px] font-semibold leading-none tracking-[-0.03em] tabular-nums text-foreground">
              {{ formatPrice(totalAmount, totalCurrency) }}
            </span>
          </div>

          <div class="mt-6 space-y-2.5">
            <RouterLink
              v-if="checkoutTo"
              :to="checkoutTo"
              class="sp-btn-primary inline-flex h-12 w-full items-center justify-center gap-1.5 text-[15px] font-semibold"
            >
              <span>{{ t('cart.checkout') }}</span>
              <ArrowRight class="h-4 w-4" />
            </RouterLink>
            <RouterLink
              to="/products"
              class="inline-flex h-10 w-full items-center justify-center rounded-xl border border-border text-xs font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
            >
              {{ t('cart.emptyAction') }}
            </RouterLink>
          </div>
          <p class="mt-4 text-[11px] leading-relaxed text-muted-foreground">{{ t('cart.disclaimer') }}</p>
        </aside>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import InvoiceCartItems from '@/components/checkout/InvoiceCartItems.vue'
import { useInvoiceCart } from '@/stores/invoiceCart'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Minus, Plus, Trash2 } from 'lucide-vue-next'
import CheckoutSteps from '../../components/checkout/CheckoutSteps.vue'
import EmptyState from '../../components/EmptyState.vue'
import SmartImage from '../../components/SmartImage.vue'
import { useCart } from '../../composables/useCart'

const invoiceCart = useInvoiceCart()
const { t } = useI18n()

const {
  getLocalizedText, formatPrice, totalCurrency,
  cartItems, totalItems, totalAmount, totalLabel,
  viewing, cartSubtitle, summaryTitle, summaryCount, splitCheckout, checkoutTo, directCheckoutTo, isDirectCartItem,
  cartItemKey, cartItemImage, itemSkuDisplay, itemSubtotal, itemStockHint, quantityWarning, isBusinessQuoteItem,
  itemPurchaseMin, itemMaxQuantity,
  removeWithUndo, updateQty, handleQtyChange,
} = useCart()
</script>
