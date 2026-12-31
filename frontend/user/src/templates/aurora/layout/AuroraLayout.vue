<template>
  <div class="aurora-scope" :style="auroraThemeVars">
    <header class="au-header sticky top-0 z-50">
      <div class="au-container flex h-full items-center gap-1.5 lg:gap-6">
        <RouterLink
          to="/"
          class="au-brand-link inline-flex min-w-0 items-center gap-2 overflow-hidden text-base font-extrabold tracking-tight text-foreground hover:opacity-85"
          :title="brandSiteName"
        >
          <SiteBrand :name="brandSiteName" image-class="h-7 min-w-0 max-w-[132px] object-contain object-left">
            <template #fallback>
              <span class="au-brand-initial au-btn-gradient grid size-7 shrink-0 place-items-center rounded-lg text-xs font-extrabold shadow-xs">
                {{ brandInitial }}
              </span>
            </template>
            <span class="max-w-[11rem] truncate">{{ brandSiteName }}</span>
          </SiteBrand>
        </RouterLink>

        <!-- The shared side rebate control teleports here on narrow screens. -->
        <div id="sp-rebate-anchor" class="shrink-0 empty:hidden lg:hidden" />

        <div class="hidden min-w-0 flex-1 items-center gap-1 overflow-x-auto sp-scrollbar-hide lg:flex">
          <nav class="au-primary-nav flex shrink-0 items-center gap-1" :aria-label="t('nav.home')">
            <RouterLink to="/" exact-active-class="is-current">{{ t('nav.home') }}</RouterLink>
            <RouterLink v-if="showAll" to="/products" active-class="is-current">{{ t('spotlight.nav.allProducts') }}</RouterLink>
            <RouterLink v-if="entries.headerOffers" to="/promotions" active-class="is-current" :aria-label="t('spotlight.promotions.title')">
              <TicketPercent class="size-4" />{{ t('spotlight.promotions.shortTitle') }}
            </RouterLink>
            <RouterLink v-if="entries.headerLottery" to="/lottery" active-class="is-current">
              <Gift class="size-4" />{{ t('lottery.navLabel') }}
              <span v-if="entries.lotteryBadge" class="au-nav-count">
                <span class="sr-only">{{ t('lottery.remainingChances') }}</span>{{ entries.lotteryBadge }}
              </span>
            </RouterLink>
            <RouterLink v-if="entries.headerBlog" to="/blog" :class="{ 'is-current': blogActive }" :aria-current="blogActive ? 'page' : undefined">
              {{ t('nav.blog') }}
            </RouterLink>
          </nav>
          <HomeActivityCards v-if="activityMenu && desktop" variant="menu" :rebate-feed="menuRebateFeed" class="shrink-0" />
        </div>

        <div class="ml-auto flex shrink-0 items-center gap-0.5 sm:gap-1.5">
          <RouterLink
            v-if="smsEnabled"
            :to="appStore.smsVerifyPath"
            class="au-nav-tool"
            :aria-label="t('aurora.nav.sms')"
            :title="t('aurora.nav.sms')"
          >
            <MessageSquareText class="size-4" />
            <span class="hidden xl:inline">{{ t('aurora.nav.sms') }}</span>
          </RouterLink>
          <RouterLink
            to="/products"
            class="au-nav-tool"
            :aria-label="t('aurora.nav.search')"
            :title="t('aurora.nav.search')"
          >
            <Search class="size-[18px]" />
          </RouterLink>
          <RouterLink
            v-if="entries.headerCart"
            to="/cart"
            class="au-nav-tool relative"
            :aria-label="t('navbar.cart')"
          >
            <ShoppingCart class="size-[18px]" />
            <span class="au-nav-count absolute top-0 right-0">{{ cartCount > 99 ? '99+' : cartCount }}</span>
          </RouterLink>
          <RouterLink
            :to="ordersRoute"
            class="au-nav-orders inline-flex min-h-10 items-center justify-center gap-1.5 rounded-full border border-border bg-card px-3 text-[13px] font-medium whitespace-nowrap shadow-xs hover:border-primary/40"
            :aria-label="ordersLabel"
          >
            <ReceiptText class="size-4 text-muted-foreground" /><span>{{ ordersLabel }}</span>
          </RouterLink>
          <RouterLink v-if="!userAuthStore.isAuthenticated" to="/auth/login" class="au-btn-gradient hidden h-10 items-center rounded-full px-4 text-xs font-semibold lg:inline-flex">
            {{ t('navbar.login') }}
          </RouterLink>
          <SpotlightMenuDrawer
            v-model:open="menuOpen"
            :entries="entries"
            :blog-active="blogActive"
            :activity-menu="activityMenu"
            :rebate-feed="menuRebateFeed"
            :cart-count="cartCount"
            :points-summary="pointsSummary"
            :points-visible="showPoints"
          />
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
      <!-- The independent product URL shares the home feed but mounts no Home.vue. -->
      <template v-if="detailRebate">
        <SpotlightRebateDock v-if="detailRebate.mode === 'side'" :feed="detailRebate.feed" side />
        <div v-else-if="detailRebate.mode === 'stage'" class="au-container flex justify-center pt-4">
          <SpotlightRebateDock :feed="detailRebate.feed" :side="false" />
        </div>
        <HomeRebateBar v-else-if="detailRebate.feed.position !== 'below'" :feed="detailRebate.feed" class="au-container pt-4" />
      </template>
      <slot />
      <HomeRebateBar
        v-if="detailRebate?.mode === 'inline' && detailRebate.feed.position === 'below'"
        :feed="detailRebate.feed" class="au-container pb-6"
      />
      <StorefrontBanner
        v-if="showGlobalBanner"
        position="home_bottom"
        scope="global_only"
        default-style="slim"
        class="au-container pb-4 pt-6"
      />
    </main>

    <div class="au-floating-dock aurora-floating-support pointer-events-none fixed right-4 z-40 flex flex-col items-end gap-3 sm:right-6">
      <BackToTop inline />
      <AuroraFloatingSupport inline />
    </div>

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
              <WeChatContact
                :contact="contact"
                class="inline-flex h-8 items-center gap-1.5 rounded-full border border-white/15 bg-white/5 px-3.5 text-xs font-medium text-slate-200 hover:bg-white/10"
              />
              <RouterLink
                v-if="aboutEnabled"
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
              <li v-if="showAll"><RouterLink to="/products" class="hover:text-white transition-colors">{{ t('nav.products') }}</RouterLink></li>
              <li v-if="noticeEnabled"><RouterLink to="/notice" class="hover:text-white transition-colors">{{ t('nav.notice') }}</RouterLink></li>
              <li v-if="smsEnabled"><RouterLink :to="appStore.smsVerifyPath" class="hover:text-white transition-colors">{{ t('aurora.nav.sms') }}</RouterLink></li>
              <li v-if="showInvoiceMenu"><RouterLink to="/invoice" class="hover:text-white transition-colors">{{ t('aurora.nav.invoice') }}</RouterLink></li>
            </ul>
          </div>

          <!-- Support Links -->
          <div>
            <h4 class="mb-3 text-xs font-bold tracking-wider text-white uppercase">{{ t('aurora.footer.support') }}</h4>
            <ul class="space-y-2 text-xs text-slate-400">
              <li><RouterLink :to="ordersRoute" class="hover:text-white transition-colors">{{ ordersLabel }}</RouterLink></li>
              <li v-if="aboutEnabled"><RouterLink to="/about" class="hover:text-white transition-colors">{{ t('nav.about') }}</RouterLink></li>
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
              @click="appStore.setLocale(lang.code)"
            >
              {{ lang.short }}
            </button>
          </div>
        </div>
      </div>
    </footer>

    <AuroraWelcomeModal />
    <AuroraEdgePromoTab v-if="route.name === 'home'" />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, provide, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  Gift,
  Headphones,
  MessageSquareText,
  ReceiptText,
  Search,
  ShoppingCart,
  TicketPercent,
} from 'lucide-vue-next'
import { lotteryAPI } from '@/api/lottery'
import BackToTop from '@/components/BackToTop.vue'
import HomeActivityCards from '@/components/HomeActivityCards.vue'
import HomeRebateBar from '@/components/HomeRebateBar.vue'
import SiteBrand from '@/components/SiteBrand.vue'
import StorefrontBanner from '@/components/StorefrontBanner.vue'
import WeChatContact from '@/components/WeChatContact.vue'
import { useCookieConsent } from '@/composables/useCookieConsent'
import { useFooterConfig } from '@/composables/useFooterConfig'
import { useHomeActivitiesVisible } from '@/composables/useHomeActivitiesVisible'
import { provideLotteryEntry } from '@/composables/useLotteryEntry'
import { useNavConfig } from '@/composables/useNavConfig'
import { usePointsSummary } from '@/composables/usePointsSummary'
import { useRebateBar } from '@/composables/useRebateBar'
import { useAppStore } from '@/stores/app'
import { useCartStore } from '@/stores/cart'
import { useUserAuthStore } from '@/stores/userAuth'
import { ACTIVE_BLOG_PATH } from '@/utils/blog'
import { isSingleItemDirectType } from '@/utils/directPurchase'
import { isMemberView } from '@/utils/memberView'
import { spotlightRebateMode } from '@/utils/rebateBar'
import { isStorefrontGlobalBannerRoute } from '@/utils/storefrontBanner'
import { useTheme } from '@/utils/theme'
import SpotlightMenuDrawer from '../../spotlight/components/SpotlightMenuDrawer.vue'
import SpotlightRebateDock from '../../spotlight/components/SpotlightRebateDock.vue'
import { SPOTLIGHT_REBATE_FEED_KEY } from '../../spotlight/utils/spotlightContext'
import { spotlightMenuEntries } from '../../spotlight/utils/spotlightMenu'
import { useSpotlightOffers } from '../../spotlight/utils/useSpotlightOffers'
import AuroraFloatingSupport from '../components/AuroraFloatingSupport.vue'
import AuroraWelcomeModal from '../components/AuroraWelcomeModal.vue'
import AuroraEdgePromoTab from '../components/AuroraEdgePromoTab.vue'
import { auroraCatalogState, ensureAuroraCatalogLoaded, resetAuroraCatalogCache, useAuroraProducts } from '../utils/auroraCatalog'
import { buildAuroraThemeVars, isSafeAuroraHref, readAuroraConfig, resolveAuroraLocalized } from '../utils/auroraConfig'
import '../styles/aurora.css'
import '../styles/shared.css'
import '../styles/transactions.css'

