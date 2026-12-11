<template>
  <div
    class="relative flex flex-col items-center justify-center py-6 lg:py-10"
    @touchstart.passive="onTouchStart"
    @touchend.passive="onTouchEnd"
  >
    <!-- Soft Ambient Radial Halo -->
    <div class="sp-stage-halo" :style="{ background: accent.halo }" aria-hidden="true" />

    <!-- Animated Stage Artwork (Product Image Frame OR Synthesized Digital Pass Card) -->
    <Transition name="sp-stage-fade" mode="out-in">
      <div
        v-if="shownImage"
        :key="`img-${shownImage}`"
        class="sp-image-stage relative z-10 flex aspect-[4/3] w-[min(352px,86vw)] items-center justify-center overflow-hidden p-5 sm:w-[396px]"
      >
        <img
          :src="shownImage"
          :alt="title"
          class="max-h-full max-w-full rounded-[16px] object-contain"
          @error="markFailed(shownImage)"
        />
        <div
          v-if="priceLabel"
          class="absolute bottom-3.5 right-3.5 rounded-full border border-border/80 bg-card/88 px-3 py-1 font-mono text-xs font-semibold tabular-nums text-foreground backdrop-blur-md shadow-xs"
        >
          {{ priceLabel }}
        </div>
      </div>

      <div
        v-else
        :key="`card-${stageKey}`"
        class="sp-pass-card relative z-10 flex aspect-[1.58/1] w-[min(340px,86vw)] flex-col justify-between overflow-hidden p-6 sm:w-[388px] sm:p-7"
        :style="{
          background: accent.cardGradient,
          color: accent.cardInk,
        }"
      >
        <!-- Subtle top specular edge -->
        <div
          class="pointer-events-none absolute inset-0 rounded-[22px]"
          style="box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.2)"
          aria-hidden="true"
        />

        <!-- Architectural Monogram Watermark on Right Half -->
        <div
          class="pointer-events-none absolute -bottom-10 -right-5 select-none text-[168px] font-bold leading-none tracking-[-0.06em] opacity-[0.09]"
          aria-hidden="true"
        >
          {{ monogram }}
        </div>
        <div
          class="pointer-events-none absolute -right-12 -top-12 h-44 w-44 rounded-full border border-current opacity-[0.09]"
          aria-hidden="true"
        />

        <!-- Card Top Row -->
        <div class="relative z-10 flex items-center justify-between gap-3">
          <div
            class="grid h-10 w-10 place-items-center rounded-[12px] text-sm font-bold tracking-tight"
            :style="{ background: accent.cardBadgeBg }"
          >
            {{ monogram }}
          </div>
          <span
            v-if="badgeLabel"
            class="rounded-full px-2.5 py-1 text-[11px] font-medium backdrop-blur-xs"
            :style="{ background: accent.cardBadgeBg, color: accent.cardMuted }"
          >
            {{ badgeLabel }}
          </span>
        </div>

        <!-- Card Bottom Row -->
        <div class="relative z-10 flex items-end justify-between gap-4">
          <div class="min-w-0">
            <div
              v-if="categoryLabel"
              class="truncate text-[11px] font-medium tracking-wide uppercase"
              :style="{ color: accent.cardMuted }"
            >
              {{ categoryLabel }}
            </div>
            <div class="mt-0.5 line-clamp-1 text-[22px] font-semibold leading-tight tracking-[-0.03em] sm:text-[25px]">
              {{ title }}
            </div>
            <div
              v-if="skuSubtitle"
              class="mt-1 line-clamp-1 text-xs font-medium"
              :style="{ color: accent.cardMuted }"
            >
              {{ skuSubtitle }}
            </div>
          </div>

          <div
            v-if="priceLabel"
            class="shrink-0 font-mono text-[19px] font-semibold leading-none tracking-[-0.02em] tabular-nums sm:text-[21px]"
          >
            {{ priceLabel }}
          </div>
        </div>
      </div>
    </Transition>

    <!-- Caption & Pagination Dots -->
    <div class="relative z-10 mt-7 flex flex-col items-center text-center">
      <div class="max-w-[340px] truncate text-[17px] font-semibold tracking-[-0.02em] text-foreground">
        {{ title }}
      </div>
      <div v-if="captionSubtitle" class="mt-1 max-w-[340px] truncate text-xs text-muted-foreground">
        {{ captionSubtitle }}
      </div>

      <div v-if="dots && dots.length > 1" class="mt-4 flex items-center gap-1.5" role="tablist">
        <button
          v-for="(dot, index) in dots"
          :key="dot.key"
          type="button"
          role="tab"
          :aria-selected="dot.active"
          :aria-label="dot.label"
          class="group py-1.5 focus-visible:outline-none"
          @click="emit('selectDot', index)"
        >
          <span
            class="block h-[5px] rounded-full transition-all duration-200"
            :class="dot.active
              ? 'w-5 bg-foreground/75'
              : 'w-[5px] bg-foreground/20 group-hover:bg-foreground/45'"
          />
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, watch } from 'vue'
import { buildSpotlightMonogram, type SpotlightAccentTheme } from '../utils/spotlightShowcase'

export interface SpotlightStageDot {
  key: string | number
  label: string
  active: boolean
}

const props = defineProps<{
  stageKey: string | number
  title: string
  categoryLabel?: string
  skuSubtitle?: string
  captionSubtitle?: string
  priceLabel: string
  badgeLabel?: string
  currentImage?: string
  accent: SpotlightAccentTheme
  dots?: SpotlightStageDot[]
}>()

const emit = defineEmits<{
  selectDot: [index: number]
  prev: []
  next: []
}>()

const failedImages = reactive(new Set<string>())

watch(
  () => props.stageKey,
  () => {
    failedImages.clear()
  },
)

const markFailed = (src: string) => {
  if (src) failedImages.add(src)
}

const shownImage = computed(() => {
  const src = String(props.currentImage || '').trim()
  if (!src || failedImages.has(src)) return ''
  return src
})

const monogram = computed(() => buildSpotlightMonogram(props.title))

let touchStartX = 0
const onTouchStart = (event: TouchEvent) => {
  touchStartX = event.touches[0]?.clientX ?? 0
}
const onTouchEnd = (event: TouchEvent) => {
  const endX = event.changedTouches[0]?.clientX ?? 0
  const delta = touchStartX - endX
  if (Math.abs(delta) < 48) return
  if (delta > 0) emit('next')
  else emit('prev')
}
</script>
