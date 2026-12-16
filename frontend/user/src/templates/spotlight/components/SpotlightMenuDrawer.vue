<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight, Check, ChevronDown, ChevronRight, FileText, Headphones, Languages,
  LogIn, LogOut, Menu, Moon, ReceiptText, ShoppingBag, TicketPercent, User, UserPlus, X,
} from 'lucide-vue-next'
import { DialogClose, DialogContent, DialogOverlay, DialogPortal, DialogRoot, DialogTitle, DialogTrigger } from 'reka-ui'
import SiteBrand from '../../../components/SiteBrand.vue'
import { useNavConfig } from '../../../composables/useNavConfig'
import { useAppStore } from '../../../stores/app'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useTheme } from '../../../utils/theme'
import { spotlightMenuName } from '../utils/spotlightMenu'
import SpotlightMenuSheet from './SpotlightMenuSheet.vue'

interface MenuProduct {
  slug: string
  title: string
  image: string
  monogram: string
  priceLabel: string
  active: boolean
}

const props = defineProps<{
  brandName: string
  products: MenuProduct[]
  showAll: boolean
  hasOffers: boolean
  ordersRoute: string
  showCart: boolean
  cartCount: number
  chatAvailable: boolean
  languages: { code: string; name: string }[]
}>()
const open = defineModel<boolean>('open', { required: true })
const emit = defineEmits<{ selectProduct: [slug: string]; chat: [] }>()
const { t } = useI18n()
const app = useAppStore()
const auth = useUserAuthStore()
const { theme, toggleTheme } = useTheme()
const { secondaryNavItems } = useNavConfig()
const links = computed(() => secondaryNavItems.value.filter(item => item.path !== '/invoice' && item.path !== '/sms'))
const language = computed(() => props.languages.find(lang => lang.code === app.locale)?.name)
const registrationEnabled = computed(() => app.config?.registration_enabled !== false)
const accountName = computed(() => auth.isAuthenticated
  ? spotlightMenuName(auth.user) || t('spotlight.nav.member')
  : t('spotlight.nav.guest'))
const accountAction = computed(() => auth.isAuthenticated
  ? t('navbar.personalCenter')
  : registrationEnabled.value ? t('spotlight.nav.loginRegister') : t('navbar.login'))

