<template>
  <section class="theme-float rounded-[22px] bg-card p-5 md:p-6">
    <div class="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
      <div class="flex min-w-0 flex-wrap items-center gap-x-2 text-xs text-muted-foreground">
        {{ t('orders.orderNo') }}
        <div class="flex min-w-0 items-center">
          <span class="break-all font-mono text-sm font-medium text-foreground">{{ order.order_no }}</span>
          <ResellerCopyButton
            :key="order.order_no"
            :value="order.order_no"
            :label="t('hostedRecharge.summary.copyOrderNo')"
            :title="t('hostedRecharge.summary.copyOrderNo')"
            :show-label="false"
          />
        </div>
      </div>
      <Badge :variant="statusVariant(order.status)" size="sm">{{ statusLabel(order.status) }}</Badge>
    </div>
    <div class="mt-3 flex flex-wrap items-center justify-between gap-3 border-t pt-4">
      <div v-if="summaryItem" class="flex min-w-0 items-center gap-3">
        <div v-if="orderItemImage(summaryItem)" class="size-11 shrink-0 overflow-hidden rounded-xl bg-secondary sm:size-12">
          <SmartImage :src="orderItemImage(summaryItem)" alt="" img-class="size-full object-contain" />
        </div>
        <div class="min-w-0">
          <div class="flex flex-wrap items-baseline gap-x-2 break-words text-lg font-semibold tracking-tight">
            <span>{{ getLocalizedText(summaryItem.title) }}</span>
            <span v-if="plan">{{ plan }}</span>
          </div>
          <div class="mt-1 flex flex-wrap gap-x-2 text-xs text-muted-foreground">
            <span>{{ fulfillmentTypeLabelText(summaryItem.fulfillment_type) }}</span>
            <span>× {{ summaryItem.quantity }}</span>
          </div>
        </div>
      </div>
      <div class="space-y-1">
        <div class="flex flex-wrap items-baseline gap-x-2">
          <span class="text-xs text-muted-foreground">{{ t(amountLabel) }}</span>
          <span class="text-lg font-bold tabular-nums">{{ formatMoney(order.total_amount, order.currency) }}</span>
        </div>
        <div v-if="hasDiscountAmount(order.refunded_amount)" class="text-xs font-medium text-amber-700 dark:text-amber-400">
          {{ t('orderDetail.amountRefunded') }} {{ formatMoney(order.refunded_amount, order.currency) }}
        </div>
      </div>
    </div>
    <div v-if="receipt.method || receipt.primaryTime || detailRows.length" class="mt-3 flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-xs text-muted-foreground">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span v-if="receipt.method">{{ t(receipt.method) }}</span>
        <span v-if="receipt.primaryTime">
          {{ t(receipt.primaryTime.label) }} <time :datetime="receipt.primaryTime.value">{{ formatDate(receipt.primaryTime.value) }}</time>
        </span>
      </div>
      <button v-if="detailRows.length" type="button" :aria-controls="detailsId" :aria-expanded="expanded"
        class="inline-flex min-h-8 items-center gap-1 rounded-lg font-medium text-foreground hover:underline"
        @click="expanded = !expanded">
        {{ t('orderDetail.breakdown') }}
        <ChevronDown class="size-3.5 motion-safe:transition-transform" :class="{ 'rotate-180': expanded }" aria-hidden="true" />
      </button>
    </div>
    <dl v-show="expanded && detailRows.length" :id="detailsId"
      class="mt-3 grid grid-cols-[fit-content(40%)_minmax(0,1fr)] items-baseline gap-x-3 gap-y-2 border-t border-border/80 pt-3.5 text-[13px] leading-5 sm:flex sm:flex-wrap sm:gap-x-10">
      <div v-for="row in detailRows" :key="row.label" class="contents sm:flex sm:min-w-0 sm:items-baseline sm:gap-x-2.5">
        <dt class="text-muted-foreground sm:shrink-0">{{ t(row.label) }}</dt>
        <dd class="min-w-0 font-medium tabular-nums wrap-anywhere" :class="{ 'text-emerald-700 dark:text-emerald-400': row.discount }">{{ row.value }}</dd>
      </div>
    </dl>
    <div class="mt-4 flex flex-wrap justify-end gap-3 empty:hidden">
      <slot name="actions" />
    </div>
  </section>

  <slot name="progress" />

  <section v-if="!summaryItem" class="theme-float rounded-[22px] bg-card p-5 md:p-6">
    <h2 class="mb-4 text-[17px] font-bold">
      {{ t(split ? 'orderDetail.childOrdersTitle' : 'orderDetail.productsTitle') }}
    </h2>
    <div class="space-y-4">
      <div v-for="group in groups" :key="group.child?.order_no || order.order_no"
        :class="{ 'rounded-2xl border p-4': split }">
        <div v-if="group.child" class="mb-4 flex flex-wrap items-center justify-between gap-3 border-b pb-3">
          <div class="min-w-0 space-y-1 text-sm text-muted-foreground">
            <div class="break-all">{{ t('orderDetail.childOrderNo') }} {{ group.child.order_no }}</div>
            <div class="text-xs">{{ t('orderDetail.childOrderAmount') }} {{ formatMoney(group.child.total_amount, group.currency) }}</div>
          </div>
          <Badge :variant="statusVariant(resolvedChildStatus(group.child))" size="sm">
            {{ statusLabel(resolvedChildStatus(group.child)) }}
          </Badge>
        </div>
        <div v-if="group.items.length" class="space-y-4">
          <div v-for="(item, index) in group.items" :key="index"
            class="flex flex-col gap-3 border-b pb-4 last:border-b-0 last:pb-0 sm:flex-row sm:justify-between sm:gap-4">
            <div class="flex min-w-0 items-start gap-3">
              <div class="h-14 w-14 shrink-0 overflow-hidden rounded-xl bg-secondary sm:h-16 sm:w-16">
                <SmartImage :src="orderItemImage(item)" :alt="getLocalizedText(item.title)" img-class="h-full w-full object-cover" />
              </div>
              <div class="min-w-0 space-y-1 text-xs text-muted-foreground">
                <div class="text-base font-medium text-foreground">{{ getLocalizedText(item.title) }}</div>
                <div v-if="orderItemSkuText(item)">{{ t('orderDetail.itemSkuLabel') }} {{ orderItemSkuText(item) }}</div>
                <div class="flex flex-wrap gap-x-3 gap-y-1">
                  <span>{{ t('orderDetail.quantityLabel') }} × {{ item.quantity }}</span>
                  <span>{{ t('orderDetail.itemFulfillmentLabel') }} {{ fulfillmentTypeLabelText(item.fulfillment_type) }}</span>
                </div>
                <div v-if="item.tags?.length" class="flex flex-wrap gap-2 pt-1">
                  <Badge v-for="tag in item.tags" :key="tag" variant="neutral" size="sm" class="rounded-full">{{ tag }}</Badge>
                </div>
                <div v-if="manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot).length"
                  class="mt-3 rounded-xl bg-secondary/60 p-3">
                  <div class="mb-2 font-semibold">{{ t('orderDetail.manualSubmissionTitle') }}</div>
                  <div v-for="row in manualSubmissionRows(item.manual_form_submission, item.manual_form_schema_snapshot)" :key="row.key">
                    <span class="text-foreground">{{ row.label }}</span> {{ row.value }}
                  </div>
                </div>
              </div>
            </div>
            <div class="space-y-1 pl-[4.25rem] text-sm text-muted-foreground sm:shrink-0 sm:pl-0 sm:text-right">
              <div v-if="item.quantity !== 1 || hasItemDiscount(item)">{{ t('orderDetail.unitPriceLabel') }} {{ formatMoney(item.original_unit_price, group.currency) }}</div>
              <div v-if="item.quantity !== 1 && hasItemDiscount(item)">
                {{ t('orderDetail.totalPriceLabel') }} {{ formatMoney(item.original_total_price, group.currency) }}
              </div>
              <template v-for="(label, field) in discountLabels" :key="field">
                <div v-if="hasDiscountAmount(item[field])">
                  {{ t(label) }} {{ formatDiscountMoney(item[field], group.currency) }}
                </div>
              </template>
              <div v-if="hasItemDiscount(item)" class="font-medium text-rose-600 dark:text-rose-300">
                {{ t('orderDetail.itemDiscountTotalLabel') }} {{ formatItemDiscountTotal(item, group.currency) }}
              </div>
              <div class="font-medium text-foreground">
                {{ t('orderDetail.itemPaidAmountLabel') }} {{ formatItemPaidAmount(item, group.currency) }}
              </div>
            </div>
          </div>
        </div>
        <p v-else class="text-sm text-muted-foreground">{{ t('orderDetail.noItems') }}</p>

        <div v-if="group.fulfillment" class="mt-4 space-y-3 border-t pt-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h3 class="text-sm font-semibold">{{ t('orderDetail.fulfillmentTitle') }}</h3>
            <Button v-if="isFulfillmentTruncated(group.fulfillment)" size="sm"
              :disabled="downloading" @click="emit('download', group.deliveryOrderNo)">
              <Download class="size-4" />
              {{ downloading ? t('orderDetail.fulfillmentDownloading') : t('orderDetail.fulfillmentDownload') }}
            </Button>
            <Button v-else-if="group.fulfillment.status === 'delivered'" size="sm" @click="handleCopyFulfillment(group.fulfillment)">
              <Check v-if="fulfillmentCopied" class="size-4" />
              <Copy v-else class="size-4" />
              {{ fulfillmentCopied ? t('orderDetail.fulfillmentCopied') : t('orderDetail.fulfillmentCopy') }}
            </Button>
          </div>
          <div class="flex flex-wrap gap-x-4 gap-y-1 text-sm text-muted-foreground">
            <span>{{ t('orderDetail.fulfillmentType') }} {{ fulfillmentTypeLabelText(group.fulfillment.type) }}</span>
            <span>{{ t('orderDetail.fulfillmentStatus') }} {{ fulfillmentStatusLabelText(group.fulfillment.status) }}</span>
          </div>
          <div v-if="isFulfillmentTruncated(group.fulfillment)" class="text-xs text-muted-foreground">
            {{ t('orderDetail.fulfillmentTotalLines', { count: group.fulfillment.payload_line_count }) }}
            {{ t('orderDetail.fulfillmentTruncatedHint') }}
          </div>
          <div v-if="!isFulfillmentTruncated(group.fulfillment) && fulfillmentDeliveryLines(group.fulfillment).length"
            class="space-y-1 break-all rounded-2xl bg-secondary/60 p-4 text-sm">
            <div v-for="(line, index) in fulfillmentDeliveryLines(group.fulfillment)" :key="index">{{ line }}</div>
          </div>
          <div v-else-if="group.fulfillment.payload"
            class="max-h-64 overflow-y-auto whitespace-pre-wrap break-all rounded-2xl bg-secondary/60 p-4 text-sm">{{ group.fulfillment.payload }}</div>
          <template v-if="group.fulfillment.status === 'delivered'">
            <div v-for="(block, index) in instructionBlocks(group.items)" :key="index" class="rounded-2xl bg-secondary/60 p-4">
              <div class="mb-2 flex items-center gap-2 text-sm font-semibold">
                <Info class="size-4" /> {{ t('orderDetail.instructionsTitle') }}
              </div>
              <div class="prose prose-sm max-w-none break-words text-muted-foreground dark:prose-invert [&_img]:max-h-80 [&_img]:w-auto"
                v-html="block.html"></div>
            </div>
          </template>
        </div>
      </div>
    </div>
  </section>

  <section v-if="order.invoice_requested" class="theme-float flex flex-wrap items-center justify-between gap-3 rounded-[22px] bg-card p-5 md:p-6">
    <div class="min-w-0 space-y-1 text-sm">
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span>{{ t('invoice.surchargeLabel', { rate: order.invoice_fee_rate_percent || 0 }) }}</span>
        <span class="font-semibold tabular-nums">{{ formatMoney(order.invoice_fee_amount, order.currency) }}</span>
        <Badge variant="neutral" size="sm">{{ t(`invoice.status.${order.invoice_status || 'pending'}`) }}</Badge>
      </div>
      <div v-if="order.invoice_info?.title" class="break-words text-xs text-muted-foreground">
        {{ order.invoice_info.title }} <span v-if="order.invoice_info.email">({{ order.invoice_info.email }})</span>
      </div>
    </div>
    <Button v-if="!adminAssist && order.invoice_status === 'issued' && order.invoice_info?.has_file"
      size="sm" variant="outline" :disabled="invoiceDownloading"
      @click="emit('downloadInvoice', order.order_no, order.invoice_info.file_name)">
      <Download class="size-3.5" />
      {{ invoiceDownloading ? t('invoice.downloading') : t('invoice.downloadFile') }}
    </Button>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, toRef, useId } from 'vue'
