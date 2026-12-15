<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { KeyRound, LockKeyhole, RefreshCw, Search } from 'lucide-vue-next'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { isOrderID, merchant, type LiveConnection, type LiveSnapshot, type Resource } from '@/api/avanfinityLive'
import { useAdminAuthStore } from '@/stores/auth'
import { confirmAction } from '@/utils/confirm'
import { notifySuccess } from '@/utils/notify'
import { formatDate } from '@/utils/format'
import AvanfinityResults from './AvanfinityResults.vue'
import AvanfinityWebhook from './AvanfinityWebhook.vue'

const { t } = useI18n()
const label = (key: string) => t('avanfinity.live.' + key)
const auth = useAdminAuthStore()
const can = (path: string, method = 'GET') => auth.hasPermission(method + ':/admin/avanfinity/live/' + path)
const connection = ref<LiveConnection>()
const busy = ref(false)
const failed = ref(false)
const editing = ref(false)
const appId = ref('')
const secret = ref('')
const ready = computed(() => /^app_[0-9a-f]{32}$/i.test(appId.value) && /^sk_[0-9a-f]{64}$/i.test(secret.value))
const result = shallowRef<LiveSnapshot>()
const page = ref(1)
const orderID = ref('')
const resources = ['plans', 'products', 'quotes', 'balance', 'orders'] as const
const available = computed(() => connection.value?.enabled && connection.value.readable && !editing.value)
const permit = computed(() => can('config', 'PUT') && !!connection.value && (connection.value.enabled || connection.value.readable))

function reset() {
  editing.value = false
  appId.value = ''
  secret.value = ''
  result.value = undefined
  orderID.value = ''
  page.value = 1
}
async function load(update?: () => Promise<unknown>) {
  if (busy.value) return
  busy.value = true
  failed.value = false
  result.value = undefined
  try {
    if (update) await update()
    reset()
    connection.value = await merchant.config()
    if (update) notifySuccess(label('saved'))
  } catch {
    reset()
    connection.value = undefined
    failed.value = true
  } finally {
    busy.value = false
  }
}
function setAccess(enabled: boolean) {
  const cfg = connection.value
  if (!permit.value || !cfg || editing.value) return
  void load(() => merchant.access(cfg.version, enabled))
}
async function credentials(clear: boolean) {
  const cfg = connection.value
  if (busy.value || !cfg || (!clear && !ready.value)) return
  if (cfg.configured && !await confirmAction(label(clear ? 'confirmClear' : 'confirmReplace'))) return
  if (connection.value?.version !== cfg.version) return
  await load(() => clear ? merchant.clear(cfg.version) : merchant.save(cfg.version, cfg.configured, appId.value, secret.value))
}
async function read(resource: Resource, next = 1, id = '') {
  const cfg = connection.value
  if (!cfg || !available.value || busy.value || (resource === 'order' && !isOrderID(id))) return
  busy.value = true
  failed.value = false
  result.value = undefined
  try {
    result.value = await merchant.query(resource, cfg.version, next, id)
    if (resource === 'orders') page.value = next
    if (resource === 'order') orderID.value = id
  } catch {
    failed.value = true
    try {
      const latest = await merchant.config()
      if (latest.version !== cfg.version) reset()
      connection.value = latest
    } catch {
      reset()
      connection.value = undefined
    }
  } finally {
    busy.value = false
  }
}
onMounted(() => load())
</script>

