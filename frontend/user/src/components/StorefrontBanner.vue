<template>
  <section
    v-if="items.length > 0 && activeBanner && !isFullyDismissedBottomFloating"
    ref="sectionRef"
    class="w-full"
    @mouseenter="pauseAutoPlay"
    @mouseleave="resumeAutoPlay"
  >
    <!-- ================================================================== -->
    <!-- IN-FLOW RENDERING (Hidden when position='home_bottom' & sticky ON) -->
    <!-- ================================================================== -->
    <template v-if="stickyMode !== 'bottom-floating'">
      <!-- STYLE 1: PILL (Minimal Image Pill Bar ~56px; pure poster renders full-bleed strip) -->
      <div
        v-if="activeStyle === 'pill'"
        class="group relative overflow-hidden rounded-2xl border border-border/90 shadow-sm backdrop-blur-md transition-shadow duration-200"
        :class="[
          activeCopy.hasCopy
            ? 'sf-pill-copy flex items-center justify-between gap-3 bg-card/95 px-3 py-2 sm:px-4 sm:py-2.5'
            : 'h-14 sm:h-16 bg-neutral-900',
          activeLink.kind !== 'none' ? 'cursor-pointer hover:shadow-md' : '',
        ]"
        :role="activeLink.kind !== 'none' ? 'link' : undefined"
        :tabindex="activeLink.kind !== 'none' ? 0 : undefined"
        :aria-label="activeCopy.title || undefined"
        @click="handleCardClick"
        @keydown.enter="handleCardClick"
        @touchstart.passive="onTouchStart"
        @touchend.passive="onTouchEnd"
      >
        <template v-if="activeCopy.hasCopy">
          <div class="flex min-w-0 items-center gap-3">
            <img
              v-if="activeImageUrl"
              :src="activeImageUrl"
              :alt="activeCopy.title || ''"
              class="sf-pill-image h-9 w-14 shrink-0 rounded-xl border border-border/60 object-cover"
            />
            <div class="min-w-0">
              <div v-if="activeCopy.title" class="sf-pill-title truncate text-xs font-bold text-foreground sm:text-sm">
                {{ activeCopy.title }}
              </div>
              <div
                v-if="activeCopy.subtitle"
                class="sf-pill-subtitle hidden truncate text-xs text-muted-foreground sm:block"
              >
                {{ activeCopy.subtitle }}
              </div>
            </div>
          </div>

          <div class="flex shrink-0 items-center gap-2">
            <div v-if="items.length > 1" class="hidden items-center gap-1 sm:flex">
              <button
                v-for="(_, idx) in items"
                :key="`pill-dot-${idx}`"
                type="button"
                class="h-1.5 rounded-full transition-all"
                :class="idx === activeIndex ? 'w-5 bg-primary' : 'w-1.5 bg-muted-foreground/35 hover:bg-muted-foreground/60'"
                :aria-label="t('common.switchBanner', { n: idx + 1 })"
                @click.stop="selectIndex(idx)"
              />
            </div>

            <span
              v-if="activeLink.kind !== 'none'"
              class="sf-pill-action inline-flex h-8 shrink-0 items-center gap-1 rounded-full bg-primary px-3.5 text-xs font-bold text-primary-foreground shadow-xs transition-transform group-hover:translate-x-0.5"
            >
              <span>{{ ctaLabel }}</span>
              <ExternalLink v-if="activeLink.kind === 'external'" class="h-3.5 w-3.5" />
              <ArrowRight v-else class="h-3.5 w-3.5" />
            </span>
          </div>
        </template>

        <template v-else>
          <img
            v-if="activeImageUrl"
            :src="activeImageUrl"
            alt=""
            class="h-full w-full object-cover"
          />
          <div v-if="items.length > 1" class="absolute bottom-2 right-3 flex items-center gap-1.5">
            <button
              v-for="(_, idx) in items"
              :key="`pill-poster-dot-${idx}`"
              type="button"
              class="h-1.5 rounded-full transition-all"
              :class="idx === activeIndex ? 'w-5 bg-white' : 'w-1.5 bg-white/55 hover:bg-white/85'"
              :aria-label="t('common.switchBanner', { n: idx + 1 })"
              @click.stop="selectIndex(idx)"
            />
          </div>
        </template>
      </div>

      <!-- STYLE 2: GLASS SPLIT CARD (Text left, framed artwork right; light/dark theme adaptive) -->
      <div
        v-else-if="activeStyle === 'glass'"
        class="group relative overflow-hidden rounded-[22px] border border-border bg-card/90 p-4 shadow-sm backdrop-blur-md transition-shadow duration-200 sm:p-6"
        :class="activeLink.kind !== 'none' ? 'cursor-pointer hover:shadow-md' : ''"
        :role="activeLink.kind !== 'none' ? 'link' : undefined"
        :tabindex="activeLink.kind !== 'none' ? 0 : undefined"
        :aria-label="activeCopy.title || undefined"
        @click="handleCardClick"
        @keydown.enter="handleCardClick"
        @touchstart.passive="onTouchStart"
        @touchend.passive="onTouchEnd"
      >
        <div class="grid grid-cols-1 items-center gap-4 md:grid-cols-12 md:gap-6">
          <div class="min-w-0 space-y-2.5 md:col-span-7">
            <h2
              v-if="activeCopy.title"
              class="line-clamp-2 text-lg font-extrabold leading-snug tracking-tight text-foreground sm:text-xl"
            >
              {{ activeCopy.title }}
            </h2>
            <p
              v-if="activeCopy.subtitle"
              class="line-clamp-2 text-xs leading-relaxed text-muted-foreground sm:text-sm"
            >
              {{ activeCopy.subtitle }}
            </p>
            <div class="flex flex-wrap items-center gap-3 pt-1">
              <span
                v-if="activeLink.kind !== 'none'"
                class="inline-flex h-9 items-center gap-1.5 rounded-full bg-primary px-4 text-xs font-bold text-primary-foreground shadow-xs transition-transform group-hover:translate-x-0.5"
              >
                <span>{{ ctaLabel }}</span>
                <ExternalLink v-if="activeLink.kind === 'external'" class="h-3.5 w-3.5" />
                <ArrowRight v-else class="h-3.5 w-3.5" />
              </span>

              <div v-if="items.length > 1" class="flex items-center gap-1.5">
                <button
                  type="button"
                  class="grid h-7 w-7 place-items-center rounded-full border border-border bg-secondary/70 text-foreground hover:bg-secondary"
                  :aria-label="t('common.previousBanner')"
                  @click.stop="goDelta(-1)"
                >
                  <ChevronLeft class="h-4 w-4" />
                </button>
                <button
                  type="button"
                  class="grid h-7 w-7 place-items-center rounded-full border border-border bg-secondary/70 text-foreground hover:bg-secondary"
                  :aria-label="t('common.nextBanner')"
                  @click.stop="goDelta(1)"
                >
                  <ChevronRight class="h-4 w-4" />
                </button>
              </div>
            </div>
          </div>

          <div v-if="activeImageUrl" class="md:col-span-5">
            <Transition name="sf-banner-fade" mode="out-in">
              <img
                :key="activeImageUrl"
                :src="activeImageUrl"
                :alt="activeCopy.title || ''"
                class="aspect-[16/9] w-full rounded-2xl border border-border/60 object-cover shadow-xs transition-transform duration-500 sm:aspect-[16/8]"
                :class="activeLink.kind !== 'none' ? 'group-hover:scale-[1.02]' : ''"
              />
            </Transition>
          </div>
        </div>
      </div>

      <!-- STYLE 3 & 4: SLIM (~138px) or HERO (~232px) Full-Bleed Card -->
      <div
        v-else
        class="group relative isolate overflow-hidden border border-border/80 shadow-sm transition-shadow duration-200"
        :class="[
          activeStyle === 'hero'
            ? 'min-h-[168px] sm:min-h-[232px] rounded-[24px]'
            : 'min-h-[112px] sm:min-h-[138px] rounded-[22px]',
          activeLink.kind !== 'none' ? 'cursor-pointer hover:shadow-md' : '',
          activeImageUrl ? 'bg-neutral-900 text-white' : 'bg-card text-foreground',
        ]"
        :role="activeLink.kind !== 'none' ? 'link' : undefined"
        :tabindex="activeLink.kind !== 'none' ? 0 : undefined"
        :aria-label="activeCopy.title || undefined"
        @click="handleCardClick"
        @keydown.enter="handleCardClick"
        @touchstart.passive="onTouchStart"
        @touchend.passive="onTouchEnd"
      >
        <Transition name="sf-banner-fade" mode="out-in">
          <img
            v-if="activeImageUrl"
            :key="activeImageUrl"
            :src="activeImageUrl"
            :alt="activeCopy.title || ''"
            class="absolute inset-0 -z-20 h-full w-full object-cover transition-transform duration-500"
            :class="activeLink.kind !== 'none' ? 'group-hover:scale-[1.015]' : ''"
          />
        </Transition>

        <!-- Scrim ONLY when copy overlays an image; pure posters remain untouched -->
        <div
          v-if="activeImageUrl && activeCopy.hasCopy"
          class="pointer-events-none absolute inset-0 -z-10 bg-gradient-to-r from-black/68 via-black/32 to-black/10"
          aria-hidden="true"
        />

        <div
          class="relative z-10 flex h-full flex-col justify-between gap-3"
          :class="
            activeStyle === 'hero'
              ? 'min-h-[168px] sm:min-h-[232px] px-5 py-4 sm:px-8 sm:py-6'
              : 'min-h-[112px] sm:min-h-[138px] px-4 py-3.5 sm:px-7 sm:py-5'
          "
        >
          <div v-if="items.length > 1" class="flex items-center justify-end gap-1.5">
            <button
              type="button"
              class="grid h-7 w-7 place-items-center rounded-full border backdrop-blur-sm transition-colors"
              :class="
                activeImageUrl
                  ? 'border-white/25 bg-black/35 text-white hover:bg-black/55'
                  : 'border-border bg-secondary/80 text-foreground hover:bg-secondary'
              "
              :aria-label="t('common.previousBanner')"
              @click.stop="goDelta(-1)"
            >
              <ChevronLeft class="h-4 w-4" />
            </button>
            <button
              type="button"
              class="grid h-7 w-7 place-items-center rounded-full border backdrop-blur-sm transition-colors"
              :class="
                activeImageUrl
                  ? 'border-white/25 bg-black/35 text-white hover:bg-black/55'
                  : 'border-border bg-secondary/80 text-foreground hover:bg-secondary'
              "
              :aria-label="t('common.nextBanner')"
              @click.stop="goDelta(1)"
            >
              <ChevronRight class="h-4 w-4" />
            </button>
          </div>

          <div
            class="mt-auto flex flex-wrap items-end gap-3"
            :class="activeCopy.hasCopy ? 'justify-between' : 'justify-end'"
          >
            <div v-if="activeCopy.hasCopy" class="min-w-0 max-w-2xl space-y-1">
              <h2
                v-if="activeCopy.title"
                class="line-clamp-2 font-extrabold leading-snug tracking-tight"
                :class="activeStyle === 'hero' ? 'text-lg sm:text-2xl' : 'text-base sm:text-xl'"
              >
                {{ activeCopy.title }}
              </h2>
              <p
                v-if="activeCopy.subtitle"
                class="hidden line-clamp-1 text-xs sm:block sm:text-sm"
                :class="activeImageUrl ? 'text-white/85' : 'text-muted-foreground'"
              >
                {{ activeCopy.subtitle }}
              </p>
            </div>

            <div
              v-if="items.length > 1 || (activeCopy.hasCopy && activeLink.kind !== 'none')"
              class="flex shrink-0 items-center gap-3"
            >
              <div v-if="items.length > 1" class="flex items-center gap-1.5">
                <button
                  v-for="(_, idx) in items"
                  :key="`sf-banner-dot-${idx}`"
                  type="button"
                  class="py-1"
                  :aria-label="t('common.switchBanner', { n: idx + 1 })"
                  :aria-current="idx === activeIndex"
                  @click.stop="selectIndex(idx)"
                >
                  <span
                    class="block h-1.5 overflow-hidden rounded-full transition-all"
                    :class="[
                      idx === activeIndex ? 'w-7' : 'w-1.5',
                      activeImageUrl
                        ? (idx === activeIndex ? 'bg-white/35' : 'bg-white/55 hover:bg-white/85')
                        : (idx === activeIndex ? 'bg-primary/25' : 'bg-muted-foreground/35 hover:bg-muted-foreground/60'),
                    ]"
                  >
                    <span
                      v-if="idx === activeIndex"
                      :key="`progress-${activeIndex}-${paused ? 'p' : 'r'}-${autoPlayMs}`"
                      class="block h-full rounded-full"
                      :class="[
                        activeImageUrl ? 'bg-white' : 'bg-primary',
                        paused || autoPlayMs <= 0 ? 'w-full' : 'sf-banner-progress',
                      ]"
                      :style="paused || autoPlayMs <= 0 ? undefined : { animationDuration: `${autoPlayMs}ms` }"
                    />
                  </span>
                </button>
              </div>

              <span
                v-if="activeCopy.hasCopy && activeLink.kind !== 'none'"
                class="inline-flex h-8 shrink-0 items-center gap-1 rounded-full px-3.5 text-xs font-bold shadow-xs transition-transform group-hover:translate-x-0.5 sm:h-9 sm:px-4"
                :class="
                  activeImageUrl
                    ? 'bg-white text-neutral-900'
                    : 'bg-primary text-primary-foreground'
                "
              >
                <span>{{ ctaLabel }}</span>
                <ExternalLink v-if="activeLink.kind === 'external'" class="h-3.5 w-3.5" />
                <ArrowRight v-else class="h-3.5 w-3.5" />
              </span>
            </div>
          </div>
        </div>
      </div>
    </template>

    <!-- ================================================================== -->
    <!-- TOP STICKY DOCKED OVERLAY (home_hero + is_sticky + scrolled past)  -->
    <!-- Pure poster (no title) renders full-bleed slim poster bar!         -->
    <!-- ================================================================== -->
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="-translate-y-3 opacity-0"
      enter-to-class="translate-y-0 opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="translate-y-0 opacity-100"
      leave-to-class="-translate-y-3 opacity-0"
    >
      <div
        v-if="stickyMode === 'top-docked'"
        class="fixed left-1/2 top-[74px] z-30 w-[min(1200px,calc(100%-1.5rem))] -translate-x-1/2 sm:w-[min(1200px,calc(100%-3rem))]"
      >
        <!-- Rich Copy Sticky Pill -->
        <div
          v-if="activeCopy.hasCopy"
          class="flex items-center justify-between gap-2.5 rounded-2xl border border-border bg-card/95 px-3 py-2 shadow-xl backdrop-blur-md sm:px-4"
          :class="activeLink.kind !== 'none' ? 'cursor-pointer' : ''"
          @click="handleCardClick"
        >
          <div class="flex min-w-0 items-center gap-2.5">
            <img
              v-if="activeImageUrl"
              :src="activeImageUrl"
              :alt="activeCopy.title || ''"
              class="h-8 w-12 shrink-0 rounded-lg border border-border/60 object-cover"
            />
            <div class="min-w-0">
              <div class="truncate text-xs font-bold text-foreground sm:text-sm">
                {{ activeCopy.title }}
              </div>
              <div v-if="activeCopy.subtitle" class="hidden truncate text-xs text-muted-foreground md:block">
                {{ activeCopy.subtitle }}
              </div>
            </div>
          </div>

          <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
            <span
              v-if="activeLink.kind !== 'none'"
              class="inline-flex h-7 items-center gap-1 rounded-full bg-primary px-3 text-xs font-bold text-primary-foreground"
            >
              <span>{{ ctaLabel }}</span>
              <ExternalLink v-if="activeLink.kind === 'external'" class="h-3 w-3" />
              <ArrowRight v-else class="h-3 w-3" />
            </span>
            <button
              type="button"
              class="grid h-7 w-7 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              :aria-label="t('common.close')"
              @click.stop="dismissSticky"
            >
              <X class="h-4 w-4" />
            </button>
          </div>
        </div>

        <!-- Pure Poster Full-Bleed Sticky Strip (when no title/subtitle is configured) -->
        <div
          v-else-if="activeImageUrl"
          class="relative h-14 overflow-hidden rounded-2xl border border-border/80 bg-neutral-900 shadow-xl sm:h-16"
          :class="activeLink.kind !== 'none' ? 'cursor-pointer' : ''"
          @click="handleCardClick"
        >
          <img :src="activeImageUrl" alt="" class="h-full w-full object-cover" />
          <button
            type="button"
            class="absolute right-2.5 top-1/2 grid h-7 w-7 -translate-y-1/2 place-items-center rounded-full border border-white/25 bg-black/45 text-white backdrop-blur-sm transition-colors hover:bg-black/70"
            :aria-label="t('common.close')"
            @click.stop="dismissSticky"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
      </div>
    </Transition>

    <!-- ================================================================== -->
    <!-- BOTTOM FLOATING STICKY BAR (home_bottom + is_sticky)               -->
    <!-- Pure poster (no title) renders full-bleed slim floating strip!     -->
    <!-- ================================================================== -->
    <Transition
      enter-active-class="transition duration-200 ease-out"
      enter-from-class="translate-y-4 opacity-0"
      enter-to-class="translate-y-0 opacity-100"
      leave-active-class="transition duration-150 ease-in"
      leave-from-class="translate-y-0 opacity-100"
      leave-to-class="translate-y-4 opacity-0"
    >
      <div
        v-if="stickyMode === 'bottom-floating'"
        class="fixed inset-x-3 bottom-[calc(env(safe-area-inset-bottom,0px)+14px)] z-30 pr-14 sm:inset-x-auto sm:left-1/2 sm:w-[min(1080px,calc(100%-3rem))] sm:-translate-x-1/2 sm:pr-0"
      >
        <!-- Rich Copy Floating Pill -->
        <div
          v-if="activeCopy.hasCopy"
          class="flex items-center justify-between gap-2.5 rounded-2xl border border-border bg-card/95 px-3 py-2.5 shadow-2xl backdrop-blur-md sm:px-4"
          :class="activeLink.kind !== 'none' ? 'cursor-pointer' : ''"
          @click="handleCardClick"
        >
          <div class="flex min-w-0 items-center gap-3">
            <img
              v-if="activeImageUrl"
              :src="activeImageUrl"
              :alt="activeCopy.title || ''"
              class="h-9 w-14 shrink-0 rounded-xl border border-border/60 object-cover"
            />
            <div class="min-w-0">
              <div class="truncate text-xs font-bold text-foreground sm:text-sm">
                {{ activeCopy.title }}
              </div>
              <div v-if="activeCopy.subtitle" class="hidden truncate text-xs text-muted-foreground sm:block">
                {{ activeCopy.subtitle }}
              </div>
            </div>
          </div>

          <div class="flex shrink-0 items-center gap-1.5 sm:gap-2">
            <span
              v-if="activeLink.kind !== 'none'"
              class="inline-flex h-8 items-center gap-1 rounded-full bg-primary px-3.5 text-xs font-bold text-primary-foreground"
            >
              <span>{{ ctaLabel }}</span>
              <ExternalLink v-if="activeLink.kind === 'external'" class="h-3.5 w-3.5" />
              <ArrowRight v-else class="h-3.5 w-3.5" />
            </span>
            <button
              type="button"
              class="grid h-7 w-7 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              :aria-label="t('common.close')"
              @click.stop="dismissSticky"
            >
              <X class="h-4 w-4" />
            </button>
          </div>
        </div>

        <!-- Pure Poster Full-Bleed Floating Strip -->
        <div
          v-else-if="activeImageUrl"
          class="relative h-14 overflow-hidden rounded-2xl border border-border/80 bg-neutral-900 shadow-2xl sm:h-16"
          :class="activeLink.kind !== 'none' ? 'cursor-pointer' : ''"
          @click="handleCardClick"
        >
          <img :src="activeImageUrl" alt="" class="h-full w-full object-cover" />
          <button
            type="button"
            class="absolute right-2.5 top-1/2 grid h-7 w-7 -translate-y-1/2 place-items-center rounded-full border border-white/25 bg-black/45 text-white backdrop-blur-sm transition-colors hover:bg-black/70"
            :aria-label="t('common.close')"
            @click.stop="dismissSticky"
          >
            <X class="h-4 w-4" />
          </button>
        </div>
      </div>
    </Transition>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ChevronLeft, ChevronRight, ExternalLink, X } from 'lucide-vue-next'