function logout() {
  open.value = false
  auth.logout()
}
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogTrigger
      class="relative grid size-9 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
      :aria-label="t('navbar.more')"
    >
      <Menu class="size-4" />
      <span v-if="auth.isAuthenticated" class="absolute right-1.5 top-1.5 size-2 rounded-full bg-emerald-500 ring-2 ring-background" />
    </DialogTrigger>
    <DialogPortal>
      <DialogOverlay class="sp-menu-mask fixed inset-0 z-[10000] bg-black/35 backdrop-blur-xs" />
      <DialogContent
        as="aside" aria-modal="true" :aria-describedby="undefined"
        class="sp-menu fixed inset-y-0 right-0 z-[10001] flex flex-col overflow-hidden shadow-2xl"
      >
        <DialogTitle class="sr-only">{{ brandName }} · {{ t('navbar.more') }}</DialogTitle>
        <header class="flex min-h-14 shrink-0 items-center justify-between gap-3 pl-1">
          <div class="flex min-w-0 items-center gap-2 text-base font-bold">
            <SiteBrand :name="brandName" image-class="h-6 max-w-28 shrink-0 object-contain">
              <span class="truncate">{{ brandName }}</span>
            </SiteBrand>
          </div>
          <DialogClose class="sp-menu-close -mr-1.5 grid size-11 shrink-0 place-items-center" :aria-label="t('common.close')">
            <span class="grid size-8 place-items-center rounded-full bg-secondary hover:bg-[var(--sp-bg-hover)]">
              <X class="size-[19px]" />
            </span>
          </DialogClose>
        </header>

        <nav class="sp-menu-scroll min-h-0 flex-1 overflow-y-auto overscroll-contain" :aria-label="t('navbar.more')">
          <div class="sp-menu-group">
            <SpotlightMenuSheet :title="accountName">
              <template #trigger>
                <button type="button" class="sp-menu-account">
                  <svg viewBox="0 0 44 44" class="size-[38px] shrink-0 rounded-full ring-2 ring-card" aria-hidden="true">
                    <circle cx="22" cy="22" r="22" fill="#d9e6ff" />
                    <circle cx="22" cy="17" r="8.3" fill="#6889f2" />
                    <path d="M5 36q3-11 17-11t17 11A22 22 0 0 1 5 36" fill="#3c60d9" />
                    <path d="M15 28q9 5 15-1l3 1q-7 11-19 2" fill="#8facff" />
                  </svg>
                  <span class="truncate text-[15px] font-semibold">{{ accountName }}</span>
                  <span class="ml-auto inline-flex shrink-0 items-center gap-0.5 text-xs text-[var(--sp-ink-2)]">
                    {{ accountAction }}<ChevronRight class="size-4" />
                  </span>
                </button>
              </template>
              <template v-if="auth.isAuthenticated">
                <RouterLink to="/me" class="sp-menu-line" @click="open = false">
                  <User />{{ t('navbar.personalCenter') }}<ChevronRight class="ml-auto" />
                </RouterLink>
                <button type="button" class="sp-menu-line sp-menu-logout" @click="logout">
                  <LogOut />{{ t('spotlight.nav.signOut') }}
                </button>
              </template>
              <template v-else>
                <RouterLink to="/auth/login" class="sp-menu-line" @click="open = false">
                  <LogIn />{{ t('navbar.login') }}<ChevronRight class="ml-auto" />
                </RouterLink>
                <RouterLink v-if="registrationEnabled" to="/auth/register" class="sp-menu-line" @click="open = false">
                  <UserPlus />{{ t('auth.register.create') }}<ChevronRight class="ml-auto" />
                </RouterLink>
              </template>
            </SpotlightMenuSheet>
            <div class="sp-menu-actions" role="group" :aria-label="t('spotlight.nav.groupServices')">
              <RouterLink :to="ordersRoute" @click="open = false">
                <ReceiptText />
                <span>{{ auth.isAuthenticated ? t('spotlight.nav.myOrders') : t('spotlight.nav.guestOrders') }}</span>
              </RouterLink>
              <RouterLink v-if="showCart" to="/cart" @click="open = false">
                <span class="relative">
                  <ShoppingBag />
                  <span v-if="cartCount > 0" class="sp-menu-count">{{ cartCount > 99 ? '99+' : cartCount }}</span>
                </span>
                <span>{{ t('navbar.cart') }}</span>
              </RouterLink>
              <RouterLink v-if="app.config?.invoice_config?.enabled" to="/invoice" @click="open = false">
                <FileText /><span>{{ t('spotlight.nav.invoice') }}</span>
              </RouterLink>
            </div>
          </div>

          <section>
            <div v-if="products.length || showAll" class="flex min-h-11 items-center justify-between gap-2 px-2">
              <h3 class="text-[13px] font-semibold text-[var(--sp-ink-2)]">{{ t('spotlight.nav.groupProducts') }}</h3>
              <RouterLink v-if="showAll" to="/products" class="sp-menu-all inline-flex min-h-11 items-center text-xs" @click="open = false">
                {{ t('spotlight.nav.allProducts') }}<ChevronRight class="size-3.5" />
              </RouterLink>
            </div>
            <button
              v-for="item in products" :key="item.slug" type="button"
              class="sp-menu-product" :aria-pressed="item.active" :title="item.title"
              @click="emit('selectProduct', item.slug)"
            >
              <img v-if="item.image" v-adaptive-icon :src="item.image" alt="" class="size-[23px] shrink-0 rounded-md object-contain" />
              <span v-else class="grid size-[23px] shrink-0 place-items-center rounded-md bg-foreground/10 text-[10px] font-bold">
                {{ item.monogram }}
              </span>
              <span class="min-w-0 flex-1 truncate text-[15px] font-semibold">{{ item.title }}</span>
              <span v-if="item.priceLabel" class="max-w-[44%] break-words text-right text-[13px] tabular-nums text-[var(--sp-ink-2)]">
                {{ item.priceLabel }}
              </span>
              <span v-if="item.active" class="sp-menu-check grid size-[17px] shrink-0 place-items-center rounded-full">
                <Check class="size-3" :stroke-width="3" />
              </span>
              <ChevronRight v-else class="size-4 shrink-0 text-[var(--sp-ink-3)]" />
            </button>
            <RouterLink to="/promotions" class="sp-menu-line sp-menu-offers" @click="open = false">
              <TicketPercent />{{ t('spotlight.promotions.title') }}
              <span class="ml-auto">
                <span v-if="hasOffers" class="sp-menu-live">{{ t('spotlight.nav.ongoing') }}</span>
              </span>
              <ChevronRight />
            </RouterLink>
          </section>

          <div v-if="chatAvailable || links.length" class="sp-menu-links" role="group" :aria-label="t('spotlight.nav.groupHelp')">
            <button v-if="chatAvailable" type="button" class="sp-menu-line sp-menu-chat" @click="emit('chat')">
              <Headphones />{{ t('spotlight.nav.support') }}<ChevronRight class="ml-auto" />
            </button>
            <template v-for="item in links" :key="item.key">
              <RouterLink v-if="item.type === 'route'" :to="item.path" class="sp-menu-line" @click="open = false">
                <component :is="item.icon" />
                <span>{{ item.key === 'about' ? t('about.title') : item.label }}</span>
                <ChevronRight class="ml-auto" />
              </RouterLink>
              <a v-else :href="item.path" :target="item.target" rel="noopener noreferrer" class="sp-menu-line" @click="open = false">
                <component :is="item.icon" /><span>{{ item.label }}</span><ArrowUpRight class="ml-auto" />
              </a>
            </template>
          </div>
        </nav>

        <footer class="sp-menu-footer">
          <SpotlightMenuSheet :title="t('navbar.selectLanguage')">
            <template #trigger>
              <button type="button" class="sp-menu-language" :aria-label="t('navbar.selectLanguage')">
                <Languages />{{ language }}<ChevronDown class="size-3.5" />
              </button>
            </template>
            <DialogClose
              v-for="lang in languages" :key="lang.code" class="sp-menu-line" :lang="lang.code"
              :aria-pressed="app.locale === lang.code" @click="app.setLocale(lang.code)"
            >
              {{ lang.name }}<Check v-if="app.locale === lang.code" class="ml-auto" />
            </DialogClose>
          </SpotlightMenuSheet>
          <button type="button" role="switch" :aria-checked="theme === 'dark'" @click="toggleTheme">
            <Moon />{{ t('spotlight.nav.darkMode') }}<span class="sp-menu-switch" aria-hidden="true" />
          </button>
        </footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>

