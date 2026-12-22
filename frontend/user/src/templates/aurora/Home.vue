<template>
  <div class="pb-10">
    <!-- Split 2-Column Hero -->
    <section class="au-page-hero">
      <div class="au-grid-bg" aria-hidden="true" />
      <div class="au-container relative py-10 lg:py-14">
        <div class="grid grid-cols-1 items-start gap-8 lg:grid-cols-12">
          <!-- Left Column: Brand Value Prop + Search + Hot Pills + Trust Badges -->
          <div class="lg:col-span-5 space-y-5">
            <div class="inline-flex items-center gap-2 rounded-full border border-primary/25 bg-primary/10 px-3 py-1 text-xs font-semibold text-primary">
              <span class="h-1.5 w-1.5 rounded-full bg-primary" />
              <span>{{ heroBadge }}</span>
            </div>

            <h1 class="text-3xl font-extrabold tracking-tight text-foreground sm:text-4xl lg:text-[42px] lg:leading-[1.14]">
              <template v-if="heroHighlight && heroTitle.includes(heroHighlight)">
                <span>{{ heroTitleParts.before }}</span>
                <span class="bg-gradient-to-r from-indigo-600 to-violet-600 bg-clip-text text-transparent dark:from-indigo-400 dark:to-violet-300">
                  {{ heroHighlight }}
                </span>
                <span>{{ heroTitleParts.after }}</span>
              </template>
              <template v-else>
                {{ heroTitle }}
              </template>
            </h1>

            <p class="max-w-lg text-sm leading-relaxed text-muted-foreground sm:text-[15px]">
              {{ heroSubtitle }}
            </p>

            <!-- Search Bar -->
            <form class="flex items-center gap-2 rounded-2xl border border-border bg-card p-1.5 shadow-[var(--au-shadow-card)] focus-within:border-primary/50" @submit.prevent="submitSearch">
              <Search class="ml-2.5 h-4 w-4 shrink-0 text-muted-foreground" />
              <input
                v-model="searchQuery"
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

            <!-- Hot Category Pills -->
            <div v-if="hotCategories.length" class="flex flex-wrap items-center gap-1.5 text-xs">
              <span class="text-muted-foreground">{{ t('aurora.hero.hotLabel') }}</span>
              <RouterLink
                v-for="cat in hotCategories"
                :key="cat.id"
                :to="`/categories/${cat.slug}`"
                class="rounded-full border border-border bg-card px-2.5 py-1 font-medium text-foreground transition-colors hover:border-primary/40 hover:text-primary"
              >
                {{ getLocalizedText(cat.name) }}
              </RouterLink>
            </div>

            <!-- 4 Trust Badges -->
            <div class="grid grid-cols-2 gap-2 pt-1 sm:grid-cols-4 lg:grid-cols-2 xl:grid-cols-4">
              <div
                v-for="(badge, idx) in trustBadges"
                :key="idx"
                class="flex items-center gap-1.5 rounded-xl border border-border/80 bg-card/85 px-2.5 py-2 text-xs font-medium text-foreground"
              >
                <ShieldCheck class="h-3.5 w-3.5 shrink-0 text-emerald-600 dark:text-emerald-400" />
                <span class="truncate">{{ badge }}</span>
              </div>
            </div>

            <!-- Inline Invoice & Purchase Notes Strip -->
            <div class="flex flex-wrap items-center gap-3 pt-1 text-xs">
              <RouterLink
                v-if="invoiceEnabled"
                to="/invoice"
                class="inline-flex items-center gap-1.5 rounded-full border border-primary/25 bg-primary/8 px-3 py-1.5 font-medium text-foreground hover:border-primary/50"
              >
                <FileText class="h-3.5 w-3.5 text-primary" />
                <span>{{ t('aurora.hero.invoiceBanner', { rate: invoiceFeeRate }) }}</span>
                <span class="font-semibold text-primary">{{ t('aurora.hero.learnMore') }} →</span>
              </RouterLink>
              <RouterLink
                :to="invoiceEnabled ? '/invoice#notes' : '/about'"
                class="font-semibold text-muted-foreground hover:text-primary"
              >
                {{ t('aurora.hero.purchaseNotes') }} →
              </RouterLink>
            </div>
          </div>

          <!-- Right Column: Multi-Region Pricing Matrix -->
          <div class="lg:col-span-7">
            <div v-if="loading" class="au-card h-80 animate-pulse bg-card/60" />
            <AuroraPricingMatrix
              v-else
              :title="matrixTitle"
              :footer-note="matrixFooterNote"
              :tabs="matrixTabs"
              :currency="siteCurrency"
              :format-price="formatPrice"
              @select-cell="handleSelectMatrixCell"
            />
          </div>
        </div>
      </div>
    </section>

    <HomeRebateBar v-if="rebateBar?.position === 'above'" :feed="rebateBar" class="au-container mt-6" />
    <!-- System Banner Top Slot (renders only when admin configures active home_hero banners) -->
    <StorefrontBanner position="home_hero" default-style="slim" class="au-container mt-6" />
    <HomeActivityCards v-if="route.name === 'home'" :rebate-feed="rebateBar?.position === 'activity' ? rebateBar : null" class="au-container mt-6" />
    <HomeRebateBar v-if="rebateBar?.position === 'middle'" :feed="rebateBar" class="au-container mt-6" />

    <!-- Business Overview Bento Row -->
    <AuroraBentoOverview
      :categories="bentoCategories"
      :spotlight="auroraCfg.bento_spotlight"
      :locale="appStore.locale"
      :currency="siteCurrency"
      :format-price="formatPrice"
    />

    <!-- Featured Products 5-Column Grid -->
    <section class="au-container au-reveal mt-12">
      <div class="mb-5 flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 class="text-xl font-extrabold tracking-tight text-foreground">{{ t('aurora.featured.title') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('aurora.featured.subtitle') }}</p>
        </div>
        <RouterLink to="/products" class="inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline">
          <span>{{ t('aurora.featured.viewAll') }}</span>
          <ArrowRight class="h-3.5 w-3.5" />
        </RouterLink>
      </div>

      <div v-if="loading" class="grid grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3">
        <div v-for="n in 3" :key="n" class="au-card h-80 animate-pulse" />
      </div>
      <div v-else class="grid" :class="featuredGridClass">
        <AuroraProductCard
          v-for="product in featuredProducts"
          :key="product.id"
          :product="product"
          @buy="handleBuyProduct"
        />
      </div>
    </section>

    <HomeRebateBar v-if="rebateBar?.position === 'below'" :feed="rebateBar" class="au-container mt-6" />

    <!-- Brand Soul & Interactive Live Direct Engine Showcase -->
    <AuroraSoulShowcase :invoice-enabled="invoiceEnabled" />

    <!-- Latest Updates / Notice Strip -->
    <section v-if="notices.length" class="au-container au-reveal mt-12">
      <div class="mb-5 flex flex-wrap items-end justify-between gap-2">
        <div>
          <h2 class="text-xl font-extrabold tracking-tight text-foreground">{{ t('aurora.updates.title') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('aurora.updates.subtitle') }}</p>
        </div>
        <RouterLink to="/notice" class="inline-flex items-center gap-1 text-xs font-semibold text-primary hover:underline">
          <span>{{ t('aurora.updates.viewAll') }}</span>
          <ArrowRight class="h-3.5 w-3.5" />
        </RouterLink>
      </div>

      <div class="grid grid-cols-1 gap-3.5 sm:grid-cols-2 lg:grid-cols-4">
        <RouterLink
          v-for="post in notices"
          :key="post.id"
          :to="`/blog/${post.slug}`"
          class="au-card au-card-hover flex flex-col justify-between p-4"
        >
          <div>
            <div class="flex items-center justify-between gap-2">
              <span class="rounded-full bg-amber-500/15 px-2 py-0.5 text-[10px] font-bold text-amber-700 dark:text-amber-300">
                {{ t('aurora.updates.noticeTag') }}
              </span>
              <span class="font-mono text-[11px] text-muted-foreground">{{ formatShortDate(post.created_at) }}</span>
            </div>
            <h3 class="mt-2.5 line-clamp-2 text-sm font-bold text-foreground">{{ getLocalizedText(post.title) }}</h3>
            <p v-if="getLocalizedText(post.summary)" class="mt-1.5 line-clamp-2 text-xs text-muted-foreground">
              {{ getLocalizedText(post.summary) }}
            </p>
          </div>
          <div class="mt-3 text-xs font-semibold text-primary">
            {{ t('aurora.updates.readMore') }} →
          </div>
        </RouterLink>
      </div>
    </section>

    <!-- System Banner Bottom Slot (renders only when admin configures active home_bottom banners) -->
    <StorefrontBanner position="home_bottom" default-style="slim" class="au-container mt-10" />

    <!-- Quick Buy Modal (ordinary products) -->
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
import { computed, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, FileText, Search, ShieldCheck } from 'lucide-vue-next'
import { categoryAPI, postAPI, productAPI } from '../../api'
import { useAppStore } from '../../stores/app'
import { useLocalized, useProductEntries } from '../../composables/useProduct'
import { isSingleItemDirectType } from '../../utils/directPurchase'
import { getProductRoutePath } from '../../utils/productRoute'
import ProductQuickBuy from '../../components/ProductQuickBuy.vue'
import StorefrontBanner from '../../components/StorefrontBanner.vue'
import HomeRebateBar from '../../components/HomeRebateBar.vue'
import HomeActivityCards from '@/components/HomeActivityCards.vue'
import { useRebateBar } from '../../composables/useRebateBar'
import AuroraPricingMatrix from './components/AuroraPricingMatrix.vue'
import AuroraBentoOverview from './components/AuroraBentoOverview.vue'
import AuroraProductCard from './components/AuroraProductCard.vue'
import AuroraSoulShowcase from './components/AuroraSoulShowcase.vue'
import { readAuroraConfig, resolveAuroraLocalized } from './utils/auroraConfig'
import { buildAuroraBentoCategories, buildAuroraPricingMatrixTabs, type AuroraMatrixCell } from './utils/pricingMatrix'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const rebateBar = useRebateBar()
const { getLocalizedText, siteCurrency, formatPrice } = useLocalized()

