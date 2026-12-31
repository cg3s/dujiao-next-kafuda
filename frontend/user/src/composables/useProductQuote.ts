import { computed, ref, watch } from 'vue'
import { useAppStore } from '../stores/app'
import { calculateInvoiceFee, clampInvoicePremiumRate } from '../utils/invoiceFee'

export function useProductQuote(product: () => { id?: number; invoice_enabled?: boolean } | null | undefined) {
  const app = useAppStore()
  const quoteEnabled = computed(() => app.config?.invoice_config?.enabled === true
    && !!product() && product()?.invoice_enabled !== false)
  const quoteRate = computed(() => clampInvoicePremiumRate(app.config?.invoice_config?.premium_rate_percent))
  const selected = ref(false)
  const businessQuote = computed({
    get: () => quoteEnabled.value && selected.value,
    set: (business: boolean) => { selected.value = business && quoteEnabled.value },
  })

  // Preserve selection across SKU changes and reloading details for the same product.
  watch([() => product()?.id, quoteEnabled], () => { selected.value = false }, { flush: 'sync' })

  // Display only. Checkout applies the premium once to the discounted order, then adds tax.
  const quotePrice = (amount: unknown) => businessQuote.value
    ? calculateInvoiceFee(Number(amount), 0, quoteRate.value, app.config?.invoice_config?.premium_max_amount).orderTotal
    : Number(amount)

  return { quoteEnabled, businessQuote, quoteRate, quotePrice }
}
