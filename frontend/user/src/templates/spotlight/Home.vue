<template>
  <!-- When template_mode === 'list', router maps /products and /categories/:slug to Home; delegate to catalog view -->
  <SpotlightProducts v-if="isCatalogRoute" />

  <div
    v-else
    class="flex flex-1 flex-col"
    :class="hasInlineDetailsSection ? 'pb-16 pt-4 lg:pt-8' : 'justify-center py-4 lg:py-8'"
  >
    <div
      class="sp-stage-container flex flex-1 flex-col"
      :class="{ 'justify-center': !hasInlineDetailsSection }"
    >
      <!-- Mobile Product Capsule Switcher (visible below lg) -->
      <div v-if="!catalogLoading && switcher.items.length > 1" class="mb-6 lg:hidden">
        <div
          class="sp-pill-rail grid gap-1 rounded-[22px] p-1.5"
          :class="mobilePillGridClass"
          role="tablist"
          :aria-label="t('spotlight.nav.catalog')"
        >
          <button
            v-for="item in switcherHeaderItems"
            :key="item.slug"
            type="button"
            role="tab"
            :aria-selected="selectedSlug === item.slug"
            class="sp-pill-item flex flex-col items-center justify-center gap-1 rounded-[16px] px-2 py-2.5 text-center text-[12px] font-medium"
            :class="{ 'is-active font-semibold': selectedSlug === item.slug }"
            @click="selectProduct(item.slug)"
          >
            <img
              v-if="item.image"
              v-adaptive-icon
              :src="item.image"
              alt=""
              class="h-5 w-5 rounded-[6px] object-contain"
            />
            <span
              v-else
              class="grid h-5 w-5 place-items-center rounded-[6px] bg-foreground/10 text-[10px] font-bold text-foreground/80"
            >
              {{ item.monogram }}
            </span>
            <span class="w-full truncate">{{ item.title }}</span>
          </button>

          <RouterLink
            v-if="switcher.hasMore"
            to="/products"
            class="sp-pill-item flex flex-col items-center justify-center gap-1 rounded-[16px] px-2 py-2.5 text-center text-[12px] font-medium"
          >
            <LayoutGrid class="h-5 w-5 opacity-75" />
            <span class="w-full truncate">{{ t('spotlight.nav.allProducts') }}</span>
          </RouterLink>
        </div>
      </div>

      <!-- Initial Loading Skeleton -->
      <div
        v-if="catalogLoading || (detailLoading && !activeProduct)"
        class="grid grid-cols-1 items-center gap-10 lg:grid-cols-[minmax(0,1fr)_430px] lg:gap-16 xl:gap-24"
        aria-hidden="true"
      >
        <div class="flex flex-col items-center justify-center py-8">
          <div class="aspect-[1.58/1] w-[min(340px,86vw)] animate-pulse rounded-[22px] bg-secondary sm:w-[388px]" />
          <div class="mt-6 h-5 w-32 animate-pulse rounded-lg bg-secondary" />
        </div>
        <div class="sp-card h-[420px] w-full animate-pulse" />
      </div>

      <!-- Empty Store State -->
      <div
        v-else-if="!activeProduct && catalogProducts.length === 0"
        class="sp-card mx-auto flex max-w-md flex-col items-center gap-3 px-8 py-14 text-center"
      >
        <PackageOpen class="h-10 w-10 text-muted-foreground/60" />
        <h1 class="text-lg font-semibold text-foreground">{{ t('spotlight.home.emptyTitle') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('spotlight.home.emptyDesc') }}</p>
      </div>

      <!-- Direct /products/:slug Not Found -->
      <EmptyState
        v-else-if="!activeProduct"
        icon="package"
        :title="t('productDetail.notFound')"
        :action-label="t('spotlight.nav.allProducts')"
        action-to="/products"
      />

      <!-- Split Showcase Stage + Instant Purchase Card (+ Inline Details on /products/:slug) -->
      <div v-else class="space-y-12">
        <div class="grid grid-cols-1 items-center gap-8 lg:grid-cols-[minmax(0,1fr)_430px] lg:gap-16 xl:gap-24">
          <SpotlightStage
            :stage-key="activeStageKey"
            :product-title="activeTitle"
            :brand-name="activeBrandName"
            :spec-title="activeSkuSlide.specTitle"
            :sublabel="activeSkuSlide.sublabel"
            :region-label="activeRegionLabel"
            :price-label="stagePriceDisplay"
            :logo-src="stageLogoSrc"
            :accent="activeSlideAccent"
            :dots="stageDots"
            @select-dot="handleSelectSkuDot"
            @prev="stepSkuSlide(-1)"
            @next="stepSkuSlide(1)"
          />

          <SpotlightBuyCard
            :loading="detailLoading && !activeProduct"
            :product="activeProduct"
            :title="activeTitle"
            :subtitle="activeSubtitle"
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
            :direct-sku-specs="directSkuSpecs"
            :active-sku-spec="activeSkuSpec"
            :hosted-region-options="hostedRegionOptions"
            :hosted-channel-options="hostedChannelOptions"
            :is-sku-purchasable="isSkuPurchasable"
            :sku-display-text="skuDisplayText"
            :sku-stock-text="skuStockText"
            :quantity="quantity"
            :quantity-effective-min="quantityEffectiveMin"
            :quantity-effective-limit="quantityEffectiveLimit"
            :resolved-price="resolvedPrice"
            :wholesale-hints="wholesaleHints"
            :promotion-hints="promotionHints"
            :purchase-warning="purchaseWarning"
            :requires-login="requiresLogin"
            :can-purchase="canPurchase"
            :cannot-purchase-reason="cannotPurchaseReason"
            :can-share-affiliate-link="canShareAffiliateLink"
            :affiliate-rate-hint="affiliateRateHint"
            :has-details="hasProductNotes"
            :detail-route="!isProductDetailRoute && activeProduct?.slug ? `/products/${activeProduct.slug}` : ''"
            @select-sku="selectedSkuId = $event"
            @select-plan="selectSkuSpec"
            @update:quantity="quantity = $event"
            @quantity-input="handleQuantityInput"
            @buy-now="buyNow"
            @add-to-cart="addToCart"
            @go-login="goLogin"
            @open-details="handleOpenDetails"
            @copy-affiliate="copyAffiliateLink"
          />
        </div>

        <!-- Rich Text Product Details (on /products/:slug) -->
        <section v-if="isProductDetailRoute && sanitizedContent" ref="detailsSectionRef" class="sp-card p-6 sm:p-9">
          <h2 class="mb-5 border-b border-border pb-3.5 text-base font-semibold tracking-[-0.02em] text-foreground">
            {{ t('productDetail.details') }}
          </h2>
          <div class="prose prose-sm max-w-none dark:prose-invert" v-html="sanitizedContent" />
        </section>

        <!-- Related Articles / Guides (on /products/:slug) -->
        <section v-if="isProductDetailRoute && activeRelatedPosts.length > 0" class="space-y-4">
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

    <!-- Minimal Product Notes / Details Modal -->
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
          v-if="detailsModalOpen"
          class="fixed inset-0 z-[70] flex items-center justify-center bg-black/35 p-4 backdrop-blur-md"
          @click.self="detailsModalOpen = false"
        >
          <div
            role="dialog"
            aria-modal="true"
            class="sp-card flex max-h-[82vh] w-full max-w-xl flex-col overflow-hidden"
          >
            <div class="flex items-center justify-between gap-4 border-b border-border px-6 py-4">
              <div class="min-w-0">
                <h2 class="truncate text-base font-semibold text-foreground">{{ activeTitle }}</h2>
                <p class="mt-0.5 text-xs text-muted-foreground">{{ t('spotlight.card.viewDetails') }}</p>
              </div>
              <button
                type="button"
                class="grid h-8 w-8 shrink-0 place-items-center rounded-full bg-secondary text-foreground transition-colors hover:bg-secondary/80"
                :aria-label="t('common.close')"
                @click="detailsModalOpen = false"
              >
                <X class="h-4 w-4" />
              </button>
            </div>

            <div class="flex-1 overflow-y-auto px-6 py-5">
              <div
                v-if="sanitizedContent"
                class="prose prose-sm max-w-none dark:prose-invert"
                v-html="sanitizedContent"
              />
              <p
                v-else-if="activeDescription"
                class="whitespace-pre-line text-sm leading-relaxed text-muted-foreground"
              >
                {{ activeDescription }}
              </p>
              <p v-else class="py-6 text-center text-sm text-muted-foreground">
                {{ t('spotlight.card.detailsEmpty') }}
              </p>
            </div>

            <div class="flex items-center justify-between gap-3 border-t border-border px-6 py-4">
              <RouterLink
                v-if="!isProductDetailRoute && activeProduct?.slug"
                :to="`/products/${activeProduct.slug}`"
                class="text-xs font-medium text-muted-foreground transition-colors hover:text-foreground"
                @click="detailsModalOpen = false"
              >
                {{ t('spotlight.card.fullPageLink') }} →
              </RouterLink>
              <span v-else />
              <button
                type="button"
                class="sp-btn-primary inline-flex h-9 items-center px-5 text-xs font-semibold"
                @click="detailsModalOpen = false"
              >
                {{ t('spotlight.card.closeModal') }}
              </button>
            </div>
          </div>
        </div>
      </Transition>
    </Teleport>

    <AnnouncementModal
      v-if="activeAnnouncement"
      :announcement="activeAnnouncement"
      :visible="announcementVisible"
      @update:visible="announcementVisible = $event"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, inject, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { useHead } from '@unhead/vue'
