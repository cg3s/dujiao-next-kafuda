<template>
  <div class="mx-auto w-full max-w-[1180px] px-6 pb-8">
    <div class="my-5 flex items-start justify-between gap-4">
      <div>
        <h1 class="mb-1.5 text-3xl font-extrabold">{{ t('guestOrderDetail.title') }}</h1>
        <p class="text-muted-foreground">{{ t('guestOrderDetail.subtitle') }}</p>
      </div>
      <RouterLink class="text-[13px] font-semibold text-muted-foreground transition-colors hover:text-primary" to="/guest/orders">{{ t('guestOrderDetail.backSearch') }}</RouterLink>
    </div>

    <!-- 游客验证 -->
    <div v-if="viewState === 'auth'" class="mb-[18px] rounded-xl border bg-card p-[22px]">
      <h2 class="mb-1.5 text-lg font-bold">{{ t('guestOrderDetail.authTitle') }}</h2>
      <p class="mb-3.5 text-[13px] text-muted-foreground">{{ t('guestOrderDetail.authHint') }}</p>
      <div class="grid gap-3 sm:grid-cols-2">
        <Input v-model="auth.email" type="email" class="h-11" :placeholder="t('guestOrders.emailPlaceholder')" />
        <Input v-model="auth.order_password" type="password" class="h-11" :placeholder="t('guestOrders.passwordPlaceholder')" />
      </div>
      <div v-if="authError" class="mt-3.5 rounded-sm bg-destructive/10 px-3 py-2.5 text-[13px] font-semibold text-destructive">{{ authError }}</div>
      <div class="mt-3.5 flex flex-wrap gap-3">
        <Button type="button" size="sm" class="rounded-full" @click="handleAuthSubmit">{{ t('guestOrderDetail.authSubmit') }}</Button>
        <Button type="button" variant="ghost" size="sm" class="rounded-full" @click="clearAuth">{{ t('guestOrderDetail.authClear') }}</Button>
      </div>
    </div>

    <!-- Loading -->
    <div v-if="viewState === 'loading'" class="rounded-xl border bg-card p-[22px]">
      <div class="mb-4 h-5 w-[35%] rounded bg-secondary"></div>
      <div class="h-[200px] rounded-md bg-secondary"></div>
    </div>

    <!-- 不存在 -->
    <div v-else-if="viewState === 'empty'" class="my-6 flex flex-col items-center gap-3 rounded-xl border border-dashed py-16 text-center text-muted-foreground">
      <AlertCircle class="h-10 w-10 opacity-60" />
      <p>{{ t('guestOrderDetail.notFound') }}</p>
    </div>

    <template v-else-if="viewState === 'detail' && order">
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
          <OrderInvoiceDownload :order="order" :downloading="invoiceDownloading"
            @download="handleDownloadInvoice" />
          <Button v-if="order.status === 'pending_payment' && !order.payment_review_pending" as-child size="sm" class="rounded-full">
            <RouterLink :to="`/pay?guest=1&order_no=${order.order_no}`">{{ t('orders.payNow') }}</RouterLink>
          </Button>
        </div>
        <OrderTicketAction ref="ticketAction" :key="order.order_no" :order="order" :guest-auth="auth" />
        <OrderRefundAction :guest-auth="auth" :key="'refund-' + order.order_no" :order="order" />
      </div>

      <DirectOrderStatus v-if="directOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'" class="mb-[18px]" :chatgpt-billing="chatGPTBilling" :status="directStatus" :unavailable="directStatusUnavailable" :format-date="formatDate" />
      <DirectOrderAuthorization
        v-if="directOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'"
        :key="directOrderNo"
        class="mb-[18px]"
        :order-no="directOrderNo"
        :guest-auth="auth"
        :available="directStatus?.stage === 'waiting_session' && !directStatusUnavailable"
        @submitted="refreshDirectStatus"
      />
      <HostedRechargePanel
        v-if="hostedRechargeOrderNo && order.status !== 'refund_pending' && order.status !== 'refunded'"
        :key="`hosted-${hostedRechargeOrderNo}`"
        class="mb-[18px]"
        :order-no="hostedRechargeOrderNo"
        :tier="hostedTier"
        :chatgpt-billing="chatGPTBilling"
        :guest-auth="auth"
        :status="hostedRechargeStatus"
        :unavailable="hostedRechargeUnavailable"
        :format-date="formatDate"
        @refresh="refreshHostedRechargeStatus"
      />

      <OrderReviews :order="order" :guest-auth="auth" class="mb-[18px]"
        :support="ticketAction?.available ? ticketAction.start : undefined" />

      <VaultOrderBody
        :order="order"
        variant="guest"
        :fulfillment-downloading="fulfillmentDownloading"
        @download="handleDownloadFulfillment"
      />
    </template>
  </div>
</template>

<script setup lang="ts">
import { useTemplateRef } from 'vue'
import OrderReviews from '@/components/review/OrderReviews.vue'
import OrderRefundAction from '@/components/OrderRefundAction.vue'
import OrderTicketAction from '@/components/ticket/OrderTicketAction.vue'
import { useI18n } from 'vue-i18n'
import { AlertCircle } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import OrderInvoiceDownload from '../../components/OrderInvoiceDownload.vue'
import { Input } from '@/components/ui/input'
import DirectOrderAuthorization from '../../components/DirectOrderAuthorization.vue'
import DirectOrderStatus from '../../components/DirectOrderStatus.vue'
import HostedRechargePanel from '../../components/HostedRechargePanel.vue'
import VaultOrderBody from './components/VaultOrderBody.vue'
import { useGuestOrderDetail } from '../../composables/useGuestOrderDetail'

const { t } = useI18n()
const ticketAction = useTemplateRef<InstanceType<typeof OrderTicketAction>>('ticketAction')

const {
  invoiceDownloading, handleDownloadInvoice,
  order, directOrderNo, directStatus, directStatusUnavailable, refreshDirectStatus,
  hostedTier, chatGPTBilling, hostedRechargeOrderNo, hostedRechargeStatus, hostedRechargeUnavailable, refreshHostedRechargeStatus,
  authError, auth, viewState, handleAuthSubmit, clearAuth,
  fulfillmentDownloading, handleDownloadFulfillment,
  statusLabel, statusVariant, formatDate, formatMoney,
} = useGuestOrderDetail()
</script>
