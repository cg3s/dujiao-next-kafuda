<template>
  <section class="au-container au-reveal mt-14" aria-labelledby="aurora-soul-heading">
    <div
      class="au-soul-stage p-6 text-slate-100 sm:p-8 lg:p-10"
      @mouseenter="hoverPaused = true"
      @mouseleave="hoverPaused = false"
    >
      <!-- Ambient Orbs & Grid -->
      <div class="au-soul-orb -left-16 -top-16 h-56 w-56 bg-indigo-500/35" aria-hidden="true" />
      <div class="au-soul-orb -right-12 top-1/3 h-64 w-64 bg-violet-500/25" style="animation-delay: -3s" aria-hidden="true" />
      <div class="au-soul-orb bottom-0 left-1/3 h-48 w-48 bg-emerald-500/20" style="animation-delay: -5.5s" aria-hidden="true" />
      <div class="au-grid-bg opacity-35" aria-hidden="true" />

      <div class="relative space-y-8">
        <!-- Top Manifesto Header -->
        <div class="flex flex-col gap-5 lg:flex-row lg:items-end lg:justify-between">
          <div class="max-w-3xl space-y-3">
            <div class="inline-flex items-center gap-2 rounded-full border border-indigo-400/30 bg-indigo-500/15 px-3.5 py-1 text-[11px] font-bold tracking-wider text-indigo-200 uppercase">
              <span class="relative flex h-2 w-2">
                <span class="au-soul-ring absolute inline-flex h-full w-full rounded-full bg-emerald-400" />
                <span class="relative inline-flex h-2 w-2 rounded-full bg-emerald-400" />
              </span>
              <span>{{ t('aurora.soul.eyebrow', { brand: brandName }) }}</span>
            </div>

            <h2
              id="aurora-soul-heading"
              class="text-2xl font-extrabold tracking-tight text-white sm:text-3xl lg:text-[34px] lg:leading-tight"
            >
              <span>{{ t('aurora.soul.titlePrefix') }}</span>
              <span class="au-soul-shimmer">{{ t('aurora.soul.titleHighlight') }}</span>
            </h2>

            <p class="max-w-2xl text-sm leading-relaxed text-slate-300">
              {{ t('aurora.soul.manifesto', { brand: brandName }) }}
            </p>
          </div>

          <!-- Interactive Trigger Controls -->
          <div class="flex flex-wrap items-center gap-3 shrink-0">
            <button
              type="button"
              :disabled="simulating"
              class="au-btn-gradient inline-flex h-11 items-center gap-2 rounded-full px-5 text-xs font-bold text-white shadow-lg transition-all hover:-translate-y-0.5 disabled:opacity-80"
              @click="runSimulation"
            >
              <Sparkles v-if="simulating" class="h-4 w-4 animate-spin" />
              <RotateCcw v-else-if="simulationDone" class="h-4 w-4" />
              <Play v-else class="h-4 w-4 fill-current" />
              <span>
                {{
                  simulating
                    ? t('aurora.soul.simulatingBtn')
                    : simulationDone
                      ? t('aurora.soul.replayBtn')
                      : t('aurora.soul.simulateBtn')
                }}
              </span>
            </button>
            <RouterLink
              to="/products"
              class="inline-flex h-11 items-center gap-1.5 rounded-full border border-white/20 bg-white/8 px-5 text-xs font-semibold text-white backdrop-blur-xs transition-colors hover:border-white/35 hover:bg-white/15"
            >
              <span>{{ t('aurora.soul.exploreBtn') }}</span>
              <ArrowRight class="h-3.5 w-3.5" />
            </RouterLink>
          </div>
        </div>

        <!-- Main Interactive 12-Col Stage -->
        <div class="grid grid-cols-1 items-stretch gap-6 lg:grid-cols-12">
          <!-- Left 5 cols: 4 Clickable Soul Pillars -->
          <div class="flex flex-col gap-2.5 lg:col-span-5" role="tablist" :aria-label="t('aurora.soul.stageTag')">
            <button
              v-for="(pillar, idx) in pillars"
              :key="pillar.key"
              type="button"
              role="tab"
              :aria-selected="activeIndex === idx"
              class="group relative w-full rounded-2xl border p-4 text-left transition-all duration-300"
              :class="activeIndex === idx
                ? 'border-indigo-400/60 bg-white/10 shadow-[0_12px_32px_-16px_rgba(99,102,241,0.65)]'
                : 'border-white/10 bg-white/[0.03] hover:border-white/20 hover:bg-white/[0.06]'"
              @click="selectPillar(idx)"
            >
              <div class="flex items-center justify-between gap-2">
                <div class="flex items-center gap-2.5 min-w-0">
                  <span
                    class="grid h-8 w-8 shrink-0 place-items-center rounded-xl transition-colors"
                    :class="activeIndex === idx
                      ? 'bg-indigo-500 text-white shadow-sm'
                      : 'bg-white/8 text-indigo-300 group-hover:bg-white/12'"
                  >
                    <component :is="pillar.icon" class="h-4 w-4" />
                  </span>
                  <div class="min-w-0">
                    <div class="text-[10px] font-bold tracking-wider uppercase" :class="activeIndex === idx ? 'text-indigo-300' : 'text-slate-400'">
                      {{ pillar.tag }}
                    </div>
                    <div class="truncate text-sm font-bold text-white">
                      {{ pillar.title }}
                    </div>
                  </div>
                </div>
                <span
                  class="shrink-0 rounded-full px-2.5 py-0.5 text-[10px] font-semibold"
                  :class="activeIndex === idx
                    ? 'bg-emerald-500/20 text-emerald-300 border border-emerald-400/30'
                    : 'bg-white/6 text-slate-400'"
                >
                  {{ pillar.metric }}
                </span>
              </div>

              <p
                v-if="activeIndex === idx"
                class="mt-2.5 text-xs leading-relaxed text-slate-300"
              >
                {{ pillar.desc }}
              </p>
            </button>
          </div>

          <!-- Right 7 cols: Live Animated Pipeline Theater -->
          <div class="flex flex-col justify-between rounded-2xl border border-white/12 bg-slate-950/65 p-5 backdrop-blur-md lg:col-span-7 sm:p-6">
            <!-- Stage Top Strip -->
            <div class="flex flex-wrap items-center justify-between gap-2 border-b border-white/10 pb-3.5">
              <div class="flex items-center gap-2">
                <span class="h-2 w-2 rounded-full bg-indigo-400" />
                <span class="text-xs font-bold tracking-wider text-indigo-200 uppercase">{{ t('aurora.soul.stageTag') }}</span>
              </div>
              <button
                type="button"
                class="inline-flex items-center gap-1.5 rounded-full border border-white/12 bg-white/5 px-2.5 py-1 text-[11px] font-medium text-slate-300 transition-colors hover:border-white/25 hover:text-white"
                @click="toggleAutoCycle"
              >
                <span
                  class="h-1.5 w-1.5 rounded-full"
                  :class="autoCycle && !simulating ? 'bg-emerald-400' : 'bg-amber-400'"
                />
                <span>{{ autoCycle && !simulating ? t('aurora.soul.autoCycleOn') : t('aurora.soul.autoCyclePaused') }}</span>
              </button>
            </div>

            <!-- Interactive 4-Node Animated SVG Flow -->
            <div class="relative my-5">
              <!-- Connecting Animated SVG Beam (desktop) -->
              <svg
                class="pointer-events-none absolute left-0 right-0 top-7 hidden h-10 w-full sm:block"
                viewBox="0 0 600 40"
                preserveAspectRatio="none"
                aria-hidden="true"
              >
                <defs>
                  <linearGradient id="auSoulBeamGrad" x1="0%" y1="0%" x2="100%" y2="0%">
                    <stop offset="0%" stop-color="#6366f1" />
                    <stop offset="50%" stop-color="#a855f7" />
                    <stop offset="100%" stop-color="#10b981" />
                  </linearGradient>
                </defs>
                <!-- Base track -->
                <path
                  d="M 55 20 C 140 20, 160 20, 225 20 C 290 20, 310 20, 375 20 C 440 20, 460 20, 545 20"
                  fill="none"
                  stroke="rgba(148, 163, 184, 0.22)"
                  stroke-width="2.5"
                  stroke-linecap="round"
                />
                <!-- Animated energy stream -->
                <path
                  d="M 55 20 C 140 20, 160 20, 225 20 C 290 20, 310 20, 375 20 C 440 20, 460 20, 545 20"
                  fill="none"
                  stroke="url(#auSoulBeamGrad)"
                  stroke-width="3"
                  stroke-linecap="round"
                  :class="simulating ? 'au-soul-beam-fast' : 'au-soul-beam'"
                />
              </svg>

              <!-- 4 Interactive Nodes -->
              <div class="relative grid grid-cols-2 gap-3 sm:grid-cols-4">
                <button
                  v-for="(node, nIdx) in pipelineNodes"
                  :key="node.key"
                  type="button"
                  class="flex flex-col items-center rounded-2xl border p-3 text-center transition-all duration-300"
                  :class="nodeCardClass(nIdx)"
                  @click="selectPillar(nIdx)"
                >
                  <div class="relative grid h-11 w-11 place-items-center rounded-full border transition-all duration-300" :class="nodeCircleClass(nIdx)">
                    <span
                      v-if="isNodeCurrent(nIdx)"
                      class="au-soul-ring absolute inset-0 rounded-full border-2 border-indigo-400"
                    />
                    <Check v-if="isNodeCompleted(nIdx)" class="h-5 w-5 text-emerald-300" />
                    <component :is="node.icon" v-else class="h-5 w-5" />
                  </div>
                  <div class="mt-2.5 text-xs font-bold text-white leading-snug">{{ node.label }}</div>
                  <div class="mt-0.5 text-[10px] text-slate-400 leading-tight">{{ node.sub }}</div>
                </button>
              </div>

              <!-- Progress bar synced with active step or simulation -->
              <div class="mt-4 h-1.5 w-full overflow-hidden rounded-full bg-white/8">
                <div
                  class="h-full rounded-full bg-gradient-to-r from-indigo-500 via-violet-500 to-emerald-400 transition-all duration-500 ease-out"
                  :style="{ width: `${pipelineProgress}%` }"
                />
              </div>
            </div>

            <!-- Live Simulation Completion Banner -->
            <div
              v-if="simulationDone"
              class="mb-4 flex items-center gap-2 rounded-xl border border-emerald-400/40 bg-emerald-500/15 px-3.5 py-2.5 text-xs font-semibold text-emerald-200"
            >
              <CheckCircle2 class="h-4 w-4 shrink-0 text-emerald-400" />
              <span>{{ t('aurora.soul.simDoneBanner') }}</span>
            </div>

            <!-- Live Security & Engine Trace Console -->
            <div class="rounded-xl border border-white/10 bg-[#070b18] p-4 font-mono text-xs">
              <div class="mb-2.5 flex items-center justify-between gap-2 border-b border-white/8 pb-2">
                <div class="flex items-center gap-1.5">
                  <span class="h-2.5 w-2.5 rounded-full bg-rose-500/80" />
                  <span class="h-2.5 w-2.5 rounded-full bg-amber-400/80" />
                  <span class="h-2.5 w-2.5 rounded-full bg-emerald-400/80" />
                  <span class="ml-2 text-[11px] font-semibold text-slate-300">{{ activePillar.terminalTitle }}</span>
                </div>
                <span class="text-[10px] text-emerald-400">VERIFIED</span>
              </div>

              <div class="space-y-1.5">
                <div
                  v-for="(line, lIdx) in activePillar.logs"
                  :key="`${activePillar.key}-${lIdx}`"
                  class="flex items-start gap-2 transition-all duration-300"
                  :class="visibleLogCount > lIdx ? 'opacity-100 translate-x-0' : 'opacity-25 translate-x-1'"
                >
                  <span class="select-none text-indigo-400">$</span>
                  <span
                    class="break-all leading-relaxed"
                    :class="lIdx === activePillar.logs.length - 1 ? 'text-emerald-300 font-semibold' : 'text-slate-300'"
                  >
                    {{ line }}
                  </span>
                </div>
              </div>
            </div>

            <p class="mt-3 text-[11px] text-slate-400">
              {{ t('aurora.soul.stageHint') }}
            </p>
          </div>
        </div>

        <!-- Bottom 4-Stat Belief Bar -->
        <div class="grid grid-cols-2 gap-3 border-t border-white/10 pt-6 sm:grid-cols-4">
          <div
            v-for="stat in stats"
            :key="stat.label"
            class="rounded-xl border border-white/8 bg-white/[0.03] px-4 py-3 text-center sm:text-left"
          >
            <div class="font-mono text-xl font-extrabold text-white sm:text-2xl">{{ stat.value }}</div>
            <div class="mt-0.5 text-xs text-slate-400">{{ stat.label }}</div>
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight,
  Check,
  CheckCircle2,
  Flame,
  Globe2,
  Play,
  RotateCcw,
  ShieldCheck,
  Sparkles,
  UserCheck,
  Zap,
} from 'lucide-vue-next'
import { useFooterConfig } from '../../../composables/useFooterConfig'

