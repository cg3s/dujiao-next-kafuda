<template>
  <div ref="container" class="min-w-0">
    <section
      class="rebate-bar border border-border bg-card text-foreground shadow-sm"
      :data-layout="feed.expanded ? 'list' : settings.style"
      :data-color="settings.color"
      :style="{ '--rebate-radius': settings.radius + 'px' }"
      :aria-label="t('home.rebate.title')"
    >
      <h2 class="flex items-center gap-2 text-sm font-bold sm:text-base">
        <span class="broadcast"><Radio class="size-5" aria-hidden="true" /></span>
        {{ t('home.rebate.title') }}
      </h2>
      <div v-if="canPlay || settings.show_more" class="actions flex items-center gap-2">
        <button
          v-if="canPlay"
          type="button"
          class="grid size-9 place-items-center rounded-full bg-secondary text-muted-foreground hover:text-foreground"
          :aria-label="t(paused ? 'home.rebate.resume' : 'home.rebate.pause')"
          @click="paused = !paused"
        >
          <component :is="paused ? Play : Pause" class="size-3.5 fill-current" aria-hidden="true" />
        </button>
        <button
          v-if="settings.show_more"
          type="button"
          class="flex min-h-10 items-center gap-1 text-xs font-medium whitespace-nowrap hover:underline sm:text-sm"
          :aria-expanded="feed.expanded"
          @click="feed.toggle"
        >
          {{ t(feed.expanded ? 'home.rebate.collapse' : 'home.rebate.all') }}
          <ChevronDown class="size-4" :class="{ 'rotate-180': feed.expanded }" aria-hidden="true" />
        </button>
      </div>
      <div
        class="viewport"
        :aria-busy="feed.loading"
        @pointerenter="hovered = $event.pointerType === 'mouse'"
        @pointerleave="hovered = false"
      >
        <Transition :name="settings.effect" :css="canPlay && reducedMotion !== 'reduce'">
          <ul :key="start" class="records">
            <li v-for="(row, i) in displayed" :key="i" class="record">
              <span class="alias">
                <svg
                  v-if="settings.show_avatar"
                  aria-hidden="true"
                  viewBox="0 0 32 32"
                  class="size-7 shrink-0 rounded-full"
                  :style="{ color: avatarColors[row.alias.charCodeAt(0) % avatarColors.length] }"
                >
                  <circle cx="16" cy="16" r="16" fill="currentColor" fill-opacity=".21" />
                  <path d="M6 17Q6 6 16 6T26 17V27H6Z" fill="currentColor" />
                  <path d="M3 27Q16 18 29 27V32H3Z" fill="currentColor" />
                  <path d="M3 27Q16 18 29 27V32H3Z" fill="#12224b" fill-opacity=".27" />
                  <path d="M12 15v1m8-1v1m-6 3q2 2 4 0" stroke="#12224b" stroke-width="2" stroke-linecap="round" fill="none" />
                </svg>
                <span>{{ t('home.rebate.alias', { alias: row.alias }) }}</span>
              </span>
              <span class="earning">
                <span class="label text-muted-foreground">{{ t('home.rebate.earned') }}</span>
                <strong>{{ rebateAmount(row, locale) }}</strong>
              </span>
              <time v-if="row.confirmed_at" :datetime="row.confirmed_at" class="text-xs text-muted-foreground">
                {{ rebateRelativeTime(row.confirmed_at, now, locale) }}
              </time>
            </li>
          </ul>
        </Transition>
      </div>
      <footer v-if="feed.expanded" class="flex flex-wrap items-center justify-between gap-2 border-t border-border pt-3">
        <p class="text-xs text-muted-foreground">{{ t('home.rebate.notice') }}</p>
        <PaginationNav
          compact
          class="!mt-0"
          :current-page="feed.page"
          :total-pages="feed.pages"
          :loading="feed.loading"
          :scroll-top="false"
          @change-page="feed.changePage"
        />
      </footer>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, useTemplateRef, watch, watchEffect } from 'vue'
import { useDocumentVisibility, useElementSize, useElementVisibility, usePreferredReducedMotion } from '@vueuse/core'
import { ChevronDown, Pause, Play, Radio } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import type { RebateBarFeed } from '../composables/useRebateBar'
import { useAppStore } from '../stores/app'
import { rebateAmount, rebateGroup, rebateGroupSize, rebateRelativeTime } from '../utils/rebateBar'
import PaginationNav from './PaginationNav.vue'

const props = defineProps<{ feed: RebateBarFeed }>()
const { t, locale } = useI18n()
const app = useAppStore()
const container = useTemplateRef('container')
const { width } = useElementSize(container)
const visible = useElementVisibility(container)
const documentState = useDocumentVisibility()
const reducedMotion = usePreferredReducedMotion()
const paused = ref(reducedMotion.value === 'reduce')
const hovered = ref(false)
const start = ref(0)
const settings = computed(() => props.feed.settings)
const size = computed(() => rebateGroupSize(settings.value.style, width.value))
const canPlay = computed(() => !props.feed.expanded && props.feed.items.length > size.value && settings.value.effect !== 'none')
const displayed = computed(() => props.feed.expanded ? props.feed.items : rebateGroup(props.feed.items, start.value, size.value))
const avatarColors = ['#818cf8', '#46c9ab', '#ffae63', '#b088f2', '#68bafa', '#ff849e']
const now = ref(app.getServerTime())