import DOMPurify from 'dompurify'
import { LayoutGrid, PackageOpen, X } from 'lucide-vue-next'
import { productAPI } from '../../api'
import { useAppStore } from '../../stores/app'
import { useProductDetail } from '../../composables/useProductDetail'
import { useAnnouncement, type HomeAnnouncement } from '../../composables/useAnnouncement'
import { usePageSeo } from '../../composables/usePageSeo'
import { getFirstImageUrl, getImageUrl } from '../../utils/image'
import { formatDirectCreditPlanLabel } from '../../utils/directPurchase'
import { resolveDetailPrice } from '../../utils/detailPrice'
import AnnouncementModal from '../../components/AnnouncementModal.vue'
import EmptyState from '../../components/EmptyState.vue'
import SpotlightStage, { type SpotlightStageDot } from './components/SpotlightStage.vue'
import SpotlightBuyCard from './components/SpotlightBuyCard.vue'
import SpotlightProducts from './Products.vue'
import {
  SPOTLIGHT_HEADER_SHOWCASE_KEY,
  type SpotlightHeaderSwitcherItem,
} from './utils/spotlightContext'
import {
  SPOTLIGHT_MAX_PILL_ITEMS,
  buildSpotlightMonogram,
  buildSpotlightProductRoute,
  buildSpotlightSkuSlides,
  buildSpotlightSwitcherItems,
  extractSpotlightSubtitle,
  formatSpotlightCardPrice,
  resolveSpotlightProductAccent,
  resolveSpotlightRouteSlug,
  selectDefaultSpotlightProduct,
} from './utils/spotlightShowcase'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const { shouldShow } = useAnnouncement()
const headerShowcase = inject(SPOTLIGHT_HEADER_SHOWCASE_KEY, null)

