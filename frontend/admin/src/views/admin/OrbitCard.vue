<script setup lang="ts">
import { queryValue, useAdminQuery } from '@/composables/useAdminQuery'
import { computed, onMounted, ref, shallowRef, watch } from 'vue'
import { useIntervalFn, useTimestamp } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import {
  ArrowRightLeft, Cable, ChevronDown, ClipboardCheck, CreditCard, Layers, ListOrdered,
  LockKeyhole, LockKeyholeOpen, PlugZap, Radio, RefreshCw, Save, ShieldCheck, SlidersHorizontal, TriangleAlert, Wallet,
} from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Checkbox } from '@/components/ui/checkbox'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import {
  cardActions, orbit, type CardAction, type OrbitBalance, type OrbitCachePolicy, type OrbitCatalog, type OrbitConfig, type OrbitPanel,
  type OrbitSettings, type OrbitSnapshot, type OrbitDirectCatalog, type OrbitPricing,
} from '@/api/orbitcard'
import { useAdminAuthStore } from '@/stores/auth'
import { notifyError, notifySuccess } from '@/utils/notify'
import { formatDate } from '@/utils/format'
import OrbitCardCatalog from './components/OrbitCardCatalog.vue'
import OrbitCardPricing from './components/OrbitCardPricing.vue'
import OrbitCardCatalogCache from './components/OrbitCardCatalogCache.vue'
import OrbitCardRead from './components/OrbitCardRead.vue'
import OrbitCardLedger from './components/OrbitCardLedger.vue'

const { t, te } = useI18n()
const auth = useAdminAuthStore()
const can: OrbitPanel['can'] = (path, method = 'GET') => auth.hasPermission(`${method}:/admin/orbitcard/${path}`)
const config = shallowRef<OrbitConfig>()
const draft = ref<OrbitSettings>()
const apiKey = ref('')
const apiSecret = ref('')
const catalog = shallowRef<OrbitCatalog>()
const direct = shallowRef<OrbitDirectCatalog>()
const pricingFailed = ref(false)
const pendingPriceSync = ref<{ syncedAt?: string }>()
const loadingPricing = ref(false)
const balance = shallowRef<OrbitSnapshot<OrbitBalance>>()
const connection = ref<'untested' | 'connected' | 'connectionFailed'>('untested')
const busy = ref(false)
const syncing = ref(false)
const notice = ref(false)
const advanced = ref(false)
const confirmWrites = ref(false)
const confirmClear = ref(false)
const tabs = computed(() => ([
  { key: 'settings', icon: SlidersHorizontal, visible: true },
  { key: 'orders', icon: ListOrdered, visible: can('orders') },
  { key: 'money', icon: ArrowRightLeft, visible: ['balance', 'cards', 'transactions', 'flows'].some(k => can(k)) },
  { key: 'ledger', icon: ClipboardCheck, visible: can('card-operations') },
] as const).filter(tab => tab.visible))
const active = ref<'settings' | 'orders' | 'money' | 'ledger'>('settings')
const editable = computed(() => can('config', 'PUT') && !busy.value)
const replacing = computed(() => !!(apiKey.value || apiSecret.value))
const validCredential = (value: string) => /^[^\s\p{Cc}]+$/u.test(value) && new TextEncoder().encode(value).length <= 1024
const credentialsValid = computed(() => replacing.value
  ? config.value?.key_ready && validCredential(apiKey.value) && validCredential(apiSecret.value)
  : config.value?.read_ready)
// A new merchant must never inherit permission to operate cards.
watch(replacing, value => {
  if (value && draft.value) draft.value.card_operations_enabled = false
})
const policyChanged = computed(() => draft.value?.max_amount !== config.value?.max_amount ||
  draft.value?.allowed_actions.join() !== config.value?.allowed_actions.join())
const hasActions = computed(() => !!draft.value?.allowed_actions.length)
const limitValid = computed(() => {
  const amount = draft.value?.max_amount ?? ''
  return /^(0|[1-9]\d{0,11})(?:\.\d{1,2})?$/.test(amount) && /[1-9]/.test(amount)
})
const writesReady = computed(() => draft.value?.enabled && !replacing.value && config.value?.read_ready &&
  hasActions.value && limitValid.value)
