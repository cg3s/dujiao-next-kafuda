<script setup lang="ts">
import { computed, ref, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight, ArrowUpRight, BookOpen, ChevronDown, ChevronRight, FileText, Languages,
  LayoutGrid, LogOut, Menu, MessagesSquare, Moon, ShoppingBag, TicketPercent, X, Zap,
} from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { walletAPI } from '@/api/wallet'
import type { PointsSummary } from '@/api/points'
import { useNavConfig } from '../../../composables/useNavConfig'
import type { RebateBarFeed } from '@/composables/useRebateBar'
import HomeActivityCards from '@/components/HomeActivityCards.vue'
import { plazaPath } from '@/utils/groupBuyLink'
import { useAppStore } from '../../../stores/app'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useTicketStore } from '../../../stores/ticket'
import { useTheme } from '../../../utils/theme'
import lotteryGift from '../assets/lottery-gift.svg'
import { isExtraMenuLink, spotlightMenuEmail, spotlightMenuName, type spotlightMenuEntries } from '../utils/spotlightMenu'

const props = defineProps<{
  entries: ReturnType<typeof spotlightMenuEntries>
  blogActive: boolean
  activityMenu: boolean
  rebateFeed: RebateBarFeed | null
  cartCount: number
  pointsSummary?: PointsSummary
  pointsVisible?: boolean
}>()
const open = defineModel<boolean>('open', { required: true })
const { t } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const tickets = useTicketStore()
const walletBalance = ref<string | null>(null)
let walletSeq = 0

const loadWalletBalance = async () => {
  const seq = ++walletSeq
  if (!auth.isAuthenticated) {
    walletBalance.value = null
    return
  }
  const token = auth.token
  try {
    const response = await walletAPI.account()
    if (seq !== walletSeq || token !== auth.token) return
    const raw = response.data?.data?.balance
    walletBalance.value = raw !== undefined && raw !== null ? String(raw) : '0.00'
  } catch {
    if (seq === walletSeq && walletBalance.value === null) walletBalance.value = '--'
  }
}

watch(open, (visible) => {
  if (!visible) return
  void tickets.refresh()
  if (auth.isAuthenticated) void loadWalletBalance()
})

watch(() => auth.token, () => {
  walletBalance.value = null
  if (open.value && auth.isAuthenticated) void loadWalletBalance()
})

const currencySymbols: Record<string, string> = {
  CNY: '¥',
  RMB: '¥',
  JPY: '¥',
  USD: '$',
  EUR: '€',
  GBP: '£',
  HKD: 'HK$',
  TWD: 'NT$',
}

const walletBalanceDisplay = computed(() => {
  if (walletBalance.value === null || walletBalance.value === '--') return walletBalance.value ?? '--'
  const num = Number(walletBalance.value)
  const currency = String(app.config?.currency || 'CNY').trim().toUpperCase()
  const formatted = Number.isFinite(num) ? num.toFixed(2) : walletBalance.value
  const symbol = currencySymbols[currency]
  return symbol ? `${symbol}${formatted}` : `${formatted} ${currency}`
})

const pointsBalanceDisplay = computed(() => {
  const bal = props.pointsSummary?.balance
  return typeof bal === 'number' && Number.isFinite(bal) ? bal.toLocaleString() : '--'
})

const showPoints = computed(() => Boolean(props.pointsVisible))
const { theme, toggleTheme } = useTheme()
const { secondaryNavItems, showInvoiceMenu } = useNavConfig()
const links = computed(() => secondaryNavItems.value.filter(item => isExtraMenuLink(item.path, app.smsVerifyPath) && (!props.activityMenu || item.path.replace(/\/+$/, '') !== plazaPath)))
const languages = ['zh-CN', 'zh-TW', 'en-US']
const languageName = (code: string) => t('spotlight.nav.languages.' + code)
const accountName = computed(() => auth.isAuthenticated
  ? spotlightMenuName(auth.user) || t('spotlight.nav.member')
  : t('spotlight.nav.guest'))
const accountEmail = computed(() => auth.isAuthenticated ? spotlightMenuEmail(auth.user) : '')
const canDraw = computed(() => auth.isAuthenticated && props.entries.menuDraws > 0)
const lotteryCaption = computed(() => {
  if (!auth.isAuthenticated) return t('lottery.ticket.guest')
  const count = props.entries.menuDraws
  return count ? t('lottery.ticket.remaining', { count }, count) : t('lottery.ticket.empty')
})

const trigger = useTemplateRef('trigger')

function onOpenFocus(event: Event) {
  // Keep keyboard navigation intact without a focus ring on touch or mouse open.
  if (!trigger.value?.matches(':focus-visible')) event.preventDefault()
}

