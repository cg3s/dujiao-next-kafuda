<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { CreditCard, LockKeyhole, RefreshCw, Search, Settings2, TriangleAlert } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { orbit, type OrbitConfig, type OrbitPanel, type OrbitSettings } from '@/api/orbitcard'
import { useAdminAuthStore } from '@/stores/auth'
import { notifyError, notifySuccess } from '@/utils/notify'
import OrbitCardRead from './components/OrbitCardRead.vue'
import OrbitCardLedger from './components/OrbitCardLedger.vue'

const { t, te } = useI18n()
const auth = useAdminAuthStore()
const can: OrbitPanel['can'] = (path, method = 'GET') => auth.hasPermission(`${method}:/admin/orbitcard/${path}`)
const config = shallowRef<OrbitConfig>()
const draft = ref<OrbitSettings>()
const busy = ref(false)
const notice = ref(false)
const tabs = computed(() => [
  { key: 'settings', icon: Settings2, visible: true },
  { key: 'lookup', icon: Search, visible: ['balance', 'orders', 'plans', 'products', 'cards', 'transactions', 'flows'].some(k => can(k)) },
  { key: 'ledger', icon: CreditCard, visible: can('card-operations') },
].filter(tab => tab.visible))
const active = ref('settings')
const editable = computed(() => can('config', 'PUT') && !busy.value)
const dirty = computed(() => !!draft.value && !!config.value && (
  draft.value.enabled !== config.value.enabled ||
  draft.value.card_operations_enabled !== config.value.card_operations_enabled ||
  draft.value.detail_reconcile_enabled !== config.value.detail_reconcile_enabled
))
const invalid = computed(() => draft.value?.enabled && (!config.value?.read_ready ||
  (draft.value.detail_reconcile_enabled && !config.value?.detail_ready) ||
  (draft.value.card_operations_enabled && !config.value?.card_operations_ready)))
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
function apply(next: OrbitConfig) {
  config.value = next
  const { mode, version, enabled, detail_reconcile_enabled, card_operations_enabled } = next
  draft.value = { mode, version, enabled, detail_reconcile_enabled, card_operations_enabled }
  active.value = 'settings'
}
const reload = () => run(async () => apply(await orbit.config()))
const save = () => run(async () => {
  if (!draft.value || !can('config', 'PUT') || !dirty.value || invalid.value) return
  apply(await orbit.save(draft.value))
  notifySuccess(t('orbitcard.saved'))
})
function toggle(enabled: boolean) {
  if (!draft.value) return
  draft.value.enabled = enabled
  if (!enabled) {
    draft.value.detail_reconcile_enabled = false
    draft.value.card_operations_enabled = false
  }
}
onMounted(reload)
</script>