import { bannerAPI } from '../api'
import { useLocalized } from '../composables/useProduct'
import { getImageUrl } from '../utils/image'
import {
  filterBannersByScope,
  normalizeBannerList,
  resolveBannerAutoPlayMs,
  resolveBannerCopy,
  resolveBannerImagePath,
  resolveBannerLink,
  resolveBannerStickyMode,
  resolveBannerStyle,
  stepBannerIndex,
  type BannerDisplayStyle,
  type BannerSlotScope,
  type StorefrontBannerItem,
} from '../utils/storefrontBanner'

const props = withDefaults(
  defineProps<{
    position?: string
    scope?: BannerSlotScope
    limit?: number
    defaultStyle?: BannerDisplayStyle
    extract?: (banner: StorefrontBannerItem) => boolean
  }>(),
  {
    position: 'home_hero',
    scope: 'home',
    limit: 5,
    defaultStyle: 'slim',
  },
)

const emit = defineEmits<{ extracted: [banner: StorefrontBannerItem | undefined] }>()
const router = useRouter()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()

const sectionRef = ref<HTMLElement | null>(null)
const banners = ref<StorefrontBannerItem[]>([])
const extracted = computed(() => props.extract && banners.value.find(props.extract))
const items = computed(() => extracted.value
  ? banners.value.filter(item => item !== extracted.value)
  : banners.value)
