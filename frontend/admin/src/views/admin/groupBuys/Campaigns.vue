<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ArrowLeft, Calculator, ChevronRight, Copy, Plus, RefreshCw, Save } from 'lucide-vue-next'
import { groupBuys, type Action, type Campaign, type Preview } from '@/api/groupBuys'
import { useAdminAuthStore } from '@/stores/auth'
import { groupBuyPermission } from '@/utils/groupBuyPermissions'
import { confirmAction } from '@/utils/confirm'
import { formatDate, getLocalizedText } from '@/utils/format'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import ListPagination from '@/components/ListPagination.vue'
import ConfirmChange from './ConfirmChange.vue'
import CampaignEditor from './CampaignEditor.vue'
import CampaignMetrics from './CampaignMetrics.vue'
import { campaignPayload, cents, editCampaign, newDraft, validateCampaign } from './campaign'

const { t, te } = useI18n()
const label = (key: string) => te('groupBuys.' + key) ? t('groupBuys.' + key) : key
const auth = useAdminAuthStore()
const can = (path: string, method = 'POST') => auth.hasPermission(groupBuyPermission(path, method))
const audience = (c: Campaign) => c.pilot_user_ids?.length
  ? t('groupBuys.pilotOnly', { n: c.pilot_user_ids.length })
  : t('groupBuys.ratio', { n: c.rollout_percent ?? 100 })
const pageSize = 20
const rows = ref<Campaign[]>([])
const total = ref(0)
const page = ref(1)
const busy = ref(false)
const failed = ref(false)
const action = ref<Action>()
const form = ref<Campaign>()
const original = ref('')
const wallet = ref('0.00')
const preview = ref<Preview>()
const dirty = computed(() => !!form.value && JSON.stringify(form.value) !== original.value)
const canEdit = (c: Campaign) => ['draft', 'active', 'paused'].includes(c.status)
  && (c.id ? can('campaigns/:id', 'PUT') : can('campaigns'))
const editable = computed(() => !!form.value && canEdit(form.value))
const revisionHint = computed(() => editable.value && form.value?.status !== 'draft' ? t('groupBuys.revisionHint') : '')
const invalid = computed(() => form.value && editable.value ? validateCampaign(form.value) : '')
const eligible = computed(() => !!preview.value && preview.value.max_groups > 0 && !!form.value?.sku_ids.length
  && form.value.sku_ids.every(id => preview.value!.items?.some(item => item.sku_id === id && item.eligible)))
const steps = computed(() => {
  const result: Action[] = []
  const c = form.value
  if (!c?.id || dirty.value) return result
  const add = (key: string, path: string, body: object) => result.push({
    title: t('groupBuys.' + key), path, body: { version: c.version, ...body },
    description: [t('groupBuys.summary', { name: c.name, v: c.version, amount: c.budget }), audience(c), t('groupBuys.' + key + 'Hint')].join('\n'),
  })
  if (c.status === 'draft' && can('approvals') && eligible.value) add('submit', 'approvals', { campaign_id: c.id })
  if (c.status === 'pending' && can('approvals/:id/decide')) {
    if (eligible.value) add('approve', 'approvals/' + c.id + '/decide', { approve: true })
    add('reject', 'approvals/' + c.id + '/decide', { approve: false })
  }
  if (can('campaigns/:id/status')) {
    const path = 'campaigns/' + c.id + '/status'
    if (['approved', 'paused'].includes(c.status) && eligible.value) add('publish', path, { status: 'active' })
    if (c.status === 'active') add('pause', path, { status: 'paused' })
    if (['active', 'paused'].includes(c.status)) add('end', path, { status: 'ended' })
  }
  return result
})
const quoteColumns = ['price', 'cost', 'fee', 'max_reward', 'leader_margin', 'member_margin', 'wallet_cap', 'team_wallet_cap', 'online'] as const
let revision = 0
watch([form, wallet], () => {
  revision++
  preview.value = undefined
}, { deep: true, flush: 'sync' })

