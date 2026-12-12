<template>
  <div class="pb-16 pt-4 lg:pt-6">
    <div class="sp-stage-container">
      <!-- Subtle Minimal Breadcrumb -->
      <div class="mb-6 flex items-center justify-between gap-4">
        <RouterLink
          :to="backToListTo"
          class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-1.5 text-xs font-medium text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground"
        >
          <ArrowLeft class="h-3.5 w-3.5" />
          <span>{{ t('spotlight.nav.allProducts') }}</span>
        </RouterLink>
        <span v-if="categoryName" class="text-xs font-medium text-muted-foreground">
          {{ categoryName }}
        </span>
      </div>

      <!-- Loading Skeleton -->
      <div
        v-if="loading"
        class="grid grid-cols-1 items-center gap-10 lg:grid-cols-[minmax(0,1fr)_430px] lg:gap-16 xl:gap-24"
        aria-hidden="true"
      >
        <div class="flex flex-col items-center justify-center py-8">
          <div class="aspect-[1.58/1] w-[min(340px,86vw)] animate-pulse rounded-[22px] bg-secondary sm:w-[388px]" />
          <div class="mt-6 h-5 w-32 animate-pulse rounded-lg bg-secondary" />
        </div>
        <div class="sp-card h-[440px] w-full animate-pulse" />
      </div>

      <!-- Not Found -->
      <EmptyState
        v-else-if="!product"
        icon="package"
        :title="t('productDetail.notFound')"
        :action-label="t('spotlight.nav.allProducts')"
        action-to="/products"
      />

      <!-- Main Split Stage + Purchase Card -->
      <div v-else class="space-y-12">
        <div class="grid grid-cols-1 items-center gap-8 lg:grid-cols-[minmax(0,1fr)_430px] lg:gap-16 xl:gap-24">
          <SpotlightStage
            :stage-key="activeStageKey"
            :product-title="productTitle"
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
            :product="product"
            :title="productTitle"
            :subtitle="productSubtitle"
            :fulfillment-label="getFulfillmentTypeLabel(product.fulfillment_type)"
            :stock-label="getStockStatusLabel(product)"
            :stock-status="product.stock_status"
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
            :has-details="Boolean(sanitizedContent)"
            @select-sku="selectedSkuId = $event"
            @select-plan="selectSkuSpec"
            @update:quantity="quantity = $event"
            @quantity-input="handleQuantityInput"
            @buy-now="buyNow"
            @add-to-cart="addToCart"
            @go-login="goLogin"
            @open-details="scrollToDetails"
            @copy-affiliate="copyAffiliateLink"
          />
        </div>

        <!-- Rich Text Product Details -->
        <section v-if="sanitizedContent" ref="detailsSectionRef" class="sp-card p-6 sm:p-9">
          <h2 class="mb-5 border-b border-border pb-3.5 text-base font-semibold tracking-[-0.02em] text-foreground">
            {{ t('productDetail.details') }}
          </h2>
          <div class="prose prose-sm max-w-none dark:prose-invert" v-html="sanitizedContent" />
        </section>

        <!-- Related Articles / Guides -->
        <section v-if="relatedPosts.length > 0" class="space-y-4">
          <h2 class="text-base font-semibold tracking-[-0.02em] text-foreground">
            {{ t('productDetail.relatedPosts') }}
          </h2>
          <div class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
            <RouterLink
              v-for="post in relatedPosts"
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
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import DOMPurify from 'dompurify'
import { ArrowLeft } from 'lucide-vue-next'
import { useAppStore } from '../../stores/app'
import { useProductDetail } from '../../composables/useProductDetail'
import { resolveDetailPrice } from '../../utils/detailPrice'
import { formatDirectCreditPlanLabel } from '../../utils/directPurchase'
import { getImageUrl } from '../../utils/image'
import EmptyState from '../../components/EmptyState.vue'
import SpotlightStage, { type SpotlightStageDot } from './components/SpotlightStage.vue'
import SpotlightBuyCard from './components/SpotlightBuyCard.vue'
import {
  buildSpotlightSkuSlides,
  extractSpotlightSubtitle,
  formatSpotlightCardPrice,
  resolveSpotlightProductAccent,
} from './utils/spotlightShowcase'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()
const detailsSectionRef = ref<HTMLElement | null>(null)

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
  loading, product, isDirect, isHostedRecharge, relatedPosts, currentImage,
  selectedSkuId, activeSkuSpec, quantity, purchaseWarning,
  activeSkus, directSkuSpecs, selectedSku, hostedRegionOptions, hostedChannelOptions,
  selectedSkuMemberPrice, hasMemberPrice,
  hasSelectedSkuWholesalePrice, selectedSkuWholesaleFinalIsMember, selectedSkuWholesaleFinalPrice,
  selectedSkuWholesaleRules,
  selectedSkuPromotionPrice, selectedSkuPromotionFinalIsMember, selectedSkuPromotionFinalPrice,
  isSkuPurchasable, skuDisplayText, skuStockText, selectSkuSpec,
  quantityEffectiveLimit, quantityEffectiveMin, handleQuantityInput,
  requiresLogin, canPurchase, cannotPurchaseReason,
  categoryName, images, backToListTo,
  addToCart, buyNow, goLogin,
  canShareAffiliateLink, copyAffiliateLink, affiliateRateHint,
} = useProductDetail({ onLoaded: applyQuerySkuSelection })

