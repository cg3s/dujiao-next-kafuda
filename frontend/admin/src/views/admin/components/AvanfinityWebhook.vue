<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { Check, Copy, RefreshCw, Webhook } from 'lucide-vue-next'
import { merchant, type HookChange, type HookHistory, type LiveConnection } from '@/api/avanfinityLive'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Switch } from '@/components/ui/switch'
import { useAdminAuthStore } from '@/stores/auth'
import { copyText } from '@/utils/clipboard'
import { confirmAction } from '@/utils/confirm'
import { formatDate } from '@/utils/format'
import { notifyError } from '@/utils/notify'

const props = defineProps<{ connection: LiveConnection; busy: boolean }>()
const emit = defineEmits<{ change: [value: HookChange] }>()
const { t, te } = useI18n()
const auth = useAdminAuthStore()
const label = (key: string) => t('avanfinity.live.hook.' + key)
const state = (key: string) => te('avanfinity.live.states.' + key) ? t('avanfinity.live.states.' + key) : key
const hook = computed(() => props.connection.webhook)
const canEdit = computed(() => auth.hasPermission('PUT:/admin/avanfinity/live/webhook'))
const canRead = computed(() => props.connection.readable && auth.hasPermission('GET:/admin/avanfinity/live/webhook/events'))
const url = computed(() => window.location.origin + hook.value.path)
const copied = ref(false)
const editing = ref(false)
const secret = ref('')
const valid = computed(() => /^whsec_[0-9a-f]{64}$/.test(secret.value))
const history = shallowRef<HookHistory>()
const checking = ref(false)
const failed = ref(false)
const expanded = ref(false)
const rows = computed(() => (history.value?.events ?? []).map(event => ({
  ...event, synced: history.value?.orders.find(s => s.order.id.toLowerCase() === event.order_id),
})))
let timeout: ReturnType<typeof setTimeout> | undefined
let refresh: ReturnType<typeof setInterval> | undefined
let disposed = false

async function copy() {
  try {
    await copyText(url.value)
    copied.value = true
    clearTimeout(timeout)
    timeout = setTimeout(() => { copied.value = false }, 2000)
  } catch { notifyError(label('copyFailed')) }
}
async function save(clear: boolean) {
  if (props.busy || (!clear && !valid.value)) return
  const replace = hook.value.configured
  if (replace && !await confirmAction(label(clear ? 'clearConfirm' : 'replaceConfirm'))) return
  if (disposed || props.busy) return
  if (clear) emit('change', { action: 'clear' })
  else emit('change', { action: replace ? 'replace' : 'save', webhook_secret: secret.value })
  secret.value = ''
  editing.value = false
}
async function reload(retryID?: string) {
  if (checking.value || props.busy || !canRead.value || disposed) return
  checking.value = true
  failed.value = false
  try {
    const version = props.connection.version
    if (retryID) await merchant.retry(version, retryID)
    history.value = await merchant.history(version)
  } catch {
    history.value = undefined
    failed.value = true
  } finally {
    checking.value = false
  }
}
onMounted(() => {
  if (!canRead.value || !hook.value.enabled) return
  void reload()
  refresh = setInterval(() => {
    if (!document.hidden && !failed.value) void reload()
  }, 10000)
})
onUnmounted(() => {
  disposed = true
  clearTimeout(timeout)
  clearInterval(refresh)
})
</script>

