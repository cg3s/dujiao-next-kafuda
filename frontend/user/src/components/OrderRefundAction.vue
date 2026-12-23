<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronRight, RotateCcw, Wallet, CreditCard } from 'lucide-vue-next'
import { userApi } from '../api/client'
import { withGuestAuth } from '../api/order'
import { toast } from '../composables/useToast'
import { isMemberView } from '../utils/memberView'
import type { TicketScope } from '../api/ticket'
import TicketDialog from './ticket/TicketDialog.vue'

interface Preview {
  amount: string
  currency: string
  wallet: string
  online: string
  methods?: string[]
  method?: string
  number?: string
  status?: string
  review?: boolean
}
const props = defineProps<{ order: { order_no: string, status?: string }, guestAuth?: TicketScope['guest'], compact?: boolean, adminAssist?: boolean, assistData?: Preview }>()
const { t } = useI18n()
const reasons = ['wrong_product', 'region', 'credentials', 'delay', 'failed', 'duplicate', 'changed', 'other']
const preview = ref<Preview>()
const open = ref(false)
const method = ref('')
const reason = ref('')
const note = ref('')
const agreed = ref(false)
const busy = ref(false)
const error = ref(false)
const changed = ref(false)
const path = computed(() => (props.guestAuth ? '/guest' : '') + '/orders/' + encodeURIComponent(props.order.order_no) + '/self-refund')
const options = () => ({
  ...(props.guestAuth ? withGuestAuth(props.guestAuth).options : {}),
  silentBusinessError: true,
  sensitiveBody: true,
})
const valid = computed(() => method.value && reason.value && (reason.value !== 'other' || note.value.trim()) && agreed.value)
const title = computed(() => t(preview.value?.number ? 'selfRefund.progress' : 'selfRefund.apply'))
const label = computed(() => preview.value?.status ? t('selfRefund.' + preview.value.status) : t('selfRefund.full'))
watch([method, reason], () => { agreed.value = false })

async function refresh() {
  if (props.adminAssist) {
    toast.info(t('orderDetail.adminAssistReadOnly'))
    return
  }
  if (busy.value) return
  busy.value = true
  error.value = false
  try {
    const result: Preview = (await userApi.get(path.value, options())).data.data
    if (preview.value && preview.value.status !== result.status) changed.value = true
    preview.value = result
    method.value = result.method || (result.methods?.length === 1 ? result.methods[0] || '' : '')
  } catch {
    error.value = true
  } finally {
    busy.value = false
  }
}
watch([() => props.order.status, () => props.adminAssist, () => props.assistData], ([status, assist, assistData]) => {
  if (assist) {
    preview.value = assistData
    method.value = assistData?.method || (assistData?.methods?.length === 1 ? assistData.methods[0] || '' : '')
    return
  }
  if (['paid', 'fulfilling', 'refund_pending', 'refunded'].includes(status || '')) void refresh()
  else preview.value = undefined
}, { immediate: true })

async function submit() {
  if (!valid.value || busy.value || preview.value?.number) return
  if (props.adminAssist) {
    toast.info(t('orderDetail.adminAssistReadOnly'))
    return
  }
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  busy.value = true
  error.value = false
  try {
    preview.value = (await userApi.post(path.value, {
      method: method.value, reason: reason.value, note: note.value.trim(),
    }, options())).data.data
    method.value = preview.value?.method || ''
    changed.value = true
  } catch {
    error.value = true
    agreed.value = false
  } finally {
    busy.value = false
  }
}
function close() {
  if (busy.value) return
  open.value = false
  agreed.value = false
  if (changed.value) window.location.reload()
}
</script>

