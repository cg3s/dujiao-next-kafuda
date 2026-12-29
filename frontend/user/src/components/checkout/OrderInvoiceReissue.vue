<template>
  <div v-if="quote?.status === 'ready'" class="grid items-start gap-4" :class="requested && 'lg:grid-cols-[minmax(0,1fr)_minmax(280px,32%)]'">
    <fieldset :disabled="submitting" class="min-w-0">
      <InvoiceForm class="theme-float rounded-[22px] bg-card p-5 md:p-6" reissue :form="form" :rate="rate" />
    </fieldset>
    <InvoiceCost v-if="requested" :quote="quote">
      <p v-if="error" role="alert" class="text-sm text-destructive">
        {{ error }}
        <button class="ml-1 underline" :disabled="busy" @click="reload">{{ t('errorBoundary.retry') }}</button>
      </p>
      <p v-else-if="attempted && form.invoiceError.value" role="alert" class="text-sm text-destructive">{{ form.invoiceError.value }}</p>
      <p v-else-if="noChannels" role="alert" class="text-sm text-destructive">{{ t('invoice.reissue.noChannel') }}</p>
      <Button type="button" class="h-11 w-full rounded-xl bg-foreground font-semibold text-background hover:bg-foreground/85"
        :disabled="busy || !!error || submitting || noChannels || quote.invoice_type !== invoiceType" @click="proceed">
        <ShoppingCart v-if="!free" class="size-4" />
        {{ t(free ? 'invoice.reissue.submit' : 'invoice.reissue.add') }}
        <ArrowRight class="size-4" />
      </Button>
      <p class="text-center text-xs leading-relaxed text-muted-foreground">{{ t(free ? 'invoice.reissue.free' : 'invoice.reissue.next') }}</p>
    </InvoiceCost>
  </div>
  <section v-else-if="error || quote?.status === 'pending_payment' || quote?.status === 'review'"
    class="theme-float flex flex-wrap items-center justify-between gap-3 rounded-[22px] bg-card p-5 text-sm">
    <span v-if="error" role="alert">{{ error }}</span>
    <span v-else>{{ t(quote?.status === 'review' ? 'invoice.reissue.review' : 'invoice.reissue.pending') }}</span>
    <Button v-if="error" variant="outline" :disabled="busy" @click="reload">{{ t('errorBoundary.retry') }}</Button>
    <Button v-else-if="quote?.status === 'pending_payment' && adminAssist" type="button" @click="notifyReadOnly">
      {{ t('invoice.reissue.resume') }}
    </Button>
    <Button v-else-if="quote?.status === 'pending_payment'" as-child>
      <RouterLink :to="invoiceCartRoute(order.order_no, guest)">{{ t('invoice.reissue.resume') }}</RouterLink>
    </Button>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ArrowRight, ShoppingCart } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { useInvoiceForm } from '@/composables/useInvoiceForm'
import { useInvoiceReissue } from '@/composables/useInvoiceReissue'
import { useLocalized } from '@/composables/useProduct'
import { toast } from '@/composables/useToast'
import { amountToCents } from '@/utils/money'
import { invoiceCartRoute } from '@/utils/invoiceReissue'
import type { OrderDisplayData } from '@/utils/orderPresentation'
import { queryChoice, queryFlag, usePageState } from '@/composables/usePageQuery'
import InvoiceForm from './InvoiceForm.vue'
import InvoiceCost from './InvoiceCost.vue'

const props = withDefaults(defineProps<{ order: OrderDisplayData; guest?: boolean; adminAssist?: boolean }>(), { guest: false, adminAssist: false })
const emit = defineEmits<{ refresh: [] }>()
const { t } = useI18n()
const { getLocalizedText } = useLocalized()
const router = useRouter()
const { cart, draft, guestEmail, quote, error, busy, preview, submit, isCurrent } = useInvoiceReissue(props.order.order_no, props.guest)
const form = useInvoiceForm(guestEmail, props.guest, props.adminAssist)
const { invoiceRequested: requested, invoiceType } = form
const attempted = ref(false)
const submitting = ref(false)
const free = computed(() => amountToCents(quote.value?.fee_amount) === 0)
const noChannels = computed(() => !free.value && !quote.value?.channels?.length)
const rate = computed(() => Number(quote.value?.fee_rate_percent ?? 0))

if (!props.adminAssist && draft.value) {
  requested.value = true
  const { info, syncEmail } = draft.value
  invoiceType.value = info.invoice_type
  form.invoiceTitle.value = info.title
  form.invoiceTaxNo.value = info.tax_no
  form.invoiceSyncEmail.value = syncEmail
  if (!syncEmail) form.invoiceEmail.value = info.email
  form.invoiceRemark.value = info.remark
}

usePageState({
  reissue: queryFlag(requested),
  invoice: queryChoice(invoiceType, ['normal', 'special']),
}, { enabled: () => !props.adminAssist })

function notifyReadOnly() {
  toast.info(t('orderDetail.adminAssistReadOnly'))
}

async function reload() {
  if (props.adminAssist) {
    quote.value = props.order.assist_preview?.invoice_reissue?.[invoiceType.value]
    return
  }
  const result = await preview(invoiceType.value)
  if (result?.status === 'submitted') emit('refresh')
}

watch([invoiceType, () => props.order.assist_preview?.invoice_reissue], reload)
onMounted(reload)

async function proceed() {
  const current = quote.value
  if (props.adminAssist) {
    attempted.value = true
    if (form.invoiceError.value) return
    notifyReadOnly()
    return
  }
  if (!isCurrent() || submitting.value || busy.value || error.value || !requested.value || !current ||
    current.status !== 'ready' || current.invoice_type !== invoiceType.value || noChannels.value) return
  attempted.value = true
  if (form.invoiceError.value) return
  const info = form.invoiceInfo.value
  const orderNo = props.order.order_no
  if (free.value) {
    submitting.value = true
    const result = await submit(info, current.fee_amount, 0)
    submitting.value = false
    if (result?.status === 'submitted') {
      emit('refresh')
    }
    return
  }
  const firstItem = props.order.items?.[0] ?? props.order.children?.[0]?.items?.[0]
  cart.add({
    orderNo, guest: props.guest, product: getLocalizedText(firstItem?.title),
    info, syncEmail: form.invoiceSyncEmail.value, fee: current.fee_amount, currency: current.currency,
  })
  await router.push(invoiceCartRoute(orderNo, props.guest))
}
</script>