const isCatalogRoute = computed(() =>
  route.name === 'products' || route.name === 'category-products',
)
const isProductDetailRoute = computed(() => route.name === 'product-detail')

const catalogLoaded = ref(false)
const catalogLoading = ref(!isCatalogRoute.value)
const catalogProducts = ref<any[]>([])
const selectedSlug = ref(resolveSpotlightRouteSlug(route.name, route.params.slug, route.query.product))
const detailsModalOpen = ref(false)
const detailsSectionRef = ref<HTMLElement | null>(null)
const activeAnnouncement = ref<HomeAnnouncement | null>(null)
const announcementVisible = ref(false)

const applyQuerySkuSelection = () => {
  const querySku = Number(route.query.sku || 0)
  if (!Number.isFinite(querySku) || querySku <= 0) return
  const matched = activeSkus.value.find((sku: any) => normalizeSkuId(sku.id) === querySku)
  if (matched) {
    selectedSkuId.value = querySku
  }
}

const {
  getLocalizedText, siteCurrency, formatPrice,
  getFulfillmentTypeLabel, getStockStatusLabel,
  hasPromotionPrice, getPromotionPriceAmount, getPromotionSaveAmount,
  hasSkuPromotionPrice, getSkuPromotionSaveAmount,
  hasPromotionRules, getPromotionRules, formatPromotionRule, formatWholesaleTier, formatRelatedPostDate,
  normalizeSkuId,
  loading: detailLoading, product: detailProduct, isDirect, isHostedRecharge, relatedPosts,
  currentImage, selectedSkuId, activeSkuSpec, quantity, purchaseWarning,
  activeSkus, directSkuSpecs, selectedSku, hostedRegionOptions, hostedChannelOptions,
  selectedSkuMemberPrice, hasMemberPrice,
  hasSelectedSkuWholesalePrice, selectedSkuWholesaleFinalIsMember, selectedSkuWholesaleFinalPrice,
  selectedSkuWholesaleRules,
  selectedSkuPromotionPrice, selectedSkuPromotionFinalIsMember, selectedSkuPromotionFinalPrice,
  isSkuPurchasable, skuDisplayText, skuStockText, selectSkuSpec,
  quantityEffectiveLimit, quantityEffectiveMin, handleQuantityInput,
  requiresLogin, canPurchase, cannotPurchaseReason,
  categoryName, images,
  addToCart, buyNow, goLogin,
  canShareAffiliateLink, copyAffiliateLink, affiliateRateHint,
} = useProductDetail({
  slug: selectedSlug,
  manageSeo: false,
  onLoaded: applyQuerySkuSelection,
})

