<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { RefreshCw, TriangleAlert } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { formatDate } from '@/utils/format'
import { notifySuccess } from '@/utils/notify'
import { orbit, type CardAction, type CardDecision, type CardOperation, type CardRequest, type OrbitPanel } from '@/api/orbitcard'

const props = defineProps<OrbitPanel>()
const { t } = useI18n()
const items = shallowRef<CardOperation[]>([])
const viewer = ref(0)
const page = ref(1)
const refreshRequired = ref(false)
const decision = shallowRef<{ op: CardOperation; kind: CardDecision }>()
const action = ref<CardAction>()
const card = ref('')
const product = ref('')
const amount = ref('')
const writes = computed(() => props.config.enabled && props.config.live_writes && props.config.card_operations_enabled)
const requestAllowed = computed(() => writes.value && props.can('card-operations', 'POST') && props.config.allowed_actions.length > 0)
const monetary = computed(() => action.value === 'create' || action.value === 'recharge' || action.value === 'refund')
const amounts = ['fee_amount', 'total_debit_amount', 'credit_amount', 'refunded_amount'] as const
const hasIssuanceReceipt = (op: CardOperation) => op.action === 'create' && op.status === 'succeeded'
const issuanceFields = [
  ['open_card_fee', 'ledgerOpenFee'],
  ['recharge_fee', 'ledgerRechargeFee'],
  ['fee_amount', 'ledgerFeeTotal'],
  ['total_debit_amount', 'total_debit_amount'],
] as const
const isID = (id: number) => Number.isSafeInteger(id) && id > 0

// Avoid binary floating point rounding even at the configured limit.
function cents(value: string) {
  if (!/^(0|[1-9]\d{0,11})(?:\.\d{1,2})?$/.test(value)) return 0n
  const [whole, fraction = ''] = value.split('.')
  return BigInt(whole + fraction.padEnd(2, '0'))
}
const validAmount = (value: string) => cents(value) > 0n && cents(value) <= cents(props.config.max_amount)
const valid = computed(() => {
  if (!action.value || !props.config.allowed_actions.includes(action.value)) return false
  if (monetary.value && !validAmount(amount.value)) return false
  if (action.value === 'create') return /^[A-Za-z0-9._:-]{1,128}$/.test(product.value)
  return /^[1-9]\d*$/.test(card.value) && isID(Number(card.value))
})
const canReview = (op: CardOperation, kind: CardDecision) => {
  if (!isID(viewer.value) || !isID(op.id) || !isID(op.actor) || refreshRequired.value ||
    !props.can(`card-operations/${op.id}/${kind}`, 'POST')) return false
  if (kind === 'approve' || kind === 'reject') {
    if (op.actor === viewer.value || op.status !== 'awaiting_approval') return false
    if (kind === 'reject') return true
    if (!op.can_approve || !writes.value || !props.config.allowed_actions.includes(op.action)) return false
    if (['create', 'recharge', 'refund'].includes(op.action) && !validAmount(op.amount)) return false
    return op.action === 'create' ? !!op.product_code : isID(op.card_id)
  }
  if (!props.config.enabled || op.can_reconcile !== true || !['submitting', 'uncertain', 'processing'].includes(op.status)) return false
  if (kind === 'replay') return writes.value && op.action === 'create' && props.config.allowed_actions.includes('create') &&
    viewer.value === op.approver && viewer.value !== op.actor && validAmount(op.amount)
  return op.action !== 'create'
}
const decisions = ['approve', 'reject', 'reconcile', 'replay'] as const
const needsManualCheck = (op: CardOperation) => ['processing', 'uncertain'].includes(op.status) &&
  (op.action === 'delete' || (['recharge', 'refund'].includes(op.action) && !op.order_no))
