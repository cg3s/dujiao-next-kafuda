<template>
  <!-- When template_mode === 'list', router maps /products and /categories/:slug to Home; delegate to catalog view -->
  <SpotlightProducts v-if="isCatalogRoute" />

  <div
    v-else
    class="flex flex-1 flex-col pt-2 lg:pt-5"
    :class="hasInlineDetailsFallback ? 'pb-16' : 'pb-20 lg:pb-8'"
  >
    <div class="sp-stage-container flex flex-1 flex-col">
      <!-- Mobile Compact Single-Row Scrollable Product Capsule Bar (40px tall) -->
      <div v-if="!catalogLoading && (mobileCapsuleItems.length > 1 || showAllProductsLink)" class="order-1 mb-3 lg:hidden">
        <div
          ref="mobileRail"
          class="sp-pill-rail flex items-center gap-1 overflow-x-auto sp-scrollbar-hide"
          role="tablist"
          :aria-label="t('spotlight.nav.catalog')"
        >
          <button
            v-for="item in mobileCapsuleItems"
            :key="item.slug"
            type="button"
            role="tab"
            :aria-selected="isSlugActive(item.slug)"
            class="sp-pill-item inline-flex h-8 shrink-0 items-center gap-1.5 px-3 text-xs font-medium"
            :class="{ 'is-active font-semibold': isSlugActive(item.slug) }"
            @click="selectProduct(item.slug)"
          >
            <img
              v-if="item.image"
              v-adaptive-icon
              :src="item.image"
              alt=""
              class="h-4 w-4 shrink-0 rounded-[4px] object-contain"
            />
            <span
              v-else
              class="grid h-4 w-4 shrink-0 place-items-center rounded-[4px] bg-foreground/10 text-[9px] font-bold text-foreground/80"
            >
              {{ item.monogram }}
            </span>
            <span class="max-w-[120px] truncate">{{ item.title }}</span>
          </button>

          <RouterLink
            v-if="showAllProductsLink"
            to="/products"
            class="sp-pill-item inline-flex h-8 shrink-0 items-center gap-1 px-3 text-xs font-medium"
          >
            <LayoutGrid class="h-3.5 w-3.5 opacity-75" />
            <span>{{ t('spotlight.nav.allProducts') }}</span>
          </RouterLink>
        </div>
      </div>

      <div class="sp-home-notices order-2">
        <HomeRebateBar v-if="rebateBar?.position === 'above'" :feed="rebateBar" />
        <StorefrontBanner v-if="isShowcaseRoute" position="home_hero" default-style="slim" />
        <HomeRebateBar v-if="rebateBar?.position === 'middle'" :feed="rebateBar" />
      </div>

      <HomeActivityCards v-if="isShowcaseRoute && activitiesPosition !== 'menu'" variant="pills" :rebate-feed="rebateMode === 'activity' ? rebateFeed : null" :class="activitiesPosition === 'bottom' ? 'order-5 mt-5 lg:mt-6' : 'order-3 mb-3.5 lg:mb-5'" />

      <div
        v-if="rebateFeed && (rebateMode === 'stage' || rebateMode === 'side')"
        class="order-4"
        :class="{ 'sp-rebate-slot': rebateMode === 'stage', 'over-stage': rebateMode === 'stage' && activeProduct && !showStageSkeleton }"
        :style="rebateMode === 'stage' && activeProduct && !showStageSkeleton ? showcaseSplitStyle : undefined"
      >
        <SpotlightRebateDock :feed="rebateFeed" :side="rebateMode === 'side'" />
      </div>

      <!-- Initial Loading Skeleton (prevents silver-card / login-CTA hydration flash) -->
      <div
        v-if="showStageSkeleton"
        class="sp-home-showcase order-4 grid grid-cols-1"
        :style="showcaseSplitStyle"
        aria-hidden="true"
      >
        <div class="flex flex-col items-center justify-center py-4 lg:py-8">
          <div class="aspect-[1.586/1] w-[min(336px,88vw)] animate-pulse rounded-[22px] bg-secondary sm:w-[404px]" />
          <div class="mt-5 h-6 w-36 animate-pulse rounded-full bg-secondary" />
        </div>
        <div class="sp-card h-[400px] w-full animate-pulse" />
      </div>

      <!-- Empty Store State -->
      <div
        v-else-if="!selectedSlug && !activeProduct && orderedCatalogProducts.length === 0"
        class="sp-card order-4 mx-auto flex max-w-md flex-col items-center gap-3 px-8 py-14 text-center"
      >
        <PackageOpen class="h-10 w-10 text-muted-foreground/60" />
        <h1 class="text-lg font-semibold text-foreground">{{ t('spotlight.home.emptyTitle') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('spotlight.home.emptyDesc') }}</p>
      </div>

      <!-- Direct /products/:slug Not Found -->
      <EmptyState
        v-else-if="!activeProduct"
        class="order-4"
        icon="package"
        :title="t('productDetail.notFound')"
        :action-label="t('spotlight.nav.allProducts')"
        action-to="/products"
      />

      <div v-else class="order-4 space-y-12">
        <div class="sp-home-showcase grid grid-cols-1" :class="{ 'sp-direct-showcase': isDirect }" :style="showcaseSplitStyle">
          <SpotlightStage
            :stage-key="activeStageKey"
            :product-title="activeTitle"
            :brand-name="activeBrandName"
            :spec-title="activeSkuSlide.specTitle"
            :sublabel="activeSkuSlide.sublabel"
            :period="activeSkuSlide.period"
            :credit="isCreditSlide"
            :region-label="activeRegionLabel"
            :price-label="stagePriceDisplay"
            :logo-src="stageLogoSrc"
            :accent="activeSlideAccent"
            :total-slides="skuSlides.length"
            :pagination="stagePagination"
            :tags="activeTags"
            :show-fulfillment-steps="isDirect || isHostedRecharge"
            :footer-config="activeStageFooterConfig"
            :mobile-card-transition="activeMobileCardTransition"
            @select-dot="handleSelectSkuDot"
            @prev="stepSkuSlide(-1)"
            @next="stepSkuSlide(1)"
          />

          <SpotlightBuyCard
            ref="buyCardRef"
            :loading="false"
            :product="activeProduct"
            :title="selectionTitle"
            :period-label="periodLabel"
            :selection-label="selectionLabel"
            :subtitle="activeSubtitle"
            :tags="[]"
            :fulfillment-label="activeProduct ? getFulfillmentTypeLabel(activeProduct.fulfillment_type) : ''"
            :stock-label="activeProduct ? getStockStatusLabel(activeProduct) : ''"
            :stock-status="activeProduct?.stock_status"
            :site-currency="siteCurrency"
            :format-price="formatPrice"
            :accent="activeSlideAccent"
            :is-direct="isDirect"
            :is-hosted-recharge="isHostedRecharge"
            :active-skus="activeSkus"
            :selected-sku-id="selectedSkuId"
            :direct-sku-specs="pickerPlans"
            :active-sku-spec="activeSkuSpec"
            :hosted-region-options="hostedRegionOptions"
            :hosted-channel-options="hostedChannelOptions"
            :is-sku-purchasable="isSkuPurchasable"
            :sku-display-text="skuDisplayText"
            :get-sku-comparable-price-cents="getSkuComparablePriceCents"
            :quantity="quantity"
            :quantity-effective-min="quantityEffectiveMin"
            :quantity-effective-limit="quantityEffectiveLimit"
            :price-label="resolvedPrice.label"
            :original-display="resolvedPrice.original"
            :total-display="resolvedPrice.total"
            :wholesale-hints="wholesaleHints"
            :promotion="promotion"
            :purchase-warning="purchaseWarning"
            :requires-login="requiresLogin"
            :can-purchase="canPurchase"
            :cannot-purchase-reason="cannotPurchaseReason"
            :copy-affiliate-link="canShareAffiliateLink ? tryCopyAffiliateLink : undefined"
            :affiliate-rate="affiliateRate"
            :promise-text="buyCardPromiseText"
            :has-details="hasAnyDrawerContent"
            :has-tutorial="Boolean(activeTutorialLink)"
            :has-guides="activeRelatedPosts.length > 0"
            :details-expandable="isExpandDetailsMode"
            :details-expanded="isExpandDetailsMode && belowCardDetailsOpen"
            @select-sku="selectedSkuId = $event"
            @select-plan="selectSkuSpec"
            @update:quantity="quantity = $event"
            @quantity-input="handleQuantityInput"
            @buy-now="buyNow"
            @add-to-cart="addToCart"
            @go-login="goLogin"
            @open-details="openDetailDrawer()"
          />
        </div>

        <!-- Expandable Below-Card Details Panel (details_display_mode === 'expand') -->
        <Transition
          enter-active-class="transition duration-220 ease-out"
          enter-from-class="opacity-0 -translate-y-2"
          enter-to-class="opacity-100 translate-y-0"
          leave-active-class="transition duration-160 ease-in"
          leave-from-class="opacity-100 translate-y-0"
          leave-to-class="opacity-0 -translate-y-2"
        >
          <section
            v-if="isExpandDetailsMode && belowCardDetailsOpen && hasAnyDrawerContent"
            id="sp-expand-details"
            class="sp-card !mt-4 scroll-mt-24 overflow-hidden"
          >
            <div class="flex flex-wrap items-center justify-between gap-3 border-b border-border px-5 py-3.5 sm:px-8 sm:py-4">
              <div
                v-if="availablePanelTabs.length > 1"
                class="sp-pill-rail inline-flex max-w-full items-center gap-1 overflow-x-auto sp-scrollbar-hide"
                role="tablist"
              >
                <button
                  v-for="tab in availablePanelTabs"
                  :key="tab.key"
                  type="button"
                  role="tab"
                  :aria-selected="resolvedBelowCardTab === tab.key"
                  class="sp-pill-item inline-flex h-8 shrink-0 items-center gap-1.5 px-3.5 text-xs font-medium"
                  :class="{ 'is-active font-semibold': resolvedBelowCardTab === tab.key }"
                  @click="belowCardDetailsTab = tab.key"
                >
                  <span>{{ tab.label }}</span>
                  <span v-if="tab.count" class="font-mono text-[11px] opacity-65">{{ tab.count }}</span>
                </button>
              </div>
              <h2 v-else class="text-sm font-semibold tracking-[-0.015em] text-foreground">
                {{ availablePanelTabs[0]?.label || t('productDetail.details') }}
              </h2>

              <button
                type="button"
                class="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-secondary text-foreground transition-colors hover:bg-secondary/80"
                :aria-label="t('common.close')"
                @click="belowCardDetailsOpen = false"
              >
                <X class="h-4 w-4" />
              </button>
            </div>

            <div class="px-5 py-5 sm:px-8 sm:py-6">
              <template v-if="resolvedBelowCardTab === 'details'">
                <div v-if="sanitizedContent" class="prose prose-sm max-w-none dark:prose-invert" v-html="sanitizedContent" />
                <p v-else class="whitespace-pre-line text-sm leading-relaxed text-muted-foreground">{{ activeDescription }}</p>
              </template>
              <SpotlightTutorialCard v-else-if="resolvedBelowCardTab === 'tutorial' && activeTutorialLink" :entry="activeTutorialLink" />
              <div v-else-if="resolvedBelowCardTab === 'guides'" class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
                <RouterLink
                  v-for="post in activeRelatedPosts"
                  :key="post.id"
                  :to="`/blog/${post.slug}`"
                  class="sp-card-subtle flex flex-col justify-between p-5 transition-transform duration-200 hover:-translate-y-0.5"
                >
                  <div>
                    <div class="font-mono text-[11px] text-muted-foreground">
                      {{ formatRelatedPostDate(post.published_at) }}
                    </div>
                    <h3 class="mt-2 line-clamp-2 text-sm font-semibold text-foreground">
                      {{ getLocalizedText(post.title) }}
                    </h3>
                    <p v-if="getLocalizedText(post.summary)" class="mt-1.5 line-clamp-2 text-xs text-muted-foreground">
                      {{ getLocalizedText(post.summary) }}
                    </p>
                  </div>
                  <span class="mt-3 text-xs font-medium text-foreground">
                    {{ t('blog.readMore') }} →
                  </span>
                </RouterLink>
              </div>
            </div>
          </section>
        </Transition>

        <HomeRebateBar v-if="rebateBar?.position === 'below'" :feed="rebateBar" />

        <!-- Optional Inline Fallback (only when merchant explicitly sets details_display_mode = 'inline') -->
        <div v-if="hasInlineDetailsFallback" id="sp-details" class="scroll-mt-24 space-y-8">
          <section v-if="hasExpandableNotes" class="sp-card p-6 sm:p-9">
            <h2 class="mb-5 border-b border-border pb-3.5 text-base font-semibold tracking-[-0.02em] text-foreground">
              {{ t('productDetail.details') }}
            </h2>
            <div v-if="sanitizedContent" class="prose prose-sm max-w-none dark:prose-invert" v-html="sanitizedContent" />
            <p v-else class="whitespace-pre-line text-sm leading-relaxed">{{ activeDescription }}</p>
          </section>
          <SpotlightTutorialCard v-if="activeTutorialLink" :entry="activeTutorialLink" />

          <section v-if="activeRelatedPosts.length > 0" class="space-y-4">
            <h2 class="text-base font-semibold tracking-[-0.02em] text-foreground">
              {{ t('productDetail.relatedPosts') }}
            </h2>
            <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
              <RouterLink
                v-for="post in activeRelatedPosts"
                :key="post.id"
                :to="`/blog/${post.slug}`"
                class="sp-card-subtle flex flex-col justify-between p-5 transition-transform duration-200 hover:-translate-y-0.5"
              >
                <div>
                  <div class="font-mono text-[11px] text-muted-foreground">
                    {{ formatRelatedPostDate(post.published_at) }}
                  </div>
                  <h3 class="mt-2 line-clamp-2 text-sm font-semibold text-foreground">
                    {{ getLocalizedText(post.title) }}
                  </h3>
                  <p v-if="getLocalizedText(post.summary)" class="mt-1.5 line-clamp-2 text-xs text-muted-foreground">
                    {{ getLocalizedText(post.summary) }}
                  </p>
                </div>
                <span class="mt-3 text-xs font-medium text-foreground">
                  {{ t('blog.readMore') }} →
                </span>
              </RouterLink>
            </div>
          </section>
        </div>
      </div>

      <!-- System Banner Bottom Slot (renders only when admin configures active home_bottom banners) -->
      <StorefrontBanner v-if="isShowcaseRoute" position="home_bottom" default-style="slim" class="order-6 mt-6 lg:mt-10" />
    </div>

    <!-- Progressive-Disclosure On-Demand Product Notes, Tutorial & Guides Drawer -->
    <SpotlightDetailDrawer
      :open="detailDrawerOpen"
      :position="drawerPosition"
      :active-tab="detailDrawerTab || 'details'"
      :product-title="activeTitle"
      :spec-label="selectionLabel"
      :price-display="originalTotalDisplay"
      :sanitized-content="sanitizedContent"
      :description="activeDescription"
      :has-notes="hasExpandableNotes"
      :tutorial-link="activeTutorialLink"
      :related-posts="activeRelatedPosts"
      :requires-login="requiresLogin"
      :can-purchase="canPurchase"
      :get-localized-text="getLocalizedText"
      :format-date="formatRelatedPostDate"
      @close="closeDetailDrawer"
      @update:active-tab="syncPanelQuery"
      @buy-now="buyNow"
      @go-login="goLogin"
    />

    <!-- Mobile Sticky Quick-Buy Bar (appears when main CTA scrolls off screen) -->
    <SpotlightMobileBuyBar
      v-if="activeProduct"
      :visible="isDirect || mobileStickyBarVisible"
      :product-title="activeTitle"
      :spec-label="selectionLabel"
      :direct="isDirect"
      :price-display="resolvedPrice.total"
      :price-label="resolvedPrice.label"
      :original-display="resolvedPrice.original"
      :requires-login="requiresLogin"
      :can-purchase="canPurchase"
      :cannot-purchase-reason="cannotPurchaseReason"
      @add-to-cart="addToCart"
      @buy-now="buyNow"
      @go-login="goLogin"
    />

    <AnnouncementModal
      v-if="activeAnnouncement"
      :announcement="activeAnnouncement"
      :visible="announcementVisible"
      @update:visible="announcementVisible = $event"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, inject, nextTick, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useHead } from '@unhead/vue'
