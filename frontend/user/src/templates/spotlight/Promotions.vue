<template>
  <div class="sp-stage-container pb-16" :class="detailRequested ? 'offer-detail pt-1 sm:pt-4' : 'pt-4 sm:pt-7'">
    <nav v-if="detailRequested || fromCheckout" class="mb-1 flex items-center justify-between gap-3 text-xs sm:mb-3 sm:text-sm">
      <button v-if="fromCheckout" type="button" class="inline-flex min-h-11 items-center gap-1" @click="returnToCheckout">
        <ChevronLeft class="size-4" />{{ t('spotlight.promotions.backToCheckout') }}
      </button>
      <RouterLink v-else-if="sourceProduct" :to="offerProductRoute(sourceProduct.slug, route.query)" class="inline-flex min-h-11 items-center gap-1">
        <ChevronLeft class="size-4" />{{ t('spotlight.promotions.backToShop') }}
      </RouterLink>
      <RouterLink v-if="detailRequested" :to="allOffers" class="inline-flex min-h-11 items-center gap-1 text-[var(--sp-ink-2)] hover:text-foreground">
        {{ t('spotlight.promotions.all') }}<ArrowUpRight class="size-4" />
      </RouterLink>
    </nav>
    <header v-if="!detailRequested || detail" class="offer-hero relative isolate flex items-center overflow-hidden sm:rounded-[26px] sm:px-10 lg:px-12"
      :class="detail ? 'rounded-2xl px-4 py-4 sm:min-h-48 sm:py-7' : 'min-h-44 rounded-[26px] px-6 py-8 sm:min-h-52'">
      <div v-if="detail" class="relative z-10 grid min-w-0 gap-1.5 sm:w-3/5 sm:gap-3">
        <h1 class="text-lg font-semibold tracking-tight [overflow-wrap:anywhere] sm:text-[32px]">{{ detail.offer.rule.name || t('spotlight.promotions.title') }}</h1>
        <p class="text-sm font-semibold text-emerald-800 sm:text-xl dark:text-emerald-300">{{ ruleLabel(detail.offer) }}</p>
        <span class="flex flex-wrap items-center gap-x-2 gap-y-1 text-xs text-[var(--sp-ink-2)] sm:text-sm">
          <time v-if="detail.offer.endsAt" class="inline-flex items-center gap-1" :datetime="detail.offer.rule.ends_at">
            <Clock3 class="size-3.5 shrink-0" />
            {{ t('spotlight.promotions.until', { date: date.format(detail.offer.endsAt) }) }}
          </time>
          <span v-else>{{ t('spotlight.promotions.ongoing') }}</span>
          <span v-if="countdown?.digits" class="font-medium tabular-nums" :class="{ 'text-destructive': countdown.lastHour }" role="timer">
            {{ t('spotlight.promotions.onlyLeft') }} {{ countdown.digits.join(':') }}
          </span>
          <span v-else-if="countdown" class="font-medium tabular-nums" role="timer">
            {{ t('spotlight.promotions.daysLeft', { days: countdown.days, hours: countdown.hours }) }}
          </span>
        </span>
      </div>
      <div v-else class="relative z-10 min-w-0 w-full sm:w-3/5">
        <h1 class="text-[30px] font-semibold tracking-[-0.04em] sm:text-[40px]">{{ t('spotlight.promotions.title') }}</h1>
        <p class="mt-2 max-w-md text-sm leading-relaxed text-[var(--sp-ink-2)] sm:text-[15px]">{{ t('spotlight.promotions.subtitle') }}</p>
        <GroupOfferHint find-only />
        <RouterLink to="/products" class="mt-5 inline-flex items-center gap-1.5 text-sm font-medium hover:underline">
          {{ t('spotlight.nav.allProducts') }} <ArrowUpRight class="size-4" />
        </RouterLink>
      </div>
      <div class="ticket-art" aria-hidden="true">
        <i class="ticket ticket-back" />
        <i class="ticket ticket-front"><Percent :stroke-width="2.5" /></i>
        <Sparkle class="absolute -left-12 top-1 size-7 fill-current" />
        <Sparkle class="absolute -bottom-1 -right-14 size-5 fill-current" />
      </div>
    </header>

    <div v-if="!catalog.loaded && catalog.loading" role="status" class="mt-7 grid gap-5 sm:grid-cols-2">
      <span class="sr-only">{{ t('common.loading') }}</span>
      <div v-for="n in 2" :key="n" class="sp-card h-56 motion-safe:animate-pulse" />
    </div>
    <section v-else-if="!catalog.loaded || !offers.length || (detailRequested && !detail)" class="flex flex-col items-center px-5 py-16 text-center">
      <div class="mb-5 grid size-14 place-items-center rounded-2xl bg-secondary text-muted-foreground">
        <TicketPercent v-if="catalog.loaded" class="size-7" />
        <CloudOff v-else class="size-7" />
      </div>
      <h2 class="text-lg font-semibold">{{ t(!catalog.loaded ? 'spotlight.promotions.failed' : detailRequested ? 'spotlight.promotions.unavailable' : 'spotlight.promotions.empty') }}</h2>
      <p class="mt-2 text-sm text-muted-foreground">{{ t(catalog.loaded ? 'spotlight.promotions.emptyHint' : 'spotlight.promotions.retryHint') }}</p>
      <button class="sp-btn-primary mt-6 inline-flex items-center gap-2 px-5 py-2.5 text-sm font-medium"
        type="button" :disabled="catalog.loading" @click="refresh">
        <RefreshCw class="size-4" :class="{ 'animate-spin': catalog.loading }" />
        {{ t('spotlight.promotions.refresh') }}
      </button>
    </section>
    <section v-else-if="detail" class="mt-2.5 grid items-start gap-2.5 sm:mt-5 sm:gap-5" :class="{ 'md:grid-cols-2': route.query.sku }">
      <article class="sp-card grid min-w-0 gap-2 p-3 text-xs sm:gap-4 sm:p-6 sm:text-sm">
        <h2 class="text-[15px] font-semibold sm:text-lg">{{ t('spotlight.promotions.rules') }}</h2>
        <p class="leading-relaxed text-[var(--sp-ink-2)]">{{ t('spotlight.promotions.autoApply') }}</p>
        <h2 class="border-t border-border pt-2 text-[15px] font-semibold sm:pt-4 sm:text-lg">{{ t('spotlight.promotions.participants') }}</h2>
        <div class="grid gap-2 [grid-template-columns:repeat(auto-fit,minmax(min(100%,120px),1fr))]">
          <RouterLink v-for="product in detail.offer.products" :key="product.slug"
            :to="offerProductRoute(product.slug, route.query)"
            class="flex min-h-11 items-center justify-between gap-1.5 rounded-xl border border-border px-2 py-1.5 text-xs font-medium hover:border-[var(--sp-emerald)] sm:px-3 sm:text-sm"
            @focus="prefetchSpotlightProductDetail(product.slug)" @mouseenter="prefetchSpotlightProductDetail(product.slug)">
            <span class="min-w-0 [overflow-wrap:anywhere]">{{ productTitle(product) }}</span>
            <ChevronRight class="size-3.5 shrink-0 text-muted-foreground" />
          </RouterLink>
        </div>
      </article>
      <SpotlightOfferSelection v-if="detail.selection" :selection="detail.selection" :from-checkout="fromCheckout" @return-to-checkout="returnToCheckout" />
      <p v-else-if="route.query.sku" class="sp-card p-5 text-sm text-muted-foreground">{{ t('spotlight.promotions.reselect') }}</p>
    </section>
    <template v-else>
      <div class="mb-4 mt-5 flex items-center justify-between gap-2 sm:mb-5 sm:mt-7 sm:gap-3">
        <nav v-if="products.length > 1" class="sp-pill-rail sp-scrollbar-hide inline-flex max-w-full gap-1 overflow-x-auto"
          :aria-label="t('spotlight.promotions.filter')">
          <RouterLink v-for="group in filters" :key="group.slug" :to="group.to" replace
            class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-2 px-3.5 text-[13px] font-medium"
            :class="{ 'is-active': group.slug === selected }"
            :aria-current="group.slug === selected ? 'true' : undefined">
            {{ group.name }} <span class="font-mono text-[11px] opacity-70">{{ group.count }}</span>
          </RouterLink>
        </nav>
        <div v-else class="flex items-center gap-2 text-sm font-medium">
          <span class="size-2 rounded-full bg-[var(--sp-emerald)]" />
          {{ t('spotlight.promotions.live', { count: offers.length }) }}
        </div>
        <Popover>
          <PopoverTrigger as-child>
            <button class="inline-flex size-9 shrink-0 items-center justify-center gap-1.5 text-xs text-[var(--sp-ink-2)] hover:text-foreground sm:w-auto"
              :aria-label="t('spotlight.promotions.how')" type="button">
              <CircleHelp class="size-4" /> <span class="hidden sm:inline">{{ t('spotlight.promotions.how') }}</span>
            </button>
          </PopoverTrigger>
          <PopoverContent align="end" class="w-[min(330px,88vw)] space-y-2 rounded-2xl bg-card p-5 text-sm leading-relaxed">
            <p>{{ t('spotlight.promotions.thresholdHelp') }}</p>
            <p>{{ t('spotlight.promotions.priceHelp') }}</p>
          </PopoverContent>
        </Popover>
      </div>
      <div class="grid items-start gap-5 md:grid-cols-2">
        <article v-for="offer in visibleOffers" :key="offer.rule.id"
          class="sp-card offer min-w-0 overflow-hidden" :class="{ featured: visibleOffers.length === 1 }" :data-kind="offer.rule.type">
          <div class="offer-value flex min-w-0 flex-col justify-between gap-5 p-5 sm:p-6">
            <RouterLink :to="detailRoute(offer)" class="group flex min-h-10 items-start justify-between gap-3 hover:underline">
              <h2 class="min-w-0 break-words text-[17px] font-semibold tracking-tight">
                {{ offer.rule.name || t('spotlight.promotions.title') }}
              </h2>
              <span class="inline-flex shrink-0 items-center gap-1 text-xs font-medium text-[var(--offer-color)]">
                {{ t('spotlight.promotions.viewDetails') }}<ChevronRight class="size-4" />
              </span>
            </RouterLink>
            <div>
              <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1 text-[var(--offer-color)]">
                <strong class="break-all text-[36px] font-semibold leading-tight tracking-[-0.045em] tabular-nums sm:text-[42px]">
                  {{ offer.rule.type === 'percent' ? percent.format(offer.value / 10000) : money.format(offer.value / 100) }}
                </strong>
                <span class="text-sm font-semibold">{{ t('spotlight.promotions.' + offer.rule.type) }}</span>
              </div>
              <p class="mt-1.5 text-[13px] text-[var(--sp-ink-2)]">
                {{ offer.minimum ? t('spotlight.promotions.minimum', { amount: money.format(offer.minimum / 100) }) : t('spotlight.promotions.noMinimum') }}
              </p>
            </div>
          </div>
          <div class="offer-cut" aria-hidden="true" />
          <div class="flex min-w-0 flex-col justify-center gap-3 p-5 sm:px-6">
            <div class="flex items-center gap-1.5 text-xs text-[var(--sp-ink-2)]">
              <Clock3 v-if="offer.endsAt" class="size-3.5 shrink-0" />
              <time v-if="offer.endsAt" :datetime="offer.rule.ends_at">
                {{ t('spotlight.promotions.until', { date: date.format(offer.endsAt) }) }}
              </time>
              <span v-else class="inline-flex items-center gap-2">
                <span class="size-1.5 rounded-full bg-[var(--sp-emerald)]" />{{ t('spotlight.promotions.ongoing') }}
              </span>
            </div>
            <RouterLink v-for="product in offer.products" :key="product.slug"
              :to="offerProductRoute(product.slug, route.query)"
              class="group flex min-h-10 items-center justify-between gap-3 rounded-xl"
              @focus="prefetchSpotlightProductDetail(product.slug)" @mouseenter="prefetchSpotlightProductDetail(product.slug)">
              <div class="flex min-w-0 items-center gap-2.5">
                <SmartImage :src="getFirstImageUrl(product.images)" img-class="size-8 shrink-0 rounded-lg object-contain">
                  <template #fallback>
                    <span class="grid size-8 shrink-0 place-items-center rounded-[10px] bg-secondary text-xs font-semibold">
                      {{ buildSpotlightMonogram(productTitle(product)) }}
                    </span>
                  </template>
                </SmartImage>
                <span class="truncate text-sm font-semibold" :title="productTitle(product)">{{ productTitle(product) }}</span>
              </div>
              <span v-if="product.is_sold_out || product.stock_status === 'out_of_stock'" class="shrink-0 text-xs text-muted-foreground">
                {{ t('products.stockStatus.outOfStock') }}
              </span>
              <span v-else class="sp-btn-primary inline-flex h-9 shrink-0 items-center gap-1 px-3.5 text-xs font-semibold">
                {{ t('spotlight.promotions.shop') }}
                <ArrowRight class="size-3.5 motion-safe:transition-transform group-hover:translate-x-0.5" />
              </span>
            </RouterLink>
          </div>
        </article>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import GroupOfferHint from '@/components/groupBuy/GroupOfferHint.vue'