import { Check, ChevronDown, Copy, Download, Info } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import ResellerCopyButton from './reseller-console/ResellerCopyButton.vue'
import SmartImage from './SmartImage.vue'
import { useOrderDisplayHelpers } from '../composables/useOrderDisplayHelpers'
import { orderPlanLabel, orderProductGroups, orderReceipt, singleRechargeItem, type OrderDisplayData } from '../utils/orderPresentation'

const props = defineProps<{
  order: OrderDisplayData
  downloading: boolean
  invoiceDownloading: boolean
  adminAssist?: boolean
}>()
const emit = defineEmits<{
  download: [orderNo: string]
  downloadInvoice: [orderNo: string, fileName?: string]
}>()
const { t, locale } = useI18n()
const {
  statusLabel, statusVariant, fulfillmentTypeLabelText, fulfillmentStatusLabelText,
  formatDate, getLocalizedText, formatMoney, formatDiscountMoney, hasDiscountAmount,
  orderItemImage, orderItemSkuText, manualSubmissionRows,
  hasItemDiscount, formatItemDiscountTotal, formatItemPaidAmount, resolvedChildStatus,
  fulfillmentDeliveryLines, instructionBlocks, isFulfillmentTruncated,
  fulfillmentCopied, handleCopyFulfillment,
} = useOrderDisplayHelpers(toRef(props, 'order'))