<style scoped>
.sp-menu {
  width: min(350px, 92vw);
  padding: max(10px, env(safe-area-inset-top)) max(18px, env(safe-area-inset-right)) max(12px, env(safe-area-inset-bottom)) 18px;
  /* The shared dialog skin rounds all four corners. This drawer meets the right edge. */
  border-radius: 23px 0 0 23px !important;
  color: var(--sp-ink);
  background: var(--sp-bg-surface);
  font-family: var(--sp-font-sans);
  font-size: 14px;
  font-weight: 500;
  --menu-link: #354fc5;
  --menu-tint: #eef3ff;
  --menu-green: #23724f;
}
.dark .sp-menu {
  --menu-link: #a1b5ff;
  --menu-tint: #293351;
  --menu-green: #87e0b2;
}
.sp-menu-scroll {
  display: flex;
  flex-direction: column;
  gap: clamp(12px, 4dvh, 34px);
  margin: 0 -6px;
  padding: 7px 6px 12px;
  scroll-padding-block: 10px;
  scrollbar-width: thin;
}
.sp-menu-scroll > * { flex-shrink: 0; }
.sp-menu-group {
  position: relative;
  isolation: isolate;
  overflow: hidden;
  border-radius: 19px;
  background: linear-gradient(122deg, color-mix(in srgb, var(--menu-tint) 60%, var(--sp-bg-surface)), var(--menu-tint));
}
.sp-menu-group::before {
  content: '';
  position: absolute;
  z-index: -1;
  top: -133px;
  right: -59px;
  width: 222px;
  height: 171px;
  transform: rotate(-25deg);
  border-radius: 50%;
  border: 1px solid var(--sp-accent-soft);
  outline: 1px solid var(--sp-accent-soft);
  outline-offset: 12px;
  box-shadow: 0 0 0 25px var(--menu-tint), 0 0 0 26px var(--sp-accent-soft);
}
.sp-menu-account {
  display: flex;
  width: 100%;
  align-items: center;
  gap: 10px;
  min-height: clamp(60px, 10dvh, 76px);
  padding: 8px 14px;
  text-align: left;
}
.sp-menu-actions {
  display: grid;
  grid-auto-flow: column;
  grid-auto-columns: minmax(0, 1fr);
  border-top: 1px solid color-mix(in srgb, var(--menu-link) 11%, transparent);
  margin: 0 12px;
  padding: 5px 0 7px;
}
.sp-menu-actions a {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: clamp(60px, 10dvh, 76px);
  padding: 6px 2px;
  border-radius: 12px;
  font-size: 13px;
  font-weight: 550;
  text-align: center;
}
.sp-menu-actions svg { width: 22px; height: 22px; stroke-width: 1.75; color: var(--menu-link); }
.sp-menu-actions a:only-child { flex-direction: row; gap: 10px; min-height: 44px; }
.sp-menu-count {
  position: absolute;
  top: -6px;
  left: 67%;
  padding: 0 4px;
  min-width: 16px;
  border-radius: 12px;
  background: var(--menu-link);
  color: var(--sp-bg-surface);
  font-size: 10px;
  line-height: 16px;
}
.sp-menu-all { color: var(--menu-link); }
.sp-menu-product, .sp-menu-line {
  display: flex;
  width: 100%;
  min-height: clamp(46px, 7.5dvh, 58px);
  padding: 7px 10px;
  align-items: center;
  gap: 12px;
  border-radius: 12px;
  font-size: 14px;
  font-weight: 500;
  text-align: left;
  overflow-wrap: anywhere;
}
.sp-menu-product[aria-pressed=true], .sp-menu-line.router-link-active { background: var(--menu-tint); }
.sp-menu-check { color: var(--sp-bg-surface); background: var(--menu-link); }
.sp-menu-line svg { color: var(--sp-ink-2); flex-shrink: 0; width: 19px; height: 19px; stroke-width: 1.8; }
.sp-menu-line svg:first-child { margin-inline: 2px; }
.sp-menu-line svg:last-child:not(:first-child) { color: var(--sp-ink-3); width: 16px; height: 16px; }
.sp-menu-line.sp-menu-offers svg:first-child, .sp-menu-live { color: var(--menu-green); }
.sp-menu-live { border-radius: 6px; padding: 3px 7px; background: var(--sp-emerald-soft); font-size: 11px; font-weight: 600; }
.sp-menu-logout, .sp-menu-logout svg { color: var(--sp-danger); }
.sp-menu-links, .sp-menu-footer { border-top: 1px solid var(--sp-line); padding-top: 9px; }
.sp-menu-footer { display: flex; align-items: center; justify-content: space-between; flex-shrink: 0; }
.sp-menu-footer button {
  display: flex;
  gap: 8px;
  align-items: center;
  min-height: 44px;
  padding: 0 9px;
  color: var(--sp-ink-2);
  font-size: 13px;
  border-radius: 12px;
}
.sp-menu-footer svg:first-child { height: 17px; width: 17px; }
.sp-menu-switch { width: 31px; height: 19px; padding: 2px; background: var(--sp-ink-3); border-radius: 12px; }
.sp-menu-switch::before { content: ''; display: block; width: 15px; height: 15px; border-radius: 50%; background: white; box-shadow: var(--sp-shadow-pill); }
[aria-checked=true] .sp-menu-switch { background: #5273ec; }
[aria-checked=true] .sp-menu-switch::before { transform: translateX(12px); }
.sp-menu-group :focus-visible { outline-offset: -3px !important; }
@media (max-height: 630px) {
  .sp-menu-scroll { gap: 10px; padding-block: 3px 6px; }
  .sp-menu-links { padding-top: 4px; }
  .sp-menu-product, .sp-menu-line { min-height: 44px; }
}
@media (hover: hover) {
  .sp-menu-product:hover, .sp-menu-line:hover, .sp-menu-footer button:hover { background: var(--sp-bg-subtle); }
  .sp-menu-account:hover, .sp-menu-actions a:hover { background: var(--sp-accent-soft); }
}
@media (max-width: 360px) {
  .sp-menu { padding-inline: 13px; }
  .sp-menu-product, .sp-menu-account { gap: 8px; padding-inline: 9px; }
  .sp-menu-actions a, .sp-menu-footer button { font-size: 12px; }
  .sp-menu-footer button { padding: 0 6px; gap: 5px; }
}
@media (prefers-reduced-motion: no-preference) {
  .sp-menu[data-state=open] { animation: sp-menu-slide .2s ease-out; }
  .sp-menu[data-state=closed] { animation: sp-menu-slide .15s ease-in reverse; }
  .sp-menu-mask[data-state=open] { animation: sp-menu-fade .2s ease-out; }
  .sp-menu-mask[data-state=closed] { animation: sp-menu-fade .15s ease-in reverse; }
}
@keyframes sp-menu-slide { from { transform: translateX(100%); } to { transform: translateX(0); } }
@keyframes sp-menu-fade { from { opacity: 0; } to { opacity: 1; } }
</style>
