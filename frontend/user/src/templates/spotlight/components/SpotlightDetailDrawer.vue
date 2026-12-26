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
        v-if="open"
        class="fixed inset-0 z-[10002] flex bg-black/35 backdrop-blur-xs"
        :class="overlayPositionClass"
        @click.self="emit('close')"
      >
        <aside
          role="dialog"
          aria-modal="true"
          :aria-label="productTitle"
          :data-position="panelPosition"
          class="sp-detail-panel flex flex-col overflow-hidden border-border bg-card shadow-2xl"
          :class="panelPositionClass"
        >
          <!-- Mobile / Bottom Grab Handle -->
          <div
            v-if="panelPosition === 'bottom' || panelPosition === 'right' || panelPosition === 'left'"
            class="flex justify-center pt-2.5"
            :class="panelPosition === 'bottom' ? '' : 'sm:hidden'"
            aria-hidden="true"
          >
            <span class="h-1 w-10 rounded-full bg-border" />
          </div>

          <!-- Drawer Header + Dynamic Tabs -->
          <div class="space-y-3 border-b border-border px-6 py-4">
            <div class="flex items-start justify-between gap-4">
              <div class="min-w-0">
                <h2 class="truncate text-base font-semibold tracking-[-0.02em] text-foreground">
                  {{ productTitle }}
                </h2>
              </div>
              <button
                type="button"
                class="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-secondary text-foreground transition-colors hover:bg-secondary/80"
                :aria-label="t('common.close')"
                @click="emit('close')"
              >
                <X class="h-4 w-4" />
              </button>
            </div>

            <div
              v-if="availableTabs.length > 1"
              class="sp-pill-rail inline-flex max-w-full items-center gap-1 overflow-x-auto sp-scrollbar-hide"
              role="tablist"
            >
              <button
                v-for="tab in availableTabs"
                :key="tab.key"
                type="button"
                role="tab"
                :aria-selected="resolvedActiveTab === tab.key"
                class="sp-pill-item inline-flex h-8 shrink-0 items-center gap-1.5 px-3.5 text-xs font-medium"
                :class="{ 'is-active font-semibold': resolvedActiveTab === tab.key }"
                @click="emit('update:activeTab', tab.key)"
              >
                <span>{{ tab.label }}</span>
                <span v-if="tab.count" class="font-mono text-[11px] opacity-65">{{ tab.count }}</span>
              </button>
            </div>
          </div>

          <!-- Drawer Scrollable Body -->
          <div class="flex-1 overflow-y-auto px-6 py-5">
            <!-- Tab 1: Product Notes / Rich Content -->
            <template v-if="resolvedActiveTab === 'details'">
              <slot name="notices" />
              <div
                v-if="sanitizedContent"
                class="prose prose-sm max-w-none dark:prose-invert"
                v-html="sanitizedContent"
              />
              <p
                v-else-if="description"
                class="whitespace-pre-line text-sm leading-relaxed text-muted-foreground"
              >
                {{ description }}
              </p>
              <p v-else class="py-8 text-center text-sm text-muted-foreground">
                {{ t('spotlight.card.detailsEmpty') }}
              </p>
            </template>

            <!-- Tab 2: Tutorial Guide -->
            <SpotlightTutorialCard
              v-else-if="resolvedActiveTab === 'tutorial' && tutorialLink"
              :entry="tutorialLink"
            />

            <!-- Tab 3: Related Guides / Articles -->
            <template v-else-if="resolvedActiveTab === 'guides'">
              <div class="space-y-3">
                <RouterLink
                  v-for="post in relatedPosts"
                  :key="post.id"
                  :to="`/blog/${post.slug}`"
                  class="sp-card-subtle flex flex-col gap-1.5 p-4 transition-colors hover:border-hairline-strong"
                >
                  <div class="font-mono text-[11px] text-muted-foreground">
                    {{ formatDate(post.published_at) }}
                  </div>
                  <h3 class="text-sm font-semibold text-foreground">
                    {{ getLocalizedText(post.title) }}
                  </h3>
                  <p
                    v-if="getLocalizedText(post.summary)"
                    class="line-clamp-2 text-xs leading-relaxed text-muted-foreground"
                  >
                    {{ getLocalizedText(post.summary) }}
                  </p>
                  <span class="mt-1 inline-flex items-center gap-1 text-xs font-medium text-foreground">
                    <span>{{ t('blog.readMore') }}</span>
                    <ArrowRight class="h-3 w-3" />
                  </span>
                </RouterLink>
              </div>
            </template>
          </div>

          <!-- Sticky Bottom Quick Action Bar (with safe padding above third-party floating widgets) -->
          <div class="flex items-center justify-between gap-4 border-t border-border bg-card px-6 py-4 pb-[calc(env(safe-area-inset-bottom,0px)+24px)] sm:pb-4">
            <div class="min-w-0">
              <div class="truncate text-xs font-semibold text-foreground">
                {{ summaryLabel }}
              </div>
              <div v-if="priceDisplay" class="mt-0.5 font-mono text-sm font-bold tabular-nums text-foreground">
                {{ priceDisplay }}
              </div>
            </div>

            <button
              v-if="requiresLogin"
              type="button"
              class="sp-btn-primary inline-flex h-10 shrink-0 items-center gap-1.5 px-5 text-xs font-semibold"
              @click="handleAction"
            >
              <span>{{ t('productDetail.loginToBuy') }}</span>
              <ArrowRight class="h-3.5 w-3.5" />
            </button>
            <button
              v-else
              type="button"
              :disabled="!canPurchase"
              class="sp-btn-primary inline-flex h-10 shrink-0 items-center gap-1.5 px-5 text-xs font-semibold"
              @click="handleAction"
            >
              <span>{{ t('spotlight.drawer.orderNow') }}</span>
              <ArrowRight class="h-3.5 w-3.5" />
            </button>
          </div>
        </aside>
      </div>
    </Transition>
  </Teleport>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowRight, X } from 'lucide-vue-next'
