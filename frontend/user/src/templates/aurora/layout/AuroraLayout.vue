<template>
  <div class="aurora-scope" :style="auroraThemeVars">
    <!-- Sticky Frosted Glass Header -->
    <header class="au-header sticky top-0 z-50">
      <div class="au-container flex h-full items-center justify-between gap-3">
        <!-- Left: Brand + Primary Nav -->
        <div class="flex min-w-0 items-center gap-5 lg:gap-7">
          <RouterLink
            to="/"
            class="inline-flex min-w-0 shrink-0 items-center gap-2.5 text-[16px] font-extrabold tracking-[-0.025em] text-foreground transition-opacity hover:opacity-85"
            :title="brandSiteName"
          >
            <SiteBrand :name="brandSiteName" image-class="h-7 max-w-[136px] shrink-0 object-contain">
              <template #fallback>
                <span
                  class="au-btn-gradient grid h-7 w-7 shrink-0 place-items-center rounded-lg text-xs font-extrabold shadow-xs"
                >
                  {{ brandInitial }}
                </span>
              </template>
              <span class="max-w-[36vw] truncate sm:max-w-[13rem]">{{ brandSiteName }}</span>
            </SiteBrand>
          </RouterLink>

          <nav class="hidden min-w-0 items-center gap-1 lg:flex" :aria-label="t('nav.home')">
            <template v-for="item in navItems" :key="item.key">
              <RouterLink
                v-if="item.type === 'route'"
                :to="item.path"
                class="inline-flex h-9 shrink-0 items-center whitespace-nowrap rounded-lg px-3 text-[13.5px] font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
                :active-class="item.path === '/' ? undefined : '!bg-secondary !font-semibold !text-primary'"
                :exact-active-class="item.path === '/' ? '!bg-secondary !font-semibold !text-primary' : undefined"
              >
                {{ item.label }}
              </RouterLink>
              <a
                v-else
                :href="item.path"
                :target="item.target"
                rel="noopener noreferrer"
                class="inline-flex h-9 shrink-0 items-center gap-1 whitespace-nowrap rounded-lg px-3 text-[13.5px] font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
              >
                <span>{{ item.label }}</span>
                <ExternalLink class="h-3 w-3 opacity-70" />
              </a>
            </template>
          </nav>
        </div>

        <!-- Right Utility Bar -->
        <div class="flex shrink-0 items-center gap-1.5">
          <RouterLink
            to="/products"
            class="grid h-9 w-9 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
            :aria-label="t('aurora.nav.search')"
            :title="t('aurora.nav.search')"
          >
            <Search class="h-4 w-4" />
          </RouterLink>

          <RouterLink
            v-if="!userAuthStore.isAuthenticated"
            to="/guest/orders"
            class="hidden h-9 items-center gap-1.5 rounded-lg px-2.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground md:inline-flex"
            :title="t('navbar.guestOrders')"
          >
            <ClipboardList class="h-4 w-4" />
            <span class="hidden xl:inline">{{ t('navbar.guestOrders') }}</span>
          </RouterLink>

          <button
            type="button"
            class="hidden h-9 w-9 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground sm:grid"
            :aria-label="t('resellerConsole.common.toggleTheme')"
            @click="toggleTheme"
          >
            <Sun v-if="theme === 'dark'" class="h-4 w-4" />
            <Moon v-else class="h-4 w-4" />
          </button>

          <!-- Language Dropdown -->
          <Popover v-model:open="langOpen">
            <PopoverTrigger as-child>
              <button
                type="button"
                class="hidden h-9 items-center gap-1 rounded-lg px-2 text-xs font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground md:inline-flex"
                :aria-label="t('navbar.selectLanguage')"
              >
                <Languages class="h-4 w-4" />
                <span>{{ currentLocaleShort }}</span>
              </button>
            </PopoverTrigger>
            <PopoverContent align="end" class="w-36 rounded-xl border bg-card p-1.5 shadow-[var(--au-shadow-float)]">
              <button
                v-for="lang in languages"
                :key="lang.code"
                type="button"
                class="flex w-full items-center justify-between rounded-lg px-2.5 py-2 text-left text-xs transition-colors hover:bg-secondary"
                :class="appStore.locale === lang.code ? 'font-semibold text-primary' : 'text-muted-foreground'"
                @click="changeLanguage(lang.code)"
              >
                <span>{{ lang.name }}</span>
                <span v-if="appStore.locale === lang.code" class="h-1.5 w-1.5 rounded-full bg-primary" />
              </button>
            </PopoverContent>
          </Popover>

          <!-- Cart -->
          <RouterLink
            to="/cart"
            class="relative grid h-9 w-9 place-items-center rounded-lg text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
            :aria-label="t('navbar.cart')"
          >
            <ShoppingCart class="h-4 w-4" />
            <span
              v-if="cartCount > 0"
              class="absolute -right-0.5 -top-0.5 flex h-4 min-w-[16px] items-center justify-center rounded-full bg-primary px-1 text-[10px] font-bold text-primary-foreground"
            >
              {{ cartCount > 99 ? '99+' : cartCount }}
            </span>
          </RouterLink>

          <!-- Auth CTA / User Pill + Logout -->
          <template v-if="userAuthStore.isAuthenticated">
            <RouterLink
              to="/me"
              class="inline-flex h-9 items-center gap-1.5 rounded-full border border-border bg-card px-3 text-xs font-semibold text-foreground transition-colors hover:border-primary/40"
              :title="t('navbar.personalCenter')"
            >
              <User class="h-3.5 w-3.5 text-primary" />
              <span class="hidden max-w-[96px] truncate sm:inline">{{ userDisplayName }}</span>
            </RouterLink>
            <button
              type="button"
              class="hidden h-9 items-center gap-1 rounded-full border border-border bg-card px-2.5 text-xs font-medium text-muted-foreground transition-colors hover:border-destructive/40 hover:bg-destructive/10 hover:text-destructive sm:inline-flex"
              :aria-label="t('navbar.logout')"
              :title="t('navbar.logout')"
              @click="handleLogout"
            >
              <LogOut class="h-3.5 w-3.5 shrink-0" />
              <span class="hidden md:inline">{{ t('navbar.logout') }}</span>
            </button>
          </template>
          <RouterLink
            v-else
            to="/auth/login"
            class="au-btn-gradient inline-flex h-9 items-center rounded-full px-4 text-xs font-semibold"
          >
            {{ t('navbar.login') }}
          </RouterLink>

          <!-- Mobile Hamburger -->
          <button
            type="button"
            class="grid h-9 w-9 place-items-center rounded-lg text-muted-foreground hover:bg-secondary hover:text-foreground lg:hidden"
            :aria-label="t('aurora.nav.menu')"
            @click="mobileOpen = !mobileOpen"
          >
            <X v-if="mobileOpen" class="h-5 w-5" />
            <Menu v-else class="h-5 w-5" />
          </button>
        </div>
      </div>

      <!-- Mobile Drawer -->
      <div v-if="mobileOpen" class="border-t border-border bg-card px-4 py-4 shadow-xl lg:hidden">
        <div class="flex flex-col gap-1">
          <template v-for="item in navItems" :key="`m-${item.key}`">
            <RouterLink
              v-if="item.type === 'route'"
              :to="item.path"
              class="rounded-xl px-3 py-2.5 text-sm font-medium text-foreground hover:bg-secondary"
              @click="mobileOpen = false"
            >
              {{ item.label }}
            </RouterLink>
            <a
              v-else
              :href="item.path"
              :target="item.target"
              rel="noopener noreferrer"
              class="flex items-center justify-between rounded-xl px-3 py-2.5 text-sm font-medium text-foreground hover:bg-secondary"
              @click="mobileOpen = false"
            >
              <span>{{ item.label }}</span>
              <ExternalLink class="h-3.5 w-3.5 text-muted-foreground" />
            </a>
          </template>
          <template v-if="userAuthStore.isAuthenticated">
            <RouterLink
              to="/me"
              class="flex items-center gap-2 rounded-xl px-3 py-2.5 text-sm font-medium text-foreground hover:bg-secondary"
              @click="mobileOpen = false"
            >
              <User class="h-4 w-4 text-primary" />
              <span>{{ t('navbar.personalCenter') }}</span>
            </RouterLink>
            <button
              type="button"
              class="flex w-full items-center gap-2 rounded-xl px-3 py-2.5 text-left text-sm font-medium text-destructive hover:bg-destructive/10"
              @click="handleLogout"
            >
              <LogOut class="h-4 w-4 shrink-0" />
              <span>{{ t('navbar.logout') }}</span>
            </button>
          </template>
          <RouterLink
            v-else
            to="/guest/orders"
            class="rounded-xl px-3 py-2.5 text-sm font-medium text-foreground hover:bg-secondary"
            @click="mobileOpen = false"
          >
            {{ t('navbar.guestOrders') }}
          </RouterLink>
        </div>

        <div class="mt-3 flex items-center justify-between border-t border-border pt-3">
          <button
            type="button"
            class="inline-flex items-center gap-2 rounded-lg border border-border px-3 py-1.5 text-xs font-medium text-foreground"
            @click="toggleTheme"
          >
            <Sun v-if="theme === 'dark'" class="h-3.5 w-3.5" />
            <Moon v-else class="h-3.5 w-3.5" />
            <span>{{ t('resellerConsole.common.toggleTheme') }}</span>
          </button>
          <div class="flex items-center gap-1">
            <button
              v-for="lang in languages"
              :key="`m-lang-${lang.code}`"
              type="button"
              class="rounded-lg px-2 py-1 text-xs font-medium"
              :class="appStore.locale === lang.code ? 'bg-primary text-primary-foreground' : 'text-muted-foreground hover:bg-secondary'"
              @click="changeLanguage(lang.code)"
            >
              {{ lang.short }}
            </button>
          </div>
        </div>
      </div>
    </header>

    <!-- Page Body -->
    <main class="flex-1">
      <StorefrontBanner
        v-if="showGlobalBanner"
        position="home_hero"
        scope="global_only"
        default-style="pill"
        class="au-container pt-4"
      />
      <slot />
      <StorefrontBanner
        v-if="showGlobalBanner"
        position="home_bottom"
        scope="global_only"
        default-style="slim"
        class="au-container pb-4 pt-6"
      />
    </main>

    <!-- Global Pre-Footer Gradient CTA Banner -->
    <section v-if="showFooterCta" class="au-container mt-14 mb-8">
      <div class="au-cta-banner flex flex-col items-start justify-between gap-5 px-6 py-7 text-white md:flex-row md:items-center md:px-9">
        <div class="space-y-1.5">
          <h3 class="text-xl font-extrabold tracking-tight">{{ footerCtaTitle }}</h3>
          <p class="max-w-2xl text-sm text-white/85">{{ footerCtaSubtitle }}</p>
        </div>
        <div class="flex flex-wrap items-center gap-3 shrink-0">
          <RouterLink
            v-if="footerCtaPrimaryHref.startsWith('/')"
            :to="footerCtaPrimaryHref"
            class="inline-flex h-10 items-center rounded-full bg-white px-5 text-xs font-bold text-indigo-700 shadow-sm transition-transform hover:-translate-y-0.5"
          >
            {{ footerCtaPrimaryLabel }}
          </RouterLink>
          <a
            v-else-if="footerCtaPrimaryHref"
            :href="footerCtaPrimaryHref"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex h-10 items-center rounded-full bg-white px-5 text-xs font-bold text-indigo-700 shadow-sm transition-transform hover:-translate-y-0.5"
          >
            {{ footerCtaPrimaryLabel }}
          </a>
          <RouterLink
            v-if="footerCtaSecondaryHref.startsWith('/')"
            :to="footerCtaSecondaryHref"
            class="inline-flex h-10 items-center rounded-full border border-white/30 bg-white/10 px-5 text-xs font-semibold text-white backdrop-blur-xs transition-colors hover:bg-white/20"
          >
            {{ footerCtaSecondaryLabel }}
          </RouterLink>
          <a
            v-else-if="footerCtaSecondaryHref"
            :href="footerCtaSecondaryHref"
            target="_blank"
            rel="noopener noreferrer"
            class="inline-flex h-10 items-center rounded-full border border-white/30 bg-white/10 px-5 text-xs font-semibold text-white backdrop-blur-xs transition-colors hover:bg-white/20"
          >
            {{ footerCtaSecondaryLabel }}
          </a>
        </div>
      </div>
    </section>

    <!-- Always-Dark Navy Footer -->
    <footer class="au-footer-dark site-logo-dark-surface mt-auto">
      <div class="au-container py-11">
        <div class="grid grid-cols-1 gap-8 pb-8 border-b border-white/10 md:grid-cols-2 lg:grid-cols-5">
          <!-- Brand Pitch -->
          <div class="lg:col-span-2 space-y-3">
            <RouterLink to="/" class="inline-flex items-center gap-2.5 text-base font-extrabold text-white">
              <SiteBrand :name="brandSiteName" image-class="h-7 max-w-[140px] object-contain">
                <template #fallback>
                  <span class="au-btn-gradient grid h-7 w-7 place-items-center rounded-lg text-xs font-extrabold">
                    {{ brandInitial }}
                  </span>
                </template>
                <span>{{ brandSiteName }}</span>
              </SiteBrand>
            </RouterLink>
            <p class="max-w-sm text-xs leading-relaxed text-slate-400">
              {{ brandDescription || t('footer.description') }}
            </p>
            <div class="flex flex-wrap gap-2 pt-1">
              <RouterLink
                to="/about"
                class="inline-flex h-8 items-center gap-1.5 rounded-full border border-white/15 bg-white/5 px-3.5 text-xs font-medium text-slate-200 hover:bg-white/10"
              >
                <Headphones class="h-3.5 w-3.5 text-indigo-400" />
                <span>{{ t('aurora.footer.contactUs') }}</span>
              </RouterLink>
            </div>
          </div>

          <!-- Store Links -->
          <div>
            <h4 class="mb-3 text-xs font-bold tracking-wider text-white uppercase">{{ t('aurora.footer.store') }}</h4>
            <ul class="space-y-2 text-xs text-slate-400">
              <li><RouterLink to="/products" class="hover:text-white transition-colors">{{ t('nav.products') }}</RouterLink></li>
              <li><RouterLink to="/notice" class="hover:text-white transition-colors">{{ t('nav.notice') }}</RouterLink></li>
              <li v-if="smsEnabled"><RouterLink :to="appStore.smsVerifyPath" class="hover:text-white transition-colors">{{ t('aurora.nav.sms') }}</RouterLink></li>
              <li v-if="showInvoiceMenu"><RouterLink to="/invoice" class="hover:text-white transition-colors">{{ t('aurora.nav.invoice') }}</RouterLink></li>
            </ul>
          </div>

          <!-- Support Links -->
          <div>
            <h4 class="mb-3 text-xs font-bold tracking-wider text-white uppercase">{{ t('aurora.footer.support') }}</h4>
            <ul class="space-y-2 text-xs text-slate-400">
              <li><RouterLink to="/guest/orders" class="hover:text-white transition-colors">{{ t('navbar.guestOrders') }}</RouterLink></li>
              <li><RouterLink to="/about" class="hover:text-white transition-colors">{{ t('nav.about') }}</RouterLink></li>
              <li v-for="link in footerLinks.slice(0, 4)" :key="link.name">
                <a :href="link.url || '#'" :target="link.url ? '_blank' : undefined" rel="noopener noreferrer" class="hover:text-white transition-colors">
                  {{ link.name }}
                </a>
              </li>
            </ul>
          </div>

          <!-- Legal -->
          <div>
            <h4 class="mb-3 text-xs font-bold tracking-wider text-white uppercase">{{ t('aurora.footer.legal') }}</h4>
            <ul class="space-y-2 text-xs text-slate-400">
              <li><RouterLink to="/terms" class="hover:text-white transition-colors">{{ t('footer.terms') }}</RouterLink></li>
              <li><RouterLink to="/privacy" class="hover:text-white transition-colors">{{ t('footer.privacy') }}</RouterLink></li>
              <li v-if="cookieConsent.enabled.value">
                <button type="button" class="cursor-pointer hover:text-white transition-colors" @click="cookieConsent.openPreferences">
                  {{ t('footer.cookieSettings') }}
                </button>
              </li>
            </ul>
          </div>
        </div>

        <div class="flex flex-col items-center justify-between gap-3 pt-6 text-xs text-slate-400 sm:flex-row">
          <div>&copy; {{ currentYear }} {{ brandSiteName }}. {{ t('footer.rights') }}</div>
          <div class="inline-flex items-center gap-1 rounded-full border border-white/10 bg-white/5 p-1">
            <button
              v-for="lang in languages"
              :key="`f-lang-${lang.code}`"
              type="button"
              class="rounded-full px-2.5 py-1 text-[11px] font-medium transition-colors"
              :class="appStore.locale === lang.code ? 'bg-indigo-500 text-white' : 'text-slate-400 hover:text-white'"
              @click="changeLanguage(lang.code)"
            >
              {{ lang.short }}
            </button>
          </div>
        </div>
      </div>
    </footer>

    <div class="au-floating-dock pointer-events-none fixed right-4 z-40 flex flex-col items-end gap-3 sm:right-6">
      <BackToTop inline />
      <AuroraFloatingSupport inline />
    </div>
    <AuroraWelcomeModal />
    <AuroraEdgePromoTab v-if="route.name === 'home'" />
  </div>
