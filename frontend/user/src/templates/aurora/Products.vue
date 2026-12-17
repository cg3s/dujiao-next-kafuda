<template>
  <div class="pb-12">
    <!-- Page Hero with Inline Search -->
    <section class="au-page-hero">
      <div class="au-grid-bg" aria-hidden="true" />
      <div class="au-container relative py-8 lg:py-10">
        <div class="flex flex-col gap-5 lg:flex-row lg:items-end lg:justify-between">
          <div class="space-y-1.5">
            <h1 class="text-2xl font-extrabold tracking-tight text-foreground sm:text-3xl">
              {{ activeCategoryName || t('aurora.products.title') }}
            </h1>
            <p class="max-w-2xl text-sm text-muted-foreground">{{ t('aurora.products.subtitle') }}</p>
          </div>

          <form
            class="flex w-full items-center gap-2 rounded-2xl border border-border bg-card p-1.5 shadow-[var(--au-shadow-card)] lg:max-w-md"
            @submit.prevent="applySearch"
          >
            <Search class="ml-2.5 h-4 w-4 shrink-0 text-muted-foreground" />
            <input
              v-model="keyword"
              type="search"
              :placeholder="t('aurora.hero.searchPlaceholder')"
              class="h-9 flex-1 bg-transparent text-sm text-foreground outline-none placeholder:text-muted-foreground"
            />
            <button
              type="submit"
              class="au-btn-gradient inline-flex h-9 shrink-0 items-center rounded-xl px-4 text-xs font-semibold"
            >
              {{ t('aurora.hero.searchButton') }}
            </button>
          </form>
        </div>

        <!-- Category Pills with Item Counts -->
        <div class="mt-5 flex flex-wrap items-center gap-2">
          <RouterLink
            to="/products"
            class="inline-flex items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-semibold transition-all"
            :class="!activeCategorySlug
              ? 'au-btn-gradient shadow-xs'
              : 'border border-border bg-card text-muted-foreground hover:border-primary/40 hover:text-foreground'"
          >
            <span>{{ t('aurora.products.allCategories') }}</span>
            <span
              class="rounded-full px-1.5 py-0.5 text-[10px]"
              :class="!activeCategorySlug ? 'bg-white/20 text-white' : 'bg-secondary text-muted-foreground'"
            >
              {{ allProducts.length }}
            </span>
          </RouterLink>

          <RouterLink
            v-for="cat in categories"
            :key="cat.id"
            :to="`/categories/${cat.slug}`"
            class="inline-flex items-center gap-1.5 rounded-full px-3.5 py-1.5 text-xs font-semibold transition-all"
            :class="activeCategorySlug === String(cat.slug || '').toLowerCase()
              ? 'au-btn-gradient shadow-xs'
              : 'border border-border bg-card text-muted-foreground hover:border-primary/40 hover:text-foreground'"
          >
            <span>{{ getLocalizedText(cat.name) }}</span>
            <span
              v-if="categoryCounts[cat.id]"
              class="rounded-full px-1.5 py-0.5 text-[10px]"
              :class="activeCategorySlug === String(cat.slug || '').toLowerCase() ? 'bg-white/20 text-white' : 'bg-secondary text-muted-foreground'"
            >
              {{ categoryCounts[cat.id] }}
            </span>
          </RouterLink>
        </div>
      </div>
    </section>

    <!-- 5-Column Product Grid -->
    <section class="au-container mt-8">
      <div v-if="loading" class="grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4 xl:grid-cols-5">
        <div v-for="n in 10" :key="n" class="au-card h-72 animate-pulse" />
      </div>

      <div v-else-if="filteredProducts.length === 0" class="au-card py-14 text-center space-y-3">
        <p class="text-sm text-muted-foreground">{{ t('aurora.products.empty') }}</p>
        <button
          type="button"
          class="inline-flex h-9 items-center rounded-full border border-border bg-card px-4 text-xs font-semibold text-foreground hover:border-primary/40 hover:text-primary"
          @click="resetFilters"
        >
          {{ t('aurora.products.resetFilter') }}
        </button>
      </div>

      <div v-else class="grid" :class="productsGridClass">
        <AuroraProductCard
          v-for="product in filteredProducts"
          :key="product.id"
          :product="product"
          @buy="handleBuyProduct"
        />
      </div>
    </section>

    <ProductQuickBuy
      v-if="quickBuyProduct"
      :product="quickBuyProduct"
      :initial-sku-id="quickBuySkuId"
      :visible="quickBuyOpen"
      @update:visible="quickBuyOpen = $event"
    />
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Search } from 'lucide-vue-next'
import { categoryAPI, productAPI } from '../../api'
import { useLocalized, useProductEntries } from '../../composables/useProduct'
import { isSingleItemDirectType } from '../../utils/directPurchase'
import { getProductRoutePath } from '../../utils/productRoute'
import ProductQuickBuy from '../../components/ProductQuickBuy.vue'
import AuroraProductCard from './components/AuroraProductCard.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { getLocalizedText } = useLocalized()

const loading = ref(true)
const rawProducts = ref<any[]>([])
const allProducts = useProductEntries(rawProducts)
const categories = ref<any[]>([])
const keyword = ref(String(route.query.search || '').trim())

const quickBuyProduct = ref<any>(null)
const quickBuySkuId = ref(0)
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

const productsGridClass = computed(() => {
  const count = filteredProducts.value.length
  if (count <= 3) return 'grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3'
  if (count === 4) return 'grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4'
  return 'grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4 xl:grid-cols-5'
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

const resetFilters = () => {
  keyword.value = ''
  void router.push('/products')
}

const handleBuyProduct = ({ product, skuId }: { product: any; skuId?: number }) => {
  if (!product) return
  const directRoute = getProductRoutePath(product)
  if (directRoute) {
    void router.push(directRoute)
    return
  }
  if (isSingleItemDirectType(product.fulfillment_type)) {
    void router.push(skuId ? { path: `/products/${product.slug}`, query: { sku: String(skuId) } } : { path: `/products/${product.slug}` })
    return
  }
  quickBuyProduct.value = product
  quickBuySkuId.value = Number(skuId || 0)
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
      rawProducts.value = Array.isArray(data) ? data : (Array.isArray(data?.items) ? data.items : [])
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
