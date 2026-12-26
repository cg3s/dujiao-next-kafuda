<template>
  <div class="min-h-screen pb-16 pt-[88px] text-foreground">
    <div class="mx-auto w-full max-w-[1240px] px-4 sm:px-6">
      <BreadcrumbNav
        class="mb-5"
        :items="[
          { label: t('nav.home'), to: '/' },
          { label: t('orders.title'), to: '/me/orders' },
          { label: t('orderDetail.title') },
        ]"
      />

      <div class="mb-6 border-b pb-5">
        <h1 class="text-[26px] font-bold tracking-[-0.025em] md:text-[30px]">{{ t(paymentSucceeded ? 'payment.successTitle' : 'orderDetail.title') }}</h1>
        <p class="mt-1 text-sm text-muted-foreground">{{ t('orderDetail.subtitle') }}</p>
      </div>

      <!-- 骨架屏 -->
      <div v-if="loading" class="space-y-5">
        <div class="atelier-card space-y-4 rounded-[16px] bg-card p-6">
          <div class="flex flex-col justify-between gap-4 md:flex-row md:items-center">
            <div class="space-y-2">
              <div class="h-3 w-20 rounded theme-skeleton"></div>
              <div class="h-5 w-56 rounded theme-skeleton"></div>
            </div>
            <div class="h-7 w-24 rounded-full theme-skeleton"></div>
          </div>
          <div class="grid grid-cols-2 gap-4 border-t pt-4 md:grid-cols-4">
            <div v-for="i in 4" :key="i" class="space-y-2">
              <div class="h-3 w-16 rounded theme-skeleton"></div>
              <div class="h-4 w-24 rounded theme-skeleton"></div>
            </div>
          </div>
        </div>
      </div>

      <EmptyState
        v-else-if="!order"
        icon="alert"
        :title="t('orderDetail.notFound')"
        :action-label="t('errorBoundary.retry')"
        @action="debouncedLoadOrder()"
      />

      <div v-else class="space-y-5">
        <div
          v-if="adminAssist"
          role="status"
          class="rounded-[14px] border border-amber-300/70 bg-amber-50/80 px-4 py-3 text-sm font-medium text-amber-900 dark:border-amber-700/60 dark:bg-amber-950/30 dark:text-amber-200"
        >
          {{ t('orderDetail.adminAssistBanner') }}
        </div>
        <GroupOrderCard v-if="paymentSucceeded" :order="order" />
        <!-- 订单总览头卡 -->
        <section class="atelier-card rounded-[16px] bg-card p-5 md:p-6">
          <div class="flex flex-col justify-between gap-4 md:flex-row md:items-center" :class="{ 'md:flex-wrap': priceAdjustment }">
            <div>
              <div class="text-xs text-muted-foreground">{{ t('orders.orderNo') }}</div>
              <div class="mt-1 font-mono text-sm font-semibold text-foreground">{{ order.order_no }}</div>
              <div class="mt-1.5 text-xs text-muted-foreground">
                {{ t('orderDetail.createdAtLabel') }}：<span class="font-mono">{{ formatDate(order.created_at) }}</span>
              </div>
            </div>

            <OrderUpgradeAmounts v-if="priceAdjustment" :key="order.order_no" :order="order" :adjustment="priceAdjustment" />
            <div v-else class="flex flex-col items-start gap-1 md:items-end">
              <div class="text-xs text-muted-foreground">{{ t('orderDetail.amountTotal') }}</div>
              <div class="text-2xl font-bold leading-none tracking-[-0.025em] tabular-nums text-foreground">
                {{ formatMoney(order.total_amount, order.currency) }}
              </div>
            </div>

            <div class="flex flex-wrap items-center gap-2.5">
              <GroupOrderBadge :role="order.group_buy_role || (order.group_buy ? 'member' : '')" />
              <Badge :variant="statusVariant(order.status)" size="sm">
                {{ order.payment_review_pending ? t('payment.reviewPending') : statusLabel(order.status) }}
              </Badge>
              <OrderInvoiceDownload :order="order" :downloading="invoiceDownloading" :admin-assist="adminAssist"
                @download="handleDownloadInvoice" />
              <Button
                v-if="standardPaymentActions && adminAssist"
                type="button"
                size="sm"
                class="rounded-[10px] bg-primary px-4 font-semibold text-primary-foreground hover:bg-primary/90"
                @click="notifyAdminReadOnly"
              >
                {{ t('orderDetail.payNow') }}
              </Button>
              <Button
                v-else-if="standardPaymentActions"
                as-child
                size="sm"
                class="rounded-[10px] bg-primary px-4 font-semibold text-primary-foreground hover:bg-primary/90"
              >
                <RouterLink :to="`/pay?order_no=${order.order_no}`">{{ t('orderDetail.payNow') }}</RouterLink>
              </Button>
              <Button v-if="standardPaymentActions" variant="destructive" size="sm" class="rounded-[10px] px-4" @click="cancelOrder">
                {{ t('orderDetail.cancel') }}
              </Button>
            </div>
          </div>
          <OrderPaymentNotice v-if="paymentWindow" :payment="paymentWindow" :admin-assist="adminAssist" class="mt-4" />
          <div class="mt-4 empty:hidden">
            <OrderTicketAction ref="ticketAction" :key="order.order_no" :order="order" :admin-assist="adminAssist" :assist-data="order.assist_preview?.tickets" />
            <OrderRefundAction :key="'refund-' + order.order_no" :order="order" :admin-assist="adminAssist" :assist-data="order.assist_preview?.self_refund" />
          </div>
        </section>

        <OrderInvoicePanel :order="order" :admin-assist="adminAssist" class="mb-[18px]" @refresh="debouncedLoadOrder()" />
        <GroupOrderCard v-if="!paymentSucceeded" :order="order" :admin-assist="adminAssist" :assist-data="order.assist_preview?.group_buy" />
        <component :is="deliveryPanel"
          v-if="rechargePanel"
          :key="rechargePanel.mode + '-' + rechargePanel.orderNo"
          v-bind="rechargePanel"
          class="mb-[18px]"
          :tier="panelTier"
          :chatgpt-billing="chatGPTBilling"
          :format-date="formatDate"
        />

        <OrderReviews :order="order" :admin-assist="adminAssist" :assist-data="order.assist_preview?.reviews"
          :support="ticketAction?.available ? ticketAction.start : undefined" />

        <AtelierOrderBody
          :order="order"
          show-wallet-fields
          :status-label="statusLabel"
          :status-variant="statusVariant"
          :fulfillment-type-label-text="fulfillmentTypeLabelText"
          :fulfillment-status-label-text="fulfillmentStatusLabelText"
          :format-date="formatDate"
          :get-localized-text="getLocalizedText"
          :format-money="formatMoney"
          :format-discount-money="formatDiscountMoney"
          :has-discount-amount="hasDiscountAmount"
          :has-amount="hasAmount"
          :refund-reason-text="refundReasonText"
          :show-refund-records-card="showRefundRecordsCard"
          :refund-records="refundRecords"
          :show-time-card="showTimeCard"
          :order-item-image="orderItemImage"
          :order-item-sku-text="orderItemSkuText"
          :manual-submission-rows="manualSubmissionRows"
          :has-item-discount="hasItemDiscount"
          :format-item-discount-total="formatItemDiscountTotal"
          :format-item-paid-amount="formatItemPaidAmount"
          :resolved-child-status="resolvedChildStatus"
          :fulfillment-delivery-lines="fulfillmentDeliveryLines"
          :instruction-blocks="instructionBlocks"
          :is-fulfillment-truncated="isFulfillmentTruncated"
          :fulfillment-copied="fulfillmentCopied"
          :fulfillment-downloading="fulfillmentDownloading"
          @copy-fulfillment="handleCopyFulfillment"
          @download-fulfillment="handleDownloadFulfillment"
        />
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { useTemplateRef } from 'vue'
import GroupOrderCard from '@/components/groupBuy/GroupOrderCard.vue'
import GroupOrderBadge from '@/components/groupBuy/GroupOrderBadge.vue'
import OrderReviews from '@/components/review/OrderReviews.vue'
import OrderRefundAction from '@/components/OrderRefundAction.vue'
import OrderPaymentNotice from '@/components/OrderPaymentNotice.vue'
import OrderUpgradeAmounts from '@/components/OrderUpgradeAmounts.vue'
import OrderTicketAction from '@/components/ticket/OrderTicketAction.vue'
import { useI18n } from 'vue-i18n'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import OrderInvoicePanel from '@/components/OrderInvoicePanel.vue'
import OrderInvoiceDownload from '../../components/OrderInvoiceDownload.vue'
import EmptyState from '../../components/EmptyState.vue'
import BreadcrumbNav from '../../components/BreadcrumbNav.vue'
import AtelierOrderBody from './components/AtelierOrderBody.vue'
import { useOrderDetail } from '../../composables/useOrderDetail'
import { toast } from '../../composables/useToast'


const { t } = useI18n()
const ticketAction = useTemplateRef<InstanceType<typeof OrderTicketAction>>('ticketAction')
const notifyAdminReadOnly = () => toast.info(t('orderDetail.adminAssistReadOnly'))

const {
  paymentWindow, standardPaymentActions,
  invoiceDownloading, handleDownloadInvoice,
  adminAssist, paymentSucceeded,
  rechargePanel, deliveryPanel, panelTier, chatGPTBilling, priceAdjustment,
  loading, order, debouncedLoadOrder, cancelOrder,
  statusLabel, statusVariant, fulfillmentTypeLabelText, fulfillmentStatusLabelText,
  formatDate, getLocalizedText, formatMoney, formatDiscountMoney, hasDiscountAmount, hasAmount,
  refundReasonText, showRefundRecordsCard, refundRecords, showTimeCard,
  orderItemImage, orderItemSkuText, manualSubmissionRows,
  hasItemDiscount, formatItemDiscountTotal, formatItemPaidAmount, resolvedChildStatus,
  fulfillmentDeliveryLines, instructionBlocks, isFulfillmentTruncated,
  fulfillmentCopied, handleCopyFulfillment, fulfillmentDownloading, handleDownloadFulfillment,
} = useOrderDetail()
</script>