</template>

<script setup lang="ts">
import SiteBrand from '../../../components/SiteBrand.vue'
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ClipboardList,
  ExternalLink,
  Headphones,
  Languages,
  LogOut,
  Menu,
  Moon,
  Search,
  ShoppingCart,
  Sun,
  User,
  X,
} from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import BackToTop from '../../../components/BackToTop.vue'
import { useAppStore } from '../../../stores/app'
import { useCartStore } from '../../../stores/cart'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useNavConfig } from '../../../composables/useNavConfig'
import { useFooterConfig } from '../../../composables/useFooterConfig'
import { useCookieConsent } from '../../../composables/useCookieConsent'
import { useTheme } from '../../../utils/theme'
import AuroraFloatingSupport from '../components/AuroraFloatingSupport.vue'
import AuroraWelcomeModal from '../components/AuroraWelcomeModal.vue'
import AuroraEdgePromoTab from '../components/AuroraEdgePromoTab.vue'
import StorefrontBanner from '../../../components/StorefrontBanner.vue'
import { isStorefrontGlobalBannerRoute } from '../../../utils/storefrontBanner'
import { buildAuroraThemeVars, isSafeAuroraHref, readAuroraConfig, resolveAuroraLocalized } from '../utils/auroraConfig'
import { lotteryAPI } from '../../../api'
import '../styles/aurora.css'

