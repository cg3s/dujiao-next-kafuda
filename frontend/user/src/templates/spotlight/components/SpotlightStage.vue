<template>
  <div
    class="sp-stage-visual group/stage relative flex flex-col items-center justify-center py-2 sm:py-5 lg:py-10"
    :style="{ '--stage-tint': accent.accent, '--stage-night': accent.accentDark }"
    @touchstart.passive="onTouchStart"
    @touchend.passive="onTouchEnd"
  >
    <!-- Soft Ambient Radial Halo (tinted to active SKU metallic palette) -->
    <div class="sp-stage-halo" :style="{ background: accent.halo }" aria-hidden="true" />

    <svg
      class="sp-stage-orbits pointer-events-none absolute hidden"
      viewBox="0 0 640 620"
      fill="none"
      aria-hidden="true"
    >
      <g transform="rotate(-28 320 286)" stroke="currentColor">
        <ellipse cx="320" cy="286" rx="363" ry="206" stroke-opacity=".24" />
        <ellipse cx="320" cy="286" rx="384" ry="232" stroke-opacity=".18" stroke-dasharray="2 6" />
        <ellipse cx="320" cy="286" rx="340" ry="184" stroke-opacity=".22" />
        <g fill="currentColor" stroke="none">
          <circle cx="70" cy="137" r="4" />
          <circle cx="591" cy="149" r="3.5" />
          <circle cx="486" cy="450" r="4" />
        </g>
      </g>
      <path fill="currentColor" d="M114 133q1 10 10 11-9 1-10 11-1-10-10-11 9-1 10-11Zm413 343q1 8 8 9-7 1-8 9-1-8-8-9 7-1 8-9Z" />
    </svg>

    <!-- Centered Card Deck + Pagination -->
    <div class="relative z-10 my-auto flex w-full flex-col items-center">
      <!-- Card Deck Area with Subtle Prev/Next Controls -->
      <div class="relative z-10 flex items-center justify-center">
        <button
          v-if="hasMultipleSlides"
          type="button"
          class="mr-2 hidden h-8 w-8 shrink-0 place-items-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-[var(--sp-shadow-pill)] backdrop-blur-md transition-all hover:border-hairline-strong hover:text-foreground focus-visible:opacity-100 sm:grid sm:opacity-0 sm:group-hover/stage:opacity-100"
          :aria-label="t('spotlight.stage.prevSpec')"
          @click="emit('prev')"
        >
          <ChevronLeft class="h-4 w-4" />
        </button>

      <!-- Bank-Card Ratio (1.586:1) Brushed Metallic SKU Card -->
      <Transition name="sp-stage-fade">
        <div
          :key="`bank-${stageKey}`"
          class="sp-pass-card relative flex aspect-[1.586/1] w-[min(336px,88vw)] flex-col justify-between overflow-hidden p-5 sm:w-[404px] sm:p-7"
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
            class="pointer-events-none absolute -right-12 -top-8 h-[240px] w-[240px] select-none object-contain sm:-right-11 sm:-top-10 sm:h-[292px] sm:w-[292px]"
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

          <!-- Top Row: Contrast-Protected Brand Logo (Left) + Optional Region Chip (Right) -->
          <div class="relative z-10 flex items-start justify-between gap-3">
            <div
              v-if="shownLogo"
              class="flex items-center justify-center"
              :class="logoContainerClass"
            >
              <img
                ref="logoImgRef"
                :src="shownLogo"
                :alt="brandLabel"
                :class="logoImageClass"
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

          <!-- Bottom Row: Deduplicated Brand + Big Bold Spec + Period (Left) | Live Price (Right) -->
          <div class="relative z-10 flex items-end justify-between gap-4">
            <div class="min-w-0">
              <div
                v-if="showBrandAboveSpec"
                class="truncate text-[13.5px] font-medium tracking-[-0.01em] opacity-90 sm:text-[15px]"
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
                v-if="displaySublabel"
                class="mt-1.5 truncate text-[12px] font-medium sm:mt-2 sm:text-[13px]"
                :style="{ color: accent.cardMuted }"
              >
                {{ displaySublabel }}
              </div>
            </div>

            <div
              v-if="priceLabel"
              class="shrink-0 whitespace-nowrap font-mono text-[18px] font-bold leading-none tracking-[-0.025em] tabular-nums sm:text-[22px]"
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
        class="ml-2 hidden h-8 w-8 shrink-0 place-items-center rounded-full border border-border bg-card/85 text-muted-foreground shadow-[var(--sp-shadow-pill)] backdrop-blur-md transition-all hover:border-hairline-strong hover:text-foreground focus-visible:opacity-100 sm:grid sm:opacity-0 sm:group-hover/stage:opacity-100"
        :aria-label="t('spotlight.stage.nextSpec')"
        @click="emit('next')"
      >
        <ChevronRight class="h-4 w-4" />
      </button>
    </div>

    <!-- Below Card: Compact Grouped Spec Pagination (No 4x Repeated Title, No 10-Dot Wall) -->
    <div
      v-if="hasMultipleSlides && pagination"
      class="relative z-10 mt-3.5 flex flex-col items-center gap-1 sm:mt-8 sm:gap-2"
    >
      <div class="inline-flex items-center gap-2 rounded-full border border-border bg-card/90 px-3 py-1 text-xs text-muted-foreground shadow-[var(--sp-shadow-pill)]">
        <button
          type="button"
          class="grid h-5 w-5 place-items-center rounded-full transition-colors hover:bg-secondary hover:text-foreground"
          :aria-label="t('spotlight.stage.prevSpec')"
          @click="emit('prev')"
        >
          <ChevronLeft class="h-3.5 w-3.5" />
        </button>
        <span class="max-w-[160px] truncate font-medium text-foreground">
          {{ totalSlides > 5 ? pagination.groupLabel || specTitle : specTitle }}
        </span>
        <span v-if="totalSlides > 5" class="font-mono text-[11px] tabular-nums opacity-70">
          {{ pagination.positionInGroup }} / {{ pagination.groupSize }}
        </span>
        <button
          type="button"
          class="grid h-5 w-5 place-items-center rounded-full transition-colors hover:bg-secondary hover:text-foreground"
          :aria-label="t('spotlight.stage.nextSpec')"
          @click="emit('next')"
        >
          <ChevronRight class="h-3.5 w-3.5" />
        </button>
      </div>

      <div
        v-if="pagination.dots.length > 1"
        class="flex flex-wrap items-center justify-center gap-1.5"
        role="tablist"
        :aria-label="t('spotlight.card.selectPlan')"
      >
        <button
          v-for="dot in pagination.dots"
          :key="dot.key"
          type="button"
          role="tab"
          :aria-selected="dot.active"
          :aria-label="dot.label"
          :title="dot.label"
          class="group py-1 focus-visible:outline-none"
          @click="emit('selectDot', dot.slideIndex)"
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

    <!-- Stage Bottom: Dynamic Product Trust Tags (Scheme A Feature Bar + Pills) & 3-Step Arrow Flow -->
    <div
      v-if="(tags && tags.length) || showFulfillmentSteps"
      class="relative z-10 mt-3.5 flex w-full max-w-[430px] flex-col items-center gap-3 px-3 sm:mt-5 sm:px-4"
      @keydown.esc="expandedTag = ''"
    >
      <!-- Feature-style tags: Scheme A clean horizontal bar with subtle vertical dividers -->
      <div
        v-if="featureTags.length"
        class="grid w-full items-center divide-x divide-border/75 text-center"
        :class="featureGridClass"
      >
        <component
          :is="tag.description ? 'button' : 'span'"
          v-for="tag in featureTags"
          :key="tag.name"
          :type="tag.description ? 'button' : undefined"
          class="inline-flex min-h-[28px] items-center justify-center gap-1.5 px-1.5 py-0.5 text-xs font-semibold leading-tight text-foreground transition-opacity"
          :class="tag.description ? 'cursor-pointer hover:opacity-80' : ''"
          :style="tag.textColor ? { color: tag.textColor } : undefined"
          :aria-expanded="tag.description ? expandedTag === tag.name : undefined"
          @click="tag.description && (expandedTag = expandedTag === tag.name ? '' : tag.name)"
        >
          <span
            v-if="resolveTagIcon(tag) && tag.style === 'feature_solid'"
            class="grid size-6 shrink-0 place-items-center rounded-full text-white shadow-xs"
            :style="{ backgroundColor: resolveTagAccent(tag) }"
            aria-hidden="true"
          >
            <component :is="resolveTagIcon(tag)" class="size-3.5" :stroke-width="2.2" />
          </span>
          <span
            v-else-if="resolveTagIcon(tag) && tag.style === 'feature_ring'"
            class="grid size-6 shrink-0 place-items-center rounded-full border"
            :style="{
              color: resolveTagAccent(tag),
              borderColor: `${resolveTagAccent(tag)}55`,
              backgroundColor: `${resolveTagAccent(tag)}1a`,
            }"
            aria-hidden="true"
          >
            <component :is="resolveTagIcon(tag)" class="size-3.5" :stroke-width="2.1" />
          </span>
          <component
            :is="resolveTagIcon(tag)"
            v-else-if="resolveTagIcon(tag)"
            class="size-4 shrink-0"
            :style="{ color: resolveTagAccent(tag) }"
            :stroke-width="2.2"
            aria-hidden="true"
          />
          <span class="truncate">{{ tag.label }}</span>
          <ChevronDown
            v-if="tag.description"
            class="size-3 shrink-0 opacity-70 transition-transform duration-150"
            :class="expandedTag === tag.name ? 'rotate-180' : ''"
            aria-hidden="true"
            :stroke-width="2.6"
          />
        </component>
      </div>

      <!-- Pill-style tags (benefit / restriction / neutral / pill_soft / pill_solid) -->
      <div v-if="pillTags.length" class="flex flex-wrap items-center justify-center gap-1.5">
        <component
          :is="tag.description ? 'button' : 'span'"
          v-for="tag in pillTags"
          :key="tag.name"
          :type="tag.description ? 'button' : undefined"
          class="inline-flex min-h-[26px] items-center gap-1 rounded-full border px-2.5 py-1 text-[11.5px] font-semibold leading-tight backdrop-blur-xs transition-all"
          :class="stagePillTagClass(tag)"
          :style="stagePillTagStyle(tag)"
          :aria-expanded="tag.description ? expandedTag === tag.name : undefined"
          @click="tag.description && (expandedTag = expandedTag === tag.name ? '' : tag.name)"
        >
          <component
            :is="resolveTagIcon(tag)"
            v-if="resolveTagIcon(tag)"
            class="size-3 shrink-0"
            :style="tag.iconColor && tag.style !== 'pill_solid' ? { color: tag.iconColor } : undefined"
            :stroke-width="2.4"
            aria-hidden="true"
          />
          <span>{{ tag.label }}</span>
          <ChevronDown
            v-if="tag.description"
            class="size-3 shrink-0 transition-transform duration-150"
            :class="expandedTag === tag.name ? 'rotate-180' : ''"
            aria-hidden="true"
            :stroke-width="2.8"
          />
        </component>
      </div>

      <div
        v-if="activeStageTag"
        class="flex max-w-sm items-start gap-1.5 rounded-xl border px-3 py-2 text-left text-xs leading-5 shadow-xs"
        :class="stageTagNoteClass(activeStageTag.style)"
      >
        <Info class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
        <span>{{ activeStageTag.description }}</span>
      </div>

      <!-- 3-Step Direct/Hosted Recharge Progress Flow with Arrow Connectors -->
      <div
        v-if="showFulfillmentSteps"
        class="w-full max-w-[380px] pt-1"
      >
        <div class="flex items-start justify-between">
          <div class="flex w-[74px] shrink-0 flex-col items-center gap-1.5 text-center sm:w-[82px]">
            <span class="grid size-6 place-items-center rounded-full bg-muted-foreground/55 font-mono text-xs font-bold text-white dark:bg-muted-foreground/45">1</span>
            <span class="text-xs font-medium leading-tight text-muted-foreground">{{ t('spotlight.stage.stepPay') }}</span>
          </div>

          <div class="mt-2.5 flex flex-1 items-center px-1 text-muted-foreground/50" aria-hidden="true">
            <span class="h-[1.5px] flex-1 bg-current" />
            <svg class="-ml-1 size-3 shrink-0" viewBox="0 0 12 12" fill="none">
              <path d="M3 2.5L8.5 6L3 9.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </div>

          <div class="flex w-[106px] shrink-0 flex-col items-center gap-1.5 text-center sm:w-[118px]">
            <span class="grid size-6 place-items-center rounded-full bg-muted-foreground/55 font-mono text-xs font-bold text-white dark:bg-muted-foreground/45">2</span>
            <span class="text-xs font-medium leading-tight text-muted-foreground">{{ t('spotlight.stage.stepAccount') }}</span>
          </div>

          <div class="mt-2.5 flex flex-1 items-center px-1 text-muted-foreground/50" aria-hidden="true">
            <span class="h-[1.5px] flex-1 bg-current" />
            <svg class="-ml-1 size-3 shrink-0" viewBox="0 0 12 12" fill="none">
              <path d="M3 2.5L8.5 6L3 9.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
          </div>

          <div class="flex w-[74px] shrink-0 flex-col items-center gap-1.5 text-center sm:w-[82px]">
            <span class="grid size-6 place-items-center rounded-full bg-muted-foreground/55 font-mono text-xs font-bold text-white dark:bg-muted-foreground/45">3</span>
            <span class="text-xs font-medium leading-tight text-muted-foreground">{{ t('spotlight.stage.stepActivate') }}</span>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  CheckCircle2,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Crown,
  Flame,
  Headphones,
  Info,
  Lock,
  ShieldCheck,
  Sparkles,
  Tag,
  Timer,
  Zap,
} from 'lucide-vue-next'
import { isSpotlightFeatureTagStyle, type SpotlightProductTag } from '../utils/spotlightProductTags'
import {
  detectImageIconProfile,
  getCachedIconProfile,
  needsLightBackdropOnCard,
  type IconColorProfile,
  type IconTone,
} from '../../../utils/adaptiveIcon'
import {
  buildSpotlightMonogram,
  type SpotlightAccentTheme,
  type SpotlightStagePagination,
} from '../utils/spotlightShowcase'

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
  totalSlides: number
  pagination?: SpotlightStagePagination | null
  tags?: SpotlightProductTag[]
  showFulfillmentSteps?: boolean
}>()

