<template>
  <div
    class="group/stage relative flex flex-col items-center justify-center py-6 lg:py-10"
    @touchstart.passive="onTouchStart"
    @touchend.passive="onTouchEnd"
  >
    <!-- Soft Ambient Radial Halo (tinted to active SKU metallic palette) -->
    <div class="sp-stage-halo" :style="{ background: accent.halo }" aria-hidden="true" />

    <!-- Card Deck Area with Subtle Prev/Next Controls -->
    <div class="relative z-10 flex items-center justify-center">
      <button
        v-if="hasMultipleSlides"
        type="button"
        class="mr-3 hidden h-9 w-9 shrink-0 place-items-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-[var(--sp-shadow-pill)] backdrop-blur-md transition-all hover:border-hairline-strong hover:text-foreground focus-visible:opacity-100 sm:grid sm:opacity-0 sm:group-hover/stage:opacity-100"
        :aria-label="t('spotlight.stage.prevSpec')"
        @click="emit('prev')"
      >
        <ChevronLeft class="h-4 w-4" />
      </button>

      <!-- Bank-Card Ratio (1.586:1) Brushed Metallic SKU Card -->
      <Transition name="sp-stage-fade" mode="out-in">
        <div
          :key="`bank-${stageKey}`"
          class="sp-pass-card relative flex aspect-[1.586/1] w-[min(352px,88vw)] flex-col justify-between overflow-hidden p-6 sm:w-[404px] sm:p-7"
          :style="{
            background: accent.cardGradient,
            color: accent.cardInk,
          }"
        >
          <!-- Metallic Radial Sheen -->
          <div
            class="pointer-events-none absolute inset-0 rounded-[22px]"
            :style="{ background: accent.cardSheen }"
            aria-hidden="true"
          />

          <!-- Fine Brushed Grain & Edge Depth -->
          <div class="sp-pass-grain pointer-events-none absolute inset-0 rounded-[22px]" aria-hidden="true" />

          <!-- Crisp Specular Rim -->
          <div
            class="pointer-events-none absolute inset-0 rounded-[22px]"
            :style="{ boxShadow: cardRimShadow }"
            aria-hidden="true"
          />

          <!-- Right-Half Bleeding Embossed Brand Watermark -->
          <img
            v-if="showImageWatermark"
            :src="shownLogo"
            alt=""
            aria-hidden="true"
            class="pointer-events-none absolute -right-12 -top-8 h-[252px] w-[252px] select-none object-contain sm:-right-11 sm:-top-10 sm:h-[292px] sm:w-[292px]"
            :class="watermarkClass"
          />
          <template v-else>
            <div
              class="pointer-events-none absolute -bottom-10 -right-5 select-none text-[176px] font-bold leading-none tracking-[-0.06em] opacity-[0.09]"
              aria-hidden="true"
            >
              {{ monogram }}
            </div>
            <div
              class="pointer-events-none absolute -right-14 -top-14 h-48 w-48 rounded-full border border-current opacity-[0.09]"
              aria-hidden="true"
            />
            <div
              class="pointer-events-none absolute -right-6 -top-6 h-32 w-32 rounded-full border border-current opacity-[0.07]"
              aria-hidden="true"
            />
          </template>

          <!-- Top Row: Brand Logo (Left) + Optional Region/Status Chip (Right) -->
          <div class="relative z-10 flex items-start justify-between gap-3">
            <div
              v-if="shownLogo"
              class="flex items-center justify-center"
              :class="logoTone === 'opaque'
                ? [
                    'h-11 w-11 overflow-hidden rounded-[12px] shadow-sm ring-1',
                    accent.isLightCard ? 'ring-black/10' : 'ring-white/20',
                  ]
                : 'h-11 w-11 sm:h-12 sm:w-12'"
            >
              <img
                ref="logoImgRef"
                :src="shownLogo"
                :alt="brandLabel"
                :class="logoTone === 'opaque' ? 'h-full w-full object-cover' : ['h-full w-full object-contain', logoClass]"
                @load="handleLogoLoad"
                @error="markLogoFailed(shownLogo)"
              />
            </div>

            <div
              v-else
              class="grid h-11 w-11 place-items-center rounded-[12px] text-sm font-bold tracking-tight"
              :style="{ background: accent.cardBadgeBg }"
            >
              {{ monogram }}
            </div>

            <span
              v-if="regionLabel"
              class="rounded-full px-2.5 py-1 text-[11px] font-medium backdrop-blur-xs"
              :style="{ background: accent.cardBadgeBg, color: accent.cardMuted }"
            >
              {{ regionLabel }}
            </span>
          </div>

          <!-- Bottom Row: Brand + Big Bold Spec + Period (Left) | Live Price (Right) -->
          <div class="relative z-10 flex items-end justify-between gap-4">
            <div class="min-w-0">
              <div
                v-if="showBrandAboveSpec"
                class="truncate text-[14px] font-medium tracking-[-0.01em] opacity-90 sm:text-[15px]"
              >
                {{ brandLabel }}
              </div>
              <div
                class="mt-0.5 line-clamp-1 font-bold leading-[1.06] tracking-[-0.035em]"
                :class="specTitleSizeClass"
              >
                {{ specTitle }}
              </div>
              <div
                v-if="sublabel"
                class="mt-2 truncate text-[12.5px] font-medium sm:text-[13px]"
                :style="{ color: accent.cardMuted }"
              >
                {{ sublabel }}
              </div>
            </div>

            <div
              v-if="priceLabel"
              class="shrink-0 whitespace-nowrap font-mono text-[19px] font-bold leading-none tracking-[-0.025em] tabular-nums sm:text-[22px]"
              :style="{ color: accent.cardPriceInk || accent.cardInk }"
            >
              {{ priceLabel }}
            </div>
          </div>
        </div>
      </Transition>

      <button
        v-if="hasMultipleSlides"
        type="button"
        class="ml-3 hidden h-9 w-9 shrink-0 place-items-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-[var(--sp-shadow-pill)] backdrop-blur-md transition-all hover:border-hairline-strong hover:text-foreground focus-visible:opacity-100 sm:grid sm:opacity-0 sm:group-hover/stage:opacity-100"
        :aria-label="t('spotlight.stage.nextSpec')"
        @click="emit('next')"
      >
        <ChevronRight class="h-4 w-4" />
      </button>
    </div>

    <!-- Below Card: Product Name Caption & SKU Pagination Bar / Dots -->
    <div class="relative z-10 mt-7 flex flex-col items-center text-center">
      <div class="max-w-[340px] truncate text-[18px] font-semibold tracking-[-0.025em] text-foreground sm:text-[20px]">
        {{ productTitle }}
      </div>

      <div
        v-if="dots && dots.length > 1"
        class="mt-3.5 flex flex-wrap items-center justify-center gap-1.5"
        role="tablist"
        :aria-label="t('spotlight.card.selectPlan')"
      >
        <button
          v-for="(dot, index) in dots"
          :key="dot.key"
          type="button"
          role="tab"
          :aria-selected="dot.active"
          :aria-label="dot.label"
          :title="dot.label"
          class="group py-1.5 focus-visible:outline-none"
          @click="emit('selectDot', index)"
        >
          <span
            class="block h-[6px] rounded-full transition-all duration-200"
            :class="[
              dot.active
                ? 'w-6 bg-foreground/65'
                : 'w-[6px] bg-foreground/20 group-hover:bg-foreground/45',
              dot.available === false && !dot.active ? 'opacity-45' : '',
            ]"
          />
        </button>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronLeft, ChevronRight } from 'lucide-vue-next'
