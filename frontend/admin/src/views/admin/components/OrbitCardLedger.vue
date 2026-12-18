<script setup lang="ts">
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDate, formatMoney } from '@/utils/format'
import { orbit, type CardAction, type CardBook, type CardCommand, type CardScenario, type OrbitPanel } from '@/api/orbitcard'

const props = defineProps<OrbitPanel>()
const { t } = useI18n()
const book = shallowRef<CardBook>()
const enabled = computed(() => props.config.mode === 'mock' && props.config.enabled)
const actions: CardAction[] = ['create', 'recharge', 'refund', 'freeze', 'unfreeze', 'delete']
const scenarios: CardScenario[] = ['success', 'processing', 'timeout', 'failed']
const action = ref<CardAction>('create')
const scenario = ref<CardScenario>('success')
const amount = ref('20.00')
const card = ref(1)
const quantity = ref(1)
const monetary = computed(() => ['create', 'recharge', 'refund'].includes(action.value))
const eligible = computed(() => book.value?.cards.filter(c => !c.operation_id && !c.order_id &&
  c.status === (action.value === 'unfreeze' ? 'CANCELLED' : 'ACTIVE')) ?? [])
const actionName = (key: string) => t('orbitcard.' + (key === 'refund' ? 'transfer' : key))
const scenarioName = (key: CardScenario) => t('orbitcard.' + (key === 'timeout' ? 'cardTimeout' : key))
watch(eligible, cards => {
  if (!cards.some(c => c.id === card.value)) card.value = cards[0]?.id ?? 0
})
const valid = computed(() => {
  if (action.value !== 'create' && !eligible.value.some(c => c.id === card.value)) return false
  if (!monetary.value) return true
  if (!/^(0|[1-9]\d{0,2})(\.\d{1,2})?$/.test(amount.value)) return false
  const cents = Math.round(Number(amount.value) * 100)
  const count = action.value === 'create' ? quantity.value : 1
  return cents >= (action.value === 'create' ? 1000 : 1) && count * cents <= 50000
})
const reload = () => props.run(async () => { book.value = await orbit.book() })
// A retry after a lost response must keep the same idempotency key.
let key = ''
watch([action, scenario, amount, quantity, card], () => { key = '' })
function request() {
  if (!valid.value || !enabled.value || !props.can('cardsim/request', 'POST')) return
  props.run(async () => {
    key ||= Array.from(crypto.getRandomValues(new Uint8Array(16)), b => b.toString(16).padStart(2, '0')).join('')
    const cmd: CardCommand = { key, scenario: scenario.value, action: action.value }
    if (monetary.value) cmd.amount = amount.value
    if (action.value === 'create') cmd.quantity = quantity.value
    else cmd.card_id = card.value
    book.value = await orbit.request(cmd)
    key = ''
  })
}
function review(id: number, decision: 'approve' | 'reject' | 'verify') {
  if (decision === 'approve' && !enabled.value) return
  if (!props.can(decision === 'verify' ? 'cardsim/reconcile' : 'cardsim/approve', 'POST')) return
  props.run(async () => { book.value = await orbit.review(id, decision) })
}
onMounted(reload)
</script>

