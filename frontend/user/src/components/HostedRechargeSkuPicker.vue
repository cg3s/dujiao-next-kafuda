<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { queryChoice, usePageQuery, usePageState } from '@/composables/usePageQuery'
import { ArrowRight, Check, ChevronRight, Compass, Sparkles, X, Zap } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import SmsCountryFlag from './sms/SmsCountryFlag.vue'
import { formatDirectCreditPlanLabel, isDirectCreditPlanOption, type DirectSkuSpecOption, type HostedSkuChoice } from '@/utils/directPurchase'
import {
  buildHostedPlanComparisonModel,
  CHATGPT_TIER_CHIP_KEYS,
} from '@/utils/hostedPlanComparison'
import { isMemberView } from '@/utils/memberView'
import HostedPlanComparisonSheet from './HostedPlanComparisonSheet.vue'
import RechargeSelfCheckSheet, { type SelfCheckPosition } from './RechargeSelfCheckSheet.vue'

export type PlanGroupTabStyle = 'cards' | 'segmented' | 'underline' | 'header_pill'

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
  compactStorefront?: boolean
  tabbedGroups?: boolean
  groupTabStyle?: PlanGroupTabStyle | string | null
  hideGroupTabs?: boolean
  planPrices?: Record<string, string> | null
  selfCheck?: ProductSelfCheckConfig | null
  productKey?: string | number
}>()

const emit = defineEmits<{
  selectPlan: [plan: string]
  selectSku: [id: number]
}>()

const { t } = useI18n()
const route = useRoute()
const patchQuery = usePageQuery()
const sheet = ref('')
usePageState({ sheet: queryChoice(sheet, ['compare', 'check']) }, {
  enabled: () => route.name === 'home' || route.name === 'product-detail',
})
const selfCheckOpen = computed(() => sheet.value === 'check')
const planCompareOpen = computed(() => sheet.value === 'compare')
const appliedSummary = ref('')

function closeSheet() {
  patchQuery(sheet.value === 'compare'
    ? { comparePlan: undefined, compareWith: undefined, diff: undefined }
    : { checkStep: undefined, checkTier: undefined, checkRegion: undefined, checkSku: undefined })
  sheet.value = ''
}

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
  if (sheet.value || route.query.panel || route.query.sku || route.query.plan || document.querySelector('[aria-modal="true"]')) return
  const key = `dj_self_check_seen:${props.productKey ?? 'default'}`
  try {
    if (window.localStorage.getItem(key) === '1') return
    window.localStorage.setItem(key, '1')
  } catch {
    return
  }
  sheet.value = 'check'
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
    const isCredit = isDirectCreditPlanOption(plan)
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

const resolvedGroupTabStyle = computed<PlanGroupTabStyle>(() => {
  const raw = String(props.groupTabStyle || '').trim().toLowerCase()
  if (raw === 'segmented' || raw === 'underline' || raw === 'header_pill' || raw === 'cards') {
    return raw
  }
  return 'cards'
})

const showGroupTabs = computed(() =>
  Boolean(props.tabbedGroups) && !props.hideGroupTabs && planGroups.value.length > 1,
)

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

const comparisonModel = computed(() =>
  buildHostedPlanComparisonModel(props.plans, props.activePlan, props.planPrices),
)

const activeTierChips = computed(() => {
  const tier = comparisonModel.value.activeTier
  if (!tier) return []
  const chips = CHATGPT_TIER_CHIP_KEYS[tier.tierKey] ?? []
  if (!props.compactStorefront) return chips
  return tier.tierKey === 'plus' ? chips.filter(key => !['dotsAssistant', 'noAds'].includes(key)) : chips.slice(0, 3)
})
</script>

