<template>
  <Products v-if="isCatalog" />
  <div v-else class="pb-24 lg:pb-10">
    <section class="au-page-hero">
      <div class="au-grid-bg" aria-hidden="true" />
      <div class="relative flex flex-col gap-3 py-3 lg:gap-5 lg:py-7">
        <HomeRebateBar v-if="rebateBar?.position === 'above'" :feed="rebateBar" class="au-container" />
        <StorefrontBanner position="home_hero" default-style="slim" class="au-container" />
        <HomeActivityCards v-if="isShowcaseRoute" variant="pills" :rebate-feed="rebateMode === 'activity' ? rebateFeed : null"
          class="au-container" :class="{ 'order-last': auroraCfg.activities_position === 'bottom' }" />
        <div v-if="rebateFeed && (rebateMode === 'stage' || rebateMode === 'side')" class="au-container flex justify-center">
          <SpotlightRebateDock :feed="rebateFeed" :side="rebateMode === 'side'" />
        </div>
        <ProductDetail v-if="activeSlug" :home-slug="activeSlug" />
        <div v-else-if="loading" class="au-container grid gap-5 lg:grid-cols-2" aria-busy="true">
          <div class="au-card h-28 animate-pulse lg:h-96" />
          <div class="au-card h-96 animate-pulse" />
        </div>
        <div v-else-if="!catalog.loaded" class="au-container py-10 text-center">
          <p>{{ t('spotlight.promotions.retryHint') }}</p>
          <button type="button" class="au-btn-gradient mt-3 rounded-xl px-5 py-3" @click="ensureAuroraCatalogLoaded(true)">{{ t('spotlight.promotions.refresh') }}</button>
        </div>
        <HomeRebateBar v-if="rebateBar?.position === 'middle'" :feed="rebateBar" class="au-container" />
      </div>
    </section>

    <section class="au-container mt-6">
      <div class="au-card grid items-center gap-5 p-5 sm:p-7 lg:grid-cols-[2fr_3fr]">
          <div class="min-w-0 space-y-3">
            <div class="inline-flex items-center gap-2 rounded-full border border-primary/25 bg-primary/10 px-3 py-1 text-xs font-semibold text-primary">
              <span class="h-1.5 w-1.5 rounded-full bg-primary" />
              <span>{{ heroBadge }}</span>
            </div>

            <h2 class="text-xl font-bold tracking-tight text-foreground sm:text-2xl">
              <template v-if="heroHighlight && heroTitle.includes(heroHighlight)">
                <span>{{ heroTitleParts.before }}</span>
                <span class="bg-gradient-to-r from-indigo-600 to-violet-600 bg-clip-text text-transparent dark:from-indigo-400 dark:to-violet-300">
                  {{ heroHighlight }}
                </span>
                <span>{{ heroTitleParts.after }}</span>
              </template>
              <template v-else>
                {{ heroTitle }}
              </template>
            </h2>

            <p class="max-w-lg text-sm leading-relaxed text-muted-foreground sm:text-[15px]">
              {{ heroSubtitle }}
            </p>
          </div>
          <div class="min-w-0 space-y-3">
            <!-- Search Bar -->
            <form class="flex items-center gap-2 rounded-2xl border border-border bg-card p-1.5 shadow-[var(--au-shadow-card)] focus-within:border-primary/50" @submit.prevent="submitSearch">
              <Search class="ml-2.5 h-4 w-4 shrink-0 text-muted-foreground" />
              <input
                v-model="searchQuery"
                type="search"
                :placeholder="t('aurora.hero.searchPlaceholder')"
                class="h-9 min-w-0 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
              />
              <button
                type="submit"
                class="au-btn-gradient inline-flex h-9 shrink-0 items-center rounded-xl px-4 text-xs font-semibold"
              >
                {{ t('aurora.hero.searchButton') }}
              </button>
            </form>

            <!-- Hot Category Pills -->
            <div v-if="hotCategories.length" class="flex flex-wrap items-center gap-1.5 text-xs">
              <span class="text-muted-foreground">{{ t('aurora.hero.hotLabel') }}</span>
              <RouterLink
                v-for="cat in hotCategories"
                :key="cat.id"
                :to="`/categories/${cat.slug}`"
                class="rounded-full border border-border bg-card px-2.5 py-1 font-medium text-foreground transition-colors hover:border-primary/40 hover:text-primary"
              >
                {{ getLocalizedText(cat.name) }}
              </RouterLink>
            </div>

            <!-- 4 Trust Badges -->
            <div class="grid grid-cols-2 gap-2 pt-1 sm:grid-cols-4">
              <div
                v-for="(badge, idx) in trustBadges"
                :key="idx"
                class="flex items-center gap-1.5 rounded-xl border border-border/80 bg-card/85 px-2.5 py-2 text-xs font-medium text-foreground"
              >
                <ShieldCheck class="h-3.5 w-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
                <span class="truncate">{{ badge }}</span>
              </div>
            </div>

            <!-- Inline Invoice & Purchase Notes Strip -->
            <div class="flex flex-wrap items-center gap-3 pt-1 text-xs">
              <RouterLink
                v-if="invoiceEnabled"
                to="/invoice"
                class="inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-primary/8 px-3 py-1.5 font-medium text-foreground hover:border-primary/50"
              >
                <FileText class="h-3.5 w-3.5 text-primary" />
                <span>{{ t('aurora.hero.invoiceBanner') }}</span>
                <span class="font-semibold text-primary">{{ t('aurora.hero.learnMore') }} →</span>
              </RouterLink>
              <RouterLink
                :to="invoiceEnabled ? '/invoice#notes' : '/about'"
                class="font-semibold text-muted-foreground hover:text-primary"
              >
                {{ t('aurora.hero.purchaseNotes') }} →
              </RouterLink>
            </div>
          </div>
      </div>
    </section>
    <AnnouncementModal v-if="announcement" :announcement="announcement" v-model:visible="showAnnouncement" />

    <!-- Business Overview Bento Row -->
    <AuroraBentoOverview
      :categories="bentoCategories"
      :spotlight="auroraCfg.bento_spotlight"
      :locale="appStore.locale"
      :currency="siteCurrency"
      :format-price="formatPrice"
    />

    <!-- Featured Products 5-Column Grid -->
    <section class="au-container au-reveal mt-12">
      <div class="mb-5 flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 class="text-xl font-extrabold tracking-tight text-foreground">{{ t('aurora.featured.title') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('aurora.featured.subtitle') }}</p>
        </div>
        <RouterLink to="/products" class="inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline">
          <span>{{ t('aurora.featured.viewAll') }}</span>
          <ArrowRight class="h-3.5 w-3.5" />
        </RouterLink>
      </div>

      <div v-if="loading" class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <div v-for="n in 3" :key="n" class="au-card h-80 animate-pulse" />
      </div>
      <div v-else class="grid" :class="featuredGridClass">
        <AuroraProductCard
          v-for="product in featuredProducts"
          :key="product.id"
          :product="product"
          @buy="handleBuyProduct"
        />
      </div>
    </section>

    <HomeRebateBar v-if="rebateBar?.position === 'below'" :feed="rebateBar" class="au-container mt-6" />

    <!-- Brand Soul & Interactive Live Direct Engine Showcase -->
    <AuroraSoulShowcase :invoice-enabled="invoiceEnabled" />

    <!-- Latest Updates / Notice Strip -->
    <section v-if="notices.length" class="au-container au-reveal mt-12">
      <div class="mb-5 flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 class="text-xl font-extrabold tracking-tight text-foreground">{{ t('aurora.updates.title') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('aurora.updates.subtitle') }}</p>
        </div>
        <RouterLink to="/notice" class="inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline">
          <span>{{ t('aurora.updates.viewAll') }}</span>
          <ArrowRight class="h-3.5 w-3.5" />
        </RouterLink>
      </div>

      <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
        <RouterLink
          v-for="post in notices"
          :key="post.id"
          :to="`/blog/${post.slug}`"
          class="au-card au-card-hover flex flex-col justify-between p-4"
        >
          <div>
            <div class="flex items-center justify-between gap-2">
              <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-bold text-amber-700 dark:text-amber-300">
                {{ t('aurora.updates.noticeTag') }}
              </span>
              <span class="font-mono text-[11px] text-muted-foreground">{{ formatShortDate(post.created_at) }}</span>
            </div>
            <h3 class="mt-2.5 line-clamp-2 text-sm font-bold text-foreground">{{ getLocalizedText(post.title) }}</h3>
            <p v-if="getLocalizedText(post.summary)" class="mt-1.5 line-clamp-2 text-xs text-muted-foreground">
              {{ getLocalizedText(post.summary) }}
            </p>
          </div>
          <div class="mt-3 text-xs font-semibold text-primary">
            {{ t('aurora.updates.readMore') }} →
          </div>
        </RouterLink>
      </div>
    </section>

    <!-- System Banner Bottom Slot (renders only when admin configures active home_bottom banners) -->
    <StorefrontBanner position="home_bottom" default-style="slim" class="au-container mt-10" />

    <!-- Quick Buy Modal (ordinary products) -->
    <ProductQuickBuy
      v-if="quickBuyProduct"
      :product="quickBuyProduct"
      :visible="quickBuyVisible"
      @update:visible="quickBuyVisible = $event"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, inject, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, FileText, Search, ShieldCheck } from 'lucide-vue-next'