import { computed, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ArrowUpRight, ChevronLeft, ChevronRight, CircleHelp, Clock3, CloudOff, Percent, RefreshCw, Sparkle, TicketPercent } from 'lucide-vue-next'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import SmartImage from '../../components/SmartImage.vue'
import { useLocalized } from '../../composables/useProduct'
import { usePageSeo } from '../../composables/usePageSeo'
import { getFirstImageUrl } from '../../utils/image'
import { ensureSpotlightCatalogLoaded, prefetchSpotlightProductDetail, spotlightCatalogState as catalog } from './utils/spotlightCatalog'
import { buildSpotlightMonogram, buildSpotlightProductRoute } from './utils/spotlightShowcase'
import { offerProductRoute, resolveOfferDetail, type OfferProduct, type SpotlightOffer } from './utils/spotlightPromotions'
import { useSpotlightCountdown, useSpotlightOffers } from './utils/useSpotlightOffers'
import SpotlightOfferSelection from './components/SpotlightOfferSelection.vue'

const route = useRoute()
const { t, locale } = useI18n()
const { getLocalizedText, siteCurrency } = useLocalized()
const money = computed(() => new Intl.NumberFormat(locale.value, {
  style: 'currency', currency: siteCurrency.value, minimumFractionDigits: 0, maximumFractionDigits: 2,
}))
const percent = computed(() => new Intl.NumberFormat(locale.value, { style: 'percent', maximumFractionDigits: 2 }))
const date = computed(() => new Intl.DateTimeFormat(locale.value, {
  year: 'numeric', month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit', timeZoneName: 'short',
}))
const productTitle = (product: OfferProduct) => getLocalizedText(product.title) || product.slug
const offers = useSpotlightOffers(() => catalog.products)
const detailRequested = computed(() => route.query.offer !== undefined || (route.query.from === 'checkout' && !!route.query.product))
const detail = computed(() => detailRequested.value ? resolveOfferDetail(offers.value, route.query) : null)
const sourceProduct = computed(() => catalog.products.find(p => p.slug === route.query.product))
const countdown = useSpotlightCountdown(() => detail.value?.offer.endsAt ?? null)
const allOffers = computed(() => ({ path: '/promotions', query: buildSpotlightProductRoute('', route.query).query }))
// A checkout link opens in a new tab so its payment choice and form remain untouched.
// Do not offer to close an existing window based on a query parameter alone.
const referrer = document.referrer ? new URL(document.referrer) : null
const fromCheckout = computed(() => route.query.from === 'checkout' && referrer?.origin === window.location.origin
  && referrer.pathname === '/checkout' && window.history.length === 1)