<template>
  <div class="space-y-4" :aria-busy="busy">
    <section class="rounded-xl border bg-card shadow-sm">
      <div class="flex flex-wrap items-center justify-between gap-4 p-4 md:p-5">
        <div class="space-y-1">
          <h2 class="flex items-center gap-2 font-semibold"><KeyRound class="size-4" />{{ label('connection') }}</h2>
          <p class="text-sm text-muted-foreground">
            <template v-if="connection">
              {{ connection.configured ? label('configured') : label('empty') }}
              <span v-if="connection.app_id_suffix" class="font-mono"> · ••••{{ connection.app_id_suffix }}</span>
            </template>
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-3">
          <Button variant="outline" size="sm" :disabled="busy || editing" @click="load()">
            <RefreshCw class="size-4" :class="{ 'animate-spin': busy }" />{{ label('reload') }}
          </Button>
          <label v-if="connection" class="flex items-center gap-2 text-sm font-medium">
            {{ label('access') }}
            <Switch :model-value="connection.enabled" :disabled="!permit || editing || busy"
              :aria-label="label('access')" @update:model-value="setAccess" />
          </label>
        </div>
      </div>
      <div class="flex items-center gap-3 border-y bg-muted/30 px-4 py-3 text-sm md:px-5">
        <LockKeyhole class="size-4 shrink-0 text-muted-foreground" />
        <div class="grow">
          <p class="font-medium">{{ label('sales') }} · {{ label('locked') }}</p>
          <p class="mt-1 text-xs leading-5 text-muted-foreground">{{ label('reason') }}</p>
        </div>
        <Switch disabled :model-value="false" :aria-label="label('sales')" />
      </div>
      <div v-if="connection" class="space-y-3 p-4 md:p-5">
        <p v-if="!connection.key_ready || (connection.configured && !connection.readable)" role="alert" class="text-sm text-destructive">
          {{ label(!connection.key_ready ? 'missingKey' : 'unreadable') }}
        </p>
        <p class="text-xs leading-5 text-muted-foreground">{{ label('scopes') }}</p>
        <template v-if="can('credentials', 'PUT')">
          <div v-if="connection.configured && !editing" class="flex flex-wrap gap-2">
            <Button size="sm" variant="outline" :disabled="busy || !connection.key_ready" @click="reset(); editing = true">{{ label('replace') }}</Button>
            <Button size="sm" variant="ghost" class="text-destructive" :disabled="busy" @click="credentials(true)">{{ label('clear') }}</Button>
          </div>
          <form v-else-if="connection.key_ready" autocomplete="off" class="grid items-end gap-3 md:grid-cols-[1fr_1fr_auto]" @submit.prevent="credentials(false)">
            <label class="space-y-1 text-sm">{{ label('appId') }}
              <Input v-model.trim="appId" :disabled="busy" autocomplete="off" :spellcheck="false" required :placeholder="label('idHint')" />
            </label>
            <label class="space-y-1 text-sm">{{ label('secret') }}
              <Input v-model.trim="secret" :disabled="busy" type="password" required autocomplete="new-password" :placeholder="label('secretHint')" />
            </label>
            <div class="flex gap-2">
              <Button type="submit" :disabled="busy || !ready">{{ label('save') }}</Button>
              <Button v-if="editing" type="button" variant="outline" :disabled="busy" @click="reset">{{ t('avanfinity.cancel') }}</Button>
            </div>
          </form>
        </template>
      </div>
    </section>

    <AvanfinityWebhook v-if="connection?.webhook && !editing" :key="connection.version" :connection="connection" :busy="busy"
      @change="change => load(() => merchant.hook(connection!.version, change))" />
    <section v-if="available" class="min-w-0 space-y-4 rounded-xl border bg-card p-4 shadow-sm md:p-5">
      <div class="flex flex-wrap gap-2">
        <template v-for="resource in resources" :key="resource">
          <Button v-if="can(resource)" :disabled="busy" size="sm"
            :variant="result?.resource === resource ? 'default' : 'outline'" @click="read(resource)">
            {{ label(resource) }}
          </Button>
        </template>
      </div>
      <form v-if="can('orders/:id')" class="flex flex-wrap gap-2" @submit.prevent="read('order', 1, orderID)">
        <Input v-model.trim="orderID" class="min-w-40 flex-1 font-mono" :aria-label="label('uuid')" :placeholder="label('uuid')" autocomplete="off" :disabled="busy" />
        <Button :disabled="busy || !isOrderID(orderID)" type="submit"><Search class="size-4" />{{ label('lookup') }}</Button>
      </form>
      <p v-if="!result && !failed" class="text-sm text-muted-foreground" role="status">{{ label(busy ? 'waiting' : 'choose') }}</p>
      <template v-if="result">
        <div class="flex flex-wrap items-center justify-between gap-2 border-t pt-4">
          <h2 class="font-semibold">{{ label(result.resource) }}</h2>
          <span class="text-xs text-muted-foreground">{{ label('asOf') }} {{ formatDate(result.as_of) }}</span>
        </div>
        <AvanfinityResults :result="result" :page="page" :detail="can('orders/:id')"
          @order="read('order', 1, $event)" @page="read('orders', $event)" />
      </template>
    </section>
    <p v-else-if="connection && !editing" class="text-sm text-muted-foreground">{{ label('off') }}</p>
    <p v-if="failed" role="alert" class="text-sm text-destructive">{{ label('failed') }}</p>
  </div>
</template>
