<template>
  <div class="au-container au-purchase" :class="{ 'pt-5 pb-24 lg:pb-14': !homeSlug }">
    <div v-if="loading && !product" class="grid gap-6 lg:grid-cols-2">
      <div class="au-card h-20 animate-pulse lg:h-96" />
      <div class="au-card h-96 animate-pulse" />
    </div>
    <EmptyState v-else-if="!product" icon="package" :title="t('productDetail.notFound')" :action-label="t('aurora.detail.backToList')" action-to="/products" />
    <template v-else>
      <BreadcrumbNav v-if="!homeSlug" class="mb-4 hidden lg:block"
        :items="[{ label: t('nav.home'), to: '/' }, { label: t('nav.products'), to: '/products' }, { label: title }]" />
      <nav v-if="groups.length > 1 || shortcuts.length > 1 || config.show_all_products_entry !== false"
        class="mb-3 flex min-w-0 items-center gap-2 lg:mb-6" :aria-label="t('spotlight.nav.catalog')">
        <div class="au-product-tabs flex min-w-0 flex-1 items-center gap-1 overflow-x-auto py-1 text-xs font-semibold sm:text-sm"
          :data-style="product.plan_group_tab_style">
          <button v-for="group in groups.length > 1 ? groups : []" :key="group.plan" type="button"
            class="inline-flex min-h-11 shrink-0 items-center gap-1.5 rounded-full px-2.5 transition-colors sm:px-5"
            :aria-pressed="group.credit === showCredit"
            :class="group.credit === showCredit ? 'bg-card text-primary shadow-sm ring-1 ring-inset ring-border' : 'text-muted-foreground hover:bg-card/60'"
            @click="group.credit !== showCredit && selectSkuSpec(group.plan)">
            <component :is="group.credit ? Terminal : Sparkles" class="hidden size-4 min-[380px]:block" />
            {{ t(group.credit ? 'hostedRecharge.credits' : 'hostedRecharge.subscriptions') }}
          </button>
          <RouterLink v-for="entry in shortcuts.filter(p => groups.length < 2 || p.slug !== product.slug)" :key="entry.slug"
            :to="getProductRoutePath(entry) || buildSpotlightProductRoute(entry.slug, route.query)"
            class="inline-flex min-h-11 shrink-0 items-center rounded-full px-3 sm:px-5"
            :class="[entry.slug === product.slug ? 'bg-card text-primary shadow-sm' : 'text-muted-foreground hover:bg-card/60',
              groups.length > 1 && config.show_all_products_entry !== false && 'max-sm:hidden']"
            @mouseenter="prefetchAuroraProductDetail(entry.slug)" @focus="prefetchAuroraProductDetail(entry.slug)">
            <span class="max-w-40 truncate">{{ getLocalizedText(entry.title) }}</span>
          </RouterLink>
        </div>
        <RouterLink v-if="config.show_all_products_entry !== false" to="/products"
          class="inline-flex min-h-11 shrink-0 items-center gap-1.5 text-xs font-medium text-muted-foreground hover:text-primary sm:text-sm">
          <LayoutGrid class="size-4" /><span class="max-[355px]:sr-only" :class="{ 'max-sm:sr-only': appStore.locale === 'en-US' }">{{ t('spotlight.nav.allProducts') }}</span>
        </RouterLink>
      </nav>

      <div class="au-purchase-layout grid min-w-0 items-center gap-4 lg:gap-10" :style="split">
        <AuroraShowcase :product="product" :slides="slides" :index="index" :region="region" :price="total"
          :quote="quoteLabel" :direct="isDirect" v-model:image="currentImage" :images="images"
          :stock="getStockStatusLabel(product)" :fulfillment="getFulfillmentTypeLabel(product.fulfillment_type)"
          :copy-link="canShareAffiliateLink ? tryCopyAffiliateLink : undefined" :affiliate-rate="affiliateRate" @slide="switchSlide">
          <button v-if="info?.available" type="button" class="inline-flex min-h-10 items-center gap-1.5 text-left hover:underline" @click="info.open()">
            <BookOpen class="size-4 shrink-0" />{{ t(info.hasGuides ? 'spotlight.card.viewDetailsAndGuide' : 'spotlight.card.viewDetails') }}
          </button>
        </AuroraShowcase>

        <section class="au-card min-w-0 space-y-4 p-3.5 sm:p-6">
          <HostedRechargeSkuPicker v-if="isDirect && directSkuSpecs.length" :key="product.id" :plans="pickerPlans"
            :active-plan="activeSkuSpec" :regions="hostedRegionOptions" :channels="hostedChannelOptions"
            :self-check="product.self_check_config" :product-key="product.slug || product.id" :plan-prices="planPrices"
            :group-tab-style="product.plan_group_tab_style" compact-storefront compact-single-option tabbed-groups hide-group-tabs
            @select-plan="selectSkuSpec" @select-sku="selectSkuById">
            <template v-if="matrix && rows.length" #plan-title>
              <span class="text-base font-bold">{{ resolveAuroraLocalized(matrixConfig?.title, appStore.locale, t('aurora.matrix.select')) }}</span>
            </template>
            <template v-if="matrix && rows.length" #matrix>
              <AuroraPlanGrid :regions="matrix.regions" :rows="rows" :selected="selectedSkuId" :currency="siteCurrency"
                :format="unit" :note="resolveAuroraLocalized(matrixConfig?.footer_note, appStore.locale)" @select="selectSkuById" />
            </template>
            <template #before-bottom-actions>
              <GroupOfferHint v-if="canPurchase" :product-id="product.id" :sku-id="selectedSkuId" :variant-label="groupVariantLabel" />
              <AuroraOffer v-if="offer" :offer="offer" :count="offers.length" :hint="promotionHint" :selection="selection" />
            </template>
          </HostedRechargeSkuPicker>
          <!-- Standard Multi-SKU 4-Column Grid -->
          <div v-else-if="activeSkus.length > 1" class="space-y-2">
            <div class="text-xs font-semibold text-muted-foreground">{{ t('productDetail.skuTitle') }}</div>
            <div class="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-4">
              <button
                v-for="sku in activeSkus"
                :key="sku.id"
                type="button"
                :disabled="!isSkuPurchasable(sku)"
                class="flex flex-col items-start rounded-xl border p-2.5 text-left transition-all disabled:opacity-45"
                :class="normalizeSkuId(sku.id) === selectedSkuId
                  ? 'border-primary bg-primary/8 ring-1 ring-primary/30'
                  : 'border-border bg-background hover:border-primary/40'"
                @click="selectedSkuId = normalizeSkuId(sku.id)"
              >
                <span class="line-clamp-2 text-xs font-semibold text-foreground">{{ skuDisplayText(sku) }}</span>
                <span class="mt-1 font-mono text-xs font-bold text-primary">{{ display((getSkuComparablePriceCents(sku) ?? 0) / 100) }}</span>
                <span class="mt-0.5 text-[10px] text-muted-foreground">{{ skuStockText(sku) }}</span>
              </button>
            </div>
          </div>

          <!-- Quantity Stepper (non-direct products) -->
          <div v-if="!isDirect && quantityEffectiveLimit !== quantityEffectiveMin" class="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-border bg-secondary/30 px-3 py-2.5">
            <span class="text-xs font-semibold text-foreground">{{ t('productDetail.quantity') }}</span>
            <div class="flex items-center gap-2">
              <button
                type="button"
                class="grid size-11 place-items-center rounded-lg border border-border bg-card text-sm font-bold hover:border-primary/40"
                :aria-label="t('spotlight.card.decreaseQty')"
                :disabled="quantity <= quantityEffectiveMin"
                @click="quantity = Math.max(quantityEffectiveMin, quantity - 1)"
              >
                -
              </button>
              <input
                :value="quantity"
                type="number"
                :min="quantityEffectiveMin"
                :max="quantityEffectiveLimit ?? undefined"
                :aria-label="t('productDetail.quantity')"
                class="h-11 w-12 rounded-lg border border-border bg-card text-center font-mono text-base font-semibold text-foreground"
                @input="handleQuantityInput"
              />
              <button
                type="button"
                class="grid size-11 place-items-center rounded-lg border border-border bg-card text-sm font-bold hover:border-primary/40"
                :aria-label="t('spotlight.card.increaseQty')"
                :disabled="quantityEffectiveLimit !== null && quantity >= quantityEffectiveLimit"
                @click="quantity = quantityEffectiveLimit !== null ? Math.min(quantityEffectiveLimit, quantity + 1) : quantity + 1"
              >
                +
              </button>
            </div>
          </div>
          <div v-if="selectedSkuWholesaleRules.length" class="flex flex-wrap gap-2">
            <span v-for="(tier, i) in selectedSkuWholesaleRules" :key="i" class="rounded-full bg-secondary px-2 py-1 text-xs">{{ formatWholesaleTier(tier) }}</span>
          </div>
          <template v-if="!isDirect || !directSkuSpecs.length || product.self_check_config?.enabled === false || product.self_check_config?.entry_position !== 'bottom_actions'">
            <GroupOfferHint v-if="canPurchase && quantity === 1" :product-id="product.id" :sku-id="selectedSkuId" :variant-label="groupVariantLabel" />
            <AuroraOffer v-if="offer" :offer="offer" :count="offers.length" :hint="promotionHint" :selection="selection" />
          </template>
          <Alert v-if="purchaseWarning" variant="destructive">
            <AlertDescription>{{ purchaseWarning }}</AlertDescription>
          </Alert>
          <div class="space-y-3 border-t border-border pt-4">
            <ProductQuote v-if="quoteEnabled && total" v-model="businessQuote" :base="quoteBaseTotal" :rate="quoteRate"
              :currency="siteCurrency" :price-label="priceLabel" :original-display="original" />
            <div v-else class="flex flex-wrap items-center justify-between gap-2" aria-live="polite">
              <div class="min-w-0 text-sm font-semibold [overflow-wrap:anywhere]">{{ isDirect ? spec : t('spotlight.card.totalLabel') }}</div>
              <div v-if="total" class="ml-auto flex flex-wrap items-baseline justify-end gap-2 tabular-nums">
                <span v-if="priceLabel" class="rounded-md bg-primary/10 px-1.5 py-1 text-[11px] font-semibold text-primary">{{ priceLabel }}</span>
                <s v-if="original" class="text-xs text-muted-foreground">{{ original }}</s>
                <strong class="text-2xl font-extrabold tracking-tight">{{ total }}</strong>
              </div>
            </div>
            <div ref="cta" class="flex items-stretch gap-2.5">
              <button v-if="!requiresLogin" type="button" :disabled="!canPurchase" :aria-label="t('productDetail.addToCart')"
                :title="t('productDetail.addToCart')" class="grid min-h-12 w-12 shrink-0 place-items-center rounded-xl border border-border hover:border-primary disabled:opacity-45"
                @click="addToCart"><ShoppingCart class="size-5" /></button>
              <button type="button" :disabled="!requiresLogin && !canPurchase"
                class="au-btn-gradient inline-flex min-h-12 flex-1 items-center justify-center gap-2 rounded-xl px-3 text-sm font-bold disabled:opacity-45"
                @click="requiresLogin ? goLogin() : buyNow()">
                {{ requiresLogin ? t('productDetail.loginToBuy') : canPurchase ? t('productDetail.buyNow') : (cannotPurchaseReason || t('products.stockStatus.outOfStock')) }}
                <ArrowRight v-if="canPurchase" class="size-4" />
              </button>
            </div>
          </div>
          <p v-if="getLocalizedText(config.buy_card_promise)" class="text-center text-xs text-muted-foreground">{{ getLocalizedText(config.buy_card_promise) }}</p>
        </section>
      </div>
      <AuroraProductInfo ref="info" :key="product.id" :product="product" :spec="spec" :total="total" :quote="quoteLabel"
        :requires-login="requiresLogin" :can-purchase="canPurchase" :format-date="formatRelatedPostDate" @login="goLogin" @buy="buyNow" />
      <RouterLink v-if="!homeSlug" :to="backToListTo" class="mt-6 inline-flex items-center gap-1.5 text-xs font-semibold text-muted-foreground hover:text-primary">
        <ArrowLeft class="size-3.5" />{{ t('aurora.detail.backToList') }}
      </RouterLink>
      <SpotlightMobileBuyBar :visible="sticky && !info?.drawerOpen && !route.query.sheet" :product-title="title"
        :spec-label="spec" :direct="isDirect" :price-display="total" :business-quote="businessQuote"
        :price-label="priceLabel" :original-display="original" :requires-login="requiresLogin" :can-purchase="canPurchase"
        :cannot-purchase-reason="cannotPurchaseReason" @add-to-cart="addToCart" @buy-now="buyNow" @go-login="goLogin" />
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useIntersectionObserver } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ArrowLeft, ArrowRight, BookOpen, LayoutGrid, ShoppingCart, Sparkles, Terminal } from 'lucide-vue-next'
import { useAppStore } from '@/stores/app'
import { useProductDetail } from '@/composables/useProductDetail'
import { usePageQuery } from '@/composables/usePageQuery'
import { getProductRoutePath, productSelectionQuery } from '@/utils/productRoute'
import { formatDirectCreditPlanLabel, getDirectSkuRegion, isDirectCreditPlanOption, isHostedChannel2Sku, UNKNOWN_DIRECT_SKU_REGION } from '@/utils/directPurchase'
import { orderPlanLabel, orderRechargeRegion } from '@/utils/orderPresentation'
import { buildPlanMinPriceMap } from '@/utils/hostedPlanComparison'
import GroupOfferHint from '@/components/groupBuy/GroupOfferHint.vue'
import ProductQuote from '@/components/ProductQuote.vue'
import BreadcrumbNav from '@/components/BreadcrumbNav.vue'
import EmptyState from '@/components/EmptyState.vue'
import HostedRechargeSkuPicker from '@/components/HostedRechargeSkuPicker.vue'
import { Alert, AlertDescription } from '@/components/ui/alert'
import SpotlightMobileBuyBar from '../spotlight/components/SpotlightMobileBuyBar.vue'
import { featuredOffer, offerUnitPrice } from '../spotlight/utils/spotlightPromotions'
import { useSpotlightOffers } from '../spotlight/utils/useSpotlightOffers'
import { buildSpotlightSkuSlides, buildSpotlightProductRoute, formatSpotlightCardPrice, spotlightLineTotal } from '../spotlight/utils/spotlightShowcase'
import { readAuroraConfig, resolveAuroraLocalized } from './utils/auroraConfig'
import { auroraCatalogState, lastAuroraSelection, loadAuroraProductDetail, prefetchAuroraProductDetail, resolveAuroraSeedProduct, useAuroraProducts } from './utils/auroraCatalog'
import { buildSelectionMatrix } from './utils/pricingMatrix'
import AuroraShowcase from './components/AuroraShowcase.vue'
import AuroraPlanGrid from './components/AuroraPlanGrid.vue'
import AuroraOffer from './components/AuroraOffer.vue'
import AuroraProductInfo from './components/AuroraProductInfo.vue'

