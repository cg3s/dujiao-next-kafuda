<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, X } from 'lucide-vue-next'
import {
  CHATGPT_PLAN_COMPARE_ROWS,
  type HostedPlanComparisonModel,
  type PlanComparisonTierEntry,
} from '@/utils/hostedPlanComparison'

const props = defineProps<{
  open: boolean
  model: HostedPlanComparisonModel
  activePlan: string
}>()

const emit = defineEmits<{
  close: []
  selectPlan: [plan: string]
}>()

const { t } = useI18n()
const titleId = useId()
const diffOnly = ref(true)
const draftPlan = ref('')
const selectedRightPlan = ref('')
const proPulseTick = ref(0)

const leftTier = computed(() => props.model.leftTier)
const rightTiers = computed(() => props.model.rightTiers)

const resolveDefaultRightPlan = () => {
  const matchedActive = rightTiers.value.find(tier => tier.planValue === props.activePlan)
  if (matchedActive) return matchedActive.planValue
  const pro200 = rightTiers.value.find(tier => tier.tierKey === 'pro200')
  return pro200?.planValue ?? rightTiers.value[0]?.planValue ?? ''
}

watch(
  () => props.open,
  (isOpen) => {
    if (!isOpen) return
    draftPlan.value = props.activePlan || leftTier.value?.planValue || rightTiers.value[0]?.planValue || ''
    const matchedActive = rightTiers.value.find(tier => tier.planValue === draftPlan.value)
    if (matchedActive) {
      selectedRightPlan.value = matchedActive.planValue
    } else if (!rightTiers.value.some(tier => tier.planValue === selectedRightPlan.value)) {
      selectedRightPlan.value = resolveDefaultRightPlan()
    }
    proPulseTick.value = 0
  },
  { immediate: true },
)

watch(
  rightTiers,
  (tiers) => {
    if (!tiers.some(tier => tier.planValue === selectedRightPlan.value)) {
      selectedRightPlan.value = resolveDefaultRightPlan()
    }
  },
)

const activeRightTier = computed<PlanComparisonTierEntry | null>(() =>
  rightTiers.value.find(tier => tier.planValue === selectedRightPlan.value) ?? rightTiers.value[0] ?? null,
)

const effectivePlan = computed(() => draftPlan.value || props.activePlan)
const isLeftActive = computed(() => Boolean(leftTier.value && leftTier.value.planValue === effectivePlan.value))
const isRightActive = computed(() => Boolean(activeRightTier.value && rightTiers.value.some(tier => tier.planValue === effectivePlan.value)))
const hasDraftChange = computed(() => Boolean(effectivePlan.value && effectivePlan.value !== props.activePlan))

const visibleRows = computed(() =>
  diffOnly.value ? CHATGPT_PLAN_COMPARE_ROWS.filter(row => row.isDiff) : CHATGPT_PLAN_COMPARE_ROWS,
)

const activeSummaryEntry = computed<PlanComparisonTierEntry | null>(() => {
  if (isLeftActive.value) return leftTier.value
  if (isRightActive.value) return activeRightTier.value
  return props.model.activeTier ?? leftTier.value ?? activeRightTier.value
})

const headerTitle = computed(() => {
  const leftName = leftTier.value?.tierKey === 'go' ? 'Go' : 'Plus'
  const rightName = activeRightTier.value?.isPro ? 'Pro' : 'Plus'
  return t('hostedRecharge.planCompare.sheetTitle', { left: leftName, right: rightName })
})

function handleSelectLeft() {
  if (!leftTier.value) return
  draftPlan.value = leftTier.value.planValue
}

function handleSelectRight(planValue?: string) {
  const target = planValue ?? activeRightTier.value?.planValue
  if (!target) return
  const changedRightTier = Boolean(planValue && planValue !== selectedRightPlan.value)
  selectedRightPlan.value = target
  draftPlan.value = target
  if (changedRightTier) {
    proPulseTick.value += 1
  }
}

function handleConfirm() {
  if (effectivePlan.value && effectivePlan.value !== props.activePlan) {
    emit('selectPlan', effectivePlan.value)
  }
  emit('close')
}

const onKeydown = (event: KeyboardEvent) => {
  if (props.open && event.key === 'Escape') {
    emit('close')
  }
}

let hidTawkWidget = false
const syncThirdPartyChatVisibility = (hide: boolean) => {
  if (typeof window === 'undefined') return
  const win = window as Window & {
    Tawk_API?: { hideWidget?: () => void; showWidget?: () => void }
  }
  try {
    if (hide) {
      if (typeof win.Tawk_API?.hideWidget === 'function') {
        win.Tawk_API.hideWidget()
        hidTawkWidget = true
      }
    } else if (hidTawkWidget) {
      win.Tawk_API?.showWidget?.()
      hidTawkWidget = false
    }
  } catch {
    // Ignore third-party widget runtime errors
  }
}

