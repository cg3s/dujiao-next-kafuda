<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { ChevronRight, TicketPercent } from 'lucide-vue-next'
import type { SpotlightPromotion } from '../utils/spotlightPromotions'

defineProps<{ promotion: SpotlightPromotion }>()
const { t } = useI18n()
</script>

<template>
  <RouterLink
    :to="promotion.to"
    class="group flex min-h-11 w-full items-center gap-2 rounded-xl border border-transparent bg-[var(--sp-emerald-soft)] px-2.5 py-2 text-xs text-emerald-800 transition-colors hover:border-emerald-500/50 sm:px-3 sm:text-[13px] dark:text-emerald-300"
  >
    <TicketPercent class="size-4 shrink-0 -rotate-12" aria-hidden="true" />
    <span class="flex min-w-0 flex-1 flex-wrap items-center gap-x-2 gap-y-0.5 leading-normal">
      <strong class="min-w-0 font-semibold [overflow-wrap:anywhere]">{{ promotion.name }}</strong>
      <span class="tabular-nums">{{ promotion.saving ? t('spotlight.promotions.saved', { amount: promotion.saving }) : promotion.hint }}</span>
    </span>
    <span class="inline-flex shrink-0 items-center gap-0.5 font-medium">
      {{ t('spotlight.promotions.viewDetails') }}
      <ChevronRight class="size-3.5 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
    </span>
  </RouterLink>
</template>