const activeIndex = ref(0)
const paused = ref(false)
const scrolledPast = ref(false)
const stickyDismissed = ref(false)
const isMobileViewport = ref(typeof window !== 'undefined' ? window.innerWidth < 768 : false)

let autoPlayTimer: ReturnType<typeof setTimeout> | null = null
let touchStartX = 0

const activeBanner = computed<StorefrontBannerItem | null>(() => {
  if (items.value.length === 0) return null
  return items.value[activeIndex.value] || items.value[0] || null
})

const activeStyle = computed<BannerDisplayStyle>(() =>
  resolveBannerStyle(activeBanner.value, props.defaultStyle),
)

const autoPlayMs = computed<number>(() => resolveBannerAutoPlayMs(activeBanner.value))

const stickyMode = computed(() =>
  resolveBannerStickyMode({
    position: props.position,
    banner: activeBanner.value,
    scrolledPast: scrolledPast.value,
    dismissed: stickyDismissed.value,
  }),
)

const isFullyDismissedBottomFloating = computed(() =>
  props.position === 'home_bottom' && Boolean(activeBanner.value?.is_sticky) && stickyDismissed.value,
)

const activeImageUrl = computed(() => {
  const path = resolveBannerImagePath(activeBanner.value, isMobileViewport.value)
  return path ? getImageUrl(path) : ''
})

