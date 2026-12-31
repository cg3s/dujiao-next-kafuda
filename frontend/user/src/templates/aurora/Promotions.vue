<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ArrowRight, ChevronLeft, Clock3, RefreshCw, TicketPercent } from 'lucide-vue-next'
import GroupOfferHint from '@/components/groupBuy/GroupOfferHint.vue'
import { useLocalized } from '@/composables/useProduct'
import { usePageSeo } from '@/composables/usePageSeo'
import { getProductRoutePath } from '@/utils/productRoute'
import { getFirstImageUrl } from '@/utils/image'
import { buildSpotlightProductRoute } from '../spotlight/utils/spotlightShowcase'
import { offerProductRoute } from '../spotlight/utils/spotlightPromotions'
import { useSpotlightOffers } from '../spotlight/utils/useSpotlightOffers'
import {
  auroraCatalogState as catalog, ensureAuroraCatalogLoaded, prefetchAuroraProductDetail, useAuroraProducts, lastAuroraSelection,
} from './utils/auroraCatalog'

const { t, locale } = useI18n()
const route = useRoute()
const { getLocalizedText, siteCurrency } = useLocalized()
const products = useAuroraProducts()
const refresh = () => ensureAuroraCatalogLoaded(true)
const offers = useSpotlightOffers(() => products.value, refresh)
const filters = computed(() => products.value.flatMap(product => {
  const count = offers.value.filter(o => o.products.some(p => p.slug === product.slug)).length
  return count ? [{ slug: product.slug, title: getLocalizedText(product.title), count }] : []
}))
const selected = computed(() => filters.value.find(p => p.slug === route.query.product)?.slug)
const visible = computed(() => selected.value
  ? offers.value.filter(o => o.products.some(p => p.slug === selected.value)) : offers.value)
const source = computed(() => buildSpotlightProductRoute('', route.query).query)
const selection = computed(() => route.query.product && route.query.sku ? route.query : lastAuroraSelection.value)
function productLink(slug: string) {
  const result = offerProductRoute(slug, { ...source.value, ...selection.value })
  if (result.query.sku && selection.value.quote === 'business') result.query.quote = 'business'
  return result
}
function filterLink(slug?: string) {
  const query = slug ? productLink(slug).query : source.value
  return { path: '/promotions', query: { ...query, product: slug } }
}
const money = computed(() => new Intl.NumberFormat(locale.value, {
  style: 'currency', currency: siteCurrency.value, minimumFractionDigits: 0, maximumFractionDigits: 2,
}))
const percent = computed(() => new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 2 }))
const date = computed(() => new Intl.DateTimeFormat(locale.value, {
  year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', timeZoneName: 'short',
}))
const fromCheckout = computed(() => {
  if (typeof document === 'undefined' || !document.referrer || window.history.length !== 1) return false
  const referrer = new URL(document.referrer)
  return referrer.origin === window.location.origin && referrer.pathname === '/checkout'
})
const returnToCheckout = () => { if (fromCheckout.value && window.history.length === 1) window.close() }
usePageSeo({
  title: () => t('spotlight.promotions.title'), description: () => t('spotlight.promotions.subtitle'), canonicalPath: () => '/promotions',
})
onMounted(refresh)
</script>

