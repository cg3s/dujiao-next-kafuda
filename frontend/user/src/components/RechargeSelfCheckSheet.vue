<script setup lang="ts">
import { computed, defineAsyncComponent, onScopeDispose, ref, useId, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { queryChoice, queryString, usePageState } from '@/composables/usePageQuery'
import { ArrowLeft, ArrowRight, Check, HelpCircle, Lock, X } from 'lucide-vue-next'
import { toast } from '@/composables/useToast'
import { useAppStore } from '@/stores/app'
import { useTicketStore } from '@/stores/ticket'
import { formatDirectCreditPlanLabel, isDirectCreditPlanOption, type DirectSkuSpecOption, type HostedSkuChoice } from '@/utils/directPurchase'
import {
  buildCurrentSubscriptionTiers,
  buildUniqueRegionChoices,
  filterHigherUpgradePlans,
  filterSelectableRegions,
  matchesLockedRegion,
  type CurrentSubscriptionTierOption,
  type LockedRegionSelection,
} from '@/utils/selfCheckUpgrade'

type Screen =
  | 'goal'
  | 'sub_state'
  | 'sub_lock'
  | 'upgrade'
  | 'upgrade_current'
  | 'codex'
  | 'res_cheap'
  | 'res_locked'
  | 'res_active'
  | 'res_store'
  | 'res_cs'
  | 'res_upgrade_same'
  | 'res_upgrade_new'
  | 'res_codex'
  | 'res_codex_no'

type PickerMode = 'cheap' | 'locked' | 'upgrade_same' | 'upgrade_new' | 'codex'
export type SelfCheckPosition = 'bottom' | 'center' | 'right' | 'left'

// Some results can be reached along several paths. Keep the path so Back
// returns to the question that was actually answered.
const nextSteps: Partial<Record<Screen, Screen[]>> = {
  goal: ['sub_state', 'upgrade', 'codex'],
  sub_state: ['sub_lock', 'res_active', 'res_store'],
  sub_lock: ['res_cheap', 'res_locked'],
  upgrade: ['upgrade_current', 'res_upgrade_new', 'res_store'],
  upgrade_current: ['res_upgrade_same', 'res_cs', 'res_codex'],
  codex: ['res_codex', 'res_codex_no'],
  res_codex_no: ['res_cheap', 'res_codex'],
  res_active: ['res_cheap'],
  res_store: ['res_cheap'],
  res_cs: ['res_upgrade_new'],
  res_upgrade_same: ['res_upgrade_new'],
}

const ServiceRequestDialog = defineAsyncComponent(() => import('./ticket/ServiceRequestDialog.vue'))

const props = defineProps<{
  open: boolean
  position?: SelfCheckPosition
  plans: DirectSkuSpecOption[]
  activePlan: string
  regions: HostedSkuChoice[]
}>()

const normalizedPosition = computed<SelfCheckPosition>(() =>
  props.position === 'center' || props.position === 'right' || props.position === 'left'
    ? props.position
    : 'bottom',
)

const overlayPositionClass = computed(() => {
  switch (normalizedPosition.value) {
    case 'center': return 'items-center justify-center p-4'
    case 'right': return 'items-stretch justify-end'
    case 'left': return 'items-stretch justify-start'
    default: return 'items-end justify-center'
  }
})

const panelPositionClass = computed(() => {
  switch (normalizedPosition.value) {
    case 'center': return 'max-h-[85dvh] w-full max-w-[480px] rounded-[24px] border'
    case 'right': return 'h-full w-full max-w-[440px] rounded-l-[24px] border-l'
    case 'left': return 'h-full w-full max-w-[440px] rounded-r-[24px] border-r'
    default: return 'max-h-[85dvh] w-full max-w-[480px] rounded-t-[26px] border border-b-0'
  }
})

const emit = defineEmits<{
  close: []
  selectPlan: [plan: string]
  selectSku: [id: number]
  applied: [summary: string]
}>()

const { t } = useI18n()
const app = useAppStore()
const tickets = useTicketStore()
const router = useRouter()
const titleId = useId()

const history = ref<Screen[]>(['goal'])
const pickedRegionId = ref<number | null>(null)
const upgradeCurrentTierKey = ref('')
const upgradeLockedRegion = ref<LockedRegionSelection | null>(null)
const csFromUnknownRegion = ref(false)
const ticketDialogOpen = ref(false)
let initialPlan = ''
let initialSkuId: number | null = null
let committed = false
let prevOverflow = ''

const isCreditPlan = (plan: DirectSkuSpecOption) => isDirectCreditPlanOption(plan)

const subscriptionPlans = computed(() => props.plans.filter(plan => !isCreditPlan(plan)))
const creditPlans = computed(() =>
  props.plans
    .filter(isCreditPlan)
    .map(plan => (plan.defaultLabel ? plan : { ...plan, label: formatDirectCreditPlanLabel(plan.label) })),
)
const upgradePlans = computed(() => {
  const pro = subscriptionPlans.value.filter(plan => /pro/i.test(plan.value) || /pro/i.test(plan.label))
  return pro.length ? pro : subscriptionPlans.value
})

const currentSubscriptionTiers = computed(() => buildCurrentSubscriptionTiers(subscriptionPlans.value))
const selectedCurrentTier = computed(() =>
  currentSubscriptionTiers.value.find(tier => tier.key === upgradeCurrentTierKey.value) ?? null,
)
const sameUpgradePlans = computed(() =>
  filterHigherUpgradePlans(subscriptionPlans.value, selectedCurrentTier.value),
)
const isTopTierSelected = computed(() =>
  Boolean(selectedCurrentTier.value && sameUpgradePlans.value.length === 0),
)
const currentRegionChoices = computed(() => buildUniqueRegionChoices(props.regions))

const current = computed<Screen>(() => history.value[history.value.length - 1] ?? 'goal')

const pickerMode = computed<PickerMode | null>(() => {
  if (current.value === 'res_cheap') return 'cheap'
  if (current.value === 'res_locked') return 'locked'
  if (current.value === 'res_upgrade_same') return 'upgrade_same'
  if (current.value === 'res_upgrade_new') return 'upgrade_new'
  if (current.value === 'res_codex') return 'codex'
  return null
})

const pickerPlans = computed(() => {
  if (pickerMode.value === 'codex') return creditPlans.value
  if (pickerMode.value === 'upgrade_same') return sameUpgradePlans.value
  if (pickerMode.value === 'upgrade_new') return upgradePlans.value
  return subscriptionPlans.value.length ? subscriptionPlans.value : props.plans
})

const activePlanOption = computed(() =>
  pickerPlans.value.find(plan => plan.value === props.activePlan) ?? pickerPlans.value[0] ?? null,
)

const activeLockedRegion = computed(() =>
  pickerMode.value === 'upgrade_same' ? upgradeLockedRegion.value : null,
)

const selectableRegions = computed(() =>
  filterSelectableRegions(props.regions, activeLockedRegion.value),
)

const selectedRegion = computed(() => {
  const list = selectableRegions.value
  if (!list.length) return null
  if (pickedRegionId.value !== null) {
    const found = list.find(option => option.id === pickedRegionId.value)
    if (found) return found
  }
  return list.find(option => option.selected) ?? list.find(option => option.lowest) ?? list[0] ?? null
})

function isRegionCrossBlocked(option: HostedSkuChoice) {
  return pickerMode.value === 'upgrade_same' && !matchesLockedRegion(option, upgradeLockedRegion.value)
}

function isRegionOptionDisabled(option: HostedSkuChoice) {
  return !option.available || isRegionCrossBlocked(option)
}

function selectPickerRegion(option: HostedSkuChoice) {
  if (isRegionOptionDisabled(option)) return
  pickedRegionId.value = option.id
}

const stepInfo = computed(() => {
  switch (current.value) {
    case 'goal': return { badge: '1/3', pct: 33 }
    case 'sub_state': return { badge: '2/3', pct: 66 }
    case 'sub_lock': return { badge: '3/3', pct: 90 }
    case 'upgrade': return { badge: '2/3', pct: 60 }
    case 'upgrade_current': return { badge: '3/3', pct: 85 }
    case 'codex': return { badge: '2/2', pct: 66 }
    default: return { badge: t('hostedRecharge.selfCheck.stepResult'), pct: 100 }
  }
})

function syncPlanForMode(mode: PickerMode) {
  const pool = mode === 'codex'
    ? creditPlans.value
    : mode === 'upgrade_same'
      ? sameUpgradePlans.value
      : mode === 'upgrade_new'
        ? upgradePlans.value
        : subscriptionPlans.value
  const list = pool.length ? pool : props.plans
  if (!list.length) return
  const target = list.find(plan => plan.value === props.activePlan) ?? list[0]
  if (target && target.value !== props.activePlan) {
    emit('selectPlan', target.value)
  }
}

function syncRegionForMode(mode: PickerMode) {
  const list = selectableRegions.value
  if (!list.length) {
    pickedRegionId.value = null
    return
  }
  if (mode === 'cheap' || mode === 'upgrade_new') {
    pickedRegionId.value = (list.find(option => option.lowest) ?? list[0])?.id ?? null
  } else {
    pickedRegionId.value = (list.find(option => option.selected) ?? list[0])?.id ?? null
  }
}

watch(current, (screen) => {
  if (screen === 'upgrade_current' && subscriptionPlans.value.length) {
    if (!subscriptionPlans.value.some(plan => plan.value === props.activePlan)) {
      emit('selectPlan', subscriptionPlans.value[0]!.value)
    }
  }
})

watch(pickerMode, (mode) => {
  if (!props.open || !mode) return
  syncPlanForMode(mode)
  const saved = router.currentRoute.value.query.checkSku
  if (saved && String(pickedRegionId.value) === saved) return
  syncRegionForMode(mode)
})

watch(() => props.regions, () => {
  if (!props.open || !pickerMode.value) return
  const currentValid = pickedRegionId.value !== null && selectableRegions.value.some(option => option.id === pickedRegionId.value)
  if (!currentValid) syncRegionForMode(pickerMode.value)
})

function onKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && props.open) {
    event.preventDefault()
    dismiss()
  }
}

