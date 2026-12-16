<template>
  <div class="spotlight-scope">
    <!-- Minimal Airy Header (3-Zone Consistent Structure Across All Routes) -->
    <header class="sp-header sticky top-0 z-50">
      <div class="sp-container flex h-full items-center justify-between gap-3">
        <!-- Left: Brand Anchor -->
        <RouterLink
          to="/"
          class="inline-flex min-w-0 items-center gap-2.5 text-[16px] font-semibold tracking-[-0.025em] text-foreground transition-opacity hover:opacity-80"
          :title="brandSiteName"
        >
          <SiteBrand :name="brandSiteName" image-class="h-7 max-w-[132px] shrink-0 object-contain">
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
        <div class="hidden min-w-0 flex-1 justify-center px-2 lg:flex">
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
              to="/products"
              class="sp-pill-item inline-flex h-9 shrink-0 items-center px-3.5 text-[13px] font-medium"
              active-class="is-active font-semibold"
            >
              {{ t('spotlight.nav.allProducts') }}
            </RouterLink>
          </nav>
        </div>

        <!-- Right: Language, Theme, Smart Cart, Orders, Drawer -->
        <div class="flex shrink-0 items-center gap-1.5">
          <!-- Language Switcher -->
          <Popover v-model:open="langOpen">
            <PopoverTrigger as-child>
              <button
                type="button"
                class="hidden h-9 items-center gap-1.5 rounded-full px-2.5 sm:inline-flex text-xs font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
                :aria-label="t('navbar.selectLanguage')"
              >
                <Languages class="h-4 w-4" />
                <span>{{ currentLocaleShort }}</span>
              </button>
            </PopoverTrigger>
            <PopoverContent align="end" class="z-[10000] w-36 rounded-2xl border bg-card p-1.5 shadow-[var(--sp-shadow-float)]">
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

          <!-- Smart Cart (only shown when cart has items or store has cartable products) -->
          <RouterLink
            v-if="showCartEntry"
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

          <RouterLink
            to="/promotions"
            class="inline-flex h-9 w-9 items-center justify-center gap-1.5 rounded-full text-xs font-medium transition-colors hover:bg-secondary hover:text-foreground lg:w-auto lg:px-2.5"
            :class="hasOffers ? 'text-foreground' : 'text-muted-foreground'"
            active-class="!bg-secondary !text-foreground"
            :aria-label="t('spotlight.promotions.title')"
            :title="t('spotlight.promotions.title')"
          >
            <span class="relative">
              <TicketPercent class="h-4 w-4" />
              <span
                v-if="hasOffers"
                class="absolute -right-1 -top-1 h-1.5 w-1.5 rounded-full bg-[var(--sp-emerald)] ring-2 ring-background"
                aria-hidden="true"
              />
            </span>
            <span class="hidden lg:inline">{{ t('spotlight.promotions.shortTitle') }}</span>
          </RouterLink>

          <!-- My Orders Pill -->
          <RouterLink
            :to="ordersRoute"
            class="inline-flex h-9 items-center gap-1.5 rounded-full border border-border bg-card px-3 text-xs font-medium text-foreground shadow-[var(--sp-shadow-pill)] transition-colors hover:border-hairline-strong hover:bg-secondary/60 sm:px-3.5"
            :title="t('spotlight.nav.myOrders')"
          >
            <ReceiptText class="h-3.5 w-3.5 text-muted-foreground" />
            <span class="hidden sm:inline">{{ t('spotlight.nav.myOrders') }}</span>
          </RouterLink>

          <SpotlightMenuDrawer
            v-model:open="drawerOpen"
            :brand-name="brandSiteName"
            :products="drawerProductItems"
            :show-all="showAllProductsPill"
            :has-offers="hasOffers"
            :orders-route="ordersRoute"
            :show-cart="showCartEntry"
            :cart-count="cartCount"
            :chat-available="chatAvailable"
            :languages="languages"
            @update:open="exploreOpen = false"
            @chat="openChat"
            @select-product="handleHeaderSelectProduct"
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
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import {
  ArrowUpRight,
  ChevronDown,
  Languages,
  LayoutGrid,
  Moon,
  ReceiptText,
  ShoppingBag,
  Sun,
  TicketPercent,
} from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import BackToTop from '../../../components/BackToTop.vue'
import StorefrontBanner from '../../../components/StorefrontBanner.vue'
import { isStorefrontGlobalBannerRoute } from '../../../utils/storefrontBanner'
import { useAppStore } from '../../../stores/app'
import { useCartStore } from '../../../stores/cart'
import { useUserAuthStore } from '../../../stores/userAuth'
import { useLocalized } from '../../../composables/useProduct'
import WeChatContact from '@/components/WeChatContact.vue'
import { useFooterConfig } from '../../../composables/useFooterConfig'
import { isSingleItemDirectType } from '../../../utils/directPurchase'
import { getFirstImageUrl, getImageUrl } from '../../../utils/image'
import { useTheme } from '../../../utils/theme'
import SpotlightExplorePopover from '../components/SpotlightExplorePopover.vue'
import SpotlightMenuDrawer from '../components/SpotlightMenuDrawer.vue'
import { spotlightMenuPrice } from '../utils/spotlightMenu'
import { useSpotlightChat } from '../utils/useSpotlightChat'
import { useSpotlightOffers } from '../utils/useSpotlightOffers'
import {
  ensureSpotlightCatalogLoaded,
  resetSpotlightCatalogCache,
  prefetchSpotlightProductDetail,
  spotlightCatalogState,
} from '../utils/spotlightCatalog'
import {
  SPOTLIGHT_HEADER_SHOWCASE_KEY,
  type SpotlightHeaderShowcaseState,
} from '../utils/spotlightContext'
import {
  buildSpotlightMonogram,
  buildSpotlightProductRoute,
  orderSpotlightProducts,
} from '../utils/spotlightShowcase'
import {
  getProductRoutePath,
  isProductEntryVisible,
  isProductRoutePathActive,
} from '../../../utils/productRoute'
import '../styles/spotlight.css'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const cartStore = useCartStore()
const userAuthStore = useUserAuthStore()
const { getLocalizedText, siteCurrency } = useLocalized()
const { theme, toggleTheme } = useTheme()
const {
  currentYear,
  brandSiteName,
  brandInitial,
  contact,
  footerLinks,
} = useFooterConfig({ includeNotice: true })