const emit = defineEmits<{
  selectDot: [index: number]
  prev: []
  next: []
}>()

const { t } = useI18n()
const expandedTag = ref('')
const activeStageTag = computed(() =>
  (props.tags || []).find((tag) => tag.name === expandedTag.value && tag.description),
)

const featureTags = computed(() => (props.tags || []).filter((tag) => isSpotlightFeatureTagStyle(tag.style)))
const pillTags = computed(() => (props.tags || []).filter((tag) => !isSpotlightFeatureTagStyle(tag.style)))

const featureGridClass = computed(() => {
  const count = featureTags.value.length
  if (count <= 1) return 'grid-cols-1'
  if (count === 2) return 'grid-cols-2'
  return 'grid-cols-3'
})

watch(() => props.stageKey, () => {
  expandedTag.value = ''
})

const stageTagIconMap = {
  zap: Zap,
  timer: Timer,
  shield_check: ShieldCheck,
  tag: Tag,
  check_circle: CheckCircle2,
  sparkles: Sparkles,
  flame: Flame,
  crown: Crown,
  headphones: Headphones,
  lock: Lock,
} as const

function resolveTagIcon(tag: SpotlightProductTag) {
  if (tag.icon === 'none') return null
  if (tag.icon && tag.icon in stageTagIconMap) {
    return stageTagIconMap[tag.icon as keyof typeof stageTagIconMap]
  }
  if (tag.style === 'restriction') return Tag
  if (tag.style === 'benefit' || isSpotlightFeatureTagStyle(tag.style)) return Zap
  return null
}

