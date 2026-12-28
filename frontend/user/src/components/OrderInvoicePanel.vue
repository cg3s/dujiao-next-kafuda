<template>
  <section v-if="order.invoice_requested" class="theme-float flex flex-wrap items-center justify-between gap-3 rounded-[22px] bg-card p-5 md:p-6">
    <div class="min-w-0 space-y-1 text-sm">
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Badge v-if="order.invoice_reissue_no" variant="secondary" size="sm">{{ t('invoice.reissue.label') }}</Badge>
        <Badge variant="neutral" size="sm">{{ t(`invoice.types.${order.invoice_info?.invoice_type === 'special' ? 'special' : 'normal'}`) }}</Badge>
        <template v-if="order.invoice_reissue_no && charges.length > 1">
          <span>{{ t('invoice.chargesTotal') }}</span>
          <span class="font-semibold tabular-nums">{{ formatPrice(feeAmount, order.currency) }}</span>
        </template>
        <Badge variant="neutral" size="sm">{{ t(`invoice.status.${order.invoice_status || 'pending'}`) }}</Badge>
      </div>
      <div class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted-foreground">
        <span v-for="charge in charges" :key="charge.label" class="inline-flex flex-wrap gap-x-1.5">
          {{ t(charge.label, { rate: charge.rate }) }}
          <span class="font-medium tabular-nums text-foreground">{{ formatPrice(charge.amount, order.currency) }}</span>
        </span>
      </div>
      <p v-if="order.invoice_reissue_no && order.invoice_status === 'pending'" class="text-xs text-muted-foreground">{{ t('invoice.reissue.submitted') }}</p>
      <div v-if="order.invoice_info?.title" class="break-words text-xs text-muted-foreground">
        {{ order.invoice_info.title }} <span v-if="order.invoice_info.email">({{ order.invoice_info.email }})</span>
      </div>
    </div>
  </section>
  <OrderInvoiceReissue
    v-else-if="!isMemberView() && !app.isResellerTenant && canPreviewReissue(order)"
    :key="order.order_no" :order="order" :guest="guest" :admin-assist="adminAssist" @refresh="emit('refresh')"
  />
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { Badge } from '@/components/ui/badge'
import { useLocalized } from '@/composables/useProduct'
import { useAppStore } from '@/stores/app'
import { canPreviewReissue } from '@/utils/invoiceReissue'
import { isMemberView } from '@/utils/memberView'
import type { OrderDisplayData } from '@/utils/orderPresentation'
import { invoiceChargeLines } from '@/utils/invoiceFee'

const OrderInvoiceReissue = defineAsyncComponent(() => import('./checkout/OrderInvoiceReissue.vue'))
const props = defineProps<{ order: OrderDisplayData; guest?: boolean; adminAssist?: boolean }>()
const feeAmount = computed(() => props.order.invoice_reissue_no ? props.order.invoice_reissue_fee_amount : props.order.invoice_fee_amount)
const taxRate = computed(() => Number((props.order.invoice_reissue_no ? props.order.invoice_reissue_fee_rate_percent : props.order.invoice_fee_rate_percent) ?? 0))
const charges = computed(() => invoiceChargeLines(feeAmount.value, taxRate.value, props.order.invoice_info,
  props.order.invoice_reissue_no ? { net: props.order.total_amount } : { total: props.order.total_amount },
))
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
const app = useAppStore()
const { formatPrice } = useLocalized()
</script>