const props = defineProps<{ invoiceEnabled: boolean }>()
const { t } = useI18n()
const { brandSiteName: brandName } = useFooterConfig()

const activeIndex = ref(0)
const autoCycle = ref(true)
const hoverPaused = ref(false)
const simulating = ref(false)
const simStep = ref(-1)
const simulationDone = ref(false)
const visibleLogCount = ref(4)

let cycleTimer: ReturnType<typeof setInterval> | null = null
const simTimers: Array<ReturnType<typeof setTimeout>> = []

const clearSimTimers = () => {
  while (simTimers.length > 0) {
    const id = simTimers.pop()
    if (id !== undefined) clearTimeout(id)
  }
}

const pillars = computed(() => [
  {
    key: 'zeroPassword',
    icon: ShieldCheck,
    tag: t('aurora.soul.pillars.zeroPassword.tag'),
    title: t('aurora.soul.pillars.zeroPassword.title'),
    desc: t('aurora.soul.pillars.zeroPassword.desc'),
    metric: t('aurora.soul.pillars.zeroPassword.metric'),
    terminalTitle: t('aurora.soul.pillars.zeroPassword.terminalTitle'),
    logs: [
      t('aurora.soul.pillars.zeroPassword.log1'),
      t('aurora.soul.pillars.zeroPassword.log2'),
      t('aurora.soul.pillars.zeroPassword.log3'),
      t('aurora.soul.pillars.zeroPassword.log4'),
    ],
  },
  {
    key: 'smartRouting',
    icon: Globe2,
    tag: t('aurora.soul.pillars.smartRouting.tag'),
    title: t('aurora.soul.pillars.smartRouting.title'),
    desc: t('aurora.soul.pillars.smartRouting.desc'),
    metric: t('aurora.soul.pillars.smartRouting.metric'),
    terminalTitle: t('aurora.soul.pillars.smartRouting.terminalTitle'),
    logs: [
      t('aurora.soul.pillars.smartRouting.log1'),
      t('aurora.soul.pillars.smartRouting.log2'),
      t('aurora.soul.pillars.smartRouting.log3'),
      t('aurora.soul.pillars.smartRouting.log4'),
    ],
  },
  {
    key: 'instantPipeline',
    icon: Zap,
    tag: t('aurora.soul.pillars.instantPipeline.tag'),
    title: t('aurora.soul.pillars.instantPipeline.title'),
    desc: t('aurora.soul.pillars.instantPipeline.desc'),
    metric: t('aurora.soul.pillars.instantPipeline.metric'),
    terminalTitle: t('aurora.soul.pillars.instantPipeline.terminalTitle'),
    logs: [
      t('aurora.soul.pillars.instantPipeline.log1'),
      t('aurora.soul.pillars.instantPipeline.log2'),
      t('aurora.soul.pillars.instantPipeline.log3'),
      t('aurora.soul.pillars.instantPipeline.log4'),
    ],
  },
  {
    key: 'enterpriseTrust',
    icon: CheckCircle2,
    tag: t('aurora.soul.pillars.enterpriseTrust.tag'),
    title: t('aurora.soul.pillars.enterpriseTrust.title'),
    desc: [
      t('aurora.soul.pillars.enterpriseTrust.desc'),
      props.invoiceEnabled ? t('aurora.soul.pillars.enterpriseTrust.invoiceDesc') : '',
    ].filter(Boolean).join(' '),
    metric: t('aurora.soul.pillars.enterpriseTrust.metric'),
    terminalTitle: t('aurora.soul.pillars.enterpriseTrust.terminalTitle'),
    logs: [
      t('aurora.soul.pillars.enterpriseTrust.log1'),
      t('aurora.soul.pillars.enterpriseTrust.log2'),
      ...(props.invoiceEnabled ? [t('aurora.soul.pillars.enterpriseTrust.log3')] : []),
      t('aurora.soul.pillars.enterpriseTrust.log4'),
    ],
  },
])