const loading = ref(true)
const rawProducts = ref<any[]>([])
const products = useProductEntries(rawProducts)
const categories = ref<any[]>([])
const notices = ref<any[]>([])
const searchQuery = ref('')

const quickBuyProduct = ref<any>(null)
const quickBuySkuId = ref<number>(0)
const quickBuyOpen = ref(false)

const auroraCfg = computed(() => readAuroraConfig(appStore.config))
const invoiceEnabled = computed(() => Boolean(appStore.config?.invoice_config?.enabled))
const invoiceFeeRate = computed(() => Number(appStore.config?.invoice_config?.surcharge_rate_percent ?? 10))

const heroBadge = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.hero?.badge, appStore.locale, appStore.config?.brand?.site_name || t('aurora.hero.defaultBadge')),
)
const heroTitle = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.hero?.title, appStore.locale, t('aurora.hero.defaultTitle')),
)
const heroHighlight = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.hero?.highlight, appStore.locale, ''),
)
const heroTitleParts = computed(() => {
  const title = heroTitle.value
  const hi = heroHighlight.value
  const idx = hi ? title.indexOf(hi) : -1
  if (idx < 0) return { before: title, after: '' }
  return { before: title.slice(0, idx), after: title.slice(idx + hi.length) }
})
const heroSubtitle = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.hero?.subtitle, appStore.locale, t('aurora.hero.defaultSubtitle')),
)

