<template>
  <div class="pb-16 text-foreground" :class="layout">
    <nav class="mb-5 flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
      <RouterLink to="/cart" class="hover:text-foreground">{{ t('cart.title') }}</RouterLink>
      <ChevronRight class="size-4" />
      <h1 class="text-xl font-bold tracking-tight text-foreground">{{ t('invoice.reissue.checkout') }}</h1>
    </nav>
    <div v-if="error" class="mb-4 flex flex-wrap items-center justify-between gap-2 rounded-xl border border-destructive/30 bg-card p-4 text-sm" role="alert">
      {{ error }}
      <Button variant="outline" :disabled="busy" @click="load">{{ t('errorBoundary.retry') }}</Button>
    </div>
    <div v-if="ready && quote && draft" class="grid items-start gap-5 lg:grid-cols-[minmax(0,1fr)_minmax(300px,32%)]">
      <div class="min-w-0 space-y-5">
        <section class="rounded-2xl border bg-card p-5 shadow-sm md:p-6">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="rounded-md bg-primary/10 px-2 py-1 text-xs font-semibold text-primary">{{ t('invoice.reissue.separate') }}</span>
            <button class="text-sm text-muted-foreground hover:text-destructive" :disabled="busy" @click="remove">{{ t('cart.remove') }}</button>
          </div>
          <div class="flex flex-wrap items-center gap-3 border-b py-5">
            <ReceiptText class="size-11 shrink-0 rounded-xl bg-secondary p-2.5" />
            <div class="min-w-0 flex-1 basis-40">
              <h2 class="font-semibold wrap-anywhere">{{ t('invoice.reissue.label') }}<span v-if="draft.product"> · {{ draft.product }}</span></h2>
              <div class="mt-1 text-xs break-all text-muted-foreground">{{ t('orders.orderNo') }} {{ orderNo }}</div>
            </div>
            <b class="hidden tabular-nums sm:block">{{ formatPrice(quote.fee_amount, quote.currency) }}</b>
          </div>
          <div class="mt-5 flex items-center justify-between gap-3">
            <h2 class="font-semibold">{{ t('invoice.reissue.details') }}</h2>
            <button :disabled="busy" class="flex items-center gap-1 text-sm text-primary" @click="router.push(orderRoute)">
              <Pencil class="size-3.5" />{{ t('invoice.reissue.edit') }}
            </button>
          </div>
          <dl class="mt-4 space-y-3 text-sm">
            <div v-for="[key, value] in details" :key="key" class="flex flex-wrap justify-between gap-x-4 gap-y-1">
              <dt class="text-muted-foreground">{{ t('invoice.fields.' + key) }}</dt>
              <dd class="min-w-0 text-right font-medium wrap-anywhere">{{ value }}</dd>
            </div>
          </dl>
        </section>
        <fieldset v-if="!free" :disabled="busy" class="rounded-2xl border bg-card p-5 shadow-sm md:p-6">
          <h2 class="mb-3 font-semibold">{{ t('payment.channelTitle') }}</h2>
          <div class="grid gap-3 sm:grid-cols-2">
            <label v-for="channel in quote.channels" :key="channel.id"
              class="flex cursor-pointer items-center gap-3 rounded-xl border px-4 py-3 text-sm font-medium transition-colors"
              :class="channel.id === selectedID ? 'border-primary bg-primary/5' : 'hover:bg-secondary/60'">
              <input v-model="selectedID" type="radio" name="invoice-channel" :value="channel.id" class="size-4 shrink-0 accent-primary" />
              <SmartImage v-if="channel.icon" :src="getImageUrl(channel.icon)" alt="" class="size-6 shrink-0" img-class="size-6 object-contain" />
              <span class="min-w-0 wrap-anywhere">{{ channel.name }}</span>
            </label>
          </div>
          <p v-if="!quote.channels?.length" role="alert" class="text-sm text-destructive">{{ t('invoice.reissue.noChannel') }}</p>
        </fieldset>
      </div>
      <InvoiceCost :quote="quote" :channel="selected">
        <p v-if="changed" role="alert" class="text-sm text-amber-700 dark:text-amber-300">{{ t('invoice.reissue.changed') }}</p>
        <Button :disabled="busy || !!error || !canSubmitReissue(quote, selectedID)" class="h-11 w-full rounded-xl bg-foreground font-semibold text-background hover:bg-foreground/85" @click="confirm">
          {{ t(free ? 'invoice.reissue.submit' : 'payment.submitButton') }}<ArrowRight class="ml-2 size-4" />
        </Button>
        <p class="text-xs leading-relaxed text-muted-foreground">{{ t('invoice.reissue.cartHint') }}</p>
      </InvoiceCost>
    </div>
    <section v-else class="mx-auto max-w-xl space-y-4 rounded-2xl border bg-card p-6 text-center shadow-sm" aria-live="polite">
      <p class="text-sm break-all text-muted-foreground">{{ t('orders.orderNo') }} {{ orderNo }}</p>
      <template v-if="pending && quote">
        <h2 class="text-lg font-semibold">{{ t('invoice.reissue.pending') }}</h2>
        <p class="text-2xl font-bold tracking-tight tabular-nums">{{ formatPrice(payment?.amount ?? quote.fee_amount, payment?.currency || quote.currency) }}</p>
        <div v-if="qrImage">
          <img class="mx-auto w-48 max-w-full rounded-xl bg-white p-2" :src="qrImage" :alt="t('payment.qrTitle')" referrerpolicy="no-referrer" />
          <p class="mt-3 text-sm text-muted-foreground">{{ t('payment.qrTip') }}</p>
        </div>
        <div class="flex flex-wrap justify-center gap-3">
          <Button v-if="payUrl" as-child>
            <a :href="payUrl" rel="noopener noreferrer">{{ t('payment.openPayLink') }}<ExternalLink class="size-4" /></a>
          </Button>
          <Button variant="outline" :disabled="busy" @click="load"><RefreshCw class="size-4" :class="busy && 'animate-spin'" />{{ t('payment.refreshStatus') }}</Button>
        </div>
      </template>
      <p v-else-if="quote?.status === 'review' || payment?.review_required">{{ t('invoice.reissue.review') }}</p>
      <p v-else-if="quote?.status === 'submitted'">{{ t('invoice.reissue.submitted') }}</p>
      <p v-else-if="busy">{{ t('common.loading') }}</p>
      <p v-else-if="!error">{{ t(quote?.status === 'failed' || quote?.status === 'expired' ? 'invoice.reissue.expired' : 'invoice.reissue.startOver') }}</p>
      <RouterLink :to="orderRoute" class="inline-block text-sm text-primary">{{ t('payment.backToOrders') }}</RouterLink>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ArrowRight, ChevronRight, ExternalLink, Pencil, ReceiptText, RefreshCw } from 'lucide-vue-next'