function logout() {
  open.value = false
  auth.logout()
}
</script>

<template>
  <Popover v-model:open="open">
    <PopoverTrigger as-child>
      <button
        ref="trigger" type="button" class="sp-menu-trigger"
        :aria-label="open ? t('common.close') : canDraw ? [t('navbar.more'), t('lottery.navLabel'), lotteryCaption].join(' · ') : t('navbar.more')"
      >
        <template v-if="entries.desktop">
          <span class="sp-menu-avatar" aria-hidden="true" />
          <ChevronDown class="size-3.5 transition-transform" :class="{ 'rotate-180': open }" />
        </template>
        <template v-else-if="canDraw">
          <span class="sp-menu-avatar sp-menu-draw-hint" aria-hidden="true">
            <img :src="lotteryGift" alt="" />
          </span>
          <X v-if="open" class="absolute size-[22px]" aria-hidden="true" />
        </template>
        <component :is="open ? X : Menu" v-else class="size-[22px]" />
      </button>
    </PopoverTrigger>

    <Teleport to="body">
      <div
        v-if="open && !entries.desktop" aria-hidden="true"
        class="fixed inset-x-0 bottom-0 top-[var(--sp-header-height)] z-[9999] bg-black/15 backdrop-blur-[2px]"
        @click="open = false"
      />
    </Teleport>

    <PopoverContent
      align="end" side="bottom" :side-offset="entries.desktop ? 10 : 11"
      :align-offset="entries.desktop ? 0 : -6" :collision-padding="10"
      class="sp-menu z-[10000] flex flex-col overflow-hidden border p-0"
      @open-auto-focus="onOpenFocus"
    >
      <div class="sp-menu-body min-h-0 overflow-y-auto overscroll-contain">
        <div v-if="auth.isAuthenticated" class="sp-menu-account-card">
          <RouterLink to="/me" class="sp-menu-account-head" @click="open = false">
            <span class="sp-menu-avatar" aria-hidden="true" />
            <span class="min-w-0 flex-1">
              <span class="block truncate text-sm font-semibold leading-tight">{{ accountName }}</span>
              <span v-if="accountEmail" class="mt-0.5 block truncate text-[11px] font-normal text-muted-foreground">{{ accountEmail }}</span>
            </span>
            <span class="ml-auto shrink-0 text-[13px] font-semibold text-[var(--menu-link)]">
              {{ t('navbar.personalCenter') }}
            </span>
            <ArrowRight class="size-4 shrink-0 text-[var(--menu-link)]" />
          </RouterLink>

          <div class="sp-menu-assets" :class="{ 'is-single': !showPoints }">
            <RouterLink to="/me/wallet" class="sp-menu-asset" @click="open = false">
              <span class="sp-menu-asset-label">{{ t('spotlight.nav.walletBalance') }}</span>
              <span class="sp-menu-asset-value font-mono tabular-nums">{{ walletBalanceDisplay }}</span>
            </RouterLink>
            <RouterLink v-if="showPoints" to="/me/points" class="sp-menu-asset" @click="open = false">
              <span class="sp-menu-asset-label">{{ t('spotlight.nav.availablePoints') }}</span>
              <span class="sp-menu-asset-value font-mono tabular-nums">{{ pointsBalanceDisplay }}</span>
            </RouterLink>
          </div>
        </div>

        <RouterLink
          v-else
          to="/auth/login" class="sp-menu-account"
          @click="open = false"
        >
          <span class="sp-menu-avatar" aria-hidden="true" />
          <span class="truncate text-sm font-semibold">{{ accountName }}</span>
          <span class="ml-auto shrink-0 text-[13px] font-semibold text-[var(--menu-link)]">
            {{ t('navbar.login') }}
          </span>
          <ArrowRight class="size-4 shrink-0 text-[var(--menu-link)]" />
        </RouterLink>

        <RouterLink
          v-if="entries.menuLottery" to="/lottery" class="sp-menu-lottery"
          @click="open = false"
        >
          <img :src="lotteryGift" alt="" />
          <span class="min-w-0">
            <strong>{{ t('lottery.navLabel') }}</strong>
            <span class="sp-lottery-caption tabular-nums">{{ lotteryCaption }}</span>
          </span>
          <span class="sp-lottery-stub">
            <span>{{ t(canDraw ? 'lottery.ticket.enter' : 'lottery.ticket.view') }}<ChevronRight aria-hidden="true" /></span>
          </span>
        </RouterLink>

        <HomeActivityCards v-if="activityMenu && !entries.desktop" variant="menu" :rebate-feed="rebateFeed" @navigate="open = false" />

        <nav :aria-label="t('spotlight.nav.groupServices')">
          <RouterLink
            v-if="entries.menuBlog" to="/blog" class="sp-menu-line"
            :class="{ 'sp-blog-current': blogActive }"
            :aria-current="blogActive ? 'page' : undefined"
            @click="open = false"
          >
            <BookOpen aria-hidden="true" />{{ t('nav.blog') }}<ChevronRight aria-hidden="true" />
          </RouterLink>
          <RouterLink v-if="entries.menuProducts" to="/products" class="sp-menu-line" @click="open = false">
            <LayoutGrid />{{ t('spotlight.nav.allProducts') }}<ChevronRight />
          </RouterLink>
          <RouterLink v-if="entries.menuCart" to="/cart" class="sp-menu-line" @click="open = false">
            <ShoppingBag />{{ t('navbar.cart') }}
            <span v-if="cartCount > 0" class="sp-menu-count">{{ cartCount > 99 ? '99+' : cartCount }}</span>
            <ChevronRight />
          </RouterLink>
          <RouterLink v-if="showInvoiceMenu" to="/invoice" class="sp-menu-line" @click="open = false">
            <FileText />{{ t('spotlight.nav.invoice') }}<ChevronRight />
          </RouterLink>
          <RouterLink v-if="entries.menuOffers" to="/promotions" class="sp-menu-line" @click="open = false">
            <TicketPercent />{{ t('spotlight.promotions.title') }}
            <span class="sp-menu-live">{{ t('spotlight.nav.ongoing') }}</span>
            <ChevronRight />
          </RouterLink>
          <RouterLink v-if="showPoints && !activityMenu" :to="auth.isAuthenticated ? '/me/points' : '/promotions/points'" class="sp-menu-line" @click="open = false">
            <Zap />{{ t('points.title') }}
            <span v-if="!auth.isAuthenticated" class="sp-menu-live">{{ t('points.menuBonus') }}</span>
            <ChevronRight />
          </RouterLink>
          <RouterLink v-if="tickets.visible" to="/me/tickets" class="sp-menu-line" @click="open = false">
            <MessagesSquare />{{ t('spotlight.nav.myTickets') }}
            <span v-if="tickets.unread" class="sp-menu-count">{{ tickets.unread }}</span>
            <ChevronRight />
          </RouterLink>
          <template v-for="item in links" :key="item.key">
            <RouterLink v-if="item.type === 'route'" :to="item.path" class="sp-menu-line" @click="open = false">
              <component :is="item.icon" />
              <span>{{ item.key === 'about' ? t('about.title') : item.label }}</span>
              <ChevronRight />
            </RouterLink>
            <a v-else :href="item.path" :target="item.target" rel="noopener noreferrer" class="sp-menu-line" @click="open = false">
              <component :is="item.icon" /><span>{{ item.label }}</span><ArrowUpRight />
            </a>
          </template>
        </nav>
      </div>

      <div class="sp-menu-footer">
        <label class="relative">
          <Languages />{{ languageName(app.locale) }}<ChevronDown class="size-3.5" />
          <select
            class="sp-menu-language absolute inset-0 w-full cursor-pointer text-base opacity-0"
            :aria-label="t('navbar.selectLanguage')" :value="app.locale"
            @change="app.setLocale(($event.target as HTMLSelectElement).value)"
          >
            <option v-for="lang in languages" :key="lang" :value="lang" :lang="lang">{{ languageName(lang) }}</option>
          </select>
        </label>
        <button type="button" role="switch" :aria-checked="theme === 'dark'" @click="toggleTheme">
          <Moon />{{ t('spotlight.nav.darkMode') }}<span class="sp-menu-switch" aria-hidden="true" />
        </button>
      </div>
      <footer v-if="auth.isAuthenticated" class="sp-menu-exit">
        <button type="button" class="sp-menu-line sp-menu-logout" @click="logout">
          <LogOut />{{ t('spotlight.nav.signOut') }}
        </button>
      </footer>
    </PopoverContent>
  </Popover>
