<script setup lang="ts">
import { computed, ref, watch, watchEffect } from 'vue'
import { useDocumentVisibility, useElementSize, usePreferredReducedMotion } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import {
  ArrowLeft, ArrowRight, ChevronDown, ChevronLeft, ChevronRight, Gift, Menu, Monitor, Moon,
  Pause, Play, Radio, ReceiptText, ShieldCheck, Smartphone, Sparkles, Sun, Ticket, Wallet, X,
} from 'lucide-vue-next'
import type { AffiliateRebateBarSetting, AffiliateRebateCopy } from '@/api/admin'
import { useSiteBrandStore } from '@/stores/siteBrand'
import { getImageUrl, isRebateInviteImage } from '@/utils/image'
import { Button } from '@/components/ui/button'
import AffiliatePreviewAvatar from './AffiliatePreviewAvatar.vue'

const props = defineProps<{
  settings: AffiliateRebateBarSetting
  pageLabel?: string
  language: 'zh-CN' | 'zh-TW' | 'en-US'
  section?: 'display' | 'copy' | 'invite'
}>()
const { t } = useI18n()
const label = (key: string) => t('admin.rebateBar.' + key)
const localized = (key: string, params: Record<string, string | number> = {}) =>
  t('admin.rebateBar.' + key, params, { locale: props.language })
const spotlight = computed(() => props.settings.spotlight)
const mode = computed(() => spotlight.value.mode)
const inline = computed(() => mode.value === 'inline')
const activity = computed(() => mode.value === 'activity')
const simulateEmpty = ref(false)
const copy = (key: keyof AffiliateRebateCopy) =>
  spotlight.value.copy[props.language]?.[key]?.trim() || localized('defaults.' + key)
const activityTitle = computed(() => spotlight.value.copy[props.language]?.title?.trim()
  || localized(spotlight.value.invite_enabled ? 'activityTitle' : 'defaults.title'))
const money = computed(() => new Intl.NumberFormat(props.language, { style: 'currency', currency: 'CNY' }))
const imageFailed = ref(false)
const inviteImage = computed(() => {
  const src = spotlight.value.invite_image
  return isRebateInviteImage(src) ? getImageUrl(src) : ''
})
watch(inviteImage, () => { imageFailed.value = false })

const brand = useSiteBrandStore()
const screen = ref<HTMLElement>()
const { width } = useElementSize(screen)
const visibility = useDocumentVisibility()
const motion = usePreferredReducedMotion()
const phone = ref(false)
const dark = ref(document.documentElement.classList.contains('dark'))
const expanded = ref(false)
const guide = ref(false)
const pathShown = ref(false)
const paused = ref(motion.value === 'reduce')
const hovered = ref(false)
const focused = ref(false)
const start = ref(0)
const page = ref(1)