const { t } = useI18n()
const cookieConsent = useCookieConsent()
const route = useRoute()
const appStore = useAppStore()
const cartStore = useCartStore()
const userAuthStore = useUserAuthStore()
const { theme } = useTheme()
const { blogEnabled, noticeEnabled, aboutEnabled, showInvoiceMenu } = useNavConfig()
const {
  currentYear,
  brandSiteName,
  brandInitial,
  brandDescription,
  contact,
  footerLinks,
} = useFooterConfig({ includeNotice: true })

const activeBlogPath = ref('')
provide(ACTIVE_BLOG_PATH, activeBlogPath)
const blogActive = computed(() => route.name === 'blog' || route.path === activeBlogPath.value)
const showGlobalBanner = computed(() => isStorefrontGlobalBannerRoute(route.name, route.path))
const auroraCfg = computed(() => readAuroraConfig(appStore.config))
const languages = [
  { code: 'zh-CN', short: '简体' },
  { code: 'zh-TW', short: '繁體' },
  { code: 'en-US', short: 'EN' },
]

const desktop = useMediaQuery('(min-width: 1024px)')
const menuOpen = ref(false)
const homeActivities = useHomeActivitiesVisible()
const activityMenu = useHomeActivitiesVisible('menu')
const rebateFeed = useRebateBar({ spotlight: true })
provide(SPOTLIGHT_REBATE_FEED_KEY, rebateFeed)
const detailRebate = computed(() => {
  const feed = rebateFeed.value
  if (route.name !== 'product-detail' || !feed) return null
  const mode = spotlightRebateMode(feed.settings, auroraCfg.value.rebate_dock)
  if (mode === 'activity' || (mode === 'inline' && !feed.items.length)) return null
  return { feed, mode }
})
const menuRebateFeed = computed(() => route.name === 'home' && rebateFeed.value?.position === 'activity' ? rebateFeed.value : null)
const lotteryChances = provideLotteryEntry(
  () => userAuthStore.token,
  lotteryAPI.getEntry,
  () => !appStore.isResellerTenant && !isMemberView(),
)
const { summary: pointsSummary, visible: showPoints } = usePointsSummary(() => menuOpen.value)
const smsEnabled = computed(() => Boolean(appStore.config?.sms_verify_enabled))
const invoiceEnabled = computed(() => Boolean(appStore.config?.invoice_config?.enabled))
const ordersRoute = computed(() => userAuthStore.isAuthenticated ? '/me/orders' : '/guest/orders')
const ordersLabel = computed(() => t(userAuthStore.isAuthenticated ? 'spotlight.nav.myOrders' : 'spotlight.nav.guestOrders'))
const cartCount = computed(() => cartStore.totalItems)
const products = useAuroraProducts()
const offers = useSpotlightOffers(() => products.value)
const showAll = computed(() => auroraCfg.value.show_all_products_entry !== false)
const hasCartableProducts = computed(() => auroraCatalogState.loaded && auroraCatalogState.products.some(
  product => !appStore.isResellerTenant || !isSingleItemDirectType(product?.fulfillment_type),
))
const entries = computed(() => spotlightMenuEntries({
  desktop: desktop.value,
  blogEnabled: blogEnabled.value,
  hasOffers: offers.value.length > 0,
  hasHomeActivities: homeActivities.value,
  activityMenu: activityMenu.value,
  lotteryChances: lotteryChances.value,
  cartCount: cartCount.value,
  hasCartableProducts: hasCartableProducts.value,
  showAll: showAll.value,
  hasProductNav: route.name === 'home' || route.name === 'products' || route.name === 'product-detail',
}))