function reload(next = page.value) {
  props.run(async () => {
    decision.value = undefined
    viewer.value = 0
    items.value = []
    const response = await orbit.operations(props.config.version, next)
    items.value = response.items
    viewer.value = response.admin_id
    page.value = next
    refreshRequired.value = false
  })
}
// Preserve the same request ID for an intentional retry of an unchanged draft.
let requestID = ''
watch([action, amount, product, card], () => { requestID = '' })
watch(action, () => {
  amount.value = ''
  product.value = ''
  card.value = ''
})
function submit() {
  const selected = action.value
  if (!selected || !viewer.value || refreshRequired.value || !valid.value || !requestAllowed.value) return
  props.run(async () => {
    requestID ||= crypto.randomUUID()
    const cmd: CardRequest = { action: selected, request_id: requestID }
    if (monetary.value) cmd.amount = amount.value
    if (selected === 'create') cmd.product_code = product.value
    else cmd.card_id = Number(card.value)
    refreshRequired.value = true
    const result = await orbit.request(props.config.version, cmd)
    if (result.actor !== viewer.value) throw new Error('Requester mismatch')
    if (page.value === 1) items.value = [result, ...items.value.filter(item => item.id !== result.id)].slice(0, 20)
    else notifySuccess(t('orbitcard.submitted', { id: result.id }))
    action.value = undefined
    refreshRequired.value = false
  })
}
function confirmDecision() {
  if (!decision.value) return
  const { op, kind } = decision.value
  if (!canReview(op, kind) || !items.value.includes(op)) return
  props.run(async () => {
    decision.value = undefined
    refreshRequired.value = true
    const updated = await orbit.review(props.config.version, op.id, kind)
    if (updated.action !== op.action || updated.actor !== op.actor) throw new Error('Operation mismatch')
    items.value = items.value.map(row => row.id === op.id ? updated : row)
    refreshRequired.value = false
  })
}
useAdminQuery({ ledger_page: queryValue(page, 'page') }, () => reload())

onMounted(() => reload())
</script>