const activeCopy = computed(() => resolveBannerCopy(activeBanner.value, getLocalizedText))

const activeLink = computed(() => resolveBannerLink(activeBanner.value))

const ctaLabel = computed(() =>
  activeLink.value.kind === 'external' ? t('common.learnMore') : t('common.viewDetails'),
)

const stopAutoPlay = () => {
  if (autoPlayTimer) {
    clearTimeout(autoPlayTimer)
    autoPlayTimer = null
  }
}

const scheduleAutoPlay = () => {
  stopAutoPlay()
  if (items.value.length <= 1 || paused.value || autoPlayMs.value <= 0) return
  autoPlayTimer = setTimeout(() => {
    activeIndex.value = stepBannerIndex(activeIndex.value, 1, items.value.length)
  }, autoPlayMs.value)
}

watch(extracted, (item) => {
  emit('extracted', item)
  activeIndex.value = 0
  paused.value = false
  stickyDismissed.value = false
  void nextTick(updateScrollState)
})

watch([activeIndex, autoPlayMs, paused, () => items.value.length], () => {
  scheduleAutoPlay()
})

const pauseAutoPlay = () => {
  paused.value = true
  stopAutoPlay()
}

const resumeAutoPlay = () => {
  paused.value = false
  scheduleAutoPlay()
}