function lockBody(locked: boolean) {
  if (typeof document === 'undefined') return
  if (locked) {
    prevOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    document.addEventListener('keydown', onKeydown)
  } else {
    document.body.style.overflow = prevOverflow
    document.removeEventListener('keydown', onKeydown)
  }
}

watch(() => props.open, (isOpen) => {
  if (isOpen) {
    committed = false
    initialPlan = props.activePlan
    initialSkuId = props.regions.find(option => option.selected)?.id ?? null
    history.value = ['goal']
    pickedRegionId.value = initialSkuId
    upgradeCurrentTierKey.value = ''
    upgradeLockedRegion.value = null
    csFromUnknownRegion.value = false
    lockBody(true)
  } else {
    lockBody(false)
    if (!committed && router.currentRoute.value.query.sheet === 'check') {
      if (initialPlan && initialPlan !== props.activePlan) emit('selectPlan', initialPlan)
      if (initialSkuId !== null) {
        const currentSelected = props.regions.find(option => option.selected)?.id ?? null
        if (currentSelected !== initialSkuId) emit('selectSku', initialSkuId)
      }
    }
  }
}, { immediate: true })

const stepPath = computed({
  get: () => history.value.slice(1).join('.'),
  set: (path: string) => {
    history.value = path ? ['goal', ...path.split('.') as Screen[]] : ['goal']
    csFromUnknownRegion.value = history.value.includes('res_cs')
  },
})
const validPath = (path: string) => {
  if (!path || path.length > 128) return false
  let from: Screen = 'goal'
  for (const step of path.split('.') as Screen[]) {
    if (!nextSteps[from]?.includes(step)) return false
    if (step === 'res_upgrade_same' && (!selectedCurrentTier.value || isTopTierSelected.value || !upgradeLockedRegion.value)) return false
    from = step
  }
  return true
}
const lockedRegionKey = computed({
  get: () => upgradeLockedRegion.value?.key ?? '',
  set: (key: string) => { upgradeLockedRegion.value = currentRegionChoices.value.find(choice => choice.key === key) ?? null },
})
const pickerSku = computed({
  get: () => pickerMode.value ? pickedRegionId.value ?? 0 : 0,
  set: (id: number) => {
    if (id) pickedRegionId.value = id
    else if (pickerMode.value) syncRegionForMode(pickerMode.value)
  },
})
usePageState({
  checkTier: queryChoice(upgradeCurrentTierKey, () => currentSubscriptionTiers.value.map(tier => tier.key)),
  checkRegion: queryChoice(lockedRegionKey, () => currentRegionChoices.value.map(choice => choice.key)),
  checkStep: queryString(stepPath, validPath),
  checkSku: queryChoice(pickerSku, () => selectableRegions.value.map(region => region.id)),
}, { enabled: () => props.open })

