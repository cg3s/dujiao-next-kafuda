<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  ArrowRightLeft, Cable, Check, ChevronDown, ClipboardCheck, CreditCard, Layers, ListOrdered,
  LockKeyhole, LockKeyholeOpen, PlugZap, Radio, RefreshCw, Save, ShieldCheck, SlidersHorizontal, TriangleAlert, Wallet,
} from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Switch } from '@/components/ui/switch'
import {
  orbit, type OrbitBalance, type OrbitCatalog, type OrbitConfig, type OrbitPanel, type OrbitSettings, type OrbitSnapshot,
} from '@/api/orbitcard'
import { useAdminAuthStore } from '@/stores/auth'
import { notifyError, notifySuccess } from '@/utils/notify'
import { formatDate } from '@/utils/format'
import OrbitCardCatalog from './components/OrbitCardCatalog.vue'
import OrbitCardRead from './components/OrbitCardRead.vue'
import OrbitCardLedger from './components/OrbitCardLedger.vue'

const { t, te } = useI18n()
const auth = useAdminAuthStore()
const can: OrbitPanel['can'] = (path, method = 'GET') => auth.hasPermission(`${method}:/admin/orbitcard/${path}`)
const config = shallowRef<OrbitConfig>()
const draft = ref<OrbitSettings>()
const catalog = shallowRef<OrbitCatalog>()
const balance = shallowRef<OrbitSnapshot<OrbitBalance>>()
const connection = ref<'untested' | 'connected' | 'connectionFailed'>('untested')
const busy = ref(false)
const syncing = ref(false)
const notice = ref(false)
const advanced = ref(false)
const confirmWrites = ref(false)
const tabs = computed(() => ([
  { key: 'settings', icon: SlidersHorizontal, visible: true },
  { key: 'orders', icon: ListOrdered, visible: can('orders') },
  { key: 'money', icon: ArrowRightLeft, visible: ['balance', 'cards', 'transactions', 'flows'].some(k => can(k)) },
  { key: 'ledger', icon: ClipboardCheck, visible: can('card-operations') },
] as const).filter(tab => tab.visible))
const active = ref<'settings' | 'orders' | 'money' | 'ledger'>('settings')
const editable = computed(() => can('config', 'PUT') && !busy.value)
const dirty = computed(() => !!draft.value && !!config.value && (
  draft.value.enabled !== config.value.enabled ||
  draft.value.card_operations_enabled !== config.value.card_operations_enabled ||
  draft.value.detail_reconcile_enabled !== config.value.detail_reconcile_enabled
))
const invalid = computed(() => draft.value?.enabled && (!config.value?.read_ready ||
  (draft.value.detail_reconcile_enabled && !config.value?.detail_ready) ||
  (draft.value.card_operations_enabled && !config.value?.card_operations_ready)))
const canRead = computed(() => config.value?.enabled && config.value.read_ready && !dirty.value)
const connectionState = computed(() => {
  if (!config.value?.read_ready) return 'notReady'
  return config.value.enabled ? connection.value : 'disabled'
})
const available = computed(() => {
  const amount = balance.value?.data.available_balance
  if (!amount || !can('balance')) return '—'
  // Retain every decimal digit returned by the provider.
  const [integer, fraction] = amount.split('.')
  return (integer ?? '').replace(/\B(?=(\d{3})+(?!\d))/g, ',') + (fraction ? '.' + fraction : '')
})
const canSync = computed(() => can('catalog') && can('catalog/sync', 'POST'))

const run: OrbitPanel['run'] = async operation => {
  if (busy.value) return
  busy.value = true
  notice.value = false
  try {
    await operation()
  } catch (e) {
    notice.value = true
    if (!(e as { __notified?: boolean })?.__notified) notifyError(t('orbitcard.loadError'))
  } finally {
    busy.value = false
  }
}

