<template>
  <div class="min-h-screen bg-background text-foreground pt-24 pb-16">
    <div class="container mx-auto px-4">
      <div class="mb-8 flex items-center justify-between">
        <div>
          <h1 class="mb-1 text-[28px] font-bold tracking-tight">{{ t('guestOrderDetail.title') }}</h1>
          <p class="text-muted-foreground text-sm">{{ t('guestOrderDetail.subtitle') }}</p>
        </div>
        <Button as-child variant="link" class="h-auto p-0 text-sm font-normal text-muted-foreground hover:text-foreground">
          <router-link to="/guest/orders">{{ t('guestOrderDetail.backSearch') }}</router-link>
        </Button>
      </div>

      <div v-if="viewState === 'auth'"
        class="theme-float rounded-[22px] bg-card p-5 md:p-6 mb-6">
        <h2 class="text-lg font-bold mb-2">{{ t('guestOrderDetail.authTitle') }}</h2>
        <p class="text-xs text-muted-foreground mb-4">{{ t('guestOrderDetail.authHint') }}</p>
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <Input v-model="auth.email" type="email" class="h-11" :placeholder="t('guestOrders.emailPlaceholder')" />
          <Input v-model="auth.order_password" type="password" class="h-11" :placeholder="t('guestOrders.passwordPlaceholder')" />
        </div>
        <Alert v-if="authError" variant="destructive" class="mt-4">
          <AlertDescription>{{ authError }}</AlertDescription>
        </Alert>
        <div class="mt-4 flex items-center gap-3">
          <Button class="font-bold" @click="handleAuthSubmit">
            {{ t('guestOrderDetail.authSubmit') }}
          </Button>
          <Button type="button" variant="link" class="h-auto p-0 text-xs font-normal text-muted-foreground hover:text-foreground" @click="clearAuth">
            {{ t('guestOrderDetail.authClear') }}
          </Button>
        </div>
      </div>

      <div v-else-if="viewState === 'loading'"
        class="theme-skeleton h-40 rounded-[22px]">
      </div>

      <div v-else-if="viewState === 'empty'"
        class="theme-float rounded-[22px] bg-card p-12 text-center">
        <p class="text-muted-foreground">{{ t('guestOrderDetail.notFound') }}</p>
      </div>

      <div v-else-if="viewState === 'detail' && order" class="space-y-6">
        <OrderDetailOverview :key="order.order_no" :order="order" :downloading="fulfillmentDownloading"
          :invoice-downloading="invoiceDownloading" :price-adjustment="priceAdjustment"
          @download="handleDownloadFulfillment" guest @download-invoice="handleDownloadInvoice" @refresh-invoice="debouncedLoadOrder()">
          <template #actions>
            <OrderPaymentNotice v-if="paymentWindow" :payment="paymentWindow" guest />
            <Button v-if="standardPaymentActions" as-child size="sm" class="rounded-full bg-foreground font-semibold text-background hover:bg-foreground/85">
              <router-link :to="`/pay?guest=1&order_no=${order.order_no}`">{{ t('orders.payNow') }}</router-link>
            </Button>
            <OrderTicketAction ref="ticketAction" :key="order.order_no" :order="order" :guest-auth="auth" />
            <OrderRefundAction :guest-auth="auth" :key="'refund-' + order.order_no" :order="order" />
          </template>
          <template #progress>
            <component :is="deliveryPanel"
              v-if="rechargePanel"
              :key="rechargePanel.mode + '-' + rechargePanel.orderNo"
              v-bind="rechargePanel"
              hide-order-no
              :tier="panelTier"
              :chatgpt-billing="chatGPTBilling"
              :format-date="formatDate"
            />
          </template>
        </OrderDetailOverview>
        <GuestOrderClaim :key="order.order_no" :order="order" :guest-auth="auth" />
        <OrderReviews :order="order" :guest-auth="auth"
          :support="ticketAction?.available ? ticketAction.start : undefined" />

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
import GuestOrderClaim from '@/components/GuestOrderClaim.vue'
import OrderReviews from '@/components/review/OrderReviews.vue'
import OrderRefundAction from '@/components/OrderRefundAction.vue'
import OrderPaymentNotice from '@/components/OrderPaymentNotice.vue'
import OrderTicketAction from '@/components/ticket/OrderTicketAction.vue'
import { useI18n } from 'vue-i18n'
import { Alert, AlertDescription } from '@/components/ui/alert'
import OrderDetailOverview from '../components/OrderDetailOverview.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { useGuestOrderDetail } from '../composables/useGuestOrderDetail'

const { t } = useI18n()
const ticketAction = useTemplateRef<InstanceType<typeof OrderTicketAction>>('ticketAction')

const {
  paymentWindow, standardPaymentActions,
  order, rechargePanel, deliveryPanel, priceAdjustment, panelTier, chatGPTBilling,
  authError, auth, viewState, handleAuthSubmit, clearAuth,
  fulfillmentDownloading, handleDownloadFulfillment,
  invoiceDownloading, handleDownloadInvoice, debouncedLoadOrder,
  formatDate, formatMoney, refundReasonText, showRefundRecordsCard, refundRecords,
} = useGuestOrderDetail()
</script>
