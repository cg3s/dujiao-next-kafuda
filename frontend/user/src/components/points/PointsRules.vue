<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { CalendarDays, Gift, Info, ShieldCheck, Ticket, Zap } from 'lucide-vue-next'
import { DialogDescription, DialogTitle, TabsContent, TabsList, TabsRoot, TabsTrigger } from 'reka-ui'
import type { earningRules } from '@/utils/points'
import PointsSourceIcon from './PointsSourceIcon.vue'

const props = defineProps<{
  rules: ReturnType<typeof earningRules>
  bonus: number
  methods: string
  enabled: boolean
}>()
const { t, locale } = useI18n()
const sources = computed(() => props.bonus
  ? [{ kind: 'registration' as const, points: props.bonus, unit: undefined }, ...props.rules]
  : props.rules)
const redemption = [
  { icon: Gift, title: 'rewards', detail: 'member' },
  { icon: CalendarDays, title: 'dates', detail: 'periodRule' },
  { icon: Ticket, title: 'limit', detail: 'limitRule' },
  { icon: ShieldCheck, title: 'delivery', detail: 'keep' },
]
</script>

<template>
  <header class="shrink-0 px-4 pt-4 sm:px-6 sm:pt-5">
    <DialogTitle class="flex items-center gap-2 pr-9 text-xl font-bold">
      <span class="grid size-7 place-items-center rounded-full bg-gradient-to-br from-[#ffcf42] to-[#f7840c] shadow-sm">
        <Zap class="size-4 fill-white text-white" aria-hidden="true" />
      </span>
      {{ t('points.rules') }}
    </DialogTitle>
    <DialogDescription class="sr-only">{{ t('points.earn') }} · {{ t('points.use') }}</DialogDescription>
  </header>
  <TabsRoot :default-value="enabled && sources.length ? 'earn' : 'use'" class="flex min-h-0 flex-col">
    <TabsList class="mx-4 mt-4 mb-1 grid shrink-0 grid-cols-2 rounded-2xl bg-secondary p-1 sm:mx-6" :aria-label="t('points.rules')">
      <TabsTrigger v-for="key in ['earn', 'use']" :key="key" :value="key" type="button"
        class="min-h-10 rounded-xl px-2 text-sm font-bold text-ink-secondary transition-colors data-[state=active]:bg-card data-[state=active]:text-emerald-700 data-[state=active]:shadow-sm dark:data-[state=active]:text-emerald-300">
        {{ t('points.' + key) }}
      </TabsTrigger>
    </TabsList>
    <TabsContent value="earn" class="overflow-y-auto overscroll-contain px-4 pb-5 sm:px-6">
      <p v-if="!sources.length" class="py-8 text-center text-sm text-ink-secondary">{{ t('points.noEarnings') }}</p>
      <template v-else>
        <ul class="divide-y">
          <li v-for="rule in sources" :key="rule.kind" class="flex items-start gap-2.5 py-3.5 sm:gap-3">
            <PointsSourceIcon :kind="rule.kind" />
            <div class="min-w-0 flex-1">
              <div class="flex flex-wrap items-start justify-between gap-x-2 gap-y-1 text-[15px] font-bold">
                <strong>{{ t('points.sources.' + rule.kind) }}</strong>
                <span class="whitespace-nowrap text-emerald-700 tabular-nums dark:text-emerald-300">
                  {{ t('points.rewardPoints', { n: rule.points.toLocaleString(locale) }, rule.points) }}
                </span>
              </div>
              <p class="mt-0.5 text-[13px] leading-relaxed text-ink-secondary">
                {{ t('points.conditions.' + rule.kind, { methods, n: rule.unit?.toLocaleString(locale) }) }}
              </p>
            </div>
          </li>
        </ul>
        <div class="mt-1 flex items-start gap-2 rounded-xl bg-secondary p-3 text-xs leading-relaxed text-ink-secondary">
          <Info class="mt-0.5 size-4 shrink-0" aria-hidden="true" />
          <div class="space-y-1">
            <p v-if="rules.some(r => r.unit)">{{ t('points.calculation') }}</p>
            <p v-if="rules.some(r => r.kind !== 'checkin')">
              {{ t('points.reversals') }}
              <span v-if="rules.some(r => r.kind === 'order' || r.kind === 'first_order')">{{ t('points.onlineRefund') }}</span>
            </p>
            <p>{{ t('points.posting') }}</p>
          </div>
        </div>
      </template>
    </TabsContent>
    <TabsContent value="use" class="overflow-y-auto overscroll-contain px-4 pb-4 sm:px-6">
      <p v-if="!enabled" class="pt-4 text-sm text-ink-secondary">{{ t('points.disabled') }}</p>
      <ul v-else class="divide-y">
        <li v-for="row in redemption" :key="row.title" class="flex items-start gap-3 py-4">
          <span class="grid size-9 shrink-0 place-items-center rounded-xl bg-emerald-500/10 text-emerald-700 dark:bg-emerald-500/15 dark:text-emerald-300">
            <component :is="row.icon" class="size-5" aria-hidden="true" />
          </span>
          <div class="space-y-1 text-sm leading-relaxed">
            <strong>{{ t('points.usage.' + row.title) }}</strong>
            <p class="text-ink-secondary">{{ t('points.' + row.detail) }}</p>
          </div>
        </li>
      </ul>
    </TabsContent>
  </TabsRoot>
</template>