const dismissSticky = () => {
  stickyDismissed.value = true
}

const goDelta = (delta: number) => {
  activeIndex.value = stepBannerIndex(activeIndex.value, delta, items.value.length)
}

const selectIndex = (idx: number) => {
  activeIndex.value = stepBannerIndex(idx, 0, items.value.length)
}

const onTouchStart = (e: TouchEvent) => {
  touchStartX = e.touches[0]?.clientX ?? 0
}

const onTouchEnd = (e: TouchEvent) => {
  if (items.value.length <= 1) return
  const diff = touchStartX - (e.changedTouches[0]?.clientX ?? 0)
  if (Math.abs(diff) > 45) {
    goDelta(diff > 0 ? 1 : -1)
  }
}

const handleCardClick = () => {
  const link = activeLink.value
  if (link.kind === 'none' || !link.href) return
  if (link.kind === 'external' || link.openInNewTab) {
    window.open(link.href, link.openInNewTab ? '_blank' : '_self', 'noopener,noreferrer')
    return
  }
  void router.push(link.href)
}

const updateScrollState = () => {
  if (props.position !== 'home_hero' || !sectionRef.value) {
    scrolledPast.value = false
    return
  }
  const rect = sectionRef.value.getBoundingClientRect()
  scrolledPast.value = rect.bottom < 86
}