import DOMPurify from 'dompurify'
import { LayoutGrid, PackageOpen, X } from 'lucide-vue-next'
import { useAppStore } from '../../stores/app'
import { useProductDetail } from '../../composables/useProductDetail'
import { useAnnouncement, type HomeAnnouncement } from '../../composables/useAnnouncement'
import { usePageSeo } from '../../composables/usePageSeo'
import { getFirstImageUrl, getImageUrl } from '../../utils/image'
import { formatDirectCreditPlanLabel } from '../../utils/directPurchase'
import { resolveDetailPrice } from '../../utils/detailPrice'
import { featuredOffer, offerUnitPrice } from './utils/spotlightPromotions'
import { useSpotlightOffers } from './utils/useSpotlightOffers'
import { resolveSpotlightTags } from './utils/spotlightProductTags'
import AnnouncementModal from '../../components/AnnouncementModal.vue'
import EmptyState from '../../components/EmptyState.vue'
import StorefrontBanner from '../../components/StorefrontBanner.vue'
import { spotlightRebateMode } from '../../utils/rebateBar'
import HomeRebateBar from '../../components/HomeRebateBar.vue'
import HomeActivityCards from '@/components/HomeActivityCards.vue'
import { useRebateBar } from '../../composables/useRebateBar'
import SpotlightRebateDock from './components/SpotlightRebateDock.vue'
import SpotlightStage from './components/SpotlightStage.vue'
import SpotlightBuyCard from './components/SpotlightBuyCard.vue'
import SpotlightDetailDrawer, { type SpotlightDetailDrawerPosition } from './components/SpotlightDetailDrawer.vue'
import SpotlightTutorialCard, { type SpotlightTutorialEntry } from './components/SpotlightTutorialCard.vue'
import SpotlightMobileBuyBar from './components/SpotlightMobileBuyBar.vue'
import SpotlightProducts from './Products.vue'
import {
  ensureSpotlightCatalogLoaded,
  resolveSpotlightSeedProduct,
  scheduleSpotlightPrefetch,
  loadSpotlightProductDetail,
  spotlightCatalogState,
  useSpotlightProducts,
} from './utils/spotlightCatalog'
import {
  SPOTLIGHT_HEADER_SHOWCASE_KEY,
  SPOTLIGHT_REBATE_FEED_KEY,
  type SpotlightHeaderSwitcherItem,
} from './utils/spotlightContext'
import {
  buildSpotlightMonogram,
  buildSpotlightProductRoute,
  buildSpotlightSkuSlides,
  buildSpotlightStagePagination,
  extractSpotlightSubtitle,
  formatSpotlightCardPrice,
  hasExpandableSpotlightNotes,
  parseSpotlightPanelParam,
  resolveSpotlightPanel,
  matchSpotlightTutorial,
  resolveSpotlightProductAccent,
  resolveSpotlightRouteSlug,
  selectDefaultSpotlightProduct,
  spotlightLineTotal,
  type SpotlightDetailPanelTab,
} from './utils/spotlightShowcase'
import { getProductRoutePath } from '../../utils/productRoute'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const { shouldShow } = useAnnouncement()
const headerShowcase = inject(SPOTLIGHT_HEADER_SHOWCASE_KEY, null)

