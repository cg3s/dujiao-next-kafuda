<script setup lang="ts">
import { computed, ref, watch, watchEffect } from 'vue'
import { useDocumentVisibility, useElementSize, usePreferredReducedMotion } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ChevronDown, Menu, Monitor, Moon, Pause, Play, Radio, ReceiptText, ShieldCheck, Smartphone, Smile, Sparkles, Sun, Ticket } from 'lucide-vue-next'
import type { AffiliateRebateBarSetting } from '@/api/admin'
import { useSiteBrandStore } from '@/stores/siteBrand'
import { Button } from '@/components/ui/button'

const props = defineProps<{ settings: AffiliateRebateBarSetting }>()
const { t } = useI18n()
const label = (key: string) => t('admin.rebateBar.' + key)
const brand = useSiteBrandStore()
const screen = ref<HTMLElement>()
const { width } = useElementSize(screen)
const visibility = useDocumentVisibility()
const motion = usePreferredReducedMotion()
const phone = ref(false)
const dark = ref(document.documentElement.classList.contains('dark'))
const expanded = ref(false)
const paused = ref(motion.value === 'reduce')
const start = ref(0)

// The preview never needs access to commission or customer records.
const samples = [
  { code: 'A7K2', amount: 1.28, minutes: 2, color: '#5260c9' },
  { code: 'M6Q5', amount: 6.88, minutes: 5, color: '#168669' },
  { code: 'U2H7', amount: 1.28, minutes: 11, color: '#d16a26' },
  { code: 'R6V4', amount: 12.8, minutes: 17, color: '#8b51c4' },
  { code: 'B3P6', amount: 2.56, minutes: 28, color: '#ca538a' },
  { code: 'H5N7', amount: 1.28, minutes: 44, color: '#147abc' },
]
const count = computed(() => {
  if (expanded.value) return samples.length
  if (props.settings.style === 'list') return 3
  if (phone.value) return 1
  // The desktop mockup is a scaled-down rendering of the storefront.
  if (props.settings.style === 'cards') return width.value >= 680 ? 3 : width.value >= 435 ? 2 : 1
  return width.value >= 570 ? 2 : 1
})
const rows = computed(() => Array.from({ length: count.value }, (_, i) => samples[(start.value + i) % samples.length]!))
const money = new Intl.NumberFormat('zh-CN', { style: 'currency', currency: 'CNY' })
watch(() => [props.settings.enabled, props.settings.show_more, props.settings.style], () => {
  expanded.value = false
  start.value = 0
})
watch(motion, value => { paused.value = value === 'reduce' })
watchEffect(onCleanup => {
  if (!props.settings.enabled || props.settings.effect === 'none' || paused.value || expanded.value || visibility.value === 'hidden') return
  const timer = window.setInterval(() => {
    start.value = (start.value + count.value) % samples.length
  }, props.settings.interval_ms)
  onCleanup(() => window.clearInterval(timer))
})
</script>

