<template>
  <div class="spotlight-scope">
    <!-- Minimal Airy Header (3-Zone Consistent Structure Across All Routes) -->
    <header class="sp-header sticky top-0 z-50">
      <div class="sp-container flex h-full items-center justify-between gap-1.5 lg:gap-3">
        <!-- Left: Brand Anchor -->
        <RouterLink
          to="/"
          class="sp-header-brand inline-flex min-w-0 items-center gap-2.5 text-[16px] font-semibold tracking-[-0.025em] text-foreground transition-opacity hover:opacity-80"
          :title="brandSiteName"
        >
          <SiteBrand :name="brandSiteName" image-class="h-6 min-w-0 max-w-[112px] object-contain object-left lg:h-7 lg:max-w-[132px]">
            <template #fallback>
              <span
                class="grid h-7 w-7 shrink-0 place-items-center rounded-[9px] bg-foreground text-xs font-bold text-background shadow-xs"
              >
                {{ brandInitial }}
              </span>
            </template>
            <span class="max-w-[36vw] truncate sm:max-w-[11rem]">{{ brandSiteName }}</span>
          </SiteBrand>
        </RouterLink>

        <div id="sp-rebate-anchor" class="mr-auto shrink-0 empty:hidden lg:hidden" />

        <!-- Center (Desktop): Persistent Guided Product + Explore Pill -->
        <div class="hidden min-w-0 flex-1 px-2 lg:flex" :class="{ 'gap-2 overflow-x-auto sp-scrollbar-hide justify-start': activityMenu, 'justify-center': !activityMenu }">
          <nav
            v-if="headerProductItems.length > 0"
            class="sp-pill-rail inline-flex max-w-full items-center gap-1 overflow-x-auto sp-scrollbar-hide"
            :aria-label="t('spotlight.nav.catalog')"
          >
            <button
              v-for="item in headerProductItems"
              :key="item.slug"
              type="button"
              class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-2 px-3.5 text-[13px] font-medium"
              :class="{ 'is-active font-semibold': isProductPillActive(item.slug, item.routePath) }"
              :aria-pressed="isProductPillActive(item.slug, item.routePath)"
              @mouseenter="!item.routePath && prefetchSpotlightProductDetail(item.slug)"
              @focus="!item.routePath && prefetchSpotlightProductDetail(item.slug)"
              @click="handleHeaderSelectProduct(item.slug)"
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

            <template v-if="showAllProductsPill">
              <span class="mx-0.5 h-4 w-px shrink-0 bg-border/90" aria-hidden="true" />
              <button
                type="button"
                class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-1.5 px-3.5 text-[13px] font-medium"
                :class="{ 'is-active font-semibold': isCatalogOrExploreActive }"
                :aria-expanded="orderedCatalogProducts.length > headerMaxProducts ? exploreOpen : undefined"
                @click="toggleExplorePopover"
              >
                <LayoutGrid class="h-3.5 w-3.5 opacity-75" />
                <span>{{ t('spotlight.nav.allProducts') }}</span>
                <ChevronDown
                  v-if="orderedCatalogProducts.length > headerMaxProducts"
                  class="h-3.5 w-3.5 opacity-60 transition-transform duration-150"
                  :class="{ 'rotate-180': exploreOpen }"
                />
              </button>
            </template>
          </nav>

          <!-- Fallback Minimal Nav when catalog has no published products yet -->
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
              v-if="showAllProductsPill"
              to="/products"
              class="sp-pill-item inline-flex h-9 shrink-0 items-center px-3.5 text-[13px] font-medium"
              active-class="is-active font-semibold"
            >
              {{ t('spotlight.nav.allProducts') }}
            </RouterLink>
          </nav>
          <HomeActivityCards v-if="activityMenu && desktop" variant="menu" :rebate-feed="menuRebateFeed" class="shrink-0" />
        </div>

        <div class="ml-auto flex shrink-0 items-center gap-1.5">
          <RouterLink
            v-if="entries.headerOffers" to="/promotions"
            class="inline-flex h-10 items-center gap-1.5 rounded-full px-2.5 text-[13px] font-medium transition-colors hover:bg-secondary"
            active-class="bg-secondary" :aria-label="t('spotlight.promotions.title')"
          >
            <span class="relative">
              <TicketPercent class="size-[18px]" />
              <span class="absolute -right-1 -top-1 size-1.5 rounded-full bg-[var(--sp-emerald)] ring-2 ring-background" aria-hidden="true" />
            </span>
            {{ t('spotlight.promotions.shortTitle') }}
          </RouterLink>
          <RouterLink
            v-if="entries.headerLottery" to="/lottery"
            class="inline-flex h-10 items-center gap-1.5 whitespace-nowrap rounded-full px-2.5 text-[13px] font-medium transition-colors hover:bg-secondary"
            active-class="bg-secondary"
          >
            <Gift class="size-[18px] text-[var(--sp-accent)]" aria-hidden="true" />
            {{ t('lottery.navLabel') }}
            <span v-if="entries.lotteryBadge" class="min-w-4 rounded-full bg-[var(--sp-accent)] px-1 text-center text-[11px] font-semibold leading-4 text-white tabular-nums">
              <span class="sr-only">{{ t('lottery.remainingChances') }}</span>{{ entries.lotteryBadge }}
            </span>
          </RouterLink>
          <RouterLink
            v-if="entries.headerCart" to="/cart"
            class="relative grid size-10 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
            :aria-label="t('navbar.cart')" :title="t('navbar.cart')"
          >
            <ShoppingBag class="size-[18px]" />
            <span class="absolute top-0.5 right-0 grid h-4 min-w-4 place-items-center rounded-full bg-foreground px-1 text-[10px] font-semibold tabular-nums text-background">
              {{ cartCount > 99 ? '99+' : cartCount }}
            </span>
          </RouterLink>
          <RouterLink
            :to="ordersRoute"
            class="sp-orders inline-flex min-h-10 items-center gap-1.5 rounded-full border border-border bg-card px-3 text-[13px] font-medium whitespace-nowrap shadow-[var(--sp-shadow-pill)] transition-colors hover:bg-secondary/60 lg:px-3.5"
          >
            <ReceiptText class="size-4 text-[var(--sp-ink-2)]" />
            {{ userAuthStore.isAuthenticated ? t('spotlight.nav.myOrders') : t('spotlight.nav.guestOrders') }}
          </RouterLink>
          <RouterLink
            v-if="!userAuthStore.isAuthenticated"
            to="/auth/login"
            class="hidden min-h-10 items-center gap-1.5 rounded-full bg-foreground px-3.5 text-[13px] font-semibold text-background whitespace-nowrap shadow-[var(--sp-shadow-pill)] transition-opacity hover:opacity-90 lg:inline-flex"
          >
            <span>{{ registrationEnabled ? t('spotlight.nav.loginRegister') : t('navbar.login') }}</span>
            <span
              v-if="registrationEnabled && pointsBonus"
              class="rounded-full bg-emerald-500/20 px-1.5 py-0.5 text-[11px] font-semibold leading-none text-emerald-300 tabular-nums dark:bg-emerald-600/20 dark:text-emerald-700"
            >
              {{ t('spotlight.nav.headerBonus', { n: pointsBonus }) }}
            </span>
          </RouterLink>
          <SpotlightMenuDrawer
            v-model:open="menuOpen"
            :entries="entries"
            :activity-menu="activityMenu"
            :rebate-feed="menuRebateFeed"
            :cart-count="cartCount"
            :points-summary="pointsSummary"
            :points-visible="showPoints"
            :points-bonus="pointsBonus"
            @update:open="exploreOpen = false"
          />
        </div>
      </div>
    </header>

    <!-- Desktop Quick-Browse Category & Product Popover -->
    <SpotlightExplorePopover
      :open="exploreOpen"
      :products="orderedCatalogProducts"
      :categories="spotlightCatalogState.categories"
      :selected-slug="activeProductSlug"
      @close="exploreOpen = false"
      @hover-product="prefetchSpotlightProductDetail"
      @select-product="handleHeaderSelectProduct"
      @view-all="handleViewAllCatalog"
    />

    <!-- Main Content -->
    <main class="flex flex-1 flex-col">
      <StorefrontBanner
        v-if="showGlobalBanner"
        position="home_hero"
        scope="global_only"
        default-style="pill"
        class="sp-container pt-4"
      />
      <slot />
      <StorefrontBanner
        v-if="showGlobalBanner"
        position="home_bottom"
        scope="global_only"
        default-style="slim"
        class="sp-container pb-6 pt-2"
      />
    </main>

    <!-- Ultra-Minimal Single-Bar Footer -->
    <footer class="sp-footer mt-auto">
      <div class="sp-container flex min-h-[62px] flex-wrap items-center justify-between gap-x-6 gap-y-2 py-4 text-[12px] text-muted-foreground">
        <div>&copy; {{ currentYear }} {{ brandSiteName }}</div>

        <div class="flex flex-wrap items-center gap-x-5 gap-y-1.5">
          <WeChatContact :contact="contact" class="inline-flex items-center gap-1.5 py-1.5 transition-colors hover:text-foreground" />
          <RouterLink to="/terms" class="transition-colors hover:text-foreground">{{ t('footer.terms') }}</RouterLink>
          <RouterLink to="/privacy" class="transition-colors hover:text-foreground">{{ t('footer.privacy') }}</RouterLink>
          <button
            v-if="cookieConsent.enabled.value"
            type="button"
            class="cursor-pointer transition-colors hover:text-foreground"
            @click="cookieConsent.openPreferences"
          >
            {{ t('footer.cookieSettings') }}
          </button>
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
import SiteBrand from '../../../components/SiteBrand.vue'
import { computed, onMounted, onUnmounted, provide, reactive, ref, watch } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight,
  ChevronDown,
  Gift,
  LayoutGrid,
  ReceiptText,
  ShoppingBag,
  TicketPercent,
} from 'lucide-vue-next'
import BackToTop from '../../../components/BackToTop.vue'
import StorefrontBanner from '../../../components/StorefrontBanner.vue'
import { isStorefrontGlobalBannerRoute } from '../../../utils/storefrontBanner'
import { useAppStore } from '../../../stores/app'
import { useCartStore } from '../../../stores/cart'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useLocalized } from '../../../composables/useProduct'
import WeChatContact from '@/components/WeChatContact.vue'
import { useFooterConfig } from '../../../composables/useFooterConfig'
import { useCookieConsent } from '../../../composables/useCookieConsent'
import HomeActivityCards from '../../../components/HomeActivityCards.vue'
import { usePointsSummary } from '../../../composables/usePointsSummary'
import { useRebateBar } from '../../../composables/useRebateBar'
import { useHomeActivitiesVisible } from '../../../composables/useHomeActivitiesVisible'
import { provideLotteryEntry } from '../../../composables/useLotteryEntry'
import { lotteryAPI } from '../../../api/lottery'
import { isSingleItemDirectType } from '../../../utils/directPurchase'
import { getFirstImageUrl, getImageUrl } from '../../../utils/image'
import SpotlightExplorePopover from '../components/SpotlightExplorePopover.vue'
import SpotlightMenuDrawer from '../components/SpotlightMenuDrawer.vue'
import { spotlightMenuEntries } from '../utils/spotlightMenu'
import { useSpotlightOffers } from '../utils/useSpotlightOffers'
import {
  ensureSpotlightCatalogLoaded,
  resetSpotlightCatalogCache,
  prefetchSpotlightProductDetail,
  spotlightCatalogState,
  useSpotlightProducts,
} from '../utils/spotlightCatalog'
import {
  SPOTLIGHT_HEADER_SHOWCASE_KEY,
  SPOTLIGHT_REBATE_FEED_KEY,
  type SpotlightHeaderShowcaseState,
} from '../utils/spotlightContext'
import {
  buildSpotlightMonogram,
  buildSpotlightProductRoute,
} from '../utils/spotlightShowcase'
import {
  getProductRoutePath,
  isProductRoutePathActive,
} from '../../../utils/productRoute'
import '../styles/spotlight.css'