watch([() => route.path, desktop], () => { menuOpen.value = false })
watch(() => userAuthStore.user?.id, () => {
  resetAuroraCatalogCache()
  void ensureAuroraCatalogLoaded()
})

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
  void ensureAuroraCatalogLoaded()
})

onUnmounted(() => {
  document.body.classList.remove('aurora-tokens')
  syncBodyThemeVars({})
})
</script>

<style scoped>
.au-primary-nav a,
.au-nav-tool {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  min-height: 40px;
  padding-inline: 12px;
  font-size: 13px;
  font-weight: 500;
  color: var(--au-ink-2);
  white-space: nowrap;
  border-radius: 12px;
}
.au-nav-tool { min-width: 44px; min-height: 44px; padding-inline: 7px; }
.au-nav-tool:hover, .au-primary-nav a:hover { color: var(--au-ink); background: var(--au-bg-subtle); }
.au-primary-nav a.is-current { color: var(--au-brand); background: var(--au-brand-soft); font-weight: 600; }
.au-nav-count {
  min-width: 17px;
  padding-inline: 4px;
  border-radius: 99px;
  text-align: center;
  font: 700 11px/17px var(--sp-font-sans);
  color: var(--au-brand);
  background: var(--au-brand-soft);
}
.au-nav-tool .au-nav-count { color: var(--au-bg-surface); background: var(--au-brand); }
@media (max-width: 639px) {
  .au-header .au-container { padding-inline: 12px 6px; }
  .au-nav-orders { min-height: 44px; padding-inline: 10px; font-size: 12px; }
  .au-brand-link:has(img) > span { max-width: 42%; }
}
@media (max-width: 369px) {
  .au-header .au-container { gap: 3px; }
  .au-brand-link { font-size: 14px; }
  .au-nav-orders { min-width: 44px; }
  .au-nav-orders span { display: none; }
}
@media (max-width: 450px) {
  .au-brand-initial { display: none; }
  .au-header:has(#sp-rebate-anchor > button) .au-nav-orders { min-width: 44px; }
  .au-header:has(#sp-rebate-anchor > button) .au-nav-orders span { display: none; }
  #sp-rebate-anchor :deep(:is(.tab-name, .tab-arrow)) { display: none; }
}
</style>