function resolveTagAccent(tag: SpotlightProductTag): string {
  if (tag.iconColor) return tag.iconColor
  if (tag.style === 'restriction') return '#dc2626'
  if (tag.style === 'neutral') return '#64748b'
  return '#10b981'
}

function stagePillTagClass(tag: SpotlightProductTag) {
  if (tag.style === 'pill_solid') {
    return 'border-transparent shadow-xs hover:brightness-105'
  }
  if (tag.style === 'pill_soft') {
    return 'hover:brightness-95'
  }
  if (tag.style === 'benefit') {
    return 'border-emerald-500/25 bg-card/85 text-emerald-700 hover:border-emerald-500/50 dark:bg-emerald-950/60 dark:text-emerald-300'
  }
  if (tag.style === 'restriction') {
    return 'border-rose-500/25 bg-card/85 text-rose-700 hover:border-rose-500/50 dark:bg-rose-950/60 dark:text-rose-300'
  }
  return 'border-border/85 bg-card/85 text-muted-foreground hover:border-hairline-strong dark:bg-card/80'
}

function stagePillTagStyle(tag: SpotlightProductTag): Record<string, string> | undefined {
  const accent = resolveTagAccent(tag)
  if (tag.style === 'pill_solid') {
    return {
      backgroundColor: accent,
      color: tag.textColor || '#ffffff',
    }
  }
  if (tag.style === 'pill_soft') {
    return {
      backgroundColor: `${accent}16`,
      borderColor: `${accent}44`,
      color: tag.textColor || accent,
    }
  }
  const style: Record<string, string> = {}
  if (tag.textColor) style.color = tag.textColor
  if (tag.iconColor) style.borderColor = `${tag.iconColor}44`
  return Object.keys(style).length ? style : undefined
}

