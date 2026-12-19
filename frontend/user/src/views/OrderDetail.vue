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
        <OrderDetailOverview :key="order.order_no" :order="order" :downloading="fulfillmentDownloading"
          :invoice-downloading="invoiceDownloading" :admin-assist="adminAssist"
          @download="handleDownloadFulfillment" @download-invoice="handleDownloadInvoice">
          <template #actions>
            <Button v-if="!adminAssist && order.status === 'pending_payment' && !order.payment_review_pending" as-child size="sm" class="rounded-full bg-foreground font-semibold text-background hover:bg-foreground/85">
              <router-link :to="`/pay?order_no=${order.order_no}`">{{ t('orderDetail.payNow') }}</router-link>
            </Button>
            <Button v-if="!adminAssist && order.status === 'pending_payment' && !order.payment_review_pending" variant="destructive" size="sm" @click="cancelOrder">
              {{ t('orderDetail.cancel') }}
            </Button>
            <OrderTicketAction ref="ticketAction" v-if="!adminAssist" :key="order.order_no" :order="order" />
            <OrderRefundAction v-if="!adminAssist" :key="'refund-' + order.order_no" :order="order" />
          </template>
          <template #progress>
            <DirectOrderStatus v-if="directOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'" :chatgpt-billing="chatGPTBilling" :status="directStatus" :unavailable="directStatusUnavailable" :format-date="formatDate" />
            <DirectOrderAuthorization v-if="directOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'" :key="directOrderNo" :order-no="directOrderNo" :admin-assist="adminAssist"
              :available="directStatus?.stage === 'waiting_session' && !directStatusUnavailable" @submitted="refreshDirectStatus" />
            <HostedRechargePanel
              hide-order-no
              v-if="hostedRechargeOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'"
              :key="`hosted-${hostedRechargeOrderNo}`"
              :order-no="hostedRechargeOrderNo"
              :tier="hostedTier"
              :chatgpt-billing="chatGPTBilling"
              :status="hostedRechargeStatus"
              :unavailable="hostedRechargeUnavailable"
              :format-date="formatDate"
              :admin-assist="adminAssist"
              @refresh="refreshHostedRechargeStatus"
            />
          </template>
        </OrderDetailOverview>
        <GroupOrderCard v-if="!adminAssist" :order="order" />
        <OrderReviews v-if="!adminAssist" :order="order"
          :support="ticketAction?.available ? ticketAction.start : undefined" />
        <slot v-if="!adminAssist" name="order-reward" :order="order" />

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
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useTemplateRef } from 'vue'
import GroupOrderCard from '@/components/groupBuy/GroupOrderCard.vue'
import OrderReviews from '@/components/review/OrderReviews.vue'
import OrderRefundAction from '@/components/OrderRefundAction.vue'
import OrderTicketAction from '@/components/ticket/OrderTicketAction.vue'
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
const ticketAction = useTemplateRef<InstanceType<typeof OrderTicketAction>>('ticketAction')

const {
  adminAssist, loading, order, orderOffline, orderLoadFailed, debouncedLoadOrder, cancelOrder,
  formatDate, formatMoney, refundReasonText, showRefundRecordsCard, refundRecords,
  invoiceDownloading, handleDownloadInvoice,
  fulfillmentDownloading, handleDownloadFulfillment,
  directOrderNo, directStatus, directStatusUnavailable, refreshDirectStatus,
  hostedTier, chatGPTBilling, hostedRechargeOrderNo, hostedRechargeStatus, hostedRechargeUnavailable, refreshHostedRechargeStatus,
} = useOrderDetail()
</script>