const pipelineNodes = computed(() => [
  { key: 'account', icon: UserCheck, label: t('aurora.soul.nodes.account'), sub: t('aurora.soul.nodes.accountSub') },
  { key: 'route', icon: Globe2, label: t('aurora.soul.nodes.route'), sub: t('aurora.soul.nodes.routeSub') },
  { key: 'activate', icon: Zap, label: t('aurora.soul.nodes.activate'), sub: t('aurora.soul.nodes.activateSub') },
  { key: 'wipe', icon: Flame, label: t('aurora.soul.nodes.wipe'), sub: t('aurora.soul.nodes.wipeSub') },
])

const stats = computed(() => [
  { value: t('aurora.soul.stats.passwordVal'), label: t('aurora.soul.stats.passwordLabel') },
  { value: t('aurora.soul.stats.exclusiveVal'), label: t('aurora.soul.stats.exclusiveLabel') },
  { value: t('aurora.soul.stats.speedVal'), label: t('aurora.soul.stats.speedLabel') },
  { value: t('aurora.soul.stats.refundVal'), label: t('aurora.soul.stats.refundLabel') },
])

const activePillar = computed(() => pillars.value[activeIndex.value] ?? pillars.value[0]!)

const pipelineProgress = computed(() => {
  if (simulationDone.value) return 100
  if (simulating.value) return Math.min(100, ((simStep.value + 1) / 4) * 100)
  return ((activeIndex.value + 1) / 4) * 100
})

