<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, ChevronDown, Flag, History, LockKeyhole, MailWarning, MessagesSquare, RefreshCw, Send, UserRoundCheck } from 'lucide-vue-next'
import { ticketAPI, type TicketAction, type TicketDetail, type TicketList, type TicketMessage } from '@/api/tickets'
import { useAdminAuthStore } from '@/stores/auth'
import { formatDate } from '@/utils/format'
import { unsafeTicketText as unsafe } from '@/utils/tickets'
import { notifySuccess } from '@/utils/notify'
import { Button } from '@/components/ui/button'
import { Textarea } from '@/components/ui/textarea'
import TicketOrder from './TicketOrder.vue'
import TicketComposerTools from './TicketComposerTools.vue'
import TicketAttachments from './TicketAttachments.vue'

const props = defineProps<{
  id: number
  adminId: number
  agents: TicketList['agents']
  mode: TicketList['mode']
}>()
const emit = defineEmits<{ back: []; refresh: []; read: [id: number, seq: number] }>()
const { t, te } = useI18n()
const auth = useAdminAuthStore()
const data = ref<TicketDetail>()
const ticket = computed(() => data.value?.ticket)
const business = computed(() => ticket.value?.business || 'order')
const owner = computed(() => !ticket.value?.assignee_id || ticket.value.assignee_id === props.adminId)
const enabled = computed(() => props.mode !== 'off' && data.value && data.value.mode !== 'off')
const editable = computed(() => enabled.value && ticket.value?.status !== 'closed')
const actionAllowed = (key: string) => auth.hasPermission('POST:/admin/tickets/:id/' + key)
const tabs = [
  { key: 'messages', icon: MessagesSquare },
  { key: 'notes', icon: LockKeyhole },
  { key: 'events', icon: History },
] as const
const tab = ref<typeof tabs[number]['key']>('messages')
const thread = ref<HTMLElement>()
const messages = ref<TicketMessage[]>([])
const hasMore = ref(false)
const earlier = ref(false)
const loading = ref(false)
const failed = ref(false)
const submitting = ref(false)
const changed = ref(false)
const drafts = ref({ messages: '', notes: '' })
const files = ref<{ messages: File[]; notes: File[] }>({ messages: [], notes: [] })
const canUpload = computed(() => !!data.value?.attachments_enabled)
const imageBlocked = computed(() => !canUpload.value && tab.value !== 'events' && files.value[tab.value].length > 0)
const replies = computed(() => (data.value?.quick_replies ?? [])
  .filter(item => !item.category || item.category === ticket.value?.category)
  .sort((a, b) => Number(!a.category) - Number(!b.category)))
const outcome = ref('processing')
const wantsEmail = ref(true)
const emailReply = computed({
  get: () => data.value?.email_enabled === true && wantsEmail.value,
  set: (checked: boolean) => { wantsEmail.value = checked },
})
const operation = ref<'assign' | 'priority' | 'close'>()
const reason = ref('')
const assignee = ref(0)
const priority = computed(() => ticket.value?.priority === 'normal' ? 'urgent' : 'normal')
const eligible = computed(() => props.agents.filter(agent => agent.id !== ticket.value?.assignee_id))
const canPost = computed(() => editable.value && (
  tab.value === 'notes' && actionAllowed('notes') ||
  tab.value === 'messages' && owner.value && actionAllowed('messages')
))
const body = computed(() => tab.value === 'events' ? '' : drafts.value[tab.value].trim())
const blocked = computed(() => submitting.value || changed.value || failed.value)
const agentName = (id: number) => props.agents.find(a => a.id === id)?.username || (id ? '#' + id : t('tickets.unassigned'))
const actorName = (row: { role: TicketMessage['role']; actor_id: number }) =>
  row.role === 'staff' ? agentName(row.actor_id) : t('tickets.' + row.role)

