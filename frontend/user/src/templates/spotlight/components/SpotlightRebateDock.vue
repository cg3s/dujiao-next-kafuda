<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useDocumentVisibility, useElementVisibility, useMediaQuery, usePreferredReducedMotion } from '@vueuse/core'
import { ArrowLeft, ArrowRight, ChevronLeft, ChevronRight, Gift, Radio, ShieldCheck, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import RebateAvatar from '../../../components/RebateAvatar.vue'
import { Popover, PopoverContent, PopoverTrigger } from '../../../components/ui/popover'
import type { RebateBarFeed } from '../../../composables/useRebateBar'
import { useLocalized } from '../../../composables/useProduct'
import { useAppStore } from '../../../stores/app'
import { getImageUrl } from '../../../utils/image'
import { rebateAmount, rebateDockBatch, rebateDockView, rebateRelativeTime } from '../../../utils/rebateBar'
import { resolveBannerCopy, resolveBannerImagePath, resolveBannerLink, type StorefrontBannerItem } from '../../../utils/storefrontBanner'
import { useRebateSummary } from '../utils/useRebateSummary'

const props = defineProps<{ feed: RebateBarFeed | null; invite?: StorefrontBannerItem }>()
const { t, locale } = useI18n()
const { getLocalizedText } = useLocalized()
const app = useAppStore()
const mobile = useMediaQuery('(max-width: 1023px)')
const trigger = useTemplateRef('trigger')
const closeButton = useTemplateRef('closeButton')
const visible = useElementVisibility(trigger)
const documentState = useDocumentVisibility()
const reducedMotion = usePreferredReducedMotion()
const hovered = ref(false)
const focused = ref(false)
const open = ref(false)
const guide = ref(false)
const requested = ref(1)
const now = ref(app.getServerTime())
const view = computed(() => props.feed && rebateDockView(props.feed, requested.value))
const showGuide = computed(() => !!props.invite && (guide.value || !view.value))
const copy = computed(() => resolveBannerCopy(props.invite, getLocalizedText))
const image = computed(() => getImageUrl(resolveBannerImagePath(props.invite, mobile.value)))
const link = computed(() => resolveBannerLink(props.invite))

const { entry, index, rotating } = useRebateSummary(
  () => props.feed,
  () => open.value || hovered.value || focused.value || reducedMotion.value === 'reduce' ||
    !visible.value || documentState.value !== 'visible',
)

function setOpen(value: boolean) {
  open.value = value
  if (!value) {
    if (props.feed?.expanded) props.feed.toggle()
    return
  }
  requested.value = 1
  guide.value = !props.feed
  now.value = app.getServerTime()
}

function goToPage(page: number) {
  const feed = props.feed
  if (!feed?.settings.show_more || feed.loading || page < 1 || page > (view.value?.pages ?? 1)) return
  requested.value = page
  const batch = rebateDockBatch(page)
  if (batch !== feed.page) {
    if (!feed.expanded) feed.toggle()
    feed.changePage(batch)
  }
}

watch(() => props.feed?.items, () => {
  now.value = app.getServerTime()
  if (!props.feed?.settings.show_more) requested.value = 1
})
watch(showGuide, () => {
  if (open.value) closeButton.value?.focus({ preventScroll: true })
}, { flush: 'post' })
watch(visible, (inView) => {
  if (!inView && open.value) setOpen(false)
})
</script>

<template>
  <Popover :open="open" @update:open="setOpen">
    <PopoverTrigger as-child>
      <button
        ref="trigger"
        type="button"
        class="sp-rebate-trigger"
        :data-color="feed?.settings.color"
        @pointerenter="hovered = $event.pointerType === 'mouse'"
        @pointerleave="hovered = false"
        @focus="focused = true"
        @blur="focused = false"
      >
        <template v-if="entry && feed">
          <span class="sr-only">{{ t(invite ? 'home.rebate.dockTitle' : 'home.rebate.title') }}</span>
          <Transition name="rebate-fade" :css="rotating">
            <span :key="entry.alias + index" class="rebate-line">
              <RebateAvatar v-if="feed.settings.show_avatar" :alias="entry.alias" class="size-5 lg:size-6" />
              <b class="font-semibold text-foreground">{{ entry.alias }}</b>
              <span>{{ t('home.rebate.earned') }}</span>
              <strong class="rebate-amount">{{ rebateAmount(entry, locale) }}</strong>
              <time v-if="feed.settings.show_time && entry.confirmed_at" :datetime="entry.confirmed_at">
                {{ rebateRelativeTime(entry.confirmed_at, now, locale, mobile ? 'narrow' : 'long') }}
              </time>
            </span>
          </Transition>
        </template>
        <span v-else class="inline-flex items-center gap-2 font-semibold text-[var(--sp-accent)]">
          <Gift class="size-4" aria-hidden="true" />{{ t('home.rebate.invite') }}
        </span>
        <ChevronRight class="size-4 shrink-0" aria-hidden="true" />
      </button>
    </PopoverTrigger>
    <PopoverContent
      class="sp-rebate-dock z-[51] p-0"
      :side-offset="8"
      :collision-padding="{ top: 82, left: 12, right: 12, bottom: mobile ? 84 : 12 }"
      aria-labelledby="sp-rebate-title"
      :data-color="feed?.settings.color"
      :style="{ borderRadius: (feed?.settings.radius ?? 18) + 'px' }"
      @close-auto-focus="!visible && $event.preventDefault()"
      @keydown.left.stop
      @keydown.right.stop
    >
      <header class="dock-head flex items-center gap-2.5">
        <span class="grid size-8 place-items-center rounded-full bg-card shadow-sm">
          <component :is="showGuide ? Gift : Radio" class="size-5 text-[var(--sp-accent)]" aria-hidden="true" />
        </span>
        <h2 id="sp-rebate-title" class="text-base font-bold">
          {{ t(showGuide ? 'home.rebate.guide' : 'home.rebate.title') }}
        </h2>
        <button
          ref="closeButton"
          class="dock-icon ml-auto rounded-full bg-card text-[var(--sp-ink-2)]"
          type="button"
          :aria-label="t('common.close')"
          @click="setOpen(false)"
        >
          <X class="size-4" aria-hidden="true" />
        </button>
      </header>

      <div v-if="showGuide" class="space-y-3 p-5">
        <div class="flex items-center gap-3">
          <img v-if="image" :src="image" class="size-12 shrink-0 object-contain" alt="" />
          <h3 class="text-sm font-bold">{{ copy.title || t('home.rebate.invite') }}</h3>
        </div>
        <p v-if="copy.subtitle" class="text-[13px] leading-relaxed text-[var(--sp-ink-2)]">{{ copy.subtitle }}</p>
        <RouterLink
          v-if="link.kind === 'internal'"
          :to="link.href"
          :target="link.openInNewTab ? '_blank' : undefined"
          rel="noopener noreferrer"
          class="sp-rebate-link flex min-h-10 items-center justify-center gap-2 rounded-xl bg-[var(--sp-accent)] text-sm font-semibold text-[var(--sp-bg-surface)] hover:bg-[var(--sp-accent-hover)]"
          @click="setOpen(false)"
        >
          {{ t('home.rebate.go') }}<ArrowRight class="size-4" aria-hidden="true" />
        </RouterLink>
        <button v-if="feed" type="button" class="mx-auto flex min-h-8 items-center gap-1 text-xs hover:underline" @click="guide = false">
          <ArrowLeft class="size-3.5" aria-hidden="true" /> {{ t('home.rebate.back') }}
        </button>
      </div>

      <template v-else-if="view && feed">
        <div class="px-5">
          <ul class="divide-y divide-border border-b border-border" :aria-busy="feed.loading">
            <li v-for="(entry, index) in view.items" :key="index" class="flex min-h-15 items-center gap-2.5 py-2">
              <RebateAvatar v-if="feed.settings.show_avatar" :alias="entry.alias" class="size-8" />
              <div class="shrink-0">
                <div class="text-[13px] font-semibold">{{ t('home.rebate.alias', { alias: entry.alias }) }}</div>
                <time v-if="entry.confirmed_at" class="block text-xs text-[var(--sp-ink-2)]" :datetime="entry.confirmed_at">
                  {{ rebateRelativeTime(entry.confirmed_at, now, locale) }}
                </time>
              </div>
              <strong class="ml-auto text-right text-lg font-bold tabular-nums text-[var(--amount)] [overflow-wrap:anywhere]">
                +{{ rebateAmount(entry, locale) }}
              </strong>
            </li>
          </ul>
          <footer class="flex min-h-12 items-center justify-between gap-2 text-xs text-[var(--sp-ink-2)]">
            <span class="flex items-center gap-1">
              <ShieldCheck class="size-3.5" aria-hidden="true" /> {{ t('home.rebate.anonymous') }}
            </span>
            <nav v-if="view.pages > 1" :aria-label="t('pagination.label')" class="-mr-2 flex items-center gap-1">
              <button
                type="button" class="sp-rebate-prev dock-icon" :aria-label="t('pagination.previous')"
                :disabled="view.page <= 1 || feed.loading" @click="goToPage(view.page - 1)"
              >
                <ChevronLeft class="size-4" aria-hidden="true" />
              </button>
              <span aria-live="polite" class="tabular-nums">{{ view.page }} / {{ view.pages }}</span>
              <button
                type="button" class="sp-rebate-next dock-icon" :aria-label="t('pagination.next')"
                :disabled="view.page >= view.pages || feed.loading" @click="goToPage(view.page + 1)"
              >
                <ChevronRight class="size-4" aria-hidden="true" />
              </button>
            </nav>
          </footer>
        </div>
        <button v-if="invite" type="button" class="sp-rebate-invite" @click="guide = true">
          <img v-if="image" :src="image" class="size-10 shrink-0 object-contain" alt="" />
          <Gift v-else class="size-6 text-[var(--sp-accent)]" aria-hidden="true" />
          <span>
            <strong class="block text-[13px]">{{ t('home.rebate.invite') }}</strong>
            <span class="block text-xs text-[var(--sp-ink-2)]">{{ t('home.rebate.share') }}</span>
          </span>
          <span class="ml-auto inline-flex items-center text-xs font-semibold text-[var(--sp-accent)]">
            {{ t('home.rebate.how') }}<ChevronRight class="size-4 shrink-0" aria-hidden="true" />
          </span>
        </button>
      </template>
    </PopoverContent>
  </Popover>
</template>

<!-- PopoverContent is teleported and does not inherit this component's scope attribute. -->
<style>
.sp-rebate-trigger, .sp-rebate-dock {
  --amount-light: #087357;
  --amount-dark: #5cdebb;
  --amount: var(--amount-light);
}
.dark :is(.sp-rebate-trigger, .sp-rebate-dock) { --amount: var(--amount-dark); }
:is(.sp-rebate-trigger, .sp-rebate-dock)[data-color="blue"] { --amount-light: #385ce0; --amount-dark: #9db1ff; }
:is(.sp-rebate-trigger, .sp-rebate-dock)[data-color="purple"] { --amount-light: #8542cb; --amount-dark: #cb9aef; }
:is(.sp-rebate-trigger, .sp-rebate-dock)[data-color="gold"] { --amount-light: #ac6400; --amount-dark: #ffb44b; }
.sp-rebate-dock {
  width: min(326px, 100vw - 32px);
  max-height: var(--reka-popover-content-available-height);
  overflow: auto;
  overscroll-behavior: contain;
  overflow-wrap: anywhere;
  color: var(--sp-ink);
  background: var(--sp-bg-surface);
  box-shadow: var(--sp-shadow-float);
}
@media (max-width: 1023px) {
  .sp-rebate-dock { width: min(360px, 100vw - 32px); }
}
@media (prefers-reduced-motion: reduce) {
  .sp-rebate-dock { animation: none; }
}
</style>

<style scoped>
.sp-rebate-trigger {
  position: relative;
  display: inline-grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  justify-content: center;
  gap: 7px;
  max-width: 100%;
  min-width: 0;
  min-height: 44px;
  padding: 0 6px;
  border-radius: 999px;
  color: var(--sp-ink-2);
  font-size: 13px;
  white-space: nowrap;
}
.sp-rebate-trigger:hover { color: var(--sp-ink); }
.rebate-line {
  grid-area: 1 / 1;
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-width: 0;
  font-variant-numeric: tabular-nums;
}
.rebate-line time, .rebate-amount {
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
}
.rebate-amount { flex-shrink: 0; color: var(--amount); font-size: 1.14em; max-width: 11ch; }
.rebate-line time { font-size: 12px; }
.rebate-line time::before { content: "·"; margin-right: 6px; }
@media (min-width: 1024px) {
  .sp-rebate-trigger {
    padding: 0 12px 0 10px;
    font-size: 14px;
    background: color-mix(in srgb, var(--sp-bg-surface) 96%, var(--sp-emerald));
    border: 1px solid var(--sp-line);
    box-shadow: var(--sp-shadow-pill);
  }
  .sp-rebate-trigger:has(time) { min-width: min(100%, 316px); }
  .rebate-line { gap: 8px; }
}
@media (max-width: 379px) {
  .rebate-line { gap: 4px; }
  .sp-rebate-trigger { font-size: 12px; }
  .rebate-line time { font-size: 11px; }
}
.dock-head {
  min-height: 58px;
  padding: 10px 14px 10px 20px;
  background:
    repeating-radial-gradient(ellipse 80px 70px at 89% 8%,transparent 0 10px,var(--sp-accent-soft) 11px 12px,transparent 12px 18px) right/40% 100% no-repeat,
    linear-gradient(110deg,var(--sp-accent-soft),transparent);
}
.dock-icon {
  display: grid;
  place-items: center;
  flex-shrink: 0;
  width: 32px;
  height: 32px;
  border-radius: 50%;
}
.dock-icon:enabled:hover { background: var(--sp-bg-hover); color: var(--sp-ink); }
.dock-icon:disabled { opacity: .36; cursor: default; }
.sp-rebate-invite {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0 12px 12px;
  width: calc(100% - 24px);
  background: var(--sp-accent-soft);
  padding: 10px;
  border-radius: 12px;
  text-align: left;
}
.sp-rebate-invite:hover { box-shadow: inset 0 0 0 1px var(--sp-accent-ring); }
@media (pointer: coarse) {
  .dock-icon { position: relative; }
  .dock-icon::after { content: ""; position: absolute; inset: -6px; }
}
@media (prefers-reduced-motion: no-preference) {
  .rebate-fade-enter-active, .rebate-fade-leave-active { transition: opacity .28s ease; }
  .rebate-fade-enter-from, .rebate-fade-leave-to { opacity: 0; }
}
</style>
