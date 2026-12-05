<template>
  <article class="au-pcard flex h-full flex-col overflow-hidden">
    <!-- Top Visual Stage -->
    <RouterLink
      :to="`/products/${product.slug}`"
      class="relative flex h-36 items-center justify-center overflow-hidden bg-secondary/55 p-4 transition-colors hover:bg-secondary/80"
    >
      <img
        v-if="productImage"
        :src="productImage"
        :alt="title"
        class="h-24 w-24 rounded-2xl border border-border/60 bg-card object-cover shadow-sm transition-transform duration-200 hover:scale-105"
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
        :to="`/products/${product.slug}`"
        class="mt-2 line-clamp-2 text-sm font-bold leading-snug text-foreground hover:text-primary transition-colors"
      >
        {{ title }}
      </RouterLink>

      <!-- Inline Multi-SKU Price Preview Box -->
      <div v-if="skuPreview.isMultiSku" class="mt-2.5 space-y-1 rounded-xl border border-border/80 bg-secondary/40 p-2">
        <button
          v-for="item in skuPreview.items"
          :key="item.skuId"
          type="button"
          class="flex w-full items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-[11px] transition-colors hover:bg-card hover:text-primary"
          :class="item.available ? 'text-foreground' : 'text-muted-foreground/60 line-through'"
          @click="emit('buy', { product, skuId: item.skuId })"
        >
          <span class="truncate font-medium">{{ item.label }}</span>
          <span class="shrink-0 font-mono font-bold text-primary">{{ formatPrice(item.price, siteCurrency) }}</span>
        </button>
        <RouterLink
          v-if="skuPreview.remaining > 0"
          :to="`/products/${product.slug}`"
          class="block px-2 pt-0.5 text-center text-[10px] font-semibold text-muted-foreground hover:text-primary"
        >
          {{ t('aurora.featured.moreSpecs', { count: skuPreview.remaining }) }}
        </RouterLink>
      </div>

      <!-- Single-SKU Feature Bullets -->
      <div v-else class="mt-2.5 space-y-1 text-[11px] text-muted-foreground">
        <div class="flex items-center gap-1.5">
          <Check class="h-3 w-3 shrink-0 text-emerald-600 dark:text-emerald-400" />
          <span class="truncate">{{ shortDescription || t('aurora.featured.featureInstant') }}</span>
        </div>
        <div class="flex items-center gap-1.5">
          <Check class="h-3 w-3 shrink-0 text-emerald-600 dark:text-emerald-400" />
          <span class="truncate">{{ t('aurora.featured.featureWarranty') }}</span>
        </div>
      </div>

      <!-- Delivery & Stock Strip -->
      <div class="mt-auto pt-3 flex items-center gap-1.5 text-[11px] text-emerald-700 dark:text-emerald-400">
        <Zap class="h-3 w-3 shrink-0" />
        <span class="truncate font-medium">{{ deliveryLabel }} · {{ stockLabel }}</span>
      </div>

      <!-- Footer: Starting Price + Buy Button -->
      <div class="mt-2.5 flex items-center justify-between gap-2 border-t border-border pt-2.5">
        <div class="min-w-0">
          <div v-if="startingPrice !== null" class="truncate font-mono text-base font-extrabold text-foreground">
            {{ skuPreview.isMultiSku ? t('aurora.featured.fromPrice', { price: formatPrice(startingPrice, siteCurrency) }) : formatPrice(startingPrice, siteCurrency) }}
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
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, ShoppingCart, Zap } from 'lucide-vue-next'
import { useAppStore } from '../../../stores/app'
import { useLocalized, useProductLabels } from '../../../composables/useProduct'
import { getFirstImageUrl, getImageUrl } from '../../../utils/image'
import { isSingleItemDirectType } from '../../../utils/directPurchase'
import { getInlineSkuPreviews, getProductStartingPrice } from '../utils/pricingMatrix'

const props = defineProps<{
  product: any
}>()

const emit = defineEmits<{
  (e: 'buy', payload: { product: any; skuId?: number }): void
}>()

const { t } = useI18n()
const appStore = useAppStore()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
const { getStockStatusLabel, isSoldOut } = useProductLabels()

const title = computed(() => getLocalizedText(props.product?.title))
const shortDescription = computed(() => getLocalizedText(props.product?.description))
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

const skuPreview = computed(() =>
  getInlineSkuPreviews(props.product, appStore.locale, t('productDetail.skuFallback'), 4),
)

const startingPrice = computed(() => getProductStartingPrice(props.product))

const deliveryLabel = computed(() => {
  const type = String(props.product?.fulfillment_type || '')
  if (isSingleItemDirectType(type)) return t('aurora.featured.directDelivery')
  if (type === 'auto') return t('aurora.featured.autoDelivery')
  return t('aurora.featured.manualDelivery')
})
</script>
