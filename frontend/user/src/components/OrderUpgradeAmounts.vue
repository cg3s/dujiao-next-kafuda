<script setup lang="ts">
import { ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronDown, Info } from 'lucide-vue-next'
import type { OrderPriceAdjustment } from '../composables/useOrderRechargePanel'
import type { OrderDisplayData } from '../utils/orderPresentation'

defineProps<{
  order: Pick<OrderDisplayData, 'total_amount' | 'currency'>
  adjustment: OrderPriceAdjustment
}>()

const { t } = useI18n()
const expanded = ref(false)
const descriptionId = useId()
</script>

<template>
  <div class="min-w-0 max-w-full max-sm:w-full">
    <div class="grid min-w-0 max-w-full grid-cols-2 items-end gap-x-3 tabular-nums max-sm:w-full sm:grid-cols-[auto_auto] sm:gap-x-5 sm:text-right"
      data-testid="hosted-price-adjustment">
      <div class="min-w-0 space-y-1">
        <div class="text-xs leading-5 text-muted-foreground">{{ t('orderDetail.itemPaidAmountLabel') }}</div>
        <div class="text-xl font-bold leading-tight tracking-tight text-foreground wrap-anywhere sm:text-[22px]">
          {{ order.total_amount || '-' }} <span v-if="order.currency" class="text-xs font-semibold tracking-normal">{{ order.currency }}</span>
        </div>
      </div>
      <button type="button" :aria-controls="descriptionId" :aria-expanded="expanded"
        class="group min-w-0 space-y-1 border-l pl-3 text-left text-emerald-700 focus-visible:outline-2 focus-visible:outline-offset-4 max-sm:@container/adjustment sm:pl-5 sm:text-right dark:text-emerald-400"
        @click="expanded = !expanded">
        <span class="flex items-center gap-x-1 text-xs font-semibold leading-5 sm:justify-end">
          <span class="min-w-0 wrap-anywhere group-hover:underline">{{ t('hostedRecharge.summary.priceAdjustmentTitle') }}</span>
          <span class="shrink-0 rounded-md bg-emerald-500/10 px-1.5 text-[11px] font-medium @max-[8.5rem]/adjustment:sr-only dark:bg-emerald-400/15">
            {{ t('hostedRecharge.summary.priceAdjustmentSynced') }}
          </span>
          <ChevronDown class="size-3.5 shrink-0 transition-transform group-aria-expanded:rotate-180" aria-hidden="true" />
        </span>
        <span class="block text-xl font-bold leading-tight tracking-tight wrap-anywhere sm:text-[22px]">
          {{ adjustment.amount }} <span class="text-xs font-semibold tracking-normal">{{ adjustment.currency }}</span>
        </span>
      </button>
    </div>
    <div v-show="expanded" :id="descriptionId" class="mt-2 w-0 min-w-full basis-full">
      <div class="flex items-start gap-2 rounded-xl bg-emerald-500/10 px-3.5 py-3 text-xs leading-relaxed text-foreground dark:bg-emerald-400/10">
        <Info class="mt-0.5 size-4 shrink-0 text-emerald-700 dark:text-emerald-400" aria-hidden="true" />
        <p>{{ t('hostedRecharge.summary.priceAdjustmentDesc') }}</p>
      </div>
    </div>
  </div>
</template>
