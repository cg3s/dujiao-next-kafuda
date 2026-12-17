<template>
  <div class="pb-16 pt-6 lg:pt-8">
    <div class="sp-container space-y-7">
      <!-- Category Breadcrumb (on /categories/:slug) -->
      <nav
        v-if="activeCategorySlug"
        class="flex items-center gap-1.5 text-xs text-muted-foreground"
        :aria-label="t('spotlight.products.title')"
      >
        <RouterLink to="/products" class="transition-colors hover:text-foreground">
          {{ t('spotlight.products.title') }}
        </RouterLink>
        <ChevronRight class="h-3.5 w-3.5 opacity-60" />
        <span class="font-medium text-foreground">{{ activeCategoryName || activeCategorySlug }}</span>
      </nav>

      <!-- Page Header + Minimal Search -->
      <div class="flex flex-col gap-5 lg:flex-row lg:items-end lg:justify-between">
        <div>
          <h1 class="text-[28px] font-semibold tracking-[-0.03em] text-foreground sm:text-[34px]">
            {{ activeCategoryName || t('spotlight.products.title') }}
          </h1>
          <p class="mt-1 text-sm text-muted-foreground">
            {{ t('spotlight.products.subtitle') }}
          </p>
        </div>

        <form
          class="flex h-11 w-full items-center gap-2 rounded-full border border-border bg-card px-4 shadow-[var(--sp-shadow-pill)] lg:max-w-sm"
          @submit.prevent="applySearch"
        >
          <Search class="h-4 w-4 shrink-0 text-muted-foreground" />
          <input
            v-model="keyword"
            type="search"
            :placeholder="t('spotlight.products.searchPlaceholder')"
            class="h-full flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
          />
          <button
            v-if="keyword"
            type="button"
            class="grid h-6 w-6 place-items-center rounded-full text-muted-foreground hover:bg-secondary hover:text-foreground"
            :aria-label="t('spotlight.products.resetFilter')"
            @click="clearKeyword"
          >
            <X class="h-3.5 w-3.5" />
          </button>
        </form>
      </div>

      <!-- Non-Empty Category Capsule Filter Rail -->
      <div v-if="visibleCategories.length > 0" class="overflow-x-auto pb-1 sp-scrollbar-hide">
        <div class="sp-pill-rail inline-flex items-center gap-1">
          <RouterLink
            to="/products"
            class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-1.5 px-3.5 text-xs font-medium"
            :class="{ 'is-active font-semibold': !activeCategorySlug }"
          >
            <span>{{ t('spotlight.products.allCategories') }}</span>
            <span class="font-mono text-[11px] opacity-60">{{ allProducts.length }}</span>
          </RouterLink>
          <RouterLink
            v-for="cat in visibleCategories"
            :key="cat.id"
            :to="`/categories/${cat.slug}`"
            class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-1.5 px-3.5 text-xs font-medium"
            :class="{ 'is-active font-semibold': activeCategorySlug === String(cat.slug || '').toLowerCase() }"
          >
            <span>{{ getLocalizedText(cat.name) }}</span>
            <span v-if="categoryCounts[cat.id]" class="font-mono text-[11px] opacity-60">
              {{ categoryCounts[cat.id] }}
            </span>
          </RouterLink>
        </div>
      </div>

      <!-- Loading Grid -->
      <div v-if="loading" class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <div v-for="n in 6" :key="n" class="sp-card h-[300px] animate-pulse" />
      </div>

      <!-- Empty State -->
      <div v-else-if="filteredProducts.length === 0" class="sp-card flex flex-col items-center gap-3 px-6 py-16 text-center">
        <PackageOpen class="h-9 w-9 text-muted-foreground/60" />
        <p class="text-sm text-muted-foreground">{{ t('spotlight.products.empty') }}</p>
        <button
          type="button"
          class="sp-btn-primary mt-1 inline-flex h-9 items-center px-5 text-xs font-semibold"
          @click="resetFilters"
        >
          {{ t('spotlight.products.resetFilter') }}
        </button>
      </div>

      <!-- Cohesive Miniature Bank-Card Product Gallery Grid -->
      <div v-else class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <article
          v-for="(item, idx) in filteredProducts"
          :key="item.id"
          class="sp-card group flex flex-col overflow-hidden p-5 transition-transform duration-200 hover:-translate-y-0.5"
          @mouseenter="!getProductRoutePath(item) && prefetchSpotlightProductDetail(item.slug)"
          @focusin="!getProductRoutePath(item) && prefetchSpotlightProductDetail(item.slug)"
        >
          <!-- Miniature Metallic Bank-Card Visual Preview -->
          <RouterLink
            :to="resolveCardTarget(item)"
            class="relative mb-4 flex aspect-[1.68/1] w-full flex-col justify-between overflow-hidden rounded-[18px] p-4.5 shadow-sm transition-transform duration-300 group-hover:scale-[1.015]"
            :style="{
              background: productCardTheme(item, idx).cardGradient,
              color: productCardTheme(item, idx).cardInk,
              boxShadow: `inset 0 1px 0 ${productCardTheme(item, idx).cardRim}`,
            }"
          >
            <div
              class="pointer-events-none absolute inset-0"
              :style="{ background: productCardTheme(item, idx).cardSheen }"
              aria-hidden="true"
            />
            <div class="sp-pass-grain pointer-events-none absolute inset-0" aria-hidden="true" />

            <!-- Bleeding Watermark -->
            <img
              v-if="productImage(item) && isWatermarkEligible(productImage(item))"
              :src="productImage(item)"
              alt=""
              aria-hidden="true"
              class="pointer-events-none absolute -right-8 -top-6 h-40 w-40 select-none object-contain"
              :class="miniWatermarkClass(productImage(item), productCardTheme(item, idx))"
            />

            <!-- Top Row: Proportional Logo + Plan Count / Fulfillment Chip -->
            <div class="relative z-10 flex items-start justify-between gap-2">
              <div
                v-if="productImage(item)"
                class="flex items-center justify-center"
                :class="miniLogoContainerClass(productImage(item), productCardTheme(item, idx))"
              >
                <img
                  :src="productImage(item)"
                  :alt="getLocalizedText(item.title)"
                  loading="lazy"
                  :class="miniLogoImageClass(productImage(item), productCardTheme(item, idx))"
                  @load="handleMiniLogoLoad($event, productImage(item))"
                />
              </div>
              <span
                v-else
                class="grid h-9 w-9 place-items-center rounded-[10px] text-xs font-bold"
                :style="{ background: productCardTheme(item, idx).cardBadgeBg }"
              >
                {{ buildSpotlightMonogram(getLocalizedText(item.title)) }}
              </span>

              <span
                class="rounded-full px-2.5 py-0.5 text-[10.5px] font-medium backdrop-blur-xs"
                :style="{
                  background: productCardTheme(item, idx).cardBadgeBg,
                  color: productCardTheme(item, idx).cardMuted,
                }"
              >
                {{ planCountOf(item) > 1
                  ? t('spotlight.products.plansCount', { count: planCountOf(item) })
                  : getFulfillmentTypeLabel(item.fulfillment_type) }}
              </span>
            </div>

            <!-- Bottom Row: Product Title inside mini card -->
            <div class="relative z-10 line-clamp-1 text-lg font-bold tracking-[-0.025em]">
              {{ getLocalizedText(item.title) }}
            </div>
          </RouterLink>

          <!-- Meta & Title -->
          <div class="flex-1">
            <div class="flex flex-wrap items-center gap-1.5 text-[11px] text-muted-foreground">
              <span v-if="item.category?.name" class="rounded-full bg-secondary px-2 py-0.5 font-medium">
                {{ getLocalizedText(item.category.name) }}
              </span>
              <span
                v-if="item.stock_status === 'out_of_stock' || item.is_sold_out"
                class="rounded-full bg-destructive/10 px-2 py-0.5 font-medium text-destructive"
              >
                {{ t('products.stockStatus.outOfStock') }}
              </span>
            </div>

            <RouterLink :to="resolveCardTarget(item)" class="mt-2 block">
              <h2 class="line-clamp-1 text-[17px] font-semibold tracking-[-0.02em] text-foreground transition-opacity group-hover:opacity-80">
                {{ getLocalizedText(item.title) }}
              </h2>
            </RouterLink>

            <p v-if="productSubtitle(item)" class="mt-1 line-clamp-2 text-xs leading-relaxed text-muted-foreground">
              {{ productSubtitle(item) }}
            </p>
          </div>

          <!-- Footer Price & Direct Entry to Unified Showcase Stage -->
          <div class="mt-5 flex items-center justify-between gap-3 border-t border-border/80 pt-4">
            <div class="font-mono tabular-nums">
              <span class="text-lg font-semibold tracking-[-0.02em] text-foreground">
                {{ displayCardPrice(item) }}
              </span>
              <span v-if="showStartingFrom(item)" class="ml-1 font-sans text-[11px] text-muted-foreground">
                {{ t('spotlight.products.startingFrom') }}
              </span>
            </div>

            <RouterLink
              :to="resolveCardTarget(item)"
              class="sp-btn-primary inline-flex h-9 items-center gap-1 px-4 text-xs font-semibold"
            >
              <span>{{ t('spotlight.products.selectButton') }}</span>
              <ArrowRight class="h-3.5 w-3.5" />
            </RouterLink>
          </div>
        </article>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ChevronRight, PackageOpen, Search, X } from 'lucide-vue-next'