<template>
  <div class="space-y-4">
    <section class="space-y-4 rounded-xl border bg-card p-4">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="font-semibold">{{ t('orbitcard.ledger') }}</h2>
        <Button size="sm" variant="outline" :disabled="busy" @click="reload"><RefreshCw class="size-4" />{{ t('orbitcard.refresh') }}</Button>
      </div>
      <p class="text-sm text-muted-foreground">{{ t('orbitcard.reviewHint') }}</p>
      <div v-if="book" class="grid grid-cols-2 gap-2 lg:grid-cols-4">
        <div v-for="field in (['balance', 'reserved', 'fee_balance_usdt', 'fee_reserved_usdt'] as const)" :key="field" class="rounded-lg bg-muted/50 p-3">
          <p class="text-xs text-muted-foreground">{{ t('orbitcard.' + field) }}</p>
          <p class="mt-1 font-semibold tabular-nums">{{ formatMoney(book[field], field.endsWith('_usdt') ? 'USDT' : book.currency) }}</p>
        </div>
      </div>
      <form v-if="book && enabled && can('cardsim/request', 'POST')" data-request class="space-y-3" @submit.prevent="request">
        <fieldset :disabled="busy" class="flex flex-wrap items-end gap-3 text-sm">
          <label>{{ t('orbitcard.actions') }}
            <select v-model="action" class="block h-9 rounded-md border bg-background px-3">
              <option v-for="a in actions" :key="a" :value="a">{{ actionName(a) }}</option>
            </select>
          </label>
          <label v-if="action === 'create'">{{ t('orbitcard.quantity') }}
            <select v-model="quantity" class="block h-9 rounded-md border bg-background px-3">
              <option v-for="n in 20" :key="n" :value="n">{{ n }}</option>
            </select>
          </label>
          <label v-else>{{ t('orbitcard.mockCard') }}
            <select v-model="card" class="block h-9 rounded-md border bg-background px-3">
              <option v-if="!eligible.length" :value="0" disabled>{{ t('orbitcard.noCard') }}</option>
              <option v-for="c in eligible" :key="c.id" :value="c.id">#{{ c.id }} · {{ formatMoney(c.balance, c.currency) }}</option>
            </select>
          </label>
          <label v-if="monetary">{{ t('orbitcard.perCard') }} (USD)<Input v-model="amount" inputmode="decimal" class="w-32" required /></label>
          <label>{{ t('orbitcard.scenario') }}
            <select v-model="scenario" class="block h-9 rounded-md border bg-background px-3">
              <option v-for="s in scenarios" :key="s" :value="s">{{ scenarioName(s) }}</option>
            </select>
          </label>
          <Button type="submit" :disabled="busy || !valid">{{ t('orbitcard.request') }}</Button>
        </fieldset>
        <p class="text-xs text-muted-foreground">{{ t('orbitcard.limit') }}</p>
      </form>
    </section>
    <template v-if="book">
      <section class="space-y-2 rounded-xl border bg-card p-4">
        <h3 class="font-semibold">{{ t('orbitcard.review') }}</h3>
        <p v-if="!book.operations.length" class="text-sm text-muted-foreground">{{ t('orbitcard.empty') }}</p>
        <Table v-else>
          <TableHeader><TableRow>
            <TableHead v-for="h in ['requestNo','type','cardId','perCard','scenario','actor','approver','status','actions']" :key="h">{{ t('orbitcard.' + h) }}</TableHead>
          </TableRow></TableHeader>
          <TableBody><TableRow v-for="op in [...book.operations].reverse()" :key="op.id">
            <TableCell>#{{ op.id }}</TableCell>
            <TableCell>{{ actionName(op.action) }} × {{ op.quantity }}</TableCell>
            <TableCell>{{ op.card_id || op.card_ids?.join(', ') || '—' }}</TableCell>
            <TableCell>{{ formatMoney(op.amount, book.currency) }}</TableCell>
            <TableCell>{{ scenarioName(op.scenario) }}</TableCell>
            <TableCell>#{{ op.actor }}</TableCell><TableCell>{{ op.approver || '—' }}</TableCell>
            <TableCell>{{ t('orbitcard.' + op.status) }}</TableCell>
            <TableCell class="space-x-2">
              <template v-if="op.status === 'awaiting_approval' && can('cardsim/approve', 'POST')">
                <Button v-if="enabled" data-approve size="sm" :disabled="busy" @click="review(op.id, 'approve')">{{ t('orbitcard.approve') }}</Button>
                <Button size="sm" variant="outline" :disabled="busy" @click="review(op.id, 'reject')">{{ t('orbitcard.reject') }}</Button>
              </template>
              <Button v-if="['processing', 'pending_confirm'].includes(op.status) && can('cardsim/reconcile', 'POST')"
                data-reconcile size="sm" variant="outline" :disabled="busy" @click="review(op.id, 'verify')">{{ t('orbitcard.reconcile') }}</Button>
            </TableCell>
          </TableRow></TableBody>
        </Table>
      </section>
      <section class="space-y-2 rounded-xl border bg-card p-4">
        <h3 class="font-semibold">{{ t('orbitcard.cards') }}</h3>
        <Table>
          <TableHeader><TableRow>
            <TableHead v-for="h in ['cardId','status','balance','held','requestNo','order']" :key="h">{{ t('orbitcard.' + h) }}</TableHead>
          </TableRow></TableHeader>
          <TableBody><TableRow v-for="c in book.cards" :key="c.id">
            <TableCell>#{{ c.id }}</TableCell><TableCell>{{ t('orbitcard.' + c.status) }}</TableCell>
            <TableCell>{{ formatMoney(c.balance, c.currency) }}</TableCell><TableCell>{{ formatMoney(c.held, c.currency) }}</TableCell>
            <TableCell>{{ c.operation_id || '—' }}</TableCell><TableCell>{{ c.order_id || '—' }}</TableCell>
          </TableRow></TableBody>
        </Table>
      </section>
      <section class="space-y-2 rounded-xl border bg-card p-4">
        <h3 class="font-semibold">{{ t('orbitcard.historyFlows') }}</h3>
        <p v-if="!book.flows.length" class="text-sm text-muted-foreground">{{ t('orbitcard.empty') }}</p>
        <Table v-else>
          <TableHeader><TableRow>
            <TableHead v-for="h in ['date','type','cardId','requestNo','order','amount','cardBalance','balance']" :key="h">{{ t('orbitcard.' + h) }}</TableHead>
          </TableRow></TableHeader>
          <TableBody><TableRow v-for="f in [...book.flows].reverse()" :key="f.id">
            <TableCell>{{ formatDate(f.created_at) }}</TableCell><TableCell>{{ actionName(f.action) }}</TableCell>
            <TableCell>#{{ f.card_id }}</TableCell><TableCell>{{ f.operation_id || '—' }}</TableCell>
            <TableCell>{{ f.order_id || '—' }}</TableCell><TableCell>{{ formatMoney(f.amount, book.currency) }}</TableCell>
            <TableCell>{{ formatMoney(f.card_balance, book.currency) }}</TableCell><TableCell>{{ formatMoney(f.balance, book.currency) }}</TableCell>
          </TableRow></TableBody>
        </Table>
      </section>
    </template>
  </div>
</template>
