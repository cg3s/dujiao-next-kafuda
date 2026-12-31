<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Mail, RefreshCw, Search } from 'lucide-vue-next'
import EmptyState from '@/components/EmptyState.vue'
import OrderRefundAction from '@/components/OrderRefundAction.vue'
import PaginationNav from '@/components/PaginationNav.vue'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Input } from '@/components/ui/input'
import { useGuestOrders } from '@/composables/useGuestOrders'
import { queryChoice, usePageState } from '@/composables/usePageQuery'
import { filterGuestOrders, guestOrderBuckets } from './utils/guestOrderFilter'

const { t } = useI18n()
const {
  savedAuth, email, orderPassword, orderNo, loading, error, orders, pagination, hasSavedAuth, clearSaved,
  handleSearch, emptyMessage, changePage, statusLabel, statusVariant, formatMoney, formatDiscountMoney,
  hasDiscountAmount, formatDate,
} = useGuestOrders()

const expanded = ref(true)
const bucket = ref<typeof guestOrderBuckets[number]>('all')
const localFilter = ref('')
// The URL only stores the selected bucket and the page. Keep order numbers local.
usePageState({ status: queryChoice(bucket, guestOrderBuckets) })
const results = computed(() => filterGuestOrders(orders.value, bucket.value, localFilter.value))

watch([orders, error], ([rows, message]) => {
  expanded.value = !!message || !rows.length
})

function resetFilters() {
  bucket.value = 'all'
  localFilter.value = ''
}

function forget() {
  clearSaved()
  resetFilters()
  expanded.value = true
}

function lookup() {
  resetFilters()
  void handleSearch()
}
</script>