const dirty = computed(() => !!draft.value && !!config.value && (
  replacing.value || policyChanged.value ||
  draft.value.enabled !== config.value.enabled ||
  draft.value.card_operations_enabled !== config.value.card_operations_enabled ||
  draft.value.detail_reconcile_enabled !== config.value.detail_reconcile_enabled
))
const invalid = computed(() =>
  ((replacing.value || draft.value?.enabled) && !credentialsValid.value) ||
  (hasActions.value && !limitValid.value) ||
  (draft.value?.card_operations_enabled && !writesReady.value))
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
const canEditCache = computed(() => can('catalog') && can('catalog/cache', 'PUT'))
const canReadPricing = computed(() => can('catalog') && can('direct-catalog') && can('pricing'))
const now = useTimestamp({ interval: 1000 })
const cooling = computed(() => !!catalog.value?.cache?.retry_at && Date.parse(catalog.value.cache.retry_at) > now.value)
const syncBlocked = computed(() => !canRead.value || cooling.value || catalog.value?.cache?.refreshing)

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
  apiKey.value = ''
  apiSecret.value = ''
  const { mode, version, enabled, detail_reconcile_enabled, card_operations_enabled, allowed_actions, max_amount } = next
  draft.value = { mode, version, enabled, detail_reconcile_enabled, card_operations_enabled, allowed_actions: [...allowed_actions], max_amount }
}
async function apply(next: OrbitConfig) {
  if (config.value) active.value = 'settings'
  config.value = next
  resetDraft(next)
  advanced.value = false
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
const clearCredentials = () => run(async () => {
  if (!config.value?.credentials_configured || !can('config', 'PUT') || !confirmClear.value) return
  confirmClear.value = false
  const updated = await orbit.save({
    mode: 'production', version: config.value.version, clear_credentials: true,
    enabled: false, detail_reconcile_enabled: false, card_operations_enabled: false,
    allowed_actions: [], max_amount: '',
  })
  notifySuccess(t('orbitcard.saved'))
  await apply(updated)
})
const save = () => run(async () => {
  if (!draft.value || !can('config', 'PUT') || !dirty.value || invalid.value) return
  const requiresConfirmation = draft.value.card_operations_enabled &&
    (!config.value?.card_operations_enabled || policyChanged.value)
  if (requiresConfirmation && !confirmWrites.value) {
    confirmWrites.value = true
    return
  }
  confirmWrites.value = false
  const updated = await orbit.save({
    ...draft.value,
    ...(replacing.value && { api_key: apiKey.value, api_secret: apiSecret.value }),
    confirm_card_operations: requiresConfirmation,
  })
  notifySuccess(t('orbitcard.saved'))
  await apply(updated)
})
function toggleAction(action: CardAction, checked: boolean) {
  const settings = draft.value
  if (!settings || !editable.value) return
  settings.allowed_actions = cardActions.filter(a => a === action ? checked : settings.allowed_actions.includes(a))
  if (!settings.allowed_actions.length) {
    settings.max_amount = ''
    settings.card_operations_enabled = false
  }
}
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
  if (syncBlocked.value || !config.value || !canSync.value) return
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
const saveCache = (policy: OrbitCachePolicy) => run(async () => {
  if (!canEditCache.value || !canRead.value || !config.value || policy.policy_version !== catalog.value?.cache?.policy_version) return
  catalog.value = await orbit.saveCatalogCache(config.value.version, policy)
  notifySuccess(t('orbitcard.cacheSaved'))
})
const reloadCache = () => run(async () => {
  if (!can('catalog') || !config.value?.enabled || !config.value.read_ready) return
  catalog.value = await orbit.catalog(config.value.version)
})

// Read the local pricing projection after every catalog refresh. A slow
// response from another merchant revision must never replace this view.
let pricingRequest = 0
async function loadPricing() {
  const request = ++pricingRequest
  pricingFailed.value = false
  if (!catalog.value || !canReadPricing.value || !config.value?.enabled || !config.value.read_ready) {
    direct.value = undefined
    pendingPriceSync.value = undefined
    loadingPricing.value = false
    return
  }
  loadingPricing.value = true
  try {
    const latest = await orbit.directCatalog()
    if (request === pricingRequest) {
      direct.value = latest
      if (catalog.value?.cache?.synced_at !== pendingPriceSync.value?.syncedAt ||
          latest.options.some(option => option.available)) pendingPriceSync.value = undefined
    }
  } catch {
    if (request === pricingRequest) {
      direct.value = undefined
      pricingFailed.value = true
    }
  } finally {
    if (request === pricingRequest) loadingPricing.value = false
  }
}
watch(catalog, loadPricing)
const savePricing = (input: OrbitPricing) => run(async () => {
  if (!canRead.value || !can('pricing', 'PUT') || loadingPricing.value || !direct.value ||
    input.version !== direct.value.pricing.version) return
  const pricing = await orbit.savePricing(input)
  // Any new policy invalidates the previous batch until the next catalog sync.
  direct.value = { ...direct.value, pricing, options: [] }
  pendingPriceSync.value = { syncedAt: catalog.value?.cache?.synced_at }
  notifySuccess(t('kafuda.config.catalog.feeSaved'))
})

// Only observe local snapshots when a scheduled update may have happened.
// A late response must never overwrite a manual sync, a policy save or a new connection.
let checking = false
useIntervalFn(async () => {
  const previous = catalog.value
  const cache = previous?.cache
  if (checking || busy.value || notice.value || active.value !== 'settings' || document.hidden ||
      !config.value || !canRead.value || !can('catalog') || !cache) return
  const due = (time?: string) => !!time && Date.parse(time) <= Date.now()
  if (!cache.refreshing && !due(cache.next_refresh_at) && !due(cache.retry_at) &&
      !(cache.status === 'fresh' && due(cache.expires_at))) return
  checking = true
  try {
    const latest = await orbit.catalog(config.value.version)
    if (!busy.value && catalog.value === previous) catalog.value = latest
  } catch {
    if (!busy.value && catalog.value === previous) notice.value = true
  } finally {
    checking = false
  }
}, 30_000)
useAdminQuery({ tab: queryValue(active, tabs.value.map(tab => tab.key)) })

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
        <Button v-if="canSync" size="sm" variant="outline" data-sync :disabled="busy || syncBlocked" @click="sync">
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
                <Button v-if="dirty" variant="ghost" size="sm" data-cancel :disabled="busy" @click="resetDraft(config)">{{ t('orbitcard.cancel') }}</Button>
                <label for="oc-read" class="font-medium">{{ t('orbitcard.enable') }}</label>
                <Switch id="oc-read" data-read :model-value="draft.enabled" :aria-label="t('orbitcard.enable')"
                  :disabled="!editable || (!draft.enabled && !credentialsValid)" @update:model-value="toggle" />
              </div>
            </div>
            <div class="orbit-fields grid min-w-0 grid-cols-2 gap-3">
              <div class="orbit-url">
                <span>{{ t('orbitcard.apiUrl') }}</span>
                <div><span>https://orbitcard.cc</span><LockKeyhole class="size-3.5 text-muted-foreground" /></div>
              </div>
              <label for="oc-api-key">
                {{ t('orbitcard.apiKey') }}
                <Input id="oc-api-key" v-model="apiKey" type="password" data-api-key autocomplete="new-password"
                  :disabled="!editable || !config.key_ready" :placeholder="config.credentials_configured ? '••••••••••••' : t('orbitcard.apiKey')" />
              </label>
              <label for="oc-api-secret">
                {{ t('orbitcard.apiSecret') }}
                <Input id="oc-api-secret" v-model="apiSecret" type="password" data-api-secret autocomplete="new-password"
                  :disabled="!editable || !config.key_ready" :placeholder="config.credentials_configured ? '••••••••••••' : t('orbitcard.apiSecret')" />
              </label>
            </div>
            <div class="flex flex-wrap items-center justify-between gap-2 text-xs text-muted-foreground">
              <div aria-live="polite">
                <p v-if="!config.key_ready" class="text-destructive">{{ t('orbitcard.keyUnavailable') }}</p>
                <p v-else-if="replacing && !credentialsValid" class="text-destructive">{{ t('orbitcard.invalidCredentials') }}</p>
                <p v-else-if="replacing">{{ t('orbitcard.replaceHint') }}</p>
                <p v-else-if="config.credentials_configured && !config.read_ready" class="text-destructive">{{ t('orbitcard.unreadable') }}</p>
                <p v-else-if="!can('config', 'PUT')">{{ t(config.read_ready ? 'orbitcard.configured' : 'orbitcard.unready') }}</p>
                <p v-else>{{ t(config.read_ready ? 'orbitcard.keepCredentials' : 'orbitcard.enterCredentials') }}</p>
              </div>
              <Button v-if="config.credentials_configured && can('config', 'PUT')" variant="ghost" size="xs"
                class="text-xs text-destructive" data-clear-credentials :disabled="busy || dirty" @click="confirmClear = true">
                {{ t('orbitcard.clearCredentials') }}
              </Button>
            </div>
            <div class="orbit-permissions grid gap-4 border-t pt-4">
              <div class="flex items-center justify-between gap-3">
                <div>
                  <label for="oc-detail" class="font-medium">{{ t('orbitcard.detail') }}</label>
                  <p class="mt-1 text-xs text-muted-foreground">{{ t('orbitcard.manualHint') }}</p>
                </div>
                <Switch id="oc-detail" data-detail v-model="draft.detail_reconcile_enabled" :aria-label="t('orbitcard.detail')"
                  :disabled="!editable || !draft.enabled || (!draft.detail_reconcile_enabled && !credentialsValid)" />
              </div>
              <div class="flex items-center justify-between gap-3">
                <div>
                  <label for="oc-writes" class="font-medium">{{ t('orbitcard.operations') }}</label>
                  <p class="mt-1 text-xs text-muted-foreground">{{ t(writesReady ? 'orbitcard.doubleApproval' : 'orbitcard.policyHint') }}</p>
                </div>
                <Switch id="oc-writes" data-writes v-model="draft.card_operations_enabled" :aria-label="t('orbitcard.operations')"
                  :disabled="!editable || (!draft.card_operations_enabled && !writesReady)" />
              </div>
            </div>
            <div class="orbit-policy grid items-start gap-4 rounded-lg bg-muted/35 p-3">
              <fieldset class="min-w-0">
                <legend class="text-xs text-muted-foreground">{{ t('orbitcard.allowlist') }}</legend>
                <div class="mt-2 flex flex-wrap gap-x-5 gap-y-2">
                  <label v-for="action in cardActions" :key="action" :for="'oc-allow-' + action"
                    class="inline-flex min-h-7 items-center gap-2" :class="{ 'cursor-pointer': editable }">
                    <Checkbox :id="'oc-allow-' + action" :data-allow-action="action" :disabled="!editable"
                      :model-value="draft.allowed_actions.includes(action)" @update:model-value="toggleAction(action, $event === true)" />
                    {{ t('orbitcard.' + action) }}
                  </label>
                </div>
              </fieldset>
              <div>
                <label for="oc-limit" class="block text-xs text-muted-foreground">{{ t('orbitcard.limit') }}</label>
                <Input id="oc-limit" v-model="draft.max_amount" data-max-amount inputmode="decimal" autocomplete="off"
                  class="mt-1.5 bg-card tabular-nums" :disabled="!editable || !hasActions"
                  :aria-invalid="hasActions && !limitValid" :placeholder="hasActions ? '0.00' : '—'" />
                <p v-if="hasActions && !limitValid" class="mt-1 text-xs text-destructive">{{ t('orbitcard.invalidLimit') }}</p>
              </div>
            </div>
            <div v-if="draft.card_operations_enabled" class="flex items-start gap-2 rounded-lg border border-amber-500/30 bg-amber-500/5 p-3 text-xs text-amber-800 dark:text-amber-300">
              <TriangleAlert class="size-4 shrink-0" />
              <p>{{ t('orbitcard.realWarning') }}</p>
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
              <p>{{ t('orbitcard.readHint') }}</p>
              <Button variant="outline" size="xs" :disabled="busy || dirty" @click="reload"><RefreshCw />{{ t('orbitcard.reload') }}</Button>
            </div>
            <p v-if="config.blockers.length" class="text-muted-foreground">
              {{ t('orbitcard.blockers') }} · {{ config.blockers.map(key => te('orbitcard.' + key) ? t('orbitcard.' + key) : t('orbitcard.unknown')).join(' · ') }}
            </p>
          </div>
        </section>
        <template v-if="can('catalog')">
          <OrbitCardCatalogCache :cache="catalog?.cache" :busy="busy" :pending="dirty" :cooling="cooling"
            :ready="config.enabled && config.read_ready" :editable="canEditCache" @reload="reloadCache" @save="saveCache" />
          <OrbitCardPricing v-if="canReadPricing && direct" :key="config.version" :settings="direct.pricing"
            :products="catalog?.products?.data ?? []" :busy="busy || dirty || loadingPricing"
            :editable="can('pricing', 'PUT')" @save="savePricing" />
          <div v-else-if="pricingFailed && canReadPricing" class="flex flex-wrap items-center justify-between gap-2 rounded-xl border p-4 text-sm" role="alert">
            {{ t('kafuda.config.catalog.feeRateUnavailable') }}
            <Button variant="outline" size="sm" :disabled="busy || dirty" @click="loadPricing">{{ t('orbitcard.reloadDirect') }}</Button>
          </div>
          <p v-if="pendingPriceSync && canReadPricing" class="text-xs text-amber-700 dark:text-amber-300" data-pricing-pending role="status">
            {{ t('kafuda.config.catalog.feeSaved') }}
          </p>
          <OrbitCardCatalog v-if="config.enabled && config.read_ready" :catalog="catalog" :busy="busy"
            :direct="canReadPricing && !loadingPricing ? direct : undefined" :enabled="config.enabled" />
        </template>
      </template>
      <template v-else-if="active === 'ledger'">
        <p v-if="!config.read_ready" class="text-sm text-muted-foreground">{{ t('orbitcard.setupRequired') }}</p>
        <template v-else>
          <p v-if="!config.live_writes" class="text-sm text-muted-foreground">{{ t('orbitcard.history') }}</p>
          <OrbitCardLedger v-bind="{ config, busy, can, run }" />
        </template>
      </template>
      <OrbitCardRead v-else-if="config.enabled" :key="active" :section="active" :balance="balance"
        v-bind="{ config, busy, can, run }" @balance="updateBalance" />
      <p v-else class="text-sm text-muted-foreground">{{ t('orbitcard.enableFirst') }}</p>
      <Dialog v-model:open="confirmClear">
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{{ t('orbitcard.clearCredentials') }}</DialogTitle>
            <DialogDescription>{{ t('orbitcard.clearHint') }}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" data-cancel-clear @click="confirmClear = false">{{ t('orbitcard.cancel') }}</Button>
            <Button variant="destructive" data-confirm-clear :disabled="busy" @click="clearCredentials">{{ t('orbitcard.confirmClear') }}</Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
      <Dialog v-model:open="confirmWrites">
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{{ t('orbitcard.confirmWrites') }}</DialogTitle>
            <DialogDescription>{{ t('orbitcard.realWarning') }}</DialogDescription>
          </DialogHeader>
          <div class="space-y-2 text-sm">
            <p>{{ t('orbitcard.allowlist') }} · {{ draft.allowed_actions.map(action => t('orbitcard.' + action)).join(' / ') }}</p>
            <p>{{ t('orbitcard.limitHint', { amount: draft.max_amount }) }}</p>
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
.orbit-url > div {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: .4rem;
}
.orbit-stats > div > div, .orbit-fields label, .orbit-url > span {
  color: hsl(var(--muted-foreground));
  font-size: .75rem;
}
.orbit-stats > div > div svg { width: 1rem; height: 1rem; flex-shrink: 0; }
.orbit-stats strong { display: flex; align-items: center; margin-top: .375rem; line-height: 1.6rem; }
.orbit-fields > * { min-width: 0; }
.orbit-fields input { margin-top: .375rem; color: hsl(var(--foreground)); }
.orbit-url > div {
  margin-top: .375rem;
  height: 2.25rem;
  padding-inline: .625rem;
  border: 1px solid hsl(var(--border));
  border-radius: .5rem;
  background: hsl(var(--muted) / .32);
  font-size: .8125rem;
  line-height: 1.25rem;
}
@container (min-width: 39rem) {
  .orbit-stats { grid-template-columns: none; grid-auto-flow: column; grid-auto-columns: 1fr; }
  .orbit-fields { grid-template-columns: 1.1fr 1fr 1fr; }
  .orbit-policy { grid-template-columns: minmax(0, 1fr) 12rem; }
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
  .orbit-url > div { margin: 0; border: 0; background: none; flex: 1; padding: 0; height: auto; }
  .orbit-policy fieldset > div { display: grid; grid-template-columns: repeat(auto-fit, minmax(5rem, 1fr)); gap: .375rem; }
}
@container (max-width: 22rem) {
  .orbit-actions button svg, .orbit-stats > div > div svg { display: none; }
  .orbit-fields { grid-template-columns: 1fr; }
  .orbit-url { flex-wrap: wrap; gap: .5rem; }
}
</style>