<template>
  <section class="@container min-w-0 overflow-hidden rounded-xl border bg-card shadow-sm">
    <div class="flex min-h-14 flex-wrap items-center justify-between gap-2 border-b px-4 py-2">
      <div class="flex items-center gap-2">
        <h2 class="font-semibold">{{ label('preview') }}</h2>
        <span class="rounded bg-muted px-1.5 py-0.5 text-xs text-muted-foreground">{{ label('sample') }}</span>
      </div>
      <div class="flex items-center gap-2">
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
    <div class="canvas border-b p-3 @lg:p-5">
      <div ref="screen" class="screen mx-auto shadow-sm" :class="{ phone, night: dark, 'site-logo-dark-surface': dark }">
        <div class="page">
          <header class="flex items-center justify-between gap-3 py-4">
            <div class="flex min-w-0 items-center gap-1">
              <img v-if="brand.logo" :src="brand.logo" alt="" class="max-h-5 max-w-24 object-contain"
                :class="{ 'site-logo-adaptive': dark && brand.adaptLogoDark }" />
              <b v-if="!brand.logo || brand.showSiteName" class="truncate text-sm">{{ brand.name || t('admin.brand') }}</b>
            </div>
            <div class="flex gap-3"><Ticket :size="15" /><ReceiptText :size="15" /><Menu :size="15" /></div>
          </header>
          <div class="flex flex-col gap-3">
            <div class="hero order-1 rounded-2xl text-white">
              <div>
                <span class="rounded-full border border-white/20 bg-white/10 px-2 py-1 text-[10px]">{{ label('invite') }}</span>
                <strong class="mt-4 block text-balance text-base">{{ label('headline') }}</strong>
                <p class="mt-1 text-xs text-white/80">{{ label('copy') }}</p>
              </div>
              <span class="flex shrink-0 items-center gap-1 rounded-full bg-white px-3 py-1.5 font-medium text-slate-950">
                {{ label('getLink') }}<ArrowRight :size="14" />
              </span>
            </div>
            <div v-if="settings.enabled" class="feed" :data-position="settings.position"
              :data-style="expanded ? 'list' : settings.style" :data-color="settings.color"
              :style="{ '--round': settings.radius + 'px' }">
              <strong class="flex items-center gap-1.5">
                <Radio class="broadcast size-6 shrink-0 rounded-full p-1" />{{ label('feed') }}
              </strong>
              <div class="relative min-w-0 overflow-hidden">
                <Transition :name="settings.effect">
                  <div :key="start" class="entries">
                    <div v-for="row in rows" :key="row.code" class="entry">
                      <div class="flex items-center gap-1.5 font-semibold">
                        <Smile v-if="settings.show_avatar" :style="{ color: row.color }" class="face size-6 rounded-full p-0.5" />
                        {{ row.code }}
                      </div>
                      <span class="reward"><span>{{ label('earned') }}</span><b>{{ money.format(row.amount) }}</b></span>
                      <time v-if="settings.show_time">{{ t('admin.rebateBar.ago', { n: row.minutes }) }}</time>
                    </div>
                  </div>
                </Transition>
              </div>
              <div class="controls flex items-center justify-end gap-1">
                <button v-if="settings.effect !== 'none' && !expanded" type="button" class="p-1.5"
                  :aria-label="label(paused ? 'play' : 'pause')" @click="paused = !paused">
                  <Play v-if="paused" :size="13" /><Pause v-else :size="13" />
                </button>
                <button v-if="settings.show_more" type="button" class="flex items-center gap-0.5 py-1"
                  :aria-expanded="expanded" @click="expanded = !expanded; start = 0">
                  {{ label(expanded ? 'collapse' : 'show_more') }}<ChevronDown :size="13" :class="{ 'rotate-180': expanded }" />
                </button>
              </div>
            </div>
            <div class="product relative isolate order-3 mx-auto my-4 flex -rotate-2 flex-col justify-between overflow-hidden rounded-2xl text-white shadow-xl">
              <Sparkles class="absolute -right-4 -z-10 h-full w-1/2 opacity-10" />
              <b class="flex items-center gap-1.5 text-sm"><Sparkles :size="16" />{{ label('product') }}</b>
              <div class="flex flex-wrap items-end justify-between gap-2">
                <strong class="text-3xl">{{ label('plan') }}</strong>
                <b class="text-sm">{{ t('admin.rebateBar.price', { amount: money.format(128) }) }}</b>
              </div>
            </div>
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
.screen { container-type: inline-size; --bg: #f7f8fa; --ink: #191b24; --dim: #686f80; --fill: #fff; --line: #e6e8ef; color: var(--ink); background: var(--bg); border: 1px solid var(--line); border-radius: 14px; }
.screen.night { --bg: #0e1016; --ink: #f6f7fe; --dim: #a5adc0; --fill: #191c24; --line: #2c303e; }
.screen.phone { max-width: 342px; border: 5px solid #303341; border-radius: 26px; }
.page { padding: 0 3cqw 20px; font-size: 11px; }
.hero { display: flex; align-items: end; justify-content: space-between; padding: max(15px, 3.5cqw); gap: 14px;
  background: radial-gradient(ellipse 54% 18% at 83% 60%, #46d6ff4d, transparent), linear-gradient(145deg, #050f2f 40%, #0a267f 62%, #087af5 73%, #0834a2 74%, #020c2c 90%); }
.product { width: min(62cqw, 350px); padding: max(16px, 3cqw); aspect-ratio: 1.84; background: linear-gradient(125deg, #406755, #112e28 83%); }
.feed { --accent: #008562; display: grid; grid-template-columns: auto minmax(0,1fr) auto; gap: 8px; align-items: center; background: var(--fill); border: 1px solid var(--line); border-radius: var(--round); padding: 11px 12px; }
.feed[data-position=above] { order: 0; }
.feed[data-position=middle] { order: 2; }
.feed[data-position=below] { order: 4; }
.feed[data-color=blue] { --accent: #385ce0; }
.feed[data-color=purple] { --accent: #8542cb; }
.feed[data-color=gold] { --accent: #ac6400; }
.night .feed { --accent: #51d8ae; }
.night .feed[data-color=blue] { --accent: #9db1ff; }
.night .feed[data-color=purple] { --accent: #cb9aef; }
.night .feed[data-color=gold] { --accent: #ffb44b; }
.broadcast { background: color-mix(in srgb, var(--accent) 10%, var(--fill)); color: var(--accent); }
.face { background: color-mix(in srgb, currentColor 18%, white); }
.feed > strong { font-size: 12px; }
.entries { display: flex; justify-content: space-evenly; gap: 7px; }
.entry { display: flex; align-items: center; gap: 6px; white-space: nowrap; }
.reward { display: flex; align-items: center; gap: 4px; color: var(--dim); }
.reward b { color: var(--accent); font-size: 14px; }
time, .controls { color: var(--dim); }
.controls button:hover { color: var(--accent); }
.feed:not([data-style=cards]) .reward span { display: none; }
.feed:not([data-style=strip]) { grid-template-columns: 1fr auto; }
.feed:not([data-style=strip]) > div:first-of-type { grid-area: 2 / 1 / auto / -1; }
.feed[data-style=cards] .entry { flex: 1; display: grid; grid-template-columns: 1fr auto; gap: 6px; padding: 10px; border-radius: calc(var(--round) * .67); background: color-mix(in srgb, var(--accent) 6%, var(--fill)); border: 1px solid color-mix(in srgb, var(--accent) 18%, var(--fill)); }
.feed[data-style=cards] .reward { grid-area: 2 / 1 / auto / -1; justify-content: space-between; }
.feed[data-style=cards] .reward b { font-size: 17px; }
.feed[data-style=list] .entries { display: grid; grid-template-columns: 1fr; gap: 0; }
.feed[data-style=list] .entry { border-top: 1px solid var(--line); padding: 7px 0; }
.feed[data-style=list] .reward { order: 3; justify-content: end; min-width: 55px; }
.feed[data-style=list] .entry > div { margin-right: auto; }
@container (max-width: 569px) {
  .hero { flex-direction: column; align-items: start; }
  .hero > span { align-self: end; }
  .product { width: min(82cqw, 340px); }
  .feed { grid-template-columns: 1fr auto; }
  .feed > div:first-of-type { grid-area: 2 / 1 / auto / -1; }
  .feed[data-style=strip] .entry { width: 100%; }
  .feed[data-style=strip] time { margin-left: auto; }
}
@media (prefers-reduced-motion: no-preference) {
  .up-enter-active, .left-enter-active, .fade-enter-active { transition: opacity .4s, transform .4s; }
  .up-leave-active, .left-leave-active, .fade-leave-active { position: absolute; inset: 0; transition: opacity .3s, transform .3s; }
  .up-enter-from, .left-enter-from, .fade-enter-from, .up-leave-to, .left-leave-to, .fade-leave-to { opacity: 0; }
  .up-enter-from { transform: translateY(100%); }
  .left-enter-from { transform: translateX(100%); }
  .up-leave-to { transform: translateY(-100%); }
  .left-leave-to { transform: translateX(-100%); }
}
</style>
