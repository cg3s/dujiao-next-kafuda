<template>
  <div class="pb-14">
    <div class="au-container pt-6">
      <div v-if="loading" class="space-y-5">
        <div class="h-5 w-48 rounded-lg bg-secondary animate-pulse" />
        <div class="grid grid-cols-1 gap-6 lg:grid-cols-12">
          <div class="au-card h-96 animate-pulse lg:col-span-5" />
          <div class="au-card h-96 animate-pulse lg:col-span-7" />
        </div>
      </div>

      <EmptyState
        v-else-if="!product"
        icon="package"
        :title="t('productDetail.notFound')"
        :action-label="t('aurora.detail.backToList')"
        action-to="/products"
      />

      <div v-else class="space-y-8">
        <!-- Breadcrumb -->
        <BreadcrumbNav
          :items="[
            { label: t('nav.home'), to: '/' },
            { label: t('nav.products'), to: '/products' },
            { label: getLocalizedText(product.title) },
          ]"
        />

        <!-- 2-Column Hero -->
        <div class="grid grid-cols-1 items-start gap-6 lg:grid-cols-12">
          <!-- Left: Square Product Image Gallery -->
          <div class="au-card p-5 lg:col-span-5">
            <div class="flex aspect-square items-center justify-center overflow-hidden rounded-2xl bg-secondary/50 p-6">
              <img
                v-if="currentImage"
                v-adaptive-icon
                :src="currentImage"
                :alt="getLocalizedText(product.title)"
                class="h-full w-full rounded-xl object-contain"
              />
              <div v-else class="text-4xl font-extrabold text-primary/40">
                {{ getLocalizedText(product.title).slice(0, 1).toUpperCase() }}
              </div>
            </div>
            <div v-if="images.length > 1" class="mt-3 flex gap-2 overflow-x-auto pb-1">
              <button
                v-for="(img, idx) in images"
                :key="idx"
                type="button"
                class="h-14 w-14 shrink-0 overflow-hidden rounded-xl border-2 bg-secondary transition-all"
                :class="currentImage === img ? 'border-primary' : 'border-transparent opacity-70 hover:opacity-100'"
                @click="currentImage = img"
              >
                <img v-adaptive-icon :src="img" alt="" class="h-full w-full object-contain" />
              </button>
            </div>
          </div>

          <!-- Right: Purchase Panel -->
          <div class="au-card p-5 sm:p-6 lg:col-span-7 space-y-5">
            <!-- Category & Status Pills -->
            <div class="flex flex-wrap items-center gap-2">
              <span v-if="categoryName" class="rounded-full bg-primary/10 px-2.5 py-0.5 text-xs font-semibold text-primary">
                {{ categoryName }}
              </span>
              <span class="rounded-full bg-emerald-500/12 px-2.5 py-0.5 text-xs font-semibold text-emerald-700 dark:text-emerald-300">
                {{ getStockStatusLabel(product) }}
              </span>
              <span class="rounded-full border border-border bg-secondary px-2.5 py-0.5 text-xs font-medium text-foreground">
                {{ getFulfillmentTypeLabel(product.fulfillment_type) }}
              </span>
              <span class="rounded-full border border-border bg-secondary/60 px-2.5 py-0.5 text-xs font-medium text-muted-foreground">
                {{ getPurchaseTypeLabel(product.purchase_type) }}
              </span>
            </div>

            <div>
              <h1 class="text-2xl font-extrabold tracking-tight text-foreground sm:text-3xl">
                {{ getLocalizedText(product.title) }}
              </h1>
              <ProductReviews :product-id="product.id" :title="getLocalizedText(product.title)" />
              <p v-if="detailHighlights.summary" class="mt-2 text-sm leading-relaxed text-muted-foreground">
                {{ detailHighlights.summary }}
              </p>
              <ul v-if="detailHighlights.features.length" class="mt-3 grid grid-cols-1 gap-1.5 sm:grid-cols-2">
                <li
                  v-for="(feature, idx) in detailHighlights.features"
                  :key="`${idx}-${feature}`"
                  class="flex items-start gap-2 text-xs text-foreground/90"
                >
                  <Check class="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
                  <span class="leading-snug">{{ feature }}</span>
                </li>
              </ul>
            </div>

            <!-- Accent Price -->
            <div class="flex flex-wrap items-baseline gap-2.5 rounded-2xl border border-border bg-secondary/40 px-4 py-3.5">
              <span class="font-mono text-3xl font-extrabold text-primary">
                {{ formatPrice(resolvedPrice.final, siteCurrency) }}
              </span>
              <span v-if="resolvedPrice.original" class="font-mono text-sm text-muted-foreground line-through">
                {{ formatPrice(resolvedPrice.original, siteCurrency) }}
              </span>
              <Badge v-if="resolvedPrice.label" variant="info" size="xs">{{ resolvedPrice.label }}</Badge>
            </div>

            <!-- Contextual Video Tutorial Callout Banner -->
            <RouterLink
              v-if="matchedTutorial"
              :to="`/tutorials/${matchedTutorial.tutorial_slug}`"
              class="flex items-center justify-between gap-3 rounded-xl border border-primary/25 bg-primary/8 px-4 py-3 text-xs transition-colors hover:border-primary/50"
            >
              <div class="flex items-center gap-2.5 min-w-0">
                <PlayCircle class="h-5 w-5 shrink-0 text-primary" />
                <div class="min-w-0">
                  <div class="font-bold text-foreground truncate">{{ matchedTutorialTitle }}</div>
                  <div v-if="matchedTutorial.duration" class="text-[11px] text-muted-foreground">
                    {{ matchedTutorial.duration }}
                  </div>
                </div>
              </div>
              <span class="shrink-0 font-semibold text-primary">{{ t('aurora.detail.tutorialView') }} →</span>
            </RouterLink>

            <!-- Direct / Hosted Recharge Grouped SKU Picker -->
            <HostedRechargeSkuPicker
              v-if="isHostedRecharge || isDirect"
              :plans="directSkuSpecs"
              :active-plan="activeSkuSpec"
              :regions="hostedRegionOptions"
              :channels="hostedChannelOptions"
              @select-plan="selectSkuSpec"
              @select-sku="selectedSkuId = $event"
            />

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
                  <span class="mt-1 font-mono text-xs font-bold text-primary">{{ formatPrice(sku.price_amount, siteCurrency) }}</span>
                  <span class="mt-0.5 text-[10px] text-muted-foreground">{{ skuStockText(sku) }}</span>
                </button>
              </div>
            </div>

            <!-- Quantity Stepper (non-direct products) -->
            <div v-if="!isDirect && !isHostedRecharge" class="flex items-center justify-between gap-4 rounded-xl border border-border bg-secondary/30 px-4 py-2.5">
              <span class="text-xs font-semibold text-foreground">{{ t('productDetail.quantity') }}</span>
              <div class="flex items-center gap-2">
                <button
                  type="button"
                  class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-card text-sm font-bold hover:border-primary/40"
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
                  class="h-8 w-14 rounded-lg border border-border bg-card text-center font-mono text-sm font-semibold text-foreground outline-none"
                  @input="handleQuantityInput"
                />
                <button
                  type="button"
                  class="grid h-8 w-8 place-items-center rounded-lg border border-border bg-card text-sm font-bold hover:border-primary/40"
                  :disabled="quantityEffectiveLimit !== null && quantity >= quantityEffectiveLimit"
                  @click="quantity = quantityEffectiveLimit !== null ? Math.min(quantityEffectiveLimit, quantity + 1) : quantity + 1"
                >
                  +
                </button>
              </div>
            </div>

            <GroupOfferHint v-if="canPurchase && quantity === 1" :product-id="product.id" :sku-id="selectedSkuId" />
            <Alert v-if="purchaseWarning" variant="destructive">
              <AlertDescription>{{ purchaseWarning }}</AlertDescription>
            </Alert>

            <!-- Primary Actions -->
            <div class="flex flex-wrap items-center gap-3 pt-1">
              <button
                v-if="requiresLogin"
                type="button"
                class="au-btn-gradient inline-flex h-11 flex-1 items-center justify-center rounded-full px-6 text-sm font-bold"
                @click="goLogin"
              >
                {{ t('productDetail.loginToBuy') }}
              </button>
              <template v-else>
                <button
                  type="button"
                  :disabled="!canPurchase"
                  class="au-btn-gradient inline-flex h-11 flex-1 items-center justify-center rounded-full px-6 text-sm font-bold disabled:opacity-45"
                  @click="buyNow"
                >
                  {{ canPurchase ? t('productDetail.buyNow') : (cannotPurchaseReason || t('products.stockStatus.outOfStock')) }}
                </button>
                <button
                  type="button"
                  :disabled="!canPurchase"
                  class="inline-flex h-11 items-center justify-center rounded-full border border-border bg-card px-5 text-sm font-semibold text-foreground transition-colors hover:border-primary/40 hover:text-primary disabled:opacity-45"
                  @click="addToCart"
                >
                  {{ t('productDetail.addToCart') }}
                </button>
              </template>
            </div>

            <!-- Instant Delivery Reassurance Banner -->
            <div class="flex items-start gap-2 rounded-xl border border-emerald-500/25 bg-emerald-500/10 px-3.5 py-2.5 text-xs text-emerald-800 dark:text-emerald-300">
              <ShieldCheck class="mt-0.5 h-4 w-4 shrink-0" />
              <span>{{ t('aurora.detail.instantGuarantee') }}</span>
            </div>
          </div>
        </div>

        <!-- Detailed Rich Content -->
        <section v-if="sanitizedContent" class="au-card p-6 sm:p-8">
          <h2 class="mb-4 border-b border-border pb-3 text-base font-bold text-foreground">{{ t('productDetail.details') }}</h2>
          <div class="prose prose-sm max-w-none dark:prose-invert" v-html="sanitizedContent" />
        </section>

        <div>
          <RouterLink
            :to="backToListTo"
            class="inline-flex items-center gap-1.5 text-xs font-semibold text-muted-foreground hover:text-primary"
          >
            <ArrowLeft class="h-3.5 w-3.5" />
            <span>{{ t('aurora.detail.backToList') }}</span>
          </RouterLink>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import GroupOfferHint from '@/components/groupBuy/GroupOfferHint.vue'