watch(() => route.query.sku, applyQuerySkuSelection)

const switcher = computed(() =>
  buildSpotlightSwitcherItems(catalogProducts.value, SPOTLIGHT_MAX_PILL_ITEMS),
)

const switcherHeaderItems = computed<SpotlightHeaderSwitcherItem[]>(() =>
  switcher.value.items.map((item: any) => {
    const title = getLocalizedText(item?.title) || item?.slug || ''
    const image = getFirstImageUrl(item?.images) || (item?.category?.icon ? getImageUrl(item.category.icon) : '')
    return {
      id: item?.id ?? item?.slug,
      slug: String(item?.slug || ''),
      title,
      image,
      monogram: buildSpotlightMonogram(title),
    }
  }),
)

const mobilePillGridClass = computed(() => {
  const count = switcherHeaderItems.value.length + (switcher.value.hasMore ? 1 : 0)
  if (count <= 2) return 'grid-cols-2'
  return 'grid-cols-3'
})

const selectedSummaryProduct = computed(() => {
  const slug = selectedSlug.value.toLowerCase()
  if (!slug) return null
  return catalogProducts.value.find((item: any) => String(item?.slug || '').trim().toLowerCase() === slug) || null
})

const activeProduct = computed(() => {
  const slug = selectedSlug.value.toLowerCase()
  if (slug && detailProduct.value && String(detailProduct.value.slug || '').trim().toLowerCase() === slug) {
    return detailProduct.value
  }
  return selectedSummaryProduct.value
})

const activeSwitcherIndex = computed(() => {
  const slug = selectedSlug.value.toLowerCase()
  const idx = switcher.value.items.findIndex((item: any) => String(item?.slug || '').trim().toLowerCase() === slug)
  return idx >= 0 ? idx : 0
})

const activeAccent = computed(() =>
  resolveSpotlightProductAccent(activeProduct.value?.id ?? activeProduct.value?.slug, activeSwitcherIndex.value),
)

const activeTitle = computed(() => getLocalizedText(activeProduct.value?.title))
const activeDescription = computed(() => getLocalizedText(activeProduct.value?.description))
const activeSubtitle = computed(() => extractSpotlightSubtitle(activeDescription.value))

