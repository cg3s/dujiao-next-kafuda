<template>
  <div class="pb-16 pt-6 lg:pt-10">
    <div class="sp-container max-w-[1040px] space-y-6">
      <!-- Page Header + Email Recovery Toggle -->
      <div class="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 class="text-[30px] font-semibold tracking-[-0.035em] text-foreground sm:text-[36px]">
            {{ t('guestOrders.title') }}
          </h1>
          <p class="mt-1 text-sm text-muted-foreground">
            {{ t('spotlight.orders.subtitle') }}
          </p>
        </div>

        <button
          type="button"
          class="inline-flex h-10 items-center gap-2 rounded-full border border-border bg-card px-4 text-xs font-medium text-foreground shadow-[var(--sp-shadow-pill)] transition-colors hover:border-hairline-strong hover:bg-secondary/60"
          @click="lookupExpanded = !lookupExpanded"
        >
          <Mail class="h-3.5 w-3.5 text-muted-foreground" />
          <span>{{ lookupExpanded ? t('spotlight.orders.hideLookup') : t('spotlight.orders.lookupToggle') }}</span>
        </button>
      </div>

      <!-- Collapsible Email & Password Order Query Card -->
      <section v-if="lookupExpanded" class="sp-card p-5 sm:p-6">
        <div
          v-if="hasSavedAuth"
          class="mb-4 flex flex-col justify-between gap-2 rounded-[14px] border border-border bg-background/70 px-4 py-2.5 text-xs text-muted-foreground sm:flex-row sm:items-center"
        >
          <span>{{ t('guestOrders.savedHint', { email: savedAuth.email || '-' }) }}</span>
          <button
            type="button"
            class="text-left text-xs font-medium text-foreground underline underline-offset-4 hover:opacity-80"
            @click="clearSaved"
          >
            {{ t('guestOrders.clearSaved') }}
          </button>
        </div>

        <form class="grid grid-cols-1 gap-3 md:grid-cols-4" @submit.prevent="submitSearch">
          <Input
            v-model="email"
            type="email"
            class="h-11 rounded-[12px]"
            :placeholder="t('guestOrders.emailPlaceholder')"
          />
          <Input
            v-model="orderPassword"
            type="password"
            class="h-11 rounded-[12px]"
            :placeholder="t('guestOrders.passwordPlaceholder')"
          />
          <Input
            v-model="orderNo"
            type="text"
            class="h-11 rounded-[12px]"
            :placeholder="t('guestOrders.orderNoPlaceholder')"
          />
          <button
            type="submit"
            :disabled="loading"
            class="sp-btn-primary inline-flex h-11 items-center justify-center gap-1.5 px-5 text-xs font-semibold"
          >
            <Search class="h-3.5 w-3.5" />
            <span>{{ loading ? t('guestOrders.searching') : t('guestOrders.search') }}</span>
          </button>
        </form>

        <p class="mt-3 text-xs text-muted-foreground">{{ t('guestOrders.tip') }}</p>
        <Alert v-if="error" variant="destructive" class="mt-4">
          <AlertDescription>{{ error }}</AlertDescription>
        </Alert>
      </section>

      <!-- Status Filter Pill Rail + Quick Order Filter -->
      <div class="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <div class="overflow-x-auto pb-0.5 sp-scrollbar-hide">
          <div class="sp-pill-rail inline-flex items-center gap-1" role="tablist">
            <button
              v-for="tab in statusTabs"
              :key="tab.key"
              type="button"
              role="tab"
              :aria-selected="activeBucket === tab.key"
              class="sp-pill-item inline-flex h-9 shrink-0 items-center gap-1.5 px-3.5 text-xs font-medium"
              :class="{ 'is-active font-semibold': activeBucket === tab.key }"
              @click="activeBucket = tab.key"
            >
              <span>{{ tab.label }}</span>
              <span class="font-mono text-[11px] opacity-60">{{ tab.count }}</span>
            </button>
          </div>
        </div>

        <div class="flex h-10 w-full items-center gap-2 rounded-full border border-border bg-card px-3.5 sm:w-64">
          <Search class="h-3.5 w-3.5 shrink-0 text-muted-foreground" />
          <input
            v-model="localFilter"
            type="search"
            :placeholder="t('spotlight.orders.filterPlaceholder')"
            class="h-full flex-1 bg-transparent text-xs text-foreground outline-none placeholder:text-muted-foreground"
          />
          <button
            type="button"
            class="grid h-6 w-6 shrink-0 place-items-center rounded-full text-muted-foreground transition-colors hover:bg-secondary hover:text-foreground disabled:opacity-40"
            :disabled="loading"
            :aria-label="t('guestOrders.search')"
            @click="submitSearch"
          >
            <RefreshCw class="h-3.5 w-3.5" :class="{ 'animate-spin': loading }" />
          </button>
        </div>
      </div>

      <!-- Loading Skeletons -->
      <div v-if="loading" class="space-y-3" aria-hidden="true">
        <div v-for="n in 3" :key="n" class="sp-card h-24 animate-pulse" />
      </div>

      <!-- Empty State Card -->
      <div
        v-else-if="filteredOrders.length === 0"
        class="sp-card flex flex-col items-center justify-center px-6 py-16 text-center"
      >
        <ReceiptText class="h-8 w-8 text-muted-foreground/55" />
        <h2 class="mt-3 text-base font-semibold text-foreground">
          {{ orders.length === 0 ? t('spotlight.orders.emptyTitle') : emptyMessage }}
        </h2>
        <p class="mt-1 max-w-sm text-xs leading-relaxed text-muted-foreground">
          {{ t('spotlight.orders.emptyDesc') }}
        </p>
        <RouterLink
          to="/"
          class="sp-btn-primary mt-5 inline-flex h-10 items-center px-6 text-xs font-semibold"
        >
          {{ t('spotlight.orders.browseProducts') }}
        </RouterLink>
      </div>

      <!-- Orders List -->
      <div v-else class="sp-card divide-y divide-border/75 overflow-hidden">
        <article
          v-for="order in filteredOrders"
          :key="order.order_no"
          class="flex flex-col justify-between gap-4 p-5 transition-colors hover:bg-secondary/30 md:flex-row md:items-center md:px-6"
        >
          <div>
            <div class="font-mono text-xs text-muted-foreground">
              {{ t('orders.orderNo') }}：<span class="font-semibold text-foreground">{{ order.order_no }}</span>
            </div>
            <div class="mt-1.5 font-mono text-xl font-semibold leading-none tracking-[-0.02em] tabular-nums text-foreground">
              {{ formatMoney(order.total_amount, order.currency) }}
            </div>
            <div v-if="hasDiscount(order)" class="mt-1.5 flex flex-wrap gap-2 text-xs text-emerald-600 dark:text-emerald-400">
              <span v-if="hasDiscountAmount(order.discount_amount)">
                {{ t('orderDetail.couponDiscountLabel') }}：{{ formatDiscountMoney(order.discount_amount, order.currency) }}
              </span>
              <span v-if="hasDiscountAmount(order.promotion_discount_amount)">
                {{ t('orderDetail.promotionDiscountLabel') }}：{{ formatDiscountMoney(order.promotion_discount_amount, order.currency) }}
              </span>
            </div>
            <div class="mt-1 font-mono text-xs text-muted-foreground">{{ formatDate(order.created_at) }}</div>
          </div>

          <div class="flex flex-wrap items-center gap-2.5">
            <Badge :variant="statusVariant(order.status)" size="sm">
              {{ order.payment_review_pending ? t('payment.reviewPending') : statusLabel(order.status) }}
            </Badge>
            <RouterLink
              :to="{ name: 'guest-order-detail', params: { order_no: order.order_no } }"
              class="inline-flex h-9 items-center gap-1.5 rounded-full border border-border bg-card px-3.5 text-xs font-medium text-foreground transition-colors hover:bg-secondary"
            >
              <Eye class="h-3.5 w-3.5 opacity-70" />
              <span>{{ t('guestOrders.viewDetails') }}</span>
            </RouterLink>
            <RouterLink
              v-if="order.status === 'pending_payment' && !order.payment_review_pending"
              :to="`/pay?guest=1&order_no=${order.order_no}`"
              class="sp-btn-primary inline-flex h-9 items-center gap-1.5 px-4 text-xs font-semibold"
            >
              <CreditCard class="h-3.5 w-3.5" />
              <span>{{ t('guestOrders.payNow') }}</span>
            </RouterLink>
          </div>
        </article>
      </div>

      <PaginationNav
        :current-page="pagination.page"
        :total-pages="pagination.total_page"
        :loading="loading"
        @change-page="changePage"
      />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CreditCard, Eye, Mail, ReceiptText, RefreshCw, Search } from 'lucide-vue-next'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import PaginationNav from '../../components/PaginationNav.vue'