// Keep all preview records local. Even a 12-entry page should have a second page.
const examples = [
  { code: 'XJNZ', amount: 10.45, minutes: 2 }, { code: 'UV72', amount: 2.19, minutes: 5 },
  { code: 'MA6K', amount: 6.80, minutes: 11 }, { code: 'R6V4', amount: 12.8, minutes: 17 },
  { code: 'B3P6', amount: 2.56, minutes: 28 }, { code: 'H5N7', amount: 1.28, minutes: 44 },
  { code: 'WE24', amount: 2.30, minutes: 48 }, { code: 'DA5H', amount: 3.48, minutes: 49 },
  { code: 'PH6Z', amount: 1.28, minutes: 50 }, { code: 'NW5L', amount: 6.88, minutes: 51 },
  { code: 'AM36', amount: 5.12, minutes: 52 }, { code: 'TL7D', amount: 3.84, minutes: 53 },
  { code: 'GJ52', amount: 1.28, minutes: 54 }, { code: 'FK3R', amount: 5.60, minutes: 55 },
  { code: 'YZN4', amount: 3.84, minutes: 57 }, { code: 'L7MC', amount: 2.56, minutes: 58 },
]
const samples = computed(() => {
  const base = activity.value
    ? [{ code: 'SHPX', amount: 6.29, minutes: 2 }, ...examples.slice(1)]
    : examples
  const limit = Math.max(1, Math.round(Number(props.settings.max_items) || 10))
  return base.slice(0, limit)
})
const count = computed(() => {
  if (!inline.value) return 1
  if (props.settings.style === 'list') return 3
  if (phone.value) return 1
  // The desktop mockup is a scaled-down rendering of the storefront.
  if (props.settings.style === 'cards') return width.value >= 680 ? 3 : width.value >= 435 ? 2 : 1
  return width.value >= 570 ? 2 : 1
})
const pageSize = computed(() => inline.value ? 12 : spotlight.value.page_size)
const pageCount = computed(() => Math.ceil(samples.value.length / pageSize.value))
const summary = computed(() => samples.value[start.value]!)
const rows = computed(() => {
  if (expanded.value) return samples.value.slice((page.value - 1) * pageSize.value, page.value * pageSize.value)
  return Array.from({ length: count.value }, (_, i) => samples.value[(start.value + i) % samples.value.length]!)
})
const canRotate = computed(() => inline.value
  ? props.settings.effect !== 'none'
  : (mode.value === 'stage' || activity.value && !simulateEmpty.value) && spotlight.value.rotate)

function setExpanded(open: boolean, invite = false) {
  expanded.value = open
  guide.value = open && invite
  pathShown.value = false
  page.value = 1
}

watch(mode, () => { simulateEmpty.value = false })
watch([mode, simulateEmpty, () => props.settings.enabled, () => props.section, () => spotlight.value.invite_enabled], () => {
  const invite = props.section === 'invite' && spotlight.value.invite_enabled
  setExpanded(props.settings.enabled && !inline.value && !simulateEmpty.value && (props.section === 'copy' || invite), invite)
}, { immediate: true })
// Bring the part being edited into view without switching away from the language the operator selected.
watch(() => ({ language: props.language, ...spotlight.value.copy[props.language] }), (current, prior) => {
  if (current.language !== prior.language || !props.settings.enabled || inline.value || simulateEmpty.value || !spotlight.value.invite_enabled || props.section !== 'invite') return
  if (current.share !== prior.share || current.how !== prior.how) setExpanded(true)
  else if (current.guide !== prior.guide || current.description !== prior.description || current.go !== prior.go) setExpanded(true, true)
})
watch([() => props.settings.show_more, pageSize], () => {
  page.value = 1
  if (inline.value && !props.settings.show_more) setExpanded(false)
})
watch(() => props.settings.max_items, () => {
  page.value = 1
  if (start.value >= samples.value.length) start.value = 0
})
watch([mode, count, canRotate, () => props.settings.enabled], () => {
  start.value = 0
  hovered.value = focused.value = false
})
watch(motion, value => { paused.value = value === 'reduce' })
watchEffect(onCleanup => {
  if (!props.settings.enabled || !canRotate.value || paused.value || hovered.value || focused.value ||
    expanded.value || visibility.value === 'hidden') return
  const timer = window.setInterval(() => {
    start.value = (start.value + count.value) % samples.value.length
  }, inline.value ? props.settings.interval_ms : spotlight.value.interval_ms)
  onCleanup(() => window.clearInterval(timer))
})
</script>