function resetDraft(next: OrbitConfig) {
  const { mode, version, enabled, detail_reconcile_enabled, card_operations_enabled } = next
  draft.value = { mode, version, enabled, detail_reconcile_enabled, card_operations_enabled }
}
async function apply(next: OrbitConfig) {
  config.value = next
  resetDraft(next)
  active.value = 'settings'
  advanced.value = !next.read_ready
  balance.value = undefined
  catalog.value = undefined
  connection.value = 'untested'
  if (!next.enabled || !next.read_ready) return
  // Page loads only read our own versioned snapshots. A failed balance read
  // must not discard a valid catalog (and vice versa).
  const [account, products] = await Promise.allSettled([
    can('balance') && can('snapshot') ? orbit.balanceSnapshot(next.version) : undefined,
    can('catalog') ? orbit.catalog(next.version) : undefined,
  ])
  if (account.status === 'fulfilled') balance.value = account.value ?? undefined
  if (products.status === 'fulfilled') catalog.value = products.value
  if (account.status === 'rejected' || products.status === 'rejected') notice.value = true
}
const reload = () => run(async () => apply(await orbit.config()))
const save = () => run(async () => {
  if (!draft.value || !can('config', 'PUT') || !dirty.value || invalid.value) return
  if (draft.value.card_operations_enabled && !config.value?.card_operations_enabled && !confirmWrites.value) {
    confirmWrites.value = true
    return
  }
  confirmWrites.value = false
  const updated = await orbit.save(draft.value)
  notifySuccess(t('orbitcard.saved'))
  await apply(updated)
})
function toggle(enabled: boolean) {
  if (!draft.value) return
  draft.value.enabled = enabled
  if (!enabled) {
    draft.value.detail_reconcile_enabled = false
    draft.value.card_operations_enabled = false
  }
}

function updateBalance(snapshot: OrbitSnapshot<OrbitBalance>) {
  balance.value = snapshot
  connection.value = 'connected'
}
const testConnection = () => run(async () => {
  if (!canRead.value || !config.value || !can('balance')) return
  try {
    const result = await orbit.query(config.value.version, 'balance')
    if (result.kind !== 'balance' || result.data?.available_balance == null) throw new Error('Invalid balance')
    updateBalance({ data: result.data, fetched_at: new Date().toISOString() })
    notifySuccess(t('orbitcard.testOK'))
  } catch (e) {
    connection.value = 'connectionFailed'
    throw e
  }
})
const sync = () => run(async () => {
  if (!canRead.value || !config.value || !canSync.value) return
  syncing.value = true
  try {
    const result = await orbit.syncCatalog(config.value.version)
    catalog.value = result
    const { plans, products, regions } = result.failed
    if (plans && products) notifyError(t('orbitcard.syncFailed'))
    else if (plans || products || regions.length) notifyError(t('orbitcard.syncPartial'))
    else notifySuccess(t('orbitcard.syncOK'))
  } finally {
    syncing.value = false
  }
})
onMounted(reload)
</script>