const trustBadges = computed(() => {
  const configured = auroraCfg.value.hero?.trust_badges
  if (Array.isArray(configured) && configured.length > 0) {
    const resolved = configured.map((b) => resolveAuroraLocalized(b.label, appStore.locale, '')).filter(Boolean)
    if (resolved.length > 0) return resolved.slice(0, 4)
  }
  return [
    t('aurora.hero.trustOfficial'),
    t('aurora.hero.trustBill'),
    t('aurora.hero.trustWarranty'),
    ...(invoiceEnabled.value ? [t('aurora.hero.trustInvoice')] : []),
  ]
})

const hotCategories = computed(() => {
  const slugs = auroraCfg.value.hero?.hot_category_slugs
  if (Array.isArray(slugs) && slugs.length > 0) {
    const map = new Map(categories.value.map((c) => [String(c.slug || '').toLowerCase(), c]))
    const picked = slugs.map((s) => map.get(String(s).toLowerCase())).filter(Boolean)
    if (picked.length > 0) return picked
  }
  return categories.value.slice(0, 4)
})

const matrixTitle = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.pricing_matrix?.title, appStore.locale, t('aurora.matrix.title')),
)
const matrixFooterNote = computed(() =>
  resolveAuroraLocalized(auroraCfg.value.pricing_matrix?.footer_note, appStore.locale, t('aurora.matrix.noExtraFeeHint')),
)

const matrixTabs = computed(() =>
  buildAuroraPricingMatrixTabs(
    products.value,
    categories.value,
    appStore.locale,
    auroraCfg.value.pricing_matrix?.tabs,
    t('aurora.matrix.allTab'),
  ),
)

const bentoCategories = computed(() => buildAuroraBentoCategories(products.value, categories.value, appStore.locale))
const featuredProducts = computed(() => products.value.slice(0, 10))
const featuredGridClass = computed(() => {
  const count = featuredProducts.value.length
  if (count <= 3) return 'grid-cols-1 gap-5 sm:grid-cols-2 lg:grid-cols-3'
  if (count === 4) return 'grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4'
  return 'grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4 xl:grid-cols-5'
})

const submitSearch = () => {
  const q = searchQuery.value.trim()
  void router.push(q ? { path: '/products', query: { search: q } } : { path: '/products' })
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

const handleSelectMatrixCell = (cell: AuroraMatrixCell) => {
  handleBuyProduct({ product: cell.product, skuId: cell.skuId })
}

const formatShortDate = (raw?: string) => {
  if (!raw) return ''
  const dt = new Date(raw)
  if (!Number.isFinite(dt.getTime())) return ''
  return dt.toISOString().slice(0, 10)
}

onMounted(async () => {
  loading.value = true
  try {
    const [prodRes, catRes, postRes] = await Promise.allSettled([
      productAPI.list({ page: 1, page_size: 40 }),
      categoryAPI.list(),
      postAPI.list({ type: 'notice', page: 1, page_size: 4 }),
    ])
    if (prodRes.status === 'fulfilled') {
      const data = prodRes.value.data?.data
      rawProducts.value = Array.isArray(data) ? data : (Array.isArray(data?.items) ? data.items : [])
    }
    if (catRes.status === 'fulfilled') {
      const data = catRes.value.data?.data
      categories.value = Array.isArray(data) ? data : []
    }
    if (postRes.status === 'fulfilled') {
      const data = postRes.value.data?.data
      notices.value = Array.isArray(data) ? data : (Array.isArray(data?.items) ? data.items : [])
    }
  } finally {
    loading.value = false
  }
})
</script>