const { t } = useI18n()
const cookieConsent = useCookieConsent()
const route = useRoute()
const appStore = useAppStore()
const cartStore = useCartStore()
const userAuthStore = useUserAuthStore()
const { theme, toggleTheme } = useTheme()
const { primaryNavItems, showInvoiceMenu } = useNavConfig()
const {
  currentYear,
  brandSiteName,
  brandInitial,
  brandDescription,
  footerLinks,
} = useFooterConfig({ includeNotice: true })

const mobileOpen = ref(false)
const langOpen = ref(false)
const showGlobalBanner = computed(() => isStorefrontGlobalBannerRoute(route.name, route.path))

const languages = [
  { code: 'zh-CN', name: '简体中文', short: '简体' },
  { code: 'zh-TW', name: '繁體中文', short: '繁體' },
  { code: 'en-US', name: 'English', short: 'EN' },
]

const currentLocaleShort = computed(() => {
  const hit = languages.find((item) => item.code === appStore.locale)
  return hit?.short || '简体'
})

const changeLanguage = (code: string) => {
  appStore.setLocale(code)
  langOpen.value = false
}

const handleLogout = () => {
  mobileOpen.value = false
  userAuthStore.logout()
}

const cartCount = computed(() => cartStore.totalItems)
const userDisplayName = computed(() => {
  const user = userAuthStore.user as Record<string, any> | null
  return String(user?.display_name || user?.nickname || user?.email || t('navbar.personalCenter'))
})

