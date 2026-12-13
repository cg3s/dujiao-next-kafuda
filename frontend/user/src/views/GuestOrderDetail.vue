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
        <OrderDetailOverview :order="order" :downloading="fulfillmentDownloading" @download="handleDownloadFulfillment">
          <template #actions>
            <Button v-if="order.status === 'pending_payment'" as-child size="sm" class="rounded-full bg-foreground font-semibold text-background hover:bg-foreground/85">
              <router-link :to="`/pay?guest=1&order_no=${order.order_no}`">{{ t('orders.payNow') }}</router-link>
            </Button>
          </template>
          <template #progress>
            <DirectOrderStatus v-if="directOrderNo" :status="directStatus" :unavailable="directStatusUnavailable" :format-date="formatDate" />
            <DirectOrderAuthorization
              v-if="directOrderNo"
              :key="directOrderNo"
              :order-no="directOrderNo"
              :guest-auth="auth"
              :available="directStatus?.stage === 'waiting_session' && !directStatusUnavailable"
              @submitted="refreshDirectStatus"
            />
            <HostedRechargePanel
              hide-order-no
              v-if="hostedRechargeOrderNo"
              :key="`hosted-${hostedRechargeOrderNo}`"
              :order-no="hostedRechargeOrderNo"
              :guest-auth="auth"
              :status="hostedRechargeStatus"
              :unavailable="hostedRechargeUnavailable"
              :format-date="formatDate"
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
              <div v-if="order.invoice_status === 'issued' && order.invoice_info?.has_file" class="mt-2.5">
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
import { Alert, AlertDescription } from '@/components/ui/alert'
import OrderDetailOverview from '../components/OrderDetailOverview.vue'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import DirectOrderAuthorization from '../components/DirectOrderAuthorization.vue'
import DirectOrderStatus from '../components/DirectOrderStatus.vue'
import HostedRechargePanel from '../components/HostedRechargePanel.vue'
import { useGuestOrderDetail } from '../composables/useGuestOrderDetail'

const { t } = useI18n()

const {
  order, directOrderNo, directStatus, directStatusUnavailable, refreshDirectStatus,
  hostedRechargeOrderNo, hostedRechargeStatus, hostedRechargeUnavailable, refreshHostedRechargeStatus,
  authError, auth, viewState, handleAuthSubmit, clearAuth,
  fulfillmentDownloading, handleDownloadFulfillment,
  invoiceDownloading, handleDownloadInvoice,
  formatDate, formatMoney, formatDiscountMoney, hasDiscountAmount,
  refundReasonText, showRefundRecordsCard, refundRecords, showTimeCard,
} = useGuestOrderDetail()
</script>
