<template>
  <!-- When template_mode === 'list', router maps /products and /categories/:slug to Home; delegate to catalog view -->
  <SpotlightProducts v-if="isCatalogRoute" />

  <div v-else class="flex flex-1 flex-col justify-center py-4 lg:py-8">
    <div class="sp-stage-container flex flex-1 flex-col justify-center">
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
              :src="item.image"
              alt=""
              class="h-5 w-5 rounded-[6px] object-cover"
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
        v-if="catalogLoading"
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
        v-else-if="catalogProducts.length === 0"
        class="sp-card mx-auto flex max-w-md flex-col items-center gap-3 px-8 py-14 text-center"
      >
        <PackageOpen class="h-10 w-10 text-muted-foreground/60" />
        <h1 class="text-lg font-semibold text-foreground">{{ t('spotlight.home.emptyTitle') }}</h1>
        <p class="text-sm text-muted-foreground">{{ t('spotlight.home.emptyDesc') }}</p>
      </div>

      <!-- Split Showcase Stage + Instant Purchase Card -->
      <div
        v-else
        class="grid grid-cols-1 items-center gap-8 lg:grid-cols-[minmax(0,1fr)_430px] lg:gap-16 xl:gap-24"
      >
        <SpotlightStage
          :stage-key="activeProduct?.slug || selectedSlug"
          :title="activeTitle"
          :category-label="categoryName"
          :sku-subtitle="activeSkuCaption"
          :caption-subtitle="activeStageCaption"
          :price-label="stagePriceDisplay"
          :badge-label="activeProduct ? getFulfillmentTypeLabel(activeProduct.fulfillment_type) : ''"
          :current-image="stageCurrentImage"
          :accent="activeAccent"
          :dots="stageDots"
          @select-dot="handleSelectDot"
          @prev="stepProduct(-1)"
          @next="stepProduct(1)"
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
          :accent="activeAccent"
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
          :detail-route="activeProduct?.slug ? `/products/${activeProduct.slug}` : ''"
          @select-sku="selectedSkuId = $event"
          @select-plan="selectSkuSpec"
          @update:quantity="quantity = $event"
          @quantity-input="handleQuantityInput"
          @buy-now="buyNow"
          @add-to-cart="addToCart"
          @go-login="goLogin"
          @open-details="detailsModalOpen = true"
          @copy-affiliate="copyAffiliateLink"
        />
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
                v-if="activeProduct?.slug"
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
import DOMPurify from 'dompurify'
import { LayoutGrid, PackageOpen, X } from 'lucide-vue-next'
import { productAPI } from '../../api'
import { useAppStore } from '../../stores/app'
import { useProductDetail } from '../../composables/useProductDetail'
import { useAnnouncement, type HomeAnnouncement } from '../../composables/useAnnouncement'
import { usePageSeo } from '../../composables/usePageSeo'
import { getFirstImageUrl } from '../../utils/image'
import { resolveDetailPrice } from '../../utils/detailPrice'
import AnnouncementModal from '../../components/AnnouncementModal.vue'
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
  buildSpotlightSwitcherItems,
  extractSpotlightSubtitle,
  resolveSpotlightProductAccent,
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

usePageSeo({
  canonicalPath: () => '/',
})

const catalogLoading = ref(true)
const catalogProducts = ref<any[]>([])
const selectedSlug = ref('')
const detailsModalOpen = ref(false)
const activeAnnouncement = ref<HomeAnnouncement | null>(null)
const announcementVisible = ref(false)

const {
  getLocalizedText, siteCurrency, formatPrice,
  getFulfillmentTypeLabel, getStockStatusLabel,
  hasPromotionPrice, getPromotionPriceAmount, getPromotionSaveAmount,
  hasSkuPromotionPrice, getSkuPromotionSaveAmount,
  hasPromotionRules, getPromotionRules, formatPromotionRule, formatWholesaleTier,
  loading: detailLoading, product: detailProduct, isDirect, isHostedRecharge,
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
})

const switcher = computed(() =>
  buildSpotlightSwitcherItems(catalogProducts.value, SPOTLIGHT_MAX_PILL_ITEMS),
)

const switcherHeaderItems = computed<SpotlightHeaderSwitcherItem[]>(() =>
  switcher.value.items.map((item: any) => {
    const title = getLocalizedText(item?.title) || item?.slug || ''
    return {
      id: item?.id ?? item?.slug,
      slug: String(item?.slug || ''),
      title,
      image: getFirstImageUrl(item?.images),
      monogram: buildSpotlightMonogram(title),
    }
  }),
)

