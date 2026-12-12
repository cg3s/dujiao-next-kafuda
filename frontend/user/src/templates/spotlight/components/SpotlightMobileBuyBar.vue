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
      class="fixed inset-x-0 bottom-0 z-40 border-t border-border bg-card/95 pl-4 pr-16 py-3 sm:pr-4 pb-[calc(env(safe-area-inset-bottom,0px)+12px)] shadow-[var(--sp-shadow-float)] backdrop-blur-md lg:hidden"
    >
      <div class="mx-auto flex max-w-lg items-center justify-between gap-3">
        <div class="min-w-0">
          <div class="truncate text-xs font-medium text-muted-foreground">
            {{ summaryLabel }}
          </div>
          <div class="mt-0.5 font-mono text-base font-bold leading-none tabular-nums text-foreground">
            {{ priceDisplay }}
          </div>
        </div>

        <button
          v-if="requiresLogin"
          type="button"
          class="sp-btn-primary inline-flex h-10 shrink-0 items-center gap-1.5 px-3 text-xs font-semibold"
          @click="emit('goLogin')"
        >
          <span>{{ t('productDetail.loginToBuy') }}</span>
          <ArrowRight class="h-3.5 w-3.5" />
        </button>
        <button
          v-else
          type="button"
          :disabled="!canPurchase"
          class="sp-btn-primary inline-flex h-10 shrink-0 items-center gap-1.5 px-3 text-xs font-semibold"
          @click="emit('buyNow')"
        >
          <span>{{ canPurchase ? t('spotlight.card.buyNow') : (cannotPurchaseReason || t('products.stockStatus.outOfStock')) }}</span>
          <ArrowRight v-if="canPurchase" class="h-3.5 w-3.5" />
        </button>
      </div>
    </div>
  </Transition>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight } from 'lucide-vue-next'

const props = defineProps<{
  visible: boolean
  productTitle: string
  specLabel?: string
  priceDisplay: string
  requiresLogin: boolean
  canPurchase: boolean
  cannotPurchaseReason?: string
}>()

const emit = defineEmits<{
  buyNow: []
  goLogin: []
}>()

const { t } = useI18n()

const summaryLabel = computed(() => {
  const spec = String(props.specLabel || '').trim()
  if (spec && spec.toLowerCase() !== props.productTitle.toLowerCase()) {
    return `${props.productTitle} · ${spec}`
  }
  return props.productTitle
})
</script>
