<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Info } from 'lucide-vue-next'
import { useAppStore } from '../stores/app'
import { useLocalized } from '../composables/useProduct'
import { calculateInvoiceFee } from '../utils/invoiceFee'
import QuoteModeSwitch from './QuoteModeSwitch.vue'

const business = defineModel<boolean>({ required: true })
const props = defineProps<{
  base: number
  rate: number
  currency: string
  totalDisplay?: string
  originalDisplay?: string
  priceLabel?: string
}>()
const { t } = useI18n()
const { formatPrice } = useLocalized()
const app = useAppStore()
const minimum = computed(() => Number(app.config?.invoice_config?.min_amount) || 0)
const quote = computed(() => calculateInvoiceFee(props.base, 0, business.value ? props.rate : 0))
</script>

<template>
  <div class="min-w-0 space-y-3">
    <QuoteModeSwitch v-model="business" />
    <div class="space-y-1.5 border-t border-border pt-3" aria-live="polite" aria-atomic="true">
      <div class="flex flex-wrap items-center justify-between gap-2 tabular-nums">
        <div class="flex flex-wrap items-center gap-1.5 text-[13px] text-muted-foreground">
          <span>{{ t(business ? 'quote.businessSubtotal' : 'quote.personal') }}</span>
          <span v-if="priceLabel" class="rounded-md bg-secondary px-1.5 py-0.5 text-xs">{{ priceLabel }}</span>
        </div>
        <div class="ml-auto flex flex-wrap items-baseline justify-end gap-x-2">
          <s v-if="originalDisplay" class="text-xs text-muted-foreground" :aria-label="t('products.originalPriceAria', { price: originalDisplay })">{{ originalDisplay }}</s>
          <strong class="text-xl leading-tight tracking-tight text-foreground sm:text-2xl">{{ totalDisplay || formatPrice(quote.orderTotal, currency) }}</strong>
        </div>
      </div>
      <div class="flex items-start gap-1.5 text-xs leading-5 text-muted-foreground">
        <Info class="mt-0.5 size-3.5 shrink-0" aria-hidden="true" />
        <div v-if="business">
          <p v-if="rate > 0" class="font-medium text-[var(--ui-accent,var(--primary))]">
            {{ t('quote.included', { amount: formatPrice(quote.premium, currency), rate }) }}
          </p>
          <p>{{ t('quote.businessHint') }}</p>
          <p v-if="base < minimum" class="font-medium text-destructive">{{ t('quote.minimum', { amount: formatPrice(minimum, currency) }) }}</p>
        </div>
        <div v-else>
          <p>{{ t('quote.personalHint') }}</p>
          <p>{{ t('quote.personalExtra') }}</p>
        </div>
      </div>
    </div>
  </div>
</template>
