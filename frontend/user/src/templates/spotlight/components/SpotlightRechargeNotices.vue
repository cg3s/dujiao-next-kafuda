<script setup lang="ts">
import { ChevronRight, KeyRound } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import RefundGuidance from '@/components/RefundGuidance.vue'
import { isHostedRechargeType } from '@/utils/directPurchase'
import type { RefundPolicy, RefundProduct } from '@/utils/refundGuidance'

defineProps<{ product?: RefundProduct; fulfillmentType?: string; policy?: RefundPolicy }>()
const { t } = useI18n()
</script>

<template>
  <div class="text-xs leading-relaxed text-foreground sm:text-[13px]">
    <details class="group">
      <summary class="flex min-h-10 cursor-pointer list-none items-center gap-2 rounded-lg hover:text-emerald-700 dark:hover:text-emerald-300 [&::-webkit-details-marker]:hidden">
        <KeyRound class="size-4 shrink-0 text-emerald-700 dark:text-emerald-400" aria-hidden="true" />
        {{ t(isHostedRechargeType(product?.fulfillment_type ?? fulfillmentType) ? 'spotlight.card.sessionNotice' : 'spotlight.card.authorizationNotice') }}
        <ChevronRight class="ml-auto size-3.5 shrink-0 text-muted-foreground group-open:rotate-90" aria-hidden="true" />
      </summary>
      <p class="mb-1 rounded-xl bg-secondary/55 px-3.5 py-3 text-muted-foreground">{{ t('spotlight.card.authorizationPrivacy') }}</p>
    </details>
    <RefundGuidance v-if="product || policy" :product="product" :policy="policy" />
  </div>
</template>