import { detectImageIconTone, getCachedIconTone, type IconTone } from '../../../utils/adaptiveIcon'
import { buildSpotlightMonogram, type SpotlightAccentTheme } from '../utils/spotlightShowcase'

export interface SpotlightStageDot {
  key: string | number
  label: string
  active: boolean
  available?: boolean
}

const props = defineProps<{
  stageKey: string | number
  productTitle: string
  brandName?: string
  specTitle: string
  sublabel?: string
  regionLabel?: string
  priceLabel: string
  logoSrc?: string
  accent: SpotlightAccentTheme
  dots?: SpotlightStageDot[]
}>()

const emit = defineEmits<{
  selectDot: [index: number]
  prev: []
  next: []
}>()

const { t } = useI18n()
const failedLogos = reactive(new Set<string>())
const detectedTone = ref<IconTone>('opaque')
const logoImgRef = ref<HTMLImageElement | null>(null)

watch(
  () => props.logoSrc,
  (src) => {
    const cached = getCachedIconTone(src)
    if (cached) {
      detectedTone.value = cached
    } else if (logoImgRef.value?.complete && logoImgRef.value.naturalWidth > 0) {
      detectedTone.value = detectImageIconTone(logoImgRef.value)
    } else {
      detectedTone.value = 'opaque'
    }
  },
  { immediate: true },
)

