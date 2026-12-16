<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { onClickOutside, onKeyStroke, useEventListener, useMediaQuery } from '@vueuse/core'
import { ArrowLeft, ArrowRight, ChevronLeft, ChevronRight, Gift, Radio, ShieldCheck, X } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import RebateAvatar from '../../../components/RebateAvatar.vue'
import type { RebateBarFeed } from '../../../composables/useRebateBar'
import { useLocalized } from '../../../composables/useProduct'
import { useAppStore } from '../../../stores/app'
import { getImageUrl } from '../../../utils/image'
import { rebateAmount, rebateDockBatch, rebateDockView, rebateRelativeTime } from '../../../utils/rebateBar'
import { resolveBannerCopy, resolveBannerImagePath, resolveBannerLink, type StorefrontBannerItem } from '../../../utils/storefrontBanner'

const props = defineProps<{ feed: RebateBarFeed | null; invite?: StorefrontBannerItem }>()
const { t, locale } = useI18n()
const { getLocalizedText } = useLocalized()
const app = useAppStore()
const mobile = useMediaQuery('(max-width: 1023px)')
const trigger = useTemplateRef('trigger')
const panel = useTemplateRef('panel')
const closeButton = useTemplateRef('closeButton')
const open = ref(false)
const guide = ref(false)
const requested = ref(1)
const now = ref(app.getServerTime())
const view = computed(() => props.feed && rebateDockView(props.feed, requested.value))
const showGuide = computed(() => !!props.invite && (guide.value || !view.value))
const copy = computed(() => resolveBannerCopy(props.invite, getLocalizedText))
const image = computed(() => getImageUrl(resolveBannerImagePath(props.invite, mobile.value)))
const link = computed(() => resolveBannerLink(props.invite))

function close(restoreFocus = true) {
  if (!open.value) return
  open.value = false
  if (props.feed?.expanded) props.feed.toggle()
  if (restoreFocus) trigger.value?.focus({ preventScroll: true })
}

function toggle() {
  if (open.value) return close()
  requested.value = 1
  guide.value = !props.feed
  now.value = app.getServerTime()
  open.value = true
  void nextTick(() => closeButton.value?.focus({ preventScroll: true }))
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
onClickOutside(panel, () => close(false), { ignore: [trigger] })
useEventListener('focusin', (event) => {
  if (open.value && event.target instanceof Node && !panel.value?.contains(event.target) && !trigger.value?.contains(event.target)) {
    close(false)
  }
})
onKeyStroke('Escape', () => close())
</script>

<template>
  <Teleport to="#sp-rebate-anchor" :disabled="!mobile">
    <button
      ref="trigger"
      type="button"
      class="sp-rebate-trigger"
      :aria-expanded="open"
      :aria-label="t(invite ? 'home.rebate.dockTitle' : 'home.rebate.title')"
      aria-haspopup="dialog"
      :aria-controls="open ? 'sp-rebate-panel' : undefined"
      @click="toggle"
    >
      <span class="gift-icon"><Gift class="size-[18px]" aria-hidden="true" /></span>
      <span class="tab-name" :lang="locale">{{ t('home.rebate.short') }}</span>
      <ChevronRight class="tab-arrow size-4" aria-hidden="true" />
    </button>
  </Teleport>
  <Transition name="sp-rebate">
    <aside
      v-if="open"
      id="sp-rebate-panel"
      ref="panel"
      class="sp-rebate-dock"
      role="dialog"
      aria-labelledby="sp-rebate-title"
      :data-color="feed?.settings.color"
      :style="{ '--dock-radius': (feed?.settings.radius ?? 18) + 'px' }"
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
          @click="close()"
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
          @click="close(false)"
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
    </aside>
  </Transition>
</template>

<style scoped>
.sp-rebate-trigger, .sp-rebate-dock {
  position: fixed;
  top: clamp(98px, 15vh, 144px);
  left: 0;
  z-index: 45;
  color: var(--sp-ink);
  background: var(--sp-bg-surface);
  border: 1px solid var(--sp-line);
  border-left: none;
}
.sp-rebate-trigger {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 9px;
  width: clamp(36px, calc((100vw - 1120px) / 2 - 12px), 46px);
  padding: 12px 0 8px;
  border-color: var(--sp-accent-soft);
  border-radius: 0 16px 16px 0;
  color: var(--sp-accent);
  font-weight: 600;
  font-size: 14px;
  box-shadow: var(--sp-shadow-pill);
}
.gift-icon {
  display: grid;
  place-items: center;
  width: 28px;
  height: 28px;
  background: var(--sp-accent-soft);
  border-radius: 50%;
}
.tab-name { writing-mode: vertical-rl; letter-spacing: .15em; }
.tab-name:lang(en) { letter-spacing: .02em; }
.sp-rebate-trigger:hover { color: var(--sp-accent-hover); }
.sp-rebate-dock {
  --amount-light: #087357;
  --amount-dark: #5cdebb;
  --amount: var(--amount-light);
  z-index: 46;
  width: 326px;
  max-height: calc(100dvh - 172px);
  overflow: auto;
  overscroll-behavior: contain;
  overflow-wrap: anywhere;
  box-shadow: var(--sp-shadow-float);
}
/* This edge panel uses the saved radius instead of the global centered-dialog corners. */
#sp-rebate-panel { border-radius: 0 var(--dock-radius) var(--dock-radius) 0; }
:global(.dark .sp-rebate-dock) { --amount: var(--amount-dark); }
.sp-rebate-dock[data-color="blue"] { --amount-light: #385ce0; --amount-dark: #9db1ff; }
.sp-rebate-dock[data-color="purple"] { --amount-light: #8542cb; --amount-dark: #cb9aef; }
.sp-rebate-dock[data-color="gold"] { --amount-light: #ac6400; --amount-dark: #ffb44b; }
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
@media (max-width: 1023px) {
  .sp-rebate-trigger {
    position: relative;
    top: auto;
    flex-direction: row;
    width: auto;
    gap: 3px;
    padding: 0 8px;
    height: 32px;
    background: var(--sp-accent-soft);
    border: 0;
    border-radius: 999px;
    box-shadow: none;
    font-size: 12px;
  }
  .sp-rebate-trigger::after { content: ""; position: absolute; inset: -6px 0; }
  .gift-icon { background: none; width: 18px; }
  .tab-name { writing-mode: horizontal-tb; letter-spacing: 0; }
  .tab-arrow { transform: rotate(90deg); }
  [aria-expanded="true"] .tab-arrow { transform: rotate(-90deg); }
  .sp-rebate-dock {
    top: 78px;
    left: 16px;
    z-index: 51;
    width: min(360px, 100vw - 32px);
    max-height: calc(100dvh - 158px - env(safe-area-inset-bottom, 0px));
  }
  #sp-rebate-panel { border-radius: var(--dock-radius); }
}
@media (max-width: 420px) {
  .tab-name:lang(en) + .tab-arrow { display: none; }
}
@media (max-width: 367px) {
  .tab-name, .tab-arrow { display: none; }
}
@media (pointer: coarse) {
  .dock-icon { position: relative; }
  .dock-icon::after { content: ""; position: absolute; inset: -6px; }
}
@media (prefers-reduced-motion: no-preference) {
  .sp-rebate-enter-active, .sp-rebate-leave-active { transition: opacity .17s, transform .17s; }
  .sp-rebate-enter-from, .sp-rebate-leave-to { opacity: 0; transform: translateX(-24px); }
  @media (max-width: 1023px) {
    .sp-rebate-enter-from, .sp-rebate-leave-to { transform: translateY(-8px); }
  }
}
</style>