const smsEnabled = computed(() => Boolean(appStore.config?.sms_verify_enabled))
const invoiceEnabled = computed(() => Boolean(appStore.config?.invoice_config?.enabled))
const lotteryEntryVisible = ref(false)

onMounted(() => {
  void lotteryAPI.getActive().then((res) => {
    const data = res.data?.data
    lotteryEntryVisible.value = Boolean(data && data.show_entry)
  }).catch(() => {
    lotteryEntryVisible.value = false
  })
})

const navItems = computed(() => {
  const items: Array<{ key: string; type: 'route' | 'link'; path: string; label: string; target?: string }> = primaryNavItems.value
    .filter((item) => item.path !== '/')
    .map((item) => ({
      key: item.key,
      type: item.type,
      path: item.path,
      label: item.label,
      target: item.target,
    }))
  if (smsEnabled.value && !items.some((item) => item.path === appStore.smsVerifyPath)) {
    items.splice(1, 0, {
      key: 'aurora-sms',
      type: 'route',
      path: appStore.smsVerifyPath,
      label: t('aurora.nav.sms'),
    })
  }
  if (lotteryEntryVisible.value && !items.some((item) => item.path === '/lottery')) {
    items.push({
      key: 'aurora-lottery',
      type: 'route',
      path: '/lottery',
      label: t('lottery.navLabel'),
    })
  }
  return items
})

