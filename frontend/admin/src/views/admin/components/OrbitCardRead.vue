<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { CreditCard, ListOrdered, RefreshCw, Search, Wallet } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import { formatDate, formatMoney } from '@/utils/format'
import {
  orbit, type FlowType, type OrbitBalance, type OrbitEvidence, type OrbitPanel,
  type OrbitQueries, type OrbitResult, type OrbitSnapshot,
} from '@/api/orbitcard'

const props = defineProps<OrbitPanel & { section: 'orders' | 'money'; balance?: OrbitSnapshot<OrbitBalance> }>()
const emit = defineEmits<{ balance: [snapshot: OrbitSnapshot<OrbitBalance>] }>()
const { t, te } = useI18n()
const balanceKeys = ['available_balance', 'frozen_balance', 'total_balance', 'pending_deposit_amount', 'estimated_card_balance'] as const
const moneyKinds = ['cards', 'transactions', 'flows'] as const
type Kind = typeof moneyKinds[number] | 'orders'
type Order = OrbitQueries['orders']['items'][number]
const available = computed<Kind[]>(() => props.section === 'orders'
  ? (props.can('orders') ? ['orders'] : []) : moneyKinds.filter(k => props.can(k)))
const kind = ref<Kind | undefined>(available.value[0])
const page = ref(1)
const cardID = ref('')
const flowType = ref<FlowType>('recharge')
const needsCard = computed(() => kind.value === 'transactions' || kind.value === 'flows')
const validID = (id: number) => Number.isSafeInteger(id) && id > 0
const valid = computed(() => !needsCard.value || (/^[1-9]\d*$/.test(cardID.value) && validID(Number(cardID.value))))
const result = shallowRef<Extract<OrbitResult, { kind: Kind }>>()
const card = shallowRef<Awaited<ReturnType<typeof orbit.card>>>()
const confirmTask = ref('')
const evidence = shallowRef<OrbitEvidence>()
const canVerify = computed(() => props.config.enabled && props.config.detail_reconcile_enabled &&
  props.config.detail_ready && props.can('orders') && props.can('orders/verify', 'POST'))
const bound = (row: Order) => row.task_no && row.client_order_no && row.plan_type &&
  (!row.service_code || ['chatgpt', 'grok'].includes(row.service_code))
const label = (value?: string) => value && te('orbitcard.' + value) ? t('orbitcard.' + value) : value || '—'
const money = (amount?: string | number | null, currency?: string) => formatMoney(amount ?? undefined, currency)
const success = 'bg-emerald-50 text-emerald-800 dark:bg-emerald-950/60 dark:text-emerald-300'

function clear() {
  result.value = undefined
  card.value = undefined
  evidence.value = undefined
  confirmTask.value = ''
  page.value = 1
}
watch([kind, cardID, flowType, () => props.config.version, () => props.config.enabled], clear)
watch(available, kinds => {
  if (!kind.value || !kinds.includes(kind.value)) kind.value = kinds[0]
})

function search(next = 1) {
  const query = kind.value
  if (!props.config.enabled || !query || !available.value.includes(query) || !valid.value || props.busy) return
  const version = props.config.version
  const id = needsCard.value ? Number(cardID.value) : undefined
  const type = query === 'flows' ? flowType.value : undefined
  props.run(async () => {
    clear()
    const response = await orbit.query(version, query, next, id, type)
    if (version !== props.config.version || !props.config.enabled || !props.can(query) ||
        query !== kind.value || response.kind !== query || (id && id !== Number(cardID.value)) ||
        (type && type !== flowType.value)) return
    result.value = response
    page.value = next
  })
}

function refreshBalance() {
  if (props.section !== 'money' || props.busy || !props.config.enabled || !props.can('balance')) return
  const version = props.config.version
  props.run(async () => {
    const response = await orbit.query(version, 'balance')
    if (response.kind === 'balance' && props.config.version === version && props.config.enabled && props.can('balance')) {
      emit('balance', { fetched_at: new Date().toISOString(), data: response.data })
    }
  })
}

