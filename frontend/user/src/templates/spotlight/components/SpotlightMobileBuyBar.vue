<template>
  <Transition
    enter-active-class="transition duration-200 ease-out"
    enter-from-class="translate-y-full opacity-0"
    enter-to-class="translate-y-0 opacity-100"
    leave-active-class="transition duration-150 ease-in"
    leave-from-class="translate-y-0 opacity-100"
    leave-to-class="translate-y-full opacity-0"
  >
    <div
      v-if="visible"
      class="mobile-buy-bar-active fixed inset-x-0 bottom-0 z-40 border-t border-border bg-card px-3 pt-2.5 pb-[calc(env(safe-area-inset-bottom,0px)+12px)] shadow-[var(--sp-shadow-float)] lg:hidden"
    >
      <div class="mx-auto flex max-w-lg items-center justify-between gap-2">
        <div class="min-w-0 flex-1 [overflow-wrap:anywhere]" aria-live="polite" aria-atomic="true">
          <div class="text-[11.5px] font-medium leading-tight text-foreground sm:text-xs" :class="{ 'line-clamp-2': !direct }">
            {{ summaryLabel }}
          </div>
          <div v-if="priceDisplay" class="mt-1 flex flex-wrap items-baseline gap-x-1.5 gap-y-1 leading-none tabular-nums">
            <span v-if="businessQuote" class="text-[11px] font-medium text-muted-foreground">{{ t('quote.beforeTax') }}</span>
            <span v-else class="sr-only">{{ t('payment.payableAmountLabel') }}</span>
            <span v-if="priceLabel" class="text-[11px] font-semibold text-emerald-700 dark:text-emerald-300">{{ priceLabel }}</span>
            <span class="text-[20px] font-bold tracking-tight text-foreground">{{ priceDisplay }}</span>
            <span v-if="originalDisplay" class="text-[11px] text-muted-foreground line-through max-[375px]:sr-only" :aria-label="t('products.originalPriceAria', { price: originalDisplay })">
              {{ originalDisplay }}
            </span>
          </div>
        </div>

        <button
          v-if="requiresLogin"
          type="button"
          class="sp-btn-primary inline-flex min-h-11 max-w-[52%] items-center justify-center gap-1.5 rounded-xl px-3 text-[13px] font-semibold"
          @click="emit('goLogin')"
        >
          <span>{{ t('productDetail.loginToBuy') }}</span>
          <ArrowRight class="h-3.5 w-3.5" />
        </button>
        <div v-else class="flex max-w-[56%] shrink-0 items-center gap-2">
          <button
            v-if="canPurchase"
            type="button"
            class="grid size-11 shrink-0 place-items-center rounded-xl border border-border bg-card text-foreground transition-colors hover:bg-secondary"
            :aria-label="t('productDetail.addToCart')"
            :title="t('productDetail.addToCart')"
            @click="emit('addToCart')"
          >
            <ShoppingBag class="size-[18px]" />
          </button>
          <button
            type="button"
            :disabled="!canPurchase"
            class="sp-btn-primary inline-flex min-h-11 min-w-0 items-center justify-center gap-1.5 rounded-xl px-3 text-[13px] font-semibold"
            @click="emit('buyNow')"
          >
            <span>{{ canPurchase ? t('spotlight.card.buyNow') : (cannotPurchaseReason || t('products.stockStatus.outOfStock')) }}</span>
            <ArrowRight v-if="canPurchase" class="size-3.5 shrink-0" />
          </button>
        </div>
      </div>
    </div>
  </Transition>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ShoppingBag } from 'lucide-vue-next'

const props = defineProps<{
  visible: boolean
  productTitle: string
  specLabel?: string
  direct?: boolean
  businessQuote?: boolean
  priceDisplay: string
  priceLabel?: string
  originalDisplay?: string
  requiresLogin: boolean
  canPurchase: boolean
  cannotPurchaseReason?: string
}>()

const emit = defineEmits<{
  addToCart: []
  buyNow: []
  goLogin: []
}>()

const { t } = useI18n()

const summaryLabel = computed(() => {
  const spec = String(props.specLabel || '').trim()
  if (props.direct) return spec || props.productTitle
  if (spec && spec.toLowerCase() !== props.productTitle.toLowerCase()) {
    return `${props.productTitle} · ${spec}`
  }
  return props.productTitle
})
</script>
