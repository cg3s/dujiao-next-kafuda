<script setup lang="ts">
import { computed, ref, shallowRef, toRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ChevronDown, Send, ShieldCheck } from 'lucide-vue-next'
import { Button } from '../ui/button'
import { useOrderDisplayHelpers } from '../../composables/useOrderDisplayHelpers'
import { toast } from '../../composables/useToast'
import { isMemberView } from '../../utils/memberView'
import { ticketAPI, type TicketScope, type TicketSource } from '../../api/ticket'
import { orderRechargeRegion, type OrderDisplayData, type OrderDisplayItem } from '../../utils/orderPresentation'
import { isSingleItemDirectType } from '../../utils/directPurchase'
import { allowedCategories, serviceCategories, ticketRequestKey, ticketTargets, ticketTextError, wholeOrder, type TicketCategory, type TicketHours as SupportHours, type TicketTargetOption, type ServiceRequest } from '../../utils/ticket'
import TicketImagePicker from './TicketImagePicker.vue'
import TicketHours from './TicketHours.vue'
import TicketSourceSummary from './TicketSourceSummary.vue'

const props = defineProps<{
  scope?: TicketScope
  order?: OrderDisplayData
  categories?: TicketCategory[]
  service?: ServiceRequest
  source?: TicketSource
  targets?: TicketTargetOption[]
  related?: string
  hours?: SupportHours
  attachmentsEnabled?: boolean
  adminAssist?: boolean
}>()
const emit = defineEmits<{ open: [ticketNo: string] }>()
const { t, locale } = useI18n()
const { getLocalizedText, orderItemSkuText, statusLabel, formatMoney, formatDate, groups } = useOrderDisplayHelpers(toRef(props, 'order'))
const targets = computed(() => ticketTargets(props.targets || []))
const targetIndex = ref(-1)
const categories = computed(() => props.service ? serviceCategories(props.service) : allowedCategories(props.categories ?? [], targets.value[targetIndex.value]))
const category = ref<TicketCategory>()
const body = ref('')
const images = shallowRef<File[]>([])
const checking = ref(false)
const sending = ref(false)
const error = ref('')
const duplicate = ref('')
const requestKey = ticketRequestKey()
const draftSize = computed(() => Array.from(body.value.trim()).length)

function product(item: OrderDisplayItem) {
  return [getLocalizedText(item.title), item.sku_snapshot && orderItemSkuText(item)].filter(Boolean).join(' · ')
}

watch([category, targetIndex], () => {
  if (category.value && !categories.value.includes(category.value)) category.value = undefined
  duplicate.value = ''
  error.value = ''
})

watch(() => props.attachmentsEnabled, enabled => {
  if (!enabled && images.value.length) {
    images.value = []
    error.value = t('tickets.images.disabled')
  }
})

async function create() {
  if (sending.value || checking.value || !category.value || !categories.value.includes(category.value)) return
  const invalid = ticketTextError(body.value, true)
  if (invalid) {
    error.value = t('tickets.' + invalid)
    return
  }
  if (props.adminAssist) {
    toast.info(t('orderDetail.adminAssistReadOnly'))
    return
  }
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  sending.value = true
  error.value = ''
  const { target_type, target_id } = targets.value[targetIndex.value] ?? wholeOrder
  const payload = { ...(props.service ?? { target_type, target_id }), category: category.value, body: body.value.trim(), related_ticket_no: props.related || undefined }
  try {
    const result = await ticketAPI(props.scope).create({ ...payload, request_id: requestKey(payload, images.value) }, images.value)
    if (result.duplicate) duplicate.value = result.ticket_no
    else emit('open', result.ticket_no)
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    sending.value = false
  }
}
</script>