function getCard(id: number) {
  const current = result.value
  if (props.busy || !props.config.enabled || !props.can('cards') || !props.can('cards/:id') ||
      current?.kind !== 'cards' || !validID(id) || !current.data.items.some(c => c.card_id === id)) return
  const version = props.config.version
  props.run(async () => {
    card.value = undefined
    const detail = await orbit.card(version, id)
    if (props.config.version === version && current === result.value && props.can('cards/:id')) card.value = detail
  })
}

function verify() {
  const task = confirmTask.value
  const current = result.value
  if (props.busy || !task || !canVerify.value || current?.kind !== 'orders' ||
      !current.data.items.some(row => row.task_no === task && bound(row))) return
  const version = props.config.version
  props.run(async () => {
    confirmTask.value = ''
    evidence.value = undefined
    const detail = await orbit.verify(version, task)
    if (props.config.version === version && current === result.value && canVerify.value) evidence.value = detail
  })
}
</script>

<template>
  <section v-if="config.enabled" class="min-w-0 space-y-4 rounded-xl border bg-card p-4 text-sm sm:p-5">
    <template v-if="section === 'orders' && can('orders')">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="flex items-center gap-2 text-base font-semibold"><ListOrdered class="size-4" />{{ t('orbitcard.orders') }}</h2>
        <Button data-query-orders size="sm" variant="outline" :disabled="busy" @click="search()">
          <RefreshCw />{{ t('orbitcard.queryOrders') }}
        </Button>
      </div>
      <p class="text-xs text-muted-foreground">{{ t(result ? 'orbitcard.summaryHint' : 'orbitcard.orderPrompt') }}</p>
      <p v-if="result && can('orders/verify', 'POST') && !canVerify" class="text-xs text-muted-foreground">{{ t('orbitcard.verifyDisabled') }}</p>
    </template>

    <template v-else-if="section === 'money'">
      <template v-if="can('balance')">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h2 class="flex items-center gap-2 text-base font-semibold"><Wallet class="size-4" />{{ t('orbitcard.money') }}</h2>
          <Button data-query-balance size="sm" variant="outline" :disabled="busy" @click="refreshBalance">
            <RefreshCw />{{ t('orbitcard.queryBalance') }}
          </Button>
        </div>
        <dl class="grid grid-cols-2 gap-3 break-words lg:grid-cols-5">
          <div v-for="key in balanceKeys" :key="key" class="min-w-0">
            <dt class="text-xs text-muted-foreground">{{ t('orbitcard.' + key) }}</dt>
            <dd class="mt-1 break-all text-base font-semibold tabular-nums">{{ balance?.data[key] ?? '—' }}</dd>
          </div>
        </dl>
        <p v-if="balance" class="flex flex-wrap gap-x-4 text-xs text-muted-foreground">
          <span>{{ t('orbitcard.snapshotAt') }} {{ formatDate(balance.fetched_at) }}</span>
          <span v-if="balance.data.updated_at">{{ t('orbitcard.updated') }} {{ formatDate(balance.data.updated_at) }}</span>
        </p>
      </template>
      <form v-if="kind" class="space-y-3" :class="{ 'border-t pt-4': can('balance') }" @submit.prevent="search()">
        <div class="flex flex-wrap items-center gap-1.5">
          <Button v-for="k in available" :key="k" type="button" :data-kind="k" size="sm" class="rounded-full"
            :variant="kind === k ? 'default' : 'outline'" :aria-pressed="kind === k" :disabled="busy" @click="kind = k">
            {{ t('orbitcard.' + k) }}
          </Button>
          <Button v-if="kind === 'cards'" data-query-cards type="submit" size="sm" variant="outline" class="sm:ml-auto" :disabled="busy">
            <Search />{{ t('orbitcard.queryCards') }}
          </Button>
        </div>
        <div v-if="needsCard" class="flex flex-wrap items-end gap-2">
          <label class="grid min-w-0 flex-1 basis-32 gap-1 sm:max-w-56">
            <span class="text-xs text-muted-foreground">{{ t('orbitcard.cardId') }}</span>
            <Input v-model.trim="cardID" data-query-id inputmode="numeric" :disabled="busy" autocomplete="off" required />
          </label>
          <select v-if="kind === 'flows'" v-model="flowType" data-flow-type class="h-9 rounded-md border bg-background px-3 text-sm"
            :aria-label="t('orbitcard.type')" :disabled="busy">
            <option value="recharge">{{ t('orbitcard.recharge') }}</option>
            <option value="refund">{{ t('orbitcard.transfer') }}</option>
          </select>
          <Button type="submit" :disabled="busy || !valid"><Search />{{ t('orbitcard.search') }}</Button>
        </div>
      </form>
    </template>

    <template v-if="result && available.includes(result.kind)">
      <p v-if="!result.data.items.length" class="py-5 text-center text-sm text-muted-foreground">{{ t('orbitcard.empty') }}</p>
      <div v-else class="divide-y border-t">
        <template v-if="result.kind === 'orders'">
          <article v-for="order in result.data.items" :key="order.task_no" class="space-y-3 py-4 last:pb-0">
            <div class="flex flex-wrap items-center gap-3">
              <div class="min-w-0 flex-1 basis-40 break-all">
                <strong>{{ order.plan_type }}</strong>
                <span v-if="order.payment_region" class="ml-2 text-xs text-muted-foreground">{{ order.payment_region }}</span>
                <p class="mt-1 text-xs text-muted-foreground">{{ t('orbitcard.task') }} {{ order.task_no }}</p>
                <p class="mt-0.5 text-xs text-muted-foreground">{{ t('orbitcard.merchant') }} {{ order.client_order_no || '—' }}</p>
              </div>
              <div class="grid gap-0.5 text-xs">
                <span class="tabular-nums">{{ t('orbitcard.serviceFee') }} {{ money(order.service_fee, 'USDT') }}</span>
                <span class="text-muted-foreground">{{ label(order.fee_status) }}</span>
              </div>
              <Badge variant="secondary" class="max-w-full break-all" :class="order.status === 'succeeded' ? success : ''">
                {{ label(order.status) }}<template v-if="order.stage"> · {{ label(order.stage) }}</template>
              </Badge>
              <Button v-if="can('orders/verify', 'POST')" size="sm" variant="outline" data-verify
                :disabled="busy || !canVerify || !bound(order)" @click="confirmTask = order.task_no; evidence = undefined">
                {{ t('orbitcard.verify') }}
              </Button>
            </div>
            <div v-if="confirmTask === order.task_no && canVerify" class="space-y-2 rounded-lg border border-amber-500/40 bg-amber-500/5 p-3">
              <strong class="break-all">{{ confirmTask }}</strong>
              <p>{{ t('orbitcard.feeWarning') }}</p>
              <div class="flex flex-wrap gap-2">
                <Button size="sm" data-confirm :disabled="busy" @click="verify">{{ t('orbitcard.confirm') }}</Button>
                <Button size="sm" variant="outline" @click="confirmTask = ''">{{ t('orbitcard.cancel') }}</Button>
              </div>
            </div>
            <div v-if="canVerify && evidence?.task_no === order.task_no" role="status" class="space-y-1 break-words rounded-lg bg-muted/50 p-3">
              <strong>{{ t('orbitcard.status') }} · {{ evidence.outcome ? label(evidence.outcome) : t('orbitcard.unknown') }}</strong>
              <p>{{ t('orbitcard.source') }} {{ label(evidence.query_source) }}
                <span v-if="evidence.result_at"> · {{ formatDate(evidence.result_at) }}</span>
                <span v-if="evidence.stage"> · {{ label(evidence.stage) }}</span>
              </p>
              <p>{{ t('orbitcard.feeStatus') }} {{ label(evidence.fee_status) }} · {{ t('orbitcard.renewal') }}
                {{ t(evidence.subscription_cancelled == null ? 'orbitcard.unknown' : evidence.subscription_cancelled ? 'orbitcard.off' : 'orbitcard.notOff') }}
              </p>
              <p v-if="evidence.payment">{{ t('orbitcard.amount') }} {{ money(evidence.payment.amount, evidence.payment.currency) }}</p>
            </div>
          </article>
        </template>

        <template v-else-if="result.kind === 'cards'">
          <article v-for="row in result.data.items" :key="row.card_id" class="space-y-2 py-3 last:pb-0">
            <div class="flex flex-wrap items-center gap-3">
              <div class="min-w-0 flex-1 basis-32 break-all">
                <strong class="flex items-center gap-2"><CreditCard class="size-4 shrink-0" />{{ row.last_four ? '•••• ' + row.last_four : '—' }}</strong>
                <p class="text-xs text-muted-foreground">#{{ row.card_id }} · {{ row.product_code || '—' }}</p>
              </div>
              <span class="break-all tabular-nums">{{ row.balance ?? '—' }}</span>
              <Badge variant="secondary" class="max-w-full break-all" :class="row.status === 'ACTIVE' ? success : ''">{{ label(row.status) }}</Badge>
              <Button v-if="can('cards/:id')" data-card-detail variant="outline" size="sm" :disabled="busy || !validID(row.card_id)" @click="getCard(row.card_id)">{{ t('orbitcard.details') }}</Button>
            </div>
            <p v-if="can('cards/:id') && card?.card_id === row.card_id" role="status" class="break-all rounded-lg bg-muted/50 p-3">
              #{{ card.card_id }} · {{ card.product_code }} · {{ card.last_four ? '•••• ' + card.last_four : '—' }} · {{ label(card.status) }} · {{ t('orbitcard.cardBalance') }} {{ card.balance ?? '—' }}
            </p>
          </article>
        </template>
        <template v-else-if="result.kind === 'transactions'">
          <article v-for="tx in result.data.items" :key="tx.transaction_id" class="flex flex-wrap items-center gap-3 py-3 last:pb-0">
            <div class="min-w-0 flex-1 basis-36 break-all">
              <strong>{{ tx.transaction_type }} · #{{ tx.card_id }}</strong>
              <p class="text-xs text-muted-foreground">{{ t('orbitcard.transactionId') }} {{ tx.transaction_id }}</p>
            </div>
            <Badge variant="secondary" class="max-w-full break-all">{{ label(tx.status) }}</Badge>
            <div class="break-all tabular-nums sm:text-right">
              <p>{{ t('orbitcard.authAmount') }} {{ money(tx.authorization_amount, tx.authorization_currency) }}</p>
              <p>{{ t('orbitcard.settlement') }} {{ money(tx.settlement_amount, tx.settlement_currency) }}</p>
            </div>
          </article>
        </template>
        <template v-else>
          <article v-for="flow in result.data.items" :key="flow.order_no" class="flex flex-wrap items-center gap-3 py-3 last:pb-0">
            <div class="min-w-0 flex-1 basis-36 break-all">
              <strong>{{ t('orbitcard.' + flowType) }} · #{{ cardID }}</strong>
              <p class="text-xs text-muted-foreground">{{ t('orbitcard.order') }} {{ flow.order_no }}</p>
            </div>
            <Badge variant="secondary" class="max-w-full break-all">{{ label(flow.status) }}</Badge>
            <div class="break-all tabular-nums sm:text-right">
              <p>{{ t('orbitcard.amount') }} {{ flow.amount ?? '—' }}</p>
              <p class="text-xs text-muted-foreground">{{ t('orbitcard.fee') }} {{ flow.fee_amount ?? '—' }}</p>
            </div>
          </article>
        </template>
      </div>
      <div v-if="page > 1 || result.data.items.length === 20" class="flex flex-wrap items-center justify-end gap-2 text-sm">
        <Button size="sm" variant="outline" :disabled="busy || page <= 1" @click="search(page - 1)">{{ t('orbitcard.prev') }}</Button>
        {{ page }}
        <Button size="sm" variant="outline" :disabled="busy || page >= 100 || result.data.items.length < 20" @click="search(page + 1)">{{ t('orbitcard.next') }}</Button>
      </div>
    </template>
  </section>
</template>