import { smsVerifyAPI } from '../../api'
import { smsCatalogCache } from '../../utils/smsCatalogCache'
import { useAppStore } from '../../stores/app'
import { useLocalized, useProductLabels } from '../../composables/useProduct'
import {
  getProductRoutePath,
  isProductEntryVisible,
  isProductSmsRoute,
} from '../../utils/productRoute'
import {
  detectImageIconProfile,
  getCachedIconProfile,
  needsLightBackdropOnCard,
  type IconColorProfile,
} from '../../utils/adaptiveIcon'
import { getFirstImageUrl, getImageUrl } from '../../utils/image'
import {
  ensureSpotlightCatalogLoaded,
  prefetchSpotlightProductDetail,
  spotlightCatalogState,
} from './utils/spotlightCatalog'
import {
  buildSpotlightMonogram,
  spotlightStartingPrice,
  buildSpotlightProductRoute,
  extractSpotlightSubtitle,
  filterVisibleSpotlightCategories,
  orderSpotlightProducts,
  resolveSpotlightSkuCardTheme,
  type SpotlightAccentTheme,
} from './utils/spotlightShowcase'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
const { getFulfillmentTypeLabel } = useProductLabels()

const keyword = ref(String(route.query.search || '').trim())
const iconProfiles = reactive<Record<string, IconColorProfile>>({})