import { postAPI } from '../../api'
import { useAppStore } from '../../stores/app'
import { useLocalized } from '../../composables/useProduct'
import { isSingleItemDirectType } from '../../utils/directPurchase'
import { getProductRoutePath } from '../../utils/productRoute'
import { useQuickBuy } from '../../composables/useQuickBuy'
import ProductQuickBuy from '../../components/ProductQuickBuy.vue'
import StorefrontBanner from '../../components/StorefrontBanner.vue'
import HomeRebateBar from '../../components/HomeRebateBar.vue'
import HomeActivityCards from '@/components/HomeActivityCards.vue'
import { useRebateBar } from '../../composables/useRebateBar'
import { useAnnouncement } from '../../composables/useAnnouncement'
import AnnouncementModal from '../../components/AnnouncementModal.vue'
import { spotlightRebateMode } from '../../utils/rebateBar'
import { SPOTLIGHT_REBATE_FEED_KEY } from '../spotlight/utils/spotlightContext'
import { selectDefaultSpotlightProduct, resolveSpotlightRouteSlug } from '../spotlight/utils/spotlightShowcase'
import SpotlightRebateDock from '../spotlight/components/SpotlightRebateDock.vue'
import { auroraCatalogState as catalog, ensureAuroraCatalogLoaded, useAuroraProducts, scheduleAuroraPrefetch } from './utils/auroraCatalog'
import ProductDetail from './ProductDetail.vue'
import Products from './Products.vue'
import AuroraBentoOverview from './components/AuroraBentoOverview.vue'
import AuroraProductCard from './components/AuroraProductCard.vue'
import AuroraSoulShowcase from './components/AuroraSoulShowcase.vue'
import { readAuroraConfig, resolveAuroraLocalized } from './utils/auroraConfig'
import { buildAuroraBentoCategories } from './utils/pricingMatrix'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const isCatalog = computed(() => route.name === 'products' || route.name === 'category-products')
const isShowcaseRoute = computed(() => route.name === 'home' && !['menu', 'hidden'].includes(auroraCfg.value.activities_position || ''))
const rebateFeed = inject(SPOTLIGHT_REBATE_FEED_KEY, () => useRebateBar({ spotlight: true }), true)
const rebateMode = computed(() => spotlightRebateMode(rebateFeed.value?.settings, auroraCfg.value.rebate_dock))
const rebateBar = computed(() => rebateMode.value === 'inline' && rebateFeed.value?.items.length ? rebateFeed.value : null)
const { shouldShow } = useAnnouncement()
const announcement = computed(() => appStore.config?.announcement)
const showAnnouncement = ref(false)
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()