<template>
  <template v-if="preview && (preview.number || preview.methods?.length)">
    <button type="button" aria-haspopup="dialog"
      class="inline-flex items-center gap-2 border border-border bg-card text-sm font-semibold text-foreground transition-colors hover:border-primary/50 hover:bg-muted"
      :class="compact ? 'h-9 rounded-full px-3' : 'mt-2 w-full rounded-2xl px-4 py-3'"
      @click="open = true">
      <RotateCcw class="size-4 shrink-0 text-primary" />{{ title }}
      <span v-if="!compact" class="ml-auto text-xs font-normal text-muted-foreground">{{ label }}</span>
      <ChevronRight v-if="!compact" class="size-4" />
    </button>
    <TicketDialog v-if="open" :title="title" :description="order.order_no" @dismiss="close">
      <form class="flex min-h-0 flex-1 flex-col text-sm" @submit.prevent="submit">
        <div class="flex-1 space-y-5 overflow-auto p-5 sm:p-6">
          <div class="rounded-2xl bg-muted p-4">
            <div class="text-xs text-muted-foreground">{{ t('selfRefund.full') }}</div>
            <div class="mt-1 text-2xl font-bold tabular-nums">{{ preview.amount }} {{ preview.currency }}</div>
            <div v-if="preview.number" class="mt-3 space-y-1" aria-live="polite">
              <p class="font-semibold text-primary">{{ label }}</p>
              <p class="break-all text-xs text-muted-foreground">{{ preview.number }}</p>
              <p>{{ t('selfRefund.' + preview.method) }}</p>
            </div>
          </div>
          <fieldset v-if="!preview.number" class="space-y-2">
            <legend class="font-semibold">{{ t('selfRefund.destination') }}</legend>
            <label v-for="key in preview.methods" :key="key" class="flex cursor-pointer items-center gap-3 rounded-xl border p-4"
              :class="key === method && 'border-primary bg-primary/5'">
              <component :is="key === 'wallet' ? Wallet : CreditCard" class="size-5" />
              <span class="flex-1 font-medium">{{ t('selfRefund.' + key) }}</span>
              <input v-model="method" type="radio" name="destination" :value="key" required />
            </label>
          </fieldset>
          <div v-if="method === 'original' && Number(preview.wallet) > 0" class="rounded-xl border p-3 tabular-nums">
            <p class="flex justify-between">{{ t('selfRefund.wallet') }} <b>{{ preview.wallet }} {{ preview.currency }}</b></p>
            <p class="flex justify-between">{{ t('selfRefund.original') }} <b>{{ preview.online }} {{ preview.currency }}</b></p>
          </div>
          <template v-if="!preview.number">
            <label class="block font-semibold">{{ t('selfRefund.reason') }}
              <select v-model="reason" required class="mt-2 block w-full rounded-xl border bg-card p-3 font-normal">
                <option disabled value="">{{ t('selfRefund.choose') }}</option>
                <option v-for="key in reasons" :key="key" :value="key">{{ t('selfRefund.' + key) }}</option>
              </select>
            </label>
            <textarea v-model="note" :required="reason === 'other'" maxlength="300" rows="3"
              :placeholder="t('selfRefund.note')" :aria-label="t('selfRefund.note')" class="w-full resize-none rounded-xl border bg-card p-3" />
            <p v-if="preview.review" class="text-muted-foreground">{{ t('selfRefund.review') }}</p>
            <label class="flex items-start gap-2 leading-6">
              <input v-model="agreed" type="checkbox" required class="mt-1 size-4 shrink-0" />{{ t('selfRefund.confirm') }}
            </label>
          </template>
          <p v-else class="leading-6 text-muted-foreground">{{ t('selfRefund.' + (preview.status === 'refunded' ? 'done' : preview.status === 'rejected' ? 'denied' : 'wait')) }}</p>
          <p v-if="error" role="alert" class="text-destructive">{{ t('selfRefund.error') }}</p>
        </div>
        <footer class="border-t p-5">
          <button v-if="preview.number || error" type="button" :disabled="busy" class="w-full rounded-full border py-3 font-semibold" @click="refresh">{{ t('selfRefund.refresh') }}</button>
          <button v-else type="submit" :disabled="busy || !valid" class="w-full rounded-full bg-primary py-3 font-semibold text-primary-foreground disabled:opacity-50">{{ t('selfRefund.submit') }}</button>
        </footer>
      </form>
    </TicketDialog>
  </template>
</template>