<template>
  <section class="@container min-w-0 overflow-hidden rounded-xl border bg-card shadow-sm">
    <div class="flex min-h-14 flex-wrap items-center justify-between gap-2 border-b px-4 py-2">
      <div class="flex items-center gap-2">
        <h2 class="font-semibold">{{ pageLabel }} {{ label('preview') }}</h2>
        <span class="rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">{{ label('sample') }}</span>
      </div>
      <div class="flex items-center gap-2">
        <Button v-if="activity && settings.enabled" type="button" size="xs" :variant="simulateEmpty ? 'secondary' : 'outline'"
          :aria-pressed="simulateEmpty" @click="simulateEmpty = !simulateEmpty">{{ label('previewEmpty') }}</Button>
        <div class="flex gap-1 rounded-lg bg-muted p-1">
          <Button v-for="mode in ['desktop', 'phone']" :key="mode" size="xs" variant="ghost"
            :aria-label="label(mode)" :aria-pressed="phone === (mode === 'phone')"
            class="aria-pressed:bg-background aria-pressed:shadow-sm" @click="phone = mode === 'phone'">
            <component :is="mode === 'phone' ? Smartphone : Monitor" /><span class="hidden @lg:inline">{{ label(mode) }}</span>
          </Button>
        </div>
        <Button size="icon-sm" variant="outline" :aria-label="label('theme')" :aria-pressed="dark" @click="dark = !dark">
          <Sun v-if="dark" /><Moon v-else />
        </Button>
      </div>
    </div>
    <div class="canvas border-b p-3 @lg:p-5" @click.self="setExpanded(false)">
      <div v-if="!settings.enabled" class="mb-3 text-center text-xs text-muted-foreground">{{ label('previewOff') }}</div>
      <div ref="screen" class="screen mx-auto shadow-sm" :class="{ phone, night: dark, 'site-logo-dark-surface': dark }"
        :data-mode="mode" :data-color="settings.color" :lang="language" :style="{ '--round': settings.radius + 'px' }"
        @keydown.esc="setExpanded(false)">
        <div class="page">
          <header class="flex items-center justify-between gap-2 py-4">
            <div class="flex min-w-0 items-center gap-1">
              <img v-if="brand.logo" :src="brand.logo" alt="" class="max-h-5 min-w-0 max-w-24 object-contain"
                :class="{ 'site-logo-adaptive': dark && brand.adaptLogoDark }" />
              <b v-if="!brand.logo || brand.showSiteName" class="truncate text-sm">{{ brand.name || t('admin.brand') }}</b>
            </div>
            <button v-if="settings.enabled && mode === 'side' && phone" type="button" class="side-link"
              :aria-expanded="expanded" @click="setExpanded(!expanded)">
              <Gift :size="14" />{{ localized('previewShort') }}<ChevronDown :size="13" :class="{ 'rotate-180': expanded }" />
            </button>
            <div class="flex gap-2"><Ticket :size="15" /><ReceiptText :size="15" /><Menu :size="15" /></div>
          </header>
          <div v-if="settings.enabled && inline" class="feed" :data-position="settings.position"
            :data-style="expanded ? 'list' : settings.style" :data-color="settings.color">
            <strong class="flex min-w-0 items-center gap-1.5">
              <Radio class="broadcast size-6 shrink-0 rounded-full p-1" />{{ copy('title') }}
            </strong>
            <div class="relative min-w-0 overflow-hidden" @mouseenter="hovered = true" @mouseleave="hovered = false">
              <Transition :name="settings.effect" :css="canRotate && !expanded && motion !== 'reduce'">
                <div :key="start" class="entries">
                  <div v-for="row in rows" :key="row.code" class="entry">
                    <div class="flex items-center gap-1.5 font-semibold">
                      <AffiliatePreviewAvatar v-if="settings.show_avatar" :alias="row.code" class="size-6" />
                      {{ row.code }}
                    </div>
                    <span class="reward"><span>{{ copy('earned') }}</span><b>{{ money.format(row.amount) }}</b></span>
                    <time v-if="settings.show_time">{{ localized('ago', { n: row.minutes }) }}</time>
                  </div>
                </div>
              </Transition>
            </div>
            <div class="controls flex items-center justify-end gap-1">
              <button v-if="canRotate && !expanded" type="button" class="p-1.5"
                :aria-label="localized(paused ? 'play' : 'pause')" @click="paused = !paused">
                <Play v-if="paused" :size="13" /><Pause v-else :size="13" />
              </button>
              <button v-if="settings.show_more" type="button" class="flex items-center gap-0.5 py-1"
                :aria-expanded="expanded" @click="setExpanded(!expanded); start = 0">
                {{ localized(expanded ? 'collapse' : 'show_more') }}<ChevronDown :size="13" :class="{ 'rotate-180': expanded }" />
              </button>
            </div>
            <footer v-if="expanded" class="flex items-center justify-end gap-2">
              <button type="button" class="dock-icon" :disabled="page === 1" :aria-label="t('admin.common.prevPage')" @click="page--"><ChevronLeft :size="15" /></button>
              <span aria-live="polite">{{ page }} / {{ pageCount }}</span>
              <button type="button" class="dock-icon" :disabled="page === pageCount" :aria-label="t('admin.common.nextPage')" @click="page++"><ChevronRight :size="15" /></button>
            </footer>
          </div>

          <div v-if="settings.enabled && activity" class="activity-slot">
            <p v-if="simulateEmpty && !spotlight.invite_enabled" class="text-center">{{ label('activityHidden') }}</p>
            <button v-else type="button" class="activity-card" :aria-expanded="simulateEmpty ? pathShown : expanded"
              @click="simulateEmpty ? (pathShown = !pathShown) : setExpanded(!expanded)"
              @mouseenter="hovered = true" @mouseleave="hovered = false" @focus="focused = true" @blur="focused = false">
              <span class="activity-icon"><Wallet :size="18" aria-hidden="true" /></span>
              <span class="min-w-0 flex-1">
                <b class="block truncate text-sm" :title="activityTitle">{{ activityTitle }}</b>
                <span v-if="simulateEmpty" class="block truncate">{{ copy('share') }}</span>
                <span v-else class="relative grid overflow-hidden">
                  <Transition name="fade" :css="canRotate && motion !== 'reduce'">
                    <span :key="summary.code" class="flex min-w-0 items-center gap-1 whitespace-nowrap">
                      <span class="truncate">{{ summary.code }} {{ copy('earned') }}</span>
                      <strong>{{ money.format(summary.amount) }}</strong>
                    </span>
                  </Transition>
                </span>
              </span>
              <ChevronRight :size="15" class="shrink-0" aria-hidden="true" />
            </button>
            <code v-if="simulateEmpty && pathShown && spotlight.invite_enabled">{{ spotlight.invite_path }}</code>
          </div>
          <div class="stage">
            <button v-if="settings.enabled && mode === 'stage'" type="button" class="summary"
              :aria-expanded="expanded" @click="setExpanded(!expanded)"
              @mouseenter="hovered = true" @mouseleave="hovered = false" @focus="focused = true" @blur="focused = false">
              <Transition name="fade" :css="canRotate && motion !== 'reduce'">
                <span :key="summary.code" class="summary-row">
                  <AffiliatePreviewAvatar v-if="settings.show_avatar" :alias="summary.code" class="size-5" />
                  <b>{{ summary.code }}</b>
                  <span class="truncate" :title="copy('earned')">{{ copy('earned') }}</span>
                  <strong>{{ money.format(summary.amount) }}</strong>
                  <time v-if="settings.show_time">{{ localized('ago', { n: summary.minutes }) }}</time>
                </span>
              </Transition>
              <ChevronRight :size="14" />
            </button>
            <button v-if="settings.enabled && mode === 'side' && !phone" type="button" class="side-link"
              :aria-expanded="expanded" @click="setExpanded(!expanded)">
              <Gift :size="16" />{{ localized('previewShort') }}<ChevronRight :size="14" />
            </button>
            <div class="gallery" @click="setExpanded(false)">
              <div class="product relative isolate mx-auto flex -rotate-2 flex-col justify-between overflow-hidden text-white">
                <svg aria-hidden="true" viewBox="0 0 100 100" class="absolute -right-[9%] -z-10 h-full w-2/3 opacity-10">
                  <path v-for="n in 6" :key="n" d="M39 69V30L57 20C77 9 94 31 85 47" :transform="'rotate('+(n*60)+' 50 50)'"
                    fill="none" stroke="currentColor" stroke-width="5.5" />
                </svg>
                <Sparkles class="size-6" />
                <div class="flex flex-wrap items-end justify-between gap-1">
                  <div><b class="text-sm">{{ localized('product') }}</b><strong class="block text-3xl tracking-tight">{{ localized('plan') }}</strong></div>
                  <b class="text-sm">{{ localized('price', { amount: money.format(128) }) }}</b>
                </div>
              </div>
            </div>

            <section v-if="settings.enabled && !inline && expanded" class="dock" :aria-label="copy(guide ? 'guide' : 'title')">
              <header class="flex items-center gap-2">
                <component :is="guide ? Gift : Radio" class="badge" />
                <h3 class="text-sm font-semibold">{{ copy(guide ? 'guide' : 'title') }}</h3>
                <button type="button" class="dock-icon ml-auto" :aria-label="t('admin.common.close')" @click="setExpanded(false)"><X :size="15" /></button>
              </header>
              <template v-if="!guide">
                <div class="dock-body">
                  <div v-for="row in rows" :key="row.code" class="entry">
                    <AffiliatePreviewAvatar v-if="settings.show_avatar" :alias="row.code" class="size-7" />
                    <div>
                      <b class="text-xs">{{ localized('previewAlias', { alias: row.code }) }}</b>
                      <time v-if="settings.show_time" class="block">{{ localized('ago', { n: row.minutes }) }}</time>
                    </div>
                    <strong class="ml-auto text-base">+{{ money.format(row.amount) }}</strong>
                  </div>
                </div>
                <footer class="flex flex-wrap items-center justify-between gap-1">
                  <span class="flex min-w-0 flex-1 items-center gap-1"><ShieldCheck :size="14" class="shrink-0" />{{ copy('anonymous') }}</span>
                  <div v-if="settings.show_more && pageCount > 1" class="flex items-center gap-1">
                    <button type="button" class="dock-icon" :disabled="page === 1" :aria-label="t('admin.common.prevPage')" @click="page--"><ChevronLeft :size="15" /></button>
                    <span aria-live="polite">{{ page }} / {{ pageCount }}</span>
                    <button type="button" class="dock-icon" :disabled="page === pageCount" :aria-label="t('admin.common.nextPage')" @click="page++"><ChevronRight :size="15" /></button>
                  </div>
                </footer>
              </template>
              <div v-if="spotlight.invite_enabled" class="invitation" :class="{ guide }">
                <button type="button" class="invite-link" :aria-expanded="guide" @click="guide = !guide; pathShown = false">
                  <img v-if="inviteImage && !imageFailed" :src="inviteImage" alt="" class="size-8 shrink-0 object-contain" @error="imageFailed = true" />
                  <Gift v-else class="shrink-0" :size="20" />
                  <span class="min-w-0 grow">
                    <b class="block text-xs">{{ copy('invite') }}</b>
                    <span v-if="!guide">{{ copy('share') }}</span>
                  </span>
                  <strong v-if="!guide" class="flex max-w-[38%] items-center">{{ copy('how') }}<ChevronRight class="shrink-0" :size="13" /></strong>
                </button>
                <template v-if="guide">
                  <p class="my-3 whitespace-pre-line text-xs leading-relaxed">{{ copy('description') }}</p>
                  <button type="button" class="go" :aria-expanded="pathShown" @click="pathShown = !pathShown">
                    {{ copy('go') }}<ArrowRight :size="15" class="shrink-0" />
                  </button>
                  <code v-if="pathShown" class="mt-1 block text-center">{{ spotlight.invite_path }}</code>
                  <button type="button" class="mx-auto mt-1 flex items-center gap-1 p-1.5" @click="guide = false; pathShown = false">
                    <ArrowLeft :size="13" />{{ localized('previewBack') }}
                  </button>
                </template>
              </div>
            </section>
          </div>
        </div>
      </div>
    </div>
    <p class="flex items-center gap-2 p-4 text-xs leading-relaxed text-muted-foreground">
      <ShieldCheck class="size-4 shrink-0 text-emerald-600" />{{ label('privacy') }}
    </p>
  </section>