const isCatalogRoute = computed(() =>
  route.name === 'products' || route.name === 'category-products',
)
const isHomeRoute = computed(() => route.name === 'home')
const rebateFeed = inject(SPOTLIGHT_REBATE_FEED_KEY, () => useRebateBar({ spotlight: true }), true)
const isProductDetailRoute = computed(() => route.name === 'product-detail')
const isShowcaseRoute = computed(() => isHomeRoute.value || isProductDetailRoute.value)

const spotlightConfig = computed<Record<string, any>>(
  () => (appStore.config?.spotlight_config as Record<string, any> | undefined) || {},
)

const activitiesPosition = computed<'top' | 'bottom' | 'menu' | 'hidden'>(() => {
  const raw = String(spotlightConfig.value.activities_position || '').toLowerCase()
  if (raw === 'bottom' || raw === 'menu' || raw === 'hidden') return raw
  return 'top'
})

const rebateMode = computed(() => spotlightRebateMode(rebateFeed.value?.settings, spotlightConfig.value.rebate_dock))
const rebateBar = computed(() => rebateMode.value === 'inline' && rebateFeed.value?.items.length ? rebateFeed.value : null)

const orderedCatalogProducts = useSpotlightProducts()

const catalogLoading = computed(() => !isCatalogRoute.value && !spotlightCatalogState.loaded && spotlightCatalogState.loading)
const selectedSlug = ref(resolveSpotlightRouteSlug(route.name, route.params.slug, route.query.product))
const mobileRail = ref<HTMLElement | null>(null)
const activeAnnouncement = ref<HomeAnnouncement | null>(null)
const announcementVisible = ref(false)
const buyCardRef = ref<InstanceType<typeof SpotlightBuyCard> | null>(null)
const mobileStickyBarVisible = ref(false)

