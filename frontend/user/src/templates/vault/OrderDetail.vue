<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-8">
    <nav class="my-3.5 mt-[18px] flex flex-wrap items-center gap-2 text-[13px] text-muted-foreground">
      <RouterLink to="/" class="hover:text-primary">{{ t('nav.home') }}</RouterLink>
      <span class="text-hairline-strong">/</span>
      <RouterLink to="/me/orders" class="hover:text-primary">{{ t('orders.title') }}</RouterLink>
      <span class="text-hairline-strong">/</span>
      <span class="font-semibold text-foreground">{{ t('orderDetail.title') }}</span>
    </nav>

    <header class="mb-[18px]">
      <h1 class="mb-1.5 text-3xl font-extrabold">{{ t('orderDetail.title') }}</h1>
      <p class="text-muted-foreground">{{ t('orderDetail.subtitle') }}</p>
    </header>

    <!-- Loading -->
    <div v-if="loading" class="rounded-xl border bg-card p-[22px]">
      <div class="mb-4 h-5 w-[35%] rounded bg-secondary"></div>
      <div class="h-[200px] rounded-md bg-secondary"></div>
    </div>

    <!-- 加载失败 -->
    <div v-else-if="!order" class="my-6 flex flex-col items-center gap-3 rounded-xl border border-dashed py-16 text-center text-muted-foreground">
      <AlertCircle class="h-10 w-10 opacity-60" />
      <p>{{ t(orderOffline ? 'orderDetail.offline' : orderLoadFailed ? 'orderDetail.loadFailed' : 'orderDetail.notFound') }}</p>
      <Button v-if="!orderOffline" class="mt-2 rounded-full" size="sm" @click="debouncedLoadOrder()">{{ t('errorBoundary.retry') }}</Button>
    </div>

    <template v-else>
      <div
        v-if="adminAssist"
        role="status"
        class="mb-[18px] rounded-xl border border-amber-300/70 bg-amber-50/80 px-4 py-3 text-sm font-medium text-amber-900 dark:border-amber-700/60 dark:bg-amber-950/30 dark:text-amber-200"
      >
        {{ t('orderDetail.adminAssistBanner') }}
      </div>
      <div class="mb-[18px] flex flex-wrap items-start justify-between gap-[18px] rounded-xl border bg-card p-[22px]">
        <div>
          <div class="text-[11px] uppercase tracking-[0.06em] text-muted-foreground">{{ t('orders.orderNo') }}</div>
          <div class="mt-1 font-bold">{{ order.order_no }}</div>
          <div class="mt-1.5 text-[13px] text-muted-foreground">{{ t('orderDetail.createdAtLabel') }}：{{ formatDate(order.created_at) }}</div>
        </div>
        <div>
          <div class="text-[11px] uppercase tracking-[0.06em] text-muted-foreground">{{ t('orderDetail.amountTotal') }}</div>
          <div class="mt-1 text-2xl font-extrabold tabular-nums">{{ formatMoney(order.total_amount, order.currency) }}</div>
        </div>
        <div class="flex flex-wrap items-center gap-2.5">
          <Badge :variant="statusVariant(order.status)" class="rounded-full">{{ order.payment_review_pending ? t('payment.reviewPending') : statusLabel(order.status) }}</Badge>
          <OrderInvoiceDownload :order="order" :downloading="invoiceDownloading" :admin-assist="adminAssist"
            @download="handleDownloadInvoice" />
          <Button v-if="!adminAssist && order.status === 'pending_payment' && !order.payment_review_pending" as-child size="sm" class="rounded-full">
            <RouterLink :to="`/pay?order_no=${order.order_no}`">{{ t('orderDetail.payNow') }}</RouterLink>
          </Button>
          <Button v-if="!adminAssist && order.status === 'pending_payment' && !order.payment_review_pending" type="button" variant="outline" size="sm" class="rounded-full border-destructive text-destructive hover:bg-destructive/10" @click="cancelOrder">{{ t('orderDetail.cancel') }}</Button>
        </div>
        <OrderTicketAction ref="ticketAction" v-if="!adminAssist" :key="order.order_no" :order="order" />
        <OrderRefundAction v-if="!adminAssist" :key="'refund-' + order.order_no" :order="order" />
      </div>

      <DirectOrderStatus v-if="directOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'" class="mb-[18px]" :chatgpt-billing="chatGPTBilling" :status="directStatus" :unavailable="directStatusUnavailable" :format-date="formatDate" />
      <DirectOrderAuthorization v-if="directOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'" :key="directOrderNo" class="mb-[18px]" :order-no="directOrderNo" :admin-assist="adminAssist"
        :available="directStatus?.stage === 'waiting_session' && !directStatusUnavailable" @submitted="refreshDirectStatus" />
      <HostedRechargePanel
        v-if="hostedRechargeOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'"
        :key="`hosted-${hostedRechargeOrderNo}`"
        class="mb-[18px]"
        :order-no="hostedRechargeOrderNo"
        :tier="hostedTier"
        :chatgpt-billing="chatGPTBilling"
        :status="hostedRechargeStatus"
        :unavailable="hostedRechargeUnavailable"
        :format-date="formatDate"
        :admin-assist="adminAssist"
        @refresh="refreshHostedRechargeStatus"
      />

      <GroupOrderCard v-if="!adminAssist" :order="order" class="mb-[18px]" />
      <OrderReviews v-if="!adminAssist" :order="order" class="mb-[18px]"
        :support="ticketAction?.available ? ticketAction.start : undefined" />

      <VaultOrderBody
        :order="order"
        variant="user"
        :fulfillment-downloading="fulfillmentDownloading"
        @download="handleDownloadFulfillment"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { useTemplateRef } from 'vue'
import GroupOrderCard from '@/components/groupBuy/GroupOrderCard.vue'
import OrderReviews from '@/components/review/OrderReviews.vue'
import OrderRefundAction from '@/components/OrderRefundAction.vue'
import OrderTicketAction from '@/components/ticket/OrderTicketAction.vue'
import { useI18n } from 'vue-i18n'
import { AlertCircle } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import OrderInvoiceDownload from '../../components/OrderInvoiceDownload.vue'
import VaultOrderBody from './components/VaultOrderBody.vue'
import { useOrderDetail } from '../../composables/useOrderDetail'
import DirectOrderStatus from '../../components/DirectOrderStatus.vue'
import DirectOrderAuthorization from '../../components/DirectOrderAuthorization.vue'
import HostedRechargePanel from '../../components/HostedRechargePanel.vue'

const { t } = useI18n()
const ticketAction = useTemplateRef<InstanceType<typeof OrderTicketAction>>('ticketAction')

const {
  invoiceDownloading, handleDownloadInvoice,
  adminAssist, loading, order, orderOffline, orderLoadFailed, debouncedLoadOrder, cancelOrder, fulfillmentDownloading, handleDownloadFulfillment,
  statusLabel, statusVariant, formatDate, formatMoney,
  directOrderNo, directStatus, directStatusUnavailable, refreshDirectStatus,
  hostedTier, chatGPTBilling, hostedRechargeOrderNo, hostedRechargeStatus, hostedRechargeUnavailable, refreshHostedRechargeStatus,
} = useOrderDetail()
</script>
