<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { CreditCard, FlaskConical, LockKeyhole, RefreshCw, Search, Settings2 } from 'lucide-vue-next'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Switch } from '@/components/ui/switch'
import { orbit, type OrbitConfig, type OrbitPanel, type OrbitSettings } from '@/api/orbitcard'
import { useAdminAuthStore } from '@/stores/auth'
import { notifyError, notifySuccess } from '@/utils/notify'
import OrbitCardRead from './components/OrbitCardRead.vue'
import OrbitCardSimulation from './components/OrbitCardSimulation.vue'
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
  { key: 'simulation', icon: FlaskConical, visible: can('simulation') },
  { key: 'ledger', icon: CreditCard, visible: can('cardsim') },
].filter(tab => tab.visible))
const active = ref('settings')
const modes = ['mock', 'read_only'] as const
const dirty = computed(() => !!draft.value && !!config.value && (
  draft.value.mode !== config.value.mode || draft.value.enabled !== config.value.enabled ||
  draft.value.detail_reconcile_enabled !== config.value.detail_reconcile_enabled
))
const readUnavailable = computed(() => draft.value?.mode === 'read_only' && !config.value?.read_ready)
const detailUnavailable = computed(() => draft.value?.mode === 'read_only' && !config.value?.detail_ready)
const invalid = computed(() => draft.value?.enabled && (readUnavailable.value ||
  (draft.value.detail_reconcile_enabled && detailUnavailable.value)))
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
  const { mode, version, enabled, detail_reconcile_enabled } = next
  draft.value = { mode, version, enabled, detail_reconcile_enabled }
  active.value = 'settings'
}
const reload = () => run(async () => apply(await orbit.config()))
const save = () => run(async () => {
  if (!draft.value || !can('config', 'PUT') || !dirty.value || invalid.value) return
  apply(await orbit.save(draft.value))
  notifySuccess(t('orbitcard.saved'))
})
function selectMode(mode: OrbitSettings['mode']) {
  if (!draft.value || draft.value.mode === mode) return
  draft.value.mode = mode
  draft.value.detail_reconcile_enabled = false
  draft.value.enabled = false
}
function toggle(enabled: boolean) {
  if (!draft.value) return
  draft.value.enabled = enabled
  if (!enabled) draft.value.detail_reconcile_enabled = false
}
onMounted(reload)
</script>

<template>
  <div class="space-y-5" :aria-busy="busy">
    <header class="flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2">
        <h1 class="text-2xl font-bold tracking-tight">{{ t('orbitcard.title') }}</h1>
        <Badge v-if="config" :variant="config.enabled ? 'default' : 'secondary'">
          {{ t('orbitcard.' + config.mode) }} · {{ t(config.enabled ? 'orbitcard.enabled' : 'orbitcard.disabled') }}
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
          <p class="text-muted-foreground">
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
        <fieldset :disabled="busy || !can('config', 'PUT')" class="space-y-5">
          <div class="flex items-center justify-between gap-4">
            <h2 class="font-semibold">{{ t('orbitcard.enable') }}</h2>
            <Switch :model-value="draft.enabled" :aria-label="t('orbitcard.enable')" @update:model-value="toggle" />
          </div>
          <div class="grid gap-3 md:grid-cols-2">
            <button v-for="mode in modes" :key="mode" type="button" :data-mode="mode"
              class="rounded-lg border p-4 text-left transition-colors disabled:cursor-default"
              :class="mode === draft.mode ? 'border-primary bg-primary/5' : 'hover:bg-muted/50'"
              :aria-pressed="mode === draft.mode" @click="selectMode(mode)">
              <span class="flex items-center gap-2 font-medium">
                <span class="size-3 rounded-full border" :class="{ 'border-4 border-primary': mode === draft.mode }" />
                {{ t('orbitcard.' + mode) }}
              </span>
              <span class="mt-2 block text-sm text-muted-foreground">{{ t('orbitcard.' + mode + 'Hint') }}</span>
            </button>
          </div>
          <div v-if="draft.mode === 'read_only'" class="space-y-2 rounded-lg bg-muted/50 p-3 text-sm">
            <p>{{ t('orbitcard.env') }}</p>
            <p class="break-all font-mono text-xs">{{ t(readUnavailable ? 'orbitcard.unready' : 'orbitcard.ready') }} · ORBITCARD_ALLOW_READS=1 · ORBITCARD_API_KEY · ORBITCARD_API_SECRET</p>
            <p class="break-all font-mono text-xs">{{ t(detailUnavailable ? 'orbitcard.unready' : 'orbitcard.ready') }} · ORBITCARD_ALLOW_VERIFICATION=1</p>
          </div>
          <div v-if="draft.mode === 'read_only'" class="flex items-center justify-between gap-4 border-t pt-4">
            <div>
              <h3 class="font-medium">{{ t('orbitcard.detail') }}</h3>
              <p class="mt-1 text-sm text-muted-foreground">{{ t('orbitcard.feeWarning') }}</p>
            </div>
            <Switch v-model="draft.detail_reconcile_enabled" :aria-label="t('orbitcard.detail')"
              :disabled="!draft.detail_reconcile_enabled && (detailUnavailable || readUnavailable || !draft.enabled)" />
          </div>
          <div v-if="can('config', 'PUT')" class="flex flex-wrap items-center gap-2">
            <Button data-save :disabled="busy || !dirty || invalid" @click="save">{{ t('orbitcard.save') }}</Button>
            <Button v-if="dirty" variant="outline" @click="apply(config)">{{ t('orbitcard.cancel') }}</Button>
            <span v-if="invalid" class="text-sm text-destructive">{{ t('orbitcard.unready') }}</span>
          </div>
        </fieldset>
      </section>
      <template v-else>
        <p v-if="!config.enabled || (active !== 'lookup' && config.mode !== 'mock')" class="text-sm text-muted-foreground">
          {{ t(active === 'lookup' ? 'orbitcard.enableFirst' : 'orbitcard.history') }}
        </p>
        <OrbitCardRead v-if="active === 'lookup' && config.enabled" v-bind="{ config, busy, can, run }" />
        <OrbitCardSimulation v-if="active === 'simulation'" v-bind="{ config, busy, can, run }" />
        <OrbitCardLedger v-if="active === 'ledger'" v-bind="{ config, busy, can, run }" />
      </template>
    </template>
  </div>
</template>