<template>
  <div class="min-w-0 space-y-5" :aria-busy="busy">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2">
        <h1 class="text-2xl font-bold tracking-tight">{{ t('orbitcard.title') }}</h1>
        <Badge v-if="config" :variant="config.enabled ? 'default' : 'secondary'">
          {{ t('orbitcard.' + config.mode) }} · {{ t(config.enabled ? 'orbitcard.enabled' : 'orbitcard.disabled') }}
        </Badge>
        <Badge v-if="config" :variant="config.live_writes ? 'destructive' : 'outline'">
          {{ t(config.live_writes ? 'orbitcard.writesOn' : 'orbitcard.writesOff') }}
        </Badge>
      </div>
      <Button variant="outline" size="sm" :disabled="busy" @click="reload">
        <RefreshCw class="size-4" :class="{ 'animate-spin': busy }" />{{ t('orbitcard.reload') }}
      </Button>
    </header>
    <div v-if="notice" role="alert" class="rounded-md border border-destructive/40 p-3 text-sm text-destructive">
      {{ t('orbitcard.loadError') }}
    </div>
    <template v-if="config && draft">
      <div class="flex gap-3 rounded-xl border bg-muted/30 p-4 text-sm">
        <LockKeyhole class="mt-0.5 size-5 shrink-0 text-muted-foreground" />
        <div class="space-y-1">
          <p class="font-semibold">{{ t('orbitcard.locked') }}</p>
          <p v-if="config.blockers.length" class="text-muted-foreground">
            {{ t('orbitcard.blockers') }}
            {{ config.blockers.map(key => te('orbitcard.' + key) ? t('orbitcard.' + key) : t('orbitcard.unknown')).join(' · ') }}
          </p>
        </div>
      </div>
      <nav class="flex flex-wrap gap-1 border-b pb-2">
        <Button v-for="tab in tabs" :key="tab.key" :data-tab="tab.key" size="sm"
          :variant="active === tab.key ? 'secondary' : 'ghost'" :aria-pressed="active === tab.key"
          :disabled="busy || (dirty && tab.key !== 'settings')"
          @click="active = tab.key; notice = false">
          <component :is="tab.icon" class="size-4" />{{ t('orbitcard.' + tab.key) }}
        </Button>
      </nav>
      <section v-if="active === 'settings'" class="rounded-xl border bg-card p-5 shadow-sm">
        <fieldset :disabled="!editable" class="min-w-0 space-y-5">
          <div class="flex items-center justify-between gap-4">
            <div>
              <h2 class="font-semibold">{{ t('orbitcard.enable') }}</h2>
              <p class="mt-1 text-sm text-muted-foreground">{{ t('orbitcard.readHint') }}</p>
            </div>
            <Switch data-read :model-value="draft.enabled" :aria-label="t('orbitcard.enable')"
              :disabled="!editable || (!draft.enabled && !config.read_ready)" @update:model-value="toggle" />
          </div>
          <div class="flex items-center justify-between gap-4 border-t pt-4">
            <div>
              <h3 class="font-medium">{{ t('orbitcard.detail') }}</h3>
              <p class="mt-1 text-sm text-muted-foreground">{{ t('orbitcard.feeWarning') }}</p>
            </div>
            <Switch data-detail v-model="draft.detail_reconcile_enabled" :aria-label="t('orbitcard.detail')"
              :disabled="!editable || !draft.enabled || (!draft.detail_reconcile_enabled && !config.detail_ready)" />
          </div>
          <div class="space-y-3 border-t pt-4">
            <div class="flex items-center justify-between gap-4">
              <div>
                <h3 class="font-medium">{{ t('orbitcard.operations') }}</h3>
                <p class="mt-1 text-sm text-muted-foreground">{{ t('orbitcard.operationsHint') }}</p>
              </div>
              <Switch data-writes v-model="draft.card_operations_enabled" :aria-label="t('orbitcard.operations')"
                :disabled="!editable || !draft.enabled || (!draft.card_operations_enabled && !config.card_operations_ready)" />
            </div>
            <div class="flex flex-wrap items-center gap-2 text-sm">
              <span class="text-muted-foreground">{{ t('orbitcard.allowlist') }}</span>
              <Badge v-for="action in config.allowed_actions" :key="action" variant="secondary">{{ t('orbitcard.' + action) }}</Badge>
              <span v-if="!config.allowed_actions.length">{{ t('orbitcard.unready') }}</span>
              <span class="text-muted-foreground">{{ t('orbitcard.limit') }}</span>
              <strong>{{ config.max_amount || '—' }}</strong>
            </div>
            <div v-if="draft.card_operations_enabled" class="flex gap-2 rounded-lg border border-amber-500/40 bg-amber-500/5 p-3 text-sm">
              <TriangleAlert class="mt-0.5 size-4 shrink-0" />{{ t('orbitcard.realWarning') }}
            </div>
          </div>
          <div class="space-y-2 rounded-lg bg-muted/50 p-3 text-sm">
            <p>{{ t('orbitcard.env') }}</p>
            <p class="break-all font-mono text-xs">{{ t(config.read_ready ? 'orbitcard.ready' : 'orbitcard.unready') }} · ORBITCARD_ALLOW_READS=1 · ORBITCARD_API_KEY · ORBITCARD_API_SECRET</p>
            <p class="break-all font-mono text-xs">{{ t(config.detail_ready ? 'orbitcard.ready' : 'orbitcard.unready') }} · ORBITCARD_ALLOW_VERIFICATION=1</p>
            <p class="break-all font-mono text-xs">{{ t(config.card_operations_ready ? 'orbitcard.ready' : 'orbitcard.unready') }} · ORBITCARD_CARD_ACTIONS · ORBITCARD_MAX_AMOUNT</p>
          </div>
          <div v-if="can('config', 'PUT')" class="flex flex-wrap items-center gap-2">
            <Button data-save :disabled="busy || !dirty || invalid" @click="save">{{ t('orbitcard.save') }}</Button>
            <Button v-if="dirty" variant="outline" @click="apply(config)">{{ t('orbitcard.cancel') }}</Button>
            <span v-if="invalid" class="text-sm text-destructive">{{ t('orbitcard.unready') }}</span>
          </div>
        </fieldset>
      </section>
      <template v-else>
        <p v-if="active === 'ledger' && !config.read_ready" class="text-sm text-muted-foreground">{{ t('orbitcard.unready') }} · {{ t('orbitcard.env') }}</p>
        <p v-else-if="active === 'lookup' ? !config.enabled : !config.live_writes" class="text-sm text-muted-foreground">
          {{ t(active === 'lookup' ? 'orbitcard.enableFirst' : 'orbitcard.history') }}
        </p>
        <OrbitCardRead v-if="active === 'lookup' && config.enabled" v-bind="{ config, busy, can, run }" />
        <OrbitCardLedger v-if="active === 'ledger' && config.read_ready" v-bind="{ config, busy, can, run }" />
      </template>
    </template>
  </div>
</template>
