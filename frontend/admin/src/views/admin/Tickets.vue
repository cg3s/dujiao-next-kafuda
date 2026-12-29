<script setup lang="ts">
import { queryFilters, queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, onUnmounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ChartNoAxesColumn, CheckCheck, ChevronLeft, ChevronRight, Clock3, Flag, Inbox, RefreshCw, Search, Send, Settings2, SlidersHorizontal } from 'lucide-vue-next'
import { allTicketIssues, ticketAPI, ticketBusinesses, ticketIssues, ticketQueues, ticketRecordTypes, ticketStates, type TicketBusiness, type TicketCategory, type TicketList, type TicketQueue } from '@/api/tickets'
import { useAdminAuthStore } from '@/stores/auth'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { formatDate } from '@/utils/format'
import TicketConversation from './components/TicketConversation.vue'
import TicketStatistics from './components/TicketStatistics.vue'

const route = useRoute()
const auth = useAdminAuthStore()
const { t } = useI18n()
const data = ref<TicketList>()
const queue = ref<TicketQueue>('all')
const emptyFilters = () => ({
  ticket_no: '', order_no: '', from: '', to: '', category: '', assignee_id: '', status: '', priority: '',
  business: '' as TicketBusiness | '', reference_type: '', reference_no: '', user_id: '',
})
const filters = reactive(emptyFilters())
const applied = ref(emptyFilters())
const expanded = ref(false)
const statistics = ref(false)
const page = ref(1)
const size = 20
const pages = computed(() => Math.max(1, Math.ceil((data.value?.total ?? 0) / size)))
const selectedId = ref(0)
const busy = ref(false)
const failed = ref(false)
const now = ref(Date.now())
const hasFilters = computed(() => Object.values(applied.value).some(Boolean))
const canView = computed(() => auth.hasPermission('GET:/admin/tickets/:id'))
const issues = computed<readonly string[]>(() => filters.business ? ticketIssues[filters.business] : allTicketIssues)
const recordTypes = computed(() => filters.business ? ticketRecordTypes[filters.business] : [])

function elapsed(raw: string) {
  const minutes = Math.max(0, Math.floor((now.value - Date.parse(raw)) / 60000))
  return minutes < 60
    ? t('tickets.minutes', { m: minutes })
    : t('tickets.hours', { h: Math.floor(minutes / 60), m: minutes % 60 })
}

let request = 0
async function load(target = page.value, reset = false): Promise<void> {
  const serial = ++request
  busy.value = true
  failed.value = false
  if (reset) selectedId.value = 0
  const query = Object.fromEntries(Object.entries(applied.value).filter(([, value]) => value))
  try {
    const next = await ticketAPI.list({ ...query, queue: queue.value, page: target, page_size: size })
    if (serial !== request) return
    const last = Math.max(1, Math.ceil(next.total / size))
    if (target > last) return load(last)
    data.value = next
    now.value = Date.now()
    page.value = target
  } catch {
    if (serial !== request) return
    failed.value = true
    if (reset) data.value = undefined
  } finally {
    if (serial === request) busy.value = false
  }
}

function search() {
  queue.value = 'all'
  applied.value = {
    ...filters, ticket_no: filters.ticket_no.trim(), order_no: filters.order_no.trim(),
    reference_no: filters.reference_no.trim(), user_id: filters.user_id.trim(),
  }
  load(1, true)
}

function changeBusiness() {
  filters.order_no = filters.reference_no = filters.reference_type = ''
  if (!issues.value.includes(filters.category)) filters.category = ''
  search()
}

function drillDown(from: string, to: string, category: TicketCategory | '', overdue: boolean) {
  Object.assign(filters, emptyFilters(), { from, to, category })
  applied.value = { ...filters }
  statistics.value = false
  expanded.value = true
  switchQueue(overdue ? 'overdue' : 'all')
}

function switchQueue(next: TicketQueue) {
  queue.value = next
  applied.value.status = ''
  filters.status = ''
  load(1, true)
}

function read(id: number, seq: number) {
  const row = data.value?.items?.find(item => item.id === id)
  if (row && row.last_seq <= seq) row.unread = false
}