const markLogoFailed = (src: string) => {
  if (src) failedLogos.add(src)
}

const shownLogo = computed(() => {
  const src = String(props.logoSrc || '').trim()
  if (!src || failedLogos.has(src)) return ''
  return src
})

const handleLogoLoad = (event: Event) => {
  const img = event.target as HTMLImageElement | null
  if (!img) return
  detectedTone.value = detectImageIconTone(img)
}

const logoTone = computed<IconTone>(() => detectedTone.value)

const logoClass = computed(() => {
  if (logoTone.value === 'mono-dark' || logoTone.value === 'mono-light') {
    return props.accent.isLightCard ? 'sp-bank-logo-dark' : 'sp-bank-logo-white'
  }
  return 'sp-bank-logo-color'
})

const showImageWatermark = computed(() => {
  if (!shownLogo.value) return false
  return logoTone.value === 'mono-dark' || logoTone.value === 'mono-light' || logoTone.value === 'transparent-color'
})

const watermarkClass = computed(() => {
  if (logoTone.value === 'mono-dark' || logoTone.value === 'mono-light') {
    return props.accent.isLightCard ? 'sp-bank-watermark-dark' : 'sp-bank-watermark-white'
  }
  return props.accent.isLightCard
    ? 'sp-bank-watermark-color-on-light'
    : 'sp-bank-watermark-color-on-dark'
})

const brandLabel = computed(() => String(props.brandName || props.productTitle || '').trim())
const showBrandAboveSpec = computed(() => {
  const brand = brandLabel.value.toLowerCase()
  const spec = String(props.specTitle || '').trim().toLowerCase()
  return Boolean(brand) && brand !== spec
})

const specTitleSizeClass = computed(() => {
  const len = Array.from(String(props.specTitle || '').trim()).length
  if (len > 14) return 'text-[22px] sm:text-[25px]'
  if (len > 10) return 'text-[25px] sm:text-[29px]'
  return 'text-[28px] sm:text-[34px]'
})

const cardRimShadow = computed(() => {
  const edge = props.accent.isLightCard ? 'rgba(255, 255, 255, 0.7)' : 'rgba(255, 255, 255, 0.1)'
  return `inset 0 1px 0 ${props.accent.cardRim}, inset 0 0 0 1px ${edge}`
})

const monogram = computed(() => buildSpotlightMonogram(props.productTitle))
const hasMultipleSlides = computed(() => (props.dots?.length ?? 0) > 1)

let touchStartX = 0
const onTouchStart = (event: TouchEvent) => {
  touchStartX = event.touches[0]?.clientX ?? 0
}
const onTouchEnd = (event: TouchEvent) => {
  const endX = event.changedTouches[0]?.clientX ?? 0
  const delta = touchStartX - endX
  if (Math.abs(delta) < 44) return
  if (delta > 0) emit('next')
  else emit('prev')
}
</script>