<template>
  <div class="orbit-page min-w-0 space-y-5" :aria-busy="busy" data-orbit>
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2.5">
        <h1 class="text-2xl font-semibold tracking-tight">{{ t('orbitcard.title') }}</h1>
        <Badge variant="outline" class="gap-1 rounded-md bg-card px-2 py-1 font-medium">
          <ShieldCheck class="size-3.5" />{{ t('orbitcard.production') }}
        </Badge>
      </div>
      <div v-if="config && active === 'settings'" class="orbit-actions flex flex-wrap items-center gap-2">
        <Button v-if="can('balance')" size="sm" variant="outline" data-test-connection
          :disabled="busy || !canRead" @click="testConnection">
          <PlugZap />{{ t('orbitcard.testConnection') }}
        </Button>
        <Button v-if="canSync" size="sm" variant="outline" data-sync :disabled="busy || !canRead" @click="sync">
          <RefreshCw :class="{ 'animate-spin': syncing }" />{{ t(syncing ? 'orbitcard.syncing' : 'orbitcard.syncCatalog') }}
        </Button>
        <Button v-if="can('config', 'PUT')" size="sm" data-save :disabled="!editable || !dirty || invalid" @click="save">
          <Save />{{ t('orbitcard.save') }}
        </Button>
      </div>
    </header>
    <div v-if="notice" role="alert" class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-destructive/40 bg-destructive/5 p-3 text-sm text-destructive">
      {{ t('orbitcard.loadError') }}
      <Button size="sm" variant="outline" :disabled="busy" @click="reload">{{ t('orbitcard.reload') }}</Button>
    </div>
    <template v-if="config && draft">
      <div class="orbit-stats grid grid-cols-2 gap-3">
        <div>
          <div>{{ t('orbitcard.connectionState') }}<Radio /></div>
          <strong class="gap-2 text-base" :class="{
            'text-emerald-700 dark:text-emerald-400': connectionState === 'connected',
            'text-destructive': connectionState === 'connectionFailed',
          }" data-connection aria-live="polite">
            <span class="ml-1 size-2 shrink-0 rounded-full bg-current ring-4 ring-current/10" />
            {{ t('orbitcard.' + connectionState) }}
          </strong>
        </div>
        <div v-if="can('balance')">
          <div>{{ t('orbitcard.available') }}<Wallet /></div>
          <strong class="break-all text-xl tabular-nums" data-balance>{{ available }}</strong>
          <p v-if="balance" class="mt-1 text-[11px] text-muted-foreground">{{ formatDate(balance.fetched_at) }}</p>
        </div>
        <div v-if="can('catalog')">
          <div>{{ t('orbitcard.plans') }}<Layers /></div>
          <strong class="gap-1.5 text-xl tabular-nums" data-plan-count>
            {{ catalog?.plans?.data.plans.length ?? '—' }}
            <span v-if="catalog?.plans" class="text-xs font-normal text-muted-foreground">{{ t('orbitcard.unitPlans') }}</span>
          </strong>
        </div>
        <div>
          <div>{{ t('orbitcard.cardGate') }}<CreditCard /></div>
          <strong class="gap-1.5 text-base" :class="{ 'text-amber-700 dark:text-amber-400': config.live_writes }">
            <component :is="config.live_writes ? LockKeyholeOpen : LockKeyhole" class="size-4 shrink-0" />
            {{ t(config.live_writes ? 'orbitcard.enabled' : 'orbitcard.disabled') }}
          </strong>
        </div>
      </div>
      <nav class="orbit-tabs flex flex-wrap items-end gap-x-6 border-b" :aria-label="t('orbitcard.title')">
        <button v-for="tab in tabs" :key="tab.key" :data-tab="tab.key" type="button"
          class="-mb-px inline-flex min-h-10 items-center justify-center gap-1.5 border-b-2 pb-2 text-sm transition-colors disabled:opacity-50"
          :class="active === tab.key ? 'border-primary font-semibold text-foreground' : 'border-transparent text-muted-foreground hover:text-foreground'"
          :aria-pressed="active === tab.key" :disabled="busy || (dirty && tab.key !== 'settings')"
          @click="active = tab.key; notice = false">
          <component :is="tab.icon" class="size-4" />{{ t('orbitcard.' + tab.key) }}
        </button>
      </nav>
      <template v-if="active === 'settings'">
        <section class="min-w-0 overflow-hidden rounded-xl border bg-card text-sm shadow-sm">
          <div class="space-y-4 p-4 sm:p-5">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <h2 class="flex items-center gap-2 text-base font-semibold"><Cable class="size-[18px]" />{{ t('orbitcard.connection') }}</h2>
              <div class="flex items-center gap-2">
                <Button v-if="dirty" variant="ghost" size="sm" :disabled="busy" @click="resetDraft(config)">{{ t('orbitcard.cancel') }}</Button>
                <label for="oc-read" class="font-medium">{{ t('orbitcard.enable') }}</label>
                <Switch id="oc-read" data-read :model-value="draft.enabled" :aria-label="t('orbitcard.enable')"
                  :disabled="!editable || (!draft.enabled && !config.read_ready)" @update:model-value="toggle" />
              </div>
            </div>
            <dl class="orbit-fields grid min-w-0 grid-cols-2 gap-3">
              <div class="orbit-url">
                <dt>{{ t('orbitcard.apiUrl') }}</dt>
                <dd><span>https://orbitcard.cc</span><LockKeyhole class="size-3.5 text-muted-foreground" /></dd>
              </div>
              <div v-for="key in ['apiKey', 'apiSecret']" :key="key">
                <dt>{{ t('orbitcard.' + key) }}</dt>
                <dd>
                  <span aria-hidden="true" class="overflow-hidden font-mono tracking-wider">{{ config.read_ready ? '••••••••••••' : '—' }}</span>
                  <span class="inline-flex shrink-0 items-center gap-1 text-[11px]" :class="config.read_ready ? 'text-emerald-700 dark:text-emerald-400' : 'text-muted-foreground'">
                    <Check v-if="config.read_ready" class="size-3.5" />{{ t(config.read_ready ? 'orbitcard.configured' : 'orbitcard.notReady') }}
                  </span>
                </dd>
              </div>
            </dl>
            <div class="orbit-permissions grid gap-4 border-t pt-4">
              <div class="flex items-center justify-between gap-3">
                <div>
                  <label for="oc-detail" class="font-medium">{{ t('orbitcard.detail') }}</label>
                  <p class="mt-1 text-xs text-muted-foreground">{{ t('orbitcard.manualHint') }}</p>
                </div>
                <Switch id="oc-detail" data-detail v-model="draft.detail_reconcile_enabled" :aria-label="t('orbitcard.detail')"
                  :disabled="!editable || !draft.enabled || (!draft.detail_reconcile_enabled && !config.detail_ready)" />
              </div>
              <div class="flex items-center justify-between gap-3">
                <div>
                  <label for="oc-writes" class="font-medium">{{ t('orbitcard.operations') }}</label>
                  <p class="mt-1 text-xs text-muted-foreground">{{ t('orbitcard.doubleApproval') }}</p>
                </div>
                <Switch id="oc-writes" data-writes v-model="draft.card_operations_enabled" :aria-label="t('orbitcard.operations')"
                  :disabled="!editable || !draft.enabled || (!draft.card_operations_enabled && !config.card_operations_ready)" />
              </div>
            </div>
            <div v-if="draft.card_operations_enabled" class="flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-500/5 p-3 text-xs text-amber-800 dark:text-amber-300">
              <TriangleAlert class="size-4 shrink-0" />
              <p>{{ t('orbitcard.realWarning') }} {{ t('orbitcard.limit') }} {{ config.max_amount }}</p>
            </div>
          </div>
          <div class="flex flex-wrap items-center justify-between gap-1 border-t bg-muted/25 px-4 py-2 text-xs text-muted-foreground sm:px-5">
            <span class="inline-flex items-center gap-1.5"><LockKeyhole class="size-3.5" />{{ t('orbitcard.locked') }}</span>
            <Button variant="ghost" size="xs" class="gap-1 px-1" :aria-expanded="advanced" aria-controls="oc-extra" data-advanced @click="advanced = !advanced">
              {{ t('orbitcard.advanced') }}<ChevronDown class="transition-transform" :class="{ 'rotate-180': advanced }" />
            </Button>
          </div>
          <div v-show="advanced" id="oc-extra" class="space-y-3 border-t p-4 text-xs sm:px-5">
            <div class="flex flex-wrap items-center justify-between gap-3">
              <p>{{ t('orbitcard.env') }}</p>
              <Button variant="outline" size="xs" :disabled="busy || dirty" @click="reload"><RefreshCw />{{ t('orbitcard.reload') }}</Button>
            </div>
            <dl class="space-y-2 rounded-lg bg-muted/40 p-3">
              <div v-for="entry in [
                { ready: config.read_ready, vars: 'ORBITCARD_ALLOW_READS=1 · ORBITCARD_API_KEY · ORBITCARD_API_SECRET' },
                { ready: config.detail_ready, vars: 'ORBITCARD_ALLOW_VERIFICATION=1' },
                { ready: config.card_operations_ready, vars: 'ORBITCARD_CARD_ACTIONS · ORBITCARD_MAX_AMOUNT' },
              ]" :key="entry.vars" class="flex items-start gap-3">
                <dt class="shrink-0" :class="{ 'text-emerald-700 dark:text-emerald-400': entry.ready }">{{ t(entry.ready ? 'orbitcard.ready' : 'orbitcard.notReady') }}</dt>
                <dd class="break-all font-mono text-muted-foreground">{{ entry.vars }}</dd>
              </div>
            </dl>
            <div class="flex flex-wrap items-center gap-2">
              <span class="text-muted-foreground">{{ t('orbitcard.allowlist') }}</span>
              <Badge v-for="action in config.allowed_actions" :key="action" variant="secondary">{{ t('orbitcard.' + action) }}</Badge>
              <span v-if="!config.allowed_actions.length">{{ t('orbitcard.unready') }}</span>
              <span class="text-muted-foreground">{{ t('orbitcard.limit') }}</span>
              <strong>{{ config.max_amount || '—' }}</strong>
            </div>
            <p v-if="config.blockers.length" class="text-muted-foreground">
              {{ t('orbitcard.blockers') }} · {{ config.blockers.map(key => te('orbitcard.' + key) ? t('orbitcard.' + key) : t('orbitcard.unknown')).join(' · ') }}
            </p>
          </div>
        </section>
        <OrbitCardCatalog v-if="can('catalog')" :catalog="catalog" :busy="busy" :enabled="config.enabled" />
      </template>
      <template v-else-if="active === 'ledger'">
        <p v-if="!config.read_ready" class="text-sm text-muted-foreground">{{ t('orbitcard.unready') }} · {{ t('orbitcard.env') }}</p>
        <template v-else>
          <p v-if="!config.live_writes" class="text-sm text-muted-foreground">{{ t('orbitcard.history') }}</p>
          <OrbitCardLedger v-bind="{ config, busy, can, run }" />
        </template>
      </template>
      <OrbitCardRead v-else-if="config.enabled" :key="active" :section="active" :balance="balance"
        v-bind="{ config, busy, can, run }" @balance="updateBalance" />
      <p v-else class="text-sm text-muted-foreground">{{ t('orbitcard.enableFirst') }}</p>
      <Dialog v-model:open="confirmWrites">
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{{ t('orbitcard.confirmWrites') }}</DialogTitle>
            <DialogDescription>{{ t('orbitcard.realWarning') }}</DialogDescription>
          </DialogHeader>
          <div class="space-y-2 text-sm">
            <p>{{ t('orbitcard.allowlist') }} · {{ config.allowed_actions.map(action => t('orbitcard.' + action)).join(' / ') }}</p>
            <p>{{ t('orbitcard.limitHint', { amount: config.max_amount }) }}</p>
            <p>{{ t('orbitcard.operationsHint') }}</p>
          </div>
          <DialogFooter>
            <Button variant="outline" @click="confirmWrites = false">{{ t('orbitcard.cancel') }}</Button>
            <Button data-confirm-writes :disabled="busy" @click="save">{{ t('orbitcard.confirmEnable') }}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </template>
  </div>
