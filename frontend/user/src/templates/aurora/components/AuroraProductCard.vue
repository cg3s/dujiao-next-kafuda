<template>
  <article class="au-pcard flex h-full flex-col overflow-hidden">
    <!-- Top Visual Stage -->
    <RouterLink
      :to="productTarget"
      class="relative flex h-36 items-center justify-center overflow-hidden bg-secondary/55 p-4 transition-colors hover:bg-secondary/80"
    >
      <img
        v-if="productImage"
        v-adaptive-icon
        :src="productImage"
        :alt="title"
        class="h-24 w-24 rounded-2xl border border-border/60 bg-card object-contain p-2 shadow-sm transition-transform duration-200 hover:scale-105"
        loading="lazy"
      />
      <div
        v-else
        class="grid h-20 w-20 place-items-center rounded-2xl bg-primary/10 text-xl font-extrabold text-primary"
      >
        {{ title.slice(0, 1).toUpperCase() }}
      </div>

      <span
        v-if="soldOut"
        class="absolute right-2.5 top-2.5 rounded-full bg-rose-500/90 px-2 py-0.5 text-[10px] font-bold text-white"
      >
        {{ t('products.stockStatus.outOfStock') }}
      </span>
    </RouterLink>

    <!-- Content -->
    <div class="flex flex-1 flex-col p-3.5">
      <!-- Category & Keyword Tags -->
      <div class="flex flex-wrap items-center gap-1">
        <span
          v-if="categoryName"
          class="rounded-md bg-primary/10 px-1.5 py-0.5 text-[10px] font-semibold text-primary"
        >
          {{ categoryName }}
        </span>
        <span
          v-for="tag in displayTags"
          :key="tag"
          class="rounded-md bg-secondary px-1.5 py-0.5 text-[10px] font-medium text-muted-foreground"
        >
          {{ tag }}
        </span>
      </div>

      <!-- Title -->
      <RouterLink
        :to="productTarget"
        class="mt-2 line-clamp-2 text-[15px] font-bold leading-snug text-foreground hover:text-primary transition-colors"
      >
        {{ title }}
      </RouterLink>

      <!-- Lead Summary -->
      <p
        v-if="highlights.summary"
        class="mt-2 line-clamp-2 text-xs leading-relaxed text-muted-foreground"
      >
        {{ highlights.summary }}
      </p>

      <!-- Feature Highlights List -->
      <ul class="mt-3 space-y-1.5 rounded-xl border border-border/75 bg-secondary/35 p-3 text-xs">
        <li
          v-for="(feature, idx) in displayFeatures"
          :key="`${idx}-${feature}`"
          class="flex items-start gap-2 text-foreground/90"
        >
          <Check class="mt-0.5 h-3.5 w-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
          <span class="leading-snug">{{ feature }}</span>
        </li>
      </ul>

      <!-- Delivery & Stock Strip -->
      <div class="mt-auto pt-3 flex items-center gap-1.5 text-[11px] text-emerald-700 dark:text-emerald-400">
        <Zap class="h-3 w-3 shrink-0" />
        <span class="truncate font-medium">{{ deliveryLabel }} · {{ stockLabel }}</span>
      </div>

      <!-- Footer: Starting Price + Buy Button -->
      <div class="mt-2.5 flex items-center justify-between gap-2 border-t border-border pt-2.5">
        <div class="min-w-0">
          <div v-if="startingPrice !== null" class="truncate font-mono text-base font-extrabold text-foreground">
            {{ hasMultipleSkus || smsPrice ? t('aurora.featured.fromPrice', { price: displayPrice }) : displayPrice }}
          </div>
          <div v-else class="text-xs font-medium text-muted-foreground">—</div>
        </div>
        <button
          type="button"
          :disabled="soldOut"
          class="au-btn-gradient au-btn-invert inline-flex h-8 shrink-0 items-center gap-1 rounded-full px-3 text-xs font-semibold disabled:opacity-45"
          @click="emit('buy', { product })"
        >
          <ShoppingCart class="h-3.5 w-3.5" />
          <span>{{ t('aurora.featured.buy') }}</span>
        </button>
      </div>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Check, ShoppingCart, Zap } from 'lucide-vue-next'