const seedProductForSlug = computed(() => resolveSpotlightSeedProduct(selectedSlug.value))

const {
  getLocalizedText, siteCurrency, formatPrice,
  getFulfillmentTypeLabel, getStockStatusLabel,
  hasPromotionPrice, getPromotionPriceAmount, getPromotionSaveAmount,
  getSkuPromotionSaveAmount,
  formatPromotionRule, formatWholesaleTier, formatRelatedPostDate,
  selectSkuById,
  loading: detailLoading, product: detailProduct, isDirect, isHostedRecharge, relatedPosts,
  currentImage, selectedSkuId, activeSkuSpec, quantity, purchaseWarning,
  activeSkus, directSkuSpecs, selectedSku, hostedRegionOptions, hostedChannelOptions,
  selectedSkuMemberPrice, hasMemberPrice,
  hasSelectedSkuWholesalePrice, selectedSkuWholesaleFinalIsMember, selectedSkuWholesaleFinalPrice,
  selectedSkuWholesaleRules,
  selectedSkuPromotionPrice, selectedSkuPromotionFinalIsMember, selectedSkuPromotionFinalPrice,
  isSkuPurchasable, skuDisplayText, selectSkuSpec, getSkuComparablePriceCents,
  quantityEffectiveLimit, quantityEffectiveMin, handleQuantityInput,
  requiresLogin, canPurchase, cannotPurchaseReason,
  categoryName, images,
  addToCart, buyNow, goLogin, loadProduct,
  canShareAffiliateLink, tryCopyAffiliateLink, affiliateRate,
} = useProductDetail({
  slug: selectedSlug,
  manageSeo: false,
  initialProduct: seedProductForSlug,
  fetchDetail: loadSpotlightProductDetail,
  useOriginalChoicePrices: true,
  formatChoicePrice: formatSpotlightCardPrice,
  resolvePromotionPrice: (sku, qty) => promotionExpired.value ? null : offerUnitPrice(currentOffer.value, sku, qty),
})

watch(() => spotlightCatalogState.loaded, (loaded, previouslyLoaded) => {
  if (previouslyLoaded && !loaded && selectedSlug.value) void loadProduct()
  if (loaded && !selectedSlug.value && route.name === 'home') applyDefaultOrRouteSelection()
})

watch([() => route.query.sku, () => route.query.qty, detailProduct], async ([raw, qty, product]) => {
  if (!product || String(product.slug).toLowerCase() !== selectedSlug.value.toLowerCase()) return
  const id = Number(raw)
  if (!Number.isSafeInteger(id) || id <= 0) return
  selectSkuById(id)
  if (isDirect.value || typeof qty !== 'string' || !/^[1-9]\d*$/.test(qty)) return
  // Selecting a different SKU resets the stepper to its minimum first.
  await nextTick()
  const count = Number(qty)
  if (product !== detailProduct.value || selectedSkuId.value !== id || !Number.isSafeInteger(count)) return
  if (count >= quantityEffectiveMin.value && count <= (quantityEffectiveLimit.value ?? Infinity)) quantity.value = count
})

const headerMaxProducts = computed(() => {
  const raw = Number(spotlightConfig.value.header_max_products)
  if (Number.isFinite(raw) && raw >= 1 && raw <= 6) return Math.floor(raw)
  return 4
})

const showAllProductsLink = computed(() => spotlightConfig.value.show_all_products_entry !== false)

const mobileCapsuleItems = computed<SpotlightHeaderSwitcherItem[]>(() =>
  orderedCatalogProducts.value.slice(0, headerMaxProducts.value).map((item: any) => {
    const title = getLocalizedText(item?.title) || item?.slug || ''
    const image =
      getFirstImageUrl(item?.images) || (item?.category?.icon ? getImageUrl(item.category.icon) : '')
    return {
      id: item?.id ?? item?.slug,
      slug: String(item?.slug || ''),
      title,
      image,
      monogram: buildSpotlightMonogram(title),
    }
  }),
)

const isSlugActive = (slug: string) =>
  Boolean(slug) && slug.toLowerCase() === selectedSlug.value.toLowerCase()

const selectedSummaryProduct = computed(() => {
  const slug = selectedSlug.value.toLowerCase()
  if (!slug) return null
  return orderedCatalogProducts.value.find((item: any) => String(item?.slug || '').trim().toLowerCase() === slug) || null
})