function restoreTicketList() {
  const query = route.query
  const business = ticketBusinesses.find(key => key === query.business) ?? ''
  const userID = typeof query.user_id === 'string' && /^[1-9]\d*$/.test(query.user_id) ? query.user_id : ''
  Object.assign(filters, {
    business, user_id: userID,
    order_no: (!business || business === 'order') && typeof query.order_no === 'string' ? query.order_no : '',
    reference_type: business && ticketRecordTypes[business].find(key => key === query.reference_type) || '',
    reference_no: business && ticketRecordTypes[business].length && typeof query.reference_no === 'string' ? query.reference_no : '',
  })
  if (!issues.value.includes(filters.category)) filters.category = ''
  expanded.value = !!(userID || filters.category || filters.status || filters.priority || filters.from || filters.to)
  applied.value = { ...filters }
  void load(page.value, true)
}

useAdminQuery({
  page: queryValue(page, 'page'),
  queue: queryValue(queue, ticketQueues),
  ...queryFilters(filters, {
    business: ticketBusinesses, category: allTicketIssues, status: ticketStates,
    priority: ['normal', 'urgent'], from: 'date', to: 'date',
  }),
}, restoreTicketList, ['user_id', 'order_no', 'reference_type', 'reference_no'])
restoreTicketList()

let timer: number
onMounted(() => {
  timer = window.setInterval(() => {
    if (!document.hidden && !busy.value && data.value && data.value.mode !== 'off' && !failed.value) load()
  }, 30000)
})
onUnmounted(() => {
  request++
  clearInterval(timer)
})
</script>

