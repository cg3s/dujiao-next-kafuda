<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ExternalLink, FlaskConical, RefreshCw, Plus, ShieldCheck } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { useAdminAuthStore } from '@/stores/auth'
import { notifySuccess } from '@/utils/notify'
import { formatDate } from '@/utils/format'
import { simulator, type SimOrder, type SimProduct, type SimState } from '@/api/avanfinity'
import { simulationActions, type SimulationAction } from '../../../../shared/avanfinitySimulation'
import AvanfinityProductEditor from './components/AvanfinityProductEditor.vue'
import AvanfinityLive from './components/AvanfinityLive.vue'
import AvanfinityDirectConfig from './components/AvanfinityDirectConfig.vue'

const { t } = useI18n()
const auth = useAdminAuthStore()
const can = (path: string, method = 'POST') => auth.hasPermission(method + ':/admin/avanfinity/' + path)
const canDirect = computed(() => can('direct/config', 'GET'))
const canLive = computed(() => can('live/config', 'GET'))
const activeTab = ref<'direct' | 'live' | 'sim'>(canDirect.value ? 'direct' : 'sim')
const tabItems = computed(() => {
  const list: Array<{ id: 'direct' | 'live' | 'sim'; label: string }> = []
  if (canDirect.value) list.push({ id: 'direct', label: t('avanfinity.direct.tab') })
  if (canLive.value) list.push({ id: 'live', label: t('avanfinity.live.tab') })
  list.push({ id: 'sim', label: t('avanfinity.live.simulator') })
  return list
})
const state = ref<SimState>()
const failed = ref(false)
const busy = ref(false)
const budget = ref('')
const catalog = ref('normal')
const editing = ref(false)
const editingProduct = ref<SimProduct>()
const buyer = ref('member')
const scenario = ref('success')
const choice = ref('')
const scenarios = ['success','timeout','partial','unconfirmed','decline','challenge','no_quote']
const available = computed(() => !!state.value?.config.enabled && state.value.fresh)
const choices = computed(() => state.value?.products.flatMap(product =>
  product.skus.filter(s => s.active && s.available).map(sku => ({
    key: product.id + '/' + sku.code, product, sku,
  }))) ?? [])
const picked = computed(() => choices.value.find(c => c.key === choice.value))
let pending: { fingerprint: string; key: string } | undefined

async function run(task?: () => Promise<unknown>, savedID?: number) {
  if (busy.value) return
  busy.value = true
  failed.value = false
  try {
    if (task) await task()
    const next = await simulator.read()
    state.value = next
    budget.value = next.config.budget_usd
    catalog.value = next.config.catalog || 'normal'
    const first = choices.value.find(c => c.product.id === savedID)
    if (first || !picked.value) choice.value = first?.key ?? choices.value[0]?.key ?? ''
    if (task || savedID) notifySuccess(t('avanfinity.saved'))
  } catch {
    failed.value = true
  } finally {
    busy.value = false
  }
}
function configure(enabled: boolean) {
  const cfg = state.value!.config
  void run(() => simulator.configure(cfg.version, enabled, enabled ? budget.value.trim() : cfg.budget_usd))
}
function edit(product?: SimProduct) {
  editingProduct.value = product
  editing.value = true
}
function saved(id: number) {
  editing.value = false
  void run(undefined, id)
}
function create() {
  const item = picked.value
  if (!available.value || !item) return
  const data = { product_id: item.product.id, product_version: item.product.version,
    code: item.sku.code, buyer: buyer.value, scenario: scenario.value }
  const fingerprint = JSON.stringify(data)
  void run(async () => {
    // Keep the key if the response is lost. A changed selection is a new intent.
    if (!pending || pending.fingerprint !== fingerprint) pending = { fingerprint, key: crypto.randomUUID() }
    await simulator.create({ ...data, checkout_key: pending.key })
    pending = undefined
  })
}
function locked(action: SimulationAction) {
  return busy.value || editing.value || (!available.value && ['pay','confirm'].includes(action))
}
function advance(order: SimOrder, action: SimulationAction) {
  if (!locked(action)) void run(() => simulator.advance(order, action))
}
function switchTab(tab: 'direct' | 'live' | 'sim') {
  if (busy.value || editing.value) return
  activeTab.value = tab
  if (tab === 'sim' && !state.value) {
    void run()
  }
}
onMounted(() => {
  if (activeTab.value === 'sim') {
    void run()
  }
})
</script>