<template>
  <div class="flex flex-col" :class="compactStorefront ? 'gap-2.5 lg:gap-4' : 'gap-4'">
    <div :class="compactStorefront ? 'flex flex-col gap-2 lg:gap-2.5' : 'space-y-3'">
      <!-- Header Row: Plan Title + Optional Inline Pill (Scheme 4 fallback) + Self-Check Entry -->
      <div class="flex flex-wrap items-center justify-between gap-1 sm:gap-2">
        <h2 class="text-sm font-semibold">
          <slot name="plan-title">{{ t(!compactStorefront ? 'hostedRecharge.planTitle' : activePlanGroupKey === 'credits' ? 'spotlight.card.selectCredits' : 'spotlight.card.selectPlan') }}</slot>
        </h2>

        <div class="flex min-w-0 flex-wrap items-center justify-end gap-1 sm:gap-2">
          <button
            v-if="compactStorefront && comparisonModel.activeTier && comparisonModel.canCompare"
            type="button"
            class="inline-flex min-h-7 items-center gap-0.5 text-xs font-semibold text-emerald-700 hover:underline dark:text-emerald-300"
            @click="sheet = 'compare'"
          >
            {{ t('spotlight.card.comparePlans') }}
            <ChevronRight class="size-3.5" aria-hidden="true" />
          </button>
          <!-- Style 4 (standalone fallback when not rendered in SpotlightProductHeader) -->
          <div
            v-if="showGroupTabs && resolvedGroupTabStyle === 'header_pill'"
            role="tablist"
            :aria-label="t('hostedRecharge.planTitle')"
            class="inline-flex items-center gap-1 rounded-full border border-border bg-card p-1 shadow-xs"
          >
            <button
              v-for="group in planGroups"
              :key="group.key"
              type="button"
              role="tab"
              :aria-selected="group.key === activePlanGroupKey"
              class="inline-flex items-center gap-1 rounded-full px-3 py-1 text-xs font-bold transition-all"
              :class="group.key === activePlanGroupKey
                ? (group.key === 'credits' ? 'bg-emerald-600 text-white' : 'bg-foreground text-background')
                : (group.key === 'credits' ? 'text-emerald-700 hover:bg-emerald-500/10 dark:text-emerald-300' : 'text-foreground/75 hover:text-foreground')"
              @click="switchPlanGroup(group.key)"
            >
              <span
                v-if="group.key === 'credits'"
                class="size-1.5 rounded-full motion-safe:animate-pulse"
                :class="group.key === activePlanGroupKey ? 'bg-white' : 'bg-emerald-500'"
                aria-hidden="true"
              />
              <span>{{ t(`hostedRecharge.groupShort.${group.key}`) }}</span>
            </button>
          </div>

          <button
            v-if="canShowSelfCheck && selfCheckSettings.entryPosition === 'plan_header'"
            type="button"
            class="group inline-flex items-center gap-1 rounded-full border border-emerald-500/35 bg-emerald-500/10 px-1.5 py-1 text-xs font-semibold text-emerald-700 transition-colors hover:border-emerald-500 hover:bg-emerald-500/15 sm:px-2.5 dark:text-emerald-300"
            @click="sheet = 'check'"
          >
            <Compass class="size-3.5 shrink-0" aria-hidden="true" />
            <span>{{ t('hostedRecharge.selfCheck.trigger') }}</span>
            <ArrowRight class="size-3 shrink-0 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
          </button>
        </div>
      </div>

      <div
        v-if="compactStorefront && showGroupTabs && (resolvedGroupTabStyle === 'cards' || resolvedGroupTabStyle === 'segmented')"
        class="order-first grid grid-cols-2 gap-1 rounded-xl bg-secondary p-1"
        role="group"
        :aria-label="t('hostedRecharge.planTitle')"
      >
        <button
          v-for="group in planGroups"
          :key="group.key"
          type="button"
          :aria-pressed="group.key === activePlanGroupKey"
          class="inline-flex min-h-9 min-w-0 items-center justify-center gap-1.5 rounded-[9px] px-1 text-[13px] font-semibold transition-colors sm:min-h-10 sm:text-sm"
          :class="group.key === activePlanGroupKey ? 'bg-card text-emerald-700 shadow-sm dark:text-emerald-300' : 'text-muted-foreground hover:text-foreground'"
          @click="switchPlanGroup(group.key)"
        >
          <Zap v-if="group.key === 'credits'" class="size-4 shrink-0" aria-hidden="true" />
          <Sparkles v-else class="size-4 shrink-0" aria-hidden="true" />
          <span class="min-w-0 [overflow-wrap:anywhere]">{{ t(`hostedRecharge.${group.key}`) }}</span>
        </button>
      </div>

      <div
        v-else-if="showGroupTabs && resolvedGroupTabStyle === 'cards'"
        role="tablist"
        :aria-label="t('hostedRecharge.planTitle')"
        class="grid grid-cols-2 gap-2"
      >
        <button
          v-for="group in planGroups"
          :key="group.key"
          type="button"
          role="tab"
          :aria-selected="group.key === activePlanGroupKey"
          class="group relative flex items-start gap-2 rounded-2xl border p-2.5 text-left transition-all sm:gap-2.5 sm:p-3"
          :class="group.key === activePlanGroupKey
            ? 'border-emerald-600/70 bg-emerald-500/10 ring-1 ring-emerald-500/25 shadow-xs'
            : (group.key === 'credits'
              ? 'border-border bg-card hover:border-emerald-500/45'
              : 'border-border bg-card hover:border-foreground/35')"
          @click="switchPlanGroup(group.key)"
        >
          <span
            class="grid size-7 shrink-0 place-items-center rounded-xl transition-colors sm:size-8"
            :class="group.key === activePlanGroupKey
              ? 'bg-emerald-600 text-white'
              : (group.key === 'credits' ? 'bg-emerald-500/10 text-emerald-700 dark:text-emerald-300' : 'bg-secondary text-muted-foreground')"
            aria-hidden="true"
          >
            <Zap v-if="group.key === 'credits'" class="size-3.5 sm:size-4" />
            <Sparkles v-else class="size-3.5 sm:size-4" />
          </span>
          <span class="min-w-0 flex-1">
            <span class="flex items-center justify-between gap-1">
              <span class="truncate text-xs font-bold text-foreground">{{ t(`hostedRecharge.${group.key}`) }}</span>
              <span
                class="shrink-0 rounded-md px-1.5 py-0.5 font-mono text-[10px] font-semibold"
                :class="group.key === activePlanGroupKey
                  ? 'bg-emerald-600/15 text-emerald-700 dark:text-emerald-300'
                  : 'bg-secondary text-muted-foreground'"
              >
                {{ t('hostedRecharge.groupTierCount', { count: group.plans.length }) }}
              </span>
            </span>
            <span class="mt-0.5 block truncate text-[11px] text-muted-foreground">
              {{ t(`hostedRecharge.groupSubtitles.${group.key}`) }}
            </span>
          </span>
        </button>
      </div>

      <!-- Style 2: High-Contrast Full-Width Segmented Rail -->
      <div
        v-else-if="showGroupTabs && resolvedGroupTabStyle === 'segmented'"
        role="tablist"
        :aria-label="t('hostedRecharge.planTitle')"
        class="grid grid-cols-2 gap-1 rounded-2xl border border-border bg-card p-1 shadow-xs"
      >
        <button
          v-for="group in planGroups"
          :key="group.key"
          type="button"
          role="tab"
          :aria-selected="group.key === activePlanGroupKey"
          class="inline-flex h-10 items-center justify-center gap-1.5 rounded-xl px-2.5 text-xs font-bold transition-all sm:px-3"
          :class="group.key === activePlanGroupKey
            ? 'bg-foreground text-background shadow-sm'
            : 'text-foreground/75 hover:bg-secondary/70 hover:text-foreground'"
          @click="switchPlanGroup(group.key)"
        >
          <Zap
            v-if="group.key === 'credits'"
            class="size-3.5 shrink-0"
            :class="group.key === activePlanGroupKey ? '' : 'text-emerald-600 dark:text-emerald-400'"
            aria-hidden="true"
          />
          <Sparkles v-else class="size-3.5 shrink-0" aria-hidden="true" />
          <span class="truncate">{{ t(`hostedRecharge.${group.key}`) }}</span>
          <span
            class="shrink-0 rounded-full px-1.5 py-0.5 font-mono text-[10px]"
            :class="group.key === activePlanGroupKey
              ? 'bg-background/20 text-background'
              : (group.key === 'credits' ? 'bg-emerald-500/12 text-emerald-700 dark:text-emerald-300' : 'bg-secondary text-muted-foreground')"
          >
            {{ group.plans.length }}
          </span>
        </button>
      </div>

      <!-- Style 3: Precision Underline Tabs -->
      <div
        v-else-if="showGroupTabs && resolvedGroupTabStyle === 'underline'"
        role="tablist"
        :aria-label="t('hostedRecharge.planTitle')"
        class="grid grid-cols-2 border-b border-border"
      >
        <button
          v-for="group in planGroups"
          :key="group.key"
          type="button"
          role="tab"
          :aria-selected="group.key === activePlanGroupKey"
          class="relative inline-flex items-center justify-center gap-1.5 pb-2.5 pt-1 text-xs font-bold transition-colors"
          :class="group.key === activePlanGroupKey
            ? 'text-foreground'
            : 'text-muted-foreground hover:text-foreground'"
          @click="switchPlanGroup(group.key)"
        >
          <Zap
            v-if="group.key === 'credits'"
            class="size-3.5 shrink-0"
            :class="group.key === activePlanGroupKey ? 'text-emerald-600 dark:text-emerald-400' : 'text-emerald-600/80 dark:text-emerald-400/80'"
            aria-hidden="true"
          />
          <Sparkles
            v-else
            class="size-3.5 shrink-0"
            :class="group.key === activePlanGroupKey ? 'text-emerald-600 dark:text-emerald-400' : ''"
            aria-hidden="true"
          />
          <span class="truncate">{{ t(`hostedRecharge.${group.key}`) }}</span>
          <span
            v-if="group.key === 'credits'"
            class="shrink-0 rounded-full bg-emerald-500/12 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-700 dark:text-emerald-300"
          >
            {{ t('hostedRecharge.creditsPackBadge') }}
          </span>
          <span v-else class="font-mono text-[11px] opacity-65">({{ group.plans.length }})</span>
          <span
            v-if="group.key === activePlanGroupKey"
            class="absolute inset-x-2 -bottom-px h-[2.5px] rounded-full bg-emerald-600 dark:bg-emerald-400"
            aria-hidden="true"
          />
        </button>
      </div>
      <div
        v-if="appliedSummary"
        role="status"
        class="flex items-center justify-between gap-2 rounded-xl border border-emerald-500/30 bg-emerald-500/10 px-3 py-1.5 text-xs font-medium text-emerald-800 dark:text-emerald-200"
      >
        <span class="min-w-0 [overflow-wrap:anywhere]">{{ t('hostedRecharge.selfCheck.appliedTip', { label: appliedSummary }) }}</span>
        <button type="button" class="shrink-0 opacity-70 hover:opacity-100" :aria-label="t('hostedRecharge.selfCheck.close')" @click="appliedSummary = ''">
          <X class="size-3.5" aria-hidden="true" />
        </button>
      </div>
      <slot name="matrix" />
      <fieldset v-for="group in $slots.matrix ? [] : visiblePlanGroups" :key="group.key" class="min-w-0">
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

      <!-- Inline Active Plan Benefits Summary (zero duplication, updates in place) -->
      <div
        v-if="comparisonModel.activeTier"
        :class="compactStorefront ? '' : 'rounded-2xl border border-emerald-500/20 bg-emerald-500/[0.045] px-3 py-2.5 space-y-2 dark:bg-emerald-500/[0.08]'"
      >
        <div v-if="!compactStorefront" class="flex items-center justify-between gap-2">
          <div class="flex min-w-0 items-center gap-1.5">
            <span class="shrink-0 rounded-md bg-emerald-600 px-1.5 py-0.5 text-[10px] font-bold leading-tight text-white">
              {{ comparisonModel.activeTier.label }}
            </span>
            <span class="truncate text-xs font-semibold text-foreground">
              {{ t(`hostedRecharge.planCompare.shortNotes.${comparisonModel.activeTier.tierKey}`) }}
            </span>
          </div>
          <button
            v-if="comparisonModel.canCompare"
            type="button"
            class="inline-flex shrink-0 items-center gap-0.5 text-[11px] font-semibold text-emerald-700 transition-opacity hover:opacity-80 dark:text-emerald-300"
            @click="sheet = 'compare'"
          >
            <span>{{ t('hostedRecharge.planCompare.compareTrigger') }}</span>
            <ChevronRight class="size-3.5 shrink-0" aria-hidden="true" />
          </button>
        </div>

        <div class="flex flex-wrap" :class="compactStorefront ? 'gap-x-2.5 gap-y-1 lg:gap-x-4' : 'gap-1 sm:gap-1.5'">
          <span
            v-for="chipKey in activeTierChips"
            :key="chipKey"
            class="inline-flex items-center gap-1 text-[11px] font-medium text-foreground/85"
            :class="compactStorefront ? 'lg:text-xs' : 'whitespace-nowrap rounded-md border border-emerald-500/20 bg-card/95 px-1.5 py-0.5'"
          >
            <Check class="size-3 shrink-0 text-emerald-600 dark:text-emerald-400" :stroke-width="2.6" aria-hidden="true" />
            <span>{{ t(`hostedRecharge.planCompare.chips.${chipKey}`) }}</span>
          </span>
        </div>
      </div>
    </div>

    <template v-for="group in $slots.matrix ? choiceGroups.filter(item => item.key === 'channelTitle') : choiceGroups" :key="group.key">
      <div
        v-if="compactSingleOption && group.options.length === 1 && group.options[0]"
        class="flex items-center justify-between gap-3 rounded-[13px] bg-secondary/55 px-3.5 py-2.5 text-xs"
      >
        <span class="font-medium text-muted-foreground">
          {{ group.key === 'regionTitle' ? t('spotlight.card.singleRegionLabel') : t('spotlight.card.singleChannelLabel') }}
        </span>
        <span class="inline-flex min-w-0 items-center gap-1.5 font-semibold text-foreground">
          <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-primary" aria-hidden="true" />
          <span class="text-right [overflow-wrap:anywhere]">{{ group.options[0].label }}</span>
          <span v-if="compactStorefront" class="shrink-0 tabular-nums">
            {{ group.options[0].available ? group.options[0].price : t('directPurchase.unavailable') }}
          </span>
        </span>
      </div>

      <fieldset v-else class="min-w-0">
        <legend class="sr-only">{{ t(`hostedRecharge.${group.key}`) }}</legend>
        <div class="mb-2 flex min-w-0 items-center gap-2">
          <span class="font-semibold text-foreground" :class="compactStorefront ? 'text-sm' : 'shrink-0 text-xs'">{{ t(`hostedRecharge.${group.key}`) }}</span>
          <span class="min-w-1 flex-1" :class="{ 'h-px bg-border/70': !compactStorefront }" aria-hidden="true" />
          <span
            v-if="!compactStorefront && group.key === 'regionTitle' && group.options.length > 1"
            class="min-w-0 truncate text-[11px] font-normal text-muted-foreground sm:shrink-0"
            :title="t('hostedRecharge.regionHint')"
          >
            {{ t('hostedRecharge.regionHint') }}
          </span>
        </div>
        <p v-if="compactStorefront && group.key === 'regionTitle' && group.options.length > 1" class="mb-2 text-xs leading-relaxed text-muted-foreground">
          {{ t(activePlanGroupKey === 'credits' ? 'spotlight.card.creditRegionHint' : 'spotlight.card.regionHint') }}
        </p>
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
            <template v-if="compactStorefront">
              <span class="flex w-full min-w-0 items-center gap-1 text-xs font-semibold leading-tight sm:text-[13px]">
                <SmsCountryFlag v-if="option.region && /^[a-z]{2}$/i.test(option.region)" :country-code="option.region" size="xs" />
                <span class="recharge-choice-label min-w-0 [overflow-wrap:anywhere]">{{ option.label }}</span>
                <Check v-if="option.selected" class="ml-auto size-3.5 shrink-0 text-emerald-700 dark:text-emerald-300" :stroke-width="2.6" aria-hidden="true" />
                <span v-if="option.lowest" class="sr-only">{{ t('directPurchase.lowestPriceTag') }}</span>
              </span>
              <span class="text-sm font-bold tabular-nums [overflow-wrap:anywhere]" :class="{ 'text-emerald-700 dark:text-emerald-300': option.selected }">
                {{ option.available ? option.price : t('directPurchase.unavailable') }}
              </span>
            </template>
            <template v-else>
              <span class="flex w-full items-center justify-between gap-1">
                <span class="min-w-0 truncate text-xs font-bold leading-tight sm:text-[13px]">{{ option.label }}</span>
                <Badge v-if="option.lowest" variant="success" size="xs">{{ t('directPurchase.lowestPriceTag') }}</Badge>
                <Check v-else-if="option.selected" class="size-3.5 shrink-0 text-primary" aria-hidden="true" />
              </span>
              <span class="w-full truncate font-mono text-[11px] font-semibold tabular-nums text-muted-foreground sm:text-xs">
                {{ option.available ? option.price : t('directPurchase.unavailable') }}
              </span>
            </template>
          </button>
        </div>
      </fieldset>
    </template>

    <div v-if="canShowSelfCheck && selfCheckSettings.entryPosition === 'bottom_actions'" :class="compactStorefront ? 'space-y-2' : 'mt-auto space-y-2.5 border-t border-border/60 pt-5 sm:pt-7'">
      <slot name="before-bottom-actions" />
      <button
        type="button"
        class="group flex min-h-11 w-full items-center justify-between gap-2 rounded-xl border border-dashed border-border bg-secondary/45 px-3 py-2 text-left text-xs font-medium text-muted-foreground transition-colors hover:border-emerald-500/50 hover:bg-emerald-500/8 hover:text-emerald-700 sm:min-h-0 dark:hover:text-emerald-300"
        @click="sheet = 'check'"
      >
        <span class="flex min-w-0 items-center gap-1.5">
          <Compass class="size-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" aria-hidden="true" />
          <span class="min-w-0 text-balance [overflow-wrap:anywhere]">{{ t('hostedRecharge.selfCheck.triggerHint') }}</span>
        </span>
        <span class="inline-flex shrink-0 items-center gap-0.5 font-semibold text-emerald-700 dark:text-emerald-300">
          <span>{{ t('hostedRecharge.selfCheck.triggerAction') }}</span>
          <ArrowRight class="size-3 shrink-0 transition-transform group-hover:translate-x-0.5" aria-hidden="true" />
        </span>
      </button>
    </div>

    <RechargeSelfCheckSheet
      v-if="canShowSelfCheck"
      :open="selfCheckOpen"
      :position="selfCheckSettings.position"
      :plans="plans"
      :active-plan="activePlan"
      :regions="regions"
      @close="closeSheet"
      @select-plan="emit('selectPlan', $event)"
      @select-sku="emit('selectSku', $event)"
      @applied="handleSelfCheckApplied"
    />

    <HostedPlanComparisonSheet
      v-if="comparisonModel.canCompare"
      :open="planCompareOpen"
      :model="comparisonModel"
      :active-plan="activePlan"
      @close="closeSheet"
      @select-plan="emit('selectPlan', $event)"
    />
  </div>
</template>