const drawerOpen = ref(false)
const { chatAvailable, openChat } = useSpotlightChat(drawerOpen)
const showGlobalBanner = computed(() => isStorefrontGlobalBannerRoute(route.name, route.path))
const exploreOpen = ref(false)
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

const spotlightConfig = computed<Record<string, any>>(
  () => (appStore.config?.spotlight_config as Record<string, any> | undefined) || {},
)

const headerMaxProducts = computed(() => {
  const raw = Number(spotlightConfig.value.header_max_products)
  if (Number.isFinite(raw) && raw >= 1 && raw <= 6) return Math.floor(raw)
  return 4
})

const showAllProductsPill = computed(() => spotlightConfig.value.show_all_products_entry !== false)

const orderedCatalogProducts = computed(() =>
  orderSpotlightProducts(
    spotlightCatalogState.products.filter((item: any) => isProductEntryVisible(item, smsEnabled.value)),
    spotlightConfig.value.pinned_product_slugs,
  ),
)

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

const drawerProductItems = computed(() =>
  orderedCatalogProducts.value.slice(0, 6).map((item) => {
    const pill = mapProductPill(item)
    const { amount, starting } = spotlightMenuPrice(item, siteCurrency.value)
    return {
      ...pill,
      active: isProductPillActive(pill.slug, pill.routePath),
      priceLabel: starting ? t('spotlight.nav.fromPrice', { price: amount }) : amount,
    }
  }),
)

const handleHeaderSelectProduct = (slug: string) => {
  exploreOpen.value = false
  drawerOpen.value = false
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
  drawerOpen.value = false
  if (orderedCatalogProducts.value.length <= headerMaxProducts.value) {
    handleViewAllCatalog()
    return
  }
  exploreOpen.value = !exploreOpen.value
}

const handleViewAllCatalog = () => {
  exploreOpen.value = false
  drawerOpen.value = false
  void router.push('/products')
}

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

const cartCount = computed(() => cartStore.totalItems)
const hasCartableProducts = computed(() => {
  if (!spotlightCatalogState.loaded) return false
  return spotlightCatalogState.products.some(
    (item: any) => !isSingleItemDirectType(item?.fulfillment_type),
  )
})
const showCartEntry = computed(() => cartCount.value > 0 || hasCartableProducts.value)

const ordersRoute = computed(() => (userAuthStore.isAuthenticated ? '/me/orders' : '/guest/orders'))

const smsEnabled = computed(() => Boolean(appStore.config?.sms_verify_enabled))

const visibleFooterLinks = computed(() => footerLinks.value.slice(0, 4))

watch(
  () => route.fullPath,
  () => {
    exploreOpen.value = false
    drawerOpen.value = false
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