const handleResize = () => {
  if (typeof window !== 'undefined') {
    isMobileViewport.value = window.innerWidth < 768
  }
  updateScrollState()
}

const loadBanners = async () => {
  try {
    const res = await bannerAPI.list({ position: props.position, limit: props.limit })
    banners.value = filterBannersByScope(normalizeBannerList(res.data?.data), props.scope)
    activeIndex.value = 0
    scheduleAutoPlay()
    await nextTick()
    updateScrollState()
  } catch {
    banners.value = []
    stopAutoPlay()
  }
}

onMounted(() => {
  window.addEventListener('resize', handleResize)
  window.addEventListener('scroll', updateScrollState, { passive: true })
  void loadBanners()
})

onUnmounted(() => {
  stopAutoPlay()
  if (typeof window !== 'undefined') {
    window.removeEventListener('resize', handleResize)
    window.removeEventListener('scroll', updateScrollState)
  }
})
</script>

<style scoped>
.sf-banner-fade-enter-active,
.sf-banner-fade-leave-active {
  transition: opacity 260ms ease;
}
.sf-banner-fade-enter-from,
.sf-banner-fade-leave-to {
  opacity: 0;
}
@keyframes sfBannerProgress {
  from {
    width: 0%;
  }
  to {
    width: 100%;
  }
}
.sf-banner-progress {
  animation-name: sfBannerProgress;
  animation-timing-function: linear;
  animation-fill-mode: forwards;
}
</style>