<template>
  <div class="mx-auto max-w-6xl space-y-5">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-3">
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('avanfinity.title') }}</h1>
        <span v-if="activeTab === 'sim'" class="inline-flex items-center gap-1.5 rounded-full border bg-muted px-3 py-1 text-xs font-medium">
          <FlaskConical class="size-3.5" />{{ t('avanfinity.badge') }}
        </span>
      </div>
      <Button v-if="activeTab === 'sim'" variant="outline" :disabled="busy || editing" @click="run()">
        <RefreshCw :class="{ 'animate-spin': busy }" />{{ t('avanfinity.refresh') }}
      </Button>
    </header>
    <div v-if="tabItems.length > 1" class="inline-flex flex-wrap gap-1 rounded-xl bg-muted p-1">
      <Button v-for="tab in tabItems" :key="tab.id" size="sm" :aria-pressed="tab.id === activeTab"
        :variant="tab.id === activeTab ? 'outline' : 'ghost'" :disabled="busy || editing" @click="switchTab(tab.id)">
        {{ tab.label }}
      </Button>
    </div>
    <AvanfinityDirectConfig v-if="activeTab === 'direct' && canDirect" />
    <AvanfinityLive v-else-if="activeTab === 'live' && canLive" />
    <template v-else>
    <p class="flex items-start gap-2 rounded-xl border bg-muted/40 px-4 py-3 text-sm">
      <ShieldCheck class="mt-0.5 size-4 shrink-0 text-emerald-600" />{{ t('avanfinity.warning') }}
    </p>
    <p v-if="failed" role="alert" class="text-destructive">{{ t('avanfinity.error') }}</p>
    <template v-if="state">
      <div class="grid gap-4 lg:grid-cols-2">
        <section class="av-panel">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <h2>{{ t('avanfinity.settings') }}</h2>
            <span class="text-sm font-medium" :class="state.config.enabled ? 'text-emerald-600' : 'text-muted-foreground'">
              {{ t(state.config.enabled ? 'avanfinity.on' : 'avanfinity.off') }}
            </span>
          </div>
          <div class="grid grid-cols-2 gap-3">
            <div v-for="key in (['held','spent'] as const)" :key="key" class="rounded-lg bg-muted/50 px-3 py-2">
              <span class="text-xs text-muted-foreground">{{ t('avanfinity.' + key) }}</span>
              <p class="break-all text-lg font-semibold tabular-nums">{{ key === 'held' ? state.config.held_usd : state.config.spent_usd }}</p>
            </div>
          </div>
          <div class="flex flex-wrap items-end gap-2">
            <label class="min-w-32 grow text-xs">{{ t('avanfinity.budget') }}
              <Input v-model="budget" class="mt-1.5" inputmode="decimal" :disabled="busy || editing || !can('config', 'PUT')" />
            </label>
            <template v-if="can('config', 'PUT')">
              <Button v-if="state.config.enabled" variant="outline" :disabled="busy || editing || budget === state.config.budget_usd" @click="configure(true)">{{ t('avanfinity.saveBudget') }}</Button>
              <Button :variant="state.config.enabled ? 'outline' : 'default'" :disabled="busy || editing" @click="configure(!state.config.enabled)">
                {{ t(state.config.enabled ? 'avanfinity.disable' : 'avanfinity.enable') }}
              </Button>
            </template>
          </div>
        </section>
        <section class="av-panel">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2>{{ t('avanfinity.catalog') }}</h2>
            <span class="text-xs text-muted-foreground">{{ state.config.synced_at ? formatDate(state.config.synced_at) : t('avanfinity.never') }}</span>
          </div>
          <p class="text-sm leading-6 text-muted-foreground">{{ t('avanfinity.quoteHint') }}</p>
          <div class="flex flex-wrap gap-2">
            <select v-model="catalog" :aria-label="t('avanfinity.catalog')" :disabled="busy || editing || !state.config.enabled">
              <option v-for="item in ['normal','rise','withdraw']" :key="item" :value="item">{{ t('avanfinity.' + item) }}</option>
            </select>
            <Button v-if="can('catalog/sync')" :disabled="busy || editing || !state.config.enabled" @click="run(() => simulator.sync(state!.config.version, catalog))">
              {{ t('avanfinity.sync') }}
            </Button>
          </div>
          <p class="text-xs text-muted-foreground">{{ t('avanfinity.expiry') }}</p>
        </section>
      </div>
      <p v-if="!available" class="text-sm text-muted-foreground">{{ t('avanfinity.blocked') }}</p>
      <AvanfinityProductEditor v-if="editing" :state="state" :product="editingProduct" @close="editing = false" @saved="saved" />
      <section v-else class="av-panel">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2>{{ t('avanfinity.products') }}</h2>
          <Button v-if="available && can('products/save')" :disabled="busy" @click="edit()"><Plus />{{ t('avanfinity.create') }}</Button>
        </div>
        <p v-if="!state.products.length" class="text-sm text-muted-foreground">{{ t('avanfinity.empty') }}</p>
        <div v-for="product in state.products" :key="product.id" class="flex flex-wrap items-center gap-3 border-t pt-3">
          <div class="min-w-0 flex-1">
            <h3 class="break-words text-sm font-semibold">{{ product.title }}</h3>
            <div class="mt-2 flex flex-wrap gap-2">
              <span v-for="sku in product.skus" :key="sku.code" class="rounded-lg border px-2 py-1 text-xs tabular-nums"
                :class="sku.active ? 'text-foreground' : 'text-muted-foreground line-through'">
                {{ sku.quote.plan }} · {{ sku.quote.country }} · {{ sku.available ? sku.price.sale_cny + ' CNY' : t('avanfinity.removed') }}
              </span>
            </div>
          </div>
          <Button v-if="can('products/save')" size="sm" variant="outline" :disabled="busy || !available" @click="edit(product)">{{ t('avanfinity.edit') }}</Button>
        </div>
      </section>
      <section v-if="available && !editing && can('simulation/orders')" class="av-panel">
        <h2>{{ t('avanfinity.test') }}</h2>
        <div class="flex flex-wrap items-end gap-3">
          <label class="flex min-w-0 flex-auto flex-col gap-1.5 text-xs">{{ t('avanfinity.select') }}
            <select v-model="choice" :disabled="busy">
              <option v-for="{ key, product, sku } in choices" :key="key" :value="key">
                {{ product.title }} · {{ sku.quote.plan }} · {{ sku.quote.country }} · {{ sku.price.sale_cny }} CNY
              </option>
            </select>
          </label>
          <label class="grid gap-1.5 text-xs">{{ t('avanfinity.buyer') }}
            <select v-model="buyer" :disabled="busy"><option v-for="v in ['member','guest']" :key="v" :value="v">{{ t('avanfinity.' + v) }}</option></select>
          </label>
          <label class="grid gap-1.5 text-xs">{{ t('avanfinity.scenario') }}
            <select v-model="scenario" :disabled="busy"><option v-for="v in scenarios" :key="v" :value="v">{{ t('avanfinity.' + v) }}</option></select>
          </label>
          <Button :disabled="busy || !picked" @click="create">{{ t('avanfinity.submit') }}</Button>
        </div>
      </section>
      <section class="av-panel">
        <h2>{{ t('avanfinity.orders') }}</h2>
        <p v-if="!state.orders.length" class="text-sm text-muted-foreground">{{ t('avanfinity.noOrders') }}</p>
        <article v-for="o in state.orders" :key="o.order_no" class="space-y-3 border-t pt-4">
          <div class="flex flex-wrap items-center justify-between gap-3">
            <div class="min-w-0 space-y-1">
              <h3 class="break-words text-sm font-semibold">{{ o.title }} · {{ o.sku.quote.plan }} · {{ o.sku.price.sale_cny }} CNY</h3>
              <p class="text-xs text-muted-foreground">{{ t('avanfinity.' + o.buyer) }} · {{ t('avanfinity.' + o.scenario) }}</p>
              <p class="break-all font-mono text-xs text-muted-foreground">{{ o.order_no }}</p>
            </div>
            <span class="rounded-full bg-muted px-3 py-1 text-xs font-medium">{{ t('avanfinity.' + o.stage) }}</span>
          </div>
          <div class="flex flex-wrap gap-2">
            <Button v-if="can('simulation/orders/:key','GET')" variant="outline" size="sm" as-child>
              <a :href="`/me/avanfinity-preview/${o.checkout_key}`" target="_blank" rel="noopener noreferrer">
                <ExternalLink />{{ t('avanfinity.front') }}
              </a>
            </Button>
            <template v-if="can('simulation/advance')">
              <Button v-for="action in simulationActions(o.stage, o.reason)" :key="action" :disabled="locked(action)"
                :variant="action === 'refund' ? 'outline' : 'default'" size="sm" @click="advance(o, action)">
                {{ t('avanfinity.' + action) }}
              </Button>
            </template>
          </div>
          <details class="rounded-lg bg-muted/40 px-3 py-2 text-xs leading-6">
            <summary class="cursor-pointer">{{ t('avanfinity.review') }}</summary>
            <div class="break-all text-muted-foreground">
              <p>{{ t('avanfinity.child') }} · {{ o.child_no }}</p>
              <p>{{ t('avanfinity.debit') }} · {{ o.sku.price.debit_usd }}</p>
              <p v-if="o.client_request_id">{{ t('avanfinity.request') }} · {{ o.client_request_id }}</p>
              <template v-if="o.evidence">
                <p>{{ t('avanfinity.upstream') }} · {{ o.evidence.id }}</p>
                <p>{{ t('avanfinity.details') }} · {{ o.evidence.operationStatus }} / {{ o.evidence.payment.status }} / {{ t(o.evidence.payment.targetConfirmed ? 'avanfinity.verified' : 'avanfinity.unknown') }}</p>
              </template>
            </div>
          </details>
        </article>
      </section>
    </template>
    </template>
  </div>
</template>

<style scoped>
@reference "../../style.css";
.av-panel { @apply min-w-0 space-y-4 rounded-xl border bg-card p-4 shadow-sm md:p-5; }
.av-panel h2 { @apply text-base font-semibold; }
select { @apply h-9 min-w-0 max-w-full rounded-md border border-input bg-card px-3 text-sm text-foreground disabled:opacity-50; }
</style>
