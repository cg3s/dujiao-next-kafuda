<template>
  <div ref="container" class="recharge-progress" :class="{ animated: scene && !finished, finished }">
    <canvas v-if="scene && !finished" ref="canvas" class="journey" aria-hidden="true" />
    <ol class="grid grid-cols-3" :aria-label="t('hostedRecharge.progress.title')">
      <li v-for="(step, index) in steps" :key="step.key"
        class="relative flex min-w-0 flex-col items-center gap-3 text-center"
        :aria-current="step.state === 'active' ? 'step' : undefined">
        <span v-if="index" aria-hidden="true" class="track"
          :class="step.state === 'done' || (step.state === 'active' && (!scene || finished))
            ? 'bg-emerald-500 dark:bg-emerald-400'
            : step.state === 'active' ? 'bg-primary/15' : 'bg-border'" />
        <span aria-hidden="true" class="node relative z-10 grid place-items-center rounded-full"
          :class="step.state === 'done'
            ? 'bg-emerald-50 text-emerald-700 ring-1 ring-inset ring-emerald-300 dark:bg-emerald-950 dark:text-emerald-300 dark:ring-emerald-800'
            : step.state === 'active'
              ? 'bg-primary text-primary-foreground ring-4 ring-primary/10'
              : 'bg-secondary text-muted-foreground ring-1 ring-inset ring-border'">
          <component :is="icons[step.key]" class="size-1/2" />
          <span v-if="step.state === 'done'"
            class="absolute -right-1 -bottom-0.5 grid size-2/5 place-items-center rounded-full bg-emerald-600 text-white ring-2 ring-card dark:bg-emerald-400 dark:text-emerald-950">
            <Check class="size-3/4" :stroke-width="3" />
          </span>
        </span>
        <span class="max-w-full text-balance text-xs font-medium leading-5 wrap-anywhere sm:text-sm"
          :class="{ 'text-primary font-semibold': step.state === 'active', 'text-muted-foreground': step.state === 'pending' }">
          {{ t(`hostedRecharge.steps.${step.key}`) }}
          <span v-if="step.state === 'done'" class="sr-only">{{ t('order.status.completed') }}</span>
        </span>
      </li>
    </ol>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, useTemplateRef, watch, watchEffect } from 'vue'
import { useDocumentVisibility, useElementSize, useElementVisibility, usePreferredReducedMotion } from '@vueuse/core'
import { Check, CreditCard, UserRound, Zap } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { hostedRechargeScene, hostedRechargeSteps, type HostedRechargeStage } from '../utils/hostedRechargeStatus'
import { useTheme } from '../utils/theme'
import { drawJourney, loadJourney } from './recharge/drawJourney'

const props = defineProps<{ stage: HostedRechargeStage; paused?: boolean; unavailable: boolean }>()
const { t } = useI18n()
const { theme } = useTheme()
const icons = { payment: CreditCard, account: UserRound, fulfillment: Zap }
const steps = computed(() => hostedRechargeSteps(props.stage))
const reducedMotion = usePreferredReducedMotion()
const scene = computed(() => reducedMotion.value === 'reduce'
  ? null
  : hostedRechargeScene(props.stage, props.paused, props.unavailable))

const container = useTemplateRef('container')
const canvas = useTemplateRef('canvas')
const visible = useElementVisibility(container)
const documentState = useDocumentVisibility()
const { width, height } = useElementSize(canvas)
const artwork = shallowRef<Awaited<ReturnType<typeof loadJourney>>>()
const finished = ref(false)
let elapsed = 0

// Polling can replace the status object every five seconds. Restart only for a new scene.
watch(scene, async (next, _, onCleanup) => {
  artwork.value = undefined
  elapsed = 0
  finished.value = false
  if (!next) return

  let cancelled = false
  onCleanup(() => { cancelled = true })
  try {
    const loaded = await loadJourney(next)
    if (!cancelled) artwork.value = loaded
  } catch {
    // A missing decorative asset must never hide the order steps.
    if (!cancelled) finished.value = true
  }
}, { immediate: true })

watchEffect((onCleanup) => {
  const el = canvas.value
  const art = artwork.value
  const w = width.value
  const h = height.value
  if (!el || !art || !w || !h || !visible.value || documentState.value !== 'visible') return
  const ctx = el.getContext('2d')
  if (!ctx) {
    finished.value = true
    return
  }
  const dark = theme.value === 'dark'
  const victory = t('hostedRecharge.victory')
  const radius = parseFloat(getComputedStyle(el).getPropertyValue('--diameter')) / 2
  const ratio = Math.min(window.devicePixelRatio || 1, 2)
  el.width = Math.round(w * ratio)
  el.height = Math.round(h * ratio)
  ctx.scale(ratio, ratio)

  let previous = 0
  let frame = 0
  const paint = (now: number) => {
    if (!previous || now - previous >= 1000 / 30) {
      if (previous) elapsed += Math.min(100, now - previous)
      previous = now
      if (drawJourney(ctx, art, elapsed, w, h, radius, dark, victory)) {
        if (art.scene === 'finish') {
          finished.value = true
          artwork.value = undefined
        }
        return
      }
    }
    frame = requestAnimationFrame(paint)
  }
  frame = requestAnimationFrame(paint)
  onCleanup(() => cancelAnimationFrame(frame))
}, { flush: 'post' })
</script>

<style scoped>
.recharge-progress {
  --diameter: 56px;
  --space: 6px;
  position: relative;
  isolation: isolate;
  container-type: inline-size;
}
.recharge-progress.animated { --space: 78px; }
ol { padding-top: var(--space); }
@media (prefers-reduced-motion: no-preference) {
  .finished ol { transition: padding-top 0.35s ease-out; }
}
.node { width: var(--diameter); height: var(--diameter); }
.track {
  position: absolute;
  right: 50%;
  top: calc(var(--diameter) / 2);
  width: 100%;
  height: 3px;
  transform: translateY(-50%);
}
.journey {
  pointer-events: none;
  position: absolute;
  z-index: 1;
  inset: 0 0 auto;
  width: 100%;
  height: calc(var(--space) + var(--diameter) / 2 + 5px);
}
@container (max-width: 570px) {
  ol, .journey { --diameter: 42px; }
  .animated ol, .animated .journey { --space: 56px; }
}
@container (max-width: 285px) {
  ol, .journey { --diameter: 36px; }
}
</style>