const props = defineProps<{ homeSlug?: string }>()
const route = useRoute()
const patchQuery = usePageQuery()
const { t } = useI18n()
const appStore = useAppStore()
const config = computed(() => readAuroraConfig(appStore.config))
const slug = computed(() => props.homeSlug ?? String(route.params.slug || ''))
const products = useAuroraProducts()
const shortcuts = computed(() => {
  const limit = Math.min(6, Math.max(1, Number(config.value.header_max_products) || 4))
  return products.value.slice(0, limit)
})
const {
  getLocalizedText, siteCurrency, formatPrice, getFulfillmentTypeLabel, getStockStatusLabel,
  quoteEnabled, businessQuote, quoteRate, quotePrice, quoteBaseTotal, detailPrice,
  loading, product, isDirect, isHostedRecharge, currentImage, selectedSkuId, selectedSku, quantity, purchaseWarning,
  activeSkus, directSkuSpecs, activeSkuSpec, selectSkuSpec, selectSkuById, hostedRegionOptions, hostedChannelOptions,
  isSkuPurchasable, skuDisplayText, skuStockText, skuGroupKey, getSkuComparablePriceCents,
  quantityEffectiveLimit, quantityEffectiveMin, handleQuantityInput, normalizeSkuId,
  requiresLogin, canPurchase, cannotPurchaseReason, categoryName, images, backToListTo,
  addToCart, buyNow, goLogin, loadProduct, formatRelatedPostDate, formatWholesaleTier, selectedSkuWholesaleRules,
  canShareAffiliateLink, tryCopyAffiliateLink, affiliateRate, formatPromotionRule,
} = useProductDetail({
  slug, syncRoute: true, manageSeo: props.homeSlug === undefined,
  initialProduct: () => resolveAuroraSeedProduct(slug.value),
  fetchDetail: loadAuroraProductDetail,
  isPromotionExpired: () => expired.value,
  resolvePromotionPrice: (sku, qty) => expired.value ? null
    : offerUnitPrice(featuredOffer(offers.value, sku.price_amount, qty), sku, qty),
})
watch(() => auroraCatalogState.loaded, (loaded, previous) => {
  if (previous && !loaded) void loadProduct()
})
const offers = useSpotlightOffers(() => product.value ? [product.value] : [], () => {
  if (!loading.value && product.value) void loadProduct()
})
const expired = computed(() => !!product.value?.promotion_rules?.length && !offers.value.length)
const basePrice = computed(() => selectedSku.value?.price_amount ?? product.value?.price_amount)
const offer = computed(() => featuredOffer(offers.value, basePrice.value, quantity.value))
const promotionHint = computed(() => {
  const current = offer.value
  if (!current) return ''
  if (current.rule.type !== 'special_price') return formatPromotionRule({ ...current.rule, value: String(current.value / 100) })
  return current.minimum ? t('spotlight.promotions.specialHint', { amount: formatPrice(current.rule.min_amount, siteCurrency.value) })
    : t('spotlight.promotions.noMinimum')
})
const selection = computed(() => ({
  product: slug.value,
  ...productSelectionQuery(selectedSkuId.value, quantity.value, quantityEffectiveMin.value, businessQuote.value),
}))
watch(selection, value => {
  if (product.value?.slug === value.product) lastAuroraSelection.value = value
}, { flush: 'post' })
watch(() => route.query.sheet, sheet => {
  if (sheet && props.homeSlug && !route.query.product) patchQuery({ product: slug.value })
})
const title = computed(() => getLocalizedText(product.value?.title))
const matrixConfig = computed(() => config.value.pricing_matrix)
const preferredRegions = computed(() => {
  const category = product.value?.category?.slug || auroraCatalogState.categories.find(c => c.id === product.value?.category_id)?.slug
  return matrixConfig.value?.tabs?.find(tab => !tab.category_slug || tab.category_slug === category)?.regions
})
const slides = computed(() => buildSpotlightSkuSlides({
  isDirectOrHosted: isDirect.value, directSpecs: directSkuSpecs.value, activeSkus: activeSkus.value,
  productTitle: title.value, productSlug: product.value?.slug, fallbackSublabel: categoryName.value,
  defaultSkuFallback: t('productDetail.skuFallback'), locale: appStore.locale, skuDisplayText, isSkuPurchasable,
  formatCreditLabel: formatDirectCreditPlanLabel,
  groupLabels: { subscriptions: t('hostedRecharge.subscriptions'), credits: t('hostedRecharge.credits') },
}))
const index = computed(() => Math.max(0, slides.value.findIndex(item =>
  isDirect.value ? item.planValue === activeSkuSpec.value : item.skuId === selectedSkuId.value)))