import type { SpotlightDetailPanelTab } from '../utils/spotlightShowcase'
import SpotlightTutorialCard, { type SpotlightTutorialEntry } from './SpotlightTutorialCard.vue'

export type SpotlightDetailDrawerPosition = 'right' | 'left' | 'bottom' | 'center'

const props = defineProps<{
  open: boolean
  position?: SpotlightDetailDrawerPosition
  activeTab: SpotlightDetailPanelTab
  productTitle: string
  specLabel?: string
  priceDisplay?: string
  sanitizedContent?: string
  description?: string
  hasNotes: boolean
  tutorialLink?: SpotlightTutorialEntry | null
  relatedPosts: any[]
  requiresLogin: boolean
  canPurchase: boolean
  getLocalizedText: (val: any) => string
  formatDate: (dateStr: string) => string
}>()

const emit = defineEmits<{
  close: []
  'update:activeTab': [tab: SpotlightDetailPanelTab]
  buyNow: []
  goLogin: []
}>()

const { t } = useI18n()

const panelPosition = computed<SpotlightDetailDrawerPosition>(() => {
  if (props.position === 'left' || props.position === 'bottom' || props.position === 'center') {
    return props.position
  }
  return 'right'
})

const overlayPositionClass = computed(() => {
  switch (panelPosition.value) {
    case 'left':
      return 'items-end justify-start sm:items-stretch'
    case 'bottom':
      return 'items-end justify-center'
    case 'center':
      return 'items-center justify-center p-3 sm:p-6'
    default:
      return 'items-end justify-end sm:items-stretch'
  }
})

const panelPositionClass = computed(() => {
  switch (panelPosition.value) {
    case 'left':
      return 'max-h-[86vh] w-full rounded-t-[24px] border-t sm:h-full sm:max-h-none sm:w-[min(560px,92vw)] sm:rounded-none sm:border-r sm:border-t-0'
    case 'bottom':
      return 'max-h-[86vh] w-full max-w-4xl rounded-t-[26px] border-t sm:border-x'
    case 'center':
      return 'max-h-[86vh] w-full max-w-3xl rounded-[26px] border'
    default:
      return 'max-h-[86vh] w-full rounded-t-[24px] border-t sm:h-full sm:max-h-none sm:w-[min(560px,92vw)] sm:rounded-none sm:border-l sm:border-t-0'
  }
})

const availableTabs = computed(() => {
  const list: Array<{ key: SpotlightDetailPanelTab; label: string; count?: number }> = []
  if (props.hasNotes) {
    list.push({ key: 'details', label: t('spotlight.drawer.tabDetails') })
  }
  if (props.tutorialLink?.slug) {
    list.push({ key: 'tutorial', label: t('spotlight.drawer.tabTutorial') })
  }
  if (props.relatedPosts.length > 0) {
    list.push({
      key: 'guides',
      label: t('spotlight.drawer.tabGuides'),
      count: props.relatedPosts.length,
    })
  }
  return list
})

const resolvedActiveTab = computed<SpotlightDetailPanelTab>(() => {
  const tabs = availableTabs.value
  if (tabs.some((tab) => tab.key === props.activeTab)) {
    return props.activeTab
  }
  return tabs[0]?.key || 'details'
})

const summaryLabel = computed(() => {
  const spec = String(props.specLabel || '').trim()
  if (spec && spec.toLowerCase() !== props.productTitle.toLowerCase()) {
    return `${props.productTitle} · ${spec}`
  }
  return props.productTitle
})

const handleAction = () => {
  emit('close')
  if (props.requiresLogin) emit('goLogin')
  else emit('buyNow')
}

const onKeydown = (event: KeyboardEvent) => {
  if (props.open && event.key === 'Escape') {
    // A notice opened from this drawer owns Escape until it closes.
    if (event.target instanceof Element && event.target.closest('[role="dialog"]:not(.sp-detail-panel)')) return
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
