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
      <div class="min-w-0">
        <div v-if="summaryItem" class="flex flex-wrap items-baseline gap-x-2 text-lg font-semibold tracking-tight">
          <span>{{ getLocalizedText(summaryItem.title) }}</span>
          <span v-if="plan">{{ plan }}</span>
        </div>
        <div v-if="!summaryItem || !showTimeCard" class="text-xs text-muted-foreground">
          {{ t('orderDetail.createdAtLabel') }} {{ formatDate(order.created_at) }}
        </div>
      </div>
      <div class="flex flex-wrap items-baseline gap-x-2">
        <span class="text-xs text-muted-foreground">{{ t('orderDetail.amountTotal') }}</span>
        <span class="text-lg font-bold tabular-nums">{{ formatMoney(order.total_amount, order.currency) }}</span>
      </div>
    </div>
    <div class="mt-4 flex flex-wrap justify-end gap-3 empty:hidden">
      <slot name="actions" />
    </div>
  </section>

  <slot name="progress" />

  <section class="theme-float rounded-[22px] bg-card p-5 md:p-6">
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
              <div>{{ t('orderDetail.unitPriceLabel') }} {{ formatMoney(item.original_unit_price, group.currency) }}</div>
              <div v-if="item.quantity !== 1 || hasItemDiscount(item)">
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
</template>

<script setup lang="ts">
import { computed, toRef } from 'vue'
import { Check, Copy, Download, Info } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import ResellerCopyButton from './reseller-console/ResellerCopyButton.vue'
import SmartImage from './SmartImage.vue'
import { useOrderDisplayHelpers } from '../composables/useOrderDisplayHelpers'
import { orderPlanLabel, orderProductGroups, type OrderDisplayData } from '../utils/orderPresentation'

const props = defineProps<{ order: OrderDisplayData; downloading: boolean }>()
const emit = defineEmits<{ download: [orderNo: string] }>()
const { t, locale } = useI18n()
const {
  statusLabel, statusVariant, fulfillmentTypeLabelText, fulfillmentStatusLabelText,
  formatDate, getLocalizedText, formatMoney, formatDiscountMoney, hasDiscountAmount, showTimeCard,
  orderItemImage, orderItemSkuText, manualSubmissionRows,
  hasItemDiscount, formatItemDiscountTotal, formatItemPaidAmount, resolvedChildStatus,
  fulfillmentDeliveryLines, instructionBlocks, isFulfillmentTruncated,
  fulfillmentCopied, handleCopyFulfillment,
} = useOrderDisplayHelpers(toRef(props, 'order'))

const groups = computed(() => orderProductGroups(props.order))
const split = computed(() => groups.value.length > 1)
const summaryItem = computed(() => {
  const items = groups.value[0]?.items
  return !split.value && items?.length === 1 ? items[0] : undefined
})
const plan = computed(() => summaryItem.value
  ? orderPlanLabel(summaryItem.value, locale.value, t('hostedRecharge.oneMonth'))
  : '')
const discountLabels = {
  coupon_discount_amount: 'orderDetail.couponDiscountLabel',
  promotion_discount_amount: 'orderDetail.promotionDiscountLabel',
  wholesale_discount_amount: 'orderDetail.wholesaleDiscountLabel',
  member_discount_amount: 'orderDetail.memberDiscountLabel',
}
</script>