let disposed = false
let request = 0
let readSeq = 0
let timer: number
function nearBottom() {
  const el = thread.value
  return el && el.scrollHeight - el.scrollTop - el.clientHeight < 30
}

async function markRead() {
  const row = ticket.value
  if (!row?.unread || !enabled.value || document.hidden || tab.value !== 'messages' ||
      !nearBottom() || readSeq >= row.last_seq || !actionAllowed('read')) return
  readSeq = row.last_seq
  try {
    await ticketAPI.read(props.id, row.last_seq)
    if (!disposed) emit('read', props.id, row.last_seq)
  } catch {
    if (readSeq === row.last_seq) readSeq = 0
  }
}

async function showLatest() {
  await nextTick()
  if (thread.value && tab.value === 'messages') {
    thread.value.scrollTop = thread.value.scrollHeight
    markRead()
  }
}

function switchTab(key: typeof tab.value) {
  if (submitting.value) return
  tab.value = key
  showLatest()
}

async function refresh(poll = false) {
  const serial = ++request
  loading.value = true
  const scroll = !poll || nearBottom()
  try {
    const next = await ticketAPI.detail(props.id)
    if (disposed || serial !== request || next.ticket.id !== props.id) return
    if (poll && ticket.value?.version !== next.ticket.version &&
        (drafts.value.messages.trim() || drafts.value.notes.trim() || files.value.messages.length || files.value.notes.length || operation.value)) {
      // Keep the draft bound to its original version until the agent checks the update.
      changed.value = true
      return
    }
    const first = next.messages[0]?.seq ?? 1
    const contiguous = messages.value.length > 0 && first <= messages.value[messages.value.length - 1]!.seq + 1
    const retained = contiguous ? messages.value.filter(m => m.seq < first) : []
    messages.value = [...retained, ...next.messages]
    hasMore.value = retained.length ? retained[0]!.seq > 1 : next.has_more
    data.value = next
    failed.value = changed.value = false
    if (scroll) showLatest()
  } catch {
    if (serial === request) failed.value = true
  } finally {
    if (serial === request) loading.value = false
  }
}

async function loadEarlier() {
  const first = messages.value[0]?.seq
  if (!first || earlier.value || !hasMore.value) return
  earlier.value = true
  try {
    const page = await ticketAPI.earlier(props.id, first)
    if (disposed || first !== messages.value[0]?.seq) return
    const el = thread.value
    const height = el?.scrollHeight ?? 0
    messages.value.unshift(...page.messages)
    hasMore.value = page.has_more
    await nextTick()
    if (el) el.scrollTop += el.scrollHeight - height
  } catch {
    // Preserve the visible conversation and leave retry available.
  } finally {
    earlier.value = false
  }
}

function showOperation(key?: typeof operation.value) {
  operation.value = key
  reason.value = ''
  assignee.value = 0
}

const attempts = new Map<string, { fingerprint: string; id: string; images?: File[] }>()
async function submit(action: TicketAction, fields: Record<string, string | number | boolean> = {}) {
  if (!editable.value || !ticket.value || blocked.value || !actionAllowed(action)) return
  const payload = { ...fields, version: ticket.value.version }
  const fingerprint = JSON.stringify(payload)
  const previous = attempts.get(action)
  const images = action === 'messages' || action === 'notes' ? files.value[action] : undefined
  const id = previous?.fingerprint === fingerprint && previous.images === images ? previous.id
    : Array.from(crypto.getRandomValues(new Uint8Array(16)), byte => byte.toString(16).padStart(2, '0')).join('')
  attempts.set(action, { fingerprint, id, images })
  submitting.value = true
  request++
  try {
    await ticketAPI.submit(props.id, action, { ...payload, request_id: id }, images)
    if (disposed) return
    attempts.delete(action)
    if (action === 'messages' || action === 'notes') {
      drafts.value[action] = ''
      files.value[action] = []
    }
    if (action === 'messages') {
      outcome.value = 'processing'
      wantsEmail.value = true
    }
    showOperation()
    notifySuccess(t('admin.common.operationSuccess'))
    emit('refresh')
    await refresh()
  } catch {
    // A lost response and a version conflict both require re-reading the current state.
    if (!disposed) await refresh(true)
  } finally {
    submitting.value = false
  }
}

