<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, Clock3, TicketPercent } from 'lucide-vue-next'
import { useRoute } from 'vue-router'
import type { SpotlightOffer } from '../../spotlight/utils/spotlightPromotions'
import { buildSpotlightProductRoute } from '../../spotlight/utils/spotlightShowcase'
import { useSpotlightCountdown } from '../../spotlight/utils/useSpotlightOffers'

const props = defineProps<{
  offer: SpotlightOffer
  count: number
  hint: string
  selection: Record<string, string | undefined>
}>()
const route = useRoute()
const { t, locale } = useI18n()
const target = computed(() => ({
  path: '/promotions',
  query: { ...buildSpotlightProductRoute('', route.query).query, ...props.selection },
}))
const countdown = useSpotlightCountdown(() => props.offer.endsAt)
const deadline = computed(() => props.offer.endsAt && new Intl.DateTimeFormat(locale.value, {
  month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', hourCycle: 'h23',
}).format(props.offer.endsAt))
</script>

<template>
  <RouterLink :to="target" class="block rounded-2xl border border-primary/20 bg-primary/5 px-3 py-2.5 text-xs text-primary transition-colors hover:border-primary/60">
    <div class="flex items-center gap-2">
      <TicketPercent class="size-4 shrink-0 -rotate-12" />
      <div class="min-w-0 flex-1 space-y-1 [overflow-wrap:anywhere]">
        <div class="text-[13px] font-bold">{{ offer.rule.name || t('spotlight.promotions.title') }}</div>
        <div class="leading-relaxed">{{ hint }}</div>
      </div>
      <span class="inline-flex shrink-0 items-center font-semibold">
        {{ count > 1 ? t('spotlight.promotions.more', { count }) : t('spotlight.promotions.details') }}
        <ChevronRight class="size-3.5" />
      </span>
    </div>
    <div v-if="deadline && countdown" class="mt-2 flex flex-wrap items-center justify-between gap-1.5 border-t border-dashed border-primary/25 pt-2 font-medium">
      <time :datetime="offer.rule.ends_at" class="inline-flex items-center gap-1.5">
        <Clock3 class="size-3.5" />{{ t('spotlight.promotions.deadline', { date: deadline }) }}
      </time>
      <span v-if="countdown.digits" role="timer" class="inline-flex items-center gap-1.5 font-semibold"
        :class="countdown.lastHour ? 'text-red-700 dark:text-red-300' : 'text-orange-800 dark:text-orange-300'">
        {{ t(countdown.lastHour ? 'spotlight.promotions.finalHour' : 'spotlight.promotions.onlyLeft') }}
        <strong class="rounded-md px-1.5 py-0.5 font-mono text-sm tabular-nums"
          :class="countdown.lastHour ? 'bg-red-700 text-white' : 'bg-orange-100 dark:bg-orange-950'">{{ countdown.digits.join(':') }}</strong>
      </span>
      <span v-else role="timer">{{ t('spotlight.promotions.daysLeft', { days: countdown.days, hours: countdown.hours }) }}</span>
    </div>
  </RouterLink>
</template>