async function load(next = page.value) {
  busy.value = true
  failed.value = false
  try {
    const data = await groupBuys.list<Campaign>('campaigns', { page: next, page_size: pageSize })
    rows.value = data.items
    total.value = data.total
    page.value = next
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
function show(value: Campaign) {
  original.value = JSON.stringify(value)
  form.value = value
  wallet.value = '0.00'
}
async function open(id: number, duplicate = false) {
  busy.value = true
  try {
    show(editCampaign(await groupBuys.campaign(id), duplicate))
  } catch {
    // API client notifies on failure.
  } finally {
    busy.value = false
  }
}
async function back() {
  if (dirty.value && !(await confirmAction(t('groupBuys.discard')))) return
  form.value = undefined
  await load()
}
function save() {
  const c = form.value
  if (!c || invalid.value || !editable.value) return
  action.value = {
    path: c.id ? 'campaigns/' + c.id : 'campaigns', method: c.id ? 'put' : 'post',
    body: campaignPayload(c), title: t('groupBuys.saveDraft'),
    description: [
      t('groupBuys.saveHint', { name: c.names['zh-CN'], amount: c.budget, count: c.sku_ids.length }),
      audience(c), revisionHint.value,
    ].filter(Boolean).join('\n'),
  }
}
async function done(result: unknown) {
  const id = Number((result as Campaign | undefined)?.id || form.value?.id)
  form.value = undefined
  if (id) await open(id)
  if (!form.value) await load(1)
}
async function check() {
  if (!form.value?.id || dirty.value || busy.value || !Number.isFinite(cents(wallet.value))) return
  const initial = revision
  busy.value = true
  preview.value = undefined
  try {
    const data = await groupBuys.preview(form.value, wallet.value)
    if (initial === revision) preview.value = data
  } catch {
    preview.value = undefined
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <section v-if="!form" class="space-y-4">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <h2 class="font-semibold">{{ t('groupBuys.campaigns') }} · {{ total }}</h2>
      <div class="flex gap-2">
        <Button variant="outline" :disabled="busy" @click="load()"><RefreshCw />{{ t('admin.common.refresh') }}</Button>
        <Button v-if="can('campaigns')" :disabled="busy" @click="show(newDraft())"><Plus />{{ t('groupBuys.create') }}</Button>
      </div>
    </div>
    <p v-if="failed || !rows.length" class="rounded-xl border border-dashed p-8 text-center text-muted-foreground">
      {{ t(busy ? 'admin.common.loading' : failed ? 'groupBuys.failed' : 'groupBuys.emptyCampaigns') }}
    </p>
    <article v-for="row in rows" v-else :key="row.id" class="grid items-center gap-4 rounded-xl border bg-card p-4 lg:grid-cols-[1.5fr_1fr_1fr_auto]">
      <div class="min-w-0">
        <strong class="break-words text-base">#{{ row.id }} {{ getLocalizedText(row.names) || row.name }}</strong>
        <div class="mt-2 flex flex-wrap items-center gap-2 text-xs">
          <span class="rounded-full bg-secondary px-2 py-1">{{ t('groupBuys.' + row.status) }}</span>
          <span class="text-muted-foreground">{{ t('groupBuys.' + row.mode) }} · {{ t('groupBuys.selected', { n: row.sku_ids?.length }) }}</span>
          <span>{{ audience(row) }}</span>
        </div>
      </div>
      <div class="space-y-1 text-xs tabular-nums text-muted-foreground">
        <p>{{ t('groupBuys.starts_at') }} {{ formatDate(row.starts_at) }}</p>
        <p>{{ t('groupBuys.ends_at') }} {{ formatDate(row.ends_at) }}</p>
      </div>
      <div class="space-y-1 tabular-nums">
        <strong>{{ t('groupBuys.budget') }} ¥{{ row.budget }}</strong>
        <p class="text-xs text-muted-foreground">{{ t('groupBuys.reserved') }} ¥{{ row.reserved }} · {{ t('groupBuys.spent') }} ¥{{ row.spent }}</p>
      </div>
      <div class="flex flex-wrap gap-1">
        <Button v-if="can('campaigns') && can('campaigns/:id', 'GET')" size="sm" variant="ghost" :disabled="busy" @click="open(row.id, true)">
          <Copy />{{ t('groupBuys.duplicate') }}
        </Button>
        <CampaignMetrics v-if="can('campaigns/:id/metrics', 'GET')" :campaign="row" />
        <Button v-if="can('campaigns/:id', 'GET')" variant="outline" size="sm" :disabled="busy" @click="open(row.id)">
          {{ t(canEdit(row) ? 'groupBuys.edit' : 'groupBuys.details') }}<ChevronRight />
        </Button>
      </div>
    </article>
    <ListPagination :page="page" :total="total" :total-page="Math.ceil(total / pageSize)" @change-page="load" />
  </section>

  <section v-else class="space-y-4">
    <header class="flex flex-wrap items-center gap-3">
      <Button variant="outline" :disabled="busy" @click="back"><ArrowLeft />{{ t('groupBuys.campaigns') }}</Button>
      <strong v-if="form.id">#{{ form.id }} · {{ t('groupBuys.' + form.status) }} · v{{ form.version }}</strong>
      <strong v-else>{{ t('groupBuys.create') }}</strong>
      <span v-if="form.id && form.applicant_id">{{ t('groupBuys.approval', { applicant: form.applicant_id, approver: form.approver_id || '—' }) }}</span>
      <span class="text-muted-foreground">{{ t('groupBuys.workflow') }}</span>
      <CampaignMetrics v-if="form.id && !dirty && can('campaigns/:id/metrics', 'GET')" :campaign="form" />
    </header>
    <p v-if="revisionHint" class="rounded-lg border border-amber-500/30 bg-amber-500/5 p-3">{{ revisionHint }}</p>
    <CampaignEditor v-model="form" :editable="editable" />
    <div class="space-y-3 rounded-xl border bg-card p-4">
      <div v-if="editable" class="flex flex-wrap items-center gap-3">
        <Button :disabled="busy || !!invalid || (form.id > 0 && !dirty)" @click="save"><Save />{{ t('groupBuys.saveDraft') }}</Button>
        <p v-if="invalid" class="text-muted-foreground">{{ t('groupBuys.' + invalid) }}</p>
        <p v-else-if="dirty || !form.id" class="text-muted-foreground">{{ t('groupBuys.unsaved') }}</p>
      </div>
      <template v-if="form.id && !dirty && can('campaigns/:id/preview')">
        <div class="flex flex-wrap items-end gap-3">
          <label class="grid gap-1.5">{{ t('groupBuys.walletBalance') }}
            <Input v-model="wallet" class="w-40" inputmode="decimal" />
          </label>
          <Button :disabled="busy || !Number.isFinite(cents(wallet))" @click="check"><Calculator />{{ t('groupBuys.preview') }}</Button>
          <strong v-if="preview">{{ t('groupBuys.capacity', { amount: preview.reserve_per_group, count: preview.max_groups }) }}</strong>
        </div>
        <p class="text-xs text-muted-foreground">
          {{ t('groupBuys.pair', { leader: form.leader_reward, member: form.member_reward, floor: form.profit_floor }) }}
        </p>
        <Table v-if="preview" class="whitespace-nowrap tabular-nums">
          <TableHeader>
            <TableRow>
              <TableHead>SKU</TableHead>
              <TableHead v-for="key in quoteColumns" :key="key">{{ t('groupBuys.' + key) }}</TableHead>
              <TableHead>{{ t('groupBuys.result') }}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            <TableRow v-for="item in preview.items" :key="item.sku_id">
              <TableCell>
                #{{ item.sku_id }}
                <p v-if="item.cost_source" class="text-xs text-muted-foreground">{{ label(item.cost_source) }} · {{ formatDate(item.cost_at) }}</p>
              </TableCell>
              <TableCell v-for="key in quoteColumns" :key="key">
                {{ ['COST_MISSING', 'SKU_UNAVAILABLE'].includes(item.reason) && key !== 'price' ? '—' : item[key] ?? '—' }}
              </TableCell>
              <TableCell :class="item.eligible ? 'text-emerald-600 dark:text-emerald-400' : 'text-destructive'">
                {{ item.eligible ? t('groupBuys.eligible') : item.reason ? label(item.reason) : t('groupBuys.unavailable') }}
                <Button v-if="!item.eligible && editable" size="xs" variant="outline"
                  @click="form.sku_ids = form.sku_ids.filter(id => id !== item.sku_id)">{{ t('groupBuys.exclude') }}</Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
        <p v-if="preview && !eligible" class="text-destructive">{{ t('groupBuys.blocked') }}</p>
      </template>
      <div v-if="steps.length" class="flex flex-wrap gap-2 border-t pt-3">
        <Button v-for="(step, i) in steps" :key="step.title" :variant="i ? 'outline' : 'default'" :disabled="busy" @click="action = step">
          {{ step.title }}
        </Button>
      </div>
    </div>
    <ConfirmChange v-if="action" :action="action" @done="done" @close="action = undefined" />
  </section>
</template>