const isNodeCompleted = (idx: number) => {
  if (simulationDone.value) return true
  if (simulating.value) return idx < simStep.value
  return idx < activeIndex.value
}

const isNodeCurrent = (idx: number) => {
  if (simulationDone.value) return false
  if (simulating.value) return idx === simStep.value
  return idx === activeIndex.value
}

const nodeCardClass = (idx: number) => {
  if (isNodeCompleted(idx)) {
    return 'border-emerald-400/40 bg-emerald-500/10'
  }
  if (isNodeCurrent(idx)) {
    return 'border-indigo-400/70 bg-indigo-500/18 shadow-[0_0_24px_-6px_rgba(99,102,241,0.75)]'
  }
  return 'border-white/10 bg-white/[0.03] hover:border-white/25'
}

const nodeCircleClass = (idx: number) => {
  if (isNodeCompleted(idx)) {
    return 'border-emerald-400/60 bg-emerald-500/20 text-emerald-300'
  }
  if (isNodeCurrent(idx)) {
    return 'border-indigo-300 bg-indigo-500 text-white'
  }
  return 'border-white/15 bg-slate-900 text-slate-300'
}

const selectPillar = (idx: number) => {
  clearSimTimers()
  simulating.value = false
  simulationDone.value = false
  simStep.value = -1
  autoCycle.value = false
  activeIndex.value = idx
  visibleLogCount.value = 4
}

