<template>
  <section
    v-if="items.length > 0 && activeBanner"
    class="w-full"
    @mouseenter="pauseAutoPlay"
    @mouseleave="resumeAutoPlay"
  >
    <div
      class="group relative isolate overflow-hidden border border-border/80 shadow-sm transition-shadow duration-200"
      :class="[
        variant === 'slim'
          ? 'min-h-[112px] sm:min-h-[138px] rounded-[22px]'
          : 'min-h-[144px] sm:min-h-[176px] rounded-2xl',
        activeLink.kind !== 'none' ? 'cursor-pointer hover:shadow-md' : '',
        activeImageUrl ? 'bg-neutral-900 text-white' : 'bg-card text-foreground',
      ]"
      :role="activeLink.kind !== 'none' ? 'link' : undefined"
      :tabindex="activeLink.kind !== 'none' ? 0 : undefined"
      :aria-label="activeCopy.title || activeBanner.name || undefined"
      @click="handleCardClick"
      @keydown.enter="handleCardClick"
      @touchstart.passive="onTouchStart"
      @touchend.passive="onTouchEnd"
    >
      <!-- Background Image -->
      <Transition name="sf-banner-fade" mode="out-in">
        <img
          v-if="activeImageUrl"
          :key="activeImageUrl"
          :src="activeImageUrl"
          :alt="activeCopy.title || activeBanner.name || ''"
          class="absolute inset-0 -z-20 h-full w-full object-cover transition-transform duration-500"
          :class="activeLink.kind !== 'none' ? 'group-hover:scale-[1.015]' : ''"
        />
      </Transition>

      <!-- Subtle Scrim ONLY when banner has text copy over an image (pure poster images stay untouched) -->
      <div
        v-if="activeImageUrl && activeCopy.hasCopy"
        class="pointer-events-none absolute inset-0 -z-10 bg-gradient-to-r from-black/68 via-black/32 to-black/10"
        aria-hidden="true"
      />

      <!-- Content Overlay -->
      <div
        class="relative z-10 flex h-full flex-col justify-between gap-3"
        :class="
          variant === 'slim'
            ? 'min-h-[112px] sm:min-h-[138px] px-4 py-3.5 sm:px-7 sm:py-5'
            : 'min-h-[144px] sm:min-h-[176px] px-5 py-4 sm:px-8 sm:py-6'
        "
      >
        <!-- Top Row: Slide Counter / Arrows (only when multiple banners exist) -->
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

        <!-- Bottom Row: Copy + CTA + Pagination Dots -->
        <div
          class="mt-auto flex flex-wrap items-end gap-3"
          :class="activeCopy.hasCopy ? 'justify-between' : 'justify-end'"
        >
          <div v-if="activeCopy.hasCopy" class="min-w-0 max-w-2xl space-y-1">
            <h2
              v-if="activeCopy.title"
              class="line-clamp-2 font-extrabold leading-snug tracking-tight"
              :class="variant === 'slim' ? 'text-base sm:text-xl' : 'text-lg sm:text-2xl'"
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
            <!-- Pagination Progress Dots -->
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
                    :key="`progress-${activeIndex}-${paused ? 'p' : 'r'}`"
                    class="block h-full rounded-full"
                    :class="[
                      activeImageUrl ? 'bg-white' : 'bg-primary',
                      paused ? 'w-full' : 'sf-banner-progress',
                    ]"
                  />
                </span>
              </button>
            </div>

            <!-- CTA Pill (only in rich copy mode when link is configured) -->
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
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ChevronLeft, ChevronRight, ExternalLink } from 'lucide-vue-next'
import { bannerAPI } from '../api'
import { useLocalized } from '../composables/useProduct'
import { getImageUrl } from '../utils/image'
import {
  normalizeBannerList,
  resolveBannerCopy,
  resolveBannerImagePath,
  resolveBannerLink,
  stepBannerIndex,
  type StorefrontBannerItem,
} from '../utils/storefrontBanner'

const props = withDefaults(
  defineProps<{
    position?: string
    limit?: number
    variant?: 'slim' | 'standard'
  }>(),
  {
    position: 'home_hero',
    limit: 5,
    variant: 'slim',
  },
)

const router = useRouter()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()

const items = ref<StorefrontBannerItem[]>([])
const activeIndex = ref(0)
const paused = ref(false)
const isMobileViewport = ref(typeof window !== 'undefined' ? window.innerWidth < 768 : false)

let autoPlayTimer: ReturnType<typeof setInterval> | null = null
let touchStartX = 0

const activeBanner = computed<StorefrontBannerItem | null>(() => {
  if (items.value.length === 0) return null
  return items.value[activeIndex.value] || items.value[0] || null
})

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
    clearInterval(autoPlayTimer)
    autoPlayTimer = null
  }
}

const startAutoPlay = () => {
  stopAutoPlay()
  if (items.value.length <= 1 || paused.value) return
  autoPlayTimer = setInterval(() => {
    activeIndex.value = stepBannerIndex(activeIndex.value, 1, items.value.length)
  }, 5000)
}

const pauseAutoPlay = () => {
  paused.value = true
  stopAutoPlay()
}

const resumeAutoPlay = () => {
  paused.value = false
  startAutoPlay()
}

const goDelta = (delta: number) => {
  activeIndex.value = stepBannerIndex(activeIndex.value, delta, items.value.length)
  startAutoPlay()
}

const selectIndex = (idx: number) => {
  activeIndex.value = stepBannerIndex(idx, 0, items.value.length)
  startAutoPlay()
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

const handleResize = () => {
  if (typeof window !== 'undefined') {
    isMobileViewport.value = window.innerWidth < 768
  }
}

const loadBanners = async () => {
  try {
    const res = await bannerAPI.list({ position: props.position, limit: props.limit })
    items.value = normalizeBannerList(res.data?.data)
    activeIndex.value = 0
    startAutoPlay()
  } catch {
    items.value = []
    stopAutoPlay()
  }
}

onMounted(() => {
  window.addEventListener('resize', handleResize)
  void loadBanners()
})

onUnmounted(() => {
  stopAutoPlay()
  if (typeof window !== 'undefined') {
    window.removeEventListener('resize', handleResize)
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
  animation: sfBannerProgress 5s linear forwards;
}
</style>