<template>
  <div class="min-w-0 space-y-4">
    <section v-if="requestAllowed" class="space-y-4 rounded-xl border bg-card p-4">
      <h2 class="font-semibold">{{ t('orbitcard.newRequest') }}</h2>
      <form data-request class="space-y-3" @submit.prevent="submit">
        <fieldset :disabled="busy || !viewer || refreshRequired" class="grid min-w-0 gap-3 text-sm sm:grid-cols-2 lg:grid-cols-4 lg:items-end">
          <label class="grid gap-1">{{ t('orbitcard.actions') }}
            <select v-model="action" data-action class="h-9 min-w-0 rounded-md border bg-background px-3" required>
              <option :value="undefined" disabled>{{ t('orbitcard.selectAction') }}</option>
              <option v-for="a in config.allowed_actions" :key="a" :value="a">{{ t('orbitcard.' + a) }}</option>
            </select>
          </label>
          <label v-if="action === 'create'" class="grid gap-1">{{ t('orbitcard.product') }}
            <Input v-model.trim="product" data-product maxlength="128" autocomplete="off" required />
          </label>
          <label v-else-if="action" class="grid gap-1">{{ t('orbitcard.cardId') }}
            <Input v-model.trim="card" data-card-id inputmode="numeric" autocomplete="off" required />
          </label>
          <label v-if="monetary" class="grid gap-1">{{ t('orbitcard.principal') }}
            <Input v-model.trim="amount" data-amount inputmode="decimal" autocomplete="off" required />
          </label>
          <Button type="submit" :disabled="busy || !valid || !viewer || refreshRequired">{{ t('orbitcard.request') }}</Button>
        </fieldset>
        <p v-if="monetary" class="text-sm" :class="amount && !validAmount(amount) ? 'text-destructive' : 'text-muted-foreground'">
          {{ t('orbitcard.limitHint', { amount: config.max_amount }) }}
        </p>
        <p v-if="action" class="text-sm text-muted-foreground">{{ t('orbitcard.' + action + 'Effect') }}</p>
        <p class="text-xs text-muted-foreground">{{ t('orbitcard.reviewHint') }}</p>
      </form>
    </section>

    <section class="min-w-0 space-y-3">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="font-semibold">{{ t('orbitcard.review') }}</h2>
        <Button data-refresh size="sm" variant="outline" :disabled="busy" @click="reload()"><RefreshCw class="size-4" />{{ t('orbitcard.refresh') }}</Button>
      </div>
      <p v-if="refreshRequired && !busy" role="alert" class="rounded-lg border border-destructive/40 p-3 text-sm text-destructive">{{ t('orbitcard.recovery') }}</p>
      <p v-if="viewer && !items.length" class="rounded-xl border bg-card p-5 text-center text-sm text-muted-foreground">{{ t('orbitcard.empty') }}</p>
      <article v-for="op in items" :key="op.id" class="space-y-3 rounded-xl border bg-card p-4 text-sm">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <div class="flex flex-wrap items-center gap-2">
            <strong>{{ t('orbitcard.' + op.action) }}</strong>
            <Badge :variant="op.status === 'failed' || op.status === 'uncertain' ? 'destructive' : 'secondary'">{{ t('orbitcard.' + op.status) }}</Badge>
            <span class="text-xs text-muted-foreground">{{ t('orbitcard.requestNo') }} #{{ op.id }}</span>
          </div>
          <span class="text-xs text-muted-foreground">{{ t('orbitcard.updated') }} {{ formatDate(op.updated_at) }}</span>
        </div>
        <dl class="grid grid-cols-2 gap-3 break-all rounded-lg bg-muted/40 p-3 sm:grid-cols-3 xl:grid-cols-5">
          <div v-if="op.product_code"><dt class="text-xs text-muted-foreground">{{ t('orbitcard.product') }}</dt><dd>{{ op.product_code }}</dd></div>
          <div v-if="op.card_id"><dt class="text-xs text-muted-foreground">{{ t('orbitcard.cardId') }}</dt><dd>#{{ op.card_id }}</dd></div>
          <div v-if="op.amount"><dt class="text-xs text-muted-foreground">{{ t('orbitcard.principal') }}</dt><dd class="font-semibold tabular-nums">{{ op.amount }}</dd></div>
          <div v-if="op.order_no"><dt class="text-xs text-muted-foreground">{{ t('orbitcard.upstreamOrder') }}</dt><dd>{{ op.order_no }}</dd></div>
          <div v-for="key in hasIssuanceReceipt(op) ? [] : amounts.filter(k => op[k])" :key="key">
            <dt class="text-xs text-muted-foreground">{{ t('orbitcard.' + key) }}</dt><dd class="tabular-nums">{{ op[key] }}</dd>
          </div>
          <div><dt class="text-xs text-muted-foreground">{{ t('orbitcard.actor') }}</dt><dd>#{{ op.actor }}</dd></div>
          <div v-if="op.approver"><dt class="text-xs text-muted-foreground">{{ t('orbitcard.approver') }}</dt><dd>#{{ op.approver }}</dd></div>
          <div><dt class="text-xs text-muted-foreground">{{ t('orbitcard.date') }}</dt><dd>{{ formatDate(op.created_at) }}</dd></div>
        </dl>
        <section v-if="hasIssuanceReceipt(op)" data-issuance-fees class="space-y-2 rounded-lg border p-3">
          <h3 class="font-medium">{{ t('orbitcard.ledgerFees') }}</h3>
          <dl class="grid grid-cols-2 gap-3 break-all lg:grid-cols-4">
            <div v-for="[key, label] in issuanceFields" :key="key">
              <dt class="text-xs text-muted-foreground">{{ t('orbitcard.' + label) }}</dt>
              <dd class="tabular-nums" :class="{ 'text-muted-foreground': !op[key] }">{{ op[key] || t('orbitcard.ledgerFeeMissing') }}</dd>
            </div>
          </dl>
        </section>
        <p v-if="op.actor === viewer && op.status === 'awaiting_approval'" class="text-xs text-muted-foreground">{{ t('orbitcard.noSelfReview') }}</p>
        <p v-if="op.next_check_at" class="text-xs text-muted-foreground">{{ t('orbitcard.nextCheck') }} {{ formatDate(op.next_check_at) }}</p>
        <p v-if="needsManualCheck(op)" class="text-sm text-destructive">{{ t('orbitcard.manualCheck') }}</p>
        <p v-else-if="op.status === 'uncertain'" class="text-sm text-destructive">{{ t('orbitcard.recovery') }}</p>
        <div v-if="decisions.some(kind => canReview(op, kind))" class="flex flex-wrap justify-end gap-2">
          <Button v-for="kind in decisions.filter(k => canReview(op, k))" :key="kind" :data-decision="kind"
            :variant="kind === 'reject' || kind === 'reconcile' ? 'outline' : 'default'"
            size="sm" :disabled="busy" @click="decision = { op, kind }">{{ t('orbitcard.' + kind) }}</Button>
        </div>
      </article>
      <div v-if="page > 1 || items.length === 20" class="flex flex-wrap items-center justify-end gap-2 text-sm">
        <Button size="sm" variant="outline" :disabled="busy || page <= 1" @click="reload(page - 1)">{{ t('orbitcard.prev') }}</Button>
        {{ page }}
        <Button size="sm" variant="outline" :disabled="busy || items.length < 20 || page >= 100000" @click="reload(page + 1)">{{ t('orbitcard.next') }}</Button>
      </div>
    </section>

    <Dialog :open="!!decision" @update:open="open => { if (!open) decision = undefined }">
      <DialogContent v-if="decision" class="max-h-[90dvh] max-w-[min(32rem,94vw)] overflow-auto rounded-xl">
        <DialogHeader>
          <DialogTitle class="pr-6">{{ t('orbitcard.' + decision.kind) }} · {{ t('orbitcard.' + decision.op.action) }}</DialogTitle>
          <DialogDescription>{{ t('orbitcard.' + decision.kind + 'Hint') }}</DialogDescription>
        </DialogHeader>
        <dl class="grid grid-cols-2 gap-3 break-all rounded-lg bg-muted/50 p-3 text-sm">
          <div><dt class="text-muted-foreground">{{ t('orbitcard.requestNo') }}</dt><dd>#{{ decision.op.id }}</dd></div>
          <div><dt class="text-muted-foreground">{{ t('orbitcard.actor') }}</dt><dd>#{{ decision.op.actor }}</dd></div>
          <div v-if="decision.op.card_id"><dt class="text-muted-foreground">{{ t('orbitcard.cardId') }}</dt><dd>#{{ decision.op.card_id }}</dd></div>
          <div v-if="decision.op.product_code"><dt class="text-muted-foreground">{{ t('orbitcard.product') }}</dt><dd>{{ decision.op.product_code }}</dd></div>
          <div v-if="decision.op.amount"><dt class="text-muted-foreground">{{ t('orbitcard.principal') }}</dt><dd class="font-bold">{{ decision.op.amount }}</dd></div>
          <div v-if="decision.op.order_no"><dt class="text-muted-foreground">{{ t('orbitcard.upstreamOrder') }}</dt><dd>{{ decision.op.order_no }}</dd></div>
        </dl>
        <div v-if="decision.kind === 'approve' || decision.kind === 'replay'" class="flex gap-2 text-sm font-medium text-destructive">
          <TriangleAlert class="mt-0.5 size-4 shrink-0" />{{ t('orbitcard.' + decision.op.action + 'Effect') }}
        </div>
        <DialogFooter class="gap-2">
          <Button variant="outline" @click="decision = undefined">{{ t('orbitcard.cancel') }}</Button>
          <Button data-confirm-decision :variant="decision.kind === 'reconcile' ? 'default' : 'destructive'"
            :disabled="busy || !canReview(decision.op, decision.kind)" @click="confirmDecision">
            {{ t('orbitcard.' + decision.kind + 'Confirm') }}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  </div>
</template>