const auroraCfg = computed(() => readAuroraConfig(appStore.config))
const auroraThemeVars = computed(() => buildAuroraThemeVars(
  auroraCfg.value.theme, theme.value === 'dark', appStore.config?.storefront_theme_color,
))

let appliedBodyVarKeys: string[] = []
const syncBodyThemeVars = (vars: Record<string, string>) => {
  if (typeof document === 'undefined') return
  for (const key of appliedBodyVarKeys) {
    if (!(key in vars)) {
      document.body.style.removeProperty(key)
    }
  }
  const nextKeys = Object.keys(vars)
  for (const key of nextKeys) {
    document.body.style.setProperty(key, vars[key]!)
  }
  appliedBodyVarKeys = nextKeys
}

watch(auroraThemeVars, (vars) => {
  syncBodyThemeVars(vars)
}, { immediate: true })

const footerCtaCfg = computed(() => auroraCfg.value.footer_cta)
const showFooterCta = computed(() => {
  if (footerCtaCfg.value?.enabled === false) return false
  const name = String(route.name || '')
  return !['login', 'register', 'forgot', 'checkout', 'payment'].includes(name)
})
const footerCtaTitle = computed(() =>
  resolveAuroraLocalized(footerCtaCfg.value?.title, appStore.locale, t('aurora.footerCta.title')),
)
const footerCtaSubtitle = computed(() =>
  resolveAuroraLocalized(footerCtaCfg.value?.subtitle, appStore.locale, t('aurora.footerCta.subtitle')),
)
const footerCtaPrimaryLabel = computed(() =>
  resolveAuroraLocalized(footerCtaCfg.value?.primary_label, appStore.locale, t('aurora.footerCta.primaryAction')),
)
const footerCtaPrimaryHref = computed(() => {
  const raw = String(footerCtaCfg.value?.primary_href || '').trim()
  if (isSafeAuroraHref(raw)) return raw
  return invoiceEnabled.value ? '/invoice' : '/products'
})
const footerCtaSecondaryLabel = computed(() =>
  resolveAuroraLocalized(footerCtaCfg.value?.secondary_label, appStore.locale, t('aurora.footerCta.secondaryAction')),
)
const footerCtaSecondaryHref = computed(() => {
  const raw = String(footerCtaCfg.value?.secondary_href || '').trim()
  return isSafeAuroraHref(raw) ? raw : '/about'
})

onMounted(() => {
  document.body.classList.add('aurora-tokens')
  syncBodyThemeVars(auroraThemeVars.value)
})

onUnmounted(() => {
  document.body.classList.remove('aurora-tokens')
  syncBodyThemeVars({})
})
</script>