const returnToCheckout = () => {
  if (fromCheckout.value && window.history.length === 1) window.close()
}
function ruleLabel(offer: SpotlightOffer) {
  const labels = { percent: 'promotionHintPercent', fixed: 'promotionHintFixed', special_price: 'promotionHintSpecial' }
  const key = labels[offer.rule.type] + (offer.minimum ? '' : 'NoMin')
  const value = offer.rule.type === 'percent' ? offer.value / 100 : money.value.format(offer.value / 100)
  return t('products.' + key, { value, amount: money.value.format(offer.minimum / 100) })
}
usePageSeo({
  title: () => detail.value?.offer.rule.name || t('spotlight.promotions.title'),
  description: () => detail.value ? ruleLabel(detail.value.offer) : t('spotlight.promotions.subtitle'),
  canonicalPath: () => '/promotions',
})
const products = computed(() => [...new Map(offers.value.flatMap(offer =>
  offer.products.map(p => [p.slug, p] as const),
)).values()])
const selected = computed(() => products.value.find(p => p.slug === route.query.product)?.slug || '')
const visibleOffers = computed(() => selected.value
  ? offers.value.filter(offer => offer.products.some(p => p.slug === selected.value))
  : offers.value)
const detailRoute = (offer: SpotlightOffer) => ({
  path: '/promotions',
  query: {
    ...allOffers.value.query, offer: String(offer.rule.id), product: selected.value || undefined,
    sku: selected.value ? route.query.sku : undefined, qty: selected.value ? route.query.qty : undefined,
  },
})
const filters = computed(() => {
  const { product, sku } = route.query
  const all = { name: t('spotlight.promotions.all'), slug: '', count: offers.value.length, to: allOffers.value }
  return [all, ...products.value.map(p => ({
    slug: p.slug,
    name: productTitle(p),
    count: offers.value.filter(offer => offer.products.some(row => row.slug === p.slug)).length,
    to: { path: '/promotions', query: { ...allOffers.value.query, product: p.slug, sku: product === p.slug ? sku : undefined } },
  }))]
})
const refresh = () => ensureSpotlightCatalogLoaded(true)
onMounted(refresh)
</script>