<template>
  <div class="au-container space-y-5 py-5 sm:py-9">
    <button v-if="fromCheckout" class="inline-flex min-h-11 items-center gap-1 text-sm" @click="returnToCheckout">
      <ChevronLeft class="size-4" />{{ t('spotlight.promotions.backToCheckout') }}
    </button>
    <header class="au-card relative isolate overflow-hidden p-5 sm:p-9">
      <TicketPercent class="absolute -right-6 -bottom-8 -z-10 size-44 -rotate-12 text-primary/10" />
      <h1 class="text-3xl font-bold">{{ t('spotlight.promotions.title') }}</h1>
      <p class="mt-2 max-w-lg text-sm text-muted-foreground">{{ t('spotlight.promotions.subtitle') }}</p>
      <GroupOfferHint find-only />
      <RouterLink to="/products" class="mt-3 inline-flex items-center gap-2 text-sm font-semibold text-primary">
        {{ t('spotlight.nav.allProducts') }} <ArrowRight class="size-4" />
      </RouterLink>
    </header>
    <div v-if="catalog.loading && !catalog.loaded" role="status" class="au-card h-48 animate-pulse"><span class="sr-only">{{ t('common.loading') }}</span></div>
    <section v-else-if="!offers.length" class="space-y-3 py-14 text-center">
      <h2 class="font-bold">{{ t(catalog.loaded ? 'spotlight.promotions.empty' : 'spotlight.promotions.failed') }}</h2>
      <p class="text-sm text-muted-foreground">{{ t(catalog.loaded ? 'spotlight.promotions.emptyHint' : 'spotlight.promotions.retryHint') }}</p>
      <button class="au-btn-gradient inline-flex min-h-11 items-center gap-1.5 rounded-xl px-4 text-sm" :disabled="catalog.loading" @click="refresh">
        <RefreshCw class="size-4" />{{ t('spotlight.promotions.refresh') }}
      </button>
    </section>
    <template v-else>
      <nav v-if="filters.length > 1" class="flex gap-2 overflow-x-auto" :aria-label="t('spotlight.promotions.filter')">
        <RouterLink v-for="item in [{ slug: '', title: t('spotlight.promotions.all'), count: offers.length }, ...filters]"
          :key="item.slug" :to="filterLink(item.slug || undefined)" replace
          class="inline-flex min-h-11 shrink-0 items-center gap-2 rounded-full px-4 text-sm font-semibold"
          :class="item.slug === (selected || '') ? 'au-btn-gradient' : 'bg-card'">
          {{ item.title }} <span class="text-xs opacity-80">{{ item.count }}</span>
        </RouterLink>
      </nav>
      <details class="text-sm text-muted-foreground">
        <summary class="cursor-pointer font-medium text-foreground">{{ t('spotlight.promotions.how') }}</summary>
        <p class="mt-2">{{ t('spotlight.promotions.thresholdHelp') }}</p>
        <p>{{ t('spotlight.promotions.priceHelp') }}</p>
      </details>
      <div class="grid items-start gap-5" :class="{ 'md:grid-cols-2': visible.length > 1 }">
        <article v-for="offer in visible" :key="offer.rule.id" class="au-card min-w-0 overflow-hidden"
          :class="{ 'md:grid md:grid-cols-2': visible.length === 1 }">
          <div class="space-y-2 bg-gradient-to-br from-primary/10 to-transparent p-5 sm:p-7">
            <h2 class="text-lg font-bold [overflow-wrap:anywhere]">{{ offer.rule.name || t('spotlight.promotions.title') }}</h2>
            <div class="flex flex-wrap items-baseline gap-2 font-semibold text-primary">
              <strong class="break-all text-4xl tabular-nums">{{ offer.rule.type === 'percent' ? percent.format(offer.value / 10000) : money.format(offer.value / 100) }}</strong>
              {{ t('spotlight.promotions.' + offer.rule.type) }}
            </div>
            <p class="text-sm">{{ offer.minimum ? t('spotlight.promotions.minimum', { amount: money.format(offer.minimum / 100) }) : t('spotlight.promotions.noMinimum') }}</p>
            <time v-if="offer.endsAt" :datetime="offer.rule.ends_at" class="flex items-center gap-1.5 text-xs text-muted-foreground">
              <Clock3 class="size-4 shrink-0" />{{ t('spotlight.promotions.until', { date: date.format(offer.endsAt) }) }}
            </time>
            <span v-else class="text-xs text-muted-foreground">{{ t('spotlight.promotions.ongoing') }}</span>
          </div>
          <div class="flex flex-col justify-center divide-y divide-border border-t border-dashed border-border px-5 py-3"
            :class="{ 'md:border-l md:border-t-0': visible.length === 1 }">
            <RouterLink v-for="product in offer.products" :key="product.slug" :to="getProductRoutePath(product) || productLink(product.slug)"
              class="flex min-h-14 items-center gap-2 py-2 text-sm font-semibold"
              @focus="prefetchAuroraProductDetail(product.slug)" @mouseenter="prefetchAuroraProductDetail(product.slug)">
              <img v-if="getFirstImageUrl(product.images)" v-adaptive-icon class="size-8 shrink-0 rounded-lg object-contain" :src="getFirstImageUrl(product.images)" alt="" />
              <span class="min-w-0 flex-1 [overflow-wrap:anywhere]">{{ getLocalizedText(product.title) || product.slug }}</span>
              <span v-if="product.is_sold_out || product.stock_status === 'out_of_stock'" class="text-xs text-muted-foreground">{{ t('products.stockStatus.outOfStock') }}</span>
              <span v-else class="au-btn-gradient inline-flex min-h-10 items-center gap-1 rounded-xl px-3 text-xs">
                {{ t('spotlight.promotions.shop') }}<ArrowRight class="size-3.5" />
              </span>
            </RouterLink>
          </div>
        </article>
      </div>
    </template>
  </div>
</template>
