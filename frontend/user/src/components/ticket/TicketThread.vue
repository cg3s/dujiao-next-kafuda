<script setup lang="ts">
import { computed, nextTick, onMounted, onScopeDispose, ref, shallowRef } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import { Check, ChevronDown, RefreshCw, Send, ShieldCheck } from 'lucide-vue-next'
import { Button } from '../ui/button'
import { Badge } from '../ui/badge'
import { ApiRequestError } from '../../api/client'
import { ticketAPI, type Ticket, type TicketDetail, type TicketScope } from '../../api/ticket'
import { useTicketStore } from '../../stores/ticket'
import { useTicketPolling } from '../../composables/useTicketList'
import { toast } from '../../composables/useToast'
import { isMemberView } from '../../utils/memberView'
import { ticketReplyDraft, ticketRequestKey, ticketTextError, ticketTone } from '../../utils/ticket'
import { orderStatusLabel } from '../../utils/status'
import TicketHours from './TicketHours.vue'
import TicketImage from './TicketImage.vue'
import TicketImagePicker from './TicketImagePicker.vue'
import TicketSourceSummary from './TicketSourceSummary.vue'

const props = defineProps<{ ticketNo: string; scope?: TicketScope; canCreate?: boolean }>()
const emit = defineEmits<{ updated: []; create: [related: string]; followUp: [ticket: Ticket] }>()
const store = useTicketStore()
const { t, te, locale } = useI18n()
const api = ticketAPI(props.scope)
const detail = ref<TicketDetail>()
const ticket = computed(() => detail.value?.ticket)
const order = computed(() => detail.value?.order)
const loading = ref(false)
const sending = ref(false)
const error = ref('')
const actionError = ref('')
const draft = ref('')
const images = shallowRef<File[]>([])
const checking = ref(false)
const confirming = ref(false)
const timeline = ref<HTMLElement>()
const reply = ticketReplyDraft()
const closeKey = ticketRequestKey()
let disposed = false
let lastRead = 0
onScopeDispose(() => { disposed = true })

function formatDate(value: string) {
  return new Date(value).toLocaleString(locale.value)
}

function progress(stage: string) {
  for (const namespace of ['directPurchase.progress.', 'hostedRecharge.progress.', 'hostedRecharge.progressStages.']) {
    if (te(namespace + stage)) return t(namespace + stage)
  }
  return t('tickets.unknown')
}

async function markRead() {
  if (isMemberView()) return
  const current = ticket.value
  if (!current?.unread || current.last_seq <= lastRead || disposed || document.hidden) return
  lastRead = current.last_seq
  try {
    await api.read(current.ticket_no, current.last_seq)
    if (!disposed) emit('updated')
  } catch {
    if (lastRead === current.last_seq) lastRead = 0
  }
}
useEventListener(document, 'visibilitychange', markRead)

async function load(toBottom = false) {
  if (disposed || loading.value) return false
  loading.value = true
  try {
    const result = await api.detail(props.ticketNo)
    if (disposed) return false
    const el = timeline.value
    const nearBottom = !el || el.scrollHeight - el.scrollTop - el.clientHeight < 48
    const previous = detail.value
    // Retain older pages when polling without concealing a gap after a burst of new messages.
    const first = result.messages[0]?.seq
    if (previous?.messages[0] && first && first <= previous.ticket.last_seq + 1 && previous.messages[0].seq < first) {
      result.messages = [...previous.messages.filter(item => item.seq < first), ...result.messages]
      result.has_more = previous.has_more
    }
    if (previous && previous.ticket.version !== result.ticket.version) confirming.value = false
    if (!result.attachments_enabled && images.value.length) {
      images.value = []
      reply.clear()
      actionError.value = t('tickets.images.disabled')
    }
    detail.value = result
    error.value = ''
    await nextTick()
    if (timeline.value && (toBottom || nearBottom)) timeline.value.scrollTop = timeline.value.scrollHeight
    void markRead()
    return true
  } catch (e) {
    error.value = (e as Error).message
    if (e instanceof ApiRequestError && [401, 403, 404].includes(e.status ?? 0)) detail.value = undefined
    return false
  } finally {
    loading.value = false
  }
}

async function older() {
  const box = timeline.value
  const page = detail.value
  if (!box || !page?.messages[0] || loading.value || sending.value) return
  loading.value = true
  try {
    const result = await api.older(props.ticketNo, page.messages[0].seq)
    const height = box.scrollHeight
    page.messages.unshift(...result.messages)
    page.has_more = result.has_more
    error.value = ''
    await nextTick()
    box.scrollTop += box.scrollHeight - height
  } catch (e) {
    error.value = (e as Error).message
  } finally {
    loading.value = false
  }
}

