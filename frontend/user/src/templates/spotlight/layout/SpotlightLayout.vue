<template>
  <div class="spotlight-scope">
    <!-- Minimal Airy Header -->
    <header class="sp-header sticky top-0 z-50">
      <div class="sp-container flex h-full items-center justify-between gap-3">
        <!-- Left: Brand -->
        <RouterLink
          to="/"
          class="inline-flex min-w-0 shrink-0 items-center gap-2.5 text-[16px] font-semibold tracking-[-0.025em] text-foreground transition-opacity hover:opacity-80"
          :title="brandSiteName"
        >
          <img
            v-if="brandLogo"
            :src="brandLogo"
            :alt="brandSiteName"
            class="h-7 max-w-[132px] shrink-0 object-contain"
          />
          <span
            v-else
            class="grid h-7 w-7 shrink-0 place-items-center rounded-[9px] bg-foreground text-xs font-bold text-background shadow-xs"
          >
            {{ brandInitial }}
          </span>
          <span class="max-w-[36vw] truncate sm:max-w-[11rem]">{{ brandSiteName }}</span>
        </RouterLink>

        <!-- Center (Desktop): Showcase Product Capsule on Home, Minimal Nav Pill Elsewhere -->
        <div class="hidden min-w-0 flex-1 justify-center px-2 lg:flex">
          <nav
            v-if="headerShowcase.active && headerShowcase.items.length > 0"
            class="sp-pill-rail inline-flex max-w-full items-center gap-1 overflow-x-auto sp-scrollbar-hide"
            :aria-label="t('spotlight.nav.catalog')"
          >
            <button
              v-for="item in headerShowcase.items"
              :key="item.slug"
              type="button"
              class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-2 px-3.5 text-[13px] font-medium"
              :class="{ 'is-active font-semibold': headerShowcase.selectedSlug === item.slug }"
              :aria-pressed="headerShowcase.selectedSlug === item.slug"
              @click="headerShowcase.onSelect?.(item.slug)"
            >
              <img
                v-if="item.image"
                v-adaptive-icon
                :src="item.image"
                alt=""
                class="h-4.5 w-4.5 shrink-0 rounded-[5px] object-contain"
              />
              <span
                v-else
                class="grid h-4.5 w-4.5 shrink-0 place-items-center rounded-[5px] bg-foreground/10 text-[10px] font-bold text-foreground/80"
              >
                {{ item.monogram }}
              </span>
              <span class="max-w-[120px] truncate">{{ item.title }}</span>
            </button>

            <RouterLink
              v-if="headerShowcase.hasMore"
              to="/products"
              class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-1.5 px-3.5 text-[13px] font-medium"
            >
              <LayoutGrid class="h-3.5 w-3.5 opacity-75" />
              <span>{{ t('spotlight.nav.allProducts') }}</span>
            </RouterLink>
          </nav>

          <nav
            v-else
            class="sp-pill-rail inline-flex max-w-full items-center gap-1 overflow-x-auto sp-scrollbar-hide"
            :aria-label="t('nav.home')"
          >
            <RouterLink
              to="/"
              class="sp-pill-item inline-flex h-9 shrink-0 items-center px-3.5 text-[13px] font-medium"
              exact-active-class="is-active font-semibold"
            >
              {{ t('nav.home') }}
            </RouterLink>
            <RouterLink
              to="/products"
              class="sp-pill-item inline-flex h-9 shrink-0 items-center px-3.5 text-[13px] font-medium"
              active-class="is-active font-semibold"
            >
              {{ t('spotlight.nav.allProducts') }}
            </RouterLink>
            <template v-for="item in compactNavItems" :key="item.key">
              <RouterLink
                v-if="item.type === 'route'"
                :to="item.path"
                class="sp-pill-item inline-flex h-9 shrink-0 items-center px-3.5 text-[13px] font-medium"
                active-class="is-active font-semibold"
              >
                {{ item.label }}
              </RouterLink>
              <a
                v-else
                :href="item.path"
                :target="item.target"
                rel="noopener noreferrer"
                class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-1 px-3.5 text-[13px] font-medium"
              >
                <span>{{ item.label }}</span>
                <ArrowUpRight class="h-3 w-3 opacity-65" />
              </a>
            </template>
          </nav>
        </div>

        <!-- Right: Language, Theme, Cart, Orders/Account, Menu -->
        <div class="flex shrink-0 items-center gap-1.5">
          <!-- Language Switcher -->
          <Popover v-model:open="langOpen">
            <PopoverTrigger as-child>
              <button
                type="button"
                class="inline-flex h-9 items-center gap-1.5 rounded-full px-2.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
                :aria-label="t('navbar.selectLanguage')"
              >
                <Languages class="h-4 w-4" />
                <span>{{ currentLocaleShort }}</span>
              </button>
            </PopoverTrigger>
            <PopoverContent align="end" class="w-36 rounded-2xl border bg-card p-1.5 shadow-[var(--sp-shadow-float)]">
              <button
                v-for="lang in languages"
                :key="lang.code"
                type="button"
                class="flex w-full items-center justify-between rounded-xl px-3 py-2 text-left text-xs transition-colors hover:bg-secondary"
                :class="appStore.locale === lang.code ? 'font-semibold text-foreground' : 'text-muted-foreground'"
                @click="changeLanguage(lang.code)"
              >
                <span>{{ lang.name }}</span>
                <span v-if="appStore.locale === lang.code" class="h-1.5 w-1.5 rounded-full bg-foreground" />
              </button>
            </PopoverContent>
          </Popover>

          <!-- Theme Toggle -->
          <button
            type="button"
            class="hidden h-9 w-9 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground sm:grid"
            :aria-label="t('resellerConsole.common.toggleTheme')"
            @click="toggleTheme"
          >
            <Sun v-if="theme === 'dark'" class="h-4 w-4" />
            <Moon v-else class="h-4 w-4" />
          </button>

          <!-- Cart (compact icon with badge) -->
          <RouterLink
            to="/cart"
            class="relative hidden h-9 w-9 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground sm:grid"
            :aria-label="t('navbar.cart')"
            :title="t('navbar.cart')"
          >
            <ShoppingBag class="h-4 w-4" />
            <span
              v-if="cartCount > 0"
              class="absolute right-0.5 top-0.5 grid h-4 min-w-4 place-items-center rounded-full bg-foreground px-1 font-mono text-[10px] font-bold leading-none text-background"
            >
              {{ cartCount > 99 ? '99+' : cartCount }}
            </span>
          </RouterLink>

          <!-- My Orders Pill (iconic right CTA) -->
          <RouterLink
            :to="ordersRoute"
            class="inline-flex h-9 items-center gap-1.5 rounded-full border border-border bg-card px-3 text-xs font-medium text-foreground shadow-[var(--sp-shadow-pill)] transition-colors hover:border-hairline-strong hover:bg-secondary/60 sm:px-3.5"
            :title="t('spotlight.nav.myOrders')"
          >
            <ReceiptText class="h-3.5 w-3.5 text-muted-foreground" />
            <span class="hidden sm:inline">{{ t('spotlight.nav.myOrders') }}</span>
          </RouterLink>

          <!-- Drawer Trigger (mobile nav + desktop secondary links/account) -->
          <button
            type="button"
            class="grid h-9 w-9 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
            :aria-label="t('navbar.more')"
            @click="drawerOpen = true"
          >
            <Menu class="h-4 w-4" />
          </button>
        </div>
      </div>
    </header>

    <!-- Slide-Over Navigation & Account Drawer -->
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
          v-if="drawerOpen"
          class="fixed inset-0 z-[60] bg-black/35 backdrop-blur-xs"
          @click="drawerOpen = false"
        />
      </Transition>

      <Transition
        enter-active-class="transition duration-220 ease-out"
        enter-from-class="translate-x-full"
        enter-to-class="translate-x-0"
        leave-active-class="transition duration-180 ease-in"
        leave-from-class="translate-x-0"
        leave-to-class="translate-x-full"
      >
        <aside
          v-if="drawerOpen"
          class="fixed bottom-0 right-0 top-0 z-[70] flex w-76 max-w-[84vw] flex-col overflow-y-auto border-l border-border bg-card p-5 shadow-2xl"
        >
          <div class="flex items-center justify-between border-b border-border pb-4">
            <span class="text-sm font-semibold text-foreground">{{ brandSiteName }}</span>
            <button
              type="button"
              class="grid h-8 w-8 place-items-center rounded-full bg-secondary text-foreground transition-colors hover:bg-secondary/80"
              :aria-label="t('common.close')"
              @click="drawerOpen = false"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          <nav class="mt-4 flex-1 space-y-1">
            <RouterLink
              to="/"
              class="flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              exact-active-class="!bg-secondary !font-semibold !text-foreground"
              @click="drawerOpen = false"
            >
              <Home class="h-4 w-4 opacity-75" />
              <span>{{ t('nav.home') }}</span>
            </RouterLink>

            <RouterLink
              to="/products"
              class="flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              active-class="!bg-secondary !font-semibold !text-foreground"
              @click="drawerOpen = false"
            >
              <LayoutGrid class="h-4 w-4 opacity-75" />
              <span>{{ t('spotlight.nav.allProducts') }}</span>
            </RouterLink>

            <RouterLink
              to="/cart"
              class="flex items-center justify-between rounded-xl px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              active-class="!bg-secondary !font-semibold !text-foreground"
              @click="drawerOpen = false"
            >
              <span class="inline-flex items-center gap-3">
                <ShoppingBag class="h-4 w-4 opacity-75" />
                <span>{{ t('navbar.cart') }}</span>
              </span>
              <span v-if="cartCount > 0" class="rounded-full bg-foreground px-2 py-0.5 font-mono text-[11px] font-semibold text-background">
                {{ cartCount }}
              </span>
            </RouterLink>

            <RouterLink
              :to="ordersRoute"
              class="flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              active-class="!bg-secondary !font-semibold !text-foreground"
              @click="drawerOpen = false"
            >
              <ReceiptText class="h-4 w-4 opacity-75" />
              <span>{{ t('spotlight.nav.myOrders') }}</span>
            </RouterLink>

            <div class="my-2 border-t border-border/70" />

            <template v-for="item in drawerNavItems" :key="item.key">
              <RouterLink
                v-if="item.type === 'route'"
                :to="item.path"
                class="flex items-center gap-3 rounded-xl px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
                active-class="!bg-secondary !font-semibold !text-foreground"
                @click="drawerOpen = false"
              >
                <component :is="item.icon" class="h-4 w-4 opacity-75" />
                <span>{{ item.label }}</span>
              </RouterLink>
              <a
                v-else
                :href="item.path"
                :target="item.target"
                rel="noopener noreferrer"
                class="flex items-center justify-between rounded-xl px-3 py-2.5 text-sm font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
                @click="drawerOpen = false"
              >
                <span class="inline-flex items-center gap-3">
                  <component :is="item.icon" class="h-4 w-4 opacity-75" />
                  <span>{{ item.label }}</span>
                </span>
                <ArrowUpRight class="h-3.5 w-3.5 opacity-60" />
              </a>
            </template>
          </nav>

          <!-- Drawer Footer: Theme + Account -->
          <div class="mt-4 space-y-2.5 border-t border-border pt-4">
            <button
              type="button"
              class="flex w-full items-center justify-between rounded-xl border border-border bg-background px-3.5 py-2.5 text-xs font-medium text-foreground transition-colors hover:bg-secondary"
              @click="toggleTheme"
            >
              <span>{{ t('resellerConsole.common.toggleTheme') }}</span>
              <Sun v-if="theme === 'dark'" class="h-4 w-4" />
              <Moon v-else class="h-4 w-4" />
            </button>

            <template v-if="userAuthStore.isAuthenticated">
              <RouterLink
                to="/me"
                class="sp-btn-primary flex h-10 w-full items-center justify-center gap-2 text-xs font-semibold"
                @click="drawerOpen = false"
              >
                <User class="h-3.5 w-3.5" />
                <span>{{ userDisplayName }}</span>
              </RouterLink>
              <button
                type="button"
                class="flex h-9 w-full items-center justify-center gap-1.5 rounded-xl border border-border text-xs font-medium text-muted-foreground transition-colors hover:border-destructive/40 hover:text-destructive"
                @click="handleLogout"
              >
                <LogOut class="h-3.5 w-3.5" />
                <span>{{ t('navbar.logout') }}</span>
              </button>
            </template>
            <RouterLink
              v-else
              to="/auth/login"
              class="sp-btn-primary flex h-10 w-full items-center justify-center gap-2 text-xs font-semibold"
              @click="drawerOpen = false"
            >
              <User class="h-3.5 w-3.5" />
              <span>{{ t('navbar.login') }}</span>
            </RouterLink>
          </div>
        </aside>
      </Transition>
    </Teleport>

    <!-- Main Content -->
    <main class="flex flex-1 flex-col">
      <slot />
    </main>

    <!-- Ultra-Minimal Single-Bar Footer -->
    <footer class="sp-footer mt-auto">
      <div class="sp-container flex min-h-[62px] flex-wrap items-center justify-between gap-x-6 gap-y-2 py-4 text-[12px] text-muted-foreground">
        <div>&copy; {{ currentYear }} {{ brandSiteName }}</div>

        <div class="flex flex-wrap items-center gap-x-5 gap-y-1.5">
          <RouterLink to="/terms" class="transition-colors hover:text-foreground">{{ t('footer.terms') }}</RouterLink>
          <RouterLink to="/privacy" class="transition-colors hover:text-foreground">{{ t('footer.privacy') }}</RouterLink>
          <a
            v-for="link in visibleFooterLinks"
            :key="link.name + link.url"
            :href="link.url || '#'"
            :target="link.url ? '_blank' : undefined"
            rel="noopener noreferrer"
            class="inline-flex items-center gap-0.5 transition-colors hover:text-foreground"
          >
            <span>{{ link.name }}</span>
            <ArrowUpRight v-if="link.url" class="h-3 w-3 opacity-70" />
          </a>
        </div>
      </div>
    </footer>

    <BackToTop />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, provide, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight,
  FileText,
  Home,
  Languages,
  LayoutGrid,
  LogOut,
  Menu,
  Moon,
  ReceiptText,
  ShieldCheck,
  ShoppingBag,
  Sun,
  User,
  X,
} from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import BackToTop from '../../../components/BackToTop.vue'
import { useAppStore } from '../../../stores/app'
import { useCartStore } from '../../../stores/cart'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useNavConfig, type NavItem } from '../../../composables/useNavConfig'
import { useFooterConfig } from '../../../composables/useFooterConfig'
import { useTheme } from '../../../utils/theme'
import {
  SPOTLIGHT_HEADER_SHOWCASE_KEY,
  type SpotlightHeaderShowcaseState,
} from '../utils/spotlightContext'
import '../styles/spotlight.css'

