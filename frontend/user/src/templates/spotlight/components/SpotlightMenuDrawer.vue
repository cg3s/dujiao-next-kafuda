<script setup lang="ts">
import { computed, useTemplateRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRight, ArrowUpRight, ChevronDown, ChevronRight, FileText, Gift, Headphones, Languages,
  LayoutGrid, LogOut, Menu, MessagesSquare, Moon, ShoppingBag, TicketPercent, X,
} from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { useNavConfig } from '../../../composables/useNavConfig'
import { useAppStore } from '../../../stores/app'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useTicketStore } from '../../../stores/ticket'
import { useTheme } from '../../../utils/theme'
import { isExtraMenuLink, spotlightMenuName, type spotlightMenuEntries } from '../utils/spotlightMenu'

defineProps<{
  entries: ReturnType<typeof spotlightMenuEntries>
  cartCount: number
  chatAvailable: boolean
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ chat: [] }>()
const { t } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const tickets = useTicketStore()
watch(open, (visible) => { if (visible) void tickets.refresh() })
const { theme, toggleTheme } = useTheme()
const { secondaryNavItems } = useNavConfig()
const links = computed(() => secondaryNavItems.value.filter(item => isExtraMenuLink(item.path, app.smsVerifyPath)))
const languages = ['zh-CN', 'zh-TW', 'en-US']
const languageName = (code: string) => t('spotlight.nav.languages.' + code)
const accountName = computed(() => auth.isAuthenticated
  ? spotlightMenuName(auth.user) || t('spotlight.nav.member')
  : t('spotlight.nav.guest'))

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
        :aria-label="open ? t('common.close') : t('navbar.more')"
      >
        <template v-if="entries.desktop">
          <span class="sp-menu-avatar" aria-hidden="true" />
          <ChevronDown class="size-3.5 transition-transform" :class="{ 'rotate-180': open }" />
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
        <RouterLink
          :to="auth.isAuthenticated ? '/me' : '/auth/login'" class="sp-menu-account"
          @click="open = false"
        >
          <span class="sp-menu-avatar" aria-hidden="true" />
          <span class="truncate text-sm font-semibold">{{ accountName }}</span>
          <span class="ml-auto shrink-0 text-[13px] font-semibold text-[var(--menu-link)]">
            {{ auth.isAuthenticated ? t('navbar.personalCenter') : t('navbar.login') }}
          </span>
          <ArrowRight class="size-4 shrink-0 text-[var(--menu-link)]" />
        </RouterLink>

        <nav :aria-label="t('spotlight.nav.groupServices')">
          <RouterLink v-if="entries.menuProducts" to="/products" class="sp-menu-line" @click="open = false">
            <LayoutGrid />{{ t('spotlight.nav.allProducts') }}<ChevronRight />
          </RouterLink>
          <RouterLink v-if="entries.menuCart" to="/cart" class="sp-menu-line" @click="open = false">
            <ShoppingBag />{{ t('navbar.cart') }}
            <span v-if="cartCount > 0" class="sp-menu-count">{{ cartCount > 99 ? '99+' : cartCount }}</span>
            <ChevronRight />
          </RouterLink>
          <RouterLink v-if="app.config?.invoice_config?.enabled" to="/invoice" class="sp-menu-line" @click="open = false">
            <FileText />{{ t('spotlight.nav.invoice') }}<ChevronRight />
          </RouterLink>
          <RouterLink v-if="entries.menuOffers" to="/promotions" class="sp-menu-line" @click="open = false">
            <TicketPercent />{{ t('spotlight.promotions.title') }}
            <span class="sp-menu-live">{{ t('spotlight.nav.ongoing') }}</span>
            <ChevronRight />
          </RouterLink>
          <RouterLink v-if="entries.menuLottery" to="/lottery" class="sp-menu-line" @click="open = false">
            <Gift class="text-[var(--menu-link)]!" aria-hidden="true" />{{ t('lottery.navLabel') }}
            <span v-if="entries.lotteryBadge" class="sp-menu-count tabular-nums">
              <span class="sr-only">{{ t('lottery.remainingChances') }}</span>{{ entries.lotteryBadge }}
            </span>
            <ChevronRight />
          </RouterLink>
          <RouterLink v-if="tickets.visible" to="/me/tickets" class="sp-menu-line" @click="open = false">
            <MessagesSquare />{{ t('tickets.title') }}
            <span v-if="tickets.unread" class="sp-menu-count">{{ tickets.unread }}</span>
            <ChevronRight />
          </RouterLink>
          <button v-if="chatAvailable" type="button" class="sp-menu-line sp-menu-chat" @click="emit('chat')">
            <Headphones />{{ t('spotlight.nav.support') }}<ChevronRight />
          </button>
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
  background: radial-gradient(circle at 50% 38%, #6889f2 22%, transparent 24%),
    radial-gradient(ellipse 48% 40% at 50% 99%, #3c60d9 95%, transparent 100%), #d9e6ff;
}
.sp-menu {
  --menu-link: #3456cb;
  --menu-tint: #eef3ff;
  width: min(322px, calc(100vw - 20px));
  max-height: min(var(--reka-popover-content-available-height), calc(100dvh - var(--sp-header-height) - 12px));
  border-radius: 20px !important;
  background: var(--sp-bg-surface);
  color: var(--sp-ink);
  font-family: var(--sp-font-sans);
  font-weight: 500;
  box-shadow: var(--sp-shadow-float), 0 3px 10px #172c5114;
}
.dark .sp-menu { --menu-link: #a9bcff; --menu-tint: #27314c; }
.sp-menu-body { padding: 12px 12px 0; scrollbar-width: thin; }
.sp-menu-account {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 0 12px;
  width: 100%;
  min-height: 64px;
  border-radius: 13px;
  background:
    repeating-radial-gradient(ellipse 74px 62px at 93% -40%, transparent 0 10px, var(--sp-accent-soft) 11px 12px, transparent 13px 15px) right top / 36% 80% no-repeat,
    linear-gradient(120deg, color-mix(in srgb, var(--menu-tint) 55%, var(--sp-bg-surface)), var(--menu-tint));
}
.sp-menu-account .sp-menu-avatar { box-shadow: 0 0 0 2px var(--sp-bg-surface); }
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
[aria-checked=true] .sp-menu-switch { background: #5273ec; }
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