// Wait for useProductDetail to hydrate the matching product (seeded synchronously from catalog/cache)
// so we never flash an unhydrated silver card or wrong "Login to buy" button.
const activeProduct = computed(() => {
  const slug = selectedSlug.value.toLowerCase()
  if (slug && detailProduct.value && String(detailProduct.value.slug || '').trim().toLowerCase() === slug) {
    return detailProduct.value
  }
  return null
})

const showStageSkeleton = computed(() => {
  if (!selectedSlug.value && catalogLoading.value) return true
  if (selectedSlug.value && !activeProduct.value && detailLoading.value) return true
  return false
})

const showcaseSplitStyle = computed(() => {
  const raw = Number(
    activeProduct.value?.showcase_split_ratio ?? selectedSummaryProduct.value?.showcase_split_ratio,
  )
  const left = Number.isFinite(raw) && raw > 0
    ? Math.min(65, Math.max(30, Math.round(raw)))
    : (isDirect.value ? 48 : 42)
  return {
    '--sp-split-left': `${left}fr`,
    '--sp-split-right': `${100 - left}fr`,
  }
})

const activeStageFooterConfig = computed(
  () => activeProduct.value?.stage_footer_config ?? selectedSummaryProduct.value?.stage_footer_config ?? null,
)

const activeMobileCardTransition = computed(
  () => activeProduct.value?.mobile_card_transition ?? selectedSummaryProduct.value?.mobile_card_transition ?? null,
)

const activeSwitcherIndex = computed(() => {
  const slug = selectedSlug.value.toLowerCase()
  const idx = orderedCatalogProducts.value.findIndex((item: any) => String(item?.slug || '').trim().toLowerCase() === slug)
  return idx >= 0 ? idx : 0
})

const activeAccent = computed(() =>
  resolveSpotlightProductAccent(activeProduct.value?.id ?? activeProduct.value?.slug, activeSwitcherIndex.value),
)

const activeTitle = computed(() => getLocalizedText(activeProduct.value?.title))
const activeDescription = computed(() => getLocalizedText(activeProduct.value?.description))
const activeSubtitle = computed(() => extractSpotlightSubtitle(activeDescription.value, 90))
const activeTags = computed(() => resolveSpotlightTags(
  activeProduct.value?.tags,
  activeProduct.value?.slug,
  spotlightConfig.value.product_tag_styles,
  getLocalizedText,
  { newOnly: t('spotlight.productHeader.newOnly'), instant: t('spotlight.productHeader.instant') },
  activeDescription.value,
))

// Product-level prices may belong to a different SKU when the selected plan is sold out.
const originalUnitPrice = computed(() => {
  if (isDirect.value && !canPurchase.value) return null
  if (selectedSku.value) return selectedSku.value.price_amount
  return activeSkus.value.length ? null : activeProduct.value?.price_amount
})

const formatSelectionTotal = (price: unknown) => {
  if (price == null) return ''
  if (isDirect.value) return formatSpotlightCardPrice(price, siteCurrency.value) || formatPrice(price, siteCurrency.value)
  return formatPrice(spotlightLineTotal(price, Math.max(1, quantity.value)), siteCurrency.value)
}
const originalTotalDisplay = computed(() => formatSelectionTotal(originalUnitPrice.value))

const resolvedPrice = computed(() => {
  if (originalUnitPrice.value == null) return { total: '', label: '', original: '' }
  const sku = selectedSku.value
  const item = activeProduct.value
  const resolved = resolveDetailPrice({
    skuPrice: sku?.price_amount,
    wholesale: sku && hasSelectedSkuWholesalePrice.value
      ? { final: selectedSkuWholesaleFinalPrice.value, isMember: selectedSkuWholesaleFinalIsMember.value }
      : undefined,
    skuPromotion: sku && selectedSkuPromotionPrice.value !== null
      ? {
          price: selectedSkuPromotionPrice.value,
          save: getSkuPromotionSaveAmount({ price_amount: sku.price_amount, promotion_price_amount: selectedSkuPromotionPrice.value }),
          memberFinal: selectedSkuPromotionFinalIsMember.value ? selectedSkuPromotionFinalPrice.value : undefined,
        }
      : undefined,
    memberPrice: hasMemberPrice.value ? selectedSkuMemberPrice.value : undefined,
    productPrice: item?.price_amount,
    productPromotion: !promotionExpired.value && hasPromotionPrice(item)
      ? { price: getPromotionPriceAmount(item), save: getPromotionSaveAmount(item) }
      : undefined,
  })
  const kindLabels: Record<string, string> = {
    member: t('products.memberPriceTag'),
    wholesale: t('products.wholesaleTag'),
    promotion: t('products.promotionTag'),
  }
  const discounted = resolved.kind && Number(resolved.final) < Number(originalUnitPrice.value)
  return {
    total: formatSelectionTotal(resolved.final),
    label: discounted ? kindLabels[resolved.kind] : '',
    original: discounted ? originalTotalDisplay.value : '',
  }
})

const skuSlides = computed(() =>
  buildSpotlightSkuSlides({
    isDirectOrHosted: isDirect.value || isHostedRecharge.value,
    directSpecs: directSkuSpecs.value,
    activeSkus: activeSkus.value,
    productTitle: activeTitle.value,
    productSlug: activeProduct.value?.slug,
    fallbackSublabel:
      categoryName.value ||
      (activeProduct.value ? getFulfillmentTypeLabel(activeProduct.value.fulfillment_type) : ''),
    defaultSkuFallback: t('productDetail.skuFallback'),
    locale: appStore.locale,
    skuDisplayText,
    isSkuPurchasable,
    formatCreditLabel: formatDirectCreditPlanLabel,
    groupLabels: {
      subscriptions: t('hostedRecharge.subscriptions'),
      credits: t('hostedRecharge.credits'),
    },
  }),
)

const activeSkuSlideIndex = computed(() => {
  const list = skuSlides.value
  if (list.length === 0) return 0
  if (isDirect.value || isHostedRecharge.value) {
    const idx = list.findIndex((slide) => slide.planValue === activeSkuSpec.value)
    return idx >= 0 ? idx : 0
  }
  const idx = list.findIndex((slide) => slide.skuId === selectedSkuId.value)
  return idx >= 0 ? idx : 0
})

const activeSkuSlide = computed(() => {
  const slide = skuSlides.value[activeSkuSlideIndex.value]
  if (slide) return slide
  return {
    key: activeProduct.value?.slug || selectedSlug.value || 'default',
    specTitle: activeTitle.value,
    sublabel: categoryName.value,
    period: null,
    dotLabel: activeTitle.value,
    available: true,
    accent: activeAccent.value,
  }
})

