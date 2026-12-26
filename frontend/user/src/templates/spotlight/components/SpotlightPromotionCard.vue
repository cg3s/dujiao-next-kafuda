<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Clock3, TicketPercent } from 'lucide-vue-next'
import type { SpotlightPromotion } from '../utils/spotlightPromotions'
import { useSpotlightCountdown } from '../utils/useSpotlightOffers'

const props = defineProps<{ promotion: SpotlightPromotion }>()
const { t, locale } = useI18n()
const countdown = useSpotlightCountdown(() => props.promotion.endsAt)
const deadline = computed(() => {
  const end = props.promotion.endsAt
  if (end == null) return null
  const date = new Intl.DateTimeFormat(locale.value, {
    month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
  }).format(end)
  return { iso: new Date(end).toISOString(), label: t('spotlight.promotions.deadline', { date }) }
})
</script>

<template>
  <RouterLink
    :to="promotion.to"
    class="group block rounded-[15px] border border-emerald-600/15 bg-[var(--sp-emerald-soft)] px-3 py-2.5 text-emerald-800 transition-colors hover:border-emerald-500/50 dark:text-emerald-300"
  >
    <div class="flex items-center gap-2 sm:gap-3">
      <TicketPercent class="size-5 shrink-0 -rotate-12" />
      <div class="min-w-0 flex-1 border-l border-dashed border-current/25 pl-2 sm:pl-3">
        <div class="text-[13px] font-semibold [overflow-wrap:anywhere]">{{ promotion.name }}</div>
        <div class="mt-0.5 text-balance text-xs leading-relaxed">{{ promotion.hint }}</div>
      </div>
      <span class="flex shrink-0 items-center gap-0.5 text-xs font-medium">
        {{ promotion.count > 1 ? t('spotlight.promotions.more', { count: promotion.count }) : t('spotlight.promotions.details') }}
        <ChevronRight class="size-3.5 transition-transform group-hover:translate-x-0.5" />
      </span>
    </div>
    <div v-if="deadline && countdown" class="mt-2 flex flex-wrap items-center justify-between gap-x-2 gap-y-1.5 border-t border-dashed border-current/20 pt-2 text-xs">
      <time :datetime="deadline.iso" class="flex items-center gap-1.5 whitespace-nowrap font-medium">
        <Clock3 class="size-3.5" aria-hidden="true" />
        {{ deadline.label }}
      </time>
      <span v-if="countdown.digits" role="timer" class="inline-flex items-center gap-1.5 whitespace-nowrap font-semibold"
        :class="countdown.lastHour ? 'text-red-700 dark:text-red-300' : 'text-orange-800 dark:text-orange-300'">
        {{ countdown.lastHour ? t('spotlight.promotions.finalHour') : t('spotlight.promotions.onlyLeft') }}
        <span class="inline-flex items-center gap-0.5 font-mono text-sm font-bold tabular-nums">
          <template v-for="(part, index) in countdown.digits" :key="index">
            <span v-if="index">:</span>
            <span class="rounded-[5px] px-1 py-0.5" :class="countdown.lastHour
              ? 'bg-red-700 text-white dark:bg-red-300 dark:text-red-950'
              : 'bg-orange-100 dark:bg-orange-950'">{{ part }}</span>
          </template>
        </span>
      </span>
      <span v-else role="timer" class="whitespace-nowrap font-semibold leading-6 tabular-nums">
        {{ t('spotlight.promotions.daysLeft', { days: countdown.days, hours: countdown.hours }) }}
      </span>
    </div>
    <div v-else-if="!deadline" class="mt-2 border-t border-dashed border-current/20 pt-2 text-xs">
      {{ t('spotlight.promotions.ongoing') }}
    </div>
  </RouterLink>
</template>
