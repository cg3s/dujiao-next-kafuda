<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, Check, Compass, X } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { formatDirectCreditPlanLabel, type DirectSkuSpecOption, type HostedSkuChoice } from '@/utils/directPurchase'
import { isMemberView } from '@/utils/memberView'
import RechargeSelfCheckSheet, { type SelfCheckPosition } from './RechargeSelfCheckSheet.vue'

export interface ProductSelfCheckConfig {
  enabled?: boolean
  position?: SelfCheckPosition
  trigger_mode?: 'manual' | 'auto_once'
  entry_position?: 'plan_header' | 'bottom_actions'
}

const props = defineProps<{
  plans: DirectSkuSpecOption[]
  activePlan: string
  regions: HostedSkuChoice[]
  channels: HostedSkuChoice[]
  compactSingleOption?: boolean
  tabbedGroups?: boolean
  selfCheck?: ProductSelfCheckConfig | null
  productKey?: string | number
}>()

const emit = defineEmits<{
  selectPlan: [plan: string]
  selectSku: [id: number]
}>()

const { t } = useI18n()
const selfCheckOpen = ref(false)
const appliedSummary = ref('')

const selfCheckSettings = computed(() => {
  const raw = props.selfCheck
  const position: SelfCheckPosition = raw?.position === 'center' || raw?.position === 'right' || raw?.position === 'left'
    ? raw.position
    : 'bottom'
  return {
    enabled: raw?.enabled ?? true,
    position,
    triggerMode: raw?.trigger_mode === 'auto_once' ? 'auto_once' as const : 'manual' as const,
    entryPosition: raw?.entry_position === 'bottom_actions' ? 'bottom_actions' as const : 'plan_header' as const,
  }
})

const canShowSelfCheck = computed(() => selfCheckSettings.value.enabled && props.plans.length > 0)

function maybeAutoOpenSelfCheck() {
  if (typeof window === 'undefined' || isMemberView()) return
  if (!canShowSelfCheck.value || selfCheckSettings.value.triggerMode !== 'auto_once') return
  if (selfCheckOpen.value || document.querySelector('[aria-modal="true"]')) return
  const key = `dj_self_check_seen:${props.productKey ?? 'default'}`
  try {
    if (window.localStorage.getItem(key) === '1') return
    window.localStorage.setItem(key, '1')
  } catch {
    return
  }
  selfCheckOpen.value = true
}

onMounted(maybeAutoOpenSelfCheck)

watch(
  [() => props.productKey, () => props.plans.length, () => selfCheckSettings.value.enabled, () => selfCheckSettings.value.triggerMode],
  () => { maybeAutoOpenSelfCheck() },
)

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

const activePlanGroupKey = computed(() => {
  const found = planGroups.value.find(group => group.plans.some(plan => plan.value === props.activePlan))
  return found?.key ?? planGroups.value[0]?.key ?? 'subscriptions'
})

const visiblePlanGroups = computed(() => {
  if (!props.tabbedGroups || planGroups.value.length <= 1) return planGroups.value
  return planGroups.value.filter(group => group.key === activePlanGroupKey.value)
})

function switchPlanGroup(groupKey: string) {
  const target = planGroups.value.find(group => group.key === groupKey)
  if (!target?.plans.length) return
  if (target.plans.some(plan => plan.value === props.activePlan)) return
  emit('selectPlan', target.plans[0]!.value)
}

const choiceGroups = computed(() => [
  { key: 'regionTitle', options: props.regions },
  { key: 'channelTitle', options: props.channels },
].filter(group => group.options.length > 0))
</script>