const activeSlideAccent = computed(() => activeSkuSlide.value.accent || activeAccent.value)
const isCreditSlide = computed(() => skuSlides.value[activeSkuSlideIndex.value]?.group === 'credits')
const periodLabel = computed(() => activeSkuSlide.value.period ? t(`spotlight.stage.duration.${activeSkuSlide.value.period}`) : '')
const selectionTitle = computed(() => {
  if (!isDirect.value || !directSkuSpecs.value.length) return activeTitle.value
  if (isCreditSlide.value) return t('hostedRecharge.credits')
  const spec = activeSkuSlide.value.specTitle
  return spec.toLowerCase().includes(activeTitle.value.toLowerCase()) ? spec : `${activeTitle.value} ${spec}`
})

// Omit a shared period only when that leaves an unambiguous label for every plan.
const pickerPlans = computed(() => {
  const slides = skuSlides.value.filter(slide => slide.group === 'subscriptions')
  if (!slides.length || !slides[0]?.period || slides.some(slide => slide.period !== slides[0]?.period)
    || new Set(slides.map(slide => slide.specTitle)).size !== slides.length) return directSkuSpecs.value
  const labels = new Map(slides.map(slide => [slide.planValue, slide.specTitle]))
  return directSkuSpecs.value.map(plan => {
    const label = labels.get(plan.value)
    return label && label !== plan.label ? { ...plan, label, defaultLabel: plan.defaultLabel || plan.label } : plan
  })
})
const activeStageKey = computed(() => `${activeProduct.value?.slug || selectedSlug.value}::${activeSkuSlide.value.key}`)
const activeBrandName = computed(() => {
  if (activeSkuSlide.value.specTitle.toLowerCase() === activeTitle.value.toLowerCase()) {
    return categoryName.value || activeTitle.value
  }
  return activeTitle.value
})

const activeRegionLabel = computed(() => {
  if (!isDirect.value && !isHostedRecharge.value) return ''
  const selected = hostedRegionOptions.value.find((opt) => opt.selected)
  return selected?.region ? selected.label : ''
})

const selectionLabel = computed(() => {
  if (!isDirect.value) return activeSkuSlide.value.dotLabel
  const spec = activeSkuSlide.value.specTitle
  const plan = isCreditSlide.value && !/codex/i.test(spec) ? `${t('hostedRecharge.credits')} ${spec}` : spec
  return [plan, activeRegionLabel.value, periodLabel.value].filter(Boolean).join(' · ')
})

const stagePriceDisplay = computed(() => {
  if (originalUnitPrice.value == null) return ''
  return (
    formatSpotlightCardPrice(
      originalUnitPrice.value,
      siteCurrency.value,
      activeSkuSlide.value.period,
      appStore.locale,
    ) || formatPrice(originalUnitPrice.value, siteCurrency.value)
  )
})

const stageLogoSrc = computed(() => {
  if (activeProduct.value) {
    if (currentImage.value || images.value[0]) return currentImage.value || images.value[0] || ''
  }
  const fromSummary = getFirstImageUrl(selectedSummaryProduct.value?.images)
  if (fromSummary) return fromSummary
  const catIcon = activeProduct.value?.category?.icon
  return catIcon ? getImageUrl(catIcon) : ''
})

const stagePagination = computed(() =>
  buildSpotlightStagePagination(skuSlides.value, activeSkuSlideIndex.value, activeTitle.value),
)

usePageSeo({
  title: () => (isProductDetailRoute.value ? activeTitle.value || undefined : undefined),
  description: () => (isProductDetailRoute.value ? activeDescription.value || undefined : undefined),
  image: () => (isProductDetailRoute.value ? stageLogoSrc.value || undefined : undefined),
  canonicalPath: () =>
    isProductDetailRoute.value && activeProduct.value?.slug
      ? `/products/${activeProduct.value.slug}`
      : '/',
  type: () => (isProductDetailRoute.value ? 'product' : 'website'),
})

useHead({
  script: () => {
    if (!isProductDetailRoute.value || !activeProduct.value) return []
    const item = activeProduct.value
    const title = getLocalizedText(item.title)
    const seoMeta = item.seo_meta || {}
    const description =
      getLocalizedText(seoMeta.description) ||
      (typeof seoMeta.description === 'string' ? seoMeta.description : '') ||
      activeDescription.value
    const base =
      String(appStore.config?.brand?.site_url || '').trim().replace(/\/+$/, '') ||
      (typeof window !== 'undefined' ? window.location.origin.replace(/\/+$/, '') : '')
    const canonical = item.slug && base ? `${base}/products/${item.slug}` : ''
    const jsonLd: Record<string, any> = {
      '@context': 'https://schema.org',
      '@type': 'Product',
      name: title,
      url: canonical || (typeof window !== 'undefined' ? window.location.href : ''),
      offers: {
        '@type': 'Offer',
        price: item.price_amount || '0',
        priceCurrency: siteCurrency.value || 'CNY',
        availability:
          item.stock_status === 'out_of_stock'
            ? 'https://schema.org/OutOfStock'
            : 'https://schema.org/InStock',
      },
    }
    if (description) jsonLd.description = description
    if (images.value.length > 0) jsonLd.image = images.value
    if (item.category?.name) jsonLd.category = getLocalizedText(item.category.name)
    return [{ key: 'product-jsonld', type: 'application/ld+json', innerHTML: JSON.stringify(jsonLd) }]
  },
})

const wholesaleHints = computed(() =>
  selectedSkuWholesaleRules.value.slice(0, 3).map((tier: any) => formatWholesaleTier(tier)),
)

const offers = useSpotlightOffers(() => activeProduct.value ? [activeProduct.value] : [], () => {
  if (activeProduct.value && !detailLoading.value) void loadProduct()
})
const currentOffer = computed(() => featuredOffer(offers.value, originalUnitPrice.value, quantity.value))
// Ignore the previous quote while refreshing a catalog whose last offer just expired.
const promotionExpired = computed(() => Boolean(activeProduct.value?.promotion_rules?.length && !offers.value.length))
const promotion = computed(() => {
  const offer = currentOffer.value
  if (!offer) return null
  const { query } = buildSpotlightProductRoute(selectedSlug.value, route.query)
  const hint = offer.rule.type !== 'special_price'
    ? formatPromotionRule({ ...offer.rule, value: String(offer.value / 100) })
    : offer.minimum
      ? t('spotlight.promotions.specialHint', { amount: formatPrice(offer.rule.min_amount, siteCurrency.value) })
      : t('spotlight.promotions.noMinimum')
  return {
    name: offer.rule.name || t('spotlight.promotions.title'),
    hint,
    endsAt: offer.endsAt,
    count: offers.value.length,
    to: {
      path: '/promotions',
      query: {
        ...query, product: selectedSlug.value, sku: selectedSkuId.value || undefined,
        offer: String(offer.rule.id), qty: quantity.value > 1 ? String(quantity.value) : undefined,
      },
    },
  }
})