<template>
  <div class="au-purchase-page au-container space-y-5 pb-16 pt-7 [overflow-wrap:anywhere]">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div>
        <h1 class="text-2xl font-extrabold tracking-tight">{{ t('guestOrders.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('spotlight.orders.subtitle') }}</p>
      </div>
      <button type="button" class="inline-flex min-h-11 items-center gap-2 rounded-xl border bg-card px-4 text-sm font-semibold hover:text-primary"
        :aria-expanded="expanded" aria-controls="au-guest-lookup" @click="expanded = !expanded">
        <Mail class="size-4" aria-hidden="true" />
        {{ expanded ? t('spotlight.orders.hideLookup') : t('spotlight.orders.lookupToggle') }}
      </button>
    </header>
    <form v-show="expanded" id="au-guest-lookup" class="au-card space-y-3 p-4 sm:p-5" @submit.prevent="lookup">
      <div v-if="hasSavedAuth" class="flex flex-wrap items-center justify-between gap-2 rounded-xl bg-secondary px-3 text-xs text-muted-foreground">
        <span>{{ t('guestOrders.savedHint', { email: savedAuth.email || '-' }) }}</span>
        <button type="button" class="min-h-11 text-primary hover:underline" @click="forget">{{ t('guestOrders.clearSaved') }}</button>
      </div>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <Input v-model="email" type="email" autocomplete="email" class="h-11 text-base sm:text-sm"
          :aria-label="t('guestOrders.emailPlaceholder')" :placeholder="t('guestOrders.emailPlaceholder')" />
        <Input v-model="orderPassword" type="password" autocomplete="current-password" class="h-11 text-base sm:text-sm"
          :aria-label="t('guestOrders.passwordPlaceholder')" :placeholder="t('guestOrders.passwordPlaceholder')" />
        <Input v-model="orderNo" type="text" class="h-11 text-base sm:text-sm"
          :aria-label="t('guestOrders.orderNoPlaceholder')" :placeholder="t('guestOrders.orderNoPlaceholder')" />
        <button type="submit" :disabled="loading" class="au-btn-gradient inline-flex min-h-11 items-center justify-center gap-2 rounded-xl text-sm font-semibold disabled:opacity-50">
          <Search class="size-4" aria-hidden="true" />
          {{ loading ? t('guestOrders.searching') : t('guestOrders.search') }}
        </button>
      </div>
      <p class="text-xs leading-relaxed text-muted-foreground">{{ t('guestOrders.tip') }}</p>
      <Alert v-if="error" variant="destructive"><AlertDescription>{{ error }}</AlertDescription></Alert>
    </form>

    <div v-if="orders.length" class="flex flex-wrap items-center justify-between gap-3">
      <div class="grid w-full grid-cols-2 gap-1 rounded-2xl bg-secondary p-1 sm:flex sm:w-auto sm:flex-wrap">
        <button v-for="key in guestOrderBuckets" :key="key" type="button" :aria-pressed="key === bucket"
          class="inline-flex min-h-11 items-center justify-center gap-1.5 rounded-xl px-2 text-xs font-medium transition-colors sm:px-4"
          :class="key === bucket ? 'bg-card text-primary shadow-sm' : 'text-muted-foreground hover:text-foreground'"
          @click="bucket = key">
          {{ t(`spotlight.orders.tabs.${key}`) }} <span class="tabular-nums">{{ results.counts[key] }}</span>
        </button>
      </div>
      <div class="flex w-full items-center gap-2 rounded-xl border bg-card pl-3 sm:w-64">
        <Search class="size-4 shrink-0 text-muted-foreground" aria-hidden="true" />
        <input v-model="localFilter" type="search" class="min-w-0 flex-1 bg-transparent text-base sm:text-sm"
          :placeholder="t('spotlight.orders.filterPlaceholder')" :aria-label="t('spotlight.orders.filterPlaceholder')" />
        <button type="button" class="grid size-11 shrink-0 place-items-center text-primary" :aria-label="t('payment.refreshStatus')"
          :disabled="loading" @click="changePage(pagination.page)">
          <RefreshCw class="size-4" :class="{ 'animate-spin': loading }" aria-hidden="true" />
        </button>
      </div>
    </div>
    <div v-if="loading" class="space-y-3" aria-hidden="true">
      <div v-for="n in 3" :key="n" class="au-card h-24 motion-safe:animate-pulse" />
    </div>
    <EmptyState v-else-if="!orders.length" icon="order" size="sm" :title="t('spotlight.orders.emptyTitle')"
      :description="t('spotlight.orders.emptyDesc')" action-to="/products" :action-label="t('spotlight.orders.browseProducts')" />
    <EmptyState v-else-if="!results.rows.length" icon="search" size="sm" :title="emptyMessage"
      :action-label="t('spotlight.products.resetFilter')" @action="resetFilters" />
    <section v-else class="au-card divide-y divide-border">
      <article v-for="order in results.rows" :key="order.order_no"
        class="flex flex-col justify-between gap-3 p-4 text-xs text-muted-foreground tabular-nums sm:p-5 md:flex-row md:items-center">
        <div class="space-y-1.5">
          <p>{{ t('orders.orderNo') }} · <strong class="font-mono text-foreground">{{ order.order_no }}</strong></p>
          <div class="flex flex-wrap items-center gap-2">
            <strong class="text-lg text-foreground">{{ formatMoney(order.total_amount, order.currency) }}</strong>
            <Badge :variant="statusVariant(order.status)" size="sm">
              {{ order.payment_review_pending ? t('payment.reviewPending') : statusLabel(order.status) }}
            </Badge>
          </div>
          <p v-if="hasDiscountAmount(order.discount_amount)" class="text-[var(--au-emerald)]">
            {{ t('orderDetail.couponDiscountLabel') }} {{ formatDiscountMoney(order.discount_amount, order.currency) }}
          </p>
          <p v-if="hasDiscountAmount(order.promotion_discount_amount)" class="text-[var(--au-emerald)]">
            {{ t('orderDetail.promotionDiscountLabel') }} {{ formatDiscountMoney(order.promotion_discount_amount, order.currency) }}
          </p>
          <time>{{ formatDate(order.created_at) }}</time>
        </div>
        <div class="flex flex-wrap items-center gap-2 font-semibold md:justify-end">
          <OrderRefundAction compact :order="order" :guest-auth="savedAuth" />
          <RouterLink :to="{ name: 'guest-order-detail', params: { order_no: order.order_no } }"
            class="inline-flex min-h-11 items-center rounded-xl border px-4 text-foreground hover:bg-secondary">
            {{ t('guestOrders.viewDetails') }}
          </RouterLink>
          <RouterLink v-if="order.status === 'pending_payment' && !order.payment_review_pending"
            :to="{ name: 'payment', query: { guest: '1', order_no: order.order_no } }"
            class="au-btn-gradient inline-flex min-h-11 items-center rounded-xl px-4">
            {{ t('guestOrders.payNow') }}
          </RouterLink>
        </div>
      </article>
    </section>
    <PaginationNav compact :current-page="pagination.page" :total-pages="pagination.total_page"
      :loading="loading" @change-page="changePage" />
  </div>
</template>