const groups = computed(() => orderProductGroups(props.order))
const split = computed(() => groups.value.length > 1)
const summaryItem = computed(() => singleRechargeItem(props.order, groups.value))
const plan = computed(() => summaryItem.value
  ? orderPlanLabel(summaryItem.value, locale.value, t('hostedRecharge.oneMonth'))
  : '')
const amountLabel = computed(() => {
  if (props.order.status === 'pending_payment') return 'payment.payableAmountLabel'
  if (!props.order.paid_at && ['canceled', 'expired'].includes(props.order.status)) return 'checkout.totalLabel'
  return 'orderDetail.amountTotal'
})
const detailsId = useId()
const expanded = ref(false)
const receipt = computed(() => orderReceipt(props.order, summaryItem.value))
const detailRows = computed(() => {
  const rows = []
  const item = summaryItem.value
  const sku = item?.sku_snapshot && orderItemSkuText(item)
  if (sku && sku !== plan.value) rows.push({ label: 'orderDetail.itemSkuLabel', value: sku, discount: false })
  for (const { label, value, discount } of receipt.value.amounts) {
    const format = discount ? formatDiscountMoney : formatMoney
    rows.push({ label, value: format(value, props.order.currency), discount })
  }
  for (const { label, value } of receipt.value.otherTimes) {
    rows.push({ label, value: formatDate(value), discount: false })
  }
  return rows
})
const discountLabels = {
  coupon_discount_amount: 'orderDetail.couponDiscountLabel',
  promotion_discount_amount: 'orderDetail.promotionDiscountLabel',
  wholesale_discount_amount: 'orderDetail.wholesaleDiscountLabel',
  member_discount_amount: 'orderDetail.memberDiscountLabel',
}
</script>