const { t } = useI18n()
const appStore = useAppStore()
const cartStore = useCartStore()
const userAuthStore = useUserAuthStore()
const { theme, toggleTheme } = useTheme()
const { primaryNavItems } = useNavConfig()
const {
  currentYear,
  brandSiteName,
  brandInitial,
  brandLogo,
  footerLinks,
} = useFooterConfig({ includeNotice: true })

const drawerOpen = ref(false)
const langOpen = ref(false)

const headerShowcase = reactive<SpotlightHeaderShowcaseState>({
  active: false,
  items: [],
  selectedSlug: '',
  hasMore: false,
  hiddenCount: 0,
  onSelect: null,
})

provide(SPOTLIGHT_HEADER_SHOWCASE_KEY, headerShowcase)

const languages = [
  { code: 'zh-CN', name: '简体中文', short: '中' },
  { code: 'zh-TW', name: '繁體中文', short: '繁' },
  { code: 'en-US', name: 'English', short: 'EN' },
]

const currentLocaleShort = computed(() => {
  return languages.find((item) => item.code === appStore.locale)?.short || '中'
})

const changeLanguage = (code: string) => {
  appStore.setLocale(code)
  langOpen.value = false
}

const handleLogout = () => {
  drawerOpen.value = false
  userAuthStore.logout()
}