function stageTagNoteClass(style: SpotlightProductTag['style']) {
  if (style === 'restriction') {
    return 'border-amber-300/70 bg-amber-50/95 text-amber-900 dark:border-amber-700/60 dark:bg-amber-950/90 dark:text-amber-200'
  }
  return 'border-border bg-card/95 text-foreground'
}
const failedLogos = reactive(new Set<string>())
const detectedProfile = ref<IconColorProfile | null>(null)
const logoImgRef = ref<HTMLImageElement | null>(null)

watch(
  () => props.logoSrc,
  (src) => {
    detectedProfile.value = getCachedIconProfile(src) ?? null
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
  if (!img || img !== logoImgRef.value) return
  detectedProfile.value = detectImageIconProfile(img)
}

const logoTone = computed<IconTone>(() => detectedProfile.value?.tone ?? 'opaque')

const needsFrostedBackdrop = computed(() =>
  needsLightBackdropOnCard(
    detectedProfile.value,
    props.accent.cardSurfaceHex,
    Boolean(props.accent.isLightCard),
  ),
)

const logoContainerClass = computed(() => {
  if (logoTone.value === 'opaque') {
    return [
      'h-11 w-11 overflow-hidden rounded-[12px] shadow-sm ring-1',
      props.accent.isLightCard ? 'ring-black/10' : 'ring-white/20',
    ]
  }
  if (needsFrostedBackdrop.value) {
    return 'h-11 w-11 rounded-[13px] bg-white/92 p-2 shadow-sm ring-1 ring-black/5'
  }
  return 'h-10 w-10 sm:h-11 sm:w-11'
})

const logoImageClass = computed(() => {
  if (logoTone.value === 'opaque') return 'h-full w-full object-cover'
  if (logoTone.value === 'mono-dark' || logoTone.value === 'mono-light') {
    return [
      'h-full w-full object-contain',
      props.accent.isLightCard ? 'sp-bank-logo-dark' : 'sp-bank-logo-white',
    ]
  }
  if (needsFrostedBackdrop.value) {
    return 'h-full w-full object-contain'
  }
  return 'h-full w-full object-contain sp-bank-logo-color'
})

const showImageWatermark = computed(() => {
  if (!shownLogo.value) return false
  return (
    logoTone.value === 'mono-dark' ||
    logoTone.value === 'mono-light' ||
    logoTone.value === 'transparent-color'
  )
})

const watermarkClass = computed(() => {
  if (logoTone.value === 'mono-dark' || logoTone.value === 'mono-light') {
    return props.accent.isLightCard ? 'sp-bank-watermark-dark' : 'sp-bank-watermark-white'
  }
  if (needsFrostedBackdrop.value) {
    return 'sp-bank-watermark-white'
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

// Deduplicate sublabel when it matches brandLabel or specTitle (e.g. "增值服务" above & below Codex接码)
const displaySublabel = computed(() => {
  const raw = String(props.sublabel || '').trim()
  if (!raw) return ''
  const norm = raw.toLowerCase()
  if (showBrandAboveSpec.value && norm === brandLabel.value.toLowerCase()) return ''
  if (norm === String(props.specTitle || '').trim().toLowerCase()) return ''
  return raw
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
const hasMultipleSlides = computed(() => props.totalSlides > 1)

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
