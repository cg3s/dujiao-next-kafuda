<template>
  <div
    data-testid="group-checkout-banner"
    class="flex flex-wrap items-start gap-3 rounded-2xl border border-emerald-500/30 bg-emerald-500/8 px-4 py-3 text-sm text-emerald-950 dark:border-emerald-400/30 dark:bg-emerald-500/12 dark:text-emerald-100"
  >
    <div class="flex min-w-0 flex-1 flex-col gap-1">
      <div class="flex flex-wrap items-center gap-2">
        <GroupOrderBadge role="member" />
        <span class="font-semibold">{{ t('groupBuy.checkoutBannerTitle') }}</span>
      </div>
      <p class="text-xs leading-relaxed text-emerald-900/80 dark:text-emerald-200/85">
        <template v-if="quote && quoteValid(quote, now)">
          {{ t('groupBuy.checkoutBannerReward', { reward: quote.team.reward }) }}
        </template>
        <template v-else>
          {{ t('groupBuy.checkoutBannerPending') }}
        </template>
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { type GroupQuote, quoteValid } from '@/utils/groupBuy'
import { useGroupTime } from '@/composables/useGroupTime'
import GroupOrderBadge from './GroupOrderBadge.vue'

defineProps<{ quote: GroupQuote | null }>()
const { t } = useI18n()
const { now } = useGroupTime()
</script>
