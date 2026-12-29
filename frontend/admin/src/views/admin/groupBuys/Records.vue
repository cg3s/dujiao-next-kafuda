<script setup lang="ts">
import { queryFilters, queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Download, RefreshCw, Search } from 'lucide-vue-next'
import { groupBuys, stages, reviewReasons, type Action, type AuditEvent, type Group } from '@/api/groupBuys'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import ListPagination from '@/components/ListPagination.vue'
import { useAdminAuthStore } from '@/stores/auth'
import { groupBuyPermission } from '@/utils/groupBuyPermissions'
import { formatDate, toRFC3339 } from '@/utils/format'
import { notifyError } from '@/utils/notify'
import { confirmAction } from '@/utils/confirm'
import { difference, exportGroups } from './reconciliation'
import { modes } from './campaign'
import ConfirmChange from './ConfirmChange.vue'

const props = defineProps<{ tab: 'groups' | 'reconciliation' | 'audit' }>()
const { t, te } = useI18n()
const auth = useAdminAuthStore()
const can = (path: string, method = 'POST') => auth.hasPermission(groupBuyPermission(path, method))
const pageSize = 20
const page = ref(1)
const total = ref(0)
const rows = ref<Group[]>([])
const events = ref<AuditEvent[]>([])
const busy = ref(false)
const failed = ref(false)
const group = ref<Group>()
const action = ref<Action>()
const initial = () => ({ q: '', group_id: '', campaign_id: '', mode: '', status: '', reason: '', from: '', to: '' })
const filters = reactive(initial())
const applied = ref(initial())
const exporting = ref(false)
const canExport = computed(() => props.tab === 'reconciliation' && can('export', 'GET'))
const exportReady = computed(() => canExport.value && !busy.value && !exporting.value && !failed.value && total.value > 0
  && JSON.stringify(applied.value) === JSON.stringify(filters))
