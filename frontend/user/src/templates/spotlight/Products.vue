<template>
  <div class="pb-16 pt-6 lg:pt-8">
    <div class="sp-container space-y-7">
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

      <!-- Category Capsule Filter Rail -->
      <div v-if="categories.length > 0" class="overflow-x-auto pb-1 sp-scrollbar-hide">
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
            v-for="cat in categories"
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
        <div v-for="n in 6" :key="n" class="sp-card h-[320px] animate-pulse" />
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

      <!-- Minimalist Product Gallery Grid -->
      <div v-else class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <article
          v-for="(item, idx) in filteredProducts"
          :key="item.id"
          class="sp-card group flex flex-col overflow-hidden p-5 transition-transform duration-200 hover:-translate-y-0.5"
        >
          <!-- Visual Stage Preview (Image or Miniature Virtual Pass Card) -->
          <RouterLink
            :to="`/products/${item.slug}`"
            class="relative mb-4 flex aspect-[16/10] w-full items-center justify-center overflow-hidden rounded-[18px] bg-secondary/55 p-4"
          >
            <img
              v-if="productImage(item)"
              v-adaptive-icon
              :src="productImage(item)"
              :alt="getLocalizedText(item.title)"
              loading="lazy"
              class="max-h-full max-w-full rounded-[12px] object-contain transition-transform duration-300 group-hover:scale-[1.03]"
            />
            <div
              v-else
              class="flex h-full w-full flex-col justify-between rounded-[14px] p-4 shadow-sm transition-transform duration-300 group-hover:scale-[1.02]"
              :style="{
                background: productAccent(item, idx).cardGradient,
                color: productAccent(item, idx).cardInk,
              }"
            >
              <div class="flex items-center justify-between">
                <span
                  class="grid h-7 w-7 place-items-center rounded-[8px] text-[11px] font-bold"
                  :style="{ background: productAccent(item, idx).cardBadgeBg }"
                >
                  {{ buildSpotlightMonogram(getLocalizedText(item.title)) }}
                </span>
                <span
                  class="rounded-full px-2 py-0.5 text-[10px] font-medium"
                  :style="{ background: productAccent(item, idx).cardBadgeBg, color: productAccent(item, idx).cardMuted }"
                >
                  {{ getFulfillmentTypeLabel(item.fulfillment_type) }}
                </span>
              </div>
              <div class="line-clamp-1 text-base font-semibold tracking-[-0.02em]">
                {{ getLocalizedText(item.title) }}
              </div>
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

            <RouterLink :to="`/products/${item.slug}`" class="mt-2 block">
              <h2 class="line-clamp-1 text-[17px] font-semibold tracking-[-0.02em] text-foreground transition-opacity group-hover:opacity-80">
                {{ getLocalizedText(item.title) }}
              </h2>
            </RouterLink>

            <p v-if="productSubtitle(item)" class="mt-1 line-clamp-2 text-xs leading-relaxed text-muted-foreground">
              {{ productSubtitle(item) }}
            </p>
          </div>

          <!-- Footer Price & Action -->
          <div class="mt-5 flex items-center justify-between gap-3 border-t border-border/80 pt-4">
            <div class="font-mono tabular-nums">
              <span class="text-lg font-semibold tracking-[-0.02em] text-foreground">
                {{ formatPrice(startingPrice(item), siteCurrency) }}
              </span>
              <span v-if="hasMultipleSkus(item)" class="ml-1 font-sans text-[11px] text-muted-foreground">
                {{ t('spotlight.products.startingFrom') }}
              </span>
            </div>

            <button
              type="button"
              class="sp-btn-primary inline-flex h-9 items-center gap-1 px-4 text-xs font-semibold"
              @click="handleSelectProduct(item)"
            >
              <span>{{ t('spotlight.products.selectButton') }}</span>
              <ArrowRight class="h-3.5 w-3.5" />
            </button>
          </div>
        </article>
      </div>
    </div>

    <ProductQuickBuy
      v-if="quickBuyProduct"
      :product="quickBuyProduct"
      :visible="quickBuyOpen"
      @update:visible="quickBuyOpen = $event"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, PackageOpen, Search, X } from 'lucide-vue-next'
import { categoryAPI, productAPI } from '../../api'
import { useLocalized, useProductLabels } from '../../composables/useProduct'
import { isSingleItemDirectType } from '../../utils/directPurchase'
import { getFirstImageUrl } from '../../utils/image'
import ProductQuickBuy from '../../components/ProductQuickBuy.vue'
import {
  buildSpotlightMonogram,
  extractSpotlightSubtitle,
  resolveSpotlightProductAccent,
} from './utils/spotlightShowcase'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()
const { getFulfillmentTypeLabel } = useProductLabels()

const loading = ref(true)
const allProducts = ref<any[]>([])
const categories = ref<any[]>([])
const keyword = ref(String(route.query.search || '').trim())
const quickBuyProduct = ref<any>(null)
const quickBuyOpen = ref(false)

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
    query: q ? { search: q } : {},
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

const productImage = (item: any) => getFirstImageUrl(item?.images)
const productSubtitle = (item: any) => extractSpotlightSubtitle(getLocalizedText(item?.description), 76)
const productAccent = (item: any, idx: number) => resolveSpotlightProductAccent(item?.id ?? item?.slug, idx)

const activeSkusOf = (item: any) => {
  const rows = Array.isArray(item?.skus) ? item.skus : []
  return rows.filter((sku: any) => Boolean(sku?.is_active))
}

const hasMultipleSkus = (item: any) => activeSkusOf(item).length > 1

const startingPrice = (item: any) => {
  const skus = activeSkusOf(item)
  if (skus.length > 0) {
    const prices = skus
      .map((sku: any) => Number(sku?.price_amount))
      .filter((n: number) => Number.isFinite(n) && n >= 0)
    if (prices.length > 0) return Math.min(...prices)
  }
  return item?.price_amount ?? 0
}

const handleSelectProduct = (item: any) => {
  if (!item) return
  if (isSingleItemDirectType(item.fulfillment_type) || item.is_sold_out || item.stock_status === 'out_of_stock') {
    void router.push(`/products/${item.slug}`)
    return
  }
  quickBuyProduct.value = item
  quickBuyOpen.value = true
}

onMounted(async () => {
  loading.value = true
  try {
    const [prodRes, catRes] = await Promise.allSettled([
      productAPI.list({ page: 1, page_size: 100 }),
      categoryAPI.list(),
    ])
    if (prodRes.status === 'fulfilled') {
      const data = prodRes.value.data?.data
      allProducts.value = Array.isArray(data) ? data : (Array.isArray(data?.items) ? data.items : [])
    }
    if (catRes.status === 'fulfilled') {
      const data = catRes.value.data?.data
      categories.value = Array.isArray(data) ? data : []
    }
  } finally {
    loading.value = false
  }
})
</script>