function insertReply(text: string) {
  if (tab.value !== 'messages' || submitting.value) return
  const draft = drafts.value.messages
  const updated = draft ? draft + '\n' + text : text
  if (updated.length <= 2000) drafts.value.messages = updated
}

function send() {
  if (!canPost.value || !body.value || unsafe(body.value) || imageBlocked.value || operation.value) return
  if (tab.value === 'notes') submit('notes', { body: body.value })
  if (tab.value === 'messages') submit('messages', { body: body.value, action: outcome.value, email_reply: emailReply.value })
}

function applyOperation() {
  const text = reason.value.trim()
  if (!text || unsafe(text)) return
  if (operation.value === 'close' && owner.value) submit('close', { reason: text })
  if (operation.value === 'priority') submit('priority', { priority: priority.value, reason: text })
  if (operation.value === 'assign' && eligible.value.some(a => a.id === assignee.value)) {
    submit('assign', { assignee_id: assignee.value, reason: text })
  }
}

async function retry() {
  if (!enabled.value || blocked.value || !actionAllowed('retry')) return
  submitting.value = true
  try {
    await ticketAPI.retry(props.id)
    if (!disposed) {
      notifySuccess(t('admin.common.operationSuccess'))
      await refresh()
    }
  } catch {
    // Errors are displayed by the shared client.
  } finally {
    submitting.value = false
  }
}

onMounted(() => {
  refresh()
  timer = window.setInterval(() => {
    if (!document.hidden && !loading.value && !earlier.value && !blocked.value && enabled.value) refresh(true)
  }, 30000)
  document.addEventListener('visibilitychange', markRead)
})
onUnmounted(() => {
  disposed = true
  clearInterval(timer)
  document.removeEventListener('visibilitychange', markRead)
})
</script>