const loading = computed(() => !catalog.loaded && catalog.loading)
const products = useAuroraProducts()
const categories = computed(() => catalog.categories)
const activeSlug = computed(() => {
  const requested = resolveSpotlightRouteSlug(route.name, route.params.slug, route.query.product)
  const candidates = products.value.filter(p => !getProductRoutePath(p))
  if (requested) return candidates.find(p => p.slug?.toLowerCase() === requested.toLowerCase())?.slug || requested
  return selectDefaultSpotlightProduct(candidates, auroraCfg.value.default_product_slug)?.slug || ''
})
const notices = ref<any[]>([])
const searchQuery = ref('')

const { quickBuyProduct, quickBuyVisible, openQuickBuy } = useQuickBuy(products)

const auroraCfg = computed(() => readAuroraConfig(appStore.config))
const invoiceEnabled = computed(() => Boolean(appStore.config?.invoice_config?.enabled))

const heroBadge = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.hero?.badge, appStore.locale, appStore.config?.brand?.site_name || t('aurora.hero.defaultBadge')),
)
const heroTitle = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.hero?.title, appStore.locale, t('aurora.hero.defaultTitle')),
)
const heroHighlight = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.hero?.highlight, appStore.locale, ''),
)
const heroTitleParts = computed(() => {
  const title = heroTitle.value
  const hi = heroHighlight.value
  const idx = hi ? title.indexOf(hi) : -1
  if (idx < 0) return { before: title, after: '' }
  return { before: title.slice(0, idx), after: title.slice(idx + hi.length) }
})
const heroSubtitle = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.hero?.subtitle, appStore.locale, t('aurora.hero.defaultSubtitle')),
)

