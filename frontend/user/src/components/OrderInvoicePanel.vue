<template>
  <section v-if="order.invoice_requested" class="theme-float flex flex-wrap items-center justify-between gap-3 rounded-[22px] bg-card p-5 md:p-6">
    <div class="min-w-0 space-y-1 text-sm">
      <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
        <Badge v-if="order.invoice_reissue_no" variant="secondary" size="sm">{{ t('invoice.reissue.label') }}</Badge>
        <Badge variant="neutral" size="sm">{{ t(`invoice.types.${order.invoice_info?.invoice_type === 'special' ? 'special' : 'normal'}`) }}</Badge>
        <span>{{ t('invoice.surchargeLabel', { rate: (order.invoice_reissue_no ? order.invoice_reissue_fee_rate_percent : order.invoice_fee_rate_percent) || 0 }) }}</span>
        <span class="font-semibold tabular-nums">{{ formatPrice(order.invoice_reissue_no ? order.invoice_reissue_fee_amount : order.invoice_fee_amount, order.currency) }}</span>
        <Badge variant="neutral" size="sm">{{ t(`invoice.status.${order.invoice_status || 'pending'}`) }}</Badge>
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
import { defineAsyncComponent } from 'vue'
import { useI18n } from 'vue-i18n'
import { Badge } from '@/components/ui/badge'
import { useLocalized } from '@/composables/useProduct'
import { useAppStore } from '@/stores/app'
import { canPreviewReissue } from '@/utils/invoiceReissue'
import { isMemberView } from '@/utils/memberView'
import type { OrderDisplayData } from '@/utils/orderPresentation'

const OrderInvoiceReissue = defineAsyncComponent(() => import('./checkout/OrderInvoiceReissue.vue'))
defineProps<{ order: OrderDisplayData; guest?: boolean; adminAssist?: boolean }>()
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
const app = useAppStore()
const { formatPrice } = useLocalized()
</script>