<template>
  <form class="flex min-h-0 flex-1 flex-col" @submit.prevent="create">
    <div class="min-h-0 flex-1 space-y-5 overflow-y-auto overscroll-contain px-4 py-5 sm:px-6">
      <TicketHours :hours="hours" />
      <TicketSourceSummary v-if="source" :source="source" />
      <details v-else-if="order" class="rounded-2xl bg-muted/60 p-4 text-sm">
        <summary class="flex cursor-pointer items-center gap-2 font-medium">
          <span class="flex-1 truncate">{{ groups[0]?.items[0] ? product(groups[0].items[0]) : t('orderDetail.title') }}</span>
          <span class="text-xs text-muted-foreground">{{ statusLabel(order.status) }}</span><ChevronDown class="size-4" />
        </summary>
        <div class="mt-3 space-y-1.5 border-t pt-3 text-xs text-muted-foreground">
          <p>{{ formatMoney(order.total_amount, order.currency) }}</p>
          <p v-if="order.paid_at">{{ t('orderDetail.paidAtLabel') }} · {{ formatDate(order.paid_at) }}</p>
          <p v-for="(item, i) in groups.flatMap(group => group.items)" :key="i">
            {{ product(item) }} × {{ item.quantity }}
            <span v-if="isSingleItemDirectType(item.fulfillment_type)"> · {{ t('orderDetail.rechargeRegion') }} {{ orderRechargeRegion(item, locale) || t('tickets.unknown') }}</span>
          </p>
          <p v-if="order.invoice_status && $te('tickets.invoice.' + order.invoice_status)">{{ t('tickets.invoice.' + order.invoice_status) }}</p>
        </div>
      </details>

      <p v-if="related" class="break-all text-xs text-muted-foreground">{{ t('tickets.related') }} · {{ related }}</p>
      <label v-if="targets.length" class="block text-sm font-semibold">
        {{ t('tickets.scope') }}
        <select v-model="targetIndex" :disabled="sending" class="mt-2 w-full rounded-xl border bg-background p-3 text-base font-normal sm:text-sm">
          <option :value="-1">{{ t('tickets.whole') }}</option>
          <option v-for="(target, i) in targets" :key="target.target_type + target.target_id" :value="i">
            {{ target.target_type === 'child' ? t('orderDetail.childOrderNo') : target.product }} {{ target.order_no }}
          </option>
        </select>
      </label>

      <fieldset :disabled="sending">
        <legend class="mb-2 text-sm font-semibold">{{ t('tickets.category') }}</legend>
        <p v-if="!categories.length" class="text-sm text-muted-foreground">{{ t('tickets.noCategory') }}</p>
        <div class="grid grid-cols-2 gap-2">
          <label v-for="item in categories" :key="item"
            class="flex cursor-pointer items-center gap-2 rounded-xl border p-3 text-sm focus-within:ring-2 focus-within:ring-ring"
            :class="category === item ? 'border-primary bg-primary/5 font-semibold text-primary' : 'hover:bg-muted'">
            <input v-model="category" type="radio" name="category" :value="item" class="size-4 shrink-0 accent-primary" required />
            {{ t('tickets.categories.' + item) }}
          </label>
        </div>
      </fieldset>

      <label class="block text-sm font-semibold">
        <span class="flex justify-between">{{ t('tickets.description') }}<span class="text-xs font-normal tabular-nums text-muted-foreground">{{ draftSize }} / 2000</span></span>
        <textarea v-model="body" required :disabled="sending" autocomplete="off" rows="6"
          class="mt-2 block w-full resize-y rounded-xl border bg-background p-3 text-base font-normal focus-visible:outline-primary sm:text-sm"
          :placeholder="t('tickets.hints.' + (category || 'other'))" />
      </label>
      <TicketImagePicker v-if="attachmentsEnabled" v-model="images" v-model:checking="checking" :disabled="sending" />
      <p class="flex gap-2 text-xs leading-relaxed text-muted-foreground"><ShieldCheck class="size-4 shrink-0" />{{ t(attachmentsEnabled ? 'tickets.images.safety' : 'tickets.safety') }}</p>
      <p v-if="scope?.guest" class="text-xs text-muted-foreground">{{ t('tickets.guestHint') }}</p>
    </div>
    <div class="shrink-0 space-y-3 border-t p-4 sm:px-6">
      <p v-if="error" role="alert" class="text-sm text-destructive">{{ error }}</p>
      <template v-if="duplicate">
        <p role="status" class="text-sm">{{ t('tickets.duplicate') }}</p>
        <Button type="button" class="w-full rounded-full" @click="emit('open', duplicate)">{{ t('tickets.view') }} · {{ duplicate }}</Button>
      </template>
      <Button v-else type="submit" class="h-11 w-full rounded-full" :disabled="sending || checking || !category || !body.trim()">
        <Send />{{ t('tickets.submit') }}
      </Button>
    </div>
  </form>
</template>