const resolvedPrice = computed(() => {
  const sku = selectedSku.value
  const item = activeProduct.value
  const resolved = resolveDetailPrice({
    skuPrice: sku?.price_amount,
    wholesale: sku && hasSelectedSkuWholesalePrice.value
      ? { final: selectedSkuWholesaleFinalPrice.value, isMember: selectedSkuWholesaleFinalIsMember.value }
      : undefined,
    skuPromotion: sku && hasSkuPromotionPrice(sku)
      ? {
          price: selectedSkuPromotionPrice.value,
          save: getSkuPromotionSaveAmount(sku),
          memberFinal: selectedSkuPromotionFinalIsMember.value ? selectedSkuPromotionFinalPrice.value : undefined,
        }
      : undefined,
    memberPrice: hasMemberPrice.value ? selectedSkuMemberPrice.value : undefined,
    productPrice: item?.price_amount,
    productPromotion: hasPromotionPrice(item)
      ? { price: getPromotionPriceAmount(item), save: getPromotionSaveAmount(item) }
      : undefined,
  })
  const kindLabels: Record<string, string> = {
    member: t('products.memberPriceTag'),
    wholesale: t('products.wholesaleTag'),
    promotion: t('products.promotionTag'),
  }
  const kindLabel = resolved.kind ? (kindLabels[String(resolved.kind)] || '') : ''
  return { final: resolved.final, original: resolved.original, label: kindLabel }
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
  return selected?.label || ''
})

const stagePriceDisplay = computed(() => {
  if (!activeProduct.value) return ''
  return (
    formatSpotlightCardPrice(
      resolvedPrice.value.final,
      siteCurrency.value,
      activeSkuSlide.value.period,
      appStore.locale,
    ) || formatPrice(resolvedPrice.value.final, siteCurrency.value)
  )
})

const stageLogoSrc = computed(() => {
  const slug = selectedSlug.value.toLowerCase()
  if (slug && detailProduct.value && String(detailProduct.value.slug || '').trim().toLowerCase() === slug) {
    if (currentImage.value || images.value[0]) return currentImage.value || images.value[0] || ''
  }
  const fromSummary = getFirstImageUrl(selectedSummaryProduct.value?.images)
  if (fromSummary) return fromSummary
  const catIcon = activeProduct.value?.category?.icon
  return catIcon ? getImageUrl(catIcon) : ''
})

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
    if (!isProductDetailRoute.value || !detailProduct.value) return []
    const item = detailProduct.value
    const slug = selectedSlug.value.toLowerCase()
    if (!slug || String(item.slug || '').trim().toLowerCase() !== slug) return []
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

const stageDots = computed<SpotlightStageDot[]>(() =>
  skuSlides.value.map((slide, index) => ({
    key: slide.key,
    label: slide.dotLabel,
    active: index === activeSkuSlideIndex.value,
    available: slide.available,
  })),
)

const wholesaleHints = computed(() =>
  selectedSkuWholesaleRules.value.slice(0, 3).map((tier: any) => formatWholesaleTier(tier)),
)

const promotionHints = computed(() => {
  if (!activeProduct.value || !hasPromotionRules(activeProduct.value)) return []
  return getPromotionRules(activeProduct.value).slice(0, 2).map((rule: any) => formatPromotionRule(rule))
})

const sanitizedContent = computed(() => {
  const raw = getLocalizedText(activeProduct.value?.content)
  return raw ? DOMPurify.sanitize(raw) : ''
})

const activeRelatedPosts = computed<any[]>(() => {
  const slug = selectedSlug.value.toLowerCase()
  if (!slug || !detailProduct.value || String(detailProduct.value.slug || '').trim().toLowerCase() !== slug) {
    return []
  }
  return relatedPosts.value
})

const hasInlineDetailsSection = computed(() =>
  isProductDetailRoute.value && Boolean(sanitizedContent.value || activeRelatedPosts.value.length > 0),
)

const hasProductNotes = computed(() => Boolean(sanitizedContent.value || activeDescription.value))

const handleOpenDetails = () => {
  if (isProductDetailRoute.value && sanitizedContent.value && detailsSectionRef.value) {
    detailsSectionRef.value.scrollIntoView({ behavior: 'smooth', block: 'start' })
    return
  }
  detailsModalOpen.value = true
}