const toggleAutoCycle = () => {
  autoCycle.value = !autoCycle.value
}

const runSimulation = () => {
  clearSimTimers()
  autoCycle.value = false
  simulationDone.value = false
  simulating.value = true
  simStep.value = 0
  activeIndex.value = 0
  visibleLogCount.value = 1

  const schedule = [
    { delay: 320, fn: () => { visibleLogCount.value = 4 } },
    { delay: 750, fn: () => { simStep.value = 1; activeIndex.value = 1; visibleLogCount.value = 2 } },
    { delay: 1100, fn: () => { visibleLogCount.value = 4 } },
    { delay: 1550, fn: () => { simStep.value = 2; activeIndex.value = 2; visibleLogCount.value = 2 } },
    { delay: 1900, fn: () => { visibleLogCount.value = 4 } },
    { delay: 2350, fn: () => { simStep.value = 3; activeIndex.value = 3; visibleLogCount.value = 2 } },
    { delay: 2700, fn: () => { visibleLogCount.value = 4 } },
    {
      delay: 3050,
      fn: () => {
        simulating.value = false
        simulationDone.value = true
        simStep.value = 4
      },
    },
  ]

  for (const item of schedule) {
    simTimers.push(setTimeout(item.fn, item.delay))
  }
}

onMounted(() => {
  cycleTimer = setInterval(() => {
    if (!autoCycle.value || hoverPaused.value || simulating.value || simulationDone.value) return
    activeIndex.value = (activeIndex.value + 1) % 4
  }, 5500)
})

onUnmounted(() => {
  if (cycleTimer !== null) clearInterval(cycleTimer)
  clearSimTimers()
})
</script>