const spotlightConfig = computed<Record<string, any>>(
  () => (appStore.config?.spotlight_config as Record<string, any> | undefined) || {},
)

const smsEnabled = computed(() => Boolean(appStore.config?.sms_verify_enabled))
const liveSmsMinPrice = ref('')
const liveSmsCurrency = ref('')

const loading = computed(() => !spotlightCatalogState.loaded && spotlightCatalogState.loading)
const allProducts = computed(() =>
  orderSpotlightProducts(
    spotlightCatalogState.products.filter((item: any) => isProductEntryVisible(item, smsEnabled.value)),
    spotlightConfig.value.pinned_product_slugs,
  ),
)

const resolveCardTarget = (item: any) => {
  const directRoute = getProductRoutePath(item)
  if (directRoute) return directRoute
  return buildSpotlightProductRoute(item.slug, route.query)
}

const displayCardPrice = (item: any) => {
  if (isProductSmsRoute(item) && liveSmsMinPrice.value) {
    return formatPrice(liveSmsMinPrice.value, liveSmsCurrency.value || siteCurrency.value)
  }
  const { price } = spotlightStartingPrice(item)
  if (getProductRoutePath(item) && Number(price) <= 0) {
    return ''
  }
  return formatPrice(price, siteCurrency.value)
}