<template>
  <div class="space-y-4">
    <header class="flex flex-wrap items-center gap-2">
      <h1 class="text-xl font-semibold tracking-tight">{{ t('tickets.title') }}</h1>
      <span v-if="data" class="inline-flex items-center gap-1.5 rounded-full bg-muted px-2.5 py-1 text-xs">
        <span class="size-1.5 rounded-full" :class="data.mode === 'open' ? 'bg-emerald-500' : data.mode === 'paused' ? 'bg-amber-500' : 'bg-muted-foreground'" />
        {{ t('tickets.mode.' + data.mode) }}
      </span>
      <span v-if="data?.hours?.enabled" class="text-xs text-muted-foreground">
        {{ t(data.hours.open ? 'tickets.service.online' : 'tickets.service.offline') }} · {{ data.hours.start }}–{{ data.hours.end }} ({{ data.hours.timezone }})
      </span>
      <div class="ml-auto flex flex-wrap items-center gap-2">
        <Button v-if="auth.hasPermission('GET:/admin/telegram-staff')" as-child size="sm" variant="outline">
          <router-link to="/security"><Send />{{ t('telegramStaff.title') }}</router-link>
        </Button>
        <Button v-if="auth.hasPermission('GET:/admin/ticket-statistics')" size="sm" :variant="statistics ? 'secondary' : 'outline'"
          :aria-expanded="statistics" @click="statistics = !statistics">
          <ChartNoAxesColumn />{{ t('tickets.stats.title') }}
        </Button>
        <Button variant="outline" size="sm" :disabled="busy" @click="load()">
          <RefreshCw :class="{ 'animate-spin': busy }" />{{ t('admin.common.refresh') }}
        </Button>
        <Button v-if="auth.hasPermission('GET:/admin/settings/tickets')" as-child variant="outline" size="sm">
          <router-link to="/settings/tickets"><Settings2 />{{ t('tickets.settings') }}</router-link>
        </Button>
      </div>
    </header>
    <TicketStatistics v-if="statistics" @select="drillDown" />
    <p v-if="data && data.mode !== 'open'" class="rounded-lg border bg-muted/40 px-4 py-3 text-sm text-muted-foreground">
      {{ t('tickets.config.' + data.mode) }}
    </p>
    <div class="space-y-3" :class="selectedId ? 'hidden lg:block' : ''">
      <div class="flex flex-wrap gap-1.5">
        <Button v-for="key in ticketQueues" :key="key" :aria-pressed="queue === key"
          :variant="queue === key ? 'default' : 'ghost'" size="sm" @click="switchQueue(key)">
          {{ t('tickets.queue.' + key) }}
          <span class="rounded px-1.5 font-mono text-xs" :class="queue === key ? 'bg-primary-foreground/15'
            : key === 'overdue' && data?.counts?.overdue ? 'bg-destructive/10 text-destructive' : 'bg-muted'">
            {{ data?.counts?.[key] ?? 0 }}
          </span>
        </Button>
      </div>
      <form class="flex flex-wrap items-center gap-2" @submit.prevent="search">
        <select v-model="filters.business" class="min-w-32 flex-1 sm:max-w-44" :aria-label="t('tickets.business.label')" @change="changeBusiness">
          <option value="">{{ t('tickets.business.all') }}</option>
          <option v-for="key in ticketBusinesses" :key="key" :value="key">{{ t('tickets.business.' + key) }}</option>
        </select>
        <select v-if="recordTypes.length > 1" v-model="filters.reference_type" :aria-label="t('tickets.business.recordType')"
          class="min-w-32 flex-1 sm:max-w-44">
          <option value="">{{ t('tickets.business.recordType') }}</option>
          <option v-for="key in recordTypes" :key="key" :value="key">{{ t('tickets.record.kind.' + key) }}</option>
        </select>
        <Input v-model="filters.ticket_no" :aria-label="t('tickets.number')" :placeholder="t('tickets.number')" class="min-w-32 flex-1 sm:max-w-64" />
        <Input v-if="!filters.business || filters.business === 'order'" v-model="filters.order_no"
          :aria-label="t('tickets.orderNo')" :placeholder="t('tickets.orderNo')" class="min-w-32 flex-1 sm:max-w-64" />
        <Input v-else-if="filters.business !== 'consult'" v-model="filters.reference_no"
          :aria-label="t('tickets.business.reference')" :placeholder="t('tickets.business.reference')" class="min-w-32 flex-1 sm:max-w-64" />
        <Button type="button" :variant="expanded ? 'secondary' : 'outline'" :aria-expanded="expanded" @click="expanded = !expanded">
          <SlidersHorizontal />{{ t('tickets.filters') }}
        </Button>
        <Button type="submit"><Search />{{ t('admin.common.search') }}</Button>
        <Button v-if="hasFilters || expanded" type="button" variant="ghost" @click="Object.assign(filters, emptyFilters()); search()">
          {{ t('admin.common.reset') }}
        </Button>
        <div v-show="expanded" class="grid w-full grid-cols-2 gap-2 md:grid-cols-4 xl:grid-cols-7">
          <select v-model="filters.category" :aria-label="t('tickets.category')">
            <option value="">{{ t('tickets.category') }}</option>
            <option v-for="key in issues" :key="key" :value="key">{{ t('tickets.categories.' + key) }}</option>
          </select>
          <select v-model="filters.status" :aria-label="t('tickets.state')">
            <option value="">{{ t('tickets.state') }}</option>
            <option v-for="key in ticketStates" :key="key" :value="key">{{ t('tickets.status.' + key) }}</option>
          </select>
          <select v-model="filters.priority" :aria-label="t('tickets.priority')">
            <option value="">{{ t('tickets.priority') }}</option>
            <option value="normal">{{ t('tickets.normal') }}</option>
            <option value="urgent">{{ t('tickets.urgent') }}</option>
          </select>
          <select v-model="filters.assignee_id" :aria-label="t('tickets.assignee')">
            <option value="">{{ t('tickets.assignee') }}</option>
            <option v-for="agent in data?.agents" :key="agent.id" :value="String(agent.id)">{{ agent.username }}</option>
          </select>
          <Input v-model="filters.user_id" inputmode="numeric" pattern="[1-9][0-9]*" :aria-label="t('tickets.config.users')"
            :placeholder="t('tickets.config.users')" />
          <label v-for="field in (['from', 'to'] as const)" :key="field" class="flex items-center gap-1 rounded-md border px-2 text-xs">
            {{ t('tickets.' + field) }}
            <input v-model="filters[field]" :max="field === 'from' ? filters.to : undefined" :min="field === 'to' ? filters.from : undefined"
              type="date" class="h-9 min-w-0 flex-1 bg-transparent" />
          </label>
        </div>
      </form>
    </div>
    <p v-if="failed" class="text-sm text-destructive" role="alert">{{ t('tickets.loadFailed') }}</p>
    <div class="grid min-h-[28rem] rounded-xl border bg-card shadow-sm lg:grid-cols-[minmax(17rem,30%)_minmax(0,1fr)]">
      <section class="min-w-0 flex-col lg:border-r" :class="selectedId ? 'hidden lg:flex' : 'flex'">
        <header class="flex items-center justify-between border-b px-4 py-2 text-xs text-muted-foreground">
          <span>{{ t('tickets.total', { n: data?.total ?? 0 }) }}</span>
          <span class="flex items-center gap-1 tabular-nums">
            <Button variant="ghost" size="icon-sm" :aria-label="t('admin.common.prevPage')" :disabled="page <= 1 || busy" @click="load(page - 1, true)">
              <ChevronLeft />
            </Button>
            {{ page }} / {{ pages }}
            <Button variant="ghost" size="icon-sm" :aria-label="t('admin.common.nextPage')" :disabled="page >= pages || busy" @click="load(page + 1, true)">
              <ChevronRight />
            </Button>
          </span>
        </header>
        <div v-if="data?.items?.length" class="divide-y overflow-y-auto lg:max-h-[max(32rem,calc(100dvh-22rem))]">
          <button v-for="row in data.items" :key="row.id" type="button" :aria-pressed="row.id === selectedId"
            :disabled="!canView"
            class="block w-full min-w-0 space-y-2 px-4 py-3 text-left transition-colors hover:bg-muted/50 aria-pressed:bg-primary/5 aria-pressed:shadow-[inset_3px_0_0_var(--primary)]"
            @click="selectedId = row.id">
            <span class="flex items-center gap-1.5 text-xs">
              <span v-if="row.unread" class="size-2 rounded-full bg-blue-500" role="img" :aria-label="t('tickets.unread')" />
              <span :class="row.unread ? 'font-bold' : 'font-medium'">{{ t('tickets.categories.' + row.category) }}</span>
              <Flag v-if="row.priority === 'urgent'" class="size-3.5 fill-current text-destructive" :aria-label="t('tickets.urgent')" />
              <span class="ml-auto rounded bg-muted px-1.5 py-0.5 text-muted-foreground"
                :class="{ 'text-amber-700 dark:text-amber-300': row.status === 'pending', 'text-blue-700 dark:text-blue-300': row.status === 'processing' }">
                {{ t('tickets.status.' + row.status) }}
              </span>
            </span>
            <span class="flex min-w-0 items-center gap-1.5 text-sm">
              <span class="shrink-0 rounded bg-primary/5 px-1.5 py-0.5 text-xs font-medium text-primary">
                {{ t('tickets.business.' + (row.business || 'order')) }}
              </span>
              <span class="truncate font-semibold">{{ row.business && row.business !== 'order' ?
                t('tickets.member', { id: row.user_id }) : row.product || row.order_no }}</span>
            </span>
            <span class="block break-all font-mono text-xs text-muted-foreground">{{ row.ticket_no }}</span>
            <span v-if="row.business && row.business !== 'order' && row.reference_no" class="block break-all text-xs text-muted-foreground">
              {{ t(row.reference_type && ticketRecordTypes[row.business]?.includes(row.reference_type)
                ? 'tickets.record.kind.' + row.reference_type : 'tickets.business.reference') }} · {{ row.reference_no }}
            </span>
            <span v-else-if="(!row.business || row.business === 'order') && row.product && row.order_no"
              class="block break-all text-xs text-muted-foreground">{{ row.order_no }}</span>
            <span class="flex flex-wrap items-center justify-between gap-1 text-xs text-muted-foreground">
              <span>{{ data.agents?.find(a => a.id === row.assignee_id)?.username || (row.assignee_id ? '#' + row.assignee_id : t('tickets.unassigned')) }}</span>
              <span v-if="row.waiting_since" class="inline-flex items-center gap-1" :class="{ 'font-semibold text-destructive': row.overdue }">
                <Clock3 class="size-3" />{{ row.overdue ? t('tickets.queue.overdue') + ' · ' : '' }}{{ elapsed(row.waiting_since) }}
              </span>
            </span>
            <time class="block text-xs text-muted-foreground">{{ formatDate(row.last_message_at) }}</time>
          </button>
        </div>
        <div v-else class="flex flex-1 flex-col items-center justify-center gap-3 p-6 text-center text-sm text-muted-foreground">
          <CheckCheck class="size-6" />
          {{ t(busy ? 'admin.common.loading' : failed ? 'tickets.loadFailed' : 'tickets.empty') }}
        </div>
      </section>
      <TicketConversation v-if="selectedId && data && canView" :key="selectedId" :id="selectedId"
        :agents="data.agents ?? []" :admin-id="data.admin_id" :mode="data.mode"
        @back="selectedId = 0" @read="read" @refresh="load()" />
      <div v-else class="hidden flex-col items-center justify-center gap-3 p-6 text-center text-sm text-muted-foreground lg:flex">
        <span class="rounded-full bg-muted p-4"><Inbox class="size-7" /></span>
        {{ t(canView ? 'tickets.select' : 'tickets.listOnly') }}
      </div>
    </div>
  </div>
</template>

<style scoped>
select {
  min-width: 0;
  height: 2.25rem;
  padding-inline: 0.5rem;
  border: 1px solid var(--input);
  border-radius: calc(var(--radius) - 2px);
  background: var(--background);
  font-size: 0.875rem;
}
</style>