const cartCount = computed(() => cartStore.totalItems)
const ordersRoute = computed(() => (userAuthStore.isAuthenticated ? '/me/orders' : '/guest/orders'))
const userDisplayName = computed(() => {
  const user = userAuthStore.user as Record<string, any> | null
  return String(user?.display_name || user?.nickname || user?.email || t('navbar.personalCenter'))
})

const smsEnabled = computed(() => Boolean(appStore.config?.sms_verify_enabled))
const invoiceEnabled = computed(() => Boolean(appStore.config?.invoice_config?.enabled))

const drawerNavItems = computed<NavItem[]>(() => {
  const base = primaryNavItems.value.filter((item) => item.path !== '/' && item.path !== '/products')
  const extras: NavItem[] = []
  if (smsEnabled.value && !base.some((item) => item.path === '/sms')) {
    extras.push({
      key: 'spotlight-sms',
      path: '/sms',
      label: t('spotlight.nav.sms'),
      icon: ShieldCheck,
      type: 'route',
      target: '_self',
    })
  }
  if (invoiceEnabled.value && !base.some((item) => item.path === '/invoice')) {
    extras.push({
      key: 'spotlight-invoice',
      path: '/invoice',
      label: t('spotlight.nav.invoice'),
      icon: FileText,
      type: 'route',
      target: '_self',
    })
  }
  return [...extras, ...base]
})

const compactNavItems = computed(() => drawerNavItems.value.slice(0, 3))
const visibleFooterLinks = computed(() => footerLinks.value.slice(0, 4))

onMounted(() => {
  document.body.classList.add('spotlight-tokens')
})

onUnmounted(() => {
  document.body.classList.remove('spotlight-tokens')
})
</script>