const sanitizedContent = computed(() => {
  const raw = getLocalizedText(activeProduct.value?.content)
  const clean = raw ? DOMPurify.sanitize(raw) : ''
  return hasExpandableSpotlightNotes({ sanitizedContent: clean, subtitle: activeSubtitle.value }) ? clean : ''
})

const activeRelatedPosts = computed<any[]>(() => {
  if (!activeProduct.value) return []
  return relatedPosts.value
})

const activeTutorialLink = computed<SpotlightTutorialEntry | null>(() => {
  const product = activeProduct.value
  if (!product) return null
  const matched = matchSpotlightTutorial(
    product.slug, product.category?.slug,
    spotlightConfig.value.product_tutorial_links,
    appStore.config?.aurora_config?.product_tutorial_links,
  )
  if (!matched) return null
  return {
    slug: matched.tutorial_slug.trim(),
    title: getLocalizedText(matched.title || matched.banner_title) || t('tutorial.title'),
    duration: String(matched.duration || '').trim(),
  }
})

const hasExpandableNotes = computed(() =>
  hasExpandableSpotlightNotes({
    sanitizedContent: sanitizedContent.value,
    description: activeDescription.value,
    subtitle: activeSubtitle.value,
  }),
)

const hasAnyDrawerContent = computed(() =>
  hasExpandableNotes.value || Boolean(activeTutorialLink.value) || activeRelatedPosts.value.length > 0,
)

type SpotlightDetailsMode = 'right' | 'left' | 'bottom' | 'center' | 'expand' | 'inline'

const effectiveDetailsMode = computed<SpotlightDetailsMode>(() => {
  const raw = String(activeProduct.value?.details_display_mode || '').trim().toLowerCase()
  if (raw === 'right' || raw === 'left' || raw === 'bottom' || raw === 'center' || raw === 'expand' || raw === 'inline') {
    return raw
  }
  return spotlightConfig.value.details_display_mode === 'inline' ? 'inline' : 'right'
})

const isExpandDetailsMode = computed(() => effectiveDetailsMode.value === 'expand')
const isDrawerDetailsMode = computed(() =>
  effectiveDetailsMode.value === 'right' ||
  effectiveDetailsMode.value === 'left' ||
  effectiveDetailsMode.value === 'bottom' ||
  effectiveDetailsMode.value === 'center',
)
const drawerPosition = computed<SpotlightDetailDrawerPosition>(() =>
  isDrawerDetailsMode.value ? (effectiveDetailsMode.value as SpotlightDetailDrawerPosition) : 'right',
)

const hasInlineDetailsFallback = computed(() =>
  effectiveDetailsMode.value === 'inline' && hasAnyDrawerContent.value,
)

const belowCardDetailsOpen = ref(false)
const belowCardDetailsTab = ref<SpotlightDetailPanelTab>('details')

const buyCardPromiseText = computed(() => getLocalizedText(spotlightConfig.value.buy_card_promise))

const availablePanels = computed(() => {
  const tabs: SpotlightDetailPanelTab[] = []
  if (hasExpandableNotes.value) tabs.push('details')
  if (activeTutorialLink.value) tabs.push('tutorial')
  if (activeRelatedPosts.value.length > 0) tabs.push('guides')
  return tabs
})

const availablePanelTabs = computed(() => {
  const list: Array<{ key: SpotlightDetailPanelTab; label: string; count?: number }> = []
  if (hasExpandableNotes.value) list.push({ key: 'details', label: t('spotlight.drawer.tabDetails') })
  if (activeTutorialLink.value) list.push({ key: 'tutorial', label: t('spotlight.drawer.tabTutorial') })
  if (activeRelatedPosts.value.length > 0) {
    list.push({ key: 'guides', label: t('spotlight.drawer.tabGuides'), count: activeRelatedPosts.value.length })
  }
  return list
})

const resolvedBelowCardTab = computed<SpotlightDetailPanelTab>(() =>
  availablePanels.value.includes(belowCardDetailsTab.value)
    ? belowCardDetailsTab.value
    : (availablePanels.value[0] || 'details'),
)

watch(selectedSlug, () => {
  belowCardDetailsOpen.value = false
})

const requestedPanel = computed(() => parseSpotlightPanelParam(route.query.panel))
const detailDrawerTab = computed(() => resolveSpotlightPanel(requestedPanel.value, availablePanels.value))
const detailDrawerOpen = computed(() =>
  isDrawerDetailsMode.value &&
  !!requestedPanel.value && !!detailDrawerTab.value &&
  (!detailLoading.value || requestedPanel.value === detailDrawerTab.value),
)

const syncPanelQuery = (tab: SpotlightDetailPanelTab | null) => {
  if (route.name !== 'home' && route.name !== 'product-detail') return
  const nextQuery: Record<string, any> = { ...route.query }
  if (tab) {
    nextQuery.panel = tab
  } else {
    delete nextQuery.panel
  }
  if (route.query.panel !== nextQuery.panel || (!tab && 'panel' in route.query)) {
    void router.replace({ path: route.path, query: nextQuery })
  }
}

const openDetailDrawer = () => {
  if (hasInlineDetailsFallback.value) {
    document.getElementById('sp-details')?.scrollIntoView({ behavior: 'smooth', block: 'start' })
    return
  }
  if (isExpandDetailsMode.value) {
    belowCardDetailsOpen.value = !belowCardDetailsOpen.value
    if (belowCardDetailsOpen.value) {
      if (!availablePanels.value.includes(belowCardDetailsTab.value)) {
        belowCardDetailsTab.value = availablePanels.value[0] || 'details'
      }
      void nextTick(() => {
        document.getElementById('sp-expand-details')?.scrollIntoView({ behavior: 'smooth', block: 'nearest' })
      })
    }
    return
  }
  syncPanelQuery(availablePanels.value[0] ?? null)
}

const closeDetailDrawer = () => syncPanelQuery(null)