const slide = computed(() => slides.value[index.value])
const showCredit = computed(() => slide.value?.group === 'credits')
const groups = computed(() => [false, true].flatMap(credit => {
  const plans = directSkuSpecs.value.filter(p => isDirectCreditPlanOption(p) === credit)
  const preferred = plans.find(plan => activeSkus.value.some((sku: any) => skuGroupKey(sku) === plan.value && isSkuPurchasable(sku)))
  return plans.length ? [{ credit, plan: (preferred || plans[0]!).value }] : []
}))
const pickerPlans = computed(() => {
  const names = new Map(slides.value.map(s => [s.planValue, s.specTitle]))
  return directSkuSpecs.value.map(p => {
    const label = names.get(p.value)
    if (!label || slides.value.some(s => s.planValue !== p.value && s.specTitle === label)) return p
    return { ...p, label, defaultLabel: p.defaultLabel || p.label }
  })
})
const matrix = computed(() => {
  if (!isDirect.value || matrixConfig.value?.enabled === false) return null
  // A region matrix cannot disambiguate missing regions or non-hosted variants
  // with the same plan and region. Leave those SKUs in the standard picker.
  const cells = new Set<string>()
  for (const sku of activeSkus.value) {
    const code = getDirectSkuRegion(sku)
    const key = JSON.stringify([skuGroupKey(sku), code])
    if (code === UNKNOWN_DIRECT_SKU_REGION || (!isHostedRecharge.value && cells.has(key))) return null
    cells.add(key)
  }
  return buildSelectionMatrix({ ...product.value, skus: activeSkus.value }, appStore.locale, {
    plans: pickerPlans.value, planKey: skuGroupKey, priceCents: getSkuComparablePriceCents, selectedId: selectedSkuId.value,
  }, preferredRegions.value)
})
const rows = computed(() => (showCredit.value ? matrix.value?.creditRows : matrix.value?.subscriptionRows) || [])
const region = computed(() => hostedRegionOptions.value.find(o => o.selected)?.label || '')
const spec = computed(() => {
  if (!isDirect.value) return slide.value?.dotLabel || title.value
  return [slide.value?.specTitle, region.value, hostedChannelOptions.value.find(o => o.selected)?.label,
    slide.value?.period && t('spotlight.stage.duration.' + slide.value.period)].filter(Boolean).join(' · ')
})
const planPrices = computed(() => buildPlanMinPriceMap(activeSkus.value, {
  isHostedRecharge: isHostedRecharge.value, getSpecName: skuDisplayText, getPriceCents: getSkuComparablePriceCents,
  formatPrice: amount => formatPrice(quotePrice(amount), siteCurrency.value),
}))
const split = computed(() => {
  const left = Math.max(30, Math.min(65, Number(product.value?.showcase_split_ratio) || 46))
  return { '--left': left + 'fr', '--right': (100 - left) + 'fr' }
})
function switchSlide(next: number) {
  const item = slides.value[next]
  if (item?.planValue) selectSkuSpec(item.planValue)
  else if (item?.skuId) selectSkuById(item.skuId)
}
function groupVariantLabel(id: number) {
  const sku = activeSkus.value.find((s: any) => Number(s.id) === id)
  if (!sku || !isSkuPurchasable(sku) || sku.stock_status === 'out_of_stock') return
  if (!isDirect.value) return skuDisplayText(sku)
  const item = { fulfillment_type: product.value.fulfillment_type, sku_snapshot: sku }
  return [orderPlanLabel(item, appStore.locale, t('hostedRecharge.oneMonth')) || skuDisplayText(sku),
    orderRechargeRegion(item, appStore.locale), isHostedChannel2Sku(sku) && t('hostedRecharge.deliveryTags.channel2')].filter(Boolean).join(' · ')
}
const quoteLabel = computed(() => quoteEnabled.value ? t(businessQuote.value ? 'quote.businessSubtotal' : 'quote.personal') : '')
const display = (amount: number) => isDirect.value
  ? formatSpotlightCardPrice(quotePrice(amount), siteCurrency.value) : formatPrice(quotePrice(amount), siteCurrency.value)