const showStartingFrom = (item: any) => {
  if (isProductSmsRoute(item) && liveSmsMinPrice.value) return true
  return planCountOf(item) > 1
}

const loadLiveSmsPriceIfNeeded = async () => {
  if (!smsEnabled.value || liveSmsMinPrice.value) return
  if (!allProducts.value.some((item: any) => isProductSmsRoute(item))) return
  try {
    const snap = await smsCatalogCache.fetchServices(async () => {
      const res = await smsVerifyAPI.listServices()
      const payload = res.data?.data
      return {
        currency: String(payload?.currency || siteCurrency.value || 'CNY'),
        synced_at: payload?.synced_at ? String(payload.synced_at) : null,
        items: Array.isArray(payload?.items) ? payload.items : [],
      }
    })
    const items = Array.isArray(snap?.items) ? snap.items : []
    let minVal = Number.POSITIVE_INFINITY
    let minStr = ''
    for (const svc of items) {
      const n = Number(svc?.min_price)
      if (Number.isFinite(n) && n > 0 && n < minVal) {
        minVal = n
        minStr = String(svc.min_price)
      }
    }
    if (minStr) {
      liveSmsMinPrice.value = minStr
      liveSmsCurrency.value = String(snap?.currency || siteCurrency.value || 'CNY')
    }
  } catch {
    // Non-blocking fallback to configured product price
  }
}
const categories = computed(() => spotlightCatalogState.categories)

const activeCategorySlug = computed(() => String(route.params.slug || '').trim().toLowerCase())

const activeCategory = computed(() =>
  categories.value.find((c) => String(c.slug || '').trim().toLowerCase() === activeCategorySlug.value) || null,
)
const activeCategoryName = computed(() => (activeCategory.value ? getLocalizedText(activeCategory.value.name) : ''))

const categoryCounts = computed<Record<number, number>>(() => {
  const counts: Record<number, number> = {}
  for (const p of allProducts.value) {
    const id = Number(p?.category_id || p?.category?.id || 0)
    if (id > 0) counts[id] = (counts[id] || 0) + 1
  }
  return counts
})

const visibleCategories = computed(() =>
  filterVisibleSpotlightCategories(categories.value, categoryCounts.value, {
    hideEmpty: spotlightConfig.value.hide_empty_categories !== false,
    activeSlug: activeCategorySlug.value,
  }),
)

const filteredProducts = computed(() => {
  const q = String(route.query.search || '').trim().toLowerCase()
  const catSlug = activeCategorySlug.value
  const catId = Number(activeCategory.value?.id || 0)
  return allProducts.value.filter((p) => {
    if (catSlug) {
      const pSlug = String(p?.category?.slug || '').trim().toLowerCase()
      const pCatId = Number(p?.category_id || p?.category?.id || 0)
      if (pSlug !== catSlug && (!catId || pCatId !== catId)) return false
    }
    if (q) {
      const title = getLocalizedText(p?.title).toLowerCase()
      const desc = getLocalizedText(p?.description).toLowerCase()
      const tags = Array.isArray(p?.tags) ? p.tags.join(' ').toLowerCase() : ''
      if (!title.includes(q) && !desc.includes(q) && !tags.includes(q)) return false
    }
    return true
  })
})

watch(
  () => route.query.search,
  (val) => {
    keyword.value = String(val || '').trim()
  },
)