<template>
  <div class="flex flex-col gap-4">
    <div class="space-y-2.5">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex w-full flex-wrap items-center justify-between gap-2 sm:w-auto sm:justify-start sm:gap-2.5">
          <h2 class="text-sm font-semibold">{{ t('hostedRecharge.planTitle') }}</h2>
          <button
            v-if="canShowSelfCheck && selfCheckSettings.entryPosition === 'plan_header'"
            type="button"
            class="group inline-flex items-center gap-1 rounded-full border border-emerald-500/35 bg-emerald-500/10 px-2.5 py-1 text-xs font-semibold text-emerald-700 transition-colors hover:border-emerald-500 hover:bg-emerald-500/15 dark:text-emerald-300 sm:hidden"
            @click="selfCheckOpen = true"
          >
            <Compass class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{ t('hostedRecharge.selfCheck.trigger') }}</span>
            <ArrowRight class="size-3 shrink-0 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
          </button>
          <div
            v-if="tabbedGroups && planGroups.length > 1"
            role="tablist"
            :aria-label="t('hostedRecharge.planTitle')"
            class="grid w-full grid-cols-2 rounded-xl bg-secondary/80 p-0.5 text-xs font-semibold sm:inline-flex sm:w-auto"
          >
            <button
              v-for="group in planGroups"
              :key="group.key"
              type="button"
              role="tab"
              :aria-selected="group.key === activePlanGroupKey"
              class="rounded-[9px] px-2.5 py-1.5 text-center transition-all sm:py-1"
              :class="group.key === activePlanGroupKey
                ? 'bg-card text-foreground shadow-xs'
                : 'text-muted-foreground hover:text-foreground'"
              @click="switchPlanGroup(group.key)"
            >
              {{ t(`hostedRecharge.${group.key}`) }}
            </button>
          </div>
        </div>
        <button
          v-if="canShowSelfCheck && selfCheckSettings.entryPosition === 'plan_header'"
          type="button"
          class="group hidden items-center gap-1 rounded-full border border-emerald-500/35 bg-emerald-500/10 px-2.5 py-1 text-xs font-semibold text-emerald-700 transition-colors hover:border-emerald-500 hover:bg-emerald-500/15 dark:text-emerald-300 sm:inline-flex"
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
      <fieldset v-for="group in visiblePlanGroups" :key="group.key" class="min-w-0">
        <legend v-if="!tabbedGroups && (planGroups.length > 1 || group.key === 'credits')" class="mb-1.5 text-xs font-medium text-muted-foreground">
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

      <fieldset v-else class="min-w-0 border-t border-border/70 pt-3">
        <legend class="mb-2 pr-2 text-xs font-semibold text-foreground">{{ t(`hostedRecharge.${group.key}`) }}</legend>
        <div
          class="recharge-choice-grid grid gap-2"
          :class="group.options.length === 3 ? 'grid-cols-2 sm:grid-cols-3' : 'grid-cols-2'"
          :data-count="group.options.length"
        >
          <button
            v-for="option in group.options"
            :key="option.id"
            type="button"
            class="flex min-h-[54px] min-w-0 flex-col items-start justify-between gap-1 rounded-xl border px-2 py-2 text-left transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary disabled:cursor-not-allowed disabled:opacity-50 sm:min-h-[56px] sm:px-3"
            :class="option.selected ? 'border-primary bg-primary/8 ring-1 ring-primary/15' : 'border-border bg-card enabled:hover:border-primary/60'"
            :aria-pressed="option.selected"
            :disabled="!option.available"
            @click="!option.selected && emit('selectSku', option.id)"
          >
            <span class="flex w-full items-center justify-between gap-1">
              <span class="min-w-0 truncate text-xs font-bold leading-tight sm:text-[13px]">{{ option.label }}</span>
              <Badge v-if="option.lowest" variant="success" size="xs">{{ t('directPurchase.lowestPriceTag') }}</Badge>
              <Check v-else-if="option.selected" class="size-3.5 shrink-0 text-primary" aria-hidden="true" />
            </span>
            <span class="w-full truncate font-mono text-[11px] font-semibold tabular-nums text-muted-foreground sm:text-xs">
              {{ option.available ? option.price : t('directPurchase.unavailable') }}
            </span>
          </button>
        </div>
      </fieldset>
    </template>

    <div v-if="canShowSelfCheck && selfCheckSettings.entryPosition === 'bottom_actions'" class="mt-auto border-t border-border/60 pt-5 sm:pt-7">
      <button
        type="button"
        class="group flex w-full items-center justify-center gap-1.5 rounded-xl border border-emerald-500/35 bg-emerald-500/10 px-3 py-2 text-xs font-semibold text-emerald-700 transition-colors hover:border-emerald-500 hover:bg-emerald-500/15 dark:text-emerald-300"
        @click="selfCheckOpen = true"
      >
        <Compass class="size-3.5 shrink-0" aria-hidden="true" />
        <span>{{ t('hostedRecharge.selfCheck.trigger') }}</span>
        <ArrowRight class="size-3 shrink-0 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
      </button>
    </div>

    <RechargeSelfCheckSheet
      v-if="canShowSelfCheck"
      :open="selfCheckOpen"
      :position="selfCheckSettings.position"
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
