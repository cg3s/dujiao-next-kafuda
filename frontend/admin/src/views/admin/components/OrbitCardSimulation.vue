<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, RefreshCw, ShoppingCart } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { formatDate, formatMoney } from '@/utils/format'
import { orbit, type Advance, type Buyer, type OrbitPanel, type OrbitPricing, type OrbitSKU, type OrbitState, type Scenario } from '@/api/orbitcard'

const props = defineProps<OrbitPanel>()
const { t } = useI18n()
const scenarios: Scenario[] = ['success', 'captcha', 'captcha_rotate', 'failed', 'timeout', 'late_success', 'fee_pending']
const state = shallowRef<OrbitState>()
const buyer = ref<Buyer>('member')
const scenario = ref<Scenario>('success')
const selected = ref<number>()
const card = ref('1')
const editing = ref<OrbitSKU>()
const price = ref<OrbitPricing>()
const funding = ref('')
const payment = ref('')
const mayAdvance = computed(() => props.can('simulation/advance', 'POST'))
const enabled = computed(() => mayAdvance.value && props.config.mode === 'mock' && props.config.enabled)
const order = computed(() => state.value?.orders.find(o => o.id === selected.value) ?? state.value?.orders[0])
const queue = computed(() => state.value?.orders.filter(o => ['processing', 'uncertain'].includes(o.stage) ||
  (o.stage === 'completed' && o.delivered && o.fee_status === 'charge_pending')) ?? [])
const steps = ['payment', 'authorization', 'fulfillment']
const step = computed(() => {
  switch (order.value?.stage) {
    case 'pending_payment': return 0
    case 'awaiting_authorization': return 1
    case 'completed': return 3
    default: return 2
  }
})
const allowed = computed(() => {
  const o = order.value
  if (!o || !mayAdvance.value) return []
  const actions: Advance[] = []
  if (o.delivered) {
    if (o.stage === 'completed' && o.fee_status === 'charge_pending') actions.push({ action: 'reconcile', order_id: o.id })
    return actions
  }
  if (o.stage === 'pending_payment' && enabled.value) actions.push({ action: 'pay', order_id: o.id })
  if (o.stage === 'awaiting_authorization' && enabled.value) actions.push({ action: 'authorize', order_id: o.id, card_id: Number(card.value) })
  if (o.stage === 'processing') actions.push({ action: 'query', order_id: o.id })
  if (o.stage === 'awaiting_captcha') actions.push({ action: 'verify', order_id: o.id })
  if (o.stage === 'uncertain') actions.push({ action: 'reconcile', order_id: o.id })
  if (['awaiting_authorization', 'failed'].includes(o.stage) && ['none', 'released'].includes(o.fee_status)) {
    actions.push({ action: 'refund', order_id: o.id })
  }
  return actions
})
const reload = () => props.run(async () => {
  editing.value = undefined
  state.value = await orbit.simulation()
})
function advance(command: Advance) {
  if (!state.value || !mayAdvance.value || (!enabled.value && !['query', 'reconcile', 'refund', 'verify', 'recover'].includes(command.action))) return
  const { version } = state.value
  const next = queue.value[queue.value.length - 1]
  props.run(async () => {
    state.value = await orbit.advance(version, command)
    if (command.action === 'checkout') selected.value = state.value.orders[0]?.id
    if (command.action === 'recover') selected.value = next?.id
    if (command.action === 'price') editing.value = undefined
  })
}
function edit(sku: OrbitSKU) {
  editing.value = sku
  price.value = { ...sku.pricing }
  funding.value = String(sku.pricing.funding_bps / 100)
  payment.value = String(sku.pricing.payment_bps / 100)
}
function bps(value: string) {
  if (!/^\d{1,3}(?:\.\d{1,2})?$/.test(value) || Number(value) > 100) return -1
  const [whole, fraction = ''] = value.split('.')
  return Number(whole) * 100 + Number(fraction.padEnd(2, '0'))
}
const validRates = computed(() => bps(funding.value) >= 0 && bps(payment.value) >= 0)
function updatePrice() {
  if (!price.value || !editing.value || !validRates.value) return
  const pricing = { ...price.value, funding_bps: bps(funding.value), payment_bps: bps(payment.value) }
  advance({ action: 'price', sku: editing.value.code, pricing })
}
onMounted(reload)
</script>