</template>

<style scoped>
.canvas { background: radial-gradient(hsl(var(--border)) 1px, transparent 1px) center / 12px 12px hsl(var(--muted) / .35); }
.screen {
  container-type: inline-size;
  --bg: #f7f8fa; --ink: #191b24; --dim: #60697b; --fill: #fff; --line: #e6e8ef;
  --soft: #eef2ff; --link: #335fde; --accent: #087357;
  color: var(--ink); background: var(--bg); border: 1px solid var(--line); border-radius: 14px;
  tab-size: 2; font-variant-numeric: tabular-nums;
}
.screen.night { --bg: #0e1016; --ink: #f6f7fe; --dim: #a5adc0; --fill: #191c24; --line: #2c303e; --soft: #212b40; --link: #96b4ff; --accent: #51d8ae; }
.screen.phone { max-width: 342px; border: 5px solid #303341; border-radius: 26px; }
.screen[data-color=blue] { --accent: #385ce0; }
.screen[data-color=purple] { --accent: #8542cb; }
.screen[data-color=gold] { --accent: #ac6400; }
.night[data-color=blue] { --accent: #9db1ff; }
.night[data-color=purple] { --accent: #cb9aef; }
.night[data-color=gold] { --accent: #ffb44b; }
.screen button:not(:disabled) { cursor: pointer; }
.page { display: flex; flex-direction: column; padding: 0 3cqw 18px; font-size: 11px; overflow-wrap: anywhere; }
.activity-slot { margin-bottom: 12px; color: var(--dim); }
.activity-card {
  --tint: #079669;
  display: flex; align-items: center; gap: 10px; text-align: left; width: min(100%, 275px); padding: 12px;
  border-radius: 14px; border: 1px solid color-mix(in srgb, var(--tint) 17%, var(--fill));
  background: linear-gradient(110deg, color-mix(in srgb, var(--tint) 7%, var(--fill)), color-mix(in srgb, var(--tint) 4%, var(--fill)));
}
.activity-card:hover, .activity-card[aria-expanded=true] { border-color: color-mix(in srgb, var(--tint) 48%, var(--fill)); }
.activity-card b { color: var(--ink); }
.activity-card strong { color: #087357; }
.night .activity-card strong { color: #51d8ae; }
.activity-icon {
  display: grid; place-items: center; width: 34px; height: 34px; flex-shrink: 0; border-radius: 11px;
  background: linear-gradient(145deg, #65ce9a, var(--tint) 90%); color: white; box-shadow: inset 0 1px 1px #fff5, 0 3px 7px #07966926;
}
.activity-slot code { display: block; margin-top: 5px; }
.stage {
  position: relative; isolation: isolate; display: grid; grid-template-columns: minmax(0,1fr);
  justify-items: center; border-radius: 18px;
}
.stage::before {
  content: ''; position: absolute; inset: 0; z-index: -1; border-radius: inherit;
  background: radial-gradient(circle at 8% 8%, #24a57820, transparent 60%),
    radial-gradient(circle at 95% 97%, #567ce218, transparent 55%), var(--bg);
  box-shadow: inset 0 0 0 1px var(--line);
}
.gallery {
  grid-area: 2 / 1; position: relative; display: grid; align-items: center; isolation: isolate;
  width: 100%; min-height: 274px; padding: 40px 0 54px; overflow: hidden; border-radius: inherit;
}
.gallery::before {
  content: ''; z-index: -1; position: absolute; top: 6%; left: 6%; width: 88%; height: 78%;
  transform: rotate(-17deg); border-radius: 50%; border: 1px solid #21ab7b29; outline: 1px dashed #21ab7b31;
  outline-offset: 14px; box-shadow: 0 0 36px #1683610c;
}
.product {
  width: min(64cqw,340px); padding: max(16px,3cqw); aspect-ratio: 1.586; border-radius: 6% / 10%;
  background: repeating-linear-gradient(110deg,#ffffff05 0 1px,transparent 1px 3px), linear-gradient(125deg,#415b4d,#101e19 85%);
  box-shadow: inset 0 0 0 1px #ffffff27, 0 18px 35px -8px #071c184d;
}
.phone .product { width: 79cqw; }
.summary, .side-link {
  display: flex; align-items: center; justify-content: center; gap: 5px;
  color: var(--dim); background: var(--fill); border: 1px solid var(--line); border-radius: 99px;
  box-shadow: 0 2px 10px #0b162011; font-size: 12px;
}
.summary { grid-area: 1 / 1; margin-top: 22px; padding: 8px 11px; max-width: 94%; display: grid; grid-template-columns: minmax(0,1fr) auto; }
.summary-row { grid-area: 1 / 1; min-width: 0; display: flex; align-items: center; gap: 6px; }
.summary-row b { color: var(--ink); }
.summary-row time { font-size: 11px; white-space: nowrap; }
.summary-row strong, .dock-body strong { color: var(--accent); white-space: nowrap; font-size: 14px; }
.phone .summary { background: transparent; margin-top: 0; padding-inline: 3px; border: 0; box-shadow: none; max-width: 100%; }
.phone .stage:has(.summary)::before { top: 40px; }
.side-link { font-weight: 600; color: var(--link); padding: 5px 8px; background: var(--soft); flex: none; }
.stage .side-link {
  position: absolute; top: 16px; left: -3cqw; z-index: 1; gap: 8px; writing-mode: vertical-rl;
  border-radius: 0 12px 12px 0; padding-block: 8px; padding-inline: 12px; background: var(--fill);
}
.dock {
  position: relative; z-index: 2; grid-area: 2 / 1; align-self: start;
  margin: 7px auto 12px; width: min(308px, 96%); overflow: hidden;
  background: var(--fill); border-radius: var(--round); border: 1px solid var(--line);
  box-shadow: 0 12px 30px #14243b2b, 0 1px 4px #11182712;
}
.screen[data-mode=side]:not(.phone) .dock { margin: 16px auto 12px calc(38px - 3cqw); width: min(308px, 100% - 38px + 3cqw); }
.dock header {
  min-height: 46px; padding: 6px 10px 6px 14px;
  background: repeating-radial-gradient(ellipse at 86% 6%,transparent 0 9px,var(--soft) 10px 11px,transparent 12px 16px) right / 40% 100% no-repeat,
    linear-gradient(107deg, var(--soft),transparent);
}
.badge, .dock-icon { padding: 6px; height: 28px; width: 28px; flex-shrink: 0; border-radius: 50%; background: var(--fill); }
.badge { color: var(--link); box-shadow: 0 2px 6px #1118270f; }
.dock-icon:enabled:hover { background: var(--soft); color: var(--link); }
.dock-icon:disabled { opacity: .35; }
.dock-body { max-height: 290px; overflow-y: auto; overscroll-behavior: contain; }
.dock-body .entry { min-height: 48px; margin-inline: 14px; gap: 8px; padding-block: 6px; border-bottom: 1px solid var(--line); }
.dock footer { padding: 6px 7px 6px 14px; color: var(--dim); min-height: 37px; }
.invitation { margin: 0 10px 10px; }
.invite-link, .go { display: flex; justify-content: center; align-items: center; gap: 7px; width: 100%; padding: 10px; border-radius: 11px; }
.invite-link { text-align: left; background: var(--soft); color: var(--dim); }
.invite-link b { color: var(--ink); }
.invite-link strong, .invite-link svg { color: var(--link); }
.invite-link:hover { box-shadow: inset 0 0 0 1px var(--link); }
.guide { margin: 12px 15px 8px; }
.guide .invite-link { background: transparent; padding: 4px; }
.guide p, .guide code { color: var(--dim); }
.go { background: var(--link); color: var(--fill); font-size: 13px; font-weight: 600; }
.feed { display: grid; grid-template-columns: auto minmax(0,1fr) auto; gap: 8px; align-items: center; background: var(--fill); border: 1px solid var(--line); border-radius: var(--round); padding: 11px 12px; }
.feed[data-position=above], .feed[data-position=middle] { margin-bottom: 12px; }
.feed[data-position=below] { order: 1; margin-top: 12px; }
.feed footer { grid-column: 1 / -1; color: var(--dim); }
.broadcast { background: color-mix(in srgb, var(--accent) 10%, var(--fill)); color: var(--accent); }
.feed > strong { font-size: 12px; max-width: 22cqw; }
.entries { display: flex; justify-content: space-evenly; gap: 7px; }
.entry { display: flex; min-width: 0; align-items: center; gap: 6px; }
.entries .entry { flex-wrap: wrap; }
.reward { display: flex; align-items: center; gap: 4px; min-width: 0; color: var(--dim); }
.reward b { color: var(--accent); font-size: 14px; white-space: nowrap; }
time, .controls { color: var(--dim); }
.controls button:hover { color: var(--accent); }
.feed[data-style=list] .reward span { display: none; }
.feed[data-style=strip] .entry { flex: 1; }
.feed[data-style=strip] .reward span { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
.feed:not([data-style=strip]) { grid-template-columns: 1fr auto; }
.feed:not([data-style=strip]) > strong { max-width: none; }
.feed:not([data-style=strip]) > div:first-of-type { grid-area: 2 / 1 / auto / -1; }
.feed[data-style=cards] .entry { flex: 1; display: grid; grid-template-columns: 1fr auto; gap: 6px; padding: 10px; border-radius: calc(var(--round) * .67); background: color-mix(in srgb, var(--accent) 6%, var(--fill)); border: 1px solid color-mix(in srgb, var(--accent) 18%, var(--fill)); }
.feed[data-style=cards] .reward { grid-area: 2 / 1 / auto / -1; justify-content: space-between; }
.feed[data-style=cards] .reward b { font-size: 17px; }
.feed[data-style=list] .entries { display: grid; grid-template-columns: 1fr; gap: 0; }
.feed[data-style=list] .entry { border-top: 1px solid var(--line); padding: 7px 0; }
.feed[data-style=list] .reward { order: 3; justify-content: end; min-width: 55px; }
.feed[data-style=list] .entry > div { margin-right: auto; }
@container (max-width: 569px) {
  .product { width: min(82cqw, 340px); }
  .feed { grid-template-columns: 1fr auto; }
  .feed > strong { max-width: none; }
  .feed > div:first-of-type { grid-area: 2 / 1 / auto / -1; }
  .feed[data-style=strip] .entry { width: 100%; }
  .feed[data-style=strip] time { margin-left: auto; }
}
@container (max-width: 309px) {
  .summary { font-size: 11px; padding: 7px 4px; }
  .summary-row { gap: 4px; }
  .summary-row time { font-size: 10px; }
  .gallery { min-height: 220px; }
}
@media (prefers-reduced-motion: no-preference) {
  .up-enter-active, .left-enter-active, .fade-enter-active { transition: opacity .4s, transform .4s; }
  .up-leave-active, .left-leave-active, .fade-leave-active { position: absolute; inset: 0; transition: opacity .3s, transform .3s; }
  .summary-row.fade-leave-active { position: static; }
  .up-enter-from, .left-enter-from, .fade-enter-from, .up-leave-to, .left-leave-to, .fade-leave-to { opacity: 0; }
  .up-enter-from { transform: translateY(100%); }
  .left-enter-from { transform: translateX(100%); }
  .up-leave-to { transform: translateY(-100%); }
  .left-leave-to { transform: translateX(-100%); }
}
</style>
