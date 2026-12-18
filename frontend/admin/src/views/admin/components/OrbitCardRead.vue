<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { Search } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDate, formatMoney } from '@/utils/format'
import { orbit, type FlowType, type OrbitEvidence, type OrbitPanel, type OrbitRegion, type OrbitResult, type Query } from '@/api/orbitcard'

const props = defineProps<OrbitPanel>()
const { t, te } = useI18n()
const resources: Query[] = ['balance', 'plans', 'orders', 'products', 'cards', 'transactions', 'flows']
const kinds = computed(() => resources.filter(k => props.can(k)))
const kind = ref<Query>(kinds.value[0] ?? 'balance')
const page = ref(1)
const cardID = ref('1')
const flowType = ref<FlowType>('recharge')
const needsCard = computed(() => kind.value === 'transactions' || kind.value === 'flows')
const valid = computed(() => !needsCard.value || (/^[1-9]\d*$/.test(cardID.value) && Number.isSafeInteger(Number(cardID.value))))
const result = shallowRef<OrbitResult>()
const regions = shallowRef<{ plan: string; items: OrbitRegion[]; fetchedAt?: string }>()
const snapshotAt = ref('')
const canSnapshot = computed(() => props.can('snapshot') && ['balance', 'products', 'plans'].includes(kind.value))
const card = shallowRef<Awaited<ReturnType<typeof orbit.card>>>()
const confirmTask = ref('')
const evidence = shallowRef<OrbitEvidence>()
const canVerify = computed(() => props.can('orders/verify', 'POST') &&
  (props.config.mode === 'mock' || (props.config.detail_reconcile_enabled && props.config.detail_ready)))
const label = (value?: string) => value && te('orbitcard.' + value) ? t('orbitcard.' + value) : value || '—'
const money = (amount?: string | number | null, currency?: string) => formatMoney(amount ?? undefined, currency)
const balanceKeys = ['available_balance', 'frozen_balance', 'total_balance', 'pending_deposit_amount', 'estimated_card_balance'] as const

function clear() {
  snapshotAt.value = ''
  result.value = undefined
  regions.value = undefined
  card.value = undefined
  evidence.value = undefined
  confirmTask.value = ''
  page.value = 1
}
watch([kind, cardID, flowType], clear)
function search(next = 1) {
  if (!valid.value || !props.config.enabled || !props.can(kind.value)) return
  props.run(async () => {
    clear()
    result.value = await orbit.query(props.config.version, kind.value, next,
      needsCard.value ? Number(cardID.value) : undefined, kind.value === 'flows' ? flowType.value : undefined)
    page.value = next
  })
}
function getRegions(plan?: string) {
  if (!plan) return
  props.run(async () => {
    regions.value = undefined
    if (snapshotAt.value) {
      const saved = await orbit.snapshot(props.config.version, 'regions', plan)
      regions.value = { plan, items: saved.data, fetchedAt: saved.fetched_at }
      return
    }
    const response = await orbit.regions(props.config.version, plan)
    regions.value = { plan, items: response.items }
  })
}
function showSnapshot() {
  const resource = kind.value
  if (!canSnapshot.value || (resource !== 'balance' && resource !== 'plans' && resource !== 'products')) return
  props.run(async () => {
    clear()
    const saved = await orbit.snapshot(props.config.version, resource)
    snapshotAt.value = saved.fetched_at
    result.value = { kind: resource, data: resource === 'products' ? { items: saved.data } : saved.data } as OrbitResult
  })
}
function getCard(id?: number) {
  if (!id) return
  props.run(async () => {
    card.value = undefined
    card.value = await orbit.card(props.config.version, id)
  })
}
function verify() {
  const task = confirmTask.value
  if (!canVerify.value || !task || result.value?.kind !== 'orders' ||
      !result.value.data.items.some(order => order.task_no === task)) return
  props.run(async () => {
    confirmTask.value = ''
    evidence.value = undefined
    evidence.value = await orbit.verify(props.config.version, task)
  })
}
interface Line {
  values: Array<string | number | null>
  card?: number
  plan?: string
  task?: string
}
const rows = computed<{ columns: string[]; lines: Line[] } | undefined>(() => {
  const r = result.value
  if (!r) return
  switch (r.kind) {
    case 'balance': return
    case 'products': return {
      columns: ['code', 'network', 'area', 'inventory', 'minimum', 'retained'],
      lines: r.data.items.map(x => ({ values: [x.product_code, [x.network, x.card_type].join(' · '), x.issuing_area,
        [x.remaining_open_card_num ?? '—', x.open_card_inventory_mode].filter(Boolean).join(' · '), x.min_initial_amount, x.min_retained_balance] })),
    }
    case 'plans': return {
      columns: ['name', 'code', 'category', 'seats', 'serviceFee'],
      lines: r.data.plans.map(x => ({ plan: x.type, values: [x.name, x.type, [x.service_code, x.category].join(' · '),
        x.seat_configuration || (x.requires_seat_quantity ? t('orbitcard.variable') : '—'),
        x.fee_configured ? money(x.service_fee, 'USDT') : t('orbitcard.unready')] })),
    }
    case 'cards': return {
      columns: ['cardId', 'code', 'lastFour', 'status', 'balance'],
      lines: r.data.items.map(x => ({ card: x.card_id, values: [x.card_id, x.product_code, x.last_four, label(x.status), x.balance] })),
    }
    case 'orders': return {
      columns: ['task', 'merchant', 'plan', 'area', 'status', 'serviceFee', 'feeStatus'],
      lines: r.data.items.map(x => ({ task: x.client_order_no && x.plan_type ? x.task_no : '', values: [x.task_no, x.client_order_no, x.plan_type, x.payment_region,
        [label(x.status), x.stage && label(x.stage)].filter(Boolean).join(' · '), money(x.service_fee, 'USDT'), label(x.fee_status)] })),
    }
    case 'transactions': return {
      columns: ['cardId', 'transactionId', 'type', 'status', 'authAmount', 'settlement'],
      lines: r.data.items.map(x => ({ values: [x.card_id, x.transaction_id, x.transaction_type, label(x.status),
        money(x.authorization_amount, x.authorization_currency), money(x.settlement_amount, x.settlement_currency)] })),
    }
    case 'flows': return {
      columns: ['order', 'status', 'amount', 'fee'],
      lines: r.data.items.map(x => ({ values: [x.order_no, label(x.status), x.amount, x.fee_amount] })),
    }
  }
})
</script>