watch(reducedMotion, (mode) => { paused.value = mode === 'reduce' })
watch([size, () => props.feed.expanded, () => props.feed.items], () => {
  start.value = 0
  now.value = app.getServerTime()
})
watchEffect((onCleanup) => {
  if (!canPlay.value || paused.value || hovered.value || !visible.value || documentState.value !== 'visible') return
  const timer = setInterval(() => {
    start.value = (start.value + size.value) % props.feed.items.length
  }, settings.value.interval_ms)
  onCleanup(() => clearInterval(timer))
})
</script>

<style scoped>
.rebate-bar {
  --accent-light: #00805f;
  --accent-dark: #54e1b8;
  --rebate: var(--accent-light);
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  align-items: center;
  gap: 10px;
  padding: 12px clamp(14px, 2vw, 24px);
  border-radius: var(--rebate-radius);
  font-variant-numeric: tabular-nums;
}
:global(.dark .rebate-bar) { --rebate: var(--accent-dark); }
.rebate-bar[data-color="blue"] { --accent-light: #385ce0; --accent-dark: #9db1ff; }
.rebate-bar[data-color="purple"] { --accent-light: #8542cb; --accent-dark: #cb9aef; }
.rebate-bar[data-color="gold"] { --accent-light: #ac6400; --accent-dark: #ffb44b; }
.broadcast {
  display: grid;
  place-items: center;
  color: var(--rebate);
  background: color-mix(in srgb, var(--rebate) 11%, transparent);
  border-radius: 50%;
  width: 32px;
  height: 32px;
  flex: none;
}
.actions { grid-column: 2; grid-row: 1; }
.viewport, footer { grid-column: 1 / -1; }
.viewport { position: relative; min-width: 0; overflow: hidden; }
.records { display: flex; gap: 10px; }
.record {
  flex: 1 1 0;
  min-width: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px 12px;
  font-size: 14px;
  line-height: 1.5;
}
.alias, .earning { display: flex; gap: 7px; align-items: center; }
.alias { font-weight: 600; white-space: nowrap; }
.earning { flex-wrap: wrap; }
.earning strong { color: var(--rebate); font-size: 17px; letter-spacing: -.025em; overflow-wrap: anywhere; }
time { margin-left: auto; }
[data-layout="cards"] .record {
  padding: 13px 16px;
  gap: 10px;
  background-color: color-mix(in srgb, var(--rebate) 5%, transparent);
  border: 1px solid color-mix(in srgb, var(--rebate) 18%, transparent);
  border-radius: calc(var(--rebate-radius) * .72);
}
[data-layout="cards"] .earning {
  order: 3;
  width: 100%;
  justify-content: space-between;
}
[data-layout="cards"] strong { font-size: 20px; }
[data-layout="list"] .records { display: block; }
[data-layout="list"] .record { padding: 11px 0; border-top: 1px solid var(--ui-border); }
[data-layout="list"] .earning { order: 3; margin-left: auto; justify-content: end; }
[data-layout="list"] time { margin: 0; }
[data-layout="list"] .label { display: none; }
@media (min-width: 700px) {
  [data-layout="strip"] {
    grid-template-columns: auto minmax(0, 1fr) auto;
    min-height: 74px;
    gap: 20px;
  }
  [data-layout="strip"] .actions { grid-column: 3; }
  [data-layout="strip"] .viewport { grid-column: 2; grid-row: 1; }
  [data-layout="strip"] .record { justify-content: center; border-left: 1px solid var(--ui-border); }
  [data-layout="strip"] time { margin-left: 0; }
}
@media (max-width: 699px) {
  .record { font-size: 13px; gap: 5px 8px; }
  .broadcast { width: 26px; height: 26px; }
  .earning strong { font-size: 16px; }
  .alias, .earning { gap: 5px; }
}
@media (max-width: 390px) {
  .rebate-bar { padding: 10px 12px 13px; gap: 8px; }
  .actions { gap: 4px; }
}
@media (max-width: 360px) {
  [data-layout="strip"] .label { display: none; }
}
.up-enter-active, .left-enter-active, .fade-enter-active,
.up-leave-active, .left-leave-active, .fade-leave-active {
  transition: transform .48s ease, opacity .4s ease;
}
.up-leave-active, .left-leave-active, .fade-leave-active { position: absolute; inset: 0; }
.up-enter-from { transform: translateY(105%); }
.up-leave-to { transform: translateY(-105%); }
.left-enter-from { transform: translateX(105%); }
.left-leave-to { transform: translateX(-105%); }
.fade-enter-from, .fade-leave-to { opacity: 0; }
</style>