</template>

<style scoped>
.orbit-page { container-type: inline-size; }
.orbit-stats > div {
  min-width: 0;
  border: 1px solid hsl(var(--border));
  border-radius: var(--radius-xl, .75rem);
  background: hsl(var(--card));
  padding: .875rem 1rem;
}
.orbit-stats > div > div,
.orbit-fields dd {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .4rem;
}
.orbit-stats > div > div, .orbit-fields dt {
  color: hsl(var(--muted-foreground));
  font-size: .75rem;
}
.orbit-stats > div > div svg { width: 1rem; height: 1rem; flex-shrink: 0; }
.orbit-stats strong { display: flex; align-items: center; margin-top: .375rem; line-height: 1.6rem; }
.orbit-fields > div { min-width: 0; }
.orbit-fields dd {
  margin-top: .375rem;
  padding: .5rem .625rem;
  border: 1px solid hsl(var(--border));
  border-radius: .5rem;
  background: hsl(var(--muted) / .32);
  font-size: .8125rem;
  line-height: 1.25rem;
}
@container (min-width: 39rem) {
  .orbit-stats { grid-template-columns: none; grid-auto-flow: column; grid-auto-columns: 1fr; }
  .orbit-fields { grid-template-columns: 1.1fr 1fr 1fr; }
  .orbit-permissions { grid-template-columns: 1fr 1fr; gap: 1.25rem; }
  .orbit-permissions > div:first-child { border-right: 1px solid hsl(var(--border)); padding-right: 1.25rem; }
}
@container (max-width: 38.999rem) {
  .orbit-stats { gap: .5rem; }
  .orbit-stats > div { padding: .75rem; }
  .orbit-stats strong { font-size: 1rem; margin-top: .25rem; }
  .orbit-actions { width: 100%; gap: .375rem; }
  .orbit-actions button { flex: 1; padding-inline: .25rem; white-space: normal; height: auto; min-height: 2.375rem; gap: .25rem; }
  .orbit-tabs { gap: .375rem; justify-content: space-between; }
  .orbit-tabs button { font-size: .75rem; flex: 1 1 0%; min-width: 0; overflow-wrap: anywhere; }
  .orbit-tabs button svg { display: none; }
  .orbit-url { grid-column: 1 / -1; display: flex; align-items: center; gap: 1rem; }
  .orbit-url dd { margin: 0; border: 0; background: none; flex: 1; padding: 0; }
}
@container (max-width: 22rem) {
  .orbit-actions button svg, .orbit-stats > div > div svg { display: none; }
  .orbit-fields dd { padding-inline: .375rem; font-size: .75rem; }
}
</style>