const collection = ['upstream_supply', 'upstream_margin', 'settled'] as const
const amounts = ['amount', 'online', 'wallet', 'margin', 'reward'] as const
const structured = (raw?: string) => {
  const key = 'groupBuys.' + raw?.replace(/\./g, '_')
  return raw && te(key) ? t(key) : raw || '—'
}
const actions = computed(() => {
  const current = group.value
  const list: Action[] = []
  if (!current || failed.value) return list
  const add = (key: string, path: string, body: object) => list.push({
    title: t('groupBuys.' + key), path, body,
    description: '#' + current.id + ' · ' + structured(current.status) + '\n'
      + (current.members ?? []).map(m => structured(m.role) + ' · ¥' + m.reward).join('\n')
      + '\n' + t('groupBuys.' + key + 'Hint'),
  })
  if (!current.case_pending && !['void', 'expired', 'review_closed'].includes(current.status) && can('cases')) {
    add('submitCase', 'cases', { group_id: current.id })
  }
  if (current.case_pending && current.status === 'review' && can('cases/:id/resolve')) {
    const path = 'cases/' + encodeURIComponent(current.id) + '/resolve'
    add('resume', path, { action: 'resume' })
    if (current.spent != null && Number(current.spent) === 0) {
      add('deny', path, { action: 'void' })
      if (current.reason === 'PAYMENT_VERIFYING' && current.mode !== 'platform_collect') add('closeUnpaid', path, { action: 'close_unpaid' })
    }
    if (Number(current.spent) > 0 && current.reason === 'POST_REWARD_DIFFERENCE') add('closeLoss', path, { action: 'close_loss' })
  }
  if (!current.case_pending && !['review', 'void', 'expired', 'review_closed'].includes(current.status) && can('retries')) {
    add('retry', 'retries', { group_id: current.id })
  }
  return list
})
let revision = 0
function paramsFor(query: typeof filters) {
  return { ...query, from: toRFC3339(query.from), to: toRFC3339(query.to) }
}
async function download() {
  if (!exportReady.value || !(await confirmAction(t('groupBuys.exportHint', { n: total.value })))) return
  exporting.value = true
  try {
    const complete = await exportGroups(paramsFor(applied.value), total.value, key => t('groupBuys.' + key))
    if (!complete) notifyError(t('groupBuys.changed'))
  } catch {
    // The API client reports errors. Never download a partially fetched file.
  } finally {
    exporting.value = false
  }
}
async function load(next = 1, query = filters) {
  const current = ++revision
  const appliedQuery = { ...query }
  busy.value = true
  failed.value = false
  group.value = undefined
  try {
    const params = { ...paramsFor(appliedQuery), page: next, page_size: pageSize }
    if (props.tab === 'audit') {
      const data = await groupBuys.list<AuditEvent>(props.tab, params)
      if (revision !== current) return
      events.value = data.items
      total.value = data.total
    } else {
      const data = await groupBuys.list<Group>(props.tab, params)
      if (revision !== current) return
      rows.value = data.items
      total.value = data.total
    }
    page.value = next
    applied.value = appliedQuery
  } catch {
    if (revision === current) failed.value = true
  } finally {
    if (revision === current) busy.value = false
  }
}
async function details(row: Group) {
  if (busy.value) return
  busy.value = true
  failed.value = false
  try {
    group.value = can('groups/:id', 'GET') ? await groupBuys.group(row.id) : row
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
function reset() {
  Object.assign(filters, initial())
  void load()
}
function quickFilter(stage: string) {
  filters.status = stage === 'POST_REWARD_DIFFERENCE' ? 'review' : stage
  filters.reason = stage === 'POST_REWARD_DIFFERENCE' ? stage : ''
  void load()
}
function update() {
  if (group.value && can('groups/:id', 'GET')) void details(group.value)
  else void load(page.value, applied.value)
}
useAdminQuery({
  [props.tab + '_page']: queryValue(page, 'page'),
  ...queryFilters(filters, { campaign_id: 'id', mode: modes, status: stages, reason: reviewReasons, from: 'date', to: 'date' }, props.tab + '_'),
}, () => load(page.value))

onMounted(() => load(page.value))
</script>

<template>
  <section v-if="!group" class="space-y-4">
    <div v-if="tab === 'reconciliation'" class="flex flex-wrap gap-2">
      <Button v-for="stage in ['confirming', 'review', 'rewarded', 'POST_REWARD_DIFFERENCE']" :key="stage"
        :disabled="busy" :variant="stage === (filters.reason || filters.status) ? 'secondary' : 'outline'" @click="quickFilter(stage)">
        {{ structured(stage) }}
      </Button>
    </div>
    <form class="grid items-end gap-3 rounded-xl border bg-card p-4 sm:grid-cols-2 lg:grid-cols-4"
      @submit.prevent="load()">
      <label v-if="tab === 'audit'" class="grid gap-1.5 sm:col-span-2">
        {{ t('groupBuys.groupID') }}<Input v-model="filters.group_id" type="search" />
      </label>
      <label v-else class="grid gap-1.5">
        {{ t('groupBuys.lookup') }}<Input v-model="filters.q" type="search" :placeholder="t('groupBuys.lookupHint')" />
      </label>
      <label class="grid gap-1.5">{{ t('groupBuys.campaignID') }}
        <Input v-model="filters.campaign_id" inputmode="numeric" pattern="[0-9]*" />
      </label>
      <label v-if="tab !== 'audit'" class="grid gap-1.5">{{ t('groupBuys.mode') }}
        <select v-model="filters.mode" class="h-9 rounded-md border bg-background px-2">
          <option value="">{{ t('admin.common.all') }}</option>
          <option v-for="mode in modes" :key="mode" :value="mode">{{ t('groupBuys.' + mode) }}</option>
        </select>
      </label>
      <label v-if="tab !== 'audit'" class="grid gap-1.5">{{ t('groupBuys.stage') }}
        <select v-model="filters.status" class="h-9 rounded-md border bg-background px-2">
          <option value="">{{ t('admin.common.all') }}</option>
          <option v-for="stage in stages" :key="stage" :value="stage">{{ structured(stage) }}</option>
        </select>
      </label>
      <template v-if="tab !== 'audit'">
        <label class="grid gap-1.5">{{ t('groupBuys.issue') }}
          <select v-model="filters.reason" class="h-9 rounded-md border bg-background px-2">
            <option value="">{{ t('admin.common.all') }}</option>
            <option v-for="reason in reviewReasons" :key="reason" :value="reason">{{ structured(reason) }}</option>
          </select>
        </label>
        <label v-for="key in (['from', 'to'] as const)" :key="key" class="grid gap-1.5">
          {{ t('groupBuys.' + key) }}<Input v-model="filters[key]" type="datetime-local" />
        </label>
      </template>
      <div class="flex gap-2">
        <Button type="submit" :disabled="busy"><Search />{{ t('admin.common.search') }}</Button>
        <Button type="button" variant="outline" :disabled="busy" @click="reset">{{ t('admin.common.reset') }}</Button>
      </div>
    </form>
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-semibold">{{ t('groupBuys.' + tab) }} · {{ total }}</h2>
      <div class="flex flex-wrap gap-2">
        <Button v-if="canExport" :disabled="!exportReady" @click="download">
          <Download />{{ t(exporting ? 'admin.common.loading' : 'groupBuys.export') }}
        </Button>
        <Button variant="outline" :disabled="busy" @click="update"><RefreshCw />{{ t('admin.common.refresh') }}</Button>
      </div>
    </div>
    <p v-if="busy || failed || !total" class="rounded-xl border border-dashed p-8 text-center text-muted-foreground">
      {{ t(busy ? 'admin.common.loading' : failed ? 'groupBuys.failed' : 'groupBuys.empty') }}
    </p>
    <ol v-else-if="tab === 'audit'" class="divide-y rounded-xl border bg-card px-4">
      <li v-for="(entry, index) in events" :key="index" class="space-y-1 py-4">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
          <strong>{{ structured(entry.action) }}</strong>
          <span v-if="entry.campaign_id">{{ t('groupBuys.campaignID') }} #{{ entry.campaign_id }}</span>
          <span v-if="entry.group_id">{{ t('groupBuys.groupID') }} {{ entry.group_id }}</span>
          <span class="text-xs text-muted-foreground">{{ entry.admin_id ? t('groupBuys.operator', { id: entry.admin_id }) : t('groupBuys.system') }}</span>
          <time class="text-xs text-muted-foreground">{{ formatDate(entry.created_at) }}</time>
        </div>
        <p class="break-all text-muted-foreground">{{ structured(entry.reason) }}</p>
      </li>
    </ol>
    <div v-else class="rounded-xl border bg-card p-2">
      <Table class="whitespace-nowrap tabular-nums">
        <TableHeader>
          <TableRow>
            <TableHead v-for="key in ['groupID','stage','reserved','spent','expires_at','confirm_at']" :key="key">{{ t('groupBuys.' + key) }}</TableHead>
            <TableHead>{{ t('admin.common.actions') }}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow v-for="row in rows" :key="row.id">
            <TableCell>
              <strong>{{ row.id }}</strong>
              <p class="mt-1 text-xs text-muted-foreground">#{{ row.campaign_id }} {{ row.name }} · {{ structured(row.mode) }}</p>
            </TableCell>
            <TableCell>
              <span :class="{ 'text-amber-600 dark:text-amber-400': row.status === 'review' }">{{ structured(row.status) }}</span>
              · {{ row.count }}/{{ row.size }}
              <p v-if="row.reason" class="mt-1 max-w-52 whitespace-normal break-words text-xs text-muted-foreground">{{ structured(row.reason) }}</p>
            </TableCell>
            <TableCell>{{ row.reserved ? '¥' + row.reserved : '—' }}</TableCell>
            <TableCell>{{ row.spent ? '¥' + row.spent : '—' }}</TableCell>
            <TableCell>{{ formatDate(row.expires_at) }}</TableCell>
            <TableCell>{{ formatDate(row.confirm_at) || '—' }}</TableCell>
            <TableCell>
              <Button v-if="can('groups/:id', 'GET') || tab === 'reconciliation'" variant="outline" size="sm" @click="details(row)">
                {{ t('groupBuys.details') }}
              </Button>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
    </div>
    <ListPagination :page="page" :total="total" :total-page="Math.ceil(total / pageSize)" @change-page="next => load(next, applied)" />
  </section>

  <section v-else class="space-y-4">
    <header class="flex flex-wrap items-center gap-3">
      <Button variant="outline" :disabled="busy" @click="load(page, applied)"><ArrowLeft />{{ t('groupBuys.' + tab) }}</Button>
      <strong class="break-all">{{ group.id }}</strong>
      <span class="rounded-full bg-muted px-2 py-1">{{ structured(group.status) }} · {{ group.count }}/{{ group.size }}</span>
      <Button variant="outline" :disabled="busy" class="ml-auto" @click="update"><RefreshCw />{{ t('groupBuys.refreshEvidence') }}</Button>
    </header>
    <p v-if="failed" class="text-destructive">{{ t('groupBuys.failed') }}</p>
    <div class="grid gap-4 lg:grid-cols-[1.5fr_1fr]">
      <div class="min-w-0 space-y-3">
        <article v-for="(member, i) in group.members" :key="i" class="rounded-xl border bg-card p-4">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <strong>{{ structured(member.role) }} <span v-if="member.user_id">· #{{ member.user_id }}</span></strong>
            <span>{{ structured(member.status) }}</span>
          </div>
          <p class="mt-2 break-all">
            {{ t('groupBuys.order') }}
            <RouterLink v-if="member.order_id && auth.hasPermission('GET:/admin/orders/:id')" class="underline"
              :to="{ path: '/orders', query: { order_id: member.order_id } }">{{ member.order_no }}</RouterLink>
            <span v-else>{{ member.order_no }}</span>
          </p>
          <dl class="mt-3 grid grid-cols-2 gap-3 border-t pt-3 sm:grid-cols-3">
            <div v-for="key in amounts.filter(k => member[k] != null)" :key="key">
              <dt class="text-xs text-muted-foreground">{{ t('groupBuys.' + key) }}</dt>
              <dd class="tabular-nums">{{ member[key] == null ? '—' : '¥' + member[key] }}</dd>
            </div>
            <div v-if="member.commission">
              <dt class="text-xs text-muted-foreground">{{ t('groupBuys.commission') }}</dt>
              <dd>{{ structured(member.commission) }} · ¥{{ member.commission_amount }}</dd>
            </div>
            <div v-if="member.payment_id"><dt class="text-xs text-muted-foreground">{{ t('groupBuys.paymentID') }}</dt><dd>#{{ member.payment_id }}</dd></div>
            <div v-if="member.delivered_at"><dt class="text-xs text-muted-foreground">{{ t('groupBuys.delivered') }}</dt><dd>{{ formatDate(member.delivered_at) }}</dd></div>
            <template v-if="group.mode === 'platform_collect' && member.online != null">
              <div v-for="key in collection" :key="key">
                <dt class="text-xs text-muted-foreground">{{ t('groupBuys.' + key) }}</dt>
                <dd>{{ member[key] != null ? '¥' + member[key] : t('groupBuys.unverified') }}</dd>
              </div>
              <div v-if="difference(member) != null">
                <dt class="text-xs text-muted-foreground">{{ t('groupBuys.difference') }}</dt>
                <dd>¥{{ difference(member) }}</dd>
              </div>
              <div v-if="member.upstream_paid_at">
                <dt class="text-xs text-muted-foreground">{{ t('groupBuys.upstream_paid_at') }}</dt>
                <dd>{{ formatDate(member.upstream_paid_at) }}</dd>
              </div>
            </template>
            <div v-if="member.wallet_ref" class="col-span-full">
              <dt class="text-xs text-muted-foreground">{{ t('groupBuys.walletRef') }}</dt><dd class="break-all font-mono">{{ member.wallet_ref }}</dd>
            </div>
          </dl>
        </article>
      </div>
      <div class="min-w-0 space-y-3 rounded-xl border bg-card p-4">
        <strong>#{{ group.campaign_id }} {{ group.name }} · {{ structured(group.mode) }}</strong>
        <p>{{ t(group.public ? 'groupBuys.public' : 'groupBuys.private') }}</p>
        <p v-if="group.reserved">{{ t('groupBuys.reserved') }} ¥{{ group.reserved }} · {{ t('groupBuys.spent') }} ¥{{ group.spent }}</p>
        <p v-for="key in (['created_at', 'expires_at', 'confirm_at'] as const)" :key="key">
          {{ t('groupBuys.' + key) }} {{ formatDate(group[key]) || '—' }}
        </p>
        <p v-if="group.reason" class="break-words rounded-lg bg-muted p-3">{{ structured(group.reason) }}</p>
        <h3 class="font-semibold">{{ t('groupBuys.timeline') }}</h3>
        <details v-for="(entry, index) in group.events" :key="index" class="border-l-2 pl-3">
          <summary class="cursor-pointer">{{ structured(entry.action) }}
            <time class="text-xs text-muted-foreground">{{ formatDate(entry.created_at) }}</time>
          </summary>
          <p class="mt-1 break-all text-xs text-muted-foreground">
            {{ entry.admin_id ? t('groupBuys.operator', { id: entry.admin_id }) : t('groupBuys.system') }} · {{ structured(entry.reason) }}
          </p>
        </details>
      </div>
    </div>
    <div v-if="actions.length" class="flex flex-wrap items-center gap-3 rounded-xl border p-4">
      <p class="flex-1 text-muted-foreground">{{ t('groupBuys.caseHint') }}</p>
      <Button v-for="item in actions" :key="item.title" variant="outline" :disabled="busy" @click="action = item">{{ item.title }}</Button>
    </div>
    <ConfirmChange v-if="action" :action="action" @done="update" @close="action = undefined" />
  </section>
</template>