watch(() => route.query.sku, applyQuerySkuSelection)

const accent = computed(() =>
  resolveSpotlightProductAccent(product.value?.id ?? product.value?.slug, 0),
)

const productTitle = computed(() => getLocalizedText(product.value?.title))
const productSubtitle = computed(() => extractSpotlightSubtitle(getLocalizedText(product.value?.description)))

const resolvedPrice = computed(() => {
  const sku = selectedSku.value
  const item = product.value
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
    productTitle: productTitle.value,
    productSlug: product.value?.slug,
    fallbackSublabel:
      categoryName.value ||
      (product.value ? getFulfillmentTypeLabel(product.value.fulfillment_type) : ''),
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
    key: product.value?.slug || String(product.value?.id || 'default'),
    specTitle: productTitle.value,
    sublabel: categoryName.value,
    period: null,
    dotLabel: productTitle.value,
    available: true,
    accent: accent.value,
  }
})

const activeSlideAccent = computed(() => activeSkuSlide.value.accent || accent.value)
const activeStageKey = computed(() => `${product.value?.slug || product.value?.id || 'product'}::${activeSkuSlide.value.key}`)
const activeBrandName = computed(() => {
  if (activeSkuSlide.value.specTitle.toLowerCase() === productTitle.value.toLowerCase()) {
    return categoryName.value || productTitle.value
  }
  return productTitle.value
})

const activeRegionLabel = computed(() => {
  if (!isDirect.value && !isHostedRecharge.value) return ''
  const selected = hostedRegionOptions.value.find((opt) => opt.selected)
  return selected?.label || ''
})

const stagePriceDisplay = computed(() => {
  if (!product.value) return ''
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
  if (currentImage.value || images.value[0]) return currentImage.value || images.value[0] || ''
  const catIcon = product.value?.category?.icon
  return catIcon ? getImageUrl(catIcon) : ''
})

const stageDots = computed<SpotlightStageDot[]>(() =>
  skuSlides.value.map((slide, index) => ({
    key: slide.key,
    label: slide.dotLabel,
    active: index === activeSkuSlideIndex.value,
    available: slide.available,
  })),
)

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

const onKeydown = (event: KeyboardEvent) => {
  const tag = (event.target as HTMLElement | null)?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
  if (event.key === 'ArrowLeft') stepSkuSlide(-1)
  else if (event.key === 'ArrowRight') stepSkuSlide(1)
}

onMounted(() => {
  window.addEventListener('keydown', onKeydown)
})

onUnmounted(() => {
  window.removeEventListener('keydown', onKeydown)
})

const wholesaleHints = computed(() =>
  selectedSkuWholesaleRules.value.slice(0, 3).map((tier: any) => formatWholesaleTier(tier)),
)

const promotionHints = computed(() => {
  if (!product.value || !hasPromotionRules(product.value)) return []
  return getPromotionRules(product.value).slice(0, 2).map((rule: any) => formatPromotionRule(rule))
})

const sanitizedContent = computed(() => {
  const raw = getLocalizedText(product.value?.content)
  return raw ? DOMPurify.sanitize(raw) : ''
})

const scrollToDetails = () => {
  detailsSectionRef.value?.scrollIntoView({ behavior: 'smooth', block: 'start' })
}
</script>