import QRCode from 'qrcode'
import { Button } from '@/components/ui/button'
import SmartImage from '@/components/SmartImage.vue'
import InvoiceCost from '@/components/checkout/InvoiceCost.vue'
import { useInvoiceReissue } from '@/composables/useInvoiceReissue'
import { queryChoice, usePageState } from '@/composables/usePageQuery'
import { useLocalized } from '@/composables/useProduct'
import { getActiveTemplate } from '@/templates/registry'
import { getImageUrl } from '@/utils/image'
import { amountToCents } from '@/utils/money'
import { canSubmitReissue, invoicePaymentURL } from '@/utils/invoiceReissue'
import { isRedirectPaymentInteractionMode } from '@/utils/paymentResumePolicy'

const router = useRouter()
const { t } = useI18n()
const { formatPrice } = useLocalized()
const template = getActiveTemplate()
const layout = template === 'spotlight' ? 'sp-container pt-6 lg:pt-8'
  : ['mx-auto w-full max-w-[1180px] px-4 md:px-6', template === 'vault' ? 'pt-6' : 'pt-24']
const { orderNo, guest } = defineProps<{ orderNo: string; guest: boolean }>()
const orderRoute = { name: guest ? 'guest-order-detail' : 'order-detail', params: { order_no: orderNo } }
const { cart, draft, quote, busy, error, preview, submit, refresh, isCurrent } = useInvoiceReissue(orderNo, guest)
const ready = computed(() => quote.value?.status === 'ready' && draft.value && quote.value.invoice_type === draft.value.info.invoice_type)
const free = computed(() => amountToCents(quote.value?.fee_amount) === 0)
const preferredChannel = ref(0)
usePageState({
  channel: queryChoice(preferredChannel, () => quote.value?.channels?.map(item => item.id) ?? []),
}, { enabled: () => !!ready.value && !free.value })
const selectedID = computed({
  get: () => free.value ? 0 : (quote.value?.channels?.find(item => item.id === preferredChannel.value)?.id
    ?? quote.value?.channels?.[0]?.id ?? 0),
  set: (id: number) => { preferredChannel.value = id },
})
const changed = computed(() => amountToCents(quote.value?.fee_amount) !== amountToCents(draft.value?.fee) ||
  quote.value?.currency !== draft.value?.currency)