<template>
  <section class="space-y-4 rounded-xl border bg-card p-4">
    <div class="flex flex-wrap items-center gap-2">
      <Badge variant="secondary">{{ t('orbitcard.' + config.mode) }}</Badge>
      <span class="text-sm text-muted-foreground">{{ t('orbitcard.lookupHint') }}</span>
    </div>
    <form class="flex flex-wrap items-end gap-3" @submit.prevent="search()">
      <label class="space-y-1 text-sm">
        <span>{{ t('orbitcard.resource') }}</span>
        <select v-model="kind" data-resource class="block h-9 rounded-md border bg-background px-3" :disabled="busy">
          <option v-for="k in kinds" :key="k" :value="k">{{ t('orbitcard.' + k) }}</option>
        </select>
      </label>
      <label v-if="needsCard" class="space-y-1 text-sm">
        <span>{{ t('orbitcard.cardId') }}</span>
        <Input v-model="cardID" inputmode="numeric" class="w-32" :disabled="busy" required />
      </label>
      <select v-if="kind === 'flows'" v-model="flowType" class="h-9 rounded-md border bg-background px-3 text-sm"
        :aria-label="t('orbitcard.type')" :disabled="busy">
        <option value="recharge">{{ t('orbitcard.recharge') }}</option>
        <option value="refund">{{ t('orbitcard.transfer') }}</option>
      </select>
      <Button type="submit" :disabled="busy || !valid"><Search class="size-4" />{{ t('orbitcard.search') }}</Button>
      <Button v-if="canSnapshot" data-snapshot type="button" variant="outline" :disabled="busy" @click="showSnapshot">{{ t('orbitcard.viewSnapshot') }}</Button>
    </form>
    <p v-if="snapshotAt" class="text-sm text-muted-foreground">{{ t('orbitcard.snapshotAt') }} {{ formatDate(snapshotAt) }}</p>
    <template v-if="result?.kind === 'balance'">
      <div class="grid grid-cols-2 gap-2 lg:grid-cols-5">
        <div v-for="key in balanceKeys" :key="key" class="rounded-lg bg-muted/50 p-3">
          <span class="text-xs text-muted-foreground">{{ t('orbitcard.' + key) }}</span>
          <p class="mt-1 break-all font-semibold tabular-nums">{{ result.data[key] ?? '—' }}</p>
        </div>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('orbitcard.updated') }} {{ formatDate(result.data.updated_at) }}</p>
    </template>
    <template v-else-if="rows && result">
      <p v-if="result.kind === 'plans'" class="text-sm text-muted-foreground">
        {{ result.data.tier_name }} · {{ t(result.data.enabled ? 'orbitcard.enabled' : 'orbitcard.disabled') }} · {{ t('orbitcard.regionHint') }}
      </p>
      <p v-if="result.kind === 'orders'" class="text-sm text-muted-foreground">{{ t('orbitcard.summaryHint') }}</p>
      <p v-if="!rows.lines.length" class="py-5 text-center text-sm text-muted-foreground">{{ t('orbitcard.empty') }}</p>
      <Table v-else>
        <TableHeader><TableRow>
          <TableHead v-for="col in rows.columns" :key="col">{{ t('orbitcard.' + col) }}</TableHead>
          <TableHead v-if="['plans', 'cards', 'orders'].includes(kind)">{{ t('orbitcard.details') }}</TableHead>
        </TableRow></TableHeader>
        <TableBody>
          <TableRow v-for="(line, i) in rows.lines" :key="i">
            <TableCell v-for="(value, j) in line.values" :key="j">{{ value ?? '—' }}</TableCell>
            <TableCell v-if="line.plan !== undefined">
              <Button v-if="can('regions')" variant="outline" size="sm" :disabled="busy" @click="getRegions(line.plan)">{{ t('orbitcard.regions') }}</Button>
            </TableCell>
            <TableCell v-else-if="line.card !== undefined">
              <Button v-if="can('cards/:id')" variant="outline" size="sm" :disabled="busy" @click="getCard(line.card)">{{ t('orbitcard.details') }}</Button>
            </TableCell>
            <TableCell v-else-if="line.task !== undefined">
              <Button v-if="can('orders/verify', 'POST')" variant="outline" size="sm" data-verify
                :disabled="busy || !canVerify || !line.task" @click="confirmTask = line.task || ''; evidence = undefined">
                {{ t('orbitcard.verify') }}
              </Button>
            </TableCell>
          </TableRow>
        </TableBody>
      </Table>
      <div v-if="regions" class="flex flex-wrap items-center gap-2 text-sm">
        {{ regions.plan }} · {{ t('orbitcard.regions') }}
        <span v-if="regions.fetchedAt" class="text-xs text-muted-foreground">{{ t('orbitcard.snapshotAt') }} {{ formatDate(regions.fetchedAt) }}</span>
        <Badge v-for="r in regions.items" :key="r.code" :variant="r.default ? 'default' : 'secondary'">
          {{ r.code }} {{ r.default ? t('orbitcard.default') : '' }}
        </Badge>
        <span v-if="!regions.items.length">{{ t('orbitcard.empty') }}</span>
      </div>
      <p v-if="card" class="rounded-lg bg-muted/50 p-3 text-sm">
        #{{ card.card_id }} · {{ card.product_code }} · •••• {{ card.last_four }} · {{ label(card.status) }} · {{ t('orbitcard.balance') }} {{ card.balance ?? '—' }}
      </p>
      <div v-if="confirmTask" class="space-y-3 rounded-lg border border-amber-500/40 bg-amber-500/5 p-4 text-sm">
        <strong class="break-all">{{ confirmTask }}</strong>
        <p>{{ t(config.mode === 'mock' ? 'orbitcard.mockHint' : 'orbitcard.feeWarning') }}</p>
        <div class="flex gap-2">
          <Button size="sm" data-confirm :disabled="busy" @click="verify">{{ t('orbitcard.confirm') }}</Button>
          <Button size="sm" variant="outline" @click="confirmTask = ''">{{ t('orbitcard.cancel') }}</Button>
        </div>
      </div>
      <div v-if="evidence" class="space-y-2 rounded-lg bg-muted/50 p-3 text-sm">
        <strong class="break-all">{{ evidence.task_no }} · {{ label(evidence.outcome) }}</strong>
        <p>{{ t('orbitcard.source') }} {{ label(evidence.query_source) }} · {{ formatDate(evidence.result_at) }} {{ label(evidence.stage) }}</p>
        <p>{{ t('orbitcard.feeStatus') }} {{ label(evidence.fee_status) }} · {{ t('orbitcard.renewal') }}
          {{ t(evidence.subscription_cancelled == null ? 'orbitcard.unknown' : evidence.subscription_cancelled ? 'orbitcard.off' : 'orbitcard.notOff') }}
        </p>
        <p v-if="evidence.payment">{{ t('orbitcard.amount') }} {{ money(evidence.payment.amount, evidence.payment.currency) }}</p>
      </div>
      <div v-if="kind !== 'products' && kind !== 'plans'" class="flex items-center justify-end gap-2 text-sm">
        <Button size="sm" variant="outline" :disabled="busy || page <= 1" @click="search(page - 1)">{{ t('orbitcard.prev') }}</Button>
        {{ page }}
        <Button size="sm" variant="outline" :disabled="busy || page >= 100 || !rows.lines.length" @click="search(page + 1)">{{ t('orbitcard.next') }}</Button>
      </div>
    </template>
  </section>
</template>
