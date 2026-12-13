<template>
  <div class="min-h-screen bg-background text-foreground pt-24 pb-16">
    <div class="container mx-auto px-4">
      <BreadcrumbNav
        class="mb-6"
        :items="[
          { label: t('nav.home'), to: '/' },
          { label: t('orders.title'), to: '/me/orders' },
          { label: t('orderDetail.title') },
        ]"
      />
      <div class="mb-6">
        <h1 class="mb-1 text-[28px] font-bold tracking-tight">{{ t('orderDetail.title') }}</h1>
        <p class="text-muted-foreground text-sm">{{ t('orderDetail.subtitle') }}</p>
      </div>

      <!-- Loading Skeleton -->
      <div v-if="loading" class="space-y-6">
        <div class="theme-float rounded-[22px] bg-card p-5 md:p-6 space-y-4">
          <div class="flex flex-col md:flex-row md:items-center md:justify-between gap-4">
            <div class="space-y-2">
              <div class="h-3 w-20 rounded theme-skeleton"></div>
              <div class="h-5 w-56 rounded theme-skeleton"></div>
            </div>
            <div class="h-7 w-24 rounded-full theme-skeleton"></div>
          </div>
          <div class="grid grid-cols-2 md:grid-cols-4 gap-4 pt-4 border-t">
            <div v-for="i in 4" :key="i" class="space-y-2">
              <div class="h-3 w-16 rounded theme-skeleton"></div>
              <div class="h-4 w-24 rounded theme-skeleton"></div>
            </div>
          </div>
        </div>
        <div class="theme-float rounded-[22px] bg-card p-5 md:p-6 space-y-4">
          <div class="h-5 w-28 rounded theme-skeleton"></div>
          <div v-for="i in 2" :key="i" class="flex gap-4">
            <div class="w-16 h-16 rounded-xl theme-skeleton shrink-0"></div>
            <div class="flex-1 space-y-2">
              <div class="h-4 w-3/4 rounded theme-skeleton"></div>
              <div class="h-3 w-1/2 rounded theme-skeleton"></div>
            </div>
            <div class="h-5 w-20 rounded theme-skeleton"></div>
          </div>
        </div>
      </div>

      <EmptyState
        v-else-if="!order"
        icon="alert"
        :title="t(orderOffline ? 'orderDetail.offline' : orderLoadFailed ? 'orderDetail.loadFailed' : 'orderDetail.notFound')"
        :action-label="orderOffline ? undefined : t('errorBoundary.retry')"
        @action="debouncedLoadOrder()"
      />

      <div v-else class="space-y-6">
        <div
          v-if="adminAssist"
          role="status"
          class="rounded-2xl border border-amber-300/70 bg-amber-50/80 px-4 py-3 text-sm font-medium text-amber-900 dark:border-amber-700/60 dark:bg-amber-950/30 dark:text-amber-200"
        >
          {{ t('orderDetail.adminAssistBanner') }}
        </div>
        <OrderDetailOverview :order="order" :downloading="fulfillmentDownloading" @download="handleDownloadFulfillment">
          <template #actions>
            <Button v-if="!adminAssist && order.status === 'pending_payment'" as-child size="sm" class="rounded-full bg-foreground font-semibold text-background hover:bg-foreground/85">
              <router-link :to="`/pay?order_no=${order.order_no}`">{{ t('orderDetail.payNow') }}</router-link>
            </Button>
            <Button v-if="!adminAssist && order.status === 'pending_payment'" variant="destructive" size="sm" @click="cancelOrder">
              {{ t('orderDetail.cancel') }}
            </Button>
          </template>
          <template #progress>
            <DirectOrderStatus v-if="directOrderNo" :status="directStatus" :unavailable="directStatusUnavailable" :format-date="formatDate" />
            <DirectOrderAuthorization v-if="directOrderNo" :key="directOrderNo" :order-no="directOrderNo" :admin-assist="adminAssist"
              :available="directStatus?.stage === 'waiting_session' && !directStatusUnavailable" @submitted="refreshDirectStatus" />
            <HostedRechargePanel
              hide-order-no
              v-if="hostedRechargeOrderNo"
              :key="`hosted-${hostedRechargeOrderNo}`"
              :order-no="hostedRechargeOrderNo"
              :status="hostedRechargeStatus"
              :unavailable="hostedRechargeUnavailable"
              :format-date="formatDate"
              :admin-assist="adminAssist"
              @refresh="refreshHostedRechargeStatus"
            />
          </template>
        </OrderDetailOverview>

        <div class="theme-float rounded-[22px] bg-card p-5 md:p-6">
          <h2 class="mb-4 text-[17px] font-bold">{{ t('orderDetail.amountTitle') }}</h2>
          <div class="grid grid-cols-1 md:grid-cols-3 gap-4 text-sm">
            <div class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountOriginal') }}</div>
              <div class="text-foreground tabular-nums mt-1">{{ formatMoney(order.original_amount,
                order.currency) }}</div>
            </div>
            <div class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountDiscount') }}</div>
              <div
                class="tabular-nums mt-1"
                :class="hasDiscountAmount(order.discount_amount) ? 'text-rose-600 dark:text-rose-300' : 'text-foreground'"
              >
                {{ formatDiscountMoney(order.discount_amount, order.currency) }}
              </div>
            </div>
            <div class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountTotal') }}</div>
              <div class="text-foreground tabular-nums mt-1">{{ formatMoney(order.total_amount,
                order.currency) }}</div>
            </div>
            <div v-if="order.invoice_requested" class="rounded-2xl border border-primary/25 bg-primary/5 p-4">
              <div class="text-xs text-primary">{{ t('invoice.surchargeLabel', { rate: order.invoice_fee_rate_percent || 0 }) }} · {{ t(`invoice.status.${order.invoice_status || 'pending'}`) }}</div>
              <div class="text-primary tabular-nums mt-1 font-semibold">{{ formatMoney(order.invoice_fee_amount, order.currency) }}</div>
              <div v-if="order.invoice_info?.title" class="mt-1 text-[11px] text-muted-foreground truncate">
                {{ order.invoice_info.title }} <span v-if="order.invoice_info.email">({{ order.invoice_info.email }})</span>
              </div>
              <div v-if="order.invoice_status === 'issued' && order.invoice_info?.has_file && !adminAssist" class="mt-2.5">
                <Button
                  size="sm"
                  variant="outline"
                  class="h-7 gap-1.5 text-xs"
                  :disabled="invoiceDownloading"
                  @click="handleDownloadInvoice(order.order_no, order.invoice_info?.file_name)"
                >
                  <Download class="w-3.5 h-3.5" :stroke-width="2" />
                  {{ invoiceDownloading ? t('invoice.downloading') : t('invoice.downloadFile') }}
                </Button>
              </div>
            </div>
            <div v-if="hasAmount(order.wallet_paid_amount)" class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountWalletPaid') }}</div>
              <div class="text-foreground tabular-nums mt-1">{{ formatMoney(order.wallet_paid_amount,
                order.currency) }}</div>
            </div>
            <div v-if="hasAmount(order.online_paid_amount)" class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountOnlinePaid') }}</div>
              <div class="text-foreground tabular-nums mt-1">{{ formatMoney(order.online_paid_amount,
                order.currency) }}</div>
            </div>
            <div v-if="hasAmount(order.refunded_amount)" class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountRefunded') }}</div>
              <div class="text-foreground tabular-nums mt-1">{{ formatMoney(order.refunded_amount,
                order.currency) }}</div>
            </div>
            <div v-if="hasDiscountAmount(order.member_discount_amount)" class="border border-amber-200 bg-amber-50/50 dark:border-amber-800 dark:bg-amber-950/30 rounded-xl p-4">
              <div class="text-xs text-amber-700 dark:text-amber-400">{{ t('orderDetail.amountMemberDiscount') }}</div>
              <div class="text-amber-700 dark:text-amber-400 tabular-nums mt-1">{{ formatDiscountMoney(order.member_discount_amount,
                order.currency) }}</div>
            </div>
            <div v-if="hasDiscountAmount(order.wholesale_discount_amount)" class="border border-emerald-200 bg-emerald-50/50 dark:border-emerald-800 dark:bg-emerald-950/30 rounded-xl p-4">
              <div class="text-xs text-emerald-700 dark:text-emerald-400">{{ t('orderDetail.amountWholesaleDiscount') }}</div>
              <div class="text-emerald-700 dark:text-emerald-400 tabular-nums mt-1">{{ formatDiscountMoney(order.wholesale_discount_amount,
                order.currency) }}</div>
            </div>
          </div>
        </div>

        <div v-if="showRefundRecordsCard" class="theme-float rounded-[22px] bg-card p-5 md:p-6">
          <h2 class="mb-4 text-[17px] font-bold">{{ t('orderDetail.refundRecordsTitle') }}</h2>
          <div v-if="refundRecords.length > 0" class="overflow-x-auto rounded-xl border">
            <Table>
              <TableHeader>
                <TableRow class="bg-muted/50">
                  <TableHead class="px-4">{{ t('orderDetail.refundRecordTime') }}</TableHead>
                  <TableHead class="px-4">{{ t('orderDetail.refundRecordAmount') }}</TableHead>
                  <TableHead class="px-4">{{ t('orderDetail.refundRecordReason') }}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                <TableRow
                  v-for="(record, idx) in refundRecords"
                  :key="`refund-record-row-${idx}`"
                >
                  <TableCell class="px-4 text-xs text-muted-foreground whitespace-nowrap">{{ formatDate(record.created_at) }}</TableCell>
                  <TableCell class="px-4 tabular-nums text-sm text-foreground whitespace-nowrap">{{ formatMoney(record.amount, record.currency || order.currency) }}</TableCell>
                  <TableCell class="px-4 text-xs text-muted-foreground whitespace-pre-wrap break-words">{{ refundReasonText(record.remark) }}</TableCell>
                </TableRow>
              </TableBody>
            </Table>
          </div>
          <div v-else class="text-sm text-muted-foreground">{{ t('orderDetail.refundRecordsEmpty') }}</div>
        </div>

        <div v-if="showTimeCard" class="theme-float rounded-[22px] bg-card p-5 md:p-6">
          <h2 class="mb-4 text-[17px] font-bold">{{ t('orderDetail.timeTitle') }}</h2>
          <div class="grid grid-cols-1 md:grid-cols-3 gap-4 text-sm">
            <div class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.createdAtLabel') }}</div>
              <div class="text-foreground mt-1">{{ formatDate(order.created_at) }}</div>
            </div>
            <div v-if="order.paid_at" class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.paidAtLabel') }}</div>
              <div class="text-foreground mt-1">{{ formatDate(order.paid_at) }}</div>
            </div>
            <div v-if="order.expires_at" class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.expiresAtLabel') }}</div>
              <div class="text-foreground mt-1">{{ formatDate(order.expires_at) }}</div>
            </div>
            <div v-if="order.canceled_at" class="rounded-2xl bg-secondary/60 p-4">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.canceledAtLabel') }}</div>
              <div class="text-foreground mt-1">{{ formatDate(order.canceled_at) }}</div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { Download } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import OrderDetailOverview from '../components/OrderDetailOverview.vue'
import { Button } from '@/components/ui/button'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import EmptyState from '../components/EmptyState.vue'
import BreadcrumbNav from '../components/BreadcrumbNav.vue'
import { useOrderDetail } from '../composables/useOrderDetail'
import DirectOrderAuthorization from '../components/DirectOrderAuthorization.vue'
import DirectOrderStatus from '../components/DirectOrderStatus.vue'
import HostedRechargePanel from '../components/HostedRechargePanel.vue'

const { t } = useI18n()

const {
  adminAssist, loading, order, orderOffline, orderLoadFailed, debouncedLoadOrder, cancelOrder,
  formatDate, formatMoney, formatDiscountMoney, hasDiscountAmount, hasAmount,
  refundReasonText, showRefundRecordsCard, refundRecords, showTimeCard,
  invoiceDownloading, handleDownloadInvoice,
  fulfillmentDownloading, handleDownloadFulfillment,
  directOrderNo, directStatus, directStatusUnavailable, refreshDirectStatus,
  hostedRechargeOrderNo, hostedRechargeStatus, hostedRechargeUnavailable, refreshHostedRechargeStatus,
} = useOrderDetail()
</script>