const unit = (price: number) => Number(quotePrice(price)).toFixed(2)
const total = computed(() => isDirect.value && !canPurchase.value ? '' : display(quoteBaseTotal.value))
const original = computed(() => total.value && Number(basePrice.value) > Number(detailPrice.value.final)
  ? display(Number(spotlightLineTotal(basePrice.value, quantity.value))) : '')
const priceLabel = computed(() => {
  const labels = { member: t('products.memberPriceTag'), wholesale: t('products.wholesaleTag'), promotion: t('products.promotionTag') }
  const kind = detailPrice.value.kind
  return original.value && kind ? labels[kind] : ''
})
const info = ref<InstanceType<typeof AuroraProductInfo>>()
const cta = ref<HTMLElement>()
const sticky = ref(false)
useIntersectionObserver(cta, ([entry]) => { sticky.value = !!entry && !entry.isIntersecting }, { rootMargin: '-76px 0px 0px 0px' })
</script>

<style scoped>
.au-purchase { max-width: 1200px; }
.au-product-tabs[data-style="underline"] button { background: transparent; border-radius: 0; box-shadow: none; }
.au-product-tabs[data-style="underline"] button[aria-pressed="true"] { box-shadow: inset 0 -2px currentColor; }
.au-product-tabs[data-style="segmented"] button { border-radius: .75rem; }
.au-product-tabs[data-style="segmented"] button[aria-pressed="true"] { background: var(--au-btn-from); color: var(--storefront-foreground, white); }
.au-product-tabs[data-style="header_pill"] button[aria-pressed="true"] { background: var(--au-ink); color: var(--au-bg-surface); }
.au-purchase-layout { grid-template-columns: minmax(0, 1fr); }
@media (min-width: 1024px) {
  .au-purchase-layout { grid-template-columns: minmax(0, var(--left)) minmax(375px, var(--right)); }
}
</style>