const selected = computed(() => quote.value?.channels?.find(item => item.id === selectedID.value))
const payment = computed(() => quote.value?.payment)
const pending = computed(() => quote.value?.status === 'pending_payment' && !payment.value?.review_required)
const payUrl = computed(() => pending.value ? invoicePaymentURL(payment.value?.pay_url) : '')
const qrImage = ref('')
const details = computed(() => {
  const info = draft.value?.info
  if (!info) return []
  return [
    ['type', t('invoice.types.' + info.invoice_type)], ['title', info.title], ['taxNo', info.tax_no],
    ['email', info.email], ['remark', info.remark],
  ].filter(([, value]) => value)
})

watch(() => payment.value?.qr_code || (isRedirectPaymentInteractionMode(payment.value?.interaction_mode) ? '' : payUrl.value),
  async (raw, _, onCleanup) => {
    let stale = false
    onCleanup(() => { stale = true })
    qrImage.value = ''
    if (!raw || !pending.value) return
    if (/^data:image\/(png|jpe?g|webp|gif);base64,/i.test(raw) || /^https?:\/\/.+\.(png|jpe?g|webp|gif)(\?.*)?$/i.test(raw)) {
      qrImage.value = raw
      return
    }
    try {
      const data = await QRCode.toDataURL(raw, { width: 240, margin: 1, errorCorrectionLevel: 'M' })
      if (!stale) qrImage.value = data
    } catch {
      if (!stale) error.value = t('payment.createFailed')
    }
  })

async function load() {
  if (busy.value) return
  const requestNo = pending.value && quote.value?.request_no
  let result = requestNo ? await refresh(requestNo) : await preview(draft.value?.info.invoice_type ?? 'normal')
  // A provider return may require an explicit capture even if the original order is paid.
  if (!requestNo && result?.status === 'pending_payment' && result.request_no && !result.payment?.review_required) {
    result = await refresh(result.request_no)
  }
  if (result?.status === 'submitted') {
    await router.replace(orderRoute)
  }
}

async function confirm() {
  const item = draft.value
  const current = quote.value
  if (!item || !current || busy.value || error.value || !ready.value || !canSubmitReissue(current, selectedID.value)) return
  const result = await submit(item.info, current.fee_amount, selectedID.value, selected.value?.payable_amount)
  if (!result || !isCurrent()) return
  if (result.status === 'submitted') await router.replace(orderRoute)
  else if (pending.value && payUrl.value && isRedirectPaymentInteractionMode(payment.value?.interaction_mode)) {
    window.location.assign(payUrl.value)
  }
}

function remove() {
  if (busy.value) return
  cart.remove(orderNo)
  void router.replace(orderRoute)
}

function poll() {
  if (!isCurrent()) {
    cart.remove(orderNo)
    window.location.reload()
    return
  }
  if (pending.value && !document.hidden && navigator.onLine) void load()
}
function checkSession(event: StorageEvent) {
  if (event.key === 'user_token' || event.key === null) poll()
}
let timer: ReturnType<typeof setInterval> | undefined
onMounted(() => {
  if (!isCurrent()) {
    void router.replace(orderRoute)
    return
  }
  void load()
  timer = setInterval(poll, 9000)
  document.addEventListener('visibilitychange', poll)
  window.addEventListener('pageshow', poll)
  window.addEventListener('storage', checkSession)
})
onUnmounted(() => {
  clearInterval(timer)
  document.removeEventListener('visibilitychange', poll)
  window.removeEventListener('pageshow', poll)
  window.removeEventListener('storage', checkSession)
})
</script>
