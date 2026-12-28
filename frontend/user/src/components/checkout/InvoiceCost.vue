<template>
  <aside class="h-fit overflow-hidden rounded-2xl border bg-card shadow-sm">
    <div class="flex items-center justify-between gap-3 bg-linear-to-br from-emerald-50 to-teal-50 px-5 py-4 dark:from-emerald-950/80 dark:to-teal-950/80">
      <div class="min-w-0 space-y-1">
        <p class="text-xs font-medium text-slate-600 dark:text-slate-300">{{ t('invoice.reissue.due') }}</p>
        <p class="text-2xl font-bold tracking-tight text-emerald-700 tabular-nums dark:text-emerald-300" aria-live="polite">
          {{ formatPrice(channel?.payable_amount ?? quote.fee_amount, quote.currency) }}
        </p>
      </div>
      <div aria-hidden="true" class="relative mr-2 rotate-[-10deg] rounded-xl border border-emerald-200 bg-white p-2.5 text-emerald-600 shadow-sm dark:border-emerald-800 dark:bg-emerald-950 dark:text-emerald-300">
        <ReceiptText class="size-8" />
        <Coins class="absolute -right-2 -bottom-1.5 size-7 rounded-full bg-emerald-600 p-1.5 text-white" />
      </div>
    </div>
    <div class="space-y-4 p-5">
      <dl class="space-y-3 text-sm tabular-nums">
        <div class="flex flex-wrap justify-between gap-2">
          <dt class="text-muted-foreground">{{ t('invoice.reissue.net') }}</dt>
          <dd>{{ formatPrice(quote.net_amount, quote.currency) }}</dd>
        </div>
        <div v-for="charge in charges" :key="charge.label" class="flex flex-wrap justify-between gap-2">
          <dt class="text-muted-foreground">{{ t(charge.label, { rate: charge.rate }) }}</dt>
          <dd class="font-semibold">{{ formatPrice(charge.amount, quote.currency) }}</dd>
        </div>
        <div v-if="channel && Number(channel.fee_amount) > 0" class="flex flex-wrap justify-between gap-2">
          <dt class="text-muted-foreground">{{ t('payment.feeLabel') }}</dt>
          <dd>{{ formatPrice(channel.fee_amount, quote.currency) }}</dd>
        </div>
      </dl>
      <p class="flex items-start gap-1.5 border-t border-dashed pt-3 text-xs leading-relaxed text-muted-foreground">
        <ShieldCheck class="size-4 shrink-0 text-emerald-600" />
        {{ t('invoice.reissue.noRepeat') }}
      </p>
      <slot />
    </div>
  </aside>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Coins, ReceiptText, ShieldCheck } from 'lucide-vue-next'
import { useI18n } from 'vue-i18n'
import { useLocalized } from '@/composables/useProduct'
import type { InvoiceQuote, ReissueChannel } from '@/api/invoiceReissue'
import { invoiceChargeLines } from '@/utils/invoiceFee'

const props = defineProps<{ quote: InvoiceQuote; channel?: ReissueChannel }>()
const charges = computed(() => invoiceChargeLines(props.quote.fee_amount, props.quote.fee_rate_percent, props.quote, {
  net: props.quote.net_amount,
}))
const { t } = useI18n()
const { formatPrice } = useLocalized()
</script>