<style scoped>
.sp-stage-container.offer-detail { max-width: 940px; }
.offer-detail .offer-hero {
  background: linear-gradient(110deg, var(--sp-emerald-soft), color-mix(in srgb, var(--sp-emerald) 18%, var(--sp-bg-surface)));
}
.offer-hero {
  background:
    radial-gradient(ellipse 40% 170% at 80% 85%, rgb(44 208 164 / 24%), transparent 80%),
    linear-gradient(115deg, var(--sp-bg-surface) 32%, var(--sp-bg-subtle));
  border: 1px solid var(--sp-line);
  box-shadow: var(--sp-shadow-card);
}
.offer-hero::before {
  content: '';
  position: absolute;
  inset: 0;
  background: repeating-radial-gradient(circle at 79% 55%, transparent 0 30px, var(--sp-ink) 31px, transparent 32px);
  mask-image: linear-gradient(90deg, transparent 40%, black);
  opacity: .08;
}
.ticket-art {
  position: absolute;
  top: 50%;
  right: 13%;
  width: 198px;
  height: 112px;
  color: var(--sp-emerald);
  transform: translateY(-44%);
  filter: drop-shadow(0 16px 14px rgb(8 55 43 / 22%));
}
.ticket {
  position: absolute;
  inset: 0;
  display: grid;
  align-items: center;
  padding-left: 38px;
  color: #053d33;
  border-radius: 17px;
  box-shadow: inset 0 1px 2px #fff9, inset 0 -3px 3px #0002;
  mask: radial-gradient(circle at 70% 0, transparent 8px, #000 9px),
        radial-gradient(circle at 70% 100%, transparent 8px, #000 9px);
  mask-composite: intersect;
}
.ticket-back {
  transform: translate(27px, -11px) rotate(13deg);
  background: linear-gradient(140deg, #a2bccf, #31445c 52%, #182940);
}
.ticket-front {
  transform: translateX(-10px) rotate(-12deg);
  background: linear-gradient(130deg, #b4f7e4, #54d3ad 42%, #9be9cc 74%, #35b795);
  filter: drop-shadow(2px 5px 4px #102b3650);
}
.ticket svg { width: 64px; height: 64px; }
.ticket::before {
  content: '';
  position: absolute;
  inset: 12px auto 12px 70%;
  border-left: 2px dashed rgb(0 0 0 / 22%);
}
.ticket::after {
  content: '';
  position: absolute;
  inset: 17px 16px 17px auto;
  width: 27px;
  background: repeating-linear-gradient(transparent 0 2px, currentColor 2px 4px, transparent 4px 6px, currentColor 6px 7px, transparent 7px 10px, currentColor 10px 14px);
  opacity: .65;
}
.offer[data-kind="fixed"] { --offer-color: #077455; --offer-dark: #63e5bd; }
.offer[data-kind="percent"] { --offer-color: #5941bd; --offer-dark: #bcaaff; }
.offer[data-kind="special_price"] { --offer-color: #af4909; --offer-dark: #ffb978; }
.offer {
  --offer-tint: color-mix(in srgb, var(--offer-color) 8%, var(--sp-bg-surface));
}
.offer:is(.dark *) { --offer-color: var(--offer-dark); }
.offer-value {
  background: linear-gradient(125deg, var(--offer-tint), transparent 85%);
}
.offer-cut {
  position: relative;
  margin-inline: 10px;
  border-top: 1px dashed var(--sp-line-strong);
}
.offer-cut::before, .offer-cut::after {
  content: '';
  position: absolute;
  top: -10px;
  width: 19px;
  height: 19px;
  background: var(--sp-bg-page);
  border: 1px solid var(--sp-line);
  border-radius: 50%;
}
.offer-cut::before { left: -21px; }
.offer-cut::after { right: -21px; }
@media (min-width: 768px) {
  .featured {
    display: grid;
    grid-column: 1 / -1;
    grid-template-columns: 1fr 1px 1fr;
  }
  .featured .offer-cut { margin: 10px 0; border-top: 0; border-left: 1px dashed var(--sp-line-strong); }
  .featured .offer-cut::before { top: -21px; left: -10px; }
  .featured .offer-cut::after { inset: auto auto -21px -10px; }
}
@media (max-width: 840px) {
  .ticket-art { right: 7%; transform: translateY(-44%) scale(.78); }
}
@media (max-width: 639px) {
  .offer-hero h1, .offer-hero p { padding-right: 90px; }
  .ticket-art { top: 47%; right: -44px; transform: translateY(-44%) scale(.42); }
  .ticket-art > svg { display: none; }
}
@media (max-width: 359px) {
  .offer-hero h1 { font-size: 25px; }
  .offer-hero h1, .offer-hero p { padding-right: 72px; }
  .ticket-art { right: -54px; transform: translateY(-44%) scale(.35); }
}
@media (max-width: 639px) {
  .offer-detail .offer-hero h1 { font-size: clamp(18px, 5.6vw, 23px); }
  .offer-detail .ticket-art { top: 42%; }
}
</style>