const trustBadges = computed(() => {
  const configured = auroraCfg.value.hero?.trust_badges
  if (Array.isArray(configured) && configured.length > 0) {
    const resolved = configured.map((b) => resolveAuroraLocalized(b.label, appStore.locale, '')).filter(Boolean)
    if (resolved.length > 0) return resolved.slice(0, 4)
  }
  return [
    t('aurora.hero.trustOfficial'),
    t('aurora.hero.trustBill'),
    t('aurora.hero.trustWarranty'),
    ...(invoiceEnabled.value ? [t('aurora.hero.trustInvoice')] : []),
  ]
})

const hotCategories = computed(() => {
  const slugs = auroraCfg.value.hero?.hot_category_slugs
  if (Array.isArray(slugs) && slugs.length > 0) {
    const map = new Map(categories.value.map((c) => [String(c.slug || '').toLowerCase(), c]))
    const picked = slugs.map((s) => map.get(String(s).toLowerCase())).filter(Boolean)
    if (picked.length > 0) return picked
  }
  return categories.value.slice(0, 4)
})

const bentoCategories = computed(() => buildAuroraBentoCategories(products.value, categories.value, appStore.locale))
const featuredProducts = computed(() => products.value.slice(0, 10))
const featuredGridClass = computed(() => {
  const count = featuredProducts.value.length
  if (count <= 3) return 'grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3'
  if (count === 4) return 'grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4'
  return 'grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4 xl:grid-cols-5'
})

const submitSearch = () => {
  const q = searchQuery.value.trim()
  void router.push(q ? { path: '/products', query: { search: q } } : { path: '/products' })
}

const handleBuyProduct = ({ product, skuId }: { product: any; skuId?: number }) => {
  if (!product) return
  const directRoute = getProductRoutePath(product)
  if (directRoute) {
    void router.push(directRoute)
    return
  }
  if (isSingleItemDirectType(product.fulfillment_type)) {
    void router.push(skuId ? { path: `/products/${product.slug}`, query: { sku: String(skuId) } } : { path: `/products/${product.slug}` })
    return
  }
  openQuickBuy(product, skuId)
}

const formatShortDate = (raw?: string) => {
  if (!raw) return ''
  const dt = new Date(raw)
  if (!Number.isFinite(dt.getTime())) return ''
  return dt.toISOString().slice(0, 10)
}

watch([activeSlug, products], ([slug, list]) => {
  if (isCatalog.value || !slug) return
  const direct = getProductRoutePath(list.find(p => p.slug === slug))
  if (direct) void router.replace(direct)
})

onMounted(async () => {
  if (isCatalog.value) return
  if (!auroraCfg.value.welcome_modal?.enabled) showAnnouncement.value = shouldShow(announcement.value)
  void postAPI.list({ type: 'notice', page: 1, page_size: 4 }).then(({ data }) => {
    notices.value = Array.isArray(data.data) ? data.data : (data.data?.items || [])
  }).catch(() => { notices.value = [] })
  await ensureAuroraCatalogLoaded()
  scheduleAuroraPrefetch(products.value.filter(p => !getProductRoutePath(p)).map(p => String(p.slug || '')), activeSlug.value)
})
</script>