const mobilePillGridClass = computed(() => {
  const count = switcherHeaderItems.value.length + (switcher.value.hasMore ? 1 : 0)
  if (count <= 2) return 'grid-cols-2'
  return 'grid-cols-3'
})

const selectedSummaryProduct = computed(() =>
  catalogProducts.value.find((item: any) => String(item?.slug || '') === selectedSlug.value) || null,
)

const activeProduct = computed(() => {
  if (detailProduct.value && String(detailProduct.value.slug || '') === selectedSlug.value) {
    return detailProduct.value
  }
  return selectedSummaryProduct.value
})

const activeSwitcherIndex = computed(() => {
  const idx = switcher.value.items.findIndex((item: any) => String(item?.slug || '') === selectedSlug.value)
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

const stagePriceDisplay = computed(() => {
  if (!activeProduct.value) return ''
  return formatPrice(resolvedPrice.value.final, siteCurrency.value)
})

const activeSkuCaption = computed(() => {
  if (!selectedSku.value) return ''
  return skuDisplayText(selectedSku.value)
})

const activeStageCaption = computed(() => {
  if (activeSkuCaption.value && activeSkus.value.length > 1) return activeSkuCaption.value
  return categoryName.value
})

const stageCurrentImage = computed(() => {
  if (detailProduct.value && String(detailProduct.value.slug || '') === selectedSlug.value) {
    return currentImage.value || images.value[0] || ''
  }
  return getFirstImageUrl(selectedSummaryProduct.value?.images)
})

const stageDots = computed<SpotlightStageDot[]>(() =>
  switcherHeaderItems.value.map((item) => ({
    key: item.slug,
    label: item.title,
    active: item.slug === selectedSlug.value,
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

const hasProductNotes = computed(() => Boolean(sanitizedContent.value || activeDescription.value))

const selectProduct = (slug: string) => {
  const normalized = String(slug || '').trim()
  if (!normalized || normalized === selectedSlug.value) return
  selectedSlug.value = normalized
  detailsModalOpen.value = false
  if (route.name === 'home') {
    const nextQuery = { ...route.query, product: normalized }
    void router.replace({ query: nextQuery })
  }
}

const handleSelectDot = (index: number) => {
  const target = switcherHeaderItems.value[index]
  if (target) selectProduct(target.slug)
}

const stepProduct = (delta: number) => {
  const list = switcherHeaderItems.value
  if (list.length <= 1) return
  const currentIdx = list.findIndex((item) => item.slug === selectedSlug.value)
  const baseIdx = currentIdx >= 0 ? currentIdx : 0
  const nextIdx = (baseIdx + delta + list.length) % list.length
  const target = list[nextIdx]
  if (target) selectProduct(target.slug)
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

watch(
  () => route.query.product,
  (val) => {
    const slug = String(val || '').trim()
    if (!slug || slug === selectedSlug.value) return
    if (catalogProducts.value.some((item: any) => String(item?.slug || '') === slug)) {
      selectedSlug.value = slug
    }
  },
)

const onKeydown = (event: KeyboardEvent) => {
  if (isCatalogRoute.value || detailsModalOpen.value) return
  const tag = (event.target as HTMLElement | null)?.tagName
  if (tag === 'INPUT' || tag === 'TEXTAREA' || tag === 'SELECT') return
  if (event.key === 'ArrowLeft') stepProduct(-1)
  else if (event.key === 'ArrowRight') stepProduct(1)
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
  catalogLoading.value = true
  try {
    const res = await productAPI.list({ page: 1, page_size: 24 })
    const raw = res.data?.data
    const list = Array.isArray(raw) ? raw : (Array.isArray(raw?.items) ? raw.items : [])
    catalogProducts.value = list
    const preferred = String(route.query.product || '').trim()
    const picked = selectDefaultSpotlightProduct(list, preferred)
    if (picked?.slug) {
      selectedSlug.value = String(picked.slug)
    }
  } catch (error) {
    console.error('Failed to load spotlight showcase products:', error)
    catalogProducts.value = []
  } finally {
    catalogLoading.value = false
    syncHeaderShowcase()
  }
  showAnnouncementIfNeeded()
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