async function submit(close = false) {
  if (sending.value || checking.value || loading.value || !ticket.value || ticket.value.status === 'closed') return
  const version = ticket.value.version
  const body = draft.value.trim()
  const invalid = !close && ticketTextError(body, false)
  if (invalid) {
    actionError.value = t('tickets.' + invalid)
    return
  }
  if (isMemberView()) {
    toast.info(t('memberView.readOnlyAction'))
    return
  }
  sending.value = true
  actionError.value = ''
  try {
    if (close) await api.close(props.ticketNo, { version, request_id: closeKey({ version }) })
    else await api.reply(props.ticketNo, reply.prepare(body, version, images.value), images.value)
    reply.clear()
    images.value = []
    confirming.value = false
    draft.value = ''
    if (!disposed) emit('updated')
    await load(true)
  } catch (e) {
    const conflict = e instanceof ApiRequestError && e.status === 409
    if (conflict) reply.clear()
    actionError.value = conflict ? t('tickets.conflict') : (e as Error).message
    if (conflict) await load()
  } finally {
    sending.value = false
  }
}

onMounted(() => load(true))
useTicketPolling(() => ticket.value?.status !== 'closed' && !sending.value, !!props.scope?.guest, load)
</script>

<template>
  <div v-if="error" role="alert" class="flex items-center justify-between gap-2 px-5 py-3 text-sm text-destructive">
    {{ error }}
    <Button size="sm" variant="outline" :disabled="loading" @click="load()">{{ t('errorBoundary.retry') }}</Button>
  </div>
  <div v-if="loading && !ticket" class="p-6 text-sm text-muted-foreground">{{ t('common.loading') }}</div>
  <template v-if="detail && ticket">
    <div ref="timeline" class="min-h-0 flex-1 space-y-4 overflow-y-auto overscroll-contain bg-muted/35 px-4 py-5 sm:px-6">
      <div class="rounded-2xl border bg-card p-4 text-sm">
        <div class="flex flex-wrap items-center gap-2">
          <strong>
            <template v-if="ticket.business && ticket.business !== 'order'">{{ t('tickets.businesses.' + ticket.business) }} · </template>
            {{ t('tickets.categories.' + ticket.category) }}
          </strong>
          <Badge :variant="ticketTone(ticket.status)" class="rounded-full">{{ t('tickets.status.' + ticket.status) }}</Badge>
          <Button type="button" size="icon-sm" variant="ghost" class="ml-auto" :aria-label="t('tickets.refresh')" :disabled="loading || sending" @click="load()">
            <RefreshCw :class="{ 'animate-spin': loading }" />
          </Button>
        </div>
        <p class="mt-1 text-sm leading-relaxed">{{ t('tickets.next.' + ticket.status) }}</p>
        <p v-if="ticket.close_due_at && ticket.status === 'resolved'" class="mt-1 text-xs text-muted-foreground">
          {{ t('tickets.deadline', { date: formatDate(ticket.close_due_at) }) }}
        </p>
        <p v-if="ticket.closed_at" class="mt-1 text-xs text-muted-foreground">
          {{ formatDate(ticket.closed_at) }} · {{ t('tickets.reason.' + (ticket.close_reason || 'staff')) }}
        </p>
        <p v-if="scope?.guest" class="mt-1 text-xs text-muted-foreground">{{ t('tickets.guestHint') }}</p>
        <TicketHours v-if="ticket.status !== 'closed'" class="mt-3" :hours="detail.hours" />
        <div v-if="ticket.business && ticket.business !== 'order'" class="mt-3 space-y-2 text-xs">
          <p v-if="ticket.related_ticket_no" class="text-muted-foreground">{{ t('tickets.related') }} · {{ ticket.related_ticket_no }}</p>
          <TicketSourceSummary v-if="detail.source" :source="detail.source" />
          <p v-else-if="ticket.reference_type && ticket.reference_no" class="break-all text-muted-foreground">
            {{ t('tickets.sources.' + ticket.reference_type) }} · {{ ticket.reference_no }}
          </p>
        </div>
        <details v-else-if="ticket.order_no" class="mt-3 border-t pt-3 text-xs">
          <summary class="flex cursor-pointer items-center gap-2">
            <span class="flex-1 truncate font-medium">{{ ticket.product || t('orderDetail.title') }}</span>
            <span class="text-muted-foreground">{{ t('tickets.summary') }}</span><ChevronDown class="size-4" />
          </summary>
          <div class="mt-3 space-y-1.5 break-all text-muted-foreground">
            <p>{{ t('orders.orderNo') }} · {{ ticket.order_no }}</p>
            <p v-if="ticket.related_ticket_no">{{ t('tickets.related') }} · {{ ticket.related_ticket_no }}</p>
            <template v-if="order">
              <p>{{ orderStatusLabel(t, order.status) }} · {{ order.amount }} {{ order.currency }}</p>
              <p v-if="order.paid_at">{{ t('orderDetail.paidAtLabel') }} · {{ formatDate(order.paid_at) }}</p>
              <p v-if="order.region || ticket.category === 'direct'">{{ t('orderDetail.rechargeRegion') }} · {{ order.region || t('tickets.unknown') }}</p>
              <p v-if="order.direct_status">{{ t('directPurchase.progress.title') }} · {{ progress(order.direct_status) }}</p>
              <p v-if="order.invoice_status && te('tickets.invoice.' + order.invoice_status)">{{ t('tickets.invoice.' + order.invoice_status) }}</p>
            </template>
            <RouterLink v-if="!scope" :to="'/orders/' + encodeURIComponent(ticket.order_no)" class="inline-block font-semibold text-primary underline underline-offset-4">{{ t('orders.viewDetails') }}</RouterLink>
          </div>
        </details>
      </div>
      <div v-if="detail.has_more" class="text-center">
        <Button variant="outline" class="rounded-full" size="sm" :disabled="loading || sending" @click="older">{{ t('tickets.older') }}</Button>
      </div>
      <ol class="space-y-4" aria-live="polite" aria-relevant="additions">
        <li v-for="message in detail.messages" :key="message.seq" class="flex flex-col gap-1.5"
          :class="message.role === 'user' ? 'items-end' : 'items-start'">
          <div class="flex items-center gap-1.5 text-xs text-muted-foreground">
            <ShieldCheck v-if="message.role === 'staff'" class="size-4 text-emerald-600" />
            <span class="font-semibold">{{ t('tickets.roles.' + message.role) }}</span>
            <time>{{ formatDate(message.created_at) }}</time>
          </div>
          <p class="max-w-[90%] whitespace-pre-wrap rounded-2xl px-4 py-3 text-sm leading-relaxed wrap-anywhere"
            :class="message.role === 'user' ? 'rounded-tr-sm bg-primary text-primary-foreground' : 'rounded-tl-sm border bg-card'">{{ message.body }}</p>
          <div v-if="message.attachments?.length" class="flex flex-wrap gap-1.5" :class="{ 'justify-end': message.role === 'user' }">
            <TicketImage v-for="(image, index) in message.attachments" :key="image.id" :index="index"
              :fetch-image="() => api.attachment(ticketNo, image.id)" />
          </div>
        </li>
      </ol>
    </div>

    <footer class="shrink-0 space-y-3 overflow-y-auto border-t px-4 py-3 sm:px-6" :class="images.length ? 'max-h-[58%]' : 'max-h-[46%]'">
      <p v-if="actionError" role="alert" class="text-sm text-destructive">{{ actionError }}</p>
      <template v-if="ticket.status === 'closed'">
        <p v-if="draft" class="whitespace-pre-wrap text-sm wrap-anywhere">{{ t('tickets.unsent') }} · {{ draft }}</p>
        <Button v-if="canCreate" class="w-full rounded-full" @click="emit('create', ticket.ticket_no)">{{ t('tickets.followUp') }}</Button>
        <Button v-else-if="!scope && ticket.business && ticket.business !== 'order' && store.canStart(ticket.business)"
          class="w-full rounded-full" @click="emit('followUp', ticket)">{{ t('tickets.followUp') }}</Button>
        <RouterLink v-else-if="!scope && ticket.order_no && (!ticket.business || ticket.business === 'order')" :to="{ path: '/orders/' + encodeURIComponent(ticket.order_no), query: { open_ticket: '1', related: ticket.ticket_no } }"
          class="block text-center text-sm font-medium text-primary">{{ t('tickets.returnOrder') }}</RouterLink>
      </template>
      <div v-else-if="confirming" class="space-y-3">
        <p class="text-sm">{{ t(ticket.status === 'resolved' ? 'tickets.confirmResolved' : 'tickets.confirmWithdraw') }}</p>
        <div class="flex justify-end gap-2">
          <Button variant="outline" class="rounded-full" :disabled="sending" @click="confirming = false">{{ t('tickets.back') }}</Button>
          <Button class="rounded-full" :disabled="sending || loading" @click="submit(true)"><Check />{{ t('tickets.close') }}</Button>
        </div>
      </div>
      <form v-else class="space-y-2" @submit.prevent="submit()">
        <textarea v-model="draft" rows="2" :disabled="sending" autocomplete="off" :aria-label="t('tickets.reply')"
          class="block w-full resize-none rounded-xl border bg-background p-3 text-base focus-visible:outline-primary sm:text-sm"
          :placeholder="t('tickets.replyHint')" />
        <TicketImagePicker v-if="detail.attachments_enabled" v-model="images" v-model:checking="checking" :disabled="sending" />
        <p class="text-xs leading-relaxed text-muted-foreground">{{ t(detail.attachments_enabled ? 'tickets.images.safety' : 'tickets.safety') }}</p>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <Button type="button" variant="ghost" size="sm" class="rounded-full" :disabled="sending || checking || loading" @click="confirming = true">
            {{ t(ticket.status === 'resolved' ? 'tickets.confirm' : 'tickets.withdraw') }}
          </Button>
          <Button type="submit" class="rounded-full" :disabled="sending || checking || loading || !draft.trim()">
            <Send />{{ t(ticket.status === 'resolved' ? 'tickets.reopen' : 'tickets.reply') }}
          </Button>
        </div>
      </form>
    </footer>
  </template>
</template>