<template>
  <section class="min-w-0 space-y-4 rounded-xl border bg-card p-4 shadow-sm md:p-5">
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="flex items-center gap-2 font-semibold"><Webhook class="size-4" />{{ label('title') }}</h2>
      <label class="flex items-center gap-2 text-sm font-medium">
        {{ label('access') }}
        <Switch :model-value="hook.enabled" :aria-label="label('access')"
          :disabled="!canEdit || busy || editing || (!hook.enabled && (!connection.enabled || !connection.readable || !hook.readable))"
          @update:model-value="enabled => emit('change', { action: enabled ? 'enable' : 'disable' })" />
      </label>
    </div>
    <div class="space-y-1.5">
      <p class="text-xs font-medium text-muted-foreground">{{ label('url') }}</p>
      <div class="flex flex-wrap items-center gap-2 rounded-lg bg-muted/50 p-2">
        <code class="min-w-40 flex-1 select-all break-all px-1 text-xs sm:text-sm">{{ url }}</code>
        <Button type="button" variant="outline" size="sm" @click="copy">
          <Check v-if="copied" class="size-4" /><Copy v-else class="size-4" />
          {{ label(copied ? 'copied' : 'copy') }}
        </Button>
      </div>
      <p class="text-xs leading-5 text-muted-foreground">{{ label('hint') }}</p>
    </div>
    <p v-if="!connection.readable" class="text-sm text-muted-foreground">{{ label('merchant') }}</p>
    <template v-else>
      <div v-if="hook.configured && !editing" class="flex flex-wrap items-center gap-2 text-sm">
        <span :class="hook.readable ? 'text-muted-foreground' : 'text-destructive'">{{ label(hook.readable ? 'saved' : 'invalid') }}</span>
        <template v-if="canEdit">
          <Button type="button" size="sm" variant="outline" :disabled="busy" @click="editing = true">{{ label('replace') }}</Button>
          <Button type="button" size="sm" variant="ghost" class="text-destructive" :disabled="busy" @click="save(true)">{{ label('clear') }}</Button>
        </template>
      </div>
      <form v-else-if="canEdit" autocomplete="off" class="flex flex-wrap items-end gap-2" @submit.prevent="save(false)">
        <label class="min-w-44 flex-1 space-y-1 text-sm">{{ label('secret') }}
          <Input v-model.trim="secret" required type="password" autocomplete="new-password" :disabled="busy" :placeholder="label('placeholder')" />
        </label>
        <Button type="submit" :disabled="busy || !valid">{{ label('save') }}</Button>
        <Button v-if="editing" type="button" variant="outline" :disabled="busy" @click="secret = ''; editing = false">{{ t('avanfinity.cancel') }}</Button>
      </form>
      <p v-if="!hook.enabled" class="text-xs text-muted-foreground">{{ label('off') }}</p>
      <template v-if="canRead">
        <div class="flex flex-wrap items-center justify-between gap-2 border-t pt-3">
          <p class="text-sm font-medium">{{ label('recent') }}</p>
          <Button type="button" size="sm" variant="ghost" :disabled="checking || busy" @click="reload()">
            <RefreshCw class="size-4" :class="{ 'animate-spin': checking }" />{{ label('refresh') }}
          </Button>
        </div>
        <p v-if="failed" role="alert" class="text-sm text-destructive">{{ label('failed') }}</p>
        <p v-else-if="!rows.length" class="text-sm text-muted-foreground">{{ label(history ? 'empty' : 'check') }}</p>
        <div v-else class="max-h-96 space-y-2 overflow-y-auto">
          <article v-for="row in rows.slice(0, expanded ? rows.length : 1)" :key="row.event_id" class="space-y-2 rounded-lg border p-3 text-xs">
            <div class="flex flex-wrap items-center gap-2">
              <span class="rounded-md bg-muted px-2 py-1 font-medium" :class="{
                'text-emerald-700 dark:text-emerald-400': ['test', 'synced'].includes(row.state),
                'text-amber-700 dark:text-amber-400': ['review', 'unlinked', 'retry'].includes(row.state),
              }">{{ label('states.' + row.state) }}</span>
              <code class="break-all">{{ row.topic }}</code>
              <span class="ml-auto text-muted-foreground">{{ formatDate(row.received_at) }}</span>
            </div>
            <p class="break-all text-muted-foreground">{{ label('event') }} · {{ row.event_id }}</p>
            <p v-if="row.order_id" class="break-all">{{ label('order') }} · {{ row.order_id }}</p>
            <div v-if="row.synced" class="flex flex-wrap gap-x-4 gap-y-1 border-t pt-2">
              <span>{{ label('latest') }} · {{ formatDate(row.synced.synced_at) }}</span>
              <span>{{ t('avanfinity.live.revision') }} {{ row.synced.order.revision }}</span>
              <span>{{ state(row.synced.order.status) }} / {{ state(row.synced.order.payment.status) }}</span>
              <span>{{ t('avanfinity.live.target') }} · {{ t(row.synced.order.payment.targetConfirmed ? 'avanfinity.live.yes' : 'avanfinity.live.no') }}</span>
              <span>{{ t('avanfinity.live.operation') }} · {{ row.synced.order.operationStatus }}</span>
            </div>
            <Button v-if="row.state === 'review' && hook.enabled && auth.hasPermission('POST:/admin/avanfinity/live/webhook/retry')"
              variant="outline" size="sm" :disabled="busy || checking" @click="reload(row.event_id)">{{ label('retry') }}</Button>
          </article>
        </div>
        <Button v-if="rows.length > 1" size="sm" variant="ghost" @click="expanded = !expanded">{{ label(expanded ? 'less' : 'more') }}</Button>
      </template>
    </template>
  </section>
</template>