<template>
  <section class="flex min-w-0 flex-col">
    <div class="flex flex-wrap items-center gap-2 border-b px-4 py-2">
      <Button variant="ghost" size="icon-sm" class="lg:hidden" :aria-label="t('tickets.back')" @click="emit('back')"><ArrowLeft /></Button>
      <template v-if="ticket">
        <h2 class="break-all text-sm font-semibold">{{ ticket.ticket_no }}</h2>
        <span class="rounded-full bg-muted px-2.5 py-1 text-xs">{{ t('tickets.status.' + ticket.status) }}</span>
        <span v-if="ticket.priority === 'urgent'" class="flex items-center gap-1 text-xs text-destructive">
          <Flag class="size-3.5 fill-current" />{{ t('tickets.urgent') }}
        </span>
      </template>
      <Button variant="ghost" size="icon-sm" class="ml-auto" :aria-label="t('admin.common.refresh')"
        :disabled="submitting || loading" @click="refresh()"><RefreshCw :class="{ 'animate-spin': loading }" /></Button>
    </div>
    <div v-if="failed || changed" class="flex items-center justify-between gap-2 border-b bg-muted/50 px-4 py-2 text-sm" role="alert">
      {{ t(failed ? 'tickets.loadFailed' : 'tickets.changed') }}
      <Button size="sm" variant="outline" :disabled="loading" @click="refresh()">{{ t('admin.common.refresh') }}</Button>
    </div>
    <div v-if="loading && !data" class="m-4 h-32 animate-pulse rounded-lg bg-muted" />
    <template v-if="data && ticket">
      <div class="flex flex-wrap items-center gap-2 border-b px-4 py-3 text-xs">
        <div class="mr-auto">
          <div class="flex flex-wrap items-center gap-2 text-sm font-semibold">
            <span class="rounded bg-primary/5 px-1.5 py-0.5 text-xs font-medium text-primary">{{ t('tickets.business.' + business) }}</span>
            {{ t('tickets.categories.' + ticket.category) }}
          </div>
          <p class="mt-1 text-muted-foreground">{{ t('tickets.assignee') }} · {{ agentName(ticket.assignee_id) }}</p>
          <p v-if="ticket.due_at" class="mt-1" :class="ticket.overdue ? 'font-medium text-destructive' : 'text-muted-foreground'">
            {{ t(ticket.overdue ? 'tickets.service.pastDue' : 'tickets.service.due', { at: formatDate(ticket.due_at) }) }}
          </p>
        </div>
        <template v-if="editable && !operation">
          <Button v-if="ticket.status === 'pending' && !ticket.assignee_id && actionAllowed('claim')" size="sm" :disabled="blocked" @click="submit('claim')">
            <UserRoundCheck />{{ t('tickets.claim') }}
          </Button>
          <Button v-if="eligible.length && actionAllowed('assign')" size="sm" variant="outline" :disabled="blocked" @click="showOperation('assign')">
            {{ t('tickets.assign') }}
          </Button>
          <Button v-if="actionAllowed('priority')" size="sm" variant="outline" :disabled="blocked" @click="showOperation('priority')">
            {{ t('tickets.set.' + priority) }}
          </Button>
          <Button v-if="owner && actionAllowed('close')" size="sm" variant="ghost" class="text-destructive" :disabled="blocked" @click="showOperation('close')">
            {{ t('tickets.close') }}
          </Button>
        </template>
      </div>
      <form v-if="operation && editable" class="space-y-3 border-b bg-muted/40 p-4" @submit.prevent="applyOperation">
        <div class="flex flex-wrap items-center gap-3">
          <label for="ticket-reason" class="text-sm font-semibold">{{ t('tickets.' + (operation === 'priority' ? 'set.' + priority : operation)) }}</label>
          <select v-if="operation === 'assign'" v-model="assignee" :aria-label="t('tickets.assignee')" :disabled="submitting">
            <option :value="0" disabled>{{ t('tickets.assignee') }}</option>
            <option v-for="agent in eligible" :key="agent.id" :value="agent.id">{{ agent.username }}</option>
          </select>
        </div>
        <Textarea id="ticket-reason" v-model="reason" rows="2" maxlength="300" required :disabled="submitting"
          class="bg-background" :placeholder="t(operation === 'close' ? 'tickets.publicReason' : 'tickets.reason')" />
        <div class="flex flex-wrap items-center justify-end gap-2 text-xs">
          <span v-if="unsafe(reason)" class="mr-auto text-destructive">{{ t('tickets.sensitive') }}</span>
          <span v-else-if="operation === 'close'" class="mr-auto text-destructive">{{ t('tickets.publicReason') }}</span>
          <Button variant="outline" type="button" size="sm" :disabled="submitting" @click="showOperation()">{{ t('admin.common.cancel') }}</Button>
          <Button type="submit" size="sm" :variant="operation === 'close' ? 'destructive' : 'default'"
            :disabled="blocked || !reason.trim() || unsafe(reason) || (operation === 'assign' && !assignee) || (operation === 'close' && !owner)">
            {{ t('admin.common.confirm') }}
          </Button>
        </div>
      </form>
      <div v-if="data.failed_notifications > 0" class="flex flex-wrap items-center gap-2 border-b px-4 py-2 text-xs text-destructive">
        <MailWarning class="size-4" />{{ t('tickets.notificationError', { n: data.failed_notifications }) }}
        <Button v-if="enabled && actionAllowed('retry')" variant="outline" size="sm" class="ml-auto" :disabled="blocked" @click="retry">
          {{ t('tickets.retry') }}
        </Button>
      </div>
      <div class="grid min-w-0 flex-1 2xl:grid-cols-[minmax(0,1fr)_14rem]">
        <details class="min-w-0 border-b px-4 2xl:hidden">
          <summary class="flex cursor-pointer items-center gap-2 py-3 text-xs">
            <span class="truncate text-muted-foreground">{{ business === 'order' ? ticket.product || ticket.order_no
              : ticket.reference_no || t('tickets.member', { id: ticket.user_id }) }}</span>
            <span class="ml-auto shrink-0 font-medium">{{ t(business === 'order' ? 'admin.orders.detailTitle' : 'tickets.business.details') }}</span><ChevronDown class="size-4" />
          </summary>
          <TicketOrder :ticket="ticket" :order="data.order" :source="data.source" />
        </details>
        <div class="flex min-w-0 flex-col">
          <div class="flex flex-wrap gap-1 border-b px-3 py-2">
            <Button v-for="item in tabs" :key="item.key" size="sm" :aria-pressed="tab === item.key"
              :variant="tab === item.key ? 'secondary' : 'ghost'" :disabled="submitting" @click="switchTab(item.key)">
              <component :is="item.icon" />{{ t('tickets.' + item.key) }}
              <span v-if="item.key === 'notes' && data.notes?.length" class="text-muted-foreground">{{ data.notes.length }}</span>
            </Button>
          </div>
          <div ref="thread" :key="tab" class="h-[max(18rem,calc(100dvh-39rem))] flex-1 basis-auto space-y-4 overflow-y-auto p-4"
            :class="tab === 'notes' ? 'bg-amber-500/5' : 'bg-muted/20'" @scroll.passive="markRead">
            <template v-if="tab === 'messages'">
              <div v-if="hasMore && auth.hasPermission('GET:/admin/tickets/:id/messages')" class="text-center">
                <Button size="sm" variant="outline" :disabled="earlier" @click="loadEarlier">{{ t('tickets.earlier') }}</Button>
              </div>
              <article v-for="msg in messages" :key="msg.seq" class="flex flex-col gap-1.5"
                :class="msg.role === 'staff' ? 'items-end' : 'items-start'">
                <div class="flex flex-wrap gap-2 text-xs text-muted-foreground">
                  <span class="font-medium">{{ actorName(msg) }}</span><time>{{ formatDate(msg.created_at) }}</time>
                </div>
                <p class="max-w-[90%] whitespace-pre-wrap rounded-xl border px-3.5 py-2.5 text-sm leading-6 [overflow-wrap:anywhere]"
                  :class="msg.role === 'staff' ? 'rounded-tr-sm bg-primary text-primary-foreground' : 'rounded-tl-sm bg-background'">{{ msg.body }}</p>
                <TicketAttachments v-if="msg.attachments?.length" :id="id" :images="msg.attachments" />
              </article>
            </template>
            <template v-else-if="tab === 'notes'">
              <p class="text-xs font-medium text-amber-800 dark:text-amber-300">{{ t('tickets.private') }}</p>
              <article v-for="(note, index) in data.notes" :key="index" class="rounded-lg border border-amber-500/30 bg-card p-3">
                <div class="text-xs text-muted-foreground">{{ agentName(note.actor_id) }} · {{ formatDate(note.created_at) }}</div>
                <p class="mt-2 whitespace-pre-wrap text-sm [overflow-wrap:anywhere]">{{ note.body }}</p>
                <TicketAttachments v-if="note.attachments?.length" :id="id" :images="note.attachments" />
              </article>
            </template>
            <template v-else>
              <article v-for="(event, index) in data.events" :key="index" class="space-y-1 border-l-2 pl-3 text-sm">
                <p class="text-xs text-muted-foreground">{{ actorName(event) }} · {{ formatDate(event.created_at) }}</p>
                <p>
                  {{ te('tickets.history.' + event.action) ? t('tickets.history.' + event.action) : t('tickets.events') }}
                  <span v-if="event.action === 'assign'">{{ agentName(Number(event.from)) }} → {{ agentName(Number(event.to)) }}</span>
                  <span v-if="event.action === 'priority'">{{ t('tickets.' + event.from) }} → {{ t('tickets.' + event.to) }}</span>
                </p>
                <p v-if="event.reason" class="whitespace-pre-wrap text-muted-foreground [overflow-wrap:anywhere]">{{ event.reason }}</p>
              </article>
            </template>
          </div>
          <div v-if="ticket.status === 'closed'" class="border-t p-4 text-center text-sm text-muted-foreground">
            {{ ticket.close_reason && te('tickets.end.' + ticket.close_reason) ? t('tickets.end.' + ticket.close_reason) : t('tickets.status.closed') }}
          </div>
          <form v-else-if="canPost && tab !== 'events' && !operation" :key="tab" class="space-y-2 border-t p-3"
            :class="{ 'border-amber-500/40 bg-amber-500/5': tab === 'notes' }" @submit.prevent="send">
            <TicketComposerTools v-model:images="files[tab]" :upload="canUpload" :disabled="submitting"
              :replies="tab === 'messages' ? replies : undefined" :draft="drafts[tab]" @insert="insertReply" />
            <Textarea v-model="drafts[tab]" rows="3" maxlength="2000" :disabled="submitting"
              :aria-label="t('tickets.' + tab)" :placeholder="t(tab === 'notes' ? 'tickets.noteHint' : 'tickets.replyHint')" />
            <div class="flex flex-wrap items-center gap-2 text-xs">
              <select v-if="tab === 'messages'" v-model="outcome" :aria-label="t('tickets.afterReply')" :disabled="submitting">
                <option v-for="key in ['processing', 'waiting_customer', 'resolved']" :key="key" :value="key">{{ t('tickets.outcome.' + key) }}</option>
              </select>
              <span v-if="unsafe(body)" class="text-destructive" role="alert">{{ t('tickets.sensitive') }}</span>
              <span v-else class="text-muted-foreground">{{ body.length }}/2000</span>
              <div class="ml-auto flex flex-wrap items-center justify-end gap-x-3 gap-y-1">
                <label v-if="tab === 'messages'" class="flex min-h-8 items-center gap-1.5"
                  :class="data.email_enabled && !submitting ? 'cursor-pointer' : 'cursor-not-allowed text-muted-foreground'">
                  <input v-model="emailReply" type="checkbox" :disabled="submitting || !data.email_enabled" class="size-4 shrink-0 accent-primary" />
                  {{ t(data.email_enabled ? 'tickets.emailReply' : 'tickets.emailReplyDisabled') }}
                </label>
                <Button type="submit" size="sm" :class="{ 'bg-amber-700 text-white hover:bg-amber-800': tab === 'notes' }"
                  :disabled="blocked || !body || unsafe(body) || imageBlocked">
                  <Send v-if="tab === 'messages'" /><LockKeyhole v-else />
                  {{ t(tab === 'notes' ? 'tickets.addNote' : ticket.assignee_id ? 'tickets.send' : 'tickets.claimReply') }}
                </Button>
              </div>
            </div>
          </form>
          <p v-else-if="editable && !owner && tab === 'messages' && !operation" class="border-t p-4 text-xs text-muted-foreground">
            {{ t('tickets.otherOwner', { name: agentName(ticket.assignee_id) }) }}
          </p>
        </div>
        <TicketOrder class="hidden border-l 2xl:block" :ticket="ticket" :order="data.order" :source="data.source" />
      </div>
    </template>
  </section>
</template>

<style scoped>
select {
  max-width: 100%;
  height: 2rem;
  padding-inline: 0.5rem;
  border: 1px solid var(--input);
  border-radius: calc(var(--radius) - 2px);
  background: var(--background);
  font-size: 0.8125rem;
}
</style>