onScopeDispose(() => {
  lockBody(false)
})

function push(screen: Screen) {
  history.value = [...history.value, screen]
}

function back() {
  if (history.value.length > 1) {
    history.value = history.value.slice(0, -1)
  }
}

function dismiss() {
  emit('close')
}

function choosePlan(value: string) {
  pickedRegionId.value = null
  emit('selectPlan', value)
}

function selectCurrentTier(tier: CurrentSubscriptionTierOption) {
  upgradeCurrentTierKey.value = tier.key
  if (tier.planValue && tier.planValue !== props.activePlan) {
    emit('selectPlan', tier.planValue)
  } else if (!tier.planValue && subscriptionPlans.value.length && !subscriptionPlans.value.some(p => p.value === props.activePlan)) {
    emit('selectPlan', subscriptionPlans.value[0]!.value)
  }
}

function chooseUnknownUpgradeRegion() {
  csFromUnknownRegion.value = true
  push('res_cs')
}

function proceedSameRegionUpgrade() {
  if (!selectedCurrentTier.value || isTopTierSelected.value || !upgradeLockedRegion.value) return
  csFromUnknownRegion.value = false
  push('res_upgrade_same')
}

function applyChoice() {
  const plan = activePlanOption.value
  const region = selectedRegion.value
  committed = true
  if (plan && plan.value !== props.activePlan) emit('selectPlan', plan.value)
  if (region && !region.selected) emit('selectSku', region.id)
  const label = [plan?.label, region?.label, region?.price].filter(Boolean).join(' · ')
  emit('applied', label)
  emit('close')
}

function contactSupport() {
  if (tickets.canStart('consult')) {
    emit('close')
    ticketDialogOpen.value = true
    return
  }
  const contact = app.config?.contact
  const external = contact?.support_url || contact?.telegram || contact?.whatsapp
  if (external) {
    emit('close')
    if (/^https?:\/\//i.test(external)) {
      window.open(external, '_blank', 'noopener,noreferrer')
    } else if (external.startsWith('/')) {
      void router.push(external)
    }
    return
  }
  if (contact?.email) {
    emit('close')
    window.location.href = `mailto:${contact.email}`
    return
  }
  emit('close')
  toast.info(t('hostedRecharge.selfCheck.contactCsFallback'))
}