watch(
  () => props.open,
  (isOpen) => {
    syncThirdPartyChatVisibility(isOpen)
  },
  { immediate: true },
)

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  syncThirdPartyChatVisibility(false)
})
</script>

<template>
  <Teleport to="body">
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="opacity-0"
      enter-to-class="opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="opacity-100"
      leave-to-class="opacity-0"
    >
      <div
        v-if="open && leftTier && activeRightTier"
        class="fixed inset-0 z-[10002] flex items-end justify-center bg-black/45 backdrop-blur-xs sm:items-center sm:p-5"
        @click.self="emit('close')"
      >
        <section
          role="dialog"
          aria-modal="true"
          :aria-labelledby="titleId"
          class="hosted-compare-panel flex max-h-[88dvh] w-full max-w-[640px] flex-col overflow-hidden rounded-t-[24px] border border-b-0 border-border bg-card text-foreground shadow-2xl sm:max-h-[86dvh] sm:rounded-[24px] sm:border-b"
        >
          <!-- Mobile Grab Handle -->
          <div class="flex justify-center pt-2.5 sm:hidden" aria-hidden="true">
            <span class="h-1 w-10 rounded-full bg-border" />
          </div>

          <!-- Header -->
          <div class="flex items-center justify-between gap-2 border-b border-border px-4 py-3.5 sm:px-6">
            <div class="min-w-0">
              <h3 :id="titleId" class="truncate text-base font-extrabold tracking-tight text-foreground">
                {{ headerTitle }}
              </h3>
              <p class="mt-0.5 text-[11px] text-muted-foreground">
                {{ t('hostedRecharge.planCompare.sheetSubtitle') }}
              </p>
            </div>

            <div class="flex shrink-0 items-center gap-2">
              <button
                type="button"
                class="inline-flex items-center gap-1 rounded-full border px-2.5 py-1 text-[11px] font-semibold transition-colors"
                :class="diffOnly
                  ? 'border-emerald-500/60 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300'
                  : 'border-border bg-card text-muted-foreground hover:text-foreground'"
                :aria-pressed="diffOnly"
                @click="diffOnly = !diffOnly"
              >
                <Check v-if="diffOnly" class="size-3 shrink-0" :stroke-width="2.6" aria-hidden="true" />
                <span>{{ diffOnly ? t('hostedRecharge.planCompare.diffOnlyOn') : t('hostedRecharge.planCompare.diffOnlyOff') }}</span>
              </button>
              <button
                type="button"
                class="grid h-7 w-7 place-items-center rounded-full bg-secondary text-muted-foreground transition-colors hover:bg-secondary/80 hover:text-foreground"
                :aria-label="t('common.close')"
                @click="emit('close')"
              >
                <X class="size-3.5" aria-hidden="true" />
              </button>
            </div>
          </div>

          <!-- Two-Column Zero-Horizontal-Scroll Comparison Matrix -->
          <div class="flex-1 overflow-y-auto px-4 py-4 sm:px-6 sm:py-5">
            <div class="overflow-hidden rounded-2xl border border-border bg-card">
              <!-- Column Headers: 26% Label | 37% Left (Plus) | 37% Right (Pro 100/200/500) -->
              <div class="grid grid-cols-[26%_37%_37%] border-b border-border text-xs">
                <div class="flex flex-col justify-end bg-secondary/45 p-2.5 text-[11px] font-semibold text-muted-foreground sm:p-3.5">
                  {{ t('hostedRecharge.planCompare.colFeature') }}
                </div>

                <!-- Left Column Header (Plus / Go) -->
                <div
                  role="button"
                  tabindex="0"
                  class="flex cursor-pointer flex-col justify-between gap-1.5 border-l border-border/80 p-2.5 text-left transition-colors sm:p-3.5"
                  :class="isLeftActive
                    ? 'bg-emerald-500/10 dark:bg-emerald-500/15'
                    : 'bg-card hover:bg-secondary/40'"
                  @click="handleSelectLeft"
                  @keydown.enter.prevent="handleSelectLeft"
                  @keydown.space.prevent="handleSelectLeft"
                >
                  <div class="flex items-center justify-between gap-1">
                    <span class="truncate text-xs font-extrabold text-foreground sm:text-sm">{{ leftTier.label }}</span>
                    <span
                      v-if="isLeftActive"
                      class="shrink-0 rounded-full bg-emerald-600 px-1.5 py-0.5 text-[10px] font-bold text-white"
                    >
                      {{ hasDraftChange ? t('hostedRecharge.planCompare.previewingBadge') : t('hostedRecharge.planCompare.selectedBadge') }}
                    </span>
                    <span
                      v-else-if="leftTier.tierKey === 'plus'"
                      class="shrink-0 rounded-full bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-700 dark:text-emerald-300"
                    >
                      {{ t('hostedRecharge.planCompare.recommendedBadge') }}
                    </span>
                  </div>

                  <div>
                    <div v-if="leftTier.priceText" class="font-mono text-sm font-extrabold tabular-nums text-foreground sm:text-base">
                      {{ leftTier.priceText }}<span class="ml-0.5 font-sans text-[10px] font-normal text-muted-foreground">{{ t('hostedRecharge.planCompare.fromSuffix') }}</span>
                    </div>
                    <div class="text-[10px] text-muted-foreground">
                      {{ t('hostedRecharge.planCompare.officialPrice', { price: leftTier.officialUsd }) }}
                    </div>
                  </div>
                </div>

                <!-- Right Column Header (Pro with 100 | 200 | 500 switcher) -->
                <div
                  role="button"
                  tabindex="0"
                  class="flex cursor-pointer flex-col justify-between gap-1.5 border-l border-border/80 p-2.5 text-left transition-colors sm:p-3.5"
                  :class="isRightActive
                    ? 'bg-foreground text-background'
                    : 'bg-secondary/25 text-foreground hover:bg-secondary/50'"
                  @click="handleSelectRight()"
                  @keydown.enter.prevent="handleSelectRight()"
                  @keydown.space.prevent="handleSelectRight()"
                >
                  <div class="flex items-center justify-between gap-1">
                    <span class="truncate text-xs font-extrabold sm:text-sm">
                      {{ activeRightTier.isPro && rightTiers.length > 1 ? 'Pro' : activeRightTier.label }}
                    </span>
                    <span
                      v-if="isRightActive"
                      class="shrink-0 rounded-full bg-emerald-500 px-1.5 py-0.5 text-[10px] font-bold text-slate-950"
                    >
                      {{ hasDraftChange ? t('hostedRecharge.planCompare.previewingBadge') : t('hostedRecharge.planCompare.selectedBadge') }}
                    </span>
                  </div>

                  <!-- Pro 100 | 200 | 500 Mini Pill Switcher -->
                  <div
                    v-if="rightTiers.length > 1"
                    class="inline-flex w-full justify-between rounded-lg p-0.5 text-[10px]"
                    :class="isRightActive ? 'bg-background/15' : 'bg-secondary'"
                    @click.stop
                  >
                    <button
                      v-for="tier in rightTiers"
                      :key="tier.planValue"
                      type="button"
                      class="flex-1 rounded-md py-0.5 font-mono font-bold tabular-nums transition-colors"
                      :class="tier.planValue === activeRightTier.planValue
                        ? (isRightActive ? 'bg-background text-foreground shadow-2xs' : 'bg-foreground text-background')
                        : (isRightActive ? 'text-background/70 hover:text-background' : 'text-muted-foreground hover:text-foreground')"
                      :aria-pressed="tier.planValue === activeRightTier.planValue"
                      @click="handleSelectRight(tier.planValue)"
                    >
                      {{ tier.proCode || tier.label }}
                    </button>
                  </div>

                  <div>
                    <div v-if="activeRightTier.priceText" class="font-mono text-sm font-extrabold tabular-nums sm:text-base">
                      {{ activeRightTier.priceText }}<span class="ml-0.5 font-sans text-[10px] font-normal opacity-70">{{ t('hostedRecharge.planCompare.fromSuffix') }}</span>
                    </div>
                    <div class="text-[10px] opacity-65">
                      {{ t('hostedRecharge.planCompare.officialPrice', { price: activeRightTier.officialUsd }) }}
                    </div>
                  </div>
                </div>
              </div>

              <!-- Matrix Rows -->
              <div class="divide-y divide-border/70 text-[11px] leading-snug sm:text-xs">
                <div
                  v-for="row in visibleRows"
                  :key="row.key"
                  class="grid grid-cols-[26%_37%_37%] items-center"
                >
                  <div class="h-full bg-secondary/30 p-2.5 font-medium text-muted-foreground sm:px-3.5 sm:py-3">
                    {{ t(`hostedRecharge.planCompare.rows.${row.key}`) }}
                  </div>
                  <div
                    class="h-full border-l border-border/70 p-2.5 sm:px-3.5 sm:py-3"
                    :class="isLeftActive ? 'bg-emerald-500/[0.06] font-medium text-foreground' : 'text-muted-foreground'"
                  >
                    {{ t(`hostedRecharge.planCompare.specs.${leftTier.tierKey}.${row.key}`) }}
                  </div>
                  <div
                    :key="`${row.key}-${row.proDynamic ? proPulseTick : 0}`"
                    class="h-full border-l border-border/70 p-2.5 sm:px-3.5 sm:py-3"
                    :class="[
                      isRightActive ? 'bg-emerald-500/[0.08] font-semibold text-foreground' : 'text-foreground/85',
                      row.highlight ? 'font-bold text-emerald-700 dark:text-emerald-300' : '',
                      row.proDynamic && proPulseTick > 0 ? 'hosted-compare-cell-pulse' : '',
                    ]"
                  >
                    <div class="flex flex-wrap items-center justify-between gap-1">
                      <span>{{ t(`hostedRecharge.planCompare.specs.${activeRightTier.tierKey}.${row.key}`) }}</span>
                      <span
                        v-if="row.key === 'quota' && activeRightTier.isPro && rightTiers.length > 1"
                        class="shrink-0 rounded-full bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300"
                      >
                        {{ t(`hostedRecharge.planCompare.proDeltaTags.${activeRightTier.tierKey}`) }}
                      </span>
                    </div>
                  </div>
                </div>
              </div>
            </div>

            <!-- Concise Baseline & Region Footer Note -->
            <div class="mt-3.5 space-y-1 rounded-xl border border-emerald-500/20 bg-emerald-500/[0.06] p-3 text-[11px] leading-relaxed text-muted-foreground">
              <div>
                <strong class="font-semibold text-foreground">{{ t('hostedRecharge.planCompare.freeNoteLabel') }}</strong>
                <span>{{ t('hostedRecharge.planCompare.freeNoteText') }}</span>
              </div>
              <div>
                <strong class="font-semibold text-foreground">{{ t('hostedRecharge.planCompare.regionNoteLabel') }}</strong>
                <span>{{ t('hostedRecharge.planCompare.regionNoteText') }}</span>
              </div>
            </div>
          </div>

          <!-- Sticky Bottom Confirmation Bar -->
          <div class="flex items-center justify-between gap-3 border-t border-border bg-secondary/40 px-4 py-3.5 pb-[calc(env(safe-area-inset-bottom,0px)+18px)] sm:px-6 sm:pb-3.5">
            <div class="min-w-0">
              <div class="text-[11px] text-muted-foreground">
                {{ hasDraftChange ? t('hostedRecharge.planCompare.pendingSelected') : t('hostedRecharge.planCompare.currentSelected') }}
              </div>
              <div class="truncate text-sm font-extrabold text-foreground tabular-nums">
                {{ activeSummaryEntry?.label }}<template v-if="activeSummaryEntry?.priceText"> · {{ activeSummaryEntry.priceText }}<span class="ml-0.5 font-sans text-[10px] font-normal text-muted-foreground">{{ t('hostedRecharge.planCompare.fromSuffix') }}</span></template>
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button
                type="button"
                class="rounded-xl border border-border bg-card px-3.5 py-2.5 text-xs font-semibold text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground sm:text-sm"
                @click="emit('close')"
              >
                {{ t('common.cancel') }}
              </button>
              <button
                type="button"
                data-compare-confirm
                class="rounded-xl bg-foreground px-4 py-2.5 text-xs font-semibold text-background transition-opacity hover:opacity-90 sm:px-5 sm:text-sm"
                @click="handleConfirm"
              >
                {{
                  hasDraftChange
                    ? t('hostedRecharge.planCompare.applyPlanBtn', { label: activeSummaryEntry?.label ?? '' })
                    : t('hostedRecharge.planCompare.keepPlanBtn', { label: activeSummaryEntry?.label ?? '' })
                }}
              </button>
            </div>
          </div>
        </section>
      </div>
    </Transition>
  </Teleport>
</template>

<style scoped>
@keyframes hosted-compare-pulse {
  0% {
    background-color: rgba(16, 150, 107, 0.24);
  }
  100% {
    background-color: rgba(16, 150, 107, 0.08);
  }
}

.hosted-compare-cell-pulse {
  animation: hosted-compare-pulse 640ms ease-out;
}

@media (prefers-reduced-motion: reduce) {
  .hosted-compare-cell-pulse {
    animation: none;
  }
}
</style>