const selectProduct = (slug: string) => {
  const normalized = String(slug || '').trim()
  if (!normalized) return
  detailsModalOpen.value = false
  selectedSlug.value = normalized
  if (route.name === 'home' || route.name === 'product-detail') {
    const target = buildSpotlightProductRoute(normalized, route.query)
    if (route.path !== target.path || 'product' in route.query) {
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
    headerShowcase.items = []
    headerShowcase.onSelect = null
    return
  }
  headerShowcase.active = true
  headerShowcase.items = switcherHeaderItems.value
  headerShowcase.selectedSlug = selectedSlug.value
  headerShowcase.hasMore = switcher.value.hasMore
  headerShowcase.hiddenCount = switcher.value.hiddenCount
  headerShowcase.onSelect = selectProduct
}

watch(
  [switcherHeaderItems, selectedSlug, isCatalogRoute, () => switcher.value.hasMore, () => switcher.value.hiddenCount],
  syncHeaderShowcase,
  { immediate: true },
)

const loadShowcaseCatalog = async () => {
  if (catalogLoaded.value) return
  catalogLoading.value = true
  try {
    const res = await productAPI.list({ page: 1, page_size: 24 })
    const raw = res.data?.data
    const list = Array.isArray(raw) ? raw : (Array.isArray(raw?.items) ? raw.items : [])
    catalogProducts.value = list
    catalogLoaded.value = true
    const routeSlug = resolveSpotlightRouteSlug(route.name, route.params.slug, route.query.product)
    if (routeSlug) {
      const matched = list.find(
        (item: any) => String(item?.slug || '').trim().toLowerCase() === routeSlug.toLowerCase(),
      )
      const canonical = matched?.slug ? String(matched.slug) : routeSlug
      selectedSlug.value = canonical
      if (route.name === 'home' && 'product' in route.query) {
        void router.replace(buildSpotlightProductRoute(canonical, route.query, { preserveSku: true }))
      }
    } else {
      const picked = selectDefaultSpotlightProduct(list)
      if (picked?.slug) {
        selectedSlug.value = String(picked.slug)
      }
    }
  } catch (error) {
    console.error('Failed to load spotlight showcase products:', error)
    catalogProducts.value = []
  } finally {
    catalogLoading.value = false
    syncHeaderShowcase()
  }
}

const syncSelectedSlugFromRoute = () => {
  if (isCatalogRoute.value) return
  if (!catalogLoaded.value && !catalogLoading.value) {
    void loadShowcaseCatalog()
    return
  }
  const routeSlug = resolveSpotlightRouteSlug(route.name, route.params.slug, route.query.product)
  if (routeSlug) {
    const matched = catalogProducts.value.find(
      (item: any) => String(item?.slug || '').trim().toLowerCase() === routeSlug.toLowerCase(),
    )
    const canonical = matched?.slug ? String(matched.slug) : routeSlug
    if (canonical !== selectedSlug.value) {
      selectedSlug.value = canonical
    }
    if (route.name === 'home' && 'product' in route.query) {
      void router.replace(buildSpotlightProductRoute(canonical, route.query, { preserveSku: true }))
    }
    return
  }
  if (route.name === 'home' && catalogProducts.value.length > 0) {
    const picked = selectDefaultSpotlightProduct(catalogProducts.value)
    if (picked?.slug && String(picked.slug) !== selectedSlug.value) {
      selectedSlug.value = String(picked.slug)
    }
  }
}

watch(
  [() => route.name, () => route.params.slug, () => route.query.product],
  syncSelectedSlugFromRoute,
)

const onKeydown = (event: KeyboardEvent) => {
  if (isCatalogRoute.value || detailsModalOpen.value) return
  const tag = (event.target as HTMLElement | null)?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
  if (event.key === 'ArrowLeft') stepSkuSlide(-1)
  else if (event.key === 'ArrowRight') stepSkuSlide(1)
}

const showAnnouncementIfNeeded = () => {
  const announcement = appStore.config?.announcement as HomeAnnouncement | undefined
  if (announcement && shouldShow(announcement)) {
    activeAnnouncement.value = announcement
    announcementVisible.value = true
  }
}

onMounted(async () => {
  window.addEventListener('keydown', onKeydown)
  if (isCatalogRoute.value) {
    catalogLoading.value = false
    return
  }
  await loadShowcaseCatalog()
  if (route.name === 'home') {
    showAnnouncementIfNeeded()
  }
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
  if (headerShowcase) {
    headerShowcase.active = false
    headerShowcase.items = []
    headerShowcase.selectedSlug = ''
    headerShowcase.hasMore = false
    headerShowcase.hiddenCount = 0
    headerShowcase.onSelect = null
  }
})
</script>