function handleTicketOpen(no: string) {
  ticketDialogOpen.value = false
  void router.push({ path: '/me/tickets', query: { ticket_no: no } })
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

onScopeDispose(() => {
  syncThirdPartyChatVisibility(false)
})
</script>

<template>
  <Teleport to="body">
    <Transition name="self-check-sheet">
      <div
        v-if="open"
        class="self-check-overlay fixed inset-0 z-50 flex"
        :class="[overlayPositionClass, `self-check-pos-${normalizedPosition}`]"
        role="dialog"
        aria-modal="true"
        :aria-labelledby="titleId"
      >
        <div class="self-check-backdrop fixed inset-0 bg-black/45 backdrop-blur-[2px]" @click="dismiss" />

        <div
          class="self-check-panel relative z-10 flex flex-col overflow-hidden border-border bg-card text-foreground shadow-2xl"
          :class="panelPositionClass"
        >
          <div v-if="normalizedPosition === 'bottom'" class="flex justify-center pt-2.5 pb-1" aria-hidden="true">
            <span class="h-1 w-10 rounded-full bg-border" />
          </div>

          <div class="flex items-center justify-between gap-2 px-5 pb-3" :class="normalizedPosition === 'bottom' ? 'pt-1' : 'pt-4'">
            <div class="flex items-center gap-2">
              <button
                v-if="history.length > 1"
                type="button"
                class="inline-flex size-7 items-center justify-center rounded-full border border-border text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
                :aria-label="t('hostedRecharge.selfCheck.back')"
                @click="back"
              >
                <ArrowLeft class="size-3.5" aria-hidden="true" />
              </button>
              <h3 :id="titleId" class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.title') }}</h3>
              <span class="rounded-full bg-secondary px-2 py-0.5 text-[11px] font-semibold text-muted-foreground">
                {{ stepInfo.badge }}
              </span>
            </div>
            <button
              type="button"
              class="grid size-7 place-items-center rounded-full bg-secondary text-muted-foreground transition-colors hover:text-foreground"
              :aria-label="t('hostedRecharge.selfCheck.close')"
              @click="dismiss"
            >
              <X class="size-3.5" aria-hidden="true" />
            </button>
          </div>

          <div class="h-0.5 w-full bg-secondary">
            <div class="h-full bg-emerald-500 transition-all duration-300" :style="{ width: `${stepInfo.pct}%` }" />
          </div>

          <div class="flex-1 overflow-y-auto px-5 py-4">
            <!-- Step 1: Goal -->
            <div v-if="current === 'goal'" class="space-y-2.5">
              <p class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.qGoal') }}</p>
              <button
                v-if="subscriptionPlans.length"
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-emerald-500 hover:bg-emerald-500/5"
                @click="push('sub_state')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.goalSub') }}</span>
                    <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ t('hostedRecharge.selfCheck.goalSubTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.goalSubDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-emerald-600" aria-hidden="true" />
              </button>

              <button
                v-if="subscriptionPlans.length"
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-emerald-500 hover:bg-emerald-500/5"
                @click="push('upgrade')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.goalUpgrade') }}</span>
                    <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ t('hostedRecharge.selfCheck.goalUpgradeTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.goalUpgradeDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-emerald-600" aria-hidden="true" />
              </button>

              <button
                v-if="creditPlans.length"
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-orange-500 hover:bg-orange-500/5"
                @click="push('codex')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.goalCodex') }}</span>
                    <span class="rounded-full bg-orange-500/15 px-2 py-0.5 text-[10px] font-bold text-orange-700 dark:text-orange-300">{{ t('hostedRecharge.selfCheck.goalCodexTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.goalCodexDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-orange-600" aria-hidden="true" />
              </button>
            </div>

            <!-- Step 2a: Account State -->
            <div v-else-if="current === 'sub_state'" class="space-y-2.5">
              <p class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.qAccount') }}</p>
              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-emerald-500 hover:bg-emerald-500/5"
                @click="push('sub_lock')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.accFree') }}</span>
                    <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ t('hostedRecharge.selfCheck.accFreeTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.accFreeDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-emerald-600" aria-hidden="true" />
              </button>

              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-amber-500 hover:bg-amber-500/5"
                @click="push('res_active')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.accActive') }}</span>
                    <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-bold text-amber-700 dark:text-amber-300">{{ t('hostedRecharge.selfCheck.accActiveTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.accActiveDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-amber-600" aria-hidden="true" />
              </button>

              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-rose-500 hover:bg-rose-500/5"
                @click="push('res_store')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.accStore') }}</span>
                    <span class="rounded-full bg-rose-500/15 px-2 py-0.5 text-[10px] font-bold text-rose-700 dark:text-rose-300">{{ t('hostedRecharge.selfCheck.accStoreTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.accStoreDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-rose-600" aria-hidden="true" />
              </button>
            </div>

            <!-- Step 3: Region Lock -->
            <div v-else-if="current === 'sub_lock'" class="space-y-2.5">
              <p class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.qLock') }}</p>
              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-emerald-500 hover:bg-emerald-500/5"
                @click="push('res_cheap')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.lockNo') }}</span>
                    <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ t('hostedRecharge.selfCheck.lockNoTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.lockNoDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-emerald-600" aria-hidden="true" />
              </button>

              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-amber-500 hover:bg-amber-500/5"
                @click="push('res_locked')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.lockYes') }}</span>
                    <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-bold text-amber-700 dark:text-amber-300">{{ t('hostedRecharge.selfCheck.lockYesTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.lockYesDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-amber-600" aria-hidden="true" />
              </button>
            </div>

            <!-- Step 2b: Upgrade -->
            <div v-else-if="current === 'upgrade'" class="space-y-2.5">
              <p class="rounded-xl bg-rose-500/10 px-3 py-2 text-xs font-semibold text-rose-700 dark:text-rose-300">
                {{ t('hostedRecharge.selfCheck.upgradeBanner') }}
              </p>
              <p class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.qUpgrade') }}</p>
              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-emerald-500 hover:bg-emerald-500/5"
                @click="push('upgrade_current')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.upSame') }}</span>
                    <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ t('hostedRecharge.selfCheck.upSameTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.upSameDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-emerald-600" aria-hidden="true" />
              </button>

              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-emerald-500 hover:bg-emerald-500/5"
                @click="push('res_upgrade_new')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.upNew') }}</span>
                    <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ t('hostedRecharge.selfCheck.upNewTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.upNewDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-emerald-600" aria-hidden="true" />
              </button>

              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-rose-500 hover:bg-rose-500/5"
                @click="push('res_store')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.upStore') }}</span>
                    <span class="rounded-full bg-rose-500/15 px-2 py-0.5 text-[10px] font-bold text-rose-700 dark:text-rose-300">{{ t('hostedRecharge.selfCheck.upStoreTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.upStoreDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-rose-600" aria-hidden="true" />
              </button>
            </div>

            <!-- Step 3b: Upgrade Current Tier & Billing Region -->
            <div v-else-if="current === 'upgrade_current'" class="space-y-3.5">
              <div class="space-y-2">
                <p class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.qUpgradeCurrentTier') }}</p>
                <div class="flex flex-wrap gap-1.5">
                  <button
                    v-for="tier in currentSubscriptionTiers"
                    :key="tier.key"
                    type="button"
                    class="rounded-xl border px-3.5 py-2 text-xs font-bold tabular-nums transition-colors"
                    :class="tier.key === upgradeCurrentTierKey
                      ? 'border-emerald-600 bg-emerald-600 text-white'
                      : 'border-border bg-background/70 text-foreground hover:border-emerald-500/60'"
                    @click="selectCurrentTier(tier)"
                  >
                    {{ tier.label }}
                  </button>
                </div>
              </div>

              <div v-if="isTopTierSelected" class="space-y-2.5 rounded-2xl bg-amber-500/12 px-4 py-3 text-amber-950 dark:text-amber-100">
                <div class="text-sm font-bold">
                  {{ t('hostedRecharge.selfCheck.upgradeHighestTierTitle', { tier: selectedCurrentTier?.label ?? '' }) }}
                </div>
                <p class="text-xs opacity-85">{{ t('hostedRecharge.selfCheck.upgradeHighestTierDesc') }}</p>
                <div class="grid grid-cols-2 gap-2 pt-0.5">
                  <button
                    v-if="creditPlans.length"
                    type="button"
                    class="h-9 rounded-xl bg-orange-600 text-xs font-bold text-white hover:bg-orange-700"
                    @click="push('res_codex')"
                  >
                    {{ t('hostedRecharge.selfCheck.upgradeGoCodexBtn') }}
                  </button>
                  <button
                    type="button"
                    class="h-9 rounded-xl border border-border bg-card text-xs font-bold text-foreground hover:bg-secondary"
                    :class="{ 'col-span-2': !creditPlans.length }"
                    @click="contactSupport"
                  >
                    {{ t('hostedRecharge.selfCheck.contactCsShortBtn') }}
                  </button>
                </div>
              </div>

              <template v-else>
                <div class="space-y-2">
                  <p class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.qUpgradeCurrentRegion') }}</p>
                  <div v-if="currentRegionChoices.length" class="flex flex-wrap gap-1.5">
                    <button
                      v-for="choice in currentRegionChoices"
                      :key="choice.key"
                      type="button"
                      class="inline-flex items-center gap-1 rounded-xl border px-3.5 py-2 text-xs font-bold transition-colors"
                      :class="upgradeLockedRegion?.key === choice.key
                        ? 'border-foreground bg-foreground text-background'
                        : 'border-border bg-background/70 text-foreground hover:border-foreground/50'"
                      @click="upgradeLockedRegion = choice"
                    >
                      <Check v-if="upgradeLockedRegion?.key === choice.key" class="size-3" aria-hidden="true" />
                      <span>{{ choice.label }}</span>
                    </button>
                  </div>

                  <button
                    type="button"
                    class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-dashed border-emerald-500/45 bg-emerald-500/5 px-3.5 py-2.5 text-left transition-colors hover:border-emerald-500 hover:bg-emerald-500/10"
                    @click="chooseUnknownUpgradeRegion"
                  >
                    <span class="flex min-w-0 items-center gap-2.5">
                      <HelpCircle class="size-4 shrink-0 text-emerald-600 dark:text-emerald-300" aria-hidden="true" />
                      <span class="min-w-0">
                        <span class="flex items-center gap-1.5">
                          <span class="text-xs font-bold text-foreground">{{ t('hostedRecharge.selfCheck.upgradeRegionUnknown') }}</span>
                          <span class="rounded-full bg-emerald-500/15 px-1.5 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ t('hostedRecharge.selfCheck.upgradeRegionUnknownTag') }}</span>
                        </span>
                        <span class="mt-0.5 block text-[11px] text-muted-foreground">{{ t('hostedRecharge.selfCheck.upgradeRegionUnknownDesc') }}</span>
                      </span>
                    </span>
                    <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-emerald-600" aria-hidden="true" />
                  </button>
                </div>

                <button
                  type="button"
                  :disabled="!selectedCurrentTier || !upgradeLockedRegion"
                  class="flex h-11 w-full items-center justify-center gap-1.5 rounded-xl bg-emerald-600 px-4 text-sm font-bold text-white transition-colors hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-45"
                  @click="proceedSameRegionUpgrade"
                >
                  <span>
                    {{
                      selectedCurrentTier && upgradeLockedRegion
                        ? t('hostedRecharge.selfCheck.upgradeNextBtn', { region: upgradeLockedRegion.label })
                        : t('hostedRecharge.selfCheck.upgradeNextPlaceholder')
                    }}
                  </span>
                  <ArrowRight v-if="selectedCurrentTier && upgradeLockedRegion" class="size-4 shrink-0" aria-hidden="true" />
                </button>
              </template>
            </div>

            <!-- Step 2c: Codex -->
            <div v-else-if="current === 'codex'" class="space-y-2.5">
              <p class="rounded-xl bg-orange-500/10 px-3 py-2 text-xs font-semibold text-orange-800 dark:text-orange-200">
                {{ t('hostedRecharge.selfCheck.codexBanner') }}
              </p>
              <p class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.qCodex') }}</p>
              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-emerald-500 hover:bg-emerald-500/5"
                @click="push('res_codex')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.codexYes') }}</span>
                    <span class="rounded-full bg-emerald-500/15 px-2 py-0.5 text-[10px] font-bold text-emerald-700 dark:text-emerald-300">{{ t('hostedRecharge.selfCheck.codexYesTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.codexYesDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-emerald-600" aria-hidden="true" />
              </button>

              <button
                type="button"
                class="group flex w-full items-center justify-between gap-3 rounded-2xl border border-border bg-background/60 px-4 py-3 text-left transition-colors hover:border-amber-500 hover:bg-amber-500/5"
                @click="push('res_codex_no')"
              >
                <span class="min-w-0">
                  <span class="flex items-center gap-2">
                    <span class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.codexNo') }}</span>
                    <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-bold text-amber-700 dark:text-amber-300">{{ t('hostedRecharge.selfCheck.codexNoTag') }}</span>
                  </span>
                  <span class="mt-0.5 block text-xs text-muted-foreground">{{ t('hostedRecharge.selfCheck.codexNoDesc') }}</span>
                </span>
                <ArrowRight class="size-4 shrink-0 text-muted-foreground/60 transition-transform group-hover:translate-x-0.5 group-hover:text-amber-600" aria-hidden="true" />
              </button>
            </div>

            <!-- Results with Inline Live SKU Picker -->
            <div v-else-if="pickerMode" class="space-y-3">
              <div
                class="rounded-2xl px-4 py-3"
                :class="pickerMode === 'locked'
                  ? 'bg-amber-500/12 text-amber-950 dark:text-amber-100'
                  : pickerMode === 'codex'
                    ? 'bg-orange-500/12 text-orange-950 dark:text-orange-100'
                    : pickerMode === 'upgrade_same'
                      ? 'bg-emerald-500/12 text-emerald-950 dark:text-emerald-100'
                      : 'bg-emerald-500/12 text-emerald-950 dark:text-emerald-100'"
              >
                <div class="text-sm font-bold">
                  {{
                    pickerMode === 'upgrade_same'
                      ? t('hostedRecharge.selfCheck.resUpSameTitle', { region: upgradeLockedRegion?.label ?? '' })
                      : t(
                        pickerMode === 'cheap'
                          ? 'hostedRecharge.selfCheck.resCheapTitle'
                          : pickerMode === 'locked'
                            ? 'hostedRecharge.selfCheck.resLockedTitle'
                            : pickerMode === 'upgrade_new'
                              ? 'hostedRecharge.selfCheck.resUpNewTitle'
                              : 'hostedRecharge.selfCheck.resCodexTitle',
                      )
                  }}
                </div>
                <p class="mt-0.5 text-xs opacity-85">
                  {{
                    pickerMode === 'upgrade_same'
                      ? t('hostedRecharge.selfCheck.resUpSameDesc', {
                        tier: selectedCurrentTier?.label ?? '',
                        region: upgradeLockedRegion?.label ?? '',
                      })
                      : t(
                        pickerMode === 'cheap'
                          ? 'hostedRecharge.selfCheck.resCheapDesc'
                          : pickerMode === 'locked'
                            ? 'hostedRecharge.selfCheck.resLockedDesc'
                            : pickerMode === 'upgrade_new'
                              ? 'hostedRecharge.selfCheck.resUpNewDesc'
                              : 'hostedRecharge.selfCheck.resCodexDesc',
                      )
                  }}
                </p>
              </div>

              <div class="space-y-3 rounded-2xl border border-border bg-secondary/40 p-3.5">
                <div>
                  <div class="text-[11px] font-semibold text-muted-foreground">
                    {{
                      pickerMode === 'upgrade_same'
                        ? t('hostedRecharge.selfCheck.pickerUpgradePlan', { tier: selectedCurrentTier?.label ?? '' })
                        : t('hostedRecharge.selfCheck.pickerPlan')
                    }}
                  </div>
                  <div class="mt-1.5 flex flex-wrap gap-1.5">
                    <button
                      v-for="plan in pickerPlans"
                      :key="plan.value"
                      type="button"
                      class="rounded-xl border px-3 py-1.5 text-xs font-bold tabular-nums transition-colors"
                      :class="plan.value === activePlanOption?.value
                        ? 'border-emerald-600 bg-emerald-600 text-white'
                        : 'border-border bg-card text-foreground hover:border-emerald-500/60'"
                      @click="choosePlan(plan.value)"
                    >
                      {{ plan.label }}
                    </button>
                  </div>
                </div>

                <div v-if="regions.length">
                  <div class="text-[11px] font-semibold text-muted-foreground">
                    {{
                      pickerMode === 'upgrade_same'
                        ? t('hostedRecharge.selfCheck.pickerRegionLockedSame', { region: upgradeLockedRegion?.label ?? '' })
                        : t(pickerMode === 'locked' || pickerMode === 'codex' ? 'hostedRecharge.selfCheck.pickerRegionMatch' : 'hostedRecharge.selfCheck.pickerRegionCheapest')
                    }}
                  </div>
                  <div class="mt-1.5 flex flex-wrap gap-1.5">
                    <button
                      v-for="option in regions"
                      :key="option.id"
                      type="button"
                      :disabled="isRegionOptionDisabled(option)"
                      class="inline-flex items-center gap-1 rounded-xl border px-3 py-1.5 text-xs font-semibold tabular-nums transition-colors disabled:cursor-not-allowed disabled:opacity-40"
                      :class="option.id === selectedRegion?.id
                        ? 'border-foreground bg-foreground text-background'
                        : isRegionCrossBlocked(option)
                          ? 'border-dashed border-border bg-muted/40 text-muted-foreground line-through'
                          : 'border-border bg-card text-foreground hover:border-foreground/50'"
                      @click="selectPickerRegion(option)"
                    >
                      <Check v-if="option.id === selectedRegion?.id" class="size-3" aria-hidden="true" />
                      <Lock v-else-if="isRegionCrossBlocked(option)" class="size-3 shrink-0" aria-hidden="true" />
                      <span>{{ option.label }}</span>
                      <span>{{ option.available ? option.price : t('directPurchase.unavailable') }}</span>
                      <span
                        v-if="isRegionCrossBlocked(option)"
                        class="rounded bg-muted px-1 py-0.5 text-[10px] font-bold no-underline text-muted-foreground"
                      >
                        {{ t('hostedRecharge.selfCheck.regionCrossBlockedTag') }}
                      </span>
                      <span
                        v-else-if="pickerMode === 'upgrade_same' && option.available"
                        class="rounded px-1 py-0.5 text-[10px] font-bold"
                        :class="option.id === selectedRegion?.id ? 'bg-emerald-500 text-white' : 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'"
                      >
                        {{ t('hostedRecharge.selfCheck.regionSameMatchTag') }}
                      </span>
                      <span
                        v-else-if="option.lowest && option.available"
                        class="rounded px-1 py-0.5 text-[10px] font-bold"
                        :class="option.id === selectedRegion?.id ? 'bg-emerald-500 text-white' : 'bg-emerald-500/15 text-emerald-700 dark:text-emerald-300'"
                      >
                        {{ t('directPurchase.lowestPriceTag') }}
                      </span>
                    </button>
                  </div>

                  <p
                    v-if="pickerMode === 'upgrade_same' && !selectedRegion"
                    class="mt-2 rounded-xl bg-amber-500/12 px-3 py-2 text-xs font-medium text-amber-900 dark:text-amber-100"
                  >
                    {{ t('hostedRecharge.selfCheck.upgradeSameRegionUnavailable', { plan: activePlanOption?.label ?? '', region: upgradeLockedRegion?.label ?? '' }) }}
                  </p>
                </div>

                <button
                  type="button"
                  :disabled="!activePlanOption || (regions.length > 0 && !selectedRegion)"
                  class="flex h-11 w-full items-center justify-center rounded-xl bg-emerald-600 px-4 text-sm font-bold text-white transition-colors hover:bg-emerald-700 disabled:cursor-not-allowed disabled:opacity-50"
                  @click="applyChoice"
                >
                  {{
                    selectedRegion
                      ? t('hostedRecharge.selfCheck.applyBtn', { plan: activePlanOption?.label ?? '', region: selectedRegion.label, price: selectedRegion.price })
                      : t('hostedRecharge.selfCheck.applyBtnNoRegion', { plan: activePlanOption?.label ?? '' })
                  }}
                </button>

                <div v-if="pickerMode === 'upgrade_same'" class="grid grid-cols-2 gap-2">
                  <button
                    type="button"
                    class="h-9 rounded-xl border border-border bg-card text-xs font-bold text-foreground hover:bg-secondary"
                    @click="contactSupport"
                  >
                    {{ t('hostedRecharge.selfCheck.contactCsShortBtn') }}
                  </button>
                  <button
                    type="button"
                    class="h-9 rounded-xl border border-border bg-card text-xs font-bold text-foreground hover:bg-secondary"
                    @click="push('res_upgrade_new')"
                  >
                    {{ t('hostedRecharge.selfCheck.newAccBuyBtn') }}
                  </button>
                </div>
              </div>
            </div>

            <!-- Result: Active Subscription Renewal -->
            <div v-else-if="current === 'res_active'" class="space-y-3">
              <div class="rounded-2xl bg-rose-500/10 px-4 py-3 text-rose-900 dark:text-rose-100">
                <div class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.resActiveTitle') }}</div>
                <p class="mt-0.5 text-xs opacity-85">{{ t('hostedRecharge.selfCheck.resActiveDesc') }}</p>
              </div>
              <div class="grid grid-cols-2 gap-2">
                <button type="button" class="h-10 rounded-xl border border-border bg-background text-xs font-bold hover:bg-secondary" @click="dismiss">
                  {{ t('hostedRecharge.selfCheck.laterBtn') }}
                </button>
                <button type="button" class="h-10 rounded-xl bg-foreground text-xs font-bold text-background hover:opacity-90" @click="push('res_cheap')">
                  {{ t('hostedRecharge.selfCheck.newAccBuyBtn') }}
                </button>
              </div>
            </div>

            <!-- Result: Apple / Google Store Limit -->
            <div v-else-if="current === 'res_store'" class="space-y-3">
              <div class="rounded-2xl bg-rose-500/10 px-4 py-3 text-rose-900 dark:text-rose-100">
                <div class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.resStoreTitle') }}</div>
                <p class="mt-0.5 text-xs opacity-85">{{ t('hostedRecharge.selfCheck.resStoreDesc') }}</p>
              </div>
              <div class="grid grid-cols-2 gap-2">
                <button type="button" class="h-10 rounded-xl border border-border bg-background text-xs font-bold hover:bg-secondary" @click="dismiss">
                  {{ t('hostedRecharge.selfCheck.gotItBtn') }}
                </button>
                <button type="button" class="h-10 rounded-xl bg-foreground text-xs font-bold text-background hover:opacity-90" @click="push('res_cheap')">
                  {{ t('hostedRecharge.selfCheck.newAccBuyBtn') }}
                </button>
              </div>
            </div>

            <!-- Result: Contact Support for Same-Region Upgrade -->
            <div v-else-if="current === 'res_cs'" class="space-y-3">
              <div class="rounded-2xl bg-emerald-500/10 px-4 py-3 text-emerald-950 dark:text-emerald-100">
                <div class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.resCsTitle') }}</div>
                <p class="mt-0.5 text-xs opacity-85">
                  {{ t(csFromUnknownRegion ? 'hostedRecharge.selfCheck.resCsUnknownDesc' : 'hostedRecharge.selfCheck.resCsDesc') }}
                </p>
              </div>
              <div class="space-y-2">
                <button type="button" class="h-11 w-full rounded-xl bg-emerald-600 text-sm font-bold text-white transition-colors hover:bg-emerald-700" @click="contactSupport">
                  {{ t('hostedRecharge.selfCheck.contactCsBtn') }}
                </button>
                <button type="button" class="h-10 w-full rounded-xl border border-border bg-background text-xs font-bold hover:bg-secondary" @click="push('res_upgrade_new')">
                  {{ t('hostedRecharge.selfCheck.switchNewProBtn') }}
                </button>
              </div>
            </div>

            <!-- Result: Codex Not Ready -->
            <div v-else-if="current === 'res_codex_no'" class="space-y-3">
              <div class="rounded-2xl bg-amber-500/12 px-4 py-3 text-amber-950 dark:text-amber-100">
                <div class="text-sm font-bold">{{ t('hostedRecharge.selfCheck.resCodexNoTitle') }}</div>
                <p class="mt-0.5 text-xs opacity-85">{{ t('hostedRecharge.selfCheck.resCodexNoDesc') }}</p>
              </div>
              <div class="grid grid-cols-2 gap-2">
                <button
                  v-if="subscriptionPlans.length"
                  type="button"
                  class="h-10 rounded-xl bg-emerald-600 text-xs font-bold text-white hover:bg-emerald-700"
                  @click="push('res_cheap')"
                >
                  {{ t('hostedRecharge.selfCheck.goBuySubBtn') }}
                </button>
                <button
                  type="button"
                  class="h-10 rounded-xl border border-border bg-background text-xs font-bold hover:bg-secondary"
                  :class="{ 'col-span-2': !subscriptionPlans.length }"
                  @click="push('res_codex')"
                >
                  {{ t('hostedRecharge.selfCheck.stillTryCodexBtn') }}
                </button>
              </div>
            </div>
          </div>

          <div class="border-t border-border bg-secondary/50 px-5 py-2 text-center text-[11px] text-muted-foreground">
            {{ t('hostedRecharge.selfCheck.footer') }}
          </div>
        </div>
      </div>
    </Transition>
  </Teleport>

  <ServiceRequestDialog
    v-if="ticketDialogOpen"
    :initial="{ business: 'consult' }"
    @open="handleTicketOpen"
    @dismiss="ticketDialogOpen = false"
  />
</template>

<style scoped>
.self-check-sheet-enter-active,
.self-check-sheet-leave-active {
  transition: opacity 220ms ease;
}

.self-check-sheet-enter-active .self-check-panel,
.self-check-sheet-leave-active .self-check-panel {
  transition: transform 280ms cubic-bezier(0.22, 1, 0.36, 1), opacity 200ms ease;
}

.self-check-sheet-enter-from,
.self-check-sheet-leave-to {
  opacity: 0;
}

.self-check-sheet-enter-from.self-check-pos-bottom .self-check-panel,
.self-check-sheet-leave-to.self-check-pos-bottom .self-check-panel {
  transform: translateY(100%);
  opacity: 0.7;
}

.self-check-sheet-enter-from.self-check-pos-center .self-check-panel,
.self-check-sheet-leave-to.self-check-pos-center .self-check-panel {
  transform: scale(0.95) translateY(8px);
  opacity: 0;
}

.self-check-sheet-enter-from.self-check-pos-right .self-check-panel,
.self-check-sheet-leave-to.self-check-pos-right .self-check-panel {
  transform: translateX(100%);
  opacity: 0.8;
}

.self-check-sheet-enter-from.self-check-pos-left .self-check-panel,
.self-check-sheet-leave-to.self-check-pos-left .self-check-panel {
  transform: translateX(-100%);
  opacity: 0.8;
}

@media (prefers-reduced-motion: reduce) {
  .self-check-sheet-enter-active,
  .self-check-sheet-leave-active,
  .self-check-sheet-enter-active .self-check-panel,
  .self-check-sheet-leave-active .self-check-panel {
    transition: none;
  }
}
</style>