const { t } = useI18n()
const cookieConsent = useCookieConsent()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const cartStore = useCartStore()
const userAuthStore = useUserAuthStore()
const { getLocalizedText } = useLocalized()
const {
  currentYear,
  brandSiteName,
  brandInitial,
  contact,
  footerLinks,
} = useFooterConfig({ includeNotice: true })

const desktop = useMediaQuery('(min-width: 1024px)')
const menuOpen = ref(false)
const homeActivities = useHomeActivitiesVisible()
const activityMenu = useHomeActivitiesVisible('menu')
const rebateFeed = useRebateBar({ spotlight: true })
provide(SPOTLIGHT_REBATE_FEED_KEY, rebateFeed)
const menuRebateFeed = computed(() => route.name === 'home' && rebateFeed.value?.settings.spotlight?.mode === 'activity' ? rebateFeed.value : null)
const lotteryChances = provideLotteryEntry(() => userAuthStore.token, lotteryAPI.getEntry)
const registrationEnabled = computed(() => appStore.config?.registration_enabled !== false)
const { summary: pointsSummary, visible: showPoints, bonus: pointsBonus } = usePointsSummary(
  () => (!userAuthStore.isAuthenticated && desktop.value && registrationEnabled.value) || menuOpen.value,
)
const showGlobalBanner = computed(() => route.name !== 'product-detail' && isStorefrontGlobalBannerRoute(route.name, route.path))
const exploreOpen = ref(false)