import ProductReviews from '@/components/review/ProductReviews.vue'
import { computed, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Check, PlayCircle, ShieldCheck } from 'lucide-vue-next'
import DOMPurify from 'dompurify'
import { useAppStore } from '../../stores/app'
import { useProductDetail } from '../../composables/useProductDetail'
import { resolveDetailPrice } from '../../utils/detailPrice'
import BreadcrumbNav from '../../components/BreadcrumbNav.vue'
import EmptyState from '../../components/EmptyState.vue'
import HostedRechargeSkuPicker from '../../components/HostedRechargeSkuPicker.vue'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { readAuroraConfig, resolveAuroraLocalized } from './utils/auroraConfig'
import { parseProductHighlights } from './utils/productHighlights'

const { t } = useI18n()
const route = useRoute()
const appStore = useAppStore()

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
  getPurchaseTypeLabel, getFulfillmentTypeLabel, getStockStatusLabel,
  hasPromotionPrice, getPromotionPriceAmount, getPromotionSaveAmount,
  hasSkuPromotionPrice, getSkuPromotionSaveAmount, normalizeSkuId,
  loading, product, isDirect, isHostedRecharge, currentImage, selectedSkuId, quantity, purchaseWarning,
  activeSkus, directSkuSpecs, activeSkuSpec, selectSkuSpec, selectedSku, hostedRegionOptions, hostedChannelOptions,
  selectedSkuMemberPrice, hasMemberPrice,
  hasSelectedSkuWholesalePrice, selectedSkuWholesaleFinalIsMember, selectedSkuWholesaleFinalPrice,
  selectedSkuPromotionPrice, selectedSkuPromotionFinalIsMember, selectedSkuPromotionFinalPrice,
  isSkuPurchasable, skuDisplayText, skuStockText,
  quantityEffectiveLimit, quantityEffectiveMin, handleQuantityInput,
  requiresLogin, canPurchase, cannotPurchaseReason,
  categoryName, images, backToListTo,
  addToCart, buyNow, goLogin,
} = useProductDetail({ onLoaded: applyQuerySkuSelection })

watch(() => route.query.sku, applyQuerySkuSelection)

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

const matchedTutorial = computed(() => {
  const links = readAuroraConfig(appStore.config).product_tutorial_links
  if (!Array.isArray(links) || !product.value) return null
  const prodSlug = String(product.value.slug || '').toLowerCase()
  const catSlug = String(product.value.category?.slug || '').toLowerCase()
  return links.find((item) => {
    if (!item?.tutorial_slug) return false
    if (item.product_slug && item.product_slug.toLowerCase() === prodSlug) return true
    if (item.category_slug && item.category_slug.toLowerCase() === catSlug) return true
    return false
  }) || null
})

const matchedTutorialTitle = computed(() =>
  resolveAuroraLocalized(matchedTutorial.value?.banner_title, appStore.locale, t('aurora.detail.tutorialCta')),
)

const detailHighlights = computed(() =>
  parseProductHighlights(getLocalizedText(product.value?.description), 8),
)

const sanitizedContent = computed(() => {
  const raw = getLocalizedText(product.value?.content)
  return raw ? DOMPurify.sanitize(raw) : ''
})
</script>