watch(
  [() => route.query.panel, detailDrawerTab, detailLoading, activeProduct],
  () => {
    if (!('panel' in route.query) || !activeProduct.value || detailLoading.value) return
    syncPanelQuery(requestedPanel.value ? detailDrawerTab.value : null)
  },
  { flush: 'post' },
)

const selectProduct = (slug: string) => {
  const normalized = String(slug || '').trim()
  if (!normalized) return
  const matched = orderedCatalogProducts.value.find(
    (item: any) => String(item?.slug || '').trim().toLowerCase() === normalized.toLowerCase(),
  )
  const directRoute = getProductRoutePath(matched)
  if (directRoute) {
    void router.push(directRoute)
    return
  }
  if (route.name === 'home' || route.name === 'product-detail') {
    const target = buildSpotlightProductRoute(normalized, route.query)
    if (route.path !== target.path || 'product' in route.query || 'panel' in route.query) {
      void router.push(target)
    }
  }
}

const handleSelectSkuDot = (index: number) => {
  const slide = skuSlides.value[index]
  if (!slide) return
  if ((isDirect.value || isHostedRecharge.value) && slide.planValue) {
    selectSkuSpec(slide.planValue)
  } else if (slide.skuId && slide.skuId > 0) {
    selectedSkuId.value = slide.skuId
  }
}

const stepSkuSlide = (delta: number) => {
  const list = skuSlides.value
  if (list.length <= 1) return
  const nextIdx = (activeSkuSlideIndex.value + delta + list.length) % list.length
  handleSelectSkuDot(nextIdx)
}

const syncHeaderShowcase = () => {
  if (!headerShowcase) return
  if (isCatalogRoute.value) {
    headerShowcase.active = false
    headerShowcase.onSelect = null
    return
  }
  headerShowcase.active = true
  headerShowcase.selectedSlug = selectedSlug.value
  headerShowcase.onSelect = selectProduct
}

watch(
  [selectedSlug, isCatalogRoute],
  syncHeaderShowcase,
  { immediate: true },
)

const applyDefaultOrRouteSelection = () => {
  const list = orderedCatalogProducts.value
  const routeSlug = resolveSpotlightRouteSlug(route.name, route.params.slug, route.query.product)
  if (routeSlug) {
    const matched = list.find(
      (item: any) => String(item?.slug || '').trim().toLowerCase() === routeSlug.toLowerCase(),
    )
    const directRoute = getProductRoutePath(matched)
    if (directRoute) {
      void router.replace(directRoute)
      return
    }
    const canonical = matched?.slug ? String(matched.slug) : routeSlug
    if (canonical !== selectedSlug.value) {
      selectedSlug.value = canonical
    }
    if (route.name === 'home' && 'product' in route.query) {
      void router.replace(
        buildSpotlightProductRoute(canonical, route.query, { preserveSku: true, preservePanel: true }),
      )
    }
    return
  }
  if (route.name === 'home' && list.length > 0) {
    const showcaseCandidates = list.filter((item: any) => !getProductRoutePath(item))
    const configuredDefault = String(spotlightConfig.value.default_product_slug || '').trim()
    const picked = selectDefaultSpotlightProduct(
      showcaseCandidates.length > 0 ? showcaseCandidates : list,
      configuredDefault,
    )
    if (picked?.slug && String(picked.slug) !== selectedSlug.value) {
      selectedSlug.value = String(picked.slug)
    }
  }
}

const initShowcaseCatalog = async () => {
  await ensureSpotlightCatalogLoaded()
  applyDefaultOrRouteSelection()
  syncHeaderShowcase()
  scheduleSpotlightPrefetch(
    orderedCatalogProducts.value.slice(0, 4).map((p: any) => String(p?.slug || '')),
    selectedSlug.value,
  )
}

watch(
  [() => route.name, () => route.params.slug, () => route.query.product],
  () => {
    if (isCatalogRoute.value) {
      selectedSlug.value = ''
      return
    }
    if (!spotlightCatalogState.loaded && !spotlightCatalogState.loading) {
      void initShowcaseCatalog()
      return
    }
    applyDefaultOrRouteSelection()
  },
)

watch([selectedSlug, mobileCapsuleItems, mobileRail], () => {
  const rail = mobileRail.value
  const active = rail?.querySelector<HTMLElement>('[aria-selected="true"]')
  if (rail && active) {
    rail.scrollLeft += active.getBoundingClientRect().left - rail.getBoundingClientRect().left +
      (active.offsetWidth - rail.clientWidth) / 2
  }
}, { flush: 'post' })

const onKeydown = (event: KeyboardEvent) => {
  if (isCatalogRoute.value || detailDrawerOpen.value || document.querySelector('[aria-modal="true"]')) return
  const tag = (event.target as HTMLElement | null)?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
  if (event.altKey || event.metaKey || event.ctrlKey || event.defaultPrevented) return
  if (event.key === 'ArrowLeft' || event.key === 'ArrowRight') {
    event.preventDefault()
    stepSkuSlide(event.key === 'ArrowLeft' ? -1 : 1)
  }
}

let ctaObserver: IntersectionObserver | null = null
const setupMobileCtaObserver = () => {
  ctaObserver?.disconnect()
  ctaObserver = null
  if (typeof window === 'undefined' || typeof IntersectionObserver === 'undefined') return
  const target = buyCardRef.value?.ctaSentinelRef
  if (!target) {
    mobileStickyBarVisible.value = false
    return
  }
  ctaObserver = new IntersectionObserver(
    (entries) => {
      const entry = entries[0]
      if (!entry) return
      mobileStickyBarVisible.value = !entry.isIntersecting
    },
    { rootMargin: '-78px 0px 0px 0px' },
  )
  ctaObserver.observe(target)
}

watch(
  () => buyCardRef.value?.ctaSentinelRef,
  async () => {
    await nextTick()
    setupMobileCtaObserver()
  },
)

const showAnnouncementIfNeeded = () => {
  const announcement = appStore.config?.announcement as HomeAnnouncement | undefined
  if (announcement && shouldShow(announcement)) {
    activeAnnouncement.value = announcement
    announcementVisible.value = true
  }
}

onMounted(async () => {
  window.addEventListener('keydown', onKeydown)
  if (isCatalogRoute.value) return
  await initShowcaseCatalog()
  await nextTick()
  setupMobileCtaObserver()
  if (route.name === 'home') {
    showAnnouncementIfNeeded()
  }
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  ctaObserver?.disconnect()
  ctaObserver = null
  if (headerShowcase) {
    headerShowcase.active = false
    headerShowcase.selectedSlug = ''
    headerShowcase.onSelect = null
  }
})
</script>