const headerShowcase = reactive<SpotlightHeaderShowcaseState>({
  active: false,
  items: [],
  selectedSlug: '',
  hasMore: false,
  hiddenCount: 0,
  onSelect: null,
})

provide(SPOTLIGHT_HEADER_SHOWCASE_KEY, headerShowcase)

const spotlightConfig = computed<Record<string, any>>(
  () => (appStore.config?.spotlight_config as Record<string, any> | undefined) || {},
)

const headerMaxProducts = computed(() => {
  const raw = Number(spotlightConfig.value.header_max_products)
  if (Number.isFinite(raw) && raw >= 1 && raw <= 6) return Math.floor(raw)
  return 4
})

const showAllProductsPill = computed(() => spotlightConfig.value.show_all_products_entry !== false)

const orderedCatalogProducts = useSpotlightProducts()

const offers = useSpotlightOffers(() => orderedCatalogProducts.value)
const hasOffers = computed(() => offers.value.length > 0)

const mapProductPill = (item: any) => {
  const title = getLocalizedText(item?.title) || String(item?.slug || '')
  const image =
    getFirstImageUrl(item?.images) || (item?.category?.icon ? getImageUrl(item.category.icon) : '')
  const routePath = getProductRoutePath(item)
  return {
    slug: String(item?.slug || ''),
    routePath,
    title,
    image,
    monogram: buildSpotlightMonogram(title),
  }
}