<template>
  <div class="space-y-4">
    <section class="space-y-4 rounded-xl border bg-card p-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="font-semibold">{{ t('orbitcard.catalog') }}</h2>
          <p class="mt-1 text-xs text-muted-foreground">{{ t('orbitcard.fx') }}</p>
          <p v-if="state?.synced_at" class="mt-1 text-xs text-muted-foreground">{{ t('orbitcard.updated') }} {{ formatDate(state.synced_at) }}</p>
        </div>
        <div class="flex gap-2">
          <Button size="sm" variant="outline" :disabled="busy" @click="reload"><RefreshCw class="size-4" />{{ t('orbitcard.refresh') }}</Button>
          <Button v-if="enabled" data-sync size="sm" :disabled="busy || !state || !!editing" @click="advance({ action: 'sync' })">{{ t('orbitcard.sync') }}</Button>
        </div>
      </div>
      <p v-if="!state?.skus.length" class="rounded-lg bg-muted/40 p-5 text-center text-sm text-muted-foreground">{{ t('orbitcard.emptyCatalog') }}</p>
      <template v-else>
        <Table>
          <TableHeader><TableRow>
            <TableHead v-for="key in ['plan', 'area', 'quote', 'subtotal', 'paymentFee', 'cost', 'sale', 'actions']" :key="key">{{ t('orbitcard.' + key) }}</TableHead>
          </TableRow></TableHeader>
          <TableBody>
            <TableRow v-for="sku in state.skus" :key="sku.code">
              <TableCell class="font-medium">{{ sku.name }} {{ sku.seat_configuration }}</TableCell>
              <TableCell>{{ sku.region }}</TableCell>
              <TableCell>{{ formatMoney(sku.amount_usd, 'USD') }}</TableCell>
              <TableCell>{{ formatMoney(sku.subtotal_cny, 'CNY') }}</TableCell>
              <TableCell>{{ formatMoney(sku.payment_fee_cny, 'CNY') }}</TableCell>
              <TableCell>{{ formatMoney(sku.cost_cny, 'CNY') }}</TableCell>
              <TableCell class="font-semibold">{{ sku.available ? formatMoney(sku.sale_cny, 'CNY') : t('orbitcard.noQuote') }}</TableCell>
              <TableCell class="space-x-2">
                <Button variant="outline" size="sm" data-price :disabled="busy || !!editing" @click="edit(sku)">{{ t('orbitcard.price') }}</Button>
                <Button v-if="enabled" variant="secondary" size="sm" data-cart
                  :disabled="busy || !!editing || (!sku.available && !state.cart.includes(sku.code))"
                  @click="advance({ action: state.cart.includes(sku.code) ? 'remove' : 'add', sku: sku.code })">
                  {{ t(state.cart.includes(sku.code) ? 'orbitcard.remove' : 'orbitcard.add') }}
                </Button>
              </TableCell>
            </TableRow>
          </TableBody>
        </Table>
        <form v-if="editing && price" class="space-y-3 rounded-lg border bg-muted/30 p-4" @submit.prevent="updatePrice">
          <p class="text-sm font-semibold">{{ editing.name }} · {{ editing.region }} · {{ t('orbitcard.deposit') }} {{ formatMoney(editing.deposit_usd, 'USD') }}</p>
          <fieldset class="grid grid-cols-2 gap-3 text-sm md:grid-cols-3 xl:grid-cols-6" :disabled="busy || !enabled">
            <label>{{ t('orbitcard.serviceFee') }} (USDT)
              <Input v-model="price.service_fee_usdt" inputmode="decimal" pattern="[0-9]+([.][0-9]{1,8})?" required />
            </label>
            <label>{{ t('orbitcard.openFee') }} (USD)
              <Input v-model="price.open_fee_usd" inputmode="decimal" pattern="[0-9]+([.][0-9]{1,8})?" required />
            </label>
            <label>{{ t('orbitcard.shares') }}
              <select v-model="price.shares" class="block h-9 w-full rounded-md border bg-background px-3" :disabled="editing.category === 'credits'">
                <option v-for="n in 3" :key="n" :value="n">{{ n }}</option>
              </select>
            </label>
            <label>{{ t('orbitcard.funding') }} (%)<Input v-model="funding" inputmode="decimal" required /></label>
            <label>{{ t('orbitcard.paymentFee') }} (%)<Input v-model="payment" inputmode="decimal" required /></label>
            <label>{{ t('orbitcard.markup') }} (%)<Input v-model="price.markup_percent" inputmode="decimal" pattern="[0-9]+([.][0-9]{1,2})?" required /></label>
          </fieldset>
          <p class="text-xs text-muted-foreground">{{ t('orbitcard.priceHint') }}</p>
          <div class="flex gap-2">
            <Button v-if="enabled" type="submit" size="sm" :disabled="busy || !validRates">{{ t('orbitcard.reprice') }}</Button>
            <Button type="button" variant="outline" size="sm" :disabled="busy" @click="editing = undefined">{{ t('orbitcard.cancel') }}</Button>
          </div>
        </form>
        <div v-if="state.cart.length" class="space-y-3 border-t pt-4">
          <div class="flex flex-wrap items-center gap-3 text-sm">
            <ShoppingCart class="size-4" /><strong>{{ t('orbitcard.cart') }} ({{ state.cart.length }})</strong>
            <select v-model="buyer" :aria-label="t('orbitcard.buyer')" class="h-9 rounded-md border bg-background px-3" :disabled="busy || !enabled">
              <option value="member">{{ t('orbitcard.member') }}</option>
              <option value="guest">{{ t('orbitcard.guest') }}</option>
            </select>
            <select v-model="scenario" data-scenario :aria-label="t('orbitcard.scenario')" class="h-9 rounded-md border bg-background px-3" :disabled="busy || !enabled">
              <option v-for="s in scenarios" :key="s" :value="s">{{ t('orbitcard.' + s) }}</option>
            </select>
          </div>
          <div v-for="sku in state.skus.filter(s => state?.cart.includes(s.code))" :key="sku.code"
            class="flex flex-wrap items-center justify-between gap-2 rounded-lg bg-muted/50 px-3 py-2 text-sm">
            {{ sku.name }} · {{ sku.region }} · {{ formatMoney(sku.sale_cny, 'CNY') }}
            <Button v-if="enabled" size="sm" data-checkout :disabled="busy || !sku.available || !!editing"
              @click="advance({ action: 'checkout', sku: sku.code, scenario, buyer })">{{ t('orbitcard.checkout') }}</Button>
          </div>
        </div>
      </template>
    </section>

    <section class="space-y-4 rounded-xl border bg-card p-4">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <h2 class="font-semibold">{{ t('orbitcard.preview') }}</h2>
        <Button v-if="mayAdvance && queue.length && (queue.length > 1 || queue[0]?.id !== order?.id)"
          size="sm" data-recover variant="outline" :disabled="busy" @click="advance({ action: 'recover' })">
          <RefreshCw class="size-4" />{{ t('orbitcard.recoverNext', { count: queue.length }) }}
        </Button>
        <select v-if="order" :value="order.id" :disabled="busy" :aria-label="t('orbitcard.order')"
          class="h-9 max-w-full rounded-md border bg-background px-3 text-sm" @change="selected = Number(($event.target as HTMLSelectElement).value)">
          <option v-for="o in state?.orders" :key="o.id" :value="o.id">{{ o.order_no }} · {{ t('orbitcard.' + o.stage) }}</option>
        </select>
      </div>
      <p v-if="!order" class="text-sm text-muted-foreground">{{ t('orbitcard.noOrders') }}</p>
      <div v-else class="space-y-5 rounded-xl border bg-gradient-to-br from-primary/5 to-card p-4">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h3 class="font-semibold">{{ order.sku.name }} · {{ order.sku.region }} · {{ formatMoney(order.sku.sale_cny, 'CNY') }}</h3>
            <p class="mt-1 break-all text-xs text-muted-foreground">{{ order.child_no }} · {{ t('orbitcard.' + order.buyer) }} · {{ t('orbitcard.' + order.scenario) }}</p>
          </div>
          <Badge :variant="order.stage === 'failed' ? 'destructive' : 'secondary'">{{ t('orbitcard.' + order.stage) }}</Badge>
        </div>
        <ol v-if="!['failed', 'refunded'].includes(order.stage)" class="grid grid-cols-3">
          <li v-for="(s, i) in steps" :key="s" class="relative flex flex-col items-center gap-2 text-center text-sm"
            :class="i > step ? 'text-muted-foreground' : 'font-medium'" :aria-current="step === i ? 'step' : undefined">
            <div v-if="i" class="absolute right-1/2 top-4 h-0.5 w-full" :class="i <= step ? 'bg-emerald-500' : 'bg-border'" />
            <span class="relative flex size-8 items-center justify-center rounded-full"
              :class="i < step ? 'bg-emerald-600 text-white' : i === step ? 'bg-primary text-primary-foreground' : 'border bg-card'">
              <Check v-if="i < step" class="size-4" /><template v-else>{{ i + 1 }}</template>
            </span>
            {{ t('orbitcard.' + s) }}
          </li>
        </ol>
        <p class="text-sm text-muted-foreground">{{ t('orbitcard.feeStatus') }} · {{ t('orbitcard.' + order.fee_status) }}　
          {{ t('orbitcard.renewal') }} · {{ t(order.subscription_cancelled == null ? 'orbitcard.unknown' : order.subscription_cancelled ? 'orbitcard.off' : 'orbitcard.notOff') }}
          <span v-if="order.card_id"> · {{ t('orbitcard.cardId') }} #{{ order.card_id }}</span>
        </p>
        <p v-if="order.stage === 'uncertain'" class="text-sm font-medium">{{ t('orbitcard.recovery') }}</p>
        <p v-if="order.stage === 'awaiting_captcha'" class="text-sm font-medium">
          {{ t('orbitcard.challenge', { round: (order.verification_round ?? 0) + 1 }) }}
        </p>
        <div v-if="allowed.length" class="flex flex-wrap items-center gap-2">
          <label v-if="enabled && order.stage === 'awaiting_authorization'" class="flex items-center gap-2 text-sm">
            {{ t('orbitcard.mockCard') }}<Input v-model="card" inputmode="numeric" class="w-24" :disabled="busy" />
          </label>
          <Button v-for="cmd in allowed" :key="cmd.action" :data-step="cmd.action" size="sm"
            :variant="cmd.action === 'refund' ? 'outline' : 'default'"
            :disabled="busy || (cmd.action === 'authorize' && (!/^[1-9]\d*$/.test(card) || !Number.isSafeInteger(cmd.card_id)))"
            @click="advance(cmd)">{{ t('orbitcard.' + cmd.action) }}</Button>
        </div>
      </div>
      <p class="text-xs text-muted-foreground">{{ t('orbitcard.mockHint') }}</p>
    </section>
  </div>
</template>