</template>

<!-- PopoverContent is teleported to body. Keep selectors local to the Spotlight menu. -->
<style>
.sp-menu-trigger {
  position: relative;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 44px;
  min-height: 44px;
  border-radius: 24px;
  color: var(--sp-ink-2);
}
.sp-menu-trigger:hover, .sp-menu-trigger[aria-expanded=true] { color: var(--sp-ink); }
.sp-menu-avatar {
  flex-shrink: 0;
  width: 34px;
  height: 34px;
  border-radius: 50%;
  background: radial-gradient(circle at 50% 38%, #1f9d74 22%, transparent 24%),
    radial-gradient(ellipse 48% 40% at 50% 99%, #0c7c59 95%, transparent 100%), #e3f5ee;
}
.dark .sp-menu-avatar {
  background: radial-gradient(circle at 50% 38%, #34d399 22%, transparent 24%),
    radial-gradient(ellipse 48% 40% at 50% 99%, #10966b 95%, transparent 100%), #1b2f29;
}
.sp-menu-draw-hint { position: relative; }
.sp-menu-draw-hint img {
  position: absolute;
  width: 28px;
  top: -8px;
  right: -8px;
  filter: drop-shadow(0 1px 1px var(--sp-bg-surface));
  transform-origin: 50% 85%;
}
/* Keep the hint mounted so closing the menu doesn't replay the animation. */
.sp-menu-trigger[aria-expanded=true] .sp-menu-draw-hint { visibility: hidden; }
@media (prefers-reduced-motion: no-preference) {
  .sp-menu-draw-hint img { animation: sp-draw-hop .72s .3s ease-in-out 2; }
}
@keyframes sp-draw-hop {
  0%, 80%, 100% { transform: none; }
  30% { transform: translateY(-4px) rotate(-14deg); }
  58% { transform: translateY(1px) rotate(8deg); }
}
.sp-menu {
  --menu-link: #0c7c59;
  --menu-tint: #edf8f3;
  width: min(322px, calc(100vw - 20px));
  max-height: min(var(--reka-popover-content-available-height), calc(100dvh - var(--sp-header-height) - 12px));
  border-radius: 20px !important;
  background: var(--sp-bg-surface);
  color: var(--sp-ink);
  font-family: var(--sp-font-sans);
  font-weight: 500;
  box-shadow: var(--sp-shadow-float), 0 3px 10px #172c5114;
}
.dark .sp-menu { --menu-link: #34d399; --menu-tint: #1b2c27; }
.sp-menu-body { padding: 12px 12px 0; scrollbar-width: thin; }
.sp-menu-account,
.sp-menu-account-card {
  width: 100%;
  border-radius: 13px;
  background:
    repeating-radial-gradient(ellipse 74px 62px at 93% -40%, transparent 0 10px, var(--sp-accent-soft) 11px 12px, transparent 13px 15px) right top / 36% 80% no-repeat,
    linear-gradient(120deg, color-mix(in srgb, var(--menu-tint) 55%, var(--sp-bg-surface)), var(--menu-tint));
}
.sp-menu-account {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  min-height: 64px;
}
.sp-menu-account-card { overflow: hidden; }
.sp-menu-account-head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 12px 12px 10px;
  min-height: 58px;
}
.sp-menu-account .sp-menu-avatar,
.sp-menu-account-head .sp-menu-avatar { box-shadow: 0 0 0 2px var(--sp-bg-surface); }
.sp-menu-assets {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  border-top: 1px solid color-mix(in srgb, var(--menu-link) 12%, transparent);
  background: color-mix(in srgb, var(--sp-bg-surface) 45%, transparent);
}
.sp-menu-assets.is-single { grid-template-columns: minmax(0, 1fr); }
.sp-menu-asset {
  display: flex;
  flex-direction: column;
  gap: 2px;
  padding: 8px 12px 10px;
  transition: background-color 0.15s ease;
}
.sp-menu-asset + .sp-menu-asset {
  border-left: 1px solid color-mix(in srgb, var(--menu-link) 12%, transparent);
}
.sp-menu-asset:hover {
  background: color-mix(in srgb, var(--sp-bg-surface) 65%, transparent);
}
.sp-menu-asset-label {
  font-size: 11px;
  font-weight: 500;
  color: var(--sp-ink-2);
}
.sp-menu-asset-value {
  font-size: 14px;
  font-weight: 700;
  line-height: 1.2;
  color: var(--sp-ink);
}
.sp-menu-lottery {
  display: grid;
  grid-template-columns: clamp(52px, 17vw, 66px) minmax(0, 1fr) auto;
  align-items: center;
  gap: 6px;
  min-height: 75px;
  margin-top: 10px;
  padding: 0 10px 0 5px;
  border-radius: 14px;
  background: linear-gradient(115deg, color-mix(in srgb, var(--sp-bg-surface) 89%, var(--sp-emerald)), var(--menu-tint));
  color: var(--sp-ink);
  overflow: hidden;
}
.sp-menu-lottery > img { width: 100%; }
.sp-menu-lottery strong { font-size: 15px; }
.sp-lottery-caption { display: block; margin-top: 3px; font-size: 12px; color: var(--menu-link); overflow-wrap: anywhere; }
.sp-lottery-stub {
  position: relative;
  align-self: stretch;
  display: flex;
  align-items: center;
  padding-left: 11px;
  border-left: 1px dashed color-mix(in srgb, var(--menu-link) 25%, transparent);
}
.sp-lottery-stub::before, .sp-lottery-stub::after {
  content: '';
  position: absolute;
  left: -7.5px;
  width: 14px;
  height: 14px;
  border-radius: 50%;
  background: var(--sp-bg-surface);
}
.sp-lottery-stub::before { top: -7px; }
.sp-lottery-stub::after { bottom: -7px; }
.sp-lottery-stub > span {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 3px;
  min-width: 73px;
  min-height: 33px;
  padding: 5px 9px;
  color: white;
  background: #0d8a62;
  border-radius: 22px;
  box-shadow: 0 3px 6px rgba(13, 138, 98, 0.22);
  font-size: 12px;
  font-weight: 650;
}
.sp-lottery-stub svg { width: 13px; height: 13px; }
.sp-menu-lottery:active .sp-lottery-stub > span { background: #096e4d; }
.sp-menu-body nav { padding-block: 7px; }
.sp-menu-line {
  display: flex;
  align-items: center;
  min-height: 46px;
  gap: 12px;
  width: 100%;
  padding: 7px 11px;
  border-radius: 11px;
  font-size: 14px;
  text-align: left;
  overflow-wrap: anywhere;
}
.sp-menu-line svg { color: var(--sp-ink-2); flex-shrink: 0; width: 18px; height: 18px; stroke-width: 1.8; }
.sp-menu-line svg:last-child:not(:first-child) { margin-left: auto; color: var(--sp-ink-3); width: 15px; height: 15px; }
.sp-menu-line .sp-menu-count, .sp-menu-line .sp-menu-live {
  margin-left: auto;
  border-radius: 6px;
  padding: 2px 7px;
  font-weight: 600;
  font-size: 11px;
  background: var(--menu-tint);
  color: var(--menu-link);
}
.sp-menu-line .sp-menu-live { background: var(--sp-emerald-soft); color: var(--sp-emerald); }
.sp-menu-line :is(.sp-menu-count,.sp-menu-live) + svg:last-child { margin-left: 0; }
.sp-menu-line.router-link-active { background: var(--menu-tint); }
.sp-menu-exit { flex-shrink: 0; margin: 0 12px; padding: 4px 0 8px; border-top: 1px solid var(--sp-line); }
.sp-menu-logout { justify-content: center; gap: 8px; color: var(--sp-danger); }
.sp-menu-logout svg { color: inherit; }
.sp-menu-footer:has(+ .sp-menu-exit) { padding-block: 5px; }
.sp-menu-footer {
  flex-shrink: 0;
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin: 0 12px;
  padding: 8px 5px 12px;
  border-top: 1px solid var(--sp-line);
}
.sp-menu-footer button, .sp-menu-footer label {
  display: flex;
  align-items: center;
  gap: 6px;
  min-height: 44px;
  padding: 0 3px;
  border-radius: 9px;
  color: var(--sp-ink-2);
  font-size: 12px;
}
.sp-menu-footer svg:first-child { height: 16px; width: 16px; }
.sp-menu-switch { width: 31px; height: 19px; padding: 2px; background: var(--sp-ink-3); border-radius: 12px; }
.sp-menu-switch::before { content: ''; display: block; width: 15px; height: 15px; border-radius: 50%; background: white; box-shadow: var(--sp-shadow-pill); }
[aria-checked=true] .sp-menu-switch { background: var(--sp-emerald); }
[aria-checked=true] .sp-menu-switch::before { transform: translateX(12px); }
.sp-menu-trigger:focus-visible, .sp-menu :focus-visible, .sp-menu-footer label:has(:focus-visible) {
  outline: 2px solid var(--sp-accent) !important;
  outline-offset: -2px !important;
}
@media (hover: hover) {
  .sp-menu-line:hover, .sp-menu-footer button:hover, .sp-menu-footer label:hover { background: var(--sp-bg-subtle); }
  .sp-menu-logout:hover { background: var(--sp-danger-soft); }
}
@media (min-width: 1024px) {
  .sp-menu { width: 307px; }
  .sp-menu-trigger { min-width: 56px; }
}
@media (max-width: 359px) {
  .sp-menu-body { padding: 9px 9px 0; }
  .sp-menu-account { padding-inline: 8px; gap: 6px; }
  .sp-menu-footer { padding-inline: 0; }
  .sp-menu-footer button, .sp-menu-footer label { gap: 4px; }
}
</style>