import { useGuestOrders } from '../../composables/useGuestOrders'
import { queryChoice, usePageState } from '../../composables/usePageQuery'
import { classifySpotlightOrderBucket, type SpotlightOrderBucket } from './utils/spotlightShowcase'

const { t } = useI18n()

const {
  savedAuth, email, orderPassword, orderNo, loading, error, orders, pagination,
  hasSavedAuth, clearSaved, handleSearch, emptyMessage, changePage,
  statusLabel, statusVariant, formatMoney, formatDiscountMoney, hasDiscountAmount, hasDiscount, formatDate,
} = useGuestOrders()

const lookupExpanded = ref(!hasSavedAuth.value)
const activeBucket = ref<SpotlightOrderBucket>('all')
const localFilter = ref('')
usePageState({ status: queryChoice(activeBucket, ['all', 'active', 'completed', 'closed']) })

watch(
  () => orders.value.length,
  (len) => {
    if (len > 0 && !error.value) {
      lookupExpanded.value = false
    }
  },
)

const submitSearch = async () => {
  await handleSearch()
  if (orders.value.length > 0 && !error.value) {
    lookupExpanded.value = false
  }
}

const bucketCounts = computed(() => {
  const counts = { all: orders.value.length, active: 0, completed: 0, closed: 0 }
  for (const order of orders.value) {
    const bucket = classifySpotlightOrderBucket(order?.status)
    counts[bucket] += 1
  }
  return counts
})

const statusTabs = computed(() => [
  { key: 'all' as const, label: t('spotlight.orders.tabs.all'), count: bucketCounts.value.all },
  { key: 'active' as const, label: t('spotlight.orders.tabs.active'), count: bucketCounts.value.active },
  { key: 'completed' as const, label: t('spotlight.orders.tabs.completed'), count: bucketCounts.value.completed },
  { key: 'closed' as const, label: t('spotlight.orders.tabs.closed'), count: bucketCounts.value.closed },
])

const filteredOrders = computed(() => {
  const q = localFilter.value.trim().toLowerCase()
  return orders.value.filter((order: any) => {
    if (activeBucket.value !== 'all' && classifySpotlightOrderBucket(order?.status) !== activeBucket.value) {
      return false
    }
    if (q) {
      const no = String(order?.order_no || '').toLowerCase()
      if (!no.includes(q)) return false
    }
    return true
  })
})
</script>