const applySearch = () => {
  const q = keyword.value.trim()
  void router.push({
    path: route.path,
    query: { ...route.query, search: q || undefined },
  })
}

const clearKeyword = () => {
  keyword.value = ''
  applySearch()
}

const resetFilters = () => {
  keyword.value = ''
  void router.push('/products')
}

const productImage = (item: any) =>
  getFirstImageUrl(item?.images) || (item?.category?.icon ? getImageUrl(item.category.icon) : '')

const productSubtitle = (item: any) => extractSpotlightSubtitle(getLocalizedText(item?.description), 72)

const activeSkusOf = (item: any) => {
  const rows = Array.isArray(item?.skus) ? item.skus : []
  return rows.filter((sku: any) => Boolean(sku?.is_active))
}

const planCountOf = (item: any) => activeSkusOf(item).length

const productCardTheme = (item: any, idx: number): SpotlightAccentTheme => {
  const skus = activeSkusOf(item)
  const firstSku = skus[0]
  const label = getLocalizedText(item?.title)
  return resolveSpotlightSkuCardTheme(firstSku?.sku_code || item?.slug, label, idx, {
    productSlug: String(item?.slug || ''),
  })
}

const profileOf = (src: string): IconColorProfile | undefined => {
  if (!src) return undefined
  return iconProfiles[src] || getCachedIconProfile(src)
}

const handleMiniLogoLoad = (event: Event, src: string) => {
  const img = event.target as HTMLImageElement | null
  if (!img || !src) return
  iconProfiles[src] = detectImageIconProfile(img)
}

const isWatermarkEligible = (src: string) => {
  const tone = profileOf(src)?.tone
  return tone === 'mono-dark' || tone === 'mono-light' || tone === 'transparent-color'
}

const miniLogoContainerClass = (src: string, theme: SpotlightAccentTheme) => {
  const profile = profileOf(src)
  const tone = profile?.tone ?? 'opaque'
  if (tone === 'opaque') {
    return [
      'h-9 w-9 overflow-hidden rounded-[10px] shadow-sm ring-1',
      theme.isLightCard ? 'ring-black/10' : 'ring-white/20',
    ]
  }
  if (needsLightBackdropOnCard(profile, theme.cardSurfaceHex, Boolean(theme.isLightCard))) {
    return 'h-9 w-9 rounded-[11px] bg-white/92 p-1.5 shadow-sm ring-1 ring-black/5'
  }
  return 'h-9 w-9'
}

const miniLogoImageClass = (src: string, theme: SpotlightAccentTheme) => {
  const profile = profileOf(src)
  const tone = profile?.tone ?? 'opaque'
  if (tone === 'opaque') return 'h-full w-full object-cover'
  if (tone === 'mono-dark' || tone === 'mono-light') {
    return ['h-full w-full object-contain', theme.isLightCard ? 'sp-bank-logo-dark' : 'sp-bank-logo-white']
  }
  if (needsLightBackdropOnCard(profile, theme.cardSurfaceHex, Boolean(theme.isLightCard))) {
    return 'h-full w-full object-contain'
  }
  return 'h-full w-full object-contain sp-bank-logo-color'
}

const miniWatermarkClass = (src: string, theme: SpotlightAccentTheme) => {
  const profile = profileOf(src)
  const tone = profile?.tone ?? 'opaque'
  if (tone === 'mono-dark' || tone === 'mono-light') {
    return theme.isLightCard ? 'sp-bank-watermark-dark' : 'sp-bank-watermark-white'
  }
  if (needsLightBackdropOnCard(profile, theme.cardSurfaceHex, Boolean(theme.isLightCard))) {
    return 'sp-bank-watermark-white'
  }
  return theme.isLightCard ? 'sp-bank-watermark-color-on-light' : 'sp-bank-watermark-color-on-dark'
}

onMounted(async () => {
  await ensureSpotlightCatalogLoaded()
  void loadLiveSmsPriceIfNeeded()
})
</script>
