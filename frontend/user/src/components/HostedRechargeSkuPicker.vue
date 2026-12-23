<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Check, Compass, X } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { formatDirectCreditPlanLabel, type DirectSkuSpecOption, type HostedSkuChoice } from '@/utils/directPurchase'
import RechargeSelfCheckSheet from './RechargeSelfCheckSheet.vue'

const props = defineProps<{
  plans: DirectSkuSpecOption[]
  activePlan: string
  regions: HostedSkuChoice[]
  channels: HostedSkuChoice[]
  compactSingleOption?: boolean
}>()

const emit = defineEmits<{
  selectPlan: [plan: string]
  selectSku: [id: number]
}>()

const { t } = useI18n()
const selfCheckOpen = ref(false)
const appliedSummary = ref('')

watch(() => props.plans, () => {
  appliedSummary.value = ''
})

function handleSelfCheckApplied(summary: string) {
  appliedSummary.value = summary
}

const planGroups = computed(() => {
  const subscriptions: DirectSkuSpecOption[] = []
  const credits: DirectSkuSpecOption[] = []
  for (const plan of props.plans) {
    const isCredit = plan.group === 'credits' || (!plan.group && plan.value.startsWith('codex_'))
    if (isCredit) {
      credits.push(plan.defaultLabel ? plan : { ...plan, label: formatDirectCreditPlanLabel(plan.label) })
    } else {
      subscriptions.push(plan)
    }
  }
  return [
    { key: 'subscriptions', plans: subscriptions },
    { key: 'credits', plans: credits },
  ].filter(group => group.plans.length > 0)
})

const choiceGroups = computed(() => [
  { key: 'regionTitle', options: props.regions },
  { key: 'channelTitle', options: props.channels },
].filter(group => group.options.length > 0))
</script>

<template>
  <div class="space-y-4">
    <div class="space-y-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-sm font-semibold">{{ t('hostedRecharge.planTitle') }}</h2>
        <button
          v-if="plans.length > 0"
          type="button"
          class="group inline-flex items-center gap-1 rounded-full border border-emerald-500/35 bg-emerald-500/10 px-2.5 py-1 text-xs font-semibold text-emerald-700 transition-colors hover:border-emerald-500 hover:bg-emerald-500/15 dark:text-emerald-300"
          @click="selfCheckOpen = true"
        >
          <Compass class="size-3.5 shrink-0" aria-hidden="true" />
          <span>{{ t('hostedRecharge.selfCheck.trigger') }}</span>
          <ArrowRight class="size-3 shrink-0 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
        </button>
      </div>
      <div
        v-if="appliedSummary"
        role="status"
        class="flex items-center justify-between gap-2 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3 py-1.5 text-xs font-medium text-emerald-800 dark:text-emerald-200"
      >
        <span class="truncate">{{ t('hostedRecharge.selfCheck.appliedTip', { label: appliedSummary }) }}</span>
        <button type="button" class="shrink-0 opacity-70 hover:opacity-100" :aria-label="t('hostedRecharge.selfCheck.close')" @click="appliedSummary = ''">
          <X class="size-3.5" aria-hidden="true" />
        </button>
      </div>
      <fieldset v-for="group in planGroups" :key="group.key" class="min-w-0">
        <legend v-if="planGroups.length > 1 || group.key === 'credits'" class="mb-1.5 text-xs font-medium text-muted-foreground">
          {{ t(`hostedRecharge.${group.key}`) }}
        </legend>
        <div class="recharge-options flex flex-wrap gap-1.5" :data-group="group.key" :data-count="group.plans.length">
          <button
            v-for="plan in group.plans"
            :key="plan.value"
            type="button"
            class="min-h-10 rounded-lg border px-3 py-1.5 text-sm font-medium tabular-nums transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary"
            :class="plan.value === activePlan
              ? 'border-primary bg-primary text-primary-foreground'
              : 'border-border bg-card text-foreground hover:border-primary/60'"
            :aria-pressed="plan.value === activePlan"
            @click="emit('selectPlan', plan.value)"
          >
            {{ plan.label }}
          </button>
        </div>
      </fieldset>
    </div>

    <template v-for="group in choiceGroups" :key="group.key">
      <div
        v-if="compactSingleOption && group.options.length === 1 && group.options[0]"
        class="flex items-center justify-between gap-3 rounded-[13px] bg-secondary/55 px-3.5 py-2.5 text-xs"
      >
        <span class="font-medium text-muted-foreground">
          {{ group.key === 'regionTitle' ? t('spotlight.card.singleRegionLabel') : t('spotlight.card.singleChannelLabel') }}
        </span>
        <span class="inline-flex min-w-0 items-center gap-1.5 font-semibold text-foreground">
          <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-primary" aria-hidden="true" />
          <span class="truncate">{{ group.options[0].label }}</span>
        </span>
      </div>

      <fieldset v-else class="min-w-0 border-t pt-3">
        <legend class="pr-2 text-sm font-semibold">{{ t(`hostedRecharge.${group.key}`) }}</legend>
        <div class="grid grid-cols-2 gap-2">
          <button
            v-for="option in group.options"
            :key="option.id"
            type="button"
            class="flex min-h-14 min-w-0 flex-col items-start gap-1 rounded-lg border px-3 py-2 text-left transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-50"
            :class="option.selected ? 'border-primary bg-primary/10' : 'border-border bg-card enabled:hover:border-primary/60'"
            :aria-pressed="option.selected"
            :disabled="!option.available"
            @click="!option.selected && emit('selectSku', option.id)"
          >
            <span class="flex w-full items-start justify-between gap-1">
              <span class="min-w-0 break-words text-sm font-semibold leading-tight">{{ option.label }}</span>
              <Check v-if="option.selected" class="size-4 shrink-0 text-primary" aria-hidden="true" />
            </span>
            <span class="flex flex-wrap items-center gap-x-1.5 gap-y-0.5">
              <span class="text-xs tabular-nums text-muted-foreground">
                {{ option.available ? option.price : t('directPurchase.unavailable') }}
              </span>
              <Badge v-if="option.lowest" variant="success" size="xs">{{ t('directPurchase.lowestPriceTag') }}</Badge>
            </span>
          </button>
        </div>
      </fieldset>
    </template>

    <RechargeSelfCheckSheet
      :open="selfCheckOpen"
      :plans="plans"
      :active-plan="activePlan"
      :regions="regions"
      @close="selfCheckOpen = false"
      @select-plan="emit('selectPlan', $event)"
      @select-sku="emit('selectSku', $event)"
      @applied="handleSelfCheckApplied"
    />
  </div>
</template>