import { useAppStore } from '../../../stores/app'
import { useLocalized, useProductLabels } from '../../../composables/useProduct'
import { getFirstImageUrl, getImageUrl } from '../../../utils/image'
import { isSingleItemDirectType } from '../../../utils/directPurchase'
import { getProductRoutePath, isProductSmsRoute } from '../../../utils/productRoute'
import { smsVerifyAPI } from '../../../api'
import { smsCatalogCache } from '../../../utils/smsCatalogCache'
import { buildSpotlightProductRoute } from '../../spotlight/utils/spotlightShowcase'
import { useSpotlightOffers } from '../../spotlight/utils/useSpotlightOffers'
import { getInlineSkuPreviews, getProductStartingPrice } from '../utils/pricingMatrix'
import { parseProductHighlights } from '../utils/productHighlights'

const props = defineProps<{
  product: any
}>()

const emit = defineEmits<{
  (e: 'buy', payload: { product: any; skuId?: number }): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
const { getStockStatusLabel, isSoldOut, getCardExclusivePrice } = useProductLabels()
const route = useRoute()

const title = computed(() => getLocalizedText(props.product?.title))
const productTarget = computed(() => getProductRoutePath(props.product) || buildSpotlightProductRoute(props.product.slug, route.query))
const highlights = computed(() => parseProductHighlights(getLocalizedText(props.product?.description), 6))
const displayFeatures = computed(() => {
  if (highlights.value.features.length > 0) {
    return highlights.value.features
  }
  return [t('aurora.featured.featureInstant'), t('aurora.featured.featureWarranty')]
})
const categoryName = computed(() => getLocalizedText(props.product?.category?.name))
const soldOut = computed(() => isSoldOut(props.product))
const stockLabel = computed(() => getStockStatusLabel(props.product))

const productImage = computed(() => {
  const url = getFirstImageUrl(props.product?.images)
  if (url) return url
  if (props.product?.category?.icon) return getImageUrl(props.product.category.icon)
  return ''
})

const displayTags = computed(() => {
  const raw = Array.isArray(props.product?.tags) ? props.product.tags : []
  return raw.map((item: unknown) => String(item || '').trim()).filter(Boolean).slice(0, 2)
})

const hasMultipleSkus = computed(() =>
  getInlineSkuPreviews(props.product, appStore.locale, t('productDetail.skuFallback'), 2).isMultiSku,
)

const smsPrice = ref<{ amount: number; currency: string }>()
watch(() => appStore.config?.sms_verify_enabled && isProductSmsRoute(props.product, appStore.smsVerifyPath), async (enabled, _, onCleanup) => {
  smsPrice.value = undefined
  if (!enabled) return
  let active = true
  onCleanup(() => { active = false })
  const result = await smsCatalogCache.fetchServices(async () => {
    const { data } = await smsVerifyAPI.listServices()
    return data.data
  }).catch(() => null)
  if (!active || !result || !Array.isArray(result.items)) return
  const amounts = result.items.map(item => Number(item.min_price)).filter(n => Number.isFinite(n) && n > 0)
  if (amounts.length) smsPrice.value = { amount: Math.min(...amounts), currency: result.currency || siteCurrency.value }
}, { immediate: true })

const offers = useSpotlightOffers(() => [props.product])
const startingPrice = computed(() => {
  if (smsPrice.value) return smsPrice.value.amount
  if (props.product.promotion_rules?.length && !offers.value.length) return getProductStartingPrice(props.product)
  const exclusive = getCardExclusivePrice(props.product)
  const promotion = Number(props.product.promotion_price_amount)
  const base = getProductStartingPrice(props.product)
  const price = Math.min(base ?? Infinity, promotion > 0 ? promotion : Infinity, exclusive ? Number(exclusive) : Infinity)
  return Number.isFinite(price) && (price > 0 || !getProductRoutePath(props.product)) ? price : null
})
const displayPrice = computed(() => formatPrice(startingPrice.value, smsPrice.value?.currency || siteCurrency.value))

const deliveryLabel = computed(() => {
  const type = String(props.product?.fulfillment_type || '')
  if (isSingleItemDirectType(type)) return t('aurora.featured.directDelivery')
  if (type === 'auto') return t('aurora.featured.autoDelivery')
  return t('aurora.featured.manualDelivery')
})
</script>