const headerProductItems = computed(() =>
  orderedCatalogProducts.value.slice(0, headerMaxProducts.value).map(mapProductPill),
)

const isShowcaseRoute = computed(() =>
  route.name === 'home' || route.name === 'product-detail',
)

const activeProductSlug = computed(() => {
  if (headerShowcase.active && headerShowcase.selectedSlug) {
    return headerShowcase.selectedSlug
  }
  if (route.name === 'product-detail') {
    return String(route.params.slug || '').trim()
  }
  return ''
})

const isProductPillActive = (slug: string, routePath?: string) => {
  if (routePath) {
    return isProductRoutePathActive(routePath, route.path)
  }
  if (!isShowcaseRoute.value) return false
  return Boolean(slug) && slug.toLowerCase() === activeProductSlug.value.toLowerCase()
}

const isCatalogOrExploreActive = computed(() =>
  exploreOpen.value || route.name === 'products' || route.name === 'category-products',
)

const handleHeaderSelectProduct = (slug: string) => {
  exploreOpen.value = false
  menuOpen.value = false
  const matched = orderedCatalogProducts.value.find(
    (item: any) => String(item?.slug || '').trim().toLowerCase() === String(slug || '').trim().toLowerCase(),
  )
  const directRoute = getProductRoutePath(matched)
  if (directRoute) {
    void router.push(directRoute)
    return
  }
  if (headerShowcase.active && headerShowcase.onSelect) {
    headerShowcase.onSelect(slug)
    return
  }
  void router.push(buildSpotlightProductRoute(slug, route.query))
}

const toggleExplorePopover = () => {
  menuOpen.value = false
  if (orderedCatalogProducts.value.length <= headerMaxProducts.value) {
    handleViewAllCatalog()
    return
  }
  exploreOpen.value = !exploreOpen.value
}

const handleViewAllCatalog = () => {
  exploreOpen.value = false
  menuOpen.value = false
  void router.push('/products')
}

const cartCount = computed(() => cartStore.totalItems)
const hasCartableProducts = computed(() => {
  if (!spotlightCatalogState.loaded) return false
  return spotlightCatalogState.products.some(
    (item: any) => !appStore.isResellerTenant || !isSingleItemDirectType(item?.fulfillment_type),
  )
})
const entries = computed(() => spotlightMenuEntries({
  desktop: desktop.value,
  hasOffers: hasOffers.value,
  hasHomeActivities: homeActivities.value,
  activityMenu: activityMenu.value,
  lotteryChances: lotteryChances.value,
  cartCount: cartCount.value,
  hasCartableProducts: hasCartableProducts.value,
  showAll: showAllProductsPill.value,
  hasProductNav: isShowcaseRoute.value || route.name === 'products',
}))

const ordersRoute = computed(() => (userAuthStore.isAuthenticated ? '/me/orders' : '/guest/orders'))

const visibleFooterLinks = computed(() => footerLinks.value.slice(0, 4))

watch(
  [() => route.fullPath, desktop],
  () => {
    exploreOpen.value = false
    menuOpen.value = false
  },
)

watch(() => userAuthStore.user?.id, () => {
  resetSpotlightCatalogCache()
  void ensureSpotlightCatalogLoaded()
})

onMounted(() => {
  document.body.classList.add('spotlight-tokens')
  void ensureSpotlightCatalogLoaded()
})

onUnmounted(() => {
  document.body.classList.remove('spotlight-tokens')
})
</script>
